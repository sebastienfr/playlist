package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSecurityHeaders(t *testing.T) {
	for _, https := range []bool{true, false} {
		rec := httptest.NewRecorder()
		SecurityHeaders(https, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			WriteJSON(w, http.StatusTeapot, map[string]bool{"ok": true})
		})).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		h := rec.Header()
		if rec.Code != http.StatusTeapot || strings.TrimSpace(rec.Body.String()) != `{"ok":true}` {
			t.Errorf("response %d %s", rec.Code, rec.Body)
		}
		if h.Get(HeaderContentType) != ContentTypeJSON || h.Get(HeaderCacheControl) != NoStore || h.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("headers %v", h)
		}
		if (h.Get("Strict-Transport-Security") != "") != https {
			t.Errorf("HSTS with https=%v: %q", https, h.Get("Strict-Transport-Security"))
		}
	}
}
