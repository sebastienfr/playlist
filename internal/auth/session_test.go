package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"testing"
	"time"
)

func TestLoginSetsHashedSession(t *testing.T) {
	e := newTestEnv(t, testParams)
	login := e.createUser()

	rec := e.login(login, testPassword, unique("ip"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if got := decodeJSON(t, rec)["login"]; got != login {
		t.Errorf("login = %v", got)
	}
	c := sessionCookieFrom(t, rec)
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Domain != "" {
		t.Errorf("cookie attributes = %+v", c)
	}
	if c.MaxAge != 30*24*60*60 {
		t.Errorf("Max-Age = %d, want 30 days", c.MaxAge)
	}
	if raw, err := hex.DecodeString(c.Value); err == nil && len(raw) == 32 {
		t.Errorf("token looks hex, want base64url")
	}

	ctx := context.Background()
	sum := sha256.Sum256([]byte(c.Value))
	snap, err := e.client.Collection(sessionsCollection).Doc(hex.EncodeToString(sum[:])).Get(ctx)
	if err != nil {
		t.Fatalf("session doc by sha256(token): %v", err)
	}
	if got := snap.Data()["user_id"]; got != login {
		t.Errorf("user_id = %v, want %s", got, login)
	}
	exp, ok := snap.Data()["expires_at"].(time.Time)
	if !ok || !exp.Equal(e.clock.Now().Add(sessionTTL).Truncate(time.Microsecond)) {
		t.Errorf("expires_at = %v", snap.Data()["expires_at"])
	}
	if raw, _ := e.client.Collection(sessionsCollection).Doc(c.Value).Get(ctx); raw != nil && raw.Exists() {
		t.Error("raw token must never be a document id")
	}

	if rec := e.get(whoamiPath, c.Value); rec.Code != http.StatusOK {
		t.Fatalf("whoami status %d", rec.Code)
	}
}

func TestExpiredSessionIsAnonymous(t *testing.T) {
	e := newTestEnv(t, testParams)
	login := e.createUser()
	token := e.loginToken(login)

	e.clock.Advance(sessionTTL - time.Second)
	if rec := e.get(whoamiPath, token); rec.Code != http.StatusOK {
		t.Fatalf("before expiry: status %d", rec.Code)
	}
	e.clock.Advance(time.Second)
	if rec := e.get(whoamiPath, token); rec.Code != http.StatusUnauthorized {
		t.Fatalf("after expiry: API status %d, want 401", rec.Code)
	}
}

func TestLogoutDeletesSession(t *testing.T) {
	e := newTestEnv(t, testParams)
	login := e.createUser()
	token := e.loginToken(login)

	r := newPost("/api/logout", nil)
	r.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
	rec := e.do(r)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout %d %s", rec.Code, rec.Body)
	}
	if c := sessionCookieFrom(t, rec); c.MaxAge >= 0 || c.Value != "" {
		t.Errorf("cookie not cleared: %+v", c)
	}
	sum := sha256.Sum256([]byte(token))
	snap, _ := e.client.Collection(sessionsCollection).Doc(hex.EncodeToString(sum[:])).Get(context.Background())
	if snap != nil && snap.Exists() {
		t.Error("session document still exists")
	}
	if rec := e.get(whoamiPath, token); rec.Code != http.StatusUnauthorized {
		t.Errorf("old token status %d, want 401", rec.Code)
	}
}
