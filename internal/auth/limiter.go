package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

const (
	kindAccount = "account"
	kindIP      = "ip"
	// limitMemory is how long a limit document outlives its last failure or lock.
	limitMemory = 24 * time.Hour
)

// limitPolicy locks after threshold failures; each consecutive lockout doubles
// from base up to max. Failures restart from zero after each lock.
type limitPolicy struct {
	threshold int
	base      time.Duration
	max       time.Duration
}

var (
	accountPolicy = limitPolicy{threshold: 5, base: time.Minute, max: 15 * time.Minute}
	ipPolicy      = limitPolicy{threshold: 20, base: 5 * time.Minute, max: 60 * time.Minute}
)

type limitState struct {
	Failures    int       `firestore:"failures"`
	Lockouts    int       `firestore:"lockouts"`
	LockedUntil time.Time `firestore:"locked_until"`
	ExpiresAt   time.Time `firestore:"expires_at"`
}

// current drops a state whose TTL has passed; Firestore deletes it lazily.
func (s limitState) current(now time.Time) limitState {
	if !now.Before(s.ExpiresAt) {
		return limitState{}
	}
	return s
}

func (s limitState) lockedFor(now time.Time) time.Duration {
	s = s.current(now)
	if now.Before(s.LockedUntil) {
		return s.LockedUntil.Sub(now)
	}
	return 0
}

// fail records one failed attempt. Attempts during a lock are not counted.
func (p limitPolicy) fail(s limitState, now time.Time) limitState {
	s = s.current(now)
	if now.Before(s.LockedUntil) {
		return s
	}
	s.Failures++
	if s.Failures >= p.threshold {
		s.Lockouts++
		s.Failures = 0
		s.LockedUntil = now.Add(p.lockDuration(s.Lockouts))
	}
	s.ExpiresAt = later(now, s.LockedUntil).Add(limitMemory)
	return s
}

func (p limitPolicy) lockDuration(lockouts int) time.Duration {
	d := p.base
	for i := 1; i < lockouts && d < p.max; i++ {
		d *= 2
	}
	return min(d, p.max)
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func limitDocID(kind, key string) string {
	sum := sha256.Sum256([]byte(kind + ":" + key))
	return hex.EncodeToString(sum[:])
}
