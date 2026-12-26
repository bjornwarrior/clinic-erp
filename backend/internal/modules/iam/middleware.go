package iam

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/shared/response"
)

const authContextKey = "iam_auth_context"

// Middleware is an alias for Service so generated modules can depend on a small,
// stable contract (`*iam.Middleware`) while reusing Authenticate/RequirePermission.
type Middleware = Service

// GetAuthContext retrieves the authenticated context injected by Authenticate/RequirePermission.
func GetAuthContext(c echo.Context) (*AuthContext, bool) {
	raw := c.Get(authContextKey)
	if raw == nil {
		return nil, false
	}
	ctx, ok := raw.(*AuthContext)
	return ctx, ok
}

// Authenticate validates the Bearer JWT, checks instant revocation and idle timeout
// against iam.user_sessions, and parses the optional X-Outlet-ID header into AuthContext.
func (s *Service) Authenticate(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		authHeader := strings.TrimSpace(c.Request().Header.Get(echo.HeaderAuthorization))
		if authHeader == "" || !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
			return response.Error(c, http.StatusUnauthorized, "Token otentikasi Bearer diperlukan", "missing_bearer_token")
		}

		rawToken := strings.TrimSpace(authHeader[7:])
		claims, err := ParseAccessToken(s.cfg.JWTSecret, rawToken)
		if err != nil {
			return response.Error(c, http.StatusUnauthorized, "Access token tidak valid atau kedaluwarsa", "invalid_access_token")
		}

		expired, err := s.repo.IsAccountExpired(c.Request().Context(), claims.Subject)
		if err != nil {
			return response.Error(c, http.StatusInternalServerError, "Gagal memeriksa masa berlaku akun", "account_expiry_check_failed")
		}
		if expired {
			return response.ErrorWithData(
				c,
				http.StatusUnauthorized,
				accountExpiredMessage,
				map[string]string{"error_code": "ACCOUNT_EXPIRED"},
				"ACCOUNT_EXPIRED",
			)
		}

		isSessionValid, err := s.repo.IsSessionActive(
			c.Request().Context(),
			claims.SID,
			claims.Subject,
			s.cfg.SessionIdleTimeoutHours,
		)
		if err != nil || !isSessionValid {
			return response.ErrorWithData(
				c,
				http.StatusUnauthorized,
				"Sesi login sudah dicabut atau tidak aktif",
				map[string]string{"error_code": "SESSION_REVOKED"},
				"SESSION_REVOKED",
			)
		}

		var outletID *int
		rawOutlet := strings.TrimSpace(c.Request().Header.Get(HeaderOutletID))
		if rawOutlet != "" {
			parsedID, convErr := strconv.Atoi(rawOutlet)
			if convErr != nil || parsedID <= 0 {
				return response.Error(c, http.StatusBadRequest, "Header X-Outlet-ID harus berupa angka ID cabang yang valid", "invalid_outlet_header")
			}
			outletID = &parsedID
		}

		c.Set(authContextKey, &AuthContext{
			UserID:    claims.Subject,
			SessionID: claims.SID,
			Username:  claims.Username,
			OutletID:  outletID,
		})

		return next(c)
	}
}

// HasPermission reports whether the user holds permCode under a global role or a
// role scoped to the active outlet. It is used by read endpoints that enrich
// their payload only for authorized roles (for example lineage journal summaries).
func (s *Service) HasPermission(ctx context.Context, userID string, outletID *int, permCode string) (bool, error) {
	var allowed bool
	err := s.db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM iam.user_roles ur
			JOIN iam.roles r ON r.id = ur.role_id
			JOIN iam.role_permissions rp ON rp.role_id = r.id
			JOIN iam.permissions p ON p.id = rp.permission_id
			WHERE ur.user_id = $1::uuid
			  AND r.is_active = true
			  AND p.code = $2
			  AND (r.role_scope = 'INTERNAL' OR p.action = 'read')
			  AND (
				ur.outlet_id IS NULL
				OR ($3::int IS NOT NULL AND ur.outlet_id = $3::int)
			  )
		)
	`, userID, permCode, outletID).Scan(&allowed)
	if err != nil {
		return false, fmt.Errorf("periksa izin pengguna: %w", err)
	}
	return allowed, nil
}

// RequirePermission verifies the user possesses permCode under either an HQ/global role
// (outlet_id IS NULL) or a role assigned to the active X-Outlet-ID, and injects EffectiveScope.
func (s *Service) RequirePermission(permCode string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			authCtx, ok := GetAuthContext(c)
			if !ok {
				return response.Error(c, http.StatusUnauthorized, "Konteks otentikasi tidak ditemukan", "unauthenticated")
			}

			rows, err := s.db.Query(c.Request().Context(), `
				SELECT DISTINCT r.data_scope
				FROM iam.user_roles ur
				JOIN iam.roles r ON r.id = ur.role_id
				JOIN iam.role_permissions rp ON rp.role_id = r.id
				JOIN iam.permissions p ON p.id = rp.permission_id
				WHERE ur.user_id = $1::uuid
				  AND r.is_active = true
				  AND p.code = $2
				  AND (r.role_scope = 'INTERNAL' OR p.action = 'read')
				  AND (
					ur.outlet_id IS NULL
					OR ($3::int IS NOT NULL AND ur.outlet_id = $3::int)
				  )
			`, authCtx.UserID, permCode, authCtx.OutletID)
			if err != nil {
				return response.Error(c, http.StatusInternalServerError, "Gagal memeriksa otorisasi pengguna", "authz_check_failed")
			}
			defer rows.Close()

			var scopes []string
			for rows.Next() {
				var sc string
				if scanErr := rows.Scan(&sc); scanErr == nil {
					scopes = append(scopes, sc)
				}
			}
			if rows.Err() != nil {
				return response.Error(c, http.StatusInternalServerError, "Gagal membaca cakupan otorisasi pengguna", "authz_scan_failed")
			}

			if len(scopes) == 0 {
				return response.Error(c, http.StatusForbidden, "Anda tidak memiliki izin '"+permCode+"' pada konteks cabang ini", "forbidden")
			}

			authCtx.EffectiveScope = resolveHighestScope(scopes)
			c.Set(authContextKey, authCtx)
			return next(c)
		}
	}
}

// RequireAnyPermission allows the request when the user holds at least one of
// the supplied permission codes under the active branch context.
func (s *Service) RequireAnyPermission(permCodes ...string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			authCtx, ok := GetAuthContext(c)
			if !ok {
				return response.Error(c, http.StatusUnauthorized, "Konteks otentikasi tidak ditemukan", "unauthenticated")
			}
			rows, err := s.db.Query(c.Request().Context(), `
				SELECT DISTINCT r.data_scope
				FROM iam.user_roles ur
				JOIN iam.roles r ON r.id = ur.role_id
				JOIN iam.role_permissions rp ON rp.role_id = r.id
				JOIN iam.permissions p ON p.id = rp.permission_id
				WHERE ur.user_id = $1::uuid
				  AND r.is_active = true
				  AND p.code = ANY($2::text[])
				  AND (r.role_scope = 'INTERNAL' OR p.action = 'read')
				  AND (
					ur.outlet_id IS NULL
					OR ($3::int IS NOT NULL AND ur.outlet_id = $3::int)
				  )
			`, authCtx.UserID, permCodes, authCtx.OutletID)
			if err != nil {
				return response.Error(c, http.StatusInternalServerError, "Gagal memeriksa otorisasi pengguna", "authz_check_failed")
			}
			defer rows.Close()

			var scopes []string
			for rows.Next() {
				var sc string
				if scanErr := rows.Scan(&sc); scanErr == nil {
					scopes = append(scopes, sc)
				}
			}
			if rows.Err() != nil {
				return response.Error(c, http.StatusInternalServerError, "Gagal membaca cakupan otorisasi pengguna", "authz_scan_failed")
			}
			if len(scopes) == 0 {
				return response.Error(c, http.StatusForbidden, "Anda tidak memiliki izin yang diperlukan pada konteks cabang ini", "forbidden")
			}
			authCtx.EffectiveScope = resolveHighestScope(scopes)
			c.Set(authContextKey, authCtx)
			return next(c)
		}
	}
}

func resolveHighestScope(scopes []string) string {
	best := ScopeSelf
	for _, sc := range scopes {
		switch sc {
		case ScopeGlobal:
			return ScopeGlobal
		case ScopeOutlet:
			best = ScopeOutlet
		}
	}
	return best
}
