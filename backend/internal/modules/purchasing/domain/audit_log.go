package domain

import "time"

// AuditLogRow is one human-readable purchasing audit entry.
type AuditLogRow struct {
	ID             int64     `json:"id"`
	EntityType     string    `json:"entity_type"`
	EntityID       string    `json:"entity_id"`
	Action         string    `json:"action"`
	ActorUserID    *string   `json:"actor_user_id"`
	ActorName      *string   `json:"actor_name"`
	OutletID       *int      `json:"outlet_id"`
	OutletName     *string   `json:"outlet_name"`
	Reason         *string   `json:"reason"`
	DocumentNumber *string   `json:"document_number"`
	BatchNumber    *string   `json:"batch_number"`
	ItemName       *string   `json:"item_name"`
	ItemCode       *string   `json:"item_code"`
	OldValues      any       `json:"old_values"`
	NewValues      any       `json:"new_values"`
	CreatedAt      time.Time `json:"created_at"`
}

// AuditFilter is the query contract for GET /purchasing/audit-logs.
type AuditFilter struct {
	Search     string `query:"search"`
	OutletID   *int   `query:"outlet_id"`
	EntityType string `query:"entity_type"`
	Action     string `query:"action"`
	DateFrom   string `query:"date_from"`
	DateTo     string `query:"date_to"`
	Page       int    `query:"page"`
	Limit      int    `query:"limit"`
	SortBy     string `query:"sort_by"`
	SortDir    string `query:"sort_dir"`
}
