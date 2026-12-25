package handler

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/attendance/repository"
	"github.com/username/project-erp/backend/internal/modules/attendance/service"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/shared/docrevoke"
)

// RegisterRoutes wires every attendance endpoint under /api/v1/attendance.
func RegisterRoutes(v1 *echo.Group, db *pgxpool.Pool, mw *iam.Middleware, revokers ...docrevoke.Revoker) {
	repo := repository.New(db)
	svc := service.New(repo)
	if len(revokers) > 0 && revokers[0] != nil {
		svc.SetDocumentRevoker(revokers[0])
	}
	h := NewHandler(svc)

	g := v1.Group("/attendance", mw.Authenticate)

	// -------------------------------------------------------------------------
	// OPTIONS / DROPDOWN DATA
	// -------------------------------------------------------------------------
	g.GET("/options", h.Options, mw.RequirePermission("attendance:self:read"))

	// -------------------------------------------------------------------------
	// SELF SERVICE (CLOCK-IN / CLOCK-OUT)
	// -------------------------------------------------------------------------
	g.GET("/clock/today", h.ClockToday, mw.RequirePermission("attendance:self:read"))
	g.POST("/clock-in", h.ClockIn, mw.RequirePermission("attendance:self:clock"))
	g.POST("/clock-out", h.ClockOut, mw.RequirePermission("attendance:self:clock"))
	g.POST("/uploads/photo", h.UploadClockPhoto, mw.RequirePermission("attendance:self:clock"))
	g.POST("/uploads/attachment", h.UploadLeaveAttachment, mw.RequirePermission("attendance:leave:request"))
	g.POST("/permits/uploads/attachment", h.UploadLeaveAttachment, mw.RequirePermission("attendance:permit:request"))

	// -------------------------------------------------------------------------
	// ROSTER / JADWAL KERJA
	// -------------------------------------------------------------------------
	g.GET("/schedules", h.ListWorkSchedules, mw.RequirePermission("attendance:self:read"))
	g.POST("/schedules", h.CreateWorkSchedule, mw.RequirePermission("attendance:roster:manage"))
	g.PUT("/schedules/:id", h.UpdateWorkSchedule, mw.RequirePermission("attendance:roster:manage"))
	g.POST("/schedules/generate", h.GenerateWorkSchedules, mw.RequirePermission("attendance:roster:manage"))

	// -------------------------------------------------------------------------
	// DAILY SUMMARY & LOGS
	// -------------------------------------------------------------------------
	g.GET("/daily-summaries", h.ListDailySummaries, mw.RequirePermission("attendance:self:read"))
	g.PATCH("/daily-summaries/:id/shift", h.EditDailyShift, mw.RequirePermission("attendance:daily:edit_shift"))
	g.POST("/daily-summaries/:id/verify", h.VerifyDaily, mw.RequirePermission("attendance:daily:edit_shift"))
	g.GET("/logs", h.ListAttendanceLogs, mw.RequirePermission("attendance:self:read"))

	// -------------------------------------------------------------------------
	// KOREKSI ABSENSI
	// -------------------------------------------------------------------------
	g.GET("/corrections", h.ListCorrections, mw.RequirePermission("attendance:correction:request"))
	g.POST("/corrections", h.CreateCorrection, mw.RequirePermission("attendance:correction:request"))
	g.POST("/corrections/:id/decision", h.DecideCorrection, mw.RequirePermission("attendance:correction:approve"))

	// -------------------------------------------------------------------------
	// CUTI / IZIN / SAKIT
	// -------------------------------------------------------------------------
	g.GET("/leave-balances", h.ListLeaveBalances, mw.RequirePermission("attendance:self:read"))
	g.POST("/leave-balances", h.UpsertLeaveBalance, mw.RequirePermission("attendance:master:manage"))
	g.GET("/leave-requests", h.ListLeaveRequests, mw.RequirePermission("attendance:self:read"))
	g.GET("/leave-requests/:id", h.GetLeaveRequest, mw.RequirePermission("attendance:self:read"))
	g.POST("/leave-requests", h.CreateLeaveRequest, mw.RequirePermission("attendance:leave:request"))
	g.POST("/leave-requests/:id/decision", h.DecideLeaveRequest, mw.RequirePermission("attendance:leave:approve"))

	// -------------------------------------------------------------------------
	// IZIN DATANG TERLAMBAT & PULANG CEPAT (TIME PERMITS)
	// -------------------------------------------------------------------------
	g.GET("/permits", h.ListPermits, mw.RequirePermission("attendance:self:read"))
	g.POST("/permits", h.CreatePermit, mw.RequirePermission("attendance:permit:request"))
	g.POST("/permits/:id/decision", h.DecidePermit, mw.RequirePermission("attendance:permit:approve"))
	g.POST("/permits/:id/cancel", h.CancelPermit, mw.RequirePermission("attendance:permit:request"))

	// -------------------------------------------------------------------------
	// REKAP BULANAN
	// -------------------------------------------------------------------------
	g.GET("/monthly-summaries", h.ListMonthlySummaries, mw.RequirePermission("attendance:monthly:read"))
	g.POST("/monthly-summaries/generate", h.GenerateMonthlySummaries, mw.RequirePermission("attendance:monthly:lock"))
	g.POST("/monthly-summaries/lock", h.LockMonthlySummaries, mw.RequirePermission("attendance:monthly:lock"))

	// -------------------------------------------------------------------------
	// MASTER DATA
	// -------------------------------------------------------------------------
	g.GET("/shifts", h.ListShifts, mw.RequirePermission("attendance:self:read"))
	g.POST("/shifts", h.CreateShift, mw.RequirePermission("attendance:master:manage"))
	g.PUT("/shifts/:id", h.UpdateShift, mw.RequirePermission("attendance:master:manage"))
	g.DELETE("/shifts/:id", h.DeactivateShift, mw.RequirePermission("attendance:master:manage"))

	g.GET("/shift-patterns", h.ListShiftPatterns, mw.RequirePermission("attendance:self:read"))
	g.POST("/shift-patterns", h.CreateShiftPattern, mw.RequirePermission("attendance:master:manage"))
	g.PUT("/shift-patterns/:id", h.UpdateShiftPattern, mw.RequirePermission("attendance:master:manage"))
	g.DELETE("/shift-patterns/:id", h.DeactivateShiftPattern, mw.RequirePermission("attendance:master:manage"))

	g.GET("/work-locations", h.ListWorkLocations, mw.RequirePermission("attendance:self:read"))
	g.POST("/work-locations", h.CreateWorkLocation, mw.RequirePermission("attendance:master:manage"))
	g.PUT("/work-locations/:id", h.UpdateWorkLocation, mw.RequirePermission("attendance:master:manage"))
	g.DELETE("/work-locations/:id", h.DeactivateWorkLocation, mw.RequirePermission("attendance:master:manage"))

	g.GET("/holidays", h.ListHolidays, mw.RequirePermission("attendance:self:read"))
	g.POST("/holidays", h.CreateHoliday, mw.RequirePermission("attendance:master:manage"))
	g.PUT("/holidays/:id", h.UpdateHoliday, mw.RequirePermission("attendance:master:manage"))
	g.DELETE("/holidays/:id", h.DeleteHoliday, mw.RequirePermission("attendance:master:manage"))

	g.GET("/leave-types", h.ListLeaveTypes, mw.RequirePermission("attendance:self:read"))
	g.POST("/leave-types", h.CreateLeaveType, mw.RequirePermission("attendance:master:manage"))
	g.PUT("/leave-types/:id", h.UpdateLeaveType, mw.RequirePermission("attendance:master:manage"))
	g.DELETE("/leave-types/:id", h.DeactivateLeaveType, mw.RequirePermission("attendance:master:manage"))

	// -------------------------------------------------------------------------
	// AUDIT
	// -------------------------------------------------------------------------
	g.GET("/audit-logs", h.ListAuditLogs, mw.RequirePermission("attendance:audit:read"))
}
