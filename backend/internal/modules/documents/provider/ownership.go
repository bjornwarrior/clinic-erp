package provider

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/username/project-erp/backend/internal/shared/dbtx"
)

// ownedDocumentModules maps document types whose source rows belong to one
// employee (row ownership enforcement) to the module they belong to.
var ownedDocumentModules = map[string]string{
	"EMPLOYEE_PROFILE":        "hr",
	"EMPLOYEE_APPRAISAL":      "hr",
	"DISCIPLINARY_LETTER":     "hr",
	"OFFBOARDING_CLEARANCE":   "hr",
	"TERMINATION_LETTER":      "hr",
	"EXPERIENCE_CERTIFICATE":  "hr",
	"LEAVE_REQUEST":           "attendance",
	"ATTENDANCE_PERMIT":       "attendance",
}

func IsOwnedDocumentType(docType string) bool {
	_, ok := ownedDocumentModules[strings.ToUpper(strings.TrimSpace(docType))]
	return ok
}

func OwnedDocumentModule(docType string) string {
	return ownedDocumentModules[strings.ToUpper(strings.TrimSpace(docType))]
}

// ResolveOwnerEmployee returns the employee that owns the source document and
// their home/primary outlet id (nil if not assigned).
func ResolveOwnerEmployee(ctx context.Context, q dbtx.DBTX, docType, sourceRef string) (employeeID string, outletID *int, err error) {
	sourceRef = strings.TrimSpace(sourceRef)
	if sourceRef == "" {
		return "", nil, ErrNotFound
	}
	var query string
	switch strings.ToUpper(strings.TrimSpace(docType)) {
	case "EMPLOYEE_PROFILE", "OFFBOARDING_CLEARANCE", "TERMINATION_LETTER", "EXPERIENCE_CERTIFICATE":
		query = `SELECT e.id::text, COALESCE(e.home_outlet_id, (
			SELECT ea.outlet_id FROM hr.employee_assignments ea
			WHERE ea.employee_id = e.id AND ea.is_active = TRUE
			ORDER BY ea.is_primary DESC, ea.effective_from DESC NULLS LAST LIMIT 1))
			FROM hr.employees e WHERE e.id::text = $1`
	case "EMPLOYEE_APPRAISAL":
		query = `SELECT e.id::text, COALESCE(e.home_outlet_id, (
			SELECT ea.outlet_id FROM hr.employee_assignments ea
			WHERE ea.employee_id = e.id AND ea.is_active = TRUE
			ORDER BY ea.is_primary DESC, ea.effective_from DESC NULLS LAST LIMIT 1))
			FROM hr.performance_appraisals pa JOIN hr.employees e ON e.id = pa.employee_id
			WHERE pa.id::text = $1`
	case "DISCIPLINARY_LETTER":
		query = `SELECT e.id::text, COALESCE(e.home_outlet_id, (
			SELECT ea.outlet_id FROM hr.employee_assignments ea
			WHERE ea.employee_id = e.id AND ea.is_active = TRUE
			ORDER BY ea.is_primary DESC, ea.effective_from DESC NULLS LAST LIMIT 1))
			FROM hr.disciplinary_actions da JOIN hr.employees e ON e.id = da.employee_id
			WHERE da.id::text = $1`
	case "LEAVE_REQUEST":
		query = `SELECT e.id::text, COALESCE(e.home_outlet_id, (
			SELECT ea.outlet_id FROM hr.employee_assignments ea
			WHERE ea.employee_id = e.id AND ea.is_active = TRUE
			ORDER BY ea.is_primary DESC, ea.effective_from DESC NULLS LAST LIMIT 1))
			FROM attendance.leave_requests lr JOIN hr.employees e ON e.id = lr.employee_id
			WHERE lr.id::text = $1`
	case "ATTENDANCE_PERMIT":
		query = `SELECT e.id::text, COALESCE(e.home_outlet_id, (
			SELECT ea.outlet_id FROM hr.employee_assignments ea
			WHERE ea.employee_id = e.id AND ea.is_active = TRUE
			ORDER BY ea.is_primary DESC, ea.effective_from DESC NULLS LAST LIMIT 1))
			FROM attendance.attendance_permits p JOIN hr.employees e ON e.id = p.employee_id
			WHERE p.id::text = $1`
	default:
		return "", nil, ErrNotFound
	}
	err = q.QueryRow(ctx, query, sourceRef).Scan(&employeeID, &outletID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	if err != nil {
		return "", nil, err
	}
	return employeeID, outletID, nil
}
