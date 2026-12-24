package auth

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newPost(path string, body io.Reader) *http.Request {
	r := httptest.NewRequest(http.MethodPost, path, body)
	r.Header.Set("Content-Type", "application/json")
	return r
}

func TestUnknownLoginAndWrongPasswordLookAlike(t *testing.T) {
	e := newTestEnv(t, DefaultParams)
	login := e.createUser()

	start := time.Now()
	e.hasher.VerifyDummy("x")
	oneHash := time.Since(start)

	cases := map[string]string{"wrong password": login, "unknown login": unique("ghost"), "invalid login": "a/b"}
	var bodies []string
	for name, l := range cases {
		start := time.Now()
		rec := e.login(l, "pas le bon", unique("ip"))
		elapsed := time.Since(start)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s: status %d", name, rec.Code)
		}
		if len(rec.Result().Cookies()) != 0 {
			t.Errorf("%s: sets a cookie", name)
		}
		if elapsed < oneHash/2 {
			t.Errorf("%s took %v, one argon2 hash takes %v", name, elapsed, oneHash)
		}
		bodies = append(bodies, rec.Body.String())
	}
	for _, b := range bodies[1:] {
		if b != bodies[0] {
			t.Errorf("bodies differ: %q vs %q", b, bodies[0])
		}
	}
	if !strings.Contains(bodies[0], `"error":"invalid"`) {
		t.Errorf("body = %q", bodies[0])
	}
}

func assertLocked(t *testing.T, rec *httptest.ResponseRecorder, wantSeconds float64) {
	t.Helper()
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status %d, want 429: %s", rec.Code, rec.Body)
	}
	m := decodeJSON(t, rec)
	if m["error"] != "locked" || m["retry_after_seconds"] != wantSeconds {
		t.Fatalf("body = %v, want locked for %vs", m, wantSeconds)
	}
}

func TestAccountLockout(t *testing.T) {
	e := newTestEnv(t, testParams)
	login := e.createUser()
	existing := e.loginToken(login)

	for i := range 5 {
		if rec := e.login(login, "faux", unique("ip")); rec.Code != http.StatusUnauthorized {
			t.Fatalf("failure %d: status %d", i+1, rec.Code)
		}
	}
	assertLocked(t, e.login(login, testPassword, unique("ip")), 60)

	if rec := e.get(whoamiPath, existing); rec.Code != http.StatusOK {
		t.Errorf("existing session during lockout: status %d", rec.Code)
	}

	e.clock.Advance(59 * time.Second)
	assertLocked(t, e.login(login, "faux", unique("ip")), 1)
	e.clock.Advance(time.Second)
	if rec := e.login(login, testPassword, unique("ip")); rec.Code != http.StatusOK {
		t.Fatalf("after window: status %d", rec.Code)
	}
}

func TestAccountLockoutDoubles(t *testing.T) {
	e := newTestEnv(t, testParams)
	login := e.createUser()
	for _, want := range []float64{60, 120, 240} {
		for range 5 {
			e.login(login, "faux", unique("ip"))
		}
		assertLocked(t, e.login(login, testPassword, unique("ip")), want)
		e.clock.Advance(time.Duration(want) * time.Second)
	}
}

func TestUnknownLoginIsLockedToo(t *testing.T) {
	e := newTestEnv(t, testParams)
	ghost := unique("ghost")
	for range 5 {
		e.login(ghost, "faux", unique("ip"))
	}
	assertLocked(t, e.login(ghost, "faux", unique("ip")), 60)
}

func TestIPThrottledIndependently(t *testing.T) {
	e := newTestEnv(t, testParams)
	login := e.createUser()
	ip := unique("ip")
	for i := range 20 {
		if rec := e.login(unique("ghost"), "faux", ip); rec.Code != http.StatusUnauthorized {
			t.Fatalf("failure %d: status %d", i+1, rec.Code)
		}
	}
	assertLocked(t, e.login(login, testPassword, ip), 300)
	if rec := e.login(login, testPassword, unique("ip")); rec.Code != http.StatusOK {
		t.Fatalf("other IP: status %d", rec.Code)
	}
}

func TestFailedLoginLogsDerivedIP(t *testing.T) {
	e := newTestEnv(t, testParams)
	login := e.createUser()
	const (
		password   = "faux-secret"
		forwarded  = "198.51.100.1, 203.0.113.9"
		derivedIP  = "203.0.113.9"
		remoteAddr = "169.254.1.1:4242"
	)
	body, _ := json.Marshal(map[string]string{"login": login, "password": password})
	r := newPost("/api/login", bytes.NewReader(body))
	r.Header.Set("X-Forwarded-For", forwarded)
	r.RemoteAddr = remoteAddr
	if rec := e.do(r); rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d", rec.Code)
	}

	line := e.logs.String()
	if strings.Contains(line, login) || strings.Contains(line, password) {
		t.Fatalf("log leaks credentials: %s", line)
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &entry); err != nil {
		t.Fatalf("log %q: %v", line, err)
	}
	want := map[string]any{
		"level":                 "WARN",
		"msg":                   msgLoginFailed,
		"reason":                errInvalid,
		"client_ip":             derivedIP,
		"forwarded_for_entries": float64(2),
		"remote_addr":           remoteAddr,
	}
	for k, v := range want {
		if entry[k] != v {
			t.Errorf("%s = %v, want %v", k, entry[k], v)
		}
	}
}

func TestBadLoginBody(t *testing.T) {
	e := newTestEnv(t, testParams)
	rec := e.do(newPost("/api/login", bytes.NewReader([]byte("{"))))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestRequireAnonymous(t *testing.T) {
	e := newTestEnv(t, testParams)
	rec := e.get(whoamiPath, "")
	if rec.Code != http.StatusUnauthorized || decodeJSON(t, rec)["error"] != "unauthorized" {
		t.Errorf("API: %d %s", rec.Code, rec.Body)
	}
	if rec := e.get(whoamiPath, "bogus-token"); rec.Code != http.StatusUnauthorized {
		t.Errorf("bogus token: %d", rec.Code)
	}
}

func TestUserInContext(t *testing.T) {
	e := newTestEnv(t, testParams)
	login := e.createUser()
	rec := e.get(whoamiPath, e.loginToken(login))
	m := decodeJSON(t, rec)
	if m["ID"] != login {
		t.Errorf("user = %v", m)
	}
}
