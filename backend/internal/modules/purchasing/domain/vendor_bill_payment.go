package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// VendorBillPaymentInput is the create payload for recording a vendor bill
// payment (partial or full).
type VendorBillPaymentInput struct {
	PaymentDate      string          `json:"payment_date"`
	Amount           decimal.Decimal `json:"amount"`
	PaymentMethodID  int             `json:"payment_method_id"`
	PaymentGatewayID *int            `json:"payment_gateway_id"`
	BankID           *int            `json:"bank_id"`
	ReferenceNumber  string          `json:"reference_number"`
	Notes            string          `json:"notes"`
}

// VoidBillPaymentInput carries the mandatory cancellation reason.
type VoidBillPaymentInput struct {
	VoidReason string `json:"void_reason"`
	Reason     string `json:"reason"`
}

// VendorBillPaymentRow is one recorded payment for a vendor bill.
type VendorBillPaymentRow struct {
	ID               string          `json:"id"`
	PaymentNumber    string          `json:"payment_number"`
	VendorBillID     string          `json:"vendor_bill_id"`
	VendorBillNumber string          `json:"vendor_bill_number,omitempty"`
	CompanyID        int             `json:"company_id"`
	OutletID         *int            `json:"outlet_id"`
	OutletName       *string         `json:"outlet_name"`
	VendorID         int             `json:"vendor_id"`
	VendorName       string          `json:"vendor_name"`
	PaymentDate      string          `json:"payment_date"`
	Amount           decimal.Decimal `json:"amount"`
	PaymentMethodID  int             `json:"payment_method_id"`
	PaymentMethod    string          `json:"payment_method_name"`
	PaymentGatewayID *int            `json:"payment_gateway_id"`
	PaymentGateway   *string         `json:"payment_gateway_name"`
	BankID           *int            `json:"bank_id"`
	BankName         *string         `json:"bank_name"`
	ReferenceNumber  *string         `json:"reference_number"`
	Notes            *string         `json:"notes"`
	Status           string          `json:"status"`
	VoidReason       *string         `json:"void_reason"`
	VoidedAt         *time.Time      `json:"voided_at"`
	VoidedByUserID   *string         `json:"voided_by_user_id"`
	VoidedByName     *string         `json:"voided_by_name"`
	CreatedByUserID  string          `json:"created_by_user_id"`
	CreatedByName    *string         `json:"created_by_name"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}
