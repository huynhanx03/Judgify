package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/platform/contentrender"
	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
)

var (
	ErrInvalidProblemVersion  = errors.New("problem: invalid immutable version")
	ErrProblemVersionChecksum = errors.New("problem: version checksum mismatch")
	ErrRewardChecksum         = errors.New("problem: reward snapshot checksum mismatch")
	ErrNonCanonicalJSON       = errors.New("problem: JSON is not canonical")
)

// ValidationError carries only a stable field/reason pair. It deliberately
// never formats authored source, checker configuration, or hidden data.
type ValidationError struct {
	Field  string
	Reason string
}

func (err *ValidationError) Error() string {
	if err == nil {
		return ErrInvalidProblemVersion.Error()
	}
	return fmt.Sprintf("%s: %s (%s)", ErrInvalidProblemVersion, err.Field, err.Reason)
}

func (*ValidationError) Unwrap() error { return ErrInvalidProblemVersion }

// Limits is the immutable per-test resource policy copied into a version.
type Limits struct {
	CPUTimeMilliseconds  int `json:"cpu_time_limit_ms"`
	WallTimeMilliseconds int `json:"wall_time_limit_ms"`
	MemoryKilobytes      int `json:"memory_limit_kb"`
	OutputBytes          int `json:"output_limit_bytes"`
	ProcessCount         int `json:"process_limit"`
}

func (limits Limits) Validate() error {
	switch {
	case limits.CPUTimeMilliseconds < problemcontract.MinimumCPUTimeLimitMilliseconds ||
		limits.CPUTimeMilliseconds > problemcontract.MaximumCPUTimeLimitMilliseconds:
		return invalidVersionField("cpu_time_limit_ms", "out_of_range")
	case limits.WallTimeMilliseconds < limits.CPUTimeMilliseconds ||
		limits.WallTimeMilliseconds > problemcontract.MaximumWallTimeLimitMilliseconds:
		return invalidVersionField("wall_time_limit_ms", "out_of_range")
	case limits.MemoryKilobytes < problemcontract.MinimumMemoryLimitKilobytes ||
		limits.MemoryKilobytes > problemcontract.MaximumMemoryLimitKilobytes:
		return invalidVersionField("memory_limit_kb", "out_of_range")
	case limits.OutputBytes < problemcontract.MinimumOutputLimitBytes ||
		limits.OutputBytes > problemcontract.MaximumOutputLimitBytes:
		return invalidVersionField("output_limit_bytes", "out_of_range")
	case limits.ProcessCount < problemcontract.MinimumProcessLimit ||
		limits.ProcessCount > problemcontract.MaximumProcessLimit:
		return invalidVersionField("process_limit", "out_of_range")
	default:
		return nil
	}
}

type TagSnapshotItem struct {
	TagID      uuid.UUID `json:"tag_id"`
	TagVersion int64     `json:"tag_version"`
	Name       string    `json:"name"`
}

type TagSnapshot struct {
	Items []TagSnapshotItem `json:"items"`
}

type ElementSnapshotItem struct {
	ElementID         uuid.UUID `json:"element_id"`
	ElementVersion    int64     `json:"element_version"`
	Name              string    `json:"name"`
	Code              string    `json:"code"`
	Description       string    `json:"description"`
	WeightBasisPoints int       `json:"weight_bps"`
}

type ElementSnapshot struct {
	Items []ElementSnapshotItem `json:"items"`
}

// RewardSnapshot freezes taxonomy labels and reward facts used by a Problem.
type RewardSnapshot struct {
	DifficultyID          uuid.UUID        `json:"difficulty_id"`
	DifficultyVersion     int64            `json:"difficulty_version"`
	DifficultyName        string           `json:"difficulty_name"`
	DifficultyLevel       int              `json:"difficulty_level"`
	DifficultyDescription string           `json:"difficulty_description"`
	BaseExperience        int64            `json:"base_exp"`
	Tags                  TagSnapshot      `json:"tags"`
	Elements              *ElementSnapshot `json:"elements"`
	Checksum              [32]byte         `json:"-"`
}

func (snapshot RewardSnapshot) Validate() error {
	if !validDifficultySnapshot(snapshot) {
		return invalidVersionField("difficulty", "invalid_snapshot")
	}
	if snapshot.BaseExperience < 0 ||
		snapshot.BaseExperience > problemcontract.MaximumBaseExperience {
		return invalidVersionField("base_exp", "out_of_range")
	}
	if err := validateTagSnapshot(snapshot.Tags); err != nil {
		return err
	}
	if snapshot.Elements != nil {
		if err := validateElementSnapshot(*snapshot.Elements); err != nil {
			return err
		}
	}
	computed, err := snapshot.ComputeChecksum()
	if err != nil {
		return err
	}
	if snapshot.Checksum == ([32]byte{}) || snapshot.Checksum != computed {
		return errors.Join(ErrInvalidProblemVersion, ErrRewardChecksum)
	}
	return nil
}

// ComputeChecksum returns the v3 canonical reward digest without mutating the
// receiver. Callers set Checksum explicitly before persistence.
func (snapshot RewardSnapshot) ComputeChecksum() ([32]byte, error) {
	if !validDifficultySnapshot(snapshot) ||
		snapshot.BaseExperience < 0 ||
		snapshot.BaseExperience > problemcontract.MaximumBaseExperience {
		return [32]byte{}, invalidVersionField("reward_snapshot", "invalid")
	}
	if err := validateTagSnapshot(snapshot.Tags); err != nil {
		return [32]byte{}, err
	}
	if snapshot.Elements != nil {
		if err := validateElementSnapshot(*snapshot.Elements); err != nil {
			return [32]byte{}, err
		}
	}

	digest := sha256.New()
	writeChecksumPart(digest, []byte("judgify.problem-reward-snapshot.v3"))
	writeChecksumPart(digest, snapshot.DifficultyID[:])
	writeChecksumInt64(digest, snapshot.DifficultyVersion)
	writeChecksumPart(digest, []byte(snapshot.DifficultyName))
	writeChecksumInt64(digest, int64(snapshot.DifficultyLevel))
	writeChecksumPart(digest, []byte(snapshot.DifficultyDescription))
	writeChecksumInt64(digest, snapshot.BaseExperience)
	writeChecksumInt64(digest, int64(len(snapshot.Tags.Items)))
	for _, item := range snapshot.Tags.Items {
		writeChecksumPart(digest, item.TagID[:])
		writeChecksumInt64(digest, item.TagVersion)
		writeChecksumPart(digest, []byte(item.Name))
	}
	if snapshot.Elements == nil {
		writeChecksumPart(digest, nil)
	} else {
		writeChecksumPart(digest, []byte{1})
		writeChecksumInt64(digest, int64(len(snapshot.Elements.Items)))
		for _, item := range snapshot.Elements.Items {
			writeChecksumPart(digest, item.ElementID[:])
			writeChecksumInt64(digest, item.ElementVersion)
			writeChecksumPart(digest, []byte(item.Name))
			writeChecksumPart(digest, []byte(item.Code))
			writeChecksumPart(digest, []byte(item.Description))
			writeChecksumInt64(digest, int64(item.WeightBasisPoints))
		}
	}
	return checksumFromHash(digest), nil
}

// ProblemVersion is one insert-only authored and judge-policy snapshot.
type ProblemVersion struct {
	ID                          uuid.UUID       `json:"problem_version_id"`
	ProblemID                   uuid.UUID       `json:"problem_id"`
	Version                     int64           `json:"version"`
	Status                      int             `json:"status"`
	Title                       string          `json:"title"`
	StatementMarkdown           []byte          `json:"statement_markdown"`
	RenderOwnerProblemVersionID uuid.UUID       `json:"render_owner_problem_version_id"`
	RenderSourceID              uuid.UUID       `json:"render_source_id"`
	RenderSourceKind            string          `json:"render_source_kind"`
	RenderSourceChecksum        [32]byte        `json:"render_source_checksum"`
	RenderArtifactID            uuid.UUID       `json:"render_artifact_id"`
	Reward                      RewardSnapshot  `json:"reward"`
	RewardChecksum              [32]byte        `json:"reward_snapshot_checksum"`
	Limits                      Limits          `json:"limits"`
	CheckerKey                  string          `json:"checker_key"`
	CheckerVersion              string          `json:"checker_version"`
	CheckerConfig               json.RawMessage `json:"checker_config"`
	TestsetRevisionID           uuid.UUID       `json:"testset_revision_id"`
	TestPackageChecksum         [32]byte        `json:"test_package_sha256"`
	TestCount                   int             `json:"test_count"`
	AllowedRuntimeKeys          []string        `json:"allowed_runtime_keys"`
	CreatedBy                   uuid.UUID       `json:"created_by"`
	CreatedAt                   time.Time       `json:"created_at"`
	ContentChecksum             [32]byte        `json:"content_checksum"`
}

func (version ProblemVersion) Validate() error {
	if version.ID == uuid.Nil || version.ProblemID == uuid.Nil {
		return invalidVersionField("identity", "nil_uuid")
	}
	if version.Version < 1 ||
		version.Version > problemcontract.MaximumProblemVersionNumber {
		return invalidVersionField("version", "out_of_range")
	}
	if version.Status != problemcontract.StatusPublished &&
		version.Status != problemcontract.StatusArchived {
		return invalidVersionField("status", "invalid")
	}
	if err := validateBoundedText("title", version.Title, problemcontract.MaximumTitleBytes, true); err != nil {
		return err
	}
	normalized, err := contentrender.NormalizeMarkdown(version.StatementMarkdown)
	if err != nil || len(version.StatementMarkdown) == 0 ||
		len(version.StatementMarkdown) > problemcontract.MaximumStatementMarkdownBytes ||
		strings.TrimSpace(string(version.StatementMarkdown)) == "" ||
		!bytes.Equal(normalized.Bytes, version.StatementMarkdown) {
		return invalidVersionField("statement_markdown", "not_canonical")
	}
	if version.RenderOwnerProblemVersionID == uuid.Nil ||
		version.RenderSourceID == uuid.Nil ||
		version.RenderSourceKind != problemcontract.RenderSourceKindProblemStatement ||
		version.RenderSourceChecksum == ([32]byte{}) ||
		version.RenderSourceChecksum != normalized.Checksum ||
		version.RenderArtifactID == uuid.Nil {
		return invalidVersionField("render_source", "identity_mismatch")
	}
	if err := version.Reward.Validate(); err != nil {
		return err
	}
	if version.RewardChecksum == ([32]byte{}) ||
		version.RewardChecksum != version.Reward.Checksum {
		return errors.Join(ErrInvalidProblemVersion, ErrRewardChecksum)
	}
	if err := version.Limits.Validate(); err != nil {
		return err
	}
	if !validProtocolIdentifier(version.CheckerKey, problemcontract.MaximumCheckerKeyBytes) {
		return invalidVersionField("checker_key", "invalid")
	}
	if !validProtocolIdentifier(version.CheckerVersion, problemcontract.MaximumCheckerVersionBytes) {
		return invalidVersionField("checker_version", "invalid")
	}
	canonicalConfig, err := canonicalJSONObject(version.CheckerConfig, problemcontract.MaximumCheckerConfigBytes)
	if err != nil || !bytes.Equal(canonicalConfig, version.CheckerConfig) {
		return errors.Join(ErrInvalidProblemVersion, ErrNonCanonicalJSON)
	}
	if version.TestsetRevisionID == uuid.Nil ||
		version.TestPackageChecksum == ([32]byte{}) ||
		version.TestCount < 1 || version.TestCount > problemcontract.MaximumTestCases {
		return invalidVersionField("test_package", "invalid_identity")
	}
	if err := validateRuntimeKeys(version.AllowedRuntimeKeys); err != nil {
		return err
	}
	if version.CreatedBy == uuid.Nil || version.CreatedAt.IsZero() {
		return invalidVersionField("provenance", "invalid")
	}
	computed, err := version.ComputeContentChecksum()
	if err != nil {
		return err
	}
	if version.ContentChecksum == ([32]byte{}) || version.ContentChecksum != computed {
		return errors.Join(ErrInvalidProblemVersion, ErrProblemVersionChecksum)
	}
	return nil
}

// ComputeContentChecksum binds authored source and every executable/reward
// policy fact, but intentionally excludes row identity and timestamps.
func (version ProblemVersion) ComputeContentChecksum() ([32]byte, error) {
	if version.Status != problemcontract.StatusPublished &&
		version.Status != problemcontract.StatusArchived {
		return [32]byte{}, invalidVersionField("status", "invalid")
	}
	if err := validateBoundedText("title", version.Title, problemcontract.MaximumTitleBytes, true); err != nil {
		return [32]byte{}, err
	}
	normalized, err := contentrender.NormalizeMarkdown(version.StatementMarkdown)
	if err != nil || len(version.StatementMarkdown) == 0 ||
		len(version.StatementMarkdown) > problemcontract.MaximumStatementMarkdownBytes ||
		strings.TrimSpace(string(version.StatementMarkdown)) == "" ||
		!bytes.Equal(normalized.Bytes, version.StatementMarkdown) {
		return [32]byte{}, invalidVersionField("statement_markdown", "not_canonical")
	}
	if version.RenderOwnerProblemVersionID == uuid.Nil ||
		version.RenderSourceKind != problemcontract.RenderSourceKindProblemStatement ||
		version.RenderSourceChecksum != normalized.Checksum {
		return [32]byte{}, invalidVersionField("render_source", "identity_mismatch")
	}
	rewardChecksum, err := version.Reward.ComputeChecksum()
	if err != nil || version.Reward.Checksum != rewardChecksum {
		return [32]byte{}, errors.Join(ErrInvalidProblemVersion, ErrRewardChecksum)
	}
	if err := version.Limits.Validate(); err != nil {
		return [32]byte{}, err
	}
	if !validProtocolIdentifier(version.CheckerKey, problemcontract.MaximumCheckerKeyBytes) ||
		!validProtocolIdentifier(version.CheckerVersion, problemcontract.MaximumCheckerVersionBytes) {
		return [32]byte{}, invalidVersionField("checker", "invalid")
	}
	canonicalConfig, err := canonicalJSONObject(version.CheckerConfig, problemcontract.MaximumCheckerConfigBytes)
	if err != nil || !bytes.Equal(canonicalConfig, version.CheckerConfig) {
		return [32]byte{}, errors.Join(ErrInvalidProblemVersion, ErrNonCanonicalJSON)
	}
	if version.TestsetRevisionID == uuid.Nil ||
		version.TestPackageChecksum == ([32]byte{}) ||
		version.TestCount < 1 || version.TestCount > problemcontract.MaximumTestCases {
		return [32]byte{}, invalidVersionField("test_package", "invalid_identity")
	}
	if err := validateRuntimeKeys(version.AllowedRuntimeKeys); err != nil {
		return [32]byte{}, err
	}

	digest := sha256.New()
	writeChecksumPart(digest, []byte("judgify.problem-version-content.v1"))
	writeChecksumInt64(digest, int64(version.Status))
	writeChecksumPart(digest, []byte(version.Title))
	writeChecksumPart(digest, normalized.Bytes)
	writeChecksumPart(digest, []byte(version.RenderSourceKind))
	writeChecksumPart(digest, version.RenderSourceChecksum[:])
	writeChecksumPart(digest, version.RenderArtifactID[:])
	writeChecksumPart(digest, rewardChecksum[:])
	writeChecksumInt64(digest, int64(version.Limits.CPUTimeMilliseconds))
	writeChecksumInt64(digest, int64(version.Limits.WallTimeMilliseconds))
	writeChecksumInt64(digest, int64(version.Limits.MemoryKilobytes))
	writeChecksumInt64(digest, int64(version.Limits.OutputBytes))
	writeChecksumInt64(digest, int64(version.Limits.ProcessCount))
	writeChecksumPart(digest, []byte(version.CheckerKey))
	writeChecksumPart(digest, []byte(version.CheckerVersion))
	writeChecksumPart(digest, canonicalConfig)
	writeChecksumPart(digest, version.TestsetRevisionID[:])
	writeChecksumPart(digest, version.TestPackageChecksum[:])
	writeChecksumInt64(digest, int64(version.TestCount))
	writeChecksumInt64(digest, int64(len(version.AllowedRuntimeKeys)))
	for _, runtimeKey := range version.AllowedRuntimeKeys {
		writeChecksumPart(digest, []byte(runtimeKey))
	}
	return checksumFromHash(digest), nil
}

// CanonicalizeCheckerConfig validates a bounded JSON object, rejects duplicate
// keys/excessive nesting, and returns owned deterministic bytes.
func CanonicalizeCheckerConfig(value json.RawMessage) (json.RawMessage, error) {
	canonical, err := canonicalJSONObject(value, problemcontract.MaximumCheckerConfigBytes)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(canonical), nil
}

func validateTagSnapshot(snapshot TagSnapshot) error {
	if len(snapshot.Items) > problemcontract.MaximumTags {
		return invalidVersionField("tag_snapshot", "invalid")
	}
	previous := uuid.Nil
	for index, item := range snapshot.Items {
		if item.TagID == uuid.Nil || item.TagVersion < 1 ||
			item.TagVersion > problemcontract.MaximumTaxonomyVersion ||
			!validTaxonomyText(item.Name, 50, false) {
			return invalidVersionField("tag_snapshot", "invalid_item")
		}
		if index > 0 && bytes.Compare(previous[:], item.TagID[:]) >= 0 {
			return invalidVersionField("tag_snapshot", "not_strictly_sorted")
		}
		previous = item.TagID
	}
	return nil
}

func validateElementSnapshot(snapshot ElementSnapshot) error {
	if len(snapshot.Items) == 0 || len(snapshot.Items) > problemcontract.MaximumElements {
		return invalidVersionField("element_snapshot", "invalid")
	}
	previous := uuid.Nil
	totalWeight := 0
	for index, item := range snapshot.Items {
		if item.ElementID == uuid.Nil || item.ElementVersion < 1 ||
			item.ElementVersion > problemcontract.MaximumTaxonomyVersion ||
			!validTaxonomyText(item.Name, 50, false) ||
			!validTaxonomyText(item.Code, 20, false) ||
			!validTaxonomyText(item.Description, 255, true) ||
			item.WeightBasisPoints < 1 ||
			item.WeightBasisPoints > problemcontract.MaximumRewardWeightBasisPoints {
			return invalidVersionField("element_snapshot", "invalid_item")
		}
		if index > 0 && bytes.Compare(previous[:], item.ElementID[:]) >= 0 {
			return invalidVersionField("element_snapshot", "not_strictly_sorted")
		}
		totalWeight += item.WeightBasisPoints
		if totalWeight > problemcontract.MaximumRewardWeightBasisPoints {
			return invalidVersionField("element_snapshot", "weight_overflow")
		}
		previous = item.ElementID
	}
	if totalWeight != problemcontract.MaximumRewardWeightBasisPoints {
		return invalidVersionField("element_snapshot", "weight_total")
	}
	return nil
}

func validDifficultySnapshot(snapshot RewardSnapshot) bool {
	return snapshot.DifficultyID != uuid.Nil &&
		snapshot.DifficultyVersion >= 1 &&
		snapshot.DifficultyVersion <= problemcontract.MaximumDifficultyVersion &&
		validTaxonomyText(snapshot.DifficultyName, 50, false) &&
		snapshot.DifficultyLevel >= 1 &&
		validTaxonomyText(snapshot.DifficultyDescription, 255, true)
}

func validTaxonomyText(value string, maximumBytes int, optional bool) bool {
	if value == "" {
		return optional
	}
	return len(value) <= maximumBytes && utf8.ValidString(value)
}

func validateRuntimeKeys(values []string) error {
	if len(values) == 0 || len(values) > problemcontract.MaximumAllowedRuntimes ||
		!slices.IsSorted(values) {
		return invalidVersionField("allowed_runtime_keys", "invalid")
	}
	for index, value := range values {
		if !validProtocolIdentifier(value, problemcontract.MaximumRuntimeKeyBytes) ||
			(index > 0 && value == values[index-1]) {
			return invalidVersionField("allowed_runtime_keys", "invalid_item")
		}
	}
	return nil
}

func validateBoundedText(field, value string, maximumBytes int, rejectBlank bool) error {
	if maximumBytes < 1 || !utf8.ValidString(value) || strings.IndexByte(value, 0) >= 0 ||
		len(value) > maximumBytes || (rejectBlank && strings.TrimSpace(value) == "") {
		return invalidVersionField(field, "invalid_text")
	}
	return nil
}

func validProtocolIdentifier(value string, maximumBytes int) bool {
	if len(value) == 0 || len(value) > maximumBytes {
		return false
	}
	for index := range len(value) {
		character := value[index]
		if (character >= 'a' && character <= 'z') ||
			(character >= '0' && character <= '9') ||
			(index > 0 && (character == '.' || character == '_' || character == '-')) {
			continue
		}
		return false
	}
	return true
}

func canonicalJSONObject(value json.RawMessage, maximumBytes int) ([]byte, error) {
	if len(value) == 0 || len(value) > maximumBytes {
		return nil, ErrNonCanonicalJSON
	}
	decoder := json.NewDecoder(bytes.NewReader(value))
	decoded, err := decodeCanonicalJSONValue(decoder, 0)
	if err != nil {
		return nil, errors.Join(ErrNonCanonicalJSON, err)
	}
	if _, ok := decoded.(map[string]any); !ok {
		return nil, ErrNonCanonicalJSON
	}
	if token, err := decoder.Token(); !errors.Is(err, io.EOF) || token != nil {
		return nil, ErrNonCanonicalJSON
	}
	canonical, err := json.Marshal(decoded)
	if err != nil || len(canonical) > maximumBytes {
		return nil, ErrNonCanonicalJSON
	}
	return canonical, nil
}

func decodeCanonicalJSONValue(decoder *json.Decoder, depth int) (any, error) {
	const maximumJSONDepth = 32
	if depth > maximumJSONDepth {
		return nil, errors.New("maximum JSON depth exceeded")
	}
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	delimiter, isDelimiter := token.(json.Delim)
	if !isDelimiter {
		return token, nil
	}
	switch delimiter {
	case '{':
		object := make(map[string]any)
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			key, ok := keyToken.(string)
			if !ok {
				return nil, errors.New("invalid JSON object key")
			}
			if _, duplicate := object[key]; duplicate {
				return nil, errors.New("duplicate JSON object key")
			}
			item, err := decodeCanonicalJSONValue(decoder, depth+1)
			if err != nil {
				return nil, err
			}
			object[key] = item
		}
		if closeToken, err := decoder.Token(); err != nil || closeToken != json.Delim('}') {
			return nil, errors.New("unterminated JSON object")
		}
		return object, nil
	case '[':
		array := make([]any, 0)
		for decoder.More() {
			item, err := decodeCanonicalJSONValue(decoder, depth+1)
			if err != nil {
				return nil, err
			}
			array = append(array, item)
		}
		if closeToken, err := decoder.Token(); err != nil || closeToken != json.Delim(']') {
			return nil, errors.New("unterminated JSON array")
		}
		return array, nil
	default:
		return nil, errors.New("unexpected JSON delimiter")
	}
}

func invalidVersionField(field, reason string) error {
	return &ValidationError{Field: field, Reason: reason}
}

func writeChecksumPart(digest hash.Hash, value []byte) {
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(value)))
	_, _ = digest.Write(length[:])
	_, _ = digest.Write(value)
}

func writeChecksumInt64(digest hash.Hash, value int64) {
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], uint64(value))
	writeChecksumPart(digest, encoded[:])
}

func checksumFromHash(digest hash.Hash) [32]byte {
	var checksum [32]byte
	copy(checksum[:], digest.Sum(nil))
	return checksum
}
