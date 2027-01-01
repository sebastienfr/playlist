// Package api exposes the game over HTTP: hosts act on their own sessions,
// players on their own seat, and both follow the session live.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/sebastienfr/playlist/internal/auth"
	"github.com/sebastienfr/playlist/internal/game"
	"github.com/sebastienfr/playlist/internal/httpx"
	"github.com/sebastienfr/playlist/internal/live"
	"github.com/sebastienfr/playlist/internal/lyrics"
	"github.com/sebastienfr/playlist/internal/photo"
	"github.com/sebastienfr/playlist/internal/spotify"
	"github.com/sebastienfr/playlist/internal/store"
)

const (
	maxBody      = 8 << 10
	maxJoinBody  = 2 * photo.MaxBytes
	paramCode    = "code"
	joinPath     = "/j/"
	maxQueryRune = 100
	// maxUploads bounds the memory taken by photos on their way in, about 1 MiB each.
	maxUploads = 64
)

const (
	msgBadRequest    = "Demande invalide."
	msgNoSession     = "Cette session n'existe pas."
	msgGuessing      = "Trop de codes inconnus essayés. Attends 10 minutes."
	msgNoSeat        = "Rejoins d'abord la partie."
	msgInternal      = "Le serveur a eu un souci. Réessaie."
	msgBadPhoto      = "Photo illisible, reprends-la."
	msgCrowded       = "Trop d'envois en même temps. Réessaie dans un instant."
	msgBadLink       = "Ce lien n'est pas celui d'un morceau Spotify."
	msgTrackNotFound = "Spotify ne trouve pas ce morceau."
	msgSpotifyBusy   = "Spotify est en pause, parfois pour des heures."
	msgSpotifyDown   = "Spotify ne répond pas. Réessaie."
	msgNotConnected  = "Compte Spotify non connecté."
	msgNoPermission  = "Reconnecte Spotify pour autoriser les playlists."
	msgNoPlayer      = "Spotify ne trouve pas le lecteur de cette page. Recharge-la."
	msgNoMusic       = "Ce titre n'a pas de musique : lance-le toi-même."
	msgNoQuery       = "Tape un titre ou un artiste."
)

// Spotify is what the game needs from the music service.
type Spotify interface {
	Search(ctx context.Context, query string) ([]game.Track, error)
	Track(ctx context.Context, id string) (game.Track, error)
	TrackID(ctx context.Context, input string) (string, error)
	LoginURL(state string) string
	Connect(ctx context.Context, host, code string) error
	Connected(ctx context.Context, host string) (bool, error)
	Disconnect(ctx context.Context, host string) error
	AccessToken(ctx context.Context, host string) (string, error)
	Play(ctx context.Context, host, device, trackID string) error
	CreatePlaylist(ctx context.Context, host, name string) (string, error)
	AddToPlaylist(ctx context.Context, host, playlist string, trackIDs []string) error
}

// Lyrics finds the timed lines of a song, none when they are unknown.
type Lyrics interface {
	Find(ctx context.Context, title, artist string, duration time.Duration) ([]lyrics.Line, error)
}

type API struct {
	Auth    *auth.Service
	Store   *store.Store
	Hub     *live.Hub
	Photos  photo.Store
	Spotify Spotify
	Lyrics  Lyrics
	Logger  *slog.Logger
	// JoinOrigin is the address phones use.
	JoinOrigin    string
	SecureCookies bool
	// Stopping closes the live streams, so that the server can shut down.
	Stopping <-chan struct{}
	uploads  chan struct{}
	guesses  guesses
	// playlists makes them one evening at a time: two pages would make them twice.
	playlists sync.Mutex
}

func (a *API) Register(mux *http.ServeMux) {
	a.uploads = make(chan struct{}, maxUploads)
	host := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, a.Auth.Require(h)) }
	host("GET /api/host", a.handleHost)
	host("POST /api/games", a.handleCreate)
	host("DELETE /api/games/{code}", a.handleDelete)
	host("GET /api/games/{code}/recap", a.handleRecap)
	host("GET /api/games/{code}/shots.zip", a.handleAlbum)
	host("POST /api/games/{code}/playlists", a.handlePlaylists)
	host("GET /api/games/{code}/lyrics", a.handleLyrics)
	host("POST /api/games/{code}/host/{action}", a.handleHostAction)
	host("GET /api/spotify/login", a.handleSpotifyLogin)
	host("GET /api/spotify/token", a.handleSpotifyToken)
	host("DELETE /api/spotify", a.handleSpotifyDisconnect)
	mux.HandleFunc("GET "+CallbackPath, a.handleSpotifyCallback)

	player := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, a.guarded(h)) }
	player("GET /api/games/{code}", a.handleCheck)
	player("GET /api/games/{code}/events", a.handleEvents)
	player("GET /api/games/{code}/photos/{name}", a.handlePhoto)
	player("POST /api/games/{code}/join", a.handleJoin)
	player("POST /api/games/{code}/seat", a.handleSeatRequest)
	player("PUT /api/games/{code}/photo", a.handleRetakePhoto)
	player("POST /api/games/{code}/shots", a.handleShot)
	player("GET /api/games/{code}/search", a.handleSearch)
	player("PUT /api/games/{code}/pick", a.handlePick)
	player("POST /api/games/{code}/submit", a.asPlayer((*game.Game).Submit))
	player("POST /api/games/{code}/reopen", a.asPlayer((*game.Game).Reopen))
	player("POST /api/games/{code}/vote", a.handleVote)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, msgBadRequest)
	})
}

type errorBody struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, message string) {
	httpx.WriteJSON(w, status, errorBody{Error: message})
}

// fail answers with the reason a person can act on, and logs the others.
func (a *API) fail(w http.ResponseWriter, r *http.Request, err error) {
	var refusal game.Refusal
	switch {
	case errors.As(err, &refusal):
		writeError(w, http.StatusConflict, refusal.Error())
	case errors.Is(err, store.ErrNotFound):
		a.guesses.add(addressOf(r), codeOf(r), time.Now())
		writeError(w, http.StatusNotFound, msgNoSession)
	case errors.Is(err, errNoSeat):
		writeError(w, http.StatusForbidden, msgNoSeat)
	case errors.Is(err, errCrowded):
		writeError(w, http.StatusServiceUnavailable, msgCrowded)
	case errors.Is(err, photo.ErrInvalid):
		writeError(w, http.StatusBadRequest, msgBadPhoto)
	case errors.Is(err, photo.ErrNotFound):
		w.WriteHeader(http.StatusNotFound)
	case errors.Is(err, spotify.ErrNotTrackLink):
		writeError(w, http.StatusBadRequest, msgBadLink)
	case errors.Is(err, spotify.ErrTrackNotFound):
		writeError(w, http.StatusBadRequest, msgTrackNotFound)
	case errors.Is(err, spotify.ErrNotConnected):
		writeError(w, http.StatusConflict, msgNotConnected)
	case errors.Is(err, spotify.ErrNoPermission):
		writeError(w, http.StatusConflict, msgNoPermission)
	case errors.Is(err, spotify.ErrNoPlayer):
		writeError(w, http.StatusConflict, msgNoPlayer)
	case errors.Is(err, spotify.ErrBusy):
		a.log(r, err)
		writeError(w, http.StatusServiceUnavailable, msgSpotifyBusy)
	default:
		a.log(r, err)
		writeError(w, http.StatusInternalServerError, msgInternal)
	}
}

// failSpotify is fail for calls whose unknown errors come from Spotify.
func (a *API) failSpotify(w http.ResponseWriter, r *http.Request, err error) {
	var refusal game.Refusal
	if errors.As(err, &refusal) {
		a.fail(w, r, err)
		return
	}
	for _, known := range []error{spotify.ErrNotTrackLink, spotify.ErrTrackNotFound, spotify.ErrNotConnected, spotify.ErrNoPermission, spotify.ErrNoPlayer, spotify.ErrBusy} {
		if errors.Is(err, known) {
			a.fail(w, r, err)
			return
		}
	}
	a.log(r, err)
	writeError(w, http.StatusBadGateway, msgSpotifyDown)
}

func (a *API) log(r *http.Request, err error) {
	if r.Context().Err() != nil {
		return
	}
	a.Logger.Error("request failed", slog.String("route", r.Pattern), slog.String("error", err.Error()))
}

func done(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

func codeOf(r *http.Request) string { return strings.ToUpper(r.PathValue(paramCode)) }

// startUpload takes a place among the photos being received, or refuses.
func (a *API) startUpload() bool {
	select {
	case a.uploads <- struct{}{}:
		return true
	default:
		return false
	}
}

func (a *API) endUpload() { <-a.uploads }

func decode(w http.ResponseWriter, r *http.Request, limit int64, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, msgBadRequest)
		return false
	}
	return true
}
