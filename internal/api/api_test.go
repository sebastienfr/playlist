package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sebastienfr/playlist/internal/game"
	"github.com/sebastienfr/playlist/internal/spotify"
)

func TestHostActionsNeedTheOwner(t *testing.T) {
	e := newEnv(t)
	owner, other := e.host("seb"), e.host("other")
	path, players := e.lobby(owner, 3)
	for _, action := range []string{
		actionConfigure, actionTheme, actionOpen, actionSetup, actionStart, actionReveal, actionSkip, actionNext,
		actionRemove, actionAside, actionBack, actionSeat, actionPlay,
	} {
		for who, b := range map[string]*browser{"anonymous": e.browser(), "player": players[0]} {
			if status, _ := b.call("POST", path+"/host/"+action, m{}); status != http.StatusUnauthorized {
				t.Errorf("%s %s: %d", who, action, status)
			}
		}
		if status, _ := other.call("POST", path+"/host/"+action, m{}); status != http.StatusNotFound {
			t.Errorf("other host %s: %d", action, status)
		}
	}
	for _, call := range [][2]string{{"DELETE", path}, {"GET", path + "/recap"}, {"GET", path + "/events?as=tv"}} {
		e.browser().refused(http.StatusUnauthorized, call[0], call[1], nil)
		other.refused(http.StatusNotFound, call[0], call[1], nil)
	}
	if list := other.ok("GET", "/api/host", nil); strings.Contains(list, "Noël") {
		t.Errorf("another host sees the session: %s", list)
	}
	owner.refused(http.StatusNotFound, "POST", path+"/host/unknown", m{})
}

func TestPlayerActionsNeedASeat(t *testing.T) {
	e := newEnv(t)
	host := e.host("seb")
	path, _ := e.lobby(host, 3)
	stranger := e.browser()
	theme := e.game(path).Themes[0]
	stranger.refused(http.StatusForbidden, "PUT", path+"/pick", m{"theme": theme, "track": trackID(1)})
	stranger.refused(http.StatusForbidden, "GET", path+"/search?q=abba", nil)
	stranger.refused(http.StatusForbidden, "POST", path+"/submit", nil)
	stranger.refused(http.StatusForbidden, "PUT", path+"/photo", smallJPEG())
	stranger.refused(http.StatusForbidden, "POST", path+"/vote", m{"round": 0, "choice": "x"})
	stranger.refused(http.StatusNotFound, "GET", "/api/games/ZZZZZZ", nil)
	stranger.ok("GET", strings.ToLower(path), nil)
}

func TestCrossSitePostIsRefused(t *testing.T) {
	e := newEnv(t)
	host := e.host("seb")
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/games", strings.NewReader(`{}`))
	req.Header.Set("Origin", "https://evil.example")
	res, err := host.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("status %d", res.StatusCode)
	}
}

func TestDuplicatePickIsNotRevealed(t *testing.T) {
	e := newEnv(t)
	host := e.host("seb")
	path, players := e.lobby(host, 2)
	theme := e.game(path).Themes[0]
	players[0].ok("POST", path+"/reopen", nil)
	fresh := players[0].ok("PUT", path+"/pick", m{"theme": theme, "track": trackID(999)})
	taken := players[0].ok("PUT", path+"/pick", m{"theme": theme, "track": trackID(10)})
	if fresh != taken {
		t.Errorf("answers differ: %q, %q", fresh, taken)
	}
}

func TestSeatRecovery(t *testing.T) {
	e := newEnv(t)
	host := e.host("seb")
	path, players := e.lobby(host, 3)
	host.ok("POST", path+"/host/start", m{})
	newPhone := e.browser()
	newPhone.refused(http.StatusConflict, "POST", path+"/join", m{"name": "Joueur 1"})
	newPhone.ok("POST", path+"/seat", m{"name": "joueur 1"})
	live := newPhone.watch(path + "/events")
	waiting, data := live.until("a pending request", func(v event) bool { return v.SeatPending })
	if waiting.Me != nil || strings.Contains(data, `"`+trackID(10)+`"`) {
		t.Errorf("a waiting phone sees the seat: %s", data)
	}
	id := e.game(path).Players[1].ID
	tv := host.watch(path + "/events?as=tv")
	tv.until("the request", func(v event) bool { return len(v.TV.SeatRequests) == 1 && v.TV.SeatRequests[0] == id })
	host.ok("POST", path+"/host/seat", m{"player": id, "accept": true})
	mine, _ := live.until("the seat", func(v event) bool { return v.Me != nil })
	if mine.Me.ID != id || len(mine.Me.Picks) != game.ThemeCount {
		t.Errorf("seat %+v", mine.Me)
	}
	choice := mine.Round.Choices[0]
	newPhone.ok("POST", path+"/vote", m{"round": 0, "choice": choice})
	players[1].refused(http.StatusForbidden, "POST", path+"/vote", m{"round": 0, "choice": choice})
}

func TestRestartKeepsTheRound(t *testing.T) {
	e := newEnv(t)
	host := e.host("seb")
	path, players := e.lobby(host, 4)
	host.ok("POST", path+"/host/start", m{})
	choice := e.game(path).Deck[0].Choices[0]
	players[0].ok("POST", path+"/vote", m{"round": 0, "choice": choice})
	voted := func(v event) bool { return v.Round != nil && len(v.Round.Voted) == 1 }
	phone := players[0].watch(path + "/events")
	_, before := phone.until("the vote", voted)

	e.halt()
	for range phone.events {
	}
	e.start()
	_, after := players[0].watch(path+"/events").until("the vote after the restart", voted)
	if before != after {
		t.Errorf("views differ:\n%s\n%s", before, after)
	}
	players[1].ok("POST", path+"/vote", m{"round": 0, "choice": choice})
	host.ok("POST", path+"/host/reveal", m{"round": 0})
}

func TestTwelvePlayersToThePodium(t *testing.T) {
	e := newEnv(t)
	host := e.host("seb")
	path, players := e.lobby(host, 12)
	tv := host.watch(path + "/events?as=tv")
	phones := make([]*stream, len(players))
	for i, p := range players {
		phones[i] = p.watch(path + "/events")
	}
	tv.until("every phone connected", func(v event) bool { return v.JoinURL == "http://join.test/j/"+v.Code && len(v.TV.Connected) == 12 })

	played := map[string]bool{}
	for games, rounds := range []int{24, 24, 24} {
		host.ok("POST", path+"/host/start", m{})
		for k := range rounds {
			v, _ := tv.until(fmt.Sprintf("game %d round %d", games, k), func(v event) bool { return v.Phase == game.PhaseRound && v.Round.Index == k })
			if played[v.TV.TrackID] {
				t.Fatalf("%s played twice", v.TV.TrackID)
			}
			played[v.TV.TrackID] = true
			phone, _ := phones[k%12].until("the round", func(v event) bool { return v.Phase == game.PhaseRound && v.Round.Index == k })
			// Players know their own picks; nothing else may name the track or the culprit.
			phone.Me = nil
			if data, _ := json.Marshal(phone); strings.Contains(string(data), `"`+v.TV.TrackID+`"`) || strings.Contains(string(data), "culprit") {
				t.Fatalf("a phone learns too much: %s", data)
			}
			var wg sync.WaitGroup
			for i, p := range players {
				wg.Go(func() {
					if status, body := p.call("POST", path+"/vote", m{"round": k, "choice": v.Round.Choices[(i+k)%len(players)]}); status != http.StatusNoContent {
						t.Errorf("vote: %d %s", status, body)
					}
				})
			}
			wg.Wait()
			tv.until("every vote", func(v event) bool { return v.Round != nil && len(v.Round.Voted) == 12 })
			host.ok("POST", path+"/host/reveal", m{"round": k})
			host.refused(http.StatusConflict, "POST", path+"/host/reveal", m{"round": k})
			tv.until("the reveal", func(v event) bool { return v.Reveal != nil && len(v.Reveal.Votes) == 11 })
			host.ok("POST", path+"/host/next", m{"round": k})
		}
		tv.until("the podium", inPhase(game.PhaseEnd))
	}
	host.refused(http.StatusConflict, "POST", path+"/host/start", m{})
	if recap := host.ok("GET", path+"/recap", nil); strings.Count(recap, `"theme"`) != 72 {
		t.Errorf("recap has %d rounds, want 72", strings.Count(recap, `"theme"`))
	}
}

func TestFullHouseVotesAtOnce(t *testing.T) {
	e := newEnv(t)
	host := e.host("seb")
	path, players := e.lobby(host, game.MaxPlayers)
	e.browser().refused(http.StatusConflict, "POST", path+"/join", m{"name": "De trop"})
	host.ok("POST", path+"/host/start", m{})
	choices := e.game(path).Deck[0].Choices
	if len(choices) != game.MaxPlayers {
		t.Fatalf("%d names offered, want %d", len(choices), game.MaxPlayers)
	}
	var wg sync.WaitGroup
	for i, p := range players {
		wg.Go(func() {
			if status, body := p.call("POST", path+"/vote", m{"round": 0, "choice": choices[i]}); status != http.StatusNoContent {
				t.Errorf("vote: %d %s", status, body)
			}
		})
	}
	wg.Wait()
	if votes := e.game(path).Votes; len(votes) != game.MaxPlayers {
		t.Errorf("%d votes kept, want %d", len(votes), game.MaxPlayers)
	}
}

func TestTimerModeOverHTTP(t *testing.T) {
	e := newEnv(t)
	host := e.host("seb")
	path, players := e.lobby(host, 3)
	host.ok("POST", path+"/host/setup", m{})
	themes := e.game(path).Themes
	host.ok("POST", path+"/host/configure", m{"themes": themes, "length": 1, "mode": game.ModeTimer})
	host.ok("POST", path+"/host/open", m{})
	host.ok("POST", path+"/host/start", m{})
	phone := players[0].watch(path + "/events")
	phone.until("a stopped clock", func(v event) bool { return v.Mode == game.ModeTimer && v.Clock != nil && !v.Clock.Running })
	r := e.game(path).Deck[0]
	vote := m{"round": 0, "choice": r.Culprits[0]}
	players[0].refused(http.StatusConflict, "POST", path+"/vote", vote)
	host.ok("POST", path+"/host/clock", m{"round": 0, "running": true})
	phone.until("a running clock", func(v event) bool { return v.Clock != nil && v.Clock.Running })
	for _, p := range players {
		p.ok("POST", path+"/vote", vote)
	}
	v, _ := phone.until("the reveal, once everyone answered", inPhase(game.PhaseReveal))
	if v.Clock != nil || len(v.Reveal.Votes) != 2 || v.Reveal.Votes[0].Points != 5 {
		t.Errorf("%+v", v.Reveal)
	}
}

func TestPhotos(t *testing.T) {
	e := newEnv(t)
	host := e.host("seb")
	path := host.create()
	host.ok("POST", path+"/host/open", m{})
	p := e.browser()
	p.refused(http.StatusBadRequest, "POST", path+"/join", m{"name": "Léa", "photo": base64.StdEncoding.EncodeToString([]byte("<svg/>"))})
	p.ok("POST", path+"/join", m{"name": "Léa", "photo": base64.StdEncoding.EncodeToString(smallJPEG())})
	first := e.game(path).Players[0].Photo
	res, err := p.http.Get(e.srv.URL + path + "/photos/" + first)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/jpeg" || res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("photo: %d %v", res.StatusCode, res.Header)
	}
	p.refused(http.StatusBadRequest, "PUT", path+"/photo", []byte("not a photo"))
	p.refused(http.StatusBadRequest, "PUT", path+"/photo", make([]byte, 1<<20))
	p.ok("PUT", path+"/photo", smallJPEG())
	second := e.game(path).Players[0].Photo
	p.refused(http.StatusNotFound, "GET", path+"/photos/"+first, nil)
	p.ok("GET", path+"/photos/"+second, nil)
	p.refused(http.StatusNotFound, "GET", path+"/photos/..%2f..%2fx.jpg", nil)

	live := p.watch(path + "/events")
	live.until("the lobby", inPhase(game.PhaseLobby))
	host.ok("DELETE", path, nil)
	if data := <-live.events; data != "{}" {
		t.Errorf("last event %s", data)
	}
	if left, _ := os.ReadDir(e.photos); len(left) != 0 {
		t.Errorf("photos left: %v", left)
	}
	p.refused(http.StatusNotFound, "GET", path, nil)
}

func TestUploadsAreBounded(t *testing.T) {
	e := newEnv(t)
	host := e.host("seb")
	path := host.create()
	host.ok("POST", path+"/host/open", m{})
	held := make([]net.Conn, maxUploads)
	for i := range held {
		conn, err := net.Dial("tcp", e.srv.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		held[i] = conn
		defer func() { _ = conn.Close() }()
		_, _ = fmt.Fprintf(conn, "POST %s/join HTTP/1.1\r\nHost: x\r\nContent-Length: 100\r\n\r\n{", path)
	}
	p := e.browser()
	// An empty name is refused by the rules, once there is a place to read it.
	eventually := func(want int) {
		t.Helper()
		for limit := time.Now().Add(patience); ; time.Sleep(20 * time.Millisecond) {
			got, _ := p.call("POST", path+"/join", m{"name": ""})
			if got == want {
				return
			}
			if time.Now().After(limit) {
				t.Fatalf("join: status %d, want %d", got, want)
			}
		}
	}
	eventually(http.StatusServiceUnavailable)
	for _, conn := range held {
		_ = conn.Close()
	}
	eventually(http.StatusConflict)
	p.ok("POST", path+"/join", m{"name": "Léa"})
}

func TestRemovedPlayerLosesTheSeat(t *testing.T) {
	e := newEnv(t)
	host := e.host("seb")
	path, players := e.lobby(host, 3)
	id := e.game(path).Players[2].ID
	host.ok("POST", path+"/host/remove", m{"player": id})
	players[2].refused(http.StatusForbidden, "POST", path+"/reopen", nil)
	players[2].ok("POST", path+"/join", m{"name": "Joueur 2"})
}

func TestPlayStartsTheCurrentTrack(t *testing.T) {
	e := newEnv(t)
	host := e.host("seb")
	path, players := e.lobby(host, 3)
	host.refused(http.StatusConflict, "POST", path+"/host/play", m{"device": "tv"})
	host.ok("POST", path+"/host/start", m{})
	host.ok("POST", path+"/host/play", m{"device": "tv"})
	if got, want := <-e.spotify.played, "seb tv "+e.game(path).Deck[0].Track.ID; got != want {
		t.Errorf("played %q, want %q", got, want)
	}
	players[0].ok("POST", path+"/vote", m{"round": 0, "choice": e.game(path).Deck[0].Choices[0]})
	host.ok("POST", path+"/host/reveal", m{"round": 0})
	host.ok("POST", path+"/host/play", m{"device": "tv"})
	<-e.spotify.played
}

func TestLyricsAreForTheTV(t *testing.T) {
	e := newEnv(t)
	host := e.host("seb")
	path, players := e.lobby(host, 3)
	host.refused(http.StatusConflict, "GET", path+"/lyrics", nil)
	host.ok("POST", path+"/host/start", m{})
	players[0].refused(http.StatusUnauthorized, "GET", path+"/lyrics", nil)
	e.host("other").refused(http.StatusNotFound, "GET", path+"/lyrics", nil)
	for k := range 6 {
		title, want := e.game(path).Deck[k].Track.Title, "[]"
		if title != "Titre "+trackID(0) {
			want = `[{"at":1000,"text":"` + title + `"}]`
		}
		if got := strings.TrimSpace(host.ok("GET", path+"/lyrics", nil)); got != want {
			t.Errorf("lyrics %s, want %s", got, want)
		}
		host.ok("POST", path+"/host/skip", m{"round": k})
	}
}

func TestTypedSongsNeedNoSpotify(t *testing.T) {
	e := newEnv(t)
	host := e.host("seb")
	path, players := e.lobby(host, 3)
	e.spotify.down.Store(true)
	for i, p := range players {
		p.ok("POST", path+"/reopen", nil)
		for _, theme := range e.game(path).Themes {
			p.refused(http.StatusConflict, "PUT", path+"/pick", m{"theme": theme, "title": "Sans artiste"})
			p.ok("PUT", path+"/pick", m{"theme": theme, "title": fmt.Sprint("Chanson ", i, theme), "artist": "Artiste"})
		}
		p.ok("POST", path+"/submit", nil)
	}
	host.ok("POST", path+"/host/start", m{})
	host.refused(http.StatusConflict, "POST", path+"/host/play", m{"device": "tv"})
	if got := strings.TrimSpace(host.ok("GET", path+"/lyrics", nil)); got != "[]" {
		t.Errorf("lyrics %s", got)
	}
	if e.spotify.reached.Load() {
		t.Error("Spotify was asked about a typed song")
	}
}

func TestSpotifyReturn(t *testing.T) {
	e := newEnv(t)
	host := e.host("seb")
	location := func(b *browser, path string) string {
		res, err := b.http.Get(e.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.Header.Get("Location")
	}
	state := func() string {
		_, s, _ := strings.Cut(location(host, "/api/spotify/login?game=ABCDEF"), "&state=")
		return s
	}
	if got := location(host, CallbackPath+"?code=x&state=wrong"); got != "/hote?spotify=expire" {
		t.Errorf("without a request: %s", got)
	}
	if got := location(host, CallbackPath+"?code=x&state="+state()); got != "/ecran/ABCDEF" {
		t.Errorf("connected: %s", got)
	}
	e.spotify.refused = spotify.ErrNotAllowed
	if got := location(host, CallbackPath+"?code=x&state="+state()); got != "/ecran/ABCDEF?spotify=compte" {
		t.Errorf("account not allowed: %s", got)
	}
	state()
	if got := location(host, CallbackPath+"?code=x&state=forged"); got != "/ecran/ABCDEF?spotify=expire" {
		t.Errorf("forged state: %s", got)
	}
	e.browser().refused(http.StatusUnauthorized, "GET", "/api/spotify/token", nil)
}

func TestOwnThemesComeBack(t *testing.T) {
	const own = "Celle de nos vacances"
	e := newEnv(t)
	host, other := e.host("seb"), e.host("other")
	first := host.create()
	host.ok("POST", first+"/host/theme", m{"theme": "  " + own + " "})
	bank := func(path string) []string { return e.game(path).Bank }
	second := host.create()
	if !slices.Contains(bank(second), own) {
		t.Error("the next evening must offer the host's theme")
	}
	if slices.Contains(bank(other.create()), own) {
		t.Error("another host must not see it")
	}
	host.ok("POST", second+"/host/forget", m{"theme": own})
	if slices.Contains(bank(second), own) || slices.Contains(bank(host.create()), own) {
		t.Error("a forgotten theme must not come back")
	}
	host.refused(http.StatusConflict, "POST", second+"/host/forget", m{"theme": bank(second)[0]})
}
