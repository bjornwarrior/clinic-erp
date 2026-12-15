import { apiClient, type ApiEnvelope } from '../../api/client'
import type { LineageDocumentType, LineageResult, LineageSearchResult } from './types'

export const LINEAGE_DOCUMENT_LABELS: Record<LineageDocumentType, string> = {
  ITEM_REQUEST: 'Permintaan Barang',
  PURCHASE_REQUEST: 'Permintaan Pembelian',
  PURCHASE_ORDER: 'Pesanan Pembelian',
  GOODS_RECEIPT: 'Penerimaan Barang',
  STOCK_TRANSFER: 'Transfer Antar-Cabang',
  SHIPMENT: 'Surat Jalan',
  VENDOR_BILL: 'Faktur Pemasok',
  DEBIT_NOTE: 'Nota Debit',
  STOCK_WRITE_OFF: 'Pemusnahan Stok',
  WASTE_MANIFEST: 'Manifest Pengangkutan B3',
  STOCK_OPNAME: 'Stock Opname',
}

export const LINEAGE_DOCUMENT_PAGES: Record<LineageDocumentType, string> = {
  ITEM_REQUEST: '/inventory/item-requests',
  PURCHASE_REQUEST: '/purchasing/requests',
  PURCHASE_ORDER: '/purchasing/orders',
  GOODS_RECEIPT: '/purchasing/receipts',
  STOCK_TRANSFER: '/inventory/transfers',
  SHIPMENT: '/logistics/shipments',
  VENDOR_BILL: '/purchasing/bills',
  DEBIT_NOTE: '/purchasing/returns',
  STOCK_WRITE_OFF: '/waste/write-offs',
  WASTE_MANIFEST: '/waste/manifests',
  STOCK_OPNAME: '/inventory/opname',
}

export interface LineageQuery {
  document_type: LineageDocumentType
  document_id: string
}

export const supplyChainApi = {
  searchDocuments: async (keyword: string, documentType = 'ALL', limit = 15) => {
    const res = await apiClient.get<ApiEnvelope<LineageSearchResult[]>>('/supply-chain/lineage/search', {
      params: { q: keyword, type: documentType, limit },
    })
    return res.data.data
  },
  lineage: async (query: LineageQuery) => {
    const res = await apiClient.get<ApiEnvelope<LineageResult>>('/supply-chain/lineage', {
      params: {
        type: query.document_type,
        id: query.document_id,
      },
    })
    return res.data.data
  },
}
