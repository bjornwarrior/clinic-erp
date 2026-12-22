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

var debitNoteSortColumns = map[string]string{
	"debit_note_number": "dn.debit_note_number",
	"created_at":        "dn.created_at",
	"vendor_name":       "v.name",
	"outlet_name":       "o.name",
	"return_reason":     "dn.return_reason",
	"total_amount":      "dn.total_amount",
	"status":            "dn.status",
}

const debitNoteBase = `
FROM purchasing.debit_notes dn
JOIN master.vendors v ON v.id = dn.vendor_id
JOIN master.companies c ON c.id = dn.buyer_company_id
JOIN master.outlets o ON o.id = dn.outlet_id
LEFT JOIN purchasing.goods_receipts gr ON gr.id = dn.goods_receipt_id
LEFT JOIN purchasing.vendor_bills vb ON vb.id = dn.vendor_bill_id
LEFT JOIN iam.users cu ON cu.id = dn.created_by_user_id`

const debitNoteHeaderColumns = `SELECT dn.id::text, dn.debit_note_number,
	dn.vendor_id, v.name, dn.buyer_company_id, c.name, dn.outlet_id, o.name,
	dn.goods_receipt_id::text, gr.goods_receipt_number,
	dn.vendor_bill_id::text, vb.vendor_bill_number,
	dn.return_reason, dn.status, dn.total_amount::text, dn.tax_amount::text, dn.notes,
	dn.dispute_reason, dn.dispute_at, dn.rejection_reason, dn.rejected_at,
	dn.created_by_user_id::text, cu.full_name,
	(SELECT COUNT(*)::int FROM purchasing.debit_note_items dn_i WHERE dn_i.debit_note_id = dn.id),
	dn.created_at, dn.updated_at
	` + debitNoteBase

func debitNoteConditions(f domain.DebitNoteFilter, outletScope *int) (string, []any) {
	conditions := []string{"1 = 1"}
	var args []any
	idx := 1
	add := func(cond string, value any) {
		conditions = append(conditions, fmt.Sprintf(cond, argument(idx)))
		args = append(args, value)
		idx++
	}
	if f.OutletID != nil {
		add("dn.outlet_id = %s", *f.OutletID)
	} else if outletScope != nil {
		add("dn.outlet_id = %s", *outletScope)
	}
	if f.VendorID != nil {
		add("dn.vendor_id = %s", *f.VendorID)
	}
	if v := strings.TrimSpace(f.ReturnReason); v != "" {
		add("dn.return_reason = %s", v)
	}
	if v := strings.TrimSpace(f.Status); v != "" {
		add("dn.status = %s", v)
	}
	if v := strings.TrimSpace(f.DateFrom); v != "" {
		add("dn.created_at::date >= %s::date", v)
	}
	if v := strings.TrimSpace(f.DateTo); v != "" {
		add("dn.created_at::date <= %s::date", v)
	}
	if v := strings.TrimSpace(f.Search); v != "" {
		pattern := "%" + v + "%"
		conditions = append(conditions, fmt.Sprintf(
			`(dn.debit_note_number ILIKE %s
			  OR COALESCE(gr.goods_receipt_number, '') ILIKE %s
			  OR COALESCE(vb.vendor_bill_number, '') ILIKE %s
			  OR v.name ILIKE %s
			  OR EXISTS (
				SELECT 1 FROM purchasing.debit_note_items dni
				WHERE dni.debit_note_id = dn.id
				  AND (COALESCE(dni.batch_number, '') ILIKE %s
				       OR COALESCE(dni.notes, '') ILIKE %s)))`,
			argument(idx), argument(idx), argument(idx), argument(idx), argument(idx), argument(idx)))
		args = append(args, pattern)
		idx++
	}
	return "WHERE " + strings.Join(conditions, " AND "), args
}

func (r *Repository) ListDebitNotes(ctx context.Context, f domain.DebitNoteFilter, outletScope *int) ([]domain.DebitNoteRow,
	int64, *domain.DebitNoteSummary, error) {
	where, args := debitNoteConditions(f, outletScope)

	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) "+debitNoteBase+" "+where, args...).Scan(&total); err != nil {
		return nil, 0, nil, fmt.Errorf("hitung nota debit: %w", err)
	}

	summary := &domain.DebitNoteSummary{}
	var returnValue string
	summarySQL := `SELECT COUNT(*),
		COUNT(*) FILTER (WHERE dn.status = 'ISSUED_TO_VENDOR'),
		COALESCE(SUM(dn.total_amount) FILTER (WHERE dn.status <> 'CANCELLED'), 0)::text,
		COUNT(*) FILTER (WHERE dn.status IN ('ACCEPTED_BY_VENDOR', 'REFUNDED'))
		` + debitNoteBase + " " + where
	if err := r.db.QueryRow(ctx, summarySQL, args...).Scan(&summary.TotalDebitNotes,
		&summary.AwaitingConfirmation, &returnValue, &summary.BillCreditedCount); err != nil {
		return nil, 0, nil, fmt.Errorf("ringkasan nota debit: %w", err)
	}
	summary.TotalReturnValue = dec(returnValue)

	query := debitNoteHeaderColumns + " " + where + " ORDER BY " +
		sortedClause(f.SortBy, f.SortDir, debitNoteSortColumns, "dn.created_at DESC, dn.debit_note_number DESC") +
		fmt.Sprintf(" LIMIT %s OFFSET %s", argument(len(args)+1), argument(len(args)+2))
	args = append(args, f.Limit, (f.Page-1)*f.Limit)
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("daftar nota debit: %w", err)
	}
	defer rows.Close()
	out := make([]domain.DebitNoteRow, 0)
	for rows.Next() {
		row, err := scanDebitNoteHeader(rows)
		if err != nil {
			return nil, 0, nil, err
		}
		out = append(out, *row)
	}
	return out, total, summary, rows.Err()
}

func scanDebitNoteHeader(row rowScanner) (*domain.DebitNoteRow, error) {
	var out domain.DebitNoteRow
	var totalAmount, taxAmount string
	if err := row.Scan(&out.ID, &out.DebitNoteNumber, &out.VendorID, &out.VendorName,
		&out.BuyerCompanyID, &out.CompanyName, &out.OutletID, &out.OutletName,
		&out.GoodsReceiptID, &out.GoodsReceiptNumber, &out.VendorBillID, &out.VendorBillNumber,
		&out.ReturnReason, &out.Status, &totalAmount, &taxAmount, &out.Notes,
		&out.DisputeReason, &out.DisputeAt, &out.RejectionReason, &out.RejectedAt,
		&out.CreatedByUserID, &out.CreatedByName, &out.ItemCount, &out.CreatedAt, &out.UpdatedAt); err != nil {
		return nil, err
	}
	out.TotalAmount = dec(totalAmount)
	out.TaxAmount = dec(taxAmount)
	out.SubtotalAmount = out.TotalAmount.Sub(out.TaxAmount)
	return &out, nil
}

func (r *Repository) GetDebitNote(ctx context.Context, exec DBTX, id string) (*domain.DebitNoteRow, error) {
	return r.getDebitNoteTx(ctx, exec, id)
}

func (r *Repository) LockDebitNote(ctx context.Context, exec DBTX, id string) (*domain.DebitNoteRow, error) {
	if _, err := exec.Exec(ctx, `SELECT 1 FROM purchasing.debit_notes WHERE id = $1 FOR UPDATE`, id); err != nil {
		return nil, fmt.Errorf("kunci nota debit: %w", err)
	}
	return r.getDebitNoteTx(ctx, exec, id)
}

func (r *Repository) getDebitNoteTx(ctx context.Context, exec DBTX, id string) (*domain.DebitNoteRow, error) {
	row, err := scanDebitNoteHeader(exec.QueryRow(ctx, debitNoteHeaderColumns+" WHERE dn.id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	row.Items, err = r.debitNoteItems(ctx, exec, id)
	if err != nil {
		return nil, err
	}
	return row, nil
}

func (r *Repository) debitNoteItems(ctx context.Context, exec DBTX, debitNoteID string) ([]domain.DebitNoteItemRow, error) {
	rows, err := exec.Query(ctx, `SELECT i.id::text, i.debit_note_id::text, i.item_type, i.product_id, i.ingredient_id,
		COALESCE(p.sku, ing.code, ''), COALESCE(p.name, ing.name, ''),
		i.unit_id, u.code, u.name, i.batch_id::text, i.batch_number,
		i.quantity_returned::text, i.unit_price::text, i.subtotal_amount::text, i.notes, i.created_at
		FROM purchasing.debit_note_items i
		LEFT JOIN master.products p ON p.id = i.product_id
		LEFT JOIN master.ingredients ing ON ing.id = i.ingredient_id
		JOIN master.units u ON u.id = i.unit_id
		WHERE i.debit_note_id = $1
		ORDER BY i.created_at, i.id`, debitNoteID)
	if err != nil {
		return nil, fmt.Errorf("daftar item nota debit: %w", err)
	}
	defer rows.Close()
	out := make([]domain.DebitNoteItemRow, 0)
	for rows.Next() {
		var row domain.DebitNoteItemRow
		var qty, price, subtotal string
		if err := rows.Scan(&row.ID, &row.DebitNoteID, &row.ItemType, &row.ProductID, &row.IngredientID,
			&row.ItemCode, &row.ItemName, &row.UnitID, &row.UnitCode, &row.UnitName,
			&row.BatchID, &row.BatchNumber, &qty, &price, &subtotal, &row.Notes, &row.CreatedAt); err != nil {
			return nil, err
		}
		row.QuantityReturned = dec(qty)
		row.UnitPrice = dec(price)
		row.SubtotalAmount = dec(subtotal)
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	// Enrich after the result set is fully closed: pgx forbids nested queries on
	// the same connection while rows are still open.
	for i := range out {
		row := &out[i]
		if factor, err := r.ItemConversionFactor(ctx, exec, row.ItemType, row.ProductID, row.IngredientID, row.UnitID); err == nil {
			row.ConversionFactor = factor
			row.BaseQuantity = roundValue(row.QuantityReturned.Mul(factor), 4)
		}
		if row.BatchID != nil && *row.BatchID != "" {
			var available string
			if err := exec.QueryRow(ctx, `SELECT COALESCE(quantity, 0)::text FROM inventory.batch_stocks
				WHERE batch_id = $1::uuid AND outlet_id = (SELECT outlet_id FROM purchasing.debit_notes WHERE id = $2)`,
				*row.BatchID, debitNoteID).Scan(&available); err == nil {
				row.AvailableQuantity = dec(available)
			}
		}
	}
	return out, nil
}

// LatestVendorBillIDForOrder resolves the newest vendor bill linked to a
// purchase order, used when a financial debit note must be attached to a bill.
func (r *Repository) LatestVendorBillIDForOrder(ctx context.Context, exec DBTX, purchaseOrderID string) (*string, error) {
	var id string
	err := exec.QueryRow(ctx, `SELECT id::text FROM purchasing.vendor_bills
		WHERE purchase_order_id = $1::uuid AND payment_status <> 'CANCELLED'
		ORDER BY created_at DESC LIMIT 1`, purchaseOrderID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ambil faktur pemasok terakhir: %w", err)
	}
	return &id, nil
}

func (r *Repository) CreateDebitNote(ctx context.Context, exec DBTX, input domain.DebitNoteInput, number, actorID string,
	subtotal, total decimal.Decimal) (string, error) {
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO purchasing.debit_notes
		(debit_note_number, vendor_id, buyer_company_id, outlet_id, goods_receipt_id, vendor_bill_id,
		 return_reason, status, total_amount, tax_amount, notes, created_by_user_id)
		VALUES ($1, $2, $3, $4, $5::uuid, $6::uuid, $7, 'DRAFT', $8, $9, $10, $11::uuid)
		RETURNING id::text`,
		number, input.VendorID, input.BuyerCompanyID, input.OutletID, input.GoodsReceiptID, input.VendorBillID,
		input.ReturnReason, total, input.TaxAmount, input.Notes, actorID).Scan(&id); err != nil {
		return "", fmt.Errorf("simpan nota debit: %w", err)
	}
	for _, item := range input.Items {
		lineTotal := roundValue(item.QuantityReturned.Mul(item.UnitPrice), 4)
		if _, err := exec.Exec(ctx, `INSERT INTO purchasing.debit_note_items
			(debit_note_id, item_type, product_id, ingredient_id, unit_id, batch_id,
			 quantity_returned, unit_price, subtotal_amount, batch_number, notes)
			VALUES ($1::uuid, $2, $3, $4, $5, $6::uuid, $7, $8, $9, $10, $11)`,
			id, item.ItemType, item.ProductID, item.IngredientID, item.UnitID, item.BatchID,
			item.QuantityReturned, item.UnitPrice, lineTotal, item.BatchNumber, item.Notes); err != nil {
			return "", fmt.Errorf("simpan item nota debit: %w", err)
		}
	}
	_ = subtotal
	return id, nil
}

func (r *Repository) SetDebitNoteStatus(ctx context.Context, exec DBTX, id, fromStatus, toStatus string) error {
	tag, err := exec.Exec(ctx, `UPDATE purchasing.debit_notes
		SET status = $3, updated_at = NOW()
		WHERE id = $1 AND status = $2`, id, fromStatus, toStatus)
	if err != nil {
		return fmt.Errorf("ubah status nota debit: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	return nil
}

func (r *Repository) MarkDebitNoteDisputed(ctx context.Context, exec DBTX, id, fromStatus, reason string) error {
	tag, err := exec.Exec(ctx, `UPDATE purchasing.debit_notes
		SET status = 'DISPUTED', dispute_reason = $3, dispute_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND status = $2`, id, fromStatus, reason)
	if err != nil {
		return fmt.Errorf("tandai sengketa nota debit: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	return nil
}

func (r *Repository) MarkDebitNoteRejected(ctx context.Context, exec DBTX, id, fromStatus, reason string) error {
	tag, err := exec.Exec(ctx, `UPDATE purchasing.debit_notes
		SET status = 'REJECTED_BY_VENDOR', rejection_reason = $3, rejected_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND status = $2`, id, fromStatus, reason)
	if err != nil {
		return fmt.Errorf("catat penolakan vendor nota debit: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	return nil
}

// --- Inventory integration for physical returns -----------------------------

// LockBatchInventory locks one batch balance at an outlet and returns the batch
// identity used to validate the returned line.
func (r *Repository) LockBatchInventory(ctx context.Context, exec DBTX, batchID string, outletID int) (string, string, *int, *int, decimal.Decimal, error) {
	var batchNumber, itemType string
	var productID, ingredientID *int
	err := exec.QueryRow(ctx, `SELECT batch_number, item_type, product_id, ingredient_id
		FROM inventory.item_batches WHERE id = $1::uuid`, batchID).
		Scan(&batchNumber, &itemType, &productID, &ingredientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil, nil, decimal.Zero, fmt.Errorf("%w: batch tidak ditemukan", ErrInvalidInput)
	}
	if err != nil {
		return "", "", nil, nil, decimal.Zero, fmt.Errorf("ambil batch: %w", err)
	}
	var quantity string
	err = exec.QueryRow(ctx, `SELECT quantity::text FROM inventory.batch_stocks
		WHERE batch_id = $1::uuid AND outlet_id = $2 FOR UPDATE`, batchID, outletID).Scan(&quantity)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil, nil, decimal.Zero, fmt.Errorf("%w: saldo batch di cabang ini tidak ditemukan", ErrInvalidInput)
	}
	if err != nil {
		return "", "", nil, nil, decimal.Zero, fmt.Errorf("kunci saldo batch: %w", err)
	}
	return batchNumber, itemType, productID, ingredientID, dec(quantity), nil
}

func (r *Repository) DecreaseBatchStock(ctx context.Context, exec DBTX, batchID string, outletID int, quantity decimal.Decimal) error {
	tag, err := exec.Exec(ctx, `UPDATE inventory.batch_stocks
		SET quantity = quantity - $3, updated_at = NOW()
		WHERE batch_id = $1::uuid AND outlet_id = $2 AND quantity >= $3`, batchID, outletID, quantity)
	if err != nil {
		return fmt.Errorf("kurangi saldo batch: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: kuantitas retur melebihi saldo batch yang tersedia", ErrInvalidInput)
	}
	return nil
}

func (r *Repository) DecreaseProductStock(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int,
	outletID int, quantity decimal.Decimal) error {
	var tag interface{ RowsAffected() int64 }
	var err error
	if itemType == "PRODUCT" {
		t, e := exec.Exec(ctx, `UPDATE inventory.product_stocks
			SET quantity = quantity - $1, updated_at = NOW()
			WHERE product_id = $2 AND outlet_id = $3 AND location_code = 'MAIN' AND quantity >= $1`,
			quantity, *productID, outletID)
		tag, err = t, e
	} else {
		t, e := exec.Exec(ctx, `UPDATE inventory.product_stocks
			SET quantity = quantity - $1, updated_at = NOW()
			WHERE ingredient_id = $2 AND outlet_id = $3 AND location_code = 'MAIN' AND quantity >= $1`,
			quantity, *ingredientID, outletID)
		tag, err = t, e
	}
	if err != nil {
		return fmt.Errorf("kurangi saldo stok cabang: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: kuantitas retur melebihi saldo stok cabang", ErrInvalidInput)
	}
	return nil
}

// ConsumeValuationLayersForReturn consumes FIFO layers for one returned batch
// and returns the weighted base unit cost used on the stock movement detail.
func (r *Repository) ConsumeValuationLayersForReturn(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int,
	outletID int, batchID string, quantity decimal.Decimal) (decimal.Decimal, error) {
	rows, err := exec.Query(ctx, `SELECT id::text, quantity_remaining::text, unit_cost::text
		FROM inventory.valuation_layers
		WHERE outlet_id = $1 AND batch_id = $2::uuid AND quantity_remaining > 0
		  AND ((item_type = 'PRODUCT' AND product_id = $3)
		    OR (item_type = 'INGREDIENT' AND ingredient_id = $4))
		ORDER BY received_at ASC NULLS LAST, created_at ASC
		FOR UPDATE`,
		outletID, batchID, productID, ingredientID)
	if err != nil {
		return decimal.Zero, fmt.Errorf("ambil lapisan valuasi retur: %w", err)
	}
	defer rows.Close()
	type layer struct {
		id        string
		remaining decimal.Decimal
		cost      decimal.Decimal
	}
	layers := make([]layer, 0)
	totalAvailable := decimal.Zero
	for rows.Next() {
		var id, remaining, cost string
		if err := rows.Scan(&id, &remaining, &cost); err != nil {
			return decimal.Zero, err
		}
		l := layer{id: id, remaining: dec(remaining), cost: dec(cost)}
		layers = append(layers, l)
		totalAvailable = totalAvailable.Add(l.remaining)
	}
	if err := rows.Err(); err != nil {
		return decimal.Zero, err
	}
	if quantity.GreaterThan(totalAvailable) {
		return decimal.Zero, fmt.Errorf("%w: lapisan valuasi batch tidak mencukupi untuk retur", ErrInvalidInput)
	}
	remainingToConsume := quantity
	consumedValue := decimal.Zero
	for _, l := range layers {
		if !remainingToConsume.GreaterThan(decimal.Zero) {
			break
		}
		take := l.remaining
		if take.GreaterThan(remainingToConsume) {
			take = remainingToConsume
		}
		next := l.remaining.Sub(take)
		if _, err := exec.Exec(ctx, `UPDATE inventory.valuation_layers
			SET quantity_remaining = $1 WHERE id = $2::uuid`, next, l.id); err != nil {
			return decimal.Zero, fmt.Errorf("konsumsi lapisan valuasi retur: %w", err)
		}
		consumedValue = consumedValue.Add(take.Mul(l.cost))
		remainingToConsume = remainingToConsume.Sub(take)
	}
	if remainingToConsume.GreaterThan(decimal.Zero) {
		return decimal.Zero, fmt.Errorf("%w: lapisan valuasi batch tidak mencukupi untuk retur", ErrInvalidInput)
	}
	if quantity.IsZero() {
		return decimal.Zero, nil
	}
	return roundValue(consumedValue.Div(quantity), 4), nil
}

func (r *Repository) InsertReturnStockMovement(ctx context.Context, exec DBTX, number, idempotencyKey string,
	outletID int, debitNoteID, referenceNumber, actorID string, notes *string) (string, error) {
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_movements
		(movement_number, idempotency_key, outlet_id, movement_type, source_document_type, source_document_id,
		 reference_number, created_by_user_id, notes)
		VALUES ($1, NULLIF($2, ''), $3, 'PURCHASE_RETURN', 'DEBIT_NOTE', $4::uuid, $5, $6::uuid, $7)
		RETURNING id::text`, number, idempotencyKey, outletID, debitNoteID, referenceNumber, actorID, notes).Scan(&id); err != nil {
		return "", fmt.Errorf("catat mutasi retur pembelian: %w", err)
	}
	return id, nil
}

func (r *Repository) MarkGoodsReceiptReturnedPartial(ctx context.Context, exec DBTX, receiptID string) error {
	_, err := exec.Exec(ctx, `UPDATE purchasing.goods_receipts
		SET status = 'RETURNED_PARTIAL', updated_at = NOW()
		WHERE id = $1 AND status IN ('RECEIVED', 'INSPECTED')`, receiptID)
	if err != nil {
		return fmt.Errorf("perbarui status penerimaan barang: %w", err)
	}
	return nil
}

// CreditVendorBill atomically increases the credited amount of a bill. The
// credited amount may never exceed the bill total; the bill is marked PAID only
// when paid_amount + credited_amount covers the total.
func (r *Repository) CreditVendorBill(ctx context.Context, exec DBTX, billID string, amount decimal.Decimal) error {
	return r.adjustVendorBillCredit(ctx, exec, billID, amount)
}

// RestoreVendorBillCredit reopens a bill's payable balance after a debit note
// is rejected by the vendor. Only amounts actually credited are restored; the
// payment status is recomputed to avoid a stale PAID flag.
func (r *Repository) RestoreVendorBillCredit(ctx context.Context, exec DBTX, billID string, amount decimal.Decimal) (decimal.Decimal, error) {
	return r.adjustVendorBillCreditAmount(ctx, exec, billID, amount)
}

// RecomputeVendorBillStatus recalculates payment_status from the persisted
// total, credited, and paid amounts without changing any amounts.
func (r *Repository) RecomputeVendorBillStatus(ctx context.Context, exec DBTX, billID string) error {
	_, err := r.adjustVendorBillCreditAmount(ctx, exec, billID, decimal.Zero)
	return err
}

func (r *Repository) adjustVendorBillCredit(ctx context.Context, exec DBTX, billID string, delta decimal.Decimal) error {
	_, err := r.adjustVendorBillCreditAmount(ctx, exec, billID, delta)
	return err
}

func (r *Repository) adjustVendorBillCreditAmount(ctx context.Context, exec DBTX, billID string, delta decimal.Decimal) (decimal.Decimal, error) {
	var totalRaw, creditedRaw, paidRaw, currentStatus string
	if err := exec.QueryRow(ctx, `SELECT total_amount::text, credited_amount::text, paid_amount::text, payment_status
		FROM purchasing.vendor_bills WHERE id = $1 FOR UPDATE`, billID).
		Scan(&totalRaw, &creditedRaw, &paidRaw, &currentStatus); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return decimal.Zero, fmt.Errorf("%w: faktur pemasok tidak ditemukan", ErrInvalidInput)
		}
		return decimal.Zero, fmt.Errorf("kunci faktur pemasok: %w", err)
	}
	total := dec(totalRaw)
	credited := dec(creditedRaw)
	paid := dec(paidRaw)
	if delta.GreaterThan(decimal.Zero) && credited.Add(delta).GreaterThan(total) {
		return decimal.Zero, fmt.Errorf("%w: nilai retur melebihi sisa nilai faktur yang dapat dikreditkan", ErrInvalidInput)
	}
	next := roundValue(credited.Add(delta), 4)
	if next.LessThan(decimal.Zero) {
		next = decimal.Zero
	}
	if next.GreaterThan(total) {
		next = total
	}
	if currentStatus == "CANCELLED" {
		if _, err := exec.Exec(ctx, `UPDATE purchasing.vendor_bills
			SET credited_amount = $2, updated_at = NOW() WHERE id = $1`, billID, next); err != nil {
			return decimal.Zero, fmt.Errorf("perbarui kredit faktur pemasok: %w", err)
		}
		return next, nil
	}
	status := "UNPAID"
	if paid.Add(next).GreaterThanOrEqual(total) && total.GreaterThan(decimal.Zero) {
		status = "PAID"
	} else if paid.GreaterThan(decimal.Zero) {
		status = "PARTIALLY_PAID"
	}
	if total.IsZero() {
		status = "PAID"
	}
	if _, err := exec.Exec(ctx, `UPDATE purchasing.vendor_bills
		SET credited_amount = $2, payment_status = $3, updated_at = NOW()
		WHERE id = $1`, billID, next, status); err != nil {
		return decimal.Zero, fmt.Errorf("kreditkan faktur pemasok: %w", err)
	}
	return next, nil
}

// ReturnMovementDetails lists the physical lines recorded when a debit note
// was issued so a rejection can restore stock, valuation, and append a
// reversal movement with the exact quantities and costs.
type ReturnMovementDetail struct {
	ItemType     string
	ProductID    *int
	IngredientID *int
	Quantity     decimal.Decimal
	UnitCost     decimal.Decimal
	BatchID      *string
}

func (r *Repository) ReturnMovementDetails(ctx context.Context, exec DBTX, debitNoteID string) ([]ReturnMovementDetail, error) {
	rows, err := exec.Query(ctx, `SELECT d.item_type, d.product_id, d.ingredient_id, d.quantity::text,
		COALESCE(d.unit_cost, 0)::text, d.batch_id::text
		FROM inventory.stock_movements sm
		JOIN inventory.stock_movement_details d ON d.stock_movement_id = sm.id
		WHERE sm.source_document_type = 'DEBIT_NOTE' AND sm.source_document_id = $1::uuid
		  AND sm.movement_type = 'PURCHASE_RETURN'
		ORDER BY d.created_at, d.id`, debitNoteID)
	if err != nil {
		return nil, fmt.Errorf("ambil mutasi retur nota debit: %w", err)
	}
	defer rows.Close()
	out := make([]ReturnMovementDetail, 0)
	for rows.Next() {
		var line ReturnMovementDetail
		var qty, cost string
		if err := rows.Scan(&line.ItemType, &line.ProductID, &line.IngredientID, &qty, &cost, &line.BatchID); err != nil {
			return nil, err
		}
		line.Quantity = dec(qty)
		line.UnitCost = dec(cost)
		out = append(out, line)
	}
	return out, rows.Err()
}

func (r *Repository) IncreaseBatchStock(ctx context.Context, exec DBTX, batchID string, outletID int, quantity decimal.Decimal) error {
	tag, err := exec.Exec(ctx, `UPDATE inventory.batch_stocks
		SET quantity = quantity + $3, updated_at = NOW()
		WHERE batch_id = $1::uuid AND outlet_id = $2`, batchID, outletID, quantity)
	if err != nil {
		return fmt.Errorf("pulihkan saldo batch: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: saldo batch untuk pemulihan tidak ditemukan", ErrInvalidState)
	}
	return nil
}

func (r *Repository) IncreaseProductStock(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int,
	outletID int, quantity decimal.Decimal) error {
	var tag interface{ RowsAffected() int64 }
	var err error
	if itemType == "PRODUCT" {
		t, e := exec.Exec(ctx, `UPDATE inventory.product_stocks
			SET quantity = quantity + $1, updated_at = NOW()
			WHERE product_id = $2 AND outlet_id = $3 AND location_code = 'MAIN'`,
			quantity, *productID, outletID)
		tag, err = t, e
	} else {
		t, e := exec.Exec(ctx, `UPDATE inventory.product_stocks
			SET quantity = quantity + $1, updated_at = NOW()
			WHERE ingredient_id = $2 AND outlet_id = $3 AND location_code = 'MAIN'`,
			quantity, *ingredientID, outletID)
		tag, err = t, e
	}
	if err != nil {
		return fmt.Errorf("pulihkan saldo stok cabang: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: saldo stok cabang untuk pemulihan tidak ditemukan", ErrInvalidState)
	}
	return nil
}

func (r *Repository) RestoreValuationLayer(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int,
	outletID int, batchID string, quantity, unitCost decimal.Decimal) error {
	if !quantity.GreaterThan(decimal.Zero) {
		return nil
	}
	if _, err := exec.Exec(ctx, `INSERT INTO inventory.valuation_layers
		(item_type, product_id, ingredient_id, outlet_id, batch_id, quantity_remaining, unit_cost, valuation_method, received_at)
		VALUES ($1, $2, $3, $4, $5::uuid, $6, $7, 'FIFO', NOW())`,
		itemType, productID, ingredientID, outletID, batchID, quantity, unitCost); err != nil {
		return fmt.Errorf("pulihkan lapisan valuasi retur: %w", err)
	}
	return nil
}

func (r *Repository) InsertReturnReversalStockMovement(ctx context.Context, exec DBTX, number, idempotencyKey string,
	outletID int, debitNoteID, referenceNumber, actorID string, notes *string) (string, error) {
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_movements
		(movement_number, idempotency_key, outlet_id, movement_type, source_document_type, source_document_id,
		 reference_number, created_by_user_id, notes)
		VALUES ($1, NULLIF($2, ''), $3, 'PURCHASE_RETURN_REVERSAL', 'DEBIT_NOTE', $4::uuid, $5, $6::uuid, $7)
		RETURNING id::text`, number, idempotencyKey, outletID, debitNoteID, referenceNumber, actorID, notes).Scan(&id); err != nil {
		return "", fmt.Errorf("catat mutasi pembalikan retur pembelian: %w", err)
	}
	return id, nil
}

// ReleaseRejectedResolvedQuantity returns consumed rejected quantities back to
// a goods receipt item after its debit note is rejected or cancelled.
func (r *Repository) ReleaseRejectedResolvedQuantity(ctx context.Context, exec DBTX, receiptItemID string, quantity decimal.Decimal) error {
	if _, err := exec.Exec(ctx, `UPDATE purchasing.goods_receipt_items
		SET rejected_resolved_quantity = GREATEST(rejected_resolved_quantity - $2, 0)
		WHERE id = $1::uuid`, receiptItemID, quantity); err != nil {
		return fmt.Errorf("pulihkan kuantitas ditolak GRN: %w", err)
	}
	return nil
}

func roundValue(value decimal.Decimal, places int32) decimal.Decimal {
	return value.Round(places)
}
