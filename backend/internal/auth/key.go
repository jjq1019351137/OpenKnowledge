package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

const (
	keyPrefixTag = "ok_"
	keyBytes     = 32
	bcryptCost = 10
)

// HashCost is overridable in tests (e.g. bcrypt.MinCost).
var HashCost = bcryptCost


// GenerateKey creates a high-entropy API key and its bcrypt hash.
// The plaintext is returned only for one-time display to the operator.
func GenerateKey() (plaintext string, prefix string, hash string, err error) {
	raw := make([]byte, keyBytes)
	if _, err = rand.Read(raw); err != nil {
		return "", "", "", fmt.Errorf("rand: %w", err)
	}
	secret := base64.RawURLEncoding.EncodeToString(raw)
	plaintext = keyPrefixTag + secret
	prefix = plaintext
	if len(prefix) > 10 {
		prefix = prefix[:10]
	}
	h, err := bcrypt.GenerateFromPassword([]byte(plaintext), HashCost)
	if err != nil {
		return "", "", "", fmt.Errorf("hash: %w", err)
	}
	return plaintext, prefix, string(h), nil
}

// Verify compares a plaintext API key with a stored bcrypt hash.
func Verify(plaintext, hash string) bool {
	if plaintext == "" || hash == "" {
		return false
	}
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(plaintext))
	return err == nil
}

// LooksLikeKey performs a cheap shape check (not a security boundary).
func LooksLikeKey(s string) bool {
	return strings.HasPrefix(s, keyPrefixTag) && len(s) > len(keyPrefixTag)+16
}

// ConstantTimePrefixMatch helps avoid leaking full keys in comparisons of prefixes.
func ConstantTimePrefixMatch(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
