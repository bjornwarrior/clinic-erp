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

var purchaseRequestSortColumns = map[string]string{
	"purchase_request_number": "pr.purchase_request_number",
	"created_at":              "pr.created_at",
	"expected_delivery_date":  "pr.expected_delivery_date",
	"department_name":         "d.name",
	"outlet_name":             "o.name",
	"urgency":                 "pr.urgency",
	"status":                  "pr.status",
}

const purchaseRequestBase = `
FROM purchasing.purchase_requests pr
JOIN master.departments d ON d.id = pr.requesting_department_id
JOIN master.outlets o ON o.id = pr.destination_outlet_id
JOIN master.companies c ON c.id = pr.buyer_company_id
JOIN iam.users u ON u.id = pr.requested_by_user_id
LEFT JOIN iam.users u1 ON u1.id = pr.approval_level_1_by_user_id
LEFT JOIN iam.users u2 ON u2.id = pr.approval_level_2_by_user_id`

func purchaseRequestConditions(f domain.PurchaseRequestFilter, outletScope *int) (string, []any) {
	conditions := []string{"1 = 1"}
	var args []any
	idx := 1
	add := func(cond string, value any) {
		conditions = append(conditions, fmt.Sprintf(cond, argument(idx)))
		args = append(args, value)
		idx++
	}
	if f.OutletID != nil {
		add("pr.destination_outlet_id = %s", *f.OutletID)
	} else if outletScope != nil {
		add("pr.destination_outlet_id = %s", *outletScope)
	}
	if f.DepartmentID != nil {
		add("pr.requesting_department_id = %s", *f.DepartmentID)
	}
	if v := strings.TrimSpace(f.Urgency); v != "" {
		add("pr.urgency = %s", v)
	}
	if v := strings.TrimSpace(f.Status); v != "" {
		add("pr.status = %s", v)
	}
	if v := strings.TrimSpace(f.DateFrom); v != "" {
		add("pr.created_at::date >= %s::date", v)
	}
	if v := strings.TrimSpace(f.DateTo); v != "" {
		add("pr.created_at::date <= %s::date", v)
	}
	if v := strings.TrimSpace(f.Search); v != "" {
		pattern := "%" + v + "%"
		conditions = append(conditions, fmt.Sprintf(
			"(pr.purchase_request_number ILIKE %s OR u.full_name ILIKE %s OR COALESCE(pr.notes, '') ILIKE %s OR d.name ILIKE %s OR o.name ILIKE %s OR EXISTS (SELECT 1 FROM purchasing.purchase_request_items pri WHERE pri.purchase_request_id = pr.id AND COALESCE(pri.device_name, '') ILIKE %s))",
			argument(idx), argument(idx), argument(idx), argument(idx), argument(idx), argument(idx)))
		args = append(args, pattern)
		idx++
	}
	return "WHERE " + strings.Join(conditions, " AND "), args
}

func (r *Repository) ListPurchaseRequests(ctx context.Context, f domain.PurchaseRequestFilter, outletScope *int) ([]domain.PurchaseRequestRow,
	int64, *domain.PurchaseRequestSummary, error) {
	where, args := purchaseRequestConditions(f, outletScope)

	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) "+purchaseRequestBase+" "+where, args...).Scan(&total); err != nil {
		return nil, 0, nil, fmt.Errorf("hitung permintaan pembelian: %w", err)
	}

	summarySQL := `SELECT COUNT(*),
		COUNT(*) FILTER (WHERE pr.status = 'SUBMITTED'),
		COUNT(*) FILTER (WHERE pr.urgency IN ('URGENT', 'EMERGENCY')
			AND pr.status IN ('DRAFT', 'SUBMITTED', 'APPROVED', 'PARTIALLY_ORDERED')),
		COUNT(*) FILTER (WHERE pr.status IN ('APPROVED', 'PARTIALLY_ORDERED'))
		` + purchaseRequestBase + " " + where
	summary := &domain.PurchaseRequestSummary{}
	if err := r.db.QueryRow(ctx, summarySQL, args...).Scan(
		&summary.TotalRequests, &summary.PendingApproval, &summary.UrgentRequests, &summary.ReadyForOrder); err != nil {
		return nil, 0, nil, fmt.Errorf("ringkasan permintaan pembelian: %w", err)
	}

	query := `SELECT pr.id::text, pr.purchase_request_number, pr.requested_by_user_id::text, u.full_name,
		pr.requesting_department_id, d.name, pr.destination_outlet_id, o.name,
		pr.buyer_company_id, c.name, pr.purpose, pr.urgency, pr.priority,
		COALESCE(pr.expected_delivery_date::text, ''), pr.notes, pr.status,
		pr.approval_level_1_by_user_id::text, u1.full_name, pr.approval_level_1_at,
		pr.approval_level_2_by_user_id::text, u2.full_name, pr.approval_level_2_at,
		pr.rejection_reason,
		(SELECT COUNT(*)::int FROM purchasing.purchase_request_items pri WHERE pri.purchase_request_id = pr.id),
		(SELECT COALESCE(SUM(pri.quantity_requested), 0)::text FROM purchasing.purchase_request_items pri WHERE pri.purchase_request_id = pr.id),
		(SELECT COALESCE(SUM(pri.quantity_ordered), 0)::text FROM purchasing.purchase_request_items pri WHERE pri.purchase_request_id = pr.id),
		ARRAY(
			SELECT DISTINCT ir.item_request_number
			FROM inventory.item_request_purchase_request_links l
			JOIN inventory.item_requests ir ON ir.id = l.item_request_id
			WHERE l.purchase_request_id = pr.id AND l.status IN ('ACTIVE', 'FULFILLED')
			UNION
			SELECT ir2.item_request_number FROM inventory.item_requests ir2 WHERE ir2.id = pr.item_request_id
		),
		EXISTS (SELECT 1 FROM purchasing.purchase_orders po WHERE po.purchase_request_id = pr.id AND po.status <> 'CANCELLED'),
		pr.created_at, pr.updated_at
		` + purchaseRequestBase + " " + where + " ORDER BY " +
		sortedClause(f.SortBy, f.SortDir, purchaseRequestSortColumns, "pr.created_at DESC") +
		fmt.Sprintf(" LIMIT %s OFFSET %s", argument(len(args)+1), argument(len(args)+2))

	args = append(args, f.Limit, (f.Page-1)*f.Limit)
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("daftar permintaan pembelian: %w", err)
	}
	defer rows.Close()

	items := make([]domain.PurchaseRequestRow, 0)
	for rows.Next() {
		var row domain.PurchaseRequestRow
		var expected, totalReq, totalOrd string
		var l1ID, l1Name, l2ID, l2Name *string
		if err := rows.Scan(&row.ID, &row.PurchaseRequestNumber, &row.RequestedByUserID, &row.RequesterName,
			&row.RequestingDepartmentID, &row.DepartmentName, &row.DestinationOutletID, &row.OutletName,
			&row.BuyerCompanyID, &row.CompanyName, &row.Purpose, &row.Urgency, &row.Priority,
			&expected, &row.Notes, &row.Status,
			&l1ID, &l1Name, &row.ApprovalLevel1At,
			&l2ID, &l2Name, &row.ApprovalLevel2At,
			&row.RejectionReason, &row.ItemCount, &totalReq, &totalOrd, &row.SourceItemRequestNumbers, &row.HasActivePO, &row.CreatedAt, &row.UpdatedAt); err != nil {
			return nil, 0, nil, err
		}
		if expected != "" {
			row.ExpectedDeliveryDate = &expected
		}
		row.ApprovalLevel1ByUserID = l1ID
		row.ApprovalLevel1ByName = l1Name
		row.ApprovalLevel2ByUserID = l2ID
		row.ApprovalLevel2ByName = l2Name
		row.TotalQuantityRequested = dec(totalReq)
		row.TotalQuantityOrdered = dec(totalOrd)
		items = append(items, row)
	}
	return items, total, summary, rows.Err()
}

func (r *Repository) GetPurchaseRequest(ctx context.Context, exec DBTX, id string) (*domain.PurchaseRequestRow, error) {
	var row domain.PurchaseRequestRow
	var expected, totalReq, totalOrd string
	var l1ID, l1Name, l2ID, l2Name *string
	err := exec.QueryRow(ctx, `SELECT pr.id::text, pr.purchase_request_number, pr.requested_by_user_id::text, u.full_name,
		pr.requesting_department_id, d.name, pr.destination_outlet_id, o.name,
		pr.buyer_company_id, c.name, pr.purpose, pr.urgency, pr.priority,
		COALESCE(pr.expected_delivery_date::text, ''), pr.notes, pr.status,
		pr.approval_level_1_by_user_id::text, u1.full_name, pr.approval_level_1_at,
		pr.approval_level_2_by_user_id::text, u2.full_name, pr.approval_level_2_at,
		pr.rejection_reason,
		(SELECT COUNT(*)::int FROM purchasing.purchase_request_items pri WHERE pri.purchase_request_id = pr.id),
		(SELECT COALESCE(SUM(pri.quantity_requested), 0)::text FROM purchasing.purchase_request_items pri WHERE pri.purchase_request_id = pr.id),
		(SELECT COALESCE(SUM(pri.quantity_ordered), 0)::text FROM purchasing.purchase_request_items pri WHERE pri.purchase_request_id = pr.id),
		ARRAY(
			SELECT DISTINCT ir.item_request_number
			FROM inventory.item_request_purchase_request_links l
			JOIN inventory.item_requests ir ON ir.id = l.item_request_id
			WHERE l.purchase_request_id = pr.id AND l.status IN ('ACTIVE', 'FULFILLED')
			UNION
			SELECT ir2.item_request_number FROM inventory.item_requests ir2 WHERE ir2.id = pr.item_request_id
		),
		EXISTS (SELECT 1 FROM purchasing.purchase_orders po WHERE po.purchase_request_id = pr.id AND po.status <> 'CANCELLED'),
		pr.created_at, pr.updated_at
		`+purchaseRequestBase+` WHERE pr.id = $1`, id).Scan(
		&row.ID, &row.PurchaseRequestNumber, &row.RequestedByUserID, &row.RequesterName,
		&row.RequestingDepartmentID, &row.DepartmentName, &row.DestinationOutletID, &row.OutletName,
		&row.BuyerCompanyID, &row.CompanyName, &row.Purpose, &row.Urgency, &row.Priority,
		&expected, &row.Notes, &row.Status,
		&l1ID, &l1Name, &row.ApprovalLevel1At, &l2ID, &l2Name, &row.ApprovalLevel2At,
		&row.RejectionReason, &row.ItemCount, &totalReq, &totalOrd, &row.SourceItemRequestNumbers, &row.HasActivePO, &row.CreatedAt, &row.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil permintaan pembelian: %w", err)
	}
	if expected != "" {
		row.ExpectedDeliveryDate = &expected
	}
	row.ApprovalLevel1ByUserID = l1ID
	row.ApprovalLevel1ByName = l1Name
	row.ApprovalLevel2ByUserID = l2ID
	row.ApprovalLevel2ByName = l2Name
	row.TotalQuantityRequested = dec(totalReq)
	row.TotalQuantityOrdered = dec(totalOrd)
	row.Items, err = r.purchaseRequestItems(ctx, exec, id)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *Repository) purchaseRequestItems(ctx context.Context, exec DBTX, requestID string) ([]domain.PurchaseRequestItemRow, error) {
	rows, err := exec.Query(ctx, `SELECT pri.id::text, pri.purchase_request_id::text, pri.item_type,
		pri.product_id, pri.ingredient_id,
		pri.device_type, pri.device_name, pri.device_brand, pri.device_model, pri.reference_device_id,
		COALESCE(p.sku, i.code, CASE WHEN pri.item_type = 'DEVICE' THEN 'DEV' ELSE '' END),
		COALESCE(p.name, i.name, pri.device_name),
		pri.unit_id, u.code, u.name,
		pri.quantity_requested::text, pri.quantity_ordered::text,
		GREATEST(pri.quantity_requested - pri.quantity_ordered, 0)::text,
		pri.buyer_company_id, pri.notes, pri.created_at
		FROM purchasing.purchase_request_items pri
		JOIN master.units u ON u.id = pri.unit_id
		LEFT JOIN master.products p ON p.id = pri.product_id
		LEFT JOIN master.ingredients i ON i.id = pri.ingredient_id
		WHERE pri.purchase_request_id = $1
		ORDER BY COALESCE(p.name, i.name, pri.device_name)`, requestID)
	if err != nil {
		return nil, fmt.Errorf("ambil item permintaan: %w", err)
	}
	defer rows.Close()
	out := make([]domain.PurchaseRequestItemRow, 0)
	for rows.Next() {
		var item domain.PurchaseRequestItemRow
		var req, ord, rem string
		if err := rows.Scan(&item.ID, &item.PurchaseRequestID, &item.ItemType, &item.ProductID, &item.IngredientID,
			&item.DeviceType, &item.DeviceName, &item.DeviceBrand, &item.DeviceModel, &item.ReferenceDeviceID,
			&item.ItemCode, &item.ItemName, &item.UnitID, &item.UnitCode, &item.UnitName,
			&req, &ord, &rem, &item.BuyerCompanyID, &item.Notes, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.QuantityRequested = dec(req)
		item.QuantityOrdered = dec(ord)
		item.RemainingQuantity = dec(rem)
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *Repository) CreatePurchaseRequest(ctx context.Context, exec DBTX, input domain.PurchaseRequestInput, number, actorID string, outletScope *int) (string, error) {
	var id string
	if err := exec.QueryRow(ctx, `INSERT INTO purchasing.purchase_requests
		(purchase_request_number, requested_by_user_id, requesting_department_id, destination_outlet_id, buyer_company_id,
		 purpose, urgency, priority, expected_delivery_date, notes, status)
		VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8, NULLIF($9, '')::date, $10, 'DRAFT')
		RETURNING id::text`,
		number, actorID, input.RequestingDepartmentID, input.DestinationOutletID, input.BuyerCompanyID,
		input.Purpose, input.Urgency, input.Priority, stringPtrValue(input.ExpectedDeliveryDate), input.Notes).Scan(&id); err != nil {
		return "", fmt.Errorf("buat permintaan pembelian: %w", err)
	}
	if err := r.insertPurchaseRequestItems(ctx, exec, id, input.Items); err != nil {
		return "", err
	}
	return id, nil
}

func (r *Repository) UpdatePurchaseRequest(ctx context.Context, exec DBTX, id string, input domain.PurchaseRequestInput) error {
	tag, err := exec.Exec(ctx, `UPDATE purchasing.purchase_requests
		SET requesting_department_id = $2, destination_outlet_id = $3, buyer_company_id = $4,
			purpose = $5, urgency = $6, priority = $7, expected_delivery_date = NULLIF($8, '')::date,
			notes = $9, updated_at = NOW()
		WHERE id = $1 AND status = 'DRAFT'`,
		id, input.RequestingDepartmentID, input.DestinationOutletID, input.BuyerCompanyID,
		input.Purpose, input.Urgency, input.Priority, stringPtrValue(input.ExpectedDeliveryDate), input.Notes)
	if err != nil {
		return fmt.Errorf("ubah permintaan pembelian: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	if _, err := exec.Exec(ctx, `DELETE FROM purchasing.purchase_request_items WHERE purchase_request_id = $1`, id); err != nil {
		return fmt.Errorf("hapus item permintaan: %w", err)
	}
	return r.insertPurchaseRequestItems(ctx, exec, id, input.Items)
}

func (r *Repository) insertPurchaseRequestItems(ctx context.Context, exec DBTX, requestID string, items []domain.PurchaseRequestItemInput) error {
	for _, item := range items {
		if _, err := exec.Exec(ctx, `INSERT INTO purchasing.purchase_request_items
			(purchase_request_id, item_type, product_id, ingredient_id, device_type, device_name, device_brand, device_model,
			 reference_device_id, unit_id, quantity_requested, buyer_company_id, notes)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
			requestID, item.ItemType, item.ProductID, item.IngredientID, item.DeviceType, item.DeviceName,
			item.DeviceBrand, item.DeviceModel, item.ReferenceDeviceID, item.UnitID,
			item.QuantityRequested, item.BuyerCompanyID, item.Notes); err != nil {
			return fmt.Errorf("simpan item permintaan: %w", err)
		}
	}
	return nil
}

// HasActivePurchaseOrder reports whether a non-cancelled PO references the PR.
func (r *Repository) HasActivePurchaseOrder(ctx context.Context, exec DBTX, id string) (bool, error) {
	var exists bool
	if err := exec.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM purchasing.purchase_orders
		WHERE purchase_request_id = $1::uuid AND status <> 'CANCELLED')`, id).Scan(&exists); err != nil {
		return false, fmt.Errorf("cek pesanan pembelian aktif: %w", err)
	}
	return exists, nil
}

// UpdatePurchaseRequestStatus applies a guarded state transition.
func (r *Repository) UpdatePurchaseRequestStatus(ctx context.Context, exec DBTX, id string, fromStatuses []string, toStatus string) error {
	placeholders := make([]string, len(fromStatuses))
	args := []any{id, toStatus}
	for i, status := range fromStatuses {
		placeholders[i] = argument(i + 3)
		args = append(args, status)
	}
	tag, err := exec.Exec(ctx, fmt.Sprintf(`UPDATE purchasing.purchase_requests
		SET status = $2, updated_at = NOW()
		WHERE id = $1 AND status IN (%s)`, strings.Join(placeholders, ", ")), args...)
	if err != nil {
		return fmt.Errorf("ubah status permintaan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	return nil
}

func (r *Repository) SetPurchaseRequestApproval(ctx context.Context, exec DBTX, id string, level int, actorID string, approve bool, reason *string) error {
	if !approve {
		tag, err := exec.Exec(ctx, `UPDATE purchasing.purchase_requests
			SET status = 'REJECTED', rejection_reason = $2, updated_at = NOW()
			WHERE id = $1 AND status = 'SUBMITTED'`, id, reason)
		if err != nil {
			return fmt.Errorf("tolak permintaan: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrInvalidState
		}
		return nil
	}
	if level == 1 {
		tag, err := exec.Exec(ctx, `UPDATE purchasing.purchase_requests
			SET approval_level_1_by_user_id = $2::uuid, approval_level_1_at = CASE WHEN approval_level_1_at IS NULL THEN NOW() ELSE approval_level_1_at END,
				updated_at = NOW()
			WHERE id = $1 AND status = 'SUBMITTED' AND approval_level_1_at IS NULL`, id, actorID)
		if err != nil {
			return fmt.Errorf("setujui level 1: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrInvalidState
		}
		return nil
	}
	tag, err := exec.Exec(ctx, `UPDATE purchasing.purchase_requests
		SET approval_level_2_by_user_id = $2::uuid, approval_level_2_at = NOW(), status = 'APPROVED', updated_at = NOW()
		WHERE id = $1 AND status = 'SUBMITTED' AND approval_level_1_at IS NOT NULL AND approval_level_2_at IS NULL`, id, actorID)
	if err != nil {
		return fmt.Errorf("setujui level 2: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	return nil
}

// PurchaseRequestItemsForUpdate locks the remaining quantities before an order
// conversion so two POs cannot oversubscribe the same PR line.
// RollbackPurchaseRequestLinks detaches a rejected or cancelled purchase
// request from every item request line it was created for. It runs in the same
// transaction as the status change so the item request never keeps a phantom
// allocation.
func (r *Repository) RollbackPurchaseRequestLinks(ctx context.Context, exec DBTX, purchaseRequestID, linkStatus string) ([]string, error) {
	rows, err := exec.Query(ctx, `SELECT DISTINCT item_request_id::text
		FROM (
			SELECT item_request_id FROM inventory.item_request_purchase_request_links WHERE purchase_request_id = $1::uuid
			UNION
			SELECT item_request_id FROM inventory.item_request_fulfillments WHERE purchase_request_id = $1::uuid
		) affected`, purchaseRequestID)
	if err != nil {
		return nil, fmt.Errorf("ambil permintaan barang terkait: %w", err)
	}
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()

	if _, err := exec.Exec(ctx, `UPDATE inventory.item_request_purchase_request_links
		SET status = $2, updated_at = NOW()
		WHERE purchase_request_id = $1::uuid AND status = 'ACTIVE'`, purchaseRequestID, linkStatus); err != nil {
		return nil, fmt.Errorf("tandai tautan permintaan pembelian: %w", err)
	}

	if _, err := exec.Exec(ctx, `WITH alloc AS (
			SELECT item_request_item_id, quantity FROM inventory.item_request_purchase_request_links
			WHERE purchase_request_id = $1::uuid AND status = $2
			UNION ALL
			SELECT f.item_request_item_id, f.allocated_quantity FROM inventory.item_request_fulfillments f
			WHERE f.purchase_request_id = $1::uuid
			  AND NOT EXISTS (SELECT 1 FROM inventory.item_request_purchase_request_links l
			                  WHERE l.purchase_request_id = $1::uuid)
		), delta AS (
			SELECT item_request_item_id, SUM(quantity) qty FROM alloc GROUP BY item_request_item_id
		)
		UPDATE inventory.item_request_items iri
		SET quantity_purchased = GREATEST(0, iri.quantity_purchased - d.qty)
		FROM delta d WHERE iri.id = d.item_request_item_id`, purchaseRequestID, linkStatus); err != nil {
		return nil, fmt.Errorf("kembalikan alokasi permintaan pembelian: %w", err)
	}

	if err := r.recalculateItemRequestStatuses(ctx, exec, ids); err != nil {
		return nil, err
	}
	return ids, nil
}

// recalculateItemRequestStatuses keeps the item request lifecycle consistent
// with physical delivery and remaining allocations. It mirrors the inventory
// module rule so a rollback from purchasing lands on the same status.
func (r *Repository) recalculateItemRequestStatuses(ctx context.Context, exec DBTX, ids []string) error {
	for _, id := range ids {
		var status string
		if err := exec.QueryRow(ctx, `SELECT status FROM inventory.item_requests WHERE id = $1::uuid FOR UPDATE`, id).Scan(&status); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return err
		}
		switch status {
		case "APPROVED", "PROCESSING", "PARTIALLY_FULFILLED", "FULFILLED":
		default:
			continue
		}
		var total, fullyDelivered, anyDelivered, anyAllocated int
		if err := exec.QueryRow(ctx, `SELECT
			COUNT(*)::int,
			COUNT(*) FILTER (WHERE quantity_delivered >= quantity_requested)::int,
			COUNT(*) FILTER (WHERE quantity_delivered > 0)::int,
			COUNT(*) FILTER (WHERE quantity_transferred + quantity_purchased > quantity_delivered)::int
			FROM inventory.item_request_items WHERE item_request_id = $1::uuid`, id).
			Scan(&total, &fullyDelivered, &anyDelivered, &anyAllocated); err != nil {
			return err
		}
		next := status
		switch {
		case total > 0 && fullyDelivered == total:
			next = "FULFILLED"
		case anyDelivered > 0:
			next = "PARTIALLY_FULFILLED"
		case anyAllocated > 0:
			next = "PROCESSING"
		default:
			next = "APPROVED"
		}
		if status != next {
			if _, err := exec.Exec(ctx, `UPDATE inventory.item_requests SET status = $2, updated_at = NOW() WHERE id = $1::uuid`, id, next); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *Repository) PurchaseRequestItemsForUpdate(ctx context.Context, exec DBTX, requestID string) ([]domain.PurchaseRequestItemRow, error) {
	if _, err := exec.Exec(ctx, `SELECT 1 FROM purchasing.purchase_requests WHERE id = $1 FOR UPDATE`, requestID); err != nil {
		return nil, fmt.Errorf("kunci permintaan pembelian: %w", err)
	}
	return r.purchaseRequestItems(ctx, exec, requestID)
}

// AddOrderedQuantity raises quantity_ordered for one PR line.
func (r *Repository) AddOrderedQuantity(ctx context.Context, exec DBTX, requestItemID string, quantity decimal.Decimal) error {
	tag, err := exec.Exec(ctx, `UPDATE purchasing.purchase_request_items
		SET quantity_ordered = quantity_ordered + $2
		WHERE id = $1 AND quantity_ordered + $2 <= quantity_requested`, requestItemID, quantity)
	if err != nil {
		return fmt.Errorf("perbarui kuantitas dipesan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: kuantitas PO melebihi sisa permintaan PR", ErrInvalidInput)
	}
	return nil
}

// RefreshPurchaseRequestOrderStatus recomputes PARTIALLY_ORDERED / ORDERED.
func (r *Repository) RefreshPurchaseRequestOrderStatus(ctx context.Context, exec DBTX, requestIDs []string) error {
	for _, id := range requestIDs {
		if _, err := exec.Exec(ctx, `UPDATE purchasing.purchase_requests pr
			SET status = CASE
				WHEN NOT EXISTS (
					SELECT 1 FROM purchasing.purchase_request_items pri
					WHERE pri.purchase_request_id = pr.id AND pri.quantity_ordered < pri.quantity_requested
				) THEN 'ORDERED'
				ELSE 'PARTIALLY_ORDERED' END,
				updated_at = NOW()
			WHERE pr.id = $1 AND pr.status IN ('APPROVED', 'PARTIALLY_ORDERED', 'ORDERED')`, id); err != nil {
			return fmt.Errorf("perbarui status PR: %w", err)
		}
	}
	return nil
}

// ApprovedPurchaseRequests exposes approved/partially ordered PRs for the PO
// conversion picker.
func (r *Repository) ApprovedPurchaseRequests(ctx context.Context, outletScope *int) ([]domain.PurchaseRequestRow, error) {
	where := `WHERE pr.status IN ('APPROVED', 'PARTIALLY_ORDERED')
		AND EXISTS (
			SELECT 1 FROM purchasing.purchase_request_items pri
			WHERE pri.purchase_request_id = pr.id AND pri.quantity_ordered < pri.quantity_requested
		)`
	args := []any{}
	if outletScope != nil {
		where += " AND pr.destination_outlet_id = $1"
		args = append(args, *outletScope)
	}
	rows, err := r.db.Query(ctx, `SELECT pr.id::text, pr.purchase_request_number, pr.requested_by_user_id::text, u.full_name,
		pr.requesting_department_id, d.name, pr.destination_outlet_id, o.name, pr.buyer_company_id, c.name,
		pr.purpose, pr.urgency, pr.priority, COALESCE(pr.expected_delivery_date::text, ''), pr.notes, pr.status,
		pr.approval_level_1_by_user_id::text, u1.full_name, pr.approval_level_1_at,
		pr.approval_level_2_by_user_id::text, u2.full_name, pr.approval_level_2_at, pr.rejection_reason,
		(SELECT COUNT(*)::int FROM purchasing.purchase_request_items pri WHERE pri.purchase_request_id = pr.id),
		(SELECT COALESCE(SUM(pri.quantity_requested), 0)::text FROM purchasing.purchase_request_items pri WHERE pri.purchase_request_id = pr.id),
		(SELECT COALESCE(SUM(pri.quantity_ordered), 0)::text FROM purchasing.purchase_request_items pri WHERE pri.purchase_request_id = pr.id),
		ARRAY(
			SELECT DISTINCT ir.item_request_number
			FROM inventory.item_request_purchase_request_links l
			JOIN inventory.item_requests ir ON ir.id = l.item_request_id
			WHERE l.purchase_request_id = pr.id AND l.status IN ('ACTIVE', 'FULFILLED')
			UNION
			SELECT ir2.item_request_number FROM inventory.item_requests ir2 WHERE ir2.id = pr.item_request_id
		),
		pr.created_at, pr.updated_at
		`+purchaseRequestBase+` `+where+` ORDER BY pr.created_at DESC LIMIT 100`, args...)
	if err != nil {
		return nil, fmt.Errorf("daftar PR siap PO: %w", err)
	}
	defer rows.Close()
	out := make([]domain.PurchaseRequestRow, 0)
	for rows.Next() {
		var row domain.PurchaseRequestRow
		var expected, totalReq, totalOrd string
		var l1ID, l1Name, l2ID, l2Name *string
		if err := rows.Scan(&row.ID, &row.PurchaseRequestNumber, &row.RequestedByUserID, &row.RequesterName,
			&row.RequestingDepartmentID, &row.DepartmentName, &row.DestinationOutletID, &row.OutletName,
			&row.BuyerCompanyID, &row.CompanyName, &row.Purpose, &row.Urgency, &row.Priority,
			&expected, &row.Notes, &row.Status, &l1ID, &l1Name, &row.ApprovalLevel1At,
			&l2ID, &l2Name, &row.ApprovalLevel2At, &row.RejectionReason, &row.ItemCount,
			&totalReq, &totalOrd, &row.SourceItemRequestNumbers, &row.CreatedAt, &row.UpdatedAt); err != nil {
			return nil, err
		}
		if expected != "" {
			row.ExpectedDeliveryDate = &expected
		}
		row.ApprovalLevel1ByUserID = l1ID
		row.ApprovalLevel1ByName = l1Name
		row.ApprovalLevel2ByUserID = l2ID
		row.ApprovalLevel2ByName = l2Name
		row.TotalQuantityRequested = dec(totalReq)
		row.TotalQuantityOrdered = dec(totalOrd)
		items, err := r.purchaseRequestItems(ctx, r.db, row.ID)
		if err != nil {
			return nil, err
		}
		row.Items = items
		out = append(out, row)
	}
	return out, rows.Err()
}

func stringPtrValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}
