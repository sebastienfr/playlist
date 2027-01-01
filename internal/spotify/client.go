// Package spotify searches tracks, connects hosts and starts playback.
package spotify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sebastienfr/playlist/internal/game"
)

const (
	defaultAccounts = "https://accounts.spotify.com"
	defaultAPI      = "https://api.spotify.com/v1"
	trackURI        = "spotify:track:"

	searchLimit   = 6
	coverWidth    = 300
	clientTimeout = 10 * time.Second
	maxErrorBody  = 2 << 10
	playRetry     = time.Second

	// Spotify does not tell where the chorus is; the first one is often around there.
	startPercent = 30
)

var (
	ErrNotConnected  = errors.New("spotify account not connected")
	ErrTrackNotFound = errors.New("spotify track not found")
	ErrNoPlayer      = errors.New("spotify player not found")
	ErrNotAllowed    = errors.New("spotify account not on the app's user list")
	ErrNoPermission  = errors.New("spotify account connected without the right to make playlists")
	ErrBusy          = errors.New("spotify asks to slow down")
)

// Config identifies the Spotify app; empty URLs mean the real service.
type Config struct {
	ClientID     string
	ClientSecret string
	RedirectURI  string
	AccountsURL  string
	APIURL       string
}

type Client struct {
	cfg    Config
	http   *http.Client
	links  *http.Client
	tokens tokens
	tracks cache[game.Track]
	found  cache[[]game.Track]
}

func New(cfg Config, store TokenStore) *Client {
	if cfg.AccountsURL == "" {
		cfg.AccountsURL = defaultAccounts
	}
	if cfg.APIURL == "" {
		cfg.APIURL = defaultAPI
	}
	return &Client{
		cfg: cfg, http: &http.Client{Timeout: clientTimeout}, links: newLinkClient(),
		tokens: tokens{store: store, hosts: map[string]token{}},
	}
}

type apiTrack struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Duration int    `json:"duration_ms"`
	Artists  []struct {
		Name string `json:"name"`
	} `json:"artists"`
	Album struct {
		Images []struct {
			URL   string `json:"url"`
			Width int    `json:"width"`
		} `json:"images"`
	} `json:"album"`
}

func (a apiTrack) track() game.Track {
	names := make([]string, 0, len(a.Artists))
	for _, artist := range a.Artists {
		names = append(names, artist.Name)
	}
	t := game.Track{ID: a.ID, Title: a.Name, Artist: strings.Join(names, ", "), Duration: a.Duration}
	// Images come from the largest to the smallest.
	for _, image := range a.Album.Images {
		if t.Cover == "" || image.Width >= coverWidth {
			t.Cover = image.URL
		}
	}
	return t
}

// Search needs no user account: it runs with the application's own token.
func (c *Client) Search(ctx context.Context, query string) ([]game.Track, error) {
	key := strings.ToLower(strings.Join(strings.Fields(query), " "))
	if tracks, ok := c.found.get(key); ok {
		return tracks, nil
	}
	var out struct {
		Tracks struct {
			Items []apiTrack `json:"items"`
		} `json:"tracks"`
	}
	params := url.Values{"q": {key}, "type": {"track"}, "limit": {strconv.Itoa(searchLimit)}}
	if err := c.getAsApp(ctx, "/search?"+params.Encode(), &out); err != nil {
		return nil, err
	}
	tracks := make([]game.Track, 0, len(out.Tracks.Items))
	for _, item := range out.Tracks.Items {
		t := item.track()
		c.tracks.put(t.ID, t)
		tracks = append(tracks, t)
	}
	c.found.put(key, tracks)
	return tracks, nil
}

// Track returns the title, artists and cover of a track.
func (c *Client) Track(ctx context.Context, id string) (game.Track, error) {
	if t, ok := c.tracks.get(id); ok {
		return t, nil
	}
	var out apiTrack
	if err := c.getAsApp(ctx, "/tracks/"+url.PathEscape(id), &out); err != nil {
		return game.Track{}, err
	}
	t := out.track()
	// Spotify may answer with a relinked track: keep the requested identifier.
	t.ID = id
	c.tracks.put(id, t)
	return t, nil
}

func (c *Client) getAsApp(ctx context.Context, path string, out any) error {
	access, err := c.appToken(ctx)
	if err != nil {
		return fmt.Errorf("app token: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.APIURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+access)
	return c.do(req, out)
}

// Play starts a track near its first chorus on one of the host's devices. Spotify
// may not know a player yet when it has just connected, hence the second try.
func (c *Client) Play(ctx context.Context, host, device, trackID string) error {
	err := c.play(ctx, host, device, trackID)
	if !errors.Is(err, ErrNoPlayer) {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(playRetry):
		return c.play(ctx, host, device, trackID)
	}
}

func (c *Client) play(ctx context.Context, host, device, trackID string) error {
	// Without its duration, the track simply starts from the beginning.
	track, _ := c.Track(ctx, trackID)
	err := c.sendAsHost(ctx, host, http.MethodPut, "/me/player/play?"+url.Values{"device_id": {device}}.Encode(), map[string]any{
		"uris": []string{trackURI + trackID}, "position_ms": track.Duration * startPercent / 100,
	}, nil)
	if hasStatus(err, http.StatusNotFound) {
		return errors.Join(ErrNoPlayer, err)
	}
	return err
}

// CreatePlaylist makes an empty playlist in the host's account. It is public, or
// its link would open for nobody else.
func (c *Client) CreatePlaylist(ctx context.Context, host, name string) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	err := c.sendAsHost(ctx, host, http.MethodPost, "/me/playlists", map[string]any{"name": name, "public": true}, &out)
	return out.ID, allowed(err)
}

// AddToPlaylist adds up to 100 tracks, more than a theme can have.
func (c *Client) AddToPlaylist(ctx context.Context, host, playlist string, trackIDs []string) error {
	uris := make([]string, 0, len(trackIDs))
	for _, id := range trackIDs {
		uris = append(uris, trackURI+id)
	}
	path := "/playlists/" + url.PathEscape(playlist) + "/items"
	return allowed(c.sendAsHost(ctx, host, http.MethodPost, path, map[string]any{"uris": uris}, nil))
}

// allowed explains the refusal met by hosts who connected before playlists existed.
func allowed(err error) error {
	if hasStatus(err, http.StatusForbidden) {
		return errors.Join(ErrNoPermission, err)
	}
	return err
}

func hasStatus(err error, status int) bool {
	var failure *apiError
	return errors.As(err, &failure) && failure.status == status
}

func (c *Client) sendAsHost(ctx context.Context, host, method, path string, in, out any) error {
	access, err := c.AccessToken(ctx, host)
	if err != nil {
		return err
	}
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.APIURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("Content-Type", "application/json")
	return c.do(req, out)
}

type apiError struct {
	status int
	path   string
	detail string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("spotify %s: %d: %s", e.path, e.status, e.detail)
}

func (c *Client) do(req *http.Request, out any) error {
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode >= http.StatusMultipleChoices {
		detail, _ := io.ReadAll(io.LimitReader(res.Body, maxErrorBody))
		failure := &apiError{status: res.StatusCode, path: req.URL.Path, detail: string(detail)}
		if res.StatusCode == http.StatusTooManyRequests {
			// The wait is unpublished: the log is the only place to learn it.
			failure.detail += " retry after " + res.Header.Get("Retry-After") + " s"
			return errors.Join(ErrBusy, failure)
		}
		if (res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusBadRequest) && strings.Contains(req.URL.Path, "/tracks/") {
			return errors.Join(ErrTrackNotFound, failure)
		}
		return failure
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}
