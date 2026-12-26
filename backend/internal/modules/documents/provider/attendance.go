package provider

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/username/project-erp/backend/internal/modules/documents/domain"
	"github.com/username/project-erp/backend/internal/shared/dbtx"
)

// -----------------------------------------------------------------------------
// LEAVE_REQUEST
// -----------------------------------------------------------------------------

type leaveRequestProvider struct{}

func (leaveRequestProvider) DocType() string            { return "LEAVE_REQUEST" }
func (leaveRequestProvider) RequiredPermission() string { return "attendance:self:read" }

func (leaveRequestProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	var leaveNumber, employeeID, employeeName, employeeNumber, outletName, leaveTypeName string
	var startDate, endDate, daysRaw, reason, status string
	var companyID int
	var homeOutletID *int
	var createdAt time.Time
	err := q.QueryRow(ctx, `SELECT lr.leave_number, lr.employee_id::text, e.full_name, e.employee_number,
		e.company_id, e.home_outlet_id, COALESCE(o.name,''), COALESCE(lt.name,''),
		lr.start_date::text, lr.end_date::text, lr.days_requested::text, COALESCE(lr.reason,''),
		lr.status, lr.created_at
		FROM attendance.leave_requests lr
		JOIN hr.employees e ON e.id = lr.employee_id
		LEFT JOIN master.outlets o ON o.id = e.home_outlet_id
		LEFT JOIN attendance.leave_types lt ON lt.id = lr.leave_type_id
		WHERE lr.id::text = $1`, strings.TrimSpace(sourceRef)).Scan(
		&leaveNumber, &employeeID, &employeeName, &employeeNumber, &companyID, &homeOutletID,
		&outletName, &leaveTypeName, &startDate, &endDate, &daysRaw, &reason, &status, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil pengajuan cuti: %w", err)
	}

	var company, outlet domain.PartyBlock
	if companyID > 0 {
		company, _ = fetchCompany(ctx, q, companyID)
	}
	outletID := 0
	if homeOutletID != nil {
		outletID = *homeOutletID
		outlet, _ = fetchOutlet(ctx, q, outletID)
	}

	rows, err := q.Query(ctx, `SELECT la.decided_at, COALESCE(ap.full_name,''), la.decision, COALESCE(la.note,'')
		FROM attendance.leave_approvals la
		LEFT JOIN hr.employees ap ON ap.id = la.approver_employee_id
		WHERE la.leave_request_id = $1::uuid
		ORDER BY la.approval_level, la.created_at, la.id`, strings.TrimSpace(sourceRef))
	if err != nil {
		return nil, fmt.Errorf("ambil riwayat persetujuan cuti: %w", err)
	}
	defer rows.Close()
	tableRows := make([]map[string]any, 0)
	approverName := ""
	decisionNote := ""
	for rows.Next() {
		var decidedAt *time.Time
		var approver, decision, note string
		if err := rows.Scan(&decidedAt, &approver, &decision, &note); err != nil {
			return nil, err
		}
		tableRows = append(tableRows, map[string]any{
			"decision_date": formatDateShortPtr(decidedAt),
			"approver_name": strVal(approver),
			"decision":      workforceLabel(decision),
			"note":          strVal(note),
		})
		if approver != "" {
			approverName = approver
		}
		if strings.TrimSpace(note) != "" {
			decisionNote = note
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	statusText := workforceLabel(status)
	startText := formatISODate(startDate)
	endText := formatISODate(endDate)
	daysText := formatQty(dec(daysRaw))
	ph := map[string]string{
		"employee_name": employeeName, "employee_number": employeeNumber,
		"leave_number": leaveNumber, "leave_type_name": strVal(leaveTypeName),
		"start_date": startText, "end_date": endText, "days_requested": daysText,
		"reason": strVal(reason), "approver_name": strVal(approverName),
		"decision_note": strVal(decisionNote),
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: leaveNumber,
		DocumentDate:   createdAt,
		StatusLabel:    statusText,
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		MetaFields: []domain.LabelValue{
			lv("Nama Karyawan", employeeName), lv("Nomor Karyawan", employeeNumber),
			lv("Jenis Cuti", leaveTypeName), lv("Tanggal Mulai", startText),
			lv("Tanggal Selesai", endText), lv("Jumlah Hari", daysText),
			lv("Alasan Pengajuan", reason), lv("Penyetuju", approverName),
			lv("Catatan Keputusan", decisionNote), lv("Status", statusText),
		},
		Sections: []domain.DocumentSection{
			{
				Key: "ringkasan", Title: "Ringkasan Pengajuan Cuti", Layout: "key_value_2col",
				Fields: []domain.LabelValue{
					lv("Nama Karyawan", employeeName), lv("Nomor Karyawan", employeeNumber),
					lv("Jenis Cuti", leaveTypeName), lv("Tanggal Mulai", startText),
					lv("Tanggal Selesai", endText), lv("Jumlah Hari", daysText),
					lv("Alasan Pengajuan", reason), lv("Status", statusText),
					lv("Penyetuju", approverName), lv("Catatan Keputusan", decisionNote),
				},
			},
		},
		Columns: mapColumns(
			col("decision_date", "Tanggal Keputusan"), col("approver_name", "Penyetuju"),
			col("decision", "Keputusan"), col("note", "Catatan"),
		),
		Rows: tableRows,
		Signatories: map[string]string{
			"karyawan": employeeName, "atasan": approverName,
			"hrd": resolveHRDOfficialName(ctx, q, companyID, outletID),
		},
		Placeholders: ph,
	}
	mergeCommon(data)
	return data, nil
}

// -----------------------------------------------------------------------------
// ATTENDANCE_PERMIT
// -----------------------------------------------------------------------------

type attendancePermitProvider struct{}

func (attendancePermitProvider) DocType() string            { return "ATTENDANCE_PERMIT" }
func (attendancePermitProvider) RequiredPermission() string { return "attendance:self:read" }

func (attendancePermitProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	var permitNumber, employeeID, employeeName, employeeNumber, outletName string
	var workDate, permitType, permittedTime, reason, status, decisionNote, approverName string
	var approvedMinutes, companyID int
	var homeOutletID *int
	var createdAt time.Time
	var decidedAt *time.Time
	err := q.QueryRow(ctx, `SELECT p.permit_number, p.employee_id::text, e.full_name, e.employee_number,
		e.company_id, e.home_outlet_id, COALESCE(o.name,''),
		p.work_date::text, p.permit_type, to_char(p.permitted_time, 'HH24:MI'),
		COALESCE(p.approved_minutes,0), COALESCE(p.reason,''), p.status, p.created_at,
		p.decided_at, COALESCE(p.decision_note,''), COALESCE(ap.full_name,'')
		FROM attendance.attendance_permits p
		JOIN hr.employees e ON e.id = p.employee_id
		LEFT JOIN master.outlets o ON o.id = e.home_outlet_id
		LEFT JOIN hr.employees ap ON ap.id = p.decided_by_employee_id
		WHERE p.id::text = $1`, strings.TrimSpace(sourceRef)).Scan(
		&permitNumber, &employeeID, &employeeName, &employeeNumber, &companyID, &homeOutletID,
		&outletName, &workDate, &permitType, &permittedTime, &approvedMinutes, &reason, &status,
		&createdAt, &decidedAt, &decisionNote, &approverName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil izin waktu: %w", err)
	}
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

	statusText := workforceLabel(status)
	typeText := workforceLabel(permitType)
	workDateText := formatISODate(workDate)
	tableRows := make([]map[string]any, 0)
	if decidedAt != nil || approverName != "" {
		tableRows = append(tableRows, map[string]any{
			"decision_date": formatDateShortPtr(decidedAt),
			"approver_name": strVal(approverName),
			"decision":      statusText,
			"note":          strVal(decisionNote),
		})
	}
	ph := map[string]string{
		"employee_name": employeeName, "employee_number": employeeNumber,
		"permit_number": permitNumber, "permit_type_label": typeText,
		"work_date": workDateText, "permitted_time": permittedTime,
		"approved_minutes": strconv.Itoa(approvedMinutes), "reason": strVal(reason),
		"approver_name": strVal(approverName), "decision_note": strVal(decisionNote),
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: permitNumber,
		DocumentDate:   createdAt,
		StatusLabel:    statusText,
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		MetaFields: []domain.LabelValue{
			lv("Nama Karyawan", employeeName), lv("Nomor Karyawan", employeeNumber),
			lv("Jenis Izin", typeText), lv("Tanggal Kerja", workDateText),
			lv("Jam Batas Izin", permittedTime), lv("Menit Disetujui", strconv.Itoa(approvedMinutes)),
			lv("Alasan Pengajuan", reason), lv("Penyetuju", approverName),
			lv("Catatan Keputusan", decisionNote), lv("Status", statusText),
		},
		Sections: []domain.DocumentSection{
			{
				Key: "ringkasan", Title: "Ringkasan Izin Waktu", Layout: "key_value_2col",
				Fields: []domain.LabelValue{
					lv("Nama Karyawan", employeeName), lv("Nomor Karyawan", employeeNumber),
					lv("Jenis Izin", typeText), lv("Tanggal Kerja", workDateText),
					lv("Jam Batas Izin", permittedTime), lv("Menit Disetujui", strconv.Itoa(approvedMinutes)),
					lv("Alasan Pengajuan", reason), lv("Status", statusText),
					lv("Penyetuju", approverName), lv("Catatan Keputusan", decisionNote),
				},
			},
		},
		Columns: mapColumns(
			col("decision_date", "Tanggal Keputusan"), col("approver_name", "Penyetuju"),
			col("decision", "Keputusan"), col("note", "Catatan"),
		),
		Rows: tableRows,
		Signatories: map[string]string{
			"karyawan": employeeName, "atasan": approverName,
		},
		Placeholders: ph,
	}
	mergeCommon(data)
	return data, nil
}
