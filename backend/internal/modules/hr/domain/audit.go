package domain

import "time"

type HRAuditLog struct {
	ID              int64           `json:"id"`
	EntityType      string          `json:"entity_type"`
	EntityID        string          `json:"entity_id"`
	EmployeeID      *string         `json:"employee_id"`
	Action          string          `json:"action"`
	ActorUserID     *string         `json:"actor_user_id"`
	ActorEmployeeID *string         `json:"actor_employee_id"`
	ActorName       *string         `json:"actor_name,omitempty"`
	ChangedFields   []string        `json:"changed_fields"`
	OldValues       map[string]any  `json:"old_values"`
	NewValues       map[string]any  `json:"new_values"`
	Reason          *string         `json:"reason"`
	CreatedAt       time.Time       `json:"created_at"`
}

type ListHRAuditLogFilter struct {
	EntityType  string
	EntityID    string
	EmployeeID  *string
	ActorUserID *string
	Action      string
	DateFrom    *string
	DateTo      *string
	Page        int
	Limit       int
}
