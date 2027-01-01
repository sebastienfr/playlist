package game

import (
	"slices"
	"time"
)

// View is everything a page may know. Nothing in it may depend on the culprit
// before the reveal: TestViewsDoNotDependOnCulprit compares whole views.
type View struct {
	Code    string       `json:"code"`
	Title   string       `json:"title"`
	Phase   Phase        `json:"phase"`
	Themes  []string     `json:"themes"`
	Players []PlayerView `json:"players"`
	Round   *RoundView   `json:"round,omitempty"`
	Reveal  *RevealView  `json:"reveal,omitempty"`
	Rounds  int          `json:"rounds"`
	Mode    Mode         `json:"mode"`
	Clock   *ClockView   `json:"clock,omitempty"`
	Me      *MeView      `json:"me,omitempty"`
	TV      *TVView      `json:"tv,omitempty"`
	// Playlists come with the final ranking.
	Playlists []PlaylistView `json:"playlists,omitempty"`
	// SeatPending is set for a device waiting for the host to give it a seat.
	SeatPending bool `json:"seatPending,omitempty"`
}

type PlayerView struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Photo string `json:"photo"`
	Ready bool   `json:"ready"`
	Away  bool   `json:"away"`
	Score *int   `json:"score,omitempty"`
}

type RoundView struct {
	Index   int      `json:"index"`
	Total   int      `json:"total"`
	Theme   string   `json:"theme"`
	Title   string   `json:"title"`
	Artist  string   `json:"artist"`
	Choices []string `json:"choices"`
	Voted   []string `json:"voted"`
}

type RevealView struct {
	Culprits []string `json:"culprits"`
	Votes    []Vote   `json:"votes"`
	Found    int      `json:"found"`
	Gain     int      `json:"gain"`
}

type PickView struct {
	Theme string `json:"theme"`
	Track Track  `json:"track"`
}

type MeView struct {
	ID        string     `json:"id"`
	Picks     []PickView `json:"picks"`
	Submitted bool       `json:"submitted"`
	Vote      string     `json:"vote"`
	// Stake is what the answer given wins if it is right, in timer mode.
	Stake int `json:"stake,omitempty"`
}

// TVView carries what only the host's screen needs.
type TVView struct {
	Bank         []string       `json:"bank"`
	Own          []string       `json:"own"`
	Length       int            `json:"length"`
	Progress     map[string]int `json:"progress"`
	Connected    []string       `json:"connected"`
	SeatRequests []string       `json:"seatRequests"`
	// TrackID is empty for a song without music.
	TrackID    string `json:"trackId,omitempty"`
	Cover      string `json:"cover,omitempty"`
	CanRematch bool   `json:"canRematch"`
	// Shots are the latest pictures, the newest last.
	Shots         []Shot `json:"shots"`
	PlaylistsLeft bool   `json:"playlistsLeft"`
}

// PhoneView is the page of the device holding tokenHash.
func (g *Game) PhoneView(tokenHash string, now time.Time) View {
	v := g.base()
	v.Clock = g.clockView(now)
	if p := g.ByToken(tokenHash); p != nil {
		me := &MeView{ID: p.ID, Submitted: p.Submitted, Picks: []PickView{}}
		for _, k := range p.Picks {
			if slices.Contains(g.Themes, k.Theme) {
				me.Picks = append(me.Picks, PickView{Theme: k.Theme, Track: k.Track})
			}
		}
		if g.Phase == PhaseRound {
			me.Vote = g.Votes[p.ID]
			if g.timed() && me.Vote != "" {
				me.Stake = speedPoints(g.Times[p.ID])
			}
		}
		v.Me = me
		return v
	}
	v.SeatPending = g.Waiting(tokenHash)
	return v
}

// HostView is the host's page; connected tells which players have a page open.
func (g *Game) HostView(connected func(playerID string) bool, now time.Time) View {
	v := g.base()
	v.Clock = g.clockView(now)
	tv := &TVView{
		Bank: g.Bank, Own: g.own(), Length: g.Length, Progress: map[string]int{}, Connected: []string{}, SeatRequests: []string{},
		CanRematch: g.canRematch(), Shots: append([]Shot{}, g.Shots[max(0, len(g.Shots)-shotsOnTV):]...), PlaylistsLeft: len(g.MissingSongs()) > 0,
	}
	for i := range g.Players {
		p := &g.Players[i]
		tv.Progress[p.ID] = g.pickCount(p)
		if connected(p.ID) {
			tv.Connected = append(tv.Connected, p.ID)
		}
	}
	for _, s := range g.Seats {
		tv.SeatRequests = append(tv.SeatRequests, s.PlayerID)
	}
	if g.inRound() {
		track := g.Deck[g.Current].Track
		tv.Cover = track.Cover
		if !track.Typed() {
			tv.TrackID = track.ID
		}
	}
	v.TV = tv
	return v
}

// revealed counts the rounds behind the final ranking.
func (g *Game) revealed() int {
	if n := len(g.Results); n > g.Finished {
		return n - g.Finished
	}
	return g.Finished
}

func (g *Game) inRound() bool { return g.Phase == PhaseRound || g.Phase == PhaseReveal }

func (g *Game) base() View {
	v := View{Code: g.Code, Title: g.Title, Phase: g.Phase, Themes: g.Themes, Players: []PlayerView{}, Rounds: len(g.Deck), Mode: ModeClassic}
	if g.timed() {
		v.Mode = ModeTimer
	}
	if v.Themes == nil {
		v.Themes = []string{}
	}
	if g.Phase == PhaseEnd {
		v.Rounds = g.revealed()
		v.Playlists = g.playlistViews()
	}
	for i := range g.Players {
		p := &g.Players[i]
		pv := PlayerView{ID: p.ID, Name: p.Name, Photo: p.Photo, Ready: g.ready(p), Away: p.Away}
		if g.Phase == PhaseReveal || g.Phase == PhaseEnd {
			score := g.Scores[p.ID]
			pv.Score = &score
		}
		v.Players = append(v.Players, pv)
	}
	if g.inRound() {
		r := g.Deck[g.Current]
		v.Round = &RoundView{
			Index: g.Current, Total: len(g.Deck), Theme: r.Theme, Title: r.Track.Title, Artist: r.Track.Artist,
			Choices: r.Choices, Voted: []string{},
		}
		for _, p := range g.Players {
			if _, ok := g.Votes[p.ID]; ok {
				v.Round.Voted = append(v.Round.Voted, p.ID)
			}
		}
	}
	if g.Phase == PhaseReveal {
		res := g.Results[len(g.Results)-1]
		v.Reveal = &RevealView{Culprits: res.Round.Culprits, Votes: res.Votes, Found: res.Found, Gain: res.Gain}
		if v.Reveal.Votes == nil {
			v.Reveal.Votes = []Vote{}
		}
	}
	return v
}

// Summary is a line of the host's session list.
type Summary struct {
	Code      string    `json:"code"`
	Title     string    `json:"title"`
	Phase     Phase     `json:"phase"`
	Players   int       `json:"players"`
	HasRecap  bool      `json:"hasRecap"`
	CreatedAt time.Time `json:"createdAt"`
}

func (g *Game) Summary() Summary {
	return Summary{Code: g.Code, Title: g.Title, Phase: g.Phase, Players: len(g.Players), CreatedAt: g.CreatedAt, HasRecap: g.Phase == PhaseEnd || g.Finished > 0 || len(g.Shots) > 0}
}

// Recap is what stays readable after the evening: revealed rounds only, so
// the picks left for a rematch remain secret.
type Recap struct {
	Summary
	Players []PlayerView `json:"players"`
	Rounds  []RecapRound `json:"rounds"`
	Shots   []Shot       `json:"shots"`
	// PlaylistsLeft tells that songs played are in no playlist yet.
	Playlists     []PlaylistView `json:"playlists"`
	PlaylistsLeft bool           `json:"playlistsLeft"`
}

type RecapRound struct {
	Theme    string   `json:"theme"`
	Track    Track    `json:"track"`
	Culprits []string `json:"culprits"`
	Voters   int      `json:"voters"`
	Found    int      `json:"found"`
	// Typed songs are left out of the playlists.
	Typed bool `json:"typed"`
}

// Recap covers the finished games only: during a rematch, the one before it.
func (g *Game) Recap() Recap {
	rec := Recap{Summary: g.Summary(), Players: g.base().Players, Rounds: []RecapRound{}, Shots: append([]Shot{}, g.Shots...), Playlists: g.playlistViews(), PlaylistsLeft: len(g.MissingSongs()) > 0}
	scores := g.Scores
	if g.Phase != PhaseEnd {
		scores = g.FinalScores
	}
	for i := range rec.Players {
		score := scores[rec.Players[i].ID]
		rec.Players[i].Score = &score
	}
	for _, r := range g.finished() {
		rec.Rounds = append(rec.Rounds, RecapRound{
			Theme: r.Round.Theme, Track: r.Round.Track, Culprits: r.Round.Culprits, Voters: len(r.Votes), Found: r.Found, Typed: r.Round.Track.Typed(),
		})
	}
	return rec
}
