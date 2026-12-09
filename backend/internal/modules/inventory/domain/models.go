package domain

import "time"

// StockRow is the live balance of one SKU/ingredient at one outlet.
type StockRow struct {
	ID            string  `json:"id"`
	ItemType      string  `json:"item_type"`
	ProductID     *int    `json:"product_id"`
	IngredientID  *int    `json:"ingredient_id"`
	ItemCode      string  `json:"item_code"`
	ItemName      string  `json:"item_name"`
	OutletID      int     `json:"outlet_id"`
	OutletName    string  `json:"outlet_name"`
	LocationCode  string  `json:"location_code"`
	Quantity      float64 `json:"quantity"`
	ReservedQty   float64 `json:"reserved_quantity"`
	AvailableQty  float64 `json:"available_quantity"`
	ReorderPoint  float64 `json:"reorder_point"`
	MinStockAlert float64 `json:"min_stock_alert"`
	IsLowStock    bool    `json:"is_low_stock"`
	NearestExpiry *string `json:"nearest_expiry"`
	BatchCount    int     `json:"batch_count"`
}

// BatchRow is a batch together with its balance at a single outlet.
type BatchRow struct {
	ID               string  `json:"id"`
	ItemType         string  `json:"item_type"`
	ProductID        *int    `json:"product_id"`
	IngredientID     *int    `json:"ingredient_id"`
	ItemCode         string  `json:"item_code"`
	ItemName         string  `json:"item_name"`
	BatchNumber      string  `json:"batch_number"`
	SupplierID       *int    `json:"supplier_id"`
	SupplierName     *string `json:"supplier_name"`
	ManufacturedDate *string `json:"manufactured_date"`
	ExpiryDate       *string `json:"expiry_date"`
	InitialQuantity  float64 `json:"initial_quantity"`
	Quantity         float64 `json:"quantity"`
	OutletID         int     `json:"outlet_id"`
	OutletName       string  `json:"outlet_name"`
	IsActive         bool    `json:"is_active"`
	DaysToExpiry     *int    `json:"days_to_expiry"`
	ExpiryStatus     string  `json:"expiry_status"`
}

// MovementDetail is one line/batch inside a stock movement.
type MovementDetail struct {
	ID           string   `json:"id"`
	ItemType     string   `json:"item_type"`
	ProductID    *int     `json:"product_id"`
	IngredientID *int     `json:"ingredient_id"`
	ItemCode     string   `json:"item_code"`
	ItemName     string   `json:"item_name"`
	Quantity     float64  `json:"quantity"`
	UnitCost     *float64 `json:"unit_cost"`
	BatchID      *string  `json:"batch_id"`
	BatchNumber  *string  `json:"batch_number"`
	ExpiryDate   *string  `json:"expiry_date"`
}

// MovementRow is the stock-card ledger header with its details.
type MovementRow struct {
	ID                 string           `json:"id"`
	MovementNumber     string           `json:"movement_number"`
	IdempotencyKey     *string          `json:"idempotency_key"`
	OutletID           int              `json:"outlet_id"`
	OutletName         string           `json:"outlet_name"`
	MovementType       string           `json:"movement_type"`
	SourceDocumentType *string          `json:"source_document_type"`
	ReferenceNumber    *string          `json:"reference_number"`
	CreatedByUserID    string           `json:"created_by_user_id"`
	CreatedByName      *string          `json:"created_by_name"`
	PostedAt           time.Time        `json:"posted_at"`
	Notes              *string          `json:"notes"`
	Details            []MovementDetail `json:"details"`
}

// AuditRow is a human-readable inventory audit entry.
type AuditRow struct {
	ID          int64     `json:"id"`
	EntityType  string    `json:"entity_type"`
	EntityID    string    `json:"entity_id"`
	Action      string    `json:"action"`
	OutletID    *int      `json:"outlet_id"`
	OutletName  *string   `json:"outlet_name"`
	ActorUserID string    `json:"actor_user_id"`
	ActorName   *string   `json:"actor_name"`
	Reason      *string   `json:"reason"`
	OldValues   any       `json:"old_values"`
	NewValues   any       `json:"new_values"`
	CreatedAt   time.Time `json:"created_at"`
}

// Option is a small dropdown item.
type Option struct {
	ID         int     `json:"id"`
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	ItemType   string  `json:"item_type,omitempty"`
	UnitName   *string `json:"unit_name,omitempty"`
	MinStock   float64 `json:"min_stock_alert,omitempty"`
	IsSellable bool    `json:"is_sellable,omitempty"`
}

type Options struct {
	Outlets     []Option `json:"outlets"`
	Products    []Option `json:"products"`
	Ingredients []Option `json:"ingredients"`
}

// --- Requests ---------------------------------------------------------------

type ManualMovementItem struct {
	ItemType         string   `json:"item_type" validate:"required,oneof=PRODUCT INGREDIENT"`
	ProductID        *int     `json:"product_id" validate:"omitempty,gt=0"`
	IngredientID     *int     `json:"ingredient_id" validate:"omitempty,gt=0"`
	Quantity         float64  `json:"quantity" validate:"required,gt=0"`
	UnitCost         *float64 `json:"unit_cost" validate:"omitempty,gte=0"`
	BatchID          *string  `json:"batch_id"`
	BatchNumber      *string  `json:"batch_number"`
	ManufacturedDate *string  `json:"manufactured_date"`
	ExpiryDate       *string  `json:"expiry_date"`
	SupplierID       *int     `json:"supplier_id" validate:"omitempty,gt=0"`
	LocationCode     *string  `json:"location_code"`
}

type ManualMovementRequest struct {
	OutletID        *int                 `json:"outlet_id" validate:"omitempty,gt=0"`
	MovementType    string               `json:"movement_type" validate:"required"`
	Direction       string               `json:"direction" validate:"required,oneof=IN OUT"`
	ReferenceNumber *string              `json:"reference_number"`
	Notes           *string              `json:"notes"`
	Reason          *string              `json:"reason"`
	Items           []ManualMovementItem `json:"items" validate:"required,min=1,dive"`
}

type OpeningBalanceRequest struct {
	OutletID         *int     `json:"outlet_id" validate:"omitempty,gt=0"`
	ItemType         string   `json:"item_type" validate:"required,oneof=PRODUCT INGREDIENT"`
	ProductID        *int     `json:"product_id" validate:"omitempty,gt=0"`
	IngredientID     *int     `json:"ingredient_id" validate:"omitempty,gt=0"`
	Quantity         float64  `json:"quantity" validate:"required,gt=0"`
	UnitCost         *float64 `json:"unit_cost" validate:"omitempty,gte=0"`
	BatchNumber      *string  `json:"batch_number"`
	ManufacturedDate *string  `json:"manufactured_date"`
	ExpiryDate       *string  `json:"expiry_date"`
	SupplierID       *int     `json:"supplier_id" validate:"omitempty,gt=0"`
	LocationCode     *string  `json:"location_code"`
	ReorderPoint     *float64 `json:"reorder_point" validate:"omitempty,gte=0"`
	Reason           *string  `json:"reason"`
}

type FEFORequest struct {
	OutletID     *int    `json:"outlet_id" validate:"omitempty,gt=0"`
	ItemType     string  `json:"item_type" validate:"required,oneof=PRODUCT INGREDIENT"`
	ProductID    *int    `json:"product_id" validate:"omitempty,gt=0"`
	IngredientID *int    `json:"ingredient_id" validate:"omitempty,gt=0"`
	Quantity     float64 `json:"quantity" validate:"required,gt=0"`
}

type FEFOAllocation struct {
	BatchID     string  `json:"batch_id"`
	BatchNumber string  `json:"batch_number"`
	ExpiryDate  *string `json:"expiry_date"`
	Quantity    float64 `json:"quantity"`
	Remaining   float64 `json:"remaining"`
}

type FEFOResult struct {
	Requested   float64          `json:"requested"`
	Allocated   float64          `json:"allocated"`
	Shortage    float64          `json:"shortage"`
	Allocations []FEFOAllocation `json:"allocations"`
}

// --- Filters ----------------------------------------------------------------

type StockFilter struct {
	Search    string `query:"search"`
	OutletID  *int   `query:"outlet_id"`
	ItemType  string `query:"item_type"`
	LowStock  bool   `query:"low_stock"`
	Page      int    `query:"page"`
	Limit     int    `query:"limit"`
	SortBy    string `query:"sort_by"`
	SortOrder string `query:"sort_order"`
}

type BatchFilter struct {
	Search          string `query:"search"`
	OutletID        *int   `query:"outlet_id"`
	ItemType        string `query:"item_type"`
	ExpiryStatus    string `query:"expiry_status"`
	ProductID       *int   `query:"product_id"`
	IngredientID    *int   `query:"ingredient_id"`
	IncludeInactive bool   `query:"include_inactive"`
	Page            int    `query:"page"`
	Limit           int    `query:"limit"`
	SortBy          string `query:"sort_by"`
	SortOrder       string `query:"sort_order"`
}

type MovementFilter struct {
	Search       string `query:"search"`
	OutletID     *int   `query:"outlet_id"`
	MovementType string `query:"movement_type"`
	StartDate    string `query:"start_date"`
	EndDate      string `query:"end_date"`
	Page         int    `query:"page"`
	Limit        int    `query:"limit"`
}

type AuditFilter struct {
	Search     string `query:"search"`
	OutletID   *int   `query:"outlet_id"`
	EntityType string `query:"entity_type"`
	Action     string `query:"action"`
	StartDate  string `query:"start_date"`
	EndDate    string `query:"end_date"`
	Page       int    `query:"page"`
	Limit      int    `query:"limit"`
}
