package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/waste/domain"
)

type whereBuilder struct {
	clauses []string
	args    []any
}

func (w *whereBuilder) add(format string, values ...any) {
	indexes := make([]any, 0, len(values))
	for _, value := range values {
		w.args = append(w.args, value)
		indexes = append(indexes, len(w.args))
	}
	w.clauses = append(w.clauses, fmt.Sprintf(format, indexes...))
}

func (w *whereBuilder) sql() string {
	if len(w.clauses) == 0 {
		return "1=1"
	}
	return strings.Join(w.clauses, " AND ")
}

func (w *whereBuilder) addRaw(clause string, values ...any) {
	for _, v := range values {
		w.args = append(w.args, v)
	}
	w.clauses = append(w.clauses, clause)
}

var writeOffSortColumns = map[string]string{
	"write_off_number":                "w.write_off_number",
	"outlet_name":                     "o.name",
	"write_off_reason":                "w.write_off_reason",
	"status":                          "w.status",
	"total_cost_of_goods_sold_loss":   "w.total_cost_of_goods_sold_loss",
	"total_estimated_weight_kilogram": "w.total_estimated_weight_kilogram",
	"submitted_at":                    "w.submitted_at",
	"created_at":                      "w.created_at",
}

const writeOffSelect = `SELECT w.id::text, w.write_off_number, w.company_id, c.name, w.outlet_id, o.name,
	w.write_off_reason, w.reason_notes, w.evidence_photo_url,
	w.deducts_inventory, w.source_type, w.source_document_number, w.settlement_scheme, w.source_document_id::text, w.status,
	w.total_cost_of_goods_sold_loss::text, w.total_estimated_weight_kilogram::text,
	COALESCE(req.full_name, ''), w.submitted_at, app.full_name, w.approved_at, w.rejection_reason,
	COALESCE(ist.item_count, 0), COALESCE(ist.total_quantity, 0)::text, w.created_at, w.updated_at
	FROM waste.stock_write_offs w
	JOIN master.companies c ON c.id = w.company_id
	JOIN master.outlets o ON o.id = w.outlet_id
	LEFT JOIN iam.users req ON req.id = w.requested_by_user_id
	LEFT JOIN iam.users app ON app.id = w.approved_by_user_id
	LEFT JOIN LATERAL (
		SELECT COUNT(*)::int AS item_count, COALESCE(SUM(i.quantity_written_off), 0) AS total_quantity
		FROM waste.stock_write_off_items i WHERE i.stock_write_off_id = w.id
	) ist ON true`

func scanWriteOff(sc rowScanner) (domain.StockWriteOffRow, error) {
	var row domain.StockWriteOffRow
	var loss, weight, totalQty string
	err := sc.Scan(&row.ID, &row.WriteOffNumber, &row.CompanyID, &row.CompanyName, &row.OutletID, &row.OutletName,
		&row.WriteOffReason, &row.ReasonNotes, &row.EvidencePhotoURL,
		&row.DeductsInventory, &row.SourceType, &row.SourceDocumentNumber, &row.SettlementScheme, &row.SourceDocumentID,
		&row.Status,
		&loss, &weight, &row.RequestedByName, &row.SubmittedAt, &row.ApprovedByName, &row.ApprovedAt,
		&row.RejectionReason, &row.ItemCount, &totalQty, &row.CreatedAt, &row.UpdatedAt)
	if err != nil {
		return row, err
	}
	row.TotalLoss = dec(loss)
	row.TotalWeight = dec(weight)
	row.TotalQuantity = dec(totalQty)
	return row, nil
}

func buildWriteOffWhere(f domain.StockWriteOffFilter) *whereBuilder {
	w := &whereBuilder{}
	if f.OutletID != nil {
		w.add("w.outlet_id = $%d", *f.OutletID)
	}
	if strings.TrimSpace(f.Status) != "" {
		w.add("w.status = $%d", strings.TrimSpace(f.Status))
	}
	if strings.TrimSpace(f.Reason) != "" {
		w.add("w.write_off_reason = $%d", strings.TrimSpace(f.Reason))
	}
	if strings.TrimSpace(f.Search) != "" {
		w.add("(w.write_off_number ILIKE '%%' || $%d || '%%' OR w.reason_notes ILIKE '%%' || $%d || '%%' OR EXISTS (SELECT 1 FROM waste.stock_write_off_items si LEFT JOIN master.products sp ON sp.id = si.product_id LEFT JOIN master.ingredients sn ON sn.id = si.ingredient_id WHERE si.stock_write_off_id = w.id AND (COALESCE(sp.name, sn.name, '') ILIKE '%%' || $%d || '%%' OR COALESCE(sp.sku, sn.code, '') ILIKE '%%' || $%d || '%%')))", strings.TrimSpace(f.Search), strings.TrimSpace(f.Search), strings.TrimSpace(f.Search), strings.TrimSpace(f.Search))
	}
	if strings.TrimSpace(f.DateFrom) != "" {
		w.add("w.created_at::date >= $%d::date", strings.TrimSpace(f.DateFrom))
	}
	if strings.TrimSpace(f.DateTo) != "" {
		w.add("w.created_at::date <= $%d::date", strings.TrimSpace(f.DateTo))
	}
	return w
}

func (r *Repository) ListWriteOffs(ctx context.Context, exec DBTX, f domain.StockWriteOffFilter) ([]domain.StockWriteOffRow, int64, *domain.StockWriteOffSummary, error) {
	page, limit := normalizePage(f.Page, f.Limit)
	where := buildWriteOffWhere(f)

	summary := &domain.StockWriteOffSummary{}
	var total int64
	var lossSum, weightSum, qtySum string
	err := exec.QueryRow(ctx, `SELECT COUNT(*)::bigint,
		COUNT(*) FILTER (WHERE w.status = 'SUBMITTED')::bigint,
		COUNT(*) FILTER (WHERE w.status = 'APPROVED')::bigint,
		COALESCE(SUM(CASE WHEN w.status = 'APPROVED' THEN w.total_cost_of_goods_sold_loss ELSE 0 END), 0)::text,
		COALESCE(SUM(w.total_estimated_weight_kilogram), 0)::text,
		COALESCE(SUM((SELECT COALESCE(SUM(i.quantity_written_off), 0) FROM waste.stock_write_off_items i WHERE i.stock_write_off_id = w.id)), 0)::text
		FROM waste.stock_write_offs w
		JOIN master.outlets o ON o.id = w.outlet_id
		WHERE `+where.sql(), where.args...).
		Scan(&total, &summary.SubmittedCount, &summary.ApprovedCount, &lossSum, &weightSum, &qtySum)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("hitung ringkasan pemusnahan stok: %w", err)
	}
	summary.TotalDocuments = total
	summary.TotalLoss = dec(lossSum)
	summary.TotalWeight = dec(weightSum)
	summary.TotalQuantity = dec(qtySum)

	orderBy := sortedClause(f.SortBy, f.SortDir, writeOffSortColumns, "w.created_at DESC")
	args := append([]any{}, where.args...)
	args = append(args, limit, (page-1)*limit)
	query := fmt.Sprintf(`%s WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d`, writeOffSelect, where.sql(), orderBy, len(args)-1, len(args))
	rows, err := exec.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("ambil daftar pemusnahan stok: %w", err)
	}
	defer rows.Close()
	out := make([]domain.StockWriteOffRow, 0)
	for rows.Next() {
		row, err := scanWriteOff(rows)
		if err != nil {
			return nil, 0, nil, err
		}
		out = append(out, row)
	}
	return out, total, summary, rows.Err()
}

func (r *Repository) GetWriteOff(ctx context.Context, exec DBTX, id string) (*domain.StockWriteOffRow, error) {
	row, err := scanWriteOff(exec.QueryRow(ctx, writeOffSelect+` WHERE w.id = $1::uuid`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil pemusnahan stok: %w", err)
	}
	items, err := r.writeOffItems(ctx, exec, id)
	if err != nil {
		return nil, err
	}
	row.Items = items
	return &row, nil
}

func (r *Repository) writeOffItems(ctx context.Context, exec DBTX, writeOffID string) ([]domain.StockWriteOffItem, error) {
	rows, err := exec.Query(ctx, `SELECT i.id::text, i.item_type, i.product_id, i.ingredient_id, i.device_id,
		COALESCE(p.sku, g.code, dv.device_code, ''), COALESCE(p.name, g.name, dv.device_name, ''),
		i.unit_id, COALESCE(u.code, ''), COALESCE(u.name, ''),
		COALESCE(i.batch_id::text, ''), COALESCE(b.batch_number, ''), to_char(b.expiry_date, 'YYYY-MM-DD'),
		i.waste_type_id, COALESCE(wt.code, ''), COALESCE(wt.name, ''),
		i.quantity_written_off::text, i.unit_cost_of_goods_sold::text,
		i.total_cost_of_goods_sold_loss::text, i.estimated_weight_kilogram::text,
		i.stock_reservation_id::text, i.notes
		FROM waste.stock_write_off_items i
		LEFT JOIN master.products p ON p.id = i.product_id
		LEFT JOIN master.ingredients g ON g.id = i.ingredient_id
		LEFT JOIN master.devices dv ON dv.id = i.device_id
		LEFT JOIN master.units u ON u.id = i.unit_id
		LEFT JOIN inventory.item_batches b ON b.id = i.batch_id
		LEFT JOIN master.waste_types wt ON wt.id = i.waste_type_id
		WHERE i.stock_write_off_id = $1::uuid
		ORDER BY COALESCE(p.name, g.name, dv.device_name, ''), b.batch_number`, writeOffID)
	if err != nil {
		return nil, fmt.Errorf("ambil rincian pemusnahan stok: %w", err)
	}
	defer rows.Close()
	out := make([]domain.StockWriteOffItem, 0)
	for rows.Next() {
		var it domain.StockWriteOffItem
		var qty, unitCost, totalLoss, weight string
		if err := rows.Scan(&it.ID, &it.ItemType, &it.ProductID, &it.IngredientID, &it.DeviceID,
			&it.ItemCode, &it.ItemName, &it.UnitID, &it.UnitCode, &it.UnitName,
			&it.BatchID, &it.BatchNumber, &it.ExpiryDate,
			&it.WasteTypeID, &it.WasteTypeCode, &it.WasteTypeName,
			&qty, &unitCost, &totalLoss, &weight,
			&it.StockReservationID, &it.Notes); err != nil {
			return nil, err
		}
		it.QuantityWrittenOff = dec(qty)
		it.UnitCostOfGoodsSold = dec(unitCost)
		it.TotalLoss = dec(totalLoss)
		it.EstimatedWeight = dec(weight)
		out = append(out, it)
	}
	return out, rows.Err()
}

// BatchOptions returns batch inventory rows for the AJAX picker, including
// expiry, Real ATP (physical minus active reservations), and FIFO unit cost.
func (r *Repository) BatchOptions(ctx context.Context, exec DBTX, outletID int, query string, limit int) ([]domain.BatchOption, error) {
	if limit <= 0 || limit > 50 {
		limit = 15
	}
	rows, err := exec.Query(ctx, `SELECT b.id::text, b.batch_number, b.item_type, b.product_id, b.ingredient_id,
		COALESCE(p.sku, g.code, ''), COALESCE(p.name, g.name, ''),
		COALESCE(p.unit_id, g.unit_id, 0), COALESCE(u.code, ''), COALESCE(u.name, ''),
		to_char(b.expiry_date, 'YYYY-MM-DD'), bs.quantity::text,
		COALESCE(res.reserved, 0)::text, COALESCE(vl.unit_cost, 0)::text
		FROM inventory.batch_stocks bs
		JOIN inventory.item_batches b ON b.id = bs.batch_id
		LEFT JOIN master.products p ON p.id = b.product_id
		LEFT JOIN master.ingredients g ON g.id = b.ingredient_id
		LEFT JOIN master.units u ON u.id = COALESCE(p.unit_id, g.unit_id)
		LEFT JOIN LATERAL (
			SELECT COALESCE(SUM(r.quantity), 0) AS reserved
			FROM inventory.stock_reservations r
			WHERE r.batch_id = bs.batch_id AND r.outlet_id = bs.outlet_id AND r.status = 'ACTIVE'
		) res ON true
		LEFT JOIN LATERAL (
			SELECT CASE WHEN SUM(v.quantity_remaining) > 0
				THEN ROUND(SUM(v.quantity_remaining * v.unit_cost) / SUM(v.quantity_remaining), 4)
				ELSE 0 END AS unit_cost
			FROM inventory.valuation_layers v
			WHERE v.batch_id = bs.batch_id AND v.outlet_id = bs.outlet_id AND v.quantity_remaining > 0
		) vl ON true
		WHERE bs.outlet_id = $1 AND bs.quantity > 0
		  AND ($2 = '' OR b.batch_number ILIKE '%' || $2 || '%'
			OR COALESCE(p.name, g.name, '') ILIKE '%' || $2 || '%'
			OR COALESCE(p.sku, g.code, '') ILIKE '%' || $2 || '%')
		ORDER BY (bs.quantity - COALESCE(res.reserved, 0) > 0) DESC, b.expiry_date ASC NULLS LAST, b.batch_number ASC
		LIMIT $3`, outletID, strings.TrimSpace(query), limit)
	if err != nil {
		return nil, fmt.Errorf("cari batch pemusnahan: %w", err)
	}
	defer rows.Close()
	out := make([]domain.BatchOption, 0)
	for rows.Next() {
		var it domain.BatchOption
		var qty, reserved, unitCost string
		if err := rows.Scan(&it.BatchID, &it.BatchNumber, &it.ItemType, &it.ProductID, &it.IngredientID,
			&it.ItemCode, &it.ItemName, &it.UnitID, &it.UnitCode, &it.UnitName,
			&it.ExpiryDate, &qty, &reserved, &unitCost); err != nil {
			return nil, err
		}
		physical := dec(qty)
		res := dec(reserved)
		it.ReservedQuantity = res
		realATP := physical.Sub(res)
		if realATP.LessThan(decimal.Zero) {
			realATP = decimal.Zero
		}
		it.AvailableQuantity = realATP
		it.UnitCostOfGoodsSold = dec(unitCost)
		out = append(out, it)
	}
	return out, rows.Err()
}

func (r *Repository) CreateWriteOff(ctx context.Context, exec DBTX, id, number string,
	input domain.StockWriteOffInput, actorID string, totalLoss, totalWeight decimal.Decimal) (string, error) {
	if id == "" {
		err := exec.QueryRow(ctx, `INSERT INTO waste.stock_write_offs
			(id, write_off_number, company_id, outlet_id, write_off_reason, reason_notes, evidence_photo_url,
			 status, total_cost_of_goods_sold_loss, total_estimated_weight_kilogram, requested_by_user_id)
			VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, 'DRAFT', $7, $8, NULLIF($9, '')::uuid)
			RETURNING id::text`,
			number, input.CompanyID, input.OutletID, input.WriteOffReason, input.ReasonNotes,
			strPtr(input.EvidencePhotoURL), totalLoss, totalWeight, actorID).Scan(&id)
		if err != nil {
			if isDuplicate(err) {
				return "", ErrDuplicate
			}
			return "", fmt.Errorf("buat pemusnahan stok: %w", err)
		}
		return id, nil
	}
	_, err := exec.Exec(ctx, `UPDATE waste.stock_write_offs
		SET write_off_reason = $2, reason_notes = $3, evidence_photo_url = $4,
		    total_cost_of_goods_sold_loss = $5, total_estimated_weight_kilogram = $6, updated_at = NOW()
		WHERE id = $1::uuid`,
		id, input.WriteOffReason, input.ReasonNotes, strPtr(input.EvidencePhotoURL), totalLoss, totalWeight)
	if err != nil {
		return "", fmt.Errorf("perbarui pemusnahan stok: %w", err)
	}
	return id, nil
}

func (r *Repository) ReplaceWriteOffItems(ctx context.Context, exec DBTX, writeOffID string,
	items []domain.StockWriteOffItemInput, unitCosts []decimal.Decimal, losses []decimal.Decimal) error {
	if _, err := exec.Exec(ctx, `DELETE FROM waste.stock_write_off_items WHERE stock_write_off_id = $1::uuid`, writeOffID); err != nil {
		return fmt.Errorf("hapus rincian pemusnahan: %w", err)
	}
	for idx, it := range items {
		if _, err := exec.Exec(ctx, `INSERT INTO waste.stock_write_off_items
			(stock_write_off_id, item_type, product_id, ingredient_id, unit_id, batch_id,
			 waste_type_id, quantity_written_off, unit_cost_of_goods_sold,
			 total_cost_of_goods_sold_loss, estimated_weight_kilogram, notes)
			VALUES ($1::uuid, $2, $3, $4, $5, NULLIF($6, '')::uuid, $7, $8, $9, $10, $11, $12)`,
			writeOffID, it.ItemType, it.ProductID, it.IngredientID, it.UnitID, it.BatchID,
			it.WasteTypeID, it.QuantityWrittenOff, unitCosts[idx], losses[idx], it.EstimatedWeight, strPtr(it.Notes)); err != nil {
			return fmt.Errorf("simpan rincian pemusnahan: %w", err)
		}
	}
	return nil
}

// CreateAutomatedWriteOff inserts a SUBMITTED write-off generated by an
// upstream pipeline (stock opname or delivery POD). Stock is still on hand, so
// the deduction happens later at approval.
func (r *Repository) CreateAutomatedWriteOff(ctx context.Context, exec DBTX, number string,
	input domain.AutomatedWriteOffInput, actorID string, totalLoss, totalWeight decimal.Decimal) (string, error) {
	return r.createAutomatedWriteOff(ctx, exec, number, input, actorID, totalLoss, totalWeight, true)
}

// CreateAutomatedDeviceWriteOff opens a non-stock write-off for damaged or
// retired devices. Devices never entered batch inventory, so no stock is
// deducted when the write-off is approved.
func (r *Repository) CreateAutomatedDeviceWriteOff(ctx context.Context, exec DBTX, number string,
	input domain.AutomatedWriteOffInput, actorID string, totalLoss, totalWeight decimal.Decimal) (string, error) {
	return r.createAutomatedWriteOff(ctx, exec, number, input, actorID, totalLoss, totalWeight, false)
}

func (r *Repository) createAutomatedWriteOff(ctx context.Context, exec DBTX, number string,
	input domain.AutomatedWriteOffInput, actorID string, totalLoss, totalWeight decimal.Decimal, deductsInventory bool) (string, error) {
	var id string
	err := exec.QueryRow(ctx, `INSERT INTO waste.stock_write_offs
		(write_off_number, company_id, outlet_id, write_off_reason, reason_notes, evidence_photo_url,
		 deducts_inventory, source_type, source_document_id, source_document_number,
		 status, total_cost_of_goods_sold_loss, total_estimated_weight_kilogram,
		 requested_by_user_id, submitted_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, '')::uuid, NULLIF($10, ''),
			'SUBMITTED', $11, $12, NULLIF($13, '')::uuid, NOW())
		RETURNING id::text`,
		number, input.CompanyID, input.OutletID, input.WriteOffReason, input.ReasonNotes, strPtr(input.EvidencePhotoURL),
		deductsInventory, input.SourceType, input.SourceDocumentID, input.SourceDocumentNumber,
		totalLoss, totalWeight, actorID).Scan(&id)
	if err != nil {
		if isDuplicate(err) {
			return "", ErrDuplicate
		}
		return "", fmt.Errorf("buat pemusnahan stok otomatis: %w", err)
	}
	return id, nil
}

// InsertAutomatedWriteOffItem stores one batch line and returns its identity so
// a WRITE_OFF reservation can be linked to it.
func (r *Repository) InsertAutomatedWriteOffItem(ctx context.Context, exec DBTX, writeOffID string,
	item domain.AutomatedWriteOffItem, wasteTypeID int, unitCost, totalLoss decimal.Decimal) (string, error) {
	var id string
	err := exec.QueryRow(ctx, `INSERT INTO waste.stock_write_off_items
		(stock_write_off_id, item_type, product_id, ingredient_id, device_id, unit_id, batch_id,
		 waste_type_id, quantity_written_off, unit_cost_of_goods_sold,
		 total_cost_of_goods_sold_loss, estimated_weight_kilogram)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, NULLIF($7, '')::uuid, $8, $9, $10, $11, $12)
		RETURNING id::text`,
		writeOffID, item.ItemType, item.ProductID, item.IngredientID, item.DeviceID, item.UnitID, item.BatchID,
		wasteTypeID, item.Quantity, unitCost, totalLoss, item.EstimatedWeight).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("simpan rincian pemusnahan otomatis: %w", err)
	}
	return id, nil
}

// DeviceForWriteOff loads the identity, base unit and acquisition cost of a
// device so a damaged or retired unit can be logged as e-waste without touching
// batch inventory.
func (r *Repository) DeviceForWriteOff(ctx context.Context, exec DBTX, deviceID, outletID int) (*domain.DeviceWriteOffInfo, error) {
	var info domain.DeviceWriteOffInfo
	var cost string
	err := exec.QueryRow(ctx, `SELECT d.id, d.device_code, d.device_name, d.outlet_id,
		COALESCE(d.acquisition_cost, 0)::text,
		COALESCE((SELECT u.id FROM master.units u WHERE u.code = 'PCS' LIMIT 1), 0)
		FROM master.devices d
		WHERE d.id = $1`, deviceID).
		Scan(&info.DeviceID, &info.DeviceCode, &info.DeviceName, &info.OutletID, &cost, &info.UnitID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil identitas perangkat: %w", err)
	}
	if info.OutletID != outletID {
		return nil, fmt.Errorf("%w: perangkat bukan milik cabang pemusnahan", ErrInvalidInput)
	}
	info.AcquisitionCost = dec(cost)
	if info.UnitID == 0 {
		return nil, fmt.Errorf("%w: satuan dasar PCS belum tersedia", ErrInvalidInput)
	}
	return &info, nil
}

// CreateDestroyOnSiteWriteOff inserts a non-stock write-off for rejected GRN
// goods that were destroyed before ever entering inventory.
func (r *Repository) CreateDestroyOnSiteWriteOff(ctx context.Context, exec DBTX, number string,
	input domain.DestroyOnSiteInput, actorID string, totalLoss, totalWeight decimal.Decimal) (string, error) {
	var id string
	err := exec.QueryRow(ctx, `INSERT INTO waste.stock_write_offs
		(write_off_number, company_id, outlet_id, write_off_reason, reason_notes, evidence_photo_url,
		 deducts_inventory, source_type, source_document_id, source_document_number, settlement_scheme,
		 status, total_cost_of_goods_sold_loss, total_estimated_weight_kilogram,
		 requested_by_user_id, submitted_at)
		VALUES ($1, $2, $3, 'QC_REJECTED_DESTROY_ON_SITE', $4, $5,
			FALSE, 'GOODS_RECEIPT_REJECTION', NULLIF($6, '')::uuid, NULLIF($7, ''), $8,
			'SUBMITTED', $9, $10, NULLIF($11, '')::uuid, NOW())
		RETURNING id::text`,
		number, input.CompanyID, input.OutletID, input.Notes, input.EvidencePhotoURL,
		input.GoodsReceiptID, input.GoodsReceiptNumber, input.SettlementScheme,
		totalLoss, totalWeight, actorID).Scan(&id)
	if err != nil {
		if isDuplicate(err) {
			return "", ErrDuplicate
		}
		return "", fmt.Errorf("buat pemusnahan di tempat: %w", err)
	}
	return id, nil
}

// InsertDestroyOnSiteItem stores one rejected line with an informational unit
// cost taken from the GRN unit price. No batch is linked because the goods were
// never received into stock.
func (r *Repository) InsertDestroyOnSiteItem(ctx context.Context, exec DBTX, writeOffID string,
	item domain.DestroyOnSiteItemInput, wasteTypeID int) error {
	if _, err := exec.Exec(ctx, `INSERT INTO waste.stock_write_off_items
		(stock_write_off_id, item_type, product_id, ingredient_id, unit_id, batch_id,
		 waste_type_id, quantity_written_off, unit_cost_of_goods_sold,
		 total_cost_of_goods_sold_loss, estimated_weight_kilogram, notes)
		VALUES ($1::uuid, $2, $3, $4, $5, NULL, $6, $7, $8, $9, $10, $11)`,
		writeOffID, item.ItemType, item.ProductID, item.IngredientID, item.UnitID,
		wasteTypeID, item.Quantity, item.UnitPrice, item.Quantity.Mul(item.UnitPrice), item.EstimatedWeight,
		"Barang ditolak QC pada penerimaan barang, dimusnahkan di tempat."); err != nil {
		return fmt.Errorf("simpan rincian pemusnahan di tempat: %w", err)
	}
	return nil
}

func (r *Repository) SetWriteOffStatus(ctx context.Context, exec DBTX, id, status, actorID string, reason *string) error {
	_, err := exec.Exec(ctx, `UPDATE waste.stock_write_offs SET
		status = $2::varchar,
		submitted_at = CASE WHEN $2::text = 'SUBMITTED' THEN NOW() ELSE submitted_at END,
		approved_by_user_id = CASE WHEN $2::text = 'APPROVED' THEN NULLIF($3, '')::uuid ELSE approved_by_user_id END,
		approved_at = CASE WHEN $2::text = 'APPROVED' THEN NOW() ELSE approved_at END,
		rejection_reason = CASE WHEN $2::text = 'REJECTED' THEN $4 ELSE rejection_reason END,
		updated_at = NOW()
		WHERE id = $1::uuid`, id, status, actorID, strPtr(reason))
	if err != nil {
		return fmt.Errorf("perbarui status pemusnahan stok: %w", err)
	}
	return nil
}

// ReserveBatchStock inserts an ACTIVE WRITE_OFF reservation and increments the
// item's reserved_quantity in inventory.product_stocks.
func (r *Repository) ReserveBatchStock(ctx context.Context, exec DBTX, writeOffID, number, actorID string,
	it domain.StockWriteOffItem, outletID int) (string, error) {
	var reservationID string
	err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_reservations
		(item_type, product_id, ingredient_id, outlet_id, batch_id, quantity, reservation_type, source_type,
		 source_id, reference_number, status, notes, created_by_user_id)
		VALUES ($1, $2, $3, $4, $5::uuid, $6, 'WRITE_OFF', 'WRITE_OFF', $7::uuid, $8, 'ACTIVE',
			'Kunci Real ATP selama pengajuan pemusnahan stok.', NULLIF($9, '')::uuid)
		RETURNING id::text`,
		it.ItemType, it.ProductID, it.IngredientID, outletID, it.BatchID, it.QuantityWrittenOff,
		writeOffID, number, actorID).Scan(&reservationID)
	if err != nil {
		return "", fmt.Errorf("kunci stok pemusnahan: %w", err)
	}
	if _, err := exec.Exec(ctx, `UPDATE waste.stock_write_off_items
		SET stock_reservation_id = $1::uuid WHERE id = $2::uuid`, reservationID, it.ID); err != nil {
		return "", fmt.Errorf("tautkan reservasi item: %w", err)
	}
	col, arg := "product_id", it.ProductID
	if it.ItemType == "INGREDIENT" {
		col, arg = "ingredient_id", it.IngredientID
	}
	if _, err := exec.Exec(ctx, `UPDATE inventory.product_stocks
		SET reserved_quantity = reserved_quantity + $1, updated_at = NOW()
		WHERE `+col+` = $2 AND outlet_id = $3 AND location_code = 'MAIN'`, it.QuantityWrittenOff, arg, outletID); err != nil {
		return "", fmt.Errorf("tambah kunci stok cabang: %w", err)
	}
	return reservationID, nil
}

func (r *Repository) ReleaseReservation(ctx context.Context, exec DBTX, reservationID string, outletID int, status string) error {
	var quantityRaw string
	if err := exec.QueryRow(ctx, `SELECT quantity::text FROM inventory.stock_reservations WHERE id = $1::uuid`, reservationID).Scan(&quantityRaw); err != nil {
		return fmt.Errorf("ambil reservasi pemusnahan: %w", err)
	}
	qty := dec(quantityRaw)
	if _, err := exec.Exec(ctx, `UPDATE inventory.stock_reservations SET status = $2, updated_at = NOW()
		WHERE id = $1::uuid`, reservationID, status); err != nil {
		return fmt.Errorf("lepas reservasi pemusnahan: %w", err)
	}
	// Release the quantity from the item's reserved_quantity.
	if _, err := exec.Exec(ctx, `UPDATE inventory.product_stocks ps SET
		reserved_quantity = GREATEST(0, ps.reserved_quantity - $1), updated_at = NOW()
		FROM waste.stock_write_off_items i
		WHERE i.stock_reservation_id = $2::uuid
		  AND (ps.item_type = 'PRODUCT' AND ps.product_id = i.product_id OR ps.item_type = 'INGREDIENT' AND ps.ingredient_id = i.ingredient_id)
		  AND ps.outlet_id = $3 AND ps.location_code = 'MAIN'`, qty, reservationID, outletID); err != nil {
		return fmt.Errorf("lepas kunci stok cabang: %w", err)
	}
	return nil
}

func (r *Repository) AvailableStockForUpdate(ctx context.Context, exec DBTX, it domain.StockWriteOffItem, outletID int) (decimal.Decimal, error) {
	col, arg := "product_id", it.ProductID
	if it.ItemType == "INGREDIENT" {
		col, arg = "ingredient_id", it.IngredientID
	}
	var raw string
	err := exec.QueryRow(ctx, `SELECT (quantity - reserved_quantity)::text FROM inventory.product_stocks
		WHERE `+col+` = $1 AND outlet_id = $2 AND location_code = 'MAIN' FOR UPDATE`, arg, outletID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return decimal.Zero, nil
	}
	if err != nil {
		return decimal.Zero, fmt.Errorf("ambil saldo tersedia cabang: %w", err)
	}
	return dec(raw), nil
}

func (r *Repository) BatchStockForUpdate(ctx context.Context, exec DBTX, batchID string, outletID int) (decimal.Decimal, error) {
	var raw string
	err := exec.QueryRow(ctx, `SELECT quantity::text FROM inventory.batch_stocks
		WHERE batch_id = $1::uuid AND outlet_id = $2 FOR UPDATE`, batchID, outletID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return decimal.Zero, fmt.Errorf("%w: batch tidak ditemukan pada cabang", ErrInvalidInput)
	}
	if err != nil {
		return decimal.Zero, fmt.Errorf("ambil saldo batch: %w", err)
	}
	return dec(raw), nil
}

// DecreasePhysicalStock deducts batch_stocks.quantity and product_stocks.quantity
// without touching generated or initial columns.
func (r *Repository) DecreasePhysicalStock(ctx context.Context, exec DBTX, it domain.StockWriteOffItem, outletID int) error {
	tag, err := exec.Exec(ctx, `UPDATE inventory.batch_stocks
		SET quantity = quantity - $1, updated_at = NOW()
		WHERE batch_id = $2::uuid AND outlet_id = $3 AND quantity >= $1`,
		it.QuantityWrittenOff, it.BatchID, outletID)
	if err != nil {
		return fmt.Errorf("kurangi saldo batch pemusnahan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: saldo fisik batch tidak mencukupi untuk pemusnahan", ErrInvalidInput)
	}
	col, arg := "product_id", it.ProductID
	if it.ItemType == "INGREDIENT" {
		col, arg = "ingredient_id", it.IngredientID
	}
	stockTag, err := exec.Exec(ctx, `UPDATE inventory.product_stocks
		SET quantity = quantity - $1, updated_at = NOW()
		WHERE `+col+` = $2 AND outlet_id = $3 AND location_code = 'MAIN' AND quantity >= $1`,
		it.QuantityWrittenOff, arg, outletID)
	if err != nil {
		return fmt.Errorf("kurangi saldo cabang pemusnahan: %w", err)
	}
	if stockTag.RowsAffected() == 0 {
		return fmt.Errorf("%w: saldo stok cabang tidak mencukupi untuk pemusnahan", ErrInvalidInput)
	}
	return nil
}

// ConsumeWriteOffValuation consumes valuation layers for the batch and returns
// the weighted unit cost and total loss. Delivered-in-transit damage consumes
// the newest layer first so capitalized freight on the latest transfer is used
// before older stock layers; other write-offs continue FIFO.
func (r *Repository) ConsumeWriteOffValuation(ctx context.Context, exec DBTX, it domain.StockWriteOffItem, outletID int, newestFirst bool) (decimal.Decimal, decimal.Decimal, error) {
	orderBy := "received_at ASC NULLS LAST, created_at ASC"
	if newestFirst {
		orderBy = "received_at DESC NULLS LAST, created_at DESC"
	}
	rows, err := exec.Query(ctx, `SELECT id::text, quantity_remaining::text, unit_cost::text
		FROM inventory.valuation_layers
		WHERE outlet_id = $1 AND batch_id = $2::uuid AND quantity_remaining > 0
		  AND ((item_type = 'PRODUCT' AND product_id = $3)
		    OR (item_type = 'INGREDIENT' AND ingredient_id = $4))
		ORDER BY `+orderBy+`
		FOR UPDATE`, outletID, it.BatchID, it.ProductID, it.IngredientID)
	if err != nil {
		return decimal.Zero, decimal.Zero, fmt.Errorf("ambil lapisan valuasi pemusnahan: %w", err)
	}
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
			rows.Close()
			return decimal.Zero, decimal.Zero, err
		}
		l := layer{id: id, remaining: dec(remaining), cost: dec(cost)}
		layers = append(layers, l)
		totalAvailable = totalAvailable.Add(l.remaining)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return decimal.Zero, decimal.Zero, err
	}
	rows.Close()

	toConsume := it.QuantityWrittenOff
	consumedValue := decimal.Zero
	if totalAvailable.LessThan(toConsume) {
		// Fall back to existing weighted cost if valuation layers are partially
		// recorded; otherwise reject insufficient valuation.
		if totalAvailable.GreaterThan(decimal.Zero) {
			weighted := decimal.Zero
			for _, l := range layers {
				weighted = weighted.Add(l.remaining.Mul(l.cost))
			}
			avg := weighted.Div(totalAvailable)
			consumedValue = totalAvailable.Mul(avg)
			for _, l := range layers {
				if _, err := exec.Exec(ctx, `UPDATE inventory.valuation_layers SET quantity_remaining = 0 WHERE id = $1::uuid`, l.id); err != nil {
					return decimal.Zero, decimal.Zero, err
				}
			}
			remainingQty := toConsume.Sub(totalAvailable)
			loss := consumedValue.Add(remainingQty.Mul(avg))
			return roundValue(avg, 4), roundValue(loss, 4), nil
		}
		return decimal.Zero, decimal.Zero, fmt.Errorf("%w: lapisan valuasi batch tidak ditemukan untuk pemusnahan", ErrInvalidInput)
	}
	for _, l := range layers {
		if !toConsume.GreaterThan(decimal.Zero) {
			break
		}
		take := l.remaining
		if take.GreaterThan(toConsume) {
			take = toConsume
		}
		next := l.remaining.Sub(take)
		if _, err := exec.Exec(ctx, `UPDATE inventory.valuation_layers SET quantity_remaining = $1 WHERE id = $2::uuid`, next, l.id); err != nil {
			return decimal.Zero, decimal.Zero, fmt.Errorf("konsumsi lapisan valuasi pemusnahan: %w", err)
		}
		consumedValue = consumedValue.Add(take.Mul(l.cost))
		toConsume = toConsume.Sub(take)
	}
	unitCost := decimal.Zero
	if it.QuantityWrittenOff.GreaterThan(decimal.Zero) {
		unitCost = roundValue(consumedValue.Div(it.QuantityWrittenOff), 4)
	}
	return unitCost, roundValue(consumedValue, 4), nil
}

func (r *Repository) PreviewBatchUnitCost(ctx context.Context, exec DBTX, it domain.StockWriteOffItemInput, outletID int, newestFirst bool) (decimal.Decimal, error) {
	var raw string
	var err error
	if newestFirst {
		err = exec.QueryRow(ctx, `SELECT COALESCE(unit_cost, 0)::text
			FROM inventory.valuation_layers
			WHERE outlet_id = $1 AND batch_id = $2::uuid AND quantity_remaining > 0
			  AND ((item_type = 'PRODUCT' AND product_id = $3) OR (item_type = 'INGREDIENT' AND ingredient_id = $4))
			ORDER BY received_at DESC NULLS LAST, created_at DESC
			LIMIT 1`,
			outletID, it.BatchID, it.ProductID, it.IngredientID).Scan(&raw)
	} else {
		err = exec.QueryRow(ctx, `SELECT CASE WHEN SUM(quantity_remaining) > 0
			THEN ROUND(SUM(quantity_remaining * unit_cost) / SUM(quantity_remaining), 4) ELSE 0 END::text
			FROM inventory.valuation_layers
			WHERE outlet_id = $1 AND batch_id = $2::uuid AND quantity_remaining > 0
			  AND ((item_type = 'PRODUCT' AND product_id = $3) OR (item_type = 'INGREDIENT' AND ingredient_id = $4))`,
			outletID, it.BatchID, it.ProductID, it.IngredientID).Scan(&raw)
	}
	if err != nil {
		return decimal.Zero, fmt.Errorf("hitung HPP batch: %w", err)
	}
	return dec(raw), nil
}

func (r *Repository) InsertWasteMovement(ctx context.Context, exec DBTX, number, idempotencyKey string,
	outletID int, writeOffID, referenceNumber, actorID string, notes *string) (string, error) {
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_movements
		(movement_number, idempotency_key, outlet_id, movement_type, source_document_type, source_document_id,
		 reference_number, created_by_user_id, notes)
		VALUES ($1, NULLIF($2, ''), $3, 'WASTE', 'STOCK_WRITE_OFF', $4::uuid, $5, NULLIF($6, '')::uuid, $7)
		RETURNING id::text`, number, idempotencyKey, outletID, writeOffID, referenceNumber, actorID, notes).Scan(&id); err != nil {
		return "", fmt.Errorf("catat mutasi WASTE: %w", err)
	}
	return id, nil
}

func (r *Repository) InsertMovementDetail(ctx context.Context, exec DBTX, movementID string,
	it domain.StockWriteOffItem, unitCost decimal.Decimal) error {
	if _, err := exec.Exec(ctx, `INSERT INTO inventory.stock_movement_details
		(stock_movement_id, item_type, product_id, ingredient_id, quantity, unit_cost, batch_id)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7::uuid)`,
		movementID, it.ItemType, it.ProductID, it.IngredientID, it.QuantityWrittenOff, unitCost, it.BatchID); err != nil {
		return fmt.Errorf("catat rincian mutasi limbah: %w", err)
	}
	return nil
}

func (r *Repository) UpdateWriteOffItemCost(ctx context.Context, exec DBTX, itemID string, unitCost, totalLoss decimal.Decimal) error {
	if _, err := exec.Exec(ctx, `UPDATE waste.stock_write_off_items
		SET unit_cost_of_goods_sold = $2, total_cost_of_goods_sold_loss = $3
		WHERE id = $1::uuid`, itemID, unitCost, totalLoss); err != nil {
		return fmt.Errorf("perbarui HPP rincian pemusnahan: %w", err)
	}
	return nil
}

func (r *Repository) UpdateWriteOffTotals(ctx context.Context, exec DBTX, id string, totalLoss, totalWeight decimal.Decimal) error {
	if _, err := exec.Exec(ctx, `UPDATE waste.stock_write_offs
		SET total_cost_of_goods_sold_loss = $2, total_estimated_weight_kilogram = $3, updated_at = NOW()
		WHERE id = $1::uuid`, id, totalLoss, totalWeight); err != nil {
		return fmt.Errorf("perbarui total kerugian pemusnahan: %w", err)
	}
	return nil
}

func (r *Repository) OutletCompany(ctx context.Context, exec DBTX, outletID int) (int, error) {
	var companyID int
	err := exec.QueryRow(ctx, `SELECT company_id FROM master.outlets WHERE id = $1`, outletID).Scan(&companyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("%w: cabang tidak ditemukan", ErrInvalidInput)
	}
	if err != nil {
		return 0, fmt.Errorf("ambil perusahaan cabang: %w", err)
	}
	return companyID, nil
}

func (r *Repository) WriteOffByDocument(ctx context.Context, exec DBTX, id string) (*domain.StockWriteOffRow, error) {
	return r.GetWriteOff(ctx, exec, id)
}

func parseLocalDate(raw string) (time.Time, error) {
	return time.Parse("2006-01-02", strings.TrimSpace(raw))
}

// BatchForWriteOff loads one batch scoped to an outlet for validation and
// metadata enrichment.
func (r *Repository) BatchForWriteOff(ctx context.Context, exec DBTX, batchID string, outletID int) (*domain.BatchOption, error) {
	var it domain.BatchOption
	var qty, reserved string
	err := exec.QueryRow(ctx, `SELECT b.id::text, b.batch_number, b.item_type, b.product_id, b.ingredient_id,
		COALESCE(p.sku, g.code, ''), COALESCE(p.name, g.name, ''),
		COALESCE(p.unit_id, g.unit_id, 0), COALESCE(u.code, ''), COALESCE(u.name, ''),
		to_char(b.expiry_date, 'YYYY-MM-DD'), bs.quantity::text,
		COALESCE((SELECT SUM(r.quantity) FROM inventory.stock_reservations r
			WHERE r.batch_id = bs.batch_id AND r.outlet_id = bs.outlet_id AND r.status = 'ACTIVE'), 0)::text,
		COALESCE((SELECT ROUND(SUM(v.quantity_remaining * v.unit_cost) / NULLIF(SUM(v.quantity_remaining), 0), 4)
			FROM inventory.valuation_layers v
			WHERE v.batch_id = bs.batch_id AND v.outlet_id = bs.outlet_id AND v.quantity_remaining > 0), 0)::text
		FROM inventory.batch_stocks bs
		JOIN inventory.item_batches b ON b.id = bs.batch_id
		LEFT JOIN master.products p ON p.id = b.product_id
		LEFT JOIN master.ingredients g ON g.id = b.ingredient_id
		LEFT JOIN master.units u ON u.id = COALESCE(p.unit_id, g.unit_id)
		WHERE b.id = $1::uuid AND bs.outlet_id = $2`, batchID, outletID).
		Scan(&it.BatchID, &it.BatchNumber, &it.ItemType, &it.ProductID, &it.IngredientID,
			&it.ItemCode, &it.ItemName, &it.UnitID, &it.UnitCode, &it.UnitName,
			&it.ExpiryDate, &qty, &reserved, &it.AvailableQuantity)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%w: batch tidak ditemukan di cabang ini", ErrInvalidInput)
	}
	if err != nil {
		return nil, fmt.Errorf("ambil batch pemusnahan: %w", err)
	}
	physical := dec(qty)
	res := dec(reserved)
	it.ReservedQuantity = res
	atp := physical.Sub(res)
	if atp.LessThan(decimal.Zero) {
		atp = decimal.Zero
	}
	it.AvailableQuantity = atp
	return &it, nil
}

// SupplierBillInfo is the snapshot of the supplier invoice needed to compute
// proportional PPN on an automatic financial debit note.
type SupplierBillInfo struct {
	ID             string
	SubtotalAmount decimal.Decimal
	TaxAmount      decimal.Decimal
	TotalAmount    decimal.Decimal
	CreditedAmount decimal.Decimal
	PaidAmount     decimal.Decimal
	RemainingTax   decimal.Decimal
	RemainingValue decimal.Decimal
}

// SupplierBillForGoodsReceipt returns the latest active GOODS supplier invoice
// for the purchase order behind a goods receipt, if any.
func (r *Repository) SupplierBillForGoodsReceipt(ctx context.Context, exec DBTX, goodsReceiptID string) (*SupplierBillInfo, error) {
	var info SupplierBillInfo
	var subtotal, tax, total, credited, paid, remainingTax, remainingValue string
	err := exec.QueryRow(ctx, `SELECT vb.id::text, vb.subtotal_amount::text, vb.tax_amount::text,
		vb.total_amount::text, vb.credited_amount::text, vb.paid_amount::text,
		GREATEST(vb.tax_amount - COALESCE((
			SELECT SUM(dn.tax_amount) FROM purchasing.debit_notes dn
			WHERE dn.vendor_bill_id = vb.id AND dn.status <> 'CANCELLED'
		), 0), 0)::text,
		GREATEST(vb.total_amount - vb.paid_amount - GREATEST(vb.credited_amount, COALESCE((
			SELECT SUM(dn.total_amount) FROM purchasing.debit_notes dn
			WHERE dn.vendor_bill_id = vb.id AND dn.status <> 'CANCELLED'
		), 0)), 0)::text
		FROM purchasing.goods_receipts gr
		JOIN purchasing.purchase_orders po ON po.id = gr.purchase_order_id
		JOIN purchasing.vendor_bills vb ON vb.purchase_order_id = po.id
		WHERE gr.id = $1::uuid
		  AND vb.payment_status <> 'CANCELLED'
		  AND COALESCE(vb.bill_type, 'GOODS') = 'GOODS'
		ORDER BY vb.created_at DESC LIMIT 1`, goodsReceiptID).
		Scan(&info.ID, &subtotal, &tax, &total, &credited, &paid, &remainingTax, &remainingValue)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ambil faktur pemasok untuk nota debit: %w", err)
	}
	info.SubtotalAmount = dec(subtotal)
	info.TaxAmount = dec(tax)
	info.TotalAmount = dec(total)
	info.CreditedAmount = dec(credited)
	info.PaidAmount = dec(paid)
	info.RemainingTax = dec(remainingTax)
	info.RemainingValue = dec(remainingValue)
	return &info, nil
}
