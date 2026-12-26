package iam

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/config"
	hrdomain "github.com/username/project-erp/backend/internal/modules/hr/domain"
	hrrepo "github.com/username/project-erp/backend/internal/modules/hr/repository"
)

func openIAMTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL/DATABASE_URL not set")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Skipf("database unavailable: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func iapBoolPtr(v bool) *bool    { return &v }
func iapStrPtr(v string) *string { return &v }

func iamTestSuffix() string {
	s := fmt.Sprintf("%d", time.Now().UnixNano()%1_000_000_000)
	return s
}

func createIAMTestEmployee(t *testing.T, pool *pgxpool.Pool, prefix, label string) string {
	t.Helper()
	ctx := context.Background()
	var companyID, outletID int
	if err := pool.QueryRow(ctx, `
		SELECT o.company_id, o.id FROM master.outlets o WHERE o.is_active = TRUE ORDER BY o.id LIMIT 1
	`).Scan(&companyID, &outletID); err != nil {
		t.Fatalf("resolve test company/outlet: %v", err)
	}
	var id string
	if err := pool.QueryRow(ctx, `
		INSERT INTO hr.employees (employee_number, company_id, home_outlet_id, full_name, is_active, employment_status)
		VALUES ($1, $2, $3, $4, TRUE, 'ACTIVE')
		RETURNING id::text
	`, prefix+"-"+label, companyID, outletID, "Karyawan Uji "+label+" "+prefix).Scan(&id); err != nil {
		t.Fatalf("create test employee %s: %v", label, err)
	}
	return id
}

func cleanupIAMTestPrefix(t *testing.T, pool *pgxpool.Pool, prefix string) {
	t.Helper()
	ctx := context.Background()
	_, _ = pool.Exec(ctx, `DELETE FROM hr.employee_terminations WHERE employee_id IN (SELECT id FROM hr.employees WHERE employee_number LIKE $1)`, prefix+"%")
	_, _ = pool.Exec(ctx, `DELETE FROM iam.user_sessions WHERE user_id IN (SELECT id FROM iam.users WHERE username LIKE $1)`, prefix+"%")
	_, _ = pool.Exec(ctx, `DELETE FROM iam.user_roles WHERE user_id IN (SELECT id FROM iam.users WHERE username LIKE $1)`, prefix+"%")
	_, _ = pool.Exec(ctx, `UPDATE hr.employees SET user_id = NULL WHERE employee_number LIKE $1`, prefix+"%")
	_, _ = pool.Exec(ctx, `DELETE FROM hr.employees WHERE employee_number LIKE $1`, prefix+"%")
	_, _ = pool.Exec(ctx, `DELETE FROM iam.users WHERE username LIKE $1`, prefix+"%")
}

func newIAMTestService(pool *pgxpool.Pool) *Service {
	return NewService(pool, &config.Config{
		JWTSecret:               "iam-integration-secret",
		JWTAccessTTL:            time.Hour,
		JWTRefreshTTL:           24 * time.Hour,
		SessionIdleTimeoutHours: 12,
		RateLimitAuthRPM:        1000,
	})
}

func TestIAMIntegration_AccountTypeEmployeeLinkAtomicLifecycle(t *testing.T) {
	pool := openIAMTestPool(t)
	ctx := context.Background()
	svc := newIAMTestService(pool)

	prefix := "iamit-link-" + iamTestSuffix()
	t.Cleanup(func() { cleanupIAMTestPrefix(t, pool, prefix) })
	empA := createIAMTestEmployee(t, pool, prefix, "A")
	empB := createIAMTestEmployee(t, pool, prefix, "B")

	empID := empA
	created, err := svc.CreateUser(ctx, CreateUserRequest{
		EmployeeID:         &empID,
		UserType:           UserTypeInternal,
		Username:           prefix + ".u",
		Email:              prefix + ".u@uji.local",
		Password:           "Rahasia123!",
		FullName:           "Pengguna Uji Tautan",
		IsActive:           iapBoolPtr(true),
		MustChangePassword: iapBoolPtr(false),
	}, "")
	if err != nil {
		t.Fatalf("CreateUser linked: %v", err)
	}
	userID := created.Profile.ID
	if created.Profile.UserType != UserTypeInternal {
		t.Fatalf("user_type = %q, want INTERNAL", created.Profile.UserType)
	}
	if created.LinkedEmployee == nil || created.LinkedEmployee.ID != empA {
		t.Fatalf("linked employee = %+v, want %s", created.LinkedEmployee, empA)
	}
	var linkedA, linkedB *string
	_ = pool.QueryRow(ctx, `SELECT user_id::text FROM hr.employees WHERE id=$1::uuid`, empA).Scan(&linkedA)
	_ = pool.QueryRow(ctx, `SELECT user_id::text FROM hr.employees WHERE id=$1::uuid`, empB).Scan(&linkedB)
	if linkedA == nil || *linkedA != userID || linkedB != nil {
		t.Fatalf("after create link: A=%v B=%v user=%s", linkedA, linkedB, userID)
	}
	var legacyEmployeeID *int
	_ = pool.QueryRow(ctx, `SELECT employee_id FROM iam.users WHERE id=$1::uuid`, userID).Scan(&legacyEmployeeID)
	if legacyEmployeeID != nil {
		t.Fatalf("legacy iam.users.employee_id must stay NULL, got %v", *legacyEmployeeID)
	}

	// Move the 1:1 link from employee A to employee B in one transaction.
	newEmpID := empB
	moved, err := svc.UpdateUser(ctx, userID, UpdateUserRequest{
		EmployeeID:         &newEmpID,
		UserType:           UserTypeInternal,
		Email:              prefix + ".u@uji.local",
		FullName:           "Pengguna Uji Tautan",
		IsActive:           iapBoolPtr(true),
		MustChangePassword: iapBoolPtr(false),
	}, "")
	if err != nil {
		t.Fatalf("UpdateUser move link: %v", err)
	}
	if moved.LinkedEmployee == nil || moved.LinkedEmployee.ID != empB {
		t.Fatalf("linked employee after move = %+v, want %s", moved.LinkedEmployee, empB)
	}
	_ = pool.QueryRow(ctx, `SELECT user_id::text FROM hr.employees WHERE id=$1::uuid`, empA).Scan(&linkedA)
	_ = pool.QueryRow(ctx, `SELECT user_id::text FROM hr.employees WHERE id=$1::uuid`, empB).Scan(&linkedB)
	if linkedA != nil || linkedB == nil || *linkedB != userID {
		t.Fatalf("after move: A=%v B=%v user=%s", linkedA, linkedB, userID)
	}

	// Conflict: another user cannot claim an employee already linked to userID.
	conflictEmp := empB
	_, err = svc.CreateUser(ctx, CreateUserRequest{
		EmployeeID: &conflictEmp,
		UserType:   UserTypeInternal,
		Username:   prefix + ".v",
		Email:      prefix + ".v@uji.local",
		Password:   "Rahasia123!",
		FullName:   "Pengguna Uji Konflik",
	}, "")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("CreateUser conflict error = %v, want ErrConflict", err)
	}
	var conflictCount int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM iam.users WHERE username=$1`, prefix+".v").Scan(&conflictCount)
	if conflictCount != 0 {
		t.Fatalf("conflicting user must roll back, count=%d", conflictCount)
	}

	// Detach: clearing employee_id releases the employee row.
	detached, err := svc.UpdateUser(ctx, userID, UpdateUserRequest{
		EmployeeID:         nil,
		UserType:           UserTypeInternal,
		Email:              prefix + ".u@uji.local",
		FullName:           "Pengguna Uji Tautan",
		IsActive:           iapBoolPtr(true),
		MustChangePassword: iapBoolPtr(false),
	}, "")
	if err != nil {
		t.Fatalf("UpdateUser detach: %v", err)
	}
	if detached.LinkedEmployee != nil {
		t.Fatalf("linked employee after detach = %+v, want nil", detached.LinkedEmployee)
	}
	_ = pool.QueryRow(ctx, `SELECT user_id::text FROM hr.employees WHERE id=$1::uuid`, empB).Scan(&linkedB)
	if linkedB != nil {
		t.Fatalf("employee B must be detached, got %v", linkedB)
	}

	// Filters & employee search: linked employee NIP searchable, unlinked filter.
	searchItems, _, err := svc.SearchEmployees(ctx, EmployeeSearchFilter{Query: prefix + "-A", UnlinkedOnly: true, Limit: 15})
	if err != nil {
		t.Fatalf("SearchEmployees: %v", err)
	}
	foundA := false
	for _, item := range searchItems {
		if item.EmployeeID == empA {
			foundA = true
		}
	}
	if !foundA {
		t.Fatalf("employee A should be found as unlinked after detach/never linked: %+v", searchItems)
	}
}

func TestIAMIntegration_ExternalAccountRules(t *testing.T) {
	pool := openIAMTestPool(t)
	ctx := context.Background()
	svc := newIAMTestService(pool)

	prefix := "iamit-ext-" + iamTestSuffix()
	t.Cleanup(func() { cleanupIAMTestPrefix(t, pool, prefix) })
	empID := createIAMTestEmployee(t, pool, prefix, "EXT")

	// EXTERNAL must reject employee link.
	badEmpID := empID
	_, err := svc.CreateUser(ctx, CreateUserRequest{
		EmployeeID:        &badEmpID,
		UserType:          UserTypeExternal,
		ExternalPartyType: iapStrPtr("VENDOR"),
		Username:          prefix + ".badext",
		Email:             prefix + ".badext@uji.local",
		Password:          "Rahasia123!",
		FullName:          "Eksternal Salah",
	}, "")
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("EXTERNAL with employee error = %v, want ErrValidation", err)
	}

	// EXTERNAL must reject internal roles (HR_MGR has HR permission).
	var hrRoleID int
	if err := pool.QueryRow(ctx, `SELECT id FROM iam.roles WHERE code='HR_MGR' LIMIT 1`).Scan(&hrRoleID); err != nil {
		t.Fatalf("find HR_MGR role: %v", err)
	}
	_, err = svc.CreateUser(ctx, CreateUserRequest{
		UserType:          UserTypeExternal,
		ExternalPartyType: iapStrPtr("AUDITOR"),
		Username:          prefix + ".extrole",
		Email:             prefix + ".extrole@uji.local",
		Password:          "Rahasia123!",
		FullName:          "Eksternal Role Internal",
		Roles:             []UserRoleInput{{RoleID: hrRoleID}},
	}, "")
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("EXTERNAL internal role error = %v, want ErrValidation", err)
	}
	var countExtRole int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM iam.users WHERE username=$1`, prefix+".extrole").Scan(&countExtRole)
	if countExtRole != 0 {
		t.Fatalf("invalid EXTERNAL role create must roll back, count=%d", countExtRole)
	}

	// Valid EXTERNAL without internal role.
	createdExt, err := svc.CreateUser(ctx, CreateUserRequest{
		UserType:          UserTypeExternal,
		ExternalPartyType: iapStrPtr("VENDOR"),
		ExternalPartyRef:  iapStrPtr("VND-001"),
		Username:          prefix + ".ext",
		Email:             prefix + ".ext@uji.local",
		Password:          "Rahasia123!",
		FullName:          "Mitra Vendor Uji",
		IsActive:          iapBoolPtr(true),
	}, "")
	if err != nil {
		t.Fatalf("CreateUser EXTERNAL valid: %v", err)
	}
	if createdExt.Profile.UserType != UserTypeExternal || createdExt.LinkedEmployee != nil ||
		createdExt.Profile.ExternalPartyType == nil || *createdExt.Profile.ExternalPartyType != "VENDOR" ||
		createdExt.Profile.ExternalPartyRef == nil || *createdExt.Profile.ExternalPartyRef != "VND-001" {
		t.Fatalf("unexpected EXTERNAL profile: %+v", createdExt.Profile)
	}

	// INTERNAL cannot carry external party fields.
	_, err = svc.CreateUser(ctx, CreateUserRequest{
		UserType:          UserTypeInternal,
		ExternalPartyType: iapStrPtr("VENDOR"),
		Username:          prefix + ".badinternal",
		Email:             prefix + ".badinternal@uji.local",
		Password:          "Rahasia123!",
		FullName:          "Internal Salah",
	}, "")
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("INTERNAL with external fields error = %v, want ErrValidation", err)
	}

	// LinkedIn INTERNAL -> EXTERNAL must be rejected 409 while still linked.
	empPtr := empID
	internalUsr, err := svc.CreateUser(ctx, CreateUserRequest{
		EmployeeID: &empPtr,
		UserType:   UserTypeInternal,
		Username:   prefix + ".int",
		Email:      prefix + ".int@uji.local",
		Password:   "Rahasia123!",
		FullName:   "Internal Tautan",
		IsActive:   iapBoolPtr(true),
	}, "")
	if err != nil {
		t.Fatalf("CreateUser INTERNAL linked: %v", err)
	}
	_, err = svc.UpdateUser(ctx, internalUsr.Profile.ID, UpdateUserRequest{
		UserType:          UserTypeExternal,
		ExternalPartyType: iapStrPtr("COURIER"),
		Email:             prefix + ".int@uji.local",
		FullName:          "Internal Tautan",
		IsActive:          iapBoolPtr(true),
	}, "")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("INTERNAL -> EXTERNAL linked error = %v, want ErrConflict", err)
	}
	var stillInternal string
	var stillLinked *string
	_ = pool.QueryRow(ctx, `SELECT user_type FROM iam.users WHERE id=$1::uuid`, internalUsr.Profile.ID).Scan(&stillInternal)
	_ = pool.QueryRow(ctx, `SELECT user_id::text FROM hr.employees WHERE id=$1::uuid`, empID).Scan(&stillLinked)
	if stillInternal != UserTypeInternal || stillLinked == nil || *stillLinked != internalUsr.Profile.ID {
		t.Fatalf("link/type must remain unchanged after rejected conversion: type=%s linked=%v", stillInternal, stillLinked)
	}

	// Detach first while still INTERNAL, then convert to EXTERNAL succeeds.
	if _, err := svc.UpdateUser(ctx, internalUsr.Profile.ID, UpdateUserRequest{
		EmployeeID: nil,
		UserType:   UserTypeInternal,
		Email:      prefix + ".int@uji.local",
		FullName:   "Internal Tautan",
		IsActive:   iapBoolPtr(true),
	}, ""); err != nil {
		t.Fatalf("detach linked INTERNAL user: %v", err)
	}
	updatedExt, err := svc.UpdateUser(ctx, internalUsr.Profile.ID, UpdateUserRequest{
		EmployeeID:        nil,
		UserType:          UserTypeExternal,
		ExternalPartyType: iapStrPtr("COURIER"),
		Email:             prefix + ".int@uji.local",
		FullName:          "Internal Tautan",
		IsActive:          iapBoolPtr(true),
	}, "")
	if err != nil {
		t.Fatalf("convert detached user to EXTERNAL: %v", err)
	}
	if updatedExt.Profile.UserType != UserTypeExternal || updatedExt.LinkedEmployee != nil {
		t.Fatalf("unexpected converted profile: %+v", updatedExt.Profile)
	}
	_ = pool.QueryRow(ctx, `SELECT user_id::text FROM hr.employees WHERE id=$1::uuid`, empID).Scan(&stillLinked)
	if stillLinked != nil {
		t.Fatalf("employee link must be cleared after detach, got %v", stillLinked)
	}
}

func TestIAMIntegration_UserListFiltersAndOffboardingDisablesLinkedAccount(t *testing.T) {
	pool := openIAMTestPool(t)
	ctx := context.Background()
	svc := newIAMTestService(pool)

	prefix := "iamit-ops-" + iamTestSuffix()
	t.Cleanup(func() { cleanupIAMTestPrefix(t, pool, prefix) })
	empID := createIAMTestEmployee(t, pool, prefix, "OFF")
	empPtr := empID
	created, err := svc.CreateUser(ctx, CreateUserRequest{
		EmployeeID: &empPtr,
		UserType:   UserTypeInternal,
		Username:   prefix + ".off",
		Email:      prefix + ".off@uji.local",
		Password:   "Rahasia123!",
		FullName:   "Karyawan Offboarding Uji",
		IsActive:   iapBoolPtr(true),
	}, "")
	if err != nil {
		t.Fatalf("CreateUser linked for offboarding: %v", err)
	}
	userID := created.Profile.ID

	// User list filter LINKED + q by linked employee NIP.
	linkedOnly := LinkStatusLinked
	items, meta, err := svc.ListUsers(ctx, UserListFilter{Search: prefix + "-OFF", LinkStatus: linkedOnly, Limit: 15})
	if err != nil {
		t.Fatalf("ListUsers filter: %v", err)
	}
	if meta.TotalItems < 1 || len(items) == 0 || items[0].LinkedEmployee == nil || items[0].LinkedEmployee.EmployeeNumber != prefix+"-OFF" {
		t.Fatalf("ListUsers by linked employee NIP failed: meta=%+v items=%+v", meta, items)
	}
	extType := UserTypeExternal
	extItems, extMeta, err := svc.ListUsers(ctx, UserListFilter{UserType: extType, Limit: 15})
	if err != nil {
		t.Fatalf("ListUsers external filter: %v", err)
	}
	for _, item := range extItems {
		if item.UserType != UserTypeExternal {
			t.Fatalf("external filter returned %s", item.UserType)
		}
	}
	_ = extMeta

	// Insert an active session row then offboard via HR repository, asserting atomic deactivation.
	if _, err := pool.Exec(ctx, `
		INSERT INTO iam.user_sessions (user_id, refresh_token_hash, expires_at)
		VALUES ($1::uuid, $2, NOW() + INTERVAL '1 day')
	`, userID, "iamit-offboard-"+prefix); err != nil {
		t.Fatalf("insert test session: %v", err)
	}
	var reasonID int
	if err := pool.QueryRow(ctx, `SELECT id FROM hr.termination_reasons WHERE is_active = TRUE ORDER BY id LIMIT 1`).Scan(&reasonID); err != nil {
		t.Fatalf("find termination reason: %v", err)
	}
	today := time.Now().Format("2006-01-02")
	hr := hrrepo.NewEmployeeRepository(pool)
	if _, err := hr.UpsertTermination(ctx, nil, empID, hrdomain.UpsertTerminationRequest{
		TerminationReasonID: reasonID,
		TerminationDate:     today,
		LastWorkingDate:     today,
		SeveranceAmount:     decimal.Zero,
		ExitClearanceStatus: "CLEARED",
	}); err != nil {
		t.Fatalf("UpsertTermination CLEARED: %v", err)
	}
	var userActive, empActive bool
	var revokedCount int
	if err := pool.QueryRow(ctx, `SELECT is_active FROM iam.users WHERE id=$1::uuid`, userID).Scan(&userActive); err != nil {
		t.Fatalf("read user active: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT is_active FROM hr.employees WHERE id=$1::uuid`, empID).Scan(&empActive); err != nil {
		t.Fatalf("read employee active: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM iam.user_sessions WHERE user_id=$1::uuid AND revoked_at IS NOT NULL`, userID).Scan(&revokedCount); err != nil {
		t.Fatalf("read revoked sessions: %v", err)
	}
	if userActive || empActive || revokedCount < 1 {
		t.Fatalf("offboarding must deactivate employee+user and revoke sessions: userActive=%v empActive=%v revoked=%d", userActive, empActive, revokedCount)
	}
}
