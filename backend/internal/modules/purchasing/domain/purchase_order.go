package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// PurchaseOrderRow is one Purchase Order header enriched for the workspace.
type PurchaseOrderRow struct {
	ID                             string                   `json:"id"`
	PurchaseOrderNumber            string                   `json:"purchase_order_number"`
	VendorID                       int                      `json:"vendor_id"`
	VendorName                     string                   `json:"vendor_name"`
	BuyerCompanyID                 int                      `json:"buyer_company_id"`
	CompanyName                    string                   `json:"company_name"`
	DestinationOutletID            int                      `json:"destination_outlet_id"`
	OutletName                     string                   `json:"outlet_name"`
	PurchaseRequestID              *string                  `json:"purchase_request_id"`
	PurchaseRequestNumbers         []string                 `json:"purchase_request_numbers"`
	CurrencyCode                   string                   `json:"currency_code"`
	ExchangeRate                   decimal.Decimal          `json:"exchange_rate"`
	GrossAmount                    decimal.Decimal          `json:"gross_amount"`
	SubtotalAmount                 decimal.Decimal          `json:"subtotal_amount"`
	DiscountAmount                 decimal.Decimal          `json:"discount_amount"`
	ItemDiscountAmount             decimal.Decimal          `json:"item_discount_amount"`
	TaxAmount                      decimal.Decimal          `json:"tax_amount"`
	TotalAmount                    decimal.Decimal          `json:"total_amount"`
	Status                         string                   `json:"status"`
	ExpectedDeliveryDate           *string                  `json:"expected_delivery_date"`
	PaymentTerms                   *string                  `json:"payment_terms"`
	Notes                          *string                  `json:"notes"`
	CreatedByUserID                string                   `json:"created_by_user_id"`
	CreatedByName                  *string                  `json:"created_by_name"`
	ApprovedByUserID               *string                  `json:"approved_by_user_id"`
	ApprovedByName                 *string                  `json:"approved_by_name"`
	ApprovedAt                     *time.Time               `json:"approved_at"`
	SubmittedAt                    *time.Time               `json:"submitted_at"`
	SubmittedByName                *string                  `json:"submitted_by_name"`
	CancelledAt                    *time.Time               `json:"cancelled_at"`
	RejectedReason                 *string                  `json:"rejected_reason"`
	ItemRequestNumbers             []string                 `json:"item_request_numbers"`
	OrderDiscountRuleID            *string                  `json:"order_discount_rule_id"`
	OrderDiscountPercentage        decimal.Decimal          `json:"order_discount_percentage"`
	OrderDiscountAmount            decimal.Decimal          `json:"order_discount_amount"`
	EarlyPaymentRuleID             *string                  `json:"early_payment_rule_id"`
	NormalPaymentTermDays          int                      `json:"normal_payment_term_days"`
	DiscountPaymentTermDays        int                      `json:"discount_payment_term_days"`
	EarlyPaymentDiscountPercentage decimal.Decimal          `json:"early_payment_discount_percentage"`
	AppliedDiscounts               []AppliedDiscountRow     `json:"applied_discounts,omitempty"`
	ItemCount                      int                      `json:"item_count"`
	TotalQuantityOrdered           decimal.Decimal          `json:"total_quantity_ordered"`
	TotalQuantityReceived          decimal.Decimal          `json:"total_quantity_received"`
	TotalOrderedQty                decimal.Decimal          `json:"total_ordered_qty"`
	TotalReceivedQty               decimal.Decimal          `json:"total_received_qty"`
	TotalRemainingQty              decimal.Decimal          `json:"total_remaining_qty"`
	ShipmentID                     *string                  `json:"shipment_id"`
	HasActiveGRN                   bool                     `json:"has_active_grn"`
	GRNID                          *string                  `json:"grn_id"`
	GRNNumber                      *string                  `json:"grn_number"`
	StatusLabel                    string                   `json:"status_label,omitempty"`
	HasDeliveryFreight             bool                     `json:"has_delivery_freight"`
	DeliveryFreightTotal           decimal.Decimal          `json:"delivery_freight_total"`
	LinkedShipments                []LinkedDeliveryShipment `json:"linked_shipments,omitempty"`
	Items                          []PurchaseOrderItemRow   `json:"items,omitempty"`
	Receipts                       []GoodsReceiptRow        `json:"receipts,omitempty"`
	CreatedAt                      time.Time                `json:"created_at"`
	UpdatedAt                      time.Time                `json:"updated_at"`
}

// LinkedDeliveryShipment carries POD receipt quantities and freight info from
// delivery.shipments so GRN creation can prefill physical quantities and lock
// duplicate shipping costs.
type LinkedDeliveryShipment struct {
	ID             string                       `json:"id"`
	ShipmentNumber string                       `json:"shipment_number"`
	Status         string                       `json:"status"`
	StatusLabel    string                       `json:"status_label"`
	CourierID      int                          `json:"courier_id"`
	CourierName    string                       `json:"courier_name"`
	TrackingNumber *string                      `json:"tracking_number"`
	DeliveredAt    *time.Time                   `json:"delivered_at"`
	ReceivedByName *string                      `json:"received_by_name"`
	FreightTotal   decimal.Decimal              `json:"freight_total"`
	Items          []LinkedDeliveryShipmentItem `json:"items"`
}

// LinkedDeliveryShipmentItem is one POD-verified shipment line.
type LinkedDeliveryShipmentItem struct {
	ItemType         string          `json:"item_type"`
	ProductID        *int            `json:"product_id"`
	IngredientID     *int            `json:"ingredient_id"`
	DeviceID         *int            `json:"device_id"`
	UnitID           int             `json:"unit_id"`
	QuantityShipped  decimal.Decimal `json:"quantity_shipped"`
	QuantityReceived decimal.Decimal `json:"quantity_received"`
	QuantityDamaged  decimal.Decimal `json:"quantity_damaged"`
}

// PurchaseOrderItemRow is one ordered line.
type PurchaseOrderItemRow struct {
	ID                    string          `json:"id"`
	PurchaseOrderID       string          `json:"purchase_order_id"`
	PurchaseRequestItemID *string         `json:"purchase_request_item_id"`
	ItemType              string          `json:"item_type"`
	ProductID             *int            `json:"product_id"`
	IngredientID          *int            `json:"ingredient_id"`
	DeviceType            *string         `json:"device_type,omitempty"`
	DeviceName            *string         `json:"device_name,omitempty"`
	DeviceBrand           *string         `json:"device_brand,omitempty"`
	DeviceModel           *string         `json:"device_model,omitempty"`
	ReferenceDeviceID     *int            `json:"reference_device_id,omitempty"`
	ItemCode              string          `json:"item_code"`
	ItemName              string          `json:"item_name"`
	UnitID                int             `json:"unit_id"`
	UnitCode              string          `json:"unit_code"`
	UnitName              string          `json:"unit_name"`
	QuantityOrdered       decimal.Decimal `json:"quantity_ordered"`
	UnitPrice             decimal.Decimal `json:"unit_price"`
	GrossAmount           decimal.Decimal `json:"gross_amount"`
	DiscountAmount        decimal.Decimal `json:"discount_amount"`
	DiscountPercent       decimal.Decimal `json:"discount_percent"`
	TaxRate               decimal.Decimal `json:"tax_rate"`
	TaxAmount             decimal.Decimal `json:"tax_amount"`
	SubtotalAmount        decimal.Decimal `json:"subtotal_amount"`
	LineTotal             decimal.Decimal `json:"line_total"`
	QuantityReceived      decimal.Decimal `json:"quantity_received"`
	QuantityAccepted      decimal.Decimal `json:"quantity_accepted"`
	QuantityRejected      decimal.Decimal `json:"quantity_rejected"`
	RejectedSettledQty    decimal.Decimal `json:"rejected_settled_qty"`
	RejectedUnsettledQty  decimal.Decimal `json:"rejected_unsettled_qty"`
	RemainingQuantity     decimal.Decimal `json:"remaining_quantity"`
	BuyerCompanyID        int             `json:"buyer_company_id"`
	WeightGram            decimal.Decimal `json:"weight_gram"`
	VolumeCubicCentimeter decimal.Decimal `json:"volume_cubic_centimeter"`
	CreatedAt             time.Time       `json:"created_at"`
	UpdatedAt             time.Time       `json:"updated_at"`
}

// PurchaseOrderItemInput is one ordered line sent by the UI.
type PurchaseOrderItemInput struct {
	PurchaseRequestItemID *string         `json:"purchase_request_item_id"`
	ItemType              string          `json:"item_type"`
	ProductID             *int            `json:"product_id"`
	IngredientID          *int            `json:"ingredient_id"`
	DeviceType            *string         `json:"device_type"`
	DeviceName            *string         `json:"device_name"`
	DeviceBrand           *string         `json:"device_brand"`
	DeviceModel           *string         `json:"device_model"`
	ReferenceDeviceID     *int            `json:"reference_device_id"`
	UnitID                int             `json:"unit_id"`
	QuantityOrdered       decimal.Decimal `json:"quantity_ordered"`
	UnitPrice             decimal.Decimal `json:"unit_price"`
	GrossAmount           decimal.Decimal `json:"gross_amount"`
	DiscountAmount        decimal.Decimal `json:"discount_amount"`
	DiscountPercent       decimal.Decimal `json:"discount_percent"`
	TaxRate               decimal.Decimal `json:"tax_rate"`
	TaxAmount             decimal.Decimal `json:"tax_amount"`
	SubtotalAmount        decimal.Decimal `json:"subtotal_amount"`
	LineTotal             decimal.Decimal `json:"line_total"`
	BuyerCompanyID        int             `json:"buyer_company_id"`
}

// PurchaseOrderInput is the create/update payload for a draft PO.
type PurchaseOrderInput struct {
	VendorID                       int                      `json:"vendor_id"`
	BuyerCompanyID                 int                      `json:"buyer_company_id"`
	DestinationOutletID            int                      `json:"destination_outlet_id"`
	PurchaseRequestIDs             []string                 `json:"purchase_request_ids"`
	CurrencyCode                   string                   `json:"currency_code"`
	ExchangeRate                   decimal.Decimal          `json:"exchange_rate"`
	ExpectedDeliveryDate           *string                  `json:"expected_delivery_date"`
	PaymentTerms                   *string                  `json:"payment_terms"`
	Notes                          *string                  `json:"notes"`
	OrderDiscountRuleID            *string                  `json:"order_discount_rule_id"`
	OrderDiscountPercentage        decimal.Decimal          `json:"order_discount_percentage"`
	OrderDiscountAmount            decimal.Decimal          `json:"order_discount_amount"`
	EarlyPaymentRuleID             *string                  `json:"early_payment_rule_id"`
	NormalPaymentTermDays          int                      `json:"normal_payment_term_days"`
	DiscountPaymentTermDays        int                      `json:"discount_payment_term_days"`
	EarlyPaymentDiscountPercentage decimal.Decimal          `json:"early_payment_discount_percentage"`
	AppliedDiscounts               []AppliedDiscountInput   `json:"applied_discounts"`
	Items                          []PurchaseOrderItemInput `json:"items"`
}

// PurchaseOrderFilter is the query contract for GET /purchasing/orders.
type PurchaseOrderFilter struct {
	Search         string `query:"search"`
	OutletID       *int   `query:"outlet_id"`
	VendorID       *int   `query:"vendor_id"`
	BuyerCompanyID *int   `query:"buyer_company_id"`
	Status         string `query:"status"`
	DateFrom       string `query:"date_from"`
	DateTo         string `query:"date_to"`
	Page           int    `query:"page"`
	Limit          int    `query:"limit"`
	SortBy         string `query:"sort_by"`
	SortDir        string `query:"sort_dir"`
}

// PurchaseOrderSummary powers the four KPI cards.
type PurchaseOrderSummary struct {
	TotalOrders     int64           `json:"total_orders"`
	PendingApproval int64           `json:"pending_approval"`
	PendingReceipt  int64           `json:"pending_receipt"`
	TotalOrderValue decimal.Decimal `json:"total_order_value"`
}
