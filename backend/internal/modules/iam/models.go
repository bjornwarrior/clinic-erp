package iam

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	ScopeGlobal = "GLOBAL"
	ScopeOutlet = "OUTLET"
	ScopeSelf   = "SELF"

	RoleSuperAdmin = "SUPER_ADMIN"

	UserTypeInternal = "INTERNAL"
	UserTypeExternal = "EXTERNAL"

	RoleScopeInternal = "INTERNAL"
	RoleScopeExternal = "EXTERNAL"

	LinkStatusLinked   = "LINKED"
	LinkStatusUnlinked = "UNLINKED"

	RefreshCookieName = "erp_refresh_token"
	HeaderOutletID    = "X-Outlet-ID"
)

// AuthContext stores authenticated user identity and resolved outlet/data scope.
type AuthContext struct {
	UserID         string
	SessionID      string
	Username       string
	OutletID       *int
	EffectiveScope string
}

type LoginRequest struct {
	Identifier    string `json:"identifier"`
	Username      string `json:"username"`
	Password      string `json:"password"`
	DeviceInfo    string `json:"device_info"`
	ForceTakeover bool   `json:"force_takeover"`
}

// ActiveSessionInfo describes an active session returned on 409 SESSION_LIMIT_REACHED.
type ActiveSessionInfo struct {
	ID         uuid.UUID `json:"id"`
	DeviceInfo *string   `json:"device_info"`
	UserAgent  *string   `json:"user_agent"`
	IPAddress  *string   `json:"ip_address"`
	LastUsedAt time.Time `json:"last_used_at"`
	CreatedAt  time.Time `json:"created_at"`
}

// SessionLimitExceededError is returned when max_active_sessions is reached without force_takeover.
type SessionLimitExceededError struct {
	MaxSessions    int
	ActiveSessions []ActiveSessionInfo
}

func (e *SessionLimitExceededError) Error() string {
	return fmt.Sprintf("batas maksimal %d perangkat aktif untuk akun ini telah tercapai", e.MaxSessions)
}

type LoginResponse struct {
	AccessToken string     `json:"access_token"`
	TokenType   string     `json:"token_type"`
	ExpiresIn   int64      `json:"expires_in"`
	User        MeResponse `json:"user"`
}

type LinkedEmployee struct {
	ID             string `json:"id"`
	FullName       string `json:"full_name"`
	EmployeeNumber string `json:"employee_number"`
	PositionName   string `json:"position_name"`
	OutletName     string `json:"outlet_name"`
	Email          string `json:"email"`
	IsActive       bool   `json:"is_active"`
}

type UserProfile struct {
	ID                 string          `json:"id"`
	EmployeeID         *int            `json:"employee_id"`
	UserType           string          `json:"user_type"`
	ExternalPartyType  *string         `json:"external_party_type"`
	ExternalPartyRef   *string         `json:"external_party_ref"`
	LinkedEmployee     *LinkedEmployee `json:"linked_employee"`
	Username           string          `json:"username"`
	Email              string          `json:"email"`
	Phone              *string         `json:"phone"`
	FullName           string          `json:"full_name"`
	IsActive           bool            `json:"is_active"`
	MustChangePassword bool            `json:"must_change_password"`
	AccessExpiresAt    *time.Time      `json:"access_expires_at"`
	LastLoginAt        *time.Time      `json:"last_login_at"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

type UserRoleAssignment struct {
	ID         int64   `json:"id"`
	RoleID     int     `json:"role_id"`
	RoleCode   string  `json:"role_code"`
	RoleName   string  `json:"role_name"`
	DataScope  string  `json:"data_scope"`
	OutletID   *int    `json:"outlet_id"`
	OutletCode *string `json:"outlet_code"`
	OutletName *string `json:"outlet_name"`
}

type AccessibleOutlet struct {
	ID             int    `json:"id"`
	Code           string `json:"code"`
	Name           string `json:"name"`
	OutletType     string `json:"outlet_type"`
	IsHeadquarters bool   `json:"is_headquarters"`
	IsActive       bool   `json:"is_active"`
}

type MeResponse struct {
	Profile           UserProfile          `json:"profile"`
	Roles             []UserRoleAssignment `json:"roles"`
	Permissions       []string             `json:"permissions"`
	AccessibleOutlets []AccessibleOutlet   `json:"accessible_outlets"`
	ActiveOutletID    *int                 `json:"active_outlet_id"`
	EffectiveScope    string               `json:"effective_scope"`
	HasGlobalRole     bool                 `json:"has_global_role"`
}

type SessionInfo struct {
	ID         string    `json:"id"`
	DeviceInfo *string   `json:"device_info"`
	UserAgent  *string   `json:"user_agent"`
	IPAddress  *string   `json:"ip_address"`
	LastUsedAt time.Time `json:"last_used_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	CreatedAt  time.Time `json:"created_at"`
	IsCurrent  bool      `json:"is_current"`
}

type PermissionItem struct {
	ID          int    `json:"id"`
	Code        string `json:"code"`
	Module      string `json:"module"`
	Resource    string `json:"resource"`
	Action      string `json:"action"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type ResourcePermissionGroup struct {
	Resource    string           `json:"resource"`
	Label       string           `json:"label"`
	Permissions []PermissionItem `json:"permissions"`
}

type ModulePermissionGroup struct {
	Module    string                    `json:"module"`
	Label     string                    `json:"label"`
	Resources []ResourcePermissionGroup `json:"resources"`
}

type RoleSummary struct {
	ID                int       `json:"id"`
	Code              string    `json:"code"`
	Name              string    `json:"name"`
	DataScope         string    `json:"data_scope"`
	MaxActiveSessions *int      `json:"max_active_sessions"`
	Description       *string   `json:"description"`
	IsSystem          bool      `json:"is_system"`
	IsActive          bool      `json:"is_active"`
	RoleScope         string    `json:"role_scope"`
	IsInternal        bool      `json:"is_internal"`
	UserCount         int       `json:"user_count"`
	PermissionCount   int       `json:"permission_count"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type RoleDetail struct {
	RoleSummary
	PermissionIDs []int `json:"permission_ids"`
}

type CreateRoleRequest struct {
	Code              string  `json:"code"`
	Name              string  `json:"name"`
	DataScope         string  `json:"data_scope"`
	RoleScope         string  `json:"role_scope"`
	MaxActiveSessions *int    `json:"max_active_sessions"`
	Description       *string `json:"description"`
	IsActive          *bool   `json:"is_active"`
	PermissionIDs     []int   `json:"permission_ids"`
}

type UpdateRoleRequest struct {
	Code              string  `json:"code"`
	Name              string  `json:"name"`
	DataScope         string  `json:"data_scope"`
	RoleScope         string  `json:"role_scope"`
	MaxActiveSessions *int    `json:"max_active_sessions"`
	Description       *string `json:"description"`
	IsActive          *bool   `json:"is_active"`
	PermissionIDs     []int   `json:"permission_ids"`
}

type RoleListFilter struct {
	Search    string
	RoleScope string
	SortBy    string
	SortOrder string
}

type UserRoleBadge struct {
	RoleID     int     `json:"role_id"`
	RoleCode   string  `json:"role_code"`
	RoleName   string  `json:"role_name"`
	OutletID   *int    `json:"outlet_id"`
	OutletCode *string `json:"outlet_code"`
	OutletName *string `json:"outlet_name"`
}

type UserListItem struct {
	ID                 string          `json:"id"`
	Username           string          `json:"username"`
	Email              string          `json:"email"`
	Phone              *string         `json:"phone"`
	FullName           string          `json:"full_name"`
	UserType           string          `json:"user_type"`
	ExternalPartyType  *string         `json:"external_party_type"`
	ExternalPartyRef   *string         `json:"external_party_ref"`
	LinkedEmployee     *LinkedEmployee `json:"linked_employee"`
	IsActive           bool            `json:"is_active"`
	MustChangePassword bool            `json:"must_change_password"`
	AccessExpiresAt    *time.Time      `json:"access_expires_at"`
	LastLoginAt        *time.Time      `json:"last_login_at"`
	CreatedAt          time.Time       `json:"created_at"`
	Roles              []UserRoleBadge `json:"roles"`
	ActiveSessionCount int             `json:"active_session_count"`
}

type UserDetail struct {
	Profile        UserProfile          `json:"profile"`
	LinkedEmployee *LinkedEmployee      `json:"linked_employee"`
	Roles          []UserRoleAssignment `json:"roles"`
	ActiveSessions []SessionInfo        `json:"active_sessions"`
}

type UserRoleInput struct {
	RoleID   int  `json:"role_id"`
	OutletID *int `json:"outlet_id"`
}

type CreateUserRequest struct {
	EmployeeID         *string         `json:"employee_id"`
	UserType           string          `json:"user_type"`
	ExternalPartyType  *string         `json:"external_party_type"`
	ExternalPartyRef   *string         `json:"external_party_ref"`
	Username           string          `json:"username"`
	Email              string          `json:"email"`
	Phone              *string         `json:"phone"`
	Password           string          `json:"password"`
	FullName           string          `json:"full_name"`
	IsActive           *bool           `json:"is_active"`
	MustChangePassword *bool           `json:"must_change_password"`
	AccessExpiresAt    *time.Time      `json:"access_expires_at"`
	Roles              []UserRoleInput `json:"roles"`
}

type UpdateUserRequest struct {
	EmployeeID         *string         `json:"employee_id"`
	UserType           string          `json:"user_type"`
	ExternalPartyType  *string         `json:"external_party_type"`
	ExternalPartyRef   *string         `json:"external_party_ref"`
	Email              string          `json:"email"`
	Phone              *string         `json:"phone"`
	Password           string          `json:"password"`
	FullName           string          `json:"full_name"`
	IsActive           *bool           `json:"is_active"`
	MustChangePassword *bool           `json:"must_change_password"`
	AccessExpiresAt    *time.Time      `json:"access_expires_at"`
	Roles              []UserRoleInput `json:"roles"`
}

type UserListFilter struct {
	Search     string
	IsActive   *bool
	Expired    *bool
	UserType   string
	LinkStatus string
	SortBy     string
	SortOrder  string
	Page       int
	Limit      int
}

type EmployeeSearchFilter struct {
	Query         string
	UnlinkedOnly  bool
	IncludeUserID string
	Page          int
	Limit         int
	Offset        int
}

type EmployeeSearchItem struct {
	EmployeeID     string  `json:"employee_id"`
	FullName       string  `json:"full_name"`
	EmployeeNumber string  `json:"employee_number"`
	PositionName   string  `json:"position_name"`
	DepartmentName string  `json:"department_name"`
	OutletName     string  `json:"outlet_name"`
	Email          string  `json:"email"`
	IsActive       bool    `json:"is_active"`
	LinkedUserID   *string `json:"linked_user_id"`
	LinkedUsername *string `json:"linked_username"`
	LinkedEmail    *string `json:"linked_email"`
}
