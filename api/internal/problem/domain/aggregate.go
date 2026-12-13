package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/platform/contentrender"
	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
)

var (
	ErrInvalidProblemAggregate      = errors.New("problem: invalid stable aggregate")
	ErrInvalidRenderSelection       = errors.New("problem: invalid render selection")
	ErrInvalidProblemVersionContent = errors.New("problem: invalid problem version content")
	ErrProblemArchived              = errors.New("problem: archived")
)

// RenderSelection identifies the immutable version currently selected by the
// Problem aggregate and the render artifact served for it.
type RenderSelection struct {
	ProblemVersionID uuid.UUID
	SourceID         uuid.UUID
	SourceKind       string
	SourceChecksum   [32]byte
	ArtifactID       uuid.UUID
}

func (selection RenderSelection) Validate() error {
	if selection.ProblemVersionID == uuid.Nil ||
		selection.SourceID == uuid.Nil ||
		selection.SourceKind != problemcontract.RenderSourceKindProblemStatement ||
		selection.SourceChecksum == ([32]byte{}) ||
		selection.ArtifactID == uuid.Nil {
		return ErrInvalidRenderSelection
	}
	return nil
}

// ProblemAggregate contains stable identity, one current version selection,
// and status. Authored facts live in immutable versions; counters live in stats.
type ProblemAggregate struct {
	ID        uuid.UUID
	AuthorID  uuid.UUID
	Status    int
	Version   int64
	Current   *RenderSelection
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (aggregate ProblemAggregate) Validate() error {
	if aggregate.ID == uuid.Nil || aggregate.AuthorID == uuid.Nil ||
		aggregate.Version < 1 ||
		(aggregate.Status != problemcontract.StatusPublished &&
			aggregate.Status != problemcontract.StatusArchived) ||
		aggregate.CreatedAt.IsZero() || aggregate.UpdatedAt.IsZero() {
		return ErrInvalidProblemAggregate
	}
	if aggregate.Current != nil {
		if err := aggregate.Current.Validate(); err != nil {
			return errors.Join(ErrInvalidProblemAggregate, err)
		}
	}
	if aggregate.Status == problemcontract.StatusPublished && aggregate.Current == nil {
		return ErrInvalidProblemAggregate
	}
	if aggregate.Status == problemcontract.StatusArchived && aggregate.Current == nil && aggregate.Version != 1 {
		return ErrInvalidProblemAggregate
	}
	return nil
}

// ProblemVersionContent is loaded under the aggregate row lock. It contains
// internal authored/test content and must never be serialized directly.
type ProblemVersionContent struct {
	Aggregate      ProblemAggregate
	ProblemVersion ProblemVersion
	Testset        TestsetRevision
	Source         contentrender.Source
	Artifact       contentrender.Artifact
}

func (candidate ProblemVersionContent) Validate() error {
	if err := candidate.Aggregate.Validate(); err != nil {
		return errors.Join(ErrInvalidProblemVersionContent, err)
	}
	if candidate.Aggregate.Current == nil ||
		candidate.Aggregate.Current.ProblemVersionID != candidate.ProblemVersion.ID ||
		candidate.Aggregate.Current.SourceID != candidate.Source.ID ||
		candidate.Aggregate.Current.SourceKind != string(candidate.Source.Kind) ||
		candidate.Aggregate.Current.SourceChecksum != candidate.Source.Checksum ||
		candidate.Aggregate.Current.ArtifactID != candidate.Artifact.ID {
		return ErrInvalidProblemVersionContent
	}
	if err := candidate.ProblemVersion.Validate(); err != nil {
		return errors.Join(ErrInvalidProblemVersionContent, err)
	}
	if err := candidate.Testset.ValidateReferenceStructure(); err != nil {
		return errors.Join(ErrInvalidProblemVersionContent, err)
	}
	if candidate.ProblemVersion.ProblemID != candidate.Aggregate.ID ||
		candidate.Testset.ProblemID != candidate.Aggregate.ID ||
		candidate.ProblemVersion.TestsetRevisionID != candidate.Testset.ID ||
		candidate.Source.OwnerContentID != candidate.ProblemVersion.RenderOwnerProblemVersionID ||
		candidate.Source.ID != candidate.ProblemVersion.RenderSourceID ||
		string(candidate.Source.Kind) != candidate.ProblemVersion.RenderSourceKind ||
		candidate.Source.Checksum != candidate.ProblemVersion.RenderSourceChecksum ||
		candidate.Artifact.ID == uuid.Nil ||
		candidate.Artifact.Status != contentrender.StatusReady {
		return ErrInvalidProblemVersionContent
	}
	if err := candidate.Artifact.ValidateFor(candidate.Source); err != nil {
		return errors.Join(ErrInvalidProblemVersionContent, err)
	}
	return nil
}

func (candidate ProblemVersionContent) Selection() (RenderSelection, error) {
	if err := candidate.Validate(); err != nil {
		return RenderSelection{}, err
	}
	return RenderSelection{
		ProblemVersionID: candidate.ProblemVersion.ID,
		SourceID:         candidate.Source.ID,
		SourceKind:       string(candidate.Source.Kind),
		SourceChecksum:   candidate.Source.Checksum,
		ArtifactID:       candidate.Artifact.ID,
	}, nil
}
