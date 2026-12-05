package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// keyPattern is what a storage key may look like: path segments of letters,
// digits, dashes and underscores, ending in a short extension.
//
// Keys are built by this service from an id and random bytes, never from
// anything a person typed. The check is here for the day that stops being
// true: it is the difference between a bug and a path traversal.
var keyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)*\.[a-z0-9]{2,5}$`)

// Filesystem stores objects as files under a root directory.
//
// The content type is kept in a sidecar file rather than guessed from the
// extension on the way out, so what is served is what was stored.
type Filesystem struct {
	root string
}

// NewFilesystem creates the root directory if it is missing and returns a
// store rooted there.
func NewFilesystem(root string) (*Filesystem, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("storage: filesystem root is empty")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("storage: resolve root: %w", err)
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, fmt.Errorf("storage: create root: %w", err)
	}
	return &Filesystem{root: abs}, nil
}

// Root is the absolute directory this store writes under. It exists so a test
// can prove that a refused upload left nothing on disk.
func (f *Filesystem) Root() string { return f.root }

// path turns a key into an absolute path inside the root, or refuses.
func (f *Filesystem) path(key string) (string, error) {
	if !keyPattern.MatchString(key) {
		return "", fmt.Errorf("storage: refusing key %q", key)
	}
	full := filepath.Join(f.root, filepath.FromSlash(key))

	// Belt and braces: even a key the pattern allowed must land inside the
	// root once the path is cleaned.
	if !strings.HasPrefix(full, f.root+string(os.PathSeparator)) {
		return "", fmt.Errorf("storage: refusing key %q", key)
	}
	return full, nil
}

func (f *Filesystem) Put(_ context.Context, key, contentType string, r io.Reader) error {
	full, err := f.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return fmt.Errorf("storage: create directory: %w", err)
	}

	// Write to a temporary file and rename, so a failed or interrupted upload
	// never leaves a half-written photo under a key the database points at.
	tmp, err := os.CreateTemp(filepath.Dir(full), ".upload-*")
	if err != nil {
		return fmt.Errorf("storage: create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := io.Copy(tmp, r); err != nil {
		tmp.Close()
		return fmt.Errorf("storage: write: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("storage: close: %w", err)
	}
	if err := os.Rename(tmpName, full); err != nil {
		return fmt.Errorf("storage: rename into place: %w", err)
	}

	if err := os.WriteFile(full+".type", []byte(contentType), 0o644); err != nil {
		return fmt.Errorf("storage: write content type: %w", err)
	}
	return nil
}

func (f *Filesystem) Open(_ context.Context, key string) (io.ReadCloser, string, error) {
	full, err := f.path(key)
	if err != nil {
		return nil, "", err
	}

	file, err := os.Open(full)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, "", ErrNotFound
		}
		return nil, "", fmt.Errorf("storage: open: %w", err)
	}

	contentType := "application/octet-stream"
	if stored, err := os.ReadFile(full + ".type"); err == nil && len(stored) > 0 {
		contentType = string(stored)
	}
	return file, contentType, nil
}

func (f *Filesystem) Delete(_ context.Context, key string) error {
	full, err := f.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("storage: delete: %w", err)
	}
	if err := os.Remove(full + ".type"); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("storage: delete content type: %w", err)
	}
	return nil
}
