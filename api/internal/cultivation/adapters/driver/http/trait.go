package http

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/common/http/handler"
	d "github.com/huynhanx03/go-common/pkg/dto"

	"github.com/huynhanx03/judgify/internal/localization"
	"github.com/huynhanx03/judgify/internal/ports"
)

// TraitHandler defines the trait HTTP handler interface.
type TraitHandler interface {
	Find(ctx context.Context, req *d.QueryOptions) (*d.Paginated[*traitResponse], error)
	FindAll(ctx context.Context) ([]*traitResponse, error)
	Get(ctx context.Context, req *traitIDRequest) (*traitResponse, error)
	Create(ctx context.Context, req *createTraitRequest) (*traitResponse, error)
	Update(ctx context.Context, req *updateTraitRequest) (*traitResponse, error)
	Delete(ctx context.Context, req *deleteTraitRequest) (*traitResponse, error)
}

type traitHandler struct {
	handler.BaseHandler
	traitService ports.TraitService
	translator   localization.SeedTranslator
}

func NewTraitHandler(svc ports.TraitService, translators ...localization.SeedTranslator) TraitHandler {
	var translator localization.SeedTranslator
	if len(translators) != 0 {
		translator = translators[0]
	}
	return &traitHandler{traitService: svc, translator: translator}
}

func (h *traitHandler) Find(ctx context.Context, req *d.QueryOptions) (*d.Paginated[*traitResponse], error) {
	result, err := h.traitService.Find(ctx, req)
	if err != nil {
		return nil, err
	}
	page := toTraitPage(result)
	if page != nil && page.Records != nil {
		for _, response := range *page.Records {
			h.localize(ctx, response)
		}
	}
	return page, nil
}

func (h *traitHandler) FindAll(ctx context.Context) ([]*traitResponse, error) {
	result, err := h.traitService.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	responses := toTraitResponses(result)
	for _, response := range responses {
		h.localize(ctx, response)
	}
	return responses, nil
}

func (h *traitHandler) Get(ctx context.Context, req *traitIDRequest) (*traitResponse, error) {
	id, err := toTraitID(req)
	if err != nil {
		return nil, err
	}
	result, err := h.traitService.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	response := toTraitResponse(result)
	h.localize(ctx, response)
	return response, nil
}

func (h *traitHandler) Create(ctx context.Context, req *createTraitRequest) (*traitResponse, error) {
	command, err := toCreateTraitCommand(req)
	if err != nil {
		return nil, err
	}
	result, err := h.traitService.Create(ctx, command)
	if err != nil {
		return nil, err
	}
	response := toTraitResponse(result)
	h.localize(ctx, response)
	return response, nil
}

func (h *traitHandler) Update(ctx context.Context, req *updateTraitRequest) (*traitResponse, error) {
	id, command, err := toUpdateTraitCommand(req)
	if err != nil {
		return nil, err
	}
	result, err := h.traitService.Update(ctx, id, command)
	if err != nil {
		return nil, err
	}
	response := toTraitResponse(result)
	h.localize(ctx, response)
	return response, nil
}

func (h *traitHandler) Delete(ctx context.Context, req *deleteTraitRequest) (*traitResponse, error) {
	id, err := uuid.Parse(req.ID)
	if err != nil {
		return nil, fmt.Errorf("parse trait id: %w", err)
	}
	return nil, h.traitService.Delete(ctx, id, req.ExpectedVersion, req.Reason)
}

func (h *traitHandler) localize(ctx context.Context, response *traitResponse) {
	if response == nil {
		return
	}
	response.Name, response.Description = localizeCatalog(ctx, h.translator, "trait", response.Name, response.Description)
	if response.Rarity != nil {
		response.Rarity.Name = localization.LocalizeSeed(ctx, h.translator, "rarity", response.Rarity.Name)
	}
}
