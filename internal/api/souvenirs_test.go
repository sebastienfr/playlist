package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"net/http"
	"strings"
	"testing"

	"github.com/sebastienfr/playlist/internal/game"
	"github.com/sebastienfr/playlist/internal/spotify"
)

func largeJPEG(width int) []byte {
	var b bytes.Buffer
	_ = jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, width, 1200)), nil)
	return b.Bytes()
}

func TestShotsReachTheTVAndTheHost(t *testing.T) {
	e := newEnv(t)
	host := e.host("seb")
	path, players := e.lobby(host, 3)
	shots := path + "/shots"
	players[0].refused(http.StatusConflict, "POST", shots, smallJPEG())
	host.ok("POST", path+"/host/start", m{})
	e.browser().refused(http.StatusForbidden, "POST", shots, smallJPEG())
	players[0].refused(http.StatusBadRequest, "POST", shots, []byte("not a photo"))
	players[0].refused(http.StatusBadRequest, "POST", shots, largeJPEG(1601))

	tv := host.watch(path + "/events?as=tv")
	players[0].ok("POST", shots, largeJPEG(1600))
	players[1].ok("POST", shots, smallJPEG())
	v, _ := tv.until("both pictures", func(v event) bool { return len(v.TV.Shots) == 2 })
	first := v.TV.Shots[0]
	if first.By != e.game(path).Players[0].ID {
		t.Errorf("taken by %s", first.By)
	}
	if data := host.ok("GET", path+"/photos/"+first.Name, nil); data != string(largeJPEG(1600)) {
		t.Error("another picture came back")
	}

	// A picture that expired does not spoil the others.
	e.forget(path, first.Name)
	album := host.ok("GET", path+"/shots.zip", nil)
	files, err := zip.NewReader(strings.NewReader(album), int64(len(album)))
	if err != nil || len(files.File) != 1 || files.File[0].Name != "photo-002.jpg" {
		t.Fatalf("album: %v, %v", files, err)
	}
	for _, other := range []*browser{players[0], e.host("other")} {
		if status, _ := other.call("GET", path+"/shots.zip", nil); status != http.StatusUnauthorized && status != http.StatusNotFound {
			t.Errorf("album given to someone else: %d", status)
		}
	}
}

func TestPlaylistsAreMadeOnce(t *testing.T) {
	e := newEnv(t)
	host := e.host("seb")
	path, players := e.lobby(host, 3)
	e.host("other").refused(http.StatusNotFound, "POST", path+"/playlists", nil)
	players[0].refused(http.StatusUnauthorized, "POST", path+"/playlists", nil)
	host.ok("POST", path+"/host/start", m{})
	phone := players[0].watch(path + "/events")
	for k := range e.game(path).Deck {
		players[0].ok("POST", path+"/vote", m{"round": k, "choice": e.game(path).Players[1].ID})
		players[1].ok("POST", path+"/vote", m{"round": k, "choice": e.game(path).Players[0].ID})
		host.ok("POST", path+"/host/reveal", m{"round": k})
		host.ok("POST", path+"/host/next", m{"round": k})
	}
	want := map[string]int{}
	for _, r := range e.game(path).Results {
		want[r.Round.Theme]++
	}

	// Spotify refuses the songs of the first playlist: it is used again afterwards.
	e.spotify.refuseSongs = spotify.ErrNoPermission
	if body := host.refused(http.StatusConflict, "POST", path+"/playlists", nil); !strings.Contains(body, "Reconnecte") {
		t.Errorf("refusal: %s", body)
	}
	e.spotify.refuseSongs = nil
	host.ok("POST", path+"/playlists", nil)
	host.ok("POST", path+"/playlists", nil)
	if len(e.spotify.playlists) != len(want) {
		t.Errorf("%d playlists made, want %d", len(e.spotify.playlists), len(want))
	}
	for name, tracks := range e.spotify.playlists {
		if theme, ok := strings.CutPrefix(name, "seb "+playlistPrefix); !ok || len(tracks) != want[theme] {
			t.Errorf("%s: %v", name, tracks)
		}
	}
	phone.until("the links", func(v event) bool { return len(v.Playlists) == len(want) })
	var recap game.Recap
	if err := json.Unmarshal([]byte(host.ok("GET", path+"/recap", nil)), &recap); err != nil || recap.PlaylistsLeft || len(recap.Playlists) != len(want) {
		t.Errorf("recap: %+v, %v", recap.Playlists, err)
	}
}
