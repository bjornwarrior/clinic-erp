package repository

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

var timeNow = time.Now

func jsonOrNull(v any) any {
	if v == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return raw
}

func trimmedPtr(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func parseStringArray(raw string) []string {
	out := []string{}
	if strings.TrimSpace(raw) == "" {
		return out
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
	}
	return out
}

func stringArrayJSON(values []string) string {
	if values == nil {
		values = []string{}
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

// parseDeviceUnits accepts the JSONB payload used by goods receipt items. Both
// plain serial strings (legacy) and per-unit objects are supported.
func parseDeviceUnits(raw string) []domain.DeviceUnit {
	out := []domain.DeviceUnit{}
	if strings.TrimSpace(raw) == "" {
		return out
	}
	var items []json.RawMessage
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return out
	}
	for _, item := range items {
		var unit domain.DeviceUnit
		if err := json.Unmarshal(item, &unit); err == nil && strings.TrimSpace(unit.SerialNumber) != "" {
			out = append(out, unit)
			continue
		}
		var serial string
		if err := json.Unmarshal(item, &serial); err == nil && strings.TrimSpace(serial) != "" {
			out = append(out, domain.DeviceUnit{SerialNumber: strings.TrimSpace(serial)})
		}
	}
	return out
}

func deviceUnitsJSON(units []domain.DeviceUnit) string {
	if units == nil {
		units = []domain.DeviceUnit{}
	}
	raw, err := json.Marshal(units)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

func intArrayEmpty(values []int) []int {
	if values == nil {
		return []int{}
	}
	return values
}
