// SPDX-License-Identifier: AGPL-3.0-or-later

package crypto

import (
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/crypto/chacha20poly1305"
)

const keyFilePerm = 0o600

// Protector encrypts connection credentials using ChaCha20-Poly1305 AEAD.
type Protector struct {
	aead        cipher.AEAD
	key         []byte
	generated   bool
	keyFilePath string
}

// Init resolves the master key from DBM_MASTER_KEY or the local key file,
// generating a new key on first run (and persisting it with 0600 permissions).
func Init(masterKeyEnv, keyFilePath string) (*Protector, error) {
	key, generated, err := resolveKey(masterKeyEnv, keyFilePath)
	if err != nil {
		return nil, err
	}
	aead, err := chacha20poly1305.New(key)
	if err != nil {
		return nil, fmt.Errorf("init aead: %w", err)
	}
	return &Protector{aead: aead, key: key, generated: generated, keyFilePath: keyFilePath}, nil
}

func resolveKey(env, keyFilePath string) ([]byte, bool, error) {
	if env != "" {
		return deriveKey(env), false, nil
	}
	if b, err := os.ReadFile(keyFilePath); err == nil {
		trimmed := strings.TrimSpace(string(b))
		if trimmed != "" {
			return deriveKey(trimmed), false, nil
		}
	} else if !os.IsNotExist(err) {
		return nil, false, fmt.Errorf("read master key: %w", err)
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, false, fmt.Errorf("generate master key: %w", err)
	}
	if err := os.MkdirAll(filepathDir(keyFilePath), 0o700); err != nil {
		return nil, false, err
	}
	if err := os.WriteFile(keyFilePath, []byte(hex.EncodeToString(raw)+"\n"), keyFilePerm); err != nil {
		return nil, false, fmt.Errorf("save master key: %w", err)
	}
	return raw, true, nil
}

func filepathDir(p string) string {
	idx := strings.LastIndexAny(p, `/\`)
	if idx < 0 {
		return "."
	}
	return p[:idx]
}

func deriveKey(s string) []byte {
	if raw, err := hex.DecodeString(strings.TrimSpace(s)); err == nil && len(raw) == 32 {
		return raw
	}
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

// Encrypt returns "v1:" + base64(nonce || ciphertext).
func (p *Protector) Encrypt(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	nonce := make([]byte, p.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := p.aead.Seal(nonce, nonce, []byte(plain), nil)
	return "v1:" + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt reverses Encrypt.
func (p *Protector) Decrypt(token string) (string, error) {
	if token == "" {
		return "", nil
	}
	if !strings.HasPrefix(token, "v1:") {
		return "", errors.New("unsupported credential format")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(token, "v1:"))
	if err != nil {
		return "", fmt.Errorf("decode credential: %w", err)
	}
	ns := p.aead.NonceSize()
	if len(raw) < ns+16 {
		return "", errors.New("credential too short")
	}
	plain, err := p.aead.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return "", fmt.Errorf("decrypt credential (master key mismatch?): %w", err)
	}
	return string(plain), nil
}

// Generated reports whether a new key file was created during Init.
func (p *Protector) Generated() bool { return p.generated }

// KeyPath reports where the auto-generated key was stored.
func (p *Protector) KeyPath() string { return p.keyFilePath }

// Key returns a copy of the derived master key for HMAC/session signing.
func (p *Protector) Key() []byte {
	out := make([]byte, len(p.key))
	copy(out, p.key)
	return out
}
