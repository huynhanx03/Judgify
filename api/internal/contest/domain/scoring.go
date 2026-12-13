package domain

import (
	"errors"
	"math"

	"github.com/google/uuid"
	submissionentity "github.com/huynhanx03/judgify/internal/submission/domain"
)

const ICPCWrongAttemptPenaltySeconds = 20 * 60

var (
	ErrInvalidContestScore    = errors.New("invalid contest score input")
	ErrInvalidContestStanding = errors.New("invalid contest standing")
)

// SubmissionScoreInput is one terminal submission used to rebuild a contest result.
type SubmissionScoreInput struct {
	ProblemID        uuid.UUID
	ContestProblemID uuid.UUID
	Points           int
	ElapsedMS        int64
	Sequence         int64
	Verdict          submissionentity.Verdict
}

// ProblemScore is the current score contribution of one problem.
type ProblemScore struct {
	ContestProblemID  uuid.UUID
	Points            int
	Score             int
	AcceptedElapsedMS *int64
	WrongAttempts     int
}

// StandingScore is the aggregate contest score used to order standings.
type StandingScore struct {
	Score                 int
	PenaltySeconds        int
	LastAcceptedElapsedMS *int64
}

// RecomputeScores rebuilds per-problem and standing results from terminal
// submissions ordered by contest sequence. Rejudging therefore replaces the
// prior contribution instead of incrementing it a second time.
func RecomputeScores(
	submissions []SubmissionScoreInput,
) (map[uuid.UUID]ProblemScore, StandingScore, error) {
	problems := make(map[uuid.UUID]ProblemScore)
	var previousSequence int64
	for _, submission := range submissions {
		if submission.ProblemID == uuid.Nil ||
			submission.ContestProblemID == uuid.Nil || submission.Points <= 0 ||
			submission.ElapsedMS < 0 || submission.Sequence < 1 ||
			submission.Sequence <= previousSequence ||
			!ValidContestVerdict(submission.Verdict) {
			return nil, StandingScore{}, ErrInvalidContestScore
		}
		previousSequence = submission.Sequence

		problem, exists := problems[submission.ProblemID]
		if !exists {
			problem = ProblemScore{
				ContestProblemID: submission.ContestProblemID,
				Points:           submission.Points,
			}
		} else if problem.ContestProblemID != submission.ContestProblemID ||
			problem.Points != submission.Points {
			return nil, StandingScore{}, ErrInvalidContestScore
		}
		if problem.AcceptedElapsedMS != nil {
			continue
		}

		switch submission.Verdict {
		case submissionentity.VerdictAccepted:
			elapsed := submission.ElapsedMS
			problem.Score = problem.Points
			problem.AcceptedElapsedMS = &elapsed
		case submissionentity.VerdictWrongAnswer,
			submissionentity.VerdictRuntimeError,
			submissionentity.VerdictTimeLimitExceeded,
			submissionentity.VerdictMemoryLimitExceeded,
			submissionentity.VerdictProcessLimitExceeded,
			submissionentity.VerdictOutputLimitExceeded:
			if problem.WrongAttempts == math.MaxInt {
				return nil, StandingScore{}, ErrInvalidContestScore
			}
			problem.WrongAttempts++
		}
		problems[submission.ProblemID] = problem
	}

	standing, err := aggregateScores(problems)
	if err != nil {
		return nil, StandingScore{}, err
	}
	return problems, standing, nil
}

func ValidContestVerdict(verdict submissionentity.Verdict) bool {
	switch verdict {
	case submissionentity.VerdictAccepted,
		submissionentity.VerdictWrongAnswer,
		submissionentity.VerdictCompileError,
		submissionentity.VerdictRuntimeError,
		submissionentity.VerdictTimeLimitExceeded,
		submissionentity.VerdictMemoryLimitExceeded,
		submissionentity.VerdictProcessLimitExceeded,
		submissionentity.VerdictOutputLimitExceeded:
		return true
	default:
		return false
	}
}

func aggregateScores(problems map[uuid.UUID]ProblemScore) (StandingScore, error) {
	var standing StandingScore
	for problemID, problem := range problems {
		if problemID == uuid.Nil || problem.ContestProblemID == uuid.Nil ||
			problem.Points <= 0 || problem.Score < 0 ||
			problem.Score > problem.Points || problem.WrongAttempts < 0 ||
			(problem.AcceptedElapsedMS != nil && *problem.AcceptedElapsedMS < 0) ||
			(problem.AcceptedElapsedMS == nil && problem.Score > 0) ||
			(problem.AcceptedElapsedMS != nil && problem.Score != problem.Points) {
			return StandingScore{}, ErrInvalidContestScore
		}
		if problem.Score > math.MaxInt-standing.Score {
			return StandingScore{}, ErrInvalidContestScore
		}
		standing.Score += problem.Score
		if problem.AcceptedElapsedMS == nil {
			continue
		}
		elapsedSeconds := *problem.AcceptedElapsedMS / 1_000
		if elapsedSeconds > int64(math.MaxInt) ||
			problem.WrongAttempts >
				(math.MaxInt-int(elapsedSeconds))/ICPCWrongAttemptPenaltySeconds {
			return StandingScore{}, ErrInvalidContestScore
		}
		penalty := int(elapsedSeconds) +
			problem.WrongAttempts*ICPCWrongAttemptPenaltySeconds
		if penalty > math.MaxInt-standing.PenaltySeconds {
			return StandingScore{}, ErrInvalidContestScore
		}
		standing.PenaltySeconds += penalty
		if standing.LastAcceptedElapsedMS == nil ||
			*problem.AcceptedElapsedMS > *standing.LastAcceptedElapsedMS {
			elapsed := *problem.AcceptedElapsedMS
			standing.LastAcceptedElapsedMS = &elapsed
		}
	}
	return standing, nil
}
