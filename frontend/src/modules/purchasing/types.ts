// Kontrak data modul Pengadaan & Penerimaan Barang (MVP-1).
// Kolom NUMERIC dikirim backend sebagai string desimal; gunakan helper `toNumber`
// pada format.ts sebelum melakukan aritmetika presentasi.

export type DecimalValue = string | number
export type ItemType = 'PRODUCT' | 'INGREDIENT' | 'DEVICE'

/** Metadata carried by DEVICE procurement lines (null/absent for PRODUCT & INGREDIENT). */
export interface DeviceLineMeta {
  device_type?: string | null
  device_name?: string | null
  device_brand?: string | null
  device_model?: string | null
  reference_device_id?: number | null
  device_serial_numbers?: string[] | null
  created_device_ids?: number[] | null
}

export interface MasterOption {
  id: number
  code: string
  name: string
  subtitle?: string | null
  company_id?: number | null
}

export interface UnitOption {
  id: number
  code: string
  name: string
  symbol: string
}

export interface PurchasingOptions {
  vendors: MasterOption[]
  companies: MasterOption[]
  departments: MasterOption[]
  outlets: MasterOption[]
  couriers: MasterOption[]
  units: UnitOption[]
  payment_methods: MasterOption[]
  banks: MasterOption[]
  payment_gateways: MasterOption[]
  default_department_id?: number | null
  default_company_id?: number | null
  default_outlet_id?: number | null
}

// --- Purchase Request -------------------------------------------------------

export interface PurchaseRequestItem extends DeviceLineMeta {
  id: string
  purchase_request_id: string
  item_type: ItemType
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  unit_id: number
  unit_code: string
  unit_name: string
  quantity_requested: DecimalValue
  quantity_ordered: DecimalValue
  remaining_quantity: DecimalValue
  buyer_company_id: number
  notes: string | null
  created_at: string
}

export interface PurchaseRequestRow {
  id: string
  purchase_request_number: string
  requested_by_user_id: string
  requester_name: string
  requesting_department_id: number
  department_name: string
  destination_outlet_id: number
  outlet_name: string
  buyer_company_id: number
  company_name: string
  purpose: string
  urgency: string
  priority: string
  expected_delivery_date: string | null
  notes: string | null
  status: string
  approval_level_1_by_user_id: string | null
  approval_level_1_by_name: string | null
  approval_level_1_at: string | null
  approval_level_2_by_user_id: string | null
  approval_level_2_by_name: string | null
  approval_level_2_at: string | null
  rejection_reason: string | null
  item_count: number
  total_quantity_requested: DecimalValue
  total_quantity_ordered: DecimalValue
  source_item_request_numbers: string[]
  has_active_po?: boolean
  items?: PurchaseRequestItem[]
  created_at: string
  updated_at: string
}

export interface PurchaseRequestFilter {
  search?: string
  outlet_id?: number | ''
  department_id?: number | ''
  urgency?: string
  status?: string
  date_from?: string
  date_to?: string
  sort_by?: string
  sort_dir?: 'asc' | 'desc'
  page?: number
  limit?: number
}

export interface PurchaseRequestItemPayload extends DeviceLineMeta {
  item_type: ItemType
  product_id: number | null
  ingredient_id: number | null
  unit_id: number
  quantity_requested: number
  buyer_company_id: number
  notes: string | null
}

export interface PurchaseRequestPayload {
  requesting_department_id: number | null
  destination_outlet_id: number | null
  buyer_company_id: number | null
  purpose: string
  urgency: string
  priority: string
  expected_delivery_date: string | null
  notes: string | null
  items: PurchaseRequestItemPayload[]
}

export interface PurchaseRequestSummary {
  total_requests: number
  pending_approval: number
  urgent_requests: number
  ready_for_order: number
}

// --- Purchase Order ---------------------------------------------------------

export interface PurchaseOrderItem extends DeviceLineMeta {
  id: string
  purchase_order_id: string
  purchase_request_item_id: string | null
  item_type: ItemType
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  unit_id: number
  unit_code: string
  unit_name: string
  quantity_ordered: DecimalValue
  unit_price: DecimalValue
  gross_amount: DecimalValue
  discount_amount: DecimalValue
  discount_percent: DecimalValue
  tax_rate: DecimalValue
  tax_amount: DecimalValue
  subtotal_amount: DecimalValue
  line_total: DecimalValue
  quantity_received: DecimalValue
  quantity_accepted: DecimalValue
  quantity_rejected: DecimalValue
  rejected_settled_qty: DecimalValue
  rejected_unsettled_qty: DecimalValue
  remaining_quantity: DecimalValue
  buyer_company_id: number
  weight_gram: DecimalValue
  volume_cubic_centimeter: DecimalValue
  created_at: string
  updated_at: string
}

export interface LinkedDeliveryShipmentItem {
  item_type: string
  product_id: number | null
  ingredient_id: number | null
  unit_id: number
  quantity_shipped: DecimalValue
  quantity_received: DecimalValue
  quantity_damaged: DecimalValue
}

export interface LinkedDeliveryShipment {
  id: string
  shipment_number: string
  status: string
  status_label: string
  courier_id: number
  courier_name: string
  tracking_number: string | null
  delivered_at: string | null
  received_by_name: string | null
  freight_total: DecimalValue
  items: LinkedDeliveryShipmentItem[]
}

export interface PurchaseOrderRow {
  id: string
  purchase_order_number: string
  vendor_id: number
  vendor_name: string
  buyer_company_id: number
  company_name: string
  destination_outlet_id: number
  outlet_name: string
  purchase_request_id: string | null
  purchase_request_numbers: string[] | null
  currency_code: string
  exchange_rate: DecimalValue
  gross_amount: DecimalValue
  subtotal_amount: DecimalValue
  item_discount_amount: DecimalValue
  discount_amount: DecimalValue
  tax_amount: DecimalValue
  total_amount: DecimalValue
  status: string
  status_label?: string
  total_ordered_qty?: DecimalValue
  total_received_qty?: DecimalValue
  total_remaining_qty?: DecimalValue
  shipment_id?: string | null
  has_active_grn?: boolean
  grn_id?: string | null
  grn_number?: string | null
  has_delivery_freight?: boolean
  delivery_freight_total?: DecimalValue
  linked_shipments?: LinkedDeliveryShipment[]
  expected_delivery_date: string | null
  payment_terms: string | null
  notes: string | null
  created_by_user_id: string
  created_by_name: string | null
  approved_by_user_id: string | null
  approved_by_name: string | null
  approved_at: string | null
  submitted_at: string | null
  submitted_by_name: string | null
  cancelled_at: string | null
  rejected_reason: string | null
  item_request_numbers: string[] | null
  order_discount_amount: DecimalValue
  order_discount_percentage: DecimalValue
  early_payment_discount_percentage: DecimalValue
  item_count: number
  total_quantity_ordered: DecimalValue
  total_quantity_received: DecimalValue
  items?: PurchaseOrderItem[]
  receipts?: Array<{
    id: string
    goods_receipt_number: string
    status: string
    received_at: string
  }>
  created_at: string
  updated_at: string
}

export interface PurchaseOrderFilter {
  search?: string
  outlet_id?: number | ''
  vendor_id?: number | ''
  buyer_company_id?: number | ''
  status?: string
  date_from?: string
  date_to?: string
  sort_by?: string
  sort_dir?: 'asc' | 'desc'
  page?: number
  limit?: number
}

export interface PurchaseOrderItemPayload extends DeviceLineMeta {
  purchase_request_item_id: string | null
  item_type: ItemType
  product_id: number | null
  ingredient_id: number | null
  unit_id: number
  quantity_ordered: number
  unit_price: number
  discount_amount: number
  tax_rate: number
  buyer_company_id: number
}

export interface PurchaseOrderPayload {
  vendor_id: number | null
  buyer_company_id: number | null
  destination_outlet_id: number | null
  purchase_request_ids: string[]
  currency_code: string
  exchange_rate: number
  expected_delivery_date: string | null
  payment_terms: string | null
  notes: string | null
  items: PurchaseOrderItemPayload[]
}

export interface PurchaseOrderSummary {
  total_orders: number
  pending_approval: number
  pending_receipt: number
  total_order_value: DecimalValue
}

// --- Goods Receipt ----------------------------------------------------------

export interface GoodsReceiptItem extends DeviceLineMeta {
  id: string
  goods_receipt_id: string
  purchase_order_item_id: string
  item_type: ItemType
  device_units?: DeviceUnitPayload[]
  created_device_ids?: number[]
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  unit_id: number
  unit_code: string
  unit_name: string
  quantity_ordered: DecimalValue
  quantity_received: DecimalValue
  quantity_accepted: DecimalValue
  quantity_rejected: DecimalValue
  rejected_resolved_quantity: DecimalValue
  rejected_remaining_quantity: DecimalValue
  batch_id: string | null
  batch_number: string | null
  expiry_date: string | null
  rejection_reason: string | null
  serial_numbers: string[] | null
  available_batch_quantity?: DecimalValue | null
  conversion_factor: DecimalValue
  base_quantity_accepted: DecimalValue
  weight_gram: DecimalValue
  volume_cubic_centimeter: DecimalValue
  unit_price: DecimalValue
  discount_amount: DecimalValue
  base_unit_cost: DecimalValue
  created_at: string
}

export interface GoodsReceiptRow {
  id: string
  goods_receipt_number: string
  purchase_order_id: string
  purchase_order_number: string
  vendor_id: number
  vendor_name: string
  receiver_company_id: number
  company_name: string
  destination_outlet_id: number
  outlet_name: string
  courier_id: number | null
  courier_name: string | null
  shipping_carrier_name: string | null
  tracking_number: string | null
  shipping_cost: DecimalValue
  shipping_cost_paid_by: string
  cost_allocation_method: string
  received_by_user_id: string
  received_by_name: string | null
  received_at: string
  status: string
  notes: string | null
  item_count: number
  total_accepted: DecimalValue
  total_rejected: DecimalValue
  items?: GoodsReceiptItem[]
  write_offs?: GoodsReceiptWriteOff[]
  registered_devices?: RegisteredDeviceRow[]
  created_at: string
  updated_at: string
}

export interface GoodsReceiptWriteOff {
  id: string
  write_off_number: string
  status: string
  status_label: string
  settlement_scheme: string
  settlement_scheme_label: string
}

export interface RegisteredDeviceRow {
  id: number
  device_code: string
  device_name: string
  device_type: string
  serial_number: string | null
  operational_status: string
  current_outlet_id: number
  current_outlet_name: string
  item_request_id?: string | null
  target_ir_outlet_id: number | null
  target_ir_outlet_name: string | null
}

export interface GoodsReceiptFilter {
  search?: string
  outlet_id?: number | ''
  vendor_id?: number | ''
  courier_id?: number | ''
  cost_allocation_method?: string
  status?: string
  date_from?: string
  date_to?: string
  sort_by?: string
  sort_dir?: 'asc' | 'desc'
  page?: number
  limit?: number
}

export interface DeviceUnitPayload {
  serial_number: string
  warranty_expires_at: string | null
  room_id: number | null
}

export interface GoodsReceiptItemPayload extends DeviceLineMeta {
  purchase_order_item_id: string
  item_type: ItemType
  product_id: number | null
  ingredient_id: number | null
  unit_id: number
  quantity_received: number
  quantity_accepted: number
  quantity_rejected: number
  batch_number: string | null
  expiry_date: string | null
  rejection_reason: string | null
  serial_numbers: string[]
  device_units?: DeviceUnitPayload[]
}

export interface GoodsReceiptPayload {
  purchase_order_id: string
  receiver_company_id: number | null
  destination_outlet_id: number | null
  courier_id: number | null
  shipping_carrier_name: string | null
  tracking_number: string | null
  shipping_cost: number
  shipping_cost_paid_by: string
  cost_allocation_method: string
  notes: string | null
  items: GoodsReceiptItemPayload[]
}

export interface GoodsReceiptSummary {
  total_receipts: number
  draft_receipts: number
  receipts_with_reject: number
  total_shipping_cost: DecimalValue
}

export interface CostAllocationLine {
  item_type: ItemType
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  base_quantity_accepted: DecimalValue
  base_unit_cost: DecimalValue
  weight_gram: DecimalValue
  volume_cubic_centimeter: DecimalValue
  weight: DecimalValue
  portion_percent: DecimalValue
  allocated_amount: DecimalValue
  unit_cost_increase: DecimalValue
  batch_id?: string
}

export interface CostAllocationResult {
  method: string
  shipping_cost: DecimalValue
  total_weight: DecimalValue
  lines: CostAllocationLine[]
}

// --- Audit ------------------------------------------------------------------

export interface PurchasingAuditRow {
  id: number
  entity_type: string
  entity_id: string
  action: string
  actor_user_id: string | null
  actor_name: string | null
  outlet_id: number | null
  outlet_name: string | null
  reason: string | null
  document_number: string | null
  batch_number: string | null
  item_name: string | null
  item_code: string | null
  old_values: Record<string, unknown> | null
  new_values: Record<string, unknown> | null
  created_at: string
}

// --- Vendor Bill & Three-Way Matching ---------------------------------------

export interface VendorBillItemComparison extends DeviceLineMeta {
  item_type: ItemType
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  unit_id: number
  unit_code: string
  unit_name: string
  unit_price: DecimalValue
  gross_unit_price: DecimalValue
  discount_amount: DecimalValue
  discount_percent: DecimalValue
  net_unit_price: DecimalValue
  line_subtotal: DecimalValue
  tax_rate: DecimalValue
  tax_amount: DecimalValue
  line_total: DecimalValue
  quantity_ordered: DecimalValue
  quantity_accepted: DecimalValue
  quantity_billed: DecimalValue
  purchase_order_value: DecimalValue
  received_value: DecimalValue
  billed_value: DecimalValue
  expected_tax: DecimalValue
  value_variance: DecimalValue
}

export interface VendorBillShipmentRow {
  id: string
  vendor_bill_id: string
  shipment_id: string
  shipment_number: string
  reference_type: string
  reference_number: string
  courier_name: string
  courier_type: string
  source_outlet_id: number | null
  source_outlet_name: string | null
  target_outlet_id: number | null
  target_outlet_name: string | null
  accrued_amount: DecimalValue
  billed_amount: DecimalValue
  variance_amount: DecimalValue
  created_at: string
}

export interface VendorBillRow {
  id: string
  vendor_bill_number: string
  vendor_invoice_number: string
  bill_type?: string
  purchase_order_id: string
  purchase_order_number: string
  vendor_id: number
  vendor_name: string
  buyer_company_id: number
  company_name: string
  destination_outlet_id: number
  outlet_name: string
  goods_receipt_id: string | null
  goods_receipt_number: string | null
  bill_date: string
  due_date: string
  gross_amount: DecimalValue
  discount_amount: DecimalValue
  subtotal_amount: DecimalValue
  tax_amount: DecimalValue
  shipping_fee_amount: DecimalValue
  total_amount: DecimalValue
  credited_amount: DecimalValue
  paid_amount: DecimalValue
  remaining_amount: DecimalValue
  payment_status: string
  match_status: string
  is_quantity_matched: boolean
  is_price_matched: boolean
  is_tax_matched: boolean
  price_variance_amount: DecimalValue
  quantity_variance: DecimalValue
  quantity_ordered: DecimalValue
  quantity_accepted: DecimalValue
  discrepancy_notes: string | null
  verified_by_user_id: string | null
  verified_by_name: string | null
  verified_at: string | null
  created_by_user_id: string
  created_by_name: string | null
  created_at: string
  updated_at: string
  items?: VendorBillItemComparison[]
  shipments?: VendorBillShipmentRow[]
}

export interface VendorBillFilter {
  search?: string
  bill_type?: string
  outlet_id?: number | ''
  vendor_id?: number | ''
  buyer_company_id?: number | ''
  payment_status?: string
  match_status?: string
  date_from?: string
  date_to?: string
  sort_by?: string
  sort_dir?: 'asc' | 'desc'
  page?: number
  limit?: number
}

export interface VendorBillPayload {
  vendor_invoice_number: string
  bill_type?: 'GOODS' | 'FREIGHT'
  purchase_order_id: string
  shipment_ids?: string[]
  vendor_id: number | null
  buyer_company_id: number | null
  bill_date: string
  due_date: string
  subtotal_amount: number
  tax_amount: number
  shipping_fee_amount: number
  total_amount: number
}

export interface VendorBillSummary {
  total_bills: number
  unpaid_bill_count: number
  discrepancy_or_pending_count: number
  overdue_or_due_soon_count: number
  total_payable_amount: DecimalValue
  total_paid_this_month_amount: DecimalValue
}

export interface VendorBillPaymentRow {
  id: string
  payment_number: string
  vendor_bill_id: string
  vendor_bill_number?: string
  company_id: number
  outlet_id: number | null
  outlet_name: string | null
  vendor_id: number
  vendor_name: string
  payment_date: string
  amount: DecimalValue
  payment_method_id: number
  payment_method_name: string
  payment_gateway_id: number | null
  payment_gateway_name: string | null
  bank_id: number | null
  bank_name: string | null
  reference_number: string | null
  notes: string | null
  status: string
  void_reason: string | null
  voided_at: string | null
  voided_by_user_id: string | null
  voided_by_name: string | null
  created_by_user_id: string
  created_by_name: string | null
  created_at: string
  updated_at: string
}

export interface VendorBillPaymentInput {
  payment_date: string
  amount: number
  payment_method_id: number | null
  payment_gateway_id: number | null
  bank_id: number | null
  reference_number: string | null
  notes: string | null
}

export interface BillingOrderOption {
  purchase_order_id: string
  purchase_order_number: string
  vendor_id: number
  vendor_name: string
  buyer_company_id: number
  company_name: string
  destination_outlet_id: number
  outlet_name: string
  status: string
  status_label?: string
  item_count?: number
  subtotal_amount: DecimalValue
  tax_amount: DecimalValue
  total_amount: DecimalValue
  quantity_ordered: DecimalValue
  quantity_accepted: DecimalValue
  received_value: DecimalValue
  expected_tax: DecimalValue
  goods_receipt_count: number
  grn_count?: number
  payment_terms?: string | null
  normal_payment_term_days?: number
  discount_payment_term_days?: number
  early_payment_discount_percentage?: DecimalValue
  created_at?: string
}

export interface ReturnableGoodsReceiptOption {
  id: string
  goods_receipt_number: string
  purchase_order_id: string
  purchase_order_number: string
  vendor_id: number
  vendor_name: string
  receiver_company_id: number
  company_name: string
  outlet_id: number
  outlet_name: string
  destination_outlet_id: number
  status: string
  status_label: string
  received_at: string
  item_count: number
  total_amount: DecimalValue
  vendor_bill_id: string | null
  vendor_bill_number: string | null
}

// --- Debit Note / Purchase Returns -----------------------------------------

export interface DebitNoteItem {
  id: string
  debit_note_id: string
  item_type: ItemType
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  unit_id: number
  unit_code: string
  unit_name: string
  batch_id: string | null
  batch_number: string | null
  quantity_returned: DecimalValue
  unit_price: DecimalValue
  subtotal_amount: DecimalValue
  conversion_factor: DecimalValue
  base_quantity: DecimalValue
  available_quantity: DecimalValue
  notes: string | null
  created_at: string
}

export interface DebitNoteRow {
  id: string
  debit_note_number: string
  vendor_id: number
  vendor_name: string
  buyer_company_id: number
  company_name: string
  outlet_id: number
  outlet_name: string
  goods_receipt_id: string | null
  goods_receipt_number: string | null
  vendor_bill_id: string | null
  vendor_bill_number: string | null
  return_reason: string
  status: string
  subtotal_amount: DecimalValue
  tax_amount: DecimalValue
  total_amount: DecimalValue
  notes: string | null
  dispute_reason?: string | null
  dispute_at?: string | null
  rejection_reason?: string | null
  rejected_at?: string | null
  created_by_user_id: string
  created_by_name: string | null
  item_count: number
  items?: DebitNoteItem[]
  created_at: string
  updated_at: string
}

export interface DebitNoteFilter {
  search?: string
  outlet_id?: number | ''
  vendor_id?: number | ''
  return_reason?: string
  status?: string
  date_from?: string
  date_to?: string
  sort_by?: string
  sort_dir?: 'asc' | 'desc'
  page?: number
  limit?: number
}

export interface DebitNoteItemPayload {
  item_type: ItemType
  product_id: number | null
  ingredient_id: number | null
  unit_id: number
  batch_id: string | null
  batch_number: string | null
  quantity_returned: number
  unit_price: number
  notes: string | null
}

export interface DebitNotePayload {
  vendor_id: number | null
  buyer_company_id: number | null
  outlet_id: number | null
  goods_receipt_id: string | null
  vendor_bill_id: string | null
  return_reason: string
  tax_amount: number
  notes: string | null
  items: DebitNoteItemPayload[]
}

export interface DebitNoteSummary {
  total_debit_notes: number
  awaiting_vendor_confirmation: number
  total_return_value: DecimalValue
  bill_credited_count: number
}

export interface PurchasingAuditFilter {
  search?: string
  outlet_id?: number | ''
  entity_type?: string
  action?: string
  date_from?: string
  date_to?: string
  sort_by?: string
  sort_dir?: 'asc' | 'desc'
  page?: number
  limit?: number
}


// --- Sprint 3.3: Aturan Diskon Vendor ---------------------------------------

export type DiscountCategory =
  | 'ITEM_LINE_DISCOUNT'
  | 'MINIMUM_QUANTITY_TIER'
  | 'MINIMUM_ORDER_AMOUNT'
  | 'EARLY_PAYMENT_TERM'

export type DiscountValueType = 'PERCENTAGE' | 'FIXED_AMOUNT'

export interface VendorDiscountRuleRow {
  id: string
  rule_code: string
  rule_name: string
  vendor_id: number
  vendor_name: string
  discount_category: DiscountCategory
  item_type: ItemType | null
  product_id: number | null
  ingredient_id: number | null
  item_name: string | null
  unit_id: number | null
  unit_name: string | null
  minimum_quantity: DecimalValue
  minimum_order_amount: DecimalValue
  discount_value_type: DiscountValueType
  discount_percentage: DecimalValue
  discount_fixed_amount: DecimalValue
  normal_payment_term_days: number
  discount_payment_term_days: number
  valid_from: string
  valid_until: string | null
  is_active: boolean
  notes: string | null
  created_by_name: string | null
  created_at: string
  updated_at: string
}

export interface VendorDiscountRuleFilter {
  search?: string
  vendor_id?: number | ''
  discount_category?: string
  active_only?: boolean
  page?: number
  limit?: number
  sort_by?: string
  sort_dir?: 'asc' | 'desc' | ''
}

export interface VendorDiscountRuleSummary {
  total_rules: number
  active_rules: number
  item_level_rules: number
  early_payment_rules: number
}

export interface VendorDiscountRuleInput {
  rule_code: string
  rule_name: string
  vendor_id: number | null
  discount_category: DiscountCategory
  item_type: ItemType | null
  product_id: number | null
  ingredient_id: number | null
  unit_id: number | null
  minimum_quantity: number
  minimum_order_amount: number
  discount_value_type: DiscountValueType
  discount_percentage: number
  discount_fixed_amount: number
  normal_payment_term_days: number
  discount_payment_term_days: number
  valid_from: string
  valid_until: string | null
  is_active: boolean
  notes: string | null
}

export interface VendorDiscountOptions {
  vendors: MasterOption[]
  units: UnitOption[]
  products: MasterOption[]
  ingredients: MasterOption[]
}

export interface AppliedDiscountRow {
  id: string
  purchase_order_id: string
  purchase_order_item_id: string | null
  vendor_discount_rule_id: string | null
  rule_code: string | null
  rule_name: string | null
  discount_category: string
  discount_source: string
  applied_percentage: DecimalValue
  applied_amount: DecimalValue
  created_at: string
}

// --- Sprint 3.3: FIFO auto-draft distribution & re-prioritisation ----------
export interface AutoDraftDistributionItem {
  transfer_item_id: string
  item_request_item_id: string
  item_type: 'PRODUCT' | 'INGREDIENT'
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  unit_id: number
  unit_name: string
  quantity_allocated: DecimalValue
  maximum_quantity: DecimalValue
}

export interface AutoDraftDistributionTransfer {
  transfer_id: string
  transfer_number: string
  priority_rank: number
  item_request_id: string
  item_request_number: string
  requesting_outlet_id: number
  requesting_outlet_name: string
  items: AutoDraftDistributionItem[]
}

export interface AutoDraftDistribution {
  purchase_order_id: string
  purchase_order_number: string
  central_outlet_id: number
  central_outlet_name: string
  transfers: AutoDraftDistributionTransfer[]
}

export interface ReturnableBillOption {
  bill_id: string
  vendor_bill_number: string
  vendor_invoice_number: string
  vendor_name: string
  purchase_order_number: string
  bill_date: string
  due_date: string
  total_amount: DecimalValue
  credited_amount: DecimalValue
  remaining_creditable_amount: DecimalValue
  match_status: string
  match_status_label: string
  goods_receipt_id?: string | null
  goods_receipt_number?: string | null
}

export interface DestroyOnSiteItemInput {
  goods_receipt_item_id: string
  quantity_to_destroy: number
  waste_type_id: number
  estimated_weight_kilogram: number
}

export interface DestroyOnSiteInput {
  settlement_scheme: string
  evidence_photo_url: string
  notes: string
  items: DestroyOnSiteItemInput[]
}

export interface DestroyOnSiteResult {
  write_off_id: string
  write_off_number: string
  resolved_total: DecimalValue
}
