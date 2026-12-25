package domain

import "time"

type TransferItem struct {
	ID                   string   `json:"id"`
	ItemType             string   `json:"item_type"`
	ProductID            *int     `json:"product_id"`
	IngredientID         *int     `json:"ingredient_id"`
	DeviceID             *int     `json:"device_id,omitempty"`
	DeviceCode           *string  `json:"device_code,omitempty"`
	DeviceName           *string  `json:"device_name,omitempty"`
	DeviceType           *string  `json:"device_type,omitempty"`
	DeviceSerialNumber   *string  `json:"device_serial_number,omitempty"`
	SerialNumber         *string  `json:"serial_number,omitempty"`
	UnitID               int      `json:"unit_id"`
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
	ID                 string  `json:"id"`
	ShipmentNumber     string  `json:"shipment_number"`
	ShipmentScope      string  `json:"shipment_scope"`
	ShipmentStatus     string  `json:"shipment_status"`
	CourierID          *int    `json:"courier_id"`
	CourierName        *string `json:"courier_name"`
	DriverName         *string `json:"driver_name"`
	VehiclePlateNumber *string `json:"vehicle_plate_number"`
	TrackingNumber     *string `json:"tracking_number"`
	ShippedAt          *string `json:"shipped_at"`
	EstimatedArrival   *string `json:"estimated_arrival"`
	ReceivedAt         *string `json:"received_at"`
	ShippingCost       float64 `json:"shipping_cost"`
	Notes              *string `json:"notes"`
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
	ItemType     string  `json:"item_type" validate:"required,oneof=PRODUCT INGREDIENT DEVICE"`
	ProductID    *int    `json:"product_id" validate:"omitempty,gt=0"`
	IngredientID *int    `json:"ingredient_id" validate:"omitempty,gt=0"`
	DeviceID     *int    `json:"device_id" validate:"omitempty,gt=0"`
	Quantity     float64 `json:"quantity" validate:"required,gt=0"`
	InputUnitID  *int    `json:"input_unit_id" validate:"omitempty,gt=0"`
	BatchID      *string `json:"batch_id"`
}

type TransferCreateRequest struct {
	SourceOutletID *int                  `json:"source_outlet_id" validate:"omitempty,gt=0"`
	TargetOutletID int                   `json:"target_outlet_id" validate:"required,gt=0"`
	GoodsReceiptID *string               `json:"goods_receipt_id" validate:"omitempty"`
	ItemRequestID  *string               `json:"item_request_id" validate:"omitempty"`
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
	ShippingCost     float64            `json:"shipping_cost" validate:"gte=0"`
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
	// Delivery metadata lets a damaged internal transfer open a write-off that
	// points back to the proof-of-delivery shipment.
	ShipmentID             *string `json:"shipment_id"`
	ShipmentNumber         *string `json:"shipment_number"`
	DamageEvidencePhotoURL *string `json:"damage_evidence_photo_url"`
	CourierName            *string `json:"courier_name"`
	CourierType            *string `json:"courier_type"`
}

type TransferFilter struct {
	Search         string `query:"search"`
	OutletID       *int   `query:"outlet_id"`
	SourceOutletID *int   `query:"source_outlet_id"`
	TargetOutletID *int   `query:"target_outlet_id"`
	Status         string `query:"status"`
	DateFrom       string `query:"date_from"`
	DateTo         string `query:"date_to"`
	SortBy         string `query:"sort_by"`
	SortDir        string `query:"sort_dir"`
	Page           int    `query:"page"`
	Limit          int    `query:"limit"`
}

// TransferSummary backs the KPI cards and always uses the same WHERE clause as
// the transfer list (active outlet, status, date range, and search).
type TransferSummary struct {
	PendingApproval    int64 `json:"pending_approval"`
	InTransit          int64 `json:"in_transit"`
	CompletedThisMonth int64 `json:"completed_this_month"`
}

// --- Stock Opname & Penyesuaian ---------------------------------------------

// CourierOption powers the shipment form dropdown.
type CourierOption struct {
	ID                 int     `json:"id"`
	Code               string  `json:"code"`
	Name               string  `json:"name"`
	CourierType        string  `json:"courier_type"`
	DriverName         *string `json:"driver_name"`
	DriverPhone        *string `json:"driver_phone"`
	VehiclePlateNumber *string `json:"vehicle_plate_number"`
	VehicleType        *string `json:"vehicle_type"`
	OutletID           *int    `json:"outlet_id"`
}
