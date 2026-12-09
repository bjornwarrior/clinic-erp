package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/shared/response"
)

func parseUUIDParam(c echo.Context, name string) (string, error) {
	raw := strings.TrimSpace(c.Param(name))
	parsed, err := uuid.Parse(raw)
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
		return nil, errors.New("invalid integer query param")
	}
	return &val, nil
}

func handleError(c echo.Context, err error) error {
	var appErr *domain.AppError
	code := "INTERNAL_ERROR"
	if errors.As(err, &appErr) && appErr.Code != "" {
		code = appErr.Code
	}

	switch {
	case errors.Is(err, domain.ErrNotFound):
		return response.ErrorWithData(c, http.StatusNotFound, err.Error(), map[string]string{"error_code": code}, code)
	case errors.Is(err, domain.ErrDuplicate), errors.Is(err, domain.ErrConflict), errors.Is(err, domain.ErrShiftOverlap), errors.Is(err, domain.ErrPeriodLocked):
		return response.ErrorWithData(c, http.StatusConflict, err.Error(), map[string]string{"error_code": code}, code)
	case errors.Is(err, domain.ErrValidation), errors.Is(err, domain.ErrInsufficientLeaveQuota), errors.Is(err, domain.ErrOutsideGeofence):
		return response.ErrorWithData(c, http.StatusBadRequest, err.Error(), map[string]string{"error_code": code}, code)
	case errors.Is(err, domain.ErrComplianceBlocked):
		return response.ErrorWithData(c, http.StatusUnprocessableEntity, err.Error(), map[string]string{"error_code": code}, code)
	case errors.Is(err, domain.ErrForbidden):
		return response.ErrorWithData(c, http.StatusForbidden, err.Error(), map[string]string{"error_code": code}, code)
	default:
		c.Logger().Error(err)
		return response.ErrorWithData(c, http.StatusInternalServerError, "Terjadi kesalahan internal pada modul HR & Attendance", map[string]string{"error_code": code}, code)
	}
}
