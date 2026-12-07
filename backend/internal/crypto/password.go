package crypto

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
)

var errNotArgon2id = errors.New("crypto: not an Argon2id password hash")

// HashPassword returns the Argon2id PHC string of the peppered password: $argon2id$v=19$m=…,t=…,p=…$salt$hash.
func (k *Keyring) HashPassword(pw string) (string, error) {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	sum := idKey(k.peppered(pw), salt, k.argon.Time, k.argon.MemoryKiB, k.argon.Threads, 32)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, k.argon.MemoryKiB, k.argon.Time,
		k.argon.Threads, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(sum)), nil
}

// VerifyPassword checks pw against a stored hash in constant time. needsRehash is true when the password is right
// but the hash used other parameters than the current ones: hash it again at this sign-in.
func (k *Keyring) VerifyPassword(pw, phc string) (ok, needsRehash bool, err error) {
	var version int
	var p Argon2
	var salt, sum string
	if _, err := fmt.Sscanf(phc, "$argon2id$v=%d$m=%d,t=%d,p=%d$", &version, &p.MemoryKiB, &p.Time, &p.Threads); err != nil || version != argon2.Version {
		return false, false, errNotArgon2id
	}
	if parts := splitDollar(phc); len(parts) == 6 {
		salt, sum = parts[4], parts[5]
	}
	rawSalt, err1 := base64.RawStdEncoding.DecodeString(salt)
	want, err2 := base64.RawStdEncoding.DecodeString(sum)
	if err1 != nil || err2 != nil || len(rawSalt) == 0 || len(want) == 0 {
		return false, false, errNotArgon2id
	}
	got := idKey(k.peppered(pw), rawSalt, p.Time, p.MemoryKiB, p.Threads, uint32(len(want))) //nolint:gosec // 32 bytes
	ok = subtle.ConstantTimeCompare(got, want) == 1
	return ok, ok && p != k.argon, nil
}

// DummyVerify spends what a real check costs, for sign-ins with an unknown mobile: both answers take as long.
func (k *Keyring) DummyVerify() {
	idKey(k.peppered("not a password"), make([]byte, 16), k.argon.Time, k.argon.MemoryKiB, k.argon.Threads, 32)
}

// peppered mixes in the keyring's pepper, so a stolen database alone can't be brute-forced.
func (k *Keyring) peppered(pw string) []byte { return mac(k.pepper, []byte(pw)) }

func splitDollar(s string) []string {
	var parts []string
	start := 0
	for i := range len(s) {
		if s[i] == '$' {
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}

// argonSlots bounds the Argon2id hashes running at once: each holds MemoryKiB (64 MiB by default), so a burst of
// sign-ins would otherwise run the container out of memory. 8 × 64 MiB = 512 MiB at most; the rest wait their turn.
var argonSlots = make(chan struct{}, 8)

func idKey(password, salt []byte, time, memory uint32, threads uint8, keyLen uint32) []byte {
	argonSlots <- struct{}{}
	defer func() { <-argonSlots }()
	return argon2.IDKey(password, salt, time, memory, threads, keyLen)
}
