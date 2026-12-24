// Package auth handles accounts, password hashing, sessions and login throttling.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Params are the argon2id cost parameters.
type Params struct {
	Time      uint32
	MemoryKiB uint32
	Threads   uint8
	SaltLen   uint32
	KeyLen    uint32
}

// DefaultParams: t=3, m=64 MiB, p=4, 16-byte salt, 32-byte key.
var DefaultParams = Params{Time: 3, MemoryKiB: 64 * 1024, Threads: 4, SaltLen: 16, KeyLen: 32}

const (
	phcAlgorithm  = "argon2id"
	phcSeparator  = "$"
	phcPartsCount = 6
	phcFormat     = "$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s"
	dummyPassword = "zebre-dummy-password"
	// dummyHash is dummyPassword hashed with DefaultParams.
	dummyHash = "$argon2id$v=19$m=65536,t=3,p=4$8fzBbZ+mfydbOy0sedXtGw$uP0VKfK7ozcezw5RztEhkoo725j0RyITmDU3YIZQ76Y"
)

var b64 = base64.RawStdEncoding

var loginPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// NormalizeLogin lowercases and trims a login and reports whether it is a
// valid account identifier (also usable as a Firestore document ID).
func NormalizeLogin(s string) (string, bool) {
	login := strings.ToLower(strings.TrimSpace(s))
	if !loginPattern.MatchString(login) {
		return "", false
	}
	return login, true
}

// Hasher hashes and verifies passwords as PHC argon2id strings.
type Hasher struct {
	params Params
}

func NewHasher(p Params) (*Hasher, error) {
	return &Hasher{params: p}, nil
}

func (h *Hasher) Hash(password string) (string, error) {
	salt := make([]byte, h.params.SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	p := h.params
	key := argon2.IDKey([]byte(password), salt, p.Time, p.MemoryKiB, p.Threads, p.KeyLen)
	return fmt.Sprintf(phcFormat, argon2.Version, p.MemoryKiB, p.Time, p.Threads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// Verify reports whether password matches the encoded hash, using the
// parameters stored in it.
func (h *Hasher) Verify(password, encoded string) bool {
	p, salt, key, err := parsePHC(encoded)
	if err != nil {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, p.Time, p.MemoryKiB, p.Threads, uint32(len(key)))
	return subtle.ConstantTimeCompare(got, key) == 1
}

// VerifyDummy burns one hash so an unknown login costs as much as a known one.
func (h *Hasher) VerifyDummy(password string) {
	h.Verify(password, dummyHash)
}

var errBadHash = errors.New("malformed argon2id hash")

func parsePHC(encoded string) (Params, []byte, []byte, error) {
	parts := strings.Split(encoded, phcSeparator)
	if len(parts) != phcPartsCount || parts[1] != phcAlgorithm {
		return Params{}, nil, nil, errBadHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return Params{}, nil, nil, errBadHash
	}
	var p Params
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.MemoryKiB, &p.Time, &p.Threads); err != nil {
		return Params{}, nil, nil, errBadHash
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return Params{}, nil, nil, errBadHash
	}
	key, err := b64.DecodeString(parts[5])
	if err != nil || len(key) == 0 {
		return Params{}, nil, nil, errBadHash
	}
	if p.Time == 0 || p.MemoryKiB == 0 || p.Threads == 0 {
		return Params{}, nil, nil, errBadHash
	}
	return p, salt, key, nil
}
