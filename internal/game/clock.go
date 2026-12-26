package game

import (
	"slices"
	"time"
)

// Mode is how the players answer and score.
type Mode string

const (
	ModeClassic Mode = "classic"
	ModeTimer   Mode = "timer"
)

const (
	topPoints = 5
	lowPoints = 1
	// The points at stake lose one at each step of the listening time.
	pointStep = 6000
)

// Clock measures the listening time of a round, without its pauses.
type Clock struct {
	// Spent is in milliseconds, before Since.
	Spent int `firestore:"spent"`
	// Since is zero while the clock is stopped.
	Since time.Time `firestore:"since"`
}

func (c Clock) running() bool { return !c.Since.IsZero() }

func (c Clock) at(now time.Time) int {
	if !c.running() {
		return c.Spent
	}
	return c.Spent + max(0, int(now.Sub(c.Since).Milliseconds()))
}

func speedPoints(spent int) int { return max(lowPoints, topPoints-spent/pointStep) }

// timed is false for the sessions stored before the modes existed.
func (g *Game) timed() bool { return g.Mode == ModeTimer }

// RunClock follows the music: answers are only taken while the clock runs.
func (g *Game) RunClock(running bool, now time.Time) error {
	if g.Phase != PhaseRound || !g.timed() {
		return ErrNoRound
	}
	switch {
	case running && !g.Clock.running():
		g.Clock.Since = now
	case !running && g.Clock.running():
		g.Clock = Clock{Spent: g.Clock.at(now)}
	}
	return nil
}

// answer records a final answer, and reveals once nobody is awaited.
func (g *Game) answer(playerID, choice string, now time.Time) error {
	if given := g.Votes[playerID]; given != "" {
		if given == choice {
			return nil
		}
		return ErrAnswered
	}
	if !g.Clock.running() {
		return ErrClockStopped
	}
	if g.Votes == nil {
		g.Votes = map[string]string{}
	}
	if g.Times == nil {
		g.Times = map[string]int{}
	}
	g.Votes[playerID], g.Times[playerID] = choice, g.Clock.at(now)
	return g.revealIfComplete()
}

func (g *Game) revealIfComplete() error {
	awaited := slices.ContainsFunc(g.active(), func(p *Player) bool { return g.Votes[p.ID] == "" })
	if !g.timed() || awaited || len(g.Votes) == 0 {
		return nil
	}
	return g.Reveal()
}

func (g *Game) clearVotes() { g.Votes, g.Times, g.Clock = nil, nil, Clock{} }

// ClockView lets a page count by itself from the moment it receives it.
type ClockView struct {
	Spent   int  `json:"spent"`
	Running bool `json:"running"`
}

func (g *Game) clockView(now time.Time) *ClockView {
	if g.Phase != PhaseRound || !g.timed() {
		return nil
	}
	return &ClockView{Spent: g.Clock.at(now), Running: g.Clock.running()}
}
