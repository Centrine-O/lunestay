// Package storage keeps the bytes of uploaded files somewhere, behind an
// interface with two implementations.
//
// Development and the test suite use the filesystem, because the alternative
// - MinIO - means Docker, and this project is built on a machine that has
// none. Production uses any S3-compatible bucket. The interface is what keeps
// the difference from reaching the rest of the service: nothing outside this
// package knows which one is running.
package storage

import (
	"context"
	"errors"
	"io"
)

// ErrNotFound is returned when a key holds nothing.
var ErrNotFound = errors.New("object not found")

// Storage holds the bytes of uploaded files under opaque keys.
type Storage interface {
	// Put writes r under key, replacing whatever was there.
	Put(ctx context.Context, key, contentType string, r io.Reader) error

	// Open returns the bytes stored under key and the content type they were
	// written with. The caller closes the reader.
	Open(ctx context.Context, key string) (io.ReadCloser, string, error)

	// Delete removes key. Deleting a key that is not there is not an error:
	// the caller wanted it gone, and it is gone.
	Delete(ctx context.Context, key string) error
}
