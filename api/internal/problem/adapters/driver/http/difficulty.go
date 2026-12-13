package http

import (
	"context"

	"github.com/huynhanx03/go-common/pkg/common/http/handler"
	d "github.com/huynhanx03/go-common/pkg/dto"

	"github.com/huynhanx03/judgify/internal/localization"
	"github.com/huynhanx03/judgify/internal/ports"
)

// DifficultyHandler defines the difficulty HTTP handler interface.
type DifficultyHandler interface {
	Find(ctx context.Context, req *d.QueryOptions) (*d.Paginated[*DifficultyResponse], error)
	FindAll(ctx context.Context) ([]*DifficultyResponse, error)
	Get(ctx context.Context, req *difficultyIDRequest) (*DifficultyResponse, error)
	Create(ctx context.Context, req *CreateDifficultyRequest) (*DifficultyResponse, error)
	Update(ctx context.Context, req *UpdateDifficultyRequest) (*DifficultyResponse, error)
	Delete(ctx context.Context, req *difficultyIDRequest) (*DifficultyResponse, error)
}

type difficultyHandler struct {
	handler.BaseHandler
	difficultyService ports.DifficultyService
	translator        localization.SeedTranslator
}

// NewDifficultyHandler creates a new DifficultyHandler instance.
func NewDifficultyHandler(difficultyService ports.DifficultyService, translators ...localization.SeedTranslator) DifficultyHandler {
	var translator localization.SeedTranslator
	if len(translators) != 0 {
		translator = translators[0]
	}
	return &difficultyHandler{difficultyService: difficultyService, translator: translator}
}

func (h *difficultyHandler) Find(ctx context.Context, req *d.QueryOptions) (*d.Paginated[*DifficultyResponse], error) {
	results, err := h.difficultyService.Find(ctx, req)
	if err != nil {
		return nil, err
	}
	responses := d.MapPaginated(results, toDifficultyResponse)
	if responses != nil && responses.Records != nil {
		for _, response := range *responses.Records {
			localizeDifficulty(ctx, h.translator, response)
		}
	}
	if responses.Records == nil || *responses.Records == nil {
		empty := []*DifficultyResponse{}
		responses.Records = &empty
	}
	return responses, nil
}

func (h *difficultyHandler) FindAll(ctx context.Context) ([]*DifficultyResponse, error) {
	results, err := h.difficultyService.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	responses := make([]*DifficultyResponse, len(results))
	for i, result := range results {
		responses[i] = toDifficultyResponse(result)
		localizeDifficulty(ctx, h.translator, responses[i])
	}
	return responses, nil
}

func (h *difficultyHandler) Get(ctx context.Context, req *difficultyIDRequest) (*DifficultyResponse, error) {
	id, err := toDifficultyID(req)
	if err != nil {
		return nil, err
	}
	result, err := h.difficultyService.Get(ctx, id)
	response := toDifficultyResponse(result)
	localizeDifficulty(ctx, h.translator, response)
	return response, err
}

func (h *difficultyHandler) Create(ctx context.Context, req *CreateDifficultyRequest) (*DifficultyResponse, error) {
	command := toCreateDifficultyCommand(req)
	result, err := h.difficultyService.Create(ctx, &command)
	response := toDifficultyResponse(result)
	localizeDifficulty(ctx, h.translator, response)
	return response, err
}

func (h *difficultyHandler) Update(ctx context.Context, req *UpdateDifficultyRequest) (*DifficultyResponse, error) {
	id, command, err := toUpdateDifficultyCommand(req)
	if err != nil {
		return nil, err
	}
	result, err := h.difficultyService.Update(ctx, id, &command)
	response := toDifficultyResponse(result)
	localizeDifficulty(ctx, h.translator, response)
	return response, err
}

func (h *difficultyHandler) Delete(ctx context.Context, req *difficultyIDRequest) (*DifficultyResponse, error) {
	id, err := toDifficultyID(req)
	if err != nil {
		return nil, err
	}
	return nil, h.difficultyService.Delete(ctx, id)
}
