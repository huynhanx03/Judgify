package http

import (
	"context"

	"github.com/huynhanx03/go-common/pkg/common/http/handler"
	d "github.com/huynhanx03/go-common/pkg/dto"

	"github.com/huynhanx03/judgify/internal/localization"
	"github.com/huynhanx03/judgify/internal/ports"
)

// RarityHandler defines the rarity HTTP handler interface.
type RarityHandler interface {
	Find(context.Context, *d.QueryOptions) (*d.Paginated[*rarityResponse], error)
	FindAll(context.Context) ([]*rarityResponse, error)
	Get(context.Context, *rarityIDRequest) (*rarityResponse, error)
	Create(context.Context, *createRarityRequest) (*rarityResponse, error)
	Update(context.Context, *updateRarityRequest) (*rarityResponse, error)
	Delete(context.Context, *rarityIDRequest) (*rarityResponse, error)
}

type rarityHandler struct {
	handler.BaseHandler
	rarityService ports.RarityService
	translator    localization.SeedTranslator
}

func NewRarityHandler(svc ports.RarityService, translators ...localization.SeedTranslator) RarityHandler {
	var translator localization.SeedTranslator
	if len(translators) != 0 {
		translator = translators[0]
	}
	return &rarityHandler{rarityService: svc, translator: translator}
}

func (h *rarityHandler) Find(ctx context.Context, req *d.QueryOptions) (*d.Paginated[*rarityResponse], error) {
	result, err := h.rarityService.Find(ctx, req)
	if err != nil {
		return nil, err
	}
	page := toRarityPage(result)
	if page != nil && page.Records != nil {
		for _, response := range *page.Records {
			h.localize(ctx, response)
		}
	}
	return page, nil
}

func (h *rarityHandler) FindAll(ctx context.Context) ([]*rarityResponse, error) {
	result, err := h.rarityService.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	responses := toRarityResponses(result)
	for _, response := range responses {
		h.localize(ctx, response)
	}
	return responses, nil
}

func (h *rarityHandler) Get(ctx context.Context, req *rarityIDRequest) (*rarityResponse, error) {
	id, err := toRarityID(req)
	if err != nil {
		return nil, err
	}
	result, err := h.rarityService.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	response := toRarityResponse(result)
	h.localize(ctx, response)
	return response, nil
}

func (h *rarityHandler) Create(ctx context.Context, req *createRarityRequest) (*rarityResponse, error) {
	result, err := h.rarityService.Create(ctx, toCreateRarityCommand(req))
	if err != nil {
		return nil, err
	}
	response := toRarityResponse(result)
	h.localize(ctx, response)
	return response, nil
}

func (h *rarityHandler) Update(ctx context.Context, req *updateRarityRequest) (*rarityResponse, error) {
	id, command, err := toUpdateRarityCommand(req)
	if err != nil {
		return nil, err
	}
	result, err := h.rarityService.Update(ctx, id, command)
	if err != nil {
		return nil, err
	}
	response := toRarityResponse(result)
	h.localize(ctx, response)
	return response, nil
}

func (h *rarityHandler) Delete(ctx context.Context, req *rarityIDRequest) (*rarityResponse, error) {
	id, err := toRarityID(req)
	if err != nil {
		return nil, err
	}
	return nil, h.rarityService.Delete(ctx, id)
}

func (h *rarityHandler) localize(ctx context.Context, response *rarityResponse) {
	if response == nil {
		return
	}
	response.Name, response.Description = localizeCatalog(ctx, h.translator, "rarity", response.Name, response.Description)
}
