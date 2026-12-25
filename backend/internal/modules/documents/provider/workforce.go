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

type workforceEmployee struct {
	ID               string
	EmployeeNumber   string
	FullName         string
	LegalName        string
	Nickname         string
	UserID           string
	PhotoURL         string
	ImageURLPerson   string
	Email            string
	PhoneNumber      string
	BirthDate        string
	Gender           string
	MaritalStatus    string
	EmploymentStatus string
	JoinedAt         string
	ResignedAt       string
	CompanyID        int
	HomeOutletID     *int
	OutletName       string
	PositionName     string
	JobLevelName     string
}

func fetchWorkforceEmployee(ctx context.Context, q dbtx.DBTX, employeeID string) (*workforceEmployee, error) {
	employeeID = strings.TrimSpace(employeeID)
	if employeeID == "" {
		return nil, ErrNotFound
	}
	var e workforceEmployee
	err := q.QueryRow(ctx, `SELECT e.id::text, e.employee_number, e.full_name,
		COALESCE(e.legal_name,''), COALESCE(e.nickname,''), COALESCE(e.user_id::text,''),
		COALESCE(e.photo_url,''), COALESCE(e.image_url_person,''),
		COALESCE(e.email,''), COALESCE(e.phone_number,''), COALESCE(e.birth_date::text,''),
		COALESCE(e.gender,''), COALESCE(e.marital_status,''), e.employment_status,
		COALESCE(e.joined_at::text,''), COALESCE(e.resigned_at::text,''),
		e.company_id, e.home_outlet_id,
		COALESCE(oa.name,''), COALESCE(jp.name,''), COALESCE(jl.name,'')
		FROM hr.employees e
		LEFT JOIN master.outlets oa ON oa.id = e.home_outlet_id
		LEFT JOIN LATERAL (
			SELECT ea.position_id, ea.job_level_id
			FROM hr.employee_assignments ea
			WHERE ea.employee_id = e.id AND ea.is_active = TRUE
			ORDER BY ea.is_primary DESC, ea.effective_from DESC NULLS LAST
			LIMIT 1
		) a ON TRUE
		LEFT JOIN hr.job_positions jp ON jp.id = a.position_id
		LEFT JOIN hr.job_levels jl ON jl.id = a.job_level_id
		WHERE e.id::text = $1`, employeeID).Scan(
		&e.ID, &e.EmployeeNumber, &e.FullName, &e.LegalName, &e.Nickname, &e.UserID,
		&e.PhotoURL, &e.ImageURLPerson, &e.Email, &e.PhoneNumber, &e.BirthDate,
		&e.Gender, &e.MaritalStatus, &e.EmploymentStatus, &e.JoinedAt, &e.ResignedAt,
		&e.CompanyID, &e.HomeOutletID, &e.OutletName, &e.PositionName, &e.JobLevelName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil karyawan: %w", err)
	}
	return &e, nil
}

func employeeCompanyOutlet(ctx context.Context, q dbtx.DBTX, e *workforceEmployee) (domain.PartyBlock, domain.PartyBlock, int, int, error) {
	var company, outlet domain.PartyBlock
	companyID := e.CompanyID
	if companyID > 0 {
		c, err := fetchCompany(ctx, q, companyID)
		if err == nil {
			company = c
		}
	}
	outletID := 0
	if e.HomeOutletID != nil {
		outletID = *e.HomeOutletID
		o, err := fetchOutlet(ctx, q, outletID)
		if err == nil {
			outlet = o
		}
	}
	return company, outlet, companyID, outletID, nil
}

func parseISODate(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t
	}
	return time.Time{}
}

func formatISODate(raw string) string {
	t := parseISODate(raw)
	if t.IsZero() {
		return "-"
	}
	return formatDateShort(t)
}

func formatISODateLong(raw string) string {
	t := parseISODate(raw)
	if t.IsZero() {
		return "-"
	}
	return formatDateLong(t)
}

func formatTenure(startRaw, endRaw string) string {
	start := parseISODate(startRaw)
	if start.IsZero() {
		return "-"
	}
	end := parseISODate(endRaw)
	if end.IsZero() {
		end = time.Now()
	}
	if end.Before(start) {
		return "0 tahun 0 bulan"
	}
	years := end.Year() - start.Year()
	months := int(end.Month()) - int(start.Month())
	if end.Day() < start.Day() {
		months--
	}
	if months < 0 {
		years--
		months += 12
	}
	if years < 0 {
		years = 0
		months = 0
	}
	return fmt.Sprintf("%d tahun %d bulan", years, months)
}

func maskPII(raw string, canRead bool) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "-"
	}
	if canRead {
		return raw
	}
	runes := []rune(raw)
	if len(runes) <= 4 {
		return "••••"
	}
	return "••••" + string(runes[len(runes)-4:])
}

var workforceStatusLabels = map[string]string{
	"ACTIVE": "Aktif", "INACTIVE": "Nonaktif", "RESIGNED": "Mengundurkan Diri",
	"TERMINATED": "Diberhentikan", "PROBATION": "Masa Percobaan", "CONTRACT": "Kontrak",
	"PERMANENT": "Tetap", "CLEARED": "Bersih", "PENDING": "Menunggu",
	"IN_PROGRESS": "Sedang Diproses", "COMPLETED": "Selesai", "PARTIAL": "Sebagian",
	"LATE_ARRIVAL": "Datang Terlambat", "EARLY_LEAVE": "Pulang Cepat",
	"OUTSTANDING": "Sangat Baik", "GOOD": "Baik", "FAIR": "Cukup", "POOR": "Kurang",
	"SP1": "Surat Peringatan 1", "SP2": "Surat Peringatan 2", "SP3": "Surat Peringatan 3",
	"WARNING": "Surat Peringatan", "TEGURAN": "Teguran Tertulis", "SUSPENSION": "Skorsing",
	"RESIGNATION": "Mengundurkan Diri", "TERMINATION": "Pemutusan Hubungan Kerja",
	"END_OF_CONTRACT": "Berakhirnya Kontrak", "RETIREMENT": "Pensiun",
	"MISCONDUCT": "Pelanggaran Berat", "OTHER": "Lainnya",
}

func workforceLabel(code string) string {
	key := strings.ToUpper(strings.TrimSpace(code))
	if label, ok := workforceStatusLabels[key]; ok {
		return label
	}
	return statusLabel(code)
}

func humanGender(code string) string {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "MALE", "L":
		return "Laki-laki"
	case "FEMALE", "P":
		return "Perempuan"
	case "":
		return "-"
	default:
		return statusLabel(code)
	}
}

func humanMaritalStatus(code string) string {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "SINGLE":
		return "Belum Menikah"
	case "MARRIED":
		return "Menikah"
	case "DIVORCED":
		return "Cerai"
	case "WIDOWED":
		return "Janda/Duda"
	case "":
		return "-"
	default:
		return statusLabel(code)
	}
}
