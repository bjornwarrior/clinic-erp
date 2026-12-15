package domain

// -----------------------------------------------------------------------------
// MASTER DATA REQUESTS
// -----------------------------------------------------------------------------

type UpsertShiftRequest struct {
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	StartTime    string  `json:"start_time"`
	EndTime      string  `json:"end_time"`
	GraceMinutes int     `json:"grace_minutes"`
	BreakStart   *string `json:"break_start"`
	BreakEnd     *string `json:"break_end"`
	IsOvernight  bool    `json:"is_overnight"`
	IsActive     *bool   `json:"is_active"`
}

type UpsertShiftPatternRequest struct {
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	PatternDays int     `json:"pattern_days"`
	Description *string `json:"description"`
	IsActive    *bool   `json:"is_active"`
}

type UpsertWorkLocationRequest struct {
	OutletID     int      `json:"outlet_id"`
	Code         string   `json:"code"`
	Name         string   `json:"name"`
	Latitude     *float64 `json:"latitude"`
	Longitude    *float64 `json:"longitude"`
	RadiusMeters int      `json:"radius_meters"`
	IsActive     *bool    `json:"is_active"`
}

type UpsertHolidayRequest struct {
	HolidayDate   string `json:"holiday_date"`
	Name          string `json:"name"`
	IsNational    bool   `json:"is_national"`
	IsCutiBersama bool   `json:"is_cuti_bersama"`
}

type UpsertLeaveTypeRequest struct {
	Code               string `json:"code"`
	Name               string `json:"name"`
	IsPaid             *bool  `json:"is_paid"`
	MaxDaysPerYear     *int   `json:"max_days_per_year"`
	RequiresAttachment bool   `json:"requires_attachment"`
	IsActive           *bool  `json:"is_active"`
}

// -----------------------------------------------------------------------------
// SCHEDULE / ROSTER
// -----------------------------------------------------------------------------

type CreateWorkScheduleRequest struct {
	EmployeeID string `json:"employee_id"`
	OutletID   int    `json:"outlet_id"`
	ShiftID    int    `json:"shift_id"`
	WorkDate   string `json:"work_date"`
	IsFloating bool   `json:"is_floating"`
	Source     string `json:"source"`
	Status     string `json:"status"`
}

type UpdateWorkScheduleRequest struct {
	OutletID   *int    `json:"outlet_id"`
	ShiftID    *int    `json:"shift_id"`
	IsFloating *bool   `json:"is_floating"`
	Status     *string `json:"status"`
	Reason     string  `json:"reason"`
}

type GenerateScheduleRequest struct {
	Period      string   `json:"period"` // YYYY-MM
	OutletID    *int     `json:"outlet_id"`
	EmployeeIDs []string `json:"employee_ids"`
	ShiftID     *int     `json:"shift_id"`
	Overwrite   bool     `json:"overwrite"`
}

// -----------------------------------------------------------------------------
// CLOCK IN/OUT
// -----------------------------------------------------------------------------

type ClockRequest struct {
	OutletID       *int     `json:"outlet_id" form:"outlet_id"`
	WorkLocationID *int     `json:"work_location_id" form:"work_location_id"`
	Latitude       *float64 `json:"latitude" form:"latitude"`
	Longitude      *float64 `json:"longitude" form:"longitude"`
	PhotoURL       *string  `json:"photo_url" form:"photo_url"`
	LoggedAt       *string  `json:"logged_at" form:"logged_at"`
}

// -----------------------------------------------------------------------------
// DAILY SUMMARY
// -----------------------------------------------------------------------------

type DailySummaryFilter struct {
	Period     string
	DateFrom   string
	DateTo     string
	OutletID   *int
	PositionID *int
	JobLevelID *int
	ShiftID    *int
	Status     string
	IsVerified *bool
	Search     string
	EmployeeID string
	Page       int
	Limit      int
}

type EditDailyShiftRequest struct {
	ShiftID int    `json:"shift_id"`
	Reason  string `json:"reason"`
}

type VerifyDailyRequest struct {
	Note string `json:"note"`
}

// -----------------------------------------------------------------------------
// CORRECTION
// -----------------------------------------------------------------------------

type CorrectionFilter struct {
	Status     string
	OutletID   *int
	EmployeeID string
	Search     string
	DateFrom   string
	DateTo     string
	Page       int
	Limit      int
}

type CreateCorrectionRequest struct {
	EmployeeID         string `json:"employee_id"`
	DailyAttendanceID  string `json:"daily_attendance_id"`
	CorrectionType     string `json:"correction_type"`
	ProposedClockInAt  string `json:"proposed_clock_in_at"`
	ProposedClockOutAt string `json:"proposed_clock_out_at"`
	Reason             string `json:"reason"`
}

type DecideCorrectionRequest struct {
	Decision string `json:"decision"` // APPROVED / REJECTED
	Note     string `json:"note"`
}

// -----------------------------------------------------------------------------
// LEAVE
// -----------------------------------------------------------------------------

type UpsertLeaveBalanceRequest struct {
	EmployeeID   string  `json:"employee_id"`
	LeaveTypeID  int     `json:"leave_type_id"`
	PeriodYear   int16   `json:"period_year"`
	EntitledDays float64 `json:"entitled_days"`
}

type LeaveRequestFilter struct {
	Status      string
	LeaveTypeID *int
	OutletID    *int
	EmployeeID  string
	Search      string
	DateFrom    string
	DateTo      string
	Page        int
	Limit       int
}

type CreateLeaveRequest struct {
	EmployeeID    string  `json:"employee_id"`
	LeaveTypeID   int     `json:"leave_type_id"`
	StartDate     string  `json:"start_date"`
	EndDate       string  `json:"end_date"`
	DaysRequested float64 `json:"days_requested"`
	Reason        string  `json:"reason"`
	AttachmentURL *string `json:"attachment_url"`
}

type DecideLeaveRequest struct {
	Decision string `json:"decision"` // APPROVED / REJECTED
	Note     string `json:"note"`
}

// -----------------------------------------------------------------------------
// MONTHLY SUMMARY
// -----------------------------------------------------------------------------

type MonthlyFilter struct {
	Period     string
	OutletID   *int
	PositionID *int
	Locked     *bool
	Search     string
	Page       int
	Limit      int
}

type GenerateMonthlyRequest struct {
	Period   string `json:"period"`
	OutletID *int   `json:"outlet_id"`
}

type LockMonthlyRequest struct {
	Period   string `json:"period"`
	OutletID *int   `json:"outlet_id"`
	Lock     bool   `json:"lock"`
	Reason   string `json:"reason"`
}

// -----------------------------------------------------------------------------
// AUDIT
// -----------------------------------------------------------------------------

type AuditFilter struct {
	EntityType     string
	Action         string
	EmployeeSearch string
	ActorSearch    string
	OutletID       *int
	DateFrom       string
	DateTo         string
	EmployeeID     string
	Page           int
	Limit          int
}

// Actor describes the authenticated IAM principal performing a mutation.
type Actor struct {
	UserID     string
	EmployeeID string
	OutletID   *int
	Scope      string
}

// -----------------------------------------------------------------------------
// TIME PERMITS (LATE ARRIVAL / EARLY LEAVE)
// -----------------------------------------------------------------------------

type AttendancePermitFilter struct {
	Search     string
	OutletID   *int
	PermitType string
	Status     string
	DateFrom   string
	DateTo     string
	EmployeeID string
	Page       int
	Limit      int
}

type CreateAttendancePermitRequest struct {
	EmployeeID    string  `json:"employee_id"`
	WorkDate      string  `json:"work_date"`
	PermitType    string  `json:"permit_type"`
	PermittedTime string  `json:"permitted_time"`
	Reason        string  `json:"reason"`
	AttachmentURL *string `json:"attachment_url"`
}

type DecideAttendancePermitRequest struct {
	Decision     string `json:"decision"` // APPROVED | REJECTED
	DecisionNote string `json:"decision_note"`
	Note         string `json:"note"`
}

type CancelAttendancePermitRequest struct {
	Reason string `json:"reason"`
}
