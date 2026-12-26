package iam

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/config"
	"github.com/username/project-erp/backend/internal/shared/response"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrUnauthorized       = errors.New("kredensial atau sesi tidak valid")
	ErrSessionRevoked     = errors.New("sesi login sudah dicabut atau tidak aktif")
	ErrTokenReuseDetected = errors.New("terdeteksi penggunaan ulang refresh token; seluruh sesi dicabut")
	ErrAccountExpired     = errors.New("masa berlaku akun telah berakhir")
	ErrForbidden          = errors.New("akses atau tindakan ditolak oleh kebijakan keamanan")
	ErrNotFound           = errors.New("data tidak ditemukan")
	ErrConflict           = errors.New("data sudah terdaftar (konflik duplikat)")
	ErrValidation         = errors.New("validasi input gagal")

	roleCodePattern = regexp.MustCompile(`^[A-Z0-9_]{2,30}$`)
	usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9._-]{3,50}$`)

	accountExpiredMessage = "Masa berlaku akun ini telah berakhir. Silakan hubungi administrator."
)

var (
	validExternalPartyTypes = map[string]struct{}{
		"VENDOR":  {},
		"COURIER": {},
		"AUDITOR": {},
		"PATIENT": {},
		"OTHER":   {},
	}
)

// AppError carries a user-friendly message and sentinel cause for HTTP mapping.
type AppError struct {
	Cause   error
	Message string
}

func (e *AppError) Error() string { return e.Message }
func (e *AppError) Unwrap() error { return e.Cause }

func newAppErr(cause error, msg string) error {
	return &AppError{Cause: cause, Message: msg}
}

type Service struct {
	db   *pgxpool.Pool
	repo *Repository
	cfg  *config.Config
}

func NewService(db *pgxpool.Pool, cfg *config.Config) *Service {
	return &Service{
		db:   db,
		repo: NewRepository(db),
		cfg:  cfg,
	}
}

func (s *Service) Config() *config.Config {
	return s.cfg
}

// -----------------------------------------------------------------------------
// AUTHENTICATION & SESSION LIFECYCLE
// -----------------------------------------------------------------------------

func (s *Service) Login(ctx context.Context, req LoginRequest, userAgent, realIP string) (*LoginResponse, string, error) {
	identifier := strings.TrimSpace(req.Identifier)
	if identifier == "" {
		identifier = strings.TrimSpace(req.Username)
	}
	if identifier == "" || req.Password == "" {
		return nil, "", newAppErr(ErrValidation, "Username/email dan password wajib diisi")
	}

	var (
		userID          string
		username        string
		passwordHash    string
		isActive        bool
		accessExpiresAt *time.Time
	)
	err := s.db.QueryRow(ctx, `
		SELECT id::text, username, password_hash, is_active, access_expires_at
		FROM iam.users
		WHERE (LOWER(username) = LOWER($1) OR LOWER(email) = LOWER($1))
		  AND deleted_at IS NULL
		LIMIT 1
	`, identifier).Scan(&userID, &username, &passwordHash, &isActive, &accessExpiresAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", newAppErr(ErrUnauthorized, "Username/email atau password salah")
		}
		return nil, "", fmt.Errorf("lookup user login: %w", err)
	}

	if !isActive {
		return nil, "", newAppErr(ErrForbidden, "Akun pengguna sedang dinonaktifkan; hubungi administrator")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		return nil, "", newAppErr(ErrUnauthorized, "Username/email atau password salah")
	}

	if accessExpiresAt != nil && !accessExpiresAt.After(time.Now().UTC()) {
		return nil, "", newAppErr(ErrAccountExpired, accountExpiredMessage)
	}

	rawRefresh, refreshHash, err := GenerateRefreshToken()
	if err != nil {
		return nil, "", err
	}

	deviceInfo := nullableTrimmed(req.DeviceInfo)
	if deviceInfo == nil {
		deviceInfo = deriveDeviceInfo(userAgent)
	}

	sessionID, err := s.repo.CreateSessionWithInteractiveTakeover(ctx, CreateSessionParams{
		UserID:           userID,
		RefreshTokenHash: refreshHash,
		DeviceInfo:       deviceInfo,
		UserAgent:        nullableTrimmed(userAgent),
		IPAddress:        sanitizeIP(realIP),
		ExpiresAt:        time.Now().UTC().Add(s.cfg.JWTRefreshTTL),
		IdleTimeoutHours: s.cfg.SessionIdleTimeoutHours,
		ForceTakeover:    req.ForceTakeover,
	})
	if err != nil {
		return nil, "", err
	}

	accessToken, err := GenerateAccessToken(s.cfg.JWTSecret, s.cfg.JWTAccessTTL, userID, sessionID, username)
	if err != nil {
		return nil, "", err
	}

	me, err := s.GetMe(ctx, userID, nil)
	if err != nil {
		return nil, "", err
	}

	return &LoginResponse{
		AccessToken: accessToken,
		TokenType:   "Bearer",
		ExpiresIn:   int64(s.cfg.JWTAccessTTL.Seconds()),
		User:        *me,
	}, rawRefresh, nil
}

func (s *Service) Refresh(ctx context.Context, rawRefreshToken, userAgent, realIP string) (*LoginResponse, string, error) {
	if strings.TrimSpace(rawRefreshToken) == "" {
		return nil, "", newAppErr(ErrSessionRevoked, "Refresh token tidak ditemukan")
	}

	userID, username, newSessionID, newRawRefresh, err := s.repo.RotateRefreshSession(
		ctx,
		rawRefreshToken,
		userAgent,
		realIP,
		s.cfg.JWTRefreshTTL,
		s.cfg.SessionIdleTimeoutHours,
	)
	if err != nil {
		return nil, "", err
	}

	accessToken, err := GenerateAccessToken(s.cfg.JWTSecret, s.cfg.JWTAccessTTL, userID, newSessionID, username)
	if err != nil {
		return nil, "", err
	}

	me, err := s.GetMe(ctx, userID, nil)
	if err != nil {
		return nil, "", err
	}

	return &LoginResponse{
		AccessToken: accessToken,
		TokenType:   "Bearer",
		ExpiresIn:   int64(s.cfg.JWTAccessTTL.Seconds()),
		User:        *me,
	}, newRawRefresh, nil
}

func (s *Service) Logout(ctx context.Context, sessionID, rawRefreshToken string) error {
	if sessionID != "" {
		_, err := s.db.Exec(ctx, `
			UPDATE iam.user_sessions
			SET revoked_at = NOW()
			WHERE id = $1::uuid AND revoked_at IS NULL
		`, sessionID)
		return err
	}
	if strings.TrimSpace(rawRefreshToken) != "" {
		hash := HashRefreshToken(rawRefreshToken)
		_, err := s.db.Exec(ctx, `
			UPDATE iam.user_sessions
			SET revoked_at = NOW()
			WHERE refresh_token_hash = $1 AND revoked_at IS NULL
		`, hash)
		return err
	}
	return nil
}

func (s *Service) GetMe(ctx context.Context, userID string, outletID *int) (*MeResponse, error) {
	profile, err := s.fetchUserProfile(ctx, userID)
	if err != nil {
		return nil, err
	}

	roles, err := s.fetchUserRoles(ctx, userID)
	if err != nil {
		return nil, err
	}

	hasGlobalRole := false
	for _, r := range roles {
		if r.OutletID == nil {
			hasGlobalRole = true
			break
		}
	}

	permRows, err := s.db.Query(ctx, `
		SELECT DISTINCT p.code, r.data_scope
		FROM iam.user_roles ur
		JOIN iam.roles r ON r.id = ur.role_id
		JOIN iam.role_permissions rp ON rp.role_id = r.id
		JOIN iam.permissions p ON p.id = rp.permission_id
		WHERE ur.user_id = $1::uuid
		  AND r.is_active = true
		  AND (r.role_scope = 'INTERNAL' OR p.action = 'read')
		  AND (
			$2::int IS NULL
			OR ur.outlet_id IS NULL
			OR ur.outlet_id = $2::int
		  )
		ORDER BY p.code ASC
	`, userID, outletID)
	if err != nil {
		return nil, fmt.Errorf("query user permissions: %w", err)
	}
	defer permRows.Close()

	permSet := make(map[string]struct{})
	permissions := make([]string, 0)
	var scopes []string
	for permRows.Next() {
		var code, scope string
		if scanErr := permRows.Scan(&code, &scope); scanErr != nil {
			return nil, scanErr
		}
		if _, exists := permSet[code]; !exists {
			permSet[code] = struct{}{}
			permissions = append(permissions, code)
		}
		scopes = append(scopes, scope)
	}
	if permRows.Err() != nil {
		return nil, permRows.Err()
	}

	effectiveScope := ScopeSelf
	if len(scopes) > 0 {
		effectiveScope = resolveHighestScope(scopes)
	} else if len(roles) > 0 {
		roleScopes := make([]string, 0, len(roles))
		for _, r := range roles {
			roleScopes = append(roleScopes, r.DataScope)
		}
		effectiveScope = resolveHighestScope(roleScopes)
	}

	outlets, err := s.ListAccessibleOutlets(ctx, userID, hasGlobalRole)
	if err != nil {
		return nil, err
	}

	return &MeResponse{
		Profile:           *profile,
		Roles:             roles,
		Permissions:       permissions,
		AccessibleOutlets: outlets,
		ActiveOutletID:    outletID,
		EffectiveScope:    effectiveScope,
		HasGlobalRole:     hasGlobalRole,
	}, nil
}

func (s *Service) ListAccessibleOutlets(ctx context.Context, userID string, hasGlobalRole bool) ([]AccessibleOutlet, error) {
	var rows pgx.Rows
	var err error
	if hasGlobalRole {
		rows, err = s.db.Query(ctx, `
			SELECT id, code, name, outlet_type, is_headquarters, is_active
			FROM master.outlets
			WHERE is_active = true
			ORDER BY is_headquarters DESC, id ASC
		`)
	} else {
		rows, err = s.db.Query(ctx, `
			SELECT DISTINCT o.id, o.code, o.name, o.outlet_type, o.is_headquarters, o.is_active
			FROM master.outlets o
			JOIN iam.user_roles ur ON ur.outlet_id = o.id
			JOIN iam.roles r ON r.id = ur.role_id
			WHERE ur.user_id = $1::uuid
			  AND r.is_active = true
			  AND o.is_active = true
			ORDER BY o.is_headquarters DESC, o.id ASC
		`, userID)
	}
	if err != nil {
		return nil, fmt.Errorf("query accessible outlets: %w", err)
	}
	defer rows.Close()

	outlets := make([]AccessibleOutlet, 0)
	for rows.Next() {
		var o AccessibleOutlet
		if scanErr := rows.Scan(&o.ID, &o.Code, &o.Name, &o.OutletType, &o.IsHeadquarters, &o.IsActive); scanErr != nil {
			return nil, scanErr
		}
		outlets = append(outlets, o)
	}
	return outlets, rows.Err()
}

func (s *Service) ListAllActiveOutlets(ctx context.Context) ([]AccessibleOutlet, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, code, name, outlet_type, is_headquarters, is_active
		FROM master.outlets
		WHERE is_active = true
		ORDER BY is_headquarters DESC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("query all active outlets: %w", err)
	}
	defer rows.Close()

	outlets := make([]AccessibleOutlet, 0)
	for rows.Next() {
		var o AccessibleOutlet
		if scanErr := rows.Scan(&o.ID, &o.Code, &o.Name, &o.OutletType, &o.IsHeadquarters, &o.IsActive); scanErr != nil {
			return nil, scanErr
		}
		outlets = append(outlets, o)
	}
	return outlets, rows.Err()
}

func (s *Service) ListMySessions(ctx context.Context, userID, currentSessionID string) ([]SessionInfo, error) {
	return s.repo.FetchActiveSessions(ctx, userID, currentSessionID, s.cfg.SessionIdleTimeoutHours)
}

func (s *Service) RevokeMySession(ctx context.Context, userID, sessionID string) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE iam.user_sessions
		SET revoked_at = NOW()
		WHERE id = $1::uuid
		  AND user_id = $2::uuid
		  AND revoked_at IS NULL
	`, sessionID, userID)
	if err != nil {
		return fmt.Errorf("revoke my session: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return newAppErr(ErrNotFound, "Sesi perangkat tidak ditemukan atau sudah dicabut")
	}
	return nil
}

// -----------------------------------------------------------------------------
// ROLES & FILAMENT SHIELD PERMISSION MATRIX
// -----------------------------------------------------------------------------

func (s *Service) ListGroupedPermissions(ctx context.Context) ([]ModulePermissionGroup, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, code, module, resource, action, name, COALESCE(description, '')
		FROM iam.permissions
		ORDER BY module ASC, resource ASC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("query grouped permissions: %w", err)
	}
	defer rows.Close()

	modMap := make(map[string]*ModulePermissionGroup)
	modOrder := make([]string, 0)
	resMap := make(map[string]*ResourcePermissionGroup)
	resOrderByMod := make(map[string][]string)

	for rows.Next() {
		var p PermissionItem
		if scanErr := rows.Scan(&p.ID, &p.Code, &p.Module, &p.Resource, &p.Action, &p.Name, &p.Description); scanErr != nil {
			return nil, scanErr
		}

		if _, ok := modMap[p.Module]; !ok {
			modMap[p.Module] = &ModulePermissionGroup{
				Module: p.Module,
				Label:  ModuleLabel(p.Module),
			}
			modOrder = append(modOrder, p.Module)
		}

		resKey := p.Module + ":" + p.Resource
		if _, ok := resMap[resKey]; !ok {
			resMap[resKey] = &ResourcePermissionGroup{
				Resource: p.Resource,
				Label:    ResourceLabel(p.Module, p.Resource),
			}
			resOrderByMod[p.Module] = append(resOrderByMod[p.Module], resKey)
		}
		resMap[resKey].Permissions = append(resMap[resKey].Permissions, p)
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}

	result := make([]ModulePermissionGroup, 0, len(modOrder))
	for _, modName := range modOrder {
		modGroup := modMap[modName]
		for _, resKey := range resOrderByMod[modName] {
			modGroup.Resources = append(modGroup.Resources, *resMap[resKey])
		}
		result = append(result, *modGroup)
	}
	return result, nil
}

func (s *Service) ListRoles(ctx context.Context, filter RoleListFilter) ([]RoleSummary, error) {
	return s.repo.ListRoles(ctx, filter)
}

func (s *Service) GetRole(ctx context.Context, roleID int) (*RoleDetail, error) {
	var r RoleDetail
	err := s.db.QueryRow(ctx, `
		SELECT
			r.id, r.code, r.name, r.data_scope, r.max_active_sessions,
			r.description, r.is_system, r.is_active, r.role_scope,
			(r.role_scope = 'INTERNAL') AS is_internal,
			r.created_at, r.updated_at,
			(SELECT COUNT(DISTINCT ur.user_id)::int FROM iam.user_roles ur JOIN iam.users u ON u.id = ur.user_id WHERE ur.role_id = r.id AND u.deleted_at IS NULL),
			(SELECT COUNT(*)::int FROM iam.role_permissions rp WHERE rp.role_id = r.id)
		FROM iam.roles r
		WHERE r.id = $1
	`, roleID).Scan(
		&r.ID, &r.Code, &r.Name, &r.DataScope, &r.MaxActiveSessions,
		&r.Description, &r.IsSystem, &r.IsActive, &r.RoleScope, &r.IsInternal, &r.CreatedAt, &r.UpdatedAt,
		&r.UserCount, &r.PermissionCount,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newAppErr(ErrNotFound, "Role tidak ditemukan")
		}
		return nil, fmt.Errorf("get role: %w", err)
	}

	permRows, err := s.db.Query(ctx, `
		SELECT permission_id
		FROM iam.role_permissions
		WHERE role_id = $1
		ORDER BY permission_id ASC
	`, roleID)
	if err != nil {
		return nil, fmt.Errorf("get role permissions: %w", err)
	}
	defer permRows.Close()

	r.PermissionIDs = make([]int, 0)
	for permRows.Next() {
		var pid int
		if scanErr := permRows.Scan(&pid); scanErr != nil {
			return nil, scanErr
		}
		r.PermissionIDs = append(r.PermissionIDs, pid)
	}
	return &r, permRows.Err()
}

func (s *Service) CreateRole(ctx context.Context, req CreateRoleRequest) (*RoleDetail, error) {
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	name := strings.TrimSpace(req.Name)
	scope := strings.ToUpper(strings.TrimSpace(req.DataScope))
	if scope == "" {
		scope = ScopeOutlet
	}
	roleScope := strings.ToUpper(strings.TrimSpace(req.RoleScope))
	if roleScope == "" {
		roleScope = RoleScopeInternal
	}

	if !roleCodePattern.MatchString(code) {
		return nil, newAppErr(ErrValidation, "Kode role harus huruf kapital, angka, atau underscore (2-30 karakter)")
	}
	if name == "" {
		return nil, newAppErr(ErrValidation, "Nama role wajib diisi")
	}
	if !isValidScope(scope) {
		return nil, newAppErr(ErrValidation, "Data scope harus GLOBAL, OUTLET, atau SELF")
	}
	if !isValidRoleScope(roleScope) {
		return nil, newAppErr(ErrValidation, "Cakupan role harus INTERNAL atau EXTERNAL")
	}
	if req.MaxActiveSessions != nil && *req.MaxActiveSessions <= 0 {
		return nil, newAppErr(ErrValidation, "Maksimal sesi aktif harus lebih besar dari 0 atau kosong (unlimited)")
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	permIDs := uniqueInts(req.PermissionIDs)

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin create role tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := validateRolePermissionScope(ctx, tx, roleScope, permIDs); err != nil {
		return nil, err
	}

	var roleID int
	err = tx.QueryRow(ctx, `
		INSERT INTO iam.roles (code, name, data_scope, role_scope, max_active_sessions, description, is_system, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, false, $7)
		RETURNING id
	`, code, name, scope, roleScope, req.MaxActiveSessions, nullablePtrTrimmed(req.Description), isActive).Scan(&roleID)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, newAppErr(ErrConflict, "Kode role '"+code+"' sudah digunakan")
		}
		return nil, fmt.Errorf("insert role: %w", err)
	}

	if err := replaceRolePermissions(ctx, tx, roleID, permIDs); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit create role tx: %w", err)
	}
	return s.GetRole(ctx, roleID)
}

func (s *Service) UpdateRole(ctx context.Context, roleID int, req UpdateRoleRequest) (*RoleDetail, error) {
	name := strings.TrimSpace(req.Name)
	scope := strings.ToUpper(strings.TrimSpace(req.DataScope))
	if name == "" {
		return nil, newAppErr(ErrValidation, "Nama role wajib diisi")
	}
	if !isValidScope(scope) {
		return nil, newAppErr(ErrValidation, "Data scope harus GLOBAL, OUTLET, atau SELF")
	}
	if req.MaxActiveSessions != nil && *req.MaxActiveSessions <= 0 {
		return nil, newAppErr(ErrValidation, "Maksimal sesi aktif harus lebih besar dari 0 atau kosong (unlimited)")
	}
	requestedScope := strings.ToUpper(strings.TrimSpace(req.RoleScope))
	if requestedScope != "" && !isValidRoleScope(requestedScope) {
		return nil, newAppErr(ErrValidation, "Cakupan role harus INTERNAL atau EXTERNAL")
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin update role tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		existingCode     string
		existingScope    string
		existingIsSystem bool
		existingIsActive bool
	)
	err = tx.QueryRow(ctx, `
		SELECT code, role_scope, is_system, is_active
		FROM iam.roles
		WHERE id = $1
		FOR UPDATE
	`, roleID).Scan(&existingCode, &existingScope, &existingIsSystem, &existingIsActive)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newAppErr(ErrNotFound, "Role tidak ditemukan")
		}
		return nil, fmt.Errorf("lock role for update: %w", err)
	}

	newCode := existingCode
	if reqCode := strings.ToUpper(strings.TrimSpace(req.Code)); reqCode != "" {
		if existingIsSystem && reqCode != existingCode {
			return nil, newAppErr(ErrForbidden, "Kode role sistem tidak dapat diubah")
		}
		if !existingIsSystem {
			if !roleCodePattern.MatchString(reqCode) {
				return nil, newAppErr(ErrValidation, "Kode role harus huruf kapital, angka, atau underscore (2-30 karakter)")
			}
			newCode = reqCode
		}
	}

	newIsActive := existingIsActive
	if req.IsActive != nil {
		newIsActive = *req.IsActive
	}

	newScope := existingScope
	if requestedScope != "" {
		newScope = requestedScope
	}
	if newScope != existingScope {
		if existingCode == RoleSuperAdmin {
			return nil, newAppErr(ErrForbidden, "Role SUPER_ADMIN tidak dapat diubah menjadi role Eksternal")
		}
		if existingIsSystem && existingScope == RoleScopeInternal {
			return nil, newAppErr(ErrForbidden, "Role bawaan sistem internal tidak dapat diubah menjadi role Eksternal")
		}
		var hasConflictingAssignee bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM iam.user_roles ur
				JOIN iam.users u ON u.id = ur.user_id
				WHERE ur.role_id = $1
				  AND u.deleted_at IS NULL
				  AND u.user_type <> $2
			)
		`, roleID, roleScopeToUserType(newScope)).Scan(&hasConflictingAssignee); err != nil {
			return nil, fmt.Errorf("check role scope assignments: %w", err)
		}
		if hasConflictingAssignee {
			return nil, newAppErr(ErrConflict, "Cakupan role tidak dapat diubah karena masih ditugaskan kepada pengguna yang tipe akunnya tidak sesuai. Lepaskan penugasan role tersebut terlebih dahulu.")
		}
	}

	permIDs := uniqueInts(req.PermissionIDs)
	if err := validateRolePermissionScope(ctx, tx, newScope, permIDs); err != nil {
		return nil, err
	}

	if existingCode == RoleSuperAdmin {
		if !newIsActive {
			return nil, newAppErr(ErrForbidden, "Role SUPER_ADMIN tidak dapat dinonaktifkan")
		}
		requiredRows, err := tx.Query(ctx, `
			SELECT id
			FROM iam.permissions
			WHERE module = 'iam' AND resource = 'role'
		`)
		if err != nil {
			return nil, fmt.Errorf("query iam:role:* permissions: %w", err)
		}
		permSet := make(map[int]struct{}, len(permIDs))
		for _, pid := range permIDs {
			permSet[pid] = struct{}{}
		}
		for requiredRows.Next() {
			var reqID int
			if scanErr := requiredRows.Scan(&reqID); scanErr != nil {
				requiredRows.Close()
				return nil, scanErr
			}
			if _, ok := permSet[reqID]; !ok {
				requiredRows.Close()
				return nil, newAppErr(ErrForbidden, "Role SUPER_ADMIN tidak boleh dicabut izin iam:role:*")
			}
		}
		requiredRows.Close()
	}

	if _, err := tx.Exec(ctx, `
		UPDATE iam.roles
		SET code = $2,
			name = $3,
			data_scope = $4,
			max_active_sessions = $5,
			description = $6,
			is_active = $7,
			role_scope = $8,
			updated_at = NOW()
		WHERE id = $1
	`, roleID, newCode, name, scope, req.MaxActiveSessions, nullablePtrTrimmed(req.Description), newIsActive, newScope); err != nil {
		if isUniqueViolation(err) {
			return nil, newAppErr(ErrConflict, "Kode role '"+newCode+"' sudah digunakan")
		}
		return nil, fmt.Errorf("update role: %w", err)
	}

	if err := replaceRolePermissions(ctx, tx, roleID, permIDs); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit update role tx: %w", err)
	}
	return s.GetRole(ctx, roleID)
}

func (s *Service) DeleteRole(ctx context.Context, roleID int) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin delete role tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var isSystem bool
	err = tx.QueryRow(ctx, `SELECT is_system FROM iam.roles WHERE id = $1 FOR UPDATE`, roleID).Scan(&isSystem)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return newAppErr(ErrNotFound, "Role tidak ditemukan")
		}
		return fmt.Errorf("lookup role for delete: %w", err)
	}
	if isSystem {
		return newAppErr(ErrForbidden, "Role bawaan sistem (is_system=true) tidak dapat dihapus")
	}

	var inUse bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM iam.user_roles ur
			JOIN iam.users u ON u.id = ur.user_id
			WHERE ur.role_id = $1 AND u.deleted_at IS NULL
		)
	`, roleID).Scan(&inUse); err != nil {
		return fmt.Errorf("check role usage: %w", err)
	}
	if inUse {
		return newAppErr(ErrForbidden, "Role masih digunakan oleh user aktif sehingga tidak dapat dihapus")
	}

	if _, err := tx.Exec(ctx, `DELETE FROM iam.roles WHERE id = $1`, roleID); err != nil {
		return fmt.Errorf("delete role: %w", err)
	}
	return tx.Commit(ctx)
}

// -----------------------------------------------------------------------------
// USERS & MULTI-OUTLET ROLE ASSIGNMENT
// -----------------------------------------------------------------------------

func (s *Service) ListUsers(ctx context.Context, filter UserListFilter) ([]UserListItem, response.PaginationMeta, error) {
	return s.repo.ListUsers(ctx, filter, s.cfg.SessionIdleTimeoutHours)
}

func (s *Service) SearchEmployees(ctx context.Context, filter EmployeeSearchFilter) ([]EmployeeSearchItem, response.PaginationMeta, error) {
	filter.Query = strings.TrimSpace(filter.Query)
	if raw := strings.TrimSpace(filter.IncludeUserID); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			return nil, response.PaginationMeta{}, newAppErr(ErrValidation, "Parameter include_user_id harus UUID yang valid")
		}
		filter.IncludeUserID = parsed.String()
	}
	return s.repo.SearchEmployees(ctx, filter)
}

func (s *Service) GetUser(ctx context.Context, userID string) (*UserDetail, error) {
	profile, err := s.fetchUserProfile(ctx, userID)
	if err != nil {
		return nil, err
	}
	roles, err := s.fetchUserRoles(ctx, userID)
	if err != nil {
		return nil, err
	}
	sessions, err := s.repo.FetchActiveSessions(ctx, userID, "", s.cfg.SessionIdleTimeoutHours)
	if err != nil {
		return nil, err
	}

	return &UserDetail{
		Profile:        *profile,
		LinkedEmployee: profile.LinkedEmployee,
		Roles:          roles,
		ActiveSessions: sessions,
	}, nil
}

func normalizeUserType(raw string) (string, error) {
	userType := strings.ToUpper(strings.TrimSpace(raw))
	if userType == "" {
		userType = UserTypeInternal
	}
	if userType != UserTypeInternal && userType != UserTypeExternal {
		return "", newAppErr(ErrValidation, "Tipe akun harus Internal atau Eksternal")
	}
	return userType, nil
}

func normalizeExternalPartyFields(userType string, partyType, partyRef *string) (*string, *string, error) {
	var normalizedType *string
	if partyType != nil {
		trimmed := strings.ToUpper(strings.TrimSpace(*partyType))
		if trimmed != "" {
			normalizedType = &trimmed
		}
	}
	normalizedRef := nullablePtrTrimmed(partyRef)

	if userType == UserTypeInternal {
		if normalizedType != nil || normalizedRef != nil {
			return nil, nil, newAppErr(ErrValidation, "Akun Internal tidak boleh memiliki data pihak eksternal")
		}
		return nil, nil, nil
	}

	if normalizedType != nil {
		if _, ok := validExternalPartyTypes[*normalizedType]; !ok {
			return nil, nil, newAppErr(ErrValidation, "Jenis pihak eksternal tidak valid (Vendor, Kurir, Auditor, Pasien, atau Lainnya)")
		}
	}
	if normalizedRef != nil && len([]rune(*normalizedRef)) > 64 {
		return nil, nil, newAppErr(ErrValidation, "Referensi pihak eksternal maksimal 64 karakter")
	}
	return normalizedType, normalizedRef, nil
}

func normalizeEmployeeLinkID(raw *string) (*string, error) {
	trimmed := ""
	if raw != nil {
		trimmed = strings.TrimSpace(*raw)
	}
	if trimmed == "" {
		return nil, nil
	}
	parsed, err := uuid.Parse(trimmed)
	if err != nil {
		return nil, newAppErr(ErrValidation, "ID karyawan yang dipilih tidak valid")
	}
	canonical := parsed.String()
	return &canonical, nil
}

func isEmployeeActive(isActive bool, employmentStatus string) bool {
	status := strings.ToUpper(strings.TrimSpace(employmentStatus))
	switch status {
	case "RESIGNED", "TERMINATED", "RETIRED", "INACTIVE":
		return false
	}
	return isActive
}

func (s *Service) CreateUser(ctx context.Context, req CreateUserRequest, assignedByUserID string) (*UserDetail, error) {
	username := strings.TrimSpace(req.Username)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	fullName := strings.TrimSpace(req.FullName)

	if !usernamePattern.MatchString(username) {
		return nil, newAppErr(ErrValidation, "Username harus 3-50 karakter (huruf, angka, titik, garis bawah, atau strip)")
	}
	if email == "" || !strings.Contains(email, "@") {
		return nil, newAppErr(ErrValidation, "Alamat email tidak valid")
	}
	if fullName == "" {
		return nil, newAppErr(ErrValidation, "Nama lengkap wajib diisi")
	}
	if len(req.Password) < 8 {
		return nil, newAppErr(ErrValidation, "Password minimal 8 karakter")
	}

	userType, err := normalizeUserType(req.UserType)
	if err != nil {
		return nil, err
	}
	externalPartyType, externalPartyRef, err := normalizeExternalPartyFields(userType, req.ExternalPartyType, req.ExternalPartyRef)
	if err != nil {
		return nil, err
	}
	employeeID, err := normalizeEmployeeLinkID(req.EmployeeID)
	if err != nil {
		return nil, err
	}
	if userType == UserTypeExternal && employeeID != nil {
		return nil, newAppErr(ErrValidation, "Akun Eksternal tidak dapat ditautkan ke karyawan")
	}
	var accessExpiresAt *time.Time
	if req.AccessExpiresAt != nil {
		normalized := req.AccessExpiresAt.UTC()
		accessExpiresAt = &normalized
	}

	hashBytes, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash user password: %w", err)
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	mustChange := true
	if req.MustChangePassword != nil {
		mustChange = *req.MustChangePassword
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin create user tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if employeeID != nil {
		var (
			empFullName string
			empNumber   string
			empActive   bool
			empStatus   string
			empUserID   *string
		)
		err := tx.QueryRow(ctx, `
			SELECT full_name, employee_number, is_active, COALESCE(employment_status, 'ACTIVE'), user_id::text
			FROM hr.employees
			WHERE id = $1::uuid
			FOR UPDATE
		`, *employeeID).Scan(&empFullName, &empNumber, &empActive, &empStatus, &empUserID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, newAppErr(ErrValidation, "Karyawan yang dipilih tidak ditemukan")
			}
			return nil, fmt.Errorf("lock employee for link: %w", err)
		}
		if !isEmployeeActive(empActive, empStatus) {
			return nil, newAppErr(ErrValidation, fmt.Sprintf("Karyawan %s (%s) sudah tidak aktif sehingga tidak dapat ditautkan", empFullName, empNumber))
		}
		if empUserID != nil && strings.TrimSpace(*empUserID) != "" {
			return nil, newAppErr(ErrConflict, fmt.Sprintf("Karyawan %s (%s) sudah tertaut ke akun pengguna lain. Lepaskan tautan dari akun tersebut terlebih dahulu", empFullName, empNumber))
		}
	}

	var newUserID string
	err = tx.QueryRow(ctx, `
		INSERT INTO iam.users (
			username, email, phone, password_hash, full_name, is_active, must_change_password,
			user_type, external_party_type, external_party_ref, access_expires_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id::text
	`, username, email, nullablePtrTrimmed(req.Phone), string(hashBytes), fullName, isActive, mustChange, userType, externalPartyType, externalPartyRef, accessExpiresAt).Scan(&newUserID)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, newAppErr(ErrConflict, "Username atau email sudah terdaftar")
		}
		return nil, fmt.Errorf("insert user: %w", err)
	}

	if employeeID != nil {
		tag, linkErr := tx.Exec(ctx, `
			UPDATE hr.employees
			SET user_id = $2::uuid, updated_at = NOW()
			WHERE id = $1::uuid AND (user_id IS NULL OR user_id = $2::uuid)
		`, *employeeID, newUserID)
		if linkErr != nil {
			if isUniqueViolation(linkErr) {
				return nil, newAppErr(ErrConflict, "Karyawan yang dipilih sudah tertaut ke akun pengguna lain")
			}
			return nil, fmt.Errorf("link employee to new user: %w", linkErr)
		}
		if tag.RowsAffected() == 0 {
			return nil, newAppErr(ErrConflict, "Karyawan yang dipilih sudah tertaut ke akun pengguna lain")
		}
	}

	if err := replaceUserRoles(ctx, tx, newUserID, req.Roles, assignedByUserID, userType); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit create user tx: %w", err)
	}
	return s.GetUser(ctx, newUserID)
}

func (s *Service) UpdateUser(ctx context.Context, userID string, req UpdateUserRequest, assignedByUserID string) (*UserDetail, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	fullName := strings.TrimSpace(req.FullName)
	if email == "" || !strings.Contains(email, "@") {
		return nil, newAppErr(ErrValidation, "Alamat email tidak valid")
	}
	if fullName == "" {
		return nil, newAppErr(ErrValidation, "Nama lengkap wajib diisi")
	}
	if req.Password != "" && len(req.Password) < 8 {
		return nil, newAppErr(ErrValidation, "Password baru minimal 8 karakter")
	}

	userType, err := normalizeUserType(req.UserType)
	if err != nil {
		return nil, err
	}
	externalPartyType, externalPartyRef, err := normalizeExternalPartyFields(userType, req.ExternalPartyType, req.ExternalPartyRef)
	if err != nil {
		return nil, err
	}
	employeeID, err := normalizeEmployeeLinkID(req.EmployeeID)
	if err != nil {
		return nil, err
	}
	if userType == UserTypeExternal && employeeID != nil {
		return nil, newAppErr(ErrValidation, "Akun Eksternal tidak dapat ditautkan ke karyawan")
	}
	var accessExpiresAt *time.Time
	if req.AccessExpiresAt != nil {
		normalized := req.AccessExpiresAt.UTC()
		accessExpiresAt = &normalized
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin update user tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentActive, currentMustChange bool
	var currentType string
	err = tx.QueryRow(ctx, `
		SELECT is_active, must_change_password, user_type
		FROM iam.users
		WHERE id = $1::uuid AND deleted_at IS NULL
		FOR UPDATE
	`, userID).Scan(&currentActive, &currentMustChange, &currentType)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newAppErr(ErrNotFound, "Pengguna tidak ditemukan")
		}
		return nil, fmt.Errorf("lock user for update: %w", err)
	}

	if userType != currentType {
		var conflictingRoleName string
		err := tx.QueryRow(ctx, `
			SELECT r.name
			FROM iam.user_roles ur
			JOIN iam.roles r ON r.id = ur.role_id
			WHERE ur.user_id = $1::uuid AND r.role_scope <> $2
			LIMIT 1
		`, userID, roleScopeToUserType(userType)).Scan(&conflictingRoleName)
		if err == nil {
			return nil, newAppErr(ErrConflict, fmt.Sprintf("Tipe akun tidak dapat diubah karena pengguna masih memiliki role yang tidak sesuai (%s). Lepaskan role tersebut terlebih dahulu", conflictingRoleName))
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("check conflicting user roles: %w", err)
		}
	}

	// Lock any currently linked employee row so a type change to EXTERNAL and a
	// concurrent relink cannot race each other.
	var existingLinkedID, existingLinkedName, existingLinkedNumber *string
	err = tx.QueryRow(ctx, `
		SELECT id::text, full_name, employee_number
		FROM hr.employees
		WHERE user_id = $1::uuid
		ORDER BY is_active DESC, created_at ASC
		LIMIT 1
		FOR UPDATE
	`, userID).Scan(&existingLinkedID, &existingLinkedName, &existingLinkedNumber)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("lock linked employee for update: %w", err)
	}

	if userType == UserTypeExternal && existingLinkedID != nil {
		name := ""
		number := ""
		if existingLinkedName != nil {
			name = *existingLinkedName
		}
		if existingLinkedNumber != nil {
			number = *existingLinkedNumber
		}
		return nil, newAppErr(ErrConflict, fmt.Sprintf("Akun masih tertaut ke karyawan %s (%s). Lepaskan tautan karyawan terlebih dahulu sebelum mengubah tipe akun menjadi Eksternal", name, number))
	}

	if userType == UserTypeInternal {
		if employeeID == nil {
			if _, err := tx.Exec(ctx, `
				UPDATE hr.employees SET user_id = NULL, updated_at = NOW()
				WHERE user_id = $1::uuid
			`, userID); err != nil {
				return nil, fmt.Errorf("detach employee link: %w", err)
			}
		} else {
			var (
				empFullName string
				empNumber   string
				empActive   bool
				empStatus   string
				empUserID   *string
			)
			err := tx.QueryRow(ctx, `
				SELECT full_name, employee_number, is_active, COALESCE(employment_status, 'ACTIVE'), user_id::text
				FROM hr.employees
				WHERE id = $1::uuid
				FOR UPDATE
			`, *employeeID).Scan(&empFullName, &empNumber, &empActive, &empStatus, &empUserID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return nil, newAppErr(ErrValidation, "Karyawan yang dipilih tidak ditemukan")
				}
				return nil, fmt.Errorf("lock target employee for link: %w", err)
			}
			alreadyLinkedToThisUser := empUserID != nil && strings.TrimSpace(*empUserID) == userID
			if empUserID != nil && strings.TrimSpace(*empUserID) != "" && !alreadyLinkedToThisUser {
				return nil, newAppErr(ErrConflict, fmt.Sprintf("Karyawan %s (%s) sudah tertaut ke akun pengguna lain. Lepaskan tautan dari akun tersebut terlebih dahulu", empFullName, empNumber))
			}
			if !alreadyLinkedToThisUser && !isEmployeeActive(empActive, empStatus) {
				return nil, newAppErr(ErrValidation, fmt.Sprintf("Karyawan %s (%s) sudah tidak aktif sehingga tidak dapat ditautkan", empFullName, empNumber))
			}

			// Move/detach atomically: clear this user's previous link (if any)
			// before assigning the new employee to satisfy the unique 1:1 index.
			if _, err := tx.Exec(ctx, `
				UPDATE hr.employees
				SET user_id = NULL, updated_at = NOW()
				WHERE user_id = $1::uuid AND id <> $2::uuid
			`, userID, *employeeID); err != nil {
				return nil, fmt.Errorf("clear previous employee link: %w", err)
			}
			if !alreadyLinkedToThisUser {
				tag, linkErr := tx.Exec(ctx, `
					UPDATE hr.employees
					SET user_id = $1::uuid, updated_at = NOW()
					WHERE id = $2::uuid
				`, userID, *employeeID)
				if linkErr != nil {
					if isUniqueViolation(linkErr) {
						return nil, newAppErr(ErrConflict, "Karyawan yang dipilih sudah tertaut ke akun pengguna lain")
					}
					return nil, fmt.Errorf("link employee to user: %w", linkErr)
				}
				if tag.RowsAffected() == 0 {
					return nil, newAppErr(ErrNotFound, "Karyawan yang dipilih tidak ditemukan")
				}
			}
		}
	}

	newActive := currentActive
	if req.IsActive != nil {
		newActive = *req.IsActive
	}
	newMustChange := currentMustChange
	if req.MustChangePassword != nil {
		newMustChange = *req.MustChangePassword
	}

	if _, err := tx.Exec(ctx, `
		UPDATE iam.users
		SET email = $2,
			phone = $3,
			full_name = $4,
			is_active = $5,
			must_change_password = $6,
			user_type = $7,
			external_party_type = $8,
			external_party_ref = $9,
			access_expires_at = $10,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, userID, email, nullablePtrTrimmed(req.Phone), fullName, newActive, newMustChange, userType, externalPartyType, externalPartyRef, accessExpiresAt); err != nil {
		if isUniqueViolation(err) {
			return nil, newAppErr(ErrConflict, "Email sudah digunakan oleh pengguna lain")
		}
		return nil, fmt.Errorf("update user profile: %w", err)
	}

	if req.Password != "" {
		hashBytes, hashErr := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if hashErr != nil {
			return nil, fmt.Errorf("hash reset password: %w", hashErr)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE iam.users SET password_hash = $2, updated_at = NOW() WHERE id = $1::uuid
		`, userID, string(hashBytes)); err != nil {
			return nil, fmt.Errorf("update user password: %w", err)
		}
	}

	expiryInPast := accessExpiresAt != nil && !accessExpiresAt.After(time.Now().UTC())
	if !newActive || expiryInPast {
		if _, err := tx.Exec(ctx, `
			UPDATE iam.user_sessions SET revoked_at = NOW()
			WHERE user_id = $1::uuid AND revoked_at IS NULL
		`, userID); err != nil {
			return nil, fmt.Errorf("revoke deactivated or expired user sessions: %w", err)
		}
	}

	if err := replaceUserRoles(ctx, tx, userID, req.Roles, assignedByUserID, userType); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit update user tx: %w", err)
	}
	return s.GetUser(ctx, userID)
}

func (s *Service) ListUserSessions(ctx context.Context, userID string) ([]SessionInfo, error) {
	if _, err := s.fetchUserProfile(ctx, userID); err != nil {
		return nil, err
	}
	return s.repo.FetchActiveSessions(ctx, userID, "", s.cfg.SessionIdleTimeoutHours)
}

func (s *Service) RevokeAllUserSessions(ctx context.Context, userID string) (int64, error) {
	if _, err := s.fetchUserProfile(ctx, userID); err != nil {
		return 0, err
	}
	tag, err := s.db.Exec(ctx, `
		UPDATE iam.user_sessions
		SET revoked_at = NOW()
		WHERE user_id = $1::uuid AND revoked_at IS NULL
	`, userID)
	if err != nil {
		return 0, fmt.Errorf("revoke all user sessions: %w", err)
	}
	return tag.RowsAffected(), nil
}

// -----------------------------------------------------------------------------
// SHARED INTERNAL QUERY & TX HELPERS
// -----------------------------------------------------------------------------

func (s *Service) fetchUserProfile(ctx context.Context, userID string) (*UserProfile, error) {
	var p UserProfile
	var leID, leFullName, leEmployeeNumber, lePositionName, leOutletName, leEmail *string
	var leIsActive *bool
	err := s.db.QueryRow(ctx, `
		SELECT u.id::text, u.employee_id, u.user_type, u.external_party_type, u.external_party_ref,
		       le.id, le.full_name, le.employee_number, le.position_name, le.outlet_name, le.email, le.is_active,
		       u.username, u.email, u.phone, u.full_name,
		       u.is_active, u.must_change_password, u.access_expires_at, u.last_login_at, u.created_at, u.updated_at
		FROM iam.users u
		`+linkedEmployeeJoinSQL+`
		WHERE u.id = $1::uuid AND u.deleted_at IS NULL
	`, userID).Scan(
		&p.ID, &p.EmployeeID, &p.UserType, &p.ExternalPartyType, &p.ExternalPartyRef,
		&leID, &leFullName, &leEmployeeNumber, &lePositionName, &leOutletName, &leEmail, &leIsActive,
		&p.Username, &p.Email, &p.Phone, &p.FullName,
		&p.IsActive, &p.MustChangePassword, &p.AccessExpiresAt, &p.LastLoginAt, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newAppErr(ErrNotFound, "Pengguna tidak ditemukan")
		}
		return nil, fmt.Errorf("fetch user profile: %w", err)
	}
	p.LinkedEmployee = buildLinkedEmployee(leID, leFullName, leEmployeeNumber, lePositionName, leOutletName, leEmail, leIsActive)
	return &p, nil
}

func (s *Service) fetchUserRoles(ctx context.Context, userID string) ([]UserRoleAssignment, error) {
	rows, err := s.db.Query(ctx, `
		SELECT ur.id, ur.role_id, r.code, r.name, r.data_scope, ur.outlet_id, o.code, o.name
		FROM iam.user_roles ur
		JOIN iam.roles r ON r.id = ur.role_id
		LEFT JOIN master.outlets o ON o.id = ur.outlet_id
		WHERE ur.user_id = $1::uuid
		ORDER BY ur.id ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("fetch user roles: %w", err)
	}
	defer rows.Close()

	roles := make([]UserRoleAssignment, 0)
	for rows.Next() {
		var r UserRoleAssignment
		if scanErr := rows.Scan(
			&r.ID, &r.RoleID, &r.RoleCode, &r.RoleName, &r.DataScope,
			&r.OutletID, &r.OutletCode, &r.OutletName,
		); scanErr != nil {
			return nil, scanErr
		}
		roles = append(roles, r)
	}
	return roles, rows.Err()
}

func replaceRolePermissions(ctx context.Context, tx pgx.Tx, roleID int, permIDs []int) error {
	if len(permIDs) == 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM iam.role_permissions WHERE role_id = $1`, roleID); err != nil {
			return fmt.Errorf("clear role permissions: %w", err)
		}
		return nil
	}

	var validCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM iam.permissions WHERE id = ANY($1::int[])`, permIDs).Scan(&validCount); err != nil {
		return fmt.Errorf("validate permission ids: %w", err)
	}
	if validCount != len(permIDs) {
		return newAppErr(ErrValidation, "Terdapat permission_id yang tidak valid")
	}

	if _, err := tx.Exec(ctx, `
		DELETE FROM iam.role_permissions
		WHERE role_id = $1 AND NOT (permission_id = ANY($2::int[]))
	`, roleID, permIDs); err != nil {
		return fmt.Errorf("prune role permissions: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO iam.role_permissions (role_id, permission_id)
		SELECT $1, unnest($2::int[])
		ON CONFLICT DO NOTHING
	`, roleID, permIDs); err != nil {
		return fmt.Errorf("insert role permissions: %w", err)
	}
	return nil
}

func replaceUserRoles(ctx context.Context, tx pgx.Tx, userID string, assignments []UserRoleInput, assignedByUserID string, userType string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM iam.user_roles WHERE user_id = $1::uuid`, userID); err != nil {
		return fmt.Errorf("clear user roles: %w", err)
	}

	type pairKey struct {
		roleID   int
		hasOut   bool
		outletID int
	}
	seen := make(map[pairKey]struct{}, len(assignments))
	deduped := make([]UserRoleInput, 0, len(assignments))

	for _, a := range assignments {
		if a.RoleID <= 0 {
			return newAppErr(ErrValidation, "role_id penugasan harus valid")
		}
		k := pairKey{roleID: a.RoleID}
		if a.OutletID != nil {
			if *a.OutletID <= 0 {
				return newAppErr(ErrValidation, "outlet_id penugasan harus valid")
			}
			k.hasOut = true
			k.outletID = *a.OutletID
		}
		if _, exists := seen[k]; !exists {
			seen[k] = struct{}{}
			deduped = append(deduped, a)
		}
	}

	var assignedBy *string
	if assignedByUserID != "" {
		assignedBy = &assignedByUserID
	}

	expectedRoleScope := roleScopeForUserType(userType)
	for _, a := range deduped {
		var roleName, roleScope string
		err := tx.QueryRow(ctx, `SELECT name, role_scope FROM iam.roles WHERE id = $1`, a.RoleID).Scan(&roleName, &roleScope)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return newAppErr(ErrValidation, fmt.Sprintf("Role ID %d tidak ditemukan", a.RoleID))
			}
			return fmt.Errorf("validate role_id %d: %w", a.RoleID, err)
		}
		if roleScope != expectedRoleScope {
			if expectedRoleScope == RoleScopeExternal {
				return newAppErr(ErrValidation, fmt.Sprintf("Akun Eksternal tidak boleh diberi role internal: %s", roleName))
			}
			return newAppErr(ErrValidation, fmt.Sprintf("Akun Internal tidak boleh diberi role eksternal: %s", roleName))
		}

		if a.OutletID != nil {
			var outletExists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM master.outlets WHERE id = $1)`, *a.OutletID).Scan(&outletExists); err != nil {
				return fmt.Errorf("validate outlet_id %d: %w", *a.OutletID, err)
			}
			if !outletExists {
				return newAppErr(ErrValidation, fmt.Sprintf("Outlet ID %d tidak ditemukan", *a.OutletID))
			}
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO iam.user_roles (user_id, role_id, outlet_id, assigned_by)
			VALUES ($1::uuid, $2, $3, $4::uuid)
			ON CONFLICT DO NOTHING
		`, userID, a.RoleID, a.OutletID, assignedBy); err != nil {
			return fmt.Errorf("insert user_role: %w", err)
		}
	}
	return nil
}

func isValidScope(scope string) bool {
	return scope == ScopeGlobal || scope == ScopeOutlet || scope == ScopeSelf
}

func isValidRoleScope(scope string) bool {
	return scope == RoleScopeInternal || scope == RoleScopeExternal
}

func roleScopeForUserType(userType string) string {
	if userType == UserTypeExternal {
		return RoleScopeExternal
	}
	return RoleScopeInternal
}

func roleScopeToUserType(roleScope string) string {
	if roleScope == RoleScopeExternal {
		return UserTypeExternal
	}
	return UserTypeInternal
}

func validateRolePermissionScope(ctx context.Context, tx pgx.Tx, roleScope string, permIDs []int) error {
	if roleScope != RoleScopeExternal || len(permIDs) == 0 {
		return nil
	}
	var writePermissionCount int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM iam.permissions
		WHERE id = ANY($1::int[]) AND action <> 'read'
	`, permIDs).Scan(&writePermissionCount); err != nil {
		return fmt.Errorf("validate external role permissions: %w", err)
	}
	if writePermissionCount > 0 {
		return newAppErr(ErrValidation, "Role Eksternal hanya boleh memiliki izin baca (read) dan tidak boleh memiliki izin perubahan data")
	}
	return nil
}

func uniqueInts(in []int) []int {
	if len(in) == 0 {
		return []int{}
	}
	seen := make(map[int]struct{}, len(in))
	out := make([]int, 0, len(in))
	for _, v := range in {
		if _, ok := seen[v]; !ok {
			seen[v] = struct{}{}
			out = append(out, v)
		}
	}
	return out
}

func nullableTrimmed(s string) *string {
	t := strings.TrimSpace(s)
	if t == "" {
		return nil
	}
	return &t
}

func nullablePtrTrimmed(s *string) *string {
	if s == nil {
		return nil
	}
	return nullableTrimmed(*s)
}

func sanitizeIP(raw string) *string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	addr, err := netip.ParseAddr(trimmed)
	if err != nil {
		return nil
	}
	s := addr.String()
	return &s
}

func deriveDeviceInfo(ua string) *string {
	lower := strings.ToLower(ua)
	if lower == "" {
		d := "Unknown Device"
		return &d
	}
	browser := "Browser"
	switch {
	case strings.Contains(lower, "edg"):
		browser = "Microsoft Edge"
	case strings.Contains(lower, "chrome"):
		browser = "Google Chrome"
	case strings.Contains(lower, "firefox"):
		browser = "Mozilla Firefox"
	case strings.Contains(lower, "safari"):
		browser = "Safari"
	case strings.Contains(lower, "curl"):
		browser = "cURL Client"
	}

	osName := "Unknown OS"
	switch {
	case strings.Contains(lower, "windows"):
		osName = "Windows"
	case strings.Contains(lower, "mac os") || strings.Contains(lower, "macintosh"):
		osName = "macOS"
	case strings.Contains(lower, "android"):
		osName = "Android"
	case strings.Contains(lower, "iphone") || strings.Contains(lower, "ipad"):
		osName = "iOS"
	case strings.Contains(lower, "linux"):
		osName = "Linux"
	}
	label := browser + " on " + osName
	return &label
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
