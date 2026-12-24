package game

import (
	"math/rand/v2"
	"slices"
)

const (
	dealAttempts  = 50
	orderAttempts = 20
	culpritWeight = 3
)

// turn makes one player the culprit with one of their picks.
type turn struct {
	player *Player
	pick   int
}

// deal chooses the rounds: equal turns, balanced themes, nothing already played.
func (g *Game) deal(rnd *rand.Rand) ([]Round, error) {
	players := g.active()
	var best []turn
	lowest := -1
	for range dealAttempts {
		turns, spread := g.drawTurns(players, rnd)
		if lowest < 0 || spread < lowest {
			best, lowest = turns, spread
		}
		if lowest <= 1 {
			break
		}
	}
	if len(best) == 0 {
		return nil, ErrAllPlayed
	}
	rounds := make([]Round, 0, len(best))
	for _, t := range best {
		pick := t.player.Picks[t.pick]
		r := Round{Theme: pick.Theme, Track: pick.Track}
		for i := range g.Players {
			p := &g.Players[i]
			if k := p.samePick(pick); k >= 0 {
				p.Picks[k].Played = true
				if !p.Away {
					r.Culprits = append(r.Culprits, p.ID)
				}
			}
		}
		r.Choices = g.choices(r.Culprits, rnd)
		rounds = append(rounds, r)
	}
	return arrange(rounds, rnd), nil
}

// drawTurns also returns the gap between the most and least drawn themes.
func (g *Game) drawTurns(players []*Player, rnd *rand.Rand) ([]turn, int) {
	var turns []turn
	count := map[string]int{}
	taken := map[string]int{}
	drawn := map[[2]string]bool{}
	for lap := range g.Length {
		for _, p := range shuffled(players, rnd) {
			if taken[p.ID] > lap {
				continue
			}
			choice := -1
			for _, i := range rnd.Perm(len(p.Picks)) {
				k := p.Picks[i]
				if k.Played || !slices.Contains(g.Themes, k.Theme) || drawn[[2]string{k.Theme, k.Track.ID}] {
					continue
				}
				if choice < 0 || count[k.Theme] < count[p.Picks[choice].Theme] {
					choice = i
				}
			}
			if choice < 0 {
				continue
			}
			pick := p.Picks[choice]
			turns = append(turns, turn{p, choice})
			count[pick.Theme]++
			drawn[[2]string{pick.Theme, pick.Track.ID}] = true
			for _, q := range players {
				if q.samePick(pick) >= 0 {
					taken[q.ID]++
				}
			}
		}
	}
	low, high := len(turns), 0
	for _, t := range g.Themes {
		low, high = min(low, count[t]), max(high, count[t])
	}
	return turns, high - low
}

func (p *Player) samePick(k Pick) int {
	return slices.IndexFunc(p.Picks, func(o Pick) bool { return o.Theme == k.Theme && o.Track.ID == k.Track.ID })
}

// choices adds random decoys to the culprits.
func (g *Game) choices(culprits []string, rnd *rand.Rand) []string {
	names := slices.Clone(culprits)
	for _, p := range shuffled(g.active(), rnd) {
		if len(names) >= MaxChoices {
			break
		}
		if !slices.Contains(names, p.ID) {
			names = append(names, p.ID)
		}
	}
	return shuffled(names, rnd)
}

// arrange avoids the same theme or a shared culprit in consecutive rounds.
func arrange(rounds []Round, rnd *rand.Rand) []Round {
	var best []Round
	lowest := -1
	for range orderAttempts {
		order := shuffled(rounds, rnd)
		cost := orderCost(order)
		for improved := true; improved && cost > 0; {
			improved = false
			for i := range order {
				for j := i + 1; j < len(order); j++ {
					order[i], order[j] = order[j], order[i]
					if c := orderCost(order); c < cost {
						cost, improved = c, true
					} else {
						order[i], order[j] = order[j], order[i]
					}
				}
			}
		}
		if lowest < 0 || cost < lowest {
			best, lowest = order, cost
		}
		if lowest == 0 {
			break
		}
	}
	return best
}

func orderCost(rounds []Round) int {
	cost := 0
	for i := 1; i < len(rounds); i++ {
		if rounds[i].Theme == rounds[i-1].Theme {
			cost++
		}
		if slices.ContainsFunc(rounds[i].Culprits, func(id string) bool { return slices.Contains(rounds[i-1].Culprits, id) }) {
			cost += culpritWeight
		}
	}
	return cost
}

func shuffled[T any](in []T, rnd *rand.Rand) []T {
	out := slices.Clone(in)
	rnd.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}
