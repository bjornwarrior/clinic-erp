export interface Shift {
  id: number
  code: string
  name: string
  start_time: string
  end_time: string
  grace_minutes: number
  break_start: string | null
  break_end: string | null
  is_overnight: boolean
  is_active: boolean
}

export interface ShiftPattern {
  id: number
  code: string
  name: string
  pattern_days: number
  description: string | null
  is_active: boolean
}

export interface WorkLocation {
  id: number
  outlet_id: number
  outlet_code?: string
  outlet_name?: string
  code: string
  name: string
  latitude: number | null
  longitude: number | null
  radius_meters: number
  is_active: boolean
}

export interface HolidayCalendar {
  id: number
  holiday_date: string
  name: string
  is_national: boolean
  is_cuti_bersama: boolean
  year: number
}

export interface LeaveType {
  id: number
  code: string
  name: string
  is_paid: boolean
  max_days_per_year: number | null
  requires_attachment: boolean
  is_active: boolean
}

export interface EmployeeOption {
  id: string
  employee_number: string
  full_name: string
  outlet_id: number | null
  outlet_name: string | null
  position_name: string | null
  job_level_name: string | null
}

export interface OutletOption {
  id: number
  code: string
  name: string
}

export interface PositionOption {
  id: number
  name: string
}

export interface AttendanceOptions {
  employees: EmployeeOption[]
  shifts: Shift[]
  work_locations: WorkLocation[]
  leave_types: LeaveType[]
  outlets: OutletOption[]
  positions: PositionOption[]
}

export interface WorkSchedule {
  id: string
  employee_id: string
  employee_name: string | null
  employee_number: string | null
  outlet_id: number
  outlet_name: string | null
  shift_id: number
  shift_name: string | null
  shift_start: string | null
  shift_end: string | null
  is_overnight: boolean
  work_date: string
  is_floating: boolean
  source: string
  status: string
}

export interface DailyAttendance {
  id: string
  employee_id: string
  employee_name: string | null
  employee_number: string | null
  position_name: string | null
  job_level_name: string | null
  work_date: string
  schedule_id: string | null
  shift_id: number | null
  shift_name: string | null
  shift_start: string | null
  shift_end: string | null
  outlet_id: number | null
  outlet_name: string | null
  clock_in_at: string | null
  clock_out_at: string | null
  total_work_minutes: number | null
  late_minutes: number
  early_leave_minutes: number
  excused_late_minutes: number
  excused_early_leave_minutes: number
  late_permit_id: string | null
  early_leave_permit_id: string | null
  late_permit_number?: string | null
  late_permitted_time?: string | null
  early_leave_permit_number?: string | null
  early_leave_permitted_time?: string | null
  overtime_minutes: number
  status: string
  is_verified: boolean
  verified_by_name: string | null
  verified_at: string | null
}

export interface AttendanceLog {
  id: string
  employee_id: string
  employee_name: string | null
  employee_number: string | null
  outlet_name: string | null
  work_location_name: string | null
  log_type: string
  logged_at: string
  latitude: number | null
  longitude: number | null
  distance_meters: number | null
  photo_url: string | null
  is_within_geofence: boolean | null
}

export interface ClockToday {
  employee: EmployeeOption
  work_date: string
  schedule: WorkSchedule | null
  daily: DailyAttendance | null
  shift: Shift | null
  work_location: WorkLocation | null
  can_clock_in: boolean
  can_clock_out: boolean
  server_time: string
}

export interface AttendanceCorrection {
  id: string
  employee_id: string
  employee_name: string | null
  employee_number: string | null
  daily_attendance_id: string | null
  work_date: string | null
  shift_name: string | null
  correction_type: string
  requested_at: string
  proposed_clock_in_at: string | null
  proposed_clock_out_at: string | null
  reason: string
  status: string
  reviewed_by_name: string | null
  reviewed_at: string | null
  review_note: string | null
}

export interface LeaveBalance {
  id: string
  employee_id: string
  employee_name: string | null
  employee_number: string | null
  leave_type_id: number
  leave_type_name: string | null
  period_year: number
  entitled_days: number
  used_days: number
  remaining_days: number
}

export interface LeaveApproval {
  id: string
  approver_name: string | null
  approval_level: number
  decision: string
  note: string | null
  decided_at: string | null
}

export interface LeaveRequest {
  id: string
  leave_number: string
  employee_id: string
  employee_name: string | null
  employee_number: string | null
  outlet_name: string | null
  leave_type_id: number
  leave_type_name: string | null
  start_date: string
  end_date: string
  days_requested: number
  reason: string
  attachment_url: string | null
  status: string
  approvals?: LeaveApproval[]
  created_at: string
}

export interface MonthlySummary {
  id: string
  employee_id: string
  employee_name: string | null
  employee_number: string | null
  position_name: string | null
  outlet_name: string | null
  period: string
  total_work_days: number
  total_late_minutes: number
  total_early_leave_minutes: number
  total_excused_late_minutes: number
  total_excused_early_leave_minutes: number
  total_time_permit_count: number
  total_leave_days: number
  total_overtime_minutes: number
  total_absent_days: number
  total_official_duty_days: number
  processed_at: string | null
  is_locked: boolean
  locked_at: string | null
}

export interface AttendancePermit {
  id: string
  permit_number: string
  employee_id: string
  employee_name: string | null
  employee_number: string | null
  outlet_id: number | null
  outlet_name: string | null
  work_date: string
  permit_type: 'LATE_ARRIVAL' | 'EARLY_LEAVE'
  permitted_time: string
  approved_minutes: number
  reason: string
  attachment_url: string | null
  status: string
  decided_by_employee_id: string | null
  decided_by_name: string | null
  decided_at: string | null
  decision_note: string | null
  created_at: string
  updated_at: string
}

export interface AttendanceAuditLog {
  id: number
  entity_type: string
  entity_id: string
  action: string
  employee_name: string | null
  employee_number: string | null
  actor_name: string | null
  actor_position: string | null
  outlet_name: string | null
  reason: string | null
  old_values: Record<string, unknown> | null
  new_values: Record<string, unknown> | null
  created_at: string
}

export interface Paginated<T> {
  items: T[]
  meta: { page: number; limit: number; total_items: number; total_pages: number }
}
