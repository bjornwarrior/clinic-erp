import { useEffect, useState } from 'react'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { apiClient, type ApiEnvelope } from '../../../api/client'
import { attendanceApi, hrApi } from '../services/hrApi'

/** Debounces a fast-changing value (for example a search box) before it is used in a query key. */
export function useDebouncedValue<T>(value: T, delayMs = 350): T {
  const [debounced, setDebounced] = useState(value)
  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(value), delayMs)
    return () => window.clearTimeout(timer)
  }, [value, delayMs])
  return debounced
}

export interface SimpleOption {
  id: number | string
  code?: string
  name?: string
  bank_code?: string
  full_name?: string
  employee_number?: string
}

export interface EmployeeListParams {
  search?: string
  outlet_id?: number
  employment_status?: string
  joined_from?: string
  joined_to?: string
  end_date_type?: 'CONTRACT' | 'TERMINATION'
  end_from?: string
  end_to?: string
  page?: number
  limit?: number
}

export function useEmployees(params: EmployeeListParams = {}, options: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: ['hr-employees', params],
    queryFn: () => hrApi.listEmployees(params),
    placeholderData: keepPreviousData,
    enabled: options.enabled ?? true,
  })
}

export type EmployeeSummaryParams = Omit<EmployeeListParams, 'page' | 'limit'>

export function useEmployeeSummary(
  params: EmployeeSummaryParams = {},
  options: { enabled?: boolean } = {},
) {
  const summaryParams: EmployeeSummaryParams = {
    search: params.search,
    outlet_id: params.outlet_id,
    employment_status: params.employment_status,
    joined_from: params.joined_from,
    joined_to: params.joined_to,
    end_date_type: params.end_date_type,
    end_from: params.end_from,
    end_to: params.end_to,
  }

  return useQuery({
    queryKey: ['hr-employee-summary', summaryParams],
    queryFn: () => hrApi.getEmployeeSummary(summaryParams),
    placeholderData: keepPreviousData,
    enabled: options.enabled ?? true,
  })
}

export function useEmployeeProfile(id: string | null) {
  return useQuery({
    queryKey: ['hr-employee-profile', id],
    queryFn: () => hrApi.getEmployeeProfile(id as string),
    enabled: Boolean(id),
  })
}

export function useCompanies() {
  return useQuery({
    queryKey: ['hr-ref-companies'],
    queryFn: async () => (await apiClient.get<ApiEnvelope<SimpleOption[]>>('/master/companies', { params: { limit: 100 } })).data.data ?? [],
    staleTime: 60_000,
  })
}

export function useOutlets() {
  return useQuery({
    queryKey: ['hr-ref-outlets'],
    queryFn: async () => (await apiClient.get<ApiEnvelope<SimpleOption[]>>('/iam/outlets')).data.data ?? [],
    staleTime: 60_000,
  })
}

export function useCurrencies() {
  return useQuery({
    queryKey: ['hr-ref-currencies'],
    queryFn: async () => (await apiClient.get<ApiEnvelope<SimpleOption[]>>('/master/currencies', { params: { limit: 100 } })).data.data ?? [],
    staleTime: 60_000,
  })
}

export function useBanks() {
  return useQuery({
    queryKey: ['hr-ref-banks'],
    queryFn: async () => (await apiClient.get<ApiEnvelope<SimpleOption[]>>('/master/banks', { params: { limit: 100 } })).data.data ?? [],
    staleTime: 60_000,
  })
}

export function useSpecialties() {
  return useQuery({
    queryKey: ['hr-ref-specialties'],
    queryFn: async () => (await apiClient.get<ApiEnvelope<SimpleOption[]>>('/master/practitioner-specialties', { params: { limit: 100 } })).data.data ?? [],
    staleTime: 60_000,
  })
}

export function useJobPositions() {
  return useQuery({ queryKey: ['hr-job-positions'], queryFn: hrApi.listJobPositions })
}

export function useJobLevels() {
  return useQuery({ queryKey: ['hr-job-levels'], queryFn: hrApi.listJobLevels })
}

export function useEmploymentTypes() {
  return useQuery({ queryKey: ['hr-employment-types'], queryFn: hrApi.listEmploymentTypes })
}

export function useSalaryGrades() {
  return useQuery({ queryKey: ['hr-salary-grades'], queryFn: hrApi.listSalaryGrades })
}

export function useAllowanceTypes() {
  return useQuery({ queryKey: ['hr-allowance-types'], queryFn: hrApi.listAllowanceTypes })
}

export function useTerminationReasons() {
  return useQuery({ queryKey: ['hr-termination-reasons'], queryFn: hrApi.listTerminationReasons })
}

export function useMedicalPractitioners(params: { search?: string; status?: string } = {}) {
  return useQuery({
    queryKey: ['hr-medical-practitioners', params],
    queryFn: () => hrApi.listMedicalPractitioners(params),
  })
}

export function useShifts() {
  return useQuery({ queryKey: ['att-shifts'], queryFn: attendanceApi.listShifts })
}

export function useWorkLocations(outletId?: number) {
  return useQuery({
    queryKey: ['att-work-locations', outletId],
    queryFn: () => attendanceApi.listWorkLocations(outletId),
  })
}

export function useWorkSchedules(params: { outlet_id?: number; employee_id?: string; start_date?: string; end_date?: string } = {}) {
  return useQuery({
    queryKey: ['att-work-schedules', params],
    queryFn: () => attendanceApi.listSchedules(params),
  })
}

