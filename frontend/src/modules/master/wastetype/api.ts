import { apiClient, type ApiEnvelope } from '../../../api/client'
import type {
  CreateWasteContainerTypePayload,
  CreateWasteTypePayload,
  ListWasteContainerTypeFilter,
  ListWasteTypeFilter,
  UpdateWasteContainerTypePayload,
  UpdateWasteTypePayload,
  WasteContainerType,
  WasteType,
} from './types'

const BASE = '/master/waste-types'
const CONTAINER_BASE = '/master/waste-container-types'

function cleanCommonParams(params: {
  search?: string
  page?: number
  limit?: number
  sort_by?: string
  sort_order?: string
  is_active?: boolean | ''
}): Record<string, string | number | boolean> {
  const clean: Record<string, string | number | boolean> = {
    page: params.page ?? 1,
    limit: params.limit ?? 10,
  }
  if (params.search?.trim()) clean.search = params.search.trim()
  if (params.sort_by) clean.sort_by = params.sort_by
  if (params.sort_order) clean.sort_order = params.sort_order
  if (params.is_active === true || params.is_active === false) clean.is_active = params.is_active
  return clean
}

function cleanParams(params: ListWasteTypeFilter): Record<string, string | number | boolean> {
  const clean = cleanCommonParams(params)
  if (params.hazard_classification?.trim()) clean.hazard_classification = params.hazard_classification.trim()
  return clean
}

function cleanContainerParams(params: ListWasteContainerTypeFilter): Record<string, string | number | boolean> {
  return cleanCommonParams(params)
}

export const wastetypeApi = {
  list: async (params: ListWasteTypeFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<WasteType[]>>(BASE, { params: cleanParams(params) })
    return res.data
  },
  getById: async (id: number) => {
    const res = await apiClient.get<ApiEnvelope<WasteType>>(BASE + '/' + id)
    return res.data.data
  },
  create: async (payload: CreateWasteTypePayload) => {
    const res = await apiClient.post<ApiEnvelope<WasteType>>(BASE, payload)
    return res.data.data
  },
  update: async (id: number, payload: UpdateWasteTypePayload) => {
    const res = await apiClient.put<ApiEnvelope<WasteType>>(BASE + '/' + id, payload)
    return res.data.data
  },
  delete: async (id: number) => {
    const res = await apiClient.delete<ApiEnvelope<null>>(BASE + '/' + id)
    return res.data
  },
}

export const wasteContainerTypeApi = {
  list: async (params: ListWasteContainerTypeFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<WasteContainerType[]>>(CONTAINER_BASE, { params: cleanContainerParams(params) })
    return res.data
  },
  getById: async (id: number) => {
    const res = await apiClient.get<ApiEnvelope<WasteContainerType>>(CONTAINER_BASE + '/' + id)
    return res.data.data
  },
  create: async (payload: CreateWasteContainerTypePayload) => {
    const res = await apiClient.post<ApiEnvelope<WasteContainerType>>(CONTAINER_BASE, payload)
    return res.data.data
  },
  update: async (id: number, payload: UpdateWasteContainerTypePayload) => {
    const res = await apiClient.put<ApiEnvelope<WasteContainerType>>(CONTAINER_BASE + '/' + id, payload)
    return res.data.data
  },
  delete: async (id: number) => {
    const res = await apiClient.delete<ApiEnvelope<null>>(CONTAINER_BASE + '/' + id)
    return res.data
  },
}
