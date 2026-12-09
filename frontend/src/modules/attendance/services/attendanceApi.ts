import { apiClient, type ApiEnvelope } from '../../../api/client'
import type {
  AttendanceAuditLog,
  AttendanceCorrection,
  AttendanceLog,
  AttendanceOptions,
  AttendancePermit,
  ClockToday,
  DailyAttendance,
  HolidayCalendar,
  LeaveBalance,
  LeaveRequest,
  LeaveType,
  MonthlySummary,
  Paginated,
  Shift,
  ShiftPattern,
  WorkLocation,
  WorkSchedule,
} from '../types'

type Query = Record<string, string | number | boolean | undefined>

function toPaginated<T>(payload: ApiEnvelope<T[]>): Paginated<T> {
  const meta = payload.meta as Paginated<T>['meta'] | undefined
  return {
    items: payload.data ?? [],
    meta: meta ?? { page: 1, limit: (payload.data ?? []).length, total_items: (payload.data ?? []).length, total_pages: 1 },
  }
}

export const attendanceApi = {
  // ---------------------------------------------------------------- options
  options: async (params: { outlet_id?: number; search?: string } = {}) =>
    (await apiClient.get<ApiEnvelope<AttendanceOptions>>('/attendance/options', { params })).data.data,

  // -------------------------------------------------------------- clock in/out
  clockToday: async () => (await apiClient.get<ApiEnvelope<ClockToday>>('/attendance/clock/today')).data.data,
  clockIn: async (lat: number, lng: number, photoUrl: string) =>
    (await apiClient.post<ApiEnvelope<DailyAttendance>>('/attendance/clock-in', {
      latitude: lat,
      longitude: lng,
      photo_url: photoUrl,
    })).data.data,
  clockOut: async (lat: number, lng: number, photoUrl: string) =>
    (await apiClient.post<ApiEnvelope<DailyAttendance>>('/attendance/clock-out', {
      latitude: lat,
      longitude: lng,
      photo_url: photoUrl,
    })).data.data,
  uploadClockPhoto: async (file: File) => {
    const fd = new FormData()
    fd.append('file', file)
    return (await apiClient.post<ApiEnvelope<{ url: string }>>('/attendance/uploads/photo', fd)).data.data.url
  },
  uploadAttachment: async (file: File) => {
    const fd = new FormData()
    fd.append('file', file)
    return (await apiClient.post<ApiEnvelope<{ url: string }>>('/attendance/uploads/attachment', fd)).data.data.url
  },

  // --------------------------------------------------------------- daily/logs
  listDailySummaries: async (params: Query = {}) =>
    toPaginated((await apiClient.get<ApiEnvelope<DailyAttendance[]>>('/attendance/daily-summaries', { params })).data),
  editDailyShift: async (id: string, shiftId: number, reason: string) =>
    (await apiClient.patch<ApiEnvelope<DailyAttendance>>(`/attendance/daily-summaries/${id}/shift`, {
      shift_id: shiftId,
      reason,
    })).data.data,
  verifyDaily: async (id: string, note: string) =>
    (await apiClient.post<ApiEnvelope<DailyAttendance>>(`/attendance/daily-summaries/${id}/verify`, { note })).data.data,
  listLogs: async (params: Query = {}) =>
    toPaginated((await apiClient.get<ApiEnvelope<AttendanceLog[]>>('/attendance/logs', { params })).data),

  // --------------------------------------------------------------- schedules
  listSchedules: async (params: Query = {}) =>
    toPaginated((await apiClient.get<ApiEnvelope<WorkSchedule[]>>('/attendance/schedules', { params })).data),
  createSchedule: async (payload: {
    employee_id: string
    outlet_id: number
    shift_id: number
    work_date: string
    is_floating?: boolean
    source?: string
    status?: string
  }) => (await apiClient.post<ApiEnvelope<WorkSchedule>>('/attendance/schedules', payload)).data.data,
  updateSchedule: async (id: string, payload: { shift_id?: number; outlet_id?: number; status?: string; reason?: string }) =>
    (await apiClient.put<ApiEnvelope<WorkSchedule>>(`/attendance/schedules/${id}`, payload)).data.data,
  generateSchedules: async (payload: {
    period: string
    outlet_id?: number
    employee_ids?: string[]
    shift_id?: number
    overwrite?: boolean
  }) =>
    (await apiClient.post<ApiEnvelope<{ period: string; employees: number; created: number; skipped_holiday: number; skipped_no_config: number; skipped_no_shift: number }>>('/attendance/schedules/generate', payload)).data.data,

  // --------------------------------------------------------------- corrections
  listCorrections: async (params: Query = {}) =>
    toPaginated((await apiClient.get<ApiEnvelope<AttendanceCorrection[]>>('/attendance/corrections', { params })).data),
  createCorrection: async (payload: {
    employee_id?: string
    daily_attendance_id?: string
    correction_type: string
    proposed_clock_in_at?: string
    proposed_clock_out_at?: string
    reason: string
  }) => (await apiClient.post<ApiEnvelope<AttendanceCorrection>>('/attendance/corrections', payload)).data.data,
  decideCorrection: async (id: string, decision: 'APPROVED' | 'REJECTED', note: string) =>
    (await apiClient.post<ApiEnvelope<AttendanceCorrection>>(`/attendance/corrections/${id}/decision`, { decision, note })).data.data,

  // --------------------------------------------------------------- leave
  listLeaveBalances: async (params: Query = {}) =>
    toPaginated((await apiClient.get<ApiEnvelope<LeaveBalance[]>>('/attendance/leave-balances', { params })).data),
  upsertLeaveBalance: async (payload: { employee_id: string; leave_type_id: number; period_year: number; entitled_days: number }) =>
    (await apiClient.post<ApiEnvelope<LeaveBalance>>('/attendance/leave-balances', payload)).data.data,
  listLeaveRequests: async (params: Query = {}) =>
    toPaginated((await apiClient.get<ApiEnvelope<LeaveRequest[]>>('/attendance/leave-requests', { params })).data),
  getLeaveRequest: async (id: string) =>
    (await apiClient.get<ApiEnvelope<LeaveRequest>>(`/attendance/leave-requests/${id}`)).data.data,
  createLeaveRequest: async (payload: {
    employee_id?: string
    leave_type_id: number
    start_date: string
    end_date: string
    days_requested: number
    reason: string
    attachment_url?: string | null
  }) => (await apiClient.post<ApiEnvelope<LeaveRequest>>('/attendance/leave-requests', payload)).data.data,
  decideLeaveRequest: async (id: string, decision: 'APPROVED' | 'REJECTED', note: string) =>
    (await apiClient.post<ApiEnvelope<LeaveRequest>>(`/attendance/leave-requests/${id}/decision`, { decision, note })).data.data,

  // --------------------------------------------------------------- time permits
  listPermits: async (params: Query = {}) =>
    toPaginated((await apiClient.get<ApiEnvelope<AttendancePermit[]>>('/attendance/permits', { params })).data),
  createPermit: async (payload: {
    employee_id?: string
    work_date: string
    permit_type: 'LATE_ARRIVAL' | 'EARLY_LEAVE'
    permitted_time: string
    reason: string
    attachment_url?: string | null
  }) => (await apiClient.post<ApiEnvelope<AttendancePermit>>('/attendance/permits', payload)).data.data,
  decidePermit: async (id: string, decision: 'APPROVED' | 'REJECTED', decisionNote: string) =>
    (await apiClient.post<ApiEnvelope<AttendancePermit>>(`/attendance/permits/${id}/decision`, {
      decision,
      decision_note: decisionNote,
    })).data.data,
  cancelPermit: async (id: string, reason?: string) =>
    (await apiClient.post<ApiEnvelope<AttendancePermit>>(`/attendance/permits/${id}/cancel`, { reason })).data.data,
  uploadPermitAttachment: async (file: File) => {
    const fd = new FormData()
    fd.append('file', file)
    return (await apiClient.post<ApiEnvelope<{ url: string }>>('/attendance/permits/uploads/attachment', fd)).data.data.url
  },

  // --------------------------------------------------------------- monthly
  listMonthlySummaries: async (params: Query = {}) =>
    toPaginated((await apiClient.get<ApiEnvelope<MonthlySummary[]>>('/attendance/monthly-summaries', { params })).data),
  generateMonthly: async (period: string, outletId?: number) =>
    (await apiClient.post<ApiEnvelope<{ period: string; processed: number }>>('/attendance/monthly-summaries/generate', { period, outlet_id: outletId })).data.data,
  lockMonthly: async (period: string, lock: boolean, reason: string, outletId?: number) =>
    (await apiClient.post<ApiEnvelope<{ period: string; affected: number; is_locked: boolean }>>('/attendance/monthly-summaries/lock', {
      period,
      lock,
      reason,
      outlet_id: outletId,
    })).data.data,

  // --------------------------------------------------------------- master
  listShifts: async (params: { active_only?: boolean; search?: string } = {}) =>
    (await apiClient.get<ApiEnvelope<Shift[]>>('/attendance/shifts', { params })).data.data ?? [],
  createShift: async (payload: Partial<Shift>) => (await apiClient.post<ApiEnvelope<Shift>>('/attendance/shifts', payload)).data.data,
  updateShift: async (id: number, payload: Partial<Shift>) => (await apiClient.put<ApiEnvelope<Shift>>(`/attendance/shifts/${id}`, payload)).data.data,
  deactivateShift: async (id: number) => { await apiClient.delete(`/attendance/shifts/${id}`) },

  listShiftPatterns: async () => (await apiClient.get<ApiEnvelope<ShiftPattern[]>>('/attendance/shift-patterns')).data.data ?? [],
  createShiftPattern: async (payload: Partial<ShiftPattern>) => (await apiClient.post<ApiEnvelope<ShiftPattern>>('/attendance/shift-patterns', payload)).data.data,
  updateShiftPattern: async (id: number, payload: Partial<ShiftPattern>) => (await apiClient.put<ApiEnvelope<ShiftPattern>>(`/attendance/shift-patterns/${id}`, payload)).data.data,
  deactivateShiftPattern: async (id: number) => { await apiClient.delete(`/attendance/shift-patterns/${id}`) },

  listWorkLocations: async (params: { outlet_id?: number; active_only?: boolean } = {}) =>
    (await apiClient.get<ApiEnvelope<WorkLocation[]>>('/attendance/work-locations', { params })).data.data ?? [],
  createWorkLocation: async (payload: Partial<WorkLocation>) => (await apiClient.post<ApiEnvelope<WorkLocation>>('/attendance/work-locations', payload)).data.data,
  updateWorkLocation: async (id: number, payload: Partial<WorkLocation>) => (await apiClient.put<ApiEnvelope<WorkLocation>>(`/attendance/work-locations/${id}`, payload)).data.data,
  deactivateWorkLocation: async (id: number) => { await apiClient.delete(`/attendance/work-locations/${id}`) },

  listHolidays: async (year?: number) => (await apiClient.get<ApiEnvelope<HolidayCalendar[]>>('/attendance/holidays', { params: { year } })).data.data ?? [],
  createHoliday: async (payload: Partial<HolidayCalendar>) => (await apiClient.post<ApiEnvelope<HolidayCalendar>>('/attendance/holidays', payload)).data.data,
  updateHoliday: async (id: number, payload: Partial<HolidayCalendar>) => (await apiClient.put<ApiEnvelope<HolidayCalendar>>(`/attendance/holidays/${id}`, payload)).data.data,
  deleteHoliday: async (id: number) => { await apiClient.delete(`/attendance/holidays/${id}`) },

  listLeaveTypes: async (params: { active_only?: boolean } = {}) =>
    (await apiClient.get<ApiEnvelope<LeaveType[]>>('/attendance/leave-types', { params })).data.data ?? [],
  createLeaveType: async (payload: Partial<LeaveType>) => (await apiClient.post<ApiEnvelope<LeaveType>>('/attendance/leave-types', payload)).data.data,
  updateLeaveType: async (id: number, payload: Partial<LeaveType>) => (await apiClient.put<ApiEnvelope<LeaveType>>(`/attendance/leave-types/${id}`, payload)).data.data,
  deactivateLeaveType: async (id: number) => { await apiClient.delete(`/attendance/leave-types/${id}`) },

  // --------------------------------------------------------------- audit
  listAuditLogs: async (params: Query = {}) =>
    toPaginated((await apiClient.get<ApiEnvelope<AttendanceAuditLog[]>>('/attendance/audit-logs', { params })).data),
}
