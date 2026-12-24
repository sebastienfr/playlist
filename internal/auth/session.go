package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"time"
)

const (
	sessionCookieName = "session"
	sessionTTL        = 30 * 24 * time.Hour
	tokenBytes        = 32
	// maxConcurrentLogins caps concurrent argon2 hashes (64 MiB each).
	maxConcurrentLogins = 2
)

// Service authenticates hosts and resolves their sessions.
type Service struct {
	store  *Store
	hasher *Hasher
	now    func() time.Time
	secure bool
	logger *slog.Logger
	slots  chan struct{}
}

func NewService(store *Store, hasher *Hasher, now func() time.Time, secureCookies bool, logger *slog.Logger) *Service {
	return &Service{
		store:  store,
		hasher: hasher,
		now:    now,
		secure: secureCookies,
		logger: logger,
		slots:  make(chan struct{}, maxConcurrentLogins),
	}
}

func newToken() (string, error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// sessionID is the stored document ID; the raw token is never persisted.
func sessionID(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// sessionCookie is Lax, not Strict: the return from Spotify is a cross-site
// navigation that must find the host signed in.
func (s *Service) sessionCookie(token string) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(sessionTTL / time.Second),
		HttpOnly: true,
		Secure:   s.secure,
		SameSite: http.SameSiteLaxMode,
	}
}

func (s *Service) clearedSessionCookie() *http.Cookie {
	c := s.sessionCookie("")
	c.MaxAge = -1
	return c
}

func (s *Service) startSession(ctx context.Context, userID string) (string, error) {
	token, err := newToken()
	if err != nil {
		return "", err
	}
	rec := sessionRecord{UserID: userID, ExpiresAt: s.now().Add(sessionTTL)}
	if err := s.store.createSession(ctx, sessionID(token), rec); err != nil {
		return "", err
	}
	return token, nil
}

// currentUser resolves the session cookie. A missing, unknown or expired
// session is anonymous, not an error.
func (s *Service) currentUser(r *http.Request) (User, bool, error) {
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return User{}, false, nil
	}
	ctx := r.Context()
	rec, err := s.store.session(ctx, sessionID(c.Value))
	if errors.Is(err, ErrNotFound) {
		return User{}, false, nil
	}
	if err != nil {
		return User{}, false, err
	}
	if !s.now().Before(rec.ExpiresAt) {
		return User{}, false, nil
	}
	u, err := s.store.user(ctx, rec.UserID)
	if errors.Is(err, ErrNotFound) {
		return User{}, false, nil
	}
	if err != nil {
		return User{}, false, err
	}
	return User{ID: u.Login}, true, nil
}
