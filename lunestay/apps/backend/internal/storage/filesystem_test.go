package storage_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Centrine-O/lunestay/apps/backend/internal/storage"
)

func newFS(t *testing.T) (*storage.Filesystem, string) {
	t.Helper()
	root := t.TempDir()
	fs, err := storage.NewFilesystem(root)
	if err != nil {
		t.Fatalf("NewFilesystem: %v", err)
	}
	return fs, root
}

func TestFilesystemRoundTrip(t *testing.T) {
	ctx := context.Background()
	fs, _ := newFS(t)

	const key = "listings/12/abc123.jpg"
	want := []byte("not really a jpeg, but bytes all the same")

	if err := fs.Put(ctx, key, "image/jpeg", strings.NewReader(string(want))); err != nil {
		t.Fatalf("Put: %v", err)
	}

	body, contentType, err := fs.Open(ctx, key)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer body.Close()

	got, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != string(want) {
		t.Errorf("bytes = %q, want %q", got, want)
	}
	if contentType != "image/jpeg" {
		t.Errorf("contentType = %q, want image/jpeg", contentType)
	}
}

func TestFilesystemOpenMissingKey(t *testing.T) {
	ctx := context.Background()
	fs, _ := newFS(t)

	_, _, err := fs.Open(ctx, "listings/1/nothing.jpg")
	if !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

// A key is built from an id and random bytes, never from anything a person
// typed - but the check belongs here anyway. The day someone passes a key
// through from a request, this is what stops it writing outside the root.
func TestFilesystemRejectsEscapingKey(t *testing.T) {
	ctx := context.Background()
	fs, root := newFS(t)

	for _, key := range []string{
		"../escape.jpg",
		"listings/../../escape.jpg",
		"/etc/passwd",
		"listings/1/..%2Fescape.jpg",
		"",
	} {
		if err := fs.Put(ctx, key, "image/jpeg", strings.NewReader("x")); err == nil {
			t.Errorf("Put(%q) was allowed", key)
		}
		if _, _, err := fs.Open(ctx, key); err == nil {
			t.Errorf("Open(%q) was allowed", key)
		}
	}

	// Nothing escaped the root, and the parent directory is untouched.
	parent := filepath.Dir(root)
	if _, err := os.Stat(filepath.Join(parent, "escape.jpg")); !os.IsNotExist(err) {
		t.Errorf("a file escaped the storage root: %v", err)
	}
}

func TestFilesystemDeleteIsIdempotent(t *testing.T) {
	ctx := context.Background()
	fs, _ := newFS(t)

	const key = "listings/9/gone.jpg"
	if err := fs.Put(ctx, key, "image/png", strings.NewReader("x")); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if err := fs.Delete(ctx, key); err != nil {
		t.Fatalf("first Delete: %v", err)
	}
	// Deleting what is already gone is the state the caller wanted.
	if err := fs.Delete(ctx, key); err != nil {
		t.Fatalf("second Delete: %v", err)
	}
	if _, _, err := fs.Open(ctx, key); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound after deleting", err)
	}
}

// Filesystem must satisfy the interface the service depends on.
func TestFilesystemIsAStorage(t *testing.T) {
	fs, _ := newFS(t)
	var _ storage.Storage = fs
}
