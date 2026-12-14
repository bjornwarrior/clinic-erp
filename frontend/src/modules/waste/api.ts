import { apiClient, type ApiEnvelope } from '../../api/client'
import type {
  BatchOption,
  ClinicalWasteLogFilter,
  ClinicalWasteLogInput,
  ClinicalWasteLogRow,
  ClinicalWasteLogSummary,
  EmptyContainerItemOption,
  EmptyContainerReconciliationFilter,
  EmptyContainerReconciliationInput,
  EmptyContainerReconciliationRow,
  EmptyContainerReconciliationSummary,
  ExpectedConsumption,
  PageResult,
  StockWriteOffFilter,
  StockWriteOffInput,
  StockWriteOffRow,
  StockWriteOffSummary,
  WasteAuditFilter,
  WasteAuditRow,
  WasteCategory,
  WasteManifestFilter,
  WasteManifestHandoverInput,
  WasteManifestInput,
  WasteManifestRow,
  WasteManifestSummary,
  WasteManifestCertifyInput,
  WasteOptions,
} from './types'

const PAGE_SIZE = 20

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

export const wasteApi = {
  options: async () => {
    const res = await apiClient.get<ApiEnvelope<WasteOptions>>('/waste/options')
    return res.data.data
  },
  categories: async () => {
    const res = await apiClient.get<ApiEnvelope<WasteCategory[]>>('/waste/categories')
    return res.data.data ?? []
  },

  // --- Pemusnahan stok ------------------------------------------------------
  listWriteOffs: async (filter: StockWriteOffFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<PageResult<StockWriteOffRow, StockWriteOffSummary>>>('/waste/write-offs', {
      params: cleanParams({ page: 1, limit: PAGE_SIZE, ...filter }),
    })
    return res.data.data
  },
  getWriteOff: async (id: string) => {
    const res = await apiClient.get<ApiEnvelope<StockWriteOffRow>>(`/waste/write-offs/${id}`)
    return res.data.data
  },
  searchBatches: async (outletId: number, query: string, limit = 15) => {
    const res = await apiClient.get<ApiEnvelope<BatchOption[]>>('/waste/write-offs/batches', {
      params: cleanParams({ outlet_id: outletId, q: query, limit }),
    })
    return res.data.data ?? []
  },
  createWriteOff: async (payload: StockWriteOffInput) => {
    const res = await apiClient.post<ApiEnvelope<{ id: string }>>('/waste/write-offs', payload)
    return res.data.data
  },
  updateWriteOff: async (id: string, payload: StockWriteOffInput) => {
    const res = await apiClient.put<ApiEnvelope<null>>(`/waste/write-offs/${id}`, payload)
    return res.data
  },
  submitWriteOff: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/waste/write-offs/${id}/submit`)
    return res.data
  },
  approveWriteOff: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/waste/write-offs/${id}/approve`)
    return res.data
  },
  rejectWriteOff: async (id: string, reason: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/waste/write-offs/${id}/reject`, { reason })
    return res.data
  },
  cancelWriteOff: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/waste/write-offs/${id}/cancel`)
    return res.data
  },

  // --- Buku TPS limbah ------------------------------------------------------
  listClinicalLogs: async (filter: ClinicalWasteLogFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<PageResult<ClinicalWasteLogRow, ClinicalWasteLogSummary>>>(
      '/waste/clinical-logs',
      { params: cleanParams({ page: 1, limit: PAGE_SIZE, ...filter }) },
    )
    return res.data.data
  },
  createClinicalLog: async (payload: ClinicalWasteLogInput) => {
    const res = await apiClient.post<ApiEnvelope<{ id: string }>>('/waste/clinical-logs', payload)
    return res.data.data
  },
  updateClinicalLog: async (id: string, payload: ClinicalWasteLogInput) => {
    const res = await apiClient.put<ApiEnvelope<null>>(`/waste/clinical-logs/${id}`, payload)
    return res.data
  },
  deleteClinicalLog: async (id: string) => {
    const res = await apiClient.delete<ApiEnvelope<null>>(`/waste/clinical-logs/${id}`)
    return res.data
  },
  availableLogs: async (outletId: number) => {
    const res = await apiClient.get<ApiEnvelope<ClinicalWasteLogRow[]>>('/waste/manifests/available-logs', {
      params: cleanParams({ outlet_id: outletId }),
    })
    return res.data.data ?? []
  },

  // --- Manifest B3 ----------------------------------------------------------
  listManifests: async (filter: WasteManifestFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<PageResult<WasteManifestRow, WasteManifestSummary>>>('/waste/manifests', {
      params: cleanParams({ page: 1, limit: PAGE_SIZE, ...filter }),
    })
    return res.data.data
  },
  getManifest: async (id: string) => {
    const res = await apiClient.get<ApiEnvelope<WasteManifestRow>>(`/waste/manifests/${id}`)
    return res.data.data
  },
  createManifest: async (payload: WasteManifestInput) => {
    const res = await apiClient.post<ApiEnvelope<{ id: string }>>('/waste/manifests', payload)
    return res.data.data
  },
  handoverManifest: async (id: string, payload: WasteManifestHandoverInput) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/waste/manifests/${id}/handover`, payload)
    return res.data
  },
  certifyManifest: async (id: string, payload: WasteManifestCertifyInput) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/waste/manifests/${id}/certify`, payload)
    return res.data
  },
  cancelManifest: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/waste/manifests/${id}/cancel`)
    return res.data
  },

  // --- Rekonsiliasi vial bekas ----------------------------------------------
  listReconciliations: async (filter: EmptyContainerReconciliationFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<PageResult<EmptyContainerReconciliationRow, EmptyContainerReconciliationSummary>>>(
      '/waste/reconciliations',
      { params: cleanParams({ page: 1, limit: PAGE_SIZE, ...filter }) },
    )
    return res.data.data
  },
  vialItems: async () => {
    const res = await apiClient.get<ApiEnvelope<EmptyContainerItemOption[]>>('/waste/reconciliations/items')
    return res.data.data ?? []
  },
  expectedConsumption: async (params: {
    outlet_id?: number | ''
    item_type: string
    product_id?: number | null
    ingredient_id?: number | null
    period_start_date: string
    period_end_date: string
  }) => {
    const res = await apiClient.get<ApiEnvelope<ExpectedConsumption>>('/waste/reconciliations/expected-consumption', {
      params: cleanParams(params),
    })
    return res.data.data
  },
  createReconciliation: async (payload: EmptyContainerReconciliationInput) => {
    const res = await apiClient.post<ApiEnvelope<{ id: string }>>('/waste/reconciliations', payload)
    return res.data.data
  },

  // --- Audit limbah ---------------------------------------------------------
  listAuditLogs: async (filter: WasteAuditFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<PageResult<WasteAuditRow, unknown>>>('/waste/audit-logs', {
      params: cleanParams({ page: 1, limit: PAGE_SIZE, ...filter }),
    })
    return res.data.data
  },
}
