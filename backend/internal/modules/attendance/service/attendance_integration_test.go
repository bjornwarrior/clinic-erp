package service

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
	"github.com/username/project-erp/backend/internal/modules/attendance/repository"
)

// -----------------------------------------------------------------------------
// Test harness (no skips: the verification gate always provides DATABASE_URL)
// -----------------------------------------------------------------------------

func attendanceTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Fatal("TEST_DATABASE_URL / DATABASE_URL wajib di-set untuk integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("gagal konek database: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("database tidak tersedia: %v", err)
	}
	return pool
}

func attendanceTx(t *testing.T, pool *pgxpool.Pool) (context.Context, pgx.Tx) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("gagal membuka transaksi: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	return ctx, tx
}

func mustScalar[T any](t *testing.T, ctx context.Context, tx pgx.Tx, query string, args ...any) T {
	t.Helper()
	var v T
	if err := tx.QueryRow(ctx, query, args...).Scan(&v); err != nil {
		t.Fatalf("query gagal: %v\nquery: %s", err, query)
	}
	return v
}

// -----------------------------------------------------------------------------
// 1. Pure calculation layer (Haversine & time arithmetic in Go, no DB)
// -----------------------------------------------------------------------------

func TestAttendanceCalculations(t *testing.T) {
	// Haversine: Monas (-6.175392, 106.827153) to a point ~1.1km away.
	dist := HaversineMeters(-6.175392, 106.827153, -6.184000, 106.827153)
	if dist < 940 || dist > 970 {
		t.Fatalf("Haversine tidak akurat: %.2f meter", dist)
	}
	if !WithinGeofence(100, 150) || WithinGeofence(200, 150) || WithinGeofence(0, 0) {
		t.Fatal("validasi geofence tidak sesuai")
	}

	start := time.Date(2026, 3, 15, 8, 0, 0, 0, Jakarta)
	if got := LateMinutes(start, 10, start.Add(5*time.Minute)); got != 0 {
		t.Fatalf("masih dalam toleransi seharusnya 0, dapat %d", got)
	}
	if got := LateMinutes(start, 10, start.Add(25*time.Minute)); got != 25 {
		t.Fatalf("terlambat 25 menit, dapat %d", got)
	}
	end := time.Date(2026, 3, 15, 17, 0, 0, 0, Jakarta)
	if got := EarlyLeaveMinutes(end, end.Add(-30*time.Minute)); got != 30 {
		t.Fatalf("pulang cepat 30 menit, dapat %d", got)
	}
	if got := EarlyLeaveMinutes(end, end.Add(10*time.Minute)); got != 0 {
		t.Fatalf("pulang lewat seharusnya 0, dapat %d", got)
	}
	if got := TotalWorkMinutes(end.Add(-9*time.Hour), end); got != 540 {
		t.Fatalf("total kerja seharusnya 540, dapat %d", got)
	}
	if AttendanceStatus(false, 0) != "ABSENT" || AttendanceStatus(true, 0) != "PRESENT" || AttendanceStatus(true, 3) != "LATE" {
		t.Fatal("penentuan status kehadiran tidak sesuai")
	}
	first, last, err := PeriodRange("2026-02")
	if err != nil || first != "2026-02-01" || last != "2026-02-28" {
		t.Fatalf("PeriodRange salah: %s %s %v", first, last, err)
	}
	if _, _, err := PeriodRange("2026-13"); err == nil {
		t.Fatal("periode tidak valid seharusnya ditolak")
	}
}

// -----------------------------------------------------------------------------
// 2. Hybrid primary key typing (INT identity masters, UUID core, BIGINT audit)
// -----------------------------------------------------------------------------

func TestAttendanceSchemaHybridIDs(t *testing.T) {
	pool := attendanceTestDB(t)
	ctx, tx := attendanceTx(t, pool)

	cases := []struct {
		table  string
		column string
		want   string
	}{
		{"shifts", "id", "integer"},
		{"shift_patterns", "id", "integer"},
		{"work_locations", "id", "integer"},
		{"holiday_calendars", "id", "integer"},
		{"leave_types", "id", "integer"},
		{"work_schedules", "id", "uuid"},
		{"attendance_logs", "id", "uuid"},
		{"daily_attendances", "id", "uuid"},
		{"attendance_corrections", "id", "uuid"},
		{"leave_requests", "id", "uuid"},
		{"monthly_attendance_summaries", "id", "uuid"},
		{"attendance_audit_logs", "id", "bigint"},
	}
	for _, c := range cases {
		got := mustScalar[string](t, ctx, tx, `
			SELECT data_type FROM information_schema.columns
			WHERE table_schema = 'attendance' AND table_name = $1 AND column_name = $2
		`, c.table, c.column)
		if got != c.want {
			t.Fatalf("%s.%s bertipe %s, seharusnya %s", c.table, c.column, got, c.want)
		}
	}

	// Audit CHECK constraint must cover the extended entity types and actions.
	mustScalar[int](t, ctx, tx, `
		SELECT 1 FROM pg_constraint
		WHERE conrelid = 'attendance.attendance_audit_logs'::regclass AND contype = 'c'
		  AND pg_get_constraintdef(oid) LIKE '%SHIFT_SWAP%'
		LIMIT 1
	`)
}

// -----------------------------------------------------------------------------
// 3. Full rollback-safe integration flow across the module repositories
// -----------------------------------------------------------------------------

func TestAttendanceIntegrationRollbackSafe(t *testing.T) {
	pool := attendanceTestDB(t)
	ctx, tx := attendanceTx(t, pool)
	repo := repository.New(pool)

	employeeID := mustScalar[string](t, ctx, tx, `
		SELECT id::text FROM hr.employees
		WHERE is_active = true AND employment_status NOT IN ('RESIGNED','TERMINATED','RETIRED')
		ORDER BY employee_number LIMIT 1`)
	approverID := mustScalar[string](t, ctx, tx, `
		SELECT id::text FROM hr.employees WHERE user_id IS NOT NULL ORDER BY employee_number LIMIT 1`)
	outletID := mustScalar[int](t, ctx, tx, `SELECT id FROM master.outlets ORDER BY id LIMIT 1`)

	// ---- master data (INT identity) -----------------------------------------
	shift, err := repo.CreateShift(ctx, tx, attdomain.UpsertShiftRequest{
		Code: "IT-REG", Name: "Shift Integrasi", StartTime: "09:00", EndTime: "18:00",
		GraceMinutes: 10, IsOvernight: false,
	})
	if err != nil {
		t.Fatalf("CreateShift: %v", err)
	}
	fetchedShift, err := repo.GetShift(ctx, tx, shift.ID)
	if err != nil || fetchedShift.Code != "IT-REG" {
		t.Fatalf("GetShift same-tx gagal: %+v err=%v", fetchedShift, err)
	}
	updatedShift, err := repo.UpdateShift(ctx, tx, shift.ID, attdomain.UpsertShiftRequest{
		Code: "IT-REG", Name: "Shift Integrasi Diperbarui", StartTime: "09:00", EndTime: "18:00",
		GraceMinutes: 15, IsOvernight: false,
	})
	if err != nil || updatedShift.Name != "Shift Integrasi Diperbarui" || updatedShift.GraceMinutes != 15 {
		t.Fatalf("UpdateShift gagal: %+v err=%v", updatedShift, err)
	}

	pattern, err := repo.CreateShiftPattern(ctx, tx, attdomain.UpsertShiftPatternRequest{
		Code: "IT-P5", Name: "Pola Integrasi", PatternDays: 7,
	})
	if err != nil || pattern.PatternDays != 7 {
		t.Fatalf("CreateShiftPattern: %+v err=%v", pattern, err)
	}

	location, err := repo.CreateWorkLocation(ctx, tx, attdomain.UpsertWorkLocationRequest{
		OutletID: outletID, Code: "IT-LOC", Name: "Lokasi Integrasi",
		Latitude: floatPtr(-6.2087634), Longitude: floatPtr(106.8455990), RadiusMeters: 150,
	})
	if err != nil || location.RadiusMeters != 150 {
		t.Fatalf("CreateWorkLocation: %+v err=%v", location, err)
	}

	holiday, err := repo.CreateHoliday(ctx, tx, attdomain.UpsertHolidayRequest{
		HolidayDate: "2099-01-01", Name: "Libur Integrasi", IsNational: true,
	}, 2099)
	if err != nil || holiday.Name != "Libur Integrasi" {
		t.Fatalf("CreateHoliday: %+v err=%v", holiday, err)
	}

	leaveType, err := repo.CreateLeaveType(ctx, tx, attdomain.UpsertLeaveTypeRequest{
		Code: "IT-CT", Name: "Cuti Integrasi", MaxDaysPerYear: intPtr(12),
	})
	if err != nil || leaveType.Code != "IT-CT" {
		t.Fatalf("CreateLeaveType: %+v err=%v", leaveType, err)
	}

	// ---- roster / work schedule ---------------------------------------------
	workDate := "2099-03-15"
	schedule, err := repo.CreateWorkSchedule(ctx, tx, attdomain.CreateWorkScheduleRequest{
		EmployeeID: employeeID, OutletID: outletID, ShiftID: shift.ID, WorkDate: workDate,
	}, "MANUAL", "SCHEDULED")
	if err != nil || schedule.EmployeeName == nil || *schedule.EmployeeName == "" {
		t.Fatalf("CreateWorkSchedule tidak mengembalikan nama karyawan: %+v err=%v", schedule, err)
	}
	found, err := repo.FindScheduleByEmployeeDate(ctx, tx, employeeID, workDate)
	if err != nil || found.ID != schedule.ID {
		t.Fatalf("FindScheduleByEmployeeDate gagal: %+v err=%v", found, err)
	}
	schedules, total, err := repo.ListWorkSchedules(ctx, tx, repository.WorkScheduleFilter{
		EmployeeID: employeeID, DateFrom: workDate, DateTo: workDate, Page: 1, Limit: 10,
	})
	if err != nil || total == 0 || len(schedules) == 0 || schedules[0].ShiftName == nil {
		t.Fatalf("ListWorkSchedules tidak mengembalikan data gabungan: total=%d err=%v", total, err)
	}

	// ---- attendance log + write-through daily recalculation -----------------
	clockInAt := time.Date(2099, 3, 15, 9, 20, 0, 0, Jakarta) // 20 minutes after start
	clockInLogID, err := repo.InsertAttendanceLog(ctx, tx, repository.InsertAttendanceLogParams{
		EmployeeID: employeeID, OutletID: intPtr(outletID), WorkLocationID: intPtr(location.ID),
		LogType: "CLOCK_IN", LoggedAt: clockInAt, Latitude: floatPtr(-6.2087634),
		Longitude: floatPtr(106.8455990), DistanceMeters: floatPtr(12.5), IsWithinGeofence: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("InsertAttendanceLog CLOCK_IN: %v", err)
	}
	late := LateMinutes(clockInAt.Add(-20*time.Minute), updatedShift.GraceMinutes, clockInAt)
	daily, err := repo.UpsertClockIn(ctx, tx, repository.UpsertClockInParams{
		EmployeeID: employeeID, WorkDate: workDate, ScheduleID: &schedule.ID, ShiftID: intPtr(shift.ID),
		OutletID: intPtr(outletID), WorkLocationID: intPtr(location.ID), ClockInAt: clockInAt,
		ClockInLogID: clockInLogID, LateMinutes: late, Status: AttendanceStatus(true, late),
	})
	if err != nil {
		t.Fatalf("UpsertClockIn: %v", err)
	}
	if daily.Status != "LATE" || daily.LateMinutes != 20 {
		t.Fatalf("rekap clock-in salah: status=%s late=%d", daily.Status, daily.LateMinutes)
	}

	clockOutAt := time.Date(2099, 3, 15, 17, 45, 0, 0, Jakarta)
	clockOutLogID, err := repo.InsertAttendanceLog(ctx, tx, repository.InsertAttendanceLogParams{
		EmployeeID: employeeID, OutletID: intPtr(outletID), WorkLocationID: intPtr(location.ID),
		LogType: "CLOCK_OUT", LoggedAt: clockOutAt, Latitude: floatPtr(-6.2087634),
		Longitude: floatPtr(106.8455990), DistanceMeters: floatPtr(20), IsWithinGeofence: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("InsertAttendanceLog CLOCK_OUT: %v", err)
	}
	clocked, err := repo.UpdateClockOut(ctx, tx, repository.UpdateClockOutParams{
		DailyID: daily.ID, ClockOutAt: clockOutAt, ClockOutLogID: clockOutLogID,
		TotalWorkMinutes:  TotalWorkMinutes(clockInAt, clockOutAt),
		EarlyLeaveMinutes: EarlyLeaveMinutes(clockOutAt.Add(15*time.Minute), clockOutAt),
		Status:            "LATE",
	})
	if err != nil || clocked.TotalWorkMinutes == nil || *clocked.TotalWorkMinutes != int(clockOutAt.Sub(clockInAt).Minutes()) {
		t.Fatalf("UpdateClockOut gagal: %+v err=%v", clocked, err)
	}

	// Edit shift => recalculation + same-transaction audit trail.
	newLate := 20
	recalc, err := repo.ApplyDailyRecalculation(ctx, tx, repository.RecalcDailyParams{
		DailyID: daily.ID, ShiftID: intPtr(shift.ID), ClockInAt: &clockInAt, ClockOutAt: &clockOutAt,
		LateMinutes: newLate, EarlyLeaveMinutes: 0,
		TotalWorkMinutes: intPtr(TotalWorkMinutes(clockInAt, clockOutAt)), Status: "LATE",
	})
	if err != nil || recalc.LateMinutes != newLate {
		t.Fatalf("ApplyDailyRecalculation gagal: %+v err=%v", recalc, err)
	}
	if err := repo.InsertAudit(ctx, tx, repository.AuditEntry{
		EntityType: "DAILY_ATTENDANCE", EntityID: daily.ID, Action: "SHIFT_CHANGED",
		EmployeeID: &employeeID, ActorEmployeeID: &approverID, OutletID: &outletID,
		Reason:    strPtr("Rotasi shift kebutuhan klinik"),
		OldValues: map[string]any{"shift_name": "Shift Integrasi", "late_minutes": 20},
		NewValues: map[string]any{"shift_name": "Shift Integrasi Diperbarui", "late_minutes": 20},
	}); err != nil {
		t.Fatalf("InsertAudit: %v", err)
	}
	audits, auditTotal, err := repo.ListAuditLogs(ctx, tx, attdomain.AuditFilter{
		EntityType: "DAILY_ATTENDANCE", EmployeeID: employeeID, Page: 1, Limit: 20,
	})
	if err != nil || auditTotal == 0 || len(audits) == 0 {
		t.Fatalf("ListAuditLogs tidak mengembalikan audit: total=%d err=%v", auditTotal, err)
	}
	if audits[0].Reason == nil || *audits[0].Reason == "" || audits[0].NewValues == nil {
		t.Fatalf("audit tidak menyimpan reason/nilai baru: %+v", audits[0])
	}

	verified, err := repo.SetDailyVerified(ctx, tx, daily.ID, approverID)
	if err != nil || !verified.IsVerified {
		t.Fatalf("SetDailyVerified gagal: %+v err=%v", verified, err)
	}

	// ---- leave: quota deduction + approval history --------------------------
	balance, err := repo.UpsertLeaveBalance(ctx, tx, attdomain.UpsertLeaveBalanceRequest{
		EmployeeID: employeeID, LeaveTypeID: leaveType.ID, PeriodYear: 2099, EntitledDays: 12,
	})
	if err != nil || balance.RemainingDays != 12 {
		t.Fatalf("UpsertLeaveBalance gagal: %+v err=%v", balance, err)
	}
	if err := repo.AddUsedLeaveDays(ctx, tx, employeeID, leaveType.ID, 2099, 2); err != nil {
		t.Fatalf("AddUsedLeaveDays: %v", err)
	}
	afterUse, err := repo.GetLeaveBalance(ctx, tx, employeeID, leaveType.ID, 2099)
	if err != nil || afterUse.RemainingDays != 10 {
		t.Fatalf("sisa kuota cuti salah: %+v err=%v", afterUse, err)
	}
	// Over-quota deduction must be rejected.
	if err := repo.AddUsedLeaveDays(ctx, tx, employeeID, leaveType.ID, 2099, 99); err == nil {
		t.Fatal("pemotongan kuota melebihi sisa seharusnya ditolak")
	}
	leaveNumber, err := repo.NextLeaveNumber(ctx, tx, "IT-LV")
	if err != nil || leaveNumber == "" {
		t.Fatalf("NextLeaveNumber: %v", err)
	}
	request, err := repo.CreateLeaveRequest(ctx, tx, repository.CreateLeaveRequestParams{
		EmployeeID: employeeID, LeaveTypeID: leaveType.ID, StartDate: workDate, EndDate: "2099-03-16",
		DaysRequested: 2, Reason: "Keperluan keluarga integrasi",
	}, leaveNumber)
	if err != nil || request.Status != "PENDING" {
		t.Fatalf("CreateLeaveRequest: %+v err=%v", request, err)
	}
	if err := repo.InsertLeaveApproval(ctx, tx, request.ID, approverID, "APPROVED", "Disetujui untuk pengujian"); err != nil {
		t.Fatalf("InsertLeaveApproval: %v", err)
	}
	if err := repo.UpdateLeaveRequestStatus(ctx, tx, request.ID, "APPROVED"); err != nil {
		t.Fatalf("UpdateLeaveRequestStatus: %v", err)
	}
	approved, err := repo.GetLeaveRequest(ctx, tx, request.ID)
	if err != nil || approved.Status != "APPROVED" || len(approved.Approvals) != 1 {
		t.Fatalf("GetLeaveRequest setelah approval salah: %+v err=%v", approved, err)
	}
	// Re-processing an approved request must fail deterministically.
	if err := repo.UpdateLeaveRequestStatus(ctx, tx, request.ID, "APPROVED"); err == nil {
		t.Fatal("approval ganda seharusnya ditolak")
	}

	// ---- correction: create + decide ---------------------------------------
	proposedOut := time.Date(2099, 3, 15, 18, 0, 0, 0, Jakarta)
	correction, err := repo.CreateCorrection(ctx, tx, repository.CreateCorrectionParams{
		EmployeeID: employeeID, DailyAttendanceID: &daily.ID, CorrectionType: "FORGOT_CLOCK",
		ProposedClockOut: &proposedOut, Reason: "Lupa clock-out saat menangani pasien",
	})
	if err != nil || correction.Status != "PENDING" || correction.EmployeeName == nil {
		t.Fatalf("CreateCorrection: %+v err=%v", correction, err)
	}
	decided, err := repo.DecideCorrection(ctx, tx, correction.ID, approverID, "APPROVED", "Diverifikasi atasan")
	if err != nil || decided.Status != "APPROVED" {
		t.Fatalf("DecideCorrection: %+v err=%v", decided, err)
	}

	// ---- monthly summary + payroll lock ------------------------------------
	if err := repo.UpsertMonthlySummary(ctx, tx, repository.UpsertMonthlyParams{
		EmployeeID: employeeID, Period: "2099-03", TotalWorkDays: 1, TotalLateMinutes: 20,
		TotalLeaveDays: 0, TotalAbsentDays: 0, TotalOfficialDutyDays: 0,
	}); err != nil {
		t.Fatalf("UpsertMonthlySummary: %v", err)
	}
	locked, err := repo.IsPeriodLocked(ctx, tx, employeeID, "2099-03")
	if err != nil || locked {
		t.Fatalf("periode seharusnya belum terkunci: locked=%v err=%v", locked, err)
	}
	affected, err := repo.LockMonthlyPeriod(ctx, tx, "2099-03", nil, true, approverID)
	if err != nil || affected == 0 {
		t.Fatalf("LockMonthlyPeriod: affected=%d err=%v", affected, err)
	}
	locked, err = repo.IsPeriodLocked(ctx, tx, employeeID, "2099-03")
	if err != nil || !locked {
		t.Fatalf("periode seharusnya terkunci: locked=%v err=%v", locked, err)
	}
	// Upsert while locked must not overwrite the locked summary.
	if err := repo.UpsertMonthlySummary(ctx, tx, repository.UpsertMonthlyParams{
		EmployeeID: employeeID, Period: "2099-03", TotalWorkDays: 99,
	}); err != nil {
		t.Fatalf("UpsertMonthlySummary saat terkunci: %v", err)
	}
	summary, err := repo.GetMonthlySummary(ctx, tx, employeeID, "2099-03")
	if err != nil || summary == nil || summary.TotalWorkDays != 1 {
		t.Fatalf("rekap terkunci berubah: %+v err=%v", summary, err)
	}

	// ---- audit CHECK hard-fail (savepoint keeps the outer tx usable) -------
	saveTx, err := tx.Begin(ctx)
	if err != nil {
		t.Fatalf("savepoint: %v", err)
	}
	if err := repo.InsertAudit(ctx, saveTx, repository.AuditEntry{
		EntityType: "TIDAK_DIKENAL", EntityID: daily.ID, Action: "CREATED",
	}); err == nil {
		t.Fatal("audit dengan entity_type tidak valid seharusnya gagal (CHECK constraint)")
	}
	if err := saveTx.Rollback(ctx); err != nil {
		t.Fatalf("rollback savepoint: %v", err)
	}
	// Outer transaction still works after the failed audit branch.
	if _, err := repo.ListShifts(ctx, tx, false, ""); err != nil {
		t.Fatalf("transaksi luar tidak dapat dipakai setelah savepoint rollback: %v", err)
	}
}

func intPtr(v int) *int           { return &v }
func floatPtr(v float64) *float64 { return &v }
func boolPtr(v bool) *bool        { return &v }
func strPtr(v string) *string     { return &v }
