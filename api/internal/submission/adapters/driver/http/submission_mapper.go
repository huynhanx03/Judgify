package http

import (
	"fmt"

	"github.com/google/uuid"
	commondto "github.com/huynhanx03/go-common/pkg/dto"
	"github.com/huynhanx03/judgify/internal/ports"
	contract "github.com/huynhanx03/judgify/internal/submission/contract"
)

func toSubmissionResponse(value *contract.SubmissionResponse) *submissionResponse {
	if value == nil {
		return nil
	}
	response := &submissionResponse{ID: value.ID.String(), ProblemID: value.ProblemID.String(), UserID: value.UserID.String(), ContestID: toSubmissionUUIDPointer(value.ContestID), Language: value.Language, SourceCode: value.SourceCode, Status: value.Status, StatusID: value.StatusID, statusNameKey: value.StatusNameKey, statusDescriptionKey: value.StatusDescriptionKey, LatestRunNumber: value.LatestRunNumber, PassedCount: value.PassedCount, TotalCount: value.TotalCount, TimeMs: value.TimeMs, MemoryKb: value.MemoryKb, ErrorMessage: value.ErrorMessage, CreatedAt: value.CreatedAt}
	response.TestResults = toSubmissionTestResultResponses(value.TestResults)
	return response
}

func toSubmissionTestResultResponses(values []contract.SubmissionTestResultResponse) []submissionTestResultResponse {
	if len(values) == 0 {
		return nil
	}
	result := make([]submissionTestResultResponse, len(values))
	for index, value := range values {
		result[index] = submissionTestResultResponse{
			TestNumber:           value.TestNumber,
			Status:               value.Status,
			StatusID:             value.StatusID,
			statusNameKey:        value.StatusNameKey,
			statusDescriptionKey: value.StatusDescriptionKey,
			TimeMs:               value.TimeMs,
			MemoryKb:             value.MemoryKb,
		}
	}
	return result
}

func toSubmissionUUIDPointer(value *uuid.UUID) *string {
	if value == nil {
		return nil
	}
	result := value.String()
	return &result
}

func toSubmissionSummaryResponse(value *contract.SubmissionSummaryResponse) *submissionSummaryResponse {
	if value == nil {
		return nil
	}
	return &submissionSummaryResponse{ID: value.ID.String(), ProblemID: value.ProblemID.String(), UserID: value.UserID.String(), ContestID: toSubmissionUUIDPointer(value.ContestID), Language: value.Language, Status: value.Status, StatusID: value.StatusID, statusNameKey: value.StatusNameKey, statusDescriptionKey: value.StatusDescriptionKey, PassedCount: value.PassedCount, TotalCount: value.TotalCount, TimeMs: value.TimeMs, MemoryKb: value.MemoryKb, CreatedAt: value.CreatedAt}
}
func toSubmissionSummaryResponses(values []*contract.SubmissionSummaryResponse) []*submissionSummaryResponse {
	result := make([]*submissionSummaryResponse, len(values))
	for i, value := range values {
		result[i] = toSubmissionSummaryResponse(value)
	}
	return result
}

func toMySubmissionsPageResponse(value *contract.MySubmissionsPageResponse) *mySubmissionsPageResponse {
	if value == nil {
		return nil
	}
	return &mySubmissionsPageResponse{Items: toSubmissionSummaryResponses(value.Items), NextCursor: value.NextCursor, HasMore: value.HasMore}
}

func toAdminSubmissionSummaryResponse(value *contract.AdminSubmissionSummaryResponse) *adminSubmissionSummaryResponse {
	if value == nil {
		return nil
	}
	return &adminSubmissionSummaryResponse{ID: value.ID.String(), ProblemID: value.ProblemID.String(), UserID: value.UserID.String(), ContestID: toSubmissionUUIDPointer(value.ContestID), Language: value.Language, Status: value.Status, StatusID: value.StatusID, statusNameKey: value.StatusNameKey, statusDescriptionKey: value.StatusDescriptionKey, PassedCount: value.PassedCount, TotalCount: value.TotalCount, TimeMs: value.TimeMs, MemoryKb: value.MemoryKb, LatestRunStartedAt: value.LatestRunStartedAt, CompletedAt: value.CompletedAt, VerdictVersion: value.VerdictVersion, CreatedAt: value.CreatedAt, UpdatedAt: value.UpdatedAt}
}

func toAdminSubmissionDetailResponse(value *contract.AdminSubmissionDetailResponse) *adminSubmissionDetailResponse {
	if value == nil {
		return nil
	}
	return &adminSubmissionDetailResponse{adminSubmissionSummaryResponse: toAdminSubmissionSummaryResponse(&value.AdminSubmissionSummaryResponse), SourceCode: value.SourceCode, ErrorMessage: value.ErrorMessage, AggregateVersion: value.AggregateVersion, LatestRunNumber: value.LatestRunNumber, LatestRunPhase: value.LatestRunPhase, LatestRunOutcome: value.LatestRunOutcome}
}

func toAdminSubmissionPageResponse(value *commondto.Paginated[*contract.AdminSubmissionSummaryResponse]) *commondto.Paginated[*adminSubmissionSummaryResponse] {
	return commondto.MapPaginated(value, toAdminSubmissionSummaryResponse)
}

func toSubmissionID(request *submissionIDRequest) (uuid.UUID, error) {
	id, err := uuid.Parse(request.ID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("parse submission id: %w", err)
	}
	return id, nil
}

func toCreateSubmissionCommand(request *createSubmissionRequest) (*contract.CreateSubmissionCommand, error) {
	problemID, err := uuid.Parse(request.ProblemID)
	if err != nil {
		return nil, fmt.Errorf("parse submission problem id: %w", err)
	}
	var contestID, contestProblemID *uuid.UUID
	if request.ContestID != nil {
		value, err := uuid.Parse(*request.ContestID)
		if err != nil {
			return nil, fmt.Errorf("parse submission contest id: %w", err)
		}
		contestID = &value
	}
	if request.ContestProblemID != nil {
		value, err := uuid.Parse(*request.ContestProblemID)
		if err != nil {
			return nil, fmt.Errorf("parse submission contest problem id: %w", err)
		}
		contestProblemID = &value
	}
	return &contract.CreateSubmissionCommand{ProblemID: problemID, RuntimeKey: request.RuntimeKey, SourceCode: request.SourceCode, ContestID: contestID, ContestProblemID: contestProblemID}, nil
}

func toRejudgeCommand(request *rejudgeSubmissionRequest, submissionID uuid.UUID, key uuid.UUID) ports.RejudgeCommand {
	return ports.RejudgeCommand{SubmissionID: submissionID, ExpectedVersion: request.ExpectedVersion, Reason: request.Reason, IdempotencyKey: key}
}

func toCancelCommand(request *cancelSubmissionRequest, submissionID uuid.UUID) ports.CancelCommand {
	return ports.CancelCommand{SubmissionID: submissionID, RunNumber: request.RunNumber, ExpectedVersion: request.ExpectedVersion, Reason: request.Reason}
}

func toJudgeOperationResponse(result *contract.JudgeOperationResponse) *judgeOperationResponse {
	if result == nil {
		return nil
	}
	response := &judgeOperationResponse{SubmissionID: result.SubmissionID.String(), RunNumber: result.RunNumber, AggregateVersion: result.AggregateVersion, Phase: result.Phase, Outcome: result.Outcome, IdempotentReplay: result.IdempotentReplay}
	if result.RunID != nil {
		runID := result.RunID.String()
		response.RunID = &runID
	}
	return response
}

func toSubmissionAcceptedResponse(result *contract.SubmissionAcceptedResponse) *submissionAcceptedResponse {
	if result == nil {
		return nil
	}
	response := &submissionAcceptedResponse{ID: result.ID.String(), AggregateVersion: result.AggregateVersion, LatestRunNumber: result.LatestRunNumber, LatestRunPhase: result.LatestRunPhase, LatestRunOutcome: result.LatestRunOutcome, StatusID: result.StatusID, statusNameKey: result.StatusNameKey, statusDescriptionKey: result.StatusDescriptionKey, ActiveRunNumber: result.ActiveRunNumber, ActiveVerdict: result.ActiveVerdict, SubmittedAt: result.SubmittedAt, ContestSubmissionSequence: result.ContestSubmissionSequence, CID: result.CID, IdempotentReplay: result.IdempotentReplay}
	if result.ActiveRunID != nil {
		value := result.ActiveRunID.String()
		response.ActiveRunID = &value
	}
	return response
}

func toProblemID(request *problemSubmissionsRequest) (uuid.UUID, error) {
	id, err := uuid.Parse(request.ProblemID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("parse submission problem id: %w", err)
	}
	return id, nil
}
