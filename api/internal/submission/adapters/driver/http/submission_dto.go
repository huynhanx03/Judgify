package http

import "time"

type submissionResponse struct {
	ID                   string                         `json:"id"`
	ProblemID            string                         `json:"problem_id"`
	UserID               string                         `json:"user_id"`
	ContestID            *string                        `json:"contest_id,omitempty"`
	Language             string                         `json:"language"`
	SourceCode           string                         `json:"source_code"`
	Status               string                         `json:"status"`
	StatusID             int                            `json:"status_id"`
	StatusName           string                         `json:"status_name"`
	StatusDescription    string                         `json:"status_description"`
	statusNameKey        string                         `json:"-"`
	statusDescriptionKey string                         `json:"-"`
	LatestRunNumber      int                            `json:"latest_run_number,omitempty"`
	TestResults          []submissionTestResultResponse `json:"test_results,omitempty"`
	PassedCount          int                            `json:"passed_count"`
	TotalCount           int                            `json:"total_count"`
	TimeMs               *int                           `json:"time_ms,omitempty"`
	MemoryKb             *int                           `json:"memory_kb,omitempty"`
	ErrorMessage         *string                        `json:"error_message,omitempty"`
	CreatedAt            time.Time                      `json:"created_at"`
}

type submissionTestResultResponse struct {
	TestNumber           int    `json:"test_number"`
	Status               string `json:"status"`
	StatusID             int    `json:"status_id"`
	StatusName           string `json:"status_name"`
	StatusDescription    string `json:"status_description"`
	statusNameKey        string `json:"-"`
	statusDescriptionKey string `json:"-"`
	TimeMs               int    `json:"time_ms"`
	MemoryKb             int    `json:"memory_kb"`
}

type submissionSummaryResponse struct {
	ID                   string    `json:"id"`
	ProblemID            string    `json:"problem_id"`
	UserID               string    `json:"user_id"`
	ContestID            *string   `json:"contest_id,omitempty"`
	Language             string    `json:"language"`
	Status               string    `json:"status"`
	StatusID             int       `json:"status_id"`
	StatusName           string    `json:"status_name"`
	StatusDescription    string    `json:"status_description"`
	statusNameKey        string    `json:"-"`
	statusDescriptionKey string    `json:"-"`
	PassedCount          int       `json:"passed_count"`
	TotalCount           int       `json:"total_count"`
	TimeMs               *int      `json:"time_ms,omitempty"`
	MemoryKb             *int      `json:"memory_kb,omitempty"`
	CreatedAt            time.Time `json:"created_at"`
}

type mySubmissionsPageResponse struct {
	Items      []*submissionSummaryResponse `json:"items"`
	NextCursor *string                      `json:"next_cursor"`
	HasMore    bool                         `json:"has_more"`
}

type adminSubmissionSummaryResponse struct {
	ID                   string     `json:"id"`
	ProblemID            string     `json:"problem_id"`
	UserID               string     `json:"user_id"`
	ContestID            *string    `json:"contest_id,omitempty"`
	Language             string     `json:"language"`
	Status               string     `json:"status"`
	StatusID             int        `json:"status_id"`
	StatusName           string     `json:"status_name"`
	StatusDescription    string     `json:"status_description"`
	statusNameKey        string     `json:"-"`
	statusDescriptionKey string     `json:"-"`
	PassedCount          int        `json:"passed_count"`
	TotalCount           int        `json:"total_count"`
	TimeMs               *int       `json:"time_ms,omitempty"`
	MemoryKb             *int       `json:"memory_kb,omitempty"`
	LatestRunStartedAt   *time.Time `json:"latest_run_started_at,omitempty"`
	CompletedAt          *time.Time `json:"completed_at,omitempty"`
	VerdictVersion       int64      `json:"verdict_version"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

type adminSubmissionDetailResponse struct {
	*adminSubmissionSummaryResponse
	SourceCode       string  `json:"source_code"`
	ErrorMessage     *string `json:"error_message,omitempty"`
	AggregateVersion int64   `json:"aggregate_version"`
	LatestRunNumber  int64   `json:"latest_run_number"`
	LatestRunPhase   string  `json:"latest_run_phase"`
	LatestRunOutcome *string `json:"latest_run_outcome,omitempty"`
}

type submissionIDRequest struct {
	ID string `uri:"id" validate:"required,uuid"`
}

type createSubmissionRequest struct {
	ProblemID        string  `json:"problem_id" validate:"required,uuid"`
	RuntimeKey       string  `json:"runtime_key" validate:"required"`
	SourceCode       string  `json:"source_code" validate:"required"`
	ContestID        *string `json:"contest_id,omitempty" validate:"omitempty,uuid"`
	ContestProblemID *string `json:"contest_problem_id,omitempty" validate:"omitempty,uuid"`
}

type problemSubmissionsRequest struct {
	ProblemID string `uri:"id" validate:"required,uuid"`
}

type rejudgeSubmissionRequest struct {
	ExpectedVersion int64  `json:"expected_version" validate:"required,min=1"`
	Reason          string `json:"reason" validate:"required"`
}

type cancelSubmissionRequest struct {
	RunNumber       int64  `json:"run_number" validate:"required,min=1"`
	ExpectedVersion int64  `json:"expected_version" validate:"required,min=1"`
	Reason          string `json:"reason" validate:"required"`
}

type judgeOperationResponse struct {
	SubmissionID     string  `json:"submission_id"`
	RunNumber        int64   `json:"run_number"`
	AggregateVersion int64   `json:"aggregate_version"`
	Phase            string  `json:"phase"`
	Outcome          string  `json:"outcome,omitempty"`
	RunID            *string `json:"run_id,omitempty"`
	IdempotentReplay bool    `json:"idempotent_replay"`
}
type submissionAcceptedResponse struct {
	ID                        string    `json:"id"`
	AggregateVersion          int64     `json:"aggregate_version"`
	LatestRunNumber           int64     `json:"latest_run_number"`
	LatestRunPhase            string    `json:"latest_run_phase"`
	LatestRunOutcome          *string   `json:"latest_run_outcome"`
	StatusID                  int       `json:"status_id"`
	StatusName                string    `json:"status_name"`
	StatusDescription         string    `json:"status_description"`
	statusNameKey             string    `json:"-"`
	statusDescriptionKey      string    `json:"-"`
	ActiveRunID               *string   `json:"active_run_id"`
	ActiveRunNumber           *int64    `json:"active_run_number"`
	ActiveVerdict             *string   `json:"active_verdict"`
	SubmittedAt               time.Time `json:"submitted_at"`
	ContestSubmissionSequence *int64    `json:"contest_submission_sequence,omitempty"`
	CID                       string    `json:"cid"`
	IdempotentReplay          bool      `json:"idempotent_replay"`
}
