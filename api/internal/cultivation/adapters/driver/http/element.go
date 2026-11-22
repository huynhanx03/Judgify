package http

import (
	"context"

	"github.com/huynhanx03/go-common/pkg/common/http/handler"
	d "github.com/huynhanx03/go-common/pkg/dto"
	"github.com/huynhanx03/judgify/internal/localization"
	"github.com/huynhanx03/judgify/internal/ports"
)

// ElementHandler defines the element HTTP handler interface.
type ElementHandler interface {
	Find(ctx context.Context, req *d.QueryOptions) (*d.Paginated[*elementResponse], error)
	FindAll(ctx context.Context) ([]*elementResponse, error)
	Get(ctx context.Context, req *elementIDRequest) (*elementResponse, error)
	Create(ctx context.Context, req *createElementRequest) (*elementResponse, error)
	Update(ctx context.Context, req *updateElementRequest) (*elementResponse, error)
	Delete(ctx context.Context, req *elementIDRequest) (*elementResponse, error)
}

type elementHandler struct {
	handler.BaseHandler
	elementService ports.ElementService
	translator     localization.SeedTranslator
}

func NewElementHandler(svc ports.ElementService, translators ...localization.SeedTranslator) ElementHandler {
	var translator localization.SeedTranslator
	if len(translators) != 0 {
		translator = translators[0]
	}
	return &elementHandler{elementService: svc, translator: translator}
}

func (h *elementHandler) Find(ctx context.Context, req *d.QueryOptions) (*d.Paginated[*elementResponse], error) {
	result, err := h.elementService.Find(ctx, req)
	page := toElementPage(result)
	if page != nil && page.Records != nil {
		for _, response := range *page.Records {
			h.localize(ctx, response)
		}
	}
	return page, err
}

func (h *elementHandler) FindAll(ctx context.Context) ([]*elementResponse, error) {
	result, err := h.elementService.FindAll(ctx)
	responses := toElementResponses(result)
	for _, response := range responses {
		h.localize(ctx, response)
	}
	return responses, err
}

func (h *elementHandler) Get(ctx context.Context, req *elementIDRequest) (*elementResponse, error) {
	id, err := toElementID(req)
	if err != nil {
		return nil, err
	}
	result, err := h.elementService.Get(ctx, id)
	response := toElementResponse(result)
	h.localize(ctx, response)
	return response, err
}

func (h *elementHandler) Create(ctx context.Context, req *createElementRequest) (*elementResponse, error) {
	result, err := h.elementService.Create(ctx, toCreateElementCommand(req))
	response := toElementResponse(result)
	h.localize(ctx, response)
	return response, err
}

func (h *elementHandler) Update(ctx context.Context, req *updateElementRequest) (*elementResponse, error) {
	id, command, err := toUpdateElementCommand(req)
	if err != nil {
		return nil, err
	}
	result, err := h.elementService.Update(ctx, id, command)
	response := toElementResponse(result)
	h.localize(ctx, response)
	return response, err
}

func (h *elementHandler) Delete(ctx context.Context, req *elementIDRequest) (*elementResponse, error) {
	id, err := toElementID(req)
	if err != nil {
		return nil, err
	}
	return nil, h.elementService.Delete(ctx, id)
}

func (h *elementHandler) localize(ctx context.Context, response *elementResponse) {
	if response == nil {
		return
	}
	response.Name, response.Description = localizeCatalog(
		ctx, h.translator, "element", response.Name, response.Description,
	)
}
