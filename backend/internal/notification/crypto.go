package notification

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
)

// encryptedURLPrefix marks a webhook URL stored encrypted in SQLite. Rows
// without it are legacy plaintext and are read as-is.
const encryptedURLPrefix = "enc:v1:"

// urlCipher encrypts webhook URLs at rest. A nil *urlCipher stores plaintext.
type urlCipher struct {
	aead cipher.AEAD
}

// newURLCipher builds the cipher from CLUSTER_ENCRYPTION_KEY using the same
// rules as the cluster store: at least 32 bytes, truncated to 32 for AES-256.
// An empty key returns nil, meaning URLs are stored in plaintext.
func newURLCipher(key string) (*urlCipher, error) {
	if key == "" {
		return nil, nil
	}
	keyBytes := []byte(key)
	if len(keyBytes) < 32 {
		return nil, fmt.Errorf("CLUSTER_ENCRYPTION_KEY must be at least 32 bytes (got %d)", len(keyBytes))
	}
	block, err := aes.NewCipher(keyBytes[:32])
	if err != nil {
		return nil, fmt.Errorf("failed to create cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("failed to create GCM: %w", err)
	}
	return &urlCipher{aead: aead}, nil
}

func (c *urlCipher) seal(plaintext string) (string, error) {
	if c == nil {
		return plaintext, nil
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := c.aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return encryptedURLPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// open returns the plaintext URL. Values without the prefix are legacy
// plaintext and come back unchanged.
func (c *urlCipher) open(stored string) (string, error) {
	if !strings.HasPrefix(stored, encryptedURLPrefix) {
		return stored, nil
	}
	if c == nil {
		return "", fmt.Errorf("webhook URL is encrypted but CLUSTER_ENCRYPTION_KEY is not set")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, encryptedURLPrefix))
	if err != nil {
		return "", fmt.Errorf("invalid encrypted webhook URL: %w", err)
	}
	ns := c.aead.NonceSize()
	if len(raw) < ns {
		return "", fmt.Errorf("encrypted webhook URL too short")
	}
	plain, err := c.aead.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt webhook URL (wrong CLUSTER_ENCRYPTION_KEY?): %w", err)
	}
	return string(plain), nil
}

func isEncryptedURL(stored string) bool {
	return strings.HasPrefix(stored, encryptedURLPrefix)
}
