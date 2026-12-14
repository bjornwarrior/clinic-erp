package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
)

const serialSelect = `SELECT s.id::text, s.product_id, p.sku, p.name, s.serial_number, s.batch_id::text, b.batch_number,
	s.outlet_id, o.name, s.status, s.warranty_start::text, s.warranty_end::text,
	CASE WHEN s.warranty_end IS NULL THEN 'NONE'
	     WHEN s.warranty_end < CURRENT_DATE THEN 'EXPIRED'
	     WHEN s.warranty_end <= CURRENT_DATE + 30 THEN 'ENDING'
	     ELSE 'ACTIVE' END,
	s.created_at, s.updated_at
	FROM inventory.item_serial_numbers s
	JOIN master.products p ON p.id = s.product_id
	LEFT JOIN inventory.item_batches b ON b.id = s.batch_id
	LEFT JOIN master.outlets o ON o.id = s.outlet_id`

func scanSerial(row pgx.Row) (*domain.SerialNumberRow, error) {
	var it domain.SerialNumberRow
	if err := row.Scan(&it.ID, &it.ProductID, &it.ProductCode, &it.ProductName, &it.SerialNumber, &it.BatchID,
		&it.BatchNumber, &it.OutletID, &it.OutletName, &it.Status, &it.WarrantyStart, &it.WarrantyEnd,
		&it.WarrantyState, &it.CreatedAt, &it.UpdatedAt); err != nil {
		return nil, err
	}
	return &it, nil
}

func (r *Repository) ListSerialNumbers(ctx context.Context, f domain.SerialNumberFilter, outletScope *int) ([]domain.SerialNumberRow, int64, error) {
	conditions := []string{"1=1"}
	args := []any{}
	idx := 1
	if f.OutletID != nil {
		conditions = append(conditions, "s.outlet_id = $"+strconv.Itoa(idx))
		args = append(args, *f.OutletID)
		idx++
	} else if outletScope != nil {
		conditions = append(conditions, "s.outlet_id = $"+strconv.Itoa(idx))
		args = append(args, *outletScope)
		idx++
	}
	if f.ProductID != nil {
		conditions = append(conditions, "s.product_id = $"+strconv.Itoa(idx))
		args = append(args, *f.ProductID)
		idx++
	}
	if strings.TrimSpace(f.Status) != "" {
		conditions = append(conditions, "s.status = $"+strconv.Itoa(idx))
		args = append(args, strings.ToUpper(strings.TrimSpace(f.Status)))
		idx++
	}
	if strings.TrimSpace(f.Search) != "" {
		p := "$" + strconv.Itoa(idx)
		conditions = append(conditions, "(s.serial_number ILIKE '%' || "+p+" || '%' OR p.name ILIKE '%' || "+p+" || '%' OR p.sku ILIKE '%' || "+p+" || '%')")
		args = append(args, strings.TrimSpace(f.Search))
		idx++
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	base := ` FROM inventory.item_serial_numbers s
		JOIN master.products p ON p.id = s.product_id
		LEFT JOIN inventory.item_batches b ON b.id = s.batch_id
		LEFT JOIN master.outlets o ON o.id = s.outlet_id`
	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*)"+base+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count nomor seri: %w", err)
	}
	limitIdx := "$" + strconv.Itoa(idx)
	args = append(args, f.Limit)
	idx++
	offsetIdx := "$" + strconv.Itoa(idx)
	args = append(args, (f.Page-1)*f.Limit)
	query := serialSelect + where + " ORDER BY s.created_at DESC LIMIT " + limitIdx + " OFFSET " + offsetIdx
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list nomor seri: %w", err)
	}
	defer rows.Close()
	out := make([]domain.SerialNumberRow, 0)
	for rows.Next() {
		it, err := scanSerial(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *it)
	}
	return out, total, rows.Err()
}

func (r *Repository) GetSerialNumber(ctx context.Context, exec DBTX, id string, forUpdate bool) (*domain.SerialNumberRow, error) {
	if exec == nil {
		exec = r.db
	}
	query := serialSelect + " WHERE s.id = $1::uuid"
	if forUpdate {
		query += " FOR UPDATE OF s"
	}
	it, err := scanSerial(exec.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil nomor seri: %w", err)
	}
	return it, nil
}

func (r *Repository) InsertSerialNumber(ctx context.Context, exec DBTX, productID int, serialNumber string, batchID *string, outletID *int, warrantyStart, warrantyEnd *string) (string, error) {
	var id string
	err := exec.QueryRow(ctx, `INSERT INTO inventory.item_serial_numbers
		(product_id, serial_number, batch_id, outlet_id, status, warranty_start, warranty_end)
		VALUES ($1, $2, $3::uuid, $4, 'IN_STOCK', $5::date, $6::date) RETURNING id::text`,
		productID, strings.ToUpper(strings.TrimSpace(serialNumber)), batchID, outletID, warrantyStart, warrantyEnd).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return "", ErrDuplicate
		}
		return "", fmt.Errorf("registrasi nomor seri: %w", err)
	}
	return id, nil
}

func (r *Repository) UpdateSerialNumber(ctx context.Context, exec DBTX, id string, status *string, outletID *int, batchID, warrantyStart, warrantyEnd *string) error {
	_, err := exec.Exec(ctx, `UPDATE inventory.item_serial_numbers SET
		status = COALESCE($1, status),
		outlet_id = COALESCE($2, outlet_id),
		batch_id = COALESCE($3::uuid, batch_id),
		warranty_start = COALESCE($4::date, warranty_start),
		warranty_end = COALESCE($5::date, warranty_end),
		updated_at = NOW() WHERE id = $6::uuid`,
		status, outletID, batchID, warrantyStart, warrantyEnd, id)
	if err != nil {
		return fmt.Errorf("perbarui nomor seri: %w", err)
	}
	return nil
}

func (r *Repository) MoveSerials(ctx context.Context, exec DBTX, ids []string, outletID int, status string) error {
	if len(ids) == 0 {
		return nil
	}
	if _, err := exec.Exec(ctx, `UPDATE inventory.item_serial_numbers
		SET outlet_id = $1, status = $2, updated_at = NOW() WHERE id = ANY($3::uuid[])`, outletID, status, ids); err != nil {
		return fmt.Errorf("pindahkan nomor seri: %w", err)
	}
	return nil
}
