package store

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sebastienfr/playlist/internal/config"
	"github.com/sebastienfr/playlist/internal/firestoreclient"
	"github.com/sebastienfr/playlist/internal/game"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	if os.Getenv(config.KeyEmulatorHost) == "" {
		t.Skipf("%s not set", config.KeyEmulatorHost)
	}
	client, err := firestoreclient.New(context.Background(), "playlist-store-"+strings.ToLower(rand.Text()[:8]), config.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return New(client, time.Now)
}

func TestSimultaneousVotesAreAllKept(t *testing.T) {
	s, ctx := newStore(t), t.Context()
	g, err := s.Create(ctx, "seb", "Noël")
	if err != nil {
		t.Fatal(err)
	}
	const players = 12
	err = s.Update(ctx, g.Code, func(g *game.Game) error {
		g.Phase = game.PhaseRound
		g.Deck = []game.Round{{Theme: "t", Culprits: []string{"p0"}, Choices: []string{"p0", "p1"}}}
		for i := range players {
			g.Players = append(g.Players, game.Player{ID: fmt.Sprintf("p%d", i), Name: fmt.Sprint(i)})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range players {
		wg.Go(func() {
			if err := s.Update(ctx, g.Code, func(g *game.Game) error { return g.Vote(fmt.Sprintf("p%d", i), 0, "p1", time.Now()) }); err != nil {
				t.Errorf("vote %d: %v", i, err)
			}
		})
	}
	wg.Wait()
	got, err := New(s.client, time.Now).Get(ctx, g.Code)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Votes) != players || got.Title != "Noël" || len(got.Themes) != game.ThemeCount {
		t.Errorf("read back %d votes, title %q, %d themes", len(got.Votes), got.Title, len(got.Themes))
	}
}

func TestRefusedChangeStoresNothing(t *testing.T) {
	s, ctx := newStore(t), t.Context()
	g, err := s.Create(ctx, "seb", "")
	if err != nil {
		t.Fatal(err)
	}
	err = s.Update(ctx, g.Code, func(g *game.Game) error {
		g.Title = "changed"
		return game.ErrNoVote
	})
	if !errors.Is(err, game.ErrNoVote) {
		t.Fatalf("err = %v, want the refusal", err)
	}
	if got, _ := s.Get(ctx, g.Code); got.Title != "" {
		t.Error("a refused change was stored")
	}
}

func TestCodeCollision(t *testing.T) {
	s, ctx := newStore(t), t.Context()
	next := []string{"AAAAAA", "AAAAAA", "BBBBBB"}
	s.newCode = func() (string, error) {
		code := next[0]
		next = next[1:]
		return code, nil
	}
	for _, want := range []string{"AAAAAA", "BBBBBB"} {
		g, err := s.Create(ctx, "seb", "")
		if err != nil || g.Code != want {
			t.Fatalf("created %v, %v, want %s", g, err, want)
		}
	}
}

func TestListAndDelete(t *testing.T) {
	s, ctx := newStore(t), t.Context()
	clock := time.Now()
	s.now = func() time.Time { clock = clock.Add(time.Minute); return clock }
	first, _ := s.Create(ctx, "seb", "")
	second, _ := s.Create(ctx, "seb", "")
	if _, err := s.Create(ctx, "other", ""); err != nil {
		t.Fatal(err)
	}
	games, err := s.ListByHost(ctx, "seb")
	if err != nil || len(games) != 2 || games[0].Code != second.Code {
		t.Fatalf("list %v, %v", games, err)
	}
	if err := s.Delete(ctx, first.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, first.Code); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted session: %v", err)
	}
	if err := s.Update(ctx, first.Code, func(*game.Game) error { return nil }); !errors.Is(err, ErrNotFound) {
		t.Errorf("update of a deleted session: %v", err)
	}
}

func TestWatch(t *testing.T) {
	s := newStore(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	g, err := s.Create(ctx, "seb", "")
	if err != nil {
		t.Fatal(err)
	}
	seen := make(chan *game.Game, 10)
	go func() { _ = s.Watch(ctx, g.Code, func(g *game.Game) { seen <- g }) }()
	if v := <-seen; v == nil || v.Phase != game.PhaseSetup {
		t.Fatalf("first version %+v", v)
	}
	if err := s.Update(ctx, g.Code, (*game.Game).Open); err != nil {
		t.Fatal(err)
	}
	if v := <-seen; v == nil || v.Phase != game.PhaseLobby {
		t.Fatalf("second version %+v", v)
	}
	if err := s.Delete(ctx, g.Code); err != nil {
		t.Fatal(err)
	}
	if v := <-seen; v != nil {
		t.Fatalf("deleted session still seen: %+v", v)
	}
}
