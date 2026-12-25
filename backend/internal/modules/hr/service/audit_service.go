package service

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AuditActor struct {
	UserID     *string
	EmployeeID *string
}

type AuditService struct {
	db *pgxpool.Pool
}

func NewAuditService(db *pgxpool.Pool) *AuditService {
	return &AuditService{db: db}
}

var piiMaskFields = map[string]bool{
	"nik": true, "npwp": true, "bpjs_kesehatan_no": true, "bpjs_ketenagakerjaan_no": true, "bank_account_number": true,
}

func maskPIIValue(key string, v any) any {
	if v == nil || !piiMaskFields[strings.ToLower(key)] {
		return v
	}
	s := fmt.Sprint(v)
	if strings.TrimSpace(s) == "" || s == "<nil>" {
		return v
	}
	r := []rune(s)
	if len(r) <= 4 {
		return "****"
	}
	return strings.Repeat("*", len(r)-4) + string(r[len(r)-4:])
}

func maskPIIMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = maskPIIValue(k, v)
	}
	return out
}

func toMap(v any) map[string]any {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return map[string]any{"_value": fmt.Sprint(v)}
	}
	out := map[string]any{}
	if err := json.Unmarshal(b, &out); err != nil {
		return map[string]any{"_value": string(b)}
	}
	return out
}

func diffMaps(oldM, newM map[string]any) []string {
	keys := map[string]struct{}{}
	for k := range oldM {
		keys[k] = struct{}{}
	}
	for k := range newM {
		keys[k] = struct{}{}
	}
	changed := make([]string, 0)
	for k := range keys {
		// skip noisy timestamps
		if k == "created_at" || k == "updated_at" {
			continue
		}
		if !reflect.DeepEqual(oldM[k], newM[k]) {
			changed = append(changed, k)
		}
	}
	sort.Strings(changed)
	return changed
}

type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

func (s *AuditService) Log(ctx context.Context, tx DBTX, entityType, entityID string, employeeID *string, action string, actor AuditActor, oldVal, newVal any, reason *string) error {
	if s == nil {
		return fmt.Errorf("audit service is not configured")
	}
	if tx == nil {
		tx = s.db
	}
	if tx == nil {
		return fmt.Errorf("audit log db executor is not configured")
	}
	oldMap := toMap(oldVal)
	newMap := toMap(newVal)
	changed := diffMaps(oldMap, newMap)
	if action == "CREATED" {
		changed = nil
		oldMap = nil
	}
	// mask PII for personal detail entity
	if strings.EqualFold(entityType, "EMPLOYEE_PERSONAL_DETAIL") {
		oldMap = maskPIIMap(oldMap)
		newMap = maskPIIMap(newMap)
	}
	var oldJSON, newJSON []byte
	var err error
	if oldMap != nil {
		oldJSON, err = json.Marshal(oldMap)
		if err != nil {
			return err
		}
	}
	if newMap != nil {
		newJSON, err = json.Marshal(newMap)
		if err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO logs.hr_audit_logs (
			entity_type, entity_id, employee_id, action,
			actor_user_id, actor_employee_id, changed_fields, old_values, new_values, reason
		) VALUES ($1,$2,$3::uuid,$4,$5::uuid,$6::uuid,$7,$8::jsonb,$9::jsonb,$10)
	`, entityType, entityID, nilIfEmpty(employeeID), action, nilIfEmpty(actor.UserID), nilIfEmpty(actor.EmployeeID), changed, nullableJSON(oldJSON), nullableJSON(newJSON), nilIfEmpty(reason))
	if err != nil {
		return fmt.Errorf("write hr audit log (%s %s): %w", entityType, action, err)
	}
	return nil
}

func nilIfEmpty(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}

func nullableJSON(b []byte) any {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	return string(b)
}
