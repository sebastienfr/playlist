package auth

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/sebastienfr/playlist/internal/httpx"
)

const (
	errInvalid      = "invalid"
	errLocked       = "locked"
	errBadRequest   = "bad_request"
	errInternal     = "internal"
	errUnauthorized = "unauthorized"

	maxLoginBody = 4 << 10

	msgLoginFailed = "login failed"
)

var errInvalidCredentials = errors.New("invalid credentials")

type lockedError struct{ retryAfter time.Duration }

func (e lockedError) Error() string { return "login locked" }

type errorBody struct {
	Error             string `json:"error"`
	RetryAfterSeconds int    `json:"retry_after_seconds,omitempty"`
}

type hostBody struct {
	Login string `json:"login"`
}

type loginRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

// Register adds the login and logout endpoints.
func (s *Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", s.handleLogout)
}

func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxLoginBody)).Decode(&req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{Error: errBadRequest})
		return
	}
	ip := httpx.ClientIP(r)
	user, err := s.authenticate(r.Context(), req.Login, req.Password, ip)
	var locked lockedError
	switch {
	case errors.As(err, &locked):
		s.logLoginFailure(r, ip, errLocked)
		seconds := int(math.Ceil(locked.retryAfter.Seconds()))
		httpx.WriteJSON(w, http.StatusTooManyRequests, errorBody{Error: errLocked, RetryAfterSeconds: seconds})
		return
	case errors.Is(err, errInvalidCredentials):
		s.logLoginFailure(r, ip, errInvalid)
		httpx.WriteJSON(w, http.StatusUnauthorized, errorBody{Error: errInvalid})
		return
	case err != nil:
		s.internalError(w, "login", err)
		return
	}
	token, err := s.startSession(r.Context(), user.ID)
	if err != nil {
		s.internalError(w, "start session", err)
		return
	}
	http.SetCookie(w, s.sessionCookie(token))
	httpx.WriteJSON(w, http.StatusOK, hostBody{Login: user.ID})
}

func (s *Service) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		if err := s.store.deleteSession(r.Context(), sessionID(c.Value)); err != nil {
			s.internalError(w, "logout", err)
			return
		}
	}
	http.SetCookie(w, s.clearedSessionCookie())
	w.WriteHeader(http.StatusNoContent)
}

// authenticate checks the limits, the password and records failures while
// holding a slot, so a burst of parallel attempts cannot outrun a lockout.
// Unknown and invalid logins cost one hash and are throttled like real ones.
func (s *Service) authenticate(ctx context.Context, rawLogin, password, ip string) (User, error) {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return User{}, ctx.Err()
	}

	now := s.now()
	login, valid := NormalizeLogin(rawLogin)
	accountKey := login
	if !valid {
		accountKey = strings.ToLower(strings.TrimSpace(rawLogin))
	}

	ipState, err := s.store.limit(ctx, kindIP, ip)
	if err != nil {
		return User{}, err
	}
	accountState, err := s.store.limit(ctx, kindAccount, accountKey)
	if err != nil {
		return User{}, err
	}
	if wait := max(ipState.lockedFor(now), accountState.lockedFor(now)); wait > 0 {
		return User{}, lockedError{retryAfter: wait}
	}

	var rec userRecord
	found := false
	if valid {
		rec, err = s.store.user(ctx, login)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return User{}, err
		}
		found = err == nil
	}
	ok := false
	if found {
		ok = s.hasher.Verify(password, rec.PasswordHash)
	} else {
		s.hasher.VerifyDummy(password)
	}

	if !ok {
		if err := s.store.recordFailure(ctx, kindAccount, accountKey, accountPolicy, now); err != nil {
			return User{}, err
		}
		if err := s.store.recordFailure(ctx, kindIP, ip, ipPolicy, now); err != nil {
			return User{}, err
		}
		return User{}, errInvalidCredentials
	}
	if err := s.store.resetLimit(ctx, kindAccount, accountKey); err != nil {
		return User{}, err
	}
	return User{ID: rec.Login}, nil
}

// logLoginFailure records the client IP the limiter keyed on, never the login
// or the password, so the X-Forwarded-For choice can be checked in production.
func (s *Service) logLoginFailure(r *http.Request, ip, reason string) {
	s.logger.Warn(msgLoginFailed,
		slog.String("reason", reason),
		slog.String("client_ip", ip),
		slog.Int("forwarded_for_entries", httpx.ForwardedForEntries(r)),
		slog.String("remote_addr", r.RemoteAddr),
	)
}

func (s *Service) internalError(w http.ResponseWriter, op string, err error) {
	s.logger.Error(op, slog.String("error", err.Error()))
	httpx.WriteJSON(w, http.StatusInternalServerError, errorBody{Error: errInternal})
}
