package repository

import (
	"context"

	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
)

// EmployeeOption is a lightweight employee reference for dropdowns.
type EmployeeOption struct {
	ID             string  `json:"id"`
	EmployeeNumber string  `json:"employee_number"`
	FullName       string  `json:"full_name"`
	OutletID       *int    `json:"outlet_id"`
	OutletName     *string `json:"outlet_name"`
	PositionName   *string `json:"position_name"`
	JobLevelName   *string `json:"job_level_name"`
}

// ListEmployeeOptions serves the filter/roster/leave dropdowns.
func (r *Repository) ListEmployeeOptions(ctx context.Context, exec DBTX, outletID *int, search string) ([]EmployeeOption, error) {
	if exec == nil {
		exec = r.db
	}
	rows, err := exec.Query(ctx, `
		SELECT e.id::text, e.employee_number, e.full_name,
		       COALESCE(e.home_outlet_id, ea.outlet_id), o.name,
		       (SELECT jp.name FROM hr.employee_assignments asg
		          LEFT JOIN hr.job_positions jp ON jp.id = asg.position_id
		         WHERE asg.employee_id = e.id AND asg.is_active = true
		         ORDER BY asg.is_primary DESC, asg.effective_from DESC LIMIT 1),
		       (SELECT jl.name FROM hr.employee_assignments asg
		          LEFT JOIN hr.job_levels jl ON jl.id = asg.job_level_id
		         WHERE asg.employee_id = e.id AND asg.is_active = true
		         ORDER BY asg.is_primary DESC, asg.effective_from DESC LIMIT 1)
		FROM hr.employees e
		LEFT JOIN LATERAL (
			SELECT outlet_id FROM hr.employee_assignments
			WHERE employee_id = e.id AND is_active = true AND is_primary = true
			ORDER BY effective_from DESC LIMIT 1
		) ea ON true
		LEFT JOIN master.outlets o ON o.id = COALESCE(e.home_outlet_id, ea.outlet_id)
		WHERE e.is_active = true
		  AND e.employment_status NOT IN ('RESIGNED','TERMINATED','RETIRED')
		  AND ($1::int IS NULL OR COALESCE(e.home_outlet_id, ea.outlet_id) = $1::int)
		  AND ($2::text = '' OR e.full_name ILIKE '%' || $2::text || '%' OR e.employee_number ILIKE '%' || $2::text || '%')
		ORDER BY e.full_name ASC
		LIMIT 500
	`, outletID, norm(search))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]EmployeeOption, 0)
	for rows.Next() {
		var e EmployeeOption
		if err := rows.Scan(&e.ID, &e.EmployeeNumber, &e.FullName, &e.OutletID, &e.OutletName,
			&e.PositionName, &e.JobLevelName); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// PositionOption and JobLevelOption feed the daily summary filters.
type PositionOption struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func (r *Repository) ListPositionOptions(ctx context.Context, exec DBTX) ([]PositionOption, error) {
	if exec == nil {
		exec = r.db
	}
	rows, err := exec.Query(ctx, `SELECT id, name FROM hr.job_positions WHERE is_active = true ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PositionOption, 0)
	for rows.Next() {
		var p PositionOption
		if err := rows.Scan(&p.ID, &p.Name); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// OutletOption feeds filters that need the outlet dropdown.
type OutletOption struct {
	ID   int    `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

func (r *Repository) ListOutletOptions(ctx context.Context, exec DBTX) ([]OutletOption, error) {
	if exec == nil {
		exec = r.db
	}
	rows, err := exec.Query(ctx, `SELECT id, code, name FROM master.outlets WHERE is_active = true ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]OutletOption, 0)
	for rows.Next() {
		var o OutletOption
		if err := rows.Scan(&o.ID, &o.Code, &o.Name); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

var _ = attdomain.Actor{}
