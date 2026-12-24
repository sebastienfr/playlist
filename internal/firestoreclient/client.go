// Package firestoreclient builds the Firestore client. The Go client targets
// the emulator by itself when FIRESTORE_EMULATOR_HOST is set.
package firestoreclient

import (
	"context"

	"cloud.google.com/go/firestore"
)

// New connects to the named database.
func New(ctx context.Context, project, database string) (*firestore.Client, error) {
	return firestore.NewClientWithDatabase(ctx, project, database)
}

// IsMissing reports a Get error caused by an absent document.
func IsMissing(snap *firestore.DocumentSnapshot, err error) bool {
	return err != nil && snap != nil && !snap.Exists()
}
