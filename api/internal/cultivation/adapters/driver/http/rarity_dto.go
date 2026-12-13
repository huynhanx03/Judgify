package http

type createRarityRequest struct {
	NameKey        string `json:"name_key" validate:"required,min=1,max=100"`
	Code           string `json:"code" validate:"required,min=1,max=20"`
	Weight         int    `json:"weight" validate:"omitempty,min=1"`
	DescriptionKey string `json:"description_key" validate:"omitempty,max=100"`
}

type updateRarityRequest struct {
	ID     string  `uri:"id" validate:"required,uuid"`
	Code   *string `json:"code" validate:"omitempty,min=1,max=20"`
	Weight *int    `json:"weight" validate:"omitempty,min=1"`
}

type rarityIDRequest struct {
	ID string `uri:"id" validate:"required,uuid"`
}

type rarityResponse struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	NameKey        string `json:"name_key"`
	Code           string `json:"code"`
	Weight         int    `json:"weight"`
	Description    string `json:"description,omitempty"`
	DescriptionKey string `json:"description_key,omitempty"`
}
