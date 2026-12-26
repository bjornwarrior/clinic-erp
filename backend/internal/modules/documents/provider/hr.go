package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/username/project-erp/backend/internal/modules/documents/domain"
	"github.com/username/project-erp/backend/internal/shared/dbtx"
)

// -----------------------------------------------------------------------------
// Shared HR helpers
// -----------------------------------------------------------------------------

type employeePersonalInfo struct {
	NIK, NPWP, BPJSKesehatan, BPJSKetenagakerjaan string
	BankAccountName, BankAccountNumber            string
}

// resolveHRDOfficialName resolves the single unambiguous active HRD official
// for a company (preferring the document's outlet when supplied). Clinical
// practitioners (doctors, therapists, nurses, pharmacists) are never treated
// as HRD unless they also carry an explicit HR role; when no single primary
// candidate exists it returns an empty string so the operator can assign the
// signer explicitly through the UI.
func resolveHRDOfficialName(ctx context.Context, q dbtx.DBTX, companyID, outletID int) string {
	type candidate struct {
		name        string
		outletMatch bool
	}
	rows, err := q.Query(ctx, `WITH candidates AS (
		SELECT e.id, TRIM(e.full_name) AS full_name,
			COALESCE(e.home_outlet_id, 0) AS home_outlet_id,
			COALESCE(a.outlet_id, 0) AS assignment_outlet_id,
			EXISTS (
				SELECT 1 FROM iam.user_roles ur
				JOIN iam.roles r ON r.id = ur.role_id
				WHERE ur.user_id = e.user_id AND r.is_active = TRUE
				  AND (r.code ILIKE 'HR%' OR r.name ILIKE '%HR%' OR r.name ILIKE '%People%'
				       OR r.name ILIKE '%SDM%' OR r.name ILIKE '%Sumber Daya Manusia%')
			) AS has_hr_role,
			EXISTS (
				SELECT 1 FROM iam.user_roles ur
				JOIN iam.role_permissions rp ON rp.role_id = ur.role_id
				JOIN iam.permissions p ON p.id = rp.permission_id
				WHERE ur.user_id = e.user_id
				  AND p.code IN ('hr:employee:update','hr:employee:create','hr:pii:read',
				                 'hr:pii:update','hr:compensation:update','hr:organization:manage',
				                 'hr:employee:offboard')
			) AS has_hr_permission,
			(
				COALESCE(jp.name,'') ILIKE '%HR%' OR COALESCE(jp.name,'') ILIKE '%People%'
				OR COALESCE(jp.name,'') ILIKE '%SDM%' OR COALESCE(d.name,'') ILIKE '%HR%'
				OR COALESCE(d.name,'') ILIKE '%People%' OR COALESCE(d.name,'') ILIKE '%SDM%'
			) AS has_hr_position,
			(
				EXISTS (
					SELECT 1 FROM iam.user_roles ur
					JOIN iam.roles r ON r.id = ur.role_id
					WHERE ur.user_id = e.user_id AND r.is_active = TRUE
					  AND r.code IN ('DOCTOR','THERAPIST','PERAWAT','APOTEKER')
				)
				OR EXISTS (
					SELECT 1 FROM hr.medical_practitioner_details mpd
					WHERE mpd.employee_id = e.id AND (mpd.is_doctor = TRUE OR mpd.is_therapist = TRUE)
				)
				OR COALESCE(jp.name,'') ILIKE '%Doctor%' OR COALESCE(jp.name,'') ILIKE '%Dokter%'
				OR COALESCE(jp.name,'') ILIKE '%Therapist%' OR COALESCE(jp.name,'') ILIKE '%Terapis%'
				OR COALESCE(jp.name,'') ILIKE '%Perawat%' OR COALESCE(jp.name,'') ILIKE '%Apoteker%'
			) AS is_clinical
		FROM hr.employees e
		LEFT JOIN LATERAL (
			SELECT ea.position_id, ea.outlet_id
			FROM hr.employee_assignments ea
			WHERE ea.employee_id = e.id AND ea.is_active = TRUE
			ORDER BY ea.is_primary DESC, ea.effective_from DESC NULLS LAST, ea.id
			LIMIT 1
		) a ON TRUE
		LEFT JOIN hr.job_positions jp ON jp.id = a.position_id
		LEFT JOIN master.departments d ON d.id = jp.department_id
		LEFT JOIN iam.users u ON u.id = e.user_id AND u.is_active = TRUE AND u.deleted_at IS NULL
		WHERE e.is_active = TRUE
		  AND UPPER(COALESCE(e.employment_status,'ACTIVE')) NOT IN ('RESIGNED','TERMINATED','INACTIVE')
		  AND u.id IS NOT NULL
		  AND u.user_type = 'INTERNAL'
		  AND ($1 <= 0 OR e.company_id = $1)
	)
	SELECT full_name,
		($2 > 0 AND (home_outlet_id = $2 OR assignment_outlet_id = $2)) AS outlet_match
	FROM candidates
	WHERE is_clinical = FALSE
	  AND full_name <> ''
	  AND (has_hr_role OR has_hr_permission OR has_hr_position)
	ORDER BY has_hr_role DESC, has_hr_permission DESC, has_hr_position DESC, full_name
	LIMIT 10`, companyID, outletID)
	if err != nil {
		return ""
	}
	defer rows.Close()
	all := make([]candidate, 0)
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.name, &c.outletMatch); err != nil {
			return ""
		}
		c.name = strings.TrimSpace(c.name)
		if c.name != "" {
			all = append(all, c)
		}
	}
	if err := rows.Err(); err != nil {
		return ""
	}
	if outletID > 0 {
		outletCandidates := make([]candidate, 0, len(all))
		for _, c := range all {
			if c.outletMatch {
				outletCandidates = append(outletCandidates, c)
			}
		}
		if len(outletCandidates) == 1 {
			return outletCandidates[0].name
		}
		if len(outletCandidates) > 1 {
			return ""
		}
	}
	if len(all) == 1 {
		return all[0].name
	}
	return ""
}

func fetchEmployeePersonal(ctx context.Context, q dbtx.DBTX, employeeID string) employeePersonalInfo {
	var p employeePersonalInfo
	err := q.QueryRow(ctx, `SELECT COALESCE(nik,''), COALESCE(npwp,''), COALESCE(bpjs_kesehatan_no,''),
		COALESCE(bpjs_ketenagakerjaan_no,''), COALESCE(bank_account_name,''), COALESCE(bank_account_number,'')
		FROM hr.employee_personal_details WHERE employee_id::text = $1`, employeeID).Scan(
		&p.NIK, &p.NPWP, &p.BPJSKesehatan, &p.BPJSKetenagakerjaan,
		&p.BankAccountName, &p.BankAccountNumber)
	if err != nil {
		return employeePersonalInfo{}
	}
	return p
}

type employeeMedicalInfo struct {
	STRNumber, STRExpiry, SIPNumber, SIPExpiry, SpecialtyName string
	IsDoctor, IsTherapist                                     bool
}

func fetchEmployeeMedical(ctx context.Context, q dbtx.DBTX, employeeID string) employeeMedicalInfo {
	var m employeeMedicalInfo
	err := q.QueryRow(ctx, `SELECT COALESCE(mpd.str_number,''), COALESCE(mpd.str_expiry_date::text,''),
		COALESCE(mpd.sip_number,''), COALESCE(mpd.sip_expiry_date::text,''),
		COALESCE(ps.name,''), COALESCE(mpd.is_doctor,false), COALESCE(mpd.is_therapist,false)
		FROM hr.medical_practitioner_details mpd
		LEFT JOIN master.practitioner_specialties ps ON ps.id = mpd.specialty_id
		WHERE mpd.employee_id::text = $1 LIMIT 1`, employeeID).Scan(
		&m.STRNumber, &m.STRExpiry, &m.SIPNumber, &m.SIPExpiry,
		&m.SpecialtyName, &m.IsDoctor, &m.IsTherapist)
	if err != nil {
		return employeeMedicalInfo{}
	}
	return m
}

type terminationInfo struct {
	ID                  string
	TerminationDate     string
	LastWorkingDate     string
	SeveranceRaw        string
	HandoverNotes       string
	ExitClearanceStatus string
	ReasonName          string
	ReasonCategory      string
}

func fetchTerminationByEmployee(ctx context.Context, q dbtx.DBTX, employeeID string) (*terminationInfo, error) {
	var t terminationInfo
	err := q.QueryRow(ctx, `SELECT et.id::text, et.termination_date::text, et.last_working_date::text,
		COALESCE(et.severance_amount,0)::text, COALESCE(et.handover_notes,''),
		COALESCE(et.exit_clearance_status,''), COALESCE(tr.name,''), COALESCE(tr.reason_category,'')
		FROM hr.employee_terminations et
		LEFT JOIN hr.termination_reasons tr ON tr.id = et.termination_reason_id
		WHERE et.employee_id::text = $1
		ORDER BY et.created_at DESC LIMIT 1`, employeeID).Scan(
		&t.ID, &t.TerminationDate, &t.LastWorkingDate, &t.SeveranceRaw,
		&t.HandoverNotes, &t.ExitClearanceStatus, &t.ReasonName, &t.ReasonCategory)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil data terminasi: %w", err)
	}
	return &t, nil
}

func compactDate(raw string) string {
	t := parseISODate(raw)
	if t.IsZero() {
		return "00000000"
	}
	return t.Format("20060102")
}

func maskAllPII(p employeePersonalInfo, canRead bool) employeePersonalInfo {
	return employeePersonalInfo{
		NIK:                 maskPII(p.NIK, canRead),
		NPWP:                maskPII(p.NPWP, canRead),
		BPJSKesehatan:       maskPII(p.BPJSKesehatan, canRead),
		BPJSKetenagakerjaan: maskPII(p.BPJSKetenagakerjaan, canRead),
		BankAccountName:     strVal(p.BankAccountName),
		BankAccountNumber:   maskPII(p.BankAccountNumber, canRead),
	}
}

// -----------------------------------------------------------------------------
// EMPLOYEE_PROFILE
// -----------------------------------------------------------------------------

type employeeProfileProvider struct{}

func (employeeProfileProvider) DocType() string            { return "EMPLOYEE_PROFILE" }
func (employeeProfileProvider) RequiredPermission() string { return "hr:self:read" }

func (employeeProfileProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, actor domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	emp, err := fetchWorkforceEmployee(ctx, q, sourceRef)
	if err != nil {
		return nil, err
	}
	company, outlet, companyID, outletID, err := employeeCompanyOutlet(ctx, q, emp)
	if err != nil {
		return nil, err
	}
	personal := maskAllPII(fetchEmployeePersonal(ctx, q, emp.ID), actor.CanReadPII)
	medical := fetchEmployeeMedical(ctx, q, emp.ID)

	// Multi-outlet assignments.
	assignRows, err := q.Query(ctx, `SELECT COALESCE(o.name,''), COALESCE(jp.name,''), COALESCE(jl.name,''),
		CASE WHEN ea.is_primary THEN 'Utama' ELSE 'Sekunder' END,
		COALESCE(ea.effective_from::text,''), COALESCE(ea.effective_to::text,''),
		CASE WHEN ea.is_active THEN 'Aktif' ELSE 'Nonaktif' END
		FROM hr.employee_assignments ea
		LEFT JOIN master.outlets o ON o.id = ea.outlet_id
		LEFT JOIN hr.job_positions jp ON jp.id = ea.position_id
		LEFT JOIN hr.job_levels jl ON jl.id = ea.job_level_id
		WHERE ea.employee_id::text = $1
		ORDER BY ea.is_primary DESC, ea.effective_from DESC NULLS LAST, ea.id`, emp.ID)
	if err != nil {
		return nil, fmt.Errorf("ambil penempatan karyawan: %w", err)
	}
	defer assignRows.Close()
	assignmentRows := make([]map[string]any, 0)
	for assignRows.Next() {
		var outletName, posName, levelName, assignType, effFrom, effTo, assignStatus string
		if err := assignRows.Scan(&outletName, &posName, &levelName, &assignType, &effFrom, &effTo, &assignStatus); err != nil {
			return nil, err
		}
		assignmentRows = append(assignmentRows, map[string]any{
			"outlet_name": strVal(outletName), "position_name": strVal(posName),
			"job_level_name": strVal(levelName), "assignment_type": assignType,
			"effective_from": formatISODate(effFrom), "effective_to": formatISODate(effTo),
			"assignment_status": assignStatus,
		})
	}
	if err := assignRows.Err(); err != nil {
		return nil, err
	}

	// Active contract (latest).
	var contractNumber, employmentTypeName, contractStart, contractEnd, contractStatus string
	var hasContract bool
	err = q.QueryRow(ctx, `SELECT ec.contract_number, COALESCE(et.name,''),
		COALESCE(ec.start_date::text,''), COALESCE(ec.end_date::text,''), COALESCE(ec.status,'')
		FROM hr.employee_contracts ec
		LEFT JOIN hr.employment_types et ON et.id = ec.employment_type_id
		WHERE ec.employee_id::text = $1
		ORDER BY (ec.status = 'ACTIVE') DESC, ec.start_date DESC NULLS LAST, ec.id LIMIT 1`, emp.ID).Scan(
		&contractNumber, &employmentTypeName, &contractStart, &contractEnd, &contractStatus)
	if err == nil {
		hasContract = true
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("ambil kontrak karyawan: %w", err)
	}

	// Education & certifications.
	eduRows, err := q.Query(ctx, `SELECT COALESCE(institution_name,''), COALESCE(degree,''), COALESCE(major,''),
		COALESCE(start_year::text,''), COALESCE(end_year::text,'')
		FROM hr.employee_educations WHERE employee_id::text = $1
		ORDER BY start_year DESC NULLS LAST, id`, emp.ID)
	if err != nil {
		return nil, fmt.Errorf("ambil pendidikan karyawan: %w", err)
	}
	defer eduRows.Close()
	educationRows := make([]map[string]any, 0)
	for eduRows.Next() {
		var inst, degree, major, startYear, endYear string
		if err := eduRows.Scan(&inst, &degree, &major, &startYear, &endYear); err != nil {
			return nil, err
		}
		period := strings.TrimSpace(startYear + " - " + endYear)
		if period == "-" || period == "" {
			period = "-"
		}
		educationRows = append(educationRows, map[string]any{
			"institution_name": strVal(inst), "degree": strVal(degree),
			"major": strVal(major), "period": period,
		})
	}
	if err := eduRows.Err(); err != nil {
		return nil, err
	}

	certRows, err := q.Query(ctx, `SELECT COALESCE(certificate_name,''), COALESCE(issuer,''),
		COALESCE(certificate_number,''), COALESCE(expiry_date::text,'')
		FROM hr.employee_certifications WHERE employee_id::text = $1
		ORDER BY expiry_date ASC NULLS LAST, id`, emp.ID)
	if err != nil {
		return nil, fmt.Errorf("ambil sertifikasi karyawan: %w", err)
	}
	defer certRows.Close()
	certificationRows := make([]map[string]any, 0)
	for certRows.Next() {
		var name, issuer, number, expiry string
		if err := certRows.Scan(&name, &issuer, &number, &expiry); err != nil {
			return nil, err
		}
		certificationRows = append(certificationRows, map[string]any{
			"certificate_name": strVal(name), "issuer": strVal(issuer),
			"certificate_number": strVal(number), "expiry_date": formatISODate(expiry),
		})
	}
	if err := certRows.Err(); err != nil {
		return nil, err
	}

	photoURL := strings.TrimSpace(emp.PhotoURL)
	if photoURL == "" {
		photoURL = strings.TrimSpace(emp.ImageURLPerson)
	}
	tenure := formatTenure(emp.JoinedAt, emp.ResignedAt)
	joinedText := formatISODate(emp.JoinedAt)
	statusText := workforceLabel(emp.EmploymentStatus)
	practitionerType := "Non-Praktisi"
	if medical.IsDoctor && medical.IsTherapist {
		practitionerType = "Dokter & Terapis"
	} else if medical.IsDoctor {
		practitionerType = "Dokter"
	} else if medical.IsTherapist {
		practitionerType = "Terapis"
	}
	contractFields := []domain.LabelValue{}
	if hasContract {
		contractFields = append(contractFields,
			lv("Nomor Kontrak", contractNumber),
			lv("Jenis Kepegawaian", employmentTypeName),
			lv("Tanggal Mulai", formatISODate(contractStart)),
			lv("Tanggal Selesai", formatISODate(contractEnd)),
			lv("Status Kontrak", workforceLabel(contractStatus)),
		)
	} else {
		contractFields = append(contractFields, lv("Status Kontrak", "Belum ada data kontrak"))
	}
	medicalFields := []domain.LabelValue{
		lv("Jenis Praktisi", practitionerType),
		lv("Spesialisasi", medical.SpecialtyName),
		lv("Nomor STR", medical.STRNumber),
		lv("Masa Berlaku STR", formatISODate(medical.STRExpiry)),
		lv("Nomor SIP", medical.SIPNumber),
		lv("Masa Berlaku SIP", formatISODate(medical.SIPExpiry)),
	}
	ph := map[string]string{
		"employee_name": emp.FullName, "employee_number": emp.EmployeeNumber,
		"position_name": strVal(emp.PositionName), "job_level_name": strVal(emp.JobLevelName),
		"employment_status": statusText, "joined_at": joinedText,
		"email": strVal(emp.Email), "phone_number": strVal(emp.PhoneNumber),
		"nik": personal.NIK, "npwp": personal.NPWP,
		"bpjs_kesehatan_no": personal.BPJSKesehatan, "bpjs_ketenagakerjaan_no": personal.BPJSKetenagakerjaan,
		"bank_account_name": personal.BankAccountName, "bank_account_number": personal.BankAccountNumber,
		"str_number": strVal(medical.STRNumber), "str_expiry_date": formatISODate(medical.STRExpiry),
		"sip_number": strVal(medical.SIPNumber), "sip_expiry_date": formatISODate(medical.SIPExpiry),
		"photo_url": photoURL, "tenure_years": tenure,
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: "PROFIL-" + emp.EmployeeNumber,
		DocumentDate:   time.Now(),
		StatusLabel:    statusText,
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		PhotoRef:       photoURL,
		MetaFields: []domain.LabelValue{
			lv("Nama Karyawan", emp.FullName), lv("Nomor Karyawan", emp.EmployeeNumber),
			lv("Jabatan", emp.PositionName), lv("Level Jabatan", emp.JobLevelName),
			lv("Status Kepegawaian", statusText), lv("Tanggal Bergabung", joinedText),
			lv("Masa Kerja", tenure), lv("Email", emp.Email), lv("Nomor Telepon", emp.PhoneNumber),
		},
		Sections: []domain.DocumentSection{
			{
				Key: "biodata", Title: "Biodata Pribadi", Layout: "key_value_2col",
				Fields: []domain.LabelValue{
					lv("NIK", personal.NIK), lv("NPWP", personal.NPWP),
					lv("BPJS Kesehatan", personal.BPJSKesehatan),
					lv("BPJS Ketenagakerjaan", personal.BPJSKetenagakerjaan),
					lv("Nama Rekening", personal.BankAccountName),
					lv("Nomor Rekening", personal.BankAccountNumber),
					lv("Email", emp.Email), lv("Nomor Telepon", emp.PhoneNumber),
					lv("Tanggal Lahir", formatISODate(emp.BirthDate)),
					lv("Jenis Kelamin", humanGender(emp.Gender)),
					lv("Status Pernikahan", humanMaritalStatus(emp.MaritalStatus)),
				},
			},
			{
				Key: "kontrak", Title: "Kontrak Kerja Aktif", Layout: "key_value_2col",
				Fields: contractFields,
			},
			{
				Key: "kepatuhan", Title: "Kepatuhan Praktik Klinis (STR & SIP)", Layout: "key_value_2col",
				Fields: medicalFields,
			},
			{
				Key: "pendidikan", Title: "Riwayat Pendidikan", Layout: "table",
				Columns: mapColumns(
					col("institution_name", "Institusi"), col("degree", "Jenjang"),
					col("major", "Jurusan"), col("period", "Periode"),
				),
				Rows: educationRows,
			},
			{
				Key: "sertifikasi", Title: "Sertifikasi Profesional", Layout: "table",
				Columns: mapColumns(
					col("certificate_name", "Sertifikasi"), col("issuer", "Penerbit"),
					col("certificate_number", "Nomor"), col("expiry_date", "Kedaluwarsa"),
				),
				Rows: certificationRows,
			},
		},
		Columns: mapColumns(
			col("outlet_name", "Cabang"), col("position_name", "Jabatan"),
			col("job_level_name", "Level Jabatan"), col("assignment_type", "Jenis Penempatan"),
			col("effective_from", "Mulai Efektif"), col("effective_to", "Selesai Efektif"),
			col("assignment_status", "Status"),
		),
		Rows:         assignmentRows,
		Signatories:  map[string]string{},
		Placeholders: ph,
	}
	mergeCommon(data)
	return data, nil
}

// -----------------------------------------------------------------------------
// EMPLOYEE_APPRAISAL
// -----------------------------------------------------------------------------

type employeeAppraisalProvider struct{}

func (employeeAppraisalProvider) DocType() string            { return "EMPLOYEE_APPRAISAL" }
func (employeeAppraisalProvider) RequiredPermission() string { return "hr:self:read" }

func (employeeAppraisalProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	var appraisalID, employeeID, employeeName, employeeNumber, outletName, positionName string
	var period, scoreRaw, rating, notes, reviewerName string
	var companyID int
	var homeOutletID *int
	var reviewedAt *time.Time
	var createdAt time.Time
	err := q.QueryRow(ctx, `SELECT pa.id::text, pa.employee_id::text, e.full_name, e.employee_number,
		e.company_id, e.home_outlet_id, COALESCE(o.name,''), COALESCE(jp.name,''),
		COALESCE(pa.appraisal_period,''), COALESCE(pa.score::text,''), COALESCE(pa.rating,''),
		COALESCE(pa.notes,''), pa.reviewed_at, COALESCE(rev.full_name,''), pa.created_at
		FROM hr.performance_appraisals pa
		JOIN hr.employees e ON e.id = pa.employee_id
		LEFT JOIN master.outlets o ON o.id = e.home_outlet_id
		LEFT JOIN LATERAL (
			SELECT ea.position_id FROM hr.employee_assignments ea
			WHERE ea.employee_id = e.id AND ea.is_active = TRUE
			ORDER BY ea.is_primary DESC, ea.effective_from DESC NULLS LAST LIMIT 1
		) a ON TRUE
		LEFT JOIN hr.job_positions jp ON jp.id = a.position_id
		LEFT JOIN hr.employees rev ON rev.id = pa.reviewer_employee_id
		WHERE pa.id::text = $1`, strings.TrimSpace(sourceRef)).Scan(
		&appraisalID, &employeeID, &employeeName, &employeeNumber, &companyID, &homeOutletID,
		&outletName, &positionName, &period, &scoreRaw, &rating, &notes, &reviewedAt, &reviewerName, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil evaluasi kinerja: %w", err)
	}
	_ = appraisalID
	_ = employeeID

	var company, outlet domain.PartyBlock
	if companyID > 0 {
		company, _ = fetchCompany(ctx, q, companyID)
	}
	outletID := 0
	if homeOutletID != nil {
		outletID = *homeOutletID
		outlet, _ = fetchOutlet(ctx, q, outletID)
	}
	scoreText := "-"
	if strings.TrimSpace(scoreRaw) != "" {
		scoreText = strings.ReplaceAll(formatQty(dec(scoreRaw)), ".", ",")
	}
	ratingText := workforceLabel(rating)
	reviewedText := formatDateShortPtr(reviewedAt)
	docDate := createdAt
	if reviewedAt != nil {
		docDate = *reviewedAt
	}
	statusText := "Menunggu"
	if reviewedAt != nil {
		statusText = "Selesai"
	}
	docNumber := "APPRAISAL-" + employeeNumber + "-" + strings.ReplaceAll(strings.TrimSpace(period), " ", "-")
	rows := []map[string]any{
		{
			"indicator": "Evaluasi Kinerja Periode " + strVal(period),
			"score":     scoreText, "rating": ratingText, "notes": strVal(notes),
		},
	}
	ph := map[string]string{
		"employee_name": employeeName, "employee_number": employeeNumber,
		"position_name": strVal(positionName), "appraisal_period": strVal(period),
		"score": scoreText, "rating": ratingText, "reviewer_name": strVal(reviewerName),
		"reviewed_at": reviewedText, "evaluation_notes": strVal(notes),
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: docNumber,
		DocumentDate:   docDate,
		StatusLabel:    statusText,
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		MetaFields: []domain.LabelValue{
			lv("Nama Karyawan", employeeName), lv("Nomor Karyawan", employeeNumber),
			lv("Jabatan", positionName), lv("Periode Evaluasi", period),
			lv("Skor Evaluasi", scoreText), lv("Predikat", ratingText),
			lv("Penilai", reviewerName), lv("Tanggal Evaluasi", reviewedText),
		},
		Sections: []domain.DocumentSection{
			{
				Key: "ringkasan", Title: "Ringkasan Evaluasi Kinerja", Layout: "key_value_2col",
				Fields: []domain.LabelValue{
					lv("Nama Karyawan", employeeName), lv("Nomor Karyawan", employeeNumber),
					lv("Jabatan", positionName), lv("Periode Evaluasi", period),
					lv("Skor Evaluasi", scoreText), lv("Predikat", ratingText),
					lv("Penilai", reviewerName), lv("Tanggal Evaluasi", reviewedText),
					lv("Catatan Evaluasi", notes),
				},
			},
		},
		Columns: mapColumns(
			col("indicator", "Indikator Penilaian"), col("score", "Skor", "right"),
			col("rating", "Predikat"), col("notes", "Catatan"),
		),
		Rows: rows,
		Signatories: map[string]string{
			"karyawan": employeeName, "penilai": reviewerName,
			"hrd": resolveHRDOfficialName(ctx, q, companyID, outletID),
		},
		Placeholders: ph,
	}
	mergeCommon(data)
	return data, nil
}

// -----------------------------------------------------------------------------
// DISCIPLINARY_LETTER
// -----------------------------------------------------------------------------

type disciplinaryLetterProvider struct{}

func (disciplinaryLetterProvider) DocType() string            { return "DISCIPLINARY_LETTER" }
func (disciplinaryLetterProvider) RequiredPermission() string { return "hr:self:read" }

func (disciplinaryLetterProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	var actionID, employeeID, employeeName, employeeNumber, outletName, positionName string
	var actionType, reason, actionDate, issuerName string
	var companyID int
	var homeOutletID *int
	var createdAt time.Time
	err := q.QueryRow(ctx, `SELECT da.id::text, da.employee_id::text, e.full_name, e.employee_number,
		e.company_id, e.home_outlet_id, COALESCE(o.name,''), COALESCE(jp.name,''),
		da.action_type, COALESCE(da.reason,''), da.action_date::text,
		COALESCE(iss.full_name,''), da.created_at
		FROM hr.disciplinary_actions da
		JOIN hr.employees e ON e.id = da.employee_id
		LEFT JOIN master.outlets o ON o.id = e.home_outlet_id
		LEFT JOIN LATERAL (
			SELECT ea.position_id FROM hr.employee_assignments ea
			WHERE ea.employee_id = e.id AND ea.is_active = TRUE
			ORDER BY ea.is_primary DESC, ea.effective_from DESC NULLS LAST LIMIT 1
		) a ON TRUE
		LEFT JOIN hr.job_positions jp ON jp.id = a.position_id
		LEFT JOIN hr.employees iss ON iss.id = da.issued_by_employee_id
		WHERE da.id::text = $1`, strings.TrimSpace(sourceRef)).Scan(
		&actionID, &employeeID, &employeeName, &employeeNumber, &companyID, &homeOutletID,
		&outletName, &positionName, &actionType, &reason, &actionDate, &issuerName, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil surat disipliner: %w", err)
	}
	_ = actionID
	_ = employeeID

	var company, outlet domain.PartyBlock
	if companyID > 0 {
		company, _ = fetchCompany(ctx, q, companyID)
	}
	outletID := 0
	if homeOutletID != nil {
		outletID = *homeOutletID
		outlet, _ = fetchOutlet(ctx, q, outletID)
	}
	actionDateText := formatISODate(actionDate)
	docDate := parseISODate(actionDate)
	if docDate.IsZero() {
		docDate = createdAt
	}
	typeLabel := workforceLabel(actionType)
	docNumber := "SP-" + employeeNumber + "-" + compactDate(actionDate)
	ph := map[string]string{
		"employee_name": employeeName, "employee_number": employeeNumber,
		"position_name": strVal(positionName), "action_type_label": typeLabel,
		"action_date": actionDateText, "reason": strVal(reason),
		"issuer_name": strVal(issuerName),
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: docNumber,
		DocumentDate:   docDate,
		StatusLabel:    "Diterbitkan",
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		MetaFields: []domain.LabelValue{
			lv("Nama Karyawan", employeeName), lv("Nomor Karyawan", employeeNumber),
			lv("Jabatan", positionName), lv("Jenis Surat Peringatan", typeLabel),
			lv("Tanggal Surat", actionDateText), lv("Penerbit Surat", issuerName),
			lv("Uraian Pelanggaran", reason),
		},
		Sections: []domain.DocumentSection{
			{
				Key: "ringkasan", Title: "Rincian Surat Peringatan", Layout: "key_value_2col",
				Fields: []domain.LabelValue{
					lv("Nama Karyawan", employeeName), lv("Nomor Karyawan", employeeNumber),
					lv("Jabatan", positionName), lv("Jenis Surat Peringatan", typeLabel),
					lv("Tanggal Surat", actionDateText), lv("Penerbit Surat", issuerName),
					lv("Uraian Pelanggaran", reason),
				},
			},
		},
		Signatories: map[string]string{
			"hrd": resolveHRDOfficialName(ctx, q, companyID, outletID), "saksi": "", "karyawan": employeeName,
		},
		Placeholders: ph,
	}
	mergeCommon(data)
	return data, nil
}

// -----------------------------------------------------------------------------
// OFFBOARDING_CLEARANCE
// -----------------------------------------------------------------------------

type offboardingClearanceProvider struct{}

func (offboardingClearanceProvider) DocType() string            { return "OFFBOARDING_CLEARANCE" }
func (offboardingClearanceProvider) RequiredPermission() string { return "hr:self:read" }

func (offboardingClearanceProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	emp, err := fetchWorkforceEmployee(ctx, q, sourceRef)
	if err != nil {
		return nil, err
	}
	term, err := fetchTerminationByEmployee(ctx, q, emp.ID)
	if err != nil {
		return nil, err
	}
	company, outlet, companyID, outletID, err := employeeCompanyOutlet(ctx, q, emp)
	if err != nil {
		return nil, err
	}
	clearanceLabel := workforceLabel(term.ExitClearanceStatus)
	terminationDateText := formatISODate(term.TerminationDate)
	lastWorkingText := formatISODate(term.LastWorkingDate)
	docDate := parseISODate(term.TerminationDate)
	if docDate.IsZero() {
		docDate = time.Now()
	}
	docNumber := "EXIT-" + emp.EmployeeNumber + "-" + compactDate(term.TerminationDate)
	clearanceDone := strings.EqualFold(term.ExitClearanceStatus, "CLEARED") || strings.EqualFold(term.ExitClearanceStatus, "COMPLETED")
	checklistStatus := "Dalam Proses"
	if clearanceDone {
		checklistStatus = "Selesai"
	}
	rows := []map[string]any{
		{
			"item": "Serah Terima Tugas & Dokumen", "status": checklistStatus,
			"notes": strVal(term.HandoverNotes), "verifier": "Atasan / HRD",
		},
		{
			"item": "Status Exit Clearance", "status": clearanceLabel,
			"notes": "Hari kerja terakhir: " + lastWorkingText, "verifier": "HRD",
		},
		{
			"item": "Alasan Pengakhiran Hubungan Kerja", "status": strVal(term.ReasonName),
			"notes": "Tanggal terminasi: " + terminationDateText, "verifier": "Manajemen",
		},
	}
	ph := map[string]string{
		"employee_name": emp.FullName, "employee_number": emp.EmployeeNumber,
		"position_name": strVal(emp.PositionName), "termination_date": terminationDateText,
		"last_working_date": lastWorkingText, "exit_clearance_status": clearanceLabel,
		"handover_notes": strVal(term.HandoverNotes), "reason_name": strVal(term.ReasonName),
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: docNumber,
		DocumentDate:   docDate,
		StatusLabel:    clearanceLabel,
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		MetaFields: []domain.LabelValue{
			lv("Nama Karyawan", emp.FullName), lv("Nomor Karyawan", emp.EmployeeNumber),
			lv("Jabatan", emp.PositionName), lv("Tanggal Terminasi", terminationDateText),
			lv("Hari Kerja Terakhir", lastWorkingText), lv("Status Clearance", clearanceLabel),
			lv("Alasan Pengakhiran", term.ReasonName), lv("Catatan Serah Terima", term.HandoverNotes),
		},
		Sections: []domain.DocumentSection{
			{
				Key: "ringkasan", Title: "Ringkasan Exit Clearance", Layout: "key_value_2col",
				Fields: []domain.LabelValue{
					lv("Nama Karyawan", emp.FullName), lv("Nomor Karyawan", emp.EmployeeNumber),
					lv("Jabatan", emp.PositionName), lv("Tanggal Terminasi", terminationDateText),
					lv("Hari Kerja Terakhir", lastWorkingText), lv("Status Clearance", clearanceLabel),
					lv("Alasan Pengakhiran", term.ReasonName), lv("Catatan Serah Terima", term.HandoverNotes),
				},
			},
		},
		Columns: mapColumns(
			col("item", "Item Serah Terima"), col("status", "Status"),
			col("notes", "Catatan"), col("verifier", "Pemeriksa"),
		),
		Rows: rows,
		Signatories: map[string]string{
			"karyawan": emp.FullName, "atasan_it_gudang": "",
			"hrd": resolveHRDOfficialName(ctx, q, companyID, outletID),
		},
		Placeholders: ph,
	}
	mergeCommon(data)
	return data, nil
}

// -----------------------------------------------------------------------------
// TERMINATION_LETTER
// -----------------------------------------------------------------------------

type terminationLetterProvider struct{}

func (terminationLetterProvider) DocType() string            { return "TERMINATION_LETTER" }
func (terminationLetterProvider) RequiredPermission() string { return "hr:self:read" }

func (terminationLetterProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	emp, err := fetchWorkforceEmployee(ctx, q, sourceRef)
	if err != nil {
		return nil, err
	}
	term, err := fetchTerminationByEmployee(ctx, q, emp.ID)
	if err != nil {
		return nil, err
	}
	company, outlet, companyID, outletID, err := employeeCompanyOutlet(ctx, q, emp)
	if err != nil {
		return nil, err
	}
	terminationDateText := formatISODate(term.TerminationDate)
	lastWorkingText := formatISODate(term.LastWorkingDate)
	reasonCategoryLabel := workforceLabel(term.ReasonCategory)
	severanceText := formatIDR(dec(term.SeveranceRaw))
	docDate := parseISODate(term.TerminationDate)
	if docDate.IsZero() {
		docDate = time.Now()
	}
	docNumber := "PHK-" + emp.EmployeeNumber + "-" + compactDate(term.TerminationDate)
	ph := map[string]string{
		"employee_name": emp.FullName, "employee_number": emp.EmployeeNumber,
		"position_name": strVal(emp.PositionName), "termination_date": terminationDateText,
		"last_working_date": lastWorkingText, "reason_name": strVal(term.ReasonName),
		"reason_category_label": reasonCategoryLabel, "handover_notes": strVal(term.HandoverNotes),
		"severance_amount": severanceText,
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: docNumber,
		DocumentDate:   docDate,
		StatusLabel:    "Diterbitkan",
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		MetaFields: []domain.LabelValue{
			lv("Nama Karyawan", emp.FullName), lv("Nomor Karyawan", emp.EmployeeNumber),
			lv("Jabatan", emp.PositionName), lv("Tanggal Terminasi", terminationDateText),
			lv("Hari Kerja Terakhir", lastWorkingText), lv("Alasan Pengakhiran", term.ReasonName),
			lv("Kategori Alasan", reasonCategoryLabel), lv("Nominal Kompensasi", severanceText),
			lv("Catatan Serah Terima", term.HandoverNotes),
		},
		Sections: []domain.DocumentSection{
			{
				Key: "ringkasan", Title: "Ringkasan Pengakhiran Hubungan Kerja", Layout: "key_value_2col",
				Fields: []domain.LabelValue{
					lv("Nama Karyawan", emp.FullName), lv("Nomor Karyawan", emp.EmployeeNumber),
					lv("Jabatan", emp.PositionName), lv("Tanggal Terminasi", terminationDateText),
					lv("Hari Kerja Terakhir", lastWorkingText), lv("Alasan Pengakhiran", term.ReasonName),
					lv("Kategori Alasan", reasonCategoryLabel), lv("Nominal Kompensasi", severanceText),
					lv("Catatan Serah Terima", term.HandoverNotes),
				},
			},
		},
		Signatories: map[string]string{
			"manajemen_hrd": resolveHRDOfficialName(ctx, q, companyID, outletID),
			"karyawan":      emp.FullName,
		},
		Placeholders: ph,
	}
	mergeCommon(data)
	return data, nil
}

// -----------------------------------------------------------------------------
// EXPERIENCE_CERTIFICATE
// -----------------------------------------------------------------------------

type experienceCertificateProvider struct{}

func (experienceCertificateProvider) DocType() string            { return "EXPERIENCE_CERTIFICATE" }
func (experienceCertificateProvider) RequiredPermission() string { return "hr:self:read" }

func (experienceCertificateProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	emp, err := fetchWorkforceEmployee(ctx, q, sourceRef)
	if err != nil {
		return nil, err
	}
	company, outlet, companyID, outletID, err := employeeCompanyOutlet(ctx, q, emp)
	if err != nil {
		return nil, err
	}
	lastWorkingRaw := ""
	if term, err := fetchTerminationByEmployee(ctx, q, emp.ID); err == nil && term != nil {
		lastWorkingRaw = term.LastWorkingDate
	} else if strings.TrimSpace(emp.ResignedAt) != "" {
		lastWorkingRaw = emp.ResignedAt
	}
	joinedText := formatISODate(emp.JoinedAt)
	lastWorkingText := formatISODate(lastWorkingRaw)
	tenure := formatTenure(emp.JoinedAt, lastWorkingRaw)
	ph := map[string]string{
		"employee_name": emp.FullName, "employee_number": emp.EmployeeNumber,
		"position_name": strVal(emp.PositionName), "joined_at": joinedText,
		"last_working_date": lastWorkingText, "tenure_text": tenure,
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: "PAKLARING-" + emp.EmployeeNumber,
		DocumentDate:   time.Now(),
		StatusLabel:    "Diterbitkan",
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		MetaFields: []domain.LabelValue{
			lv("Nama Karyawan", emp.FullName), lv("Nomor Karyawan", emp.EmployeeNumber),
			lv("Jabatan", emp.PositionName), lv("Tanggal Bergabung", joinedText),
			lv("Hari Kerja Terakhir", lastWorkingText), lv("Masa Kerja", tenure),
		},
		Sections: []domain.DocumentSection{
			{
				Key: "ringkasan", Title: "Ringkasan Masa Kerja", Layout: "key_value_2col",
				Fields: []domain.LabelValue{
					lv("Nama Karyawan", emp.FullName), lv("Nomor Karyawan", emp.EmployeeNumber),
					lv("Jabatan", emp.PositionName), lv("Tanggal Bergabung", joinedText),
					lv("Hari Kerja Terakhir", lastWorkingText), lv("Masa Kerja", tenure),
				},
			},
		},
		Signatories: map[string]string{
			"manajemen_hrd": resolveHRDOfficialName(ctx, q, companyID, outletID),
		},
		Placeholders: ph,
	}
	mergeCommon(data)
	return data, nil
}
