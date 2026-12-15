package domain

import "time"

type StockCountItem struct {
	ID              string   `json:"id"`
	ItemType        string   `json:"item_type"`
	ProductID       *int     `json:"product_id"`
	IngredientID    *int     `json:"ingredient_id"`
	ItemCode        string   `json:"item_code"`
	ItemName        string   `json:"item_name"`
	BatchID         *string  `json:"batch_id"`
	BatchNumber     *string  `json:"batch_number"`
	SystemQty       float64  `json:"system_qty"`
	GoodQuantity    float64  `json:"good_quantity"`
	DamagedQuantity float64  `json:"damaged_quantity"`
	ExpiredQuantity float64  `json:"expired_quantity"`
	PhysicalQty     float64  `json:"physical_qty"`
	VarianceQty     float64  `json:"variance_qty"`
	UnitCost        *float64 `json:"unit_cost"`
	VarianceValue   float64  `json:"variance_value"`
	UnitCode        string   `json:"unit_code"`
	Note            *string  `json:"note"`
}

type StockCountRow struct {
	ID                  string               `json:"id"`
	CountNumber         string               `json:"count_number"`
	OutletID            int                  `json:"outlet_id"`
	OutletName          string               `json:"outlet_name"`
	CountType           string               `json:"count_type"`
	LocationCode        *string              `json:"location_code"`
	ScheduledDate       string               `json:"scheduled_date"`
	CountedAt           *time.Time           `json:"counted_at"`
	Status              string               `json:"status"`
	CountedByName       *string              `json:"counted_by_name"`
	ApprovedByName      *string              `json:"approved_by_name"`
	Notes               *string              `json:"notes"`
	CreatedAt           time.Time            `json:"created_at"`
	Items               []StockCountItem     `json:"items"`
	VarianceValue       float64              `json:"variance_value"`
	TotalVarianceValue  float64              `json:"total_variance_value"`
	VarianceLines       int                  `json:"variance_lines"`
	ItemCount           int64                `json:"item_count"`
	UnitVarianceSummary string               `json:"unit_variance_summary"`
	SurplusQty          float64              `json:"surplus_qty"`
	DeficitQty          float64              `json:"deficit_qty"`
	NetVarianceQty      float64              `json:"net_variance_qty"`
	WriteOffs           []StockCountWriteOff `json:"write_offs"`
}

// StockCountWriteOff links an opname session to the write-offs it produced.
type StockCountWriteOff struct {
	ID             string `json:"id"`
	WriteOffNumber string `json:"write_off_number"`
	WriteOffReason string `json:"write_off_reason"`
	Status         string `json:"status"`
}

type StockCountCreateRequest struct {
	OutletID      *int    `json:"outlet_id" validate:"omitempty,gt=0"`
	CountType     string  `json:"count_type" validate:"required,oneof=FULL CYCLE SPOT RECOUNT"`
	LocationCode  *string `json:"location_code"`
	ScheduledDate string  `json:"scheduled_date"`
	ItemType      string  `json:"item_type"`
	Notes         *string `json:"notes"`
}

type StockCountItemUpdate struct {
	ID              string  `json:"id"`
	GoodQuantity    float64 `json:"good_quantity" validate:"gte=0"`
	DamagedQuantity float64 `json:"damaged_quantity" validate:"gte=0"`
	ExpiredQuantity float64 `json:"expired_quantity" validate:"gte=0"`
	// PhysicalQty is kept for backward compatibility with older clients that
	// only send a single physical count. When the split columns are present
	// they take precedence.
	PhysicalQty float64 `json:"physical_qty" validate:"gte=0"`
	InputUnitID *int    `json:"input_unit_id" validate:"omitempty,gt=0"`
	Note        *string `json:"note"`
}

type StockCountUpdateRequest struct {
	Items []StockCountItemUpdate `json:"items" validate:"required,min=1,dive"`
}

type StockCountFilter struct {
	Search    string `query:"search"`
	OutletID  *int   `query:"outlet_id"`
	CountType string `query:"count_type"`
	Status    string `query:"status"`
	DateFrom  string `query:"date_from"`
	DateTo    string `query:"date_to"`
	SortBy    string `query:"sort_by"`
	SortDir   string `query:"sort_dir"`
	Page      int    `query:"page"`
	Limit     int    `query:"limit"`
}

// OpnameSummary backs the stock opname KPI cards and follows the active outlet
// plus every page filter.
type OpnameSummary struct {
	TotalSessions        int64   `json:"total_sessions"`
	InProgressCount      int64   `json:"in_progress_count"`
	DifferenceFoundCount int64   `json:"difference_found_count"`
	TotalVarianceValue   float64 `json:"total_variance_value"`
}

type AdjustmentItem struct {
	ID            string   `json:"id"`
	ItemType      string   `json:"item_type"`
	ProductID     *int     `json:"product_id"`
	IngredientID  *int     `json:"ingredient_id"`
	ItemCode      string   `json:"item_code"`
	ItemName      string   `json:"item_name"`
	BatchID       *string  `json:"batch_id"`
	BatchNumber   *string  `json:"batch_number"`
	QuantityDelta float64  `json:"quantity_delta"`
	UnitCost      *float64 `json:"unit_cost"`
	UnitCode      string   `json:"unit_code"`
	Note          *string  `json:"note"`
}

type AdjustmentRow struct {
	ID                  string           `json:"id"`
	AdjustmentNumber    string           `json:"adjustment_number"`
	OutletID            int              `json:"outlet_id"`
	OutletName          string           `json:"outlet_name"`
	AdjustmentType      string           `json:"adjustment_type"`
	StockCountID        *string          `json:"stock_count_id"`
	Status              string           `json:"status"`
	ApprovedByName      *string          `json:"approved_by_name"`
	ApprovedAt          *time.Time       `json:"approved_at"`
	Reason              string           `json:"reason"`
	CreatedByName       *string          `json:"created_by_name"`
	CreatedAt           time.Time        `json:"created_at"`
	Items               []AdjustmentItem `json:"items"`
	ItemCount           int64            `json:"item_count"`
	TotalVarianceValue  float64          `json:"total_variance_value"`
	UnitVarianceSummary string           `json:"unit_variance_summary"`
	SurplusQty          float64          `json:"surplus_qty"`
	DeficitQty          float64          `json:"deficit_qty"`
	NetVarianceQty      float64          `json:"net_variance_qty"`
}

type AdjustmentItemRequest struct {
	ItemType      string   `json:"item_type" validate:"required,oneof=PRODUCT INGREDIENT"`
	ProductID     *int     `json:"product_id" validate:"omitempty,gt=0"`
	IngredientID  *int     `json:"ingredient_id" validate:"omitempty,gt=0"`
	BatchID       *string  `json:"batch_id"`
	QuantityDelta float64  `json:"quantity_delta" validate:"required"`
	UnitCost      *float64 `json:"unit_cost" validate:"omitempty,gte=0"`
	Note          *string  `json:"note"`
}

type AdjustmentCreateRequest struct {
	OutletID       *int                    `json:"outlet_id" validate:"omitempty,gt=0"`
	AdjustmentType string                  `json:"adjustment_type" validate:"required,oneof=OPNAME_VARIANCE DAMAGED EXPIRED FOUND LOST OTHER"`
	Reason         string                  `json:"reason" validate:"required"`
	Items          []AdjustmentItemRequest `json:"items" validate:"required,min=1,dive"`
}

type AdjustmentFilter struct {
	Search         string `query:"search"`
	OutletID       *int   `query:"outlet_id"`
	AdjustmentType string `query:"adjustment_type"`
	Status         string `query:"status"`
	DateFrom       string `query:"date_from"`
	DateTo         string `query:"date_to"`
	SortBy         string `query:"sort_by"`
	SortDir        string `query:"sort_dir"`
	Page           int    `query:"page"`
	Limit          int    `query:"limit"`
}

// --- Valuasi & Landed Cost ---------------------------------------------------
