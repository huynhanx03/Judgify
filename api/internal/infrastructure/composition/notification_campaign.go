package composition

import (
	internalent "github.com/huynhanx03/judgify/internal/ent"
	identitydb "github.com/huynhanx03/judgify/internal/identity/adapters/driven/db"
	notificationdb "github.com/huynhanx03/judgify/internal/notification/adapters/driven/db"
	notificationhttp "github.com/huynhanx03/judgify/internal/notification/adapters/driver/http"
	service "github.com/huynhanx03/judgify/internal/notification/usecase"
	"github.com/huynhanx03/judgify/internal/platform/audit"
	"github.com/huynhanx03/judgify/internal/platform/contentrender"
	"github.com/huynhanx03/judgify/internal/platform/eventing"
	"github.com/huynhanx03/judgify/internal/ports"
)

type CampaignContainer struct {
	Handler    *notificationhttp.CampaignHandler
	Repository ports.CampaignRepository
	Service    ports.CampaignService
	Audience   ports.CampaignAudienceParticipant
}

func NewCampaignContainer(
	client *internalent.EntClient,
) (*CampaignContainer, error) {
	if client == nil {
		return nil, ports.ErrInvalidRequest
	}
	repository, err := notificationdb.NewCampaignRepository(client)
	if err != nil {
		return nil, err
	}
	audience, err := identitydb.NewCampaignAudienceRepository(client)
	if err != nil {
		return nil, err
	}
	transactions := client.UnitOfWork()
	content, err := contentrender.NewEntRepository(client.Client())
	if err != nil {
		return nil, err
	}
	renderer, err := contentrender.NewRenderer()
	if err != nil {
		return nil, err
	}
	campaignService, err := service.NewCampaignService(service.CampaignDependencies{
		Repository: repository, Transactions: transactions, Content: content,
		Renderer: renderer, Audit: audit.NewRepository(), Outbox: eventing.NewOutbox(),
	})
	if err != nil {
		return nil, err
	}
	handler, err := notificationhttp.NewCampaignHandler(campaignService)
	if err != nil {
		return nil, err
	}
	return &CampaignContainer{Handler: handler, Repository: repository, Service: campaignService, Audience: audience}, nil
}
