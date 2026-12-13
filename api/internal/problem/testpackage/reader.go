package testpackage

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"strings"
	"sync"
	"unicode/utf8"

	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
)

const maximumManifestBytes = 1 << 20

// Package is a verified archive index. Case bytes are decompressed on demand.
type Package struct {
	manifest  Manifest
	entries   map[string]*zip.File
	close     func() error
	closeOnce sync.Once
	closeErr  error
}

// Open verifies an in-memory package against its immutable content identity.
func Open(data []byte, expected [sha256.Size]byte) (*Package, error) {
	if len(data) == 0 || int64(len(data)) > maximumArchiveBytes || sha256.Sum256(data) != expected {
		return nil, ErrPackageDigest
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.Join(ErrInvalidPackage, err)
	}
	return openArchive(archive, nil)
}

// OpenFile verifies the complete archive by streaming it from disk, then
// indexes the ZIP without loading testcase bodies into memory.
func OpenFile(path string, expected [sha256.Size]byte) (*Package, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open test package: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("stat test package: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maximumArchiveBytes {
		_ = file.Close()
		return nil, ErrInvalidPackage
	}
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("verify test package: %w", err)
	}
	if !sameDigest(hasher, expected) {
		_ = file.Close()
		return nil, ErrPackageDigest
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("rewind test package: %w", err)
	}
	archive, err := zip.NewReader(file, info.Size())
	if err != nil {
		_ = file.Close()
		return nil, errors.Join(ErrInvalidPackage, err)
	}
	return openArchive(archive, file.Close)
}

func openArchive(archive *zip.Reader, closeFn func() error) (*Package, error) {
	if len(archive.File) < 3 || len(archive.File) > 1+problemcontract.MaximumTestCases*2 {
		if closeFn != nil {
			_ = closeFn()
		}
		return nil, ErrInvalidPackage
	}
	entries := make(map[string]*zip.File, len(archive.File))
	for _, file := range archive.File {
		if !safeEntryName(file.Name) || file.FileInfo().IsDir() {
			if closeFn != nil {
				_ = closeFn()
			}
			return nil, ErrInvalidPackage
		}
		if _, exists := entries[file.Name]; exists {
			if closeFn != nil {
				_ = closeFn()
			}
			return nil, ErrInvalidPackage
		}
		entries[file.Name] = file
	}
	manifestFile := entries[manifestName]
	if manifestFile == nil || manifestFile.UncompressedSize64 > maximumManifestBytes {
		if closeFn != nil {
			_ = closeFn()
		}
		return nil, ErrInvalidPackage
	}
	manifestBytes, err := readEntry(manifestFile, maximumManifestBytes)
	if err != nil {
		if closeFn != nil {
			_ = closeFn()
		}
		return nil, errors.Join(ErrInvalidPackage, err)
	}
	var manifest Manifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		if closeFn != nil {
			_ = closeFn()
		}
		return nil, errors.Join(ErrInvalidPackage, err)
	}
	if err := validateManifest(manifest, entries); err != nil {
		if closeFn != nil {
			_ = closeFn()
		}
		return nil, err
	}
	return &Package{manifest: manifest, entries: entries, close: closeFn}, nil
}

// Manifest returns a copy of the verified metadata.
func (bundle *Package) Manifest() Manifest {
	copy := Manifest{FormatVersion: bundle.manifest.FormatVersion, Groups: make([]ManifestGroup, len(bundle.manifest.Groups))}
	for groupIndex, group := range bundle.manifest.Groups {
		copy.Groups[groupIndex] = ManifestGroup{StopOnFailure: group.StopOnFailure, Cases: append([]ManifestCase(nil), group.Cases...)}
	}
	return copy
}

// ReadCase decompresses one case and verifies both case files against the
// manifest. The expected output stays in the trusted worker process.
func (bundle *Package) ReadCase(groupIndex, caseIndex int) (Case, error) {
	if groupIndex < 0 || groupIndex >= len(bundle.manifest.Groups) {
		return Case{}, ErrInvalidPackage
	}
	group := bundle.manifest.Groups[groupIndex]
	if caseIndex < 0 || caseIndex >= len(group.Cases) {
		return Case{}, ErrInvalidPackage
	}
	item := group.Cases[caseIndex]
	input, err := readVerifiedEntry(bundle.entries[item.Input.Path], item.Input)
	if err != nil {
		return Case{}, err
	}
	expected, err := readVerifiedEntry(bundle.entries[item.Expected.Path], item.Expected)
	if err != nil {
		clear(input)
		return Case{}, err
	}
	return Case{Kind: item.Kind, Input: input, ExpectedOutput: expected}, nil
}

// Verify reads every case once so publication can reject a corrupt package
// before making it visible.
func (bundle *Package) Verify() error {
	for groupIndex, group := range bundle.manifest.Groups {
		for caseIndex := range group.Cases {
			value, err := bundle.ReadCase(groupIndex, caseIndex)
			if err != nil {
				return err
			}
			clear(value.Input)
			clear(value.ExpectedOutput)
		}
	}
	return nil
}

// PublicSamples returns only cases explicitly marked sample.
func (bundle *Package) PublicSamples() ([]PublicSample, error) {
	var samples []PublicSample
	order := 0
	for groupIndex, group := range bundle.manifest.Groups {
		for caseIndex, item := range group.Cases {
			if item.Kind == problemcontract.TestKindSample {
				value, err := bundle.ReadCase(groupIndex, caseIndex)
				if err != nil {
					return nil, err
				}
				if !utf8.Valid(value.Input) || !utf8.Valid(value.ExpectedOutput) ||
					bytes.IndexByte(value.Input, 0) >= 0 || bytes.IndexByte(value.ExpectedOutput, 0) >= 0 {
					clear(value.Input)
					clear(value.ExpectedOutput)
					return nil, ErrInvalidPackage
				}
				samples = append(samples, PublicSample{
					GroupIndex: groupIndex, Input: string(value.Input),
					ExpectedOutput: string(value.ExpectedOutput), OrderIndex: order,
				})
				clear(value.Input)
				clear(value.ExpectedOutput)
			}
			order++
		}
	}
	return samples, nil
}

type PublicSample struct {
	GroupIndex     int
	Input          string
	ExpectedOutput string
	OrderIndex     int
}

func (bundle *Package) Close() error {
	if bundle.close == nil {
		return nil
	}
	bundle.closeOnce.Do(func() { bundle.closeErr = bundle.close() })
	return bundle.closeErr
}

func validateManifest(manifest Manifest, entries map[string]*zip.File) error {
	if manifest.FormatVersion != formatVersion || len(manifest.Groups) == 0 ||
		len(manifest.Groups) > problemcontract.MaximumTestcaseGroups {
		return ErrInvalidPackage
	}
	expectedEntries := 1
	testCount := 0
	hiddenCount := 0
	var totalBytes int64
	for _, group := range manifest.Groups {
		if len(group.Cases) == 0 {
			return ErrInvalidPackage
		}
		for _, item := range group.Cases {
			testCount++
			if testCount > problemcontract.MaximumTestCases || !problemcontract.IsTestKind(item.Kind) {
				return ErrInvalidPackage
			}
			if item.Kind == problemcontract.TestKindHidden {
				hiddenCount++
			}
			if !validFileInfo(item.Input, casePath(testCount-1, "input")) ||
				!validFileInfo(item.Expected, casePath(testCount-1, "expected")) {
				return ErrInvalidPackage
			}
			for _, info := range []FileInfo{item.Input, item.Expected} {
				file := entries[info.Path]
				if file == nil || file.UncompressedSize64 != uint64(info.Size) {
					return ErrInvalidPackage
				}
				totalBytes += info.Size
				if totalBytes > problemcontract.MaximumTestsetUncompressedBytes {
					return ErrInvalidPackage
				}
				expectedEntries++
			}
		}
	}
	if hiddenCount == 0 || expectedEntries != len(entries) {
		return ErrInvalidPackage
	}
	return nil
}

func validFileInfo(info FileInfo, expectedPath string) bool {
	if info.Path != expectedPath || info.Size < 0 || info.Size > problemcontract.MaximumTestAssetBytes ||
		len(info.SHA256) != sha256.Size*2 {
		return false
	}
	digest, err := hex.DecodeString(info.SHA256)
	return err == nil && len(digest) == sha256.Size && info.SHA256 == strings.ToLower(info.SHA256)
}

func safeEntryName(name string) bool {
	if name == manifestName {
		return true
	}
	if !strings.HasPrefix(name, packagePrefix) || strings.Contains(name, "..") || strings.Contains(name, "\\") || strings.HasPrefix(name, "/") {
		return false
	}
	return strings.Count(name, "/") == 2
}

func readVerifiedEntry(file *zip.File, info FileInfo) ([]byte, error) {
	if file == nil {
		return nil, ErrInvalidPackage
	}
	content, err := readEntry(file, uint64(info.Size))
	if err != nil {
		return nil, errors.Join(ErrInvalidPackage, err)
	}
	digest, _ := hex.DecodeString(info.SHA256)
	actual := sha256.Sum256(content)
	if int64(len(content)) != info.Size || !bytesEqual(actual[:], digest) {
		clear(content)
		return nil, ErrPackageDigest
	}
	return content, nil
}

func readEntry(file *zip.File, maximum uint64) ([]byte, error) {
	if file.UncompressedSize64 > maximum || file.UncompressedSize64 > uint64(^uint(0)>>1) {
		return nil, ErrInvalidPackage
	}
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	content, err := io.ReadAll(io.LimitReader(reader, int64(maximum)+1))
	if err != nil {
		return nil, err
	}
	if uint64(len(content)) != file.UncompressedSize64 || uint64(len(content)) > maximum {
		clear(content)
		return nil, ErrInvalidPackage
	}
	return content, nil
}

func sameDigest(actual hash.Hash, expected [sha256.Size]byte) bool {
	return bytesEqual(actual.Sum(nil), expected[:])
}

func bytesEqual(left, right []byte) bool {
	if len(left) != len(right) {
		return false
	}
	var difference byte
	for index := range left {
		difference |= left[index] ^ right[index]
	}
	return difference == 0
}
