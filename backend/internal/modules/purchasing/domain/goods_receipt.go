package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// GoodsReceiptRow is one Goods Receipt header enriched for the workspace.
type GoodsReceiptRow struct {
	ID                   string                 `json:"id"`
	GoodsReceiptNumber   string                 `json:"goods_receipt_number"`
	ShipmentID           *string                `json:"shipment_id"`
	PurchaseOrderID      string                 `json:"purchase_order_id"`
	PurchaseOrderNumber  string                 `json:"purchase_order_number"`
	VendorID             int                    `json:"vendor_id"`
	VendorName           string                 `json:"vendor_name"`
	ReceiverCompanyID    int                    `json:"receiver_company_id"`
	CompanyName          string                 `json:"company_name"`
	DestinationOutletID  int                    `json:"destination_outlet_id"`
	OutletName           string                 `json:"outlet_name"`
	CourierID            *int                   `json:"courier_id"`
	CourierName          *string                `json:"courier_name"`
	ShippingCarrierName  *string                `json:"shipping_carrier_name"`
	TrackingNumber       *string                `json:"tracking_number"`
	ShippingCost         decimal.Decimal        `json:"shipping_cost"`
	ShippingCostPaidBy   string                 `json:"shipping_cost_paid_by"`
	CostAllocationMethod string                 `json:"cost_allocation_method"`
	ReceivedByUserID     string                 `json:"received_by_user_id"`
	ReceivedByName       *string                `json:"received_by_name"`
	ReceivedAt           time.Time              `json:"received_at"`
	Status               string                 `json:"status"`
	Notes                *string                `json:"notes"`
	ItemCount            int                    `json:"item_count"`
	TotalAccepted        decimal.Decimal        `json:"total_accepted"`
	TotalRejected        decimal.Decimal        `json:"total_rejected"`
	Items                []GoodsReceiptItemRow  `json:"items,omitempty"`
	WriteOffs            []GoodsReceiptWriteOff `json:"write_offs,omitempty"`
	RegisteredDevices    []RegisteredDeviceRow  `json:"registered_devices,omitempty"`
	CreatedAt            time.Time              `json:"created_at"`
	UpdatedAt            time.Time              `json:"updated_at"`
}

// RegisteredDeviceRow is one physical device unit registered from this
// receipt. Target IR outlet columns are only filled when the unit traces back
// to an item request issued by another branch.
type RegisteredDeviceRow struct {
	ID                 int     `json:"id"`
	DeviceCode         string  `json:"device_code"`
	DeviceName         string  `json:"device_name"`
	DeviceType         string  `json:"device_type"`
	SerialNumber       *string `json:"serial_number"`
	OperationalStatus  string  `json:"operational_status"`
	CurrentOutletID    int     `json:"current_outlet_id"`
	CurrentOutletName  string  `json:"current_outlet_name"`
	ItemRequestID      *string `json:"item_request_id"`
	TargetIROutletID   *int    `json:"target_ir_outlet_id"`
	TargetIROutletName *string `json:"target_ir_outlet_name"`
}

// GoodsReceiptWriteOff is a destroy-on-site document created from rejected QC
// quantities on this receipt.
type GoodsReceiptWriteOff struct {
	ID                    string `json:"id"`
	WriteOffNumber        string `json:"write_off_number"`
	Status                string `json:"status"`
	StatusLabel           string `json:"status_label"`
	SettlementScheme      string `json:"settlement_scheme"`
	SettlementSchemeLabel string `json:"settlement_scheme_label"`
}

// DeviceUnit is one physical device unit captured at goods receipt. The
// serial number is mandatory; warranty and room are optional per-unit data.
type DeviceUnit struct {
	SerialNumber      string  `json:"serial_number"`
	WarrantyExpiresAt *string `json:"warranty_expires_at"`
	RoomID            *int    `json:"room_id"`
}

// GoodsReceiptItemRow is one physical receipt line with QC and batch data.
type GoodsReceiptItemRow struct {
	ID                        string           `json:"id"`
	GoodsReceiptID            string           `json:"goods_receipt_id"`
	PurchaseOrderItemID       string           `json:"purchase_order_item_id"`
	ItemType                  string           `json:"item_type"`
	ProductID                 *int             `json:"product_id"`
	IngredientID              *int             `json:"ingredient_id"`
	DeviceType                *string          `json:"device_type,omitempty"`
	DeviceName                *string          `json:"device_name,omitempty"`
	DeviceBrand               *string          `json:"device_brand,omitempty"`
	DeviceModel               *string          `json:"device_model,omitempty"`
	ReferenceDeviceID         *int             `json:"reference_device_id,omitempty"`
	ItemCode                  string           `json:"item_code"`
	ItemName                  string           `json:"item_name"`
	UnitID                    int              `json:"unit_id"`
	UnitCode                  string           `json:"unit_code"`
	UnitName                  string           `json:"unit_name"`
	QuantityOrdered           decimal.Decimal  `json:"quantity_ordered"`
	QuantityReceived          decimal.Decimal  `json:"quantity_received"`
	QuantityAccepted          decimal.Decimal  `json:"quantity_accepted"`
	QuantityRejected          decimal.Decimal  `json:"quantity_rejected"`
	RejectedResolvedQuantity  decimal.Decimal  `json:"rejected_resolved_quantity"`
	RejectedRemainingQuantity decimal.Decimal  `json:"rejected_remaining_quantity"`
	BatchID                   *string          `json:"batch_id"`
	BatchNumber               *string          `json:"batch_number"`
	ExpiryDate                *string          `json:"expiry_date"`
	RejectionReason           *string          `json:"rejection_reason"`
	SerialNumbers             []string         `json:"serial_numbers"`
	DeviceUnits               []DeviceUnit     `json:"device_units"`
	CreatedDeviceIDs          []int            `json:"created_device_ids"`
	AvailableBatchQuantity    *decimal.Decimal `json:"available_batch_quantity,omitempty"`
	ConversionFactor          decimal.Decimal  `json:"conversion_factor"`
	BaseQuantityAccepted      decimal.Decimal  `json:"base_quantity_accepted"`
	WeightGram                decimal.Decimal  `json:"weight_gram"`
	VolumeCubicCentimeter     decimal.Decimal  `json:"volume_cubic_centimeter"`
	UnitPrice                 decimal.Decimal  `json:"unit_price"`
	DiscountAmount            decimal.Decimal  `json:"discount_amount"`
	BaseUnitCost              decimal.Decimal  `json:"base_unit_cost"`
	CreatedAt                 time.Time        `json:"created_at"`
}

// GoodsReceiptItemInput is one physical receipt line sent by the UI.
type GoodsReceiptItemInput struct {
	PurchaseOrderItemID string          `json:"purchase_order_item_id"`
	ItemType            string          `json:"item_type"`
	ProductID           *int            `json:"product_id"`
	IngredientID        *int            `json:"ingredient_id"`
	DeviceType          *string         `json:"device_type"`
	DeviceName          *string         `json:"device_name"`
	DeviceBrand         *string         `json:"device_brand"`
	DeviceModel         *string         `json:"device_model"`
	ReferenceDeviceID   *int            `json:"reference_device_id"`
	UnitID              int             `json:"unit_id"`
	QuantityReceived    decimal.Decimal `json:"quantity_received"`
	QuantityAccepted    decimal.Decimal `json:"quantity_accepted"`
	QuantityRejected    decimal.Decimal `json:"quantity_rejected"`
	BatchNumber         *string         `json:"batch_number"`
	ExpiryDate          *string         `json:"expiry_date"`
	RejectionReason     *string         `json:"rejection_reason"`
	SerialNumbers       []string        `json:"serial_numbers"`
	DeviceUnits         []DeviceUnit    `json:"device_units"`
}

// GoodsReceiptInput is the draft create payload.
type GoodsReceiptInput struct {
	PurchaseOrderID      string                  `json:"purchase_order_id"`
	ShipmentID           *string                 `json:"shipment_id"`
	ReceiverCompanyID    int                     `json:"receiver_company_id"`
	DestinationOutletID  int                     `json:"destination_outlet_id"`
	CourierID            *int                    `json:"courier_id"`
	ShippingCarrierName  *string                 `json:"shipping_carrier_name"`
	TrackingNumber       *string                 `json:"tracking_number"`
	ShippingCost         decimal.Decimal         `json:"shipping_cost"`
	ShippingCostPaidBy   string                  `json:"shipping_cost_paid_by"`
	CostAllocationMethod string                  `json:"cost_allocation_method"`
	Notes                *string                 `json:"notes"`
	Items                []GoodsReceiptItemInput `json:"items"`
}

// GoodsReceiptFilter is the query contract for GET /purchasing/receipts.
type GoodsReceiptFilter struct {
	Search               string `query:"search"`
	OutletID             *int   `query:"outlet_id"`
	VendorID             *int   `query:"vendor_id"`
	CourierID            *int   `query:"courier_id"`
	CostAllocationMethod string `query:"cost_allocation_method"`
	Status               string `query:"status"`
	DateFrom             string `query:"date_from"`
	DateTo               string `query:"date_to"`
	Page                 int    `query:"page"`
	Limit                int    `query:"limit"`
	SortBy               string `query:"sort_by"`
	SortDir              string `query:"sort_dir"`
}

// ReturnableGoodsReceiptOption powers the AJAX GRN selector on the Debit Note modal.
type ReturnableGoodsReceiptOption struct {
	ID                  string          `json:"id"`
	GoodsReceiptNumber  string          `json:"goods_receipt_number"`
	PurchaseOrderID     string          `json:"purchase_order_id"`
	PurchaseOrderNumber string          `json:"purchase_order_number"`
	VendorID            int             `json:"vendor_id"`
	VendorName          string          `json:"vendor_name"`
	ReceiverCompanyID   int             `json:"receiver_company_id"`
	CompanyName         string          `json:"company_name"`
	OutletID            int             `json:"outlet_id"`
	OutletName          string          `json:"outlet_name"`
	DestinationOutletID int             `json:"destination_outlet_id"`
	Status              string          `json:"status"`
	StatusLabel         string          `json:"status_label"`
	ReceivedAt          time.Time       `json:"received_at"`
	ItemCount           int             `json:"item_count"`
	TotalAmount         decimal.Decimal `json:"total_amount"`
	VendorBillID        *string         `json:"vendor_bill_id"`
	VendorBillNumber    *string         `json:"vendor_bill_number"`
}

// GoodsReceiptSummary powers the four KPI cards.
type GoodsReceiptSummary struct {
	TotalReceipts      int64           `json:"total_receipts"`
	DraftReceipts      int64           `json:"draft_receipts"`
	ReceiptsWithReject int64           `json:"receipts_with_reject"`
	TotalShippingCost  decimal.Decimal `json:"total_shipping_cost"`
}

// CostAllocationLine is the per-line result of the landed cost engine.
type CostAllocationLine struct {
	ItemType              string          `json:"item_type"`
	ProductID             *int            `json:"product_id"`
	IngredientID          *int            `json:"ingredient_id"`
	ItemCode              string          `json:"item_code"`
	ItemName              string          `json:"item_name"`
	BaseQuantityAccepted  decimal.Decimal `json:"base_quantity_accepted"`
	BaseUnitCost          decimal.Decimal `json:"base_unit_cost"`
	WeightGram            decimal.Decimal `json:"weight_gram"`
	VolumeCubicCentimeter decimal.Decimal `json:"volume_cubic_centimeter"`
	Weight                decimal.Decimal `json:"weight"`
	PortionPercent        decimal.Decimal `json:"portion_percent"`
	AllocatedAmount       decimal.Decimal `json:"allocated_amount"`
	UnitCostIncrease      decimal.Decimal `json:"unit_cost_increase"`
	BatchID               string          `json:"batch_id,omitempty"`
	// RefID is an internal correlation key (GRN item id) used only on the
	// server to map allocated freight back to the originating line.
	RefID string `json:"-"`
}

// CostAllocationResult is the full breakdown returned by the engine.
type CostAllocationResult struct {
	Method       string               `json:"method"`
	ShippingCost decimal.Decimal      `json:"shipping_cost"`
	TotalWeight  decimal.Decimal      `json:"total_weight"`
	Lines        []CostAllocationLine `json:"lines"`
}

// DestroyOnSiteItemInput is one rejected GRN line to be destroyed on site.
type DestroyOnSiteItemInput struct {
	GoodsReceiptItemID      string          `json:"goods_receipt_item_id"`
	QuantityToDestroy       decimal.Decimal `json:"quantity_to_destroy"`
	WasteTypeID             int             `json:"waste_type_id"`
	EstimatedWeightKilogram decimal.Decimal `json:"estimated_weight_kilogram"`
}

// DestroyOnSiteInput is the QC payload for POST
// /purchasing/receipts/:id/destroy-on-site.
type DestroyOnSiteInput struct {
	SettlementScheme string                   `json:"settlement_scheme"`
	EvidencePhotoURL string                   `json:"evidence_photo_url"`
	Notes            string                   `json:"notes"`
	Items            []DestroyOnSiteItemInput `json:"items"`
}

// DestroyOnSiteResult returns the generated waste write-off identity.
type DestroyOnSiteResult struct {
	WriteOffID     string          `json:"write_off_id"`
	WriteOffNumber string          `json:"write_off_number"`
	ResolvedTotal  decimal.Decimal `json:"resolved_total"`
}
