package iam

import (
	"context"
	"errors"
	"fmt"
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
	"created_at": "r.created_at",
}

var allowedUserSortColumns = map[string]string{
	"full_name":     "u.full_name",
	"username":      "u.username",
	"email":         "u.email",
	"last_login_at": "u.last_login_at",
	"created_at":    "u.created_at",
}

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
		sessionID  string
		isActive   bool
		deletedAt  *time.Time
		deviceInfo *string
		lastUsedAt time.Time
		expiresAt  time.Time
		revokedAt  *time.Time
	)
	err = tx.QueryRow(ctx, `
		SELECT us.id::text, us.user_id::text, u.username, u.is_active, u.deleted_at,
		       us.device_info, us.last_used_at, us.expires_at, us.revoked_at
		FROM iam.user_sessions us
		JOIN iam.users u ON u.id = us.user_id
		WHERE us.refresh_token_hash = $1
		FOR UPDATE OF us
	`, tokenHash).Scan(&sessionID, &userID, &username, &isActive, &deletedAt, &deviceInfo, &lastUsedAt, &expiresAt, &revokedAt)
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

	query := `
		SELECT
			r.id, r.code, r.name, r.data_scope, r.max_active_sessions,
			r.description, r.is_system, r.is_active, r.created_at, r.updated_at,
			COUNT(DISTINCT CASE WHEN u.deleted_at IS NULL THEN ur.user_id END)::int AS user_count,
			COUNT(DISTINCT rp.permission_id)::int AS permission_count
		FROM iam.roles r
		LEFT JOIN iam.user_roles ur ON ur.role_id = r.id
		LEFT JOIN iam.users u ON u.id = ur.user_id
		LEFT JOIN iam.role_permissions rp ON rp.role_id = r.id
		WHERE ($1 = '' OR r.name ILIKE '%' || $1 || '%' ESCAPE '\' OR r.code ILIKE '%' || $1 || '%' ESCAPE '\')
		GROUP BY r.id
		ORDER BY ` + orderByClause

	rows, err := r.db.Query(ctx, query, escapedSearch)
	if err != nil {
		return nil, fmt.Errorf("query roles: %w", err)
	}
	defer rows.Close()

	roles := make([]RoleSummary, 0)
	for rows.Next() {
		var item RoleSummary
		if scanErr := rows.Scan(
			&item.ID, &item.Code, &item.Name, &item.DataScope, &item.MaxActiveSessions,
			&item.Description, &item.IsSystem, &item.IsActive, &item.CreatedAt, &item.UpdatedAt,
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
	escapedSearch := queryutil.EscapeLikePattern(filter.Search)

	defaultDir := "DESC"
	if filter.SortOrder != "" {
		defaultDir = filter.SortOrder
	}
	sortCol, sortDir := queryutil.SanitizeSort(filter.SortBy, defaultDir, allowedUserSortColumns, "u.created_at")

	var totalItems int64
	if err := r.db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM iam.users u
		WHERE u.deleted_at IS NULL
		  AND (
			$1 = ''
			OR u.full_name ILIKE '%' || $1 || '%' ESCAPE '\'
			OR u.username ILIKE '%' || $1 || '%' ESCAPE '\'
			OR u.email ILIKE '%' || $1 || '%' ESCAPE '\'
		  )
		  AND ($2::boolean IS NULL OR u.is_active = $2::boolean)
	`, escapedSearch, filter.IsActive).Scan(&totalItems); err != nil {
		return nil, response.PaginationMeta{}, fmt.Errorf("count users: %w", err)
	}

	query := `
		SELECT
			u.id::text, u.username, u.email, u.phone, u.full_name,
			u.is_active, u.must_change_password, u.last_login_at, u.created_at,
			(
				SELECT COUNT(*)::int
				FROM iam.user_sessions us
				WHERE us.user_id = u.id
				  AND us.revoked_at IS NULL
				  AND us.expires_at > NOW()
				  AND us.last_used_at > NOW() - make_interval(hours => $5)
			) AS active_session_count
		FROM iam.users u
		WHERE u.deleted_at IS NULL
		  AND (
			$1 = ''
			OR u.full_name ILIKE '%' || $1 || '%' ESCAPE '\'
			OR u.username ILIKE '%' || $1 || '%' ESCAPE '\'
			OR u.email ILIKE '%' || $1 || '%' ESCAPE '\'
		  )
		  AND ($2::boolean IS NULL OR u.is_active = $2::boolean)
		ORDER BY ` + sortCol + ` ` + sortDir + `, u.id ASC
		LIMIT $3 OFFSET $4
	`

	rows, err := r.db.Query(ctx, query, escapedSearch, filter.IsActive, limit, offset, idleTimeoutHours)
	if err != nil {
		return nil, response.PaginationMeta{}, fmt.Errorf("query users: %w", err)
	}
	defer rows.Close()

	users := make([]UserListItem, 0)
	userIDs := make([]string, 0)
	idxByID := make(map[string]int)

	for rows.Next() {
		var item UserListItem
		if scanErr := rows.Scan(
			&item.ID, &item.Username, &item.Email, &item.Phone, &item.FullName,
			&item.IsActive, &item.MustChangePassword, &item.LastLoginAt, &item.CreatedAt,
			&item.ActiveSessionCount,
		); scanErr != nil {
			return nil, response.PaginationMeta{}, scanErr
		}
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
