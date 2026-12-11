package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

var purchasingAuditSortColumns = map[string]string{
	"created_at": "l.created_at",
}

func (r *Repository) ListAuditLogs(ctx context.Context, f domain.AuditFilter, outletScope *int) ([]domain.AuditLogRow, int64, map[string]any, error) {
	conditions := []string{"1 = 1"}
	var args []any
	idx := 1
	add := func(cond string, value any) {
		conditions = append(conditions, fmt.Sprintf(cond, argument(idx)))
		args = append(args, value)
		idx++
	}
	if f.OutletID != nil {
		add("l.outlet_id = %s", *f.OutletID)
	} else if outletScope != nil {
		add("l.outlet_id = %s", *outletScope)
	}
	if v := strings.TrimSpace(f.EntityType); v != "" {
		add("l.entity_type = %s", v)
	}
	if v := strings.TrimSpace(f.Action); v != "" {
		add("l.action = %s", v)
	}
	if v := strings.TrimSpace(f.DateFrom); v != "" {
		add("l.created_at::date >= %s::date", v)
	}
	if v := strings.TrimSpace(f.DateTo); v != "" {
		add("l.created_at::date <= %s::date", v)
	}
	if v := strings.TrimSpace(f.Search); v != "" {
		pattern := "%" + v + "%"
		conditions = append(conditions, fmt.Sprintf(
			`(COALESCE(l.actor_name, '') ILIKE %s OR COALESCE(l.reason, '') ILIKE %s
			  OR COALESCE(l.new_values->>'document_number', l.old_values->>'document_number', '') ILIKE %s
			  OR COALESCE(l.new_values->>'batch_number', l.old_values->>'batch_number', '') ILIKE %s
			  OR COALESCE(l.new_values->>'item_name', l.old_values->>'item_name', '') ILIKE %s
			  OR COALESCE(l.new_values->>'item_code', l.old_values->>'item_code', '') ILIKE %s)`,
			argument(idx), argument(idx), argument(idx), argument(idx), argument(idx), argument(idx)))
		args = append(args, pattern)
		idx++
	}
	where := "WHERE " + strings.Join(conditions, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) FROM purchasing.purchasing_audit_logs l "+where, args...).Scan(&total); err != nil {
		return nil, 0, nil, fmt.Errorf("hitung audit pengadaan: %w", err)
	}
	summary := map[string]any{}
	var actors, negative, verified int64
	summarySQL := `SELECT
		COUNT(DISTINCT l.actor_user_id),
		COUNT(*) FILTER (WHERE l.action IN ('REJECTED', 'CANCELLED', 'FORCE_APPROVED')),
		COUNT(*) FILTER (WHERE l.action IN ('APPROVED', 'POSTED', 'MATCHED'))
		FROM purchasing.purchasing_audit_logs l ` + where
	if err := r.db.QueryRow(ctx, summarySQL, args...).Scan(&actors, &negative, &verified); err != nil {
		return nil, 0, nil, fmt.Errorf("ringkasan audit pengadaan: %w", err)
	}
	summary["total_records"] = total
	summary["unique_actors"] = actors
	summary["negative_actions"] = negative
	summary["verified_documents"] = verified

	query := `SELECT l.id, l.entity_type, l.entity_id::text, l.action,
		l.actor_user_id::text, l.actor_name, l.outlet_id, o.name, l.reason,
		COALESCE(l.new_values->>'document_number', l.old_values->>'document_number'),
		COALESCE(l.new_values->>'batch_number', l.old_values->>'batch_number'),
		COALESCE(l.new_values->>'item_name', l.old_values->>'item_name'),
		COALESCE(l.new_values->>'item_code', l.old_values->>'item_code'),
		l.old_values, l.new_values, l.created_at
		FROM purchasing.purchasing_audit_logs l
		LEFT JOIN master.outlets o ON o.id = l.outlet_id
		` + where + " ORDER BY " + sortedClause(f.SortBy, f.SortDir, purchasingAuditSortColumns, "l.created_at DESC") +
		fmt.Sprintf(" LIMIT %s OFFSET %s", argument(len(args)+1), argument(len(args)+2))
	args = append(args, f.Limit, (f.Page-1)*f.Limit)
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("daftar audit pengadaan: %w", err)
	}
	defer rows.Close()
	out := make([]domain.AuditLogRow, 0)
	for rows.Next() {
		var row domain.AuditLogRow
		if err := rows.Scan(&row.ID, &row.EntityType, &row.EntityID, &row.Action,
			&row.ActorUserID, &row.ActorName, &row.OutletID, &row.OutletName, &row.Reason,
			&row.DocumentNumber, &row.BatchNumber, &row.ItemName, &row.ItemCode,
			&row.OldValues, &row.NewValues, &row.CreatedAt); err != nil {
			return nil, 0, nil, err
		}
		out = append(out, row)
	}
	return out, total, summary, rows.Err()
}
