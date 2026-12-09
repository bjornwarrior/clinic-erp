package service

import (
	"errors"
	"testing"
	"time"

	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
	"github.com/username/project-erp/backend/internal/modules/attendance/repository"
)

func TestTimePermitCalculations(t *testing.T) {
	shiftStart := time.Date(2026, 12, 8, 8, 0, 0, 0, Jakarta)
	shiftEnd := time.Date(2026, 12, 8, 17, 0, 0, 0, Jakarta)
	latePermitBound := time.Date(2026, 12, 8, 10, 0, 0, 0, Jakarta)
	earlyPermitBound := time.Date(2026, 12, 8, 15, 0, 0, 0, Jakarta)

	// 1. Within grace period even with a late permit => 0 late, 0 excused.
	if unexcused, excused := LateMinutesWithPermit(shiftStart, 5, shiftStart.Add(4*time.Minute), &latePermitBound); unexcused != 0 || excused != 0 {
		t.Fatalf("dalam toleransi grace seharusnya (0, 0), dapat (%d, %d)", unexcused, excused)
	}

	// 2. Clock-in at 09:30 (<= 10:00 permitted_time) => 0 unexcused, 90 excused.
	if unexcused, excused := LateMinutesWithPermit(shiftStart, 5, time.Date(2026, 12, 8, 9, 30, 0, 0, Jakarta), &latePermitBound); unexcused != 0 || excused != 90 {
		t.Fatalf("datang 09:30 dgn izin 10:00 seharusnya (0, 90), dapat (%d, %d)", unexcused, excused)
	}

	// 3. Clock-in at 10:20 (> 10:00 permitted_time) => 20 unexcused, 120 excused.
	if unexcused, excused := LateMinutesWithPermit(shiftStart, 5, time.Date(2026, 12, 8, 10, 20, 0, 0, Jakarta), &latePermitBound); unexcused != 20 || excused != 120 {
		t.Fatalf("datang 10:20 dgn izin 10:00 seharusnya (20, 120), dapat (%d, %d)", unexcused, excused)
	}

	// 4. Clock-out at 17:05 (after shift end) => 0 unexcused, 0 excused.
	if unexcused, excused := EarlyLeaveMinutesWithPermit(shiftEnd, shiftEnd.Add(5*time.Minute), &earlyPermitBound); unexcused != 0 || excused != 0 {
		t.Fatalf("pulang setelah jam shift seharusnya (0, 0), dapat (%d, %d)", unexcused, excused)
	}

	// 5. Clock-out at 15:30 (>= 15:00 permitted_time) => 0 unexcused, 90 excused.
	if unexcused, excused := EarlyLeaveMinutesWithPermit(shiftEnd, time.Date(2026, 12, 8, 15, 30, 0, 0, Jakarta), &earlyPermitBound); unexcused != 0 || excused != 90 {
		t.Fatalf("pulang 15:30 dgn izin 15:00 seharusnya (0, 90), dapat (%d, %d)", unexcused, excused)
	}

	// 6. Clock-out at 14:30 (< 15:00 permitted_time) => 30 unexcused, 120 excused.
	if unexcused, excused := EarlyLeaveMinutesWithPermit(shiftEnd, time.Date(2026, 12, 8, 14, 30, 0, 0, Jakarta), &earlyPermitBound); unexcused != 30 || excused != 120 {
		t.Fatalf("pulang 14:30 dgn izin 15:00 seharusnya (30, 120), dapat (%d, %d)", unexcused, excused)
	}

	shift := &attdomain.Shift{StartTime: "08:00:00", EndTime: "17:00:00", GraceMinutes: 5}
	lateMins, err := AuthorizedPermitMinutes("2026-12-08", "LATE_ARRIVAL", "10:00", shift)
	if err != nil || lateMins != 120 {
		t.Fatalf("AuthorizedPermitMinutes LATE_ARRIVAL seharusnya 120, dapat %d err=%v", lateMins, err)
	}
	earlyMins, err := AuthorizedPermitMinutes("2026-12-08", "EARLY_LEAVE", "15:00", shift)
	if err != nil || earlyMins != 120 {
		t.Fatalf("AuthorizedPermitMinutes EARLY_LEAVE seharusnya 120, dapat %d err=%v", earlyMins, err)
	}

	// Monthly aggregation: same workday using both LATE_ARRIVAL & EARLY_LEAVE counts as 1 workday permit.
	p1 := "perm-1"
	p2 := "perm-2"
	agg := AggregateMonthlyRowsWithPermits([]attdomain.DailyAttendance{
		{
			WorkDate:                 "2026-12-08",
			Status:                   "PRESENT",
			LateMinutes:              0,
			EarlyLeaveMinutes:        0,
			ExcusedLateMinutes:       90,
			ExcusedEarlyLeaveMinutes: 60,
			LatePermitID:             &p1,
			EarlyLeavePermitID:       &p2,
		},
		{
			WorkDate:                 "2026-12-09",
			Status:                   "LATE",
			LateMinutes:              20,
			EarlyLeaveMinutes:        15,
			ExcusedLateMinutes:       120,
			ExcusedEarlyLeaveMinutes: 0,
			LatePermitID:             &p1,
		},
	}, nil)
	if agg.WorkDays != 2 || agg.LateMinutes != 20 || agg.EarlyLeaveMinutes != 15 ||
		agg.ExcusedLateMinutes != 210 || agg.ExcusedEarlyLeaveMinutes != 60 || agg.TimePermitCount != 2 {
		t.Fatalf("agregasi bulanan tidak sesuai: %+v", agg)
	}
}

func TestTimePermitIntegrationRollbackSafe(t *testing.T) {
	pool := attendanceTestDB(t)
	ctx, tx := attendanceTx(t, pool)
	repo := repository.New(pool)
	svc := New(repo)

	// 1. Verify migrated schema & permissions exist.
	tableCheck := mustScalar[string](t, ctx, tx, `
		SELECT data_type FROM information_schema.columns
		WHERE table_schema = 'attendance' AND table_name = 'attendance_permits' AND column_name = 'id'
	`)
	if tableCheck != "uuid" {
		t.Fatalf("attendance_permits.id bertipe %s, seharusnya uuid", tableCheck)
	}
	permCount := mustScalar[int](t, ctx, tx, `
		SELECT COUNT(*) FROM iam.permissions WHERE code IN ('attendance:permit:request', 'attendance:permit:approve')
	`)
	if permCount != 2 {
		t.Fatalf("permission IAM baru seharusnya berjumlah 2, dapat %d", permCount)
	}

	employeeID := mustScalar[string](t, ctx, tx, `
		SELECT id::text FROM hr.employees
		WHERE is_active = true AND employment_status NOT IN ('RESIGNED','TERMINATED','RETIRED')
		ORDER BY employee_number LIMIT 1`)
	approverID := mustScalar[string](t, ctx, tx, `
		SELECT id::text FROM hr.employees WHERE user_id IS NOT NULL ORDER BY employee_number LIMIT 1`)
	outletID := mustScalar[int](t, ctx, tx, `SELECT id FROM master.outlets ORDER BY id LIMIT 1`)
	actor := attdomain.Actor{EmployeeID: approverID, OutletID: &outletID, Scope: "GLOBAL"}

	shift, err := repo.CreateShift(ctx, tx, attdomain.UpsertShiftRequest{
		Code: "PRM-S1", Name: "Shift Pagi Uji Izin", StartTime: "08:00", EndTime: "17:00",
		GraceMinutes: 5, IsOvernight: false,
	})
	if err != nil {
		t.Fatalf("CreateShift: %v", err)
	}
	location, err := repo.CreateWorkLocation(ctx, tx, attdomain.UpsertWorkLocationRequest{
		OutletID: outletID, Code: "PRM-LOC", Name: "Klinik Uji Izin",
		Latitude: floatPtr(-6.2), Longitude: floatPtr(106.8166), RadiusMeters: 150,
	})
	if err != nil {
		t.Fatalf("CreateWorkLocation: %v", err)
	}

	// -------------------------------------------------------------------------
	// Flow A: Pre-approved LATE_ARRIVAL + compliant clock-in -> PRESENT
	// -------------------------------------------------------------------------
	workDateA := "2098-05-11"
	schedA, err := repo.CreateWorkSchedule(ctx, tx, attdomain.CreateWorkScheduleRequest{
		EmployeeID: employeeID, OutletID: outletID, ShiftID: shift.ID, WorkDate: workDateA,
	}, "MANUAL", "SCHEDULED")
	if err != nil {
		t.Fatalf("CreateWorkSchedule A: %v", err)
	}

	numA, err := repo.NextPermitNumber(ctx, tx, "PRM-209805")
	if err != nil {
		t.Fatalf("NextPermitNumber A: %v", err)
	}
	permitA, err := repo.CreatePermit(ctx, tx, repository.CreatePermitParams{
		EmployeeID: employeeID, WorkDate: workDateA, PermitType: "LATE_ARRIVAL",
		PermittedTime: "10:00", Reason: "Antar keluarga ke rumah sakit",
	}, numA)
	if err != nil || permitA.Status != "PENDING" {
		t.Fatalf("CreatePermit A gagal: %+v err=%v", permitA, err)
	}

	// Duplicate active permit (same employee, date, type) must fail with ErrDuplicate inside savepoint.
	spDup, err := tx.Begin(ctx)
	if err != nil {
		t.Fatalf("savepoint dup: %v", err)
	}
	_, dupErr := repo.CreatePermit(ctx, spDup, repository.CreatePermitParams{
		EmployeeID: employeeID, WorkDate: workDateA, PermitType: "LATE_ARRIVAL",
		PermittedTime: "10:30", Reason: "Duplikat aktif",
	}, "PRM-209805-9999")
	if !errors.Is(dupErr, attdomain.ErrDuplicate) {
		t.Fatalf("duplikat izin aktif seharusnya gagal dengan ErrDuplicate, dapat: %v", dupErr)
	}
	_ = spDup.Rollback(ctx)

	appMinsA, err := AuthorizedPermitMinutes(workDateA, "LATE_ARRIVAL", "10:00", shift)
	if err != nil || appMinsA != 120 {
		t.Fatalf("AuthorizedPermitMinutes A: %d %v", appMinsA, err)
	}
	permitA, err = repo.DecidePermit(ctx, tx, permitA.ID, approverID, "APPROVED", appMinsA, "Disetujui kepala outlet")
	if err != nil || permitA.Status != "APPROVED" || permitA.ApprovedMinutes != 120 {
		t.Fatalf("DecidePermit A gagal: %+v err=%v", permitA, err)
	}

	clockInA := time.Date(2098, 5, 11, 9, 30, 0, 0, Jakarta)
	lateA, excusedLateA, _, _, latePID, _, err := svc.computeDailyMetricsWithPermits(ctx, tx, employeeID, workDateA, shift, &clockInA, nil)
	if err != nil {
		t.Fatalf("computeDailyMetricsWithPermits A: %v", err)
	}
	if lateA != 0 || excusedLateA != 90 || latePID == nil || *latePID != permitA.ID {
		t.Fatalf("hasil pre-approved clock-in salah: late=%d excused=%d pid=%v", lateA, excusedLateA, latePID)
	}
	logInA, err := repo.InsertAttendanceLog(ctx, tx, repository.InsertAttendanceLogParams{
		EmployeeID: employeeID, OutletID: intPtr(outletID), WorkLocationID: intPtr(location.ID),
		LogType: "CLOCK_IN", LoggedAt: clockInA, IsWithinGeofence: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("InsertAttendanceLog A: %v", err)
	}
	dailyA, err := repo.UpsertClockIn(ctx, tx, repository.UpsertClockInParams{
		EmployeeID: employeeID, WorkDate: workDateA, ScheduleID: &schedA.ID, ShiftID: intPtr(shift.ID),
		OutletID: intPtr(outletID), WorkLocationID: intPtr(location.ID), ClockInAt: clockInA,
		ClockInLogID: logInA, LateMinutes: lateA, ExcusedLateMinutes: excusedLateA,
		LatePermitID: latePID, Status: AttendanceStatus(true, lateA),
	})
	if err != nil {
		t.Fatalf("UpsertClockIn A: %v", err)
	}
	if dailyA.Status != "PRESENT" || dailyA.LateMinutes != 0 || dailyA.ExcusedLateMinutes != 90 || dailyA.LatePermitNumber == nil {
		t.Fatalf("dailyA tidak menyimpan status/izin terlambat dengan benar: %+v", dailyA)
	}

	// -------------------------------------------------------------------------
	// Flow B: Retroactive LATE_ARRIVAL (clock-in > permitted_time) + EARLY_LEAVE (< permitted_time)
	// -------------------------------------------------------------------------
	workDateB := "2098-05-12"
	schedB, err := repo.CreateWorkSchedule(ctx, tx, attdomain.CreateWorkScheduleRequest{
		EmployeeID: employeeID, OutletID: outletID, ShiftID: shift.ID, WorkDate: workDateB,
	}, "MANUAL", "SCHEDULED")
	if err != nil {
		t.Fatalf("CreateWorkSchedule B: %v", err)
	}
	clockInB := time.Date(2098, 5, 12, 10, 20, 0, 0, Jakarta)
	logInB, err := repo.InsertAttendanceLog(ctx, tx, repository.InsertAttendanceLogParams{
		EmployeeID: employeeID, OutletID: intPtr(outletID), WorkLocationID: intPtr(location.ID),
		LogType: "CLOCK_IN", LoggedAt: clockInB, IsWithinGeofence: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("InsertAttendanceLog B in: %v", err)
	}
	dailyB, err := repo.UpsertClockIn(ctx, tx, repository.UpsertClockInParams{
		EmployeeID: employeeID, WorkDate: workDateB, ScheduleID: &schedB.ID, ShiftID: intPtr(shift.ID),
		OutletID: intPtr(outletID), WorkLocationID: intPtr(location.ID), ClockInAt: clockInB,
		ClockInLogID: logInB, LateMinutes: 140, Status: "LATE",
	})
	if err != nil {
		t.Fatalf("UpsertClockIn B: %v", err)
	}
	clockOutB := time.Date(2098, 5, 12, 14, 30, 0, 0, Jakarta)
	logOutB, err := repo.InsertAttendanceLog(ctx, tx, repository.InsertAttendanceLogParams{
		EmployeeID: employeeID, OutletID: intPtr(outletID), WorkLocationID: intPtr(location.ID),
		LogType: "CLOCK_OUT", LoggedAt: clockOutB, IsWithinGeofence: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("InsertAttendanceLog B out: %v", err)
	}
	dailyB, err = repo.UpdateClockOut(ctx, tx, repository.UpdateClockOutParams{
		DailyID: dailyB.ID, ClockOutAt: clockOutB, ClockOutLogID: logOutB,
		TotalWorkMinutes: TotalWorkMinutes(clockInB, clockOutB), EarlyLeaveMinutes: 150, Status: "LATE",
	})
	if err != nil {
		t.Fatalf("UpdateClockOut B: %v", err)
	}

	numB1, _ := repo.NextPermitNumber(ctx, tx, "PRM-209805")
	permitB1, err := repo.CreatePermit(ctx, tx, repository.CreatePermitParams{
		EmployeeID: employeeID, WorkDate: workDateB, PermitType: "LATE_ARRIVAL",
		PermittedTime: "10:00", Reason: "Urus dokumen kendaraan",
	}, numB1)
	if err != nil {
		t.Fatalf("CreatePermit B1: %v", err)
	}
	permitB1, err = repo.DecidePermit(ctx, tx, permitB1.ID, approverID, "APPROVED", 120, "Disetujui")
	if err != nil {
		t.Fatalf("DecidePermit B1: %v", err)
	}

	numB2, _ := repo.NextPermitNumber(ctx, tx, "PRM-209805")
	permitB2, err := repo.CreatePermit(ctx, tx, repository.CreatePermitParams{
		EmployeeID: employeeID, WorkDate: workDateB, PermitType: "EARLY_LEAVE",
		PermittedTime: "15:00", Reason: "Kontrol medis sore",
	}, numB2)
	if err != nil {
		t.Fatalf("CreatePermit B2: %v", err)
	}
	permitB2, err = repo.DecidePermit(ctx, tx, permitB2.ID, approverID, "APPROVED", 120, "Disetujui")
	if err != nil {
		t.Fatalf("DecidePermit B2: %v", err)
	}

	if err := svc.recalculateDailyWithPermitsTx(ctx, tx, actor, dailyB, shift); err != nil {
		t.Fatalf("recalculateDailyWithPermitsTx B: %v", err)
	}
	dailyBAfter, err := repo.GetDailyByID(ctx, tx, dailyB.ID)
	if err != nil {
		t.Fatalf("GetDailyByID B: %v", err)
	}
	if dailyBAfter.LateMinutes != 20 || dailyBAfter.ExcusedLateMinutes != 120 ||
		dailyBAfter.EarlyLeaveMinutes != 30 || dailyBAfter.ExcusedEarlyLeaveMinutes != 120 ||
		dailyBAfter.Status != "LATE" || dailyBAfter.LatePermitID == nil || dailyBAfter.EarlyLeavePermitID == nil {
		t.Fatalf("rekalkulasi retroaktif dailyB salah: %+v", dailyBAfter)
	}

	// -------------------------------------------------------------------------
	// Flow C: Cancel PENDING permit & audit log constraint check
	// -------------------------------------------------------------------------
	workDateC := "2098-05-13"
	numC, _ := repo.NextPermitNumber(ctx, tx, "PRM-209805")
	permitC, err := repo.CreatePermit(ctx, tx, repository.CreatePermitParams{
		EmployeeID: employeeID, WorkDate: workDateC, PermitType: "EARLY_LEAVE",
		PermittedTime: "16:00", Reason: "Rencana pulang cepat",
	}, numC)
	if err != nil {
		t.Fatalf("CreatePermit C: %v", err)
	}
	permitCCancelled, err := repo.CancelPermit(ctx, tx, permitC.ID)
	if err != nil || permitCCancelled.Status != "CANCELLED" {
		t.Fatalf("CancelPermit C gagal: %+v err=%v", permitCCancelled, err)
	}
	if _, err := repo.CancelPermit(ctx, tx, permitA.ID); !errors.Is(err, attdomain.ErrConflict) {
		t.Fatalf("membatalkan izin APPROVED seharusnya gagal dengan ErrConflict, dapat %v", err)
	}

	if err := repo.InsertAudit(ctx, tx, repository.AuditEntry{
		EntityType: "ATTENDANCE_PERMIT", EntityID: permitA.ID, Action: "APPROVED",
		EmployeeID: &employeeID, ActorEmployeeID: &approverID, OutletID: &outletID,
		NewValues: map[string]any{"permit_number": permitA.PermitNumber, "status": "APPROVED"},
	}); err != nil {
		t.Fatalf("InsertAudit ATTENDANCE_PERMIT gagal: %v", err)
	}

	// -------------------------------------------------------------------------
	// Flow D: Monthly summary generation with permit metrics
	// -------------------------------------------------------------------------
	dailyRows, err := repo.ListDailyForPeriod(ctx, tx, "2098-05", nil, []string{employeeID})
	if err != nil {
		t.Fatalf("ListDailyForPeriod: %v", err)
	}
	permitDates, err := repo.ListApprovedPermitDatesForPeriod(ctx, tx, "2098-05", []string{employeeID})
	if err != nil {
		t.Fatalf("ListApprovedPermitDatesForPeriod: %v", err)
	}
	agg := AggregateMonthlyRowsWithPermits(dailyRows, permitDates[employeeID])
	if agg.WorkDays != 2 || agg.LateMinutes != 20 || agg.EarlyLeaveMinutes != 30 ||
		agg.ExcusedLateMinutes != 210 || agg.ExcusedEarlyLeaveMinutes != 120 || agg.TimePermitCount != 2 {
		t.Fatalf("hasil agregasi bulanan 2098-05 salah: %+v", agg)
	}
	if err := repo.UpsertMonthlySummary(ctx, tx, repository.UpsertMonthlyParams{
		EmployeeID: employeeID, Period: "2098-05",
		TotalWorkDays: agg.WorkDays, TotalLateMinutes: agg.LateMinutes,
		TotalEarlyLeaveMinutes: agg.EarlyLeaveMinutes, TotalExcusedLateMinutes: agg.ExcusedLateMinutes,
		TotalExcusedEarlyLeaveMinutes: agg.ExcusedEarlyLeaveMinutes, TotalTimePermitCount: agg.TimePermitCount,
	}); err != nil {
		t.Fatalf("UpsertMonthlySummary: %v", err)
	}
	summary, err := repo.GetMonthlySummary(ctx, tx, employeeID, "2098-05")
	if err != nil || summary == nil || summary.TotalTimePermitCount != 2 ||
		summary.TotalExcusedLateMinutes != 210 || summary.TotalEarlyLeaveMinutes != 30 || summary.TotalExcusedEarlyLeaveMinutes != 120 {
		t.Fatalf("monthly summary tidak tersimpan lengkap: %+v err=%v", summary, err)
	}

	// -------------------------------------------------------------------------
	// Flow E: permit mutations are rejected while the payroll period is locked
	// -------------------------------------------------------------------------
	if _, err := tx.Exec(ctx, `
		UPDATE attendance.monthly_attendance_summaries
		SET is_locked = true, locked_at = clock_timestamp()
		WHERE employee_id = $1::uuid AND period = '2098-05'
	`, employeeID); err != nil {
		t.Fatalf("gagal mengunci periode uji: %v", err)
	}
	if err := svc.ensurePeriodUnlocked(ctx, tx, employeeID, "2098-05", "pengajuan izin"); !errors.Is(err, attdomain.ErrPeriodLocked) {
		t.Fatalf("pengajuan izin pada periode terkunci seharusnya ErrPeriodLocked, dapat %v", err)
	}
	if err := svc.ensurePeriodUnlocked(ctx, tx, employeeID, "2098-05", "keputusan izin"); !errors.Is(err, attdomain.ErrPeriodLocked) {
		t.Fatalf("keputusan izin pada periode terkunci seharusnya ErrPeriodLocked, dapat %v", err)
	}
}
