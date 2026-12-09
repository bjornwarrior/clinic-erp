import { apiClient, type ApiEnvelope } from '../../api/client'
import type {
  AuditFilter,
  BatchFilter,
  BatchRow,
  FEFORequestPayload,
  FEFOResult,
  InventoryAuditRow,
  InventoryOptions,
  ItemSearchFilter,
  ManualMovementPayload,
  MovementFilter,
  MovementRow,
  OpeningBalancePayload,
  ReorderPointPayload,
  SearchItem,
  StockFilter,
  StockRow,
} from './types'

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

export const inventoryApi = {
  options: async () => {
    const res = await apiClient.get<ApiEnvelope<InventoryOptions>>('/inventory/options')
    return res.data.data
  },
  listStocks: async (filter: StockFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<StockRow[]>>('/inventory/stocks', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data
  },
  openingBalance: async (payload: OpeningBalancePayload) => {
    const res = await apiClient.post<ApiEnvelope<MovementRow>>('/inventory/stocks/opening-balance', payload)
    return res.data.data
  },
  setReorderPoint: async (stockId: string, payload: ReorderPointPayload) => {
    const res = await apiClient.patch<ApiEnvelope<StockRow>>(`/inventory/stocks/${stockId}/reorder-point`, payload)
    return res.data.data
  },
  searchItems: async (filter: ItemSearchFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<SearchItem[]>>('/inventory/items/search', {
      params: cleanParams({ limit: 20, ...filter }),
    })
    return res.data.data ?? []
  },
  listBatches: async (filter: BatchFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<BatchRow[]>>('/inventory/batches', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data
  },
  setBatchQuarantine: async (batchId: string, payload: { is_active: boolean; reason: string | null }) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/inventory/batches/${batchId}/quarantine`, payload)
    return res.data
  },
  listMovements: async (filter: MovementFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<MovementRow[]>>('/inventory/movements', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data
  },
  createMovement: async (payload: ManualMovementPayload) => {
    const res = await apiClient.post<ApiEnvelope<MovementRow>>('/inventory/movements', payload)
    return res.data.data
  },
  previewFEFO: async (payload: FEFORequestPayload) => {
    const res = await apiClient.post<ApiEnvelope<FEFOResult>>('/inventory/fefo/preview', payload)
    return res.data.data
  },
  listAuditLogs: async (filter: AuditFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<InventoryAuditRow[]>>('/inventory/audit-logs', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data
  },
}
