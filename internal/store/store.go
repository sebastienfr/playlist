// Package store keeps each session as one Firestore document.
package store

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"hash/fnv"
	"math/big"
	"slices"
	"strings"
	"sync"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/sebastienfr/playlist/internal/firestoreclient"
	"github.com/sebastienfr/playlist/internal/game"
)

const (
	gamesCollection = "games"
	fieldHost       = "host"

	themesCollection = "themes"
	fieldThemes      = "themes"

	// CodeAlphabet leaves out 0/O and 1/I/L, easy to confuse on a TV.
	CodeAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"
	CodeLength   = 6

	createAttempts = 5
	lockStripes    = 64
)

var ErrNotFound = errors.New("session not found")

type Store struct {
	client  *firestore.Client
	now     func() time.Time
	newCode func() (string, error)
	locks   [lockStripes]sync.Mutex
}

func New(client *firestore.Client, now func() time.Time) *Store {
	return &Store{client: client, now: now, newCode: randomCode}
}

func randomCode() (string, error) {
	b := make([]byte, CodeLength)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(CodeAlphabet))))
		if err != nil {
			return "", err
		}
		b[i] = CodeAlphabet[n.Int64()]
	}
	return string(b), nil
}

// ValidCode tells whether a session could have this code.
func ValidCode(code string) bool {
	return len(code) == CodeLength && strings.Trim(code, CodeAlphabet) == ""
}

func (s *Store) ref(code string) *firestore.DocumentRef {
	return s.client.Collection(gamesCollection).Doc(code)
}

// Create stores a new session under a code nobody uses, with the host's own themes.
func (s *Store) Create(ctx context.Context, host, title string) (*game.Game, error) {
	own, err := s.hostThemes(ctx, host)
	if err != nil {
		return nil, err
	}
	for range createAttempts {
		code, err := s.newCode()
		if err != nil {
			return nil, err
		}
		g := game.New(code, host, title, s.now())
		g.AddOwn(own)
		_, err = s.ref(code).Create(ctx, g)
		if err == nil {
			return g, nil
		}
		if status.Code(err) != codes.AlreadyExists {
			return nil, err
		}
	}
	return nil, fmt.Errorf("no free session code after %d attempts", createAttempts)
}

func (s *Store) hostThemes(ctx context.Context, host string) ([]string, error) {
	snap, err := s.client.Collection(themesCollection).Doc(host).Get(ctx)
	if firestoreclient.IsMissing(snap, err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var kept struct {
		Themes []string `firestore:"themes"`
	}
	return kept.Themes, snap.DataTo(&kept)
}

// KeepTheme offers a theme on the host's next evenings.
func (s *Store) KeepTheme(ctx context.Context, host, theme string) error {
	return s.changeThemes(ctx, host, firestore.ArrayUnion(theme))
}

func (s *Store) ForgetTheme(ctx context.Context, host, theme string) error {
	return s.changeThemes(ctx, host, firestore.ArrayRemove(theme))
}

func (s *Store) changeThemes(ctx context.Context, host string, change any) error {
	_, err := s.client.Collection(themesCollection).Doc(host).Set(ctx, map[string]any{fieldThemes: change}, firestore.MergeAll)
	return err
}

func (s *Store) Get(ctx context.Context, code string) (*game.Game, error) {
	snap, err := s.ref(code).Get(ctx)
	return decode(snap, err)
}

func decode(snap *firestore.DocumentSnapshot, err error) (*game.Game, error) {
	if firestoreclient.IsMissing(snap, err) || (err == nil && !snap.Exists()) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	g := &game.Game{}
	return g, snap.DataTo(g)
}

// Update applies change in a transaction and stores nothing when it fails.
// Updates of one session queue here first: a burst of votes would otherwise
// exhaust the transaction's retries.
func (s *Store) Update(ctx context.Context, code string, change func(*game.Game) error) error {
	lock := s.lock(code)
	lock.Lock()
	defer lock.Unlock()
	ref := s.ref(code)
	return s.client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		g, err := decode(tx.Get(ref))
		if err != nil {
			return err
		}
		if err := change(g); err != nil {
			return err
		}
		return tx.Set(ref, g)
	})
}

func (s *Store) lock(code string) *sync.Mutex {
	h := fnv.New32a()
	_, _ = h.Write([]byte(code))
	return &s.locks[h.Sum32()%lockStripes]
}

// ListByHost returns the host's sessions, newest first.
func (s *Store) ListByHost(ctx context.Context, host string) ([]*game.Game, error) {
	snaps, err := s.client.Collection(gamesCollection).Where(fieldHost, "==", host).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	games := make([]*game.Game, 0, len(snaps))
	for _, snap := range snaps {
		g, err := decode(snap, nil)
		if err != nil {
			return nil, err
		}
		games = append(games, g)
	}
	slices.SortFunc(games, func(a, b *game.Game) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return games, nil
}

func (s *Store) Delete(ctx context.Context, code string) error {
	_, err := s.ref(code).Delete(ctx)
	return err
}

// Watch calls onChange with every version of the session, nil once deleted,
// until ctx ends or the listener fails.
func (s *Store) Watch(ctx context.Context, code string, onChange func(*game.Game)) error {
	it := s.ref(code).Snapshots(ctx)
	defer it.Stop()
	for {
		snap, err := it.Next()
		if err != nil {
			return err
		}
		g, err := decode(snap, nil)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if err != nil {
			g = nil
		}
		onChange(g)
	}
}
