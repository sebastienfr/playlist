// Package photo stores the players' pictures, in a bucket or a local folder.
package photo

import (
	"bytes"
	"context"
	"errors"
	"image/jpeg"
	"io"
	"io/fs"
	"os"
	"path"

	"cloud.google.com/go/storage"
	"google.golang.org/api/iterator"
)

const (
	ContentType = "image/jpeg"
	MaxBytes    = 300 << 10
	maxSide     = 1024
	// Pictures of the evening are shown large, and kept by the host.
	MaxShotBytes = 3 << 19
	maxShotSide  = 1600

	dirMode  = 0o700
	fileMode = 0o600
)

var (
	ErrNotFound = errors.New("photo not found")
	ErrInvalid  = errors.New("not a small JPEG")
)

// Store keeps photos by session code and name.
type Store interface {
	Put(ctx context.Context, code, name string, data []byte) error
	Get(ctx context.Context, code, name string) ([]byte, error)
	Delete(ctx context.Context, code, name string) error
	DeleteAll(ctx context.Context, code string) error
}

// Check accepts a player's portrait.
func Check(data []byte) error { return check(data, MaxBytes, maxSide) }

// CheckShot accepts a picture of the evening.
func CheckShot(data []byte) error { return check(data, MaxShotBytes, maxShotSide) }

func check(data []byte, bytesLimit, side int) error {
	if len(data) > bytesLimit {
		return ErrInvalid
	}
	c, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || c.Width > side || c.Height > side {
		return ErrInvalid
	}
	return nil
}

// Dir stores photos under a local folder, for development.
type Dir struct{ root *os.Root }

func NewDir(name string) (*Dir, error) {
	if err := os.MkdirAll(name, dirMode); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(name)
	return &Dir{root: root}, err
}

func (d *Dir) Put(_ context.Context, code, name string, data []byte) error {
	if err := d.root.MkdirAll(code, dirMode); err != nil {
		return err
	}
	return d.root.WriteFile(path.Join(code, name), data, fileMode)
}

func (d *Dir) Get(_ context.Context, code, name string) ([]byte, error) {
	data, err := d.root.ReadFile(path.Join(code, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	return data, err
}

func (d *Dir) Delete(_ context.Context, code, name string) error {
	if err := d.root.Remove(path.Join(code, name)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (d *Dir) DeleteAll(_ context.Context, code string) error { return d.root.RemoveAll(code) }

// Bucket stores photos in Cloud Storage; a lifecycle rule expires them.
type Bucket struct{ handle *storage.BucketHandle }

func NewBucket(client *storage.Client, name string) *Bucket {
	return &Bucket{handle: client.Bucket(name)}
}

func (b *Bucket) Put(ctx context.Context, code, name string, data []byte) error {
	w := b.handle.Object(path.Join(code, name)).NewWriter(ctx)
	w.ContentType = ContentType
	if _, err := w.Write(data); err != nil {
		_ = w.Close()
		return err
	}
	return w.Close()
}

func (b *Bucket) Get(ctx context.Context, code, name string) ([]byte, error) {
	r, err := b.handle.Object(path.Join(code, name)).NewReader(ctx)
	if errors.Is(err, storage.ErrObjectNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(r)
}

func (b *Bucket) Delete(ctx context.Context, code, name string) error {
	return ignoreMissing(b.handle.Object(path.Join(code, name)).Delete(ctx))
}

func (b *Bucket) DeleteAll(ctx context.Context, code string) error {
	it := b.handle.Objects(ctx, &storage.Query{Prefix: code + "/"})
	for {
		o, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := ignoreMissing(b.handle.Object(o.Name).Delete(ctx)); err != nil {
			return err
		}
	}
}

func ignoreMissing(err error) error {
	if errors.Is(err, storage.ErrObjectNotExist) {
		return nil
	}
	return err
}
