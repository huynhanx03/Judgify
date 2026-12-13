package testpackage

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"

	"github.com/huynhanx03/judgify/internal/ports"
)

var (
	ErrInvalidCache = errors.New("invalid test package cache")
	ErrCacheLimit   = errors.New("test package exceeds cache limit")
)

const maximumArchiveBytes = 512<<20 + 4<<20

// Cache downloads immutable packages once per process and keeps verified ZIPs
// on disk. It returns the same lazy reader used for local packages.
type Cache struct {
	store       ports.TestPackageStore
	root        string
	maximumSize int64
	flight      singleflight.Group
	evictionMu  sync.Mutex
}

func NewCache(store ports.TestPackageStore, root string, maximumSize int64) (*Cache, error) {
	if store == nil || strings.TrimSpace(root) == "" || maximumSize < maximumArchiveBytes {
		return nil, ErrInvalidCache
	}
	return &Cache{store: store, root: root, maximumSize: maximumSize}, nil
}

// Open fetches a package on a cache miss, verifies it, and opens it lazily.
func (cache *Cache) Open(
	ctx context.Context,
	tenantID uuid.UUID,
	checksum [sha256.Size]byte,
) (*Package, error) {
	if ctx == nil || tenantID == uuid.Nil || checksum == ([sha256.Size]byte{}) {
		return nil, ErrInvalidCache
	}
	path, err := cache.ensure(ctx, tenantID, checksum)
	if err != nil {
		return nil, err
	}
	bundle, err := OpenFile(path, checksum)
	if err == nil {
		touch(path)
		return bundle, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		path, err = cache.ensure(ctx, tenantID, checksum)
		if err != nil {
			return nil, err
		}
		bundle, err = OpenFile(path, checksum)
		if err == nil {
			touch(path)
		}
		return bundle, err
	}
	if !errors.Is(err, ErrPackageDigest) && !errors.Is(err, ErrInvalidPackage) {
		return nil, err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("remove corrupt test package cache entry: %w", err)
	}
	path, err = cache.ensure(ctx, tenantID, checksum)
	if err != nil {
		return nil, err
	}
	bundle, err = OpenFile(path, checksum)
	if err == nil {
		touch(path)
	}
	return bundle, err
}

func touch(path string) {
	now := time.Now()
	_ = os.Chtimes(path, now, now)
}

func (cache *Cache) ensure(
	ctx context.Context,
	tenantID uuid.UUID,
	checksum [sha256.Size]byte,
) (string, error) {
	path := cache.path(tenantID, checksum)
	if info, err := os.Lstat(path); err == nil {
		if info.Mode().IsRegular() {
			return path, nil
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("remove invalid test package cache entry: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("stat test package cache entry: %w", err)
	}
	key := tenantID.String() + "/" + fmt.Sprintf("%x", checksum[:])
	result, err, _ := cache.flight.Do(key, func() (any, error) {
		if info, err := os.Lstat(path); err == nil {
			if info.Mode().IsRegular() {
				return path, nil
			}
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return "", fmt.Errorf("remove invalid test package cache entry: %w", err)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("stat test package cache entry: %w", err)
		}
		return cache.download(ctx, path, tenantID, checksum)
	})
	if err != nil {
		return "", err
	}
	return result.(string), nil
}

func (cache *Cache) download(
	ctx context.Context,
	path string,
	tenantID uuid.UUID,
	checksum [sha256.Size]byte,
) (_ string, resultErr error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", fmt.Errorf("create test package cache directory: %w", err)
	}
	remote, err := cache.store.Open(ctx, tenantID, checksum)
	if err != nil {
		return "", fmt.Errorf("download test package: %w", err)
	}
	defer func() { resultErr = errors.Join(resultErr, remote.Close()) }()
	temporary, err := os.CreateTemp(filepath.Dir(path), ".package-*.tmp")
	if err != nil {
		return "", fmt.Errorf("create temporary test package: %w", err)
	}
	temporaryPath := temporary.Name()
	defer func() {
		_ = temporary.Close()
		_ = os.Remove(temporaryPath)
	}()
	if err := temporary.Chmod(0o600); err != nil {
		return "", fmt.Errorf("secure temporary test package: %w", err)
	}
	hasher := sha256.New()
	limited := io.LimitReader(remote, maximumArchiveBytes+1)
	written, err := io.Copy(io.MultiWriter(temporary, hasher), limited)
	if err != nil {
		return "", fmt.Errorf("write test package cache entry: %w", err)
	}
	if written > maximumArchiveBytes || !sameDigest(hasher, checksum) {
		return "", ErrPackageDigest
	}
	if err := temporary.Sync(); err != nil {
		return "", fmt.Errorf("sync test package cache entry: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return "", fmt.Errorf("close test package cache entry: %w", err)
	}
	cache.evictionMu.Lock()
	defer cache.evictionMu.Unlock()
	if err := cache.makeRoom(written); err != nil {
		return "", err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return "", fmt.Errorf("install test package cache entry: %w", err)
	}
	return path, nil
}

func (cache *Cache) makeRoom(incoming int64) error {
	if incoming > cache.maximumSize {
		return ErrCacheLimit
	}
	entries, err := cache.entries()
	if err != nil {
		return err
	}
	var total int64
	for _, entry := range entries {
		total += entry.size
	}
	for _, entry := range entries {
		if total+incoming <= cache.maximumSize {
			break
		}
		if err := os.Remove(entry.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("evict test package cache entry: %w", err)
		}
		total -= entry.size
	}
	if total+incoming > cache.maximumSize {
		return ErrCacheLimit
	}
	return nil
}

type cacheEntry struct {
	path    string
	size    int64
	modTime int64
}

func (cache *Cache) entries() ([]cacheEntry, error) {
	var entries []cacheEntry
	err := filepath.WalkDir(cache.root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if entry.IsDir() || filepath.Ext(path) != ".zip" {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		entries = append(entries, cacheEntry{path: path, size: info.Size(), modTime: info.ModTime().UnixNano()})
		return nil
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("scan test package cache: %w", err)
	}
	sort.Slice(entries, func(first, second int) bool {
		return entries[first].modTime < entries[second].modTime
	})
	return entries, nil
}

func (cache *Cache) path(tenantID uuid.UUID, checksum [sha256.Size]byte) string {
	return filepath.Join(cache.root, tenantID.String(), fmt.Sprintf("%x.zip", checksum[:]))
}
