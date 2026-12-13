package eventdelivery

import (
	"context"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	commonoutbox "github.com/huynhanx03/go-common/pkg/mq/outbox"
	"github.com/huynhanx03/judgify/internal/platform/logging"

	contestcontract "github.com/huynhanx03/judgify/internal/contest/contract"
	contestentity "github.com/huynhanx03/judgify/internal/contest/domain"
	materialcontract "github.com/huynhanx03/judgify/internal/material/contract"
	contentcontract "github.com/huynhanx03/judgify/internal/platform/contentrender/contract"
	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
	submissioncontract "github.com/huynhanx03/judgify/internal/submission/contract"
)

const (
	submissionWorkObservationHandler        = "observation.submission-work-state"
	contestAdministrationObservationHandler = "observation.contest-administration"
	problemAuthoringObservationHandler      = "observation.problem-authoring"
	materialAuthoringObservationHandler     = "observation.material-authoring"
)

// These routes are intentional terminal sinks. Their mutations, audit records,
// and durable facts already commit atomically; no local projection remains to
// apply. Keeping them in the closed route catalog still gives malformed facts
// a permanent DLQ outcome and gives operators a CID-linked delivery trace.
func submissionWorkObservationRoutes() []commonoutbox.Route {
	return []commonoutbox.Route{
		strictJSONRoute(
			submissioncontract.EventSubmissionQueuedV1,
			submissionWorkObservationHandler,
			4<<10,
			validateSubmissionQueuedObservation,
			func(ctx context.Context, event submissioncontract.SubmissionQueuedV1) error {
				logger.FromContext(ctx).Debug(
					"submission work-state fact observed",
					zap.String("event_type", submissioncontract.EventSubmissionQueuedV1),
					zap.String("submission_id", event.SubmissionID.String()),
					zap.String("run_id", event.RunID.String()),
					zap.Int64("run_number", event.RunNumber),
				)
				return nil
			},
			nil,
		),
		strictJSONRoute(
			submissioncontract.EventSubmissionCancelledV1,
			submissionWorkObservationHandler,
			4<<10,
			validateSubmissionCancelledObservation,
			func(ctx context.Context, event submissioncontract.SubmissionCancelledV1) error {
				logger.FromContext(ctx).Debug(
					"submission work-state fact observed",
					zap.String("event_type", submissioncontract.EventSubmissionCancelledV1),
					zap.String("submission_id", event.SubmissionID.String()),
					zap.String("run_id", event.RunID.String()),
					zap.Int64("run_number", event.RunNumber),
				)
				return nil
			},
			nil,
		),
	}
}

func validateSubmissionQueuedObservation(
	message commonoutbox.Message,
	event submissioncontract.SubmissionQueuedV1,
) error {
	queuedAt, err := time.Parse(time.RFC3339Nano, event.QueuedAt)
	if err != nil || queuedAt.IsZero() ||
		event.SubmissionID == uuid.Nil || event.RunNumber < 1 ||
		event.RunID == uuid.Nil ||
		!validSubmissionLane(event.Lane) {
		return ErrInvalidEventDelivery
	}
	return validateObservedEnvelope(
		message,
		submissioncontract.EventSubmissionQueuedV1,
		submissioncontract.AggregateSubmission,
		event.SubmissionID,
		0,
		event.CID,
		queuedAt,
	)
}

func validateSubmissionCancelledObservation(
	message commonoutbox.Message,
	event submissioncontract.SubmissionCancelledV1,
) error {
	occurredAt, err := time.Parse(time.RFC3339Nano, event.OccurredAt)
	if err != nil || occurredAt.IsZero() ||
		event.SubmissionID == uuid.Nil || event.RunNumber < 1 ||
		event.RunID == uuid.Nil || event.Phase != "cancelled" {
		return ErrInvalidEventDelivery
	}
	return validateObservedEnvelope(
		message,
		submissioncontract.EventSubmissionCancelledV1,
		submissioncontract.AggregateSubmission,
		event.SubmissionID,
		0,
		event.CID,
		occurredAt,
	)
}

func validSubmissionLane(value string) bool {
	switch value {
	case "contest", "regular", "maintenance":
		return true
	default:
		return false
	}
}

func contestAdministrationObservationRoutes() []commonoutbox.Route {
	routes := make([]commonoutbox.Route, 0, 4)
	for _, eventType := range []string{
		contestcontract.EventDraftCreatedV1,
		contestcontract.EventDraftUpdatedV1,
		contestcontract.EventDraftDeletedV1,
	} {
		eventType := eventType
		routes = append(routes, strictJSONRoute(
			eventType,
			contestAdministrationObservationHandler,
			8<<10,
			func(message commonoutbox.Message, event contestcontract.DraftChangedV1) error {
				return validateContestDraftObservation(message, eventType, event)
			},
			func(ctx context.Context, event contestcontract.DraftChangedV1) error {
				logger.FromContext(ctx).Debug(
					"contest administration fact observed",
					zap.String("event_type", eventType),
					zap.String("contest_id", event.ID.String()),
					zap.String("state", event.State),
					zap.Int64("aggregate_version", event.Version),
				)
				return nil
			},
			nil,
		))
	}
	routes = append(routes, strictJSONRoute(
		contestcontract.EventRegistrationChangedV1,
		contestAdministrationObservationHandler,
		4<<10,
		validateContestRegistrationObservation,
		func(ctx context.Context, event contestcontract.RegistrationChangedV1) error {
			logger.FromContext(ctx).Debug(
				"contest registration fact observed",
				zap.String("contest_id", event.ContestID.String()),
				zap.String("registration_id", event.RegistrationID.String()),
				zap.String("user_id", event.UserID.String()),
				zap.String("status", event.Status),
				zap.Int64("aggregate_version", event.Version),
			)
			return nil
		},
		nil,
	))
	return routes
}

func validateContestDraftObservation(
	message commonoutbox.Message,
	eventType string,
	event contestcontract.DraftChangedV1,
) error {
	if event.ID == uuid.Nil || event.Version < 1 {
		return ErrInvalidEventDelivery
	}
	switch eventType {
	case contestcontract.EventDraftCreatedV1,
		contestcontract.EventDraftUpdatedV1:
		if event.State != string(contestentity.ContestDraft) ||
			event.AuthorID == uuid.Nil || event.StartTime.IsZero() ||
			event.EndTime.IsZero() || !event.EndTime.After(event.StartTime) ||
			!contestentity.RegistrationMode(event.RegistrationMode).Valid() ||
			event.ProblemCount == nil || *event.ProblemCount < 1 ||
			!contestentity.IsRatingAlgorithmVersion(event.RatingAlgorithmVersion) {
			return ErrInvalidEventDelivery
		}
	case contestcontract.EventDraftDeletedV1:
		if event.State != "deleted" || event.AuthorID != uuid.Nil ||
			!event.StartTime.IsZero() || !event.EndTime.IsZero() ||
			event.RegistrationMode != "" || event.ProblemCount != nil ||
			event.Rated || event.RatingAlgorithmVersion != "" {
			return ErrInvalidEventDelivery
		}
	default:
		return ErrInvalidEventDelivery
	}
	return validateObservedEnvelope(
		message,
		eventType,
		contestcontract.AggregateContest,
		event.ID,
		event.Version,
		"",
		time.Time{},
	)
}

func validateContestRegistrationObservation(
	message commonoutbox.Message,
	event contestcontract.RegistrationChangedV1,
) error {
	if event.ContestID == uuid.Nil || event.RegistrationID == uuid.Nil ||
		event.UserID == uuid.Nil || event.Version < 1 ||
		event.OccurredAt.IsZero() ||
		!contestentity.RegistrationStatus(event.Status).Valid() ||
		!contestentity.RegistrationSource(event.Source).Valid() {
		return ErrInvalidEventDelivery
	}
	return validateObservedEnvelope(
		message,
		contestcontract.EventRegistrationChangedV1,
		contestcontract.AggregateRegistration,
		event.RegistrationID,
		event.Version,
		"",
		event.OccurredAt,
	)
}

func problemAuthoringObservationRoutes() []commonoutbox.Route {
	return []commonoutbox.Route{
		strictJSONRoute(
			problemcontract.EventVersionSavedV1,
			problemAuthoringObservationHandler,
			8<<10,
			validateProblemVersionSavedObservation,
			func(ctx context.Context, event problemcontract.VersionSavedV1) error {
				logProblemObservation(ctx, problemcontract.EventVersionSavedV1, event.ProblemID, event.Version)
				return nil
			},
			nil,
		),
		strictJSONRoute(
			problemcontract.EventArchivedV1,
			problemAuthoringObservationHandler,
			4<<10,
			validateProblemArchivedObservation,
			func(ctx context.Context, event problemcontract.ArchivedV1) error {
				logProblemObservation(ctx, problemcontract.EventArchivedV1, event.ProblemID, event.Version)
				return nil
			},
			nil,
		),
		strictJSONRoute(
			problemcontract.EventRestoredV1,
			problemAuthoringObservationHandler,
			4<<10,
			validateProblemRestoredObservation,
			func(ctx context.Context, event problemcontract.RestoredV1) error {
				logProblemObservation(ctx, problemcontract.EventRestoredV1, event.ProblemID, event.Version)
				return nil
			},
			nil,
		),
	}
}

func validateProblemVersionSavedObservation(
	message commonoutbox.Message,
	event problemcontract.VersionSavedV1,
) error {
	if event.ProblemID == uuid.Nil || event.ProblemVersionID == uuid.Nil ||
		event.TestsetRevisionID == uuid.Nil || event.RenderSourceID == uuid.Nil ||
		event.RenderArtifactID == uuid.Nil || event.TestCount < 1 ||
		event.Status != problemcontract.StatusPublished || event.Version < 1 ||
		(event.ArtifactStatus != contentcontract.StatusReady &&
			event.ArtifactStatus != contentcontract.StatusRejected) ||
		!validSHA256Hex(event.ContentChecksum) ||
		!validSHA256Hex(event.TestsetChecksum) ||
		!validSHA256Hex(event.RewardSnapshotChecksum) {
		return ErrInvalidEventDelivery
	}
	return validateObservedEnvelope(
		message,
		problemcontract.EventVersionSavedV1,
		problemcontract.AggregateProblem,
		event.ProblemID,
		event.Version,
		"",
		time.Time{},
	)
}

func validateProblemArchivedObservation(
	message commonoutbox.Message,
	event problemcontract.ArchivedV1,
) error {
	if event.ProblemID == uuid.Nil || event.ProblemVersionID == uuid.Nil ||
		event.Status != problemcontract.StatusArchived || event.Version < 1 {
		return ErrInvalidEventDelivery
	}
	return validateObservedEnvelope(
		message,
		problemcontract.EventArchivedV1,
		problemcontract.AggregateProblem,
		event.ProblemID,
		event.Version,
		"",
		time.Time{},
	)
}

func validateProblemRestoredObservation(
	message commonoutbox.Message,
	event problemcontract.RestoredV1,
) error {
	if event.ProblemID == uuid.Nil || event.ProblemVersionID == uuid.Nil ||
		event.Status != problemcontract.StatusPublished || event.Version < 1 {
		return ErrInvalidEventDelivery
	}
	return validateObservedEnvelope(
		message,
		problemcontract.EventRestoredV1,
		problemcontract.AggregateProblem,
		event.ProblemID,
		event.Version,
		"",
		time.Time{},
	)
}

func logProblemObservation(
	ctx context.Context,
	eventType string,
	problemID uuid.UUID,
	version int64,
) {
	logger.FromContext(ctx).Debug(
		"problem authoring fact observed",
		zap.String("event_type", eventType),
		zap.String("problem_id", problemID.String()),
		zap.Int64("aggregate_version", version),
	)
}

func materialAuthoringObservationRoutes() []commonoutbox.Route {
	routes := make([]commonoutbox.Route, 0, 5)
	for _, eventType := range []string{
		materialcontract.EventCreatedV1,
		materialcontract.EventSavedV1,
		materialcontract.EventArchivedV1,
		materialcontract.EventRestoredV1,
		materialcontract.EventRolledBackV1,
	} {
		eventType := eventType
		routes = append(routes, strictJSONRoute(
			eventType,
			materialAuthoringObservationHandler,
			2<<10,
			func(message commonoutbox.Message, event materialcontract.ChangedV1) error {
				return validateMaterialAuthoringObservation(message, eventType, event)
			},
			func(ctx context.Context, event materialcontract.ChangedV1) error {
				logger.FromContext(ctx).Debug(
					"material change observed",
					zap.String("event_type", eventType),
					zap.String("material_id", event.MaterialID.String()),
					zap.Int64("aggregate_version", event.Version),
					zap.Int("status", int(event.Status)),
				)
				return nil
			},
			nil,
		))
	}
	return routes
}

func validateMaterialAuthoringObservation(
	message commonoutbox.Message,
	eventType string,
	event materialcontract.ChangedV1,
) error {
	if event.MaterialID == uuid.Nil || event.Version < 1 ||
		(event.Status != materialcontract.StatusPublished && event.Status != materialcontract.StatusArchived) {
		return ErrInvalidEventDelivery
	}
	switch eventType {
	case materialcontract.EventCreatedV1, materialcontract.EventSavedV1, materialcontract.EventRestoredV1:
		if event.Status != materialcontract.StatusPublished {
			return ErrInvalidEventDelivery
		}
	case materialcontract.EventArchivedV1:
		if event.Status != materialcontract.StatusArchived {
			return ErrInvalidEventDelivery
		}
	case materialcontract.EventRolledBackV1:
	default:
		return ErrInvalidEventDelivery
	}
	return validateObservedEnvelope(message, eventType, materialcontract.AggregateMaterial, event.MaterialID, event.Version, "", time.Time{})
}

func validateObservedEnvelope(
	message commonoutbox.Message,
	destination string,
	aggregateType string,
	aggregateID uuid.UUID,
	aggregateVersion int64,
	correlationID string,
	occurredAt time.Time,
) error {
	messageID, err := canonicalMessageUUID(message.ID)
	if err != nil {
		return ErrInvalidEventDelivery
	}
	versionText, err := uniqueMessageAttribute(message, "aggregate_version")
	if err != nil {
		return ErrInvalidEventDelivery
	}
	envelopeVersion, err := strconv.ParseInt(versionText, 10, 64)
	if err != nil || envelopeVersion < 1 ||
		aggregateVersion > 0 && envelopeVersion != aggregateVersion {
		return ErrInvalidEventDelivery
	}
	return validateEventEnvelope(message, eventEnvelopeExpectation{
		EventID:          messageID,
		Destination:      destination,
		AggregateType:    aggregateType,
		AggregateID:      aggregateID,
		AggregateVersion: envelopeVersion,
		CorrelationID:    correlationID,
		OccurredAt:       occurredAt,
	})
}

func validSHA256Hex(value string) bool {
	if len(value) != 64 || value != strings.ToLower(value) {
		return false
	}
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == 32 &&
		hex.EncodeToString(decoded) == value
}
