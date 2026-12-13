package http

type rewardProfileTraitResponse struct {
	TraitID        string                      `json:"trait_id"`
	TraitCode      string                      `json:"trait_code"`
	TraitType      string                      `json:"trait_type"`
	TraitName      string                      `json:"trait_name"`
	Description    string                      `json:"description,omitempty"`
	RarityCode     string                      `json:"rarity_code"`
	RarityName     string                      `json:"rarity_name"`
	Slot           string                      `json:"slot"`
	SlotOrder      int                         `json:"slot_order"`
	EffectRevision traitEffectRevisionResponse `json:"effect_revision"`
}

type rewardProfileResponse struct {
	Traits []rewardProfileTraitResponse `json:"traits"`
}
