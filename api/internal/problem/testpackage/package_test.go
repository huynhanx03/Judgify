package testpackage

import (
	"crypto/sha256"
	"errors"
	"testing"

	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
)

func TestPackageDigestOwnsManifestAndCaseBytes(t *testing.T) {
	groups := []Group{{
		StopOnFailure: true,
		Cases: []Case{
			{
				Kind:           problemcontract.TestKindSample,
				Input:          []byte("1 2\n"),
				ExpectedOutput: []byte("3\n"),
			},
			{
				Kind:           problemcontract.TestKindHidden,
				Input:          []byte("99 1\n"),
				ExpectedOutput: []byte("100\n"),
			},
		},
	}}

	data, checksum, manifest, err := Build(groups)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if checksum != sha256.Sum256(data) {
		t.Fatal("package checksum does not identify the exact stored archive")
	}
	if len(manifest.Groups) != 1 || len(manifest.Groups[0].Cases) != 2 {
		t.Fatalf("package manifest shape = %#v, want one group with two ordered cases", manifest)
	}

	bundle, err := Open(data, checksum)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() {
		if err := bundle.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	}()

	caseData, err := bundle.ReadCase(0, 1)
	if err != nil {
		t.Fatalf("ReadCase(hidden) error = %v", err)
	}
	if string(caseData.Input) != "99 1\n" || string(caseData.ExpectedOutput) != "100\n" {
		t.Fatalf("ReadCase(hidden) = %#v, want the authored hidden case", caseData)
	}

	wrongChecksum := sha256.Sum256([]byte("different package"))
	if _, err := Open(data, wrongChecksum); !errors.Is(err, ErrPackageDigest) {
		t.Fatalf("Open(wrong checksum) error = %v, want ErrPackageDigest", err)
	}
}
