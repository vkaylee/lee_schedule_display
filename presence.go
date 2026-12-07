package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type presenceSourceError string

func (e presenceSourceError) Error() string { return string(e) }

type presenceEmployee struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Contact string `json:"contact,omitempty"`
}

type presenceConfig struct {
	Employees            []presenceEmployee `json:"employees"`
	URL                  string             `json:"url,omitempty"`
	IntervalSeconds      int                `json:"intervalSeconds"`
	BearerToken          *string            `json:"bearerToken,omitempty"`
	HasBearerToken       bool               `json:"hasBearerToken,omitempty"`
	EncryptedBearerToken string             `json:"encryptedBearerToken,omitempty"`
	sourceToken          string
}

type presenceStatus struct {
	Present *bool `json:"present"`
	Stale   bool  `json:"stale"`
}

type presenceSnapshot struct {
	Date      string                    `json:"date"`
	Employees map[string]presenceStatus `json:"employees"`
}

func validPresenceConfig(c *presenceConfig) bool {
	if c == nil || len(c.Employees) > 100 || c.Employees == nil || c.IntervalSeconds < 10 || c.IntervalSeconds > 3600 {
		return false
	}
	if _, err := presenceURL(c.URL, "employee", "2000-01-01"); err != nil {
		return false
	}
	if c.BearerToken != nil && !validPresenceToken(*c.BearerToken) {
		return false
	}
	seen := make(map[string]bool)
	for _, employee := range c.Employees {
		if employee.ID == "" || employee.Name == "" || strings.TrimSpace(employee.ID) != employee.ID || strings.TrimSpace(employee.Name) != employee.Name || strings.TrimSpace(employee.Contact) != employee.Contact || len(employee.ID) > 64 || len(employee.Name) > 128 || len(employee.Contact) > 128 || seen[employee.ID] || strings.ContainsAny(employee.ID, "\x00\r\n") || strings.ContainsRune(employee.Name, '\x00') || strings.ContainsAny(employee.Contact, "\x00\r\n") {
			return false
		}
		seen[employee.ID] = true
	}
	return true
}

func presenceURL(template, id, date string) (*url.URL, error) {
	if len(template) > 2048 || !strings.Contains(template, "{id}") || !strings.Contains(template, "{date}") {
		return nil, errors.New("invalid source URL template")
	}
	// Placeholders belong only in path/query, never in the destination authority.
	probe, err := url.Parse(strings.NewReplacer("{id}", "employee", "{date}", "2000-01-01").Replace(template))
	if err != nil || (probe.Scheme != "https" && probe.Scheme != "http") || probe.Hostname() == "" || probe.User != nil || probe.Fragment != "" || strings.ContainsAny(probe.Host, "{}%\\") || strings.ContainsAny(probe.Path+probe.RawQuery, "{}") {
		return nil, errors.New("invalid source URL")
	}
	authorityStart := strings.Index(template, "://") + 3
	if authorityStart < 3 {
		return nil, errors.New("invalid source authority")
	}
	authorityEnd := strings.Index(template[authorityStart:], "/")
	queryStart := strings.Index(template[authorityStart:], "?")
	if authorityEnd < 0 || queryStart >= 0 && queryStart < authorityEnd {
		authorityEnd = queryStart
	}
	if authorityEnd < 0 || strings.ContainsAny(template[:authorityStart+authorityEnd], "{}") {
		return nil, errors.New("invalid source authority")
	}
	if port := probe.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return nil, errors.New("invalid source port")
		}
	}
	if ip, err := netip.ParseAddr(probe.Hostname()); err == nil && !publicPresenceIP(ip) {
		return nil, presenceSourceError("source_private")
	}
	// Encode substitutions separately for paths and queries; IDs cannot inject a new parameter.
	path, query, hasQuery := strings.Cut(template, "?")
	path = strings.NewReplacer("{id}", url.PathEscape(id), "{date}", url.PathEscape(date)).Replace(path)
	query = strings.NewReplacer("{id}", url.QueryEscape(id), "{date}", url.QueryEscape(date)).Replace(query)
	if hasQuery {
		path += "?" + query
	}
	u, err := url.Parse(path)
	if err != nil || u.Host != probe.Host || u.Scheme != probe.Scheme {
		return nil, errors.New("invalid source placeholders")
	}
	return u, nil
}

var presenceReservedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
}

func publicPresenceIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.Zone() != "" {
		return false
	}
	// Only native globally routed IPv6; exclude translation and transition ranges.
	if ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, prefix := range presenceReservedNetworks {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

// ponytail: one deployment-owned hostname:port=IPv4 pin; add multiple pins only when another LAN source is needed.
func presenceSourcePin(raw string) (string, netip.Addr, error) {
	if raw == "" {
		return "", netip.Addr{}, nil
	}
	authority, target, ok := strings.Cut(raw, "=")
	host, port, err := net.SplitHostPort(authority)
	n, portErr := strconv.Atoi(port)
	ip, ipErr := netip.ParseAddr(target)
	_, hostIPErr := netip.ParseAddr(host)
	validHost := host != "" && strings.IndexFunc(host, func(c rune) bool {
		return (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' && c != '.'
	}) == -1
	if !ok || err != nil || !validHost || hostIPErr == nil || portErr != nil || n < 1 || n > 65535 || port != strconv.Itoa(n) || ipErr != nil || !ip.Is4() || !ip.IsPrivate() {
		return "", netip.Addr{}, errors.New("PRESENCE_SOURCE_PIN must be hostname:port=private-IPv4")
	}
	return net.JoinHostPort(strings.ToLower(host), port), ip, nil
}

func presencePinnedAddress(address string) (string, error) {
	authority, ip, err := presenceSourcePin(os.Getenv("PRESENCE_SOURCE_PIN"))
	if err != nil {
		return "", presenceSourceError("source_private")
	}
	if authority != "" && strings.EqualFold(address, authority) {
		_, port, _ := net.SplitHostPort(authority)
		return net.JoinHostPort(ip.String(), port), nil
	}
	return "", nil
}

func dialPresence(ctx context.Context, network, address string) (net.Conn, error) {
	pinned, err := presencePinnedAddress(address)
	if err != nil {
		return nil, err
	}
	if pinned != "" {
		// Dial the fixed IP directly; retain the URL hostname for HTTP Host and TLS verification.
		var dialer net.Dialer
		conn, err := dialer.DialContext(ctx, network, pinned)
		if err != nil {
			return nil, presenceSourceError("source_connection")
		}
		return conn, nil
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(addresses) == 0 {
		return nil, presenceSourceError("source_dns")
	}
	// Reject mixed public/private DNS answers rather than selecting around a forbidden address.
	for _, ip := range addresses {
		if !publicPresenceIP(ip) {
			return nil, presenceSourceError("source_private")
		}
	}
	var dialer net.Dialer
	for _, ip := range addresses {
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
	}
	return nil, presenceSourceError("source_connection")
}

func newPresenceClient() *http.Client {
	return &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			DialContext: dialPresence, TLSHandshakeTimeout: 3 * time.Second,
			ResponseHeaderTimeout: 3 * time.Second, MaxResponseHeaderBytes: 16384,
			DisableKeepAlives: true, // Recheck DNS on every refresh; no proxy environment inheritance.
		},
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func fetchPresence(ctx context.Context, client *http.Client, template, id, date string, zone *time.Location, token string) (bool, error) {
	if !validPresenceToken(token) {
		return false, errors.New("invalid source credential")
	}
	u, err := presenceURL(template, id, date)
	if err != nil {
		var code presenceSourceError
		if errors.As(err, &code) {
			return false, code
		}
		return false, presenceSourceError("source_url")
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return false, err
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	r.Header.Set("Accept", "application/json")
	response, err := client.Do(r)
	if err != nil {
		var code presenceSourceError
		if errors.As(err, &code) {
			return false, code
		}
		var timeout net.Error
		if errors.As(err, &timeout) && timeout.Timeout() {
			return false, presenceSourceError("source_timeout")
		}
		return false, presenceSourceError("source_connection")
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return false, presenceSourceError(fmt.Sprintf("source_http_%d", response.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 65537))
	if err != nil || len(body) > 65536 {
		return false, presenceSourceError("source_size")
	}
	var payload struct {
		Times *[]string `json:"times"`
	}
	if json.Unmarshal(body, &payload) != nil || payload.Times == nil || len(*payload.Times) > 512 {
		return false, presenceSourceError("source_times")
	}
	for _, value := range *payload.Times {
		stamp, err := time.Parse(time.RFC3339, value)
		if err != nil || stamp.In(zone).Format("2006-01-02") != date {
			return false, presenceSourceError("source_timestamp")
		}
	}
	return len(*payload.Times) > 0, nil
}

type presenceCacheEntry struct {
	status   presenceStatus
	next     time.Time
	busy     bool
	lastUsed time.Time
}

type presenceCache struct {
	mu       sync.Mutex
	entries  map[[32]byte]*presenceCacheEntry
	slots    chan struct{}
	requests chan struct{}
	client   *http.Client
	zone     *time.Location
}

func newPresenceCache(zone *time.Location) *presenceCache {
	return &presenceCache{entries: make(map[[32]byte]*presenceCacheEntry), slots: make(chan struct{}, 512), requests: make(chan struct{}, 4), client: newPresenceClient(), zone: zone}
}

func (c *presenceCache) snapshot(config *presenceConfig, now time.Time) *presenceSnapshot {
	date := now.In(c.zone).Format("2006-01-02")
	snapshot := &presenceSnapshot{Date: date, Employees: make(map[string]presenceStatus)}
	if config == nil {
		return snapshot
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, employee := range config.Employees {
		key := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%s\x00%s", config.URL, employee.ID, date, config.sourceToken)))
		entry := c.entries[key]
		if entry == nil {
			if len(c.entries) >= 4096 {
				for oldKey, old := range c.entries {
					if !old.busy && now.Sub(old.lastUsed) > time.Hour {
						delete(c.entries, oldKey)
					}
				}
			}
			if len(c.entries) >= 4096 {
				var oldestKey [32]byte
				var oldest *presenceCacheEntry
				for oldKey, old := range c.entries {
					if !old.busy && (oldest == nil || old.lastUsed.Before(oldest.lastUsed)) {
						oldestKey, oldest = oldKey, old
					}
				}
				if oldest == nil {
					snapshot.Employees[employee.ID] = presenceStatus{Stale: true}
					continue
				}
				delete(c.entries, oldestKey)
			}
			entry = &presenceCacheEntry{status: presenceStatus{Stale: true}}
			c.entries[key] = entry
		}
		entry.lastUsed = now
		if (entry.status.Present == nil || !*entry.status.Present) && !now.Before(entry.next) {
			entry.status.Stale = true
			if !entry.busy {
				select {
				case c.slots <- struct{}{}:
					entry.busy = true
					entry.next = now.Add(time.Duration(config.IntervalSeconds) * time.Second)
					go c.refresh(entry, config.URL, employee.ID, date, config.sourceToken)
				default:
				}
			}
		}
		snapshot.Employees[employee.ID] = entry.status
	}
	return snapshot
}

func (c *presenceCache) refresh(entry *presenceCacheEntry, template, id, date, token string) {
	c.requests <- struct{}{}
	defer func() { <-c.requests }()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	present, err := fetchPresence(ctx, c.client, template, id, date, c.zone, token)
	c.mu.Lock()
	if err == nil {
		entry.status = presenceStatus{Present: &present}
	}
	entry.busy = false
	<-c.slots
	c.mu.Unlock()
}

func findPresenceConfig(c displayConfig) *presenceConfig {
	var config *presenceConfig
	_ = walkDisplayBlocks(c.Blocks, func(block *displayBlock) error {
		if block.Type == "presence" {
			config = block.Presence
		}
		return nil
	})
	return config
}

func samePresenceEmployees(a, b *presenceConfig) bool {
	if len(a.Employees) != len(b.Employees) {
		return false
	}
	for i := range a.Employees {
		if a.Employees[i] != b.Employees[i] {
			return false
		}
	}
	return true
}

func hidePresenceSource(c *displayConfig) {
	_ = walkDisplayBlocks(c.Blocks, func(block *displayBlock) error {
		if block.Presence != nil {
			copy := *block.Presence
			copy.URL = ""
			copy.BearerToken = nil
			copy.EncryptedBearerToken = ""
			copy.HasBearerToken = false
			copy.sourceToken = ""
			block.Presence = &copy
		}
		return nil
	})
}
