package usecase

import (
	"context"
	"errors"
	"sort"
	"strconv"

	"github.com/google/uuid"

	contract "github.com/huynhanx03/judgify/internal/contest/contract"
	entity "github.com/huynhanx03/judgify/internal/contest/domain"
	"github.com/huynhanx03/judgify/internal/ports"
)

const (
	maximumPublicStandings    = 500
	maximumSettlementStanding = 10000
)

var errInvalidStandingProjection = errors.New("contest standing: invalid projection")
var errPublicStandingAccessUnavailable = errors.New("contest standing: public access boundary is unavailable")

// limitedStandingRepository is intentionally optional while the repository
// contract is being used by jobs that need the complete final standings. The
// production repository implements it; test and alternate repositories retain
// their existing contract without opening an unbounded public endpoint.
type limitedStandingRepository interface {
	FindByContestIDWithLimit(ctx context.Context, contestID uuid.UUID, limit int) ([]*entity.ContestStanding, error)
}

type standingService struct {
	standingRepo ports.StandingRepository
	contestRepo  ports.ContestRepository
}

// NewStandingService creates a standings reader. Contest lookup is optional
// only for internal final-settlement callers; the application injects it for
// every public HTTP read.
func NewStandingService(
	standingRepo ports.StandingRepository,
	contestRepos ...ports.ContestRepository,
) ports.StandingService {
	service := &standingService{
		standingRepo: standingRepo,
	}
	if len(contestRepos) > 0 {
		service.contestRepo = contestRepos[0]
	}
	return service
}

// GetStandings returns the public, bounded live standings table.
func (s *standingService) GetStandings(ctx context.Context, contestID uuid.UUID) (*contract.StandingsResponse, error) {
	if s == nil || s.standingRepo == nil || contestID == uuid.Nil {
		return nil, errInvalidStandingProjection
	}

	if s.contestRepo == nil {
		return nil, errPublicStandingAccessUnavailable
	}
	contest, err := s.contestRepo.GetPublic(ctx, contestID)
	if err != nil {
		return nil, err
	}

	standings, err := s.findStandings(ctx, contestID, maximumSettlementStanding+1)
	if err != nil {
		return nil, err
	}
	if len(standings) > maximumSettlementStanding {
		return nil, errInvalidStandingProjection
	}

	responses, err := toRankedStandingResponses(standings)
	if err != nil {
		return nil, err
	}
	if len(responses) > maximumPublicStandings {
		responses = responses[:maximumPublicStandings]
	}
	version := contest.StandingsProjectionVersion
	if version < 1 {
		version = 1
	}
	return &contract.StandingsResponse{
		ContestID:         contestID,
		ProjectionVersion: version,
		LastCursor:        strconv.FormatInt(version, 10),
		Items:             responses,
	}, nil
}

// GetOfficialStandings is an operator-only projection exposed on the admin
// router. Authorization is enforced before this method and no public handler
// calls it.
func (s *standingService) GetOfficialStandings(
	ctx context.Context,
	contestID uuid.UUID,
) (*contract.StandingsResponse, error) {
	if s == nil || s.standingRepo == nil || s.contestRepo == nil ||
		contestID == uuid.Nil {
		return nil, errInvalidStandingProjection
	}
	contest, err := s.contestRepo.Get(ctx, contestID)
	if err != nil {
		return nil, err
	}
	items, err := s.GetFinalStandings(ctx, contestID)
	if err != nil {
		return nil, err
	}
	version := contest.StandingsProjectionVersion
	if version < 1 {
		version = 1
	}
	return &contract.StandingsResponse{
		ContestID:         contestID,
		ProjectionVersion: version,
		LastCursor:        strconv.FormatInt(version, 10),
		Items:             items,
	}, nil
}

// GetMyStanding returns one authenticated participant's standing. No other
// participant row crosses the boundary.
func (s *standingService) GetMyStanding(
	ctx context.Context,
	contestID uuid.UUID,
	userID uuid.UUID,
) (*contract.SelfStandingResponse, error) {
	if s == nil || s.standingRepo == nil || s.contestRepo == nil ||
		contestID == uuid.Nil || userID == uuid.Nil {
		return nil, errInvalidStandingProjection
	}
	contest, err := s.contestRepo.GetPublic(ctx, contestID)
	if err != nil {
		return nil, err
	}
	items, err := s.GetFinalStandings(ctx, contestID)
	if err != nil {
		return nil, err
	}
	var own *contract.StandingResponse
	for _, item := range items {
		if item != nil && item.UserID == userID {
			copy := *item
			own = &copy
			break
		}
	}
	version := contest.StandingsProjectionVersion
	if version < 1 {
		version = 1
	}
	return &contract.SelfStandingResponse{
		ContestID:         contestID,
		ProjectionVersion: version,
		LastCursor:        strconv.FormatInt(version, 10),
		Item:              own,
	}, nil
}

// GetFinalStandings is for internal settlement only. It deliberately bypasses
// public visibility and refuses oversized tables rather than calculating
// ratings from a partial result set.
func (s *standingService) GetFinalStandings(ctx context.Context, contestID uuid.UUID) ([]*contract.StandingResponse, error) {
	if s == nil || s.standingRepo == nil || contestID == uuid.Nil {
		return nil, errInvalidStandingProjection
	}
	standings, err := s.findStandings(ctx, contestID, maximumSettlementStanding+1)
	if err != nil {
		return nil, err
	}
	if len(standings) > maximumSettlementStanding {
		return nil, errInvalidStandingProjection
	}
	return toRankedStandingResponses(standings)
}

func (s *standingService) findStandings(
	ctx context.Context,
	contestID uuid.UUID,
	limit int,
) ([]*entity.ContestStanding, error) {
	if repository, ok := s.standingRepo.(limitedStandingRepository); ok {
		return repository.FindByContestIDWithLimit(ctx, contestID, limit)
	}
	standings, err := s.standingRepo.FindByContestID(ctx, contestID)
	if err != nil || limit <= 0 || len(standings) <= limit {
		return standings, err
	}
	return standings[:limit], nil
}

func toRankedStandingResponses(standings []*entity.ContestStanding) ([]*contract.StandingResponse, error) {
	for _, standing := range standings {
		if standing == nil || standing.UserID == uuid.Nil || standing.Score < 0 || standing.PenaltySeconds < 0 {
			return nil, errInvalidStandingProjection
		}
	}
	sort.Slice(standings, func(i, j int) bool {
		if standings[i].Score != standings[j].Score {
			return standings[i].Score > standings[j].Score
		}
		if standings[i].PenaltySeconds != standings[j].PenaltySeconds {
			return standings[i].PenaltySeconds < standings[j].PenaltySeconds
		}
		leftAccepted := standings[i].LastAcceptedElapsedMS
		rightAccepted := standings[j].LastAcceptedElapsedMS
		if leftAccepted != nil && rightAccepted != nil &&
			*leftAccepted != *rightAccepted {
			return *leftAccepted < *rightAccepted
		}
		if leftAccepted != nil && rightAccepted == nil {
			return true
		}
		if leftAccepted == nil && rightAccepted != nil {
			return false
		}
		return standings[i].UserID.String() < standings[j].UserID.String()
	})

	responses := make([]*contract.StandingResponse, len(standings))
	rank := 0
	for i, standing := range standings {
		if i == 0 || !sameStandingResult(standing, standings[i-1]) {
			rank = i + 1
		}
		responses[i] = ToStandingResponse(rank, standing, standing.Username)
	}
	return responses, nil
}

func sameStandingResult(left, right *entity.ContestStanding) bool {
	if left.Score != right.Score || left.PenaltySeconds != right.PenaltySeconds {
		return false
	}
	if left.LastAcceptedElapsedMS == nil || right.LastAcceptedElapsedMS == nil {
		return left.LastAcceptedElapsedMS == nil && right.LastAcceptedElapsedMS == nil
	}
	return *left.LastAcceptedElapsedMS == *right.LastAcceptedElapsedMS
}
