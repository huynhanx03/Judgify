package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	internalent "github.com/huynhanx03/judgify/internal/ent"
	contract "github.com/huynhanx03/judgify/internal/notification/contract"
	entity "github.com/huynhanx03/judgify/internal/notification/domain"
	"github.com/huynhanx03/judgify/internal/ports"
)

const (
	notificationColumns = `id, user_id, 0::smallint AS kind, type, category,
		title_key, body_key, params, NULL::text AS title, NULL::text AS sanitized_html,
		action_path, source_event_id, version, created_at, read_at`

	campaignAudiencePredicate = `(
		v.audience_kind = $4 OR (
			v.audience_kind = $5 AND
			CASE WHEN (('x' || substr(md5(v.experiment_id::text || $1::text), 1, 8))::bit(32)::bigint % 100) < v.cohort_percent
				THEN $6 ELSE $7 END = v.cohort
		)
	)`

	campaignMembershipPredicate = `EXISTS (
		SELECT 1
		FROM organization_memberships membership
		JOIN organizations organization ON organization.id = membership.organization_id
		WHERE membership.organization_id = campaign.tenant_id
			AND membership.user_id = $1
			AND membership.status = 'active'
			AND membership.joined_at <= campaign.published_at
			AND organization.status = 'active'
	)`
)

type Repository struct {
	client *internalent.EntClient
	newID  func() (uuid.UUID, error)
}

func NewRepository(client *internalent.EntClient) (*Repository, error) {
	if client == nil || client.Client() == nil {
		return nil, ports.ErrInvalidRequest
	}
	return &Repository{client: client, newID: uuid.NewV7}, nil
}

var _ ports.Repository = (*Repository)(nil)

// Create serializes all inbox writes by locking the account row before checking
// idempotency. A replay can therefore never increment the persisted badge.
func (repository *Repository) Create(
	ctx context.Context,
	command ports.CreateCommand,
) (*entity.Notification, entity.InboxState, bool, error) {
	if ctx == nil || command.UserID == uuid.Nil || command.SourceEventID == uuid.Nil ||
		command.OccurredAt.IsZero() {
		return nil, entity.InboxState{}, false, ports.ErrInvalidRequest
	}
	value := entity.Notification{
		ID:     uuid.MustParse("00000000-0000-7000-8000-000000000001"),
		UserID: command.UserID, Kind: contract.InboxItemNotification,
		Type: command.Type, Category: command.Category,
		TitleKey: cloneString(command.TitleKey), BodyKey: cloneString(command.BodyKey),
		Params: append([]byte(nil), command.Params...), ActionPath: cloneString(command.ActionPath),
		SourceEventID: command.SourceEventID, Version: 1, CreatedAt: command.OccurredAt.UTC(),
	}
	if value.Validate() != nil {
		return nil, entity.InboxState{}, false, ports.ErrInvalidRequest
	}
	inbox, err := repository.lockInbox(ctx, command.UserID, command.OccurredAt)
	if err != nil {
		return nil, entity.InboxState{}, false, err
	}
	if existing, found, err := repository.findBySource(ctx, command.UserID, command.SourceEventID, command.Type); err != nil {
		return nil, entity.InboxState{}, false, err
	} else if found {
		inbox, err = repository.addCampaignUnread(ctx, inbox, command.OccurredAt)
		return &existing, inbox, false, err
	}
	deliver, err := repository.inAppEnabled(ctx, command.UserID, command.Category)
	if err != nil {
		return nil, entity.InboxState{}, false, err
	}
	if !deliver {
		inbox, err = repository.addCampaignUnread(ctx, inbox, command.OccurredAt)
		return nil, inbox, false, err
	}
	id, err := repository.newID()
	if err != nil || id == uuid.Nil {
		return nil, entity.InboxState{}, false, fmt.Errorf("create notification identity: %w", err)
	}
	value.ID = id
	rows, err := repository.client.DB(ctx).Notification.QueryContext(ctx, `
		INSERT INTO notifications (
			id, user_id, type, category, title_key, body_key, params, action_path,
			source_event_id, version, created_at, read_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,1,$10,NULL)
		ON CONFLICT (user_id, source_event_id, type) DO NOTHING
		RETURNING `+notificationColumns,
		value.ID, value.UserID, value.Type, value.Category,
		value.TitleKey, value.BodyKey, nullableJSON(value.Params), value.ActionPath,
		value.SourceEventID, value.CreatedAt,
	)
	if err != nil {
		return nil, entity.InboxState{}, false, fmt.Errorf("insert notification: %w", err)
	}
	created, err := oneNotification(rows, "insert notification")
	if errors.Is(err, sql.ErrNoRows) {
		duplicate, found, findErr := repository.findBySource(ctx, command.UserID, command.SourceEventID, command.Type)
		if findErr != nil {
			return nil, entity.InboxState{}, false, findErr
		}
		if !found {
			return nil, entity.InboxState{}, false, errors.New("notification idempotency row is missing")
		}
		inbox, findErr = repository.addCampaignUnread(ctx, inbox, command.OccurredAt)
		return &duplicate, inbox, false, findErr
	}
	if err != nil {
		return nil, entity.InboxState{}, false, err
	}
	inbox.Version++
	inbox.UnreadCount++
	inbox.UpdatedAt = command.OccurredAt.UTC()
	if err := repository.saveInbox(ctx, inbox); err != nil {
		return nil, entity.InboxState{}, false, err
	}
	inbox, err = repository.addCampaignUnread(ctx, inbox, command.OccurredAt)
	return &created, inbox, true, err
}

func (repository *Repository) Find(
	ctx context.Context,
	query ports.ListQuery,
) ([]entity.Notification, *string, entity.InboxState, error) {
	if ctx == nil || query.UserID == uuid.Nil || query.Limit < 1 ||
		query.Limit > contract.MaximumPageSize || query.Now.IsZero() {
		return nil, nil, entity.InboxState{}, ports.ErrInvalidRequest
	}
	var cursor *notificationCursor
	if query.Cursor != "" {
		decoded, err := decodeNotificationCursor(query.Cursor)
		if err != nil {
			return nil, nil, entity.InboxState{}, err
		}
		cursor = &decoded
	}
	inbox, err := repository.Unread(ctx, query.UserID, query.Now)
	if err != nil {
		return nil, nil, entity.InboxState{}, err
	}
	arguments := campaignInboxArguments(query.UserID, query.Now, inbox.CampaignReadThroughAt)
	statement := `SELECT * FROM (
		SELECT ` + notificationColumns + `
		FROM notifications WHERE user_id = $1
		UNION ALL
		SELECT
			campaign.id, $1::uuid AS user_id, $10::smallint AS kind,
			$9::text AS type, version.category, NULL::varchar AS title_key,
			NULL::varchar AS body_key, NULL::jsonb AS params, version.title,
			artifact.sanitized_html, version.action_path, NULL::uuid AS source_event_id,
			campaign.version, campaign.published_at AS created_at,
			COALESCE(interaction.occurred_at, CASE
				WHEN $11::timestamptz IS NOT NULL AND campaign.published_at <= $11
				THEN $11::timestamptz ELSE NULL END) AS read_at
		FROM notification_campaigns campaign
		JOIN notification_campaign_versions version
			ON version.id = campaign.current_version_id AND version.campaign_id = campaign.id
		JOIN content_render_artifacts artifact
			ON artifact.id = version.render_artifact_id
			AND artifact.render_source_id = version.render_source_id
			AND artifact.render_source_kind = version.render_source_kind
			AND artifact.source_checksum = version.normalized_source_checksum
			AND artifact.status = 'ready'
		LEFT JOIN notification_campaign_interactions interaction
			ON interaction.campaign_id = campaign.id AND interaction.user_id = $1
			AND interaction.type = $8
		WHERE campaign.status = $3 AND campaign.published_at IS NOT NULL
			AND campaign.published_at <= $2
			AND ` + campaignMembershipPredicate + `
			AND ` + campaignAudiencePredicate + `
	) inbox`
	if cursor != nil {
		statement += ` WHERE created_at < $12 OR (created_at = $12 AND (
			kind > $13 OR (kind = $13 AND id < $14)))`
		arguments = append(arguments, cursor.createdAt, cursor.kind, cursor.id)
	}
	statement += fmt.Sprintf(` ORDER BY created_at DESC, kind ASC, id DESC LIMIT $%d`, len(arguments)+1)
	arguments = append(arguments, query.Limit+1)
	rows, err := repository.client.DB(ctx).Notification.QueryContext(ctx, statement, arguments...)
	if err != nil {
		return nil, nil, entity.InboxState{}, fmt.Errorf("list notification inbox: %w", err)
	}
	items := make([]entity.Notification, 0, query.Limit+1)
	for rows.Next() {
		value, scanErr := scanNotification(rows)
		if scanErr != nil {
			_ = rows.Close()
			return nil, nil, entity.InboxState{}, fmt.Errorf("scan notification inbox: %w", scanErr)
		}
		items = append(items, value)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, nil, entity.InboxState{}, fmt.Errorf("read notification inbox: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, nil, entity.InboxState{}, fmt.Errorf("close notification inbox result: %w", err)
	}
	var next *string
	if len(items) > query.Limit {
		items = items[:query.Limit]
		last := items[len(items)-1]
		encoded, err := encodeNotificationCursor(last.CreatedAt, last.Kind, last.ID)
		if err != nil {
			return nil, nil, entity.InboxState{}, err
		}
		next = &encoded
	}
	return items, next, inbox, nil
}

func (repository *Repository) Unread(
	ctx context.Context,
	userID uuid.UUID,
	now time.Time,
) (entity.InboxState, error) {
	if ctx == nil || userID == uuid.Nil || now.IsZero() {
		return entity.InboxState{}, ports.ErrInvalidRequest
	}
	state := entity.InboxState{UserID: userID, UpdatedAt: now.UTC()}
	rows, err := repository.client.DB(ctx).NotificationInboxState.QueryContext(ctx, `
		SELECT version, unread_count, campaign_read_through_at, updated_at
		FROM notification_inbox_states WHERE user_id = $1`, userID)
	if err != nil {
		return entity.InboxState{}, fmt.Errorf("read notification inbox state: %w", err)
	}
	if rows.Next() {
		state, err = scanInboxState(rows, userID)
		if err != nil {
			_ = rows.Close()
			return entity.InboxState{}, fmt.Errorf("scan notification inbox state: %w", err)
		}
		if rows.Next() {
			_ = rows.Close()
			return entity.InboxState{}, errors.New("notification inbox state returned multiple rows")
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return entity.InboxState{}, fmt.Errorf("read notification inbox state: %w", err)
	}
	if err := rows.Close(); err != nil {
		return entity.InboxState{}, fmt.Errorf("close notification inbox state: %w", err)
	}
	return repository.addCampaignUnread(ctx, state, now)
}

func (repository *Repository) MarkRead(
	ctx context.Context,
	userID uuid.UUID,
	notificationID uuid.UUID,
	now time.Time,
) (ports.MutationResult, error) {
	if ctx == nil || userID == uuid.Nil || notificationID == uuid.Nil || now.IsZero() {
		return ports.MutationResult{}, ports.ErrInvalidRequest
	}
	inbox, err := repository.lockInbox(ctx, userID, now)
	if err != nil {
		return ports.MutationResult{}, err
	}
	value, err := repository.lockOwned(ctx, userID, notificationID)
	if errors.Is(err, sql.ErrNoRows) {
		return ports.MutationResult{}, ports.ErrNotFound
	}
	if err != nil {
		return ports.MutationResult{}, err
	}
	if value.ReadAt != nil {
		inbox, err = repository.addCampaignUnread(ctx, inbox, now)
		return ports.MutationResult{Notification: &value, Inbox: inbox}, err
	}
	rows, err := repository.client.DB(ctx).Notification.QueryContext(ctx, `
		UPDATE notifications SET read_at = $3, version = version + 1
		WHERE id = $1 AND user_id = $2 AND read_at IS NULL
		RETURNING `+notificationColumns, notificationID, userID, now.UTC())
	if err != nil {
		return ports.MutationResult{}, fmt.Errorf("mark notification read: %w", err)
	}
	updated, err := oneNotification(rows, "mark notification read")
	if err != nil {
		return ports.MutationResult{}, err
	}
	if inbox.UnreadCount == 0 {
		return ports.MutationResult{}, errors.New("notification inbox unread count is inconsistent")
	}
	inbox.UnreadCount--
	inbox.Version++
	inbox.UpdatedAt = now.UTC()
	if err := repository.saveInbox(ctx, inbox); err != nil {
		return ports.MutationResult{}, err
	}
	inbox, err = repository.addCampaignUnread(ctx, inbox, now)
	return ports.MutationResult{Notification: &updated, Inbox: inbox, Changed: true}, err
}

func (repository *Repository) MarkAllRead(
	ctx context.Context,
	userID uuid.UUID,
	now time.Time,
) (ports.MutationResult, error) {
	if ctx == nil || userID == uuid.Nil || now.IsZero() {
		return ports.MutationResult{}, ports.ErrInvalidRequest
	}
	inbox, err := repository.lockInbox(ctx, userID, now)
	if err != nil {
		return ports.MutationResult{}, err
	}
	result, err := repository.client.DB(ctx).Notification.ExecContext(ctx, `
		UPDATE notifications SET read_at = $2, version = version + 1
		WHERE user_id = $1 AND read_at IS NULL`, userID, now.UTC())
	if err != nil {
		return ports.MutationResult{}, fmt.Errorf("mark personal notifications read: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return ports.MutationResult{}, fmt.Errorf("count notifications marked read: %w", err)
	}
	watermarkChanged := inbox.CampaignReadThroughAt == nil || inbox.CampaignReadThroughAt.Before(now)
	if changed != 0 || watermarkChanged {
		inbox.Version++
		inbox.UnreadCount = 0
		inbox.CampaignReadThroughAt = cloneTime(&now)
		inbox.UpdatedAt = now.UTC()
		if err := repository.saveInbox(ctx, inbox); err != nil {
			return ports.MutationResult{}, err
		}
	}
	inbox, err = repository.addCampaignUnread(ctx, inbox, now)
	return ports.MutationResult{Inbox: inbox, Changed: changed != 0 || watermarkChanged}, err
}

func (repository *Repository) Preferences(ctx context.Context, userID uuid.UUID) ([]entity.Preference, error) {
	if ctx == nil || userID == uuid.Nil {
		return nil, ports.ErrInvalidRequest
	}
	rows, err := repository.client.DB(ctx).NotificationPreference.QueryContext(ctx, `
		SELECT category, in_app, version, updated_at
		FROM notification_preferences WHERE user_id = $1`, userID)
	if err != nil {
		return nil, fmt.Errorf("list notification preferences: %w", err)
	}
	defer func() { _ = rows.Close() }()
	stored := make(map[string]entity.Preference, len(contract.Categories()))
	for rows.Next() {
		value := entity.Preference{UserID: userID}
		if err := rows.Scan(&value.Category, &value.InApp, &value.Version, &value.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan notification preference: %w", err)
		}
		stored[value.Category] = value
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list notification preferences: %w", err)
	}
	result := make([]entity.Preference, 0, len(contract.Categories()))
	for _, category := range contract.Categories() {
		value, exists := stored[category]
		if !exists {
			value = entity.Preference{UserID: userID, Category: category, InApp: true, UpdatedAt: time.Unix(0, 0).UTC()}
		}
		result = append(result, value)
	}
	return result, nil
}

func (repository *Repository) UpdatePreference(
	ctx context.Context,
	userID uuid.UUID,
	category string,
	inApp bool,
	expectedVersion int64,
	now time.Time,
) (entity.Preference, error) {
	if ctx == nil || userID == uuid.Nil || !contract.ValidCategory(category) ||
		expectedVersion < 0 || now.IsZero() || (contract.RequiredCategory(category) && !inApp) {
		return entity.Preference{}, ports.ErrInvalidRequest
	}
	rows, err := repository.client.DB(ctx).NotificationPreference.QueryContext(ctx, `
		SELECT category, in_app, version, updated_at FROM notification_preferences
		WHERE user_id = $1 AND category = $2 FOR UPDATE`, userID, category)
	if err != nil {
		return entity.Preference{}, fmt.Errorf("lock notification preference: %w", err)
	}
	var existing entity.Preference
	existing.UserID = userID
	found := rows.Next()
	if found {
		err = rows.Scan(&existing.Category, &existing.InApp, &existing.Version, &existing.UpdatedAt)
	}
	closeErr := rows.Close()
	if err != nil {
		return entity.Preference{}, fmt.Errorf("scan notification preference: %w", err)
	}
	if closeErr != nil {
		return entity.Preference{}, fmt.Errorf("close notification preference result: %w", closeErr)
	}
	if found {
		if existing.Version != expectedVersion {
			return entity.Preference{}, ports.ErrPreferenceVersionConflict
		}
		if existing.InApp == inApp {
			return existing, nil
		}
		updated, err := repository.client.DB(ctx).NotificationPreference.QueryContext(ctx, `
			UPDATE notification_preferences SET in_app = $3, version = version + 1, updated_at = $4
			WHERE user_id = $1 AND category = $2 AND version = $5
			RETURNING category, in_app, version, updated_at`, userID, category, inApp, now.UTC(), expectedVersion)
		if err != nil {
			return entity.Preference{}, fmt.Errorf("update notification preference: %w", err)
		}
		return scanOnePreference(updated, userID)
	}
	if expectedVersion != 0 {
		return entity.Preference{}, ports.ErrPreferenceVersionConflict
	}
	id, err := repository.newID()
	if err != nil || id == uuid.Nil {
		return entity.Preference{}, fmt.Errorf("create notification preference identity: %w", err)
	}
	created, err := repository.client.DB(ctx).NotificationPreference.QueryContext(ctx, `
		INSERT INTO notification_preferences (id, user_id, category, in_app, version, updated_at)
		VALUES ($1,$2,$3,$4,1,$5) ON CONFLICT (user_id, category) DO NOTHING
		RETURNING category, in_app, version, updated_at`, id, userID, category, inApp, now.UTC())
	if err != nil {
		return entity.Preference{}, fmt.Errorf("create notification preference: %w", err)
	}
	value, err := scanOnePreference(created, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return entity.Preference{}, ports.ErrPreferenceVersionConflict
	}
	return value, err
}

func (repository *Repository) lockInbox(ctx context.Context, userID uuid.UUID, now time.Time) (entity.InboxState, error) {
	client := repository.client.DB(ctx)
	if _, err := client.NotificationInboxState.ExecContext(ctx, `
		INSERT INTO notification_inbox_states (user_id, version, unread_count, campaign_read_through_at, updated_at)
		VALUES ($1,0,0,NULL,$2) ON CONFLICT (user_id) DO NOTHING`, userID, now.UTC()); err != nil {
		return entity.InboxState{}, fmt.Errorf("initialize notification inbox: %w", err)
	}
	rows, err := client.NotificationInboxState.QueryContext(ctx, `
		SELECT version, unread_count, campaign_read_through_at, updated_at
		FROM notification_inbox_states WHERE user_id = $1 FOR UPDATE`, userID)
	if err != nil {
		return entity.InboxState{}, fmt.Errorf("lock notification inbox: %w", err)
	}
	value, err := scanOneInbox(rows, userID)
	if err != nil {
		return entity.InboxState{}, fmt.Errorf("read locked notification inbox: %w", err)
	}
	return value, nil
}

func (repository *Repository) saveInbox(ctx context.Context, state entity.InboxState) error {
	result, err := repository.client.DB(ctx).NotificationInboxState.ExecContext(ctx, `
		UPDATE notification_inbox_states SET version = $2, unread_count = $3,
			campaign_read_through_at = $4, updated_at = $5 WHERE user_id = $1`,
		state.UserID, state.Version, state.UnreadCount, state.CampaignReadThroughAt, state.UpdatedAt.UTC())
	if err != nil {
		return fmt.Errorf("save notification inbox: %w", err)
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("count notification inbox update: %w", err)
	}
	if updated != 1 {
		return errors.New("notification inbox update did not affect one row")
	}
	return nil
}

func (repository *Repository) findBySource(
	ctx context.Context,
	userID uuid.UUID,
	sourceEventID uuid.UUID,
	typeName string,
) (entity.Notification, bool, error) {
	rows, err := repository.client.DB(ctx).Notification.QueryContext(ctx, `
		SELECT `+notificationColumns+` FROM notifications
		WHERE user_id = $1 AND source_event_id = $2 AND type = $3`, userID, sourceEventID, typeName)
	if err != nil {
		return entity.Notification{}, false, fmt.Errorf("find notification idempotency row: %w", err)
	}
	value, err := oneNotification(rows, "find notification idempotency row")
	if errors.Is(err, sql.ErrNoRows) {
		return entity.Notification{}, false, nil
	}
	return value, err == nil, err
}

func (repository *Repository) inAppEnabled(ctx context.Context, userID uuid.UUID, category string) (bool, error) {
	if contract.RequiredCategory(category) {
		return true, nil
	}
	rows, err := repository.client.DB(ctx).NotificationPreference.QueryContext(ctx, `
		SELECT COALESCE((SELECT in_app FROM notification_preferences WHERE user_id = $1 AND category = $2), TRUE)`,
		userID, category)
	if err != nil {
		return false, fmt.Errorf("read notification preference: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return false, rows.Err()
	}
	var enabled bool
	if err := rows.Scan(&enabled); err != nil {
		return false, fmt.Errorf("scan notification preference: %w", err)
	}
	return enabled, rows.Err()
}

func (repository *Repository) lockOwned(ctx context.Context, userID uuid.UUID, notificationID uuid.UUID) (entity.Notification, error) {
	rows, err := repository.client.DB(ctx).Notification.QueryContext(ctx, `
		SELECT `+notificationColumns+` FROM notifications
		WHERE id = $1 AND user_id = $2 FOR UPDATE`, notificationID, userID)
	if err != nil {
		return entity.Notification{}, fmt.Errorf("lock owned notification: %w", err)
	}
	return oneNotification(rows, "lock owned notification")
}

func (repository *Repository) addCampaignUnread(
	ctx context.Context,
	state entity.InboxState,
	now time.Time,
) (entity.InboxState, error) {
	arguments := campaignCountArguments(state.UserID, now, state.CampaignReadThroughAt)
	rows, err := repository.client.DB(ctx).Notification.QueryContext(ctx, `
		SELECT COUNT(*)
		FROM notification_campaigns campaign
		JOIN notification_campaign_versions version
			ON version.id = campaign.current_version_id AND version.campaign_id = campaign.id
		JOIN content_render_artifacts artifact
			ON artifact.id = version.render_artifact_id
			AND artifact.render_source_id = version.render_source_id
			AND artifact.render_source_kind = version.render_source_kind
			AND artifact.source_checksum = version.normalized_source_checksum
			AND artifact.status = 'ready'
		WHERE campaign.status = $3 AND campaign.published_at IS NOT NULL
			AND campaign.published_at <= $2
			AND ($9::timestamptz IS NULL OR campaign.published_at > $9)
			AND `+campaignMembershipPredicate+`
			AND `+campaignAudiencePredicate+`
			AND NOT EXISTS (
				SELECT 1 FROM notification_campaign_interactions interaction
				WHERE interaction.campaign_id = campaign.id AND interaction.user_id = $1
					AND interaction.type = $8
			)`, arguments...)
	if err != nil {
		return entity.InboxState{}, fmt.Errorf("count unread campaigns: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return entity.InboxState{}, fmt.Errorf("count unread campaigns: %w", sql.ErrNoRows)
	}
	if err := rows.Scan(&state.CampaignUnreadCount); err != nil {
		return entity.InboxState{}, fmt.Errorf("scan unread campaign count: %w", err)
	}
	return state, rows.Err()
}

func campaignInboxArguments(userID uuid.UUID, now time.Time, readThrough *time.Time) []any {
	return []any{
		userID, now.UTC(), contract.CampaignStatePublished,
		contract.CampaignAudienceAll, contract.CampaignAudienceExperiment,
		contract.CampaignCohortA, contract.CampaignCohortB,
		contract.CampaignInteractionView, contract.CampaignInboxType,
		contract.InboxItemCampaign,
		readThrough,
	}
}

func campaignCountArguments(userID uuid.UUID, now time.Time, readThrough *time.Time) []any {
	return []any{
		userID, now.UTC(), contract.CampaignStatePublished,
		contract.CampaignAudienceAll, contract.CampaignAudienceExperiment,
		contract.CampaignCohortA, contract.CampaignCohortB,
		contract.CampaignInteractionView, readThrough,
	}
}

func oneNotification(rows *sql.Rows, operation string) (entity.Notification, error) {
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return entity.Notification{}, fmt.Errorf("%s: %w", operation, err)
		}
		return entity.Notification{}, sql.ErrNoRows
	}
	value, err := scanNotification(rows)
	if err != nil {
		return entity.Notification{}, fmt.Errorf("%s: %w", operation, err)
	}
	if rows.Next() {
		return entity.Notification{}, fmt.Errorf("%s returned multiple rows", operation)
	}
	return value, rows.Err()
}

func scanOneInbox(rows *sql.Rows, userID uuid.UUID) (entity.InboxState, error) {
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return entity.InboxState{}, err
		}
		return entity.InboxState{}, sql.ErrNoRows
	}
	value, err := scanInboxState(rows, userID)
	if err != nil {
		return entity.InboxState{}, err
	}
	if rows.Next() {
		return entity.InboxState{}, errors.New("notification inbox state returned multiple rows")
	}
	return value, rows.Err()
}

func scanOnePreference(rows *sql.Rows, userID uuid.UUID) (entity.Preference, error) {
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return entity.Preference{}, err
		}
		return entity.Preference{}, sql.ErrNoRows
	}
	value := entity.Preference{UserID: userID}
	if err := rows.Scan(&value.Category, &value.InApp, &value.Version, &value.UpdatedAt); err != nil {
		return entity.Preference{}, fmt.Errorf("scan notification preference: %w", err)
	}
	if rows.Next() {
		return entity.Preference{}, errors.New("notification preference mutation returned multiple rows")
	}
	return value, rows.Err()
}

func nullableJSON(value []byte) any {
	if len(value) == 0 {
		return nil
	}
	return value
}

func cloneString(value *string) *string {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func cloneTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copy := value.UTC()
	return &copy
}
