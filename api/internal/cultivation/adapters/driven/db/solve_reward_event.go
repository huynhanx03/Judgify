package db

import (
	"context"
	stdsql "database/sql"

	"github.com/google/uuid"
	commonjson "github.com/huynhanx03/go-common/pkg/encoding/json"

	cultivationcontract "github.com/huynhanx03/judgify/internal/cultivation/contract"
	"github.com/huynhanx03/judgify/internal/submission/contract"
)

const sha256Size = 32

const canonicalSolveRewardEventSelect = `
	SELECT event.id, event.tenant_id, event.event_type, event.aggregate_type,
		event.aggregate_id, event.aggregate_version, event.payload
	FROM outbox_events AS event `

type solveRewardRowScanner interface {
	Scan(...any) error
}

func readCanonicalSolveRewardChange(
	ctx context.Context,
	tx *stdsql.Tx,
	eventID uuid.UUID,
) (cultivationcontract.SolveRewardChange, error) {
	event, err := scanCanonicalSolveRewardEvent(tx.QueryRowContext(
		ctx,
		canonicalSolveRewardEventSelect+" WHERE event.id = $1",
		eventID,
	))
	if err != nil {
		return cultivationcontract.SolveRewardChange{}, err
	}
	transition, err := cultivationcontract.DecodeSolveRewardChange(event)
	if err != nil {
		return cultivationcontract.SolveRewardChange{}, permanentSolveReward(err)
	}
	return transition, nil
}

func scanCanonicalSolveRewardEvent(
	scanner solveRewardRowScanner,
) (contract.ProblemSolveStatusChangedV1, error) {
	if scanner == nil {
		return contract.ProblemSolveStatusChangedV1{}, ErrInvalidSolveRewardProjector
	}
	var (
		eventID          uuid.UUID
		tenantID         uuid.NullUUID
		eventType        string
		aggregateType    string
		aggregateID      uuid.UUID
		aggregateVersion int64
		payload          []byte
	)
	if err := scanner.Scan(
		&eventID, &tenantID, &eventType, &aggregateType, &aggregateID, &aggregateVersion, &payload,
	); err != nil {
		return contract.ProblemSolveStatusChangedV1{}, err
	}
	if eventID == uuid.Nil || !tenantID.Valid || tenantID.UUID == uuid.Nil ||
		eventType != contract.EventProblemSolveStatusChangedV1 ||
		aggregateType != contract.AggregateUserProblemSolve ||
		aggregateID == uuid.Nil || aggregateVersion < 1 ||
		len(payload) == 0 || len(payload) > maximumSolveRewardOutboxPayloadBytes {
		return contract.ProblemSolveStatusChangedV1{}, permanentSolveReward(ErrSolveRewardConflict)
	}
	var event contract.ProblemSolveStatusChangedV1
	if err := commonjson.UnmarshalStrictLimit(payload, &event, maximumSolveRewardOutboxPayloadBytes); err != nil {
		return contract.ProblemSolveStatusChangedV1{}, permanentSolveReward(err)
	}
	if event.EventID != eventID || event.TenantID != tenantID.UUID || event.SolveID != aggregateID ||
		event.To.Version != aggregateVersion {
		return contract.ProblemSolveStatusChangedV1{}, permanentSolveReward(ErrSolveRewardConflict)
	}
	return event, nil
}
