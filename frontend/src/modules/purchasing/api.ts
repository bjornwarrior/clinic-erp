import { apiClient, type ApiEnvelope } from '../../api/client'
import type {
  AutoDraftDistribution,
  BillingOrderOption,
  CostAllocationResult,
  DecimalValue,
  DebitNoteFilter,
  DebitNotePayload,
  DebitNoteRow,
  DestroyOnSiteInput,
  DestroyOnSiteResult,
  GoodsReceiptFilter,
  GoodsReceiptPayload,
  GoodsReceiptRow,
  PurchaseOrderFilter,
  PurchaseOrderPayload,
  PurchaseOrderRow,
  PurchaseRequestFilter,
  PurchaseRequestPayload,
  PurchaseRequestRow,
  PurchasingAuditFilter,
  PurchasingAuditRow,
  PurchasingOptions,
  ReturnableBillOption,
  ReturnableGoodsReceiptOption,
  VendorBillFilter,
  VendorDiscountOptions,
  VendorDiscountRuleFilter,
  VendorDiscountRuleInput,
  VendorDiscountRuleRow,
  VendorBillPayload,
  VendorBillPaymentInput,
  VendorBillPaymentRow,
  VendorBillRow,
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

export const purchasingApi = {
  options: async () => {
    const res = await apiClient.get<ApiEnvelope<PurchasingOptions>>('/purchasing/options')
    return res.data.data
  },

  // --- Purchase Requests ---------------------------------------------------
  listRequests: async (filter: PurchaseRequestFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<PurchaseRequestRow[]>>('/purchasing/requests', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data
  },
  getRequest: async (id: string) => {
    const res = await apiClient.get<ApiEnvelope<PurchaseRequestRow>>(`/purchasing/requests/${id}`)
    return res.data.data
  },
  approvedRequests: async (outletId?: number | null) => {
    const res = await apiClient.get<ApiEnvelope<PurchaseRequestRow[]>>('/purchasing/requests/approved', {
      params: cleanParams({ outlet_id: outletId ?? '' }),
    })
    return res.data.data ?? []
  },
  createRequest: async (payload: PurchaseRequestPayload) => {
    const res = await apiClient.post<ApiEnvelope<{ id: string }>>('/purchasing/requests', payload)
    return res.data.data
  },
  updateRequest: async (id: string, payload: PurchaseRequestPayload) => {
    const res = await apiClient.put<ApiEnvelope<null>>(`/purchasing/requests/${id}`, payload)
    return res.data
  },
  submitRequest: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/requests/${id}/submit`)
    return res.data
  },
  approveRequestLevel1: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/requests/${id}/approve-level-1`)
    return res.data
  },
  approveRequestLevel2: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/requests/${id}/approve-level-2`)
    return res.data
  },
  rejectRequest: async (id: string, reason: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/requests/${id}/reject`, { reason })
    return res.data
  },
  cancelRequest: async (id: string, reason?: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/requests/${id}/cancel`, { reason: reason ?? null })
    return res.data
  },

  // --- Purchase Orders -----------------------------------------------------
  listOrders: async (filter: PurchaseOrderFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<PurchaseOrderRow[]>>('/purchasing/orders', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data
  },
  getOrder: async (id: string) => {
    const res = await apiClient.get<ApiEnvelope<PurchaseOrderRow>>(`/purchasing/orders/${id}`)
    return res.data.data
  },
  availableOrders: async (outletId?: number | null, query = '', limit = 15) => {
    const res = await apiClient.get<ApiEnvelope<PurchaseOrderRow[]>>('/purchasing/orders/available', {
      params: cleanParams({ outlet_id: outletId ?? '', q: query, limit }),
    })
    return res.data.data ?? []
  },
  createOrder: async (payload: PurchaseOrderPayload) => {
    const res = await apiClient.post<ApiEnvelope<{ id: string }>>('/purchasing/orders', payload)
    return res.data.data
  },
  updateOrder: async (id: string, payload: PurchaseOrderPayload) => {
    const res = await apiClient.put<ApiEnvelope<null>>(`/purchasing/orders/${id}`, payload)
    return res.data
  },
  submitOrder: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/orders/${id}/submit`)
    return res.data
  },
  approveOrder: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/orders/${id}/approve`)
    return res.data
  },
  cancelOrder: async (id: string, reason?: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/orders/${id}/cancel`, { reason: reason ?? null })
    return res.data
  },
  closeOrder: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/orders/${id}/close`)
    return res.data
  },

  // --- Goods Receipts ------------------------------------------------------
  listReceipts: async (filter: GoodsReceiptFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<GoodsReceiptRow[]>>('/purchasing/receipts', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data
  },
  getReceipt: async (id: string) => {
    const res = await apiClient.get<ApiEnvelope<GoodsReceiptRow>>(`/purchasing/receipts/${id}`)
    return res.data.data
  },
  previewAllocation: async (payload: GoodsReceiptPayload) => {
    const res = await apiClient.post<ApiEnvelope<CostAllocationResult>>('/purchasing/receipts/preview-allocation', payload)
    return res.data.data
  },
  createReceipt: async (payload: GoodsReceiptPayload) => {
    const res = await apiClient.post<ApiEnvelope<{ id: string }>>('/purchasing/receipts', payload)
    return res.data.data
  },
  postReceipt: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/receipts/${id}/post`)
    return res.data
  },
  cancelReceipt: async (id: string, reason?: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/receipts/${id}/cancel`, { reason: reason ?? null })
    return res.data
  },
  destroyOnSite: async (id: string, payload: DestroyOnSiteInput) => {
    const res = await apiClient.post<ApiEnvelope<DestroyOnSiteResult>>(`/purchasing/receipts/${id}/destroy-on-site`, payload)
    return res.data.data
  },

  // --- Vendor Bills & Three-Way Matching ----------------------------------
  listBills: async (filter: VendorBillFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<VendorBillRow[]>>('/purchasing/bills', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data
  },
  getBill: async (id: string) => {
    const res = await apiClient.get<ApiEnvelope<VendorBillRow>>(`/purchasing/bills/${id}`)
    return res.data.data
  },
  billingOptions: async (outletId?: number | null, query = '', limit = 15) => {
    const res = await apiClient.get<ApiEnvelope<BillingOrderOption[]>>('/purchasing/bills/options', {
      params: cleanParams({ outlet_id: outletId ?? '', q: query, limit }),
    })
    return res.data.data ?? []
  },
  searchBillsForReturn: async (params: { q?: string; vendor_id?: number | null; goods_receipt_id?: string | null; limit?: number } = {}) => {
    const res = await apiClient.get<ApiEnvelope<ReturnableBillOption[]>>('/purchasing/bills/search-for-return', {
      params: cleanParams({ q: params.q ?? '', vendor_id: params.vendor_id ?? '', goods_receipt_id: params.goods_receipt_id ?? '', limit: params.limit ?? 15 }),
    })
    return res.data.data ?? []
  },
  returnableReceipts: async (outletId?: number | null, query = '', limit = 15) => {
    const res = await apiClient.get<ApiEnvelope<ReturnableGoodsReceiptOption[]>>('/purchasing/receipts/returnable', {
      params: cleanParams({ outlet_id: outletId ?? '', q: query, limit }),
    })
    return res.data.data ?? []
  },
  createBill: async (payload: VendorBillPayload) => {
    const res = await apiClient.post<ApiEnvelope<{ id: string }>>('/purchasing/bills', payload)
    return res.data.data
  },
  cancelBill: async (id: string, reason: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/bills/${id}/cancel`, {
      reason,
      void_reason: reason,
    })
    return res.data
  },
  rematchBill: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/bills/${id}/rematch`)
    return res.data
  },
  forceApproveBill: async (id: string, discrepancyNotes: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/bills/${id}/force-approve`, {
      discrepancy_notes: discrepancyNotes,
    })
    return res.data
  },
  listBillPayments: async (billId: string) => {
    const res = await apiClient.get<ApiEnvelope<VendorBillPaymentRow[]>>(`/purchasing/bills/${billId}/payments`)
    return res.data.data ?? []
  },
  createBillPayment: async (billId: string, payload: VendorBillPaymentInput) => {
    const res = await apiClient.post<ApiEnvelope<VendorBillPaymentRow>>(`/purchasing/bills/${billId}/payments`, payload)
    return res.data.data
  },
  voidBillPayment: async (billId: string, paymentId: string, reason: string) => {
    const res = await apiClient.post<ApiEnvelope<VendorBillPaymentRow>>(`/purchasing/bills/${billId}/payments/${paymentId}/void`, {
      void_reason: reason,
      reason,
    })
    return res.data.data
  },

  // --- Debit Notes / Purchase Returns -------------------------------------
  listReturns: async (filter: DebitNoteFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<DebitNoteRow[]>>('/purchasing/returns', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data
  },
  getReturn: async (id: string) => {
    const res = await apiClient.get<ApiEnvelope<DebitNoteRow>>(`/purchasing/returns/${id}`)
    return res.data.data
  },
  createReturn: async (payload: DebitNotePayload) => {
    const res = await apiClient.post<ApiEnvelope<{ id: string }>>('/purchasing/returns', payload)
    return res.data.data
  },
  issueReturn: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/returns/${id}/issue`)
    return res.data
  },
  acceptReturn: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/returns/${id}/accept`)
    return res.data
  },
  disputeReturn: async (id: string, reason: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/returns/${id}/dispute`, { reason })
    return res.data
  },
  rejectReturn: async (id: string, reason: string) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/returns/${id}/reject`, { reason })
    return res.data
  },

  // --- Sprint 3.3: Aturan Diskon Vendor ------------------------------------
  discountOptions: async () => {
    const res = await apiClient.get<ApiEnvelope<VendorDiscountOptions>>('/purchasing/discounts/options')
    return res.data.data
  },
  listDiscounts: async (filter: VendorDiscountRuleFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<VendorDiscountRuleRow[]>>('/purchasing/discounts', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data
  },
  getDiscount: async (id: string) => {
    const res = await apiClient.get<ApiEnvelope<VendorDiscountRuleRow>>(`/purchasing/discounts/${id}`)
    return res.data.data
  },
  createDiscount: async (payload: VendorDiscountRuleInput) => {
    const res = await apiClient.post<ApiEnvelope<{ id: string }>>('/purchasing/discounts', payload)
    return res.data.data
  },
  updateDiscount: async (id: string, payload: VendorDiscountRuleInput) => {
    const res = await apiClient.put<ApiEnvelope<null>>(`/purchasing/discounts/${id}`, payload)
    return res.data
  },
  toggleDiscount: async (id: string, isActive: boolean) => {
    const res = await apiClient.post<ApiEnvelope<null>>(`/purchasing/discounts/${id}/toggle`, { is_active: isActive })
    return res.data
  },

  // --- Distribusi Alokasi Otomatis FIFO ------------------------------------
  getAutoDraftDistribution: async (purchaseOrderId: string) => {
    const res = await apiClient.get<ApiEnvelope<AutoDraftDistribution>>(
      `/purchasing/orders/${purchaseOrderId}/auto-draft-distribution`,
    )
    return res.data.data
  },
  reprioritizeAutoDraftDistribution: async (purchaseOrderId: string, transferIds: string[]) => {
    const res = await apiClient.post<ApiEnvelope<AutoDraftDistribution>>(
      `/purchasing/orders/${purchaseOrderId}/auto-draft-distribution/reprioritize`,
      { transfer_ids: transferIds },
    )
    return res.data.data
  },

  // --- Audit Pengadaan -----------------------------------------------------
  listAuditLogs: async (filter: PurchasingAuditFilter = {}) => {
    const res = await apiClient.get<ApiEnvelope<PurchasingAuditRow[]>>('/purchasing/audit-logs', {
      params: cleanParams({ page: 1, limit: 20, ...filter }),
    })
    return res.data
  },
}

export function decimalNumber(value: DecimalValue | null | undefined): number {
  if (value === null || value === undefined) return 0
  const parsed = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(parsed) ? parsed : 0
}
