package domain

import "time"

// ReservationRow is one stock lock document shown in the reservation ledger.
type ReservationRow struct {
	ID              string     `json:"id"`
	ItemType        string     `json:"item_type"`
	ProductID       *int       `json:"product_id"`
	IngredientID    *int       `json:"ingredient_id"`
	ItemCode        string     `json:"item_code"`
	ItemName        string     `json:"item_name"`
	OutletID        int        `json:"outlet_id"`
	OutletName      string     `json:"outlet_name"`
	BatchID         *string    `json:"batch_id"`
	BatchNumber     *string    `json:"batch_number"`
	Quantity        float64    `json:"quantity"`
	ReservationType string     `json:"reservation_type"`
	SourceType      string     `json:"source_type"`
	SourceID        *string    `json:"source_id"`
	ReferenceNumber *string    `json:"reference_number"`
	ExpiresAt       *time.Time `json:"expires_at"`
	Status          string     `json:"status"`
	Notes           *string    `json:"notes"`
	CreatedByUserID string     `json:"created_by_user_id"`
	CreatedByName   *string    `json:"created_by_name"`
	CreatedAt       time.Time  `json:"created_at"`
	SecondsLeft     *int64     `json:"seconds_left"`
}

type ReservationCreateRequest struct {
	ItemType        string  `json:"item_type" validate:"required,oneof=PRODUCT INGREDIENT"`
	ProductID       *int    `json:"product_id" validate:"omitempty,gt=0"`
	IngredientID    *int    `json:"ingredient_id" validate:"omitempty,gt=0"`
	OutletID        *int    `json:"outlet_id" validate:"omitempty,gt=0"`
	BatchID         *string `json:"batch_id"`
	Quantity        float64 `json:"quantity" validate:"required,gt=0"`
	ReservationType string  `json:"reservation_type" validate:"required,oneof=ORDER HOLD PRE_ORDER TRANSFER TREATMENT"`
	SourceType      string  `json:"source_type" validate:"required,oneof=PENDING_TX FULFILLMENT TRANSFER TREATMENT MANUAL"`
	SourceID        *string `json:"source_id"`
	ReferenceNumber *string `json:"reference_number"`
	ExpiresAt       *string `json:"expires_at"`
	Notes           *string `json:"notes"`
}

type ReservationFilter struct {
	Search       string `query:"search"`
	OutletID     *int   `query:"outlet_id"`
	ItemType     string `query:"item_type"`
	Status       string `query:"status"`
	ProductID    *int   `query:"product_id"`
	IngredientID *int   `query:"ingredient_id"`
	Page         int    `query:"page"`
	Limit        int    `query:"limit"`
}

// --- Transfer Antar-Cabang ---------------------------------------------------
