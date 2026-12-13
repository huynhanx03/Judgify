package contract

import "github.com/google/uuid"

const (
	AggregateProblem = "problem"

	EventVersionSavedV1 = "problem.version_saved.v1"
	EventArchivedV1     = "problem.archived.v1"
	EventRestoredV1     = "problem.restored.v1"
	EventRolledBackV1   = "problem.rolled_back.v1"
)

// VersionSavedV1 is a content-free pointer to an immutable saved version. Checksums let
// downstream consumers detect corrupt or mismatched version projections
// without transporting statements, tests, checker config, or reward facts.
type VersionSavedV1 struct {
	ProblemID              uuid.UUID `json:"problem_id"`
	ProblemVersionID       uuid.UUID `json:"problem_version_id"`
	TestsetRevisionID      uuid.UUID `json:"testset_revision_id"`
	RenderSourceID         uuid.UUID `json:"render_source_id"`
	RenderArtifactID       uuid.UUID `json:"render_artifact_id"`
	ArtifactStatus         string    `json:"artifact_status"`
	ContentChecksum        string    `json:"content_checksum"`
	TestsetChecksum        string    `json:"testset_checksum"`
	RewardSnapshotChecksum string    `json:"reward_snapshot_checksum"`
	TestCount              int       `json:"test_count"`
	Status                 int       `json:"status"`
	Version                int64     `json:"version"`
}

type ArchivedV1 struct {
	ProblemID        uuid.UUID `json:"problem_id"`
	ProblemVersionID uuid.UUID `json:"problem_version_id"`
	Status           int       `json:"status"`
	Version          int64     `json:"version"`
}

type RestoredV1 struct {
	ProblemID        uuid.UUID `json:"problem_id"`
	ProblemVersionID uuid.UUID `json:"problem_version_id"`
	Status           int       `json:"status"`
	Version          int64     `json:"version"`
}
