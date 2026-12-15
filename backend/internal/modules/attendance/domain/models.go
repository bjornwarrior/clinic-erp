package domain

import (
	"time"
)

// -----------------------------------------------------------------------------
// MASTER / LOOKUP (INT IDENTITY)
// -----------------------------------------------------------------------------

type Shift struct {
	ID           int       `json:"id"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	StartTime    string    `json:"start_time"`
	EndTime      string    `json:"end_time"`
	GraceMinutes int       `json:"grace_minutes"`
	BreakStart   *string   `json:"break_start"`
	BreakEnd     *string   `json:"break_end"`
	IsOvernight  bool      `json:"is_overnight"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type ShiftPattern struct {
	ID          int       `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	PatternDays int       `json:"pattern_days"`
	Description *string   `json:"description"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type WorkLocation struct {
	ID           int       `json:"id"`
	OutletID     int       `json:"outlet_id"`
	OutletCode   *string   `json:"outlet_code,omitempty"`
	OutletName   *string   `json:"outlet_name,omitempty"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	Latitude     *float64  `json:"latitude"`
	Longitude    *float64  `json:"longitude"`
	RadiusMeters int       `json:"radius_meters"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type HolidayCalendar struct {
	ID            int       `json:"id"`
	HolidayDate   string    `json:"holiday_date"`
	Name          string    `json:"name"`
	IsNational    bool      `json:"is_national"`
	IsCutiBersama bool      `json:"is_cuti_bersama"`
	Year          int16     `json:"year"`
	CreatedAt     time.Time `json:"created_at"`
}

type LeaveType struct {
	ID                 int       `json:"id"`
	Code               string    `json:"code"`
	Name               string    `json:"name"`
	IsPaid             bool      `json:"is_paid"`
	MaxDaysPerYear     *int      `json:"max_days_per_year"`
	RequiresAttachment bool      `json:"requires_attachment"`
	IsActive           bool      `json:"is_active"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// -----------------------------------------------------------------------------
// TRANSAKSI & REKAP (UUID)
// -----------------------------------------------------------------------------

type WorkSchedule struct {
	ID             string    `json:"id"`
	EmployeeID     string    `json:"employee_id"`
	EmployeeName   *string   `json:"employee_name,omitempty"`
	EmployeeNumber *string   `json:"employee_number,omitempty"`
	OutletID       int       `json:"outlet_id"`
	OutletCode     *string   `json:"outlet_code,omitempty"`
	OutletName     *string   `json:"outlet_name,omitempty"`
	ShiftID        int       `json:"shift_id"`
	ShiftCode      *string   `json:"shift_code,omitempty"`
	ShiftName      *string   `json:"shift_name,omitempty"`
	ShiftStart     *string   `json:"shift_start,omitempty"`
	ShiftEnd       *string   `json:"shift_end,omitempty"`
	IsOvernight    bool      `json:"is_overnight"`
	WorkDate       string    `json:"work_date"`
	IsFloating     bool      `json:"is_floating"`
	Source         string    `json:"source"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type AttendanceLog struct {
	ID               string    `json:"id"`
	EmployeeID       string    `json:"employee_id"`
	EmployeeName     *string   `json:"employee_name,omitempty"`
	EmployeeNumber   *string   `json:"employee_number,omitempty"`
	OutletID         *int      `json:"outlet_id"`
	OutletCode       *string   `json:"outlet_code,omitempty"`
	OutletName       *string   `json:"outlet_name,omitempty"`
	WorkLocationID   *int      `json:"work_location_id"`
	WorkLocationName *string   `json:"work_location_name,omitempty"`
	LogType          string    `json:"log_type"`
	LoggedAt         time.Time `json:"logged_at"`
	Latitude         *float64  `json:"latitude"`
	Longitude        *float64  `json:"longitude"`
	DistanceMeters   *float64  `json:"distance_meters"`
	PhotoURL         *string   `json:"photo_url"`
	DeviceID         *int      `json:"device_id"`
	IsWithinGeofence *bool     `json:"is_within_geofence"`
	CreatedAt        time.Time `json:"created_at"`
}

type DailyAttendance struct {
	ID                       string     `json:"id"`
	EmployeeID               string     `json:"employee_id"`
	EmployeeName             *string    `json:"employee_name,omitempty"`
	EmployeeNumber           *string    `json:"employee_number,omitempty"`
	PositionName             *string    `json:"position_name,omitempty"`
	JobLevelName             *string    `json:"job_level_name,omitempty"`
	WorkDate                 string     `json:"work_date"`
	ScheduleID               *string    `json:"schedule_id"`
	ShiftID                  *int       `json:"shift_id"`
	ShiftName                *string    `json:"shift_name,omitempty"`
	ShiftCode                *string    `json:"shift_code,omitempty"`
	ShiftStart               *string    `json:"shift_start,omitempty"`
	ShiftEnd                 *string    `json:"shift_end,omitempty"`
	OutletID                 *int       `json:"outlet_id"`
	OutletCode               *string    `json:"outlet_code,omitempty"`
	OutletName               *string    `json:"outlet_name,omitempty"`
	ClockInAt                *time.Time `json:"clock_in_at"`
	ClockOutAt               *time.Time `json:"clock_out_at"`
	ClockInLogID             *string    `json:"clock_in_log_id"`
	ClockOutLogID            *string    `json:"clock_out_log_id"`
	WorkLocationID           *int       `json:"work_location_id"`
	TotalWorkMinutes         *int       `json:"total_work_minutes"`
	LateMinutes              int        `json:"late_minutes"`
	EarlyLeaveMinutes        int        `json:"early_leave_minutes"`
	ExcusedLateMinutes       int        `json:"excused_late_minutes"`
	ExcusedEarlyLeaveMinutes int        `json:"excused_early_leave_minutes"`
	LatePermitID             *string    `json:"late_permit_id"`
	EarlyLeavePermitID       *string    `json:"early_leave_permit_id"`
	LatePermitNumber         *string    `json:"late_permit_number,omitempty"`
	LatePermittedTime        *string    `json:"late_permitted_time,omitempty"`
	EarlyLeavePermitNumber   *string    `json:"early_leave_permit_number,omitempty"`
	EarlyLeavePermittedTime  *string    `json:"early_leave_permitted_time,omitempty"`
	OvertimeMinutes          int        `json:"overtime_minutes"`
	Status                   string     `json:"status"`
	IsVerified               bool       `json:"is_verified"`
	VerifiedByEmployeeID     *string    `json:"verified_by_employee_id"`
	VerifiedByName           *string    `json:"verified_by_name,omitempty"`
	VerifiedAt               *time.Time `json:"verified_at"`
	CreatedAt                time.Time  `json:"created_at"`
	UpdatedAt                time.Time  `json:"updated_at"`
}

type AttendanceCorrection struct {
	ID                   string     `json:"id"`
	EmployeeID           string     `json:"employee_id"`
	EmployeeName         *string    `json:"employee_name,omitempty"`
	EmployeeNumber       *string    `json:"employee_number,omitempty"`
	DailyAttendanceID    *string    `json:"daily_attendance_id"`
	WorkDate             *string    `json:"work_date,omitempty"`
	ShiftName            *string    `json:"shift_name,omitempty"`
	CorrectionType       string     `json:"correction_type"`
	RequestedAt          time.Time  `json:"requested_at"`
	ProposedClockInAt    *time.Time `json:"proposed_clock_in_at"`
	ProposedClockOutAt   *time.Time `json:"proposed_clock_out_at"`
	Reason               string     `json:"reason"`
	Status               string     `json:"status"`
	ReviewedByEmployeeID *string    `json:"reviewed_by_employee_id"`
	ReviewedByName       *string    `json:"reviewed_by_name,omitempty"`
	ReviewedAt           *time.Time `json:"reviewed_at"`
	ReviewNote           *string    `json:"review_note"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

type LeaveBalance struct {
	ID            string    `json:"id"`
	EmployeeID    string    `json:"employee_id"`
	EmployeeName  *string   `json:"employee_name,omitempty"`
	EmployeeNo    *string   `json:"employee_number,omitempty"`
	LeaveTypeID   int       `json:"leave_type_id"`
	LeaveTypeCode *string   `json:"leave_type_code,omitempty"`
	LeaveTypeName *string   `json:"leave_type_name,omitempty"`
	PeriodYear    int16     `json:"period_year"`
	EntitledDays  float64   `json:"entitled_days"`
	UsedDays      float64   `json:"used_days"`
	RemainingDays float64   `json:"remaining_days"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type LeaveApproval struct {
	ID                 string     `json:"id"`
	LeaveRequestID     string     `json:"leave_request_id"`
	ApproverEmployeeID string     `json:"approver_employee_id"`
	ApproverName       *string    `json:"approver_name,omitempty"`
	ApprovalLevel      int16      `json:"approval_level"`
	Decision           string     `json:"decision"`
	Note               *string    `json:"note"`
	DecidedAt          *time.Time `json:"decided_at"`
	CreatedAt          time.Time  `json:"created_at"`
}

type LeaveRequest struct {
	ID            string          `json:"id"`
	LeaveNumber   string          `json:"leave_number"`
	EmployeeID    string          `json:"employee_id"`
	EmployeeName  *string         `json:"employee_name,omitempty"`
	EmployeeNo    *string         `json:"employee_number,omitempty"`
	OutletID      *int            `json:"outlet_id,omitempty"`
	OutletName    *string         `json:"outlet_name,omitempty"`
	LeaveTypeID   int             `json:"leave_type_id"`
	LeaveTypeName *string         `json:"leave_type_name,omitempty"`
	StartDate     string          `json:"start_date"`
	EndDate       string          `json:"end_date"`
	DaysRequested float64         `json:"days_requested"`
	Reason        string          `json:"reason"`
	AttachmentURL *string         `json:"attachment_url"`
	Status        string          `json:"status"`
	Approvals     []LeaveApproval `json:"approvals,omitempty"`
	DecidedAt     *time.Time      `json:"decided_at,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

type MonthlyAttendanceSummary struct {
	ID                            string     `json:"id"`
	EmployeeID                    string     `json:"employee_id"`
	EmployeeName                  *string    `json:"employee_name,omitempty"`
	EmployeeNumber                *string    `json:"employee_number,omitempty"`
	PositionName                  *string    `json:"position_name,omitempty"`
	OutletID                      *int       `json:"outlet_id,omitempty"`
	OutletName                    *string    `json:"outlet_name,omitempty"`
	Period                        string     `json:"period"`
	TotalWorkDays                 int        `json:"total_work_days"`
	TotalLateMinutes              int        `json:"total_late_minutes"`
	TotalEarlyLeaveMinutes        int        `json:"total_early_leave_minutes"`
	TotalExcusedLateMinutes       int        `json:"total_excused_late_minutes"`
	TotalExcusedEarlyLeaveMinutes int        `json:"total_excused_early_leave_minutes"`
	TotalTimePermitCount          int        `json:"total_time_permit_count"`
	TotalLeaveDays                float64    `json:"total_leave_days"`
	TotalOvertimeMinutes          int        `json:"total_overtime_minutes"`
	TotalAbsentDays               float64    `json:"total_absent_days"`
	TotalOfficialDutyDays         float64    `json:"total_official_duty_days"`
	ProcessedAt                   *time.Time `json:"processed_at"`
	IsLocked                      bool       `json:"is_locked"`
	LockedAt                      *time.Time `json:"locked_at"`
	CreatedAt                     time.Time  `json:"created_at"`
	UpdatedAt                     time.Time  `json:"updated_at"`
}

type AttendanceAuditLog struct {
	ID              int64          `json:"id"`
	EntityType      string         `json:"entity_type"`
	EntityID        string         `json:"entity_id"`
	Action          string         `json:"action"`
	EmployeeID      *string        `json:"employee_id"`
	EmployeeName    *string        `json:"employee_name,omitempty"`
	EmployeeNumber  *string        `json:"employee_number,omitempty"`
	ActorEmployeeID *string        `json:"actor_employee_id"`
	ActorName       *string        `json:"actor_name,omitempty"`
	ActorPosition   *string        `json:"actor_position,omitempty"`
	OutletID        *int           `json:"outlet_id"`
	OutletName      *string        `json:"outlet_name,omitempty"`
	Reason          *string        `json:"reason"`
	OldValues       map[string]any `json:"old_values"`
	NewValues       map[string]any `json:"new_values"`
	CreatedAt       time.Time      `json:"created_at"`
}

type AttendancePermit struct {
	ID                  string     `json:"id"`
	PermitNumber        string     `json:"permit_number"`
	EmployeeID          string     `json:"employee_id"`
	EmployeeName        *string    `json:"employee_name,omitempty"`
	EmployeeNumber      *string    `json:"employee_number,omitempty"`
	OutletID            *int       `json:"outlet_id,omitempty"`
	OutletName          *string    `json:"outlet_name,omitempty"`
	WorkDate            string     `json:"work_date"`
	PermitType          string     `json:"permit_type"` // LATE_ARRIVAL | EARLY_LEAVE
	PermittedTime       string     `json:"permitted_time"`
	ApprovedMinutes     int        `json:"approved_minutes"`
	Reason              string     `json:"reason"`
	AttachmentURL       *string    `json:"attachment_url"`
	Status              string     `json:"status"` // PENDING | APPROVED | REJECTED | CANCELLED
	DecidedByEmployeeID *string    `json:"decided_by_employee_id"`
	DecidedByName       *string    `json:"decided_by_name,omitempty"`
	DecidedAt           *time.Time `json:"decided_at"`
	DecisionNote        *string    `json:"decision_note"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

// -----------------------------------------------------------------------------
// CLOCK-IN / CLOCK-OUT VIEW MODEL
// -----------------------------------------------------------------------------

type EmployeeSummary struct {
	ID               string  `json:"id"`
	EmployeeNumber   string  `json:"employee_number"`
	FullName         string  `json:"full_name"`
	EmploymentStatus string  `json:"employment_status"`
	PhotoURL         *string `json:"photo_url"`
	OutletID         *int    `json:"outlet_id"`
	OutletName       *string `json:"outlet_name,omitempty"`
	PositionName     *string `json:"position_name,omitempty"`
}

type ClockToday struct {
	Employee     EmployeeSummary  `json:"employee"`
	WorkDate     string           `json:"work_date"`
	Schedule     *WorkSchedule    `json:"schedule"`
	Daily        *DailyAttendance `json:"daily"`
	Shift        *Shift           `json:"shift"`
	WorkLocation *WorkLocation    `json:"work_location"`
	CanClockIn   bool             `json:"can_clock_in"`
	CanClockOut  bool             `json:"can_clock_out"`
	ServerTime   time.Time        `json:"server_time"`
}
