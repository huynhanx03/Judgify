package ports

import (
	"context"
	"crypto/sha256"
	"io"

	"github.com/google/uuid"
)

// TestPackageStore is the durable boundary for immutable judge packages.
// Objects are addressed by tenant and their SHA-256 digest.
type TestPackageStore interface {
	Put(ctx context.Context, tenantID uuid.UUID, checksum [sha256.Size]byte, content io.Reader, size int64) error
	Open(ctx context.Context, tenantID uuid.UUID, checksum [sha256.Size]byte) (io.ReadCloser, error)
}

// PublishedTestPackageRepository resolves only the package selected by the
// currently published Problem. It does not load case rows or hidden bytes.
type PublishedTestPackageRepository interface {
	FindPublishedTestPackage(ctx context.Context, problemID uuid.UUID) ([sha256.Size]byte, error)
}
