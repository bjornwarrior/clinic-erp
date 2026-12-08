package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
)

// ResolveEmployeeByUserID maps an authenticated IAM user to its HR employee record.
func (r *Repository) ResolveEmployeeByUserID(ctx context.Context, exec DBTX, userID string) (*attdomain.EmployeeSummary, error) {
	if exec == nil {
		exec = r.db
	}
	var e attdomain.EmployeeSummary
	err := exec.QueryRow(ctx, `
		SELECT e.id::text, e.employee_number, e.full_name, e.employment_status, e.photo_url,
		       COALESCE(e.home_outlet_id, ea.outlet_id), o.name,
		       (SELECT jp.name FROM hr.employee_assignments asg
		          LEFT JOIN hr.job_positions jp ON jp.id = asg.position_id
		         WHERE asg.employee_id = e.id AND asg.is_active = true
		         ORDER BY asg.is_primary DESC, asg.effective_from DESC LIMIT 1)
		FROM hr.employees e
		LEFT JOIN LATERAL (
			SELECT outlet_id FROM hr.employee_assignments
			WHERE employee_id = e.id AND is_active = true AND is_primary = true
			ORDER BY effective_from DESC LIMIT 1
		) ea ON true
		LEFT JOIN master.outlets o ON o.id = COALESCE(e.home_outlet_id, ea.outlet_id)
		WHERE e.user_id = $1::uuid
		LIMIT 1
	`, userID).Scan(&e.ID, &e.EmployeeNumber, &e.FullName, &e.EmploymentStatus, &e.PhotoURL,
		&e.OutletID, &e.OutletName, &e.PositionName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, attdomain.NewAppError(attdomain.ErrEmployeeNotLinked, "EMPLOYEE_NOT_LINKED",
			"Akun login Anda belum terhubung dengan data karyawan. Hubungi HR Administrator.")
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// GetEmployeeSummary reads one employee with its primary outlet and active position.
func (r *Repository) GetEmployeeSummary(ctx context.Context, exec DBTX, employeeID string) (*attdomain.EmployeeSummary, error) {
	if exec == nil {
		exec = r.db
	}
	var e attdomain.EmployeeSummary
	err := exec.QueryRow(ctx, `
		SELECT e.id::text, e.employee_number, e.full_name, e.employment_status, e.photo_url,
		       COALESCE(e.home_outlet_id, ea.outlet_id), o.name,
		       (SELECT jp.name FROM hr.employee_assignments asg
		          LEFT JOIN hr.job_positions jp ON jp.id = asg.position_id
		         WHERE asg.employee_id = e.id AND asg.is_active = true
		         ORDER BY asg.is_primary DESC, asg.effective_from DESC LIMIT 1)
		FROM hr.employees e
		LEFT JOIN LATERAL (
			SELECT outlet_id FROM hr.employee_assignments
			WHERE employee_id = e.id AND is_active = true AND is_primary = true
			ORDER BY effective_from DESC LIMIT 1
		) ea ON true
		LEFT JOIN master.outlets o ON o.id = COALESCE(e.home_outlet_id, ea.outlet_id)
		WHERE e.id = $1::uuid
	`, employeeID).Scan(&e.ID, &e.EmployeeNumber, &e.FullName, &e.EmploymentStatus, &e.PhotoURL,
		&e.OutletID, &e.OutletName, &e.PositionName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, attdomain.NewAppError(attdomain.ErrNotFound, "EMPLOYEE_NOT_FOUND", "Karyawan tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// RosterEmployee is the roster-generation input sourced from hr.employee_schedule_configs.
type RosterEmployee struct {
	EmployeeID       string
	EmployeeName     string
	OutletID         int
	WorkDays         []int16
	DefaultStartTime *string
	DefaultEndTime   *string
}

func (r *Repository) ListRosterEmployees(ctx context.Context, exec DBTX, outletID *int, employeeIDs []string) ([]RosterEmployee, error) {
	if exec == nil {
		exec = r.db
	}
	rows, err := exec.Query(ctx, `
		SELECT DISTINCT ON (c.employee_id)
		       e.id::text, e.full_name, c.outlet_id, c.work_days,
		       c.default_start_time::text, c.default_end_time::text
		FROM hr.employee_schedule_configs c
		JOIN hr.employees e ON e.id = c.employee_id
		WHERE c.is_active = true
		  AND e.is_active = true
		  AND e.employment_status NOT IN ('RESIGNED','TERMINATED','RETIRED')
		  AND ($1::int IS NULL OR c.outlet_id = $1::int)
		  AND (cardinality($2::uuid[]) = 0 OR c.employee_id = ANY($2::uuid[]))
		  AND (c.effective_to IS NULL OR c.effective_to >= CURRENT_DATE)
		ORDER BY c.employee_id, c.effective_from DESC
	`, outletID, employeeIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RosterEmployee, 0)
	for rows.Next() {
		var e RosterEmployee
		if err := rows.Scan(&e.EmployeeID, &e.EmployeeName, &e.OutletID, &e.WorkDays, &e.DefaultStartTime, &e.DefaultEndTime); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// HolidaySet returns the set of holiday dates (YYYY-MM-DD) inside [from, to].
func (r *Repository) HolidaySet(ctx context.Context, exec DBTX, from, to string) (map[string]string, error) {
	if exec == nil {
		exec = r.db
	}
	rows, err := exec.Query(ctx, `
		SELECT holiday_date::text, name FROM attendance.holiday_calendars
		WHERE holiday_date BETWEEN $1::date AND $2::date
	`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var d, name string
		if err := rows.Scan(&d, &name); err != nil {
			return nil, err
		}
		out[d] = name
	}
	return out, rows.Err()
}

// OutletExists guards master work-location references.
func (r *Repository) OutletExists(ctx context.Context, exec DBTX, outletID int) (bool, error) {
	if exec == nil {
		exec = r.db
	}
	var ok bool
	err := exec.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM master.outlets WHERE id = $1)`, outletID).Scan(&ok)
	return ok, err
}
