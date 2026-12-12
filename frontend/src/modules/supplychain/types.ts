// Kontrak data modul Alur Dokumen Rantai Pasok (supply chain lineage).

export type LineageDocumentType =
  | 'ITEM_REQUEST'
  | 'PURCHASE_REQUEST'
  | 'PURCHASE_ORDER'
  | 'GOODS_RECEIPT'
  | 'STOCK_TRANSFER'
  | 'SHIPMENT'
  | 'VENDOR_BILL'
  | 'DEBIT_NOTE'

export interface LineageNode {
  key: string
  document_type: LineageDocumentType
  document_id: string
  document_number: string
  status: string
  document_date: string | null
  outlet_name: string
  vendor_name: string
  amount: string
  description: string
  is_root: boolean
}

export interface LineageEdge {
  from_key: string
  to_key: string
  relation: string
}

export interface LineageTimelineEvent {
  document_type: LineageDocumentType
  document_number: string
  status: string
  occurred_at: string
  description: string
}

export interface LineageResult {
  root: LineageNode
  nodes: LineageNode[]
  edges: LineageEdge[]
  timeline: LineageTimelineEvent[]
}

export interface LineageDocumentOption {
  id: string
  number: string
  subtitle: string
  status: string
}
