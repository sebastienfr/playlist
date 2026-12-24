package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 1, 21, 0, 0, 0, time.UTC)

func failN(p limitPolicy, s limitState, n int, now time.Time) limitState {
	for range n {
		s = p.fail(s, now)
	}
	return s
}

func TestAccountLocksAfterFiveFailures(t *testing.T) {
	s := failN(accountPolicy, limitState{}, 4, t0)
	if d := s.lockedFor(t0); d != 0 {
		t.Fatalf("locked after 4 failures for %v", d)
	}
	s = accountPolicy.fail(s, t0)
	if d := s.lockedFor(t0); d != time.Minute {
		t.Fatalf("lock after 5 failures = %v, want 1m", d)
	}
}

func TestFailuresDuringLockDoNotCountOrExtend(t *testing.T) {
	s := failN(accountPolicy, limitState{}, 5, t0)
	during := t0.Add(30 * time.Second)
	after := failN(accountPolicy, s, 10, during)
	if after != s {
		t.Fatalf("state changed during lock: %+v -> %+v", s, after)
	}
	if d := after.lockedFor(t0.Add(time.Minute)); d != 0 {
		t.Fatalf("still locked after window: %v", d)
	}
}

func TestLockoutDoublesAndCaps(t *testing.T) {
	tests := []struct {
		policy limitPolicy
		want   []time.Duration
	}{
		{accountPolicy, []time.Duration{1, 2, 4, 8, 15, 15}},
		{ipPolicy, []time.Duration{5, 10, 20, 40, 60, 60}},
	}
	for _, tt := range tests {
		s := limitState{}
		now := t0
		for i, wantMin := range tt.want {
			s = failN(tt.policy, s, tt.policy.threshold, now)
			got := s.lockedFor(now)
			if got != wantMin*time.Minute {
				t.Fatalf("threshold %d lockout #%d = %v, want %v", tt.policy.threshold, i+1, got, wantMin*time.Minute)
			}
			now = now.Add(got)
		}
	}
}

func TestStaleStateIsForgotten(t *testing.T) {
	s := failN(accountPolicy, limitState{}, 5, t0)
	s = failN(accountPolicy, s, 5, t0.Add(time.Minute))
	later := s.ExpiresAt.Add(time.Second)
	s = failN(accountPolicy, s, 5, later)
	if d := s.lockedFor(later); d != time.Minute {
		t.Fatalf("lock after expiry = %v, want a fresh 1m", d)
	}
}

func TestLimitDocIDHashesKindAndKey(t *testing.T) {
	a := limitDocID(kindAccount, "ninie")
	if a == limitDocID(kindIP, "ninie") {
		t.Error("kinds must not collide")
	}
	if len(a) != 64 {
		t.Errorf("doc id %q is not a hex sha256", a)
	}
	sum := sha256.Sum256([]byte("account:ninie"))
	if want := hex.EncodeToString(sum[:]); a != want {
		t.Errorf("doc id = %q, want %q", a, want)
	}
}
