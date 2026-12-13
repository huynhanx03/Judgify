package http

type createLevelRequest struct {
	NameKey        string `json:"name_key" validate:"required,min=1,max=100"`
	MinExp         int64  `json:"min_exp" validate:"min=0"`
	DescriptionKey string `json:"description_key" validate:"omitempty,max=100"`
}

type updateLevelRequest struct {
	ID     string `uri:"id" validate:"required,uuid"`
	MinExp *int64 `json:"min_exp" validate:"omitempty,min=0"`
}

type levelIDRequest struct {
	ID string `uri:"id" validate:"required,uuid"`
}

type levelResponse struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	NameKey        string `json:"name_key"`
	MinExp         int64  `json:"min_exp"`
	Description    string `json:"description,omitempty"`
	DescriptionKey string `json:"description_key,omitempty"`
}
