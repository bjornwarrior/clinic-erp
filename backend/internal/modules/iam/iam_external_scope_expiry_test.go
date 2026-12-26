package iam

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
)

func doIAMJSON(t *testing.T, e *echo.Echo, method, path, token string, body any, cookies ...*http.Cookie) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	}
	if token != "" {
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+token)
	}
	for _, ck := range cookies {
		req.AddCookie(ck)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	var out map[string]any
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return rec, out
}

func newIAMTestEcho(svc *Service) *echo.Echo {
	e := echo.New()
	v1 := e.Group("/api/v1")
	RegisterRoutes(v1, svc)
	return e
}

func TestIAMIntegration_RoleScopeGuardsAndExternalAuditorSeed(t *testing.T) {
	pool := openIAMTestPool(t)
	ctx := context.Background()
	svc := newIAMTestService(pool)

	suffix := iamTestSuffix()
	rolePrefix := "IAMIT_" + suffix + "_"
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM iam.user_roles WHERE role_id IN (SELECT id FROM iam.roles WHERE code LIKE $1)`, rolePrefix+"%")
		_, _ = pool.Exec(ctx, `DELETE FROM iam.role_permissions WHERE role_id IN (SELECT id FROM iam.roles WHERE code LIKE $1)`, rolePrefix+"%")
		_, _ = pool.Exec(ctx, `DELETE FROM iam.roles WHERE code LIKE $1`, rolePrefix+"%")
	})
	userPrefix := "iamit-rscope-" + suffix
	t.Cleanup(func() { cleanupIAMTestPrefix(t, pool, userPrefix) })

	// Seeded EXTERNAL_AUDITOR contract.
	var (
		extAuditorID     int
		extAuditorName   string
		extAuditorScope  string
		extAuditorDataSc string
		extAuditorMax    *int
		extAuditorSys    bool
	)
	if err := pool.QueryRow(ctx, `
		SELECT id, name, role_scope, data_scope, max_active_sessions, is_system
		FROM iam.roles WHERE code = 'EXTERNAL_AUDITOR'
	`).Scan(&extAuditorID, &extAuditorName, &extAuditorScope, &extAuditorDataSc, &extAuditorMax, &extAuditorSys); err != nil {
		t.Fatalf("role EXTERNAL_AUDITOR belum ada: %v", err)
	}
	if extAuditorName != "Auditor Eksternal" || extAuditorScope != RoleScopeExternal || extAuditorDataSc != ScopeOutlet ||
		extAuditorMax == nil || *extAuditorMax != 1 || extAuditorSys {
		t.Fatalf("seed EXTERNAL_AUDITOR tidak sesuai: name=%q scope=%q data_scope=%q max=%v system=%v",
			extAuditorName, extAuditorScope, extAuditorDataSc, extAuditorMax, extAuditorSys)
	}
	var beforePerms, beforeWrite int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE p.action <> 'read')
		FROM iam.role_permissions rp
		JOIN iam.permissions p ON p.id = rp.permission_id
		WHERE rp.role_id = $1
	`, extAuditorID).Scan(&beforePerms, &beforeWrite); err != nil {
		t.Fatalf("hitung permission EXTERNAL_AUDITOR: %v", err)
	}
	if beforePerms == 0 || beforeWrite != 0 {
		t.Fatalf("EXTERNAL_AUDITOR harus punya izin baca saja: total=%d non-read=%d", beforePerms, beforeWrite)
	}

	// SyncPermissions must not reset or strip EXTERNAL_AUDITOR.
	if err := SyncPermissions(ctx, pool); err != nil {
		t.Fatalf("SyncPermissions: %v", err)
	}
	var afterName, afterScope, afterDataScope string
	var afterMax *int
	var afterSys bool
	var afterPerms, afterWrite int
	if err := pool.QueryRow(ctx, `
		SELECT name, role_scope, data_scope, max_active_sessions, is_system
		FROM iam.roles WHERE id = $1
	`, extAuditorID).Scan(&afterName, &afterScope, &afterDataScope, &afterMax, &afterSys); err != nil {
		t.Fatalf("baca ulang EXTERNAL_AUDITOR: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE p.action <> 'read')
		FROM iam.role_permissions rp
		JOIN iam.permissions p ON p.id = rp.permission_id
		WHERE rp.role_id = $1
	`, extAuditorID).Scan(&afterPerms, &afterWrite); err != nil {
		t.Fatalf("hitung ulang permission EXTERNAL_AUDITOR: %v", err)
	}
	if afterName != extAuditorName || afterScope != RoleScopeExternal || afterDataScope != ScopeOutlet ||
		afterMax == nil || *afterMax != 1 || afterSys ||
		afterPerms != beforePerms || afterWrite != 0 {
		t.Fatalf("SyncPermissions mengubah EXTERNAL_AUDITOR: name=%q scope=%q data=%q max=%v sys=%v perms=%d/%d (sebelum %d)",
			afterName, afterScope, afterDataScope, afterMax, afterSys, afterPerms, afterWrite, beforePerms)
	}

	// Get read-only and write permission ids.
	var readPermID, writePermID int
	if err := pool.QueryRow(ctx, `SELECT id FROM iam.permissions WHERE code = 'iam:user:read'`).Scan(&readPermID); err != nil {
		t.Fatalf("cari permission read: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM iam.permissions WHERE code = 'iam:user:create'`).Scan(&writePermID); err != nil {
		t.Fatalf("cari permission write: %v", err)
	}
	maxSessions := 1

	// Invalid role scope.
	if _, err := svc.CreateRole(ctx, CreateRoleRequest{
		Code: rolePrefix + "BAD", Name: "Scope Salah", DataScope: ScopeOutlet, RoleScope: "MIXED", PermissionIDs: []int{readPermID},
	}); !errors.Is(err, ErrValidation) {
		t.Fatalf("CreateRole scope invalid error = %v, want ErrValidation", err)
	}

	// EXTERNAL role with a non-read permission is rejected and rolled back.
	if _, err := svc.CreateRole(ctx, CreateRoleRequest{
		Code: rolePrefix + "WRITE", Name: "Eksternal Tulis", DataScope: ScopeOutlet, RoleScope: RoleScopeExternal, PermissionIDs: []int{writePermID},
	}); !errors.Is(err, ErrValidation) {
		t.Fatalf("CreateRole EXTERNAL non-read error = %v, want ErrValidation", err)
	}
	var rolledBackCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM iam.roles WHERE code = $1`, rolePrefix+"WRITE").Scan(&rolledBackCount); err != nil {
		t.Fatalf("cek rollback role: %v", err)
	}
	if rolledBackCount != 0 {
		t.Fatalf("role eksternal non-read harus rollback, count=%d", rolledBackCount)
	}

	// External role with read-only permission succeeds with max sessions.
	extRole, err := svc.CreateRole(ctx, CreateRoleRequest{
		Code: rolePrefix + "EXT", Name: "Eksternal Baca", DataScope: ScopeOutlet, RoleScope: RoleScopeExternal,
		MaxActiveSessions: &maxSessions, PermissionIDs: []int{readPermID},
	})
	if err != nil {
		t.Fatalf("CreateRole EXTERNAL read: %v", err)
	}
	if extRole.RoleScope != RoleScopeExternal || extRole.IsInternal || extRole.PermissionCount != 1 {
		t.Fatalf("role eksternal tidak sesuai: %+v", extRole)
	}
	if _, err := svc.UpdateRole(ctx, extRole.ID, UpdateRoleRequest{
		Name: extRole.Name, DataScope: ScopeOutlet, RoleScope: RoleScopeExternal, PermissionIDs: []int{writePermID},
	}); !errors.Is(err, ErrValidation) {
		t.Fatalf("UpdateRole EXTERNAL non-read error = %v, want ErrValidation", err)
	}
	if got, err := svc.GetRole(ctx, extRole.ID); err != nil || got.RoleScope != RoleScopeExternal || got.PermissionCount != 1 {
		t.Fatalf("role eksternal berubah setelah update ditolak: %+v err=%v", got, err)
	}

	// Default role scope is INTERNAL; non-system role may be converted to EXTERNAL with read-only perms.
	intRole, err := svc.CreateRole(ctx, CreateRoleRequest{
		Code: rolePrefix + "INT", Name: "Internal Baca", DataScope: ScopeOutlet, PermissionIDs: []int{readPermID},
	})
	if err != nil {
		t.Fatalf("CreateRole default INTERNAL: %v", err)
	}
	if intRole.RoleScope != RoleScopeInternal || !intRole.IsInternal {
		t.Fatalf("default role_scope harus INTERNAL: %+v", intRole)
	}
	converted, err := svc.UpdateRole(ctx, intRole.ID, UpdateRoleRequest{
		Code: rolePrefix + "INT", Name: "Internal Jadi Eksternal", DataScope: ScopeOutlet, RoleScope: RoleScopeExternal,
		MaxActiveSessions: &maxSessions, PermissionIDs: []int{readPermID},
	})
	if err != nil {
		t.Fatalf("UpdateRole non-system INTERNAL->EXTERNAL read: %v", err)
	}
	if converted.RoleScope != RoleScopeExternal || converted.IsInternal {
		t.Fatalf("role gagal dikonversi ke EXTERNAL: %+v", converted)
	}
	internalRole, err := svc.CreateRole(ctx, CreateRoleRequest{
		Code: rolePrefix + "HR", Name: "Internal Uji", DataScope: ScopeOutlet, PermissionIDs: []int{readPermID},
	})
	if err != nil {
		t.Fatalf("CreateRole INTERNAL kedua: %v", err)
	}

	// System internal roles cannot be converted to EXTERNAL (403/ErrForbidden).
	var superID int
	var superName string
	_ = pool.QueryRow(ctx, `SELECT id, name FROM iam.roles WHERE code = 'SUPER_ADMIN'`).Scan(&superID, &superName)
	if _, err := svc.UpdateRole(ctx, superID, UpdateRoleRequest{
		Code: RoleSuperAdmin, Name: superName, DataScope: ScopeGlobal, RoleScope: RoleScopeExternal, PermissionIDs: []int{readPermID},
	}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("ubah SUPER_ADMIN ke EXTERNAL error = %v, want ErrForbidden", err)
	}
	var systemID int
	var systemName string
	_ = pool.QueryRow(ctx, `SELECT id, name FROM iam.roles WHERE code = 'BRANCH_MGR'`).Scan(&systemID, &systemName)
	if _, err := svc.UpdateRole(ctx, systemID, UpdateRoleRequest{
		Code: "BRANCH_MGR", Name: systemName, DataScope: ScopeOutlet, RoleScope: RoleScopeExternal, PermissionIDs: []int{readPermID},
	}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("ubah role sistem internal ke EXTERNAL error = %v, want ErrForbidden", err)
	}
	var superScope, branchScope string
	_ = pool.QueryRow(ctx, `SELECT role_scope FROM iam.roles WHERE id = $1`, superID).Scan(&superScope)
	_ = pool.QueryRow(ctx, `SELECT role_scope FROM iam.roles WHERE id = $1`, systemID).Scan(&branchScope)
	if superScope != RoleScopeInternal || branchScope != RoleScopeInternal {
		t.Fatalf("scope role sistem berubah: super=%q branch=%q", superScope, branchScope)
	}

	// Internal user assigned internal role; external user assigned external role.
	internalUser, err := svc.CreateUser(ctx, CreateUserRequest{
		UserType: UserTypeInternal, Username: userPrefix + ".int", Email: userPrefix + ".int@uji.local",
		Password: "Rahasia123!", FullName: "Internal Scope Uji", IsActive: iapBoolPtr(true),
		Roles: []UserRoleInput{{RoleID: internalRole.ID}},
	}, "")
	if err != nil {
		t.Fatalf("CreateUser internal dengan role internal: %v", err)
	}
	externalUser, err := svc.CreateUser(ctx, CreateUserRequest{
		UserType: UserTypeExternal, ExternalPartyType: iapStrPtr("AUDITOR"), Username: userPrefix + ".ext",
		Email: userPrefix + ".ext@uji.local", Password: "Rahasia123!", FullName: "Eksternal Scope Uji",
		IsActive: iapBoolPtr(true), Roles: []UserRoleInput{{RoleID: extRole.ID}},
	}, "")
	if err != nil {
		t.Fatalf("CreateUser external dengan role external: %v", err)
	}

	// Mismatch user_type and role_scope is rejected both ways.
	if _, err := svc.CreateUser(ctx, CreateUserRequest{
		UserType: UserTypeInternal, Username: userPrefix + ".badint", Email: userPrefix + ".badint@uji.local",
		Password: "Rahasia123!", FullName: "Internal Salah Role", IsActive: iapBoolPtr(true),
		Roles: []UserRoleInput{{RoleID: extRole.ID}},
	}, ""); !errors.Is(err, ErrValidation) {
		t.Fatalf("INTERNAL dengan role EXTERNAL error = %v, want ErrValidation", err)
	}
	if _, err := svc.CreateUser(ctx, CreateUserRequest{
		UserType: UserTypeExternal, ExternalPartyType: iapStrPtr("VENDOR"), Username: userPrefix + ".badext",
		Email: userPrefix + ".badext@uji.local", Password: "Rahasia123!", FullName: "External Salah Role",
		IsActive: iapBoolPtr(true), Roles: []UserRoleInput{{RoleID: internalRole.ID}},
	}, ""); !errors.Is(err, ErrValidation) {
		t.Fatalf("EXTERNAL dengan role INTERNAL error = %v, want ErrValidation", err)
	}
	var badCount int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM iam.users WHERE username IN ($1, $2)`, userPrefix+".badint", userPrefix+".badext").Scan(&badCount)
	if badCount != 0 {
		t.Fatalf("pembuatan user mismatch harus rollback, count=%d", badCount)
	}

	// Changing user_type while holding a role of the old scope conflicts (409).
	if _, err := svc.UpdateUser(ctx, internalUser.Profile.ID, UpdateUserRequest{
		UserType: UserTypeExternal, ExternalPartyType: iapStrPtr("COURIER"), Email: internalUser.Profile.Email,
		FullName: internalUser.Profile.FullName, IsActive: iapBoolPtr(true),
	}, ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("INTERNAL->EXTERNAL dengan role internal error = %v, want ErrConflict", err)
	}
	if _, err := svc.UpdateUser(ctx, externalUser.Profile.ID, UpdateUserRequest{
		UserType: UserTypeInternal, Email: externalUser.Profile.Email,
		FullName: externalUser.Profile.FullName, IsActive: iapBoolPtr(true),
	}, ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("EXTERNAL->INTERNAL dengan role eksternal error = %v, want ErrConflict", err)
	}
	var stillType string
	_ = pool.QueryRow(ctx, `SELECT user_type FROM iam.users WHERE id = $1::uuid`, internalUser.Profile.ID).Scan(&stillType)
	if stillType != UserTypeInternal {
		t.Fatalf("user_type internal berubah setelah konflik: %s", stillType)
	}
	_ = pool.QueryRow(ctx, `SELECT user_type FROM iam.users WHERE id = $1::uuid`, externalUser.Profile.ID).Scan(&stillType)
	if stillType != UserTypeExternal {
		t.Fatalf("user_type external berubah setelah konflik: %s", stillType)
	}

	// Changing role_scope while assignees conflict is rejected with ErrConflict.
	if _, err := svc.UpdateRole(ctx, internalRole.ID, UpdateRoleRequest{
		Code: internalRole.Code, Name: internalRole.Name, DataScope: ScopeOutlet, RoleScope: RoleScopeExternal,
		PermissionIDs: []int{readPermID},
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("UpdateRole scope dengan assignee konflik error = %v, want ErrConflict", err)
	}
	if _, err := svc.UpdateRole(ctx, extRole.ID, UpdateRoleRequest{
		Code: extRole.Code, Name: extRole.Name, DataScope: ScopeOutlet, RoleScope: RoleScopeInternal,
		PermissionIDs: []int{readPermID},
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("UpdateRole EXTERNAL->INTERNAL dengan assignee eksternal error = %v, want ErrConflict", err)
	}
	if got, _ := svc.GetRole(ctx, internalRole.ID); got == nil || got.RoleScope != RoleScopeInternal {
		t.Fatalf("scope role internal berubah setelah konflik: %+v", got)
	}
	if got, _ := svc.GetRole(ctx, extRole.ID); got == nil || got.RoleScope != RoleScopeExternal {
		t.Fatalf("scope role eksternal berubah setelah konflik: %+v", got)
	}

	// Role list filter role_scope.
	extRoles, err := svc.ListRoles(ctx, RoleListFilter{RoleScope: RoleScopeExternal, Search: rolePrefix})
	if err != nil {
		t.Fatalf("ListRoles external: %v", err)
	}
	for _, r := range extRoles {
		if r.RoleScope != RoleScopeExternal {
			t.Fatalf("filter role_scope EXTERNAL mengembalikan %s", r.RoleScope)
		}
	}
	intRoles, err := svc.ListRoles(ctx, RoleListFilter{RoleScope: RoleScopeInternal, Search: rolePrefix})
	if err != nil {
		t.Fatalf("ListRoles internal: %v", err)
	}
	if len(intRoles) != 1 || intRoles[0].Code != internalRole.Code {
		t.Fatalf("filter role_scope INTERNAL tidak sesuai: %+v", intRoles)
	}
	extAll, err := svc.ListRoles(ctx, RoleListFilter{RoleScope: RoleScopeExternal})
	if err != nil {
		t.Fatalf("ListRoles external all: %v", err)
	}
	foundAuditor := false
	for _, r := range extAll {
		if r.Code == "EXTERNAL_AUDITOR" {
			foundAuditor = true
		}
		if r.RoleScope != RoleScopeExternal {
			t.Fatalf("role non-eksternal bocor di filter eksternal: %s", r.Code)
		}
	}
	if !foundAuditor {
		t.Fatal("EXTERNAL_AUDITOR harus muncul di filter role_scope=EXTERNAL")
	}
}

func TestIAMIntegration_AccessExpiryAndHTTPResponses(t *testing.T) {
	pool := openIAMTestPool(t)
	ctx := context.Background()
	svc := newIAMTestService(pool)
	e := newIAMTestEcho(svc)

	prefix := "iamit-exp-" + iamTestSuffix()
	t.Cleanup(func() { cleanupIAMTestPrefix(t, pool, prefix) })

	future := time.Now().UTC().Add(24 * time.Hour)
	created, err := svc.CreateUser(ctx, CreateUserRequest{
		UserType: UserTypeInternal, Username: prefix + ".a", Email: prefix + ".a@uji.local",
		Password: "Rahasia123!", FullName: "Pengguna Expiry Uji", IsActive: iapBoolPtr(true),
		MustChangePassword: iapBoolPtr(false), AccessExpiresAt: &future,
	}, "")
	if err != nil {
		t.Fatalf("CreateUser dengan expiry: %v", err)
	}
	if created.Profile.AccessExpiresAt == nil || !created.Profile.AccessExpiresAt.Equal(future.Truncate(time.Microsecond)) {
		t.Fatalf("access_expires_at tidak dikembalikan: %v", created.Profile.AccessExpiresAt)
	}
	loginItems, _, err := svc.ListUsers(ctx, UserListFilter{Search: prefix + ".a", Limit: 10})
	if err != nil || len(loginItems) != 1 || loginItems[0].AccessExpiresAt == nil {
		t.Fatalf("access_expires_at tidak ada di list user: %+v err=%v", loginItems, err)
	}

	// Login via HTTP succeeds and returns expiry profile + refresh cookie.
	recLogin, outLogin := doIAMJSON(t, e, http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"identifier": prefix + ".a", "password": "Rahasia123!",
	})
	if recLogin.Code != http.StatusOK {
		t.Fatalf("login user belum kedaluwarsa = %d body=%s", recLogin.Code, recLogin.Body.String())
	}
	var loginResp LoginResponse
	if b, _ := json.Marshal(outLogin["data"]); len(b) > 0 {
		if err := json.Unmarshal(b, &loginResp); err != nil {
			t.Fatalf("decode login response: %v", err)
		}
	}
	if loginResp.AccessToken == "" || loginResp.User.Profile.AccessExpiresAt == nil {
		t.Fatalf("login response tidak memuat token/expiry: %+v", loginResp)
	}
	var refreshCookie *http.Cookie
	for _, ck := range recLogin.Result().Cookies() {
		if ck.Name == RefreshCookieName {
			refreshCookie = ck
		}
	}
	if refreshCookie == nil || refreshCookie.Value == "" {
		t.Fatal("cookie refresh token tidak dipasang saat login")
	}

	// Refresh via HTTP succeeds before expiry.
	recRefresh, outRefresh := doIAMJSON(t, e, http.MethodPost, "/api/v1/auth/refresh", "", nil, refreshCookie)
	if recRefresh.Code != http.StatusOK {
		t.Fatalf("refresh sebelum expiry = %d body=%s", recRefresh.Code, recRefresh.Body.String())
	}
	var refreshed LoginResponse
	_ = json.Unmarshal(mustJSON(t, outRefresh["data"]), &refreshed)
	if refreshed.AccessToken == "" {
		t.Fatalf("refresh response tanpa access token: %s", recRefresh.Body.String())
	}
	var rotatedCookie *http.Cookie
	for _, ck := range recRefresh.Result().Cookies() {
		if ck.Name == RefreshCookieName {
			rotatedCookie = ck
		}
	}
	if rotatedCookie == nil || rotatedCookie.Value == "" {
		t.Fatal("cookie refresh baru tidak dipasang saat refresh")
	}

	// Force expiry in DB and verify login/refresh/Authenticate all reject with 401 ACCOUNT_EXPIRED.
	if _, err := pool.Exec(ctx, `UPDATE iam.users SET access_expires_at = NOW() - INTERVAL '1 minute' WHERE id = $1::uuid`, created.Profile.ID); err != nil {
		t.Fatalf("set expiry lampau: %v", err)
	}
	assertExpiredEnvelope := func(label string, rec *httptest.ResponseRecorder, out map[string]any) {
		t.Helper()
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s status = %d, want 401 body=%s", label, rec.Code, rec.Body.String())
		}
		data, _ := out["data"].(map[string]any)
		if data == nil || data["error_code"] != "ACCOUNT_EXPIRED" {
			t.Fatalf("%s data.error_code = %v, want ACCOUNT_EXPIRED body=%s", label, out["data"], rec.Body.String())
		}
		if msg, _ := out["message"].(string); msg != accountExpiredMessage {
			t.Fatalf("%s message = %q, want %q", label, msg, accountExpiredMessage)
		}
	}
	recMe, outMe := doIAMJSON(t, e, http.MethodGet, "/api/v1/auth/me", refreshed.AccessToken, nil)
	assertExpiredEnvelope("GET /auth/me akun kedaluwarsa", recMe, outMe)
	recLoginExp, outLoginExp := doIAMJSON(t, e, http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"identifier": prefix + ".a", "password": "Rahasia123!",
	})
	assertExpiredEnvelope("POST /auth/login akun kedaluwarsa", recLoginExp, outLoginExp)
	recRefreshExp, outRefreshExp := doIAMJSON(t, e, http.MethodPost, "/api/v1/auth/refresh", "", nil, rotatedCookie)
	assertExpiredEnvelope("POST /auth/refresh akun kedaluwarsa", recRefreshExp, outRefreshExp)

	// Service-level login/refresh also return ErrAccountExpired.
	if _, _, err := svc.Login(ctx, LoginRequest{Identifier: prefix + ".a", Password: "Rahasia123!"}, "", ""); !errors.Is(err, ErrAccountExpired) {
		t.Fatalf("svc.Login expired error = %v, want ErrAccountExpired", err)
	}
	if _, _, err := svc.Refresh(ctx, rotatedCookie.Value, "", ""); !errors.Is(err, ErrAccountExpired) {
		t.Fatalf("svc.Refresh expired error = %v, want ErrAccountExpired", err)
	}

	// Updating expiry to the past revokes all active sessions in the same tx.
	second, err := svc.CreateUser(ctx, CreateUserRequest{
		UserType: UserTypeInternal, Username: prefix + ".b", Email: prefix + ".b@uji.local",
		Password: "Rahasia123!", FullName: "Pengguna Rrevoke Expiry", IsActive: iapBoolPtr(true),
		MustChangePassword: iapBoolPtr(false),
	}, "")
	if err != nil {
		t.Fatalf("CreateUser kedua: %v", err)
	}
	if _, _, err := svc.Login(ctx, LoginRequest{Identifier: prefix + ".b", Password: "Rahasia123!"}, "", ""); err != nil {
		t.Fatalf("Login user kedua: %v", err)
	}
	past := time.Now().UTC().Add(-2 * time.Minute)
	updated, err := svc.UpdateUser(ctx, second.Profile.ID, UpdateUserRequest{
		UserType: UserTypeInternal, Email: second.Profile.Email, FullName: second.Profile.FullName,
		IsActive: iapBoolPtr(true), MustChangePassword: iapBoolPtr(false), AccessExpiresAt: &past,
	}, "")
	if err != nil {
		t.Fatalf("UpdateUser expiry lampau: %v", err)
	}
	if updated.Profile.AccessExpiresAt == nil || !updated.Profile.AccessExpiresAt.Before(time.Now()) {
		t.Fatalf("access_expires_at lampau tidak tersimpan: %v", updated.Profile.AccessExpiresAt)
	}
	var totalSessions, activeSessions int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE revoked_at IS NULL)
		FROM iam.user_sessions WHERE user_id = $1::uuid
	`, second.Profile.ID).Scan(&totalSessions, &activeSessions); err != nil {
		t.Fatalf("hitung sesi user kedua: %v", err)
	}
	if totalSessions == 0 || activeSessions != 0 {
		t.Fatalf("sesi harus dicabut saat expiry lampau: total=%d aktif=%d", totalSessions, activeSessions)
	}
	if _, _, err := svc.Login(ctx, LoginRequest{Identifier: prefix + ".b", Password: "Rahasia123!"}, "", ""); !errors.Is(err, ErrAccountExpired) {
		t.Fatalf("Login setelah update expiry lampau error = %v, want ErrAccountExpired", err)
	}

}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

func TestIAMIntegration_UserFiltersEmployeeEmailAndUsernameImmutable(t *testing.T) {
	pool := openIAMTestPool(t)
	ctx := context.Background()
	svc := newIAMTestService(pool)
	e := newIAMTestEcho(svc)

	prefix := "iamit-flt-" + iamTestSuffix()
	t.Cleanup(func() { cleanupIAMTestPrefix(t, pool, prefix) })
	empID := createIAMTestEmployee(t, pool, prefix, "FLT")
	workEmail := prefix + ".kerja@klinik.local"
	if _, err := pool.Exec(ctx, `UPDATE hr.employees SET email = $2 WHERE id = $1::uuid`, empID, workEmail); err != nil {
		t.Fatalf("set email kerja karyawan: %v", err)
	}

	linked, err := svc.CreateUser(ctx, CreateUserRequest{
		EmployeeID: &empID, UserType: UserTypeInternal, Username: prefix + ".linked",
		Email: prefix + ".linked@uji.local", Password: "Rahasia123!", FullName: "Karyawan Tautan Filter",
		IsActive: iapBoolPtr(true), MustChangePassword: iapBoolPtr(false),
	}, "")
	if err != nil {
		t.Fatalf("CreateUser linked: %v", err)
	}
	extActive, err := svc.CreateUser(ctx, CreateUserRequest{
		UserType: UserTypeExternal, ExternalPartyType: iapStrPtr("VENDOR"), Username: prefix + ".extok",
		Email: prefix + ".extok@uji.local", Password: "Rahasia123!", FullName: "Eksternal Aktif Filter",
		IsActive: iapBoolPtr(true),
	}, "")
	if err != nil {
		t.Fatalf("CreateUser external aktif: %v", err)
	}
	past := time.Now().UTC().Add(-24 * time.Hour)
	extExpired, err := svc.CreateUser(ctx, CreateUserRequest{
		UserType: UserTypeExternal, ExternalPartyType: iapStrPtr("COURIER"), Username: prefix + ".extexp",
		Email: prefix + ".extexp@uji.local", Password: "Rahasia123!", FullName: "Eksternal Kedaluwarsa Filter",
		IsActive: iapBoolPtr(true), AccessExpiresAt: &past,
	}, "")
	if err != nil {
		t.Fatalf("CreateUser external kedaluwarsa: %v", err)
	}
	inactive, err := svc.CreateUser(ctx, CreateUserRequest{
		UserType: UserTypeInternal, Username: prefix + ".off",
		Email: prefix + ".off@uji.local", Password: "Rahasia123!", FullName: "Internal Nonaktif Filter",
		IsActive: iapBoolPtr(false),
	}, "")
	if err != nil {
		t.Fatalf("CreateUser nonaktif: %v", err)
	}

	// Service filters: search, q alias handled by handler, link_status, is_active, expired, user_type.
	bySearch, _, err := svc.ListUsers(ctx, UserListFilter{Search: prefix + ".ext", Limit: 20})
	if err != nil {
		t.Fatalf("ListUsers search: %v", err)
	}
	if len(bySearch) != 2 {
		t.Fatalf("search prefix external harus 2, dapat %d: %+v", len(bySearch), bySearch)
	}
	linkedOnly := LinkStatusLinked
	linkedItems, _, err := svc.ListUsers(ctx, UserListFilter{Search: prefix, LinkStatus: linkedOnly, Limit: 20})
	if err != nil || len(linkedItems) != 1 || linkedItems[0].ID != linked.Profile.ID || linkedItems[0].LinkedEmployee == nil {
		t.Fatalf("filter LINKED tidak sesuai: %+v err=%v", linkedItems, err)
	}
	unlinkedItems, _, err := svc.ListUsers(ctx, UserListFilter{Search: prefix, LinkStatus: LinkStatusUnlinked, Limit: 20})
	if err != nil {
		t.Fatalf("ListUsers UNLINKED: %v", err)
	}
	for _, it := range unlinkedItems {
		if it.LinkedEmployee != nil {
			t.Fatalf("filter UNLINKED mengembalikan user tertaut: %+v", it)
		}
	}
	expiredTrue := true
	expItems, _, err := svc.ListUsers(ctx, UserListFilter{Search: prefix, Expired: &expiredTrue, Limit: 20})
	if err != nil || len(expItems) != 1 || expItems[0].ID != extExpired.Profile.ID {
		t.Fatalf("filter expired=true tidak sesuai: %+v err=%v", expItems, err)
	}
	expiredFalse := false
	nonexpItems, _, err := svc.ListUsers(ctx, UserListFilter{Search: prefix, Expired: &expiredFalse, Limit: 20})
	if err != nil {
		t.Fatalf("ListUsers expired=false: %v", err)
	}
	for _, it := range nonexpItems {
		if it.ID == extExpired.Profile.ID {
			t.Fatal("filter expired=false masih memuat akun kedaluwarsa")
		}
	}
	activeFalse := false
	inactiveItems, _, err := svc.ListUsers(ctx, UserListFilter{Search: prefix, IsActive: &activeFalse, Limit: 20})
	if err != nil || len(inactiveItems) != 1 || inactiveItems[0].ID != inactive.Profile.ID {
		t.Fatalf("filter is_active=false tidak sesuai: %+v err=%v", inactiveItems, err)
	}
	externalItems, _, err := svc.ListUsers(ctx, UserListFilter{Search: prefix, UserType: UserTypeExternal, Limit: 20})
	if err != nil || len(externalItems) != 2 {
		t.Fatalf("filter user_type=EXTERNAL harus 2, dapat %d err=%v", len(externalItems), err)
	}
	for _, it := range externalItems {
		if it.UserType != UserTypeExternal {
			t.Fatalf("filter EXTERNAL memuat tipe %s", it.UserType)
		}
	}
	_ = extActive

	// Issue a SUPER_ADMIN token for HTTP handler checks.
	var adminUsername string
	if err := pool.QueryRow(ctx, `
		SELECT u.username FROM iam.users u
		JOIN iam.user_roles ur ON ur.user_id = u.id
		JOIN iam.roles r ON r.id = ur.role_id
		WHERE r.code = 'SUPER_ADMIN' AND u.is_active = TRUE AND u.deleted_at IS NULL
		ORDER BY u.created_at LIMIT 1
	`).Scan(&adminUsername); err != nil {
		t.Fatalf("cari superadmin: %v", err)
	}
	adminTok, cleanAdmin := issueIAMTestToken(t, pool, adminUsername)
	defer cleanAdmin()

	// Handler supports both q and search plus filters.
	recQ, outQ := doIAMJSON(t, e, http.MethodGet, "/api/v1/iam/users?q="+prefix+"&user_type=EXTERNAL&expired=true", adminTok, nil)
	if recQ.Code != http.StatusOK {
		t.Fatalf("GET /iam/users q filter = %d body=%s", recQ.Code, recQ.Body.String())
	}
	var qItems []UserListItem
	decodeIAMData(t, outQ, &qItems)
	if len(qItems) != 1 || qItems[0].ID != extExpired.Profile.ID || qItems[0].AccessExpiresAt == nil {
		t.Fatalf("GET /iam/users q expired tidak sesuai: %+v", qItems)
	}
	recS, outS := doIAMJSON(t, e, http.MethodGet, "/api/v1/iam/users?search="+prefix+"&link_status=LINKED", adminTok, nil)
	if recS.Code != http.StatusOK {
		t.Fatalf("GET /iam/users search+link_status = %d body=%s", recS.Code, recS.Body.String())
	}
	var sItems []UserListItem
	decodeIAMData(t, outS, &sItems)
	if len(sItems) != 1 || sItems[0].ID != linked.Profile.ID {
		t.Fatalf("GET /iam/users search+LINKED tidak sesuai: %+v", sItems)
	}
	recQ2, outQ2 := doIAMJSON(t, e, http.MethodGet, "/api/v1/iam/users?q="+prefix+"&is_active=false", adminTok, nil)
	if recQ2.Code != http.StatusOK {
		t.Fatalf("GET /iam/users is_active=false = %d body=%s", recQ2.Code, recQ2.Body.String())
	}
	var inactiveQ []UserListItem
	decodeIAMData(t, outQ2, &inactiveQ)
	if len(inactiveQ) != 1 || inactiveQ[0].ID != inactive.Profile.ID {
		t.Fatalf("GET /iam/users is_active=false tidak sesuai: %+v", inactiveQ)
	}

	// PUT /iam/users/:id must ignore username changes.
	recPut, outPut := doIAMJSON(t, e, http.MethodPut, "/api/v1/iam/users/"+linked.Profile.ID, adminTok, map[string]any{
		"employee_id":          empID,
		"username":             prefix + ".hacked",
		"email":                linked.Profile.Email,
		"full_name":            "Nama Diperbarui Lewat HTTP",
		"user_type":            UserTypeInternal,
		"is_active":            true,
		"must_change_password": false,
	})
	if recPut.Code != http.StatusOK {
		t.Fatalf("PUT /iam/users/:id = %d body=%s", recPut.Code, recPut.Body.String())
	}
	var putDetail UserDetail
	decodeIAMData(t, outPut, &putDetail)
	if putDetail.Profile.Username != prefix+".linked" {
		t.Fatalf("username berubah lewat PUT: %q", putDetail.Profile.Username)
	}
	var dbUsername string
	if err := pool.QueryRow(ctx, `SELECT username FROM iam.users WHERE id = $1::uuid`, linked.Profile.ID).Scan(&dbUsername); err != nil || dbUsername != prefix+".linked" {
		t.Fatalf("username di DB berubah: %q err=%v", dbUsername, err)
	}

	// Employee search returns work email only and no sensitive PII keys.
	recEmp, outEmp := doIAMJSON(t, e, http.MethodGet, "/api/v1/iam/employees/search?q="+prefix, adminTok, nil)
	if recEmp.Code != http.StatusOK {
		t.Fatalf("GET /iam/employees/search = %d body=%s", recEmp.Code, recEmp.Body.String())
	}
	var empItems []EmployeeSearchItem
	decodeIAMData(t, outEmp, &empItems)
	foundEmp := false
	for _, item := range empItems {
		if item.EmployeeID == empID {
			foundEmp = true
			if item.Email != workEmail {
				t.Fatalf("email kerja karyawan = %q, want %q", item.Email, workEmail)
			}
			if item.LinkedUsername == nil || *item.LinkedUsername != prefix+".linked" {
				t.Fatalf("linked username tidak sesuai: %+v", item)
			}
		}
	}
	if !foundEmp {
		t.Fatalf("karyawan uji tidak ditemukan di employee search: %+v", empItems)
	}
	rawEmp := strings.ToLower(recEmp.Body.String())
	for _, forbidden := range []string{"nik", "npwp", "bpjs", "phone", "salary", "gaji", "bank_account", "nomor_hp"} {
		if strings.Contains(rawEmp, `"`+forbidden) || strings.Contains(rawEmp, forbidden+`"`) {
			t.Fatalf("employee search membocorkan field sensitif %q: %s", forbidden, recEmp.Body.String())
		}
	}
	if !strings.Contains(rawEmp, strings.ToLower(workEmail)) {
		t.Fatalf("employee search tidak memuat email kerja %q: %s", workEmail, recEmp.Body.String())
	}
	_ = linked
}

func decodeIAMData(t *testing.T, out map[string]any, dst any) {
	t.Helper()
	b, err := json.Marshal(out["data"])
	if err != nil {
		t.Fatalf("marshal data: %v", err)
	}
	if err := json.Unmarshal(b, dst); err != nil {
		t.Fatalf("unmarshal data: %v (raw=%s)", err, string(b))
	}
}

func issueIAMTestToken(t *testing.T, pool *pgxpool.Pool, username string) (string, func()) {
	t.Helper()
	ctx := context.Background()
	var userID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM iam.users WHERE username = $1 AND is_active = true AND deleted_at IS NULL`, username).Scan(&userID); err != nil {
		t.Fatalf("cari pengguna %s: %v", username, err)
	}
	var sessionID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO iam.user_sessions (user_id, refresh_token_hash, device_info, expires_at, last_used_at)
		VALUES ($1::uuid, $2, 'uji-iam-eksp', NOW() + INTERVAL '1 hour', NOW())
		RETURNING id::text`, userID, fmt.Sprintf("uji-iam-%d", time.Now().UnixNano())).Scan(&sessionID); err != nil {
		t.Fatalf("buat sesi uji %s: %v", username, err)
	}
	token, err := GenerateAccessToken("iam-integration-secret", time.Hour, userID, sessionID, username)
	if err != nil {
		t.Fatalf("buat token uji %s: %v", username, err)
	}
	return token, func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM iam.user_sessions WHERE id = $1::uuid`, sessionID)
	}
}
