package httpx

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const (
	testBodyTimeout = 200 * time.Millisecond
	testPatience    = 5 * time.Second
)

func startLimited(t *testing.T) net.Conn {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/read", func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.ReadAll(r.Body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
		}
	})
	mux.HandleFunc("/ignore", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("/stream", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			w.WriteHeader(http.StatusTeapot)
		case <-time.After(3 * testBodyTimeout):
		}
	})
	srv := httptest.NewUnstartedServer(LimitBody(testBodyTimeout, mux))
	srv.Config.IdleTimeout = testPatience
	srv.Start()
	t.Cleanup(srv.Close)
	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(testPatience))
	return conn
}

func TestLimitBodyDropsUnfinishedBody(t *testing.T) {
	for _, path := range []string{"/read", "/ignore"} {
		conn := startLimited(t)
		_, _ = fmt.Fprintf(conn, "POST %s HTTP/1.1\r\nHost: x\r\nContent-Length: 100\r\n\r\n{", path)
		if _, err := io.ReadAll(conn); err != nil {
			t.Errorf("%s: connection still held: %v", path, err)
		}
	}
}

func TestLimitBodyLeavesOtherRequestsAlone(t *testing.T) {
	conn := startLimited(t)
	answers := bufio.NewReader(conn)
	for _, request := range []string{
		"POST /read HTTP/1.1\r\nHost: x\r\nContent-Length: 2\r\n\r\n{}",
		"GET /stream HTTP/1.1\r\nHost: x\r\n\r\n",
	} {
		// Longer than the limit: it must not reach the next request.
		time.Sleep(2 * testBodyTimeout)
		_, _ = io.WriteString(conn, request)
		res, err := http.ReadResponse(answers, nil)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Errorf("%.12s: status %d", request, res.StatusCode)
		}
	}
}
