package contract

import "github.com/google/uuid"

// CampaignChanged is the transactional outbox payload consumed by the stable
// Temporal workflow for one campaign.
type CampaignChanged struct {
	TenantID   uuid.UUID `json:"tenant_id"`
	CampaignID uuid.UUID `json:"campaign_id"`
	Version    int64     `json:"version"`
}

func (event CampaignChanged) Validate() error {
	if event.TenantID == uuid.Nil || event.CampaignID == uuid.Nil || event.Version < 1 {
		return ErrInvalidCampaign
	}
	return nil
}

// CampaignInteractionRecorded requests a rebuildable stats projection refresh.
type CampaignInteractionRecorded struct {
	TenantID   uuid.UUID `json:"tenant_id"`
	CampaignID uuid.UUID `json:"campaign_id"`
}

func (event CampaignInteractionRecorded) Validate() error {
	if event.TenantID == uuid.Nil || event.CampaignID == uuid.Nil {
		return ErrInvalidCampaign
	}
	return nil
}
