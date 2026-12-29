package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
)

const testHost = "host"

var start = time.Unix(1000, 0)

func seeded(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, seed)) }

func playerID(i int) string { return fmt.Sprintf("p%02d", i) }

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func refuse(t *testing.T, got error, want Refusal) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("got %v, want %q", got, want)
	}
}

func distinctTrack(player, theme int) string { return fmt.Sprintf("track-%d-%d", player, theme) }

// lobby returns an open session where every player has sent a list.
func lobby(t *testing.T, players, length int, track func(player, theme int) string) *Game {
	t.Helper()
	g := New("ABCDEF", testHost, "Noël", time.Unix(0, 0))
	must(t, g.Configure(g.Themes, length, ModeClassic))
	must(t, g.Open())
	for i := range players {
		must(t, g.Join(playerID(i), fmt.Sprintf("Joueur %d", i), "token-"+playerID(i), ""))
		for j, theme := range g.Themes {
			id := track(i, j)
			must(t, g.SetPick(playerID(i), theme, Track{ID: id, Title: "Titre " + id}))
		}
		must(t, g.Submit(playerID(i)))
	}
	return g
}

func started(t *testing.T, players, length int, seed uint64) *Game {
	t.Helper()
	g := lobby(t, players, length, distinctTrack)
	must(t, g.Start(seeded(seed)))
	return g
}

func (g *Game) culprits() []string { return g.Deck[g.Current].Culprits }

func (g *Game) wrongChoice() string {
	for _, id := range g.Deck[g.Current].Choices {
		if !slices.Contains(g.culprits(), id) {
			return id
		}
	}
	return ""
}

// voteWith makes found innocents point at the culprit and missed ones elsewhere.
func (g *Game) voteWith(t *testing.T, found, missed int) {
	t.Helper()
	for _, p := range g.Players {
		if slices.Contains(g.culprits(), p.ID) {
			continue
		}
		switch {
		case found > 0:
			must(t, g.Vote(p.ID, g.Current, g.culprits()[0], start))
			found--
		case missed > 0:
			must(t, g.Vote(p.ID, g.Current, g.wrongChoice(), start))
			missed--
		}
	}
}

func TestScoringTable(t *testing.T) {
	tests := []struct {
		name                string
		found, missed, gain int
	}{
		{"nobody finds", 0, 11, 0},
		{"one finds", 1, 10, 10},
		{"just under half", 5, 6, 6},
		{"exactly half", 5, 5, 5},
		{"just over half", 6, 5, 5},
		{"all but one", 10, 1, 1},
		{"everyone finds", 11, 0, 0},
		{"a single voter finds", 1, 0, 0},
		{"a single voter misses", 0, 1, 0},
		{"absent voters do not count", 2, 2, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := started(t, 12, FullLength, 1)
			g.voteWith(t, tt.found, tt.missed)
			culprit := g.culprits()[0]
			must(t, g.Vote(culprit, g.Current, culprit, start))
			must(t, g.Reveal())
			if got := g.Scores[culprit]; got != tt.gain {
				t.Errorf("culprit scores %d, want %d", got, tt.gain)
			}
			total := 0
			for id, s := range g.Scores {
				if id != culprit {
					total += s
				}
			}
			if total != 2*tt.found {
				t.Errorf("voters score %d, want %d", total, 2*tt.found)
			}
			if n := len(g.Results[0].Votes); n != tt.found+tt.missed {
				t.Errorf("%d votes counted, want %d", n, tt.found+tt.missed)
			}
		})
	}
}

func TestOnlyCulpritVoted(t *testing.T) {
	g := started(t, 3, ShortLength, 1)
	culprit := g.culprits()[0]
	must(t, g.Vote(culprit, 0, g.wrongChoice(), start))
	must(t, g.Reveal())
	for id, s := range g.Scores {
		if s != 0 {
			t.Errorf("%s scores %d", id, s)
		}
	}
}

func TestSharedTrackScoresAllCulprits(t *testing.T) {
	g := lobby(t, 5, ShortLength, func(p, theme int) string {
		if p < 2 {
			return fmt.Sprintf("shared-%d", theme)
		}
		return distinctTrack(p, theme)
	})
	must(t, g.Start(seeded(3)))
	for g.Phase == PhaseRound && len(g.culprits()) == 1 {
		must(t, g.Skip())
	}
	if g.Phase != PhaseRound {
		t.Fatal("no shared round dealt")
	}
	both := g.culprits()
	voters := []string{playerID(2), playerID(3), playerID(4)}
	must(t, g.Vote(voters[0], g.Current, both[0], start))
	must(t, g.Vote(voters[1], g.Current, both[1], start))
	must(t, g.Vote(voters[2], g.Current, g.wrongChoice(), start))
	must(t, g.Reveal())
	want := map[string]int{both[0]: 1, both[1]: 1, voters[0]: 2, voters[1]: 2, voters[2]: 0}
	if !maps.Equal(g.Scores, want) {
		t.Errorf("scores %v, want %v", g.Scores, want)
	}
}

func everyone(g *Game) []string {
	var ids []string
	for _, p := range g.Players {
		ids = append(ids, p.ID)
	}
	return ids
}

func TestFullDeal(t *testing.T) {
	for seed := range uint64(30) {
		g := started(t, 12, FullLength, seed)
		if len(g.Deck) != 24 {
			t.Fatalf("%d rounds, want 24", len(g.Deck))
		}
		turns, themes := map[string]int{}, map[string]int{}
		for _, r := range g.Deck {
			themes[r.Theme]++
			for _, id := range r.Culprits {
				turns[id]++
			}
			if !slices.Equal(r.Choices, everyone(g)) {
				t.Fatalf("choices %v, want every player", r.Choices)
			}
		}
		for id, n := range turns {
			if n != 2 {
				t.Errorf("seed %d: %s is culprit %d times", seed, id, n)
			}
		}
		counts := slices.Sorted(maps.Values(themes))
		if counts[len(counts)-1]-counts[0] > 1 || len(counts) != ThemeCount {
			t.Errorf("seed %d: themes unbalanced: %v", seed, themes)
		}
		if c := orderCost(g.Deck); c != 0 {
			t.Errorf("seed %d: consecutive rounds repeat a theme or culprit (cost %d)", seed, c)
		}
	}
}

func TestEveryLengthGivesEqualTurns(t *testing.T) {
	for length := ShortLength; length <= LongLength; length++ {
		g := lobby(t, 12, length, distinctTrack)
		must(t, g.Start(seeded(uint64(length))))
		turns := map[string]int{}
		for _, r := range g.Deck {
			turns[r.Culprits[0]]++
		}
		if g.Length != length || len(g.Deck) != 12*length || len(turns) != 12 {
			t.Fatalf("length %d: %d rounds, turns %v", length, len(g.Deck), turns)
		}
		for id, n := range turns {
			if n != length {
				t.Errorf("length %d: %s is culprit %d times", length, id, n)
			}
		}
	}
	g := New("CODE22", "host", "", time.Now())
	must(t, g.Configure(nil, LongLength+1, ModeClassic))
	if g.Length != FullLength {
		t.Errorf("length %d accepted", g.Length)
	}
}

func TestThreePlayersOfferThreeNames(t *testing.T) {
	g := started(t, 3, ShortLength, 1)
	for _, r := range g.Deck {
		if len(r.Choices) != 3 {
			t.Errorf("choices %v", r.Choices)
		}
	}
}

func TestSimulatedEveningsNeverReplay(t *testing.T) {
	for players := MinPlayers; players <= MaxPlayers; players++ {
		for _, length := range []int{ShortLength, FullLength} {
			t.Run(fmt.Sprintf("%d players length %d", players, length), func(t *testing.T) {
				rnd := seeded(uint64(players))
				g := lobby(t, players, length, func(p, theme int) string {
					if p < 3 && theme%2 == 0 {
						return fmt.Sprintf("shared-%d", theme)
					}
					return distinctTrack(p, theme)
				})
				played := map[string]bool{}
				for games := 0; ; games++ {
					if err := g.Start(rnd); err != nil {
						refuse(t, err, ErrAllPlayed)
						break
					}
					if games > ThemeCount*MaxPlayers {
						t.Fatal("rematches never run out")
					}
					for g.Phase != PhaseEnd {
						r := g.Deck[g.Current]
						key := r.Theme + "|" + r.Track.ID
						if played[key] {
							t.Fatalf("%s played twice", key)
						}
						played[key] = true
						for _, p := range g.Players {
							must(t, g.Vote(p.ID, g.Current, r.Choices[rnd.IntN(len(r.Choices))], start))
						}
						must(t, g.Reveal())
						must(t, g.Next())
					}
				}
				if want := players*ThemeCount - 2*3; len(played) != want {
					t.Errorf("%d distinct rounds, want %d", len(played), want)
				}
				if g.canRematch() {
					t.Error("offers a rematch with nothing left")
				}
			})
		}
	}
}

func TestVoteRules(t *testing.T) {
	g := started(t, 12, FullLength, 1)
	voter := g.wrongChoice()
	outsider := ""
	for _, p := range g.Players {
		if !slices.Contains(g.Deck[0].Choices, p.ID) {
			outsider = p.ID
		}
	}
	refuse(t, g.Reveal(), ErrNoVote)
	refuse(t, g.Vote(voter, 0, outsider, start), ErrBadChoice)
	refuse(t, g.Vote(voter, 1, voter, start), ErrVoteClosed)
	refuse(t, g.Vote("ghost", 0, voter, start), ErrUnknownPlayer)
	refuse(t, g.Next(), ErrNotRevealed)
	must(t, g.Vote(voter, 0, g.wrongChoice(), start))
	must(t, g.Vote(voter, 0, g.culprits()[0], start))
	must(t, g.Reveal())
	if g.Scores[voter] != 2 {
		t.Error("the last vote must win")
	}
	refuse(t, g.Vote(voter, 0, voter, start), ErrVoteClosed)
	refuse(t, g.Reveal(), ErrNoRound)
	refuse(t, g.Skip(), ErrNoRound)
}

func TestSkipGivesNoPoints(t *testing.T) {
	g := started(t, 4, ShortLength, 1)
	g.voteWith(t, 2, 1)
	must(t, g.Skip())
	for id, s := range g.Scores {
		if s != 0 {
			t.Errorf("%s scores %d", id, s)
		}
	}
	if len(g.Votes) != 0 || g.Current != 1 {
		t.Errorf("round %d keeps votes %v", g.Current, g.Votes)
	}
}

func TestStartRequiresReadyPlayers(t *testing.T) {
	refuse(t, lobby(t, 2, FullLength, distinctTrack).Start(seeded(1)), ErrTooFewPlayers)
	g := lobby(t, 3, FullLength, distinctTrack)
	must(t, g.Reopen(playerID(1)))
	refuse(t, g.Start(seeded(1)), ErrNotReady)
	must(t, g.Remove(playerID(1)))
	refuse(t, g.Start(seeded(1)), ErrTooFewPlayers)
}

func TestJoinRules(t *testing.T) {
	g := New("ABCDEF", testHost, "", time.Unix(0, 0))
	refuse(t, g.Join("a", "Léa", "t", ""), ErrNotOpen)
	must(t, g.Open())
	must(t, g.Join("a", "  Léa ", "t", ""))
	refuse(t, g.Join("b", "LÉA", "u", ""), ErrNameTaken)
	refuse(t, g.Join("b", "  ", "u", ""), ErrNameMissing)
	for i := range MaxPlayers - 1 {
		must(t, g.Join(playerID(i), playerID(i), playerID(i), ""))
	}
	refuse(t, g.Join("z", "Zoé", "z", ""), ErrFull)
	must(t, g.Remove("a"))
	must(t, g.Join("b", "Léa", "u", ""))
	refuse(t, started(t, 3, ShortLength, 1).Join("z", "Zoé", "z", ""), ErrJoinClosed)
}

func TestListRules(t *testing.T) {
	g := New("ABCDEF", testHost, "", time.Unix(0, 0))
	must(t, g.Open())
	must(t, g.Join("a", "Léa", "t", ""))
	refuse(t, g.Submit("a"), ErrListPartial)
	refuse(t, g.SetPick("a", "Autre", Track{ID: "x"}), ErrUnknownTheme)
	for _, th := range g.Themes {
		must(t, g.SetPick("a", th, Track{ID: "x" + th, Title: "x" + th}))
		must(t, g.SetPick("a", th, Track{ID: "y" + th, Title: "y" + th}))
	}
	if len(g.Players[0].Picks) != ThemeCount {
		t.Fatalf("%d picks", len(g.Players[0].Picks))
	}
	must(t, g.Submit("a"))
	refuse(t, g.SetPick("a", g.Themes[0], Track{ID: "z"}), ErrListSent)
}

func TestSongServesOneThemeOfAList(t *testing.T) {
	g := New("ABCDEF", testHost, "", time.Unix(0, 0))
	must(t, g.Open())
	must(t, g.Join("a", "Léa", "t", ""))
	must(t, g.Join("b", "Zoé", "u", ""))
	first, second := g.Themes[0], g.Themes[1]
	song := Track{ID: "x", Title: "Désenchantée", Artist: "Mylène Farmer"}
	written, err := TypedTrack("desenchantee", "MYLENE FARMER")
	must(t, err)
	must(t, g.SetPick("a", first, song))
	for _, same := range []Track{song, {ID: "other entry", Title: song.Title, Artist: song.Artist}, written} {
		refuse(t, g.SetPick("a", second, same), errSongTwice(first))
		must(t, g.SetPick("a", first, same))
	}
	must(t, g.SetPick("a", second, Track{ID: "cover", Title: song.Title, Artist: "Kate Ryan"}))
	// Another player's list says nothing.
	must(t, g.SetPick("b", second, song))

	// A theme taken out of the evening frees its song.
	must(t, g.BackToSetup())
	must(t, g.Configure(g.Themes[1:], FullLength, ModeClassic))
	must(t, g.AddTheme("Un autre thème"))
	must(t, g.Open())
	must(t, g.SetPick("a", "Un autre thème", song))
}

func TestThemeChangeReopensList(t *testing.T) {
	g := lobby(t, 3, FullLength, distinctTrack)
	must(t, g.BackToSetup())
	refuse(t, g.Submit(playerID(0)), ErrListsClosed)
	must(t, g.Configure(append(slices.Clone(g.Themes[:5]), "Un thème à nous"), FullLength, ModeClassic))
	must(t, g.Open())
	v := g.PhoneView("token-"+playerID(0), start)
	if len(v.Me.Picks) != 5 || v.Me.Submitted || v.Players[0].Ready {
		t.Errorf("list after a theme change: %d picks, submitted %v", len(v.Me.Picks), v.Me.Submitted)
	}
}

func TestConfigure(t *testing.T) {
	g := New("ABCDEF", testHost, "", time.Unix(0, 0))
	refuse(t, g.Configure(g.Bank[:7], FullLength, ModeClassic), ErrTooManyThemes)
	must(t, g.Configure(g.Bank[:5], ShortLength, ModeClassic))
	refuse(t, g.Open(), ErrThemeCount)
	must(t, g.AddTheme("  À   nous "))
	if g.Themes[5] != "À nous" || g.Length != ShortLength {
		t.Errorf("themes %v, length %d", g.Themes, g.Length)
	}
	must(t, g.AddTheme("Encore un"))
	if len(g.Themes) != ThemeCount || !slices.Contains(g.Bank, "Encore un") {
		t.Error("a seventh theme must only join the bank")
	}
	must(t, g.Open())
	refuse(t, g.Configure(g.Themes, FullLength, ModeClassic), ErrNotInSetup)
}

func TestSeatRequest(t *testing.T) {
	g := started(t, 3, ShortLength, 1)
	refuse(t, g.RequestSeat("Inconnu", "new"), ErrNoSeat)
	must(t, g.RequestSeat("joueur 1", "stranger"))
	must(t, g.AnswerSeat(playerID(1), false))
	if g.ByToken("stranger") != nil {
		t.Fatal("a refused device got the seat")
	}
	must(t, g.RequestSeat("joueur 1", "new"))
	refuse(t, g.RequestSeat("joueur 1", "thief"), ErrSeatPending)
	if v := g.PhoneView("new", start); v.Me != nil || !v.SeatPending {
		t.Errorf("waiting device sees %+v", v)
	}
	must(t, g.AnswerSeat(playerID(1), true))
	if v := g.PhoneView("new", start); v.Me == nil || len(v.Me.Picks) != ThemeCount || v.SeatPending {
		t.Error("the new device must find the seat and its picks")
	}
	if g.ByToken("token-"+playerID(1)) != nil {
		t.Error("the old device keeps the seat")
	}
}

func TestSetAside(t *testing.T) {
	g := started(t, 12, FullLength, 5)
	r := g.Deck[0]
	culprit := r.Culprits[0]
	voter := g.wrongChoice()
	must(t, g.Vote(voter, 0, culprit, start))

	must(t, g.SetAside(voter))
	if len(g.Votes) != 0 {
		t.Error("the vote of a player set aside still counts")
	}
	refuse(t, g.Vote(voter, 0, culprit, start), ErrSetAside)
	must(t, g.SetAside(culprit))
	if !slices.Equal(g.Deck[0].Choices, r.Choices) || !slices.Equal(g.Deck[0].Culprits, r.Culprits) {
		t.Error("the current round must not change: it would point at the culprit")
	}
	if len(g.Deck) != 24 {
		t.Error("the total must not move during the vote")
	}
	must(t, g.BringBack(voter))
	must(t, g.Vote(voter, 0, culprit, start))
	must(t, g.Reveal())
	before := maps.Clone(g.Scores)
	must(t, g.SetAside(voter))
	if !maps.Equal(before, g.Scores) || len(g.Results[0].Votes) != 1 {
		t.Error("setting aside after the reveal changed points already given")
	}
	must(t, g.Next())
	if len(g.Deck) != 24-3 {
		t.Errorf("%d rounds left, want 21", len(g.Deck))
	}
	for _, later := range g.Deck[1:] {
		if slices.Contains(later.Choices, voter) || slices.Contains(later.Choices, culprit) || len(later.Choices) != 10 {
			t.Fatalf("choices %v", later.Choices)
		}
	}
}

func TestReturningPlayerIsPlayedAgain(t *testing.T) {
	g := started(t, 3, FullLength, 4)
	away := g.wrongChoice()
	must(t, g.SetAside(away))
	must(t, g.Skip())
	for _, r := range g.Deck[1:] {
		if slices.Contains(r.Choices, away) {
			t.Fatal("a player set aside is still offered")
		}
	}
	must(t, g.BringBack(away))
	must(t, g.Skip())
	for _, r := range g.Deck[2:] {
		if len(r.Choices) != 3 {
			t.Errorf("choices %v after the return", r.Choices)
		}
	}
}

func TestSkippedRematchKeepsTheRanking(t *testing.T) {
	g := started(t, 4, ShortLength, 3)
	g.voteWith(t, 1, 1)
	must(t, g.Reveal())
	must(t, g.Finish())
	scores := maps.Clone(g.Scores)
	must(t, g.Start(seeded(2)))
	for g.Phase == PhaseRound {
		must(t, g.Skip())
	}
	if !maps.Equal(scores, g.Scores) {
		t.Errorf("scores %v, want %v", g.Scores, scores)
	}
	if n := g.PhoneView("", start).Rounds; n != 1 {
		t.Errorf("the ranking announces %d rounds, want 1", n)
	}
}

func TestNoThemeLeftStaysReadable(t *testing.T) {
	g := New("CODE22", "host", "", time.Now())
	must(t, g.Configure(nil, FullLength, ModeClassic))
	for _, themes := range [][]string{g.Themes, nil} {
		g.Themes = themes
		data, err := json.Marshal(g.PhoneView("", start))
		must(t, err)
		if !strings.Contains(string(data), `"themes":[]`) {
			t.Errorf("view %s", data)
		}
	}
}

func TestFinishEarly(t *testing.T) {
	g := started(t, 4, FullLength, 3)
	refuse(t, lobby(t, 3, ShortLength, distinctTrack).Finish(), ErrNotPlaying)
	g.voteWith(t, 1, 1)
	must(t, g.Reveal())
	must(t, g.Next())
	must(t, g.Finish())
	if g.Phase != PhaseEnd || len(g.Deck) != 1 || len(g.Recap().Rounds) != 1 {
		t.Fatalf("phase %s, %d rounds", g.Phase, len(g.Deck))
	}
	played := 0
	for _, p := range g.Players {
		for _, k := range p.Picks {
			if k.Played {
				played++
			}
		}
	}
	if played != 2 {
		t.Errorf("%d picks used, want the 2 that were heard", played)
	}

	scores := maps.Clone(g.Scores)
	must(t, g.Start(seeded(2)))
	rec := g.Recap()
	if !rec.HasRecap || len(rec.Rounds) != 1 {
		t.Error("the rematch hides the finished game")
	}
	for _, p := range rec.Players {
		if *p.Score != scores[p.ID] {
			t.Errorf("%s has %d points in the recap, want %d", p.ID, *p.Score, scores[p.ID])
		}
	}
	must(t, g.Finish())
	if !maps.Equal(scores, g.Scores) {
		t.Error("an abandoned rematch erased the ranking")
	}
}

func TestSetAsideCoCulprit(t *testing.T) {
	g := lobby(t, 5, ShortLength, func(p, theme int) string {
		if p < 2 {
			return fmt.Sprintf("shared-%d", theme)
		}
		return distinctTrack(p, theme)
	})
	rnd := seeded(1)
	must(t, g.Start(rnd))
	for i, r := range g.Deck {
		if len(r.Culprits) == 2 {
			g.Deck[0], g.Deck[i] = g.Deck[i], g.Deck[0]
			g.Deck = append([]Round{g.Deck[1]}, append([]Round{g.Deck[0]}, g.Deck[2:]...)...)
			break
		}
	}
	rounds := len(g.Deck)
	must(t, g.SetAside(playerID(0)))
	must(t, g.Skip())
	if len(g.Deck) != rounds || !slices.Equal(g.Deck[1].Culprits, []string{playerID(1)}) {
		t.Errorf("deck %+v", g.Deck)
	}
}

// Two games identical but for the culprit must give identical pages before the reveal.
func TestViewsDoNotDependOnCulprit(t *testing.T) {
	pages := func(g *Game) []string {
		out := []string{}
		add := func(v any) {
			b, err := json.Marshal(v)
			must(t, err)
			out = append(out, string(b))
		}
		add(g.HostView(func(string) bool { return true }, start))
		add(g.PhoneView("", start))
		add(g.Summary())
		add(g.Recap())
		for _, p := range g.Players {
			add(g.PhoneView(p.TokenHash, start))
		}
		return out
	}
	for _, mode := range []Mode{ModeClassic, ModeTimer} {
		a, b := started(t, 12, FullLength, 9), started(t, 12, FullLength, 9)
		for _, g := range []*Game{a, b} {
			if mode == ModeTimer {
				timer(t, g)
			}
		}
		b.Deck[0].Culprits = []string{b.wrongChoice()}
		for i := 1; i < len(b.Deck); i++ {
			b.Deck[i].Culprits = []string{playerID(i % 12)}
		}
		for _, g := range []*Game{a, b} {
			must(t, g.Vote(playerID(3), 0, g.Deck[0].Choices[0], start))
			must(t, g.SetAside(a.Deck[0].Culprits[0]))
		}
		pa, pb := pages(a), pages(b)
		for i := range pa {
			if pa[i] != pb[i] {
				t.Errorf("page %d depends on the culprit:\n%s\n%s", i, pa[i], pb[i])
			}
		}
		track := a.Deck[0].Track.ID
		if !strings.Contains(pa[0], track) {
			t.Error("the TV lacks the track to play")
		}
		for _, p := range a.Players {
			b, err := json.Marshal(a.PhoneView(p.TokenHash, start).Round)
			must(t, err)
			if strings.Contains(string(b), `"`+track+`"`) {
				t.Error("a phone receives the current track's identifier")
			}
		}
	}
}

func typed(t *testing.T, title, artist string) Track {
	t.Helper()
	track, err := TypedTrack(title, artist)
	must(t, err)
	return track
}

func TestTypedTracks(t *testing.T) {
	song := typed(t, "  Voyage,  voyage ", "Desireless")
	if song.Title != "Voyage, voyage" || !song.Typed() || (Track{ID: "4uLU6hMCjMI75M1A2tKUQC"}).Typed() {
		t.Errorf("%+v", song)
	}
	for _, same := range [][2]string{{"voyage voyage", "DESIRELESS"}, {"Voyâge-Voyage !", "Désireless"}} {
		if got := typed(t, same[0], same[1]); got.ID != song.ID {
			t.Errorf("%q is another song: %s", same, got.ID)
		}
	}
	seen := map[string]bool{}
	for _, other := range [][2]string{{"22", "X"}, {"!!!", "X"}, {"???", "X"}, {"Катюша", "X"}, {"上を向いて歩こう", "X"}, {"a", "bc"}, {"ab", "c"}} {
		id := typed(t, other[0], other[1]).ID
		if seen[id] {
			t.Errorf("%q taken for another song", other)
		}
		seen[id] = true
	}
	for _, partial := range [][2]string{{"", "X"}, {"X", " "}} {
		_, err := TypedTrack(partial[0], partial[1])
		refuse(t, err, ErrSongPartial)
	}
}

func TestTypedSongsAreDealtLikeOthers(t *testing.T) {
	g := lobby(t, 3, FullLength, distinctTrack)
	for i := range g.Players {
		p := &g.Players[i]
		p.Picks[0].Track = typed(t, "Même chanson", "Artiste")
		p.Picks[1].Track = typed(t, "Chanson "+p.Name, "Artiste")
	}
	g.Length = LongLength
	must(t, g.Start(seeded(1)))
	rounds := map[string]int{}
	for i, r := range g.Deck {
		rounds[r.Theme]++
		if shared := r.Theme == g.Themes[0]; (len(r.Culprits) == 3) != shared {
			t.Errorf("%s: culprits %v", r.Track.Title, r.Culprits)
		}
		g.Current = i
		if tv := g.HostView(func(string) bool { return false }, start).TV; (tv.TrackID == "") != r.Track.Typed() {
			t.Errorf("%s: track %q sent to the TV", r.Track.Title, tv.TrackID)
		}
	}
	if rounds[g.Themes[0]] != 1 || rounds[g.Themes[1]] != 3 {
		t.Errorf("rounds %v", rounds)
	}
}

func TestRecapKeepsUnplayedPicksSecret(t *testing.T) {
	g := started(t, 3, ShortLength, 2)
	for g.Phase != PhaseEnd {
		if n := len(g.Recap().Rounds); n != 0 {
			t.Fatalf("recap shows %d rounds during the game", n)
		}
		g.voteWith(t, 1, 1)
		must(t, g.Reveal())
		must(t, g.Next())
	}
	if n := len(g.Recap().Rounds); n != 3 {
		t.Errorf("recap has %d rounds, want 3", n)
	}
}
