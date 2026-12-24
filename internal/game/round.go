package game

import (
	"math/rand/v2"
	"slices"
)

const (
	finderPoints = 2
	discreetGain = 3
	unmaskedGain = 1
)

// Start begins the game from the lobby, or a rematch with the picks left.
func (g *Game) Start(rnd *rand.Rand) error {
	if g.Phase != PhaseLobby && g.Phase != PhaseEnd {
		return ErrStarted
	}
	players := g.active()
	if len(players) < MinPlayers {
		return ErrTooFewPlayers
	}
	for _, p := range players {
		if !g.ready(p) {
			return ErrNotReady
		}
	}
	deck, err := g.deal(rnd)
	if err != nil {
		return err
	}
	if g.Phase == PhaseEnd {
		g.Finished, g.FinalScores = len(g.Results), g.Scores
	}
	g.Deck, g.Current, g.Votes, g.Phase = deck, 0, nil, PhaseRound
	g.Scores = make(map[string]int, len(g.Players))
	for _, p := range g.Players {
		g.Scores[p.ID] = 0
	}
	return nil
}

func (g *Game) Vote(playerID string, round int, choice string) error {
	p := g.Player(playerID)
	switch {
	case p == nil:
		return ErrUnknownPlayer
	case p.Away:
		return ErrSetAside
	case g.Phase != PhaseRound || round != g.Current:
		return ErrVoteClosed
	case !slices.Contains(g.Deck[g.Current].Choices, choice):
		return ErrBadChoice
	}
	if g.Votes == nil {
		g.Votes = map[string]string{}
	}
	g.Votes[playerID] = choice
	return nil
}

func (g *Game) Reveal() error {
	if g.Phase != PhaseRound {
		return ErrNoRound
	}
	if len(g.Votes) == 0 {
		return ErrNoVote
	}
	r := g.Deck[g.Current]
	res := Result{Round: r}
	for _, p := range g.Players {
		choice, voted := g.Votes[p.ID]
		if !voted || slices.Contains(r.Culprits, p.ID) {
			continue
		}
		res.Votes = append(res.Votes, Vote{Voter: p.ID, Choice: choice})
		if slices.Contains(r.Culprits, choice) {
			res.Found++
			g.Scores[p.ID] += finderPoints
		}
	}
	res.Gain = culpritGain(res.Found, len(res.Votes))
	for _, id := range r.Culprits {
		g.Scores[id] += res.Gain
	}
	g.Results = append(g.Results, res)
	g.Phase = PhaseReveal
	return nil
}

func culpritGain(found, voters int) int {
	switch {
	case found == 0 || found == voters:
		return 0
	case 2*found <= voters:
		return discreetGain
	default:
		return unmaskedGain
	}
}

// Skip leaves the current round without points.
func (g *Game) Skip(rnd *rand.Rand) error {
	if g.Phase != PhaseRound {
		return ErrNoRound
	}
	g.advance(rnd)
	return nil
}

func (g *Game) Next(rnd *rand.Rand) error {
	if g.Phase != PhaseReveal {
		return ErrNotRevealed
	}
	g.advance(rnd)
	return nil
}

func (g *Game) advance(rnd *rand.Rand) {
	g.settle(rnd)
	g.Votes = nil
	if g.Current+1 < len(g.Deck) {
		g.Current++
		g.Phase = PhaseRound
		return
	}
	g.end()
}

// end closes the game; a rematch that revealed nothing leaves the ranking as it was.
func (g *Game) end() {
	g.Votes, g.Phase = nil, PhaseEnd
	if g.Finished > 0 && len(g.Results) == g.Finished {
		g.Scores = g.FinalScores
	}
}

// SetAside stops waiting for a player who left. The later rounds follow only
// once the current one is over: a shorter deck would point at the culprit.
func (g *Game) SetAside(id string) error {
	if !g.inRound() {
		return ErrNotPlaying
	}
	p := g.Player(id)
	if p == nil {
		return ErrUnknownPlayer
	}
	p.Away = true
	if g.Phase == PhaseRound {
		delete(g.Votes, id)
	}
	return nil
}

// BringBack lets a set-aside player vote again; rounds already dropped stay out.
func (g *Game) BringBack(id string) error {
	p := g.Player(id)
	if p == nil {
		return ErrUnknownPlayer
	}
	p.Away = false
	return nil
}

// settle fits the later rounds to the players still there. Nobody has seen their
// names yet: drawing all of them again keeps a returning player from standing out.
func (g *Game) settle(rnd *rand.Rand) {
	deck := slices.Clone(g.Deck[:g.Current+1])
	for _, r := range g.Deck[g.Current+1:] {
		culprits := g.holders(r)
		if len(culprits) == 0 {
			g.release(r)
			continue
		}
		r.Culprits, r.Choices = culprits, g.choices(culprits, rnd)
		deck = append(deck, r)
	}
	g.Deck = deck
}

// holders lists the players still there who picked the round's track.
func (g *Game) holders(r Round) []string {
	var ids []string
	for _, p := range g.active() {
		if p.samePick(Pick{Theme: r.Theme, Track: r.Track}) >= 0 {
			ids = append(ids, p.ID)
		}
	}
	return ids
}

// release makes the picks of a round nobody heard playable again.
func (g *Game) release(r Round) {
	for i := range g.Players {
		p := &g.Players[i]
		if k := p.samePick(Pick{Theme: r.Theme, Track: r.Track}); k >= 0 {
			p.Picks[k].Played = false
		}
	}
}

// Finish ends the game early; the round not revealed yet gives no points.
func (g *Game) Finish() error {
	if !g.inRound() {
		return ErrNotPlaying
	}
	for _, r := range g.Deck[g.Current+1:] {
		g.release(r)
	}
	revealed := g.Current
	if g.Phase == PhaseReveal {
		revealed++
	}
	g.Deck = g.Deck[:revealed]
	g.end()
	return nil
}

func (g *Game) canRematch() bool {
	players := g.active()
	if g.Phase != PhaseEnd || len(players) < MinPlayers {
		return false
	}
	return slices.ContainsFunc(players, func(p *Player) bool {
		return slices.ContainsFunc(p.Picks, func(k Pick) bool { return !k.Played && slices.Contains(g.Themes, k.Theme) })
	})
}
