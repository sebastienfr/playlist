package photo

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"testing"
)

func jpegOf(t *testing.T, side int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, side, side)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestCheck(t *testing.T) {
	if err := Check(jpegOf(t, 480)); err != nil {
		t.Errorf("a phone photo is refused: %v", err)
	}
	for name, data := range map[string][]byte{
		"text": []byte("<svg onload=alert(1)>"), "empty": nil, "huge side": jpegOf(t, 2000),
		"too heavy": append(jpegOf(t, 480), make([]byte, MaxBytes)...),
	} {
		if err := Check(data); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestDir(t *testing.T) {
	d, err := NewDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	for _, code := range []string{"AAAAAA", "BBBBBB"} {
		if err := d.Put(ctx, code, "a.jpg", []byte(code)); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.DeleteAll(ctx, "AAAAAA"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Get(ctx, "AAAAAA", "a.jpg"); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted photo: %v", err)
	}
	if got, err := d.Get(ctx, "BBBBBB", "a.jpg"); err != nil || string(got) != "BBBBBB" {
		t.Errorf("other session: %q %v", got, err)
	}
	if err := d.Delete(ctx, "BBBBBB", "missing.jpg"); err != nil {
		t.Errorf("deleting a missing photo: %v", err)
	}
	if err := d.Put(ctx, "..", "a.jpg", nil); err == nil {
		t.Error("wrote outside the folder")
	}
}
