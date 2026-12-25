package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// PurchaseRequestRow is one Purchase Request header enriched with the human
// readable labels used by the workspace table.
type PurchaseRequestRow struct {
	ID                       string                   `json:"id"`
	PurchaseRequestNumber    string                   `json:"purchase_request_number"`
	RequestedByUserID        string                   `json:"requested_by_user_id"`
	RequesterName            string                   `json:"requester_name"`
	RequestingDepartmentID   int                      `json:"requesting_department_id"`
	DepartmentName           string                   `json:"department_name"`
	DestinationOutletID      int                      `json:"destination_outlet_id"`
	OutletName               string                   `json:"outlet_name"`
	BuyerCompanyID           int                      `json:"buyer_company_id"`
	CompanyName              string                   `json:"company_name"`
	Purpose                  string                   `json:"purpose"`
	Urgency                  string                   `json:"urgency"`
	Priority                 string                   `json:"priority"`
	ExpectedDeliveryDate     *string                  `json:"expected_delivery_date"`
	Notes                    *string                  `json:"notes"`
	Status                   string                   `json:"status"`
	ApprovalLevel1ByUserID   *string                  `json:"approval_level_1_by_user_id"`
	ApprovalLevel1ByName     *string                  `json:"approval_level_1_by_name"`
	ApprovalLevel1At         *time.Time               `json:"approval_level_1_at"`
	ApprovalLevel2ByUserID   *string                  `json:"approval_level_2_by_user_id"`
	ApprovalLevel2ByName     *string                  `json:"approval_level_2_by_name"`
	ApprovalLevel2At         *time.Time               `json:"approval_level_2_at"`
	RejectionReason          *string                  `json:"rejection_reason"`
	ItemCount                int                      `json:"item_count"`
	TotalQuantityRequested   decimal.Decimal          `json:"total_quantity_requested"`
	TotalQuantityOrdered     decimal.Decimal          `json:"total_quantity_ordered"`
	SourceItemRequestNumbers []string                 `json:"source_item_request_numbers"`
	HasActivePO              bool                     `json:"has_active_po"`
	Items                    []PurchaseRequestItemRow `json:"items,omitempty"`
	CreatedAt                time.Time                `json:"created_at"`
	UpdatedAt                time.Time                `json:"updated_at"`
}

// PurchaseRequestItemRow is one requested line with its remaining quantity.
type PurchaseRequestItemRow struct {
	ID                string          `json:"id"`
	PurchaseRequestID string          `json:"purchase_request_id"`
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
	QuantityRequested decimal.Decimal `json:"quantity_requested"`
	QuantityOrdered   decimal.Decimal `json:"quantity_ordered"`
	RemainingQuantity decimal.Decimal `json:"remaining_quantity"`
	BuyerCompanyID    int             `json:"buyer_company_id"`
	Notes             *string         `json:"notes"`
	CreatedAt         time.Time       `json:"created_at"`
}

// PurchaseRequestItemInput is one line sent by the UI.
type PurchaseRequestItemInput struct {
	ItemType          string          `json:"item_type"`
	ProductID         *int            `json:"product_id"`
	IngredientID      *int            `json:"ingredient_id"`
	DeviceType        *string         `json:"device_type"`
	DeviceName        *string         `json:"device_name"`
	DeviceBrand       *string         `json:"device_brand"`
	DeviceModel       *string         `json:"device_model"`
	ReferenceDeviceID *int            `json:"reference_device_id"`
	UnitID            int             `json:"unit_id"`
	QuantityRequested decimal.Decimal `json:"quantity_requested"`
	BuyerCompanyID    int             `json:"buyer_company_id"`
	Notes             *string         `json:"notes"`
}

// PurchaseRequestInput is the create/update payload for a draft PR.
type PurchaseRequestInput struct {
	RequestingDepartmentID int                        `json:"requesting_department_id"`
	DestinationOutletID    int                        `json:"destination_outlet_id"`
	BuyerCompanyID         int                        `json:"buyer_company_id"`
	Purpose                string                     `json:"purpose"`
	Urgency                string                     `json:"urgency"`
	Priority               string                     `json:"priority"`
	ExpectedDeliveryDate   *string                    `json:"expected_delivery_date"`
	Notes                  *string                    `json:"notes"`
	Items                  []PurchaseRequestItemInput `json:"items"`
}

// PurchaseRequestFilter is the query contract for GET /purchasing/requests.
type PurchaseRequestFilter struct {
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

// PurchaseRequestSummary powers the four KPI cards.
type PurchaseRequestSummary struct {
	TotalRequests   int64 `json:"total_requests"`
	PendingApproval int64 `json:"pending_approval"`
	UrgentRequests  int64 `json:"urgent_requests"`
	ReadyForOrder   int64 `json:"ready_for_order"`
}

// PurchaseRequestActionInput covers reject/cancel reasons.
type PurchaseRequestActionInput struct {
	Reason *string `json:"reason"`
}
