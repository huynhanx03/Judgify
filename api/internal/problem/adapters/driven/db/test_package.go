package db

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/ports"
	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
	entity "github.com/huynhanx03/judgify/internal/problem/domain"
	"github.com/huynhanx03/judgify/internal/problem/testpackage"
)

type testcaseContentMode uint8

const (
	metadataOnly testcaseContentMode = iota
	sampleContent
	allContent
)

func (repository *ProblemVersionRepository) loadTestsetPackage(
	ctx context.Context,
	tenantID uuid.UUID,
	version entity.ProblemVersion,
	mode testcaseContentMode,
) (entity.TestsetRevision, error) {
	if repository.packages == nil || tenantID == uuid.Nil ||
		version.ProblemID == uuid.Nil || version.TestsetRevisionID == uuid.Nil ||
		version.TestPackageChecksum == ([sha256.Size]byte{}) {
		return entity.TestsetRevision{}, ports.ErrPublicationNotFound
	}
	bundle, err := repository.packages.Open(ctx, tenantID, version.TestPackageChecksum)
	if err != nil {
		return entity.TestsetRevision{}, fmt.Errorf("open immutable problem test package: %w", err)
	}
	defer func() { _ = bundle.Close() }()
	if mode == metadataOnly {
		if err := bundle.Verify(); err != nil {
			return entity.TestsetRevision{}, err
		}
	}
	return testsetFromPackage(ctx, bundle, version, mode)
}

func testsetFromPackage(
	ctx context.Context,
	bundle *testpackage.Package,
	version entity.ProblemVersion,
	mode testcaseContentMode,
) (entity.TestsetRevision, error) {
	if ctx == nil || bundle == nil || version.CreatedBy == uuid.Nil ||
		version.CreatedAt.IsZero() || version.TestCount < 1 {
		return entity.TestsetRevision{}, ports.ErrPublicationNotFound
	}
	manifest := bundle.Manifest()
	testset := entity.TestsetRevision{
		ID: version.TestsetRevisionID, ProblemID: version.ProblemID,
		Version: version.Version, PackageChecksum: version.TestPackageChecksum,
		TestCount: version.TestCount,
		CreatedBy: version.CreatedBy, CreatedAt: version.CreatedAt.UTC(),
		Groups: make([]entity.TestcaseGroup, len(manifest.Groups)),
	}
	for groupIndex, manifestGroup := range manifest.Groups {
		groupID := packageIdentity(testset.ID, "group", groupIndex, 0)
		group := entity.TestcaseGroup{
			ID: groupID, TestsetRevisionID: testset.ID, GroupIndex: groupIndex,
			StopOnFailure: manifestGroup.StopOnFailure,
			CreatedAt:     testset.CreatedAt,
			Cases:         make([]entity.TestcaseRevision, len(manifestGroup.Cases)),
		}
		for caseIndex, manifestCase := range manifestGroup.Cases {
			inputDigest, inputOK := manifestDigest(manifestCase.Input.SHA256)
			expectedDigest, expectedOK := manifestDigest(manifestCase.Expected.SHA256)
			if !inputOK || !expectedOK {
				return entity.TestsetRevision{}, ports.ErrPublicationNotFound
			}
			input := packageAsset(inputDigest, manifestCase.Input.Size, testset.CreatedAt)
			expected := packageAsset(expectedDigest, manifestCase.Expected.Size, testset.CreatedAt)
			if mode == allContent || (mode == sampleContent && manifestCase.Kind == problemcontract.TestKindSample) {
				data, err := bundle.ReadCase(groupIndex, caseIndex)
				if err != nil {
					return entity.TestsetRevision{}, err
				}
				input.Content = data.Input
				expected.Content = data.ExpectedOutput
			}
			group.Cases[caseIndex] = entity.TestcaseRevision{
				ID:                packageIdentity(testset.ID, "case", groupIndex, caseIndex),
				TestCaseID:        packageIdentity(testset.ID, "lineage", groupIndex, caseIndex),
				TestsetRevisionID: testset.ID, ProblemID: testset.ProblemID,
				Kind: manifestCase.Kind, GroupIndex: groupIndex, OrderIndex: caseIndex,
				InputAsset: input, ExpectedAsset: expected, Weight: 1,
				StopOnFailure: manifestGroup.StopOnFailure, CreatedAt: testset.CreatedAt,
			}
			testset.TotalUncompressedBytes += input.UncompressedSize + expected.UncompressedSize
		}
		testset.Groups[groupIndex] = group
	}
	if err := testset.ValidateReferenceStructure(); err != nil {
		return entity.TestsetRevision{}, err
	}
	return testset, nil
}

func packageAsset(checksum [sha256.Size]byte, size int64, createdAt time.Time) entity.TestAsset {
	return entity.TestAsset{
		ID:     packageIdentity(uuid.Nil, "asset:"+hex.EncodeToString(checksum[:]), 0, 0),
		SHA256: checksum, Encoding: problemcontract.AssetEncodingIdentity,
		UncompressedSize: size, CreatedAt: createdAt,
	}
}

func packageIdentity(testsetID uuid.UUID, kind string, groupIndex, caseIndex int) uuid.UUID {
	name := fmt.Sprintf("judgify:test-package:v1:%s:%s:%d:%d", testsetID, kind, groupIndex, caseIndex)
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(name))
}

func manifestDigest(value string) ([sha256.Size]byte, bool) {
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != sha256.Size {
		return [sha256.Size]byte{}, false
	}
	var digest [sha256.Size]byte
	copy(digest[:], decoded)
	return digest, digest != ([sha256.Size]byte{})
}
