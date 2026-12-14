package domain

import "github.com/shopspring/decimal"

// ReturnableBillOption is one unpaid vendor bill selectable on the debit note
// and purchase return form.
type ReturnableBillOption struct {
	BillID                     string          `json:"bill_id"`
	VendorBillNumber           string          `json:"vendor_bill_number"`
	VendorInvoiceNumber        string          `json:"vendor_invoice_number"`
	VendorName                 string          `json:"vendor_name"`
	PurchaseOrderNumber        string          `json:"purchase_order_number"`
	BillDate                   string          `json:"bill_date"`
	DueDate                    string          `json:"due_date"`
	TotalAmount                decimal.Decimal `json:"total_amount"`
	CreditedAmount             decimal.Decimal `json:"credited_amount"`
	RemainingCreditableAmount  decimal.Decimal `json:"remaining_creditable_amount"`
	MatchStatus                string          `json:"match_status"`
	MatchStatusLabel           string          `json:"match_status_label"`
	GoodsReceiptID             *string         `json:"goods_receipt_id,omitempty"`
	GoodsReceiptNumber         *string         `json:"goods_receipt_number,omitempty"`
}
