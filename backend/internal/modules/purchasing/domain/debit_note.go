package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// DebitNoteRow is one supplier return / debit note header enriched for the
// purchasing workspace.
type DebitNoteRow struct {
	ID                 string  `json:"id"`
	DebitNoteNumber    string  `json:"debit_note_number"`
	VendorID           int     `json:"vendor_id"`
	VendorName         string  `json:"vendor_name"`
	BuyerCompanyID     int     `json:"buyer_company_id"`
	CompanyName        string  `json:"company_name"`
	OutletID           int     `json:"outlet_id"`
	OutletName         string  `json:"outlet_name"`
	GoodsReceiptID     *string `json:"goods_receipt_id"`
	GoodsReceiptNumber *string `json:"goods_receipt_number"`
	VendorBillID       *string `json:"vendor_bill_id"`
	VendorBillNumber   *string `json:"vendor_bill_number"`
	ReturnReason       string  `json:"return_reason"`
	Status             string  `json:"status"`

	SubtotalAmount decimal.Decimal `json:"subtotal_amount"`
	TaxAmount      decimal.Decimal `json:"tax_amount"`
	TotalAmount    decimal.Decimal `json:"total_amount"`

	Notes           *string    `json:"notes"`
	DisputeReason   *string    `json:"dispute_reason"`
	DisputeAt       *time.Time `json:"dispute_at"`
	RejectionReason *string    `json:"rejection_reason"`
	RejectedAt      *time.Time `json:"rejected_at"`
	CreatedByUserID string             `json:"created_by_user_id"`
	CreatedByName   *string            `json:"created_by_name"`
	ItemCount       int                `json:"item_count"`
	Items           []DebitNoteItemRow `json:"items,omitempty"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
}

// DebitNoteItemRow is one returned line, including the physical batch snapshot
// needed by the issue action.
type DebitNoteItemRow struct {
	ID                string          `json:"id"`
	DebitNoteID       string          `json:"debit_note_id"`
	ItemType          string          `json:"item_type"`
	ProductID         *int            `json:"product_id"`
	IngredientID      *int            `json:"ingredient_id"`
	ItemCode          string          `json:"item_code"`
	ItemName          string          `json:"item_name"`
	UnitID            int             `json:"unit_id"`
	UnitCode          string          `json:"unit_code"`
	UnitName          string          `json:"unit_name"`
	BatchID           *string         `json:"batch_id"`
	BatchNumber       *string         `json:"batch_number"`
	QuantityReturned  decimal.Decimal `json:"quantity_returned"`
	UnitPrice         decimal.Decimal `json:"unit_price"`
	SubtotalAmount    decimal.Decimal `json:"subtotal_amount"`
	ConversionFactor  decimal.Decimal `json:"conversion_factor"`
	BaseQuantity      decimal.Decimal `json:"base_quantity"`
	AvailableQuantity decimal.Decimal `json:"available_quantity"`
	Notes             *string         `json:"notes"`
	CreatedAt         time.Time       `json:"created_at"`
}

// DebitNoteItemInput is one returned line sent by the UI.
type DebitNoteItemInput struct {
	ItemType         string          `json:"item_type"`
	ProductID        *int            `json:"product_id"`
	IngredientID     *int            `json:"ingredient_id"`
	UnitID           int             `json:"unit_id"`
	BatchID          *string         `json:"batch_id"`
	BatchNumber      *string         `json:"batch_number"`
	QuantityReturned decimal.Decimal `json:"quantity_returned"`
	UnitPrice        decimal.Decimal `json:"unit_price"`
	Notes            *string         `json:"notes"`
}

// DebitNoteInput is the draft create payload for POST /purchasing/returns.
type DebitNoteInput struct {
	VendorID       int                  `json:"vendor_id"`
	BuyerCompanyID int                  `json:"buyer_company_id"`
	OutletID       int                  `json:"outlet_id"`
	GoodsReceiptID *string              `json:"goods_receipt_id"`
	VendorBillID   *string              `json:"vendor_bill_id"`
	ReturnReason   string               `json:"return_reason"`
	TaxAmount      decimal.Decimal      `json:"tax_amount"`
	Notes          *string              `json:"notes"`
	Items          []DebitNoteItemInput `json:"items"`
}

// DebitNoteFilter is the query contract for GET /purchasing/returns.
type DebitNoteFilter struct {
	Search       string `query:"search"`
	OutletID     *int   `query:"outlet_id"`
	VendorID     *int   `query:"vendor_id"`
	ReturnReason string `query:"return_reason"`
	Status       string `query:"status"`
	DateFrom     string `query:"date_from"`
	DateTo       string `query:"date_to"`
	Page         int    `query:"page"`
	Limit        int    `query:"limit"`
	SortBy       string `query:"sort_by"`
	SortDir      string `query:"sort_dir"`
}

// DebitNoteSummary powers the four KPI cards and uses the same WHERE clause
// as the debit note list.
type DebitNoteSummary struct {
	TotalDebitNotes      int64           `json:"total_debit_notes"`
	AwaitingConfirmation int64           `json:"awaiting_vendor_confirmation"`
	TotalReturnValue     decimal.Decimal `json:"total_return_value"`
	BillCreditedCount    int64           `json:"bill_credited_count"`
}

// DebitNoteReasonInput is the mandatory reason payload for dispute/rejection
// responses from the vendor.
type DebitNoteReasonInput struct {
	Reason string `json:"reason"`
}
