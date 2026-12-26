package iam

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/shared/queryutil"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

type CreateSessionParams struct {
	UserID           string
	RefreshTokenHash string
	DeviceInfo       *string
	UserAgent        *string
	IPAddress        *string
	ExpiresAt        time.Time
	IdleTimeoutHours int
	ForceTakeover    bool
}

var allowedRoleSortColumns = map[string]string{
	"id":         "r.id",
	"code":       "r.code",
	"name":       "r.name",
	"data_scope": "r.data_scope",
	"role_scope": "r.role_scope",
	"created_at": "r.created_at",
}

var allowedUserSortColumns = map[string]string{
	"full_name":     "u.full_name",
	"username":      "u.username",
	"email":         "u.email",
	"user_type":     "u.user_type",
	"last_login_at": "u.last_login_at",
	"created_at":    "u.created_at",
}

const linkedEmployeeJoinSQL = `LEFT JOIN LATERAL (
	SELECT e.id::text AS id, e.full_name, e.employee_number, e.is_active,
	       COALESCE(jp.name, '') AS position_name,
	       COALESCE(o.name, '') AS outlet_name,
	       COALESCE(e.email, '') AS email
	FROM hr.employees e
	LEFT JOIN LATERAL (
		SELECT ea.position_id, ea.outlet_id
		FROM hr.employee_assignments ea
		WHERE ea.employee_id = e.id AND ea.is_active = TRUE
		ORDER BY ea.is_primary DESC, ea.effective_from DESC NULLS LAST, ea.id
		LIMIT 1
	) a ON TRUE
	LEFT JOIN hr.job_positions jp ON jp.id = a.position_id
	LEFT JOIN master.outlets o ON o.id = COALESCE(a.outlet_id, e.home_outlet_id)
	WHERE e.user_id = u.id
	ORDER BY e.is_active DESC, e.created_at ASC
	LIMIT 1
) le ON TRUE`

// IsSessionActive validates that the session row is unrevoked, unexpired, within idle timeout,
// and belongs to an active non-deleted user. Also updates last_used_at (throttled at 1 minute).
func (r *Repository) IsSessionActive(ctx context.Context, sessionID, userID string, idleTimeoutHours int) (bool, error) {
	var valid bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM iam.user_sessions us
			JOIN iam.users u ON u.id = us.user_id
			WHERE us.id = $1::uuid
			  AND us.user_id = $2::uuid
			  AND us.revoked_at IS NULL
			  AND us.expires_at > NOW()
			  AND us.last_used_at > NOW() - make_interval(hours => $3)
			  AND u.is_active = true
			  AND u.deleted_at IS NULL
		)
	`, sessionID, userID, idleTimeoutHours).Scan(&valid)
	if err != nil {
		return false, fmt.Errorf("check active session: %w", err)
	}
	if valid {
		_, _ = r.db.Exec(ctx, `
			UPDATE iam.user_sessions
			SET last_used_at = NOW()
			WHERE id = $1::uuid
			  AND last_used_at < NOW() - INTERVAL '1 minute'
		`, sessionID)
	}
	return valid, nil
}

// IsAccountExpired reports whether the user's access expiry is set and already
// reached (access_expires_at <= NOW()).
func (r *Repository) IsAccountExpired(ctx context.Context, userID string) (bool, error) {
	var expired bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM iam.users
			WHERE id = $1::uuid
			  AND deleted_at IS NULL
			  AND access_expires_at IS NOT NULL
			  AND access_expires_at <= NOW()
		)
	`, userID).Scan(&expired)
	if err != nil {
		return false, fmt.Errorf("check account expiry: %w", err)
	}
	return expired, nil
}

// CreateSessionWithInteractiveTakeover checks active session quota per user using FOR UPDATE.
// If quota is full and ForceTakeover is false, it rolls back and returns SessionLimitExceededError.
// If ForceTakeover is true, it revokes the oldest excess sessions before inserting the new session.
func (r *Repository) CreateSessionWithInteractiveTakeover(ctx context.Context, params CreateSessionParams) (string, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin session tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var maxSessions *int
	if err := tx.QueryRow(ctx, `
		SELECT MIN(r.max_active_sessions)
		FROM iam.user_roles ur
		JOIN iam.roles r ON r.id = ur.role_id
		WHERE ur.user_id = $1::uuid
		  AND r.is_active = true
	`, params.UserID).Scan(&maxSessions); err != nil {
		return "", fmt.Errorf("query max_active_sessions: %w", err)
	}

	if maxSessions != nil && *maxSessions > 0 {
		rows, err := tx.Query(ctx, `
			SELECT id, device_info, user_agent, host(ip_address), last_used_at, created_at
			FROM iam.user_sessions
			WHERE user_id = $1::uuid
			  AND revoked_at IS NULL
			  AND expires_at > NOW()
			  AND last_used_at > NOW() - make_interval(hours => $2)
			ORDER BY last_used_at ASC
			FOR UPDATE
		`, params.UserID, params.IdleTimeoutHours)
		if err != nil {
			return "", fmt.Errorf("lock active sessions: %w", err)
		}

		activeSessions := make([]ActiveSessionInfo, 0)
		for rows.Next() {
			var info ActiveSessionInfo
			if scanErr := rows.Scan(
				&info.ID,
				&info.DeviceInfo,
				&info.UserAgent,
				&info.IPAddress,
				&info.LastUsedAt,
				&info.CreatedAt,
			); scanErr != nil {
				rows.Close()
				return "", scanErr
			}
			activeSessions = append(activeSessions, info)
		}
		rows.Close()
		if rows.Err() != nil {
			return "", rows.Err()
		}

		if len(activeSessions) >= *maxSessions {
			if !params.ForceTakeover {
				return "", &SessionLimitExceededError{
					MaxSessions:    *maxSessions,
					ActiveSessions: activeSessions,
				}
			}

			excess := len(activeSessions) - *maxSessions + 1
			revokeIDs := make([]uuid.UUID, 0, excess)
			for i := 0; i < excess; i++ {
				revokeIDs = append(revokeIDs, activeSessions[i].ID)
			}

			if _, err := tx.Exec(ctx, `
				UPDATE iam.user_sessions
				SET revoked_at = NOW()
				WHERE id = ANY($1::uuid[])
			`, revokeIDs); err != nil {
				return "", fmt.Errorf("revoke oldest sessions during takeover: %w", err)
			}
		}
	}

	var sessionID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO iam.user_sessions (user_id, refresh_token_hash, device_info, user_agent, ip_address, expires_at)
		VALUES ($1::uuid, $2, $3, $4, $5::inet, $6)
		RETURNING id::text
	`, params.UserID, params.RefreshTokenHash, params.DeviceInfo, params.UserAgent, params.IPAddress, params.ExpiresAt).Scan(&sessionID); err != nil {
		return "", fmt.Errorf("insert user session: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE iam.users
		SET last_login_at = NOW(), updated_at = NOW()
		WHERE id = $1::uuid
	`, params.UserID); err != nil {
		return "", fmt.Errorf("update last_login_at: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit session tx: %w", err)
	}
	return sessionID, nil
}

// RotateRefreshSession implements single-use refresh token rotation with reuse detection
// and idle timeout enforcement.
func (r *Repository) RotateRefreshSession(
	ctx context.Context,
	rawRefreshToken, userAgent, realIP string,
	refreshTTL time.Duration,
	idleTimeoutHours int,
) (userID, username, newSessionID, newRawRefresh string, err error) {
	tokenHash := HashRefreshToken(rawRefreshToken)

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return "", "", "", "", fmt.Errorf("begin refresh tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		sessionID       string
		isActive        bool
		deletedAt       *time.Time
		accessExpiresAt *time.Time
		deviceInfo      *string
		lastUsedAt      time.Time
		expiresAt       time.Time
		revokedAt       *time.Time
	)
	err = tx.QueryRow(ctx, `
		SELECT us.id::text, us.user_id::text, u.username, u.is_active, u.deleted_at, u.access_expires_at,
		       us.device_info, us.last_used_at, us.expires_at, us.revoked_at
		FROM iam.user_sessions us
		JOIN iam.users u ON u.id = us.user_id
		WHERE us.refresh_token_hash = $1
		FOR UPDATE OF us
	`, tokenHash).Scan(&sessionID, &userID, &username, &isActive, &deletedAt, &accessExpiresAt, &deviceInfo, &lastUsedAt, &expiresAt, &revokedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", "", "", newAppErr(ErrSessionRevoked, "Sesi tidak ditemukan atau sudah dicabut")
		}
		return "", "", "", "", fmt.Errorf("lookup refresh session: %w", err)
	}

	if revokedAt != nil {
		// Token reuse detection: revoke all active sessions belonging to the user.
		if _, err := tx.Exec(ctx, `
			UPDATE iam.user_sessions
			SET revoked_at = NOW()
			WHERE user_id = $1::uuid AND revoked_at IS NULL
		`, userID); err != nil {
			return "", "", "", "", fmt.Errorf("revoke all sessions on token reuse: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return "", "", "", "", fmt.Errorf("commit token reuse revocation: %w", err)
		}
		return "", "", "", "", newAppErr(ErrTokenReuseDetected, ErrTokenReuseDetected.Error())
	}

	if !isActive || deletedAt != nil {
		return "", "", "", "", newAppErr(ErrForbidden, "Akun pengguna sudah tidak aktif")
	}

	now := time.Now().UTC()
	if accessExpiresAt != nil && !accessExpiresAt.After(now) {
		return "", "", "", "", newAppErr(ErrAccountExpired, accountExpiredMessage)
	}
	idleCutoff := now.Add(-time.Duration(idleTimeoutHours) * time.Hour)
	if now.After(expiresAt) || !lastUsedAt.After(idleCutoff) {
		if _, err := tx.Exec(ctx, `
			UPDATE iam.user_sessions SET revoked_at = NOW() WHERE id = $1::uuid
		`, sessionID); err != nil {
			return "", "", "", "", fmt.Errorf("revoke expired refresh session: %w", err)
		}
		_ = tx.Commit(ctx)
		return "", "", "", "", newAppErr(ErrSessionRevoked, "Sesi telah berakhir karena kedaluwarsa atau idle timeout; silakan login kembali")
	}

	if _, err := tx.Exec(ctx, `
		UPDATE iam.user_sessions
		SET revoked_at = NOW()
		WHERE id = $1::uuid
	`, sessionID); err != nil {
		return "", "", "", "", fmt.Errorf("revoke rotated refresh session: %w", err)
	}

	newRawRefresh, newHash, err := GenerateRefreshToken()
	if err != nil {
		return "", "", "", "", err
	}

	if deviceInfo == nil {
		deviceInfo = deriveDeviceInfo(userAgent)
	}
	ua := nullableTrimmed(userAgent)
	ipAddr := sanitizeIP(realIP)
	newExpiresAt := now.Add(refreshTTL)

	if err := tx.QueryRow(ctx, `
		INSERT INTO iam.user_sessions (user_id, refresh_token_hash, device_info, user_agent, ip_address, expires_at)
		VALUES ($1::uuid, $2, $3, $4, $5::inet, $6)
		RETURNING id::text
	`, userID, newHash, deviceInfo, ua, ipAddr, newExpiresAt).Scan(&newSessionID); err != nil {
		return "", "", "", "", fmt.Errorf("insert rotated session: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return "", "", "", "", fmt.Errorf("commit refresh tx: %w", err)
	}
	return userID, username, newSessionID, newRawRefresh, nil
}

func (r *Repository) ListRoles(ctx context.Context, filter RoleListFilter) ([]RoleSummary, error) {
	escapedSearch := queryutil.EscapeLikePattern(filter.Search)
	sortCol, sortDir := queryutil.SanitizeSort(filter.SortBy, filter.SortOrder, allowedRoleSortColumns, "r.id")

	orderByClause := "r.is_system DESC, " + sortCol + " " + sortDir
	if filter.SortBy != "" {
		orderByClause = sortCol + " " + sortDir + ", r.id ASC"
	}

	roleScope := strings.ToUpper(strings.TrimSpace(filter.RoleScope))
	query := `
		SELECT
			r.id, r.code, r.name, r.data_scope, r.max_active_sessions,
			r.description, r.is_system, r.is_active, r.role_scope,
			(r.role_scope = 'INTERNAL') AS is_internal,
			r.created_at, r.updated_at,
			COUNT(DISTINCT CASE WHEN u.deleted_at IS NULL THEN ur.user_id END)::int AS user_count,
			COUNT(DISTINCT rp.permission_id)::int AS permission_count
		FROM iam.roles r
		LEFT JOIN iam.user_roles ur ON ur.role_id = r.id
		LEFT JOIN iam.users u ON u.id = ur.user_id
		LEFT JOIN iam.role_permissions rp ON rp.role_id = r.id
		WHERE ($1 = '' OR r.name ILIKE '%' || $1 || '%' ESCAPE '\' OR r.code ILIKE '%' || $1 || '%' ESCAPE '\')
		  AND ($2 = '' OR r.role_scope = $2)
		GROUP BY r.id
		ORDER BY ` + orderByClause

	rows, err := r.db.Query(ctx, query, escapedSearch, roleScope)
	if err != nil {
		return nil, fmt.Errorf("query roles: %w", err)
	}
	defer rows.Close()

	roles := make([]RoleSummary, 0)
	for rows.Next() {
		var item RoleSummary
		if scanErr := rows.Scan(
			&item.ID, &item.Code, &item.Name, &item.DataScope, &item.MaxActiveSessions,
			&item.Description, &item.IsSystem, &item.IsActive, &item.RoleScope, &item.IsInternal, &item.CreatedAt, &item.UpdatedAt,
			&item.UserCount, &item.PermissionCount,
		); scanErr != nil {
			return nil, scanErr
		}
		roles = append(roles, item)
	}
	return roles, rows.Err()
}

func (r *Repository) ListUsers(ctx context.Context, filter UserListFilter, idleTimeoutHours int) ([]UserListItem, response.PaginationMeta, error) {
	page := filter.Page
	if page < 1 {
		page = 1
	}
	limit := filter.Limit
	if limit < 1 {
		limit = 15
	} else if limit > 100 {
		limit = 100
	}
	offset := (page - 1) * limit
	escapedSearch := queryutil.EscapeLikePattern(strings.TrimSpace(filter.Search))
	userType := strings.ToUpper(strings.TrimSpace(filter.UserType))
	linkStatus := strings.ToUpper(strings.TrimSpace(filter.LinkStatus))
	if userType == "" {
		userType = ""
	}
	if linkStatus == "" {
		linkStatus = ""
	}

	defaultDir := "DESC"
	if filter.SortOrder != "" {
		defaultDir = filter.SortOrder
	}
	sortCol, sortDir := queryutil.SanitizeSort(filter.SortBy, defaultDir, allowedUserSortColumns, "u.created_at")

	whereSQL := `
		WHERE u.deleted_at IS NULL
		  AND (
			$1 = ''
			OR u.full_name ILIKE '%' || $1 || '%' ESCAPE '\'
			OR u.username ILIKE '%' || $1 || '%' ESCAPE '\'
			OR u.email ILIKE '%' || $1 || '%' ESCAPE '\'
			OR EXISTS (
				SELECT 1 FROM hr.employees se
				WHERE se.user_id = u.id
				  AND (
					se.full_name ILIKE '%' || $1 || '%' ESCAPE '\'
					OR se.employee_number ILIKE '%' || $1 || '%' ESCAPE '\'
				  )
			)
		  )
		  AND ($2::boolean IS NULL OR u.is_active = $2::boolean)
		  AND ($3 = '' OR u.user_type = $3)
		  AND (
			$4 = ''
			OR ($4 = 'LINKED' AND EXISTS (SELECT 1 FROM hr.employees le2 WHERE le2.user_id = u.id))
			OR ($4 = 'UNLINKED' AND NOT EXISTS (SELECT 1 FROM hr.employees le3 WHERE le3.user_id = u.id))
		  )
		  AND (
			$5::boolean IS NULL
			OR ($5::boolean = TRUE AND u.access_expires_at IS NOT NULL AND u.access_expires_at <= NOW())
			OR ($5::boolean = FALSE AND (u.access_expires_at IS NULL OR u.access_expires_at > NOW()))
		  )`

	var totalItems int64
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM iam.users u `+whereSQL,
		escapedSearch, filter.IsActive, userType, linkStatus, filter.Expired).Scan(&totalItems); err != nil {
		return nil, response.PaginationMeta{}, fmt.Errorf("count users: %w", err)
	}

	query := `
		SELECT
			u.id::text, u.username, u.email, u.phone, u.full_name,
			u.user_type, u.external_party_type, u.external_party_ref,
			le.id, le.full_name, le.employee_number, le.position_name, le.outlet_name, le.email, le.is_active,
			u.is_active, u.must_change_password, u.access_expires_at, u.last_login_at, u.created_at,
			(
				SELECT COUNT(*)::int
				FROM iam.user_sessions us
				WHERE us.user_id = u.id
				  AND us.revoked_at IS NULL
				  AND us.expires_at > NOW()
				  AND us.last_used_at > NOW() - make_interval(hours => $8)
			) AS active_session_count
		FROM iam.users u
		` + linkedEmployeeJoinSQL + `
		` + whereSQL + `
		ORDER BY ` + sortCol + ` ` + sortDir + `, u.id ASC
		LIMIT $6 OFFSET $7
	`

	rows, err := r.db.Query(ctx, query, escapedSearch, filter.IsActive, userType, linkStatus, filter.Expired, limit, offset, idleTimeoutHours)
	if err != nil {
		return nil, response.PaginationMeta{}, fmt.Errorf("query users: %w", err)
	}
	defer rows.Close()

	users := make([]UserListItem, 0)
	userIDs := make([]string, 0)
	idxByID := make(map[string]int)

	for rows.Next() {
		var item UserListItem
		var leID, leFullName, leEmployeeNumber, lePositionName, leOutletName, leEmail *string
		var leIsActive *bool
		if scanErr := rows.Scan(
			&item.ID, &item.Username, &item.Email, &item.Phone, &item.FullName,
			&item.UserType, &item.ExternalPartyType, &item.ExternalPartyRef,
			&leID, &leFullName, &leEmployeeNumber, &lePositionName, &leOutletName, &leEmail, &leIsActive,
			&item.IsActive, &item.MustChangePassword, &item.AccessExpiresAt, &item.LastLoginAt, &item.CreatedAt,
			&item.ActiveSessionCount,
		); scanErr != nil {
			return nil, response.PaginationMeta{}, scanErr
		}
		item.LinkedEmployee = buildLinkedEmployee(leID, leFullName, leEmployeeNumber, lePositionName, leOutletName, leEmail, leIsActive)
		item.Roles = make([]UserRoleBadge, 0)
		idxByID[item.ID] = len(users)
		users = append(users, item)
		userIDs = append(userIDs, item.ID)
	}
	if rows.Err() != nil {
		return nil, response.PaginationMeta{}, rows.Err()
	}

	if len(userIDs) > 0 {
		roleRows, err := r.db.Query(ctx, `
			SELECT ur.user_id::text, ro.id, ro.code, ro.name, ur.outlet_id, o.code, o.name
			FROM iam.user_roles ur
			JOIN iam.roles ro ON ro.id = ur.role_id
			LEFT JOIN master.outlets o ON o.id = ur.outlet_id
			WHERE ur.user_id = ANY($1::uuid[])
			ORDER BY ur.id ASC
		`, userIDs)
		if err != nil {
			return nil, response.PaginationMeta{}, fmt.Errorf("query user role badges: %w", err)
		}
		defer roleRows.Close()

		for roleRows.Next() {
			var uid string
			var b UserRoleBadge
			if scanErr := roleRows.Scan(&uid, &b.RoleID, &b.RoleCode, &b.RoleName, &b.OutletID, &b.OutletCode, &b.OutletName); scanErr != nil {
				return nil, response.PaginationMeta{}, scanErr
			}
			if idx, ok := idxByID[uid]; ok {
				users[idx].Roles = append(users[idx].Roles, b)
			}
		}
		if roleRows.Err() != nil {
			return nil, response.PaginationMeta{}, roleRows.Err()
		}
	}

	totalPages := int((totalItems + int64(limit) - 1) / int64(limit))
	if totalPages == 0 {
		totalPages = 1
	}

	return users, response.PaginationMeta{
		Page:       page,
		Limit:      limit,
		TotalItems: totalItems,
		TotalPages: totalPages,
	}, nil
}

func buildLinkedEmployee(id, fullName, employeeNumber, positionName, outletName, email *string, isActive *bool) *LinkedEmployee {
	if id == nil || strings.TrimSpace(*id) == "" {
		return nil
	}
	deref := func(v *string) string {
		if v == nil {
			return ""
		}
		return strings.TrimSpace(*v)
	}
	active := false
	if isActive != nil {
		active = *isActive
	}
	return &LinkedEmployee{
		ID:             strings.TrimSpace(*id),
		FullName:       deref(fullName),
		EmployeeNumber: deref(employeeNumber),
		PositionName:   deref(positionName),
		OutletName:     deref(outletName),
		Email:          deref(email),
		IsActive:       active,
	}
}

// SearchEmployees returns compact active employee candidates for linking an
// INTERNAL user account. Sensitive PII is never selected.
func (r *Repository) SearchEmployees(ctx context.Context, filter EmployeeSearchFilter) ([]EmployeeSearchItem, response.PaginationMeta, error) {
	page := filter.Page
	if page < 1 {
		page = 1
	}
	limit := filter.Limit
	if limit < 1 {
		limit = 15
	} else if limit > 50 {
		limit = 50
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}
	if offset == 0 && page > 1 {
		offset = (page - 1) * limit
	}
	if offset > 0 {
		page = offset/limit + 1
	}

	search := queryutil.EscapeLikePattern(strings.TrimSpace(filter.Query))
	var includeUserID *string
	if trimmed := strings.TrimSpace(filter.IncludeUserID); trimmed != "" {
		includeUserID = &trimmed
	}

	activeSQL := `e.is_active = TRUE AND UPPER(COALESCE(e.employment_status, 'ACTIVE')) NOT IN ('RESIGNED', 'TERMINATED', 'RETIRED', 'INACTIVE')`
	whereSQL := `
		WHERE (` + activeSQL + ` OR ($3::uuid IS NOT NULL AND e.user_id = $3::uuid))
		  AND ($2::boolean = FALSE OR e.user_id IS NULL OR ($3::uuid IS NOT NULL AND e.user_id = $3::uuid))
		  AND (
			$1 = ''
			OR e.full_name ILIKE '%' || $1 || '%' ESCAPE '\'
			OR e.employee_number ILIKE '%' || $1 || '%' ESCAPE '\'
			OR COALESCE(e.email, '') ILIKE '%' || $1 || '%' ESCAPE '\'
			OR COALESCE(u.email, '') ILIKE '%' || $1 || '%' ESCAPE '\'
		  )`

	fromSQL := `
		FROM hr.employees e
		LEFT JOIN LATERAL (
			SELECT ea.position_id, ea.outlet_id
			FROM hr.employee_assignments ea
			WHERE ea.employee_id = e.id AND ea.is_active = TRUE
			ORDER BY ea.is_primary DESC, ea.effective_from DESC NULLS LAST, ea.id
			LIMIT 1
		) a ON TRUE
		LEFT JOIN hr.job_positions jp ON jp.id = a.position_id
		LEFT JOIN master.departments d ON d.id = jp.department_id
		LEFT JOIN master.outlets o ON o.id = COALESCE(a.outlet_id, e.home_outlet_id)
		LEFT JOIN iam.users u ON u.id = e.user_id AND u.deleted_at IS NULL
		` + whereSQL

	var totalItems int64
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) `+fromSQL, search, filter.UnlinkedOnly, includeUserID).Scan(&totalItems); err != nil {
		return nil, response.PaginationMeta{}, fmt.Errorf("count employee candidates: %w", err)
	}

	query := `
		SELECT e.id::text, e.full_name, e.employee_number,
		       COALESCE(jp.name, ''), COALESCE(d.name, ''), COALESCE(o.name, ''),
		       COALESCE(e.email, ''),
		       (` + activeSQL + `),
		       e.user_id::text, u.username, u.email,
		       COUNT(*) OVER() AS total_count
		` + fromSQL + `
		ORDER BY e.full_name ASC, e.employee_number ASC, e.id ASC
		LIMIT $4 OFFSET $5`

	rows, err := r.db.Query(ctx, query, search, filter.UnlinkedOnly, includeUserID, limit, offset)
	if err != nil {
		return nil, response.PaginationMeta{}, fmt.Errorf("search employees: %w", err)
	}
	defer rows.Close()

	items := make([]EmployeeSearchItem, 0)
	for rows.Next() {
		var item EmployeeSearchItem
		var rowTotal int64
		if scanErr := rows.Scan(
			&item.EmployeeID, &item.FullName, &item.EmployeeNumber,
			&item.PositionName, &item.DepartmentName, &item.OutletName, &item.Email,
			&item.IsActive, &item.LinkedUserID, &item.LinkedUsername, &item.LinkedEmail,
			&rowTotal,
		); scanErr != nil {
			return nil, response.PaginationMeta{}, scanErr
		}
		if totalItems == 0 {
			totalItems = rowTotal
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		return nil, response.PaginationMeta{}, rows.Err()
	}

	totalPages := int((totalItems + int64(limit) - 1) / int64(limit))
	if totalPages == 0 {
		totalPages = 1
	}
	return items, response.PaginationMeta{
		Page:       page,
		Limit:      limit,
		TotalItems: totalItems,
		TotalPages: totalPages,
	}, nil
}

func (r *Repository) FetchActiveSessions(ctx context.Context, userID, currentSessionID string, idleTimeoutHours int) ([]SessionInfo, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, device_info, user_agent, host(ip_address), last_used_at, expires_at, created_at
		FROM iam.user_sessions
		WHERE user_id = $1::uuid
		  AND revoked_at IS NULL
		  AND expires_at > NOW()
		  AND last_used_at > NOW() - make_interval(hours => $2)
		ORDER BY last_used_at DESC
	`, userID, idleTimeoutHours)
	if err != nil {
		return nil, fmt.Errorf("fetch active sessions: %w", err)
	}
	defer rows.Close()

	sessions := make([]SessionInfo, 0)
	for rows.Next() {
		var si SessionInfo
		if scanErr := rows.Scan(
			&si.ID, &si.DeviceInfo, &si.UserAgent, &si.IPAddress,
			&si.LastUsedAt, &si.ExpiresAt, &si.CreatedAt,
		); scanErr != nil {
			return nil, scanErr
		}
		si.IsCurrent = currentSessionID != "" && si.ID == currentSessionID
		sessions = append(sessions, si)
	}
	return sessions, rows.Err()
}
