package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sebastienfr/playlist/internal/game"
	"github.com/sebastienfr/playlist/internal/httpx"
	"github.com/sebastienfr/playlist/internal/photo"
)

const (
	seatCookiePrefix = "seat_"
	seatMaxAge       = 180 * 24 * 60 * 60
	photoExtension   = ".jpg"
	photoCache       = "private, max-age=86400, immutable"
)

var (
	errNoSeat  = errors.New("no seat in this session")
	errCrowded = errors.New("too many photos at once")
)

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// seatOf returns the hash of the device's token for this session, or "".
func seatOf(r *http.Request) string {
	c, err := r.Cookie(seatCookiePrefix + codeOf(r))
	if err != nil || c.Value == "" {
		return ""
	}
	return hashToken(c.Value)
}

func (a *API) giveToken(w http.ResponseWriter, code, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: seatCookiePrefix + code, Value: token, Path: "/", MaxAge: seatMaxAge,
		HttpOnly: true, Secure: a.SecureCookies, SameSite: http.SameSiteLaxMode,
	})
}

// updateSeat runs change for the player holding the device's token.
func (a *API) updateSeat(r *http.Request, change func(g *game.Game, p *game.Player) error) error {
	seat := seatOf(r)
	return a.Store.Update(r.Context(), codeOf(r), func(g *game.Game) error {
		p := g.ByToken(seat)
		if p == nil {
			return errNoSeat
		}
		return change(g, p)
	})
}

func (a *API) asPlayer(act func(*game.Game, string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := a.updateSeat(r, func(g *game.Game, p *game.Player) error { return act(g, p.ID) }); err != nil {
			a.fail(w, r, err)
			return
		}
		done(w)
	}
}

func (a *API) handleCheck(w http.ResponseWriter, r *http.Request) {
	if _, err := a.Store.Get(r.Context(), codeOf(r)); err != nil {
		a.fail(w, r, err)
		return
	}
	done(w)
}

func (a *API) handleJoin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string `json:"name"`
		Photo []byte `json:"photo"`
	}
	code := codeOf(r)
	g, err := a.Store.Get(r.Context(), code)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if !a.startUpload() {
		a.fail(w, r, errCrowded)
		return
	}
	defer a.endUpload()
	if !decode(w, r, maxJoinBody, &in) {
		return
	}
	if len(in.Photo) > 0 {
		if err := photo.Check(in.Photo); err != nil {
			a.fail(w, r, err)
			return
		}
	}
	if g.ByToken(seatOf(r)) != nil {
		done(w)
		return
	}
	id, token := rand.Text(), rand.Text()
	// Checked before the upload, then again in the transaction.
	if err := g.Join(id, in.Name, hashToken(token), ""); err != nil {
		a.fail(w, r, err)
		return
	}
	name := ""
	if len(in.Photo) > 0 {
		name = rand.Text() + photoExtension
		if err := a.Photos.Put(r.Context(), code, name, in.Photo); err != nil {
			a.fail(w, r, err)
			return
		}
	}
	if err := a.Store.Update(r.Context(), code, func(g *game.Game) error { return g.Join(id, in.Name, hashToken(token), name) }); err != nil {
		a.dropPhoto(r, name)
		a.fail(w, r, err)
		return
	}
	a.giveToken(w, code, token)
	done(w)
}

func (a *API) handleSeatRequest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, maxBody, &in) {
		return
	}
	code, current, token := codeOf(r), seatOf(r), rand.Text()
	held := false
	err := a.Store.Update(r.Context(), code, func(g *game.Game) error {
		if held = g.ByToken(current) != nil || g.Waiting(current); held {
			return nil
		}
		return g.RequestSeat(in.Name, hashToken(token))
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if !held {
		a.giveToken(w, code, token)
	}
	done(w)
}

func (a *API) handleRetakePhoto(w http.ResponseWriter, r *http.Request) {
	code, seat := codeOf(r), seatOf(r)
	g, err := a.Store.Get(r.Context(), code)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if g.ByToken(seat) == nil {
		a.fail(w, r, errNoSeat)
		return
	}
	name, err := a.receivePhoto(w, r, photo.MaxBytes, photo.Check)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	old := ""
	err = a.updateSeat(r, func(g *game.Game, p *game.Player) error {
		old = p.Photo
		return g.SetPhoto(p.ID, name)
	})
	if err != nil {
		a.dropPhoto(r, name)
		a.fail(w, r, err)
		return
	}
	a.dropPhoto(r, old)
	done(w)
}

// receivePhoto stores the picture sent and gives its name.
func (a *API) receivePhoto(w http.ResponseWriter, r *http.Request, limit int64, check func([]byte) error) (string, error) {
	if !a.startUpload() {
		return "", errCrowded
	}
	defer a.endUpload()
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit+1))
	if err != nil {
		return "", photo.ErrInvalid
	}
	if err := check(data); err != nil {
		return "", err
	}
	name := rand.Text() + photoExtension
	return name, a.Photos.Put(r.Context(), codeOf(r), name, data)
}

// handleShot takes a picture of the evening, shown on the TV and kept for the host.
func (a *API) handleShot(w http.ResponseWriter, r *http.Request) {
	g, err := a.Store.Get(r.Context(), codeOf(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	p := g.ByToken(seatOf(r))
	if p == nil {
		a.fail(w, r, errNoSeat)
		return
	}
	// Checked before the upload, then again in the transaction.
	if err := g.AddShot(p.ID, ""); err != nil {
		a.fail(w, r, err)
		return
	}
	name, err := a.receivePhoto(w, r, photo.MaxShotBytes, photo.CheckShot)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if err := a.updateSeat(r, func(g *game.Game, p *game.Player) error { return g.AddShot(p.ID, name) }); err != nil {
		a.dropPhoto(r, name)
		a.fail(w, r, err)
		return
	}
	done(w)
}

// dropPhoto forgets a photo nobody shows any more; the bucket expires leftovers.
func (a *API) dropPhoto(r *http.Request, name string) {
	if name == "" {
		return
	}
	if err := a.Photos.Delete(r.Context(), codeOf(r), name); err != nil {
		a.log(r, err)
	}
}

func (a *API) handlePhoto(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if strings.ContainsAny(name, `/\`) || !strings.HasSuffix(name, photoExtension) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	data, err := a.Photos.Get(r.Context(), codeOf(r), name)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set(httpx.HeaderContentType, photo.ContentType)
	w.Header().Set(httpx.HeaderCacheControl, photoCache)
	_, _ = w.Write(data)
}

// listOpen refuses early, before asking Spotify anything.
func (a *API) listOpen(r *http.Request) error {
	g, err := a.Store.Get(r.Context(), codeOf(r))
	if err != nil {
		return err
	}
	if g.ByToken(seatOf(r)) == nil {
		return errNoSeat
	}
	if g.Phase != game.PhaseLobby {
		return game.ErrListsClosed
	}
	return nil
}

func (a *API) handleSearch(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" || utf8.RuneCountInString(query) > maxQueryRune {
		writeError(w, http.StatusBadRequest, msgNoQuery)
		return
	}
	if err := a.listOpen(r); err != nil {
		a.fail(w, r, err)
		return
	}
	tracks, err := a.Spotify.Search(r.Context(), query)
	if err != nil {
		a.failSpotify(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, tracks)
}

// handlePick takes a link or an identifier, or a title and an artist written by
// hand, which need nothing from Spotify.
func (a *API) handlePick(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Theme  string `json:"theme"`
		Track  string `json:"track"`
		Title  string `json:"title"`
		Artist string `json:"artist"`
	}
	if !decode(w, r, maxBody, &in) {
		return
	}
	if err := a.listOpen(r); err != nil {
		a.fail(w, r, err)
		return
	}
	var track game.Track
	var err error
	if in.Track == "" {
		track, err = game.TypedTrack(in.Title, in.Artist)
	} else {
		track, err = a.spotifyTrack(r, in.Track)
	}
	if err != nil {
		a.failSpotify(w, r, err)
		return
	}
	err = a.updateSeat(r, func(g *game.Game, p *game.Player) error { return g.SetPick(p.ID, in.Theme, track) })
	if err != nil {
		a.fail(w, r, err)
		return
	}
	done(w)
}

func (a *API) spotifyTrack(r *http.Request, input string) (game.Track, error) {
	id, err := a.Spotify.TrackID(r.Context(), input)
	if err != nil {
		return game.Track{}, err
	}
	return a.Spotify.Track(r.Context(), id)
}

func (a *API) handleVote(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Round  int    `json:"round"`
		Choice string `json:"choice"`
	}
	if !decode(w, r, maxBody, &in) {
		return
	}
	// Taken before the queue of updates, or a crowd would slow down the last answers.
	now := time.Now()
	if err := a.updateSeat(r, func(g *game.Game, p *game.Player) error { return g.Vote(p.ID, in.Round, in.Choice, now) }); err != nil {
		a.fail(w, r, err)
		return
	}
	done(w)
}
