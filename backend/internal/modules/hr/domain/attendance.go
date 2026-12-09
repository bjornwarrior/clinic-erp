package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

type Shift struct {
	ID           string    `json:"id"`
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
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	PatternDays int       `json:"pattern_days"`
	Description *string   `json:"description"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type WorkLocation struct {
	ID           string    `json:"id"`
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
	ID            string    `json:"id"`
	HolidayDate   string    `json:"holiday_date"`
	Name          string    `json:"name"`
	IsNational    bool      `json:"is_national"`
	IsCutiBersama bool      `json:"is_cuti_bersama"`
	Year          int16     `json:"year"`
	CreatedAt     time.Time `json:"created_at"`
}

type WorkSchedule struct {
	ID           string    `json:"id"`
	EmployeeID   string    `json:"employee_id"`
	EmployeeName *string   `json:"employee_name,omitempty"`
	EmployeeNo   *string   `json:"employee_number,omitempty"`
	OutletID     int       `json:"outlet_id"`
	OutletCode   *string   `json:"outlet_code,omitempty"`
	OutletName   *string   `json:"outlet_name,omitempty"`
	ShiftID      string    `json:"shift_id"`
	ShiftCode    *string   `json:"shift_code,omitempty"`
	ShiftName    *string   `json:"shift_name,omitempty"`
	ShiftStart   *string   `json:"shift_start,omitempty"`
	ShiftEnd     *string   `json:"shift_end,omitempty"`
	IsOvernight  bool      `json:"is_overnight"`
	WorkDate     string    `json:"work_date"`
	IsFloating   bool      `json:"is_floating"`
	Source       string    `json:"source"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type ShiftSwap struct {
	ID                   string     `json:"id"`
	RequesterEmployeeID  string     `json:"requester_employee_id"`
	RequesterName        *string    `json:"requester_name,omitempty"`
	TargetEmployeeID     string     `json:"target_employee_id"`
	TargetName           *string    `json:"target_name,omitempty"`
	ScheduleID           string     `json:"schedule_id"`
	WorkDate             *string    `json:"work_date,omitempty"`
	ShiftName            *string    `json:"shift_name,omitempty"`
	OutletName           *string    `json:"outlet_name,omitempty"`
	Reason               *string    `json:"reason"`
	Status               string     `json:"status"`
	ApprovedByEmployeeID *string    `json:"approved_by_employee_id"`
	ApprovedAt           *time.Time `json:"approved_at"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

type AttendanceLog struct {
	ID                string    `json:"id"`
	EmployeeID        string    `json:"employee_id"`
	EmployeeName      *string   `json:"employee_name,omitempty"`
	OutletID          *int      `json:"outlet_id"`
	WorkLocationID    *string   `json:"work_location_id"`
	LogType           string    `json:"log_type"`
	LoggedAt          time.Time `json:"logged_at"`
	Latitude          *float64  `json:"latitude"`
	Longitude         *float64  `json:"longitude"`
	PhotoURL          *string   `json:"photo_url"`
	DeviceID          *int      `json:"device_id"`
	IsWithinGeofence  *bool     `json:"is_within_geofence"`
	CreatedAt         time.Time `json:"created_at"`
}

type DailyAttendance struct {
	ID                   string     `json:"id"`
	EmployeeID           string     `json:"employee_id"`
	EmployeeName         *string    `json:"employee_name,omitempty"`
	EmployeeNo           *string    `json:"employee_number,omitempty"`
	WorkDate             string     `json:"work_date"`
	ScheduleID           *string    `json:"schedule_id"`
	ShiftID              *string    `json:"shift_id"`
	ShiftName            *string    `json:"shift_name,omitempty"`
	ClockInAt            *time.Time `json:"clock_in_at"`
	ClockOutAt           *time.Time `json:"clock_out_at"`
	ClockInLogID         *string    `json:"clock_in_log_id"`
	ClockOutLogID        *string    `json:"clock_out_log_id"`
	WorkLocationID       *string    `json:"work_location_id"`
	TotalWorkMinutes     *int       `json:"total_work_minutes"`
	LateMinutes          int        `json:"late_minutes"`
	EarlyLeaveMinutes    int        `json:"early_leave_minutes"`
	OvertimeMinutes      int        `json:"overtime_minutes"`
	Status               string     `json:"status"`
	IsVerified           bool       `json:"is_verified"`
	VerifiedByEmployeeID *string    `json:"verified_by_employee_id"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

type AttendanceCorrection struct {
	ID                   string     `json:"id"`
	EmployeeID           string     `json:"employee_id"`
	EmployeeName         *string    `json:"employee_name,omitempty"`
	DailyAttendanceID    *string    `json:"daily_attendance_id"`
	WorkDate             *string    `json:"work_date,omitempty"`
	CorrectionType       string     `json:"correction_type"`
	RequestedAt          time.Time  `json:"requested_at"`
	Reason               string     `json:"reason"`
	Status               string     `json:"status"`
	ReviewedByEmployeeID *string    `json:"reviewed_by_employee_id"`
	ReviewedAt           *time.Time `json:"reviewed_at"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

type LeaveType struct {
	ID                 string    `json:"id"`
	Code               string    `json:"code"`
	Name               string    `json:"name"`
	IsPaid             bool      `json:"is_paid"`
	MaxDaysPerYear     *int      `json:"max_days_per_year"`
	RequiresAttachment bool      `json:"requires_attachment"`
	IsActive           bool      `json:"is_active"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

type LeaveBalance struct {
	ID            string          `json:"id"`
	EmployeeID    string          `json:"employee_id"`
	EmployeeName  *string         `json:"employee_name,omitempty"`
	LeaveTypeID   string          `json:"leave_type_id"`
	LeaveTypeCode *string         `json:"leave_type_code,omitempty"`
	LeaveTypeName *string         `json:"leave_type_name,omitempty"`
	PeriodYear    int16           `json:"period_year"`
	EntitledDays  decimal.Decimal `json:"entitled_days"`
	UsedDays      decimal.Decimal `json:"used_days"`
	RemainingDays decimal.Decimal `json:"remaining_days"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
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
	LeaveTypeID   string          `json:"leave_type_id"`
	LeaveTypeName *string         `json:"leave_type_name,omitempty"`
	StartDate     string          `json:"start_date"`
	EndDate       string          `json:"end_date"`
	DaysRequested decimal.Decimal `json:"days_requested"`
	Reason        string          `json:"reason"`
	AttachmentURL *string         `json:"attachment_url"`
	Status        string          `json:"status"`
	Approvals     []LeaveApproval `json:"approvals,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

type OvertimeRequest struct {
	ID                   string    `json:"id"`
	OvertimeNumber       string    `json:"overtime_number"`
	EmployeeID           string    `json:"employee_id"`
	EmployeeName         *string   `json:"employee_name,omitempty"`
	WorkDate             string    `json:"work_date"`
	RequestedMinutes     int       `json:"requested_minutes"`
	Reason               string    `json:"reason"`
	ApprovedByEmployeeID *string   `json:"approved_by_employee_id"`
	Status               string    `json:"status"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

type OvertimeLog struct {
	ID                   string          `json:"id"`
	OvertimeRequestID    string          `json:"overtime_request_id"`
	OvertimeNumber       *string         `json:"overtime_number,omitempty"`
	EmployeeID           string          `json:"employee_id"`
	EmployeeName         *string         `json:"employee_name,omitempty"`
	WorkDate             string          `json:"work_date"`
	StartTime            time.Time       `json:"start_time"`
	EndTime              time.Time       `json:"end_time"`
	ActualMinutes        int             `json:"actual_minutes"`
	Multiplier           decimal.Decimal `json:"multiplier"`
	IsVerified           bool            `json:"is_verified"`
	VerifiedByEmployeeID *string         `json:"verified_by_employee_id"`
	CreatedAt            time.Time       `json:"created_at"`
}

type OfficialDuty struct {
	ID                   string     `json:"id"`
	DutyNumber           string     `json:"duty_number"`
	EmployeeID           string     `json:"employee_id"`
	EmployeeName         *string    `json:"employee_name,omitempty"`
	TargetOutletID       *int       `json:"target_outlet_id"`
	TargetOutletName     *string    `json:"target_outlet_name,omitempty"`
	StartDate            string     `json:"start_date"`
	EndDate              string     `json:"end_date"`
	Reason               string     `json:"reason"`
	AssignmentLetterNo   *string    `json:"assignment_letter_no"`
	Status               string     `json:"status"`
	ApprovedByEmployeeID *string    `json:"approved_by_employee_id"`
	ApprovedAt           *time.Time `json:"approved_at"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

type MonthlyAttendanceSummary struct {
	ID                    string          `json:"id"`
	EmployeeID            string          `json:"employee_id"`
	EmployeeName          *string         `json:"employee_name,omitempty"`
	EmployeeNo            *string         `json:"employee_number,omitempty"`
	OutletID              *int            `json:"outlet_id,omitempty"`
	OutletName            *string         `json:"outlet_name,omitempty"`
	Period                string          `json:"period"`
	TotalWorkDays         int             `json:"total_work_days"`
	TotalLateMinutes      int             `json:"total_late_minutes"`
	TotalLeaveDays        decimal.Decimal `json:"total_leave_days"`
	TotalOvertimeMinutes  int             `json:"total_overtime_minutes"`
	TotalAbsentDays       decimal.Decimal `json:"total_absent_days"`
	TotalOfficialDutyDays decimal.Decimal `json:"total_official_duty_days"`
	ProcessedAt           *time.Time      `json:"processed_at"`
	IsLocked              bool            `json:"is_locked"`
	CreatedAt             time.Time       `json:"created_at"`
	UpdatedAt             time.Time       `json:"updated_at"`
}

type AttendanceAuditLog struct {
	ID              string      `json:"id"`
	EntityType      string      `json:"entity_type"`
	EntityID        string      `json:"entity_id"`
	Action          string      `json:"action"`
	ActorEmployeeID *string     `json:"actor_employee_id"`
	ActorName       *string     `json:"actor_name,omitempty"`
	OldValues       interface{} `json:"old_values"`
	NewValues       interface{} `json:"new_values"`
	CreatedAt       time.Time   `json:"created_at"`
}

// Attendance Request DTOs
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

type CreateHolidayRequest struct {
	HolidayDate   string `json:"holiday_date"`
	Name          string `json:"name"`
	IsNational    bool   `json:"is_national"`
	IsCutiBersama bool   `json:"is_cuti_bersama"`
}

type CreateWorkScheduleRequest struct {
	EmployeeID string `json:"employee_id"`
	OutletID   int    `json:"outlet_id"`
	ShiftID    string `json:"shift_id"`
	WorkDate   string `json:"work_date"`
	IsFloating bool   `json:"is_floating"`
	Source     string `json:"source"`
	Status     string `json:"status"`
}

type UpdateWorkScheduleStatusRequest struct {
	Status     string `json:"status"`
	IsFloating *bool  `json:"is_floating"`
}

type CreateShiftSwapRequest struct {
	RequesterEmployeeID string  `json:"requester_employee_id"`
	TargetEmployeeID    string  `json:"target_employee_id"`
	ScheduleID          string  `json:"schedule_id"`
	Reason              *string `json:"reason"`
}

type DecideShiftSwapRequest struct {
	Decision             string  `json:"decision"` // APPROVED or REJECTED
	ApprovedByEmployeeID *string `json:"approved_by_employee_id"`
}

type ClockAttendanceRequest struct {
	EmployeeID     string   `json:"employee_id"`
	OutletID       *int     `json:"outlet_id"`
	WorkLocationID *string  `json:"work_location_id"`
	LogType        string   `json:"log_type"` // CLOCK_IN or CLOCK_OUT
	Latitude       *float64 `json:"latitude"`
	Longitude      *float64 `json:"longitude"`
	PhotoURL       *string  `json:"photo_url"`
	DeviceID       *int     `json:"device_id"`
	LoggedAt       *string  `json:"logged_at"`
}

type CreateCorrectionRequest struct {
	EmployeeID        string  `json:"employee_id"`
	DailyAttendanceID *string `json:"daily_attendance_id"`
	CorrectionType    string  `json:"correction_type"`
	Reason            string  `json:"reason"`
}

type DecideCorrectionRequest struct {
	Decision             string  `json:"decision"` // APPROVED or REJECTED
	ReviewedByEmployeeID *string `json:"reviewed_by_employee_id"`
	ClockInAt            *string `json:"clock_in_at"`
	ClockOutAt           *string `json:"clock_out_at"`
	Status               *string `json:"status"`
}

type UpsertLeaveTypeRequest struct {
	Code               string `json:"code"`
	Name               string `json:"name"`
	IsPaid             *bool  `json:"is_paid"`
	MaxDaysPerYear     *int   `json:"max_days_per_year"`
	RequiresAttachment bool   `json:"requires_attachment"`
	IsActive           *bool  `json:"is_active"`
}

type UpsertLeaveBalanceRequest struct {
	EmployeeID   string          `json:"employee_id"`
	LeaveTypeID  string          `json:"leave_type_id"`
	PeriodYear   int16           `json:"period_year"`
	EntitledDays decimal.Decimal `json:"entitled_days"`
}

type CreateLeaveRequest struct {
	EmployeeID    string          `json:"employee_id"`
	LeaveTypeID   string          `json:"leave_type_id"`
	StartDate     string          `json:"start_date"`
	EndDate       string          `json:"end_date"`
	DaysRequested decimal.Decimal `json:"days_requested"`
	Reason        string          `json:"reason"`
	AttachmentURL *string         `json:"attachment_url"`
}

type DecideLeaveRequest struct {
	ApproverEmployeeID string  `json:"approver_employee_id"`
	ApprovalLevel      int16   `json:"approval_level"`
	Decision           string  `json:"decision"` // APPROVED, REJECTED, FORWARDED
	Note               *string `json:"note"`
}

type CreateOvertimeRequest struct {
	EmployeeID       string `json:"employee_id"`
	WorkDate         string `json:"work_date"`
	RequestedMinutes int    `json:"requested_minutes"`
	Reason           string `json:"reason"`
}

type DecideOvertimeRequest struct {
	Decision             string  `json:"decision"` // APPROVED or REJECTED
	ApprovedByEmployeeID *string `json:"approved_by_employee_id"`
}

type LogOvertimeRequest struct {
	OvertimeRequestID    string          `json:"overtime_request_id"`
	EmployeeID           string          `json:"employee_id"`
	WorkDate             string          `json:"work_date"`
	StartTime            string          `json:"start_time"`
	EndTime              string          `json:"end_time"`
	Multiplier           decimal.Decimal `json:"multiplier"`
	IsVerified           bool            `json:"is_verified"`
	VerifiedByEmployeeID *string         `json:"verified_by_employee_id"`
}

type CreateOfficialDutyRequest struct {
	EmployeeID         string  `json:"employee_id"`
	TargetOutletID     *int    `json:"target_outlet_id"`
	StartDate          string  `json:"start_date"`
	EndDate            string  `json:"end_date"`
	Reason             string  `json:"reason"`
	AssignmentLetterNo *string `json:"assignment_letter_no"`
}

type DecideOfficialDutyRequest struct {
	Decision             string  `json:"decision"` // APPROVED, REJECTED, COMPLETED, CANCELLED
	ApprovedByEmployeeID *string `json:"approved_by_employee_id"`
}

type GenerateMonthlySummaryRequest struct {
	Period   string `json:"period"` // YYYY-MM
	OutletID *int   `json:"outlet_id"`
}

type LockMonthlySummaryRequest struct {
	Period          string  `json:"period"`
	OutletID        *int    `json:"outlet_id"`
	Lock            bool    `json:"lock"`
	ActorEmployeeID *string `json:"actor_employee_id"`
}
