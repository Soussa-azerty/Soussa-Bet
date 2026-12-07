// Package crypto is the app's own encryption (spec §10.3): the keyring that seals personal data with AES-256-GCM,
// the blind index for mobiles, code HMACs, Argon2id passwords with a pepper, and random tokens.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
)

// KeyFile is the keyring as stored (base64 of this JSON in the KEYRING setting, from sops). Data keys keep their
// IDs forever so old data opens after a rotation; MAC is the root of the blind-index, code and pepper keys and
// never rotates (every index and password hash depends on it).
type KeyFile struct {
	Current string            `json:"current"`
	Keys    map[string]string `json:"keys"` // key ID → base64 of 32 bytes
	MAC     string            `json:"mac"`  // base64 of 32 bytes
}

// Argon2 holds the password-hashing cost (config ARGON2_*; tuned to about 250 ms on the production VMs).
type Argon2 struct {
	MemoryKiB uint32
	Time      uint32
	Threads   uint8
}

// Keyring seals and opens personal data and holds the MAC keys.
type Keyring struct {
	current              string
	aeads                map[string]cipher.AEAD
	index, codes, pepper []byte
	argon                Argon2
}

// NewKeyring checks f: every key is 32 bytes and the current key exists.
func NewKeyring(f KeyFile, p Argon2) (*Keyring, error) {
	k := &Keyring{current: f.Current, aeads: map[string]cipher.AEAD{}, argon: p}
	for id, b64 := range f.Keys {
		raw, err := key32(b64)
		if err != nil {
			return nil, fmt.Errorf("crypto: key %q: %w", id, err)
		}
		block, err := aes.NewCipher(raw)
		if err != nil {
			return nil, err
		}
		if k.aeads[id], err = cipher.NewGCM(block); err != nil {
			return nil, err
		}
	}
	if _, ok := k.aeads[f.Current]; !ok {
		return nil, fmt.Errorf("crypto: the current key %q isn't in the keyring", f.Current)
	}
	mac, err := key32(f.MAC)
	if err != nil {
		return nil, fmt.Errorf("crypto: mac key: %w", err)
	}
	for _, sub := range []struct {
		dst  *[]byte
		info string
	}{{&k.index, "mobile blind index"}, {&k.codes, "one-time codes"}, {&k.pepper, "password pepper"}} {
		if *sub.dst, err = hkdf.Key(sha256.New, mac, nil, sub.info, 32); err != nil {
			return nil, err
		}
	}
	return k, nil
}

// ParseKeyring reads the KEYRING setting: base64 of a KeyFile's JSON.
func ParseKeyring(b64 string, p Argon2) (*Keyring, error) {
	b, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, fmt.Errorf("crypto: KEYRING isn't base64: %w", err)
	}
	var f KeyFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("crypto: KEYRING isn't a keyring: %w", err)
	}
	return NewKeyring(f, p)
}

// DevKeyring is a fixed keyring for ENV=dev only (config refuses it elsewhere), so local data stays readable
// across restarts without a key file.
func DevKeyring(p Argon2) *Keyring {
	derive := func(label string) string {
		sum := sha256.Sum256([]byte("soussabet dev keyring: " + label))
		return base64.StdEncoding.EncodeToString(sum[:])
	}
	k, err := NewKeyring(KeyFile{Current: "dev", Keys: map[string]string{"dev": derive("data")}, MAC: derive("mac")}, p)
	if err != nil {
		panic(err) // fixed input: can't fail
	}
	return k
}

// Seal encrypts plaintext with the current key. aad (an account ID and column, say) binds the ciphertext to its
// place: it opens only with the same aad. The nonce leads the returned bytes.
func (k *Keyring) Seal(plaintext, aad []byte) (ciphertext []byte, keyID string, err error) {
	aead := k.aeads[k.current]
	nonce := make([]byte, aead.NonceSize())
	_, _ = rand.Read(nonce) // crypto/rand never fails on supported platforms
	return aead.Seal(nonce, nonce, plaintext, aad), k.current, nil
}

var errOpen = errors.New("crypto: can't open sealed data (wrong key, aad or bytes)")

// Open decrypts what Seal returned, with the key that sealed it.
func (k *Keyring) Open(ciphertext, aad []byte, keyID string) ([]byte, error) {
	aead, ok := k.aeads[keyID]
	if !ok || len(ciphertext) < aead.NonceSize() {
		return nil, errOpen
	}
	n := aead.NonceSize()
	pt, err := aead.Open(nil, ciphertext[:n], ciphertext[n:], aad)
	if err != nil {
		return nil, errOpen
	}
	return pt, nil
}

func key32(b64 string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, err
	}
	if len(raw) != 32 {
		return nil, fmt.Errorf("want 32 bytes, got %d", len(raw))
	}
	return raw, nil
}
