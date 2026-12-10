package domain

import "time"

// --- Reservasi Stok (Real ATP) ----------------------------------------------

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

type TransferItem struct {
	ID                   string   `json:"id"`
	ItemType             string   `json:"item_type"`
	ProductID            *int     `json:"product_id"`
	IngredientID         *int     `json:"ingredient_id"`
	ItemCode             string   `json:"item_code"`
	ItemName             string   `json:"item_name"`
	BatchID              *string  `json:"batch_id"`
	BatchNumber          *string  `json:"batch_number"`
	ExpiryDate           *string  `json:"expiry_date"`
	BatchNumberInherited *string  `json:"batch_number_inherited"`
	QuantityRequested    float64  `json:"quantity_requested"`
	QuantitySent         float64  `json:"quantity_sent"`
	QuantityReceived     float64  `json:"quantity_received"`
	QuantityDamaged      float64  `json:"quantity_damaged"`
	UnitCost             *float64 `json:"unit_cost"`
	UnitCode             string   `json:"unit_code"`
}

type TransferShipment struct {
	ID               string  `json:"id"`
	CourierID        *int    `json:"courier_id"`
	CourierName      *string `json:"courier_name"`
	TrackingNumber   *string `json:"tracking_number"`
	ShippedAt        *string `json:"shipped_at"`
	EstimatedArrival *string `json:"estimated_arrival"`
	ReceivedAt       *string `json:"received_at"`
	Notes            *string `json:"notes"`
}

type TransferRow struct {
	ID                string            `json:"id"`
	TransferNumber    string            `json:"transfer_number"`
	SourceOutletID    int               `json:"source_outlet_id"`
	SourceOutletName  string            `json:"source_outlet_name"`
	TargetOutletID    int               `json:"target_outlet_id"`
	TargetOutletName  string            `json:"target_outlet_name"`
	Status            string            `json:"status"`
	RequestedByUserID string            `json:"requested_by_user_id"`
	RequestedByName   *string           `json:"requested_by_name"`
	ApprovedByName    *string           `json:"approved_by_name"`
	RequestedAt       time.Time         `json:"requested_at"`
	ApprovedAt        *time.Time        `json:"approved_at"`
	ReceivedAt        *time.Time        `json:"received_at"`
	Notes             *string           `json:"notes"`
	Items             []TransferItem    `json:"items"`
	Shipment          *TransferShipment `json:"shipment"`
}

type TransferItemRequest struct {
	ItemType     string  `json:"item_type" validate:"required,oneof=PRODUCT INGREDIENT"`
	ProductID    *int    `json:"product_id" validate:"omitempty,gt=0"`
	IngredientID *int    `json:"ingredient_id" validate:"omitempty,gt=0"`
	Quantity     float64 `json:"quantity" validate:"required,gt=0"`
	InputUnitID  *int    `json:"input_unit_id" validate:"omitempty,gt=0"`
	BatchID      *string `json:"batch_id"`
}

type TransferCreateRequest struct {
	SourceOutletID *int                  `json:"source_outlet_id" validate:"omitempty,gt=0"`
	TargetOutletID int                   `json:"target_outlet_id" validate:"required,gt=0"`
	Status         string                `json:"status"`
	Notes          *string               `json:"notes"`
	Items          []TransferItemRequest `json:"items" validate:"required,min=1,dive"`
}

type TransferShipItem struct {
	ID           string   `json:"id"`
	QuantitySent float64  `json:"quantity_sent"`
	SerialIDs    []string `json:"serial_ids"`
}

type TransferShipRequest struct {
	CourierID        *int               `json:"courier_id" validate:"omitempty,gt=0"`
	TrackingNumber   *string            `json:"tracking_number"`
	EstimatedArrival *string            `json:"estimated_arrival"`
	Notes            *string            `json:"notes"`
	Items            []TransferShipItem `json:"items"`
}

type TransferReceiveItem struct {
	ID               string   `json:"id"`
	QuantityReceived float64  `json:"quantity_received"`
	QuantityDamaged  float64  `json:"quantity_damaged"`
	SerialIDs        []string `json:"serial_ids"`
}

type TransferReceiveRequest struct {
	Notes *string               `json:"notes"`
	Items []TransferReceiveItem `json:"items" validate:"required,min=1,dive"`
}

type TransferFilter struct {
	Search         string `query:"search"`
	SourceOutletID *int   `query:"source_outlet_id"`
	TargetOutletID *int   `query:"target_outlet_id"`
	Status         string `query:"status"`
	Page           int    `query:"page"`
	Limit          int    `query:"limit"`
}

// --- Stock Opname & Penyesuaian ---------------------------------------------

type StockCountItem struct {
	ID            string   `json:"id"`
	ItemType      string   `json:"item_type"`
	ProductID     *int     `json:"product_id"`
	IngredientID  *int     `json:"ingredient_id"`
	ItemCode      string   `json:"item_code"`
	ItemName      string   `json:"item_name"`
	BatchID       *string  `json:"batch_id"`
	BatchNumber   *string  `json:"batch_number"`
	SystemQty     float64  `json:"system_qty"`
	PhysicalQty   float64  `json:"physical_qty"`
	VarianceQty   float64  `json:"variance_qty"`
	UnitCost      *float64 `json:"unit_cost"`
	VarianceValue float64  `json:"variance_value"`
	UnitCode      string   `json:"unit_code"`
	Note          *string  `json:"note"`
}

type StockCountRow struct {
	ID             string           `json:"id"`
	CountNumber    string           `json:"count_number"`
	OutletID       int              `json:"outlet_id"`
	OutletName     string           `json:"outlet_name"`
	CountType      string           `json:"count_type"`
	LocationCode   *string          `json:"location_code"`
	ScheduledDate  string           `json:"scheduled_date"`
	CountedAt      *time.Time       `json:"counted_at"`
	Status         string           `json:"status"`
	CountedByName  *string          `json:"counted_by_name"`
	ApprovedByName *string          `json:"approved_by_name"`
	Notes          *string          `json:"notes"`
	CreatedAt      time.Time        `json:"created_at"`
	Items          []StockCountItem `json:"items"`
	VarianceValue  float64          `json:"variance_value"`
	VarianceLines  int              `json:"variance_lines"`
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
	ID          string  `json:"id"`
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
	Page      int    `query:"page"`
	Limit     int    `query:"limit"`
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
	ID               string           `json:"id"`
	AdjustmentNumber string           `json:"adjustment_number"`
	OutletID         int              `json:"outlet_id"`
	OutletName       string           `json:"outlet_name"`
	AdjustmentType   string           `json:"adjustment_type"`
	StockCountID     *string          `json:"stock_count_id"`
	Status           string           `json:"status"`
	ApprovedByName   *string          `json:"approved_by_name"`
	ApprovedAt       *time.Time       `json:"approved_at"`
	Reason           string           `json:"reason"`
	CreatedByName    *string          `json:"created_by_name"`
	CreatedAt        time.Time        `json:"created_at"`
	Items            []AdjustmentItem `json:"items"`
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
	Page           int    `query:"page"`
	Limit          int    `query:"limit"`
}

// --- Valuasi & Landed Cost ---------------------------------------------------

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
	Search   string `query:"search"`
	OutletID *int   `query:"outlet_id"`
	ItemType string `query:"item_type"`
	Method   string `query:"method"`
	Page     int    `query:"page"`
	Limit    int    `query:"limit"`
}

type ValuationReport struct {
	Items               []ValuationRow `json:"items"`
	TotalValue          float64        `json:"total_value"`
	TotalSKU            int64          `json:"total_sku"`
	LandedCostThisMonth float64        `json:"landed_cost_this_month"`
	Page                int            `json:"page"`
	Limit               int            `json:"limit"`
	Total               int64          `json:"total"`
}

type CostAdjustmentRow struct {
	ID             string    `json:"id"`
	ItemType       string    `json:"item_type"`
	ProductID      *int      `json:"product_id"`
	IngredientID   *int      `json:"ingredient_id"`
	ItemCode       string    `json:"item_code"`
	ItemName       string    `json:"item_name"`
	OutletID       int       `json:"outlet_id"`
	OutletName     string    `json:"outlet_name"`
	BatchID        *string   `json:"batch_id"`
	BatchNumber    *string   `json:"batch_number"`
	AdjustmentType string    `json:"adjustment_type"`
	Amount         float64   `json:"amount"`
	Notes          *string   `json:"notes"`
	PostedByName   *string   `json:"posted_by_name"`
	PostedAt       time.Time `json:"posted_at"`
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

type SerialNumberRow struct {
	ID            string    `json:"id"`
	ProductID     int       `json:"product_id"`
	ProductCode   string    `json:"product_code"`
	ProductName   string    `json:"product_name"`
	SerialNumber  string    `json:"serial_number"`
	BatchID       *string   `json:"batch_id"`
	BatchNumber   *string   `json:"batch_number"`
	OutletID      *int      `json:"outlet_id"`
	OutletName    *string   `json:"outlet_name"`
	Status        string    `json:"status"`
	WarrantyStart *string   `json:"warranty_start"`
	WarrantyEnd   *string   `json:"warranty_end"`
	WarrantyState string    `json:"warranty_state"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type SerialNumberCreateRequest struct {
	ProductID     int     `json:"product_id" validate:"required,gt=0"`
	SerialNumber  string  `json:"serial_number" validate:"required"`
	BatchID       *string `json:"batch_id"`
	OutletID      *int    `json:"outlet_id" validate:"omitempty,gt=0"`
	WarrantyStart *string `json:"warranty_start"`
	WarrantyEnd   *string `json:"warranty_end"`
}

type SerialNumberUpdateRequest struct {
	Status        *string `json:"status" validate:"omitempty,oneof=IN_STOCK RESERVED SOLD RETURNED SCRAPPED IN_TRANSIT"`
	OutletID      *int    `json:"outlet_id" validate:"omitempty,gt=0"`
	WarrantyStart *string `json:"warranty_start"`
	WarrantyEnd   *string `json:"warranty_end"`
	BatchID       *string `json:"batch_id"`
}

type SerialNumberFilter struct {
	Search    string `query:"search"`
	ProductID *int   `query:"product_id"`
	OutletID  *int   `query:"outlet_id"`
	Status    string `query:"status"`
	Page      int    `query:"page"`
	Limit     int    `query:"limit"`
}

// --- Idempotent Offline Delta Sync ------------------------------------------

type SyncDeltaItem struct {
	ItemType      string  `json:"item_type" validate:"required,oneof=PRODUCT INGREDIENT"`
	ProductID     *int    `json:"product_id" validate:"omitempty,gt=0"`
	IngredientID  *int    `json:"ingredient_id" validate:"omitempty,gt=0"`
	SourceType    string  `json:"source_type" validate:"required"`
	SourceID      *string `json:"source_id"`
	DeltaQuantity float64 `json:"delta_quantity" validate:"required"`
	BatchID       *string `json:"batch_id"`
}

type SyncDeltaRequest struct {
	SyncBatchID string          `json:"sync_batch_id" validate:"required"`
	OutletID    int             `json:"outlet_id" validate:"required,gt=0"`
	Items       []SyncDeltaItem `json:"items" validate:"required,min=1,dive"`
}

type SyncDeltaResult struct {
	SyncBatchID    string `json:"sync_batch_id"`
	Applied        int    `json:"applied"`
	AlreadyApplied int    `json:"already_applied"`
	Skipped        int    `json:"skipped"`
	Status         string `json:"status"`
}

// CourierOption powers the shipment form dropdown.
type CourierOption struct {
	ID   int    `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}
