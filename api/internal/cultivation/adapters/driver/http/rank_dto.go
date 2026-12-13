package http

type createRankRequest struct {
	NameKey        string `json:"name_key" validate:"required,min=1,max=100"`
	MinRating      int    `json:"min_rating" validate:"min=0"`
	DescriptionKey string `json:"description_key" validate:"omitempty,max=100"`
}

type updateRankRequest struct {
	ID        string `uri:"id" validate:"required,uuid"`
	MinRating *int   `json:"min_rating" validate:"omitempty,min=0"`
}

type rankIDRequest struct {
	ID string `uri:"id" validate:"required,uuid"`
}

type rankResponse struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	NameKey        string `json:"name_key"`
	MinRating      int    `json:"min_rating"`
	Description    string `json:"description,omitempty"`
	DescriptionKey string `json:"description_key,omitempty"`
}
