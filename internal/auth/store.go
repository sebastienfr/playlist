package auth

import (
	"context"
	"errors"
	"time"

	"cloud.google.com/go/firestore"

	"github.com/sebastienfr/playlist/internal/firestoreclient"
)

const (
	usersCollection       = "users"
	sessionsCollection    = "sessions"
	loginLimitsCollection = "login_limits"
	fieldPasswordHash     = "password_hash"
	fieldUserID           = "user_id"
)

var (
	ErrNotFound = errors.New("not found")
	ErrExists   = errors.New("already exists")
)

type userRecord struct {
	Login        string `firestore:"login"`
	PasswordHash string `firestore:"password_hash"`
}

type sessionRecord struct {
	UserID    string    `firestore:"user_id"`
	ExpiresAt time.Time `firestore:"expires_at"`
}

// Store persists users, sessions and login limits in Firestore.
type Store struct {
	client *firestore.Client
}

func NewStore(client *firestore.Client) *Store { return &Store{client: client} }

func (s *Store) users() *firestore.CollectionRef    { return s.client.Collection(usersCollection) }
func (s *Store) sessions() *firestore.CollectionRef { return s.client.Collection(sessionsCollection) }
func (s *Store) limits() *firestore.CollectionRef   { return s.client.Collection(loginLimitsCollection) }

// CreateUser adds an account; it never overwrites an existing one.
func (s *Store) CreateUser(ctx context.Context, login, passwordHash string) error {
	ref := s.users().Doc(login)
	return s.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if err == nil {
			return ErrExists
		}
		if !firestoreclient.IsMissing(snap, err) {
			return err
		}
		return tx.Create(ref, userRecord{Login: login, PasswordHash: passwordHash})
	})
}

// SetPassword replaces the password hash and deletes every session of the
// user. It returns the number of sessions revoked.
func (s *Store) SetPassword(ctx context.Context, login, passwordHash string) (int, error) {
	ref := s.users().Doc(login)
	err := s.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if firestoreclient.IsMissing(snap, err) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return tx.Update(ref, []firestore.Update{{Path: fieldPasswordHash, Value: passwordHash}})
	})
	if err != nil {
		return 0, err
	}
	return s.deleteUserSessions(ctx, login)
}

func (s *Store) user(ctx context.Context, login string) (userRecord, error) {
	var u userRecord
	snap, err := s.users().Doc(login).Get(ctx)
	if firestoreclient.IsMissing(snap, err) {
		return u, ErrNotFound
	}
	if err != nil {
		return u, err
	}
	return u, snap.DataTo(&u)
}

func (s *Store) createSession(ctx context.Context, id string, rec sessionRecord) error {
	_, err := s.sessions().Doc(id).Create(ctx, rec)
	return err
}

func (s *Store) session(ctx context.Context, id string) (sessionRecord, error) {
	var rec sessionRecord
	snap, err := s.sessions().Doc(id).Get(ctx)
	if firestoreclient.IsMissing(snap, err) {
		return rec, ErrNotFound
	}
	if err != nil {
		return rec, err
	}
	return rec, snap.DataTo(&rec)
}

func (s *Store) deleteSession(ctx context.Context, id string) error {
	_, err := s.sessions().Doc(id).Delete(ctx)
	return err
}

func (s *Store) deleteUserSessions(ctx context.Context, userID string) (int, error) {
	snaps, err := s.sessions().Where(fieldUserID, "==", userID).Documents(ctx).GetAll()
	if err != nil {
		return 0, err
	}
	for i, snap := range snaps {
		if _, err := snap.Ref.Delete(ctx); err != nil {
			return i, err
		}
	}
	return len(snaps), nil
}

func (s *Store) limit(ctx context.Context, kind, key string) (limitState, error) {
	var st limitState
	snap, err := s.limits().Doc(limitDocID(kind, key)).Get(ctx)
	if firestoreclient.IsMissing(snap, err) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	return st, snap.DataTo(&st)
}

func (s *Store) recordFailure(ctx context.Context, kind, key string, p limitPolicy, now time.Time) error {
	ref := s.limits().Doc(limitDocID(kind, key))
	return s.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		var st limitState
		snap, err := tx.Get(ref)
		switch {
		case firestoreclient.IsMissing(snap, err):
		case err != nil:
			return err
		default:
			if err := snap.DataTo(&st); err != nil {
				return err
			}
		}
		return tx.Set(ref, p.fail(st, now))
	})
}

func (s *Store) resetLimit(ctx context.Context, kind, key string) error {
	_, err := s.limits().Doc(limitDocID(kind, key)).Delete(ctx)
	return err
}
