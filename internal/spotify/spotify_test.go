package spotify

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	trackID = "4uLU6hMCjMI75M1A2tKUQC"
	host    = "seb"
	envLive = "SPOTIFY_LIVE"
)

type memoryTokens map[string]string

func (m memoryTokens) RefreshToken(_ context.Context, h string) (string, error) { return m[h], nil }
func (m memoryTokens) SaveRefreshToken(_ context.Context, h, r string) error    { m[h] = r; return nil }
func (m memoryTokens) DeleteRefreshToken(_ context.Context, h string) error     { delete(m, h); return nil }

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func redirectTo(target string) *http.Response {
	return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": {target}}, Body: http.NoBody}
}

func TestTrackID(t *testing.T) {
	c := New(Config{}, memoryTokens{})
	c.links.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case "https://spotify.link/good":
			return redirectTo("https://spotify.app.link/hop"), nil
		case "https://spotify.app.link/hop":
			return redirectTo("https://open.spotify.com/track/" + trackID + "?si=x"), nil
		case "https://spotify.link/away":
			return redirectTo("http://169.254.169.254/latest"), nil
		case "https://spotify.link/album":
			return redirectTo("https://open.spotify.com/album/" + trackID), nil
		}
		t.Errorf("reached %s", r.URL)
		return nil, errors.New("unexpected host")
	})
	for _, in := range []string{
		trackID, "spotify:track:" + trackID, "https://open.spotify.com/track/" + trackID,
		" https://open.spotify.com/intl-fr/track/" + trackID + "?si=abc ",
		"Écoute ça https://open.spotify.com/track/" + trackID, "https://spotify.link/good",
	} {
		if id, err := c.TrackID(t.Context(), in); err != nil || id != trackID {
			t.Errorf("%q: %q, %v", in, id, err)
		}
	}
	for _, in := range []string{
		"", "barbie girl", "https://open.spotify.com/album/" + trackID, "https://evil.example/track/" + trackID,
		"https://open.spotify.com.evil.example/track/" + trackID, "http://spotify.link/good",
		"https://spotify.link/away", "https://spotify.link/album", "https://spotify.link@127.0.0.1/x",
	} {
		if id, err := c.TrackID(t.Context(), in); !errors.Is(err, ErrNotTrackLink) {
			t.Errorf("%q accepted: %q, %v", in, id, err)
		}
	}
}

func fake(t *testing.T, store TokenStore, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return New(Config{ClientID: "id", ClientSecret: "secret", RedirectURI: "http://127.0.0.1/callback", AccountsURL: srv.URL, APIURL: srv.URL}, store)
}

func TestRefreshHappensOnceAndKeepsTheNewToken(t *testing.T) {
	store := memoryTokens{host: "old"}
	var calls atomic.Int32
	c := fake(t, store, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.FormValue("refresh_token") != "old" {
			t.Errorf("refreshed with %q", r.FormValue("refresh_token"))
		}
		_, _ = fmt.Fprint(w, `{"access_token":"fresh","refresh_token":"new","expires_in":3600}`)
	})
	for range 3 {
		if got, err := c.AccessToken(t.Context(), host); err != nil || got != "fresh" {
			t.Fatalf("token %q, %v", got, err)
		}
	}
	if calls.Load() != 1 || store[host] != "new" {
		t.Errorf("%d refreshes, stored %q", calls.Load(), store[host])
	}
}

func TestRevokedAccessDisconnects(t *testing.T) {
	store := memoryTokens{host: "old"}
	c := fake(t, store, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
	})
	if _, err := c.AccessToken(t.Context(), host); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("err = %v", err)
	}
	if ok, _ := c.Connected(t.Context(), host); ok {
		t.Error("still connected")
	}
}

func TestAccountOutsideTheUserListIsRefused(t *testing.T) {
	store := memoryTokens{}
	c := fake(t, store, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/me" {
			http.Error(w, "", http.StatusForbidden)
			return
		}
		_, _ = fmt.Fprint(w, `{"access_token":"a","refresh_token":"r","expires_in":3600}`)
	})
	if err := c.Connect(t.Context(), host, "code"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("err = %v", err)
	}
	if len(store) != 0 {
		t.Error("a useless token was stored")
	}
}

func TestSearchFeedsTheTrackCache(t *testing.T) {
	c := fake(t, memoryTokens{}, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/token":
			_, _ = fmt.Fprint(w, `{"access_token":"app","expires_in":3600}`)
		case "/search":
			_, _ = fmt.Fprintf(w, `{"tracks":{"items":[{"id":%q,"name":"Titre","artists":[{"name":"A"},{"name":"B"}],
				"album":{"images":[{"url":"big","width":640},{"url":"mid","width":300},{"url":"small","width":64}]}}]}}`, trackID)
		default:
			http.Error(w, "", http.StatusTooManyRequests)
		}
	})
	found, err := c.Search(t.Context(), " Titre ")
	if err != nil || len(found) != 1 {
		t.Fatalf("%v, %v", found, err)
	}
	got, err := c.Track(t.Context(), trackID)
	if err != nil || got.Title != "Titre" || got.Artist != "A, B" || got.Cover != "mid" {
		t.Errorf("%+v, %v", got, err)
	}
	if _, err := c.Track(t.Context(), strings.Repeat("a", 22)); !errors.Is(err, ErrBusy) {
		t.Errorf("rate limit: %v", err)
	}
}

func TestPlayStartsNearTheChorus(t *testing.T) {
	for duration, want := range map[int]string{200_000: `"position_ms":60000`, 0: `"position_ms":0`} {
		sent := ""
		c := fake(t, memoryTokens{"seb": "refresh"}, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/me/player/play":
				data, _ := io.ReadAll(r.Body)
				sent = string(data)
				w.WriteHeader(http.StatusNoContent)
			case "/tracks/track":
				_, _ = fmt.Fprintf(w, `{"id":"track","duration_ms":%d}`, duration)
			default:
				_, _ = w.Write([]byte(`{"access_token":"a","expires_in":3600}`))
			}
		})
		if err := c.Play(t.Context(), "seb", "device", "track"); err != nil || !strings.Contains(sent, want) {
			t.Errorf("sent %s, want %s (%v)", sent, want, err)
		}
	}
}

func TestPlayWaitsForThePlayer(t *testing.T) {
	tries := 0
	c := fake(t, memoryTokens{"seb": "refresh"}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/me/player/play" {
			_, _ = w.Write([]byte(`{"access_token":"a","expires_in":3600}`))
			return
		}
		tries++
		w.WriteHeader(http.StatusNotFound)
	})
	err := c.Play(t.Context(), "seb", "device", "track")
	if !errors.Is(err, ErrNoPlayer) || errors.Is(err, ErrTrackNotFound) || tries != 2 {
		t.Errorf("%d tries, %v", tries, err)
	}
}

func TestPlaylists(t *testing.T) {
	status, sent := http.StatusCreated, ""
	c := fake(t, memoryTokens{host: "refresh"}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/token" {
			_, _ = w.Write([]byte(`{"access_token":"a","expires_in":3600}`))
			return
		}
		data, _ := io.ReadAll(r.Body)
		sent = r.Method + " " + r.URL.Path + " " + string(data)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"id":"list"}`))
	})
	id, err := c.CreatePlaylist(t.Context(), host, "Nom")
	if want := `POST /me/playlists {"name":"Nom","public":true}`; err != nil || id != "list" || sent != want {
		t.Errorf("%q, %v, sent %s", id, err, sent)
	}
	err = c.AddToPlaylist(t.Context(), host, id, []string{"x", "y"})
	if want := `POST /playlists/list/items {"uris":["spotify:track:x","spotify:track:y"]}`; err != nil || sent != want {
		t.Errorf("%v, sent %s", err, sent)
	}
	status = http.StatusForbidden
	if _, err := c.CreatePlaylist(t.Context(), host, "Nom"); !errors.Is(err, ErrNoPermission) {
		t.Errorf("without the scope: %v", err)
	}
}

// TestLive asks the real service; run it with make test/spotify.
func TestLive(t *testing.T) {
	if os.Getenv(envLive) == "" {
		t.Skipf("%s not set", envLive)
	}
	c := New(Config{ClientID: os.Getenv("SPOTIFY_CLIENT_ID"), ClientSecret: os.Getenv("SPOTIFY_CLIENT_SECRET")}, memoryTokens{})
	track, err := c.Track(t.Context(), trackID)
	if err != nil || track.Title == "" || track.Artist == "" || track.Cover == "" || track.Duration == 0 {
		t.Errorf("lookup: %+v, %v", track, err)
	}
	t.Logf("lookup: %+v", track)
	found, err := c.Search(t.Context(), "barbie girl")
	if err != nil || len(found) == 0 {
		t.Errorf("search: %v, %v", found, err)
	}
	if _, err := c.Track(t.Context(), strings.Repeat("a", 22)); !errors.Is(err, ErrTrackNotFound) {
		t.Errorf("unknown track: %v", err)
	}
}
