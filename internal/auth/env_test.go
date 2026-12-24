package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/sebastienfr/playlist/internal/config"
	"github.com/sebastienfr/playlist/internal/firestoreclient"
)

// testProject prefixes a fresh emulator project per test, so login limits
// never carry over between tests or runs.
const (
	testProject  = "playlist-auth-test"
	testPassword = "le bon mot de passe"
	whoamiPath   = "/api/whoami"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type testEnv struct {
	t      *testing.T
	client *firestore.Client
	store  *Store
	hasher *Hasher
	clock  *fakeClock
	svc    *Service
	mux    *http.ServeMux
	logs   *bytes.Buffer
}

func newTestEnv(t *testing.T, params Params) *testEnv {
	t.Helper()
	if os.Getenv(config.KeyEmulatorHost) == "" {
		t.Skipf("%s not set", config.KeyEmulatorHost)
	}
	client, err := firestoreclient.New(context.Background(), testProject+"-"+randomSuffix(), config.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	hasher, err := NewHasher(params)
	if err != nil {
		t.Fatal(err)
	}
	clock := &fakeClock{t: time.Now()}
	store := NewStore(client)
	logs := &bytes.Buffer{}
	svc := NewService(store, hasher, clock.Now, true, slog.New(slog.NewJSONHandler(logs, nil)))
	mux := http.NewServeMux()
	svc.Register(mux)
	mux.Handle("GET "+whoamiPath, svc.Require(func(w http.ResponseWriter, r *http.Request) {
		u, _ := UserFrom(r.Context())
		_ = json.NewEncoder(w).Encode(u)
	}))
	return &testEnv{t: t, client: client, store: store, hasher: hasher, clock: clock, svc: svc, mux: mux, logs: logs}
}

func unique(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

// createUser stores a new account with testPassword and returns its login.
func (e *testEnv) createUser() string {
	e.t.Helper()
	login := unique("host")
	hash, err := e.hasher.Hash(testPassword)
	if err != nil {
		e.t.Fatal(err)
	}
	if err := e.store.CreateUser(context.Background(), login, hash); err != nil {
		e.t.Fatal(err)
	}
	return login
}

func (e *testEnv) do(r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, r)
	return rec
}

func (e *testEnv) login(login, password, ip string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"login": login, "password": password})
	r := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Forwarded-For", ip)
	return e.do(r)
}

// loginToken signs in and returns the session cookie value.
func (e *testEnv) loginToken(login string) string {
	e.t.Helper()
	rec := e.login(login, testPassword, unique("ip"))
	if rec.Code != http.StatusOK {
		e.t.Fatalf("login status %d: %s", rec.Code, rec.Body)
	}
	c := sessionCookieFrom(e.t, rec)
	return c.Value
}

func (e *testEnv) get(path, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		r.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
	}
	return e.do(r)
}

func sessionCookieFrom(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookieName {
			return c
		}
	}
	t.Fatalf("no %s cookie in response", sessionCookieName)
	return nil
}

func decodeJSON(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	return m
}

// randomSuffix keeps emulator project IDs valid: lower case, short.
func randomSuffix() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
