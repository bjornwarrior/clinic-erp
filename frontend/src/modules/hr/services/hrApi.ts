import { apiClient, type ApiEnvelope } from '../../../api/client'
import type {
  AllowanceType,
  AttendanceCorrection,
  CommissionEligibilityRule,
  DailyAttendance,
  DisciplinaryAction,
  Employee,
  EmployeeAddress,
  EmployeeAllowance,
  EmployeeAssignment,
  EmployeeCertification,
  EmployeeContract,
  EmployeeEducation,
  EmployeeFamily,
  EmployeePersonalDetail,
  EmployeeProfileBundle,
  EmployeeSalary,
  EmployeeTermination,
  EmploymentType,
  EmployeeListParams,
  EmployeeStatusSummary,
  HolidayCalendar,
  JobLevel,
  JobPosition,
  LeaveBalance,
  LeaveRequest,
  LeaveType,
  MedicalPractitionerDetail,
  MonthlyAttendanceSummary,
  OfficialDuty,
  OvertimeLog,
  OvertimeRequest,
  PerformanceAppraisal,
  PractitionerEligibilityResult,
  PractitionerScheduleConfig,
  SalaryGrade,
  Shift,
  ShiftSwap,
  TerminationReason,
  WorkLocation,
  WorkSchedule,
} from '../types/hr'

export const hrApi = {
  listEmployees: async (params: EmployeeListParams = {}) => {
    const res = await apiClient.get<ApiEnvelope<Employee[]>>('/hr/employees', { params })
    return res.data
  },
  getEmployeeSummary: async (params: Omit<EmployeeListParams, 'page' | 'limit'> = {}) => {
    const res = await apiClient.get<ApiEnvelope<EmployeeStatusSummary>>('/hr/employees/summary', { params })
    return res.data.data
  },
  getEmployeeProfile: async (id: string) => {
    const res = await apiClient.get<ApiEnvelope<EmployeeProfileBundle>>(`/hr/employees/${id}`)
    return res.data.data
  },
  createEmployee: async (payload: Partial<Employee>) => {
    const res = await apiClient.post<ApiEnvelope<Employee>>('/hr/employees', payload)
    return res.data.data
  },
  updateEmployee: async (id: string, payload: Partial<Employee>) => {
    const res = await apiClient.put<ApiEnvelope<Employee>>(`/hr/employees/${id}`, payload)
    return res.data.data
  },
  uploadPhoto: async (id: string, photoType: 'avatar' | 'formal', file: File) => {
    const fd = new FormData()
    fd.append('photo_type', photoType)
    fd.append('file', file)
    const res = await apiClient.post<ApiEnvelope<{ photo_type: string; url: string; employee: Employee }>>(`/hr/employees/${id}/photo`, fd)
    return res.data.data
  },
  uploadPhotoFile: async (photoType: 'avatar' | 'formal', file: File) => {
    const fd = new FormData()
    fd.append('photo_type', photoType)
    fd.append('file', file)
    const res = await apiClient.post<ApiEnvelope<{ url: string }>>('/hr/uploads/photo', fd)
    return res.data.data
  },
  upsertPersonalDetail: async (id: string, payload: Partial<EmployeePersonalDetail>) => {
    const res = await apiClient.put<ApiEnvelope<EmployeePersonalDetail>>(`/hr/employees/${id}/personal-details`, payload)
    return res.data.data
  },
  createAddress: async (id: string, payload: Partial<EmployeeAddress>) => {
    const res = await apiClient.post<ApiEnvelope<EmployeeAddress>>(`/hr/employees/${id}/addresses`, payload)
    return res.data.data
  },
  updateAddress: async (empId: string, addressId: string, payload: Partial<EmployeeAddress>) => (await apiClient.put<ApiEnvelope<EmployeeAddress>>(`/hr/employees/${empId}/addresses/${addressId}`, payload)).data.data,
  deleteAddress: async (empId: string, addressId: string) => { await apiClient.delete(`/hr/employees/${empId}/addresses/${addressId}`) },
  createFamily: async (id: string, payload: Partial<EmployeeFamily>) => {
    const res = await apiClient.post<ApiEnvelope<EmployeeFamily>>(`/hr/employees/${id}/families`, payload)
    return res.data.data
  },
  updateFamily: async (empId: string, familyId: string, payload: Partial<EmployeeFamily>) => (await apiClient.put<ApiEnvelope<EmployeeFamily>>(`/hr/employees/${empId}/families/${familyId}`, payload)).data.data,
  deleteFamily: async (empId: string, familyId: string) => { await apiClient.delete(`/hr/employees/${empId}/families/${familyId}`) },
  createAssignment: async (id: string, payload: Partial<EmployeeAssignment>) => (await apiClient.post<ApiEnvelope<EmployeeAssignment>>(`/hr/employees/${id}/assignments`, payload)).data.data,
  updateAssignment: async (empId: string, assignmentId: string, payload: Record<string, unknown>) => (await apiClient.put<ApiEnvelope<EmployeeAssignment>>(`/hr/employees/${empId}/assignments/${assignmentId}`, payload)).data.data,
  deleteAssignment: async (empId: string, assignmentId: string) => { await apiClient.delete(`/hr/employees/${empId}/assignments/${assignmentId}`) },
  listContracts: async (params: { employee_id?: string; expiring_within_days?: number } = {}) => (await apiClient.get<ApiEnvelope<EmployeeContract[]>>('/hr/contracts', { params })).data.data,
  createContract: async (id: string, payload: Record<string, unknown>) => (await apiClient.post<ApiEnvelope<EmployeeContract>>(`/hr/employees/${id}/contracts`, payload)).data.data,
  updateContract: async (empId: string, contractId: string, payload: Record<string, unknown>) => (await apiClient.put<ApiEnvelope<EmployeeContract>>(`/hr/employees/${empId}/contracts/${contractId}`, payload)).data.data,
  deleteContract: async (empId: string, contractId: string) => { await apiClient.delete(`/hr/employees/${empId}/contracts/${contractId}`) },
  createSalary: async (id: string, payload: Record<string, unknown>) => (await apiClient.post<ApiEnvelope<EmployeeSalary>>(`/hr/employees/${id}/salaries`, payload)).data.data,
  updateSalary: async (empId: string, salaryId: string, payload: Record<string, unknown>) => (await apiClient.put<ApiEnvelope<EmployeeSalary>>(`/hr/employees/${empId}/salaries/${salaryId}`, payload)).data.data,
  deleteSalary: async (empId: string, salaryId: string) => { await apiClient.delete(`/hr/employees/${empId}/salaries/${salaryId}`) },
  createAllowance: async (id: string, payload: Record<string, unknown>) => (await apiClient.post<ApiEnvelope<EmployeeAllowance>>(`/hr/employees/${id}/allowances`, payload)).data.data,
  updateAllowance: async (empId: string, allowanceId: string, payload: Record<string, unknown>) => (await apiClient.put<ApiEnvelope<EmployeeAllowance>>(`/hr/employees/${empId}/allowances/${allowanceId}`, payload)).data.data,
  deleteAllowance: async (empId: string, allowanceId: string) => { await apiClient.delete(`/hr/employees/${empId}/allowances/${allowanceId}`) },
  createAppraisal: async (id: string, payload: Record<string, unknown>) => (await apiClient.post<ApiEnvelope<PerformanceAppraisal>>(`/hr/employees/${id}/appraisals`, payload)).data.data,
  updateAppraisal: async (empId: string, appraisalId: string, payload: Record<string, unknown>) => (await apiClient.put<ApiEnvelope<PerformanceAppraisal>>(`/hr/employees/${empId}/appraisals/${appraisalId}`, payload)).data.data,
  deleteAppraisal: async (empId: string, appraisalId: string) => { await apiClient.delete(`/hr/employees/${empId}/appraisals/${appraisalId}`) },
  createDisciplinary: async (id: string, payload: Record<string, unknown>) => (await apiClient.post<ApiEnvelope<DisciplinaryAction>>(`/hr/employees/${id}/disciplinary-actions`, payload)).data.data,
  updateDisciplinary: async (empId: string, actionId: string, payload: Record<string, unknown>) => (await apiClient.put<ApiEnvelope<DisciplinaryAction>>(`/hr/employees/${empId}/disciplinary-actions/${actionId}`, payload)).data.data,
  deleteDisciplinary: async (empId: string, actionId: string) => { await apiClient.delete(`/hr/employees/${empId}/disciplinary-actions/${actionId}`) },
  upsertTermination: async (id: string, payload: Record<string, unknown>) => (await apiClient.put<ApiEnvelope<EmployeeTermination>>(`/hr/employees/${id}/termination`, payload)).data.data,
  deleteTermination: async (id: string) => { await apiClient.delete(`/hr/employees/${id}/termination`) },

  // Work experiences
  listWorkExperiences: async (employeeId: string) => (await apiClient.get<ApiEnvelope<import('../types/hr').EmployeeWorkExperience[]>>(`/hr/employees/${employeeId}/work-experiences`)).data.data,
  createWorkExperience: async (employeeId: string, payload: Record<string, unknown>) => (await apiClient.post<ApiEnvelope<import('../types/hr').EmployeeWorkExperience>>(`/hr/employees/${employeeId}/work-experiences`, payload)).data.data,
  updateWorkExperience: async (employeeId: string, id: string, payload: Record<string, unknown>) => (await apiClient.put<ApiEnvelope<import('../types/hr').EmployeeWorkExperience>>(`/hr/employees/${employeeId}/work-experiences/${id}`, payload)).data.data,
  deleteWorkExperience: async (employeeId: string, id: string) => { await apiClient.delete(`/hr/employees/${employeeId}/work-experiences/${id}`) },

  // Employee schedule configs (general weekly)
  listEmployeeScheduleConfigs: async (params: { employee_id?: string; outlet_id?: number } = {}) => (await apiClient.get<ApiEnvelope<import('../types/hr').EmployeeScheduleConfig[]>>('/hr/employee-schedule-configs', { params })).data.data,
  createEmployeeScheduleConfig: async (payload: Record<string, unknown>) => (await apiClient.post<ApiEnvelope<import('../types/hr').EmployeeScheduleConfig>>('/hr/employee-schedule-configs', payload)).data.data,
  updateEmployeeScheduleConfig: async (id: string, payload: Record<string, unknown>) => (await apiClient.put<ApiEnvelope<import('../types/hr').EmployeeScheduleConfig>>(`/hr/employee-schedule-configs/${id}`, payload)).data.data,
  deleteEmployeeScheduleConfig: async (id: string) => { await apiClient.delete(`/hr/employee-schedule-configs/${id}`) },

  // Audit logs
  listAuditLogs: async (params: Record<string, unknown> = {}) => (await apiClient.get<ApiEnvelope<import('../types/hr').HRAuditLog[]>>('/hr/audit-logs', { params })).data,
  listEmployeeAuditLogs: async (employeeId: string, params: Record<string, unknown> = {}) => (await apiClient.get<ApiEnvelope<import('../types/hr').HRAuditLog[]>>(`/hr/employees/${employeeId}/audit-logs`, { params })).data,

  // Masters
  listJobPositions: async () => (await apiClient.get<ApiEnvelope<JobPosition[]>>('/hr/job-positions')).data.data,
  createJobPosition: async (payload: Partial<JobPosition>) => (await apiClient.post<ApiEnvelope<JobPosition>>('/hr/job-positions', payload)).data.data,
  updateJobPosition: async (id: number, payload: Partial<JobPosition>) => (await apiClient.put<ApiEnvelope<JobPosition>>(`/hr/job-positions/${id}`, payload)).data.data,
  deactivateJobPosition: async (id: number) => { await apiClient.delete(`/hr/job-positions/${id}`) },
  listJobLevels: async () => (await apiClient.get<ApiEnvelope<JobLevel[]>>('/hr/job-levels')).data.data,
  createJobLevel: async (payload: Partial<JobLevel>) => (await apiClient.post<ApiEnvelope<JobLevel>>('/hr/job-levels', payload)).data.data,
  updateJobLevel: async (id: number, payload: Partial<JobLevel>) => (await apiClient.put<ApiEnvelope<JobLevel>>(`/hr/job-levels/${id}`, payload)).data.data,
  deactivateJobLevel: async (id: number) => { await apiClient.delete(`/hr/job-levels/${id}`) },
  listEmploymentTypes: async () => (await apiClient.get<ApiEnvelope<EmploymentType[]>>('/hr/employment-types')).data.data,
  createEmploymentType: async (payload: Partial<EmploymentType>) => (await apiClient.post<ApiEnvelope<EmploymentType>>('/hr/employment-types', payload)).data.data,
  updateEmploymentType: async (id: number, payload: Partial<EmploymentType>) => (await apiClient.put<ApiEnvelope<EmploymentType>>(`/hr/employment-types/${id}`, payload)).data.data,
  deactivateEmploymentType: async (id: number) => { await apiClient.delete(`/hr/employment-types/${id}`) },
  listTerminationReasons: async () => (await apiClient.get<ApiEnvelope<TerminationReason[]>>('/hr/termination-reasons')).data.data,
  createTerminationReason: async (payload: Partial<TerminationReason>) => (await apiClient.post<ApiEnvelope<TerminationReason>>('/hr/termination-reasons', payload)).data.data,
  updateTerminationReason: async (id: number, payload: Partial<TerminationReason>) => (await apiClient.put<ApiEnvelope<TerminationReason>>(`/hr/termination-reasons/${id}`, payload)).data.data,
  deactivateTerminationReason: async (id: number) => { await apiClient.delete(`/hr/termination-reasons/${id}`) },
  listSalaryGrades: async () => (await apiClient.get<ApiEnvelope<SalaryGrade[]>>('/hr/salary-grades')).data.data,
  createSalaryGrade: async (payload: Record<string, unknown>) => (await apiClient.post<ApiEnvelope<SalaryGrade>>('/hr/salary-grades', payload)).data.data,
  updateSalaryGrade: async (id: number, payload: Record<string, unknown>) => (await apiClient.put<ApiEnvelope<SalaryGrade>>(`/hr/salary-grades/${id}`, payload)).data.data,
  deactivateSalaryGrade: async (id: number) => { await apiClient.delete(`/hr/salary-grades/${id}`) },
  listAllowanceTypes: async () => (await apiClient.get<ApiEnvelope<AllowanceType[]>>('/hr/allowance-types')).data.data,
  createAllowanceType: async (payload: Partial<AllowanceType>) => (await apiClient.post<ApiEnvelope<AllowanceType>>('/hr/allowance-types', payload)).data.data,
  updateAllowanceType: async (id: number, payload: Partial<AllowanceType>) => (await apiClient.put<ApiEnvelope<AllowanceType>>(`/hr/allowance-types/${id}`, payload)).data.data,
  deactivateAllowanceType: async (id: number) => { await apiClient.delete(`/hr/allowance-types/${id}`) },
  listCommissionRules: async () => (await apiClient.get<ApiEnvelope<CommissionEligibilityRule[]>>('/hr/commission-rules')).data.data,
  createCommissionRule: async (payload: Record<string, unknown>) => (await apiClient.post<ApiEnvelope<CommissionEligibilityRule>>('/hr/commission-rules', payload)).data.data,
  updateCommissionRule: async (id: number, payload: Record<string, unknown>) => (await apiClient.put<ApiEnvelope<CommissionEligibilityRule>>(`/hr/commission-rules/${id}`, payload)).data.data,
  deactivateCommissionRule: async (id: number) => { await apiClient.delete(`/hr/commission-rules/${id}`) },

  // Medical
  listMedicalPractitioners: async (params: { search?: string; status?: string } = {}) => (await apiClient.get<ApiEnvelope<MedicalPractitionerDetail[]>>('/hr/medical-practitioners', { params })).data.data,
  upsertMedicalDetail: async (id: string, payload: Partial<MedicalPractitionerDetail>) => (await apiClient.put<ApiEnvelope<MedicalPractitionerDetail>>(`/hr/employees/${id}/medical-details`, payload)).data.data,
  deleteMedicalDetail: async (id: string) => { await apiClient.delete(`/hr/employees/${id}/medical-details`) },
  checkPractitionerEligibility: async (id: string, targetDate: string, outletId?: number) => {
    const res = await apiClient.get<ApiEnvelope<PractitionerEligibilityResult>>(`/hr/medical-practitioners/${id}/eligibility`, {
      params: { target_date: targetDate, ...(outletId ? { outlet_id: outletId } : {}) },
    })
    return res.data.data
  },
  listScheduleConfigs: async (params: { employee_id?: string; outlet_id?: number } = {}) => (await apiClient.get<ApiEnvelope<PractitionerScheduleConfig[]>>('/hr/practitioner-schedule-configs', { params })).data.data,
  createScheduleConfig: async (payload: Record<string, unknown>) => (await apiClient.post<ApiEnvelope<PractitionerScheduleConfig>>('/hr/practitioner-schedule-configs', payload)).data.data,
  updateScheduleConfig: async (id: string, payload: Record<string, unknown>) => (await apiClient.put<ApiEnvelope<PractitionerScheduleConfig>>(`/hr/practitioner-schedule-configs/${id}`, payload)).data.data,
  deleteScheduleConfig: async (configId: string) => { await apiClient.delete(`/hr/practitioner-schedule-configs/${configId}`) },
  createCertification: async (id: string, payload: Partial<EmployeeCertification>) => (await apiClient.post<ApiEnvelope<EmployeeCertification>>(`/hr/employees/${id}/certifications`, payload)).data.data,
  updateCertification: async (empId: string, certId: string, payload: Partial<EmployeeCertification>) => (await apiClient.put<ApiEnvelope<EmployeeCertification>>(`/hr/employees/${empId}/certifications/${certId}`, payload)).data.data,
  deleteCertification: async (empId: string, certId: string) => { await apiClient.delete(`/hr/employees/${empId}/certifications/${certId}`) },
  createEducation: async (id: string, payload: Partial<EmployeeEducation>) => (await apiClient.post<ApiEnvelope<EmployeeEducation>>(`/hr/employees/${id}/educations`, payload)).data.data,
  updateEducation: async (empId: string, eduId: string, payload: Partial<EmployeeEducation>) => (await apiClient.put<ApiEnvelope<EmployeeEducation>>(`/hr/employees/${empId}/educations/${eduId}`, payload)).data.data,
  deleteEducation: async (empId: string, eduId: string) => { await apiClient.delete(`/hr/employees/${empId}/educations/${eduId}`) },
}

export const attendanceApi = {
  listShifts: async () => (await apiClient.get<ApiEnvelope<Shift[]>>('/attendance/shifts')).data.data,
  createShift: async (payload: Partial<Shift>) => (await apiClient.post<ApiEnvelope<Shift>>('/attendance/shifts', payload)).data.data,
  listWorkLocations: async (outletId?: number) =>
    (await apiClient.get<ApiEnvelope<WorkLocation[]>>('/attendance/work-locations', { params: outletId ? { outlet_id: outletId } : {} })).data.data,
  createWorkLocation: async (payload: Partial<WorkLocation>) =>
    (await apiClient.post<ApiEnvelope<WorkLocation>>('/attendance/work-locations', payload)).data.data,
  listHolidays: async (year?: number) =>
    (await apiClient.get<ApiEnvelope<HolidayCalendar[]>>('/attendance/holidays', { params: year ? { year } : {} })).data.data,
  createHoliday: async (payload: Partial<HolidayCalendar>) =>
    (await apiClient.post<ApiEnvelope<HolidayCalendar>>('/attendance/holidays', payload)).data.data,
  listSchedules: async (params: { outlet_id?: number; employee_id?: string; start_date?: string; end_date?: string } = {}) =>
    (await apiClient.get<ApiEnvelope<WorkSchedule[]>>('/attendance/schedules', { params })).data.data,
  createSchedule: async (payload: Record<string, unknown>) =>
    (await apiClient.post<ApiEnvelope<WorkSchedule>>('/attendance/schedules', payload)).data.data,
  updateScheduleStatus: async (id: string, payload: { status: string; is_floating?: boolean }) =>
    (await apiClient.patch<ApiEnvelope<null>>(`/attendance/schedules/${id}/status`, payload)).data,
  listShiftSwaps: async () => (await apiClient.get<ApiEnvelope<ShiftSwap[]>>('/attendance/shift-swaps')).data.data,
  createShiftSwap: async (payload: Record<string, unknown>) =>
    (await apiClient.post<ApiEnvelope<ShiftSwap>>('/attendance/shift-swaps', payload)).data.data,
  decideShiftSwap: async (id: string, payload: { decision: 'APPROVED' | 'REJECTED'; approved_by_employee_id?: string }) =>
    (await apiClient.post<ApiEnvelope<null>>(`/attendance/shift-swaps/${id}/decide`, payload)).data,

  clock: async (payload: Record<string, unknown>) =>
    (await apiClient.post<ApiEnvelope<{ log: unknown; daily: DailyAttendance }>>('/attendance/clock', payload)).data.data,
  listDaily: async (params: { employee_id?: string; start_date?: string; end_date?: string } = {}) =>
    (await apiClient.get<ApiEnvelope<DailyAttendance[]>>('/attendance/daily', { params })).data.data,
  listCorrections: async () => (await apiClient.get<ApiEnvelope<AttendanceCorrection[]>>('/attendance/corrections')).data.data,
  createCorrection: async (payload: Record<string, unknown>) =>
    (await apiClient.post<ApiEnvelope<AttendanceCorrection>>('/attendance/corrections', payload)).data.data,
  decideCorrection: async (id: string, payload: Record<string, unknown>) =>
    (await apiClient.post<ApiEnvelope<null>>(`/attendance/corrections/${id}/decide`, payload)).data,

  listLeaveTypes: async () => (await apiClient.get<ApiEnvelope<LeaveType[]>>('/attendance/leave-types')).data.data,
  createLeaveType: async (payload: Partial<LeaveType>) =>
    (await apiClient.post<ApiEnvelope<LeaveType>>('/attendance/leave-types', payload)).data.data,
  listLeaveBalances: async (params: { employee_id?: string; year?: number } = {}) =>
    (await apiClient.get<ApiEnvelope<LeaveBalance[]>>('/attendance/leave-balances', { params })).data.data,
  upsertLeaveBalance: async (payload: Record<string, unknown>) =>
    (await apiClient.put<ApiEnvelope<LeaveBalance>>('/attendance/leave-balances', payload)).data.data,
  listLeaveRequests: async (params: { employee_id?: string; status?: string } = {}) =>
    (await apiClient.get<ApiEnvelope<LeaveRequest[]>>('/attendance/leave-requests', { params })).data.data,
  createLeaveRequest: async (payload: Record<string, unknown>) =>
    (await apiClient.post<ApiEnvelope<LeaveRequest>>('/attendance/leave-requests', payload)).data.data,
  decideLeaveRequest: async (id: string, payload: Record<string, unknown>) =>
    (await apiClient.post<ApiEnvelope<null>>(`/attendance/leave-requests/${id}/decide`, payload)).data,

  listOvertimeRequests: async () => (await apiClient.get<ApiEnvelope<OvertimeRequest[]>>('/attendance/overtime-requests')).data.data,
  createOvertimeRequest: async (payload: Record<string, unknown>) =>
    (await apiClient.post<ApiEnvelope<OvertimeRequest>>('/attendance/overtime-requests', payload)).data.data,
  decideOvertimeRequest: async (id: string, payload: { decision: 'APPROVED' | 'REJECTED'; approved_by_employee_id?: string }) =>
    (await apiClient.post<ApiEnvelope<null>>(`/attendance/overtime-requests/${id}/decide`, payload)).data,
  listOvertimeLogs: async () => (await apiClient.get<ApiEnvelope<OvertimeLog[]>>('/attendance/overtime-logs')).data.data,
  logOvertime: async (payload: Record<string, unknown>) =>
    (await apiClient.post<ApiEnvelope<OvertimeLog>>('/attendance/overtime-logs', payload)).data.data,
  verifyOvertimeLog: async (id: string, verifiedByEmployeeId?: string) =>
    (await apiClient.post<ApiEnvelope<null>>(`/attendance/overtime-logs/${id}/verify`, { verified_by_employee_id: verifiedByEmployeeId })).data,

  listOfficialDuties: async () => (await apiClient.get<ApiEnvelope<OfficialDuty[]>>('/attendance/official-duties')).data.data,
  createOfficialDuty: async (payload: Record<string, unknown>) =>
    (await apiClient.post<ApiEnvelope<OfficialDuty>>('/attendance/official-duties', payload)).data.data,
  decideOfficialDuty: async (id: string, payload: { decision: string; approved_by_employee_id?: string }) =>
    (await apiClient.post<ApiEnvelope<null>>(`/attendance/official-duties/${id}/decide`, payload)).data,

  listMonthlySummaries: async (params: { period?: string; outlet_id?: number } = {}) =>
    (await apiClient.get<ApiEnvelope<MonthlyAttendanceSummary[]>>('/attendance/monthly-summaries', { params })).data.data,
  generateMonthlySummaries: async (payload: { period: string; outlet_id?: number | null }) =>
    (await apiClient.post<ApiEnvelope<MonthlyAttendanceSummary[]>>('/attendance/monthly-summaries/generate', payload)).data.data,
  lockMonthlySummaries: async (payload: { period: string; outlet_id?: number | null; lock: boolean }) =>
    (await apiClient.post<ApiEnvelope<{ affected_rows: number }>>('/attendance/monthly-summaries/lock', payload)).data.data,
}
