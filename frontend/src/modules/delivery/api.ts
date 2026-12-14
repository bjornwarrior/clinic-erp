import { apiClient, type ApiEnvelope } from '../../api/client'
import type {
  AllocationRequest,
  AllocationResult,
  DeliverInput,
  DeliveryAuditFilter,
  DeliveryAuditRow,
  DeliveryOptions,
  DeliveryReferenceDetail,
  DeliveryReferenceOption,
  FreightCostInput,
  ShipmentFilter,
  ShipmentInput,
  ShipmentRow,
  ShipmentSummary,
} from './types'

export interface DeliveryPage<T> {
  items: T[]
  total: number
  page: number
  limit: number
  summary?: ShipmentSummary
}

export interface DeliveryAuditPage {
  items: DeliveryAuditRow[]
  total: number
  page: number
  limit: number
}

function cleanParams(params: Record<string, unknown>): Record<string, string | number | boolean> {
  const clean: Record<string, string | number | boolean> = {}
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === null || value === '') continue
    if (typeof value === 'string' || typeof value === 'number' || typeof value === 'boolean') {
      clean[key] = value
    }
  }
  return clean
}

export const deliveryApi = {
  options: async () => {
    const res = await apiClient.get<ApiEnvelope<DeliveryOptions>>('/delivery/options')
    return res.data.data
  },
  searchReferences: async (scope: string, query: string, limit = 20) => {
    const res = await apiClient.get<ApiEnvelope<DeliveryReferenceOption[]>>('/delivery/references/search', {
      params: cleanParams({ scope, q: query, limit }),
    })
    return res.data.data
  },
  getReferenceDetail: async (referenceType: string, referenceId: string) => {
    const res = await apiClient.get<ApiEnvelope<DeliveryReferenceDetail>>(
      `/delivery/references/${referenceType}/${referenceId}`,
    )
    return res.data.data
  },
  listShipments: async (filter: ShipmentFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<DeliveryPage<ShipmentRow>>>('/delivery/shipments', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data.data
  },
  getShipment: async (id: string) => {
    const res = await apiClient.get<ApiEnvelope<ShipmentRow>>(`/delivery/shipments/${id}`)
    return res.data.data
  },
  createShipment: async (payload: ShipmentInput) => {
    const res = await apiClient.post<ApiEnvelope<{ id: string }>>('/delivery/shipments', payload)
    return res.data.data
  },
  addFreightCost: async (id: string, payload: FreightCostInput) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/delivery/shipments/${id}/freight-costs`, payload)
    return res.data
  },
  manifest: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/delivery/shipments/${id}/manifest`)
    return res.data
  },
  dispatch: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/delivery/shipments/${id}/dispatch`)
    return res.data
  },
  deliver: async (id: string, payload: DeliverInput) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/delivery/shipments/${id}/deliver`, payload)
    return res.data
  },
  cancel: async (id: string, reason?: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/delivery/shipments/${id}/cancel`, { reason: reason ?? null })
    return res.data
  },
  previewAllocation: async (id: string, payload: AllocationRequest) => {
    const res = await apiClient.post<ApiEnvelope<AllocationResult>>(`/delivery/shipments/${id}/preview-allocation`, payload)
    return res.data.data
  },
  applyAllocation: async (id: string, payload: AllocationRequest) => {
    const res = await apiClient.post<ApiEnvelope<AllocationResult>>(`/delivery/shipments/${id}/apply-allocation`, payload)
    return res.data.data
  },
  listAuditLogs: async (filter: DeliveryAuditFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<DeliveryAuditPage>>('/delivery/audit-logs', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data.data
  },
}

export function decimalNumber(value: string | number | null | undefined): number {
  if (value === null || value === undefined) return 0
  const parsed = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(parsed) ? parsed : 0
}
