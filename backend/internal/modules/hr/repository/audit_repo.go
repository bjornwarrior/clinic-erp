package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type AuditRepository struct {
	db *pgxpool.Pool
}

func NewAuditRepository(db *pgxpool.Pool) *AuditRepository { return &AuditRepository{db: db} }

func (r *AuditRepository) List(ctx context.Context, f domain.ListHRAuditLogFilter) ([]domain.HRAuditLog, response.PaginationMeta, error) {
	page, limit := f.Page, f.Limit
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	offset := (page - 1) * limit

	where := []string{"1=1"}
	args := []any{}
	add := func(cond string, v any) { args = append(args, v); where = append(where, fmt.Sprintf(cond, len(args))) }
	if strings.TrimSpace(f.EntityType) != "" {
		add("al.entity_type = $%d", strings.TrimSpace(f.EntityType))
	}
	if strings.TrimSpace(f.EntityID) != "" {
		add("al.entity_id = $%d", strings.TrimSpace(f.EntityID))
	}
	if f.EmployeeID != nil && *f.EmployeeID != "" {
		add("al.employee_id = $%d::uuid", *f.EmployeeID)
	}
	if f.ActorUserID != nil && *f.ActorUserID != "" {
		add("al.actor_user_id = $%d::uuid", *f.ActorUserID)
	}
	if strings.TrimSpace(f.Action) != "" {
		add("al.action = $%d", strings.TrimSpace(f.Action))
	}
	if f.DateFrom != nil && *f.DateFrom != "" {
		add("al.created_at >= $%d::timestamptz", *f.DateFrom)
	}
	if f.DateTo != nil && *f.DateTo != "" {
		add("al.created_at <= $%d::timestamptz", *f.DateTo)
	}

	whereSQL := strings.Join(where, " AND ")
	var total int64
	countQ := "SELECT COUNT(*) FROM logs.hr_audit_logs al WHERE " + whereSQL
	if err := r.db.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, response.PaginationMeta{}, err
	}

	args2 := append(append([]any{}, args...), limit, offset)
	q := `
		SELECT al.id, al.entity_type, al.entity_id, al.employee_id::text, al.action,
		       al.actor_user_id::text, al.actor_employee_id::text,
		       COALESCE(ae.full_name, u.username), al.changed_fields, al.old_values, al.new_values, al.reason, al.created_at
		FROM logs.hr_audit_logs al
		LEFT JOIN hr.employees ae ON ae.id = al.actor_employee_id
		LEFT JOIN iam.users u ON u.id = al.actor_user_id
		WHERE ` + whereSQL + `
		ORDER BY al.created_at DESC, al.id DESC
		LIMIT $` + fmt.Sprint(len(args)+1) + ` OFFSET $` + fmt.Sprint(len(args)+2)
	rows, err := r.db.Query(ctx, q, args2...)
	if err != nil {
		return nil, response.PaginationMeta{}, err
	}
	defer rows.Close()
	out := []domain.HRAuditLog{}
	for rows.Next() {
		var a domain.HRAuditLog
		var oldB, newB []byte
		if err := rows.Scan(&a.ID, &a.EntityType, &a.EntityID, &a.EmployeeID, &a.Action,
			&a.ActorUserID, &a.ActorEmployeeID, &a.ActorName, &a.ChangedFields, &oldB, &newB, &a.Reason, &a.CreatedAt); err != nil {
			return nil, response.PaginationMeta{}, err
		}
		if len(oldB) > 0 {
			_ = json.Unmarshal(oldB, &a.OldValues)
		}
		if len(newB) > 0 {
			_ = json.Unmarshal(newB, &a.NewValues)
		}
		out = append(out, a)
	}
	totalPages := int((total + int64(limit) - 1) / int64(limit))
	if totalPages == 0 {
		totalPages = 1
	}
	return out, response.PaginationMeta{Page: page, Limit: limit, TotalItems: total, TotalPages: totalPages}, rows.Err()
}
