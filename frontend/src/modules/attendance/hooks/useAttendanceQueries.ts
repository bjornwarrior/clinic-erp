import { useEffect, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { attendanceApi } from '../services/attendanceApi'

/** Debounces a search box before it is sent to the server-side filters. */
export function useDebouncedValue<T>(value: T, delayMs = 350): T {
  const [debounced, setDebounced] = useState(value)
  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(value), delayMs)
    return () => window.clearTimeout(timer)
  }, [value, delayMs])
  return debounced
}

export function useAttendanceOptions(outletId?: number) {
  return useQuery({
    queryKey: ['attendance-options', outletId],
    queryFn: () => attendanceApi.options({ outlet_id: outletId }),
    staleTime: 60_000,
  })
}

export function useClockToday() {
  return useQuery({
    queryKey: ['attendance-clock-today'],
    queryFn: attendanceApi.clockToday,
    refetchInterval: 60_000,
  })
}

export function useDailySummaries(params: Record<string, string | number | boolean | undefined>) {
  return useQuery({
    queryKey: ['attendance-daily', params],
    queryFn: () => attendanceApi.listDailySummaries(params),
  })
}

export function useAttendanceLogs(params: Record<string, string | number | boolean | undefined>) {
  return useQuery({
    queryKey: ['attendance-logs', params],
    queryFn: () => attendanceApi.listLogs(params),
  })
}

export function useWorkSchedules(params: Record<string, string | number | boolean | undefined>) {
  return useQuery({
    queryKey: ['attendance-schedules', params],
    queryFn: () => attendanceApi.listSchedules(params),
  })
}

export function useCorrections(params: Record<string, string | number | boolean | undefined>) {
  return useQuery({
    queryKey: ['attendance-corrections', params],
    queryFn: () => attendanceApi.listCorrections(params),
  })
}

export function useLeaveBalances(params: Record<string, string | number | boolean | undefined>) {
  return useQuery({
    queryKey: ['attendance-leave-balances', params],
    queryFn: () => attendanceApi.listLeaveBalances(params),
  })
}

export function useLeaveRequests(params: Record<string, string | number | boolean | undefined>) {
  return useQuery({
    queryKey: ['attendance-leave-requests', params],
    queryFn: () => attendanceApi.listLeaveRequests(params),
  })
}

export function usePermits(params: Record<string, string | number | boolean | undefined>) {
  return useQuery({
    queryKey: ['attendance-permits', params],
    queryFn: () => attendanceApi.listPermits(params),
  })
}

export function useMonthlySummaries(params: Record<string, string | number | boolean | undefined>) {
  return useQuery({
    queryKey: ['attendance-monthly', params],
    queryFn: () => attendanceApi.listMonthlySummaries(params),
  })
}

export function useAttendanceAuditLogs(params: Record<string, string | number | boolean | undefined>) {
  return useQuery({
    queryKey: ['attendance-audit', params],
    queryFn: () => attendanceApi.listAuditLogs(params),
  })
}

export function useShifts(activeOnly = false) {
  return useQuery({
    queryKey: ['attendance-shifts', activeOnly],
    queryFn: () => attendanceApi.listShifts({ active_only: activeOnly }),
  })
}

export function useShiftPatterns() {
  return useQuery({ queryKey: ['attendance-shift-patterns'], queryFn: attendanceApi.listShiftPatterns })
}

export function useWorkLocations(outletId?: number) {
  return useQuery({
    queryKey: ['attendance-work-locations', outletId],
    queryFn: () => attendanceApi.listWorkLocations({ outlet_id: outletId }),
  })
}

export function useHolidays(year: number) {
  return useQuery({ queryKey: ['attendance-holidays', year], queryFn: () => attendanceApi.listHolidays(year) })
}

export function useLeaveTypes() {
  return useQuery({ queryKey: ['attendance-leave-types'], queryFn: () => attendanceApi.listLeaveTypes() })
}
