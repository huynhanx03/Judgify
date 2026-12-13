package eventdelivery

import (
	"context"
	"encoding/hex"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	commonoutbox "github.com/huynhanx03/go-common/pkg/mq/outbox"
	"github.com/huynhanx03/judgify/internal/platform/logging"

	identitycontract "github.com/huynhanx03/judgify/internal/identity/contract"
)

const identityAdministrationObservationHandler = "observation.identity-administration"

const identityProfilePrivacyObservationHandler = "observation.identity-profile-privacy"

type identityRoleMetadataObservation struct {
	Action      string                        `json:"action"`
	CommandID   string                        `json:"command_id"`
	RequestHash string                        `json:"request_hash"`
	AuditID     string                        `json:"audit_id"`
	Role        identitycontract.RoleResponse `json:"role"`
}

func identityObservationRoutes() []commonoutbox.Route {
	routes := make([]commonoutbox.Route, 0, 10)
	for _, definition := range []struct {
		eventType string
		action    string
	}{
		{eventType: "identity.role.metadata.created.v1", action: "create"},
		{eventType: "identity.role.metadata.updated.v1", action: "update"},
		{eventType: "identity.role.metadata.archived.v1", action: "archive"},
	} {
		definition := definition
		routes = append(routes, strictJSONRoute(
			definition.eventType,
			identityAdministrationObservationHandler,
			8<<10,
			func(message commonoutbox.Message, event identityRoleMetadataObservation) error {
				return validateRoleMetadataObservation(
					message,
					definition.eventType,
					definition.action,
					event,
				)
			},
			func(ctx context.Context, event identityRoleMetadataObservation) error {
				logger.FromContext(ctx).Debug(
					"identity role metadata fact observed",
					zap.String("event_type", definition.eventType),
					zap.String("action", event.Action),
					zap.Int64("role_version", event.Role.Version),
				)
				return nil
			},
			nil,
		))
	}
	for _, definition := range []struct {
		eventType string
		action    string
	}{
		{eventType: identitycontract.EventUserSuspendedV1, action: "suspend"},
		{eventType: identitycontract.EventUserReactivatedV1, action: "reactivate"},
		{eventType: identitycontract.EventUserDeletedV1, action: "delete"},
	} {
		definition := definition
		routes = append(routes, strictJSONRoute(
			definition.eventType,
			identityAdministrationObservationHandler,
			16<<10,
			func(
				message commonoutbox.Message,
				event identitycontract.UserLifecycleChangedV1,
			) error {
				return validateUserLifecycleObservation(
					message,
					definition.eventType,
					definition.action,
					event,
				)
			},
			func(
				ctx context.Context,
				event identitycontract.UserLifecycleChangedV1,
			) error {
				logger.FromContext(ctx).Debug(
					"identity user lifecycle fact observed",
					zap.String("action", event.Action),
					zap.String("user_id", event.After.UserID),
					zap.Int64("version", event.ResultingVersion),
				)
				return nil
			},
			nil,
		))
	}
	routes = append(routes, strictJSONRoute(
		identitycontract.EventProfilePublicChangedV1,
		identityProfilePrivacyObservationHandler,
		8<<10,
		validateProfilePublicObservation,
		func(ctx context.Context, event identitycontract.ProfilePublicChangedV1) error {
			logger.FromContext(ctx).Debug(
				"identity profile privacy fact observed",
				zap.String("user_id", event.ActorID),
				zap.Bool("public", event.State.Public),
			)
			return nil
		},
		nil,
	))
	return routes
}

func validateProfilePublicObservation(
	message commonoutbox.Message,
	event identitycontract.ProfilePublicChangedV1,
) error {
	actorID, actorErr := canonicalMessageUUID(event.ActorID)
	actorSessionID, sessionErr := canonicalMessageUUID(event.ActorSessionID)
	commandID, commandErr := canonicalMessageUUID(event.CommandID)
	auditID, auditErr := canonicalMessageUUID(event.AuditID)
	updatedAt, updatedErr := time.Parse(time.RFC3339Nano, event.State.UpdatedAt)
	if actorErr != nil || sessionErr != nil || commandErr != nil || auditErr != nil ||
		updatedErr != nil || actorID == uuid.Nil || actorSessionID == uuid.Nil ||
		commandID == uuid.Nil || auditID == uuid.Nil || commandID != canonicalUUID(message.ID) ||
		event.Version != identitycontract.ProfilePublicPayloadVersionV1 ||
		!validObservationHash(event.RequestHash) || updatedAt.IsZero() ||
		updatedAt.UTC().Format(time.RFC3339Nano) != event.State.UpdatedAt {
		return ErrInvalidEventDelivery
	}
	return validateObservedEnvelope(
		message,
		identitycontract.EventProfilePublicChangedV1,
		identitycontract.AggregateUserProfilePrivacy,
		actorID,
		0,
		"",
		time.Time{},
	)
}

func validateUserLifecycleObservation(
	message commonoutbox.Message,
	eventType string,
	action string,
	event identitycontract.UserLifecycleChangedV1,
) error {
	commandID, commandErr := canonicalMessageUUID(event.CommandID)
	auditID, auditErr := canonicalMessageUUID(event.AuditID)
	actorID, actorErr := canonicalMessageUUID(event.ActorID)
	sessionID, sessionErr := canonicalMessageUUID(event.ActorSessionID)
	beforeID, beforeErr := canonicalMessageUUID(event.Before.UserID)
	afterID, afterErr := canonicalMessageUUID(event.After.UserID)
	if commandErr != nil || auditErr != nil || actorErr != nil ||
		sessionErr != nil || beforeErr != nil || afterErr != nil ||
		commandID == uuid.Nil || auditID == uuid.Nil || actorID == uuid.Nil ||
		sessionID == uuid.Nil || beforeID == uuid.Nil || afterID != beforeID ||
		actorID == beforeID || commandID != canonicalUUID(message.ID) ||
		event.Version != identitycontract.UserLifecyclePayloadVersionV1 ||
		event.Action != action || !validObservationHash(event.RequestHash) ||
		event.ExpectedVersion < 1 ||
		event.ResultingVersion != event.ExpectedVersion+1 ||
		event.Before.Version != event.ExpectedVersion ||
		event.After.Version != event.ResultingVersion ||
		strings.TrimSpace(event.Before.Username) != event.Before.Username ||
		event.Before.Username == "" ||
		event.After.Username != event.Before.Username ||
		!validObservedUserLifecycleTransition(action, event.Before, event.After) {
		return ErrInvalidEventDelivery
	}
	return validateObservedEnvelope(
		message,
		eventType,
		identitycontract.AggregateUser,
		beforeID,
		event.ResultingVersion,
		"",
		time.Time{},
	)
}

func validObservedUserLifecycleTransition(
	action string,
	before identitycontract.UserLifecycleStateV1,
	after identitycontract.UserLifecycleStateV1,
) bool {
	switch action {
	case "suspend":
		return before.Status == "active" && after.Status == "suspended"
	case "reactivate":
		return before.Status == "suspended" && after.Status == "active"
	case "delete":
		return (before.Status == "active" ||
			before.Status == "suspended") &&
			after.Status == "deleted"
	default:
		return false
	}
}

func validateRoleMetadataObservation(
	message commonoutbox.Message,
	eventType string,
	action string,
	event identityRoleMetadataObservation,
) error {
	commandID, err := canonicalMessageUUID(event.CommandID)
	if err != nil || commandID != canonicalUUID(message.ID) ||
		event.Action != action || !validObservationHash(event.RequestHash) ||
		event.Role.ID == uuid.Nil || event.Role.Version < 1 {
		return ErrInvalidEventDelivery
	}
	if _, err := canonicalMessageUUID(event.AuditID); err != nil {
		return ErrInvalidEventDelivery
	}
	return validateObservedEnvelope(
		message,
		eventType,
		"role",
		event.Role.ID,
		event.Role.Version,
		"",
		time.Time{},
	)
}

func validObservationHash(value string) bool {
	decoded, err := hex.DecodeString(value)
	return len(value) == 64 && err == nil && len(decoded) == 32
}

func canonicalUUID(value string) uuid.UUID {
	id, _ := uuid.Parse(value)
	return id
}
