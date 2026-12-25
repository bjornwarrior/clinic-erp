package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	accountingdomain "github.com/username/project-erp/backend/internal/modules/accounting/domain"
	accountingsvc "github.com/username/project-erp/backend/internal/modules/accounting/service"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

func wrapAccountingError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, accountingsvc.ErrUnbalanced), errors.Is(err, accountingsvc.ErrInvalidInput):
		return fmt.Errorf("%w: %w", ErrInvalidInput, err)
	case errors.Is(err, accountingsvc.ErrMappingNotFound), errors.Is(err, accountingsvc.ErrPeriodClosed),
		errors.Is(err, accountingsvc.ErrInvalidState), errors.Is(err, accountingsvc.ErrAlreadyReversed):
		return fmt.Errorf("%w: %w", ErrInvalidState, err)
	default:
		return err
	}
}

func parsePaymentDate(raw string) (string, time.Time, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		value = time.Now().Format("2006-01-02")
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("%w: tanggal pembayaran tidak valid", ErrInvalidInput)
	}
	return parsed.Format("2006-01-02"), parsed, nil
}

func normalizeOptionalPaymentRef(id *int) *int {
	if id == nil || *id <= 0 {
		return nil
	}
	v := *id
	return &v
}

func validateUUIDParam(value, label string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("%w: %s wajib diisi", ErrInvalidInput, label)
	}
	if _, err := uuid.Parse(trimmed); err != nil {
		return "", fmt.Errorf("%w: %s tidak valid", ErrInvalidInput, label)
	}
	return trimmed, nil
}

func (s *Service) ListVendorBillPayments(ctx context.Context, billID string) ([]domain.VendorBillPaymentRow, error) {
	id, err := validateUUIDParam(billID, "identitas faktur pemasok")
	if err != nil {
		return nil, err
	}
	exists, err := s.repo.VendorBillExists(ctx, s.repo.DB(), id)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrNotFound
	}
	return s.repo.ListVendorBillPayments(ctx, s.repo.DB(), id)
}

func (s *Service) CreateVendorBillPayment(ctx context.Context, billID string, input domain.VendorBillPaymentInput, actorID string) (*domain.VendorBillPaymentRow, error) {
	billID, err := validateUUIDParam(billID, "identitas faktur pemasok")
	if err != nil {
		return nil, err
	}
	if _, err := uuid.Parse(strings.TrimSpace(actorID)); err != nil {
		return nil, fmt.Errorf("%w: pengguna pencatat tidak valid", ErrInvalidInput)
	}
	paymentDate, _, err := parsePaymentDate(input.PaymentDate)
	if err != nil {
		return nil, err
	}
	input.PaymentDate = paymentDate
	input.Amount = round4(input.Amount)
	if !positive(input.Amount) {
		return nil, fmt.Errorf("%w: nominal pembayaran harus lebih dari 0", ErrInvalidInput)
	}
	if input.PaymentMethodID <= 0 {
		return nil, fmt.Errorf("%w: metode pembayaran wajib dipilih", ErrInvalidInput)
	}
	input.PaymentGatewayID = normalizeOptionalPaymentRef(input.PaymentGatewayID)
	input.BankID = normalizeOptionalPaymentRef(input.BankID)
	input.ReferenceNumber = strings.TrimSpace(input.ReferenceNumber)
	input.Notes = strings.TrimSpace(input.Notes)

	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.repo.ValidatePaymentReferences(ctx, tx, input.PaymentMethodID, input.PaymentGatewayID, input.BankID); err != nil {
		return nil, err
	}
	bill, err := s.repo.LockVendorBill(ctx, tx, billID)
	if err != nil {
		return nil, err
	}
	if bill.PaymentStatus == "CANCELLED" {
		return nil, fmt.Errorf("%w: faktur yang dibatalkan tidak dapat dibayar", ErrInvalidState)
	}
	remaining := bill.TotalAmount.Sub(bill.CreditedAmount).Sub(bill.PaidAmount).Round(4)
	if remaining.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: faktur sudah lunas atau tidak memiliki sisa tagihan", ErrInvalidState)
	}
	if input.Amount.GreaterThan(remaining) {
		return nil, fmt.Errorf("%w: nominal pembayaran melebihi sisa tagihan", ErrInvalidInput)
	}

	number, err := s.repo.NextPaymentNumber(ctx, tx, input.PaymentDate)
	if err != nil {
		return nil, err
	}
	paymentID, err := s.repo.CreateVendorBillPayment(ctx, tx, bill, number, input, actorID)
	if err != nil {
		return nil, err
	}
	paidAmount, newStatus, err := s.repo.ApplyVendorBillPayment(ctx, tx, bill.ID, input.Amount)
	if err != nil {
		return nil, err
	}

	outletID := bill.DestinationOutletID
	description := fmt.Sprintf("Pembayaran faktur %s ke %s", bill.VendorBillNumber, bill.VendorName)
	methodID := input.PaymentMethodID
	creditMapping := &accountingdomain.MappingFilter{
		CompanyID:        bill.BuyerCompanyID,
		MappingKey:       "CASH_BANK",
		PaymentMethodID:  &methodID,
		PaymentGatewayID: input.PaymentGatewayID,
		BankID:           input.BankID,
	}
	if _, err := accountingsvc.PostJournal(ctx, tx, accountingdomain.PostJournalInput{
		CompanyID:            bill.BuyerCompanyID,
		TransactionDate:      input.PaymentDate,
		PostingDate:          input.PaymentDate,
		EntryType:            "AUTO",
		SourceModule:         "PURCHASING",
		SourceDocumentType:   strPtr("VENDOR_BILL_PAYMENT"),
		SourceDocumentID:     &paymentID,
		SourceDocumentNumber: &number,
		EventType:            "VENDOR_BILL_PAYMENT",
		CurrencyCode:         "IDR",
		ExchangeRate:         decimal.NewFromInt(1),
		Description:          description,
		ActorUserID:          actorID,
		Lines: []accountingdomain.JournalLineInput{
			{
				MappingKey: "AP_VENDOR",
				Mapping: &accountingdomain.MappingFilter{
					CompanyID:  bill.BuyerCompanyID,
					MappingKey: "AP_VENDOR",
				},
				OutletID:    &outletID,
				DebitAmount: input.Amount,
				VendorID:    &bill.VendorID,
				Memo:        &description,
			},
			{
				MappingKey:       "CASH_BANK",
				Mapping:          creditMapping,
				OutletID:         &outletID,
				CreditAmount:     input.Amount,
				VendorID:         &bill.VendorID,
				PaymentMethodID:  &methodID,
				PaymentGatewayID: input.PaymentGatewayID,
				BankID:           input.BankID,
				Memo:             &description,
			},
		},
	}); err != nil {
		return nil, wrapAccountingError(err)
	}

	amountValue := input.Amount
	newValues := auditIdentity(map[string]any{
		"document_number":    number,
		"status":             "POSTED",
		"payment_date":       input.PaymentDate,
		"amount":             amountValue,
		"payment_method_id":  input.PaymentMethodID,
		"payment_gateway_id": input.PaymentGatewayID,
		"bank_id":            input.BankID,
		"reference_number":   input.ReferenceNumber,
		"bill_number":        bill.VendorBillNumber,
		"vendor_name":        bill.VendorName,
		"paid_amount":        paidAmount,
		"payment_status":     newStatus,
	}, number, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "VENDOR_BILL", bill.ID, "PAYMENT_RECORDED", actorID,
		&bill.DestinationOutletID, nil,
		map[string]any{"paid_amount": bill.PaidAmount, "payment_status": bill.PaymentStatus},
		newValues); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit pembayaran faktur pemasok: %w", err)
	}
	return s.repo.GetVendorBillPayment(ctx, s.repo.DB(), paymentID)
}

func (s *Service) VoidVendorBillPayment(ctx context.Context, billID, paymentID string, input domain.VoidBillPaymentInput, actorID string) (*domain.VendorBillPaymentRow, error) {
	billID, err := validateUUIDParam(billID, "identitas faktur pemasok")
	if err != nil {
		return nil, err
	}
	paymentID, err = validateUUIDParam(paymentID, "identitas pembayaran")
	if err != nil {
		return nil, err
	}
	if _, err := uuid.Parse(strings.TrimSpace(actorID)); err != nil {
		return nil, fmt.Errorf("%w: pengguna pembatal tidak valid", ErrInvalidInput)
	}
	reason := strings.TrimSpace(input.VoidReason)
	if reason == "" {
		reason = strings.TrimSpace(input.Reason)
	}
	if reason == "" {
		return nil, fmt.Errorf("%w: alasan pembatalan pembayaran wajib diisi", ErrInvalidInput)
	}

	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	bill, err := s.repo.LockVendorBill(ctx, tx, billID)
	if err != nil {
		return nil, err
	}
	payment, err := s.repo.LockVendorBillPayment(ctx, tx, billID, paymentID)
	if err != nil {
		return nil, err
	}
	if payment.Status != "POSTED" {
		return nil, fmt.Errorf("%w: hanya pembayaran berstatus tercatat yang dapat dibatalkan", ErrInvalidState)
	}
	entry, err := accountingsvc.FindEntryBySource(ctx, tx, bill.BuyerCompanyID, "PURCHASING",
		"VENDOR_BILL_PAYMENT", payment.ID, "VENDOR_BILL_PAYMENT")
	if err != nil {
		if errors.Is(err, accountingsvc.ErrNotFound) {
			return nil, fmt.Errorf("%w: jurnal pembayaran tidak ditemukan", ErrInvalidState)
		}
		return nil, wrapAccountingError(err)
	}
	if err := s.repo.MarkVendorBillPaymentVoided(ctx, tx, payment.ID, reason, actorID); err != nil {
		return nil, err
	}
	paidAmount, newStatus, err := s.repo.ReduceVendorBillPaidAmount(ctx, tx, bill.ID, payment.Amount)
	if err != nil {
		return nil, err
	}
	if _, err := accountingsvc.ReverseJournal(ctx, tx, accountingdomain.ReverseJournalInput{
		OriginalEntryID: entry.ID,
		ReversalDate:    time.Now().Format("2006-01-02"),
		Reason:          reason,
		ActorUserID:     actorID,
	}); err != nil {
		return nil, wrapAccountingError(err)
	}

	oldValues := auditIdentity(map[string]any{
		"document_number": payment.PaymentNumber,
		"status":          payment.Status,
		"amount":          payment.Amount,
		"paid_amount":     bill.PaidAmount,
		"payment_status":  bill.PaymentStatus,
	}, payment.PaymentNumber, "", "", "")
	newValues := auditIdentity(map[string]any{
		"document_number": payment.PaymentNumber,
		"status":          "VOIDED",
		"amount":          payment.Amount,
		"void_reason":     reason,
		"paid_amount":     paidAmount,
		"payment_status":  newStatus,
		"bill_number":     bill.VendorBillNumber,
	}, payment.PaymentNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "VENDOR_BILL", bill.ID, "PAYMENT_VOIDED", actorID,
		&bill.DestinationOutletID, &reason, oldValues, newValues); err != nil {
		return nil, err
	}
	if err := s.revokeSnapshot(ctx, tx, "VENDOR_BILL_PAYMENT", payment.ID, reason, actorID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit pembatalan pembayaran faktur pemasok: %w", err)
	}
	return s.repo.GetVendorBillPayment(ctx, s.repo.DB(), payment.ID)
}
