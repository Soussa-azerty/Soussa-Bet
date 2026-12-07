package crypto

import (
	"crypto/hmac"
	"crypto/sha256"
)

// MobileIndex is the blind index of a normalised mobile (+216XXXXXXXX): sign-in finds an account by it, and it
// keeps mobiles unique, without decrypting anything.
func (k *Keyring) MobileIndex(e164 string) []byte { return mac(k.index, []byte(e164)) }

// CodeHMAC is how a one-time code is stored: bound to what it confirms (an amount, a device), so the same digits
// can't confirm anything else.
func (k *Keyring) CodeHMAC(code string, binding []byte) []byte {
	return mac(k.codes, append([]byte(code+"\x00"), binding...))
}

func mac(key, msg []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(msg)
	return h.Sum(nil)
}
