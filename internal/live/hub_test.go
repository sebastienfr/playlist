package live

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sebastienfr/playlist/internal/game"
)

const wait = 5 * time.Second

func next(t *testing.T, p *Page) {
	t.Helper()
	select {
	case <-p.Changed:
	case <-time.After(wait):
		t.Fatal("no signal")
	}
}

func until(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(wait); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("still waiting: %s", what)
		}
	}
}

func TestPagesShareOneListener(t *testing.T) {
	versions := make(chan *game.Game)
	var listeners atomic.Int32
	h := NewHub(func(ctx context.Context, _ string, onChange func(*game.Game)) error {
		listeners.Add(1)
		defer listeners.Add(-1)
		for {
			select {
			case g := <-versions:
				onChange(g)
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}, slog.New(slog.DiscardHandler))

	tv, phone := h.Open("ABCDEF", ""), h.Open("ABCDEF", "seat")
	if _, ok := tv.Latest(); ok {
		t.Error("a version before the first snapshot")
	}
	versions <- &game.Game{Title: "one"}
	for _, p := range []*Page{tv, phone} {
		until(t, "version one", func() bool { g, ok := p.Latest(); return ok && g.Title == "one" })
		next(t, p)
	}
	if listeners.Load() != 1 {
		t.Errorf("%d listeners for one session", listeners.Load())
	}
	if !tv.SeatOpen("seat") || tv.SeatOpen("other") {
		t.Error("wrong presence")
	}
	phone.Close()
	next(t, tv)
	if tv.SeatOpen("seat") {
		t.Error("a closed page still counts as present")
	}
	tv.Close()
	until(t, "the listener to stop", func() bool { return listeners.Load() == 0 })
}

func TestListenerRestartsAfterFailure(t *testing.T) {
	var calls atomic.Int32
	h := NewHub(func(ctx context.Context, _ string, onChange func(*game.Game)) error {
		if calls.Add(1) == 1 {
			return errors.New("lost")
		}
		onChange(&game.Game{Title: "back"})
		<-ctx.Done()
		return ctx.Err()
	}, slog.New(slog.DiscardHandler))
	p := h.Open("ABCDEF", "")
	defer p.Close()
	until(t, "the listener to come back", func() bool { g, ok := p.Latest(); return ok && g.Title == "back" })
}
