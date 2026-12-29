package httpx

import (
	"net/http"
	"time"
)

// LimitBody drops a request whose body takes longer than timeout to arrive. The
// deadline stays after the handler, since the server still reads what is left of
// the body before it answers; the server resets it for the next request.
func LimitBody(timeout time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength != 0 {
			_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(timeout))
		}
		next.ServeHTTP(w, r)
	})
}
