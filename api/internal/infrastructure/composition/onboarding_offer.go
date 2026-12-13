package composition

import (
	cultivationcontract "github.com/huynhanx03/judgify/internal/cultivation/contract"
	identityhttp "github.com/huynhanx03/judgify/internal/identity/adapters/driver/http"
)

func toOnboardingTraitOfferResponse(offer *cultivationcontract.TraitOfferResponse) *identityhttp.OnboardingTraitOfferResponse {
	result := &identityhttp.OnboardingTraitOfferResponse{
		ID: offer.ID, Sequence: offer.Sequence, CatalogRevisionID: offer.CatalogRevisionID,
		CatalogChecksum: offer.CatalogChecksum, AlgorithmVersion: offer.AlgorithmVersion,
		OfferChecksum: offer.OfferChecksum, RemainingOffers: offer.RemainingOffers,
		ExpiresAt: offer.ExpiresAt, ServerTime: offer.ServerTime,
	}
	result.RootBone = toOnboardingTraitResponse(offer.RootBone)
	result.Talents = make([]*identityhttp.OnboardingTraitResponse, len(offer.Talents))
	for index, talent := range offer.Talents {
		result.Talents[index] = toOnboardingTraitResponse(talent)
	}
	return result
}

func toOnboardingTraitResponse(trait *cultivationcontract.TraitOfferTraitResponse) *identityhttp.OnboardingTraitResponse {
	if trait == nil {
		return nil
	}
	return &identityhttp.OnboardingTraitResponse{
		ID: trait.ID, Revision: trait.Revision, Type: trait.Type, Name: trait.Name,
		Description: trait.Description, RarityID: trait.RarityID, RarityCode: trait.RarityCode,
		RarityName: trait.RarityName,
	}
}
