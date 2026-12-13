// Package testpackage builds and reads immutable, content-addressed judge data.
package testpackage

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
)

const (
	formatVersion = 1
	manifestName  = "manifest.json"
	packagePrefix = "cases/"
)

var (
	ErrInvalidPackage = errors.New("invalid test package")
	ErrPackageDigest  = errors.New("test package checksum mismatch")
)

// Group preserves execution order and the group's stop-on-failure policy.
type Group struct {
	StopOnFailure bool
	Cases         []Case
}

// Case contains authored bytes only while building a package. The returned
// reader type keeps these bytes inside the trusted judge boundary.
type Case struct {
	Kind           string
	Input          []byte
	ExpectedOutput []byte
}

// Manifest is the canonical, public-metadata-only description of a package.
// It contains no testcase bytes.
type Manifest struct {
	FormatVersion int             `json:"format_version"`
	Groups        []ManifestGroup `json:"groups"`
}

type ManifestGroup struct {
	StopOnFailure bool           `json:"stop_on_failure"`
	Cases         []ManifestCase `json:"cases"`
}

type ManifestCase struct {
	Kind     string   `json:"kind"`
	Input    FileInfo `json:"input"`
	Expected FileInfo `json:"expected"`
}

type FileInfo struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Build returns a deterministic ZIP package, its SHA-256, and manifest.
func Build(groups []Group) ([]byte, [sha256.Size]byte, Manifest, error) {
	var content bytes.Buffer
	checksum, manifest, err := Write(groups, &content)
	if err != nil {
		return nil, [sha256.Size]byte{}, Manifest{}, err
	}
	return append([]byte(nil), content.Bytes()...), checksum, manifest, nil
}

// Write builds the canonical package directly to dst and returns its digest.
// Callers can stream large packages to a temporary file instead of buffering
// the entire archive in memory.
func Write(groups []Group, dst io.Writer) ([sha256.Size]byte, Manifest, error) {
	manifest, files, err := prepare(groups)
	if err != nil {
		return [sha256.Size]byte{}, Manifest{}, err
	}

	hasher := sha256.New()
	writer := zip.NewWriter(io.MultiWriter(dst, hasher))
	writer.RegisterCompressor(zip.Deflate, func(destination io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(destination, flate.BestSpeed)
	})
	if err := writeEntry(writer, manifestName, encodeManifest(manifest)); err != nil {
		return [sha256.Size]byte{}, Manifest{}, err
	}
	for _, file := range files {
		if err := writeEntry(writer, file.path, file.content); err != nil {
			return [sha256.Size]byte{}, Manifest{}, err
		}
	}
	if err := writer.Close(); err != nil {
		return [sha256.Size]byte{}, Manifest{}, fmt.Errorf("finish package archive: %w", err)
	}
	var checksum [sha256.Size]byte
	copy(checksum[:], hasher.Sum(nil))
	return checksum, manifest, nil
}

type packageFile struct {
	path    string
	content []byte
}

func prepare(groups []Group) (Manifest, []packageFile, error) {
	if len(groups) == 0 || len(groups) > problemcontract.MaximumTestcaseGroups {
		return Manifest{}, nil, ErrInvalidPackage
	}
	manifest := Manifest{FormatVersion: formatVersion, Groups: make([]ManifestGroup, len(groups))}
	files := make([]packageFile, 0, len(groups)*2)
	testCount := 0
	hiddenCount := 0
	var totalBytes int64
	for groupIndex, group := range groups {
		if len(group.Cases) == 0 {
			return Manifest{}, nil, ErrInvalidPackage
		}
		manifestGroup := ManifestGroup{
			StopOnFailure: group.StopOnFailure,
			Cases:         make([]ManifestCase, len(group.Cases)),
		}
		for caseIndex, testcase := range group.Cases {
			if !problemcontract.IsTestKind(testcase.Kind) ||
				len(testcase.Input) > problemcontract.MaximumTestAssetBytes ||
				len(testcase.ExpectedOutput) > problemcontract.MaximumTestAssetBytes {
				return Manifest{}, nil, ErrInvalidPackage
			}
			testCount++
			if testCount > problemcontract.MaximumTestCases {
				return Manifest{}, nil, ErrInvalidPackage
			}
			if testcase.Kind == problemcontract.TestKindHidden {
				hiddenCount++
			}
			totalBytes += int64(len(testcase.Input) + len(testcase.ExpectedOutput))
			if totalBytes > problemcontract.MaximumTestsetUncompressedBytes {
				return Manifest{}, nil, ErrInvalidPackage
			}

			inputPath := casePath(testCount-1, "input")
			expectedPath := casePath(testCount-1, "expected")
			input := testcase.Input
			expected := testcase.ExpectedOutput
			manifestGroup.Cases[caseIndex] = ManifestCase{
				Kind:     testcase.Kind,
				Input:    fileInfo(inputPath, input),
				Expected: fileInfo(expectedPath, expected),
			}
			files = append(files,
				packageFile{path: inputPath, content: input},
				packageFile{path: expectedPath, content: expected},
			)
		}
		manifest.Groups[groupIndex] = manifestGroup
	}
	if hiddenCount == 0 {
		return Manifest{}, nil, ErrInvalidPackage
	}
	return manifest, files, nil
}

func fileInfo(path string, content []byte) FileInfo {
	digest := sha256.Sum256(content)
	return FileInfo{Path: path, Size: int64(len(content)), SHA256: hex.EncodeToString(digest[:])}
}

func casePath(index int, name string) string {
	return fmt.Sprintf("%s%06d/%s", packagePrefix, index, name)
}

func encodeManifest(manifest Manifest) []byte {
	data, _ := json.Marshal(manifest)
	return data
}

func writeEntry(writer *zip.Writer, name string, data []byte) error {
	header := &zip.FileHeader{
		Name:     name,
		Method:   zip.Deflate,
		Modified: time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC),
	}
	header.SetMode(0o600)
	entry, err := writer.CreateHeader(header)
	if err != nil {
		return fmt.Errorf("create package entry: %w", err)
	}
	if _, err := entry.Write(data); err != nil {
		return fmt.Errorf("write package entry: %w", err)
	}
	return nil
}
