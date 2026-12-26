package api

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	mathrand "math/rand/v2"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sebastienfr/playlist/internal/auth"
	"github.com/sebastienfr/playlist/internal/game"
	"github.com/sebastienfr/playlist/internal/httpx"
	"github.com/sebastienfr/playlist/internal/lyrics"
	"github.com/sebastienfr/playlist/internal/spotify"
	"github.com/sebastienfr/playlist/internal/store"
)

const (
	// CallbackPath is registered in the Spotify app.
	CallbackPath = "/callback"

	actionConfigure = "configure"
	actionTheme     = "theme"
	actionForget    = "forget"
	actionOpen      = "open"
	actionSetup     = "setup"
	actionStart     = "start"
	actionReveal    = "reveal"
	actionSkip      = "skip"
	actionNext      = "next"
	actionFinish    = "finish"
	actionRemove    = "remove"
	actionAside     = "aside"
	actionBack      = "back"
	actionSeat      = "seat"
	actionPlay      = "play"
	actionClock     = "clock"

	stateCookie     = "spotify_state"
	stateMaxAge     = 10 * 60
	stateSeparator  = "."
	hostPage        = "/hote"
	tvPage          = "/ecran/"
	spotifyParam    = "spotify"
	spotifyRefused  = "refus"
	spotifyExpired  = "expire"
	spotifyNotUser  = "compte"
	spotifyFailed   = "erreur"
	paramReturnGame = "game"
)

func hostOf(r *http.Request) string {
	u, _ := auth.UserFrom(r.Context())
	return u.ID
}

// ownGame hides other hosts' sessions behind the same answer as unknown ones.
func (a *API) ownGame(r *http.Request) (*game.Game, error) {
	g, err := a.Store.Get(r.Context(), codeOf(r))
	if err != nil {
		return nil, err
	}
	if g.Host != hostOf(r) {
		return nil, store.ErrNotFound
	}
	return g, nil
}

func (a *API) handleHost(w http.ResponseWriter, r *http.Request) {
	games, err := a.Store.ListByHost(r.Context(), hostOf(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	connected, err := a.Spotify.Connected(r.Context(), hostOf(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	sessions := make([]game.Summary, 0, len(games))
	for _, g := range games {
		sessions = append(sessions, g.Summary())
	}
	httpx.WriteJSON(w, http.StatusOK, struct {
		Login    string         `json:"login"`
		Spotify  bool           `json:"spotify"`
		Sessions []game.Summary `json:"sessions"`
	}{hostOf(r), connected, sessions})
}

func (a *API) handleCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title string `json:"title"`
	}
	if !decode(w, r, maxBody, &in) {
		return
	}
	g, err := a.Store.Create(r.Context(), hostOf(r), in.Title)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, g.Summary())
}

func (a *API) handleDelete(w http.ResponseWriter, r *http.Request) {
	g, err := a.ownGame(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	// Photos go first: once the session is gone, nobody could retry.
	if err := a.Photos.DeleteAll(r.Context(), g.Code); err != nil {
		a.fail(w, r, err)
		return
	}
	if err := a.Store.Delete(r.Context(), g.Code); err != nil {
		a.fail(w, r, err)
		return
	}
	done(w)
}

func (a *API) handleRecap(w http.ResponseWriter, r *http.Request) {
	g, err := a.ownGame(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, g.Recap())
}

type hostRequest struct {
	Themes  []string  `json:"themes"`
	Length  int       `json:"length"`
	Mode    game.Mode `json:"mode"`
	Theme   string    `json:"theme"`
	Player  string    `json:"player"`
	Accept  bool      `json:"accept"`
	Round   int       `json:"round"`
	Device  string    `json:"device"`
	Running bool      `json:"running"`
}

func (a *API) handleHostAction(w http.ResponseWriter, r *http.Request) {
	var in hostRequest
	if !decode(w, r, maxBody, &in) {
		return
	}
	action := r.PathValue("action")
	if action == actionPlay {
		a.play(w, r, in.Device)
		return
	}
	apply := hostAction(action, in, time.Now())
	if apply == nil {
		writeError(w, http.StatusNotFound, msgBadRequest)
		return
	}
	host, dropped := hostOf(r), ""
	err := a.Store.Update(r.Context(), codeOf(r), func(g *game.Game) error {
		if g.Host != host {
			return store.ErrNotFound
		}
		if p := g.Player(in.Player); p != nil && action == actionRemove {
			dropped = p.Photo
		}
		return apply(g)
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.dropPhoto(r, dropped)
	switch action {
	case actionTheme:
		err = a.Store.KeepTheme(r.Context(), host, game.CleanTheme(in.Theme))
	case actionForget:
		err = a.Store.ForgetTheme(r.Context(), host, in.Theme)
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	done(w)
}

func hostAction(name string, in hostRequest, now time.Time) func(*game.Game) error {
	// Checking the round makes a double click harmless.
	during := func(act func(*game.Game) error) func(*game.Game) error {
		return func(g *game.Game) error {
			if in.Round != g.Current {
				return game.ErrNoRound
			}
			return act(g)
		}
	}
	switch name {
	case actionConfigure:
		return func(g *game.Game) error { return g.Configure(in.Themes, in.Length, in.Mode) }
	case actionForget:
		return func(g *game.Game) error { return g.ForgetTheme(in.Theme) }
	case actionTheme:
		return func(g *game.Game) error { return g.AddTheme(in.Theme) }
	case actionOpen:
		return (*game.Game).Open
	case actionSetup:
		return (*game.Game).BackToSetup
	case actionStart:
		return func(g *game.Game) error { return g.Start(newRand()) }
	case actionClock:
		return during(func(g *game.Game) error { return g.RunClock(in.Running, now) })
	case actionReveal:
		return during((*game.Game).Reveal)
	case actionSkip:
		return during((*game.Game).Skip)
	case actionNext:
		return during((*game.Game).Next)
	case actionFinish:
		return (*game.Game).Finish
	case actionRemove:
		return func(g *game.Game) error { return g.Remove(in.Player) }
	case actionAside:
		return func(g *game.Game) error { return g.SetAside(in.Player) }
	case actionBack:
		return func(g *game.Game) error { return g.BringBack(in.Player) }
	case actionSeat:
		return func(g *game.Game) error { return g.AnswerSeat(in.Player, in.Accept) }
	}
	return nil
}

// newRand cannot be predicted by a player who knows the time of the draw.
func newRand() *mathrand.Rand {
	var seed [32]byte
	_, _ = rand.Read(seed[:])
	return mathrand.New(mathrand.NewChaCha8(seed))
}

func (a *API) play(w http.ResponseWriter, r *http.Request, device string) {
	g, err := a.ownGame(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if g.Phase != game.PhaseRound && g.Phase != game.PhaseReveal {
		a.fail(w, r, game.ErrNoRound)
		return
	}
	track := g.Deck[g.Current].Track
	if track.Typed() {
		writeError(w, http.StatusConflict, msgNoMusic)
		return
	}
	if err := a.Spotify.Play(r.Context(), g.Host, device, track.ID); err != nil {
		a.failSpotify(w, r, err)
		return
	}
	done(w)
}

// handleLyrics gives the TV the lines of the current song. The game goes on
// without them, so a failure only gives none.
func (a *API) handleLyrics(w http.ResponseWriter, r *http.Request) {
	g, err := a.ownGame(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if g.Phase != game.PhaseRound {
		a.fail(w, r, game.ErrNoRound)
		return
	}
	var lines []lyrics.Line
	if track := g.Deck[g.Current].Track; !track.Typed() {
		if lines, err = a.lyricsOf(r, track.ID); err != nil {
			a.log(r, err)
		}
	}
	if lines == nil {
		lines = []lyrics.Line{}
	}
	httpx.WriteJSON(w, http.StatusOK, lines)
}

func (a *API) lyricsOf(r *http.Request, trackID string) ([]lyrics.Line, error) {
	track, err := a.Spotify.Track(r.Context(), trackID)
	if err != nil {
		return nil, err
	}
	return a.Lyrics.Find(r.Context(), track.Title, track.Artist, time.Duration(track.Duration)*time.Millisecond)
}

func (a *API) handleSpotifyLogin(w http.ResponseWriter, r *http.Request) {
	state := rand.Text()
	http.SetCookie(w, &http.Cookie{
		Name: stateCookie, Value: state + stateSeparator + strings.ToUpper(r.URL.Query().Get(paramReturnGame)), Path: CallbackPath,
		MaxAge: stateMaxAge, HttpOnly: true, Secure: a.SecureCookies, SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, a.Spotify.LoginURL(state), http.StatusSeeOther)
}

func (a *API) handleSpotifyCallback(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	var state, code string
	if c, err := r.Cookie(stateCookie); err == nil {
		state, code, _ = strings.Cut(c.Value, stateSeparator)
	}
	http.SetCookie(w, &http.Cookie{Name: stateCookie, Path: CallbackPath, MaxAge: -1})
	back := hostPage
	if code != "" {
		back = tvPage + url.PathEscape(code)
	}
	leave := func(problem string) {
		if problem != "" {
			back += "?" + url.Values{spotifyParam: {problem}}.Encode()
		}
		http.Redirect(w, r, back, http.StatusSeeOther)
	}
	user, ok, err := a.Auth.Current(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if !ok || state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(query.Get("state"))) != 1 {
		leave(spotifyExpired)
		return
	}
	if query.Get("error") != "" {
		leave(spotifyRefused)
		return
	}
	err = a.Spotify.Connect(r.Context(), user.ID, query.Get("code"))
	switch {
	case errors.Is(err, spotify.ErrNotAllowed):
		leave(spotifyNotUser)
	case err != nil:
		a.log(r, err)
		leave(spotifyFailed)
	default:
		leave("")
	}
}

func (a *API) handleSpotifyToken(w http.ResponseWriter, r *http.Request) {
	token, err := a.Spotify.AccessToken(r.Context(), hostOf(r))
	if err != nil {
		a.failSpotify(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, struct {
		Token string `json:"token"`
	}{token})
}

func (a *API) handleSpotifyDisconnect(w http.ResponseWriter, r *http.Request) {
	if err := a.Spotify.Disconnect(r.Context(), hostOf(r)); err != nil {
		a.fail(w, r, err)
		return
	}
	done(w)
}
