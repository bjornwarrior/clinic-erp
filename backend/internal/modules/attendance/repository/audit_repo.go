package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
)

// AuditEntry is a single immutable attendance audit-trail row.
type AuditEntry struct {
	EntityType      string
	EntityID        string
	Action          string
	EmployeeID      *string
	ActorEmployeeID *string
	ActorUserID     *string
	OutletID        *int
	Reason          *string
	OldValues       map[string]any
	NewValues       map[string]any
}

func (r *Repository) InsertAudit(ctx context.Context, exec DBTX, e AuditEntry) error {
	if exec == nil {
		exec = r.db
	}
	var oldJSON, newJSON any
	if e.OldValues != nil {
		b, err := json.Marshal(e.OldValues)
		if err != nil {
			return err
		}
		oldJSON = string(b)
	}
	if e.NewValues != nil {
		b, err := json.Marshal(e.NewValues)
		if err != nil {
			return err
		}
		newJSON = string(b)
	}
	_, err := exec.Exec(ctx, `
		INSERT INTO attendance.attendance_audit_logs
			(entity_type, entity_id, action, employee_id, actor_employee_id, actor_user_id, outlet_id, reason, old_values, new_values)
		VALUES ($1,$2::uuid,$3,$4::uuid,$5::uuid,$6::uuid,$7,$8,$9::jsonb,$10::jsonb)
	`, e.EntityType, e.EntityID, e.Action, e.EmployeeID, e.ActorEmployeeID, e.ActorUserID,
		e.OutletID, e.Reason, oldJSON, newJSON)
	if err != nil {
		return fmt.Errorf("gagal menulis attendance audit log: %w", err)
	}
	return nil
}

const auditSelect = `
	SELECT l.id, l.entity_type, l.entity_id::text, l.action,
	       l.employee_id::text, emp.full_name, emp.employee_number,
	       l.actor_employee_id::text, act.full_name,
	       (SELECT jp.name FROM hr.employee_assignments asg
	          LEFT JOIN hr.job_positions jp ON jp.id = asg.position_id
	         WHERE asg.employee_id = act.id AND asg.is_active = true
	         ORDER BY asg.is_primary DESC, asg.effective_from DESC LIMIT 1),
	       l.outlet_id, o.name, l.reason, l.old_values, l.new_values, l.created_at
	FROM attendance.attendance_audit_logs l
	LEFT JOIN hr.employees emp ON emp.id = l.employee_id
	LEFT JOIN hr.employees act ON act.id = l.actor_employee_id
	LEFT JOIN master.outlets o ON o.id = l.outlet_id
`

func (r *Repository) ListAuditLogs(ctx context.Context, exec DBTX, f attdomain.AuditFilter) ([]attdomain.AttendanceAuditLog, int64, error) {
	if exec == nil {
		exec = r.db
	}
	page, limit := normalizePage(f.Page, f.Limit)
	where := `
		WHERE ($1::text = '' OR l.entity_type = $1::text)
		  AND ($2::text = '' OR l.action = $2::text)
		  AND ($3::text = '' OR emp.full_name ILIKE '%' || $3::text || '%' OR emp.employee_number ILIKE '%' || $3::text || '%')
		  AND ($4::text = '' OR act.full_name ILIKE '%' || $4::text || '%')
		  AND ($5::int IS NULL OR l.outlet_id = $5::int)
		  AND ($6::date IS NULL OR l.created_at >= $6::date)
		  AND ($7::date IS NULL OR l.created_at < ($7::date + INTERVAL '1 day'))
		  AND ($8::uuid IS NULL OR l.employee_id = $8::uuid)
	`
	args := []any{strings.ToUpper(norm(f.EntityType)), strings.ToUpper(norm(f.Action)),
		norm(f.EmployeeSearch), norm(f.ActorSearch), f.OutletID,
		strOrNil(f.DateFrom), strOrNil(f.DateTo), strOrNil(f.EmployeeID)}

	var total int64
	if err := exec.QueryRow(ctx, `
		SELECT COUNT(*) FROM attendance.attendance_audit_logs l
		LEFT JOIN hr.employees emp ON emp.id = l.employee_id
		LEFT JOIN hr.employees act ON act.id = l.actor_employee_id
	`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := exec.Query(ctx, auditSelect+where+`
		ORDER BY l.created_at DESC, l.id DESC
		LIMIT $9 OFFSET $10
	`, append(args, limit, offsetOf(page, limit))...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]attdomain.AttendanceAuditLog, 0)
	for rows.Next() {
		var a attdomain.AttendanceAuditLog
		var oldRaw, newRaw []byte
		if err := rows.Scan(&a.ID, &a.EntityType, &a.EntityID, &a.Action,
			&a.EmployeeID, &a.EmployeeName, &a.EmployeeNumber,
			&a.ActorEmployeeID, &a.ActorName, &a.ActorPosition,
			&a.OutletID, &a.OutletName, &a.Reason, &oldRaw, &newRaw, &a.CreatedAt); err != nil {
			return nil, 0, err
		}
		if len(oldRaw) > 0 {
			_ = json.Unmarshal(oldRaw, &a.OldValues)
		}
		if len(newRaw) > 0 {
			_ = json.Unmarshal(newRaw, &a.NewValues)
		}
		out = append(out, a)
	}
	return out, total, rows.Err()
}
