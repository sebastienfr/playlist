package api

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/sebastienfr/playlist/internal/auth"
	"github.com/sebastienfr/playlist/internal/config"
	"github.com/sebastienfr/playlist/internal/firestoreclient"
	"github.com/sebastienfr/playlist/internal/game"
	"github.com/sebastienfr/playlist/internal/httpx"
	"github.com/sebastienfr/playlist/internal/live"
	"github.com/sebastienfr/playlist/internal/lyrics"
	"github.com/sebastienfr/playlist/internal/photo"
	"github.com/sebastienfr/playlist/internal/spotify"
	"github.com/sebastienfr/playlist/internal/store"
	"github.com/sebastienfr/playlist/web"
)

const (
	testPassword = "mot de passe"
	patience     = 10 * time.Second
)

var quickParams = auth.Params{MemoryKiB: 64, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32}

// fakeSpotify knows every track and plays nothing.
type fakeSpotify struct {
	*spotify.Client
	played  chan string
	refused error
	// Once down, any use of a track is recorded in reached.
	down, reached atomic.Bool
	// playlists holds the tracks by host and name; the name is also the identifier.
	playlists   map[string][]string
	refuseSongs error
}

func (f *fakeSpotify) use() error {
	if f.down.Load() {
		f.reached.Store(true)
		return spotify.ErrBusy
	}
	return nil
}

func (f *fakeSpotify) Track(_ context.Context, id string) (game.Track, error) {
	return game.Track{ID: id, Title: "Titre " + id, Artist: "Artiste", Cover: "cover"}, f.use()
}

func (f *fakeSpotify) Search(context.Context, string) ([]game.Track, error) {
	return []game.Track{{ID: trackID(0), Title: "Trouvé"}}, nil
}

func (f *fakeSpotify) Connect(context.Context, string, string) error { return f.refused }

func (f *fakeSpotify) Play(_ context.Context, host, device, id string) error {
	if err := f.use(); err != nil {
		return err
	}
	f.played <- host + " " + device + " " + id
	return nil
}

func (f *fakeSpotify) CreatePlaylist(_ context.Context, host, name string) (string, error) {
	id := host + " " + name
	if _, made := f.playlists[id]; made {
		return "", errors.New("made twice")
	}
	f.playlists[id] = nil
	return id, nil
}

func (f *fakeSpotify) AddToPlaylist(_ context.Context, _, id string, tracks []string) error {
	if f.refuseSongs == nil {
		f.playlists[id] = append(f.playlists[id], tracks...)
	}
	return f.refuseSongs
}

// fakeLyrics sings the title, except for the songs of the first player.
type fakeLyrics struct{}

func (fakeLyrics) Find(_ context.Context, title, _ string, _ time.Duration) ([]lyrics.Line, error) {
	if title == "Titre "+trackID(0) {
		return nil, errors.New("no answer")
	}
	return []lyrics.Line{{At: 1000, Text: title}}, nil
}

type memoryTokens struct{}

func (memoryTokens) RefreshToken(context.Context, string) (string, error)   { return "", nil }
func (memoryTokens) SaveRefreshToken(context.Context, string, string) error { return nil }
func (memoryTokens) DeleteRefreshToken(context.Context, string) error       { return nil }

func trackID(n int) string { return fmt.Sprintf("%022d", n) }

type env struct {
	t       *testing.T
	db      *firestore.Client
	photos  string
	spotify *fakeSpotify
	srv     *httptest.Server
	stop    chan struct{}
}

func newEnv(t *testing.T) *env {
	t.Parallel()
	t.Helper()
	if os.Getenv(config.KeyEmulatorHost) == "" {
		t.Skipf("%s not set", config.KeyEmulatorHost)
	}
	db, err := firestoreclient.New(t.Context(), "playlist-api-"+strings.ToLower(rand.Text()[:8]), config.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	e := &env{t: t, db: db, photos: t.TempDir(), spotify: &fakeSpotify{Client: spotify.New(spotify.Config{}, memoryTokens{}), played: make(chan string, 1), playlists: map[string][]string{}}}
	e.start()
	t.Cleanup(e.halt)
	return e
}

// start serves the data already stored, as a new process would.
func (e *env) start() {
	e.t.Helper()
	logger := slog.New(slog.DiscardHandler)
	hasher, err := auth.NewHasher(quickParams)
	if err != nil {
		e.t.Fatal(err)
	}
	photos, err := photo.NewDir(e.photos)
	if err != nil {
		e.t.Fatal(err)
	}
	e.stop = make(chan struct{})
	authSvc := auth.NewService(auth.NewStore(e.db), hasher, time.Now, false, logger)
	games := store.New(e.db, time.Now)
	mux := http.NewServeMux()
	authSvc.Register(mux)
	(&API{
		Auth: authSvc, Store: games, Hub: live.NewHub(games.Watch, logger), Photos: photos, Spotify: e.spotify, Lyrics: fakeLyrics{},
		Logger: logger, JoinOrigin: "http://join.test", Stopping: e.stop,
	}).Register(mux)
	pages, err := web.Handler()
	if err != nil {
		e.t.Fatal(err)
	}
	mux.Handle("/", pages)
	e.srv = httptest.NewServer(httpx.SecurityHeaders(false, http.NewCrossOriginProtection().Handler(mux)))
}

func (e *env) halt() {
	close(e.stop)
	e.srv.Close()
}

// browser is one device with its own cookies, valid across server restarts.
type browser struct {
	e    *env
	http *http.Client
}

func (e *env) browser() *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{e: e, http: &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (b *browser) call(method, path string, body any) (int, string) {
	b.e.t.Helper()
	var payload []byte
	switch v := body.(type) {
	case nil:
	case []byte:
		payload = v
	default:
		payload, _ = json.Marshal(v)
	}
	req, err := http.NewRequest(method, b.e.srv.URL+path, bytes.NewReader(payload))
	if err != nil {
		b.e.t.Fatal(err)
	}
	res, err := b.http.Do(req)
	if err != nil {
		b.e.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	data, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(data)
}

func (b *browser) ok(method, path string, body any) string {
	b.e.t.Helper()
	status, data := b.call(method, path, body)
	if status >= http.StatusBadRequest {
		b.e.t.Fatalf("%s %s: %d %s", method, path, status, data)
	}
	return data
}

func (b *browser) refused(want int, method, path string, body any) string {
	b.e.t.Helper()
	status, data := b.call(method, path, body)
	if status != want {
		b.e.t.Fatalf("%s %s: %d %s, want %d", method, path, status, data, want)
	}
	return data
}

type m map[string]any

func (e *env) host(login string) *browser {
	e.t.Helper()
	hasher, _ := auth.NewHasher(quickParams)
	hash, err := hasher.Hash(testPassword)
	if err != nil {
		e.t.Fatal(err)
	}
	if err := auth.NewStore(e.db).CreateUser(e.t.Context(), login, hash); err != nil {
		e.t.Fatal(err)
	}
	b := e.browser()
	b.ok("POST", "/api/login", m{"login": login, "password": testPassword})
	return b
}

func (b *browser) create() string {
	b.e.t.Helper()
	var s game.Summary
	if err := json.Unmarshal([]byte(b.ok("POST", "/api/games", m{"title": "Noël"})), &s); err != nil {
		b.e.t.Fatal(err)
	}
	return "/api/games/" + s.Code
}

type stream struct {
	t      *testing.T
	events chan string
	close  context.CancelFunc
}

// watch opens the live stream; events closes with it.
func (b *browser) watch(path string) *stream {
	b.e.t.Helper()
	ctx, cancel := context.WithCancel(b.e.t.Context())
	req, _ := http.NewRequestWithContext(ctx, "GET", b.e.srv.URL+path, nil)
	res, err := b.http.Do(req)
	if err != nil {
		b.e.t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		b.e.t.Fatalf("stream %s: %d", path, res.StatusCode)
	}
	s := &stream{t: b.e.t, events: make(chan string, 200), close: cancel}
	b.e.t.Cleanup(cancel)
	go func() {
		defer close(s.events)
		defer func() { _ = res.Body.Close() }()
		lines := bufio.NewScanner(res.Body)
		lines.Buffer(nil, 1<<20)
		for lines.Scan() {
			if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				s.events <- data
			}
		}
	}()
	return s
}

// until reads views up to the first that matches.
func (s *stream) until(what string, match func(event) bool) (event, string) {
	s.t.Helper()
	limit := time.After(patience)
	for {
		select {
		case data, ok := <-s.events:
			if !ok {
				s.t.Fatalf("stream closed, waiting for %s", what)
			}
			var v event
			if err := json.Unmarshal([]byte(data), &v); err != nil {
				s.t.Fatal(err)
			}
			if match(v) {
				return v, data
			}
		case <-limit:
			s.t.Fatalf("no view with %s", what)
		}
	}
}

func inPhase(p game.Phase) func(event) bool { return func(v event) bool { return v.Phase == p } }

func smallJPEG() []byte {
	var b bytes.Buffer
	_ = jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 48, 48)), nil)
	return b.Bytes()
}

// lobby opens a session with n players whose lists are sent.
func (e *env) lobby(host *browser, n int) (string, []*browser) {
	e.t.Helper()
	path := host.create()
	host.ok("POST", path+"/host/open", m{})
	themes := e.game(path).Themes
	players := make([]*browser, n)
	for i := range players {
		players[i] = e.browser()
		players[i].ok("POST", path+"/join", m{"name": fmt.Sprintf("Joueur %d", i)})
		for j, theme := range themes {
			players[i].ok("PUT", path+"/pick", m{"theme": theme, "track": trackID(i*10 + j)})
		}
		players[i].ok("POST", path+"/submit", nil)
	}
	return path, players
}

func (e *env) game(path string) *game.Game {
	e.t.Helper()
	g, err := store.New(e.db, time.Now).Get(e.t.Context(), strings.TrimPrefix(path, "/api/games/"))
	if err != nil {
		e.t.Fatal(err)
	}
	return g
}

// forget removes a stored photo, as its expiry does.
func (e *env) forget(path, name string) {
	e.t.Helper()
	if err := os.Remove(filepath.Join(e.photos, strings.TrimPrefix(path, "/api/games/"), name)); err != nil {
		e.t.Fatal(err)
	}
}
