package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/shared/response"
)

func actorFrom(c echo.Context) attdomain.Actor {
	auth, ok := iam.GetAuthContext(c)
	if !ok {
		return attdomain.Actor{}
	}
	actor := attdomain.Actor{
		UserID: auth.UserID,
		Scope:  auth.EffectiveScope,
	}
	if auth.OutletID != nil {
		outletID := *auth.OutletID
		actor.OutletID = &outletID
	}
	return actor
}

// withActor resolves the caller's HR employee record and returns the enriched actor.
func (h *Handler) withActor(c echo.Context) (attdomain.Actor, error) {
	return h.svc.ResolveActor(c.Request().Context(), actorFrom(c))
}

// errDateRangeInverted is returned when date_to is earlier than date_from.
var errDateRangeInverted = errors.New("tanggal selesai sebelum tanggal mulai")

// parseDateRangeQuery reads the optional date_from / date_to query params,
// validates their ISO format, and guarantees date_to >= date_from.
func parseDateRangeQuery(c echo.Context) (string, string, error) {
	from := strings.TrimSpace(c.QueryParam("date_from"))
	to := strings.TrimSpace(c.QueryParam("date_to"))
	const layout = "2006-01-02"
	if from != "" {
		if _, err := time.Parse(layout, from); err != nil {
			return "", "", err
		}
	}
	if to != "" {
		if _, err := time.Parse(layout, to); err != nil {
			return "", "", err
		}
	}
	if from != "" && to != "" && to < from {
		return "", "", errDateRangeInverted
	}
	return from, to, nil
}

func selfScoped(c echo.Context) bool {
	auth, ok := iam.GetAuthContext(c)
	if !ok {
		return true
	}
	return auth.EffectiveScope == iam.ScopeSelf
}

func handleError(c echo.Context, err error) error {
	var appErr *attdomain.AppError
	code := "INTERNAL_ERROR"
	message := err.Error()
	if errors.As(err, &appErr) {
		if appErr.Code != "" {
			code = appErr.Code
		}
		if appErr.Message != "" {
			message = appErr.Message
		}
	}
	switch {
	case errors.Is(err, attdomain.ErrNotFound):
		return response.ErrorWithData(c, http.StatusNotFound, message, map[string]string{"error_code": code}, code)
	case errors.Is(err, attdomain.ErrDuplicate),
		errors.Is(err, attdomain.ErrConflict),
		errors.Is(err, attdomain.ErrPeriodLocked),
		errors.Is(err, attdomain.ErrAlreadyClocked),
		errors.Is(err, attdomain.ErrNotClockedIn):
		return response.ErrorWithData(c, http.StatusConflict, message, map[string]string{"error_code": code}, code)
	case errors.Is(err, attdomain.ErrValidation),
		errors.Is(err, attdomain.ErrInsufficientLeaveQuota),
		errors.Is(err, attdomain.ErrOutsideGeofence),
		errors.Is(err, attdomain.ErrEmployeeInactive):
		return response.ErrorWithData(c, http.StatusBadRequest, message, map[string]string{"error_code": code}, code)
	case errors.Is(err, attdomain.ErrForbidden), errors.Is(err, attdomain.ErrEmployeeNotLinked):
		return response.ErrorWithData(c, http.StatusForbidden, message, map[string]string{"error_code": code}, code)
	default:
		c.Logger().Error(err)
		return response.ErrorWithData(c, http.StatusInternalServerError,
			"Terjadi kesalahan internal pada modul Attendance", map[string]string{"error_code": code}, code)
	}
}

func parseUUIDParam(c echo.Context, name string) (string, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(c.Param(name)))
	if err != nil {
		return "", err
	}
	return parsed.String(), nil
}

func parseOptionalUUIDQuery(c echo.Context, name string) (*string, error) {
	raw := strings.TrimSpace(c.QueryParam(name))
	if raw == "" {
		return nil, nil
	}
	parsed, err := uuid.Parse(raw)
	if err != nil {
		return nil, err
	}
	s := parsed.String()
	return &s, nil
}

func parseOptionalIntQuery(c echo.Context, name string) (*int, error) {
	raw := strings.TrimSpace(c.QueryParam(name))
	if raw == "" {
		return nil, nil
	}
	val, err := strconv.Atoi(raw)
	if err != nil || val <= 0 {
		return nil, errors.New("parameter harus bilangan bulat positif")
	}
	return &val, nil
}

func parseOptionalBoolQuery(c echo.Context, name string) (*bool, error) {
	raw := strings.TrimSpace(c.QueryParam(name))
	if raw == "" {
		return nil, nil
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func pagination(page, limit int) (int, int) {
	page, limit = (page + 0), (limit + 0)
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	return page, limit
}

func metaOf(page, limit int, total int64) response.PaginationMeta {
	totalPages := int64(0)
	if limit > 0 {
		totalPages = (total + int64(limit) - 1) / int64(limit)
	}
	return response.PaginationMeta{Page: page, Limit: limit, TotalItems: total, TotalPages: int(totalPages)}
}

func jakartaLocation() *time.Location {
	return time.FixedZone("WIB", 7*60*60)
}
