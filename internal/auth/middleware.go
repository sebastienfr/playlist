package auth

import (
	"context"
	"net/http"

	"github.com/sebastienfr/playlist/internal/httpx"
)

// User is the signed-in host; ID is the login.
type User struct{ ID string }

type userKey struct{}

func ContextWithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, userKey{}, u)
}

func UserFrom(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(userKey{}).(User)
	return u, ok
}

// Current returns the signed-in host, if any.
func (s *Service) Current(r *http.Request) (User, bool, error) { return s.currentUser(r) }

// Require answers anonymous calls with 401.
func (s *Service) Require(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok, err := s.currentUser(r)
		if err != nil {
			s.internalError(w, "session lookup", err)
			return
		}
		if !ok {
			httpx.WriteJSON(w, http.StatusUnauthorized, errorBody{Error: errUnauthorized})
			return
		}
		next(w, r.WithContext(ContextWithUser(r.Context(), u)))
	})
}
