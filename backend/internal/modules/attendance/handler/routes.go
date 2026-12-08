package handler

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/attendance/repository"
	"github.com/username/project-erp/backend/internal/modules/attendance/service"
	"github.com/username/project-erp/backend/internal/modules/iam"
)

// RegisterRoutes wires every attendance endpoint under /api/v1/attendance.
func RegisterRoutes(v1 *echo.Group, db *pgxpool.Pool, mw *iam.Middleware) {
	repo := repository.New(db)
	svc := service.New(repo)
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

	// -------------------------------------------------------------------------
	// ROSTER / JADWAL KERJA
	// -------------------------------------------------------------------------
	g.GET("/schedules", h.ListWorkSchedules, mw.RequirePermission("attendance:self:read"))
	g.POST("/schedules", h.CreateWorkSchedule, mw.RequirePermission("attendance:roster:manage"))
	g.PUT("/schedules/:id", h.UpdateWorkSchedule, mw.RequirePermission("attendance:roster:manage"))
	g.POST("/schedules/generate", h.GenerateWorkSchedules, mw.RequirePermission("attendance:roster:manage"))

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

}
