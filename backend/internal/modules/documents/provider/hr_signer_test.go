package provider

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/documents/domain"
)

func TestProviderHRDSignerResolutionAndWitness(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL belum di-set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("koneksi database: %v", err)
	}
	defer pool.Close()

	// Existing disciplinary letter: HRD must be the active non-clinical HR
	// manager, WITNESS stays empty, EMPLOYEE is the accused employee.
	disc, err := (disciplinaryLetterProvider{}).FetchDocument(
		ctx, pool, "22222222-0012-4000-8000-000000000001", domain.ActorContext{})
	if err != nil {
		t.Fatalf("fetch disciplinary letter: %v", err)
	}
	if got := strings.TrimSpace(disc.Signatories["hrd"]); got != "Maya Anggraini" {
		t.Fatalf("slot HRD = %q, ingin Maya Anggraini (bukan dokter/non-HRD)", got)
	}
	for _, forbidden := range []string{"dr.", "Dokter", "Hendra Gunawan", "Hambalang"} {
		if strings.Contains(disc.Signatories["hrd"], forbidden) {
			t.Fatalf("slot HRD mengandung kandidat terlarang %q: %q", forbidden, disc.Signatories["hrd"])
		}
	}
	if got := strings.TrimSpace(disc.Signatories["saksi"]); got != "" {
		t.Fatalf("slot WITNESS harus kosong bila sumber tidak punya data saksi, dapat %q", got)
	}
	if got := strings.TrimSpace(disc.Signatories["karyawan"]); got != "Dewi Anggraini" {
		t.Fatalf("slot EMPLOYEE = %q, ingin Dewi Anggraini", got)
	}

	// Appraisal: employee & supervisor remain accurate, HRD resolved safely.
	appr, err := (employeeAppraisalProvider{}).FetchDocument(
		ctx, pool, "22222222-0011-4000-8000-000000000003", domain.ActorContext{})
	if err != nil {
		t.Fatalf("fetch appraisal: %v", err)
	}
	if strings.TrimSpace(appr.Signatories["karyawan"]) == "" {
		t.Fatal("slot EMPLOYEE pada appraisal tidak boleh kosong")
	}
	if strings.TrimSpace(appr.Signatories["penilai"]) == "" {
		t.Fatal("slot SUPERVISOR pada appraisal tidak boleh kosong")
	}
	if got := strings.TrimSpace(appr.Signatories["hrd"]); got != "Maya Anggraini" {
		t.Fatalf("slot HRD appraisal = %q, ingin Maya Anggraini", got)
	}

	// Attendance leave request: HRD resolved from active HR role, not doctor.
	leave, err := (leaveRequestProvider{}).FetchDocument(
		ctx, pool, "10568f8c-eb7d-4a40-915b-2c623d5c4a8e", domain.ActorContext{})
	if err != nil {
		t.Fatalf("fetch leave request: %v", err)
	}
	if got := strings.TrimSpace(leave.Signatories["hrd"]); got != "Maya Anggraini" {
		t.Fatalf("slot HRD cuti = %q, ingin Maya Anggraini", got)
	}

	// Isolated company inside a rolled-back transaction:
	// 1) A doctor with an HR-like position is never selected.
	// 2) A genuine active HR role candidate is selected.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer tx.Rollback(ctx)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano()%1_000_000_000)
	companyCode := "TSTHR" + suffix
	var companyID int
	if err := tx.QueryRow(ctx, `INSERT INTO master.companies (code, name) VALUES ($1, $2) RETURNING id`,
		companyCode, "Uji Resolusi HRD "+suffix).Scan(&companyID); err != nil {
		t.Fatalf("buat perusahaan uji: %v", err)
	}
	var hrPositionID int
	if err := tx.QueryRow(ctx, `SELECT id FROM hr.job_positions WHERE name ILIKE '%HR%' ORDER BY id LIMIT 1`).Scan(&hrPositionID); err != nil {
		t.Fatalf("cari jabatan HR uji: %v", err)
	}
	var outletID int
	if err := tx.QueryRow(ctx, `SELECT id FROM master.outlets WHERE company_id = 1 ORDER BY id LIMIT 1`).Scan(&outletID); err != nil {
		t.Fatalf("cari cabang uji: %v", err)
	}

	// Doctor candidate with DOCTOR role and HR position.
	var docUserID, docEmpID string
	if err := tx.QueryRow(ctx, `INSERT INTO iam.users (username, email, password_hash, full_name)
		VALUES ($1, $2, 'x', $3) RETURNING id::text`,
		"doc.hrd."+suffix, "doc.hrd."+suffix+"@uji.local", "dr. Uji Klinik "+suffix).Scan(&docUserID); err != nil {
		t.Fatalf("buat user dokter uji: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO iam.user_roles (user_id, role_id)
		SELECT $1::uuid, r.id FROM iam.roles r WHERE r.code = 'DOCTOR'`, docUserID); err != nil {
		t.Fatalf("pasang role DOCTOR uji: %v", err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO hr.employees (employee_number, user_id, company_id, home_outlet_id, full_name)
		VALUES ($1, $2::uuid, $3, $4, $5) RETURNING id::text`,
		"EMP-DOC-"+suffix, docUserID, companyID, outletID, "dr. Uji Klinik "+suffix).Scan(&docEmpID); err != nil {
		t.Fatalf("buat karyawan dokter uji: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO hr.employee_assignments
		(employee_id, outlet_id, position_id, is_primary, effective_from)
		VALUES ($1::uuid, $2, $3, TRUE, CURRENT_DATE)`, docEmpID, outletID, hrPositionID); err != nil {
		t.Fatalf("penempatan dokter uji: %v", err)
	}
	if got := resolveHRDOfficialName(ctx, tx, companyID, outletID); got != "" {
		t.Fatalf("dokter tidak boleh menjadi HRD, dapat %q", got)
	}

	// Genuine HR manager candidate in the same company/outlet.
	var hrUserID, hrEmpID string
	if err := tx.QueryRow(ctx, `INSERT INTO iam.users (username, email, password_hash, full_name)
		VALUES ($1, $2, 'x', $3) RETURNING id::text`,
		"hr.mgr."+suffix, "hr.mgr."+suffix+"@uji.local", "Uji HR Manager "+suffix).Scan(&hrUserID); err != nil {
		t.Fatalf("buat user HR uji: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO iam.user_roles (user_id, role_id)
		SELECT $1::uuid, r.id FROM iam.roles r WHERE r.code = 'HR_MGR'`, hrUserID); err != nil {
		t.Fatalf("pasang role HR_MGR uji: %v", err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO hr.employees (employee_number, user_id, company_id, home_outlet_id, full_name)
		VALUES ($1, $2::uuid, $3, $4, $5) RETURNING id::text`,
		"EMP-HR-"+suffix, hrUserID, companyID, outletID, "Uji HR Manager "+suffix).Scan(&hrEmpID); err != nil {
		t.Fatalf("buat karyawan HR uji: %v", err)
	}
	if got := resolveHRDOfficialName(ctx, tx, companyID, outletID); got != "Uji HR Manager "+suffix {
		t.Fatalf("kandidat HRD sah = %q, ingin Uji HR Manager %s", got, suffix)
	}

	// External account with an HR role must never be selected as HRD official,
	// even if linked directly at DB level.
	var extUserID, extEmpID string
	if err := tx.QueryRow(ctx, `INSERT INTO iam.users (username, email, password_hash, full_name, user_type, external_party_type)
		VALUES ($1, $2, 'x', $3, 'EXTERNAL', 'VENDOR') RETURNING id::text`,
		"ext.hrd."+suffix, "ext.hrd."+suffix+"@uji.local", "External HR Salah "+suffix).Scan(&extUserID); err != nil {
		t.Fatalf("buat user eksternal uji: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO iam.user_roles (user_id, role_id)
		SELECT $1::uuid, r.id FROM iam.roles r WHERE r.code = 'HR_MGR'`, extUserID); err != nil {
		t.Fatalf("pasang role eksternal uji: %v", err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO hr.employees (employee_number, user_id, company_id, home_outlet_id, full_name)
		VALUES ($1, $2::uuid, $3, $4, $5) RETURNING id::text`,
		"EMP-EXT-HR-"+suffix, extUserID, companyID, outletID, "External HR Salah "+suffix).Scan(&extEmpID); err != nil {
		t.Fatalf("buat karyawan eksternal uji: %v", err)
	}
	if got := resolveHRDOfficialName(ctx, tx, companyID, outletID); got != "Uji HR Manager "+suffix {
		t.Fatalf("akun eksternal tidak boleh dipilih sebagai HRD, dapat %q", got)
	}
}
