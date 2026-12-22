package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// ShipmentRow is one delivery document enriched for the logistics workspace.
type ShipmentRow struct {
	ID                         string          `json:"id"`
	ShipmentNumber             string          `json:"shipment_number"`
	TrackingNumber             *string         `json:"tracking_number"`
	CompanyID                  int             `json:"company_id"`
	CompanyName                string          `json:"company_name"`
	ReferenceType              string          `json:"reference_type"`
	ReferenceID                string          `json:"reference_id"`
	ReferenceNumber            string          `json:"reference_number"`
	ShipmentScope              string          `json:"shipment_scope"`
	CourierID                  int             `json:"courier_id"`
	CourierName                string          `json:"courier_name"`
	CourierType                string          `json:"courier_type"`
	DriverName                 *string         `json:"driver_name"`
	DriverPhone                *string         `json:"driver_phone"`
	VehiclePlateNumber         *string         `json:"vehicle_plate_number"`
	VehicleType                *string         `json:"vehicle_type"`
	SourceOutletID             *int            `json:"source_outlet_id"`
	SourceOutletName           *string         `json:"source_outlet_name"`
	TargetOutletID             *int            `json:"target_outlet_id"`
	TargetOutletName           *string         `json:"target_outlet_name"`
	VendorID                   *int            `json:"vendor_id"`
	VendorName                 *string         `json:"vendor_name"`
	ExternalPartyName          *string         `json:"external_party_name"`
	ExternalPartyAddress       *string         `json:"external_party_address"`
	ExternalPartyPhone         *string         `json:"external_party_phone"`
	OriginAddress              string          `json:"origin_address"`
	OriginCity                 *string         `json:"origin_city"`
	DestinationAddress         string          `json:"destination_address"`
	DestinationCity            *string         `json:"destination_city"`
	Status                     string          `json:"status"`
	ShippedAt                  *time.Time      `json:"shipped_at"`
	EstimatedArrivalAt         *time.Time      `json:"estimated_arrival_at"`
	DeliveredAt                *time.Time      `json:"delivered_at"`
	TotalWeightGram            decimal.Decimal `json:"total_weight_gram"`
	TotalVolumeCubicCentimeter decimal.Decimal `json:"total_volume_cubic_centimeter"`
	TotalPackages              int             `json:"total_packages"`
	Notes                      *string         `json:"notes"`
	CreatedByUserID            string          `json:"created_by_user_id"`
	CreatedByName              *string         `json:"created_by_name"`
	CreatedAt                  time.Time       `json:"created_at"`
	UpdatedAt                  time.Time       `json:"updated_at"`

	TotalShippingCost  decimal.Decimal `json:"total_shipping_cost"`
	ItemCount          int             `json:"item_count"`
	BillingStatus      string          `json:"billing_status"`
	BillingStatusLabel string          `json:"billing_status_label"`
	FreightBillID      *string         `json:"freight_bill_id"`
	FreightBillNumber  *string         `json:"freight_bill_number"`

	HasActiveGRN      bool            `json:"has_active_grn"`
	GRNID             *string         `json:"grn_id"`
	GRNNumber         *string         `json:"grn_number"`
	TotalOrderedQty   decimal.Decimal `json:"total_ordered_qty"`
	TotalReceivedQty  decimal.Decimal `json:"total_received_qty"`
	TotalRemainingQty decimal.Decimal `json:"total_remaining_qty"`

	Items           []ShipmentItemRow   `json:"items,omitempty"`
	FreightCosts    []FreightCostRow    `json:"freight_costs,omitempty"`
	Allocations     []CostAllocationRow `json:"cost_allocations,omitempty"`
	ProofOfDelivery *ProofOfDeliveryRow `json:"proof_of_delivery,omitempty"`
	WriteOffs       []ShipmentWriteOff  `json:"write_offs,omitempty"`
}

// ShipmentWriteOff is a stock write-off opened from this shipment when goods
// were damaged in transit.
type ShipmentWriteOff struct {
	ID             string `json:"id"`
	WriteOffNumber string `json:"write_off_number"`
	Status         string `json:"status"`
	StatusLabel    string `json:"status_label"`
}

type ShipmentItemRow struct {
	ID                    string          `json:"id"`
	ShipmentID            string          `json:"shipment_id"`
	StockTransferItemID   *string         `json:"stock_transfer_item_id"`
	ItemType              string          `json:"item_type"`
	ProductID             *int            `json:"product_id"`
	IngredientID          *int            `json:"ingredient_id"`
	DeviceID              *int            `json:"device_id,omitempty"`
	DeviceName            *string         `json:"device_name,omitempty"`
	DeviceType            *string         `json:"device_type,omitempty"`
	DeviceSerialNumber    *string         `json:"device_serial_number,omitempty"`
	SerialNumber          *string         `json:"serial_number,omitempty"`
	ItemCode              string          `json:"item_code"`
	ItemName              string          `json:"item_name"`
	UnitID                int             `json:"unit_id"`
	UnitCode              string          `json:"unit_code"`
	BatchID               *string         `json:"batch_id"`
	BatchNumber           *string         `json:"batch_number"`
	QuantityShipped       decimal.Decimal `json:"quantity_shipped"`
	QuantityReceived      decimal.Decimal `json:"quantity_received"`
	QuantityDamaged       decimal.Decimal `json:"quantity_damaged"`
	UnitValueAmount       decimal.Decimal `json:"unit_value_amount"`
	WeightGram            decimal.Decimal `json:"weight_gram"`
	VolumeCubicCentimeter decimal.Decimal `json:"volume_cubic_centimeter"`
	CreatedAt             time.Time       `json:"created_at"`
}

type FreightCostRow struct {
	ID            string          `json:"id"`
	ShipmentID    string          `json:"shipment_id"`
	CompanyID     int             `json:"company_id"`
	CostType      string          `json:"cost_type"`
	Amount        decimal.Decimal `json:"amount"`
	CurrencyCode  string          `json:"currency_code"`
	ExchangeRate  decimal.Decimal `json:"exchange_rate"`
	PaymentBearer string          `json:"payment_bearer"`
	PaymentStatus string          `json:"payment_status"`
	VendorBillID  *string         `json:"vendor_bill_id"`
	Notes         *string         `json:"notes"`
	CreatedAt     time.Time       `json:"created_at"`
}

type CostAllocationRow struct {
	ID                         string          `json:"id"`
	ShipmentID                 string          `json:"shipment_id"`
	ShipmentItemID             string          `json:"shipment_item_id"`
	ItemType                   string          `json:"item_type"`
	ProductID                  *int            `json:"product_id"`
	IngredientID               *int            `json:"ingredient_id"`
	ItemCode                   string          `json:"item_code"`
	ItemName                   string          `json:"item_name"`
	BatchID                    *string         `json:"batch_id"`
	AllocationMethod           string          `json:"allocation_method"`
	AllocatedCostAmount        decimal.Decimal `json:"allocated_cost_amount"`
	ValuationLayerID           *string         `json:"valuation_layer_id"`
	CostAdjustmentID           *string         `json:"cost_adjustment_id"`
	IsAppliedToCostOfGoodsSold bool            `json:"is_applied_to_cost_of_goods_sold"`
	CreatedAt                  time.Time       `json:"created_at"`
}

type ProofOfDeliveryRow struct {
	ID                     string           `json:"id"`
	ShipmentID             string           `json:"shipment_id"`
	ReceivedByName         string           `json:"received_by_name"`
	ReceivedAt             time.Time        `json:"received_at"`
	RecipientRelation      *string          `json:"recipient_relation"`
	SignatureImageURL      *string          `json:"signature_image_url"`
	PhotoProofURL          *string          `json:"photo_proof_url"`
	DamageEvidencePhotoURL *string          `json:"damage_evidence_photo_url"`
	Latitude               *decimal.Decimal `json:"latitude"`
	Longitude              *decimal.Decimal `json:"longitude"`
	Notes                  *string          `json:"notes"`
	CreatedAt              time.Time        `json:"created_at"`
}

type ShipmentFilter struct {
	Search          string `query:"search"`
	OutletID        *int   `query:"outlet_id"`
	SourceOutletID  *int   `query:"source_outlet_id"`
	TargetOutletID  *int   `query:"target_outlet_id"`
	ReferenceType   string `query:"reference_type"`
	ShipmentScope   string `query:"shipment_scope"`
	CourierID       *int   `query:"courier_id"`
	Status          string `query:"status"`
	DateFrom        string `query:"date_from"`
	DateTo          string `query:"date_to"`
	UnbilledFreight bool   `query:"unbilled_freight"`
	Page            int    `query:"page"`
	Limit           int    `query:"limit"`
	SortBy          string `query:"sort_by"`
	SortDir         string `query:"sort_dir"`
}

type ShipmentSummary struct {
	ReadyToShip        int64           `json:"ready_to_ship"`
	InTransit          int64           `json:"in_transit"`
	DeliveredThisMonth int64           `json:"delivered_this_month"`
	TotalFreightCost   decimal.Decimal `json:"total_freight_cost"`
}

type ShipmentItemInput struct {
	ItemType              string          `json:"item_type"`
	ProductID             *int            `json:"product_id"`
	IngredientID          *int            `json:"ingredient_id"`
	DeviceID              *int            `json:"device_id"`
	DeviceName            *string         `json:"device_name"`
	DeviceType            *string         `json:"device_type"`
	SerialNumber          *string         `json:"serial_number"`
	UnitID                int             `json:"unit_id"`
	BatchID               *string         `json:"batch_id"`
	QuantityShipped       decimal.Decimal `json:"quantity_shipped"`
	UnitValueAmount       decimal.Decimal `json:"unit_value_amount"`
	WeightGram            decimal.Decimal `json:"weight_gram"`
	VolumeCubicCentimeter decimal.Decimal `json:"volume_cubic_centimeter"`
}

type FreightCostInput struct {
	CostType      string          `json:"cost_type"`
	Amount        decimal.Decimal `json:"amount"`
	CurrencyCode  string          `json:"currency_code"`
	ExchangeRate  decimal.Decimal `json:"exchange_rate"`
	PaymentBearer string          `json:"payment_bearer"`
	Notes         *string         `json:"notes"`
}

type ShipmentInput struct {
	ReferenceType        string              `json:"reference_type"`
	ReferenceID          string              `json:"reference_id"`
	ShipmentScope        string              `json:"shipment_scope"`
	CourierID            int                 `json:"courier_id"`
	DriverName           *string             `json:"driver_name"`
	DriverPhone          *string             `json:"driver_phone"`
	VehiclePlateNumber   *string             `json:"vehicle_plate_number"`
	VehicleType          *string             `json:"vehicle_type"`
	CompanyID            int                 `json:"company_id"`
	SourceOutletID       *int                `json:"source_outlet_id"`
	TargetOutletID       *int                `json:"target_outlet_id"`
	VendorID             *int                `json:"vendor_id"`
	ExternalPartyName    *string             `json:"external_party_name"`
	ExternalPartyAddress *string             `json:"external_party_address"`
	ExternalPartyPhone   *string             `json:"external_party_phone"`
	OriginAddress        string              `json:"origin_address"`
	OriginCity           *string             `json:"origin_city"`
	DestinationAddress   string              `json:"destination_address"`
	DestinationCity      *string             `json:"destination_city"`
	EstimatedArrivalAt   *string             `json:"estimated_arrival_at"`
	TotalPackages        int                 `json:"total_packages"`
	TrackingNumber       *string             `json:"tracking_number"`
	Notes                *string             `json:"notes"`
	Items                []ShipmentItemInput `json:"items" validate:"required,min=1,dive"`
	FreightCosts         []FreightCostInput  `json:"freight_costs"`
}

type DeliverInput struct {
	ReceivedByName         string             `json:"received_by_name" validate:"required"`
	RecipientRelation      *string            `json:"recipient_relation"`
	SignatureImageURL      *string            `json:"signature_image_url"`
	PhotoProofURL          *string            `json:"photo_proof_url"`
	DamageEvidencePhotoURL *string            `json:"damage_evidence_photo_url"`
	Latitude               *decimal.Decimal   `json:"latitude"`
	Longitude              *decimal.Decimal   `json:"longitude"`
	Notes                  *string            `json:"notes"`
	Items                  []DeliverItemInput `json:"items"`
}

type DeliverItemInput struct {
	ID               string          `json:"id"`
	QuantityReceived decimal.Decimal `json:"quantity_received"`
	QuantityDamaged  decimal.Decimal `json:"quantity_damaged"`
}

type AllocationLine struct {
	ShipmentItemID        string          `json:"shipment_item_id"`
	ItemType              string          `json:"item_type"`
	ProductID             *int            `json:"product_id"`
	IngredientID          *int            `json:"ingredient_id"`
	ItemCode              string          `json:"item_code"`
	ItemName              string          `json:"item_name"`
	BatchID               *string         `json:"batch_id"`
	QuantityShipped       decimal.Decimal `json:"quantity_shipped"`
	UnitValueAmount       decimal.Decimal `json:"unit_value_amount"`
	WeightGram            decimal.Decimal `json:"weight_gram"`
	VolumeCubicCentimeter decimal.Decimal `json:"volume_cubic_centimeter"`
	Weight                decimal.Decimal `json:"weight"`
	PortionPercent        decimal.Decimal `json:"portion_percent"`
	AllocatedAmount       decimal.Decimal `json:"allocated_cost_amount"`
	UnitCostIncrease      decimal.Decimal `json:"unit_cost_increase"`
}

type AllocationResult struct {
	Method        string           `json:"method"`
	FreightAmount decimal.Decimal  `json:"freight_amount"`
	TotalWeight   decimal.Decimal  `json:"total_weight"`
	Lines         []AllocationLine `json:"lines"`
}

type AllocationRequest struct {
	Method         string          `json:"method"`
	FreightAmount  decimal.Decimal `json:"freight_amount"`
	FreightCostIDs []string        `json:"freight_cost_ids"`
}

type Options struct {
	Companies        []OptionItem      `json:"companies"`
	Outlets          []OutletOption    `json:"outlets"`
	Couriers         []CourierOption   `json:"couriers"`
	Vendors          []OptionItem      `json:"vendors"`
	References       []ReferenceOption `json:"references"`
	CentralWarehouse *OutletOption     `json:"central_warehouse"`
}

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

type CourierFleet struct {
	ID                 int
	Name               string
	CourierType        string
	DriverName         *string
	DriverPhone        *string
	VehiclePlateNumber *string
	VehicleType        *string
	OutletID           *int
}

type VendorSnapshot struct {
	ID      int
	Name    string
	Address string
	Phone   *string
}

// ReferenceSearchFilter is the query contract for the AJAX reference picker.
type ReferenceSearchFilter struct {
	Scope  string `query:"scope"`
	Search string `query:"q"`
	Limit  int    `query:"limit"`
}

type ReferenceItem struct {
	ID                    string  `json:"id"`
	ItemType              string  `json:"item_type"`
	ProductID             *int    `json:"product_id"`
	IngredientID          *int    `json:"ingredient_id"`
	DeviceID              *int    `json:"device_id,omitempty"`
	DeviceName            *string `json:"device_name,omitempty"`
	DeviceType            *string `json:"device_type,omitempty"`
	DeviceSerialNumber    *string `json:"device_serial_number,omitempty"`
	SerialNumber          *string `json:"serial_number,omitempty"`
	ItemCode              string  `json:"item_code"`
	ItemName              string  `json:"item_name"`
	UnitID                int     `json:"unit_id"`
	UnitCode              string  `json:"unit_code"`
	BatchID               *string `json:"batch_id"`
	BatchNumber           *string `json:"batch_number"`
	ExpiryDate            *string `json:"expiry_date"`
	QuantityReference     float64 `json:"quantity_reference"`
	QuantityShipped       float64 `json:"quantity_shipped"`
	RemainingQuantity     float64 `json:"remaining_quantity"`
	UnitValueAmount       float64 `json:"unit_value_amount"`
	WeightGram            float64 `json:"weight_gram"`
	VolumeCubicCentimeter float64 `json:"volume_cubic_centimeter"`
}

// ReferenceDetail enriches a selected document so the shipping form can show
// item identity, batch, shelf life, and remaining quantity in one call.
type ReferenceDetail struct {
	ReferenceType    string          `json:"reference_type"`
	ReferenceID      string          `json:"reference_id"`
	Number           string          `json:"number"`
	Status           string          `json:"status"`
	Scope            string          `json:"scope"`
	SourceOutletID   *int            `json:"source_outlet_id"`
	SourceOutletName *string         `json:"source_outlet_name"`
	TargetOutletID   *int            `json:"target_outlet_id"`
	TargetOutletName *string         `json:"target_outlet_name"`
	VendorID         *int            `json:"vendor_id"`
	VendorName       *string         `json:"vendor_name"`
	PartnerName      *string         `json:"partner_name"`
	PartnerAddress   *string         `json:"partner_address"`
	PartnerPhone     *string         `json:"partner_phone"`
	CompanyID        *int            `json:"company_id"`
	Items            []ReferenceItem `json:"items"`
}

// DeviceSnapshot is the canonical metadata used to validate and enrich a
// physical device line on a shipment.
type DeviceSnapshot struct {
	ID           int
	Code         string
	Name         string
	DeviceType   string
	SerialNumber *string
	UnitID       int
}

type OptionItem struct {
	ID   int    `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type OutletOption struct {
	ID                 int    `json:"id"`
	Code               string `json:"code"`
	Name               string `json:"name"`
	City               string `json:"city"`
	Address            string `json:"address"`
	IsCentralWarehouse bool   `json:"is_central_warehouse"`
}

type ReferenceOption struct {
	ID                    string   `json:"id"`
	ReferenceID           string   `json:"reference_id"`
	Number                string   `json:"number"`
	DocumentNumber        string   `json:"document_number"`
	ReferenceType         string   `json:"reference_type"`
	ReferenceTypeLabel    string   `json:"reference_type_label"`
	InferredShipmentScope string   `json:"inferred_shipment_scope"`
	Status                string   `json:"status"`
	StatusLabel           string   `json:"status_label"`
	OutletID              int      `json:"outlet_id"`
	OutletName            string   `json:"outlet_name"`
	SourceOutletID        *int     `json:"source_outlet_id"`
	SourceOutletName      *string  `json:"source_outlet_name"`
	TargetOutletID        *int     `json:"target_outlet_id"`
	TargetOutletName      *string  `json:"target_outlet_name"`
	DestinationOutletID   *int     `json:"destination_outlet_id"`
	DestinationOutletName *string  `json:"destination_outlet_name"`
	VendorID              *int     `json:"vendor_id"`
	VendorName            *string  `json:"vendor_name"`
	PartnerName           *string  `json:"partner_name"`
	PartnerAddress        *string  `json:"partner_address"`
	PartnerPhone          *string  `json:"partner_phone"`
	DocumentDate          string   `json:"document_date"`
	ItemCount             int      `json:"item_count"`
	TotalAmount           *float64 `json:"total_amount"`
}

type AuditLogRow struct {
	ID             int64          `json:"id"`
	EntityType     string         `json:"entity_type"`
	EntityID       string         `json:"entity_id"`
	DocumentNumber string         `json:"document_number"`
	Action         string         `json:"action"`
	ActorUserID    *string        `json:"actor_user_id"`
	ActorName      *string        `json:"actor_name"`
	OutletID       *int           `json:"outlet_id"`
	OutletName     *string        `json:"outlet_name"`
	Reason         *string        `json:"reason"`
	OldValues      map[string]any `json:"old_values"`
	NewValues      map[string]any `json:"new_values"`
	CreatedAt      time.Time      `json:"created_at"`
}

type AuditFilter struct {
	Search     string `query:"search"`
	EntityType string `query:"entity_type"`
	Action     string `query:"action"`
	OutletID   *int   `query:"outlet_id"`
	DateFrom   string `query:"date_from"`
	DateTo     string `query:"date_to"`
	Page       int    `query:"page"`
	Limit      int    `query:"limit"`
}
