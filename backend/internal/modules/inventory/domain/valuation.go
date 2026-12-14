package domain

import "time"

type ValuationLayerRow struct {
	ID                string  `json:"id"`
	BatchID           *string `json:"batch_id"`
	BatchNumber       *string `json:"batch_number"`
	QuantityRemaining float64 `json:"quantity_remaining"`
	UnitCost          float64 `json:"unit_cost"`
	ValuationMethod   string  `json:"valuation_method"`
	ReceivedAt        string  `json:"received_at"`
	Subtotal          float64 `json:"subtotal"`
}

type ValuationRow struct {
	ItemType        string              `json:"item_type"`
	ProductID       *int                `json:"product_id"`
	IngredientID    *int                `json:"ingredient_id"`
	ItemCode        string              `json:"item_code"`
	ItemName        string              `json:"item_name"`
	OutletID        int                 `json:"outlet_id"`
	OutletName      string              `json:"outlet_name"`
	UnitCode        string              `json:"unit_code"`
	TotalQuantity   float64             `json:"total_quantity"`
	TotalValue      float64             `json:"total_value"`
	AverageCost     float64             `json:"average_cost"`
	ValuationMethod string              `json:"valuation_method"`
	Layers          []ValuationLayerRow `json:"layers"`
}

type ValuationFilter struct {
	Search       string `query:"search"`
	OutletID     *int   `query:"outlet_id"`
	ItemType     string `query:"item_type"`
	Method       string `query:"method"`
	LandedPeriod string `query:"landed_period"`
	LandedFrom   string `query:"landed_from"`
	LandedTo     string `query:"landed_to"`
	Page         int    `query:"page"`
	Limit        int    `query:"limit"`
}

type ValuationReport struct {
	Items                 []ValuationRow `json:"items"`
	TotalValue            float64        `json:"total_value"`
	TotalSKU              int64          `json:"total_sku"`
	LandedCostThisMonth   float64        `json:"landed_cost_this_month"`
	LandedCostPeriodTotal float64        `json:"landed_cost_period_total"`
	LandedPeriod          string         `json:"landed_period"`
	Page                  int            `json:"page"`
	Limit                 int            `json:"limit"`
	Total                 int64          `json:"total"`
}

// CostAdjustmentFilter powers the landed cost history table: filters, sorting,
// and pagination all happen server-side.
type CostAdjustmentFilter struct {
	Search         string `query:"search"`
	OutletID       *int   `query:"outlet_id"`
	AdjustmentType string `query:"adjustment_type"`
	DateFrom       string `query:"date_from"`
	DateTo         string `query:"date_to"`
	SortBy         string `query:"sort_by"`
	SortDir        string `query:"sort_dir"`
	Page           int    `query:"page"`
	Limit          int    `query:"limit"`
}

type CostAdjustmentRow struct {
	ID                 string    `json:"id"`
	ItemType           string    `json:"item_type"`
	ProductID          *int      `json:"product_id"`
	IngredientID       *int      `json:"ingredient_id"`
	ItemCode           string    `json:"item_code"`
	ItemName           string    `json:"item_name"`
	OutletID           int       `json:"outlet_id"`
	OutletName         string    `json:"outlet_name"`
	BatchID            *string   `json:"batch_id"`
	BatchNumber        *string   `json:"batch_number"`
	AdjustmentType     string    `json:"adjustment_type"`
	Amount             float64   `json:"amount"`
	Notes              *string   `json:"notes"`
	PostedByName       *string   `json:"posted_by_name"`
	PostedAt           time.Time `json:"posted_at"`
	SourceDocumentType *string   `json:"source_document_type"`
}

type CostAdjustmentRequest struct {
	ItemType       string  `json:"item_type" validate:"required,oneof=PRODUCT INGREDIENT"`
	ProductID      *int    `json:"product_id" validate:"omitempty,gt=0"`
	IngredientID   *int    `json:"ingredient_id" validate:"omitempty,gt=0"`
	OutletID       *int    `json:"outlet_id" validate:"omitempty,gt=0"`
	BatchID        *string `json:"batch_id"`
	AdjustmentType string  `json:"adjustment_type" validate:"required,oneof=FREIGHT DUTY_IMPORT HANDLING LANDED_COST OTHER"`
	Amount         float64 `json:"amount" validate:"required,gt=0"`
	Notes          *string `json:"notes"`
}

// --- Nomor Seri & Garansi ----------------------------------------------------
