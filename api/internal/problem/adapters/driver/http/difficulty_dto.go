package http

// CreateDifficultyRequest is the HTTP payload for creating a difficulty.
type CreateDifficultyRequest struct {
	NameKey        string `json:"name_key" validate:"required,min=1,max=100"`
	Level          int    `json:"level" validate:"required,min=1"`
	ExpReward      int64  `json:"exp_reward" validate:"omitempty,min=0"`
	DescriptionKey string `json:"description_key" validate:"omitempty,max=100"`
}

// UpdateDifficultyRequest is the HTTP payload for updating a difficulty.
type UpdateDifficultyRequest struct {
	ID        string `json:"-" uri:"id" validate:"required,uuid"`
	Level     *int   `json:"level" validate:"omitempty,min=1"`
	ExpReward *int64 `json:"exp_reward" validate:"omitempty,min=0"`
}

type difficultyIDRequest struct {
	ID string `uri:"id" validate:"required,uuid"`
}

// DifficultyResponse is the HTTP representation of a difficulty.
type DifficultyResponse struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	NameKey        string `json:"name_key"`
	Level          int    `json:"level"`
	ExpReward      int64  `json:"exp_reward"`
	Description    string `json:"description,omitempty"`
	DescriptionKey string `json:"description_key,omitempty"`
	Version        int64  `json:"version"`
}
