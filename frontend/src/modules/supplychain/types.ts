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
  | 'STOCK_WRITE_OFF'
  | 'WASTE_MANIFEST'
  | 'STOCK_OPNAME'

export type LineageRelationType = 'PROCUREMENT' | 'INTERNAL_TRANSFER' | 'BILLING' | 'WASTE_OR_RETURN'

export type LineageStatusTone = 'success' | 'warning' | 'danger' | 'info' | 'neutral' | 'primary' | 'orange'

export type LineageStageKey =
  | 'STAGE_1_ITEM_REQUEST'
  | 'STAGE_2_INTERNAL_TRANSIT'
  | 'STAGE_3_PURCHASE_REQUEST'
  | 'STAGE_4_PURCHASE_ORDER'
  | 'STAGE_5_DELIVERY_AND_RECEIPT'
  | 'STAGE_6_BILLING_AND_DEBIT_NOTE'
  | 'STAGE_7_POST_GRN_DISTRIBUTION'
  | 'STAGE_8_WASTE_AND_WRITE_OFF'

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
  from_id: string
  to_id: string
  relation_type: LineageRelationType
  relation_label: string
}

export interface LineageTimelineEvent {
  document_type: LineageDocumentType
  document_number: string
  status: string
  occurred_at: string
  description: string
}

export interface LineageFocalNode {
  document_type: LineageDocumentType
  document_type_label: string
  document_id: string
  document_number: string
  status: string
  status_label: string
  status_tone: LineageStatusTone
  counterparty_name: string
  outlet_name: string
  document_date: string | null
  total_amount: string
}

export interface LineageSummary {
  connected_documents_count: number
  connected_breakdown_label: string
  three_way_match_status: 'MATCHED' | 'DISCREPANCY' | 'PENDING'
  three_way_match_label: string
  three_way_match_subtitle: string
  match_percentage: number
  total_procurement_amount: string
  billing_status_label: string
  destination_outlets_count: number
  debit_note_total_amount: string
  write_off_total_amount: string
}

export interface LineageThreeWayMatching {
  purchase_order_numbers: string[]
  goods_receipt_numbers: string[]
  vendor_bill_numbers: string[]
}

export interface LineageDocument {
  node_key: string
  document_type: LineageDocumentType
  document_type_label: string
  document_id: string
  document_number: string
  status: string
  status_label: string
  status_tone: LineageStatusTone
  counterparty_name: string
  outlet_name: string
  document_date: string | null
  total_amount: string
  description: string
  badge: string
  is_focal: boolean
  item_count: number
  delivery_sequence: number
  paired_document_id: string
  paired_document_number: string
  pair_group: string
  source_outlet_name: string
  target_outlet_name: string
  related_document: string
}

export interface LineageLane {
  stage_key: LineageStageKey
  title: string
  subtitle: string
  documents: LineageDocument[]
}

export interface PostGRNDestination {
  document_number: string
  outlet_name: string
  quantity: string
}

export interface ThreeWayItem {
  item_code: string
  item_name: string
  item_type_label: string
  unit_code: string
  source_ir_numbers: string[]
  source_pr_numbers: string[]
  po_quantity: string
  po_amount: string
  grn_quantity: string
  grn_amount: string
  grn_delivery_count: number
  bill_quantity: string
  bill_amount: string
  match_status: 'MATCHED' | 'DISCREPANCY' | 'PENDING' | 'UNBILLED'
  match_status_label: string
  debit_note_number: string
  debit_note_amount: string
  post_grn_destinations: PostGRNDestination[]
  device_codes?: string[]
  device_serials?: string[]
}

export interface BranchFulfillmentItem {
  ir_number: string
  outlet_name: string
  item_name: string
  item_code: string
  unit_code: string
  requested_quantity: string
  fulfilled_via_transfer_quantity: string
  fulfilled_via_pr_quantity: string
  delivered_quantity: string
  fulfillment_status_label: string
}

export interface LineageAuditEvent {
  occurred_at: string
  actor_name: string
  document_type: LineageDocumentType
  document_type_label: string
  document_number: string
  action: string
  action_label: string
  summary: string
  status_tone: LineageStatusTone
}

export interface LineageItemMatrices {
  three_way_items: ThreeWayItem[]
  branch_fulfillment_items: BranchFulfillmentItem[]
  audit_events: LineageAuditEvent[]
}

export interface LineageJournalSummary {
  id: string
  journal_number: string
  entry_type: string
  event_type: string
  source_document_type: string | null
  source_document_id: string | null
  source_document_number: string | null
  linked_document_id?: string | null
  total_debit_amount: string | number
  is_reversed: boolean
  status: string
  posting_date: string
}

export interface LineageResult {
  root: LineageNode
  nodes: LineageNode[]
  edges: LineageEdge[]
  timeline: LineageTimelineEvent[]
  focal_node: LineageFocalNode
  summary: LineageSummary
  three_way_matching: LineageThreeWayMatching
  lanes: LineageLane[]
  item_matrices: LineageItemMatrices
  journal_entries?: LineageJournalSummary[]
}

export interface LineageSearchResult {
  document_type: LineageDocumentType
  document_type_label: string
  document_id: string
  document_number: string
  status: string
  status_label: string
  status_tone: LineageStatusTone
  counterparty_name: string
  document_date: string | null
  total_amount: string | number
}
