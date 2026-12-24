package auth

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func TestCreateUserRefusesOverwrite(t *testing.T) {
	e := newTestEnv(t, testParams)
	login := e.createUser()
	err := e.store.CreateUser(context.Background(), login, "x")
	if !errors.Is(err, ErrExists) {
		t.Fatalf("second create: %v, want ErrExists", err)
	}
	u, err := e.store.user(context.Background(), login)
	if err != nil {
		t.Fatal(err)
	}
	if u.PasswordHash == "x" || u.Login != login {
		t.Errorf("user overwritten: %+v", u)
	}
}

func TestSetPasswordRevokesSessions(t *testing.T) {
	e := newTestEnv(t, testParams)
	login := e.createUser()
	other := e.createUser()
	first, second := e.loginToken(login), e.loginToken(login)
	otherToken := e.loginToken(other)

	hash, err := e.hasher.Hash("nouveau")
	if err != nil {
		t.Fatal(err)
	}
	revoked, err := e.store.SetPassword(context.Background(), login, hash)
	if err != nil {
		t.Fatal(err)
	}
	if revoked != 2 {
		t.Errorf("revoked %d sessions, want 2", revoked)
	}
	for _, tok := range []string{first, second} {
		if rec := e.get(whoamiPath, tok); rec.Code != http.StatusUnauthorized {
			t.Errorf("old token status %d, want 401", rec.Code)
		}
	}
	if rec := e.get(whoamiPath, otherToken); rec.Code != http.StatusOK {
		t.Errorf("other user's session status %d, want 200", rec.Code)
	}
	if rec := e.login(login, testPassword, unique("ip")); rec.Code != http.StatusUnauthorized {
		t.Errorf("old password status %d", rec.Code)
	}
	if rec := e.login(login, "nouveau", unique("ip")); rec.Code != http.StatusOK {
		t.Errorf("new password status %d", rec.Code)
	}
}

func TestSetPasswordUnknownUser(t *testing.T) {
	e := newTestEnv(t, testParams)
	if _, err := e.store.SetPassword(context.Background(), unique("ghost"), "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}
