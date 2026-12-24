package httpx

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAccessLogRecordsPatternNotPath(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /media/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	AccessLog(logger, mux).ServeHTTP(httptest.NewRecorder(),
		httptest.NewRequest(http.MethodGet, "/media/secret-item-id?x=private", nil))

	line := buf.String()
	if strings.Contains(line, "secret-item-id") || strings.Contains(line, "private") {
		t.Fatalf("access log leaks the request path: %s", line)
	}
	for _, want := range []string{`"route":"GET /media/{id}"`, `"status":404`, `"method":"GET"`} {
		if !strings.Contains(line, want) {
			t.Errorf("access log %s missing %s", line, want)
		}
	}
}
