package iam

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"github.com/username/project-erp/backend/internal/shared/response"
	"golang.org/x/time/rate"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// NewAuthRateLimiter creates a strict per-IP rate limiter for sensitive authentication
// endpoints (login & refresh) to mitigate brute-force and bcrypt CPU exhaustion attacks.
func NewAuthRateLimiter(rpm int) echo.MiddlewareFunc {
	if rpm <= 0 {
		rpm = 5
	}
	return middleware.RateLimiterWithConfig(middleware.RateLimiterConfig{
		Store: middleware.NewRateLimiterMemoryStoreWithConfig(middleware.RateLimiterMemoryStoreConfig{
			Rate:      rate.Every(time.Minute / time.Duration(rpm)),
			Burst:     rpm,
			ExpiresIn: 3 * time.Minute,
		}),
		IdentifierExtractor: func(c echo.Context) (string, error) {
			return c.RealIP(), nil
		},
		ErrorHandler: func(c echo.Context, err error) error {
			return response.ErrorWithData(
				c,
				http.StatusForbidden,
				"Gagal mengidentifikasi alamat IP klien",
				map[string]string{"error_code": "AUTH_RATE_LIMIT_IDENTIFIER_ERROR"},
				"AUTH_RATE_LIMIT_IDENTIFIER_ERROR",
			)
		},
		DenyHandler: func(c echo.Context, identifier string, err error) error {
			return response.ErrorWithData(
				c,
				http.StatusTooManyRequests,
				"Terlalu banyak percobaan autentikasi. Silakan coba lagi dalam 1 menit.",
				map[string]string{"error_code": "AUTH_RATE_LIMIT_EXCEEDED"},
				"AUTH_RATE_LIMIT_EXCEEDED",
			)
		},
	})
}

func (h *Handler) Login(c echo.Context) error {
	var req LoginRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format request login tidak valid", "invalid_json")
	}

	res, rawRefresh, err := h.svc.Login(c.Request().Context(), req, c.Request().UserAgent(), c.RealIP())
	if err != nil {
		var limitErr *SessionLimitExceededError
		if errors.As(err, &limitErr) {
			return response.ErrorWithData(
				c,
				http.StatusConflict,
				limitErr.Error(),
				map[string]interface{}{
					"error_code":          "SESSION_LIMIT_REACHED",
					"max_active_sessions": limitErr.MaxSessions,
					"active_sessions":     limitErr.ActiveSessions,
				},
				"SESSION_LIMIT_REACHED",
			)
		}
		return handleServiceError(c, err)
	}

	SetRefreshCookie(c, rawRefresh, h.svc.Config().JWTRefreshTTL, h.svc.Config().CookieSecure)
	return response.JSON(c, http.StatusOK, "Login berhasil", res)
}

func (h *Handler) Refresh(c echo.Context) error {
	rawRefresh := ""
	if cookie, err := c.Cookie(RefreshCookieName); err == nil {
		rawRefresh = cookie.Value
	}

	res, newRefresh, err := h.svc.Refresh(c.Request().Context(), rawRefresh, c.Request().UserAgent(), c.RealIP())
	if err != nil {
		ClearRefreshCookie(c, h.svc.Config().CookieSecure)
		return handleServiceError(c, err)
	}

	SetRefreshCookie(c, newRefresh, h.svc.Config().JWTRefreshTTL, h.svc.Config().CookieSecure)
	return response.JSON(c, http.StatusOK, "Token sesi berhasil diperbarui", res)
}

func (h *Handler) Logout(c echo.Context) error {
	sessionID := ""
	authHeader := strings.TrimSpace(c.Request().Header.Get(echo.HeaderAuthorization))
	if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		if claims, err := ParseAccessToken(h.svc.Config().JWTSecret, strings.TrimSpace(authHeader[7:])); err == nil {
			sessionID = claims.SID
		}
	}

	rawRefresh := ""
	if cookie, err := c.Cookie(RefreshCookieName); err == nil {
		rawRefresh = cookie.Value
	}

	_ = h.svc.Logout(c.Request().Context(), sessionID, rawRefresh)
	ClearRefreshCookie(c, h.svc.Config().CookieSecure)
	return response.JSON(c, http.StatusOK, "Logout berhasil", nil)
}

func (h *Handler) Me(c echo.Context) error {
	authCtx, ok := GetAuthContext(c)
	if !ok {
		return response.Error(c, http.StatusUnauthorized, "Konteks otentikasi tidak ditemukan", "unauthenticated")
	}

	res, err := h.svc.GetMe(c.Request().Context(), authCtx.UserID, authCtx.OutletID)
	if err != nil {
		return handleServiceError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Profil pengguna berhasil dimuat", res)
}

func (h *Handler) ListMySessions(c echo.Context) error {
	authCtx, ok := GetAuthContext(c)
	if !ok {
		return response.Error(c, http.StatusUnauthorized, "Konteks otentikasi tidak ditemukan", "unauthenticated")
	}

	sessions, err := h.svc.ListMySessions(c.Request().Context(), authCtx.UserID, authCtx.SessionID)
	if err != nil {
		return handleServiceError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar sesi aktif berhasil dimuat", sessions)
}

func (h *Handler) RevokeMySession(c echo.Context) error {
	authCtx, ok := GetAuthContext(c)
	if !ok {
		return response.Error(c, http.StatusUnauthorized, "Konteks otentikasi tidak ditemukan", "unauthenticated")
	}

	sessionID, err := parseUUIDParam(c, "sessionId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Format sessionId harus UUID yang valid", "invalid_uuid")
	}

	if err := h.svc.RevokeMySession(c.Request().Context(), authCtx.UserID, sessionID); err != nil {
		return handleServiceError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Sesi perangkat berhasil dicabut", nil)
}

func (h *Handler) ListGroupedPermissions(c echo.Context) error {
	groups, err := h.svc.ListGroupedPermissions(c.Request().Context())
	if err != nil {
		return handleServiceError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Matriks permission berhasil dimuat", groups)
}

func (h *Handler) ListRoles(c echo.Context) error {
	roleScope := strings.ToUpper(strings.TrimSpace(c.QueryParam("role_scope")))
	if roleScope != "" && roleScope != RoleScopeInternal && roleScope != RoleScopeExternal {
		return response.Error(c, http.StatusBadRequest, "Parameter role_scope harus INTERNAL atau EXTERNAL", "invalid_filter")
	}
	roles, err := h.svc.ListRoles(c.Request().Context(), RoleListFilter{
		Search:    c.QueryParam("search"),
		RoleScope: roleScope,
		SortBy:    c.QueryParam("sort_by"),
		SortOrder: c.QueryParam("sort_order"),
	})
	if err != nil {
		return handleServiceError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar role berhasil dimuat", roles)
}

func (h *Handler) GetRole(c echo.Context) error {
	roleID, err := parseIntParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID role harus berupa bilangan bulat positif", "invalid_id")
	}

	role, err := h.svc.GetRole(c.Request().Context(), roleID)
	if err != nil {
		return handleServiceError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Detail role berhasil dimuat", role)
}

func (h *Handler) CreateRole(c echo.Context) error {
	var req CreateRoleRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format request role tidak valid", "invalid_json")
	}

	role, err := h.svc.CreateRole(c.Request().Context(), req)
	if err != nil {
		return handleServiceError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Role baru berhasil dibuat", role)
}

func (h *Handler) UpdateRole(c echo.Context) error {
	roleID, err := parseIntParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID role harus berupa bilangan bulat positif", "invalid_id")
	}

	var req UpdateRoleRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format request update role tidak valid", "invalid_json")
	}

	role, err := h.svc.UpdateRole(c.Request().Context(), roleID, req)
	if err != nil {
		return handleServiceError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Role dan matriks permission berhasil diperbarui", role)
}

func (h *Handler) DeleteRole(c echo.Context) error {
	roleID, err := parseIntParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID role harus berupa bilangan bulat positif", "invalid_id")
	}

	if err := h.svc.DeleteRole(c.Request().Context(), roleID); err != nil {
		return handleServiceError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Role berhasil dihapus", nil)
}

func (h *Handler) ListUsers(c echo.Context) error {
	page, _ := strconv.Atoi(c.QueryParam("page"))
	limit, _ := strconv.Atoi(c.QueryParam("limit"))

	var isActivePtr *bool
	if rawActive := strings.TrimSpace(c.QueryParam("is_active")); rawActive != "" {
		parsed, err := strconv.ParseBool(rawActive)
		if err != nil {
			return response.Error(c, http.StatusBadRequest, "Parameter is_active harus true atau false", "invalid_filter")
		}
		isActivePtr = &parsed
	}

	search := strings.TrimSpace(c.QueryParam("q"))
	if search == "" {
		search = strings.TrimSpace(c.QueryParam("search"))
	}
	userType := strings.ToUpper(strings.TrimSpace(c.QueryParam("user_type")))
	if userType != "" && userType != UserTypeInternal && userType != UserTypeExternal {
		return response.Error(c, http.StatusBadRequest, "Parameter user_type harus INTERNAL atau EXTERNAL", "invalid_filter")
	}
	linkStatus := strings.ToUpper(strings.TrimSpace(c.QueryParam("link_status")))
	if linkStatus != "" && linkStatus != LinkStatusLinked && linkStatus != LinkStatusUnlinked {
		return response.Error(c, http.StatusBadRequest, "Parameter link_status harus LINKED atau UNLINKED", "invalid_filter")
	}
	var expiredPtr *bool
	if rawExpired := strings.TrimSpace(c.QueryParam("expired")); rawExpired != "" {
		parsed, err := strconv.ParseBool(rawExpired)
		if err != nil {
			return response.Error(c, http.StatusBadRequest, "Parameter expired harus true atau false", "invalid_filter")
		}
		expiredPtr = &parsed
	}

	users, meta, err := h.svc.ListUsers(c.Request().Context(), UserListFilter{
		Search:     search,
		IsActive:   isActivePtr,
		Expired:    expiredPtr,
		UserType:   userType,
		LinkStatus: linkStatus,
		SortBy:     c.QueryParam("sort_by"),
		SortOrder:  c.QueryParam("sort_order"),
		Page:       page,
		Limit:      limit,
	})
	if err != nil {
		return handleServiceError(c, err)
	}
	return response.JSONWithMeta(c, http.StatusOK, "Daftar pengguna berhasil dimuat", users, meta)
}

func (h *Handler) SearchEmployees(c echo.Context) error {
	page, _ := strconv.Atoi(c.QueryParam("page"))
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	if limit <= 0 {
		limit = 15
	} else if limit > 50 {
		limit = 50
	}
	offset, _ := strconv.Atoi(c.QueryParam("offset"))
	if offset < 0 {
		offset = 0
	}
	unlinkedOnly := false
	if raw := strings.TrimSpace(c.QueryParam("unlinked_only")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			return response.Error(c, http.StatusBadRequest, "Parameter unlinked_only harus true atau false", "invalid_filter")
		}
		unlinkedOnly = parsed
	}

	items, meta, err := h.svc.SearchEmployees(c.Request().Context(), EmployeeSearchFilter{
		Query:         strings.TrimSpace(c.QueryParam("q")),
		UnlinkedOnly:  unlinkedOnly,
		IncludeUserID: strings.TrimSpace(c.QueryParam("include_user_id")),
		Page:          page,
		Limit:         limit,
		Offset:        offset,
	})
	if err != nil {
		return handleServiceError(c, err)
	}
	return response.JSONWithMeta(c, http.StatusOK, "Daftar karyawan berhasil dimuat", items, meta)
}

func (h *Handler) GetUser(c echo.Context) error {
	userID, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Format ID pengguna harus UUID yang valid", "invalid_uuid")
	}

	user, err := h.svc.GetUser(c.Request().Context(), userID)
	if err != nil {
		return handleServiceError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Detail pengguna berhasil dimuat", user)
}

func (h *Handler) CreateUser(c echo.Context) error {
	authCtx, _ := GetAuthContext(c)
	assignedBy := ""
	if authCtx != nil {
		assignedBy = authCtx.UserID
	}

	var req CreateUserRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format request buat pengguna tidak valid", "invalid_json")
	}

	user, err := h.svc.CreateUser(c.Request().Context(), req, assignedBy)
	if err != nil {
		return handleServiceError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Akun pengguna berhasil dibuat", user)
}

func (h *Handler) UpdateUser(c echo.Context) error {
	userID, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Format ID pengguna harus UUID yang valid", "invalid_uuid")
	}

	authCtx, _ := GetAuthContext(c)
	assignedBy := ""
	if authCtx != nil {
		assignedBy = authCtx.UserID
	}

	var req UpdateUserRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format request update pengguna tidak valid", "invalid_json")
	}

	user, err := h.svc.UpdateUser(c.Request().Context(), userID, req, assignedBy)
	if err != nil {
		return handleServiceError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Data pengguna berhasil diperbarui", user)
}

func (h *Handler) ListUserSessions(c echo.Context) error {
	userID, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Format ID pengguna harus UUID yang valid", "invalid_uuid")
	}

	sessions, err := h.svc.ListUserSessions(c.Request().Context(), userID)
	if err != nil {
		return handleServiceError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar sesi aktif pengguna berhasil dimuat", sessions)
}

func (h *Handler) RevokeAllUserSessions(c echo.Context) error {
	userID, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Format ID pengguna harus UUID yang valid", "invalid_uuid")
	}

	count, err := h.svc.RevokeAllUserSessions(c.Request().Context(), userID)
	if err != nil {
		return handleServiceError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Seluruh sesi aktif pengguna berhasil diputus", map[string]int64{
		"revoked_count": count,
	})
}

func (h *Handler) ListOutlets(c echo.Context) error {
	outlets, err := h.svc.ListAllActiveOutlets(c.Request().Context())
	if err != nil {
		return handleServiceError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar cabang aktif berhasil dimuat", outlets)
}

func parseIntParam(c echo.Context, name string) (int, error) {
	id, err := strconv.Atoi(c.Param(name))
	if err != nil || id <= 0 {
		return 0, errors.New("invalid integer parameter")
	}
	return id, nil
}

func parseUUIDParam(c echo.Context, name string) (string, error) {
	raw := strings.TrimSpace(c.Param(name))
	parsed, err := uuid.Parse(raw)
	if err != nil {
		return "", err
	}
	return parsed.String(), nil
}

func handleServiceError(c echo.Context, err error) error {
	switch {
	case errors.Is(err, ErrTokenReuseDetected):
		return response.ErrorWithData(
			c,
			http.StatusUnauthorized,
			err.Error(),
			map[string]string{"error_code": "SESSION_REVOKED"},
			"SESSION_REVOKED",
		)
	case errors.Is(err, ErrSessionRevoked):
		return response.ErrorWithData(
			c,
			http.StatusUnauthorized,
			err.Error(),
			map[string]string{"error_code": "SESSION_REVOKED"},
			"SESSION_REVOKED",
		)
	case errors.Is(err, ErrAccountExpired):
		return response.ErrorWithData(
			c,
			http.StatusUnauthorized,
			accountExpiredMessage,
			map[string]string{"error_code": "ACCOUNT_EXPIRED"},
			"ACCOUNT_EXPIRED",
		)
	case errors.Is(err, ErrUnauthorized):
		return response.Error(c, http.StatusUnauthorized, err.Error(), "unauthorized")
	case errors.Is(err, ErrForbidden):
		return response.Error(c, http.StatusForbidden, err.Error(), "forbidden")
	case errors.Is(err, ErrNotFound):
		return response.Error(c, http.StatusNotFound, err.Error(), "not_found")
	case errors.Is(err, ErrConflict):
		return response.Error(c, http.StatusConflict, err.Error(), "conflict")
	case errors.Is(err, ErrValidation):
		return response.Error(c, http.StatusBadRequest, err.Error(), "validation_error")
	default:
		c.Logger().Error(err)
		return response.Error(c, http.StatusInternalServerError, "Terjadi kesalahan internal pada server", "internal_error")
	}
}
