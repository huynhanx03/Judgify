package http

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/huynhanx03/judgify/internal/authctx"
	"github.com/huynhanx03/judgify/internal/localization"
	"github.com/huynhanx03/judgify/internal/material/contract"
	"github.com/huynhanx03/judgify/internal/material/domain"
	"github.com/huynhanx03/judgify/internal/ports"
)

var errInvalidMaterialRequest = errors.New("invalid material request")

type MaterialHandler interface {
	FindForPublic(context.Context, *materialSearchRequest) (*materialSearchResponse, error)
	FindForAdmin(context.Context, *adminMaterialSearchRequest) (*materialSearchResponse, error)
	GetPublic(context.Context, *materialIDRequest) (*MaterialResponse, error)
	GetAdmin(context.Context, *materialIDRequest) (*MaterialResponse, error)
	Related(context.Context, *relatedMaterialRequest) ([]*MaterialResponse, error)
	Create(context.Context, *createMaterialRequest) (*MaterialResponse, error)
	Save(context.Context, *saveMaterialRequest) (*MaterialResponse, error)
	Archive(context.Context, *materialStatusRequest) (*materialMutationReceipt, error)
	Restore(context.Context, *materialStatusRequest) (*materialMutationReceipt, error)
	Rollback(context.Context, *rollbackMaterialRequest) (*materialMutationReceipt, error)
	FindVersions(context.Context, *materialVersionListRequest) (*materialVersionPage, error)
	GetVersion(context.Context, *materialVersionRequest) (*materialVersionResponse, error)
	RecordView(context.Context, *materialIDRequest) (*recordMaterialViewResponse, error)
}

type materialHandler struct {
	editor     ports.MaterialEditorService
	query      ports.MaterialQueryService
	views      ports.MaterialViewService
	translator localization.SeedTranslator
}

func NewMaterialHandler(
	editor ports.MaterialEditorService,
	query ports.MaterialQueryService,
	views ports.MaterialViewService,
	translators ...localization.SeedTranslator,
) MaterialHandler {
	var translator localization.SeedTranslator
	if len(translators) != 0 {
		translator = translators[0]
	}
	return &materialHandler{editor: editor, query: query, views: views, translator: translator}
}

func (handler *materialHandler) FindForPublic(ctx context.Context, request *materialSearchRequest) (*materialSearchResponse, error) {
	query, err := searchQuery(request)
	if err != nil {
		return nil, err
	}
	query.Authenticated = authenticated(ctx)
	page, err := handler.query.FindForPublic(ctx, query)
	if err != nil {
		return nil, err
	}
	return handler.localizePage(ctx, responsePage(page.Records, page.NextCursor)), nil
}

func (handler *materialHandler) FindForAdmin(ctx context.Context, request *adminMaterialSearchRequest) (*materialSearchResponse, error) {
	query, err := searchQuery(&materialSearchRequest{
		Text: request.Text, TagIDs: request.TagIDs, DifficultyID: request.DifficultyID,
		Cursor: request.Cursor, Limit: request.Limit,
	})
	if err != nil {
		return nil, err
	}
	if request.Status != nil {
		status := contract.MaterialStatus(*request.Status)
		query.Status = &status
	}
	page, err := handler.query.FindForAdmin(ctx, query)
	if err != nil {
		return nil, err
	}
	return handler.localizePage(ctx, responsePage(page.Records, page.NextCursor)), nil
}

func (handler *materialHandler) GetPublic(ctx context.Context, request *materialIDRequest) (*MaterialResponse, error) {
	id, err := parseID(request.ID)
	if err != nil {
		return nil, err
	}
	value, err := handler.query.GetPublic(ctx, id, authenticated(ctx))
	if err != nil {
		return nil, err
	}
	return handler.localize(ctx, mapMaterial(value)), nil
}

func (handler *materialHandler) GetAdmin(ctx context.Context, request *materialIDRequest) (*MaterialResponse, error) {
	id, err := parseID(request.ID)
	if err != nil {
		return nil, err
	}
	value, err := handler.query.GetAdmin(ctx, id)
	if err != nil {
		return nil, err
	}
	return handler.localize(ctx, mapMaterial(value)), nil
}

func (handler *materialHandler) Related(ctx context.Context, request *relatedMaterialRequest) ([]*MaterialResponse, error) {
	id, err := parseID(request.ID)
	if err != nil {
		return nil, err
	}
	values, err := handler.query.Related(ctx, id, authenticated(ctx), request.Limit)
	if err != nil {
		return nil, err
	}
	result := make([]*MaterialResponse, len(values))
	for index, value := range values {
		result[index] = handler.localize(ctx, mapMaterial(value))
	}
	return result, nil
}

func (handler *materialHandler) Create(ctx context.Context, request *createMaterialRequest) (*MaterialResponse, error) {
	commandID, err := materialCommandID(ctx)
	if err != nil {
		return nil, err
	}
	authorID, ok := authctx.UserID(ctx)
	if !ok || authorID == uuid.Nil {
		return nil, domain.ErrMaterialInvalidCommand
	}
	tags, err := parseIDs(request.TagIDs)
	if err != nil {
		return nil, err
	}
	difficultyID, err := parseID(request.DifficultyID)
	if err != nil {
		return nil, err
	}
	receipt, err := handler.editor.Create(ctx, ports.CreateMaterialCommand{
		CommandID: commandID, AuthorID: authorID, Title: request.Title,
		Description: request.Description, Content: []byte(request.Content),
		DifficultyID: difficultyID, TagIDs: tags,
		Visibility: domain.MaterialVisibility(request.Visibility),
	})
	if err != nil {
		return nil, err
	}
	value, err := handler.query.GetAdmin(ctx, receipt.MaterialID)
	if err != nil {
		return nil, err
	}
	return handler.localize(ctx, mapMaterial(value)), nil
}

func (handler *materialHandler) Save(ctx context.Context, request *saveMaterialRequest) (*MaterialResponse, error) {
	materialID, err := parseID(request.ID)
	if err != nil {
		return nil, err
	}
	commandID, err := materialCommandID(ctx)
	if err != nil {
		return nil, err
	}
	authorID, ok := authctx.UserID(ctx)
	if !ok || authorID == uuid.Nil {
		return nil, domain.ErrMaterialInvalidCommand
	}
	difficultyID, err := parseID(request.DifficultyID)
	if err != nil {
		return nil, err
	}
	tags, err := parseIDs(request.TagIDs)
	if err != nil {
		return nil, err
	}
	receipt, err := handler.editor.Save(ctx, ports.SaveMaterialCommand{
		CommandID: commandID, MaterialID: materialID, AuthorID: authorID,
		ExpectedVersion: request.ExpectedVersion, Title: request.Title,
		Description: request.Description, Content: []byte(request.Content),
		DifficultyID: difficultyID, TagIDs: tags,
		Visibility: domain.MaterialVisibility(request.Visibility),
	})
	if err != nil {
		return nil, err
	}
	value, err := handler.query.GetAdmin(ctx, receipt.MaterialID)
	if err != nil {
		return nil, err
	}
	return handler.localize(ctx, mapMaterial(value)), nil
}

func (handler *materialHandler) Archive(ctx context.Context, request *materialStatusRequest) (*materialMutationReceipt, error) {
	return handler.changeStatus(ctx, request, true)
}

func (handler *materialHandler) Restore(ctx context.Context, request *materialStatusRequest) (*materialMutationReceipt, error) {
	return handler.changeStatus(ctx, request, false)
}

func (handler *materialHandler) changeStatus(ctx context.Context, request *materialStatusRequest, archive bool) (*materialMutationReceipt, error) {
	materialID, err := parseID(request.ID)
	if err != nil {
		return nil, err
	}
	commandID, err := materialCommandID(ctx)
	if err != nil {
		return nil, err
	}
	actorID, ok := authctx.UserID(ctx)
	if !ok || actorID == uuid.Nil {
		return nil, domain.ErrMaterialInvalidCommand
	}
	command := ports.MaterialStatusCommand{
		CommandID: commandID, MaterialID: materialID,
		ActorID: actorID, ExpectedVersion: request.ExpectedVersion,
	}
	var receipt *contract.MaterialMutationReceipt
	if archive {
		receipt, err = handler.editor.Archive(ctx, command)
	} else {
		receipt, err = handler.editor.Restore(ctx, command)
	}
	return mapReceipt(receipt), err
}

func (handler *materialHandler) Rollback(ctx context.Context, request *rollbackMaterialRequest) (*materialMutationReceipt, error) {
	materialID, err := parseID(request.ID)
	if err != nil {
		return nil, err
	}
	versionID, err := parseID(request.VersionID)
	if err != nil {
		return nil, err
	}
	commandID, err := materialCommandID(ctx)
	if err != nil {
		return nil, err
	}
	actorID, ok := authctx.UserID(ctx)
	if !ok || actorID == uuid.Nil {
		return nil, domain.ErrMaterialInvalidCommand
	}
	receipt, err := handler.editor.Rollback(ctx, ports.RollbackMaterialCommand{
		CommandID: commandID, MaterialID: materialID, VersionID: versionID,
		ActorID: actorID, ExpectedVersion: request.ExpectedVersion,
	})
	return mapReceipt(receipt), err
}

func (handler *materialHandler) FindVersions(ctx context.Context, request *materialVersionListRequest) (*materialVersionPage, error) {
	materialID, err := parseID(request.ID)
	if err != nil {
		return nil, err
	}
	page, err := handler.query.FindVersions(ctx, materialID, request.Cursor, request.Limit)
	if err != nil {
		return nil, err
	}
	result := &materialVersionPage{NextCursor: page.NextCursor, Records: make([]*materialVersionResponse, len(page.Records))}
	for index, record := range page.Records {
		result.Records[index] = mapMaterialVersion(record)
	}
	return result, nil
}

func (handler *materialHandler) GetVersion(ctx context.Context, request *materialVersionRequest) (*materialVersionResponse, error) {
	materialID, err := parseID(request.ID)
	if err != nil {
		return nil, err
	}
	versionID, err := parseID(request.VersionID)
	if err != nil {
		return nil, err
	}
	value, err := handler.query.GetVersion(ctx, materialID, versionID)
	if err != nil {
		return nil, err
	}
	return mapMaterialVersion(value), nil
}

func (handler *materialHandler) RecordView(ctx context.Context, request *materialIDRequest) (*recordMaterialViewResponse, error) {
	id, err := parseID(request.ID)
	if err != nil {
		return nil, err
	}
	counted, err := handler.views.Record(ctx, id)
	return &recordMaterialViewResponse{Counted: counted}, err
}

func (handler *materialHandler) localizePage(ctx context.Context, response *materialSearchResponse) *materialSearchResponse {
	for _, item := range response.Records {
		handler.localize(ctx, item)
	}
	return response
}

func (handler *materialHandler) localize(ctx context.Context, response *MaterialResponse) *MaterialResponse {
	if response == nil {
		return nil
	}
	if response.Difficulty != nil {
		response.Difficulty.Name = localization.LocalizeSeed(ctx, handler.translator, "difficulty", response.Difficulty.Name)
		response.Difficulty.Description = localization.LocalizeSeed(ctx, handler.translator, "difficulty", response.Difficulty.Description)
	}
	for _, tag := range response.Tags {
		tag.Name = localization.LocalizeSeed(ctx, handler.translator, "tag", tag.Name)
		for _, element := range tag.Elements {
			element.Name = localization.LocalizeSeed(ctx, handler.translator, "element", element.Name)
		}
	}
	return response
}

func authenticated(ctx context.Context) bool {
	id, ok := authctx.UserID(ctx)
	return ok && id != uuid.Nil
}
