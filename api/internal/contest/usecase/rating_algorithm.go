package usecase

import (
	"errors"
	"sort"

	"github.com/google/uuid"
)

const (
	// InitialRating is the canonical virtual value for a user that has never
	// appeared in an applied rating run.
	InitialRating = 1200
	// RatingAlgorithmVersion pins the points-based contest result ordering.
	RatingAlgorithmVersion = "expected-score-v2"
)

var ErrInvalidRatingInput = errors.New("rating algorithm: invalid input")

// RatingInput is the immutable contest score used to derive actual rank.
type RatingInput struct {
	UserID                uuid.UUID
	Score                 int
	PenaltySeconds        int
	LastAcceptedElapsedMS *int64
	PreviousRating        int
	PreviousRatedContests int
}

// RatingDelta is the deterministic output persisted in an immutable run.
type RatingDelta struct {
	UserID                uuid.UUID
	Rank                  int
	ActualRank            float64
	ExpectedRank          float64
	PreviousRating        int
	PreviousRatedContests int
	Delta                 int
	NewRating             int
}

// CalculateRatingDeltas implements expected-score-v2. It owns sorting so a
// database planner or caller cannot influence pairwise arithmetic order.
func CalculateRatingDeltas(inputs []RatingInput) ([]RatingDelta, error) {
	participants := make([]ratingParticipant, len(inputs))
	seen := make(map[uuid.UUID]struct{}, len(inputs))
	for index, input := range inputs {
		if input.UserID == uuid.Nil || input.Score < 0 ||
			input.PenaltySeconds < 0 || input.PreviousRating < 0 ||
			input.PreviousRatedContests < 0 ||
			(input.LastAcceptedElapsedMS != nil && *input.LastAcceptedElapsedMS < 0) {
			return nil, ErrInvalidRatingInput
		}
		if _, duplicate := seen[input.UserID]; duplicate {
			return nil, ErrInvalidRatingInput
		}
		seen[input.UserID] = struct{}{}
		participants[index] = ratingParticipant{
			userID:                input.UserID,
			currentRating:         input.PreviousRating,
			score:                 input.Score,
			penalty:               input.PenaltySeconds,
			lastAcceptedElapsedMS: input.LastAcceptedElapsedMS,
			contestCount:          input.PreviousRatedContests,
		}
	}
	sort.Slice(participants, func(left, right int) bool {
		if participants[left].score != participants[right].score {
			return participants[left].score >
				participants[right].score
		}
		if participants[left].penalty != participants[right].penalty {
			return participants[left].penalty < participants[right].penalty
		}
		if acceptedTimeOrder := compareAcceptedElapsed(
			participants[left].lastAcceptedElapsedMS,
			participants[right].lastAcceptedElapsedMS,
		); acceptedTimeOrder != 0 {
			return acceptedTimeOrder < 0
		}
		return participants[left].userID.String() <
			participants[right].userID.String()
	})
	assignActualRanks(participants)
	expectedRanks := calculateExpectedRanks(participants)
	output := make([]RatingDelta, len(participants))
	for index, participant := range participants {
		k := kFactorEstablished
		if participant.contestCount < minContestsForK20 {
			k = kFactorNew
		}
		delta := ratingDelta(
			expectedRanks[index],
			participant.actualRank,
			k,
			len(participants),
		)
		next := participant.currentRating + delta
		if next < 0 {
			next = 0
		}
		output[index] = RatingDelta{
			UserID:                participant.userID,
			Rank:                  participant.rank,
			ActualRank:            participant.actualRank,
			ExpectedRank:          expectedRanks[index],
			PreviousRating:        participant.currentRating,
			PreviousRatedContests: participant.contestCount,
			Delta:                 delta,
			NewRating:             next,
		}
	}
	return output, nil
}

func compareAcceptedElapsed(left, right *int64) int {
	switch {
	case left == nil && right == nil:
		return 0
	case left == nil:
		return 1
	case right == nil:
		return -1
	case *left < *right:
		return -1
	case *left > *right:
		return 1
	default:
		return 0
	}
}
