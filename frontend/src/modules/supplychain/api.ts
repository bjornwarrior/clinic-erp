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
}

export const LINEAGE_STAGE_ORDER: LineageDocumentType[] = [
  'ITEM_REQUEST',
  'PURCHASE_REQUEST',
  'PURCHASE_ORDER',
  'GOODS_RECEIPT',
  'STOCK_TRANSFER',
  'SHIPMENT',
  'VENDOR_BILL',
  'DEBIT_NOTE',
  'STOCK_WRITE_OFF',
  'WASTE_MANIFEST',
]

export interface LineageQuery {
  document_type: LineageDocumentType
  document_id: string
  direction?: 'BOTH' | 'UPSTREAM' | 'DOWNSTREAM'
}

export const supplyChainApi = {
  searchDocuments: async (keyword: string) => {
    const res = await apiClient.get<ApiEnvelope<LineageSearchResult[]>>('/supply-chain/lineage/search', {
      params: { q: keyword, limit: 20 },
    })
    return res.data.data
  },
  lineage: async (query: LineageQuery) => {
    const res = await apiClient.get<ApiEnvelope<LineageResult>>('/supply-chain/lineage', {
      params: {
        document_type: query.document_type,
        document_id: query.document_id,
        direction: query.direction ?? 'BOTH',
      },
    })
    return res.data.data
  },
}
