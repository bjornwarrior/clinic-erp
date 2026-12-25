export interface Employee {
  id: string
  employee_number: string
  user_id: string | null
  username?: string | null
  company_id: number
  company_name?: string | null
  home_outlet_id: number | null
  home_outlet_code?: string | null
  home_outlet_name?: string | null
  full_name: string
  legal_name: string | null
  nickname: string | null
  birth_date: string | null
  gender: 'MALE' | 'FEMALE' | 'OTHER' | null
  marital_status: 'SINGLE' | 'MARRIED' | 'DIVORCED' | 'WIDOWED' | null
  photo_url: string | null
  image_url_person: string | null
  email: string | null
  phone_number: string | null
  employment_status: 'ACTIVE' | 'PROBATION' | 'RESIGNED' | 'TERMINATED' | 'RETIRED' | 'ON_LEAVE'
  joined_at: string | null
  resigned_at: string | null
  is_active: boolean
  created_at: string
  updated_at: string
}

export interface EmployeePersonalDetail {
  id: string
  employee_id: string
  nik: string | null
  npwp: string | null
  bpjs_kesehatan_no: string | null
  bpjs_ketenagakerjaan_no: string | null
  bank_id: number | null
  bank_name?: string | null
  bank_account_number: string | null
  bank_account_name: string | null
  emergency_contact_name: string | null
  emergency_contact_phone: string | null
}

export interface EmployeeAddress {
  id: string
  employee_id: string
  address_type: 'DOMICILE' | 'KTP' | 'OTHER'
  region_id: number | null
  region_name?: string | null
  address: string
  postal_code: string | null
  is_primary: boolean
}

export interface EmployeeFamily {
  id: string
  employee_id: string
  relation: 'SPOUSE' | 'CHILD' | 'PARENT' | 'SIBLING' | 'OTHER'
  full_name: string
  birth_date: string | null
  nik: string | null
  phone?: string | null
  is_tax_dependent: boolean
  is_emergency_contact?: boolean
}

export interface JobPosition {
  id: number
  code: string
  name: string
  department_id: number | null
  department_name?: string | null
  job_category: string
  is_active: boolean
}

export interface JobLevel {
  id: number
  code: string
  name: string
  level_order: number
  is_active: boolean
}

export interface EmploymentType {
  id: number
  code: string
  name: string
  is_contract_based: boolean
  is_active: boolean
}

export interface EmployeeAssignment {
  id: string
  employee_id: string
  outlet_id: number
  outlet_code?: string | null
  outlet_name?: string | null
  position_id: number
  position_name?: string | null
  job_level_id: number | null
  job_level_name?: string | null
  is_primary: boolean
  effective_from: string
  effective_to: string | null
  is_active: boolean
}

export interface EmployeeContract {
  id: string
  employee_id: string
  employee_name?: string | null
  employment_type_id: number
  employment_type_name?: string | null
  contract_number: string | null
  start_date: string
  end_date: string | null
  renewal_count: number
  status: string
  document_url: string | null
}

export interface MedicalPractitionerDetail {
  id: string
  employee_id: string
  employee_name?: string | null
  employee_number?: string | null
  str_number: string | null
  str_expiry_date: string | null
  sip_number: string | null
  sip_expiry_date: string | null
  specialty_id: number | null
  specialty_name?: string | null
  is_doctor: boolean
  is_therapist: boolean
  alert_level?: 'EXPIRED' | 'CRITICAL_30' | 'WARNING_60' | 'NOTICE_90' | 'VALID' | 'UNSET'
  days_until_sip?: number | null
}

export interface PractitionerScheduleConfig {
  id: string
  employee_id: string
  employee_name?: string | null
  outlet_id: number
  outlet_name?: string | null
  max_daily_slots: number
  max_weekly_hours: string | null
  day_of_week: number | null
  start_time: string | null
  end_time: string | null
  is_active: boolean
}

export interface EmployeeCertification {
  id: string
  employee_id: string
  certificate_name: string
  issuer: string | null
  certificate_number: string | null
  issued_at: string | null
  expiry_date: string | null
  document_url: string | null
}

export interface EmployeeEducation {
  id: string
  employee_id: string
  institution_name: string
  degree: string | null
  major: string | null
  start_year: number | null
  end_year: number | null
  is_graduated: boolean
}

export interface SalaryGrade {
  id: number
  code: string
  position_id: number | null
  position_name?: string | null
  job_level_id: number | null
  job_level_name?: string | null
  min_salary: string
  max_salary: string
  currency_id: number | null
  is_active: boolean
}

export interface EmployeeSalary {
  id: string
  employee_id: string
  salary_grade_id: number | null
  basic_salary: string
  currency_id: number | null
  effective_from: string
  effective_to: string | null
  is_active: boolean
  soft_warning?: string | null
}

export interface AllowanceType {
  id: number
  code: string
  name: string
  allowance_category: 'FIXED' | 'VARIABLE' | 'REIMBURSEMENT'
  is_taxable: boolean
  is_active: boolean
}

export interface EmployeeAllowance {
  id: string
  employee_id: string
  allowance_type_id: number
  allowance_type_code?: string | null
  allowance_type_name?: string | null
  is_taxable: boolean
  amount: string
  effective_from: string
  effective_to: string | null
  is_active: boolean
}

export interface CommissionEligibilityRule {
  id: number
  code: string
  name: string
  role_type: string
  position_id: number | null
  position_name?: string | null
  min_tenure_months: number
  min_target_amount: string
  is_active: boolean
}

export interface PerformanceAppraisal {
  id: string
  employee_id: string
  reviewer_employee_id: string | null
  reviewer_name?: string | null
  appraisal_period: string
  score: string | null
  rating: string | null
  notes: string | null
  reviewed_at: string | null
}

export interface DisciplinaryAction {
  id: string
  employee_id: string
  action_type: string
  reason: string
  action_date: string
  issued_by_employee_id: string | null
  issued_by_name?: string | null
  document_url: string | null
}

export interface TerminationReason {
  id: number
  code: string
  name: string
  reason_category: string
  is_active: boolean
}

export interface EmployeeTermination {
  id: string
  employee_id: string
  termination_reason_id: number
  reason_name?: string | null
  reason_category?: string | null
  termination_date: string
  last_working_date: string
  severance_amount: string
  handover_notes: string | null
  exit_clearance_status: 'PENDING' | 'IN_PROGRESS' | 'CLEARED'
}

export interface EmployeeProfileBundle {
  employee: Employee
  personal_detail: EmployeePersonalDetail | null
  addresses: EmployeeAddress[]
  families: EmployeeFamily[]
  recommended_ptkp: string
  assignments: EmployeeAssignment[]
  contracts: EmployeeContract[]
  medical_detail: MedicalPractitionerDetail | null
  certifications: EmployeeCertification[]
  educations: EmployeeEducation[]
  work_experiences: EmployeeWorkExperience[]
  employee_schedule_configs: EmployeeScheduleConfig[]
  practitioner_schedule_configs: PractitionerScheduleConfig[]
  active_salary: EmployeeSalary | null
  salaries: EmployeeSalary[]
  allowances: EmployeeAllowance[]
  appraisals: PerformanceAppraisal[]
  disciplinary_actions: DisciplinaryAction[]
  termination: EmployeeTermination | null
}

export interface Shift {
  id: string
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

export interface WorkLocation {
  id: string
  outlet_id: number
  outlet_code?: string | null
  outlet_name?: string | null
  code: string
  name: string
  latitude: number | null
  longitude: number | null
  radius_meters: number
  is_active: boolean
}

export interface HolidayCalendar {
  id: string
  holiday_date: string
  name: string
  is_national: boolean
  is_cuti_bersama: boolean
  year: number
}

export interface WorkSchedule {
  id: string
  employee_id: string
  employee_name?: string | null
  employee_number?: string | null
  outlet_id: number
  outlet_code?: string | null
  outlet_name?: string | null
  shift_id: string
  shift_code?: string | null
  shift_name?: string | null
  shift_start?: string | null
  shift_end?: string | null
  is_overnight: boolean
  work_date: string
  is_floating: boolean
  source: string
  status: string
}

export interface ShiftSwap {
  id: string
  requester_employee_id: string
  requester_name?: string | null
  target_employee_id: string
  target_name?: string | null
  schedule_id: string
  work_date?: string | null
  shift_name?: string | null
  outlet_name?: string | null
  reason: string | null
  status: string
}

export interface DailyAttendance {
  id: string
  employee_id: string
  employee_name?: string | null
  employee_number?: string | null
  work_date: string
  shift_name?: string | null
  clock_in_at: string | null
  clock_out_at: string | null
  total_work_minutes: number | null
  late_minutes: number
  early_leave_minutes: number
  overtime_minutes: number
  status: string
  is_verified: boolean
}

export interface AttendanceCorrection {
  id: string
  employee_id: string
  employee_name?: string | null
  daily_attendance_id: string | null
  work_date?: string | null
  correction_type: string
  requested_at: string
  reason: string
  status: string
}

export interface LeaveType {
  id: string
  code: string
  name: string
  is_paid: boolean
  max_days_per_year: number | null
  requires_attachment: boolean
  is_active: boolean
}

export interface LeaveBalance {
  id: string
  employee_id: string
  employee_name?: string | null
  leave_type_id: string
  leave_type_code?: string | null
  leave_type_name?: string | null
  period_year: number
  entitled_days: string
  used_days: string
  remaining_days: string
}

export interface LeaveApproval {
  id: string
  leave_request_id: string
  approver_employee_id: string
  approver_name?: string | null
  approval_level: number
  decision: string
  note: string | null
  decided_at: string | null
}

export interface LeaveRequest {
  id: string
  leave_number: string
  employee_id: string
  employee_name?: string | null
  leave_type_id: string
  leave_type_name?: string | null
  start_date: string
  end_date: string
  days_requested: string
  reason: string
  attachment_url: string | null
  status: string
  approvals?: LeaveApproval[]
}

export interface OvertimeRequest {
  id: string
  overtime_number: string
  employee_id: string
  employee_name?: string | null
  work_date: string
  requested_minutes: number
  reason: string
  status: string
}

export interface OvertimeLog {
  id: string
  overtime_request_id: string
  overtime_number?: string | null
  employee_id: string
  employee_name?: string | null
  work_date: string
  start_time: string
  end_time: string
  actual_minutes: number
  multiplier: string
  is_verified: boolean
}

export interface OfficialDuty {
  id: string
  duty_number: string
  employee_id: string
  employee_name?: string | null
  target_outlet_id: number | null
  target_outlet_name?: string | null
  start_date: string
  end_date: string
  reason: string
  assignment_letter_no: string | null
  status: string
}

export interface MonthlyAttendanceSummary {
  id: string
  employee_id: string
  employee_name?: string | null
  employee_number?: string | null
  outlet_id?: number | null
  outlet_name?: string | null
  period: string
  total_work_days: number
  total_late_minutes: number
  total_leave_days: string
  total_overtime_minutes: number
  total_absent_days: string
  total_official_duty_days: string
  processed_at: string | null
  is_locked: boolean
}

export interface PractitionerEligibilityResult {
  eligible: boolean
  reason: string
  employee_id: string
  target_date: string
  sip_legal_status: string
  on_leave: boolean
  scheduled_shifts: WorkSchedule[]
  capacity_configs: PractitionerScheduleConfig[]
}


export interface EmployeeWorkExperience {
  id: string
  employee_id: string
  company_name: string
  position_title: string
  start_date: string
  end_date: string | null
  is_current?: boolean
  notes?: string | null
}

export interface EmployeeScheduleConfig {
  id: string
  employee_id: string
  employee_name?: string | null
  outlet_id: number
  outlet_name?: string | null
  work_days_per_week: number
  work_days: number[]
  max_weekly_hours: string | null
  default_start_time: string | null
  default_end_time: string | null
  is_flexible_shift: boolean
  effective_from: string
  effective_to: string | null
  is_active: boolean
  notes: string | null
}

export interface HRAuditLog {
  id: number
  entity_type: string
  entity_id: string
  employee_id: string | null
  action: string
  actor_user_id: string | null
  actor_employee_id: string | null
  actor_name?: string | null
  changed_fields: string[]
  old_values: Record<string, unknown> | null
  new_values: Record<string, unknown> | null
  reason: string | null
  created_at: string
}

// types/hr.ts (atau sejajarkan di hrApi.ts)
export type EmployeeEndDateType = 'CONTRACT' | 'TERMINATION'

export interface EmployeeListParams {
  search?: string
  outlet_id?: number
  employment_status?: string
  joined_from?: string // YYYY-MM-DD -> employees.joined_at >=
  joined_to?: string   // YYYY-MM-DD -> employees.joined_at <=
  end_date_type?: EmployeeEndDateType
  end_from?: string    // YYYY-MM-DD
  end_to?: string      // YYYY-MM-DD
  page?: number
  limit?: number
}

// Field tambahan opsional yang diharapkan dari endpoint list agar toggle kolom tidak N+1 request
export interface EmployeeListExtraFields {
  email?: string | null
  phone_number?: string | null
  joined_at?: string | null
  position_name?: string | null
  job_level_name?: string | null
  employment_type_name?: string | null
  contract_end_date?: string | null
  termination_date?: string | null
  resigned_at?: string | null
  exit_clearance_status?: string | null
}

export interface EmployeeStatusSummary {
  total: number
  active: number
  probation: number
  on_leave: number
  resigned: number
  terminated: number
  retired: number
}