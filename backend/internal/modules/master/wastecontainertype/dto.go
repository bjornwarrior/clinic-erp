package wastecontainertype

import "time"

type WasteContainerType struct {
	ID          int       `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type CreateWasteContainerTypeRequest struct {
	Code        string `json:"code" validate:"required,max=40"`
	Name        string `json:"name" validate:"required,max=120"`
	Description string `json:"description" validate:"max=1000"`
	IsActive    bool   `json:"is_active" validate:"omitempty"`
}

type UpdateWasteContainerTypeRequest struct {
	Code        string `json:"code" validate:"required,max=40"`
	Name        string `json:"name" validate:"required,max=120"`
	Description string `json:"description" validate:"max=1000"`
	IsActive    bool   `json:"is_active" validate:"omitempty"`
}

type ListWasteContainerTypeFilter struct {
	Search    string `query:"search"`
	Page      int    `query:"page"`
	Limit     int    `query:"limit"`
	SortBy    string `query:"sort_by"`
	SortOrder string `query:"sort_order"`
	IsActive  *bool  `query:"is_active"`
}

type ListWasteContainerTypeResponse struct {
	Items []WasteContainerType `json:"items"`
	Total int64                `json:"total"`
	Page  int                  `json:"page"`
	Limit int                  `json:"limit"`
}
