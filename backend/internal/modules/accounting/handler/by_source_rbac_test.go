package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/config"
	accountinghandler "github.com/username/project-erp/backend/internal/modules/accounting/handler"
	"github.com/username/project-erp/backend/internal/modules/iam"
)

func openHandlerTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Fatal("TEST_DATABASE_URL / DATABASE_URL wajib di-set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("koneksi database: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("database tidak tersedia: %v", err)
	}
	return pool
}

func issueTestToken(t *testing.T, pool *pgxpool.Pool, roleCode string) (string, func()) {
	t.Helper()
	ctx := context.Background()
	secret := "integration-test-secret-accounting-rbac"
	var userID, username string
	ephemeralUser := ""
	err := pool.QueryRow(ctx, `
		SELECT u.id::text, u.username
		FROM iam.users u
		JOIN iam.user_roles ur ON ur.user_id = u.id
		JOIN iam.roles r ON r.id = ur.role_id
		WHERE r.code = $1 AND r.is_active = true AND u.is_active = true AND u.deleted_at IS NULL
		ORDER BY u.created_at
		LIMIT 1`, roleCode).Scan(&userID, &username)
	if errors.Is(err, pgx.ErrNoRows) {
		username = "rbac.uji." + uuid.NewString()[:8]
		if err := pool.QueryRow(ctx, `
			INSERT INTO iam.users (username, email, password_hash, full_name, is_active, must_change_password)
			VALUES ($1, $2, 'x', 'Penguji RBAC', true, false)
			RETURNING id::text`, username, username+"@uji.local").Scan(&userID); err != nil {
			t.Fatalf("buat pengguna uji role %s: %v", roleCode, err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO iam.user_roles (user_id, role_id)
			SELECT $1::uuid, r.id FROM iam.roles r WHERE r.code = $2`, userID, roleCode); err != nil {
			_, _ = pool.Exec(ctx, `DELETE FROM iam.users WHERE id = $1::uuid`, userID)
			t.Fatalf("pasang role %s pada pengguna uji: %v", roleCode, err)
		}
		ephemeralUser = userID
	} else if err != nil {
		t.Fatalf("cari pengguna role %s: %v", roleCode, err)
	}
	var sessionID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO iam.user_sessions (user_id, refresh_token_hash, device_info, expires_at, last_used_at)
		VALUES ($1::uuid, $2, 'uji-rbac-akuntansi', NOW() + INTERVAL '1 hour', NOW())
		RETURNING id::text`, userID, uuid.NewString()).Scan(&sessionID); err != nil {
		t.Fatalf("buat sesi uji: %v", err)
	}
	token, err := iam.GenerateAccessToken(secret, time.Hour, userID, sessionID, username)
	if err != nil {
		t.Fatalf("buat token uji: %v", err)
	}
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM iam.user_sessions WHERE id = $1::uuid`, sessionID)
		if ephemeralUser != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM iam.users WHERE id = $1::uuid`, ephemeralUser)
		}
	}
	return token, cleanup
}

func newAccountingTestServer(pool *pgxpool.Pool) (*echo.Echo, string) {
	secret := "integration-test-secret-accounting-rbac"
	cfg := &config.Config{
		JWTSecret:               secret,
		SessionIdleTimeoutHours: 12,
		RateLimitAuthRPM:        1000,
	}
	mw := iam.NewService(pool, cfg)
	e := echo.New()
	v1 := e.Group("/api/v1")
	accountinghandler.RegisterRoutes(v1, pool, mw)
	return e, secret
}

func TestAccountingBySourceRBAC(t *testing.T) {
	pool := openHandlerTestPool(t)
	e, _ := newAccountingTestServer(pool)
	target := "/api/v1/accounting/journals/by-source?source_document_type=TEST_DOC&source_document_id=" + uuid.NewString()

	t.Run("role operasional ditolak 403", func(t *testing.T) {
		token, cleanup := issueTestToken(t, pool, "INVENTORY_MGR")
		defer cleanup()
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+token)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("INVENTORY_MGR harus 403, dapat %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("role procurement ditolak 403", func(t *testing.T) {
		token, cleanup := issueTestToken(t, pool, "PROCUREMENT_MGR")
		defer cleanup()
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+token)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("PROCUREMENT_MGR harus 403, dapat %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("finance dan super admin diizinkan", func(t *testing.T) {
		for _, role := range []string{"FINANCE_MGR", "SUPER_ADMIN"} {
			token, cleanup := issueTestToken(t, pool, role)
			req := httptest.NewRequest(http.MethodGet, target, nil)
			req.Header.Set(echo.HeaderAuthorization, "Bearer "+token)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			cleanup()
			if rec.Code != http.StatusOK {
				t.Fatalf("%s harus 200, dapat %d: %s", role, rec.Code, rec.Body.String())
			}
			var payload map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
				t.Fatalf("respons %s bukan JSON valid: %v", role, err)
			}
			data, _ := payload["data"].([]any)
			if len(data) != 0 {
				t.Fatalf("respons %s harus array kosong untuk dokumen uji, dapat %d", role, len(data))
			}
		}
	})
}
