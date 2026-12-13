package db

import (
	"bytes"
	"context"
	stdsql "database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	identityconstant "github.com/huynhanx03/judgify/internal/constant"
	internalent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/identity/attributevalue"
	identitycontract "github.com/huynhanx03/judgify/internal/identity/contract"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	"github.com/huynhanx03/judgify/internal/ports"
)

type PublicProfileRepository struct {
	client *internalent.EntClient
}

type publicProfileRawQuerier interface {
	QueryContext(context.Context, string, ...any) (*stdsql.Rows, error)
}

func NewPublicProfileRepository(
	client *internalent.EntClient,
) (*PublicProfileRepository, error) {
	if client == nil || client.Client() == nil {
		return nil, ports.ErrInvalidPublicProfile
	}
	return &PublicProfileRepository{client: client}, nil
}

var _ ports.PublicProfileRepository = (*PublicProfileRepository)(nil)

// GetPublicByUsername runs inside the caller's read snapshot. The account
// gate and current-definition value query remain separate so a profile with no
// public values is still a valid public profile instead of disappearing in an
// inner join.
func (repository *PublicProfileRepository) GetPublicByUsername(
	ctx context.Context,
	username string,
) (*entity.PublicProfile, error) {
	if repository == nil || repository.client == nil || ctx == nil ||
		ctx.Err() != nil || username == "" || strings.TrimSpace(username) != username {
		return nil, ports.ErrInvalidPublicProfile
	}

	profile := &entity.PublicProfile{Username: username}
	err := scanSinglePublicProfileRow(ctx, repository.client.DB(ctx).User, `
		SELECT id, username, created_at
		FROM users
		WHERE username = $1
		  AND status_id = $2
		  AND profile_public
		  AND deleted_at IS NULL`, []any{username, identityconstant.UserStatusActiveID},
		&profile.UserID,
		&profile.Username,
		&profile.JoinedAt,
	)
	if errors.Is(err, stdsql.ErrNoRows) {
		return nil, ports.ErrPublicProfileNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read public profile account: %w", err)
	}
	if profile.UserID == uuid.Nil || profile.Username != username ||
		profile.JoinedAt.IsZero() {
		return nil, ports.ErrInvalidPublicProfile
	}

	rows, err := repository.client.DB(ctx).UserAttributeValue.QueryContext(ctx, `
		SELECT definition.id, definition.data_type, definition.label,
		       COALESCE(definition.description, ''), definition.validation,
	       profile_value."value"
		FROM user_attribute_values AS profile_value
		JOIN attribute_definitions AS definition
		  ON definition.id = profile_value.attribute_id
		 AND definition.status_id = $2
		 AND definition.deleted_at IS NULL
		 AND definition.visibility = 'public'
		WHERE profile_value.user_id = $1
		  AND profile_value.deleted_at IS NULL
		ORDER BY definition.display_order, definition.id
		LIMIT $3`, profile.UserID, identityconstant.AttributeStatusActiveID, entity.MaximumPublicProfileAttributes+1)
	if err != nil {
		return nil, fmt.Errorf("read public profile attributes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	profile.Attributes = make([]entity.PublicProfileAttribute, 0)
	for rows.Next() {
		var attribute entity.PublicProfileAttribute
		var validation json.RawMessage
		if err := rows.Scan(
			&attribute.DefinitionID,
			&attribute.DataType,
			&attribute.Label,
			&attribute.Description,
			&validation,
			&attribute.Value,
		); err != nil {
			return nil, fmt.Errorf("scan public profile attribute: %w", err)
		}
		if len(profile.Attributes) == entity.MaximumPublicProfileAttributes ||
			!validPublicProfileAttribute(attribute, validation) {
			return nil, ports.ErrInvalidPublicProfile
		}
		canonical, err := attributevalue.Canonicalize(
			attribute.Value,
			entity.AttributeDefinition{
				DataType:    attribute.DataType,
				Label:       attribute.Label,
				Description: attribute.Description,
				Visibility:  entity.AttributeVisibilityPublic,
				Validation:  validation,
			},
		)
		if err != nil || !bytes.Equal(canonical, attribute.Value) {
			return nil, ports.ErrInvalidPublicProfile
		}
		attribute.Value = append(json.RawMessage(nil), canonical...)
		profile.Attributes = append(profile.Attributes, attribute)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate public profile attributes: %w", err)
	}
	return profile, nil
}

func (repository *PublicProfileRepository) GetPrivacy(
	ctx context.Context,
	userID uuid.UUID,
) (*entity.ProfilePrivacyState, error) {
	if repository == nil || repository.client == nil || ctx == nil ||
		ctx.Err() != nil || userID == uuid.Nil {
		return nil, ports.ErrInvalidProfilePrivacyCommand
	}
	state := &entity.ProfilePrivacyState{UserID: userID}
	err := scanSinglePublicProfileRow(ctx, repository.client.DB(ctx).User, `
		SELECT id, profile_public
		FROM users
		WHERE id = $1 AND status_id = $2 AND deleted_at IS NULL`,
		[]any{userID, identityconstant.UserStatusActiveID},
		&state.UserID,
		&state.Public,
	)
	if errors.Is(err, stdsql.ErrNoRows) {
		return nil, ports.ErrPublicProfileNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read profile privacy: %w", err)
	}
	if state.UserID != userID {
		return nil, ports.ErrInvalidProfilePrivacyCommand
	}
	return state, nil
}

func (repository *PublicProfileRepository) SetPrivacy(
	ctx context.Context,
	userID uuid.UUID,
	public bool,
) (*entity.ProfilePrivacyChange, error) {
	if repository == nil || repository.client == nil || ctx == nil ||
		ctx.Err() != nil || userID == uuid.Nil {
		return nil, ports.ErrInvalidProfilePrivacyCommand
	}
	change := &entity.ProfilePrivacyChange{}
	change.Before.UserID = userID
	err := scanSinglePublicProfileRow(ctx, repository.client.DB(ctx).User, `
		SELECT id, profile_public
		FROM users
		WHERE id = $1 AND status_id = $2 AND deleted_at IS NULL
		FOR UPDATE`, []any{userID, identityconstant.UserStatusActiveID},
		&change.Before.UserID,
		&change.Before.Public,
	)
	if errors.Is(err, stdsql.ErrNoRows) {
		return nil, ports.ErrPublicProfileNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock profile privacy: %w", err)
	}
	change.After.UserID = userID
	err = scanSinglePublicProfileRow(ctx, repository.client.DB(ctx).User, `
		UPDATE users SET profile_public = $2, updated_at = CURRENT_TIMESTAMP
		WHERE id = $1 AND status_id = $3 AND deleted_at IS NULL
		RETURNING id, profile_public`,
		[]any{userID, public, identityconstant.UserStatusActiveID},
		&change.After.UserID,
		&change.After.Public,
	)
	if errors.Is(err, stdsql.ErrNoRows) {
		return nil, ports.ErrPublicProfileNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("update profile privacy: %w", err)
	}
	if change.Before.UserID != userID || change.After.UserID != userID ||
		change.After.Public != public {
		return nil, ports.ErrInvalidProfilePrivacyCommand
	}
	return change, nil
}

func (repository *PublicProfileRepository) NextPrivacyVersion(
	ctx context.Context,
	userID uuid.UUID,
) (int64, error) {
	if repository == nil || repository.client == nil || ctx == nil ||
		ctx.Err() != nil || userID == uuid.Nil {
		return 0, ports.ErrInvalidProfilePrivacyCommand
	}
	var version int64
	err := scanSinglePublicProfileRow(ctx, repository.client.DB(ctx).OutboxEvent, `
		SELECT COALESCE(MAX(aggregate_version), 0) + 1
		FROM outbox_events
		WHERE aggregate_type = $1 AND aggregate_id = $2`,
		[]any{identitycontract.AggregateUserProfilePrivacy, userID}, &version)
	if err != nil {
		return 0, fmt.Errorf("read next profile privacy version: %w", err)
	}
	if version < 1 {
		return 0, ports.ErrInvalidProfilePrivacyCommand
	}
	return version, nil
}

func (repository *PublicProfileRepository) LoadPrivacyCommandReceipt(
	ctx context.Context,
	commandID uuid.UUID,
) (ports.ProfilePrivacyCommandReceipt, bool, error) {
	if repository == nil || repository.client == nil || ctx == nil ||
		ctx.Err() != nil || commandID == uuid.Nil {
		return ports.ProfilePrivacyCommandReceipt{}, false,
			ports.ErrInvalidProfilePrivacyCommand
	}
	record, err := repository.client.GetOutboxEvent(ctx, commandID)
	if generate.IsNotFound(err) {
		return ports.ProfilePrivacyCommandReceipt{}, false, nil
	}
	if err != nil {
		return ports.ProfilePrivacyCommandReceipt{}, false,
			fmt.Errorf("read profile privacy receipt: %w", err)
	}
	if record == nil {
		return ports.ProfilePrivacyCommandReceipt{}, false,
			ports.ErrInvalidProfilePrivacyCommand
	}
	return ports.ProfilePrivacyCommandReceipt{
		EventID:          record.ID,
		EventType:        record.EventType,
		AggregateType:    record.AggregateType,
		AggregateID:      record.AggregateID,
		AggregateVersion: record.AggregateVersion,
		Payload:          append(json.RawMessage(nil), record.Payload...),
		OccurredAt:       record.OccurredAt.UTC(),
	}, true, nil
}

func validPublicProfileAttribute(
	attribute entity.PublicProfileAttribute,
	validation json.RawMessage,
) bool {
	return attribute.DefinitionID != uuid.Nil &&
		attributevalue.ValidateDefinition(entity.AttributeDefinition{
			DataType: attribute.DataType, Visibility: entity.AttributeVisibilityPublic,
			Validation: validation,
		}) == nil && attribute.Label != "" &&
		strings.TrimSpace(attribute.Label) == attribute.Label &&
		len(attribute.Label) <= 128 && len(attribute.Description) <= 1_024 &&
		len(attribute.Value) > 0 &&
		len(attribute.Value) <= attributevalue.MaxCanonicalBytes &&
		json.Valid(attribute.Value) &&
		len(validation) > 0 && json.Valid(validation)
}

func scanSinglePublicProfileRow(
	ctx context.Context,
	querier publicProfileRawQuerier,
	statement string,
	arguments []any,
	destinations ...any,
) error {
	if ctx == nil || querier == nil || statement == "" || len(destinations) == 0 {
		return ports.ErrInvalidPublicProfile
	}
	rows, err := querier.QueryContext(ctx, statement, arguments...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return err
		}
		return stdsql.ErrNoRows
	}
	if err := rows.Scan(destinations...); err != nil {
		return err
	}
	if rows.Next() {
		return ports.ErrInvalidPublicProfile
	}
	return rows.Err()
}
