package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	internalent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/notification/contract"
	"github.com/huynhanx03/judgify/internal/notification/domain"
	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

const campaignViewColumns = `
	c.id, c.current_version_id, c.status, c.version, c.scheduled_for, c.published_at,
	c.created_by, c.created_at, c.updated_at,
	v.id, v.campaign_id, v.number, v.title, v.body_markdown, v.category, v.action_path,
	v.audience_kind, v.experiment_id, v.cohort, v.cohort_percent,
	v.render_source_id, v.render_source_kind, v.normalized_source_checksum,
	v.render_artifact_id, v.author_id, v.created_at, artifact.sanitized_html,
	COALESCE(stats.viewer_count, 0), COALESCE(stats.clicker_count, 0), stats.updated_at`

const campaignViewJoins = `
	JOIN notification_campaign_versions v
		ON v.id = c.current_version_id AND v.campaign_id = c.id
	JOIN content_render_artifacts artifact
		ON artifact.id = v.render_artifact_id
		AND artifact.render_source_id = v.render_source_id
		AND artifact.render_source_kind = v.render_source_kind
		AND artifact.source_checksum = v.normalized_source_checksum
		AND artifact.status = 'ready'
	LEFT JOIN notification_campaign_stats stats ON stats.campaign_id = c.id`

type CampaignRepository struct {
	client *internalent.EntClient
	newID  func() (uuid.UUID, error)
}

func NewCampaignRepository(client *internalent.EntClient) (*CampaignRepository, error) {
	if client == nil || client.Client() == nil {
		return nil, ports.ErrInvalidRequest
	}
	return &CampaignRepository{client: client, newID: uuid.NewV7}, nil
}

var _ ports.CampaignRepository = (*CampaignRepository)(nil)

func (repository *CampaignRepository) Create(
	ctx context.Context,
	campaign domain.Campaign,
	version domain.CampaignVersion,
) (domain.CampaignView, error) {
	tenantID, err := campaignTenant(ctx)
	if err != nil || campaign.ID == uuid.Nil || version.ID == uuid.Nil ||
		campaign.ID != version.CampaignID || campaign.CreatedBy == uuid.Nil ||
		campaign.Status != contract.CampaignStateDraft || campaign.Version != 1 {
		return domain.CampaignView{}, ports.ErrInvalidRequest
	}
	db := repository.client.DB(ctx).Notification
	if _, err := db.ExecContext(ctx, `
		INSERT INTO notification_campaigns (
			id, tenant_id, current_version_id, status, version, scheduled_for,
			published_at, created_by, created_at, updated_at
		) VALUES ($1,$2,NULL,$3,1,NULL,NULL,$4,$5,$5)`,
		campaign.ID, tenantID, contract.CampaignStateDraft, campaign.CreatedBy, campaign.CreatedAt.UTC(),
	); err != nil {
		return domain.CampaignView{}, fmt.Errorf("insert notification campaign: %w", err)
	}
	if err := insertCampaignVersion(ctx, db, version); err != nil {
		return domain.CampaignView{}, err
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE notification_campaigns SET current_version_id = $1
		WHERE id = $2 AND tenant_id = $3`, version.ID, campaign.ID, tenantID); err != nil {
		return domain.CampaignView{}, fmt.Errorf("set campaign current version: %w", err)
	}
	return repository.Get(ctx, campaign.ID)
}

func (repository *CampaignRepository) Get(ctx context.Context, id uuid.UUID) (domain.CampaignView, error) {
	tenantID, err := campaignTenant(ctx)
	if err != nil || id == uuid.Nil {
		return domain.CampaignView{}, ports.ErrInvalidRequest
	}
	rows, err := repository.client.DB(ctx).Notification.QueryContext(ctx, `
		SELECT `+campaignViewColumns+`
		FROM notification_campaigns c`+campaignViewJoins+`
		WHERE c.id = $1 AND c.tenant_id = $2`, id, tenantID)
	if err != nil {
		return domain.CampaignView{}, fmt.Errorf("find notification campaign: %w", err)
	}
	return oneCampaignView(rows, "find notification campaign")
}

func (repository *CampaignRepository) Find(
	ctx context.Context,
	query ports.CampaignListQuery,
) (ports.CampaignPage, error) {
	tenantID, err := campaignTenant(ctx)
	if err != nil || query.Limit < 1 || query.Limit > contract.MaximumCampaignPageSize ||
		(query.Status != nil && !contract.ValidCampaignState(*query.Status)) {
		return ports.CampaignPage{}, ports.ErrInvalidRequest
	}
	arguments := []any{tenantID}
	where := "c.tenant_id = $1"
	if query.Status != nil {
		arguments = append(arguments, *query.Status)
		where += fmt.Sprintf(" AND c.status = $%d", len(arguments))
	}
	if query.Cursor != nil {
		arguments = append(arguments, query.Cursor.CreatedAt.UTC(), query.Cursor.ID)
		where += fmt.Sprintf(" AND (c.created_at, c.id) < ($%d, $%d)", len(arguments)-1, len(arguments))
	}
	arguments = append(arguments, query.Limit+1)
	rows, err := repository.client.DB(ctx).Notification.QueryContext(ctx, `
		SELECT `+campaignViewColumns+`
		FROM notification_campaigns c`+campaignViewJoins+`
		WHERE `+where+fmt.Sprintf(" ORDER BY c.created_at DESC, c.id DESC LIMIT $%d", len(arguments)), arguments...)
	if err != nil {
		return ports.CampaignPage{}, fmt.Errorf("find notification campaigns: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := make([]domain.CampaignView, 0, query.Limit+1)
	for rows.Next() {
		item, scanErr := scanCampaignView(rows)
		if scanErr != nil {
			return ports.CampaignPage{}, fmt.Errorf("scan notification campaign: %w", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return ports.CampaignPage{}, fmt.Errorf("iterate notification campaigns: %w", err)
	}
	page := ports.CampaignPage{Items: items}
	if len(items) > query.Limit {
		page.Items = items[:query.Limit]
		last := page.Items[len(page.Items)-1].Campaign
		page.Next = &ports.CampaignCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return page, nil
}

func (repository *CampaignRepository) Update(
	ctx context.Context,
	id uuid.UUID,
	expectedVersion int64,
	version domain.CampaignVersion,
	now time.Time,
) (domain.CampaignView, error) {
	tenantID, err := campaignTenant(ctx)
	if err != nil || id == uuid.Nil || expectedVersion < 1 || version.ID == uuid.Nil || now.IsZero() {
		return domain.CampaignView{}, ports.ErrInvalidRequest
	}
	db := repository.client.DB(ctx).Notification
	var status int8
	var currentVersion int64
	var scheduledFor sql.NullTime
	err = scanOne(ctx, db, `
		SELECT c.status, c.version, v.number, c.scheduled_for
		FROM notification_campaigns c
		JOIN notification_campaign_versions v ON v.id = c.current_version_id AND v.campaign_id = c.id
		WHERE c.id = $1 AND c.tenant_id = $2 FOR UPDATE OF c`,
		[]any{id, tenantID}, &status, &currentVersion, &version.Number, &scheduledFor)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.CampaignView{}, ports.ErrCampaignNotFound
	}
	if err != nil {
		return domain.CampaignView{}, fmt.Errorf("lock notification campaign: %w", err)
	}
	if currentVersion != expectedVersion {
		return domain.CampaignView{}, ports.ErrCampaignConflict
	}
	if status == contract.CampaignStatePublished || status == contract.CampaignStateCancelled {
		return domain.CampaignView{}, ports.ErrCampaignState
	}
	version.CampaignID = id
	version.Number++
	if err := insertCampaignVersion(ctx, db, version); err != nil {
		return domain.CampaignView{}, err
	}
	result, err := db.ExecContext(ctx, `
		UPDATE notification_campaigns
		SET current_version_id = $1, version = version + 1, updated_at = $2
		WHERE id = $3 AND tenant_id = $4 AND version = $5`, version.ID, now.UTC(), id, tenantID, expectedVersion)
	if err != nil {
		return domain.CampaignView{}, fmt.Errorf("update notification campaign: %w", err)
	}
	if err := requireOneRow(result, ports.ErrCampaignConflict); err != nil {
		return domain.CampaignView{}, err
	}
	return repository.Get(ctx, id)
}

func (repository *CampaignRepository) Schedule(
	ctx context.Context,
	id uuid.UUID,
	expectedVersion int64,
	scheduledFor *time.Time,
	now time.Time,
) (domain.CampaignView, bool, error) {
	return repository.changeSchedule(ctx, id, expectedVersion, scheduledFor, false, now)
}

func (repository *CampaignRepository) Cancel(
	ctx context.Context,
	id uuid.UUID,
	expectedVersion int64,
	now time.Time,
) (domain.CampaignView, bool, error) {
	return repository.changeSchedule(ctx, id, expectedVersion, nil, true, now)
}

func (repository *CampaignRepository) changeSchedule(
	ctx context.Context,
	id uuid.UUID,
	expectedVersion int64,
	scheduledFor *time.Time,
	cancel bool,
	now time.Time,
) (domain.CampaignView, bool, error) {
	tenantID, err := campaignTenant(ctx)
	if err != nil || id == uuid.Nil || expectedVersion < 1 || now.IsZero() {
		return domain.CampaignView{}, false, ports.ErrInvalidRequest
	}
	var status int8
	var version int64
	var storedTime sql.NullTime
	err = scanOne(ctx, repository.client.DB(ctx).Notification, `
		SELECT status, version, scheduled_for FROM notification_campaigns
		WHERE id = $1 AND tenant_id = $2 FOR UPDATE`,
		[]any{id, tenantID}, &status, &version, &storedTime)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.CampaignView{}, false, ports.ErrCampaignNotFound
	}
	if err != nil {
		return domain.CampaignView{}, false, fmt.Errorf("lock notification campaign schedule: %w", err)
	}
	if version == expectedVersion+1 && ((cancel && status == contract.CampaignStateCancelled) ||
		(!cancel && status == contract.CampaignStateScheduled && sameCampaignTime(storedTime, scheduledFor))) {
		view, getErr := repository.Get(ctx, id)
		return view, false, getErr
	}
	if version != expectedVersion {
		return domain.CampaignView{}, false, ports.ErrCampaignConflict
	}
	if cancel {
		if status != contract.CampaignStateScheduled {
			return domain.CampaignView{}, false, ports.ErrCampaignState
		}
		_, err = repository.client.DB(ctx).Notification.ExecContext(ctx, `
			UPDATE notification_campaigns SET status = $1, scheduled_for = NULL,
				version = version + 1, updated_at = $2
			WHERE id = $3 AND tenant_id = $4 AND version = $5`,
			contract.CampaignStateCancelled, now.UTC(), id, tenantID, expectedVersion)
	} else {
		if (status != contract.CampaignStateDraft && status != contract.CampaignStateScheduled) ||
			!campaignVersionExists(ctx, repository.client, id, tenantID) {
			return domain.CampaignView{}, false, ports.ErrCampaignState
		}
		_, err = repository.client.DB(ctx).Notification.ExecContext(ctx, `
			UPDATE notification_campaigns SET status = $1, scheduled_for = $2,
				version = version + 1, updated_at = $3
			WHERE id = $4 AND tenant_id = $5 AND version = $6`,
			contract.CampaignStateScheduled, scheduledFor, now.UTC(), id, tenantID, expectedVersion)
	}
	if err != nil {
		return domain.CampaignView{}, false, fmt.Errorf("change notification campaign schedule: %w", err)
	}
	view, err := repository.Get(ctx, id)
	return view, err == nil, err
}

func (repository *CampaignRepository) Publish(
	ctx context.Context,
	id uuid.UUID,
	expectedVersion int64,
	now time.Time,
) (domain.CampaignView, bool, error) {
	tenantID, err := campaignTenant(ctx)
	if err != nil || id == uuid.Nil || expectedVersion < 1 || now.IsZero() {
		return domain.CampaignView{}, false, ports.ErrInvalidRequest
	}
	result, err := repository.client.DB(ctx).Notification.ExecContext(ctx, `
		UPDATE notification_campaigns
		SET status = $1, published_at = $2, version = version + 1, updated_at = $2
		WHERE id = $3 AND tenant_id = $4 AND status = $5 AND version = $6
			AND (scheduled_for IS NULL OR scheduled_for <= $2)`,
		contract.CampaignStatePublished, now.UTC(), id, tenantID,
		contract.CampaignStateScheduled, expectedVersion)
	if err != nil {
		return domain.CampaignView{}, false, fmt.Errorf("publish notification campaign: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return domain.CampaignView{}, false, fmt.Errorf("read campaign publish result: %w", err)
	}
	view, err := repository.Get(ctx, id)
	return view, changed == 1, err
}

func (repository *CampaignRepository) RecordInteraction(
	ctx context.Context,
	interaction domain.CampaignInteraction,
) (bool, error) {
	tenantID, err := campaignTenant(ctx)
	if err != nil || interaction.CampaignID == uuid.Nil || interaction.UserID == uuid.Nil ||
		!contract.ValidCampaignInteraction(interaction.Type) || interaction.OccurredAt.IsZero() {
		return false, ports.ErrInvalidRequest
	}
	db := repository.client.DB(ctx).Notification
	var eligible bool
	err = scanOne(ctx, db, `
		SELECT EXISTS (
			SELECT 1 FROM notification_campaigns campaign
			JOIN notification_campaign_versions version
				ON version.id = campaign.current_version_id AND version.campaign_id = campaign.id
			WHERE campaign.id = $1 AND campaign.tenant_id = $2
				AND campaign.status = $3 AND campaign.published_at IS NOT NULL
				AND campaign.published_at <= $4
				AND EXISTS (
					SELECT 1 FROM organization_memberships membership
					JOIN organizations organization ON organization.id = membership.organization_id
					WHERE membership.organization_id = campaign.tenant_id
						AND membership.user_id = $5 AND membership.status = 'active'
						AND membership.joined_at <= campaign.published_at AND organization.status = 'active'
				)
				AND (version.audience_kind = $6 OR (
					version.audience_kind = $7 AND
					CASE WHEN (('x' || substr(md5(version.experiment_id::text || $5::text), 1, 8))::bit(32)::bigint % 100) < version.cohort_percent
					THEN $8 ELSE $9 END = version.cohort
				))
		)`,
		[]any{
			interaction.CampaignID, tenantID, contract.CampaignStatePublished,
			interaction.OccurredAt.UTC(), interaction.UserID,
			contract.CampaignAudienceAll, contract.CampaignAudienceExperiment,
			contract.CampaignCohortA, contract.CampaignCohortB,
		}, &eligible)
	if err != nil {
		return false, fmt.Errorf("check campaign interaction audience: %w", err)
	}
	if !eligible {
		return false, ports.ErrCampaignNotFound
	}
	if interaction.Type == contract.CampaignInteractionClick {
		if _, err := repository.insertEligibleInteraction(ctx, db, tenantID, interaction, contract.CampaignInteractionView); err != nil {
			return false, err
		}
	}
	return repository.insertEligibleInteraction(ctx, db, tenantID, interaction, interaction.Type)
}

func (repository *CampaignRepository) insertEligibleInteraction(
	ctx context.Context,
	db interface {
		QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	},
	tenantID uuid.UUID,
	interaction domain.CampaignInteraction,
	typeID int8,
) (bool, error) {
	id, err := repository.newID()
	if err != nil || id == uuid.Nil {
		return false, fmt.Errorf("create campaign interaction identity: %w", err)
	}
	rows, err := db.QueryContext(ctx, `
		INSERT INTO notification_campaign_interactions (id, campaign_id, user_id, type, occurred_at)
		SELECT $1, campaign.id, $2, $5, $4
		FROM notification_campaigns campaign
		JOIN notification_campaign_versions version
			ON version.id = campaign.current_version_id AND version.campaign_id = campaign.id
		WHERE campaign.id = $3 AND campaign.tenant_id = $6
			AND campaign.status = $7 AND campaign.published_at IS NOT NULL AND campaign.published_at <= $4
			AND EXISTS (
				SELECT 1 FROM organization_memberships membership
				JOIN organizations organization ON organization.id = membership.organization_id
				WHERE membership.organization_id = campaign.tenant_id
					AND membership.user_id = $2 AND membership.status = 'active'
					AND membership.joined_at <= campaign.published_at AND organization.status = 'active'
			)
			AND (
				version.audience_kind = $8 OR (
					version.audience_kind = $9 AND
					CASE WHEN (('x' || substr(md5(version.experiment_id::text || $2::text), 1, 8))::bit(32)::bigint % 100) < version.cohort_percent
						THEN $10 ELSE $11 END = version.cohort
				)
			)
		ON CONFLICT (campaign_id, user_id, type) DO NOTHING
		RETURNING id`, id, interaction.UserID, interaction.CampaignID, interaction.OccurredAt.UTC(),
		typeID, tenantID, contract.CampaignStatePublished,
		contract.CampaignAudienceAll, contract.CampaignAudienceExperiment,
		contract.CampaignCohortA, contract.CampaignCohortB)
	if err != nil {
		return false, fmt.Errorf("record campaign interaction: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return false, fmt.Errorf("record campaign interaction: %w", err)
		}
		return false, nil
	}
	var inserted uuid.UUID
	if err := rows.Scan(&inserted); err != nil {
		return false, fmt.Errorf("scan campaign interaction: %w", err)
	}
	return true, rows.Err()
}

func (repository *CampaignRepository) FindInteractions(
	ctx context.Context,
	query ports.CampaignInteractionListQuery,
) (ports.CampaignInteractionPage, error) {
	tenantID, err := campaignTenant(ctx)
	if err != nil || query.CampaignID == uuid.Nil || query.Limit < 1 || query.Limit > contract.MaximumCampaignPageSize {
		return ports.CampaignInteractionPage{}, ports.ErrInvalidRequest
	}
	arguments := []any{query.CampaignID, tenantID}
	where := "interaction.campaign_id = $1 AND campaign.tenant_id = $2"
	if query.Type != nil {
		arguments = append(arguments, *query.Type)
		where += fmt.Sprintf(" AND interaction.type = $%d", len(arguments))
	}
	if query.Cursor != nil {
		arguments = append(arguments, query.Cursor.OccurredAt.UTC(), query.Cursor.UserID, query.Cursor.Type)
		where += fmt.Sprintf(" AND (interaction.occurred_at, interaction.user_id, interaction.type) < ($%d, $%d, $%d)", len(arguments)-2, len(arguments)-1, len(arguments))
	}
	arguments = append(arguments, query.Limit+1)
	rows, err := repository.client.DB(ctx).Notification.QueryContext(ctx, `
		SELECT interaction.campaign_id, interaction.user_id, interaction.type, interaction.occurred_at
		FROM notification_campaign_interactions interaction
		JOIN notification_campaigns campaign ON campaign.id = interaction.campaign_id
		WHERE `+where+fmt.Sprintf(" ORDER BY interaction.occurred_at DESC, interaction.user_id DESC, interaction.type DESC LIMIT $%d", len(arguments)), arguments...)
	if err != nil {
		return ports.CampaignInteractionPage{}, fmt.Errorf("find campaign interactions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := make([]domain.CampaignInteraction, 0, query.Limit+1)
	for rows.Next() {
		var item domain.CampaignInteraction
		if err := rows.Scan(&item.CampaignID, &item.UserID, &item.Type, &item.OccurredAt); err != nil {
			return ports.CampaignInteractionPage{}, fmt.Errorf("scan campaign interaction: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return ports.CampaignInteractionPage{}, fmt.Errorf("iterate campaign interactions: %w", err)
	}
	page := ports.CampaignInteractionPage{Items: items}
	if len(items) > query.Limit {
		page.Items = items[:query.Limit]
		last := page.Items[len(page.Items)-1]
		page.Next = &ports.CampaignInteractionCursor{OccurredAt: last.OccurredAt, UserID: last.UserID, Type: last.Type}
	}
	return page, nil
}

func (repository *CampaignRepository) RefreshStats(
	ctx context.Context,
	campaignID uuid.UUID,
	now time.Time,
) (domain.CampaignStats, error) {
	tenantID, err := campaignTenant(ctx)
	if err != nil || campaignID == uuid.Nil || now.IsZero() {
		return domain.CampaignStats{}, ports.ErrInvalidRequest
	}
	db := repository.client.DB(ctx).Notification
	var lock uuid.UUID
	if err := scanOne(ctx, db, `SELECT id FROM notification_campaigns WHERE id=$1 AND tenant_id=$2 FOR UPDATE`, []any{campaignID, tenantID}, &lock); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.CampaignStats{}, ports.ErrCampaignNotFound
		}
		return domain.CampaignStats{}, fmt.Errorf("lock campaign stats projection: %w", err)
	}
	var value domain.CampaignStats
	err = scanOne(ctx, db, `
		INSERT INTO notification_campaign_stats (campaign_id, viewer_count, clicker_count, updated_at)
		SELECT $1,
			COUNT(*) FILTER (WHERE type = $2),
			COUNT(*) FILTER (WHERE type = $3),
			$4
		FROM notification_campaign_interactions WHERE campaign_id = $1
		ON CONFLICT (campaign_id) DO UPDATE SET
			viewer_count = EXCLUDED.viewer_count,
			clicker_count = EXCLUDED.clicker_count,
			updated_at = EXCLUDED.updated_at
		RETURNING campaign_id, viewer_count, clicker_count, updated_at`,
		[]any{campaignID, contract.CampaignInteractionView, contract.CampaignInteractionClick, now.UTC()},
		&value.CampaignID, &value.ViewerCount, &value.ClickerCount, &value.UpdatedAt)
	if err != nil {
		return domain.CampaignStats{}, fmt.Errorf("refresh campaign stats: %w", err)
	}
	return value, nil
}

func insertCampaignVersion(
	ctx context.Context,
	db interface {
		ExecContext(context.Context, string, ...any) (sql.Result, error)
	},
	version domain.CampaignVersion,
) error {
	if version.ID == uuid.Nil || version.CampaignID == uuid.Nil || version.AuthorID == uuid.Nil ||
		version.Number < 1 || version.RenderSourceID == uuid.Nil || version.RenderArtifactID == uuid.Nil ||
		len(version.NormalizedSourceChecksum) != 32 {
		return ports.ErrInvalidRequest
	}
	_, err := db.ExecContext(ctx, `
		INSERT INTO notification_campaign_versions (
			id, campaign_id, number, title, body_markdown, category, action_path,
			audience_kind, experiment_id, cohort, cohort_percent,
			render_source_id, render_source_kind, normalized_source_checksum,
			render_artifact_id, author_id, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
		version.ID, version.CampaignID, version.Number, version.Title, version.BodyMarkdown,
		version.Category, version.ActionPath, version.AudienceKind, version.ExperimentID,
		version.Cohort, version.CohortPercent, version.RenderSourceID, version.RenderSourceKind,
		version.NormalizedSourceChecksum, version.RenderArtifactID, version.AuthorID, version.CreatedAt.UTC())
	if err != nil {
		return fmt.Errorf("insert notification campaign version: %w", err)
	}
	return nil
}

func oneCampaignView(rows *sql.Rows, operation string) (domain.CampaignView, error) {
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return domain.CampaignView{}, fmt.Errorf("%s: %w", operation, err)
		}
		return domain.CampaignView{}, ports.ErrCampaignNotFound
	}
	value, err := scanCampaignView(rows)
	if err != nil {
		return domain.CampaignView{}, fmt.Errorf("%s: %w", operation, err)
	}
	if rows.Next() {
		return domain.CampaignView{}, fmt.Errorf("%s returned multiple rows", operation)
	}
	return value, rows.Err()
}

func scanCampaignView(row interface{ Scan(...any) error }) (domain.CampaignView, error) {
	var value domain.CampaignView
	var currentVersion, experimentID uuid.NullUUID
	var scheduledFor, publishedAt, statsUpdatedAt sql.NullTime
	var actionPath sql.NullString
	var cohort, cohortPercent sql.NullInt16
	var checksum []byte
	if err := row.Scan(
		&value.Campaign.ID, &currentVersion, &value.Campaign.Status, &value.Campaign.Version,
		&scheduledFor, &publishedAt, &value.Campaign.CreatedBy, &value.Campaign.CreatedAt, &value.Campaign.UpdatedAt,
		&value.Version.ID, &value.Version.CampaignID, &value.Version.Number, &value.Version.Title,
		&value.Version.BodyMarkdown, &value.Version.Category, &actionPath, &value.Version.AudienceKind,
		&experimentID, &cohort, &cohortPercent, &value.Version.RenderSourceID, &value.Version.RenderSourceKind,
		&checksum, &value.Version.RenderArtifactID, &value.Version.AuthorID, &value.Version.CreatedAt,
		&value.Version.SanitizedHTML, &value.Stats.ViewerCount, &value.Stats.ClickerCount, &statsUpdatedAt,
	); err != nil {
		return domain.CampaignView{}, err
	}
	value.Campaign.CurrentVersionID = nullableCampaignUUID(currentVersion)
	value.Campaign.ScheduledFor = nullableCampaignTime(scheduledFor)
	value.Campaign.PublishedAt = nullableCampaignTime(publishedAt)
	value.Version.ActionPath = nullableCampaignString(actionPath)
	value.Version.ExperimentID = nullableCampaignUUID(experimentID)
	if cohort.Valid {
		v := int8(cohort.Int16)
		value.Version.Cohort = &v
	}
	if cohortPercent.Valid {
		v := int8(cohortPercent.Int16)
		value.Version.CohortPercent = &v
	}
	value.Version.NormalizedSourceChecksum = append([]byte(nil), checksum...)
	value.Stats.CampaignID = value.Campaign.ID
	if updatedAt := nullableCampaignTime(statsUpdatedAt); updatedAt != nil {
		value.Stats.UpdatedAt = *updatedAt
	}
	return value, nil
}

func campaignTenant(ctx context.Context) (uuid.UUID, error) {
	tenantID, err := tenantctx.RequireTenant(ctx)
	if err != nil {
		return uuid.Nil, ports.ErrInvalidRequest
	}
	return tenantID, nil
}

func campaignVersionExists(ctx context.Context, client *internalent.EntClient, campaignID, tenantID uuid.UUID) bool {
	var exists bool
	err := scanOne(ctx, client.DB(ctx).Notification, `
		SELECT EXISTS (
			SELECT 1 FROM notification_campaigns c
			JOIN notification_campaign_versions v ON v.id = c.current_version_id AND v.campaign_id = c.id
			JOIN content_render_artifacts a ON a.id = v.render_artifact_id
				AND a.render_source_id = v.render_source_id AND a.render_source_kind = v.render_source_kind
				AND a.source_checksum = v.normalized_source_checksum AND a.status = 'ready'
			WHERE c.id = $1 AND c.tenant_id = $2
		)`, []any{campaignID, tenantID}, &exists)
	return err == nil && exists
}

type campaignQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func scanOne(
	ctx context.Context,
	queryer campaignQueryer,
	query string,
	arguments []any,
	destinations ...any,
) error {
	rows, err := queryer.QueryContext(ctx, query, arguments...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return err
		}
		return sql.ErrNoRows
	}
	if err := rows.Scan(destinations...); err != nil {
		return err
	}
	if rows.Next() {
		return errors.New("campaign query returned multiple rows")
	}
	return rows.Err()
}

func requireOneRow(result sql.Result, conflict error) error {
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return conflict
	}
	return nil
}

func nullableCampaignUUID(value uuid.NullUUID) *uuid.UUID {
	if !value.Valid || value.UUID == uuid.Nil {
		return nil
	}
	copy := value.UUID
	return &copy
}

func nullableCampaignString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	copy := value.String
	return &copy
}

func nullableCampaignTime(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	copy := value.Time.UTC()
	return &copy
}

func sameCampaignTime(stored sql.NullTime, requested *time.Time) bool {
	if !stored.Valid || requested == nil {
		return !stored.Valid && requested == nil
	}
	return stored.Time.UTC().Equal(requested.UTC())
}
