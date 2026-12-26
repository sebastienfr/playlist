package game

import (
	"slices"
	"testing"
	"time"
)

func after(seconds float64) time.Time {
	return start.Add(time.Duration(seconds * float64(time.Second)))
}

// timer turns a game just started into one in timer mode, its clock running.
func timer(t *testing.T, g *Game) {
	t.Helper()
	g.Mode = ModeTimer
	must(t, g.RunClock(true, start))
}

func innocents(g *Game) []string {
	return slices.DeleteFunc(everyone(g), func(id string) bool { return slices.Contains(g.culprits(), id) })
}

func TestSpeedPoints(t *testing.T) {
	g := started(t, 10, ShortLength, 1)
	timer(t, g)
	culprit, voters := g.culprits()[0], innocents(g)
	answers := []struct {
		at     float64
		points int
	}{{0, 5}, {5.9, 5}, {6, 4}, {12, 3}, {18, 2}, {24, 1}, {29.9, 1}, {31, 1}}
	for i, a := range answers {
		must(t, g.Vote(voters[i], 0, culprit, after(a.at)))
	}
	must(t, g.Vote(voters[8], 0, g.wrongChoice(), after(1)))
	must(t, g.Vote(culprit, 0, culprit, after(1)))
	if g.Phase != PhaseReveal {
		t.Fatal("not revealed once everyone answered")
	}
	for i, a := range answers {
		if got := g.Scores[voters[i]]; got != a.points {
			t.Errorf("found after %v s: %d points, want %d", a.at, got, a.points)
		}
	}
	if g.Scores[voters[8]] != 0 || g.Scores[culprit] != 1 {
		t.Errorf("misled %d, culprit %d", g.Scores[voters[8]], g.Scores[culprit])
	}
}

func TestAnswerIsFinal(t *testing.T) {
	g := started(t, 4, ShortLength, 1)
	timer(t, g)
	voter, culprit, wrong := innocents(g)[0], g.culprits()[0], g.wrongChoice()
	must(t, g.Vote(voter, 0, culprit, after(1)))
	must(t, g.Vote(voter, 0, culprit, after(20)))
	refuse(t, g.Vote(voter, 0, wrong, after(20)), ErrAnswered)
	if me := g.PhoneView("token-"+voter, after(20)).Me; me.Vote != culprit || me.Stake != 5 {
		t.Errorf("%+v", me)
	}
}

func TestClockStopsWithTheMusic(t *testing.T) {
	g := started(t, 4, ShortLength, 1)
	refuse(t, g.RunClock(true, start), ErrNoRound)
	g.Mode = ModeTimer
	voter, culprit := innocents(g)[0], g.culprits()[0]
	refuse(t, g.Vote(voter, 0, culprit, start), ErrClockStopped)
	must(t, g.RunClock(true, start))
	must(t, g.RunClock(true, after(3)))
	must(t, g.RunClock(false, after(5)))
	must(t, g.RunClock(false, after(50)))
	refuse(t, g.Vote(voter, 0, culprit, after(60)), ErrClockStopped)
	must(t, g.RunClock(true, after(100)))
	if c := g.PhoneView("", after(102)).Clock; c == nil || *c != (ClockView{Spent: 7000, Running: true}) {
		t.Errorf("%+v", c)
	}
	must(t, g.Vote(voter, 0, culprit, after(102)))
	must(t, g.Reveal())
	if g.Scores[voter] != 4 {
		t.Errorf("%d points, want 4", g.Scores[voter])
	}
	must(t, g.Next())
	if c := g.PhoneView("", after(110)).Clock; c == nil || *c != (ClockView{}) {
		t.Errorf("the next round starts at %+v", c)
	}
}

func TestTimeRunsOutWithoutAnswers(t *testing.T) {
	g := started(t, 4, ShortLength, 1)
	timer(t, g)
	must(t, g.Reveal())
	for id, s := range g.Scores {
		if s != 0 {
			t.Errorf("%s scores %d", id, s)
		}
	}
}

func TestSettingAsideTheLastAwaitedReveals(t *testing.T) {
	g := started(t, 4, ShortLength, 1)
	timer(t, g)
	ids := everyone(g)
	for _, id := range ids[1:] {
		must(t, g.Vote(id, 0, g.culprits()[0], after(1)))
	}
	must(t, g.SetAside(ids[0]))
	if g.Phase != PhaseReveal {
		t.Errorf("still in %s", g.Phase)
	}
}

func TestModeIsChosenInSetup(t *testing.T) {
	g := New("ABCDEF", testHost, "", start)
	for _, tt := range []struct{ asked, want Mode }{{ModeTimer, ModeTimer}, {"", ModeClassic}, {"other", ModeClassic}} {
		must(t, g.Configure(g.Themes, FullLength, tt.asked))
		if got := g.PhoneView("", start).Mode; got != tt.want {
			t.Errorf("%q gives %q", tt.asked, got)
		}
	}
	g.Mode = ""
	if got := g.PhoneView("", start).Mode; got != ModeClassic {
		t.Errorf("an older session is in %q mode", got)
	}
}
