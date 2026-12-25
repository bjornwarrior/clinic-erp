package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// VendorBillRow is one supplier invoice enriched with its Three-Way Matching
// verdict. The detail payload additionally carries the PO vs GRN vs Bill lines.
type VendorBillRow struct {
	ID                  string `json:"id"`
	VendorBillNumber    string `json:"vendor_bill_number"`
	VendorInvoiceNumber string `json:"vendor_invoice_number"`
	BillType            string `json:"bill_type"`

	PurchaseOrderID     string `json:"purchase_order_id"`
	PurchaseOrderNumber string `json:"purchase_order_number"`
	VendorID            int    `json:"vendor_id"`
	VendorName          string `json:"vendor_name"`
	BuyerCompanyID      int    `json:"buyer_company_id"`
	CompanyName         string `json:"company_name"`
	DestinationOutletID int    `json:"destination_outlet_id"`
	OutletName          string `json:"outlet_name"`

	GoodsReceiptID     *string `json:"goods_receipt_id"`
	GoodsReceiptNumber *string `json:"goods_receipt_number"`

	BillDate          string          `json:"bill_date"`
	DueDate           string          `json:"due_date"`
	GrossAmount       decimal.Decimal `json:"gross_amount"`
	DiscountAmount    decimal.Decimal `json:"discount_amount"`
	SubtotalAmount    decimal.Decimal `json:"subtotal_amount"`
	TaxAmount         decimal.Decimal `json:"tax_amount"`
	ShippingFeeAmount decimal.Decimal `json:"shipping_fee_amount"`
	TotalAmount       decimal.Decimal `json:"total_amount"`
	CreditedAmount    decimal.Decimal `json:"credited_amount"`
	PaidAmount        decimal.Decimal `json:"paid_amount"`
	RemainingAmount   decimal.Decimal `json:"remaining_amount"`

	PaymentStatus string `json:"payment_status"`

	MatchStatus         string          `json:"match_status"`
	IsQuantityMatched   bool            `json:"is_quantity_matched"`
	IsPriceMatched      bool            `json:"is_price_matched"`
	IsTaxMatched        bool            `json:"is_tax_matched"`
	PriceVarianceAmount decimal.Decimal `json:"price_variance_amount"`
	QuantityVariance    decimal.Decimal `json:"quantity_variance"`
	QuantityOrdered     decimal.Decimal `json:"quantity_ordered"`
	QuantityAccepted    decimal.Decimal `json:"quantity_accepted"`

	DiscrepancyNotes *string    `json:"discrepancy_notes"`
	VerifiedByUserID *string    `json:"verified_by_user_id"`
	VerifiedByName   *string    `json:"verified_by_name"`
	VerifiedAt       *time.Time `json:"verified_at"`

	CreatedByUserID string    `json:"created_by_user_id"`
	CreatedByName   *string   `json:"created_by_name"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`

	Items     []VendorBillItemComparison `json:"items,omitempty"`
	Shipments []VendorBillShipmentRow    `json:"shipments,omitempty"`
}

// VendorBillShipmentRow is one shipment claim linked to a vendor bill. FREIGHT
// bills use it to track the accrued freight they settle and the billed amount
// per shipment; GOODS bills record the accrued portion consumed by shipping.
type VendorBillShipmentRow struct {
	ID               string          `json:"id"`
	VendorBillID     string          `json:"vendor_bill_id"`
	ShipmentID       string          `json:"shipment_id"`
	ShipmentNumber   string          `json:"shipment_number"`
	ReferenceType    string          `json:"reference_type"`
	ReferenceNumber  string          `json:"reference_number"`
	CourierName      string          `json:"courier_name"`
	CourierType      string          `json:"courier_type"`
	SourceOutletID   *int            `json:"source_outlet_id"`
	SourceOutletName *string         `json:"source_outlet_name"`
	TargetOutletID   *int            `json:"target_outlet_id"`
	TargetOutletName *string         `json:"target_outlet_name"`
	AccruedAmount    decimal.Decimal `json:"accrued_amount"`
	BilledAmount     decimal.Decimal `json:"billed_amount"`
	VarianceAmount   decimal.Decimal `json:"variance_amount"`
	CreatedAt        time.Time       `json:"created_at"`
}

// VendorBillItemComparison is one side-by-side PO / GRN / Bill line for the
// Finance verification modal.
type VendorBillItemComparison struct {
	ItemType     string          `json:"item_type"`
	ProductID    *int            `json:"product_id"`
	IngredientID *int            `json:"ingredient_id"`
	ItemCode     string          `json:"item_code"`
	ItemName     string          `json:"item_name"`
	UnitID       int             `json:"unit_id"`
	UnitCode     string          `json:"unit_code"`
	UnitName     string          `json:"unit_name"`
	UnitPrice       decimal.Decimal `json:"unit_price"`
	GrossUnitPrice  decimal.Decimal `json:"gross_unit_price"`
	DiscountAmount  decimal.Decimal `json:"discount_amount"`
	DiscountPercent decimal.Decimal `json:"discount_percent"`
	NetUnitPrice    decimal.Decimal `json:"net_unit_price"`
	LineSubtotal    decimal.Decimal `json:"line_subtotal"`
	TaxRate         decimal.Decimal `json:"tax_rate"`
	TaxAmount       decimal.Decimal `json:"tax_amount"`
	LineTotal       decimal.Decimal `json:"line_total"`

	QuantityOrdered  decimal.Decimal `json:"quantity_ordered"`
	QuantityAccepted decimal.Decimal `json:"quantity_accepted"`
	QuantityBilled   decimal.Decimal `json:"quantity_billed"`

	PurchaseOrderValue decimal.Decimal `json:"purchase_order_value"`
	ReceivedValue      decimal.Decimal `json:"received_value"`
	BilledValue        decimal.Decimal `json:"billed_value"`
	ExpectedTax        decimal.Decimal `json:"expected_tax"`
	ValueVariance      decimal.Decimal `json:"value_variance"`
}

// VendorBillInput is the create payload for POST /purchasing/bills.
type VendorBillInput struct {
	VendorInvoiceNumber string          `json:"vendor_invoice_number"`
	BillType            string          `json:"bill_type"`
	PurchaseOrderID     string          `json:"purchase_order_id"`
	ShipmentIDs         []string        `json:"shipment_ids"`
	VendorID            int             `json:"vendor_id"`
	BuyerCompanyID      int             `json:"buyer_company_id"`
	BillDate            string          `json:"bill_date"`
	DueDate             string          `json:"due_date"`
	SubtotalAmount      decimal.Decimal `json:"subtotal_amount"`
	TaxAmount           decimal.Decimal `json:"tax_amount"`
	ShippingFeeAmount   decimal.Decimal `json:"shipping_fee_amount"`
	TotalAmount         decimal.Decimal `json:"total_amount"`
}

// CancelVendorBillInput carries the mandatory reason for cancelling a bill.
type CancelVendorBillInput struct {
	Reason     string `json:"reason"`
	VoidReason string `json:"void_reason"`
}

// FreightShipmentContext is the shipment snapshot needed to validate and bill
// expedition freight in a single transaction.
type FreightShipmentContext struct {
	ShipmentID       string
	ShipmentNumber   string
	ReferenceType    string
	ReferenceNumber  string
	Status           string
	CompanyID        int
	CompanyName      string
	CourierID        int
	CourierName      string
	CourierType      string
	VendorID         *int
	VendorName       *string
	SourceOutletID   *int
	SourceOutletName *string
	TargetOutletID   *int
	TargetOutletName *string
	OutletID         int
	OutletName       string
	BuyerFreight     decimal.Decimal
	ActiveBillID     *string
	ActiveBillType   *string
	ActiveBillNumber *string
}

// VendorBillFilter is the query contract for GET /purchasing/bills.
type VendorBillFilter struct {
	Search         string `query:"search"`
	BillType       string `query:"bill_type"`
	OutletID       *int   `query:"outlet_id"`
	VendorID       *int   `query:"vendor_id"`
	BuyerCompanyID *int   `query:"buyer_company_id"`
	PaymentStatus  string `query:"payment_status"`
	MatchStatus    string `query:"match_status"`
	DateFrom       string `query:"date_from"`
	DateTo         string `query:"date_to"`
	Page           int    `query:"page"`
	Limit          int    `query:"limit"`
	SortBy         string `query:"sort_by"`
	SortDir        string `query:"sort_dir"`
}

// VendorBillSummary powers the four Finance KPI cards and uses exactly the
// same WHERE clause as the bill list.
type VendorBillSummary struct {
	TotalBills                int64           `json:"total_bills"`
	UnpaidBillCount           int64           `json:"unpaid_bill_count"`
	DiscrepancyOrPendingCount int64           `json:"discrepancy_or_pending_count"`
	OverdueOrDueSoonCount     int64           `json:"overdue_or_due_soon_count"`
	TotalPayableAmount        decimal.Decimal `json:"total_payable_amount"`
	TotalPaidThisMonthAmount  decimal.Decimal `json:"total_paid_this_month_amount"`
}

// ForceApproveInput carries the mandatory justification for a forced approval.
type ForceApproveInput struct {
	DiscrepancyNotes string `json:"discrepancy_notes"`
}

// PurchaseOrderMatchLine is one PO line with its accepted receipt quantity.
type PurchaseOrderMatchLine struct {
	ID                string
	ItemType          string
	ProductID         *int
	IngredientID      *int
	DeviceType        *string
	DeviceName        *string
	DeviceBrand       *string
	DeviceModel       *string
	ReferenceDeviceID *int
	ItemCode          string
	ItemName          string
	UnitID            int
	UnitCode          string
	UnitName          string
	QuantityOrdered   decimal.Decimal
	UnitPrice         decimal.Decimal
	DiscountAmount    decimal.Decimal
	TaxRate           decimal.Decimal
	QuantityAccepted  decimal.Decimal
}

// PurchaseOrderMatchContext is the PO snapshot consumed by the matching engine.
type PurchaseOrderMatchContext struct {
	OrderID             string
	OrderNumber         string
	VendorID            int
	VendorName          string
	BuyerCompanyID      int
	DestinationOutletID int
	LatestReceiptID     *string
	Lines               []PurchaseOrderMatchLine
}

// ThreeWayMatchEvaluation is the computed verdict persisted to
// purchasing.three_way_matches.
type ThreeWayMatchEvaluation struct {
	GoodsReceiptID      *string
	IsQuantityMatched   bool
	IsPriceMatched      bool
	IsTaxMatched        bool
	MatchStatus         string
	PriceVarianceAmount decimal.Decimal
	QuantityVariance    decimal.Decimal
}

// BillingOrderOption is a billable PO with the received value pre-computed so
// the Finance modal can prefill the draft invoice.
type BillingOrderOption struct {
	PurchaseOrderID                string          `json:"purchase_order_id"`
	PurchaseOrderNumber            string          `json:"purchase_order_number"`
	VendorID                       int             `json:"vendor_id"`
	VendorName                     string          `json:"vendor_name"`
	BuyerCompanyID                 int             `json:"buyer_company_id"`
	CompanyName                    string          `json:"company_name"`
	DestinationOutletID            int             `json:"destination_outlet_id"`
	OutletName                     string          `json:"outlet_name"`
	Status                         string          `json:"status"`
	StatusLabel                    string          `json:"status_label,omitempty"`
	ItemCount                      int             `json:"item_count"`
	SubtotalAmount                 decimal.Decimal `json:"subtotal_amount"`
	TaxAmount                      decimal.Decimal `json:"tax_amount"`
	TotalAmount                    decimal.Decimal `json:"total_amount"`
	QuantityOrdered                decimal.Decimal `json:"quantity_ordered"`
	QuantityAccepted               decimal.Decimal `json:"quantity_accepted"`
	ReceivedValue                  decimal.Decimal `json:"received_value"`
	ExpectedTax                    decimal.Decimal `json:"expected_tax"`
	GoodsReceiptCount              int             `json:"goods_receipt_count"`
	GRNCount                       int             `json:"grn_count"`
	PaymentTerms                   *string         `json:"payment_terms"`
	NormalPaymentTermDays          int             `json:"normal_payment_term_days"`
	DiscountPaymentTermDays        int             `json:"discount_payment_term_days"`
	EarlyPaymentDiscountPercentage decimal.Decimal `json:"early_payment_discount_percentage"`
	CreatedAt                      time.Time       `json:"created_at"`
}
