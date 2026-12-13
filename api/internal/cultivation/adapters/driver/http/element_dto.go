package http

type createElementRequest struct {
	NameKey        string `json:"name_key" validate:"required,min=1,max=100"`
	Code           string `json:"code" validate:"required,min=1,max=20"`
	DescriptionKey string `json:"description_key" validate:"omitempty,max=100"`
}

type updateElementRequest struct {
	ID   string  `uri:"id" validate:"required,uuid"`
	Code *string `json:"code" validate:"omitempty,min=1,max=20"`
}

type elementIDRequest struct {
	ID string `uri:"id" validate:"required,uuid"`
}

type elementResponse struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	NameKey        string `json:"name_key"`
	Code           string `json:"code"`
	Description    string `json:"description,omitempty"`
	DescriptionKey string `json:"description_key,omitempty"`
	Version        int64  `json:"version"`
}
