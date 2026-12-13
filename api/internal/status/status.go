// Package status defines stable IDs for persisted, translatable workflow states.
package status

const (
	ContentPublished = 1
	ContentArchived  = 2

	SubmissionQueued               = 10
	SubmissionJudging              = 11
	SubmissionAccepted             = 12
	SubmissionWrongAnswer          = 13
	SubmissionCompileError         = 14
	SubmissionRuntimeError         = 15
	SubmissionTimeLimitExceeded    = 16
	SubmissionMemoryLimitExceeded  = 17
	SubmissionProcessLimitExceeded = 18
	SubmissionOutputLimitExceeded  = 19
	SubmissionSystemError          = 20
	SubmissionCancelled            = 21
)

type SubmissionState struct {
	ID             int
	Code           string
	NameKey        string
	DescriptionKey string
}

var submissionStates = [...]SubmissionState{
	{ID: SubmissionQueued, Code: "pending", NameKey: SubmissionQueuedNameKey, DescriptionKey: SubmissionQueuedDescriptionKey},
	{ID: SubmissionJudging, Code: "judging", NameKey: SubmissionJudgingNameKey, DescriptionKey: SubmissionJudgingDescriptionKey},
	{ID: SubmissionAccepted, Code: "accepted", NameKey: SubmissionAcceptedNameKey, DescriptionKey: SubmissionAcceptedDescriptionKey},
	{ID: SubmissionWrongAnswer, Code: "wrong_answer", NameKey: SubmissionWrongAnswerNameKey, DescriptionKey: SubmissionWrongAnswerDescriptionKey},
	{ID: SubmissionCompileError, Code: "compile_error", NameKey: SubmissionCompileErrorNameKey, DescriptionKey: SubmissionCompileErrorDescriptionKey},
	{ID: SubmissionRuntimeError, Code: "runtime_error", NameKey: SubmissionRuntimeErrorNameKey, DescriptionKey: SubmissionRuntimeErrorDescriptionKey},
	{ID: SubmissionTimeLimitExceeded, Code: "time_limit_exceeded", NameKey: SubmissionTimeLimitExceededNameKey, DescriptionKey: SubmissionTimeLimitExceededDescriptionKey},
	{ID: SubmissionMemoryLimitExceeded, Code: "memory_limit_exceeded", NameKey: SubmissionMemoryLimitExceededNameKey, DescriptionKey: SubmissionMemoryLimitExceededDescriptionKey},
	{ID: SubmissionProcessLimitExceeded, Code: "process_limit_exceeded", NameKey: SubmissionProcessLimitExceededNameKey, DescriptionKey: SubmissionProcessLimitExceededDescriptionKey},
	{ID: SubmissionOutputLimitExceeded, Code: "output_limit_exceeded", NameKey: SubmissionOutputLimitExceededNameKey, DescriptionKey: SubmissionOutputLimitExceededDescriptionKey},
	{ID: SubmissionSystemError, Code: "internal_error", NameKey: SubmissionSystemErrorNameKey, DescriptionKey: SubmissionSystemErrorDescriptionKey},
	{ID: SubmissionCancelled, Code: "cancelled", NameKey: SubmissionCancelledNameKey, DescriptionKey: SubmissionCancelledDescriptionKey},
}

func SubmissionStateByID(id int) (SubmissionState, bool) {
	for _, state := range submissionStates {
		if state.ID == id {
			return state, true
		}
	}
	return SubmissionState{}, false
}

func SubmissionStateByCode(code string) (SubmissionState, bool) {
	for _, state := range submissionStates {
		if state.Code == code {
			return state, true
		}
	}
	return SubmissionState{}, false
}

const Domain = "status"

const (
	ContentPublishedNameKey                      = "status.content.published.name"
	ContentPublishedDescriptionKey               = "status.content.published.description"
	ContentArchivedNameKey                       = "status.content.archived.name"
	ContentArchivedDescriptionKey                = "status.content.archived.description"
	SubmissionQueuedNameKey                      = "status.submission.queued.name"
	SubmissionQueuedDescriptionKey               = "status.submission.queued.description"
	SubmissionJudgingNameKey                     = "status.submission.judging.name"
	SubmissionJudgingDescriptionKey              = "status.submission.judging.description"
	SubmissionAcceptedNameKey                    = "status.submission.accepted.name"
	SubmissionAcceptedDescriptionKey             = "status.submission.accepted.description"
	SubmissionWrongAnswerNameKey                 = "status.submission.wrong_answer.name"
	SubmissionWrongAnswerDescriptionKey          = "status.submission.wrong_answer.description"
	SubmissionCompileErrorNameKey                = "status.submission.compile_error.name"
	SubmissionCompileErrorDescriptionKey         = "status.submission.compile_error.description"
	SubmissionRuntimeErrorNameKey                = "status.submission.runtime_error.name"
	SubmissionRuntimeErrorDescriptionKey         = "status.submission.runtime_error.description"
	SubmissionTimeLimitExceededNameKey           = "status.submission.time_limit_exceeded.name"
	SubmissionTimeLimitExceededDescriptionKey    = "status.submission.time_limit_exceeded.description"
	SubmissionMemoryLimitExceededNameKey         = "status.submission.memory_limit_exceeded.name"
	SubmissionMemoryLimitExceededDescriptionKey  = "status.submission.memory_limit_exceeded.description"
	SubmissionProcessLimitExceededNameKey        = "status.submission.process_limit_exceeded.name"
	SubmissionProcessLimitExceededDescriptionKey = "status.submission.process_limit_exceeded.description"
	SubmissionOutputLimitExceededNameKey         = "status.submission.output_limit_exceeded.name"
	SubmissionOutputLimitExceededDescriptionKey  = "status.submission.output_limit_exceeded.description"
	SubmissionSystemErrorNameKey                 = "status.submission.system_error.name"
	SubmissionSystemErrorDescriptionKey          = "status.submission.system_error.description"
	SubmissionCancelledNameKey                   = "status.submission.cancelled.name"
	SubmissionCancelledDescriptionKey            = "status.submission.cancelled.description"
)
