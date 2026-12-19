package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

// NextPaymentNumber produces BP-YYYYMM-XXXX based on the payment date month,
// serialized inside the caller's transaction.
func (r *Repository) NextPaymentNumber(ctx context.Context, exec DBTX, paymentDate string) (string, error) {
	prefix := "BP-" + strings.ReplaceAll(paymentDate, "-", "")[:6] + "-"
	if _, err := exec.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "purchasing-payment-"+prefix); err != nil {
		return "", fmt.Errorf("kunci nomor pembayaran: %w", err)
	}
	var maxSuffix int
	if err := exec.QueryRow(ctx, `
		SELECT COALESCE(MAX(SUBSTRING(payment_number FROM '([0-9]+)$')::int), 0)
		FROM purchasing.vendor_bill_payments
		WHERE payment_number LIKE $1`, prefix+"%").Scan(&maxSuffix); err != nil {
		return "", fmt.Errorf("generate nomor pembayaran: %w", err)
	}
	return fmt.Sprintf("%s%04d", prefix, maxSuffix+1), nil
}

func (r *Repository) ValidatePaymentReferences(ctx context.Context, exec DBTX, methodID int, gatewayID, bankID *int) error {
	var ok bool
	if err := exec.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM master.payment_methods WHERE id = $1 AND is_active = true
	)`, methodID).Scan(&ok); err != nil {
		return fmt.Errorf("validasi metode pembayaran: %w", err)
	}
	if !ok {
		return fmt.Errorf("%w: metode pembayaran tidak ditemukan atau nonaktif", ErrInvalidInput)
	}
	if gatewayID != nil {
		if err := exec.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM master.payment_gateways WHERE id = $1 AND is_active = true
		)`, *gatewayID).Scan(&ok); err != nil {
			return fmt.Errorf("validasi gateway pembayaran: %w", err)
		}
		if !ok {
			return fmt.Errorf("%w: gateway pembayaran tidak ditemukan atau nonaktif", ErrInvalidInput)
		}
	}
	if bankID != nil {
		if err := exec.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM master.banks WHERE id = $1 AND is_active = true
		)`, *bankID).Scan(&ok); err != nil {
			return fmt.Errorf("validasi bank pembayaran: %w", err)
		}
		if !ok {
			return fmt.Errorf("%w: bank pembayaran tidak ditemukan atau nonaktif", ErrInvalidInput)
		}
	}
	return nil
}

func (r *Repository) CreateVendorBillPayment(ctx context.Context, exec DBTX, bill *domain.VendorBillRow, number string,
	input domain.VendorBillPaymentInput, actorID string) (string, error) {
	var id string
	var outletID *int
	if bill.DestinationOutletID > 0 {
		outlet := bill.DestinationOutletID
		outletID = &outlet
	}
	if err := exec.QueryRow(ctx, `INSERT INTO purchasing.vendor_bill_payments
		(payment_number, vendor_bill_id, company_id, outlet_id, vendor_id, payment_date,
		 amount, payment_method_id, payment_gateway_id, bank_id, reference_number, notes,
		 status, created_by_user_id)
		VALUES ($1, $2::uuid, $3, $4, $5, $6::date, $7, $8, $9, $10, $11, $12, 'POSTED', $13::uuid)
		RETURNING id::text`,
		number, bill.ID, bill.BuyerCompanyID, outletID, bill.VendorID, input.PaymentDate,
		input.Amount, input.PaymentMethodID, input.PaymentGatewayID, input.BankID,
		trimmedPtr(&input.ReferenceNumber), trimmedPtr(&input.Notes), actorID).Scan(&id); err != nil {
		return "", fmt.Errorf("simpan pembayaran faktur pemasok: %w", err)
	}
	return id, nil
}

func (r *Repository) ApplyVendorBillPayment(ctx context.Context, exec DBTX, billID string, amount decimal.Decimal) (decimal.Decimal, string, error) {
	var paidRaw, status string
	err := exec.QueryRow(ctx, `
		UPDATE purchasing.vendor_bills
		SET paid_amount = paid_amount + $2,
		    payment_status = CASE
		        WHEN paid_amount + $2 >= total_amount - credited_amount THEN 'PAID'
		        WHEN paid_amount + $2 > 0 THEN 'PARTIALLY_PAID'
		        ELSE 'UNPAID'
		    END,
		    updated_at = NOW()
		WHERE id = $1::uuid AND payment_status <> 'CANCELLED'
		RETURNING paid_amount::text, payment_status`, billID, amount).Scan(&paidRaw, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return decimal.Zero, "", ErrInvalidState
	}
	if err != nil {
		return decimal.Zero, "", fmt.Errorf("perbarui nilai dibayar faktur: %w", err)
	}
	return dec(paidRaw), status, nil
}

func (r *Repository) ReduceVendorBillPaidAmount(ctx context.Context, exec DBTX, billID string, amount decimal.Decimal) (decimal.Decimal, string, error) {
	var paidRaw, status string
	err := exec.QueryRow(ctx, `
		UPDATE purchasing.vendor_bills
		SET paid_amount = GREATEST(paid_amount - $2, 0),
		    payment_status = CASE
		        WHEN GREATEST(paid_amount - $2, 0) >= total_amount - credited_amount THEN 'PAID'
		        WHEN GREATEST(paid_amount - $2, 0) > 0 THEN 'PARTIALLY_PAID'
		        ELSE 'UNPAID'
		    END,
		    updated_at = NOW()
		WHERE id = $1::uuid AND payment_status <> 'CANCELLED'
		RETURNING paid_amount::text, payment_status`, billID, amount).Scan(&paidRaw, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return decimal.Zero, "", ErrInvalidState
	}
	if err != nil {
		return decimal.Zero, "", fmt.Errorf("kembalikan nilai dibayar faktur: %w", err)
	}
	return dec(paidRaw), status, nil
}

const vendorBillPaymentSelect = `
SELECT vbp.id::text, vbp.payment_number, vbp.vendor_bill_id::text, vb.vendor_bill_number,
       vbp.company_id, vbp.outlet_id, o.name, vbp.vendor_id, v.name, vbp.payment_date::text,
       vbp.amount::text, vbp.payment_method_id, pm.name,
       vbp.payment_gateway_id, pg.name, vbp.bank_id, b.name,
       vbp.reference_number, vbp.notes, vbp.status, vbp.void_reason, vbp.voided_at,
       vbp.voided_by_user_id::text, vu.full_name, vbp.created_by_user_id::text, cu.full_name,
       vbp.created_at, vbp.updated_at
FROM purchasing.vendor_bill_payments vbp
JOIN purchasing.vendor_bills vb ON vb.id = vbp.vendor_bill_id
JOIN master.vendors v ON v.id = vbp.vendor_id
JOIN master.payment_methods pm ON pm.id = vbp.payment_method_id
LEFT JOIN master.outlets o ON o.id = vbp.outlet_id
LEFT JOIN master.payment_gateways pg ON pg.id = vbp.payment_gateway_id
LEFT JOIN master.banks b ON b.id = vbp.bank_id
LEFT JOIN iam.users cu ON cu.id = vbp.created_by_user_id
LEFT JOIN iam.users vu ON vu.id = vbp.voided_by_user_id`

func scanVendorBillPayment(row rowScanner) (*domain.VendorBillPaymentRow, error) {
	var out domain.VendorBillPaymentRow
	var amount string
	if err := row.Scan(&out.ID, &out.PaymentNumber, &out.VendorBillID, &out.VendorBillNumber,
		&out.CompanyID, &out.OutletID, &out.OutletName, &out.VendorID, &out.VendorName,
		&out.PaymentDate, &amount, &out.PaymentMethodID, &out.PaymentMethod,
		&out.PaymentGatewayID, &out.PaymentGateway, &out.BankID, &out.BankName,
		&out.ReferenceNumber, &out.Notes, &out.Status, &out.VoidReason, &out.VoidedAt,
		&out.VoidedByUserID, &out.VoidedByName, &out.CreatedByUserID, &out.CreatedByName,
		&out.CreatedAt, &out.UpdatedAt); err != nil {
		return nil, err
	}
	out.Amount = dec(amount)
	return &out, nil
}

func (r *Repository) ListVendorBillPayments(ctx context.Context, exec DBTX, billID string) ([]domain.VendorBillPaymentRow, error) {
	rows, err := exec.Query(ctx, vendorBillPaymentSelect+`
		WHERE vbp.vendor_bill_id = $1::uuid
		ORDER BY vbp.payment_date DESC, vbp.created_at DESC, vbp.payment_number DESC`, billID)
	if err != nil {
		return nil, fmt.Errorf("daftar pembayaran faktur pemasok: %w", err)
	}
	defer rows.Close()
	out := make([]domain.VendorBillPaymentRow, 0)
	for rows.Next() {
		payment, err := scanVendorBillPayment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *payment)
	}
	return out, rows.Err()
}

func (r *Repository) LockVendorBillPayment(ctx context.Context, exec DBTX, billID, paymentID string) (*domain.VendorBillPaymentRow, error) {
	payment, err := scanVendorBillPayment(exec.QueryRow(ctx, vendorBillPaymentSelect+`
		WHERE vbp.id = $1::uuid AND vbp.vendor_bill_id = $2::uuid
		FOR UPDATE OF vbp`, paymentID, billID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("kunci pembayaran faktur pemasok: %w", err)
	}
	return payment, nil
}

func (r *Repository) MarkVendorBillPaymentVoided(ctx context.Context, exec DBTX, paymentID, reason, actorID string) error {
	tag, err := exec.Exec(ctx, `
		UPDATE purchasing.vendor_bill_payments
		SET status = 'VOIDED', void_reason = $2, voided_at = NOW(), voided_by_user_id = $3::uuid, updated_at = NOW()
		WHERE id = $1::uuid AND status = 'POSTED'`, paymentID, reason, actorID)
	if err != nil {
		return fmt.Errorf("batalkan pembayaran faktur pemasok: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	return nil
}

func (r *Repository) VendorBillExists(ctx context.Context, exec DBTX, billID string) (bool, error) {
	var exists bool
	if err := exec.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM purchasing.vendor_bills WHERE id = $1::uuid)`, billID).Scan(&exists); err != nil {
		return false, fmt.Errorf("periksa faktur pemasok: %w", err)
	}
	return exists, nil
}

func (r *Repository) GetVendorBillPayment(ctx context.Context, exec DBTX, paymentID string) (*domain.VendorBillPaymentRow, error) {
	payment, err := scanVendorBillPayment(exec.QueryRow(ctx, vendorBillPaymentSelect+`
		WHERE vbp.id = $1::uuid`, paymentID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil pembayaran faktur pemasok: %w", err)
	}
	return payment, nil
}
