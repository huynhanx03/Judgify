package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/huynhanx03/go-common/pkg/common/apperr"
	"github.com/huynhanx03/judgify/internal/constant"
	"github.com/huynhanx03/judgify/internal/ports"
	contract "github.com/huynhanx03/judgify/internal/problem/contract"
	"github.com/huynhanx03/judgify/internal/problem/testpackage"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

type publishedPackageOpener interface {
	Open(context.Context, uuid.UUID, [32]byte) (*testpackage.Package, error)
}

type packageSampleReader struct {
	problems ports.PublishedTestPackageRepository
	packages publishedPackageOpener
}

// NewPackageSampleReader projects only manifest-marked public samples and
// never loads hidden testcase bytes from PostgreSQL.
func NewPackageSampleReader(
	problems ports.PublishedTestPackageRepository,
	packages publishedPackageOpener,
) (ports.PublicSampleReader, error) {
	if problems == nil || packages == nil {
		return nil, fmt.Errorf("create package sample reader: invalid dependency")
	}
	return &packageSampleReader{problems: problems, packages: packages}, nil
}

func (reader *packageSampleReader) FindSamplesForPublic(
	ctx context.Context,
	problemID uuid.UUID,
) ([]*contract.SampleTestCaseResult, error) {
	if ctx == nil || problemID == uuid.Nil {
		return nil, apperr.For(constant.ProblemObjProblem).NotFound(nil)
	}
	checksum, err := reader.problems.FindPublishedTestPackage(ctx, problemID)
	if err != nil {
		if errors.Is(err, ports.ErrPublicationNotFound) {
			return nil, apperr.For(constant.ProblemObjProblem).NotFound(err)
		}
		return nil, err
	}
	tenantID, err := tenantctx.RequireTenant(ctx)
	if err != nil {
		return nil, err
	}
	bundle, err := reader.packages.Open(ctx, tenantID, checksum)
	if err != nil {
		return nil, fmt.Errorf("open published testcase package: %w", err)
	}
	defer func() { _ = bundle.Close() }()
	samples, err := bundle.PublicSamples()
	if err != nil {
		return nil, err
	}
	results := make([]*contract.SampleTestCaseResult, len(samples))
	for index, sample := range samples {
		results[index] = &contract.SampleTestCaseResult{
			Input: sample.Input, ExpectedOutput: sample.ExpectedOutput,
			OrderIndex: sample.OrderIndex,
		}
	}
	return results, nil
}
