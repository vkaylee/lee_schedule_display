#!/usr/bin/env python3
"""Create a disposable UI overlay with one fixed synthetic presence source."""
import json
from pathlib import Path

source = Path('/workspace')
output = Path('/tmp/ui-overlay')
output.mkdir()
# ponytail: test-only fixed host mapping; production keeps connection-time SSRF checks.
# HTTPS remains the editor contract; only this exact synthetic host maps to HTTP.
replacements = {
    'presence.go': [(
        'r.Header.Set("Accept", "application/json")',
        '''if u.Host == "presence-fake:8080" {
        u.Scheme = "http"
        r.URL = u
        client = &http.Client{
            Timeout: 5 * time.Second,
            Transport: &http.Transport{DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
                if address != "presence-fake:8080" { return nil, errors.New("unexpected fake source address") }
                var dialer net.Dialer
                return dialer.DialContext(ctx, network, address)
            }},
            CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
        }
    }
    r.Header.Set("Accept", "application/json")''',
        1,
    )],
}
overlay = {}
for filename, changes in replacements.items():
    original = source / filename
    text = original.read_text()
    for old, new, count in changes:
        if text.count(old) != count:
            raise SystemExit(f'Unexpected {filename} structure: {old}')
        text = text.replace(old, new)
    target = output / filename
    target.write_text(text)
    overlay[str(original)] = str(target)
(output / 'overlay.json').write_text(json.dumps({'Replace': overlay}))
