package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/shared/queryutil"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type EmployeeRepository struct {
	db *pgxpool.Pool
}

func NewEmployeeRepository(db *pgxpool.Pool) *EmployeeRepository {
	return &EmployeeRepository{db: db}
}

func (r *EmployeeRepository) Begin(ctx context.Context) (pgx.Tx, error) { return r.db.Begin(ctx) }
func (r *EmployeeRepository) DB() *pgxpool.Pool                         { return r.db }
func (r *EmployeeRepository) q(exec DBTX) DBTX {
	if exec != nil {
		return exec
	}
	return r.db
}

var allowedEmployeeSort = map[string]string{
	"employee_number":   "e.employee_number",
	"full_name":         "e.full_name",
	"employment_status": "e.employment_status",
	"joined_at":         "e.joined_at",
	"created_at":        "e.created_at",
}

func (r *EmployeeRepository) UpdateEmployeePhoto(ctx context.Context, exec DBTX, employeeID string, photoType string, url string) (*domain.Employee, error) {
	if exec == nil {
		exec = r.db
	}
	col := "photo_url"
	if photoType == "formal" {
		col = "image_url_person"
	}
	q := fmt.Sprintf(`UPDATE hr.employees SET %s=$2, updated_at=NOW() WHERE id=$1::uuid RETURNING id::text`, col)
	var id string
	if err := exec.QueryRow(ctx, q, employeeID, url).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewAppError(domain.ErrNotFound, "EMPLOYEE_NOT_FOUND", "Karyawan tidak ditemukan")
		}
		return nil, err
	}
	return r.getEmployeeByID(ctx, exec, employeeID)
}

func (r *EmployeeRepository) ListEmployees(ctx context.Context, f domain.ListEmployeeFilter) ([]domain.Employee, response.PaginationMeta, error) {
	page := f.Page
	if page < 1 {
		page = 1
	}
	limit := f.Limit
	if limit < 1 {
		limit = 20
	} else if limit > 100 {
		limit = 100
	}
	offset := (page - 1) * limit
	sortCol, sortDir := queryutil.SanitizeSort(f.SortBy, f.SortOrder, allowedEmployeeSort, "e.created_at")
	if f.SortBy == "" && f.SortOrder == "" {
		sortDir = "DESC"
	}

	whereSQL, whereArgs := buildEmployeeWhere(f, true)

	var total int64
	countQuery := `SELECT COUNT(*) FROM hr.employees e ` + whereSQL
	if err := r.db.QueryRow(ctx, countQuery, whereArgs...).Scan(&total); err != nil {
		return nil, response.PaginationMeta{}, fmt.Errorf("count employees: %w", err)
	}

	limitPlaceholder := fmt.Sprintf("$%d", len(whereArgs)+1)
	offsetPlaceholder := fmt.Sprintf("$%d", len(whereArgs)+2)
	listArgs := append(append([]any(nil), whereArgs...), limit, offset)

	q := `
		SELECT
			e.id::text, e.employee_number, e.user_id::text, u.username,
			e.company_id, c.name, e.home_outlet_id, o.code, o.name,
			e.full_name, e.legal_name, e.nickname, e.email, e.phone_number, e.birth_date::text,
			e.gender, e.marital_status, e.photo_url, e.image_url_person, e.employment_status,
			e.joined_at::text, e.resigned_at::text, e.is_active, e.created_at, e.updated_at
		FROM hr.employees e
		LEFT JOIN iam.users u ON u.id = e.user_id
		LEFT JOIN master.companies c ON c.id = e.company_id
		LEFT JOIN master.outlets o ON o.id = e.home_outlet_id
	` + whereSQL + `
		ORDER BY ` + sortCol + ` ` + sortDir + `, e.id ASC
		LIMIT ` + limitPlaceholder + ` OFFSET ` + offsetPlaceholder

	rows, err := r.db.Query(ctx, q, listArgs...)
	if err != nil {
		return nil, response.PaginationMeta{}, fmt.Errorf("list employees: %w", err)
	}
	defer rows.Close()

	items := make([]domain.Employee, 0)
	for rows.Next() {
		var e domain.Employee
		if err := rows.Scan(
			&e.ID, &e.EmployeeNumber, &e.UserID, &e.Username,
			&e.CompanyID, &e.CompanyName, &e.HomeOutletID, &e.HomeOutletCode, &e.HomeOutletName,
			&e.FullName, &e.LegalName, &e.Nickname, &e.Email, &e.PhoneNumber, &e.BirthDate,
			&e.Gender, &e.MaritalStatus, &e.PhotoURL, &e.ImageURLPerson, &e.EmploymentStatus,
			&e.JoinedAt, &e.ResignedAt, &e.IsActive, &e.CreatedAt, &e.UpdatedAt,
		); err != nil {
			return nil, response.PaginationMeta{}, err
		}
		items = append(items, e)
	}
	totalPages := int((total + int64(limit) - 1) / int64(limit))
	if totalPages == 0 {
		totalPages = 1
	}
	return items, response.PaginationMeta{Page: page, Limit: limit, TotalItems: total, TotalPages: totalPages}, rows.Err()
}

func (r *EmployeeRepository) GetEmployeeByID(ctx context.Context, id string) (*domain.Employee, error) {
	return r.getEmployeeByID(ctx, nil, id)
}

func (r *EmployeeRepository) getEmployeeByID(ctx context.Context, exec DBTX, id string) (*domain.Employee, error) {
	var e domain.Employee
	err := r.q(exec).QueryRow(ctx, `
		SELECT
			e.id::text, e.employee_number, e.user_id::text, u.username,
			e.company_id, c.name, e.home_outlet_id, o.code, o.name,
			e.full_name, e.legal_name, e.nickname, e.email, e.phone_number, e.birth_date::text,
			e.gender, e.marital_status, e.photo_url, e.image_url_person, e.employment_status,
			e.joined_at::text, e.resigned_at::text, e.is_active, e.created_at, e.updated_at
		FROM hr.employees e
		LEFT JOIN iam.users u ON u.id = e.user_id
		LEFT JOIN master.companies c ON c.id = e.company_id
		LEFT JOIN master.outlets o ON o.id = e.home_outlet_id
		WHERE e.id = $1::uuid
	`, id).Scan(
		&e.ID, &e.EmployeeNumber, &e.UserID, &e.Username,
		&e.CompanyID, &e.CompanyName, &e.HomeOutletID, &e.HomeOutletCode, &e.HomeOutletName,
		&e.FullName, &e.LegalName, &e.Nickname, &e.Email, &e.PhoneNumber, &e.BirthDate,
		&e.Gender, &e.MaritalStatus, &e.PhotoURL, &e.ImageURLPerson, &e.EmploymentStatus,
		&e.JoinedAt, &e.ResignedAt, &e.IsActive, &e.CreatedAt, &e.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.NewAppError(domain.ErrNotFound, "EMPLOYEE_NOT_FOUND", "Karyawan tidak ditemukan")
	}
	if err != nil {
		return nil, fmt.Errorf("get employee: %w", err)
	}
	return &e, nil
}

func (r *EmployeeRepository) CreateEmployee(ctx context.Context, exec DBTX, req domain.UpsertEmployeeRequest) (*domain.Employee, error) {
	if exec == nil {
		exec = r.db
	}
	var id string
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.employees (
			employee_number, user_id, company_id, home_outlet_id,
			full_name, legal_name, nickname, email, phone_number, birth_date, gender, marital_status,
			photo_url, image_url_person, employment_status, joined_at, is_active
		)
		VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10::date, $11, COALESCE($12, 'SINGLE'), $13, $14, $15, $16::date, $17)
		RETURNING id::text
	`,
		strings.TrimSpace(req.EmployeeNumber),
		nullableStr(req.UserID),
		req.CompanyID,
		req.HomeOutletID,
		strings.TrimSpace(req.FullName),
		nullableStr(req.LegalName),
		nullableStr(req.Nickname),
		nullableStr(req.Email),
		nullableStr(req.PhoneNumber),
		nullableStr(req.BirthDate),
		nullableStr(req.Gender),
		nullableStr(req.MaritalStatus),
		nullableStr(req.PhotoURL),
		nullableStr(req.ImageURLPerson),
		req.EmploymentStatus,
		nullableStr(req.JoinedAt),
		boolOrDefault(req.IsActive, true),
	).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_EMPLOYEE", "Nomor induk karyawan atau user_id sudah terdaftar")
		}
		if isForeignKeyViolation(err) || isCheckViolation(err) {
			return nil, domain.NewAppError(domain.ErrValidation, "INVALID_EMPLOYEE_REF", "Referensi perusahaan/cabang/user atau status tidak valid")
		}
		return nil, fmt.Errorf("create employee: %w", err)
	}
	return r.getEmployeeByID(ctx, exec, id)
}

func (r *EmployeeRepository) UpdateEmployee(ctx context.Context, exec DBTX, id string, req domain.UpsertEmployeeRequest) (*domain.Employee, error) {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `
		UPDATE hr.employees
		SET employee_number = $2,
			user_id = $3::uuid,
			company_id = $4,
			home_outlet_id = $5,
			full_name = $6,
			legal_name = $7,
			nickname = $8,
			email = $9,
			phone_number = $10,
			birth_date = $11::date,
			gender = $12,
			marital_status = COALESCE($13, marital_status),
			photo_url = $14,
			image_url_person = $15,
			employment_status = $16,
			joined_at = $17::date,
			is_active = $18,
			updated_at = NOW()
		WHERE id = $1::uuid
	`,
		id,
		strings.TrimSpace(req.EmployeeNumber),
		nullableStr(req.UserID),
		req.CompanyID,
		req.HomeOutletID,
		strings.TrimSpace(req.FullName),
		nullableStr(req.LegalName),
		nullableStr(req.Nickname),
		nullableStr(req.Email),
		nullableStr(req.PhoneNumber),
		nullableStr(req.BirthDate),
		nullableStr(req.Gender),
		nullableStr(req.MaritalStatus),
		nullableStr(req.PhotoURL),
		nullableStr(req.ImageURLPerson),
		req.EmploymentStatus,
		nullableStr(req.JoinedAt),
		boolOrDefault(req.IsActive, true),
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_EMPLOYEE", "Nomor induk karyawan atau user_id sudah digunakan")
		}
		if isForeignKeyViolation(err) || isCheckViolation(err) {
			return nil, domain.NewAppError(domain.ErrValidation, "INVALID_EMPLOYEE_REF", "Referensi perusahaan/cabang/user atau status tidak valid")
		}
		return nil, fmt.Errorf("update employee: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.NewAppError(domain.ErrNotFound, "EMPLOYEE_NOT_FOUND", "Karyawan tidak ditemukan")
	}
	return r.getEmployeeByID(ctx, exec, id)
}

// Personal Details (SSOT PII)
func (r *EmployeeRepository) GetPersonalDetail(ctx context.Context, employeeID string) (*domain.EmployeePersonalDetail, error) {
	return r.getPersonalDetail(ctx, nil, employeeID)
}

func (r *EmployeeRepository) getPersonalDetail(ctx context.Context, exec DBTX, employeeID string) (*domain.EmployeePersonalDetail, error) {
	var d domain.EmployeePersonalDetail
	err := r.q(exec).QueryRow(ctx, `
		SELECT p.id::text, p.employee_id::text, p.nik, p.npwp,
			   p.bpjs_kesehatan_no, p.bpjs_ketenagakerjaan_no,
			   p.bank_id, b.name, p.bank_account_number, p.bank_account_name,
			   p.emergency_contact_name, p.emergency_contact_phone,
			   p.created_at, p.updated_at
		FROM hr.employee_personal_details p
		LEFT JOIN master.banks b ON b.id = p.bank_id
		WHERE p.employee_id = $1::uuid
	`, employeeID).Scan(
		&d.ID, &d.EmployeeID, &d.NIK, &d.NPWP,
		&d.BPJSKesehatanNo, &d.BPJSKetenagakerjaanNo,
		&d.BankID, &d.BankName, &d.BankAccountNumber, &d.BankAccountName,
		&d.EmergencyContactName, &d.EmergencyContactPhone,
		&d.CreatedAt, &d.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get personal detail: %w", err)
	}
	return &d, nil
}

func (r *EmployeeRepository) UpsertPersonalDetail(ctx context.Context, exec DBTX, employeeID string, req domain.UpsertPersonalDetailRequest) (*domain.EmployeePersonalDetail, error) {
	if exec == nil {
		exec = r.db
	}
	_, err := exec.Exec(ctx, `
		INSERT INTO hr.employee_personal_details (
			employee_id, nik, npwp, bpjs_kesehatan_no, bpjs_ketenagakerjaan_no,
			bank_id, bank_account_number, bank_account_name,
			emergency_contact_name, emergency_contact_phone
		)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (employee_id) DO UPDATE SET
			nik = EXCLUDED.nik,
			npwp = EXCLUDED.npwp,
			bpjs_kesehatan_no = EXCLUDED.bpjs_kesehatan_no,
			bpjs_ketenagakerjaan_no = EXCLUDED.bpjs_ketenagakerjaan_no,
			bank_id = EXCLUDED.bank_id,
			bank_account_number = EXCLUDED.bank_account_number,
			bank_account_name = EXCLUDED.bank_account_name,
			emergency_contact_name = EXCLUDED.emergency_contact_name,
			emergency_contact_phone = EXCLUDED.emergency_contact_phone,
			updated_at = NOW()
	`,
		employeeID,
		nullableStr(req.NIK), nullableStr(req.NPWP),
		nullableStr(req.BPJSKesehatanNo), nullableStr(req.BPJSKetenagakerjaanNo),
		req.BankID, nullableStr(req.BankAccountNumber), nullableStr(req.BankAccountName),
		nullableStr(req.EmergencyContactName), nullableStr(req.EmergencyContactPhone),
	)
	if err != nil {
		if isForeignKeyViolation(err) {
			return nil, domain.NewAppError(domain.ErrValidation, "INVALID_PERSONAL_REF", "Karyawan atau bank tidak ditemukan")
		}
		return nil, fmt.Errorf("upsert personal detail: %w", err)
	}
	return r.getPersonalDetail(ctx, exec, employeeID)
}

// Addresses (1 primary guard)
func (r *EmployeeRepository) ListAddresses(ctx context.Context, employeeID string) ([]domain.EmployeeAddress, error) {
	rows, err := r.db.Query(ctx, `
		SELECT a.id::text, a.employee_id::text, a.address_type, a.region_id, rg.name,
			   a.address, a.postal_code, a.is_primary, a.created_at, a.updated_at
		FROM hr.employee_addresses a
		LEFT JOIN master.regions rg ON rg.id = a.region_id
		WHERE a.employee_id = $1::uuid
		ORDER BY a.is_primary DESC, a.created_at DESC
	`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.EmployeeAddress, 0)
	for rows.Next() {
		var a domain.EmployeeAddress
		if err := rows.Scan(&a.ID, &a.EmployeeID, &a.AddressType, &a.RegionID, &a.RegionName, &a.Address, &a.PostalCode, &a.IsPrimary, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *EmployeeRepository) CreateAddress(ctx context.Context, exec DBTX, employeeID string, req domain.UpsertAddressRequest) (*domain.EmployeeAddress, error) {
	if exec == nil {
		exec = r.db
	}
	if req.IsPrimary {
		if _, err := exec.Exec(ctx, `UPDATE hr.employee_addresses SET is_primary = false, updated_at = NOW() WHERE employee_id = $1::uuid AND is_primary = true`, employeeID); err != nil {
			return nil, err
		}
	}
	var a domain.EmployeeAddress
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.employee_addresses (employee_id, address_type, region_id, address, postal_code, is_primary)
		VALUES ($1::uuid, $2, $3, $4, $5, $6)
		RETURNING id::text, employee_id::text, address_type, region_id, address, postal_code, is_primary, created_at, updated_at
	`, employeeID, req.AddressType, req.RegionID, strings.TrimSpace(req.Address), nullableStr(req.PostalCode), req.IsPrimary).
		Scan(&a.ID, &a.EmployeeID, &a.AddressType, &a.RegionID, &a.Address, &a.PostalCode, &a.IsPrimary, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("create address: %w", err)
	}
	return &a, nil
}

func (r *EmployeeRepository) UpdateAddress(ctx context.Context, exec DBTX, employeeID, addressID string, req domain.UpsertAddressRequest) (*domain.EmployeeAddress, error) {
	if exec == nil {
		exec = r.db
	}
	if req.IsPrimary {
		if _, err := exec.Exec(ctx, `UPDATE hr.employee_addresses SET is_primary=false, updated_at=NOW() WHERE employee_id=$1::uuid AND is_primary=true AND id <> $2::uuid`, employeeID, addressID); err != nil {
			return nil, err
		}
	}
	var a domain.EmployeeAddress
	err := exec.QueryRow(ctx, `
		UPDATE hr.employee_addresses
		SET address_type=$3, region_id=$4, address=$5, postal_code=$6, is_primary=$7, updated_at=NOW()
		WHERE id=$1::uuid AND employee_id=$2::uuid
		RETURNING id::text, employee_id::text, address_type, region_id, address, postal_code, is_primary, created_at, updated_at
	`, addressID, employeeID, req.AddressType, req.RegionID, strings.TrimSpace(req.Address), nullableStr(req.PostalCode), req.IsPrimary).
		Scan(&a.ID, &a.EmployeeID, &a.AddressType, &a.RegionID, &a.Address, &a.PostalCode, &a.IsPrimary, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewAppError(domain.ErrNotFound, "ADDRESS_NOT_FOUND", "Alamat tidak ditemukan")
		}
		return nil, err
	}
	return &a, nil
}

func (r *EmployeeRepository) DeleteAddress(ctx context.Context, exec DBTX, employeeID, addressID string) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `DELETE FROM hr.employee_addresses WHERE id = $1::uuid AND employee_id = $2::uuid`, addressID, employeeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "ADDRESS_NOT_FOUND", "Alamat tidak ditemukan")
	}
	return nil
}

// Families (PTKP Dependents)
func (r *EmployeeRepository) ListFamilies(ctx context.Context, employeeID string) ([]domain.EmployeeFamily, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, employee_id::text, relation, full_name, birth_date::text, nik, phone, is_tax_dependent, is_emergency_contact, created_at, updated_at
		FROM hr.employee_families
		WHERE employee_id = $1::uuid
		ORDER BY created_at ASC
	`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.EmployeeFamily, 0)
	for rows.Next() {
		var f domain.EmployeeFamily
		if err := rows.Scan(&f.ID, &f.EmployeeID, &f.Relation, &f.FullName, &f.BirthDate, &f.NIK, &f.Phone, &f.IsTaxDependent, &f.IsEmergencyContact, &f.CreatedAt, &f.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *EmployeeRepository) CreateFamily(ctx context.Context, exec DBTX, employeeID string, req domain.UpsertFamilyRequest) (*domain.EmployeeFamily, error) {
	if exec == nil {
		exec = r.db
	}
	var f domain.EmployeeFamily
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.employee_families (employee_id, relation, full_name, birth_date, nik, phone, is_tax_dependent, is_emergency_contact)
		VALUES ($1::uuid, $2, $3, $4::date, $5, $6, $7, $8)
		RETURNING id::text, employee_id::text, relation, full_name, birth_date::text, nik, phone, is_tax_dependent, is_emergency_contact, created_at, updated_at
	`, employeeID, req.Relation, strings.TrimSpace(req.FullName), nullableStr(req.BirthDate), nullableStr(req.NIK), nullableStr(req.Phone), req.IsTaxDependent, req.IsEmergencyContact).Scan(
		&f.ID, &f.EmployeeID, &f.Relation, &f.FullName, &f.BirthDate, &f.NIK, &f.Phone, &f.IsTaxDependent, &f.IsEmergencyContact, &f.CreatedAt, &f.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create family member: %w", err)
	}
	return &f, nil
}

func (r *EmployeeRepository) UpdateFamily(ctx context.Context, exec DBTX, employeeID, familyID string, req domain.UpsertFamilyRequest) (*domain.EmployeeFamily, error) {
	if exec == nil {
		exec = r.db
	}
	var f domain.EmployeeFamily
	err := exec.QueryRow(ctx, `
		UPDATE hr.employee_families
		SET relation=$3, full_name=$4, birth_date=$5::date, nik=$6, phone=$7, is_tax_dependent=$8, is_emergency_contact=$9, updated_at=NOW()
		WHERE id=$1::uuid AND employee_id=$2::uuid
		RETURNING id::text, employee_id::text, relation, full_name, birth_date::text, nik, phone, is_tax_dependent, is_emergency_contact, created_at, updated_at
	`, familyID, employeeID, req.Relation, strings.TrimSpace(req.FullName), nullableStr(req.BirthDate), nullableStr(req.NIK), nullableStr(req.Phone), req.IsTaxDependent, req.IsEmergencyContact).
		Scan(&f.ID, &f.EmployeeID, &f.Relation, &f.FullName, &f.BirthDate, &f.NIK, &f.Phone, &f.IsTaxDependent, &f.IsEmergencyContact, &f.CreatedAt, &f.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewAppError(domain.ErrNotFound, "FAMILY_NOT_FOUND", "Data keluarga tidak ditemukan")
		}
		return nil, err
	}
	return &f, nil
}

func (r *EmployeeRepository) DeleteFamily(ctx context.Context, exec DBTX, employeeID, familyID string) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `DELETE FROM hr.employee_families WHERE id = $1::uuid AND employee_id = $2::uuid`, familyID, employeeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "FAMILY_NOT_FOUND", "Data keluarga tidak ditemukan")
	}
	return nil
}

// Job Positions, Levels & Employment Types
func (r *EmployeeRepository) ListJobPositions(ctx context.Context) ([]domain.JobPosition, error) {
	return r.listJobPositions(ctx, nil)
}

func (r *EmployeeRepository) listJobPositions(ctx context.Context, exec DBTX) ([]domain.JobPosition, error) {
	rows, err := r.q(exec).Query(ctx, `
		SELECT p.id, p.code, p.name, p.department_id, d.name, p.job_category, p.is_active, p.created_at, p.updated_at
		FROM hr.job_positions p
		LEFT JOIN master.departments d ON d.id = p.department_id
		ORDER BY p.name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.JobPosition, 0)
	for rows.Next() {
		var p domain.JobPosition
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.DepartmentID, &p.DepartmentName, &p.JobCategory, &p.IsActive, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *EmployeeRepository) UpdateJobPosition(ctx context.Context, exec DBTX, id int, req domain.UpsertJobPositionRequest) (*domain.JobPosition, error) {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `UPDATE hr.job_positions SET code=$2,name=$3,department_id=$4,job_category=$5,is_active=$6,updated_at=NOW() WHERE id=$1`,
		id, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name), req.DepartmentID, req.JobCategory, boolOrDefault(req.IsActive, true))
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_POSITION", "Kode posisi sudah digunakan")
		}
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.NewAppError(domain.ErrNotFound, "POSITION_NOT_FOUND", "Posisi tidak ditemukan")
	}
	list, err := r.listJobPositions(ctx, exec)
	if err != nil {
		return nil, err
	}
	for _, p := range list {
		if p.ID == id {
			return &p, nil
		}
	}
	return nil, domain.NewAppError(domain.ErrNotFound, "POSITION_NOT_FOUND", "Posisi tidak ditemukan")
}

func (r *EmployeeRepository) DeactivateJobPosition(ctx context.Context, exec DBTX, id int) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `UPDATE hr.job_positions SET is_active=false, updated_at=NOW() WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "POSITION_NOT_FOUND", "Posisi tidak ditemukan")
	}
	return nil
}
func (r *EmployeeRepository) CreateJobPosition(ctx context.Context, exec DBTX, req domain.UpsertJobPositionRequest) (*domain.JobPosition, error) {
	if exec == nil {
		exec = r.db
	}
	var id int
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.job_positions (code, name, department_id, job_category, is_active)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name), req.DepartmentID, req.JobCategory, boolOrDefault(req.IsActive, true)).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_POSITION", "Kode posisi sudah digunakan")
		}
		return nil, err
	}
	list, err := r.listJobPositions(ctx, exec)
	if err != nil {
		return nil, err
	}
	for _, p := range list {
		if p.ID == id {
			return &p, nil
		}
	}
	return nil, nil
}

func (r *EmployeeRepository) ListJobLevels(ctx context.Context) ([]domain.JobLevel, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, code, name, level_order, is_active, created_at, updated_at
		FROM hr.job_levels
		ORDER BY level_order ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.JobLevel, 0)
	for rows.Next() {
		var l domain.JobLevel
		if err := rows.Scan(&l.ID, &l.Code, &l.Name, &l.LevelOrder, &l.IsActive, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *EmployeeRepository) UpdateJobLevel(ctx context.Context, exec DBTX, id int, req domain.UpsertJobLevelRequest) (*domain.JobLevel, error) {
	if exec == nil {
		exec = r.db
	}
	var l domain.JobLevel
	err := exec.QueryRow(ctx, `UPDATE hr.job_levels SET code=$2,name=$3,level_order=$4,is_active=$5,updated_at=NOW() WHERE id=$1
		RETURNING id,code,name,level_order,is_active,created_at,updated_at`, id, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name), req.LevelOrder, boolOrDefault(req.IsActive, true)).
		Scan(&l.ID, &l.Code, &l.Name, &l.LevelOrder, &l.IsActive, &l.CreatedAt, &l.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.NewAppError(domain.ErrNotFound, "JOB_LEVEL_NOT_FOUND", "Level jabatan tidak ditemukan")
	}
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_LEVEL", "Kode level sudah digunakan")
		}
		return nil, err
	}
	return &l, nil
}

func (r *EmployeeRepository) DeactivateJobLevel(ctx context.Context, exec DBTX, id int) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `UPDATE hr.job_levels SET is_active=false, updated_at=NOW() WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "LEVEL_NOT_FOUND", "Level jabatan tidak ditemukan")
	}
	return nil
}
func (r *EmployeeRepository) CreateJobLevel(ctx context.Context, exec DBTX, req domain.UpsertJobLevelRequest) (*domain.JobLevel, error) {
	if exec == nil {
		exec = r.db
	}
	var l domain.JobLevel
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.job_levels (code, name, level_order, is_active)
		VALUES ($1, $2, $3, $4)
		RETURNING id, code, name, level_order, is_active, created_at, updated_at
	`, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name), req.LevelOrder, boolOrDefault(req.IsActive, true)).Scan(
		&l.ID, &l.Code, &l.Name, &l.LevelOrder, &l.IsActive, &l.CreatedAt, &l.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_LEVEL", "Kode atau urutan level sudah digunakan")
		}
		return nil, err
	}
	return &l, nil
}

func (r *EmployeeRepository) ListEmploymentTypes(ctx context.Context) ([]domain.EmploymentType, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, code, name, is_contract_based, is_active, created_at
		FROM hr.employment_types
		ORDER BY name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.EmploymentType, 0)
	for rows.Next() {
		var t domain.EmploymentType
		if err := rows.Scan(&t.ID, &t.Code, &t.Name, &t.IsContractBased, &t.IsActive, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *EmployeeRepository) UpdateEmploymentType(ctx context.Context, exec DBTX, id int, req domain.UpsertEmploymentTypeRequest) (*domain.EmploymentType, error) {
	if exec == nil {
		exec = r.db
	}
	var e domain.EmploymentType
	err := exec.QueryRow(ctx, `UPDATE hr.employment_types SET code=$2,name=$3,is_contract_based=$4,is_active=$5,updated_at=NOW() WHERE id=$1
		RETURNING id,code,name,is_contract_based,is_active,created_at`, id, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name), req.IsContractBased, boolOrDefault(req.IsActive, true)).
		Scan(&e.ID, &e.Code, &e.Name, &e.IsContractBased, &e.IsActive, &e.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.NewAppError(domain.ErrNotFound, "EMPLOYMENT_TYPE_NOT_FOUND", "Jenis ikatan kerja tidak ditemukan")
	}
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_EMP_TYPE", "Kode ikatan kerja sudah digunakan")
		}
		return nil, err
	}
	return &e, nil
}

func (r *EmployeeRepository) DeactivateEmploymentType(ctx context.Context, exec DBTX, id int) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `UPDATE hr.employment_types SET is_active=false WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "EMP_TYPE_NOT_FOUND", "Jenis ikatan kerja tidak ditemukan")
	}
	return nil
}
func (r *EmployeeRepository) CreateEmploymentType(ctx context.Context, exec DBTX, req domain.UpsertEmploymentTypeRequest) (*domain.EmploymentType, error) {
	if exec == nil {
		exec = r.db
	}
	var t domain.EmploymentType
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.employment_types (code, name, is_contract_based, is_active)
		VALUES ($1, $2, $3, $4)
		RETURNING id, code, name, is_contract_based, is_active, created_at
	`, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name), req.IsContractBased, boolOrDefault(req.IsActive, true)).Scan(
		&t.ID, &t.Code, &t.Name, &t.IsContractBased, &t.IsActive, &t.CreatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_EMP_TYPE", "Kode ikatan kerja sudah digunakan")
		}
		return nil, err
	}
	return &t, nil
}

// Assignments (1 primary active guard)
func (r *EmployeeRepository) ListAssignments(ctx context.Context, employeeID string) ([]domain.EmployeeAssignment, error) {
	rows, err := r.db.Query(ctx, `
		SELECT a.id::text, a.employee_id::text, a.outlet_id, o.code, o.name,
			   a.position_id, p.name, a.job_level_id, l.name,
			   a.is_primary, a.effective_from::text, a.effective_to::text, a.is_active, a.created_at, a.updated_at
		FROM hr.employee_assignments a
		JOIN master.outlets o ON o.id = a.outlet_id
		JOIN hr.job_positions p ON p.id = a.position_id
		LEFT JOIN hr.job_levels l ON l.id = a.job_level_id
		WHERE a.employee_id = $1::uuid
		ORDER BY a.is_primary DESC, a.is_active DESC, a.effective_from DESC
	`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.EmployeeAssignment, 0)
	for rows.Next() {
		var a domain.EmployeeAssignment
		if err := rows.Scan(
			&a.ID, &a.EmployeeID, &a.OutletID, &a.OutletCode, &a.OutletName,
			&a.PositionID, &a.PositionName, &a.JobLevelID, &a.JobLevelName,
			&a.IsPrimary, &a.EffectiveFrom, &a.EffectiveTo, &a.IsActive, &a.CreatedAt, &a.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *EmployeeRepository) GetAssignmentByID(ctx context.Context, employeeID, assignmentID string) (*domain.EmployeeAssignment, error) {
	return r.getAssignmentByID(ctx, r.db, employeeID, assignmentID)
}

func (r *EmployeeRepository) getAssignmentByID(ctx context.Context, exec DBTX, employeeID, assignmentID string) (*domain.EmployeeAssignment, error) {
	if exec == nil {
		exec = r.db
	}
	var a domain.EmployeeAssignment
	err := exec.QueryRow(ctx, `
		SELECT ea.id::text, ea.employee_id::text, ea.outlet_id, o.code, o.name,
		       ea.position_id, jp.name, ea.job_level_id, jl.name,
		       ea.is_primary, ea.effective_from::text, ea.effective_to::text, ea.is_active, ea.created_at, ea.updated_at
		FROM hr.employee_assignments ea
		JOIN master.outlets o ON o.id = ea.outlet_id
		JOIN hr.job_positions jp ON jp.id = ea.position_id
		LEFT JOIN hr.job_levels jl ON jl.id = ea.job_level_id
		WHERE ea.employee_id = $1::uuid AND ea.id = $2::uuid
	`, employeeID, assignmentID).Scan(
		&a.ID, &a.EmployeeID, &a.OutletID, &a.OutletCode, &a.OutletName,
		&a.PositionID, &a.PositionName, &a.JobLevelID, &a.JobLevelName,
		&a.IsPrimary, &a.EffectiveFrom, &a.EffectiveTo, &a.IsActive, &a.CreatedAt, &a.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.NewAppError(domain.ErrNotFound, "ASSIGNMENT_NOT_FOUND", "Penempatan karyawan tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *EmployeeRepository) CreateAssignment(ctx context.Context, exec DBTX, employeeID string, req domain.UpsertAssignmentRequest) (*domain.EmployeeAssignment, error) {
	if exec == nil {
		exec = r.db
	}
	isActive := boolOrDefault(req.IsActive, true)
	if req.IsPrimary && isActive {
		if _, err := exec.Exec(ctx, `
			UPDATE hr.employee_assignments
			SET is_primary = false,
			    effective_to = COALESCE(effective_to, $2::date),
			    updated_at = NOW()
			WHERE employee_id = $1::uuid AND is_primary = true AND is_active = true
		`, employeeID, req.EffectiveFrom); err != nil {
			return nil, err
		}
	}
	var id string
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.employee_assignments (employee_id, outlet_id, position_id, job_level_id, is_primary, effective_from, effective_to, is_active)
		VALUES ($1::uuid, $2, $3, $4, $5, $6::date, $7::date, $8)
		RETURNING id::text
	`, employeeID, req.OutletID, req.PositionID, nullableInt(req.JobLevelID), req.IsPrimary, req.EffectiveFrom, nullableStr(req.EffectiveTo), isActive).Scan(&id)
	if err != nil {
		if isForeignKeyViolation(err) || isCheckViolation(err) {
			return nil, domain.NewAppError(domain.ErrValidation, "INVALID_ASSIGNMENT", "Data penempatan cabang/posisi atau tanggal tidak valid")
		}
		return nil, err
	}
	if req.IsPrimary && isActive {
		if _, err := exec.Exec(ctx, `UPDATE hr.employees SET home_outlet_id = $2, updated_at = NOW() WHERE id = $1::uuid`, employeeID, req.OutletID); err != nil {
			return nil, err
		}
	}
	return r.getAssignmentByID(ctx, exec, employeeID, id)
}

func (r *EmployeeRepository) UpdateAssignment(ctx context.Context, exec DBTX, employeeID, assignmentID string, req domain.UpsertAssignmentRequest) (*domain.EmployeeAssignment, error) {
	if exec == nil {
		exec = r.db
	}
	isActive := boolOrDefault(req.IsActive, true)
	if req.IsPrimary && isActive {
		if _, err := exec.Exec(ctx, `
			UPDATE hr.employee_assignments
			SET is_primary = false,
			    effective_to = COALESCE(effective_to, $2::date),
			    updated_at = NOW()
			WHERE employee_id = $1::uuid AND is_primary = true AND is_active = true AND id <> $3::uuid
		`, employeeID, req.EffectiveFrom, assignmentID); err != nil {
			return nil, err
		}
	}
	tag, err := exec.Exec(ctx, `
		UPDATE hr.employee_assignments
		SET outlet_id=$3, position_id=$4, job_level_id=$5, is_primary=$6, effective_from=$7::date, effective_to=$8::date, is_active=$9, updated_at=NOW()
		WHERE id=$1::uuid AND employee_id=$2::uuid
	`, assignmentID, employeeID, req.OutletID, req.PositionID, nullableInt(req.JobLevelID), req.IsPrimary, req.EffectiveFrom, nullableStr(req.EffectiveTo), isActive)
	if err != nil {
		if isForeignKeyViolation(err) || isCheckViolation(err) {
			return nil, domain.NewAppError(domain.ErrValidation, "INVALID_ASSIGNMENT", "Data penempatan cabang/posisi atau tanggal tidak valid")
		}
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.NewAppError(domain.ErrNotFound, "ASSIGNMENT_NOT_FOUND", "Penempatan karyawan tidak ditemukan")
	}
	if req.IsPrimary && isActive {
		if _, err := exec.Exec(ctx, `UPDATE hr.employees SET home_outlet_id = $2, updated_at = NOW() WHERE id = $1::uuid`, employeeID, req.OutletID); err != nil {
			return nil, err
		}
	}
	return r.getAssignmentByID(ctx, exec, employeeID, assignmentID)
}

func (r *EmployeeRepository) DeleteAssignment(ctx context.Context, exec DBTX, employeeID, assignmentID string) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `DELETE FROM hr.employee_assignments WHERE id=$1::uuid AND employee_id=$2::uuid`, assignmentID, employeeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "ASSIGNMENT_NOT_FOUND", "Penempatan karyawan tidak ditemukan")
	}
	return nil
}

// Contracts & Renewal
func (r *EmployeeRepository) ListContracts(ctx context.Context, employeeID *string, expiringWithinDays *int) ([]domain.EmployeeContract, error) {
	return r.listContracts(ctx, nil, employeeID, expiringWithinDays)
}

func (r *EmployeeRepository) listContracts(ctx context.Context, exec DBTX, employeeID *string, expiringWithinDays *int) ([]domain.EmployeeContract, error) {
	rows, err := r.q(exec).Query(ctx, `
		SELECT c.id::text, c.employee_id::text, e.full_name, c.employment_type_id, et.name,
			   c.contract_number, c.start_date::text, c.end_date::text, c.renewal_count,
			   c.status, c.document_url, c.created_at, c.updated_at
		FROM hr.employee_contracts c
		JOIN hr.employees e ON e.id = c.employee_id
		JOIN hr.employment_types et ON et.id = c.employment_type_id
		WHERE ($1::uuid IS NULL OR c.employee_id = $1::uuid)
		  AND ($2::int IS NULL OR (c.status = 'ACTIVE' AND c.end_date IS NOT NULL AND c.end_date <= CURRENT_DATE + make_interval(days => $2)))
		ORDER BY c.start_date DESC
	`, employeeID, expiringWithinDays)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.EmployeeContract, 0)
	for rows.Next() {
		var c domain.EmployeeContract
		if err := rows.Scan(
			&c.ID, &c.EmployeeID, &c.EmployeeName, &c.EmploymentTypeID, &c.EmploymentTypeName,
			&c.ContractNumber, &c.StartDate, &c.EndDate, &c.RenewalCount,
			&c.Status, &c.DocumentURL, &c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *EmployeeRepository) GetContractByID(ctx context.Context, employeeID, contractID string) (*domain.EmployeeContract, error) {
	return r.getContractByID(ctx, nil, employeeID, contractID)
}

func (r *EmployeeRepository) getContractByID(ctx context.Context, exec DBTX, employeeID, contractID string) (*domain.EmployeeContract, error) {
	list, err := r.listContracts(ctx, exec, &employeeID, nil)
	if err != nil {
		return nil, err
	}
	for _, c := range list {
		if c.ID == contractID {
			return &c, nil
		}
	}
	return nil, domain.NewAppError(domain.ErrNotFound, "CONTRACT_NOT_FOUND", "Kontrak karyawan tidak ditemukan")
}

func (r *EmployeeRepository) CreateContract(ctx context.Context, exec DBTX, employeeID string, req domain.UpsertContractRequest) (*domain.EmployeeContract, error) {
	if exec == nil {
		exec = r.db
	}
	renewalCount := 0
	if req.RenewFromID != nil && strings.TrimSpace(*req.RenewFromID) != "" {
		var prevCount int
		if err := exec.QueryRow(ctx, `
			UPDATE hr.employee_contracts
			SET status = 'RENEWED', updated_at = NOW()
			WHERE id = $1::uuid AND employee_id = $2::uuid
			RETURNING renewal_count
		`, strings.TrimSpace(*req.RenewFromID), employeeID).Scan(&prevCount); err != nil {
			return nil, domain.NewAppError(domain.ErrNotFound, "CONTRACT_NOT_FOUND", "Kontrak sebelumnya tidak ditemukan")
		}
		renewalCount = prevCount + 1
	}
	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = "ACTIVE"
	}
	var id string
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.employee_contracts (employee_id, employment_type_id, contract_number, start_date, end_date, renewal_count, status, document_url)
		VALUES ($1::uuid, $2, $3, $4::date, $5::date, $6, $7, $8)
		RETURNING id::text
	`, employeeID, req.EmploymentTypeID, nullableStr(req.ContractNumber), req.StartDate, nullableStr(req.EndDate), renewalCount, status, nullableStr(req.DocumentURL)).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_CONTRACT", "Nomor kontrak sudah terdaftar")
		}
		return nil, err
	}
	return r.getContractByID(ctx, exec, employeeID, id)
}

func (r *EmployeeRepository) UpdateContract(ctx context.Context, exec DBTX, employeeID, contractID string, req domain.UpsertContractRequest) (*domain.EmployeeContract, error) {
	if exec == nil {
		exec = r.db
	}
	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = "ACTIVE"
	}
	tag, err := exec.Exec(ctx, `
		UPDATE hr.employee_contracts
		SET employment_type_id=$3, contract_number=$4, start_date=$5::date, end_date=$6::date, status=$7, document_url=$8, updated_at=NOW()
		WHERE id=$1::uuid AND employee_id=$2::uuid
	`, contractID, employeeID, req.EmploymentTypeID, nullableStr(req.ContractNumber), req.StartDate, nullableStr(req.EndDate), status, nullableStr(req.DocumentURL))
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_CONTRACT", "Nomor kontrak sudah terdaftar")
		}
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.NewAppError(domain.ErrNotFound, "CONTRACT_NOT_FOUND", "Kontrak karyawan tidak ditemukan")
	}
	return r.getContractByID(ctx, exec, employeeID, contractID)
}

func (r *EmployeeRepository) DeleteContract(ctx context.Context, exec DBTX, employeeID, contractID string) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `DELETE FROM hr.employee_contracts WHERE id=$1::uuid AND employee_id=$2::uuid`, contractID, employeeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "CONTRACT_NOT_FOUND", "Kontrak karyawan tidak ditemukan")
	}
	return nil
}

// Salaries, Grades & Allowances
func (r *EmployeeRepository) ListSalaryGrades(ctx context.Context) ([]domain.SalaryGrade, error) {
	return r.listSalaryGrades(ctx, nil)
}

func (r *EmployeeRepository) listSalaryGrades(ctx context.Context, exec DBTX) ([]domain.SalaryGrade, error) {
	rows, err := r.q(exec).Query(ctx, `
		SELECT sg.id, sg.code, sg.position_id, p.name, sg.job_level_id, l.name,
			   sg.min_salary, sg.max_salary, sg.currency_id, sg.is_active, sg.created_at, sg.updated_at
		FROM hr.salary_grades sg
		LEFT JOIN hr.job_positions p ON p.id = sg.position_id
		LEFT JOIN hr.job_levels l ON l.id = sg.job_level_id
		ORDER BY sg.code ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.SalaryGrade, 0)
	for rows.Next() {
		var s domain.SalaryGrade
		if err := rows.Scan(
			&s.ID, &s.Code, &s.PositionID, &s.PositionName, &s.JobLevelID, &s.JobLevelName,
			&s.MinSalary, &s.MaxSalary, &s.CurrencyID, &s.IsActive, &s.CreatedAt, &s.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *EmployeeRepository) UpdateSalaryGrade(ctx context.Context, exec DBTX, id int, req domain.UpsertSalaryGradeRequest) (*domain.SalaryGrade, error) {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `UPDATE hr.salary_grades SET code=$2,position_id=$3,job_level_id=$4,min_salary=$5,max_salary=$6,currency_id=$7,is_active=$8,updated_at=NOW() WHERE id=$1`,
		id, strings.ToUpper(strings.TrimSpace(req.Code)), nullableInt(req.PositionID), nullableInt(req.JobLevelID), req.MinSalary, req.MaxSalary, req.CurrencyID, boolOrDefault(req.IsActive, true))
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_SALARY_GRADE", "Kode grade gaji sudah digunakan")
		}
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.NewAppError(domain.ErrNotFound, "SALARY_GRADE_NOT_FOUND", "Grade gaji tidak ditemukan")
	}
	list, err := r.listSalaryGrades(ctx, exec)
	if err != nil {
		return nil, err
	}
	for _, g := range list {
		if g.ID == id {
			return &g, nil
		}
	}
	return nil, domain.NewAppError(domain.ErrNotFound, "SALARY_GRADE_NOT_FOUND", "Grade gaji tidak ditemukan")
}

func (r *EmployeeRepository) DeactivateSalaryGrade(ctx context.Context, exec DBTX, id int) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `UPDATE hr.salary_grades SET is_active=false, updated_at=NOW() WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "SALARY_GRADE_NOT_FOUND", "Grade gaji tidak ditemukan")
	}
	return nil
}
func (r *EmployeeRepository) CreateSalaryGrade(ctx context.Context, exec DBTX, req domain.UpsertSalaryGradeRequest) (*domain.SalaryGrade, error) {
	if exec == nil {
		exec = r.db
	}
	var id int
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.salary_grades (code, position_id, job_level_id, min_salary, max_salary, currency_id, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id
	`, strings.ToUpper(strings.TrimSpace(req.Code)), nullableInt(req.PositionID), nullableInt(req.JobLevelID), req.MinSalary, req.MaxSalary, req.CurrencyID, boolOrDefault(req.IsActive, true)).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_SALARY_GRADE", "Kode grade gaji sudah digunakan")
		}
		return nil, err
	}
	list, err := r.listSalaryGrades(ctx, exec)
	if err != nil {
		return nil, err
	}
	for _, g := range list {
		if g.ID == id {
			return &g, nil
		}
	}
	return nil, nil
}

func (r *EmployeeRepository) GetSalaryGradeByID(ctx context.Context, id int) (*domain.SalaryGrade, error) {
	list, err := r.listSalaryGrades(ctx, nil)
	if err != nil {
		return nil, err
	}
	for _, g := range list {
		if g.ID == id {
			return &g, nil
		}
	}
	return nil, nil
}

func (r *EmployeeRepository) ListEmployeeSalaries(ctx context.Context, employeeID string) ([]domain.EmployeeSalary, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, employee_id::text, salary_grade_id, basic_salary, currency_id,
			   effective_from::text, effective_to::text, is_active, created_at, updated_at
		FROM hr.employee_salaries
		WHERE employee_id = $1::uuid
		ORDER BY is_active DESC, effective_from DESC
	`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.EmployeeSalary, 0)
	for rows.Next() {
		var s domain.EmployeeSalary
		if err := rows.Scan(
			&s.ID, &s.EmployeeID, &s.SalaryGradeID, &s.BasicSalary, &s.CurrencyID,
			&s.EffectiveFrom, &s.EffectiveTo, &s.IsActive, &s.CreatedAt, &s.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *EmployeeRepository) GetEmployeeSalaryByID(ctx context.Context, employeeID, salaryID string) (*domain.EmployeeSalary, error) {
	var s domain.EmployeeSalary
	err := r.db.QueryRow(ctx, `
		SELECT id::text, employee_id::text, salary_grade_id, basic_salary, currency_id,
			   effective_from::text, effective_to::text, is_active, created_at, updated_at
		FROM hr.employee_salaries WHERE id=$1::uuid AND employee_id=$2::uuid
	`, salaryID, employeeID).Scan(&s.ID, &s.EmployeeID, &s.SalaryGradeID, &s.BasicSalary, &s.CurrencyID, &s.EffectiveFrom, &s.EffectiveTo, &s.IsActive, &s.CreatedAt, &s.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.NewAppError(domain.ErrNotFound, "SALARY_NOT_FOUND", "Riwayat gaji tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *EmployeeRepository) CreateEmployeeSalary(ctx context.Context, exec DBTX, employeeID string, req domain.UpsertEmployeeSalaryRequest) (*domain.EmployeeSalary, error) {
	if exec == nil {
		exec = r.db
	}
	isActive := boolOrDefault(req.IsActive, true)
	if isActive {
		if _, err := exec.Exec(ctx, `
			UPDATE hr.employee_salaries
			SET is_active = false, effective_to = COALESCE(effective_to, $2::date), updated_at = NOW()
			WHERE employee_id = $1::uuid AND is_active = true
		`, employeeID, req.EffectiveFrom); err != nil {
			return nil, err
		}
	}
	var s domain.EmployeeSalary
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.employee_salaries (employee_id, salary_grade_id, basic_salary, currency_id, effective_from, effective_to, is_active)
		VALUES ($1::uuid, $2, $3, $4, $5::date, $6::date, $7)
		RETURNING id::text, employee_id::text, salary_grade_id, basic_salary, currency_id,
				  effective_from::text, effective_to::text, is_active, created_at, updated_at
	`, employeeID, nullableInt(req.SalaryGradeID), req.BasicSalary, req.CurrencyID, req.EffectiveFrom, nullableStr(req.EffectiveTo), isActive).Scan(
		&s.ID, &s.EmployeeID, &s.SalaryGradeID, &s.BasicSalary, &s.CurrencyID,
		&s.EffectiveFrom, &s.EffectiveTo, &s.IsActive, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *EmployeeRepository) UpdateEmployeeSalary(ctx context.Context, exec DBTX, employeeID, salaryID string, req domain.UpsertEmployeeSalaryRequest) (*domain.EmployeeSalary, error) {
	if exec == nil {
		exec = r.db
	}
	isActive := boolOrDefault(req.IsActive, true)
	if isActive {
		if _, err := exec.Exec(ctx, `UPDATE hr.employee_salaries SET is_active = false, effective_to = COALESCE(effective_to, $3::date), updated_at = NOW() WHERE employee_id = $1::uuid AND is_active = true AND id <> $2::uuid`, employeeID, salaryID, req.EffectiveFrom); err != nil {
			return nil, err
		}
	}
	var s domain.EmployeeSalary
	err := exec.QueryRow(ctx, `
		UPDATE hr.employee_salaries
		SET salary_grade_id=$3, basic_salary=$4, currency_id=$5, effective_from=$6::date, effective_to=$7::date, is_active=$8, updated_at=NOW()
		WHERE id=$1::uuid AND employee_id=$2::uuid
		RETURNING id::text, employee_id::text, salary_grade_id, basic_salary, currency_id,
				  effective_from::text, effective_to::text, is_active, created_at, updated_at
	`, salaryID, employeeID, nullableInt(req.SalaryGradeID), req.BasicSalary, req.CurrencyID, req.EffectiveFrom, nullableStr(req.EffectiveTo), isActive).Scan(
		&s.ID, &s.EmployeeID, &s.SalaryGradeID, &s.BasicSalary, &s.CurrencyID,
		&s.EffectiveFrom, &s.EffectiveTo, &s.IsActive, &s.CreatedAt, &s.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.NewAppError(domain.ErrNotFound, "SALARY_NOT_FOUND", "Riwayat gaji tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *EmployeeRepository) DeleteEmployeeSalary(ctx context.Context, exec DBTX, employeeID, salaryID string) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `DELETE FROM hr.employee_salaries WHERE id=$1::uuid AND employee_id=$2::uuid`, salaryID, employeeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "SALARY_NOT_FOUND", "Riwayat gaji tidak ditemukan")
	}
	return nil
}

func (r *EmployeeRepository) ListAllowanceTypes(ctx context.Context) ([]domain.AllowanceType, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, code, name, allowance_category, is_taxable, is_active, created_at, updated_at
		FROM hr.allowance_types
		ORDER BY name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.AllowanceType, 0)
	for rows.Next() {
		var a domain.AllowanceType
		if err := rows.Scan(&a.ID, &a.Code, &a.Name, &a.AllowanceCategory, &a.IsTaxable, &a.IsActive, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *EmployeeRepository) UpdateAllowanceType(ctx context.Context, exec DBTX, id int, req domain.UpsertAllowanceTypeRequest) (*domain.AllowanceType, error) {
	if exec == nil {
		exec = r.db
	}
	var a domain.AllowanceType
	err := exec.QueryRow(ctx, `UPDATE hr.allowance_types SET code=$2,name=$3,allowance_category=$4,is_taxable=$5,is_active=$6,updated_at=NOW() WHERE id=$1
		RETURNING id,code,name,allowance_category,is_taxable,is_active,created_at,updated_at`, id, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name), req.AllowanceCategory, req.IsTaxable, boolOrDefault(req.IsActive, true)).
		Scan(&a.ID, &a.Code, &a.Name, &a.AllowanceCategory, &a.IsTaxable, &a.IsActive, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.NewAppError(domain.ErrNotFound, "ALLOWANCE_TYPE_NOT_FOUND", "Tipe tunjangan tidak ditemukan")
	}
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_ALLOWANCE_TYPE", "Kode tipe tunjangan sudah digunakan")
		}
		return nil, err
	}
	return &a, nil
}

func (r *EmployeeRepository) DeactivateAllowanceType(ctx context.Context, exec DBTX, id int) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `UPDATE hr.allowance_types SET is_active=false, updated_at=NOW() WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "ALLOWANCE_TYPE_NOT_FOUND", "Tipe tunjangan tidak ditemukan")
	}
	return nil
}
func (r *EmployeeRepository) CreateAllowanceType(ctx context.Context, exec DBTX, req domain.UpsertAllowanceTypeRequest) (*domain.AllowanceType, error) {
	if exec == nil {
		exec = r.db
	}
	var a domain.AllowanceType
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.allowance_types (code, name, allowance_category, is_taxable, is_active)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, code, name, allowance_category, is_taxable, is_active, created_at, updated_at
	`, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name), req.AllowanceCategory, boolOrDefault(req.IsTaxable, true), boolOrDefault(req.IsActive, true)).Scan(
		&a.ID, &a.Code, &a.Name, &a.AllowanceCategory, &a.IsTaxable, &a.IsActive, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_ALLOWANCE_TYPE", "Kode jenis tunjangan sudah digunakan")
		}
		return nil, err
	}
	return &a, nil
}

func (r *EmployeeRepository) ListEmployeeAllowances(ctx context.Context, employeeID string) ([]domain.EmployeeAllowance, error) {
	return r.listEmployeeAllowances(ctx, nil, employeeID)
}

func (r *EmployeeRepository) listEmployeeAllowances(ctx context.Context, exec DBTX, employeeID string) ([]domain.EmployeeAllowance, error) {
	rows, err := r.q(exec).Query(ctx, `
		SELECT ea.id::text, ea.employee_id::text, ea.allowance_type_id, at.code, at.name, at.is_taxable,
			   ea.amount, ea.currency_id, ea.effective_from::text, ea.effective_to::text, ea.is_active, ea.created_at, ea.updated_at
		FROM hr.employee_allowances ea
		JOIN hr.allowance_types at ON at.id = ea.allowance_type_id
		WHERE ea.employee_id = $1::uuid
		ORDER BY ea.is_active DESC, ea.effective_from DESC
	`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.EmployeeAllowance, 0)
	for rows.Next() {
		var a domain.EmployeeAllowance
		if err := rows.Scan(
			&a.ID, &a.EmployeeID, &a.AllowanceTypeID, &a.AllowanceTypeCode, &a.AllowanceTypeName, &a.IsTaxable,
			&a.Amount, &a.CurrencyID, &a.EffectiveFrom, &a.EffectiveTo, &a.IsActive, &a.CreatedAt, &a.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *EmployeeRepository) GetEmployeeAllowanceByID(ctx context.Context, employeeID, allowanceID string) (*domain.EmployeeAllowance, error) {
	return r.getEmployeeAllowanceByID(ctx, nil, employeeID, allowanceID)
}

func (r *EmployeeRepository) getEmployeeAllowanceByID(ctx context.Context, exec DBTX, employeeID, allowanceID string) (*domain.EmployeeAllowance, error) {
	list, err := r.listEmployeeAllowances(ctx, exec, employeeID)
	if err != nil {
		return nil, err
	}
	for _, a := range list {
		if a.ID == allowanceID {
			return &a, nil
		}
	}
	return nil, domain.NewAppError(domain.ErrNotFound, "ALLOWANCE_NOT_FOUND", "Tunjangan karyawan tidak ditemukan")
}

func (r *EmployeeRepository) CreateEmployeeAllowance(ctx context.Context, exec DBTX, employeeID string, req domain.UpsertEmployeeAllowanceRequest) (*domain.EmployeeAllowance, error) {
	if exec == nil {
		exec = r.db
	}
	var id string
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.employee_allowances (employee_id, allowance_type_id, amount, currency_id, effective_from, effective_to, is_active)
		VALUES ($1::uuid, $2, $3, $4, $5::date, $6::date, $7)
		RETURNING id::text
	`, employeeID, req.AllowanceTypeID, req.Amount, req.CurrencyID, req.EffectiveFrom, nullableStr(req.EffectiveTo), boolOrDefault(req.IsActive, true)).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.getEmployeeAllowanceByID(ctx, exec, employeeID, id)
}

func (r *EmployeeRepository) UpdateEmployeeAllowance(ctx context.Context, exec DBTX, employeeID, allowanceID string, req domain.UpsertEmployeeAllowanceRequest) (*domain.EmployeeAllowance, error) {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `
		UPDATE hr.employee_allowances SET allowance_type_id=$3, amount=$4, currency_id=$5, effective_from=$6::date, effective_to=$7::date, is_active=$8, updated_at=NOW()
		WHERE id=$1::uuid AND employee_id=$2::uuid
	`, allowanceID, employeeID, req.AllowanceTypeID, req.Amount, req.CurrencyID, req.EffectiveFrom, nullableStr(req.EffectiveTo), boolOrDefault(req.IsActive, true))
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.NewAppError(domain.ErrNotFound, "ALLOWANCE_NOT_FOUND", "Tunjangan karyawan tidak ditemukan")
	}
	return r.getEmployeeAllowanceByID(ctx, exec, employeeID, allowanceID)
}

func (r *EmployeeRepository) DeleteEmployeeAllowance(ctx context.Context, exec DBTX, employeeID, allowanceID string) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `DELETE FROM hr.employee_allowances WHERE id=$1::uuid AND employee_id=$2::uuid`, allowanceID, employeeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "ALLOWANCE_NOT_FOUND", "Tunjangan karyawan tidak ditemukan")
	}
	return nil
}

// Commission Eligibility, Performance, Disciplinary & Offboarding
func (r *EmployeeRepository) ListCommissionRules(ctx context.Context) ([]domain.CommissionEligibilityRule, error) {
	return r.listCommissionRules(ctx, nil)
}

func (r *EmployeeRepository) listCommissionRules(ctx context.Context, exec DBTX) ([]domain.CommissionEligibilityRule, error) {
	rows, err := r.q(exec).Query(ctx, `
		SELECT cr.id, cr.code, cr.name, cr.role_type, cr.position_id, jp.name,
			   cr.min_tenure_months, COALESCE(cr.min_target_amount, 0), cr.is_active, cr.created_at, cr.updated_at
		FROM hr.commission_eligibility_rules cr
		LEFT JOIN hr.job_positions jp ON jp.id = cr.position_id
		ORDER BY cr.role_type ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.CommissionEligibilityRule, 0)
	for rows.Next() {
		var c domain.CommissionEligibilityRule
		if err := rows.Scan(
			&c.ID, &c.Code, &c.Name, &c.RoleType, &c.PositionID, &c.PositionName,
			&c.MinTenureMonths, &c.MinTargetAmount, &c.IsActive, &c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *EmployeeRepository) UpdateCommissionRule(ctx context.Context, exec DBTX, id int, req domain.UpsertCommissionRuleRequest) (*domain.CommissionEligibilityRule, error) {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `UPDATE hr.commission_eligibility_rules SET code=$2,name=$3,role_type=$4,position_id=$5,min_tenure_months=$6,min_target_amount=$7,is_active=$8,updated_at=NOW() WHERE id=$1`,
		id, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name), req.RoleType, nullableInt(req.PositionID), req.MinTenureMonths, req.MinTargetAmount, boolOrDefault(req.IsActive, true))
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_COMM_RULE", "Kode aturan komisi sudah digunakan")
		}
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.NewAppError(domain.ErrNotFound, "COMM_RULE_NOT_FOUND", "Aturan komisi tidak ditemukan")
	}
	list, err := r.listCommissionRules(ctx, exec)
	if err != nil {
		return nil, err
	}
	for _, c := range list {
		if c.ID == id {
			return &c, nil
		}
	}
	return nil, domain.NewAppError(domain.ErrNotFound, "COMM_RULE_NOT_FOUND", "Aturan komisi tidak ditemukan")
}

func (r *EmployeeRepository) DeactivateCommissionRule(ctx context.Context, exec DBTX, id int) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `UPDATE hr.commission_eligibility_rules SET is_active=false, updated_at=NOW() WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "COMM_RULE_NOT_FOUND", "Aturan komisi tidak ditemukan")
	}
	return nil
}
func (r *EmployeeRepository) CreateCommissionRule(ctx context.Context, exec DBTX, req domain.UpsertCommissionRuleRequest) (*domain.CommissionEligibilityRule, error) {
	if exec == nil {
		exec = r.db
	}
	var id int
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.commission_eligibility_rules (code, name, role_type, position_id, min_tenure_months, min_target_amount, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id
	`, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name), req.RoleType, nullableInt(req.PositionID), req.MinTenureMonths, req.MinTargetAmount, boolOrDefault(req.IsActive, true)).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_COMM_RULE", "Kode aturan komisi sudah digunakan")
		}
		return nil, err
	}
	list, err := r.listCommissionRules(ctx, exec)
	if err != nil {
		return nil, err
	}
	for _, c := range list {
		if c.ID == id {
			return &c, nil
		}
	}
	return nil, nil
}

func (r *EmployeeRepository) ListAppraisals(ctx context.Context, employeeID string) ([]domain.PerformanceAppraisal, error) {
	return r.listAppraisals(ctx, nil, employeeID)
}

func (r *EmployeeRepository) listAppraisals(ctx context.Context, exec DBTX, employeeID string) ([]domain.PerformanceAppraisal, error) {
	rows, err := r.q(exec).Query(ctx, `
		SELECT pa.id::text, pa.employee_id::text, pa.reviewer_employee_id::text, rev.full_name,
			   pa.appraisal_period, pa.score, pa.rating, pa.notes, pa.reviewed_at, pa.created_at
		FROM hr.performance_appraisals pa
		LEFT JOIN hr.employees rev ON rev.id = pa.reviewer_employee_id
		WHERE pa.employee_id = $1::uuid
		ORDER BY pa.created_at DESC
	`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.PerformanceAppraisal, 0)
	for rows.Next() {
		var p domain.PerformanceAppraisal
		if err := rows.Scan(&p.ID, &p.EmployeeID, &p.ReviewerEmployeeID, &p.ReviewerName, &p.AppraisalPeriod, &p.Score, &p.Rating, &p.Notes, &p.ReviewedAt, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *EmployeeRepository) GetAppraisalByID(ctx context.Context, employeeID, id string) (*domain.PerformanceAppraisal, error) {
	return r.getAppraisalByID(ctx, nil, employeeID, id)
}

func (r *EmployeeRepository) getAppraisalByID(ctx context.Context, exec DBTX, employeeID, id string) (*domain.PerformanceAppraisal, error) {
	list, err := r.listAppraisals(ctx, exec, employeeID)
	if err != nil {
		return nil, err
	}
	for _, a := range list {
		if a.ID == id {
			return &a, nil
		}
	}
	return nil, domain.NewAppError(domain.ErrNotFound, "APPRAISAL_NOT_FOUND", "Data appraisal tidak ditemukan")
}
func (r *EmployeeRepository) CreateAppraisal(ctx context.Context, exec DBTX, employeeID string, req domain.CreateAppraisalRequest) (*domain.PerformanceAppraisal, error) {
	if exec == nil {
		exec = r.db
	}
	var id string
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.performance_appraisals (employee_id, reviewer_employee_id, appraisal_period, score, rating, notes, reviewed_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, NOW())
		RETURNING id::text
	`, employeeID, nullableStr(req.ReviewerEmployeeID), strings.TrimSpace(req.AppraisalPeriod), req.Score, nullableStr(req.Rating), nullableStr(req.Notes)).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.getAppraisalByID(ctx, exec, employeeID, id)
}
func (r *EmployeeRepository) UpdateAppraisal(ctx context.Context, exec DBTX, employeeID, id string, req domain.CreateAppraisalRequest) (*domain.PerformanceAppraisal, error) {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `UPDATE hr.performance_appraisals SET reviewer_employee_id=$3::uuid, appraisal_period=$4, score=$5, rating=$6, notes=$7 WHERE id=$1::uuid AND employee_id=$2::uuid`, id, employeeID, nullableStr(req.ReviewerEmployeeID), strings.TrimSpace(req.AppraisalPeriod), req.Score, nullableStr(req.Rating), nullableStr(req.Notes))
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.NewAppError(domain.ErrNotFound, "APPRAISAL_NOT_FOUND", "Data appraisal tidak ditemukan")
	}
	return r.getAppraisalByID(ctx, exec, employeeID, id)
}
func (r *EmployeeRepository) DeleteAppraisal(ctx context.Context, exec DBTX, employeeID, id string) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `DELETE FROM hr.performance_appraisals WHERE id=$1::uuid AND employee_id=$2::uuid`, id, employeeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "APPRAISAL_NOT_FOUND", "Data appraisal tidak ditemukan")
	}
	return nil
}

func (r *EmployeeRepository) ListDisciplinaryActions(ctx context.Context, employeeID string) ([]domain.DisciplinaryAction, error) {
	return r.listDisciplinaryActions(ctx, nil, employeeID)
}

func (r *EmployeeRepository) listDisciplinaryActions(ctx context.Context, exec DBTX, employeeID string) ([]domain.DisciplinaryAction, error) {
	rows, err := r.q(exec).Query(ctx, `
		SELECT da.id::text, da.employee_id::text, da.action_type, da.reason, da.action_date::text,
			   da.issued_by_employee_id::text, iss.full_name, da.document_url, da.created_at
		FROM hr.disciplinary_actions da
		LEFT JOIN hr.employees iss ON iss.id = da.issued_by_employee_id
		WHERE da.employee_id = $1::uuid
		ORDER BY da.action_date DESC
	`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.DisciplinaryAction, 0)
	for rows.Next() {
		var d domain.DisciplinaryAction
		if err := rows.Scan(&d.ID, &d.EmployeeID, &d.ActionType, &d.Reason, &d.ActionDate, &d.IssuedByEmployeeID, &d.IssuedByName, &d.DocumentURL, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *EmployeeRepository) GetDisciplinaryActionByID(ctx context.Context, employeeID, id string) (*domain.DisciplinaryAction, error) {
	return r.getDisciplinaryActionByID(ctx, nil, employeeID, id)
}

func (r *EmployeeRepository) getDisciplinaryActionByID(ctx context.Context, exec DBTX, employeeID, id string) (*domain.DisciplinaryAction, error) {
	list, err := r.listDisciplinaryActions(ctx, exec, employeeID)
	if err != nil {
		return nil, err
	}
	for _, d := range list {
		if d.ID == id {
			return &d, nil
		}
	}
	return nil, domain.NewAppError(domain.ErrNotFound, "DISCIPLINARY_NOT_FOUND", "Data tindakan disipliner tidak ditemukan")
}
func (r *EmployeeRepository) CreateDisciplinaryAction(ctx context.Context, exec DBTX, employeeID string, req domain.CreateDisciplinaryRequest) (*domain.DisciplinaryAction, error) {
	if exec == nil {
		exec = r.db
	}
	var id string
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.disciplinary_actions (employee_id, action_type, reason, action_date, issued_by_employee_id, document_url)
		VALUES ($1::uuid, $2, $3, $4::date, $5::uuid, $6)
		RETURNING id::text
	`, employeeID, req.ActionType, strings.TrimSpace(req.Reason), req.ActionDate, nullableStr(req.IssuedByEmployeeID), nullableStr(req.DocumentURL)).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.getDisciplinaryActionByID(ctx, exec, employeeID, id)
}
func (r *EmployeeRepository) UpdateDisciplinaryAction(ctx context.Context, exec DBTX, employeeID, id string, req domain.CreateDisciplinaryRequest) (*domain.DisciplinaryAction, error) {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `UPDATE hr.disciplinary_actions SET action_type=$3, reason=$4, action_date=$5::date, issued_by_employee_id=$6::uuid, document_url=$7 WHERE id=$1::uuid AND employee_id=$2::uuid`, id, employeeID, req.ActionType, strings.TrimSpace(req.Reason), req.ActionDate, nullableStr(req.IssuedByEmployeeID), nullableStr(req.DocumentURL))
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, domain.NewAppError(domain.ErrNotFound, "DISCIPLINARY_NOT_FOUND", "Data tindakan disipliner tidak ditemukan")
	}
	return r.getDisciplinaryActionByID(ctx, exec, employeeID, id)
}
func (r *EmployeeRepository) DeleteDisciplinaryAction(ctx context.Context, exec DBTX, employeeID, id string) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `DELETE FROM hr.disciplinary_actions WHERE id=$1::uuid AND employee_id=$2::uuid`, id, employeeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "DISCIPLINARY_NOT_FOUND", "Data tindakan disipliner tidak ditemukan")
	}
	return nil
}

func (r *EmployeeRepository) ListTerminationReasons(ctx context.Context) ([]domain.TerminationReason, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, code, name, reason_category, is_active, created_at
		FROM hr.termination_reasons
		ORDER BY name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.TerminationReason, 0)
	for rows.Next() {
		var tr domain.TerminationReason
		if err := rows.Scan(&tr.ID, &tr.Code, &tr.Name, &tr.ReasonCategory, &tr.IsActive, &tr.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, tr)
	}
	return out, rows.Err()
}

func (r *EmployeeRepository) UpdateTerminationReason(ctx context.Context, exec DBTX, id int, req domain.UpsertTerminationReasonRequest) (*domain.TerminationReason, error) {
	if exec == nil {
		exec = r.db
	}
	var tr domain.TerminationReason
	err := exec.QueryRow(ctx, `UPDATE hr.termination_reasons SET code=$2,name=$3,reason_category=$4,is_active=$5 WHERE id=$1
		RETURNING id,code,name,reason_category,is_active,created_at`, id, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name), req.ReasonCategory, boolOrDefault(req.IsActive, true)).
		Scan(&tr.ID, &tr.Code, &tr.Name, &tr.ReasonCategory, &tr.IsActive, &tr.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.NewAppError(domain.ErrNotFound, "TERMINATION_REASON_NOT_FOUND", "Alasan terminasi tidak ditemukan")
	}
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_TERM_REASON", "Kode alasan terminasi sudah digunakan")
		}
		return nil, err
	}
	return &tr, nil
}

func (r *EmployeeRepository) DeactivateTerminationReason(ctx context.Context, exec DBTX, id int) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `UPDATE hr.termination_reasons SET is_active=false WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "TERM_REASON_NOT_FOUND", "Alasan terminasi tidak ditemukan")
	}
	return nil
}
func (r *EmployeeRepository) CreateTerminationReason(ctx context.Context, exec DBTX, req domain.UpsertTerminationReasonRequest) (*domain.TerminationReason, error) {
	if exec == nil {
		exec = r.db
	}
	var tr domain.TerminationReason
	err := exec.QueryRow(ctx, `
		INSERT INTO hr.termination_reasons (code, name, reason_category, is_active)
		VALUES ($1, $2, $3, $4)
		RETURNING id, code, name, reason_category, is_active, created_at
	`, strings.ToUpper(strings.TrimSpace(req.Code)), strings.TrimSpace(req.Name), req.ReasonCategory, boolOrDefault(req.IsActive, true)).Scan(
		&tr.ID, &tr.Code, &tr.Name, &tr.ReasonCategory, &tr.IsActive, &tr.CreatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.NewAppError(domain.ErrDuplicate, "DUPLICATE_TERM_REASON", "Kode alasan berhenti sudah digunakan")
		}
		return nil, err
	}
	return &tr, nil
}

func (r *EmployeeRepository) GetTerminationByEmployee(ctx context.Context, employeeID string) (*domain.EmployeeTermination, error) {
	return r.getTerminationByEmployee(ctx, nil, employeeID)
}

func (r *EmployeeRepository) getTerminationByEmployee(ctx context.Context, exec DBTX, employeeID string) (*domain.EmployeeTermination, error) {
	var t domain.EmployeeTermination
	err := r.q(exec).QueryRow(ctx, `
		SELECT et.id::text, et.employee_id::text, e.full_name, et.termination_reason_id,
			   tr.name, tr.reason_category, et.termination_date::text, et.last_working_date::text,
			   COALESCE(et.severance_amount, 0), et.handover_notes, et.exit_clearance_status, et.created_at, et.updated_at
		FROM hr.employee_terminations et
		JOIN hr.employees e ON e.id = et.employee_id
		JOIN hr.termination_reasons tr ON tr.id = et.termination_reason_id
		WHERE et.employee_id = $1::uuid
	`, employeeID).Scan(
		&t.ID, &t.EmployeeID, &t.EmployeeName, &t.TerminationReasonID,
		&t.ReasonName, &t.ReasonCategory, &t.TerminationDate, &t.LastWorkingDate,
		&t.SeveranceAmount, &t.HandoverNotes, &t.ExitClearanceStatus, &t.CreatedAt, &t.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// UpsertTermination records employee offboarding and, once CLEARED, automatically updates
// hr.employees status + deactivates the linked iam.users account and revokes active sessions.
// When exec is nil it manages its own transaction (legacy). Prefer passing an active tx.
func (r *EmployeeRepository) UpsertTermination(ctx context.Context, exec DBTX, employeeID string, req domain.UpsertTerminationRequest) (*domain.EmployeeTermination, error) {
	own := false
	var tx pgx.Tx
	if exec == nil {
		t, err := r.db.Begin(ctx)
		if err != nil {
			return nil, err
		}
		tx = t
		exec = t
		own = true
		defer func() { _ = tx.Rollback(ctx) }()
	} else if t, ok := exec.(pgx.Tx); ok {
		tx = t
	}

	var reasonCat string
	if err := exec.QueryRow(ctx, `SELECT reason_category FROM hr.termination_reasons WHERE id = $1`, req.TerminationReasonID).Scan(&reasonCat); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewAppError(domain.ErrNotFound, "REASON_NOT_FOUND", "Alasan berhenti tidak ditemukan")
		}
		return nil, err
	}

	status := strings.TrimSpace(req.ExitClearanceStatus)
	if status == "" {
		status = "PENDING"
	}

	if _, err := exec.Exec(ctx, `
		INSERT INTO hr.employee_terminations (
			employee_id, termination_reason_id, termination_date, last_working_date,
			severance_amount, handover_notes, exit_clearance_status
		)
		VALUES ($1::uuid, $2, $3::date, $4::date, $5, $6, $7)
		ON CONFLICT (employee_id) DO UPDATE SET
			termination_reason_id = EXCLUDED.termination_reason_id,
			termination_date = EXCLUDED.termination_date,
			last_working_date = EXCLUDED.last_working_date,
			severance_amount = EXCLUDED.severance_amount,
			handover_notes = EXCLUDED.handover_notes,
			exit_clearance_status = EXCLUDED.exit_clearance_status,
			updated_at = NOW()
	`, employeeID, req.TerminationReasonID, req.TerminationDate, req.LastWorkingDate, req.SeveranceAmount, nullableStr(req.HandoverNotes), status); err != nil {
		return nil, err
	}

	if status == "CLEARED" {
		empStatus := "TERMINATED"
		switch reasonCat {
		case "RESIGNATION":
			empStatus = "RESIGNED"
		case "RETIREMENT":
			empStatus = "RETIRED"
		}
		var linkedUserID *string
		if err := exec.QueryRow(ctx, `
			UPDATE hr.employees SET employment_status=$2, resigned_at=$3::date, is_active=false, updated_at=NOW() WHERE id=$1::uuid RETURNING user_id::text
		`, employeeID, empStatus, req.LastWorkingDate).Scan(&linkedUserID); err != nil {
			return nil, err
		}
		if linkedUserID != nil && *linkedUserID != "" {
			if _, err := exec.Exec(ctx, `UPDATE iam.users SET is_active=false, updated_at=NOW() WHERE id=$1::uuid`, *linkedUserID); err != nil {
				return nil, err
			}
			if _, err := exec.Exec(ctx, `UPDATE iam.user_sessions SET revoked_at=NOW() WHERE user_id=$1::uuid AND revoked_at IS NULL`, *linkedUserID); err != nil {
				return nil, err
			}
		}
	}
	if own {
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		exec = nil
	}
	return r.getTerminationByEmployee(ctx, exec, employeeID)
}

func (r *EmployeeRepository) DeleteTermination(ctx context.Context, exec DBTX, employeeID string) error {
	if exec == nil {
		exec = r.db
	}
	tag, err := exec.Exec(ctx, `DELETE FROM hr.employee_terminations WHERE employee_id=$1::uuid`, employeeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewAppError(domain.ErrNotFound, "TERMINATION_NOT_FOUND", "Data terminasi tidak ditemukan")
	}
	return nil
}

func decimalZero() decimal.Decimal { return decimal.Zero }

func buildEmployeeWhere(f domain.ListEmployeeFilter, includeStatus bool) (string, []any) {
	clauses := make([]string, 0, 8)
	args := make([]any, 0, 10)

	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	if search := strings.TrimSpace(f.Search); search != "" {
		p := addArg(queryutil.EscapeLikePattern(search))
		clauses = append(clauses, fmt.Sprintf(
			`(e.full_name ILIKE '%%' || %s || '%%' ESCAPE '\' OR e.employee_number ILIKE '%%' || %s || '%%' ESCAPE '\' OR e.email ILIKE '%%' || %s || '%%' ESCAPE '\' OR e.phone_number ILIKE '%%' || %s || '%%' ESCAPE '\')`,
			p, p, p, p,
		))
	}
	if f.CompanyID != nil {
		p := addArg(*f.CompanyID)
		clauses = append(clauses, fmt.Sprintf("e.company_id = %s::int", p))
	}
	if f.OutletID != nil {
		p := addArg(*f.OutletID)
		clauses = append(clauses, fmt.Sprintf("e.home_outlet_id = %s::int", p))
	}
	if includeStatus {
		if status := strings.TrimSpace(f.EmploymentStatus); status != "" {
			p := addArg(status)
			clauses = append(clauses, fmt.Sprintf("e.employment_status = %s", p))
		}
	}
	if f.IsActive != nil {
		p := addArg(*f.IsActive)
		clauses = append(clauses, fmt.Sprintf("e.is_active = %s::boolean", p))
	}
	if joinedFrom := strings.TrimSpace(f.JoinedFrom); joinedFrom != "" {
		p := addArg(joinedFrom)
		clauses = append(clauses, fmt.Sprintf("e.joined_at >= %s::date", p))
	}
	if joinedTo := strings.TrimSpace(f.JoinedTo); joinedTo != "" {
		p := addArg(joinedTo)
		clauses = append(clauses, fmt.Sprintf("e.joined_at <= %s::date", p))
	}

	endFrom := strings.TrimSpace(f.EndFrom)
	endTo := strings.TrimSpace(f.EndTo)
	if endFrom != "" || endTo != "" {
		endType := strings.ToUpper(strings.TrimSpace(f.EndDateType))
		var dateConds []string
		switch endType {
		case "TERMINATION":
			if endFrom != "" {
				p := addArg(endFrom)
				dateConds = append(dateConds, fmt.Sprintf("et.termination_date >= %s::date", p))
			}
			if endTo != "" {
				p := addArg(endTo)
				dateConds = append(dateConds, fmt.Sprintf("et.termination_date <= %s::date", p))
			}
			clauses = append(clauses, fmt.Sprintf(
				"EXISTS (SELECT 1 FROM hr.employee_terminations et WHERE et.employee_id = e.id AND %s)",
				strings.Join(dateConds, " AND "),
			))
		default: // "CONTRACT" atau kosong
			if endFrom != "" {
				p := addArg(endFrom)
				dateConds = append(dateConds, fmt.Sprintf("c.end_date >= %s::date", p))
			}
			if endTo != "" {
				p := addArg(endTo)
				dateConds = append(dateConds, fmt.Sprintf("c.end_date <= %s::date", p))
			}
			clauses = append(clauses, fmt.Sprintf(
				"EXISTS (SELECT 1 FROM hr.employee_contracts c WHERE c.employee_id = e.id AND c.status = 'ACTIVE' AND c.end_date IS NOT NULL AND %s)",
				strings.Join(dateConds, " AND "),
			))
		}
	}

	if len(clauses) == 0 {
		return "", args
	}
	return "WHERE " + strings.Join(clauses, " AND "), args
}

func (r *EmployeeRepository) GetEmployeeSummary(ctx context.Context, f domain.ListEmployeeFilter) (domain.EmployeeStatusSummary, error) {
	whereSQL, whereArgs := buildEmployeeWhere(f, true)

	var s domain.EmployeeStatusSummary
	q := `
		SELECT
			COUNT(*)::bigint,
			COUNT(*) FILTER (WHERE e.employment_status = 'ACTIVE')::bigint,
			COUNT(*) FILTER (WHERE e.employment_status = 'PROBATION')::bigint,
			COUNT(*) FILTER (WHERE e.employment_status = 'ON_LEAVE')::bigint,
			COUNT(*) FILTER (WHERE e.employment_status = 'RESIGNED')::bigint,
			COUNT(*) FILTER (WHERE e.employment_status = 'TERMINATED')::bigint,
			COUNT(*) FILTER (WHERE e.employment_status = 'RETIRED')::bigint
		FROM hr.employees e
	` + whereSQL

	if err := r.db.QueryRow(ctx, q, whereArgs...).Scan(
		&s.Total,
		&s.Active,
		&s.Probation,
		&s.OnLeave,
		&s.Resigned,
		&s.Terminated,
		&s.Retired,
	); err != nil {
		return domain.EmployeeStatusSummary{}, fmt.Errorf("employee summary: %w", err)
	}
	return s, nil
}