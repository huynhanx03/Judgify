package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/huynhanx03/go-common/pkg/common/apperr"
	"github.com/huynhanx03/judgify/internal/authctx"
	"github.com/huynhanx03/judgify/internal/notification/adapters/driven/db"
	"github.com/huynhanx03/judgify/internal/notification/contract"
	"github.com/huynhanx03/judgify/internal/notification/domain"
	"github.com/huynhanx03/judgify/internal/platform/audit"
	"github.com/huynhanx03/judgify/internal/platform/contentrender"
	"github.com/huynhanx03/judgify/internal/platform/eventing"
	"github.com/huynhanx03/judgify/internal/platform/logging"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

type CampaignDependencies struct {
	Repository   ports.CampaignRepository
	Transactions platformtx.UnitOfWork
	Content      contentrender.Repository
	Renderer     *contentrender.Renderer
	Audit        audit.Appender
	Outbox       eventing.OutboxAppender
}

type campaignService struct {
	repository   ports.CampaignRepository
	transactions platformtx.UnitOfWork
	content      contentrender.Repository
	renderer     *contentrender.Renderer
	audit        audit.Appender
	outbox       eventing.OutboxAppender
	now          func() time.Time
	newID        func() (uuid.UUID, error)
}

func NewCampaignService(dependencies CampaignDependencies) (ports.CampaignService, error) {
	if dependencies.Repository == nil || dependencies.Transactions == nil ||
		dependencies.Content == nil || dependencies.Renderer == nil ||
		dependencies.Audit == nil || dependencies.Outbox == nil {
		return nil, ports.ErrInvalidRequest
	}
	return &campaignService{
		repository:   dependencies.Repository,
		transactions: dependencies.Transactions,
		content:      dependencies.Content,
		renderer:     dependencies.Renderer,
		audit:        dependencies.Audit,
		outbox:       dependencies.Outbox,
		now:          func() time.Time { return time.Now().UTC() },
		newID:        uuid.NewV7,
	}, nil
}

var _ ports.CampaignService = (*campaignService)(nil)

func (service *campaignService) Create(
	ctx context.Context,
	actorID uuid.UUID,
	request *contract.CreateCampaignRequest,
) (*contract.CampaignResponse, error) {
	if ctx == nil || actorID == uuid.Nil || request == nil || !validCampaignRequest(
		request.Title, request.BodyMarkdown, request.Category, request.ActionPath, request.Audience,
	) {
		return nil, campaignError(ports.ErrInvalidRequest)
	}
	campaignID, err := service.identity()
	if err != nil {
		return nil, campaignError(err)
	}
	version, source, artifact, err := service.prepareVersion(ctx, campaignID, actorID, 1,
		request.Title, request.BodyMarkdown, request.Category, request.ActionPath, request.Audience)
	if err != nil {
		return nil, campaignError(err)
	}
	now := version.CreatedAt
	campaign := domain.Campaign{
		ID: campaignID, CurrentVersionID: &version.ID, Status: contract.CampaignStateDraft,
		Version: 1, CreatedBy: actorID, CreatedAt: now, UpdatedAt: now,
	}
	var view domain.CampaignView
	err = service.transactions.Within(ctx, func(txCtx context.Context) error {
		if err := service.persistVersion(txCtx, &version, source, artifact); err != nil {
			return err
		}
		var createErr error
		view, createErr = service.repository.Create(txCtx, campaign, version)
		if createErr != nil {
			return createErr
		}
		return service.appendAudit(txCtx, actorID, "notification_campaign.create", view, nil)
	})
	if err != nil {
		return nil, campaignError(err)
	}
	logger.FromContext(ctx).Info("notification campaign created",
		zap.String("campaign_id", view.Campaign.ID.String()),
		zap.Int64("campaign_version", view.Campaign.Version))
	return campaignResponse(view), nil
}

func (service *campaignService) Update(
	ctx context.Context,
	actorID uuid.UUID,
	request *contract.UpdateCampaignRequest,
) (*contract.CampaignResponse, error) {
	if ctx == nil || actorID == uuid.Nil || request == nil || request.ID == uuid.Nil ||
		request.ExpectedVersion < 1 || !validCampaignRequest(
		request.Title, request.BodyMarkdown, request.Category, request.ActionPath, request.Audience,
	) {
		return nil, campaignError(ports.ErrInvalidRequest)
	}
	version, source, artifact, err := service.prepareVersion(ctx, request.ID, actorID, 0,
		request.Title, request.BodyMarkdown, request.Category, request.ActionPath, request.Audience)
	if err != nil {
		return nil, campaignError(err)
	}
	var view domain.CampaignView
	err = service.transactions.Within(ctx, func(txCtx context.Context) error {
		if err := service.persistVersion(txCtx, &version, source, artifact); err != nil {
			return err
		}
		var updateErr error
		view, updateErr = service.repository.Update(txCtx, request.ID, request.ExpectedVersion, version, service.now())
		if updateErr != nil {
			return updateErr
		}
		if view.Campaign.Status == contract.CampaignStateScheduled {
			if err := service.appendChanged(txCtx, view); err != nil {
				return err
			}
		}
		return service.appendAudit(txCtx, actorID, "notification_campaign.update", view, nil)
	})
	if err != nil {
		return nil, campaignError(err)
	}
	return campaignResponse(view), nil
}

func (service *campaignService) Get(ctx context.Context, campaignID uuid.UUID) (*contract.CampaignResponse, error) {
	if ctx == nil || campaignID == uuid.Nil {
		return nil, campaignError(ports.ErrInvalidRequest)
	}
	view, err := service.repository.Get(ctx, campaignID)
	if err != nil {
		return nil, campaignError(err)
	}
	return campaignResponse(view), nil
}

func (service *campaignService) Find(
	ctx context.Context,
	request *contract.CampaignListRequest,
) (*contract.CampaignListResponse, error) {
	if ctx == nil {
		return nil, campaignError(ports.ErrInvalidRequest)
	}
	query := ports.CampaignListQuery{Limit: contract.DefaultCampaignPageSize}
	if request != nil {
		query.Status = request.Status
		if request.Limit > 0 {
			query.Limit = request.Limit
		}
		if request.Cursor != "" {
			cursor, err := db.DecodeCampaignCursor(request.Cursor)
			if err != nil {
				return nil, campaignError(err)
			}
			query.Cursor = &cursor
		}
	}
	if query.Limit < 1 || query.Limit > contract.MaximumCampaignPageSize ||
		(query.Status != nil && !contract.ValidCampaignState(*query.Status)) {
		return nil, campaignError(ports.ErrInvalidRequest)
	}
	page, err := service.repository.Find(ctx, query)
	if err != nil {
		return nil, campaignError(err)
	}
	result := &contract.CampaignListResponse{Items: make([]contract.CampaignResponse, len(page.Items))}
	for i := range page.Items {
		result.Items[i] = *campaignResponse(page.Items[i])
	}
	if page.Next != nil {
		cursor, err := db.EncodeCampaignCursor(*page.Next)
		if err != nil {
			return nil, campaignError(err)
		}
		result.NextCursor = &cursor
	}
	return result, nil
}

func (service *campaignService) Schedule(
	ctx context.Context,
	actorID uuid.UUID,
	request *contract.ScheduleCampaignRequest,
) (*contract.CampaignScheduleResponse, error) {
	if ctx == nil || actorID == uuid.Nil || request == nil || request.ID == uuid.Nil || request.ExpectedVersion < 1 {
		return nil, campaignError(ports.ErrInvalidRequest)
	}
	now := service.now().UTC()
	var scheduled *time.Time
	if request.ScheduledFor != nil {
		value := request.ScheduledFor.UTC()
		if value.After(now.Add(contract.MaximumCampaignScheduleAheadHours * time.Hour)) {
			return nil, campaignError(ports.ErrInvalidRequest)
		}
		scheduled = &value
	}
	var view domain.CampaignView
	var changed bool
	err := service.transactions.Within(ctx, func(txCtx context.Context) error {
		var scheduleErr error
		view, changed, scheduleErr = service.repository.Schedule(txCtx, request.ID, request.ExpectedVersion, scheduled, now)
		if scheduleErr != nil || !changed {
			return scheduleErr
		}
		if err := service.appendChanged(txCtx, view); err != nil {
			return err
		}
		return service.appendAudit(txCtx, actorID, "notification_campaign.schedule", view, nil)
	})
	if err != nil {
		return nil, campaignError(err)
	}
	return &contract.CampaignScheduleResponse{Campaign: *campaignResponse(view), Replayed: !changed}, nil
}

func (service *campaignService) Cancel(
	ctx context.Context,
	actorID uuid.UUID,
	request *contract.CancelCampaignRequest,
) (*contract.CampaignCancelResponse, error) {
	if ctx == nil || actorID == uuid.Nil || request == nil || request.ID == uuid.Nil || request.ExpectedVersion < 1 {
		return nil, campaignError(ports.ErrInvalidRequest)
	}
	var view domain.CampaignView
	var changed bool
	err := service.transactions.Within(ctx, func(txCtx context.Context) error {
		var cancelErr error
		view, changed, cancelErr = service.repository.Cancel(txCtx, request.ID, request.ExpectedVersion, service.now())
		if cancelErr != nil || !changed {
			return cancelErr
		}
		if err := service.appendChanged(txCtx, view); err != nil {
			return err
		}
		return service.appendAudit(txCtx, actorID, "notification_campaign.cancel", view, nil)
	})
	if err != nil {
		return nil, campaignError(err)
	}
	return &contract.CampaignCancelResponse{Campaign: *campaignResponse(view), Replayed: !changed}, nil
}

func (service *campaignService) RecordInteraction(
	ctx context.Context,
	userID uuid.UUID,
	request *contract.RecordCampaignInteractionRequest,
) (bool, error) {
	if ctx == nil || userID == uuid.Nil || request == nil || request.CampaignID == uuid.Nil ||
		!contract.ValidCampaignInteraction(request.Type) {
		return false, campaignError(ports.ErrInvalidRequest)
	}
	changed := false
	err := service.transactions.Within(ctx, func(txCtx context.Context) error {
		var err error
		changed, err = service.repository.RecordInteraction(txCtx, domain.CampaignInteraction{
			CampaignID: request.CampaignID, UserID: userID, Type: request.Type, OccurredAt: service.now().UTC(),
		})
		if err != nil || !changed {
			return err
		}
		return service.appendInteractionRecorded(txCtx, request.CampaignID)
	})
	if err != nil {
		return false, campaignError(err)
	}
	return changed, nil
}

func (service *campaignService) FindInteractions(
	ctx context.Context,
	request *contract.CampaignInteractionListRequest,
) (*contract.CampaignInteractionListResponse, error) {
	if ctx == nil || request == nil || request.ID == uuid.Nil {
		return nil, campaignError(ports.ErrInvalidRequest)
	}
	query := ports.CampaignInteractionListQuery{CampaignID: request.ID, Type: request.Type, Limit: contract.DefaultCampaignPageSize}
	if request.Limit > 0 {
		query.Limit = request.Limit
	}
	if query.Limit > contract.MaximumCampaignPageSize || (query.Type != nil && !contract.ValidCampaignInteraction(*query.Type)) {
		return nil, campaignError(ports.ErrInvalidRequest)
	}
	if request.Cursor != "" {
		cursor, err := db.DecodeCampaignInteractionCursor(request.Cursor)
		if err != nil {
			return nil, campaignError(err)
		}
		query.Cursor = &cursor
	}
	page, err := service.repository.FindInteractions(ctx, query)
	if err != nil {
		return nil, campaignError(err)
	}
	response := &contract.CampaignInteractionListResponse{Items: make([]contract.CampaignInteractionResponse, len(page.Items))}
	for i, item := range page.Items {
		response.Items[i] = contract.CampaignInteractionResponse{UserID: item.UserID, Type: item.Type, OccurredAt: item.OccurredAt.UTC()}
	}
	if page.Next != nil {
		cursor, err := db.EncodeCampaignInteractionCursor(*page.Next)
		if err != nil {
			return nil, campaignError(err)
		}
		response.NextCursor = &cursor
	}
	return response, nil
}

func (service *campaignService) prepareVersion(
	ctx context.Context, campaignID, authorID uuid.UUID, number int64,
	title, body, category string, actionPath *string, audience contract.CampaignAudienceRequest,
) (domain.CampaignVersion, contentrender.Source, contentrender.Artifact, error) {
	if !validCampaignRequest(title, body, category, actionPath, audience) {
		return domain.CampaignVersion{}, contentrender.Source{}, contentrender.Artifact{}, ports.ErrInvalidRequest
	}
	versionID, err := service.identity()
	if err != nil {
		return domain.CampaignVersion{}, contentrender.Source{}, contentrender.Artifact{}, err
	}
	sourceID, err := service.identity()
	if err != nil {
		return domain.CampaignVersion{}, contentrender.Source{}, contentrender.Artifact{}, err
	}
	renderRequest, err := contentrender.NewRenderRequest(sourceID, contentrender.NotificationCampaignBody, []byte(body))
	if err != nil {
		return domain.CampaignVersion{}, contentrender.Source{}, contentrender.Artifact{}, err
	}
	artifact, err := service.renderer.Render(ctx, renderRequest)
	if err != nil {
		return domain.CampaignVersion{}, contentrender.Source{}, contentrender.Artifact{}, err
	}
	if artifact.Status != contentrender.StatusReady {
		return domain.CampaignVersion{}, contentrender.Source{}, contentrender.Artifact{}, ports.ErrInvalidRequest
	}
	now := service.now().UTC()
	artifact.CreatedAt = now
	artifact.CreatedBy = &authorID
	source := contentrender.Source{
		ID: sourceID, OwnerContentID: versionID, Kind: contentrender.NotificationCampaignBody,
		Checksum: renderRequest.SourceChecksum, CreatedBy: &authorID, CreatedAt: now,
	}
	version := domain.CampaignVersion{
		ID: versionID, CampaignID: campaignID, Number: number,
		Title: title, BodyMarkdown: string(renderRequest.NormalizedMarkdown), Category: category,
		ActionPath: cloneCampaignString(actionPath), AudienceKind: audience.Kind,
		ExperimentID: cloneCampaignUUID(audience.ExperimentID), Cohort: cloneCampaignInt8(audience.Cohort),
		CohortPercent: cloneCampaignInt8(audience.CohortPercent), RenderSourceID: sourceID,
		RenderSourceKind:         string(contentrender.NotificationCampaignBody),
		NormalizedSourceChecksum: append([]byte(nil), renderRequest.SourceChecksum[:]...),
		AuthorID:                 authorID, CreatedAt: now,
	}
	if number == 0 {
		version.Number = 1
	}
	return version, source, artifact, nil
}

func (service *campaignService) persistVersion(
	ctx context.Context, version *domain.CampaignVersion, source contentrender.Source, artifact contentrender.Artifact,
) error {
	persistedSource, err := service.content.RegisterSource(ctx, source)
	if err != nil {
		return err
	}
	persistedArtifact, err := service.content.StoreArtifact(ctx, persistedSource, artifact)
	if err != nil {
		return err
	}
	version.RenderArtifactID = persistedArtifact.ID
	version.SanitizedHTML = persistedArtifact.SanitizedHTML
	return nil
}

func (service *campaignService) appendChanged(ctx context.Context, view domain.CampaignView) error {
	tenantID, err := tenantctx.RequireTenant(ctx)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(contract.CampaignChanged{TenantID: tenantID, CampaignID: view.Campaign.ID, Version: view.Campaign.Version})
	if err != nil {
		return fmt.Errorf("encode campaign schedule signal: %w", err)
	}
	eventID, err := service.identity()
	if err != nil {
		return err
	}
	return service.outbox.Append(ctx, eventing.Event{
		ID: eventID, Type: contract.EventCampaignChanged, AggregateType: contract.CampaignAggregateType,
		AggregateID: view.Campaign.ID, AggregateVersion: view.Campaign.Version, Payload: payload, OccurredAt: service.now().UTC(),
	})
}

func (service *campaignService) appendInteractionRecorded(ctx context.Context, campaignID uuid.UUID) error {
	tenantID, err := tenantctx.RequireTenant(ctx)
	if err != nil {
		return err
	}
	eventID, err := service.identity()
	if err != nil {
		return err
	}
	payload, err := json.Marshal(contract.CampaignInteractionRecorded{
		TenantID: tenantID, CampaignID: campaignID,
	})
	if err != nil {
		return fmt.Errorf("encode campaign interaction event: %w", err)
	}
	return service.outbox.Append(ctx, eventing.Event{
		ID: eventID, TenantID: tenantID, Type: contract.EventCampaignInteractionRecorded,
		AggregateType: contract.CampaignInteractionAggregateType,
		AggregateID:   eventID, AggregateVersion: 1,
		Payload: payload, OccurredAt: service.now().UTC(),
	})
}

func (service *campaignService) appendAudit(
	ctx context.Context, actorID uuid.UUID, action string, view domain.CampaignView, before map[string]any,
) error {
	sessionID, ok := authctx.SessionID(ctx)
	if !ok {
		return ports.ErrInvalidRequest
	}
	actor, session := actorID, sessionID
	auditID, err := service.identity()
	if err != nil {
		return err
	}
	_, err = service.audit.Append(ctx, audit.Entry{
		ID: auditID, ActorUserID: &actor, ActorSessionID: &session,
		Action: action, Resource: contract.CampaignAggregateType, ResourceID: view.Campaign.ID.String(),
		Before: before, After: map[string]any{"status": view.Campaign.Status, "version": view.Campaign.Version},
	})
	return err
}

func validCampaignRequest(title, body, category string, actionPath *string, audience contract.CampaignAudienceRequest) bool {
	if !contract.ValidCampaignTitle(title) || !contract.ValidCampaignBody(body) ||
		!contract.ValidCategory(category) || (actionPath != nil && contract.ValidateActionPath(*actionPath) != nil) ||
		!contract.ValidCampaignAudience(audience.Kind) {
		return false
	}
	if audience.Kind == contract.CampaignAudienceAll {
		return audience.ExperimentID == nil && audience.Cohort == nil && audience.CohortPercent == nil
	}
	return audience.ExperimentID != nil && *audience.ExperimentID != uuid.Nil &&
		audience.Cohort != nil && (*audience.Cohort == contract.CampaignCohortA || *audience.Cohort == contract.CampaignCohortB) &&
		audience.CohortPercent != nil && *audience.CohortPercent >= 1 && *audience.CohortPercent <= 99
}

func campaignResponse(view domain.CampaignView) *contract.CampaignResponse {
	version := view.Version
	return &contract.CampaignResponse{
		ID: view.Campaign.ID,
		CurrentVersion: contract.CampaignVersionResponse{
			ID: version.ID, Number: version.Number, Title: version.Title,
			BodyMarkdown: version.BodyMarkdown, SanitizedHTML: version.SanitizedHTML, Category: version.Category,
			ActionPath: cloneCampaignString(version.ActionPath), AudienceKind: version.AudienceKind,
			ExperimentID: cloneCampaignUUID(version.ExperimentID), Cohort: cloneCampaignInt8(version.Cohort),
			CohortPercent: cloneCampaignInt8(version.CohortPercent), AuthorID: version.AuthorID, CreatedAt: version.CreatedAt.UTC(),
		},
		Status: view.Campaign.Status, Version: view.Campaign.Version,
		ScheduledFor: cloneCampaignTime(view.Campaign.ScheduledFor), PublishedAt: cloneCampaignTime(view.Campaign.PublishedAt),
		Stats:     contract.CampaignStatsResponse{Viewers: view.Stats.ViewerCount, Clickers: view.Stats.ClickerCount},
		CreatedBy: view.Campaign.CreatedBy, CreatedAt: view.Campaign.CreatedAt.UTC(), UpdatedAt: view.Campaign.UpdatedAt.UTC(),
	}
}

func (service *campaignService) identity() (uuid.UUID, error) {
	id, err := service.newID()
	if err != nil || id == uuid.Nil {
		return uuid.Nil, errors.Join(ports.ErrInvalidRequest, err)
	}
	return id, nil
}

func campaignError(err error) error {
	if err == nil {
		return nil
	}
	var applicationError *apperr.AppError
	if errors.As(err, &applicationError) {
		return err
	}
	switch {
	case errors.Is(err, ports.ErrInvalidRequest), errors.Is(err, ports.ErrInvalidCursor), errors.Is(err, contract.ErrInvalidCampaign):
		return apperr.New(apperr.CodeBadRequest, "invalid notification campaign request", err)
	case errors.Is(err, ports.ErrCampaignNotFound):
		return apperr.New(apperr.CodeNotFound, "notification campaign not found", err)
	case errors.Is(err, ports.ErrCampaignConflict), errors.Is(err, ports.ErrCampaignState):
		return apperr.New(apperr.CodeConflict, "notification campaign changed; reload and retry", err)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	default:
		return apperr.New(apperr.CodeDatabaseError, "notification campaign service unavailable", err)
	}
}

func MapCampaignError(err error) error { return campaignError(err) }

func cloneCampaignUUID(value *uuid.UUID) *uuid.UUID {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func cloneCampaignInt8(value *int8) *int8 {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func cloneCampaignString(value *string) *string {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func cloneCampaignTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copy := value.UTC()
	return &copy
}
