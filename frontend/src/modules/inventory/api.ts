import { apiClient, type ApiEnvelope } from '../../api/client'
import type {
  AdjustmentCreatePayload,
  AdjustmentFilter,
  AdjustmentRow,
  AuditFilter,
  BatchFilter,
  BatchRow,
  CostAdjustmentPayload,
  CostAdjustmentFilter,
  CostAdjustmentPage,
  CourierOption,
  FEFORequestPayload,
  FEFOResult,
  InventoryAuditRow,
  InventoryOptions,
  ItemRequestFilter,
  ItemRequestOptions,
  ItemRequestPayload,
  ItemRequestRow,
  ItemSearchFilter,
  FulfillPayload,
  TriageFilter,
  TriageLineRow,
  TriageDeviceUnit,
  TriageSummary,
  ManualMovementPayload,
  MovementFilter,
  MovementRow,
  OpeningBalancePayload,
  ReorderPointPayload,
  ReservationCreatePayload,
  ReservationFilter,
  ReservationRow,
  SearchItem,
  SerialNumberCreatePayload,
  SerialNumberFilter,
  SerialNumberRow,
  SerialNumberUpdatePayload,
  StockCountCreatePayload,
  StockCountFilter,
  StockCountRow,
  StockCountUpdatePayload,
  StockFilter,
  StockRow,
  TransferCreatePayload,
  TransferFilter,
  TransferReceivePayload,
  TransferRow,
  TransferShipPayload,
  ValuationFilter,
  ValuationReport,
  BulkTriagePurchaseRequestPayload,
  BulkTriageResult,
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

  // --- Sprint 3.2: Reservasi stok (Real ATP) -------------------------------
  listReservations: async (filter: ReservationFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<ReservationRow[]>>('/inventory/reservations', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data
  },
  createReservation: async (payload: ReservationCreatePayload) => {
    const res = await apiClient.post<ApiEnvelope<ReservationRow>>('/inventory/reservations', payload)
    return res.data.data
  },
  releaseReservation: async (id: string, reason: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/inventory/reservations/${id}/release`, { reason })
    return res.data
  },

  // --- Sprint 3.2: Transfer antar-cabang ------------------------------------
  listTransfers: async (filter: TransferFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<TransferRow[]>>('/inventory/transfers', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data
  },
  getTransfer: async (id: string) => {
    const res = await apiClient.get<ApiEnvelope<TransferRow>>(`/inventory/transfers/${id}`)
    return res.data.data
  },
  createTransfer: async (payload: TransferCreatePayload) => {
    const res = await apiClient.post<ApiEnvelope<TransferRow>>('/inventory/transfers', payload)
    return res.data.data
  },
  approveTransfer: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<TransferRow>>(`/inventory/transfers/${id}/approve`)
    return res.data.data
  },
  shipTransfer: async (id: string, payload: TransferShipPayload) => {
    const res = await apiClient.post<ApiEnvelope<TransferRow>>(`/inventory/transfers/${id}/ship`, payload)
    return res.data.data
  },
  receiveTransfer: async (id: string, payload: TransferReceivePayload) => {
    const res = await apiClient.post<ApiEnvelope<TransferRow>>(`/inventory/transfers/${id}/receive`, payload)
    return res.data.data
  },
  cancelTransfer: async (id: string, reason: string) => {
    const res = await apiClient.post<ApiEnvelope<TransferRow>>(`/inventory/transfers/${id}/cancel`, { reason })
    return res.data.data
  },
  listCouriers: async () => {
    const res = await apiClient.get<ApiEnvelope<CourierOption[]>>('/inventory/couriers')
    return res.data.data ?? []
  },

  // --- Sprint 3.2: Stock opname & penyesuaian ------------------------------
  listStockCounts: async (filter: StockCountFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<StockCountRow[]>>('/inventory/opname', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data
  },
  getStockCount: async (id: string) => {
    const res = await apiClient.get<ApiEnvelope<StockCountRow>>(`/inventory/opname/${id}`)
    return res.data.data
  },
  createStockCount: async (payload: StockCountCreatePayload) => {
    const res = await apiClient.post<ApiEnvelope<StockCountRow>>('/inventory/opname', payload)
    return res.data.data
  },
  updateStockCountItems: async (id: string, payload: StockCountUpdatePayload) => {
    const res = await apiClient.put<ApiEnvelope<StockCountRow>>(`/inventory/opname/${id}/items`, payload)
    return res.data.data
  },
  submitStockCount: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<StockCountRow>>(`/inventory/opname/${id}/submit`)
    return res.data.data
  },
  listAdjustments: async (filter: AdjustmentFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<AdjustmentRow[]>>('/inventory/adjustments', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data
  },
  getAdjustment: async (id: string) => {
    const res = await apiClient.get<ApiEnvelope<AdjustmentRow>>(`/inventory/adjustments/${id}`)
    return res.data.data
  },
  createAdjustment: async (payload: AdjustmentCreatePayload) => {
    const res = await apiClient.post<ApiEnvelope<AdjustmentRow>>('/inventory/adjustments', payload)
    return res.data.data
  },
  postAdjustment: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<AdjustmentRow>>(`/inventory/adjustments/${id}/post`)
    return res.data.data
  },

  // --- Sprint 3.2: Valuasi & landed cost -----------------------------------
  getValuation: async (filter: ValuationFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<ValuationReport>>('/inventory/valuation', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data.data
  },
  listCostAdjustments: async (filter: CostAdjustmentFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<CostAdjustmentPage>>('/inventory/cost-adjustments', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data.data
  },
  createCostAdjustment: async (payload: CostAdjustmentPayload) => {
    const res = await apiClient.post<ApiEnvelope<{ id: string }>>('/inventory/cost-adjustments', payload)
    return res.data.data
  },

  // --- Sprint 3.2: Nomor seri & garansi ------------------------------------
  listSerialNumbers: async (filter: SerialNumberFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<SerialNumberRow[]>>('/inventory/serial-numbers', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data
  },
  createSerialNumber: async (payload: SerialNumberCreatePayload) => {
    const res = await apiClient.post<ApiEnvelope<SerialNumberRow>>('/inventory/serial-numbers', payload)
    return res.data.data
  },
  updateSerialNumber: async (id: string, payload: SerialNumberUpdatePayload) => {
    const res = await apiClient.patch<ApiEnvelope<SerialNumberRow>>(`/inventory/serial-numbers/${id}`, payload)
    return res.data.data
  },

  // --- Sprint 3.3: Permintaan Barang (Item Request) ------------------------
  itemRequestOptions: async () => {
    const res = await apiClient.get<ApiEnvelope<ItemRequestOptions>>('/inventory/item-requests/options')
    return res.data.data
  },
  listItemRequests: async (filter: ItemRequestFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<ItemRequestRow[]>>('/inventory/item-requests', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data
  },
  getItemRequest: async (id: string) => {
    const res = await apiClient.get<ApiEnvelope<ItemRequestRow>>(`/inventory/item-requests/${id}`)
    return res.data.data
  },
  createItemRequest: async (payload: ItemRequestPayload) => {
    const res = await apiClient.post<ApiEnvelope<ItemRequestRow>>('/inventory/item-requests', payload)
    return res.data.data
  },
  submitItemRequest: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/inventory/item-requests/${id}/submit`)
    return res.data
  },
  validateItemRequest: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/inventory/item-requests/${id}/validate`)
    return res.data
  },
  approveItemRequest: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/inventory/item-requests/${id}/approve`)
    return res.data
  },
  rejectItemRequest: async (id: string, reason: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/inventory/item-requests/${id}/reject`, { reason })
    return res.data
  },
  cancelItemRequest: async (id: string, reason?: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/inventory/item-requests/${id}/cancel`, { reason: reason ?? null })
    return res.data
  },
  forwardItemRequest: async (id: string, notes: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/inventory/item-requests/${id}/forward`, { notes })
    return res.data
  },
  fulfillItemRequest: async (id: string, payload: FulfillPayload) => {
    const res = await apiClient.post<ApiEnvelope<ItemRequestRow>>(`/inventory/item-requests/${id}/fulfill`, payload)
    return res.data.data
  },
  listTriageLines: async (filter: TriageFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<TriageLineRow[]>>('/inventory/item-requests/triage', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data
  },
  listTriageDeviceUnits: async (params: { line_id?: string; source_outlet_id?: number | ''; search?: string } = {}) => {
    const query: Record<string, string | number> = {}
    if (params.line_id) query.line_id = params.line_id
    if (params.source_outlet_id !== undefined && params.source_outlet_id !== '') query.source_outlet_id = params.source_outlet_id
    if (params.search) query.search = params.search
    const res = await apiClient.get<ApiEnvelope<TriageDeviceUnit[]>>('/inventory/item-requests/triage/device-units', { params: query })
    return res.data.data
  },
  listConvertibleItemRequestLines: async (filter: TriageFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<TriageLineRow[]>>('/inventory/item-requests/convertible-lines', {
      params: cleanParams({ ...filter }),
    })
    return res.data.data
  },
  bulkTriagePurchaseRequest: async (payload: BulkTriagePurchaseRequestPayload) => {
    const res = await apiClient.post<ApiEnvelope<BulkTriageResult>>('/inventory/item-requests/bulk/purchase-request', payload)
    return res.data.data
  },
  bulkTriageTransfer: async (payload: { line_ids: string[]; source_outlet_id: number | null; notes: string | null; device_ids?: number[] }) => {
    const res = await apiClient.post<ApiEnvelope<BulkTriageResult>>('/inventory/item-requests/bulk/transfer', payload)
    return res.data.data
  },
}

export interface TriagePage {
  items: TriageLineRow[]
  total: number
  page: number
  limit: number
  summary?: TriageSummary
}
