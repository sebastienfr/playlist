package api

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/sebastienfr/playlist/internal/game"
	"github.com/sebastienfr/playlist/internal/httpx"
	"github.com/sebastienfr/playlist/internal/photo"
)

const (
	playlistPrefix = "Délit de playlist · "
	contentTypeZip = "application/zip"
	albumName      = `attachment; filename="delit-de-playlist-%s.zip"`
	albumEntry     = "photo-%03d" + photoExtension
)

// handlePlaylists makes a playlist per theme in the host's Spotify account, or adds
// the songs played since. Each step is saved, so a failure is completed by asking again.
func (a *API) handlePlaylists(w http.ResponseWriter, r *http.Request) {
	a.playlists.Lock()
	defer a.playlists.Unlock()
	g, err := a.ownGame(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	// Leaving the page must not lose a playlist just made.
	ctx := context.WithoutCancel(r.Context())
	for _, missing := range g.MissingSongs() {
		if err := a.fillPlaylist(ctx, g, missing); err != nil {
			a.failSpotify(w, r, err)
			return
		}
	}
	done(w)
}

func (a *API) fillPlaylist(ctx context.Context, g *game.Game, missing game.Playlist) error {
	keep := func(added []string) error {
		return a.Store.Update(ctx, g.Code, func(g *game.Game) error {
			g.KeepPlaylist(missing.Theme, missing.ID, added)
			return nil
		})
	}
	if missing.ID == "" {
		id, err := a.Spotify.CreatePlaylist(ctx, g.Host, playlistPrefix+missing.Theme)
		if err != nil {
			return err
		}
		missing.ID = id
		if err := keep(nil); err != nil {
			return err
		}
	}
	if err := a.Spotify.AddToPlaylist(ctx, g.Host, missing.ID, missing.Tracks); err != nil {
		return err
	}
	return keep(missing.Tracks)
}

// handleAlbum sends every picture of the evening in one file.
func (a *API) handleAlbum(w http.ResponseWriter, r *http.Request) {
	g, err := a.ownGame(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set(httpx.HeaderContentType, contentTypeZip)
	w.Header().Set("Content-Disposition", fmt.Sprintf(albumName, g.Code))
	if err := a.writeAlbum(r.Context(), zip.NewWriter(w), g); err != nil {
		a.log(r, err)
		// The download has started: only cutting it tells the browser it failed.
		panic(http.ErrAbortHandler)
	}
}

func (a *API) writeAlbum(ctx context.Context, album *zip.Writer, g *game.Game) error {
	for i, shot := range g.Shots {
		data, err := a.Photos.Get(ctx, g.Code, shot.Name)
		if errors.Is(err, photo.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		// A JPEG does not compress any further.
		entry, err := album.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf(albumEntry, i+1), Method: zip.Store})
		if err != nil {
			return err
		}
		if _, err := entry.Write(data); err != nil {
			return err
		}
	}
	return album.Close()
}
