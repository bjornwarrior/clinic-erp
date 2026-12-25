package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

const vendorBillShipmentReferenceExpr = `CASE s.reference_type
	WHEN 'STOCK_TRANSFER' THEN COALESCE(st.transfer_number, 'Transfer antar-cabang tidak tersedia')
	WHEN 'PURCHASE_ORDER' THEN COALESCE(po.purchase_order_number, 'Pesanan pembelian tidak tersedia')
	WHEN 'GOODS_RECEIPT' THEN COALESCE(gr.goods_receipt_number, 'Penerimaan barang tidak tersedia')
	WHEN 'DEBIT_NOTE' THEN COALESCE(dn.debit_note_number, 'Nota debit tidak tersedia')
	ELSE 'Dokumen referensi tidak tersedia' END`

// vendorBillShipments lists the active shipment claims linked to one bill.
func (r *Repository) vendorBillShipments(ctx context.Context, exec DBTX, billID string) ([]domain.VendorBillShipmentRow, error) {
	rows, err := exec.Query(ctx, `SELECT vbs.id::text, vbs.vendor_bill_id::text, vbs.shipment_id::text,
		s.shipment_number, s.reference_type, `+vendorBillShipmentReferenceExpr+`,
		cr.name, cr.courier_type,
		s.source_outlet_id, so.name, s.target_outlet_id, to2.name,
		vbs.accrued_amount::text, vbs.billed_amount::text,
		(vbs.billed_amount - vbs.accrued_amount)::text, vbs.created_at
		FROM purchasing.vendor_bill_shipments vbs
		JOIN delivery.shipments s ON s.id = vbs.shipment_id
		JOIN master.couriers cr ON cr.id = s.courier_id
		LEFT JOIN master.outlets so ON so.id = s.source_outlet_id
		LEFT JOIN master.outlets to2 ON to2.id = s.target_outlet_id
		LEFT JOIN inventory.stock_transfers st ON s.reference_type = 'STOCK_TRANSFER' AND st.id = s.reference_id
		LEFT JOIN purchasing.purchase_orders po ON s.reference_type = 'PURCHASE_ORDER' AND po.id = s.reference_id
		LEFT JOIN purchasing.goods_receipts gr ON s.reference_type = 'GOODS_RECEIPT' AND gr.id = s.reference_id
		LEFT JOIN purchasing.debit_notes dn ON s.reference_type = 'DEBIT_NOTE' AND dn.id = s.reference_id
		WHERE vbs.vendor_bill_id = $1::uuid AND vbs.is_active = TRUE
		ORDER BY vbs.created_at, vbs.id`, billID)
	if err != nil {
		return nil, fmt.Errorf("ambil klaim pengiriman faktur: %w", err)
	}
	defer rows.Close()
	out := make([]domain.VendorBillShipmentRow, 0)
	for rows.Next() {
		var row domain.VendorBillShipmentRow
		var accrued, billed, variance string
		if err := rows.Scan(&row.ID, &row.VendorBillID, &row.ShipmentID,
			&row.ShipmentNumber, &row.ReferenceType, &row.ReferenceNumber,
			&row.CourierName, &row.CourierType,
			&row.SourceOutletID, &row.SourceOutletName, &row.TargetOutletID, &row.TargetOutletName,
			&accrued, &billed, &variance, &row.CreatedAt); err != nil {
			return nil, err
		}
		row.AccruedAmount = dec(accrued)
		row.BilledAmount = dec(billed)
		row.VarianceAmount = dec(variance)
		out = append(out, row)
	}
	return out, rows.Err()
}

// LockShipmentFreightClaims serialises freight claim checks for one shipment
// inside the caller's transaction using an advisory lock plus row locks.
func (r *Repository) LockShipmentFreightClaims(ctx context.Context, exec DBTX, shipmentID string) error {
	if _, err := exec.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "freight-accrual:"+shipmentID); err != nil {
		return fmt.Errorf("kunci klaim ongkos kirim: %w", err)
	}
	rows, err := exec.Query(ctx, `SELECT id FROM purchasing.vendor_bill_shipments
		WHERE shipment_id = $1::uuid AND is_active = TRUE FOR UPDATE`, shipmentID)
	if err != nil {
		return fmt.Errorf("kunci baris klaim ongkos kirim: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
	}
	return rows.Err()
}

// FreightShipmentContext loads one shipment with its courier fleet type, buyer
// freight total and any active billing claim.
func (r *Repository) FreightShipmentContext(ctx context.Context, exec DBTX, shipmentID string) (*domain.FreightShipmentContext, error) {
	var out domain.FreightShipmentContext
	var buyerFreight string
	err := exec.QueryRow(ctx, `SELECT s.id::text, s.shipment_number, s.reference_type, `+vendorBillShipmentReferenceExpr+`,
		s.status, s.company_id, c.name, s.courier_id, cr.name, cr.courier_type,
		s.vendor_id, v.name, s.source_outlet_id, so.name, s.target_outlet_id, to2.name,
		COALESCE(s.target_outlet_id, s.source_outlet_id, 1), COALESCE(to2.name, so.name, ''),
		COALESCE((SELECT SUM(fc.amount * fc.exchange_rate) FROM delivery.freight_costs fc
			WHERE fc.shipment_id = s.id AND fc.payment_bearer = 'BUYER'), 0)::text,
		vbf.id::text, vbf.bill_type, vbf.vendor_bill_number
		FROM delivery.shipments s
		JOIN master.companies c ON c.id = s.company_id
		JOIN master.couriers cr ON cr.id = s.courier_id
		LEFT JOIN master.vendors v ON v.id = s.vendor_id
		LEFT JOIN master.outlets so ON so.id = s.source_outlet_id
		LEFT JOIN master.outlets to2 ON to2.id = s.target_outlet_id
		LEFT JOIN inventory.stock_transfers st ON s.reference_type = 'STOCK_TRANSFER' AND st.id = s.reference_id
		LEFT JOIN purchasing.purchase_orders po ON s.reference_type = 'PURCHASE_ORDER' AND po.id = s.reference_id
		LEFT JOIN purchasing.goods_receipts gr ON s.reference_type = 'GOODS_RECEIPT' AND gr.id = s.reference_id
		LEFT JOIN purchasing.debit_notes dn ON s.reference_type = 'DEBIT_NOTE' AND dn.id = s.reference_id
		LEFT JOIN purchasing.vendor_bill_shipments vbs ON vbs.shipment_id = s.id AND vbs.is_active = TRUE
		LEFT JOIN purchasing.vendor_bills vbf ON vbf.id = vbs.vendor_bill_id AND vbf.payment_status <> 'CANCELLED'
		WHERE s.id = $1::uuid
		FOR UPDATE OF s`, shipmentID).Scan(
		&out.ShipmentID, &out.ShipmentNumber, &out.ReferenceType, &out.ReferenceNumber,
		&out.Status, &out.CompanyID, &out.CompanyName, &out.CourierID, &out.CourierName, &out.CourierType,
		&out.VendorID, &out.VendorName, &out.SourceOutletID, &out.SourceOutletName, &out.TargetOutletID, &out.TargetOutletName,
		&out.OutletID, &out.OutletName, &buyerFreight,
		&out.ActiveBillID, &out.ActiveBillType, &out.ActiveBillNumber)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil konteks pengiriman ekspedisi: %w", err)
	}
	out.BuyerFreight = dec(buyerFreight)
	return &out, nil
}

// VendorNameByID returns the display name of one vendor.
func (r *Repository) VendorNameByID(ctx context.Context, exec DBTX, vendorID int) (string, error) {
	var name string
	err := exec.QueryRow(ctx, `SELECT name FROM master.vendors WHERE id = $1`, vendorID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("ambil nama pemasok: %w", err)
	}
	return name, nil
}

// ActiveShipmentClaimExists reports whether a shipment already has an active
// claim on any non-cancelled vendor bill.
func (r *Repository) ActiveShipmentClaimExists(ctx context.Context, exec DBTX, shipmentID string) (bool, error) {
	var exists bool
	if err := exec.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM purchasing.vendor_bill_shipments vbs
		JOIN purchasing.vendor_bills vb ON vb.id = vbs.vendor_bill_id
		WHERE vbs.shipment_id = $1::uuid
		  AND vbs.is_active = TRUE
		  AND vb.payment_status <> 'CANCELLED'
	)`, shipmentID).Scan(&exists); err != nil {
		return false, fmt.Errorf("periksa klaim pengiriman: %w", err)
	}
	return exists, nil
}

// FreightAccrualCreditNet returns the net POSTED credit on the freight accrual
// account for one shipment, so reversed allocations net back to zero.
func (r *Repository) FreightAccrualCreditNet(ctx context.Context, exec DBTX, companyID int, shipmentID string, accountID int) (decimal.Decimal, error) {
	var raw string
	if err := exec.QueryRow(ctx, `SELECT COALESCE(SUM(l.credit_amount - l.debit_amount), 0)::text
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines l ON l.journal_entry_id = je.id
		WHERE je.company_id = $1
		  AND je.status = 'POSTED'
		  AND je.source_document_type = 'SHIPMENT'
		  AND je.source_document_id = $2::uuid
		  AND l.account_id = $3`, companyID, shipmentID, accountID).Scan(&raw); err != nil {
		return decimal.Zero, fmt.Errorf("hitung akrual ongkos kirim: %w", err)
	}
	return dec(raw), nil
}

// FreightAccrualCreditByOutlet returns the net POSTED credit on FREIGHT_ACCRUAL
// grouped by the outlet that recorded the originating freight allocation. This
// lets vendor bills clear 2110 per branch instead of concentrating it at the
// invoice issuer outlet.
func (r *Repository) FreightAccrualCreditByOutlet(ctx context.Context, exec DBTX, companyID int, shipmentID string, accountID int) (map[int]decimal.Decimal, error) {
	rows, err := exec.Query(ctx, `SELECT l.outlet_id, COALESCE(SUM(l.credit_amount - l.debit_amount), 0)::text
		FROM accounting.journal_entries je
		JOIN accounting.journal_entry_lines l ON l.journal_entry_id = je.id
		WHERE je.company_id = $1
		  AND je.status = 'POSTED'
		  AND je.source_document_type = 'SHIPMENT'
		  AND je.source_document_id = $2::uuid
		  AND l.account_id = $3
		GROUP BY l.outlet_id
		ORDER BY l.outlet_id`, companyID, shipmentID, accountID)
	if err != nil {
		return nil, fmt.Errorf("hitung akrual ongkos kirim per cabang: %w", err)
	}
	defer rows.Close()
	out := map[int]decimal.Decimal{}
	for rows.Next() {
		var outletID int
		var raw string
		if err := rows.Scan(&outletID, &raw); err != nil {
			return nil, err
		}
		value, parseErr := decimal.NewFromString(raw)
		if parseErr != nil {
			return nil, fmt.Errorf("parsing akrual ongkos kirim per cabang: %w", parseErr)
		}
		out[outletID] = value
	}
	return out, rows.Err()
}

// ClaimedFreightAccrual sums active claims of non-cancelled bills on one
// shipment (including claims recorded by GOODS bills).
func (r *Repository) ClaimedFreightAccrual(ctx context.Context, exec DBTX, shipmentID string) (decimal.Decimal, error) {
	var raw string
	if err := exec.QueryRow(ctx, `SELECT COALESCE(SUM(vbs.accrued_amount), 0)::text
		FROM purchasing.vendor_bill_shipments vbs
		JOIN purchasing.vendor_bills vb ON vb.id = vbs.vendor_bill_id
		WHERE vbs.shipment_id = $1::uuid
		  AND vbs.is_active = TRUE
		  AND vb.payment_status <> 'CANCELLED'`, shipmentID).Scan(&raw); err != nil {
		return decimal.Zero, fmt.Errorf("hitung klaim akrual ongkos kirim: %w", err)
	}
	return dec(raw), nil
}

// InsertVendorBillShipment records an active claim for a shipment on a bill.
func (r *Repository) InsertVendorBillShipment(ctx context.Context, exec DBTX, billID, shipmentID string,
	accrued, billed decimal.Decimal) error {
	_, err := exec.Exec(ctx, `INSERT INTO purchasing.vendor_bill_shipments
		(vendor_bill_id, shipment_id, accrued_amount, billed_amount, is_active)
		VALUES ($1::uuid, $2::uuid, $3, $4, TRUE)`,
		billID, shipmentID, accrued.Round(4), billed.Round(4))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fmt.Errorf("%w: pengiriman sudah ditagihkan pada faktur lain", ErrInvalidState)
		}
		return fmt.Errorf("simpan klaim pengiriman faktur: %w", err)
	}
	return nil
}

// ReleaseVendorBillShipments deactivates every shipment claim of a bill so the
// freight accrual can be billed again after cancellation.
func (r *Repository) ReleaseVendorBillShipments(ctx context.Context, exec DBTX, billID string) error {
	if _, err := exec.Exec(ctx, `UPDATE purchasing.vendor_bill_shipments
		SET is_active = FALSE WHERE vendor_bill_id = $1::uuid AND is_active = TRUE`, billID); err != nil {
		return fmt.Errorf("lepas klaim pengiriman faktur: %w", err)
	}
	return nil
}

// CancelVendorBill marks a bill as cancelled.
func (r *Repository) CancelVendorBill(ctx context.Context, exec DBTX, billID string) error {
	tag, err := exec.Exec(ctx, `UPDATE purchasing.vendor_bills
		SET payment_status = 'CANCELLED', updated_at = NOW()
		WHERE id = $1::uuid AND payment_status <> 'CANCELLED'`, billID)
	if err != nil {
		return fmt.Errorf("batalkan faktur pemasok: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	return nil
}

// LinkFreightCostsToBill marks buyer freight costs of the billed shipments as
// included in the freight bill.
func (r *Repository) LinkFreightCostsToBill(ctx context.Context, exec DBTX, billID string, shipmentIDs []string) error {
	if len(shipmentIDs) == 0 {
		return nil
	}
	if _, err := exec.Exec(ctx, `UPDATE delivery.freight_costs
		SET vendor_bill_id = $1::uuid, payment_status = 'INCLUDED_IN_BILL', updated_at = NOW()
		WHERE shipment_id = ANY($2::uuid[]) AND payment_bearer = 'BUYER'`, billID, shipmentIDs); err != nil {
		return fmt.Errorf("tautkan ongkos kirim ke faktur ekspedisi: %w", err)
	}
	return nil
}

// UnlinkFreightCostsFromBill releases freight cost links when a bill is cancelled.
func (r *Repository) UnlinkFreightCostsFromBill(ctx context.Context, exec DBTX, billID string) error {
	if _, err := exec.Exec(ctx, `UPDATE delivery.freight_costs
		SET vendor_bill_id = NULL, payment_status = 'UNPAID', updated_at = NOW()
		WHERE vendor_bill_id = $1::uuid AND payment_status = 'INCLUDED_IN_BILL'`, billID); err != nil {
		return fmt.Errorf("lepas tautan ongkos kirim faktur ekspedisi: %w", err)
	}
	return nil
}

// ResolvePurchaseOrderShipmentID finds the shipment linked to a purchase order
// either through purchase_orders.shipment_id or through the shipment reference.
func (r *Repository) ResolvePurchaseOrderShipmentID(ctx context.Context, exec DBTX, purchaseOrderID string) (string, error) {
	var shipmentID string
	err := exec.QueryRow(ctx, `SELECT COALESCE(po.shipment_id::text, (
			SELECT s.id::text FROM delivery.shipments s
			WHERE s.reference_type = 'PURCHASE_ORDER' AND s.reference_id = po.id
			ORDER BY s.created_at DESC LIMIT 1
		), '')
		FROM purchasing.purchase_orders po WHERE po.id = $1::uuid`, strings.TrimSpace(purchaseOrderID)).Scan(&shipmentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("cari pengiriman pesanan pembelian: %w", err)
	}
	return shipmentID, nil
}
