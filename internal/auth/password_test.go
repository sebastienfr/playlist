package auth

import (
	"strings"
	"testing"
)

var testParams = Params{Time: 1, MemoryKiB: 64, Threads: 1, SaltLen: 16, KeyLen: 32}

func TestDefaultParamsPHCPrefix(t *testing.T) {
	h, err := NewHasher(DefaultParams)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := h.Hash("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "$argon2id$v=19$m=65536,t=3,p=4$"
	if !strings.HasPrefix(encoded, prefix) {
		t.Fatalf("hash %q lacks prefix %q", encoded, prefix)
	}
	if parts := strings.Split(encoded, "$"); len(parts) != 6 {
		t.Fatalf("hash has %d parts, want 6", len(parts))
	}
}

func TestHashAndVerify(t *testing.T) {
	h, err := NewHasher(testParams)
	if err != nil {
		t.Fatal(err)
	}
	a, err := h.Hash("secret")
	if err != nil {
		t.Fatal(err)
	}
	b, err := h.Hash("secret")
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Error("two hashes of the same password must use different salts")
	}
	if !h.Verify("secret", a) {
		t.Error("correct password rejected")
	}
	if h.Verify("Secret", a) {
		t.Error("wrong password accepted")
	}
	for _, bad := range []string{"", "plain", "$argon2i$v=19$m=64,t=1,p=1$c2FsdA$aGFzaA", "$argon2id$v=19$m=x,t=1,p=1$c2FsdA$aGFzaA"} {
		if h.Verify("secret", bad) {
			t.Errorf("malformed hash %q accepted", bad)
		}
	}
}

func TestVerifyUsesStoredParams(t *testing.T) {
	cheap, err := NewHasher(testParams)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := cheap.Hash("secret")
	if err != nil {
		t.Fatal(err)
	}
	other, err := NewHasher(Params{Time: 2, MemoryKiB: 128, Threads: 2, SaltLen: 16, KeyLen: 32})
	if err != nil {
		t.Fatal(err)
	}
	if !other.Verify("secret", encoded) {
		t.Error("verify must read parameters from the encoded hash")
	}
}

func TestDummyHashMatchesDefaultParams(t *testing.T) {
	p, salt, key, err := parsePHC(dummyHash)
	if err != nil {
		t.Fatal(err)
	}
	p.SaltLen, p.KeyLen = uint32(len(salt)), uint32(len(key))
	if p != DefaultParams {
		t.Errorf("dummy hash params = %+v, want %+v", p, DefaultParams)
	}
	h, err := NewHasher(testParams)
	if err != nil {
		t.Fatal(err)
	}
	if !h.Verify(dummyPassword, dummyHash) {
		t.Error("dummy hash must be a real hash of dummyPassword, so VerifyDummy computes one full hash")
	}
}

func TestNormalizeLogin(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"Ninie", "ninie", true},
		{"  zebre ", "zebre", true},
		{"le.zebre-1_x", "le.zebre-1_x", true},
		{"", "", false},
		{".", "", false},
		{"..", "", false},
		{"__name__", "", false},
		{"a/b", "", false},
		{"é", "", false},
		{strings.Repeat("a", 65), "", false},
	}
	for _, tt := range tests {
		got, ok := NormalizeLogin(tt.in)
		if ok != tt.ok || got != tt.want {
			t.Errorf("NormalizeLogin(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}
