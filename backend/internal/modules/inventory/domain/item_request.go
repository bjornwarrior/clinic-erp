package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

type ItemRequestItemRow struct {
	ID                string          `json:"id"`
	ItemRequestID     string          `json:"item_request_id"`
	ItemType          string          `json:"item_type"`
	ProductID         *int            `json:"product_id"`
	IngredientID      *int            `json:"ingredient_id"`
	DeviceType        *string         `json:"device_type,omitempty"`
	DeviceName        *string         `json:"device_name,omitempty"`
	DeviceBrand       *string         `json:"device_brand,omitempty"`
	DeviceModel       *string         `json:"device_model,omitempty"`
	ReferenceDeviceID *int            `json:"reference_device_id,omitempty"`
	ItemCode          string          `json:"item_code"`
	ItemName          string          `json:"item_name"`
	UnitID            int             `json:"unit_id"`
	UnitCode          string          `json:"unit_code"`
	UnitName          string          `json:"unit_name"`
	QuantityRequested   decimal.Decimal `json:"quantity_requested"`
	QuantityTransferred decimal.Decimal `json:"quantity_transferred"`
	QuantityPurchased   decimal.Decimal `json:"quantity_purchased"`
	QuantityDelivered   decimal.Decimal `json:"quantity_delivered"`
	RemainingQuantity   decimal.Decimal `json:"remaining_quantity"`
	Notes               *string         `json:"notes"`
	RealATP             decimal.Decimal `json:"real_atp"`
	SourceOutletID      *int            `json:"source_outlet_id"`
	CreatedAt           time.Time       `json:"created_at"`
}

type ItemRequestRow struct {
	ID                         string               `json:"id"`
	ItemRequestNumber          string               `json:"item_request_number"`
	RequestingOutletID         int                  `json:"requesting_outlet_id"`
	RequestingOutletName       string               `json:"requesting_outlet_name"`
	RequestingDepartmentID     int                  `json:"requesting_department_id"`
	DepartmentName             string               `json:"department_name"`
	RequestedByUserID          string               `json:"requested_by_user_id"`
	RequestedByName            *string              `json:"requested_by_name"`
	RequestedByRole            *string              `json:"requested_by_role"`
	Purpose                    string               `json:"purpose"`
	Urgency                    string               `json:"urgency"`
	NeededByDate               *string              `json:"needed_by_date"`
	Notes                      *string              `json:"notes"`
	Status                     string               `json:"status"`
	ValidatedByManagerUserID   *string              `json:"validated_by_manager_user_id"`
	ValidatedByName            *string              `json:"validated_by_manager_name"`
	ValidatedAt                *time.Time           `json:"validated_by_manager_at"`
	ApprovedByHeadOfficeUserID *string              `json:"approved_by_head_office_user_id"`
	ApprovedByName             *string              `json:"approved_by_head_office_name"`
	ApprovedAt                 *time.Time           `json:"approved_by_head_office_at"`
	RejectionReason            *string              `json:"rejection_reason"`
	ForwardedToPurchasingAt    *time.Time           `json:"forwarded_to_purchasing_at"`
	ForwardNotes               *string              `json:"forward_notes"`
	CreatedAt                  time.Time            `json:"created_at"`
	UpdatedAt                  time.Time            `json:"updated_at"`
	ItemCount                  int                  `json:"item_count"`
	TotalRequestedQuantity     decimal.Decimal      `json:"total_requested_quantity"`
	Items                      []ItemRequestItemRow `json:"items,omitempty"`
	Fulfillments               []FulfillmentRow     `json:"fulfillments,omitempty"`
}

type FulfillmentRow struct {
	ID                    string          `json:"id"`
	ItemRequestID         string          `json:"item_request_id"`
	ItemRequestItemID     string          `json:"item_request_item_id"`
	FulfillmentChannel    string          `json:"fulfillment_channel"`
	SourceOutletID        *int            `json:"source_outlet_id"`
	StockTransferID       *string         `json:"stock_transfer_id"`
	StockTransferNumber   *string         `json:"stock_transfer_number"`
	PurchaseRequestID     *string         `json:"purchase_request_id"`
	PurchaseRequestNumber *string         `json:"purchase_request_number"`
	RequestedItemType     string          `json:"requested_item_type"`
	RequestedProductID    *int            `json:"requested_product_id"`
	RequestedIngredientID *int            `json:"requested_ingredient_id"`
	FulfilledItemType     string          `json:"fulfilled_item_type"`
	FulfilledProductID    *int            `json:"fulfilled_product_id"`
	FulfilledIngredientID *int            `json:"fulfilled_ingredient_id"`
	FulfilledItemName     string          `json:"fulfilled_item_name"`
	UnitID                int             `json:"unit_id"`
	AllocatedQuantity     decimal.Decimal `json:"allocated_quantity"`
	IsSubstituted         bool            `json:"is_substituted"`
	SubstitutionReason    *string         `json:"substitution_reason"`
	CreatedAt             time.Time       `json:"created_at"`
}

type ItemRequestFilter struct {
	Search       string `query:"search"`
	OutletID     *int   `query:"outlet_id"`
	DepartmentID *int   `query:"department_id"`
	Urgency      string `query:"urgency"`
	Status       string `query:"status"`
	DateFrom     string `query:"date_from"`
	DateTo       string `query:"date_to"`
	Page         int    `query:"page"`
	Limit        int    `query:"limit"`
	SortBy       string `query:"sort_by"`
	SortDir      string `query:"sort_dir"`
}

type ItemRequestSummary struct {
	PendingValidation  int64 `json:"pending_validation"`
	ReadyToProcess     int64 `json:"ready_to_process"`
	PartiallyFulfilled int64 `json:"partially_fulfilled"`
	FulfilledThisMonth int64 `json:"fulfilled_this_month"`
}

type ItemRequestItemInput struct {
	ItemType          string          `json:"item_type"`
	ProductID         *int            `json:"product_id"`
	IngredientID      *int            `json:"ingredient_id"`
	DeviceType        *string         `json:"device_type"`
	DeviceName        *string         `json:"device_name"`
	DeviceBrand       *string         `json:"device_brand"`
	DeviceModel       *string         `json:"device_model"`
	ReferenceDeviceID *int            `json:"reference_device_id"`
	UnitID            int             `json:"unit_id"`
	Quantity          decimal.Decimal `json:"quantity_requested"`
	Notes             *string         `json:"notes"`
}

type ItemRequestInput struct {
	RequestingOutletID     int                    `json:"requesting_outlet_id"`
	RequestingDepartmentID int                    `json:"requesting_department_id"`
	Purpose                string                 `json:"purpose"`
	Urgency                string                 `json:"urgency"`
	NeededByDate           *string                `json:"needed_by_date"`
	Notes                  *string                `json:"notes"`
	Items                  []ItemRequestItemInput `json:"items"`
}

type FulfillAllocationInput struct {
	ItemRequestItemID       string          `json:"item_request_item_id"`
	Channel                 string          `json:"channel"`
	Quantity                decimal.Decimal `json:"quantity"`
	SourceOutletID          *int            `json:"source_outlet_id"`
	TargetTransferID        *string         `json:"target_stock_transfer_id"`
	TargetPurchaseRequestID *string         `json:"target_purchase_request_id"`
	FulfilledItemType       string          `json:"fulfilled_item_type"`
	FulfilledProductID      *int            `json:"fulfilled_product_id"`
	FulfilledIngredientID   *int            `json:"fulfilled_ingredient_id"`
	FulfilledDeviceID       *int            `json:"fulfilled_device_id"`
	FulfilledDeviceIDs      []int           `json:"fulfilled_device_ids"`
	UnitID                  int             `json:"unit_id"`
	SubstitutionReason      *string         `json:"substitution_reason"`
}

type FulfillInput struct {
	Notes       *string                  `json:"notes"`
	Allocations []FulfillAllocationInput `json:"allocations"`
}

type TriageFilter struct {
	Search         string `query:"search"`
	OutletID       *int   `query:"outlet_id"`
	SourceOutletID *int   `query:"source_outlet_id"`
	Status         string `query:"status"`
	Forwarded      *bool  `query:"forwarded"`
	DateFrom       string `query:"date_from"`
	DateTo         string `query:"date_to"`
	Page           int    `query:"page"`
	Limit          int    `query:"limit"`
	SortBy         string `query:"sort_by"`
	SortDir        string `query:"sort_dir"`
}

type ItemRequestOptions struct {
	Outlets          []OutletOption     `json:"outlets"`
	Departments      []DepartmentOption `json:"departments"`
	Companies        []CompanyOption    `json:"companies"`
	CentralWarehouse *OutletOption      `json:"central_warehouse"`
}

type OutletOption struct {
	ID                    int    `json:"id"`
	Code                  string `json:"code"`
	Name                  string `json:"name"`
	City                  string `json:"city"`
	CompanyID             int    `json:"company_id"`
	IsCentralWarehouse    bool   `json:"is_central_warehouse"`
	DefaultSourceOutletID *int   `json:"default_source_outlet_id"`
}

type DepartmentOption struct {
	ID        int    `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	CompanyID int    `json:"company_id"`
}

type CompanyOption struct {
	ID   int    `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type ForwardInput struct {
	Notes string `json:"notes"`
}

type BulkPurchaseRequestInput struct {
	LineIDs                []string                       `json:"line_ids"`
	DestinationOutletID    int                            `json:"destination_outlet_id"`
	BuyerCompanyID         int                            `json:"buyer_company_id"`
	RequestingDepartmentID int                            `json:"requesting_department_id"`
	Urgency                string                         `json:"urgency"`
	ExpectedDeliveryDate   *string                        `json:"expected_delivery_date"`
	Notes                  *string                        `json:"notes"`
	Items                  []BulkPurchaseRequestItemInput `json:"items"`
}

// BulkPurchaseRequestItemInput allows the client to convert an explicit line
// quantity while keeping the triage lines as the source of truth.
type BulkPurchaseRequestItemInput struct {
	ItemRequestItemID string          `json:"item_request_item_id"`
	Quantity          decimal.Decimal `json:"quantity"`
}

type BulkTransferInput struct {
	LineIDs        []string `json:"line_ids"`
	SourceOutletID int      `json:"source_outlet_id"`
	// DeviceIDs is the flat list of concrete perangkat units picked in the
	// triage picker. It is consumed in order by the DEVICE lines so one unit
	// is never allocated twice inside the same bulk payload.
	DeviceIDs []int    `json:"device_ids"`
	Notes     *string  `json:"notes"`
}

// TriageDeviceUnit is one spare perangkat unit offered by the triage picker:
// available at the source warehouse, not installed in a room and not locked by
// another transfer.
type TriageDeviceUnit struct {
	ID                int     `json:"id"`
	DeviceCode        string  `json:"device_code"`
	DeviceName        string  `json:"device_name"`
	DeviceType        string  `json:"device_type"`
	DeviceBrand       *string `json:"device_brand"`
	DeviceModel       *string `json:"device_model"`
	SerialNumber      *string `json:"serial_number"`
	OperationalStatus string  `json:"operational_status"`
}

type BulkTriageResult struct {
	PurchaseRequestID     string   `json:"purchase_request_id,omitempty"`
	PurchaseRequestNumber string   `json:"purchase_request_number,omitempty"`
	TransferIDs           []string `json:"transfer_ids"`
	TransferNumbers       []string `json:"transfer_numbers"`
	LineCount             int      `json:"line_count"`
}

type ReasonInput struct {
	Reason *string `json:"reason"`
}
