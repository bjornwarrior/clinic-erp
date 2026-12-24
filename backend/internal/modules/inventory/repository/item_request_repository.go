package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/shared/irflow"
)

func irDecimal(raw string) decimal.Decimal {
	value, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil {
		return decimal.Zero
	}
	return value
}

func irStringPtr(raw *string) any {
	if raw == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil
	}
	return trimmed
}

func irTimeString(raw *string) any {
	if raw == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil
	}
	return trimmed
}

const itemRequestSelect = `SELECT ir.id::text, ir.item_request_number,
	ir.requesting_outlet_id, o.name, ir.requesting_department_id, d.name,
	ir.requested_by_user_id::text, u.full_name,
	(SELECT r.code FROM iam.user_roles ur JOIN iam.roles r ON r.id = ur.role_id
	 WHERE ur.user_id = u.id ORDER BY r.code LIMIT 1),
	ir.purpose, ir.urgency, ir.needed_by_date::text, ir.notes, ir.status,
	ir.validated_by_manager_user_id::text, vu.full_name, ir.validated_by_manager_at,
	ir.approved_by_head_office_user_id::text, au.full_name, ir.approved_by_head_office_at,
	ir.rejection_reason, ir.forwarded_to_purchasing_at, ir.forward_notes,
	ir.created_at, ir.updated_at,
	(SELECT COUNT(*)::int FROM inventory.item_request_items i WHERE i.item_request_id = ir.id),
	COALESCE((SELECT SUM(i.quantity_requested) FROM inventory.item_request_items i WHERE i.item_request_id = ir.id), 0)::text
	FROM inventory.item_requests ir
	JOIN master.outlets o ON o.id = ir.requesting_outlet_id
	JOIN master.departments d ON d.id = ir.requesting_department_id
	JOIN iam.users u ON u.id = ir.requested_by_user_id
	LEFT JOIN iam.users vu ON vu.id = ir.validated_by_manager_user_id
	LEFT JOIN iam.users au ON au.id = ir.approved_by_head_office_user_id`

var itemRequestSortColumns = map[string]string{
	"item_request_number":    "ir.item_request_number",
	"requesting_outlet_name": "o.name",
	"department_name":        "d.name",
	"requested_by_name":      "u.full_name",
	"purpose":                "ir.purpose",
	"urgency":                "ir.urgency",
	"needed_by_date":         "ir.needed_by_date",
	"status":                 "ir.status",
	"created_at":             "ir.created_at",
}

func itemRequestConditions(f domain.ItemRequestFilter, outletScope *int) (string, []any) {
	conditions := []string{"1 = 1"}
	args := []any{}
	idx := 1
	add := func(cond string, value any) {
		conditions = append(conditions, fmt.Sprintf(cond, "$"+strconv.Itoa(idx)))
		args = append(args, value)
		idx++
	}
	if f.OutletID != nil {
		add("ir.requesting_outlet_id = %s", *f.OutletID)
	} else if outletScope != nil {
		add("ir.requesting_outlet_id = %s", *outletScope)
	}
	if f.DepartmentID != nil {
		add("ir.requesting_department_id = %s", *f.DepartmentID)
	}
	if v := strings.ToUpper(strings.TrimSpace(f.Urgency)); v != "" {
		add("ir.urgency = %s", v)
	}
	if v := strings.ToUpper(strings.TrimSpace(f.Status)); v != "" {
		add("ir.status = %s", v)
	}
	if v := strings.TrimSpace(f.DateFrom); v != "" {
		add("ir.created_at::date >= %s::date", v)
	}
	if v := strings.TrimSpace(f.DateTo); v != "" {
		add("ir.created_at::date <= %s::date", v)
	}
	if v := strings.TrimSpace(f.Search); v != "" {
		p := "$" + strconv.Itoa(idx)
		conditions = append(conditions, "(ir.item_request_number ILIKE '%' || "+p+" || '%' OR ir.notes ILIKE '%' || "+p+" || '%' OR o.name ILIKE '%' || "+p+" || '%')")
		args = append(args, v)
		idx++
	}
	return " WHERE " + strings.Join(conditions, " AND "), args
}

func itemRequestOrderBy(sortBy, sortDir string) string {
	expr, ok := itemRequestSortColumns[strings.TrimSpace(sortBy)]
	if !ok {
		return " ORDER BY ir.created_at DESC, ir.id DESC"
	}
	dir := "ASC"
	if strings.EqualFold(sortDir, "desc") {
		dir = "DESC"
	}
	return " ORDER BY " + expr + " " + dir + " NULLS LAST, ir.id DESC"
}

func (r *Repository) ListItemRequests(ctx context.Context, f domain.ItemRequestFilter, outletScope *int) ([]domain.ItemRequestRow, int64, *domain.ItemRequestSummary, error) {
	where, args := itemRequestConditions(f, outletScope)
	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) FROM inventory.item_requests ir JOIN master.outlets o ON o.id = ir.requesting_outlet_id "+where, args...).Scan(&total); err != nil {
		return nil, 0, nil, fmt.Errorf("hitung permintaan barang: %w", err)
	}
	summary := &domain.ItemRequestSummary{}
	if err := r.db.QueryRow(ctx, `SELECT
		COUNT(*) FILTER (WHERE ir.status = 'SUBMITTED'),
		COUNT(*) FILTER (WHERE ir.status = 'APPROVED'),
		COUNT(*) FILTER (WHERE ir.status = 'PARTIALLY_FULFILLED'),
		COUNT(*) FILTER (WHERE ir.status = 'FULFILLED' AND ir.updated_at >= date_trunc('month', CURRENT_DATE))
		FROM inventory.item_requests ir JOIN master.outlets o ON o.id = ir.requesting_outlet_id `+where, args...).
		Scan(&summary.PendingValidation, &summary.ReadyToProcess, &summary.PartiallyFulfilled, &summary.FulfilledThisMonth); err != nil {
		return nil, 0, nil, fmt.Errorf("ringkasan permintaan barang: %w", err)
	}
	query := itemRequestSelect + where + itemRequestOrderBy(f.SortBy, f.SortDir) +
		fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	queryArgs := append(append([]any{}, args...), f.Limit, (f.Page-1)*f.Limit)
	rows, err := r.db.Query(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("daftar permintaan barang: %w", err)
	}
	defer rows.Close()
	out := make([]domain.ItemRequestRow, 0)
	for rows.Next() {
		row, err := scanItemRequest(rows)
		if err != nil {
			return nil, 0, nil, err
		}
		out = append(out, *row)
	}
	return out, total, summary, rows.Err()
}

func scanItemRequest(row pgx.Row) (*domain.ItemRequestRow, error) {
	var it domain.ItemRequestRow
	var qty string
	if err := row.Scan(&it.ID, &it.ItemRequestNumber,
		&it.RequestingOutletID, &it.RequestingOutletName, &it.RequestingDepartmentID, &it.DepartmentName,
		&it.RequestedByUserID, &it.RequestedByName, &it.RequestedByRole,
		&it.Purpose, &it.Urgency, &it.NeededByDate, &it.Notes, &it.Status,
		&it.ValidatedByManagerUserID, &it.ValidatedByName, &it.ValidatedAt,
		&it.ApprovedByHeadOfficeUserID, &it.ApprovedByName, &it.ApprovedAt,
		&it.RejectionReason, &it.ForwardedToPurchasingAt, &it.ForwardNotes,
		&it.CreatedAt, &it.UpdatedAt, &it.ItemCount, &qty); err != nil {
		return nil, err
	}
	it.TotalRequestedQuantity = irDecimal(qty)
	return &it, nil
}

// itemRequestSourceOutletExpr resolves the warehouse every DEVICE Real ATP
// figure is checked against: the requesting outlet's default source warehouse,
// else the active central warehouse.
const itemRequestSourceOutletExpr = `COALESCE(
	(SELECT o2.default_source_outlet_id FROM inventory.item_requests ir2
	 JOIN master.outlets o2 ON o2.id = ir2.requesting_outlet_id WHERE ir2.id = iri.item_request_id),
	(SELECT id FROM master.outlets WHERE is_central_warehouse AND is_active ORDER BY id LIMIT 1))`

var itemRequestItemsSelect = `SELECT iri.id::text, iri.item_request_id::text, iri.item_type, iri.product_id, iri.ingredient_id,
	iri.device_type, iri.device_name, iri.device_brand, iri.device_model, iri.reference_device_id,
	COALESCE(p.sku, i.code, CASE WHEN iri.item_type = 'DEVICE' THEN 'DEV' ELSE '' END),
	COALESCE(p.name, i.name, iri.device_name), iri.unit_id, u.code, u.name,
	iri.quantity_requested::text, iri.quantity_transferred::text, iri.quantity_purchased::text,
	iri.quantity_delivered::text,
	` + irflow.CapacityExpr("iri") + `::text,
	iri.notes,
	CASE WHEN iri.item_type = 'DEVICE' THEN
		COALESCE((SELECT COUNT(*) FROM master.devices d
			WHERE ` + deviceSpecMatchSQL(iriDeviceSpecFields, "d", itemRequestSourceOutletExpr) + `), 0)
	ELSE
		COALESCE((SELECT ps.available_quantity FROM inventory.product_stocks ps
			WHERE ps.outlet_id = COALESCE(
				(SELECT o2.default_source_outlet_id FROM inventory.item_requests ir2
				 JOIN master.outlets o2 ON o2.id = ir2.requesting_outlet_id WHERE ir2.id = iri.item_request_id),
				(SELECT id FROM master.outlets WHERE is_central_warehouse AND is_active ORDER BY id LIMIT 1))
			  AND ps.item_type = iri.item_type
			  AND ((iri.item_type = 'PRODUCT' AND ps.product_id = iri.product_id)
			    OR (iri.item_type = 'INGREDIENT' AND ps.ingredient_id = iri.ingredient_id))
			LIMIT 1), 0)
	END::text,
	COALESCE(
		(SELECT o2.default_source_outlet_id FROM inventory.item_requests ir2
		 JOIN master.outlets o2 ON o2.id = ir2.requesting_outlet_id WHERE ir2.id = iri.item_request_id),
		(SELECT id FROM master.outlets WHERE is_central_warehouse AND is_active ORDER BY id LIMIT 1)),
	iri.created_at
	FROM inventory.item_request_items iri
	JOIN master.units u ON u.id = iri.unit_id
	LEFT JOIN master.products p ON p.id = iri.product_id
	LEFT JOIN master.ingredients i ON i.id = iri.ingredient_id
	WHERE iri.item_request_id = $1 ORDER BY COALESCE(p.name, i.name, iri.device_name)`

func (r *Repository) GetItemRequest(ctx context.Context, exec DBTX, id string) (*domain.ItemRequestRow, error) {
	row, err := scanItemRequest(exec.QueryRow(ctx, itemRequestSelect+" WHERE ir.id = $1::uuid", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil permintaan barang: %w", err)
	}
	rows, err := exec.Query(ctx, itemRequestItemsSelect, id)
	if err != nil {
		return nil, fmt.Errorf("ambil item permintaan barang: %w", err)
	}
	items := make([]domain.ItemRequestItemRow, 0)
	for rows.Next() {
		var it domain.ItemRequestItemRow
		var requested, transferred, purchased, delivered, remaining, atp string
		if err := rows.Scan(&it.ID, &it.ItemRequestID, &it.ItemType, &it.ProductID, &it.IngredientID,
			&it.DeviceType, &it.DeviceName, &it.DeviceBrand, &it.DeviceModel, &it.ReferenceDeviceID,
			&it.ItemCode, &it.ItemName, &it.UnitID, &it.UnitCode, &it.UnitName,
			&requested, &transferred, &purchased, &delivered, &remaining, &it.Notes, &atp, &it.SourceOutletID, &it.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		it.QuantityRequested = irDecimal(requested)
		it.QuantityTransferred = irDecimal(transferred)
		it.QuantityPurchased = irDecimal(purchased)
		it.QuantityDelivered = irDecimal(delivered)
		it.RemainingQuantity = irDecimal(remaining)
		it.RealATP = irDecimal(atp)
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	row.Items = items
	fulfillments, err := r.listItemRequestFulfillments(ctx, exec, id)
	if err != nil {
		return nil, err
	}
	row.Fulfillments = fulfillments
	return row, nil
}

func (r *Repository) listItemRequestFulfillments(ctx context.Context, exec DBTX, id string) ([]domain.FulfillmentRow, error) {
	rows, err := exec.Query(ctx, `SELECT f.id::text, f.item_request_id::text, f.item_request_item_id::text,
		f.fulfillment_channel, f.source_outlet_id, f.stock_transfer_id::text, st.transfer_number,
		f.purchase_request_id::text, pr.purchase_request_number,
		f.requested_item_type, f.requested_product_id, f.requested_ingredient_id,
		f.fulfilled_item_type, f.fulfilled_product_id, f.fulfilled_ingredient_id,
		COALESCE(p2.name, i2.name, p1.name, i1.name, ''),
		f.unit_id, f.allocated_quantity::text, f.is_substituted, f.substitution_reason, f.created_at
		FROM inventory.item_request_fulfillments f
		LEFT JOIN inventory.stock_transfers st ON st.id = f.stock_transfer_id
		LEFT JOIN purchasing.purchase_requests pr ON pr.id = f.purchase_request_id
		LEFT JOIN master.products p1 ON p1.id = f.requested_product_id
		LEFT JOIN master.ingredients i1 ON i1.id = f.requested_ingredient_id
		LEFT JOIN master.products p2 ON p2.id = f.fulfilled_product_id
		LEFT JOIN master.ingredients i2 ON i2.id = f.fulfilled_ingredient_id
		WHERE f.item_request_id = $1::uuid ORDER BY f.created_at, f.id`, id)
	if err != nil {
		return nil, fmt.Errorf("ambil pemenuhan permintaan: %w", err)
	}
	defer rows.Close()
	out := make([]domain.FulfillmentRow, 0)
	for rows.Next() {
		var f domain.FulfillmentRow
		var qty string
		if err := rows.Scan(&f.ID, &f.ItemRequestID, &f.ItemRequestItemID, &f.FulfillmentChannel, &f.SourceOutletID,
			&f.StockTransferID, &f.StockTransferNumber, &f.PurchaseRequestID, &f.PurchaseRequestNumber,
			&f.RequestedItemType, &f.RequestedProductID, &f.RequestedIngredientID,
			&f.FulfilledItemType, &f.FulfilledProductID, &f.FulfilledIngredientID, &f.FulfilledItemName,
			&f.UnitID, &qty, &f.IsSubstituted, &f.SubstitutionReason, &f.CreatedAt); err != nil {
			return nil, err
		}
		f.AllocatedQuantity = irDecimal(qty)
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *Repository) NextItemRequestNumber(ctx context.Context, exec DBTX) (string, error) {
	prefix := "IR-" + time.Now().Format("200601") + "-"
	var last string
	err := exec.QueryRow(ctx, `SELECT COALESCE(MAX((regexp_match(item_request_number, '(\d{4})$'))[1]::int), 0)::text
		FROM inventory.item_requests WHERE item_request_number LIKE $1`, prefix+"%").Scan(&last)
	if err != nil {
		return "", fmt.Errorf("nomor permintaan barang: %w", err)
	}
	n, _ := strconv.Atoi(last)
	return fmt.Sprintf("%s%04d", prefix, n+1), nil
}

func (r *Repository) CreateItemRequest(ctx context.Context, exec DBTX, input domain.ItemRequestInput, number, actorID string) (string, error) {
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO inventory.item_requests
		(item_request_number, requesting_outlet_id, requesting_department_id, requested_by_user_id,
		 purpose, urgency, needed_by_date, notes, status)
		VALUES ($1, $2, $3, $4::uuid, $5, $6, NULLIF($7, '')::date, $8, 'DRAFT')
		RETURNING id::text`,
		number, input.RequestingOutletID, input.RequestingDepartmentID, actorID,
		input.Purpose, input.Urgency, irTimeString(input.NeededByDate), input.Notes).Scan(&id); err != nil {
		return "", fmt.Errorf("buat permintaan barang: %w", err)
	}
	for _, item := range input.Items {
		if _, err := exec.Exec(ctx, `INSERT INTO inventory.item_request_items
			(item_request_id, item_type, product_id, ingredient_id, device_type, device_name, device_brand, device_model,
			 reference_device_id, unit_id, quantity_requested, notes)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
			id, item.ItemType, item.ProductID, item.IngredientID,
			item.DeviceType, item.DeviceName, item.DeviceBrand, item.DeviceModel, item.ReferenceDeviceID,
			item.UnitID, item.Quantity, item.Notes); err != nil {
			return "", fmt.Errorf("simpan item permintaan barang: %w", err)
		}
	}
	return id, nil
}

// UpdateItemRequestStatus applies an allowed state transition and returns the
// old status so the caller can audit before/after values.
func (r *Repository) UpdateItemRequestStatus(ctx context.Context, exec DBTX, id string, fromStatuses []string,
	toStatus string, actorColumn string, actorID string, reason *string) (string, error) {
	var current string
	if err := exec.QueryRow(ctx, `SELECT status FROM inventory.item_requests WHERE id = $1::uuid FOR UPDATE`, id).Scan(&current); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("baca status permintaan barang: %w", err)
	}
	allowed := false
	for _, candidate := range fromStatuses {
		if strings.EqualFold(candidate, current) {
			allowed = true
			break
		}
	}
	if !allowed {
		return "", fmt.Errorf("%w: status %s tidak dapat diubah menjadi %s", ErrInvalidState, current, toStatus)
	}
	query := `UPDATE inventory.item_requests SET status = $2, updated_at = NOW()`
	args := []any{id, toStatus}
	param := 3
	if actorColumn != "" {
		query += fmt.Sprintf(", %s = $%d::uuid, %s_at = NOW()", actorColumn, param, strings.TrimSuffix(actorColumn, "_user_id"))
		args = append(args, actorID)
		param++
	}
	if reason != nil {
		query += fmt.Sprintf(", rejection_reason = $%d", param)
		args = append(args, *reason)
		param++
	}
	query += " WHERE id = $1::uuid"
	if _, err := exec.Exec(ctx, query, args...); err != nil {
		return "", fmt.Errorf("ubah status permintaan barang: %w", err)
	}
	return current, nil
}

func (r *Repository) ForwardItemRequest(ctx context.Context, exec DBTX, id, actorID, notes string) (string, error) {
	var current string
	if err := exec.QueryRow(ctx, `SELECT status FROM inventory.item_requests WHERE id = $1::uuid FOR UPDATE`, id).Scan(&current); err != nil {
		return "", err
	}
	if _, err := exec.Exec(ctx, `UPDATE inventory.item_requests
		SET forwarded_to_purchasing_at = NOW(), forwarded_by_user_id = $2::uuid, forward_notes = $3, updated_at = NOW()
		WHERE id = $1::uuid`, id, actorID, notes); err != nil {
		return "", fmt.Errorf("teruskan permintaan barang: %w", err)
	}
	return current, nil
}

func (r *Repository) ItemRequestItemsForFulfillment(ctx context.Context, exec DBTX, id string) (map[string]domain.ItemRequestItemRow, error) {
	row, err := r.GetItemRequest(ctx, exec, id)
	if err != nil {
		return nil, err
	}
	out := make(map[string]domain.ItemRequestItemRow, len(row.Items))
	for _, item := range row.Items {
		out[item.ID] = item
	}
	return out, nil
}

func (r *Repository) CreateStockTransfer(ctx context.Context, exec DBTX, number string, sourceOutletID, targetOutletID int, actorID, notes string) (string, error) {
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_transfers
		(transfer_number, source_outlet_id, target_outlet_id, requested_by_user_id, status, notes, requested_at)
		VALUES ($1, $2, $3, $4::uuid, 'REQUESTED', $5, NOW()) RETURNING id::text`,
		number, sourceOutletID, targetOutletID, actorID, notes).Scan(&id); err != nil {
		return "", fmt.Errorf("buat transfer untuk permintaan: %w", err)
	}
	return id, nil
}

func (r *Repository) AddStockTransferItem(ctx context.Context, exec DBTX, transferID string, item domain.ItemRequestItemRow,
	quantity decimal.Decimal, deviceIDs []int) (string, error) {
	if item.ItemType == "DEVICE" {
		ids, err := r.AllocateTransferDevicesForLine(ctx, exec, transferID, triageLineFromItem(item), quantity, deviceIDs)
		if err != nil {
			return "", err
		}
		return ids[0], nil
	}
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_transfer_items
		(stock_transfer_id, item_type, product_id, ingredient_id, quantity_requested)
		VALUES ($1::uuid, $2, $3, $4, $5) RETURNING id::text`,
		transferID, item.ItemType, item.ProductID, item.IngredientID, quantity).Scan(&id); err != nil {
		return "", fmt.Errorf("simpan item transfer permintaan: %w", err)
	}
	return id, nil
}

// allocateTransferDevices picks concrete AVAILABLE units from the transfer's
// source outlet and locks them as IN_TRANSIT. Each device gets its own transfer
// line because devices are tracked per physical unit.
func (r *Repository) allocateTransferDevices(ctx context.Context, exec DBTX, transferID string,
	referenceDeviceID *int, quantity decimal.Decimal) ([]string, error) {
	if !quantity.Equal(quantity.Truncate(0)) || quantity.IntPart() < 1 {
		return nil, fmt.Errorf("kuantitas perangkat harus bilangan bulat minimal 1")
	}
	needed := int(quantity.IntPart())
	var sourceOutletID int
	if err := exec.QueryRow(ctx, `SELECT source_outlet_id FROM inventory.stock_transfers WHERE id = $1::uuid`, transferID).
		Scan(&sourceOutletID); err != nil {
		return nil, fmt.Errorf("ambil cabang asal transfer: %w", err)
	}
	deviceIDs := make([]int, 0, needed)
	if referenceDeviceID != nil {
		if needed > 1 {
			return nil, fmt.Errorf("satu unit referensi perangkat hanya untuk kuantitas 1")
		}
		var id int
		if err := exec.QueryRow(ctx, `SELECT id FROM master.devices WHERE id = $1 AND outlet_id = $2
			AND operational_status = 'AVAILABLE' AND is_active`, *referenceDeviceID, sourceOutletID).Scan(&id); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, fmt.Errorf("perangkat referensi tidak tersedia di cabang asal")
			}
			return nil, fmt.Errorf("periksa perangkat referensi: %w", err)
		}
		deviceIDs = append(deviceIDs, id)
	} else {
		rows, err := exec.Query(ctx, `SELECT id FROM master.devices
			WHERE outlet_id = $1 AND operational_status = 'AVAILABLE' AND is_active
			ORDER BY id LIMIT $2`, sourceOutletID, needed)
		if err != nil {
			return nil, fmt.Errorf("cari perangkat tersedia: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id int
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			deviceIDs = append(deviceIDs, id)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	if len(deviceIDs) < needed {
		return nil, fmt.Errorf("perangkat tersedia di cabang asal hanya %d dari %d yang diminta", len(deviceIDs), needed)
	}
	created := make([]string, 0, len(deviceIDs))
	for _, deviceID := range deviceIDs {
		var id string
		if err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_transfer_items
			(stock_transfer_id, item_type, device_id, quantity_requested)
			VALUES ($1::uuid, 'DEVICE', $2, 1) RETURNING id::text`, transferID, deviceID).Scan(&id); err != nil {
			return nil, fmt.Errorf("simpan item transfer perangkat: %w", err)
		}
		if _, err := exec.Exec(ctx, `UPDATE master.devices SET operational_status = 'IN_TRANSIT', updated_at = NOW() WHERE id = $1`, deviceID); err != nil {
			return nil, fmt.Errorf("tandai perangkat dalam transit: %w", err)
		}
		created = append(created, id)
	}
	return created, nil
}

func (r *Repository) CreatePurchaseRequestForItemRequest(ctx context.Context, exec DBTX, number string, row *domain.ItemRequestRow,
	actorID string, companyID int) (string, error) {
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO purchasing.purchase_requests
		(purchase_request_number, requested_by_user_id, requesting_department_id, destination_outlet_id,
		 buyer_company_id, purpose, urgency, priority, expected_delivery_date, notes, status, item_request_id)
		VALUES ($1, $2::uuid, $3, $4, $5, 'OUTLET_REQUISITION', $6, $7, NULLIF($8, '')::date, $9, 'SUBMITTED', $10::uuid)
		RETURNING id::text`,
		number, actorID, row.RequestingDepartmentID, row.RequestingOutletID, companyID,
		row.Urgency, urgencyToPriority(row.Urgency), irTimeString(row.NeededByDate),
		"Diturunkan dari permintaan barang "+row.ItemRequestNumber, row.ID).Scan(&id); err != nil {
		return "", fmt.Errorf("buat permintaan pembelian untuk permintaan barang: %w", err)
	}
	return id, nil
}

func urgencyToPriority(urgency string) string {
	switch strings.ToUpper(strings.TrimSpace(urgency)) {
	case "EMERGENCY":
		return "CRITICAL"
	case "URGENT":
		return "HIGH"
	default:
		return "MEDIUM"
	}
}

func (r *Repository) AddPurchaseRequestItem(ctx context.Context, exec DBTX, purchaseRequestID string, item domain.ItemRequestItemRow,
	quantity decimal.Decimal, companyID int) (string, error) {
	spec, err := r.normalizePurchaseRequestItem(ctx, exec, purchaseRequestItemSpec{
		ItemType:          item.ItemType,
		ProductID:         item.ProductID,
		IngredientID:      item.IngredientID,
		DeviceType:        item.DeviceType,
		DeviceName:        item.DeviceName,
		DeviceBrand:       item.DeviceBrand,
		DeviceModel:       item.DeviceModel,
		ReferenceDeviceID: item.ReferenceDeviceID,
		UnitID:            item.UnitID,
	})
	if err != nil {
		return "", err
	}
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO purchasing.purchase_request_items
		(purchase_request_id, item_type, product_id, ingredient_id, device_type, device_name, device_brand,
		 device_model, reference_device_id, unit_id, quantity_requested, buyer_company_id)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING id::text`,
		purchaseRequestID, spec.ItemType, spec.ProductID, spec.IngredientID,
		spec.DeviceType, spec.DeviceName, spec.DeviceBrand, spec.DeviceModel, spec.ReferenceDeviceID,
		spec.UnitID, quantity, companyID).Scan(&id); err != nil {
		return "", fmt.Errorf("simpan item permintaan pembelian: %w", err)
	}
	return id, nil
}

func (r *Repository) InsertItemRequestFulfillment(ctx context.Context, exec DBTX, requestID string, item domain.ItemRequestItemRow,
	fulfilment domain.FulfillAllocationInput, stockTransferID, stockTransferItemID,
	purchaseRequestID, purchaseRequestItemID, actorID string) error {
	requestedType := item.ItemType
	requestedProductID := item.ProductID
	requestedIngredientID := item.IngredientID
	fulfilledType := strings.ToUpper(strings.TrimSpace(fulfilment.FulfilledItemType))
	if fulfilledType == "" {
		fulfilledType = item.ItemType
	}
	fulfilledProductID := fulfilment.FulfilledProductID
	fulfilledIngredientID := fulfilment.FulfilledIngredientID
	if fulfilledProductID == nil && fulfilledIngredientID == nil {
		fulfilledProductID = item.ProductID
		fulfilledIngredientID = item.IngredientID
	}
	unitID := fulfilment.UnitID
	if unitID <= 0 {
		unitID = item.UnitID
	}
	isSubstituted := fulfilledProductID != nil && item.ProductID != nil && *fulfilledProductID != *item.ProductID
	if fulfilledIngredientID != nil && item.IngredientID != nil && *fulfilledIngredientID != *item.IngredientID {
		isSubstituted = true
	}
	_, err := exec.Exec(ctx, `INSERT INTO inventory.item_request_fulfillments
		(item_request_id, item_request_item_id, fulfillment_channel, source_outlet_id,
		 stock_transfer_id, stock_transfer_item_id, purchase_request_id, purchase_request_item_id,
		 requested_item_type, requested_product_id, requested_ingredient_id,
		 fulfilled_item_type, fulfilled_product_id, fulfilled_ingredient_id,
		 unit_id, allocated_quantity, is_substituted, substitution_reason, created_by_user_id)
		VALUES ($1::uuid, $2::uuid, $3, $4, NULLIF($5, '')::uuid, NULLIF($6, '')::uuid,
		 NULLIF($7, '')::uuid, NULLIF($8, '')::uuid,
		 $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19::uuid)`,
		requestID, item.ID, strings.ToUpper(strings.TrimSpace(fulfilment.Channel)), fulfilment.SourceOutletID,
		stockTransferID, stockTransferItemID, purchaseRequestID, purchaseRequestItemID,
		requestedType, requestedProductID, requestedIngredientID,
		fulfilledType, fulfilledProductID, fulfilledIngredientID,
		unitID, fulfilment.Quantity, isSubstituted, fulfilment.SubstitutionReason, actorID)
	if err != nil {
		return fmt.Errorf("simpan pemenuhan permintaan barang: %w", err)
	}
	return nil
}

func (r *Repository) AddItemRequestItemProgress(ctx context.Context, exec DBTX, itemRequestItemID string,
	channel string, quantity decimal.Decimal) error {
	column := "quantity_transferred"
	if strings.EqualFold(channel, "PURCHASE_REQUEST") {
		column = "quantity_purchased"
	}
	_, err := exec.Exec(ctx, fmt.Sprintf(`UPDATE inventory.item_request_items
		SET %s = %s + $2 WHERE id = $1::uuid`, column, column), itemRequestItemID, quantity)
	if err != nil {
		return fmt.Errorf("perbarui progres pemenuhan: %w", err)
	}
	return nil
}

// RefreshItemRequestFulfillmentStatus recomputes the request status from the
// physical delivery and active allocations. The lifecycle is:
//   - FULFILLED            : every line's delivered quantity reaches its request
//   - PARTIALLY_FULFILLED  : at least one line already delivered, others pending
//   - PROCESSING           : allocations exist but nothing has physically arrived
//   - APPROVED             : nothing allocated and nothing delivered
func (r *Repository) RefreshItemRequestFulfillmentStatus(ctx context.Context, exec DBTX, id string) (string, error) {
	return r.RecalculateItemRequestStatus(ctx, exec, id)
}

// RecalculateItemRequestStatus is safe to call from any transaction that already
// mutated the request items. It never promotes drafts or terminal requests.
func (r *Repository) RecalculateItemRequestStatus(ctx context.Context, exec DBTX, id string) (string, error) {
	return irflow.RecalculateStatus(ctx, exec, id)
}

func (r *Repository) ItemRequestOptions(ctx context.Context) (*domain.ItemRequestOptions, error) {
	out := &domain.ItemRequestOptions{Outlets: []domain.OutletOption{}, Departments: []domain.DepartmentOption{}, Companies: []domain.CompanyOption{}}
	rows, err := r.db.Query(ctx, `SELECT id, code, name, COALESCE(address,''), company_id, is_central_warehouse, default_source_outlet_id FROM master.outlets WHERE is_active = true ORDER BY is_central_warehouse DESC, name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it domain.OutletOption
		if err := rows.Scan(&it.ID, &it.Code, &it.Name, &it.City, &it.CompanyID, &it.IsCentralWarehouse, &it.DefaultSourceOutletID); err != nil {
			rows.Close()
			return nil, err
		}
		out.Outlets = append(out.Outlets, it)
		if it.IsCentralWarehouse && out.CentralWarehouse == nil {
			copied := it
			out.CentralWarehouse = &copied
		}
	}
	rows.Close()
	rows, err = r.db.Query(ctx, `SELECT id, code, name, company_id FROM master.departments WHERE is_active = true ORDER BY name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it domain.DepartmentOption
		if err := rows.Scan(&it.ID, &it.Code, &it.Name, &it.CompanyID); err != nil {
			rows.Close()
			return nil, err
		}
		out.Departments = append(out.Departments, it)
	}
	rows.Close()
	rows, err = r.db.Query(ctx, `SELECT id, code, name FROM master.companies ORDER BY name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it domain.CompanyOption
		if err := rows.Scan(&it.ID, &it.Code, &it.Name); err != nil {
			rows.Close()
			return nil, err
		}
		out.Companies = append(out.Companies, it)
	}
	rows.Close()
	return out, rows.Err()
}

// TriageLineRow is one pending request line with its real ATP so the Head
// Office can split the demand between stock transfer and purchasing.
type TriageLineRow struct {
	ID                     string          `json:"id"`
	ItemRequestID          string          `json:"item_request_id"`
	ItemRequestNumber      string          `json:"item_request_number"`
	RequestingOutletID     int             `json:"requesting_outlet_id"`
	RequestingOutletName   string          `json:"requesting_outlet_name"`
	RequestingDepartmentID int             `json:"requesting_department_id"`
	DepartmentName         string          `json:"department_name"`
	Urgency                string          `json:"urgency"`
	NeededByDate           *string         `json:"needed_by_date"`
	ItemType               string          `json:"item_type"`
	ProductID              *int            `json:"product_id"`
	IngredientID           *int            `json:"ingredient_id"`
	DeviceType             *string         `json:"device_type,omitempty"`
	DeviceName             *string         `json:"device_name,omitempty"`
	DeviceBrand            *string         `json:"device_brand,omitempty"`
	DeviceModel            *string         `json:"device_model,omitempty"`
	ReferenceDeviceID      *int            `json:"reference_device_id,omitempty"`
	ItemCode               string          `json:"item_code"`
	ItemName               string          `json:"item_name"`
	UnitID                 int             `json:"unit_id"`
	UnitCode               string          `json:"unit_code"`
	QuantityRequested      decimal.Decimal `json:"quantity_requested"`
	QuantityTransferred    decimal.Decimal `json:"quantity_transferred"`
	QuantityPurchased      decimal.Decimal `json:"quantity_purchased"`
	QuantityProcessed      decimal.Decimal `json:"quantity_processed"`
	QuantityRemaining      decimal.Decimal `json:"quantity_remaining"`
	QuantityUnprocessed    decimal.Decimal `json:"quantity_unprocessed"`
	BelumDiproses          decimal.Decimal `json:"belum_diproses"`
	QuantityDelivered      decimal.Decimal `json:"quantity_delivered"`
	QuantityGood           decimal.Decimal `json:"quantity_good"`
	QuantityDamaged        decimal.Decimal `json:"quantity_damaged"`
	QuantityDeficit        decimal.Decimal `json:"quantity_deficit"`
	QuantityRemainingReal  decimal.Decimal `json:"quantity_remaining_real"`
	SisaKebutuhan          decimal.Decimal `json:"sisa_kebutuhan"`
	RealATP                decimal.Decimal `json:"real_atp"`
	SourceOutletID         *int            `json:"source_outlet_id"`
	DefaultSourceOutletID  *int            `json:"default_source_outlet_id"`
	Status                 string          `json:"status"`
	ProcurementStage       string          `json:"procurement_stage"`
	PurchaseRequestNumbers []string        `json:"purchase_request_numbers"`
	PurchaseOrderNumbers   []string        `json:"purchase_order_numbers"`
	GoodsReceiptNumbers    []string        `json:"goods_receipt_numbers"`
	VendorBillNumbers      []string        `json:"vendor_bill_numbers"`
	TransferNumbers        []string        `json:"transfer_numbers"`
	CreatedAt              time.Time       `json:"created_at"`
}

func fillTriageDerivedFields(it *TriageLineRow) {
	// "Diproses" adalah seluruh alokasi aktif (transfer IT + pembelian PR).
	// "Diterima Baik" berasal dari kuantitas fisik yang benar-benar diterima
	// (transfer diterima + GRN accepted), sedangkan "Rusak/Ditolak" mencatat
	// selisih transit dan QC yang masih perlu diganti.
	processed := it.QuantityTransferred.Add(it.QuantityPurchased)
	unprocessed := it.QuantityRequested.Sub(processed)
	if unprocessed.LessThan(decimal.Zero) {
		unprocessed = decimal.Zero
	}
	remainingReal := it.QuantityRequested.Sub(it.QuantityGood)
	if remainingReal.LessThan(decimal.Zero) {
		remainingReal = decimal.Zero
	}
	outstanding := processed.Sub(it.QuantityGood).Sub(it.QuantityDamaged)
	if outstanding.LessThan(decimal.Zero) {
		outstanding = decimal.Zero
	}
	capacity := it.QuantityRequested.Sub(it.QuantityGood).Sub(outstanding)
	if capacity.LessThan(decimal.Zero) {
		capacity = decimal.Zero
	}
	deficit := decimal.Min(it.QuantityDamaged, capacity)
	if deficit.LessThan(decimal.Zero) {
		deficit = decimal.Zero
	}
	it.QuantityProcessed = processed
	it.QuantityUnprocessed = unprocessed
	it.BelumDiproses = unprocessed
	it.QuantityRemaining = capacity
	it.QuantityRemainingReal = remainingReal
	it.SisaKebutuhan = remainingReal
	it.QuantityDeficit = deficit
	switch {
	case it.QuantityRequested.GreaterThan(decimal.Zero) && it.QuantityGood.GreaterThanOrEqual(it.QuantityRequested):
		it.ProcurementStage = "SELESAI"
	case deficit.GreaterThan(decimal.Zero):
		it.ProcurementStage = "DEFISIT_TRANSIT"
	case len(it.VendorBillNumbers) > 0:
		it.ProcurementStage = "FAKTUR_TERCATAT"
	case len(it.GoodsReceiptNumbers) > 0:
		it.ProcurementStage = "GRN_SEBAGIAN"
	case len(it.PurchaseOrderNumbers) > 0:
		it.ProcurementStage = "PO_AKTIF"
	case len(it.PurchaseRequestNumbers) > 0:
		it.ProcurementStage = "PR_DIAJUKAN"
	default:
		it.ProcurementStage = "MENUNGGU_PR"
	}
}

type TriageSummary struct {
	PendingLines      int64           `json:"pending_lines"`
	RequestedQuantity decimal.Decimal `json:"requested_quantity"`
	AvailableQuantity decimal.Decimal `json:"available_quantity"`
	ShortageQuantity  decimal.Decimal `json:"shortage_quantity"`
}

func (r *Repository) ListTriageLines(ctx context.Context, f domain.TriageFilter) ([]TriageLineRow, int64, *TriageSummary, error) {
	realRemainingExpr := irflow.RealRemainingExpr("iri")
	conditions := []string{
		"ir.status IN ('APPROVED', 'PROCESSING', 'PARTIALLY_FULFILLED')",
		"(" + realRemainingExpr + ") > 0",
	}
	args := []any{}
	idx := 1
	add := func(cond string, value any) {
		conditions = append(conditions, fmt.Sprintf(cond, "$"+strconv.Itoa(idx)))
		args = append(args, value)
		idx++
	}
	if f.OutletID != nil {
		add("ir.requesting_outlet_id = %s", *f.OutletID)
	}
	if f.SourceOutletID != nil {
		// reserved for source filtering on existing allocations; no-op base query
	}
	if v := strings.TrimSpace(f.DateFrom); v != "" {
		add("ir.created_at::date >= %s::date", v)
	}
	if v := strings.TrimSpace(f.DateTo); v != "" {
		add("ir.created_at::date <= %s::date", v)
	}
	if v := strings.TrimSpace(f.Search); v != "" {
		p := "$" + strconv.Itoa(idx)
		conditions = append(conditions, "(ir.item_request_number ILIKE '%' || "+p+" || '%' OR COALESCE(p.name, i.name, iri.device_name) ILIKE '%' || "+p+" || '%' OR COALESCE(p.sku, i.code) ILIKE '%' || "+p+" || '%')")
		args = append(args, v)
		idx++
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	base := ` FROM inventory.item_request_items iri
		JOIN inventory.item_requests ir ON ir.id = iri.item_request_id
		JOIN master.outlets o ON o.id = ir.requesting_outlet_id
		JOIN master.departments d ON d.id = ir.requesting_department_id
		JOIN master.units u ON u.id = iri.unit_id
		LEFT JOIN master.products p ON p.id = iri.product_id
		LEFT JOIN master.ingredients i ON i.id = iri.ingredient_id `
	sourceExpr := `COALESCE(o.default_source_outlet_id,
		(SELECT id FROM master.outlets WHERE is_central_warehouse AND is_active ORDER BY id LIMIT 1))`
	atpExpr := `(CASE WHEN iri.item_type = 'DEVICE' THEN
		COALESCE((SELECT COUNT(*) FROM master.devices dv
			WHERE ` + deviceSpecMatchSQL(iriDeviceSpecFields, "dv", sourceExpr) + `), 0)
	ELSE
		COALESCE((SELECT ps.available_quantity FROM inventory.product_stocks ps
			WHERE ps.outlet_id = ` + sourceExpr + `
			  AND ps.item_type = iri.item_type
			  AND ((iri.item_type = 'PRODUCT' AND ps.product_id = iri.product_id)
			    OR (iri.item_type = 'INGREDIENT' AND ps.ingredient_id = iri.ingredient_id))
			LIMIT 1), 0)
	END)`
	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*)"+base+where, args...).Scan(&total); err != nil {
		return nil, 0, nil, fmt.Errorf("hitung triage: %w", err)
	}
	summary := &TriageSummary{}
	var requested, available, shortage string
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*),
		COALESCE(SUM(`+realRemainingExpr+`), 0)::text,
		COALESCE(SUM(`+atpExpr+`), 0)::text,
		COALESCE(SUM(GREATEST(`+realRemainingExpr+` - `+atpExpr+`, 0)), 0)::text`+base+where, args...).
		Scan(&summary.PendingLines, &requested, &available, &shortage); err != nil {
		return nil, 0, nil, fmt.Errorf("ringkasan triage: %w", err)
	}
	summary.RequestedQuantity = irDecimal(requested)
	summary.AvailableQuantity = irDecimal(available)
	summary.ShortageQuantity = irDecimal(shortage)
	direction := "ASC"
	if strings.EqualFold(f.SortDir, "desc") {
		direction = "DESC"
	}
	orderBy := ` ORDER BY CASE ir.urgency WHEN 'EMERGENCY' THEN 0 WHEN 'URGENT' THEN 1 ELSE 2 END ` + direction +
		`, ir.needed_by_date ASC NULLS LAST, ir.created_at ASC`
	if strings.TrimSpace(f.SortBy) == "item_name" {
		orderBy = " ORDER BY COALESCE(p.name, i.name, iri.device_name) " + direction + ", ir.created_at ASC"
	}
	if strings.TrimSpace(f.SortBy) == "requested_quantity" {
		orderBy = " ORDER BY iri.quantity_requested " + direction + ", ir.created_at ASC"
	}
	query := `SELECT iri.id::text, ir.id::text, ir.item_request_number, ir.requesting_outlet_id, o.name,
		ir.requesting_department_id, d.name, ir.urgency, ir.needed_by_date::text, iri.item_type, iri.product_id, iri.ingredient_id,
		iri.device_type, iri.device_name, iri.device_brand, iri.device_model, iri.reference_device_id,
		COALESCE(p.sku, i.code, CASE WHEN iri.item_type = 'DEVICE' THEN 'DEV' ELSE '' END),
		COALESCE(p.name, i.name, iri.device_name), iri.unit_id, u.code,
		iri.quantity_requested::text, iri.quantity_transferred::text, iri.quantity_purchased::text,
		iri.quantity_delivered::text, ` + irflow.DeliveredGoodExpr("iri") + `::text, ` + irflow.DamagedRejectedExpr("iri") + `::text,
		` + irflow.CapacityExpr("iri") + `::text,
		` + atpExpr + `::text,
		` + sourceExpr + `, ir.status, ir.created_at,
		` + irflow.PurchaseRequestNumbersExpr("iri") + `,
		` + irflow.PurchaseOrderNumbersExpr("iri") + `,
		` + irflow.GoodsReceiptNumbersExpr("iri") + `,
		` + irflow.VendorBillNumbersExpr("iri") + `,
		` + irflow.TransferNumbersExpr("iri") + base + where + orderBy +
		fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	rows, err := r.db.Query(ctx, query, append(append([]any{}, args...), f.Limit, (f.Page-1)*f.Limit)...)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("daftar triage: %w", err)
	}
	defer rows.Close()
	out := make([]TriageLineRow, 0)
	for rows.Next() {
		var it TriageLineRow
		var requested, transferred, purchased, remaining, delivered, good, damaged, atp string
		if err := rows.Scan(&it.ID, &it.ItemRequestID, &it.ItemRequestNumber, &it.RequestingOutletID, &it.RequestingOutletName,
			&it.RequestingDepartmentID, &it.DepartmentName, &it.Urgency, &it.NeededByDate, &it.ItemType, &it.ProductID, &it.IngredientID,
			&it.DeviceType, &it.DeviceName, &it.DeviceBrand, &it.DeviceModel, &it.ReferenceDeviceID,
			&it.ItemCode, &it.ItemName, &it.UnitID, &it.UnitCode, &requested, &transferred, &purchased, &delivered, &good, &damaged,
			&remaining, &atp, &it.DefaultSourceOutletID, &it.Status, &it.CreatedAt,
			&it.PurchaseRequestNumbers, &it.PurchaseOrderNumbers, &it.GoodsReceiptNumbers, &it.VendorBillNumbers, &it.TransferNumbers); err != nil {
			return nil, 0, nil, err
		}
		it.QuantityRequested = irDecimal(requested)
		it.QuantityTransferred = irDecimal(transferred)
		it.QuantityPurchased = irDecimal(purchased)
		it.QuantityRemaining = irDecimal(remaining)
		it.QuantityDelivered = irDecimal(delivered)
		it.QuantityGood = irDecimal(good)
		it.QuantityDamaged = irDecimal(damaged)
		it.RealATP = irDecimal(atp)
		it.SourceOutletID = it.DefaultSourceOutletID
		fillTriageDerivedFields(&it)
		out = append(out, it)
	}
	return out, total, summary, rows.Err()
}

// ItemRequestCompanyID resolves the buyer company for auto-created PR rows.
func (r *Repository) ItemRequestCompanyID(ctx context.Context, exec DBTX, outletID int) (int, error) {
	var companyID int
	err := exec.QueryRow(ctx, `SELECT company_id FROM master.outlets WHERE id = $1`, outletID).Scan(&companyID)
	if err != nil {
		return 0, err
	}
	return companyID, nil
}

func (r *Repository) SetItemRequestFulfillmentNote(ctx context.Context, exec DBTX, id string, notes *string) error {
	_, err := exec.Exec(ctx, `UPDATE inventory.item_requests SET notes = COALESCE($2, notes), updated_at = NOW() WHERE id = $1::uuid`, id, notes)
	return err
}
