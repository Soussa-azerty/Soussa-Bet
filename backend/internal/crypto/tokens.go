package crypto

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// NewToken is a session or device token: 32 random bytes, base64url (43 characters). Only its hash is stored.
func NewToken() (token string, hash [32]byte) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token)
}

// HashToken is what the database keeps of a token, and what a request's cookie is looked up by.
func HashToken(token string) [32]byte { return sha256.Sum256([]byte(token)) }
