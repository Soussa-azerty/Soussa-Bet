package crypto_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"soussabet/backend/internal/crypto"
)

// fast keeps Argon2id cheap in tests; production parameters come from config.
var fast = crypto.Argon2{MemoryKiB: 1024, Time: 1, Threads: 1}

func key(b byte) string { return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, 32)) }

func keyring(t *testing.T, current string, keys map[string]string) *crypto.Keyring {
	t.Helper()
	k, err := crypto.NewKeyring(crypto.KeyFile{Current: current, Keys: keys, MAC: key(9)}, fast)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestNormalizeMobile(t *testing.T) {
	for _, in := range []string{"20 123 456", "+216 20123456", "0021620123456", "21620123456", "20.123.456", "20-123-456"} {
		if got, err := crypto.NormalizeMobile(in); err != nil || got != "+21620123456" {
			t.Errorf("NormalizeMobile(%q) = %q, %v; want +21620123456", in, got, err)
		}
	}
	for _, in := range []string{"12345678", "71 234 567", "+33612345678", "2012345", "201234567", "", "abcdefgh"} {
		if got, err := crypto.NormalizeMobile(in); err == nil {
			t.Errorf("NormalizeMobile(%q) = %q, want an error (not a Tunisian mobile)", in, got)
		}
	}
}

func TestSealOpenRoundTrip(t *testing.T) {
	k := keyring(t, "k1", map[string]string{"k1": key(1)})
	ct, id, err := k.Seal([]byte("+21620123456"), []byte("contacts.mobile:42"))
	if err != nil || id != "k1" || bytes.Contains(ct, []byte("20123456")) {
		t.Fatalf("Seal = %x, %q, %v", ct, id, err)
	}
	pt, err := k.Open(ct, []byte("contacts.mobile:42"), id)
	if err != nil || string(pt) != "+21620123456" {
		t.Fatalf("Open = %q, %v", pt, err)
	}
	again, _, _ := k.Seal([]byte("+21620123456"), []byte("contacts.mobile:42"))
	if bytes.Equal(ct, again) {
		t.Fatal("two seals of the same text are identical (nonce reused)")
	}
}

func TestOpenWrongAADFails(t *testing.T) {
	k := keyring(t, "k1", map[string]string{"k1": key(1)})
	ct, id, _ := k.Seal([]byte("secret"), []byte("account:1"))
	if _, err := k.Open(ct, []byte("account:2"), id); err == nil {
		t.Fatal("opened with another account's AAD")
	}
	if _, err := k.Open(ct, []byte("account:1"), "k9"); err == nil {
		t.Fatal("opened with an unknown key ID")
	}
}

func TestKeyRotation(t *testing.T) {
	old := keyring(t, "k1", map[string]string{"k1": key(1)})
	ct, id, _ := old.Seal([]byte("dob 1998-03-12"), nil)
	rotated := keyring(t, "k2", map[string]string{"k1": key(1), "k2": key(2)})
	if pt, err := rotated.Open(ct, nil, id); err != nil || string(pt) != "dob 1998-03-12" {
		t.Fatalf("old data after rotation: %q, %v", pt, err)
	}
	if _, newID, _ := rotated.Seal([]byte("x"), nil); newID != "k2" {
		t.Fatalf("new seals use %q, want k2", newID)
	}
}

func TestMobileIndexAndCodeHMAC(t *testing.T) {
	k := keyring(t, "k1", map[string]string{"k1": key(1)})
	a, b := k.MobileIndex("+21620123456"), k.MobileIndex("+21620123456")
	if !bytes.Equal(a, b) || len(a) != 32 || bytes.Equal(a, k.MobileIndex("+21620123457")) {
		t.Fatal("the blind index must be stable per number and differ between numbers")
	}
	if bytes.Equal(k.CodeHMAC("482913", []byte("amount:50000")), k.CodeHMAC("482913", []byte("amount:50001"))) {
		t.Fatal("the same code bound to another amount must give another HMAC")
	}
	if bytes.Equal(k.MobileIndex("+21620123456"), k.CodeHMAC("+21620123456", nil)) {
		t.Fatal("the index and code keys must differ")
	}
}

func TestPasswordVerify(t *testing.T) {
	k := keyring(t, "k1", map[string]string{"k1": key(1)})
	phc, err := k.HashPassword("Kennel-2651-Ari")
	if err != nil || !strings.HasPrefix(phc, "$argon2id$v=19$m=1024,t=1,p=1$") || strings.Contains(phc, "Kennel") {
		t.Fatalf("HashPassword = %q, %v", phc, err)
	}
	if ok, rehash, err := k.VerifyPassword("Kennel-2651-Ari", phc); !ok || rehash || err != nil {
		t.Fatalf("right password: ok=%v rehash=%v err=%v", ok, rehash, err)
	}
	if ok, _, err := k.VerifyPassword("kennel-2651-ari", phc); ok || err != nil {
		t.Fatalf("wrong password: ok=%v err=%v", ok, err)
	}
	other, _ := crypto.NewKeyring(crypto.KeyFile{Current: "k1", Keys: map[string]string{"k1": key(1)}, MAC: key(8)}, fast)
	if ok, _, _ := other.VerifyPassword("Kennel-2651-Ari", phc); ok {
		t.Fatal("verified without the pepper the hash was made with")
	}
	if _, _, err := k.VerifyPassword("x", "$2a$10$notargon"); err == nil {
		t.Fatal("a non-Argon2id hash was accepted")
	}
	k.DummyVerify() // the unknown-account path does the same work; it must not panic
}

func TestNeedsRehashWhenParamsChange(t *testing.T) {
	k := keyring(t, "k1", map[string]string{"k1": key(1)})
	phc, _ := k.HashPassword("Kennel-2651-Ari")
	stronger, _ := crypto.NewKeyring(crypto.KeyFile{Current: "k1", Keys: map[string]string{"k1": key(1)}, MAC: key(9)},
		crypto.Argon2{MemoryKiB: 2048, Time: 1, Threads: 1})
	if ok, rehash, err := stronger.VerifyPassword("Kennel-2651-Ari", phc); !ok || !rehash || err != nil {
		t.Fatalf("after a parameter change: ok=%v rehash=%v err=%v; want ok and rehash", ok, rehash, err)
	}
}

func TestTokenUniqueness(t *testing.T) {
	seen := make(map[string]bool, 10_000)
	for range 10_000 {
		tok, hash := crypto.NewToken()
		if seen[tok] || len(tok) != 43 || hash != crypto.HashToken(tok) {
			t.Fatalf("token %q: duplicate, wrong length or hash", tok)
		}
		seen[tok] = true
	}
}

// TestParseKeyring: the KEYRING setting is the base64 of the keyring JSON (one line in app.env).
func TestParseKeyring(t *testing.T) {
	encode := func(f crypto.KeyFile) string {
		b, _ := json.Marshal(f)
		return base64.StdEncoding.EncodeToString(b)
	}
	k, err := crypto.ParseKeyring(encode(crypto.KeyFile{Current: "k1", Keys: map[string]string{"k1": key(1)}, MAC: key(9)}), fast)
	if err != nil {
		t.Fatalf("valid keyring: %v", err)
	}
	if _, id, _ := k.Seal([]byte("x"), nil); id != "k1" {
		t.Fatalf("seals with %q, want k1", id)
	}
	for name, s := range map[string]string{
		"current key missing": encode(crypto.KeyFile{Current: "k2", Keys: map[string]string{"k1": key(1)}, MAC: key(9)}),
		"short key":           encode(crypto.KeyFile{Current: "k1", Keys: map[string]string{"k1": base64.StdEncoding.EncodeToString([]byte("short"))}, MAC: key(9)}),
		"no MAC key":          encode(crypto.KeyFile{Current: "k1", Keys: map[string]string{"k1": key(1)}}),
		"not base64":          "{not base64}",
		"not JSON":            base64.StdEncoding.EncodeToString([]byte("nope")),
	} {
		if _, err := crypto.ParseKeyring(s, fast); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestDevKeyringIsStable(t *testing.T) {
	a, b := crypto.DevKeyring(fast), crypto.DevKeyring(fast)
	ct, id, _ := a.Seal([]byte("dev"), nil)
	if pt, err := b.Open(ct, nil, id); err != nil || string(pt) != "dev" || id != "dev" {
		t.Fatalf("a second dev keyring can't open the first one's data: %q, %v (key %q)", pt, err, id)
	}
}
