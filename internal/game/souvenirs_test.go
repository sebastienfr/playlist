package game

import (
	"fmt"
	"slices"
	"testing"
)

func (g *Game) playToTheEnd(t *testing.T) {
	t.Helper()
	for g.Phase != PhaseEnd {
		g.voteWith(t, 1, 1)
		must(t, g.Reveal())
		must(t, g.Next())
	}
}

func TestShotsAreTakenDuringTheGame(t *testing.T) {
	g := lobby(t, 3, ShortLength, distinctTrack)
	refuse(t, g.AddShot(playerID(0), "early.jpg"), ErrNotPlaying)
	must(t, g.Start(seeded(1)))
	refuse(t, g.AddShot("stranger", "x.jpg"), ErrUnknownPlayer)
	must(t, g.AddShot(playerID(0), "0.jpg"))
	if !g.Summary().HasRecap {
		t.Error("the host cannot reach the pictures during the game")
	}
	g.playToTheEnd(t)
	for i := 1; i < MaxShots; i++ {
		must(t, g.AddShot(playerID(1), fmt.Sprintf("%d.jpg", i)))
	}
	refuse(t, g.AddShot(playerID(1), "more.jpg"), ErrTooManyShots)
	tv := g.HostView(func(string) bool { return false }, start).TV.Shots
	if len(tv) != shotsOnTV || tv[len(tv)-1].Name != fmt.Sprintf("%d.jpg", MaxShots-1) {
		t.Errorf("the TV gets %d pictures, the last one %v", len(tv), tv[len(tv)-1])
	}
	if n := len(g.Recap().Shots); n != MaxShots {
		t.Errorf("recap has %d pictures", n)
	}
}

func TestPlaylistsHoldOnlyPlayedSongs(t *testing.T) {
	g := lobby(t, 3, ShortLength, distinctTrack)
	hand := g.Themes[0]
	for i := range g.Players {
		g.Players[i].Picks[0].Track = typed(t, "Chanson "+g.Players[i].Name, "Artiste")
	}
	must(t, g.Start(seeded(1)))
	if missing := g.MissingSongs(); missing != nil {
		t.Fatalf("songs given during the game: %v", missing)
	}
	known := map[string][]string{}
	complete := func() {
		t.Helper()
		g.playToTheEnd(t)
		want := map[string][]string{}
		for _, r := range g.Results {
			if theme, id := r.Round.Theme, r.Round.Track.ID; theme != hand && !slices.Contains(known[theme], id) {
				want[theme] = append(want[theme], id)
			}
		}
		missing := g.MissingSongs()
		if len(missing) != len(want) {
			t.Errorf("playlists for %v, want %v", missing, want)
		}
		for _, p := range missing {
			if !slices.Equal(p.Tracks, want[p.Theme]) || (p.ID == "") != (known[p.Theme] == nil) {
				t.Errorf("%+v, want %v", p, want[p.Theme])
			}
			g.KeepPlaylist(p.Theme, "list", nil)
			g.KeepPlaylist(p.Theme, "list", p.Tracks)
			known[p.Theme] = append(known[p.Theme], p.Tracks...)
		}
		if left := g.MissingSongs(); left != nil {
			t.Errorf("still missing %v", left)
		}
		if n := len(g.PhoneView("token-"+playerID(0), start).Playlists); n != len(known) {
			t.Errorf("phones get %d playlists, want %d", n, len(known))
		}
	}
	complete()
	for g.canRematch() {
		must(t, g.Start(seeded(2)))
		if g.MissingSongs() != nil || g.PhoneView("token-"+playerID(0), start).Playlists != nil {
			t.Error("a rematch gives its songs away")
		}
		complete()
	}
	if len(known) != ThemeCount-1 {
		t.Errorf("%d themes have a playlist", len(known))
	}
}

func TestEmptyPlaylistStaysHidden(t *testing.T) {
	g := started(t, 3, ShortLength, 1)
	g.playToTheEnd(t)
	first := g.MissingSongs()[0]
	g.KeepPlaylist(first.Theme, "list", nil)
	if rec := g.Recap(); len(rec.Playlists) != 0 || !rec.PlaylistsLeft || g.MissingSongs()[0].ID != "list" {
		t.Errorf("%+v", rec.Playlists)
	}
}
