package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/username/project-erp/backend/internal/modules/waste/domain"
)

var auditSortColumns = map[string]string{
	"created_at":      "a.created_at",
	"entity_type":     "a.entity_type",
	"action":          "a.action",
	"actor_name":      "a.actor_name",
	"outlet_name":     "o.name",
	"document_number": "COALESCE(a.new_values->>'document_number', a.old_values->>'document_number', '')",
}

func (r *Repository) ListAuditLogs(ctx context.Context, exec DBTX, f domain.AuditLogFilter) ([]domain.AuditLogRow, int64, error) {
	page, limit := normalizePage(f.Page, f.Limit)
	where := &whereBuilder{}
	if f.OutletID != nil {
		where.add("a.outlet_id = $%d", *f.OutletID)
	}
	if strings.TrimSpace(f.EntityType) != "" {
		where.add("a.entity_type = $%d", strings.TrimSpace(f.EntityType))
	}
	if strings.TrimSpace(f.Action) != "" {
		where.add("a.action = $%d", strings.TrimSpace(f.Action))
	}
	if strings.TrimSpace(f.Search) != "" {
		where.add(`(COALESCE(a.actor_name, '') ILIKE '%%' || $%d || '%%'
			OR COALESCE(a.new_values->>'document_number', a.old_values->>'document_number', '') ILIKE '%%' || $%d || '%%'
			OR COALESCE(a.new_values->>'batch_number', a.old_values->>'batch_number', '') ILIKE '%%' || $%d || '%%'
			OR COALESCE(a.new_values->>'item_name', a.old_values->>'item_name', '') ILIKE '%%' || $%d || '%%'
			OR COALESCE(a.reason, '') ILIKE '%%' || $%d || '%%')`,
			strings.TrimSpace(f.Search), strings.TrimSpace(f.Search), strings.TrimSpace(f.Search), strings.TrimSpace(f.Search), strings.TrimSpace(f.Search))
	}
	if strings.TrimSpace(f.DateFrom) != "" {
		where.add("a.created_at::date >= $%d::date", strings.TrimSpace(f.DateFrom))
	}
	if strings.TrimSpace(f.DateTo) != "" {
		where.add("a.created_at::date <= $%d::date", strings.TrimSpace(f.DateTo))
	}

	var total int64
	if err := exec.QueryRow(ctx, `SELECT COUNT(*)::bigint FROM waste.waste_audit_logs a
		LEFT JOIN master.outlets o ON o.id = a.outlet_id WHERE `+where.sql(), where.args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("hitung audit limbah: %w", err)
	}

	orderBy := sortedClause(f.SortBy, f.SortDir, auditSortColumns, "a.created_at DESC")
	args := append([]any{}, where.args...)
	args = append(args, limit, (page-1)*limit)
	query := fmt.Sprintf(`SELECT a.id, a.entity_type, a.entity_id::text, a.action,
		COALESCE(a.actor_name, ''), a.outlet_id, o.name,
		COALESCE(a.new_values->>'document_number', a.old_values->>'document_number'),
		COALESCE(a.new_values->>'batch_number', a.old_values->>'batch_number'),
		COALESCE(a.new_values->>'item_name', a.old_values->>'item_name'),
		COALESCE(a.new_values->>'item_code', a.old_values->>'item_code'),
		a.reason, a.old_values, a.new_values, a.created_at
		FROM waste.waste_audit_logs a
		LEFT JOIN master.outlets o ON o.id = a.outlet_id
		WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d`, where.sql(), orderBy, len(args)-1, len(args))
	rows, err := exec.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("ambil audit limbah: %w", err)
	}
	defer rows.Close()
	out := make([]domain.AuditLogRow, 0)
	for rows.Next() {
		var row domain.AuditLogRow
		var oldRaw, newRaw []byte
		if err := rows.Scan(&row.ID, &row.EntityType, &row.EntityID, &row.Action,
			&row.ActorName, &row.OutletID, &row.OutletName,
			&row.DocumentNumber, &row.BatchNumber, &row.ItemName, &row.ItemCode,
			&row.Reason, &oldRaw, &newRaw, &row.CreatedAt); err != nil {
			return nil, 0, err
		}
		row.OldValues = decodeJSONMap(oldRaw)
		row.NewValues = decodeJSONMap(newRaw)
		out = append(out, row)
	}
	return out, total, rows.Err()
}

func decodeJSONMap(raw []byte) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}
