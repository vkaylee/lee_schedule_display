package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Empty means no authentication; otherwise require RFC 6750 b64token syntax.
func validPresenceToken(token string) bool {
	if len(token) > 4096 {
		return false
	}
	value := strings.TrimRight(token, "=")
	if token != "" && value == "" {
		return false
	}
	for _, ch := range value {
		if (ch < 'a' || ch > 'z') && (ch < 'A' || ch > 'Z') && (ch < '0' || ch > '9') && !strings.ContainsRune("-._~+/", ch) {
			return false
		}
	}
	return true
}

func presenceTokenCipher() (cipher.AEAD, error) {
	key, err := base64.StdEncoding.DecodeString(os.Getenv("PRESENCE_TOKEN_KEY"))
	if err != nil || len(key) != 32 {
		return nil, errors.New("PRESENCE_TOKEN_KEY must be base64-encoded 32 random bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func sealPresenceToken(deviceID int64, source, token string) ([]byte, error) {
	aead, err := presenceTokenCipher()
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, []byte(token), []byte(fmt.Sprintf("%d\x00%s", deviceID, source))), nil
}

func openPresenceToken(deviceID int64, source string, sealed []byte) (string, error) {
	if len(sealed) == 0 {
		return "", nil
	}
	aead, err := presenceTokenCipher()
	if err != nil {
		return "", err
	}
	if len(sealed) < aead.NonceSize()+aead.Overhead() || len(sealed) > 4096+aead.NonceSize()+aead.Overhead() {
		return "", errors.New("invalid source credential")
	}
	value, err := aead.Open(nil, sealed[:aead.NonceSize()], sealed[aead.NonceSize():], []byte(fmt.Sprintf("%d\x00%s", deviceID, source)))
	if err != nil || !validPresenceToken(string(value)) || len(value) == 0 {
		return "", errors.New("invalid source credential")
	}
	return string(value), nil
}

func storedPresenceToken(deviceID int64, config *presenceConfig) (string, error) {
	if config.HasBearerToken && config.EncryptedBearerToken == "" {
		return "", errors.New("missing source credential")
	}
	if len(config.EncryptedBearerToken) > 2*(4096+12+16) {
		return "", errors.New("invalid source credential")
	}
	sealed, err := hex.DecodeString(config.EncryptedBearerToken)
	if err != nil {
		return "", errors.New("invalid source credential")
	}
	return openPresenceToken(deviceID, config.URL, sealed)
}
