package composition

import (
	"fmt"

	internalent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/localization"
	materialdb "github.com/huynhanx03/judgify/internal/material/adapters/driven/db"
	materialhttp "github.com/huynhanx03/judgify/internal/material/adapters/driver/http"
	materialusecase "github.com/huynhanx03/judgify/internal/material/usecase"
	"github.com/huynhanx03/judgify/internal/platform/audit"
	"github.com/huynhanx03/judgify/internal/platform/contentrender"
	"github.com/huynhanx03/judgify/internal/platform/eventing"
	platformmutation "github.com/huynhanx03/judgify/internal/platform/mutation"
)

type MaterialContainer struct {
	MaterialHandlerGroup *materialhttp.MaterialHandlerGroup
}

func NewMaterialContainer(client *internalent.EntClient, translators ...localization.SeedTranslator) (*MaterialContainer, error) {
	repository, err := materialdb.NewProductionRepository(client)
	if err != nil {
		return nil, fmt.Errorf("initialize material repository: %w", err)
	}
	content, err := contentrender.NewEntRepository(client.Client())
	if err != nil {
		return nil, fmt.Errorf("initialize material content repository: %w", err)
	}
	renderer, err := contentrender.NewRenderer()
	if err != nil {
		return nil, fmt.Errorf("initialize material renderer: %w", err)
	}
	transactions := client.UnitOfWork()
	journal := platformmutation.NewJournal(transactions, audit.NewRepository(), eventing.NewOutbox())

	editor, err := materialusecase.NewEditorService(materialusecase.EditorDependencies{
		Repository: repository, Content: content, Renderer: renderer, Journal: journal,
	})
	if err != nil {
		return nil, fmt.Errorf("initialize material editor: %w", err)
	}
	query, err := materialusecase.NewSearchService(repository, content)
	if err != nil {
		return nil, fmt.Errorf("initialize material query service: %w", err)
	}
	views, err := materialusecase.NewViewService(materialusecase.ViewDependencies{Repository: repository})
	if err != nil {
		return nil, fmt.Errorf("initialize material view service: %w", err)
	}
	handlers := &materialhttp.MaterialHandlerGroup{
		MaterialHandler: materialhttp.NewMaterialHandler(editor, query, views, translators...),
	}
	return &MaterialContainer{MaterialHandlerGroup: handlers}, nil
}
