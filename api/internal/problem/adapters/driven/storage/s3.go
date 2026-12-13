package storage

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"strings"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/huynhanx03/judgify/internal/infrastructure/configuration"
	"github.com/huynhanx03/judgify/internal/ports"
)

var ErrInvalidObjectStorage = errors.New("invalid object storage configuration")

type S3 struct {
	client *minio.Client
	bucket string
}

func NewS3(config configuration.ObjectStorage) (*S3, error) {
	endpoint := strings.TrimSpace(config.Endpoint)
	if endpoint == "" || endpoint != config.Endpoint || config.Bucket == "" ||
		strings.TrimSpace(config.Bucket) != config.Bucket || config.AccessKey == "" ||
		config.SecretKey == "" {
		return nil, ErrInvalidObjectStorage
	}
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(config.AccessKey, config.SecretKey, ""),
		Secure: config.Secure,
		Region: config.Region,
	})
	if err != nil {
		return nil, errors.Join(ErrInvalidObjectStorage, err)
	}
	return &S3{client: client, bucket: config.Bucket}, nil
}

func (store *S3) Put(
	ctx context.Context,
	tenantID uuid.UUID,
	checksum [sha256.Size]byte,
	content io.Reader,
	size int64,
) error {
	key, err := objectKey(tenantID, checksum)
	if err != nil {
		return err
	}
	if content == nil || size <= 0 || size > maximumTestPackageBytes {
		return ErrInvalidObjectStorage
	}
	hasher := sha256.New()
	_, err = store.client.PutObject(ctx, store.bucket, key, io.TeeReader(content, hasher), size, minio.PutObjectOptions{
		ContentType: "application/zip",
		UserMetadata: map[string]string{
			"sha256": fmt.Sprintf("%x", checksum[:]),
		},
	})
	if err != nil {
		return fmt.Errorf("store immutable testcase package: %w", err)
	}
	if !sameChecksum(hasher, checksum) {
		_ = store.client.RemoveObject(ctx, store.bucket, key, minio.RemoveObjectOptions{})
		return ErrInvalidObjectStorage
	}
	return nil
}

func (store *S3) Open(
	ctx context.Context,
	tenantID uuid.UUID,
	checksum [sha256.Size]byte,
) (io.ReadCloser, error) {
	key, err := objectKey(tenantID, checksum)
	if err != nil {
		return nil, err
	}
	object, err := store.client.GetObject(ctx, store.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("open immutable testcase package: %w", err)
	}
	return object, nil
}

func objectKey(tenantID uuid.UUID, checksum [sha256.Size]byte) (string, error) {
	if tenantID == uuid.Nil || checksum == ([sha256.Size]byte{}) {
		return "", ErrInvalidObjectStorage
	}
	return fmt.Sprintf("tenants/%s/problem-test-packages/%x.zip", tenantID, checksum[:]), nil
}

const maximumTestPackageBytes = 512<<20 + 4<<20

func sameChecksum(hasher hash.Hash, expected [sha256.Size]byte) bool {
	return string(hasher.Sum(nil)) == string(expected[:])
}

var _ ports.TestPackageStore = (*S3)(nil)
