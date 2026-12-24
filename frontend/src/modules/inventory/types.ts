export type InventoryItemType = 'PRODUCT' | 'INGREDIENT'

/** Item request / triage lines may also carry a DEVICE specification line. */
export type RequestItemType = InventoryItemType | 'DEVICE'

export interface DeviceReferenceOption {
  id: number
  device_code: string
  device_name: string
  device_type: string
  serial_number: string | null
  outlet_id: number
  outlet_name?: string | null
  operational_status: string
  brand?: string | null
  model_name?: string | null
  room_name?: string | null
  warranty_expires_at?: string | null
}

export interface InventoryOption {
  id: number
  code: string
  name: string
  item_type?: InventoryItemType
  unit_name?: string | null
  min_stock_alert?: number
  is_sellable?: boolean
}

export interface InventoryOptions {
  outlets: InventoryOption[]
  products: InventoryOption[]
  ingredients: InventoryOption[]
}

export interface StockBatch {
  batch_id: string
  batch_number: string
  quantity: number
  expiry_date: string | null
  expiry_status: string
  priority: number
}

export interface StockOutletBreakdown {
  stock_id: string
  outlet_id: number
  outlet_name: string
  location_code: string
  quantity: number
  reserved_quantity: number
  available_quantity: number
  unavailable_batch_qty: number
  effective_available_quantity: number
  reorder_point: number
  min_stock_alert: number
  is_low_stock: boolean
  nearest_expiry: string | null
  batch_count: number
  critical_batch_count: number
  expired_batch_count: number
  near_batch_count: number
}

export interface StockRow {
  id: string
  item_type: InventoryItemType
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  outlet_id: number
  outlet_name: string
  location_code: string
  quantity: number
  reserved_quantity: number
  available_quantity: number
  unavailable_batch_qty: number
  effective_available_quantity: number
  reorder_point: number
  min_stock_alert: number
  is_low_stock: boolean
  nearest_expiry: string | null
  batch_count: number
  critical_batch_count: number
  expired_batch_count: number
  near_batch_count: number
  status_code: string
  status_label: string
  status_priority: number
  secondary_status_note: string | null
  unit_code: string
  unit_name: string
  base_unit_id: number | null
  consolidated: boolean
  batches: StockBatch[]
  outlet_breakdowns: StockOutletBreakdown[]
}

/** One selectable unit for an item: the base unit or a registered packaging ratio. */
export interface ItemUnitOption {
  unit_id: number
  unit_code: string
  unit_name: string
  conversion_factor: number
  is_base: boolean
  is_default_purchase: boolean
  is_default_sales: boolean
}

/** Result of the AJAX item picker endpoint. */
export interface SearchItem {
  item_type: InventoryItemType
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  unit_id: number
  unit_code: string
  unit_name: string
  quantity: number
  available_quantity: number
  conversions: ItemUnitOption[]
}

export interface ItemUnitConversion {
  id: number
  item_type: InventoryItemType
  product_id: number | null
  ingredient_id: number | null
  from_unit_id: number
  from_unit_code: string
  from_unit_name: string
  to_unit_id: number
  to_unit_code: string
  to_unit_name: string
  conversion_factor: number
  is_default_purchase: boolean
  is_default_sales: boolean
  is_active: boolean
  created_at: string
  updated_at: string
}

export interface UnitOption {
  id: number
  code: string
  name: string
}

export interface ItemUnitConversionDetail {
  item_type: InventoryItemType
  item_id: number
  item_code: string
  item_name: string
  base_unit: UnitOption
  conversions: ItemUnitConversion[]
  available_units: UnitOption[]
}

export interface CreateUnitConversionPayload {
  from_unit_id: number
  conversion_factor: number
  is_default_purchase: boolean
  is_default_sales: boolean
  reason?: string | null
}

export interface BatchRow {
  id: string
  item_type: InventoryItemType
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  batch_number: string
  supplier_id: number | null
  supplier_name: string | null
  manufactured_date: string | null
  expiry_date: string | null
  initial_quantity: number
  global_initial_quantity: number
  quantity: number
  outlet_id: number
  outlet_name: string
  is_active: boolean
  days_to_expiry: number | null
  expiry_status: string
}

export interface MovementDetail {
  id: string
  item_type: InventoryItemType | 'DEVICE'
  product_id: number | null
  ingredient_id: number | null
  device_id?: number | null
  device_code?: string | null
  device_name?: string | null
  device_type?: string | null
  serial_number?: string | null
  room_name?: string | null
  item_code: string
  item_name: string
  quantity: number
  unit_cost: number | null
  batch_id: string | null
  batch_number: string | null
  expiry_date: string | null
}

export interface MovementRow {
  id: string
  movement_number: string
  idempotency_key: string | null
  outlet_id: number
  outlet_name: string
  movement_type: string
  source_document_type: string | null
  reference_number: string | null
  created_by_user_id: string
  created_by_name: string | null
  posted_at: string
  notes: string | null
  details: MovementDetail[]
}

export interface InventoryAuditRow {
  id: number
  entity_type: string
  entity_id: string
  action: string
  outlet_id: number | null
  outlet_name: string | null
  actor_user_id: string
  actor_name: string | null
  reason: string | null
  document_number?: string | null
  batch_number?: string | null
  item_name?: string | null
  item_code?: string | null
  old_values: Record<string, unknown> | null
  new_values: Record<string, unknown> | null
  created_at: string
}

export interface FEFOAllocation {
  batch_id: string
  batch_number: string
  expiry_date: string | null
  quantity: number
  remaining: number
}

export interface FEFOResult {
  requested: number
  allocated: number
  shortage: number
  allocations: FEFOAllocation[]
}

export interface StockFilter {
  search?: string
  outlet_id?: number | ''
  item_type?: InventoryItemType | ''
  low_stock?: boolean
  consolidated?: boolean
  expiry_urgency?: string
  page?: number
  limit?: number
  sort_by?: string
  sort_dir?: 'asc' | 'desc'
  sort_order?: 'asc' | 'desc'
}

export interface ItemSearchFilter {
  q?: string
  outlet_id?: number | ''
  item_type?: InventoryItemType | ''
  limit?: number
}

export interface ReorderPointPayload {
  reorder_point: number
  reason?: string | null
}

export interface BatchFilter {
  search?: string
  outlet_id?: number | ''
  item_type?: InventoryItemType | ''
  expiry_status?: string
  product_id?: number | ''
  ingredient_id?: number | ''
  include_inactive?: boolean
  page?: number
  limit?: number
  sort_by?: string
  sort_order?: 'asc' | 'desc'
}

export interface MovementFilter {
  search?: string
  outlet_id?: number | ''
  item_type?: InventoryItemType | 'DEVICE' | ''
  movement_type?: string
  start_date?: string
  end_date?: string
  page?: number
  limit?: number
}

export interface AuditFilter {
  search?: string
  outlet_id?: number | ''
  entity_type?: string
  action?: string
  start_date?: string
  end_date?: string
  page?: number
  limit?: number
}

export interface OpeningBalancePayload {
  outlet_id?: number | null
  item_type: InventoryItemType
  product_id?: number | null
  ingredient_id?: number | null
  quantity: number
  unit_cost?: number | null
  batch_number?: string | null
  manufactured_date?: string | null
  expiry_date?: string | null
  supplier_id?: number | null
  location_code?: string | null
  reorder_point?: number | null
  reason?: string | null
  input_unit_id?: number | null
}

export interface ManualMovementItemPayload {
  item_type: InventoryItemType | 'DEVICE'
  product_id?: number | null
  ingredient_id?: number | null
  device_id?: number | null
  room_id?: number | null
  quantity: number
  unit_cost?: number | null
  batch_id?: string | null
  batch_number?: string | null
  manufactured_date?: string | null
  expiry_date?: string | null
  supplier_id?: number | null
  location_code?: string | null
  input_unit_id?: number | null
}

export interface ManualMovementPayload {
  outlet_id?: number | null
  movement_type: string
  direction: 'IN' | 'OUT'
  reference_number?: string | null
  notes?: string | null
  reason?: string | null
  items: ManualMovementItemPayload[]
}

export interface FEFORequestPayload {
  outlet_id?: number | null
  item_type: InventoryItemType
  product_id?: number | null
  ingredient_id?: number | null
  quantity: number
}

// ---------------------------------------------------------------------------
// Sprint 3.2 — Reservasi, Transfer, Opname, Valuasi, Nomor Seri
// ---------------------------------------------------------------------------

export type ReservationStatus = 'ACTIVE' | 'RELEASED' | 'EXPIRED' | 'CONSUMED'
export type ReservationType = 'ORDER' | 'HOLD' | 'PRE_ORDER' | 'TRANSFER' | 'TREATMENT'

export interface ReservationRow {
  id: string
  item_type: InventoryItemType
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  outlet_id: number
  outlet_name: string
  batch_id: string | null
  batch_number: string | null
  quantity: number
  reservation_type: string
  source_type: string
  source_id: string | null
  reference_number: string | null
  expires_at: string | null
  status: string
  notes: string | null
  created_by_user_id: string
  created_by_name: string | null
  created_at: string
  seconds_left: number | null
}

export interface ReservationFilter {
  search?: string
  outlet_id?: number | ''
  item_type?: InventoryItemType | ''
  status?: string
  product_id?: number | ''
  ingredient_id?: number | ''
  page?: number
  limit?: number
}

export interface ReservationCreatePayload {
  item_type: InventoryItemType
  product_id: number | null
  ingredient_id: number | null
  outlet_id: number | null
  batch_id: string | null
  quantity: number
  reservation_type: ReservationType
  source_type: string
  reference_number: string | null
  expires_at: string | null
  notes: string | null
}

export type TransferStatus =
  | 'DRAFT'
  | 'REQUESTED'
  | 'APPROVED'
  | 'IN_TRANSIT'
  | 'PARTIALLY_RECEIVED'
  | 'COMPLETED'
  | 'REJECTED'
  | 'CANCELLED'

export interface TransferItem {
  id: string
  item_type: RequestItemType
  product_id: number | null
  ingredient_id: number | null
  device_id?: number | null
  device_code?: string | null
  device_name?: string | null
  device_type?: string | null
  device_serial_number?: string | null
  serial_number?: string | null
  unit_id: number
  item_code: string
  item_name: string
  batch_id: string | null
  batch_number: string | null
  expiry_date: string | null
  quantity_requested: number
  quantity_sent: number
  quantity_received: number
  quantity_damaged: number
  unit_cost: number | null
  unit_code: string
}

export interface TransferShipment {
  id: string
  shipment_number: string
  shipment_scope: string
  shipment_status: string
  courier_id: number | null
  courier_name: string | null
  driver_name: string | null
  vehicle_plate_number: string | null
  tracking_number: string | null
  shipped_at: string | null
  estimated_arrival: string | null
  received_at: string | null
  shipping_cost: number
  notes: string | null
}

export interface TransferRow {
  id: string
  transfer_number: string
  source_outlet_id: number
  source_outlet_name: string
  target_outlet_id: number
  target_outlet_name: string
  status: string
  requested_by_user_id: string
  requested_by_name: string | null
  approved_by_name: string | null
  requested_at: string
  approved_at: string | null
  received_at: string | null
  notes: string | null
  items: TransferItem[]
  shipment: TransferShipment | null
}

export interface TransferFilter {
  search?: string
  outlet_id?: number | ''
  source_outlet_id?: number | ''
  target_outlet_id?: number | ''
  status?: string
  date_from?: string
  date_to?: string
  sort_by?: string
  sort_dir?: 'asc' | 'desc'
  page?: number
  limit?: number
}

export interface TransferItemPayload {
  item_type: RequestItemType
  product_id: number | null
  ingredient_id: number | null
  device_id?: number | null
  quantity: number
  input_unit_id: number | null
  batch_id: string | null
}

export interface TransferCreatePayload {
  source_outlet_id: number | null
  target_outlet_id: number
  goods_receipt_id?: string | null
  item_request_id?: string | null
  status?: string
  notes: string | null
  items: TransferItemPayload[]
}

export interface TransferShipPayload {
  courier_id: number | null
  tracking_number: string | null
  estimated_arrival: string | null
  shipping_cost: number
  notes: string | null
  items: Array<{ id: string; quantity_sent: number; serial_ids: string[] }>
}

export interface TransferReceivePayload {
  notes: string | null
  items: Array<{ id: string; quantity_received: number; quantity_damaged: number; serial_ids: string[] }>
}

export interface StockCountItem {
  id: string
  item_type: InventoryItemType
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  batch_id: string | null
  batch_number: string | null
  system_qty: number
  good_quantity: number
  damaged_quantity: number
  expired_quantity: number
  physical_qty: number
  variance_qty: number
  unit_cost: number | null
  variance_value: number
  unit_code: string
  note: string | null
}

export interface StockCountRow {
  id: string
  count_number: string
  outlet_id: number
  outlet_name: string
  count_type: string
  location_code: string | null
  scheduled_date: string
  counted_at: string | null
  status: string
  counted_by_name: string | null
  approved_by_name: string | null
  notes: string | null
  created_at: string
  items: StockCountItem[]
  variance_value: number
  total_variance_value: number
  variance_lines: number
  item_count: number
  unit_variance_summary: string
  surplus_qty: number
  deficit_qty: number
  net_variance_qty: number
  write_offs?: StockCountWriteOff[]
}

export interface StockCountWriteOff {
  id: string
  write_off_number: string
  write_off_reason: string
  status: string
}

export interface StockCountFilter {
  search?: string
  outlet_id?: number | ''
  count_type?: string
  status?: string
  date_from?: string
  date_to?: string
  sort_by?: string
  sort_dir?: 'asc' | 'desc'
  page?: number
  limit?: number
}

export interface OpnameSummary {
  total_sessions: number
  in_progress_count: number
  difference_found_count: number
  total_variance_value: number
}

export interface StockCountCreatePayload {
  outlet_id: number | null
  count_type: string
  location_code: string | null
  scheduled_date: string
  item_type: InventoryItemType | ''
  notes: string | null
}

export interface StockCountUpdatePayload {
  items: Array<{
    id: string
    good_quantity: number
    damaged_quantity: number
    expired_quantity: number
    input_unit_id: number | null
    note: string | null
  }>
}

export interface AdjustmentItem {
  id: string
  item_type: InventoryItemType
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  batch_id: string | null
  batch_number: string | null
  quantity_delta: number
  unit_cost: number | null
  unit_code: string
  note: string | null
}

export interface AdjustmentRow {
  id: string
  adjustment_number: string
  outlet_id: number
  outlet_name: string
  adjustment_type: string
  stock_count_id: string | null
  status: string
  approved_by_name: string | null
  approved_at: string | null
  reason: string
  created_by_name: string | null
  created_at: string
  items: AdjustmentItem[]
  item_count: number
  total_variance_value: number
  unit_variance_summary: string
  surplus_qty: number
  deficit_qty: number
  net_variance_qty: number
}

export interface AdjustmentFilter {
  search?: string
  outlet_id?: number | ''
  adjustment_type?: string
  status?: string
  date_from?: string
  date_to?: string
  sort_by?: string
  sort_dir?: 'asc' | 'desc'
  page?: number
  limit?: number
}

export interface AdjustmentCreatePayload {
  outlet_id: number | null
  adjustment_type: string
  reason: string
  items: Array<{
    item_type: InventoryItemType
    product_id: number | null
    ingredient_id: number | null
    batch_id: string | null
    quantity_delta: number
    unit_cost: number | null
    note: string | null
  }>
}

export interface ValuationLayerRow {
  id: string
  batch_id: string | null
  batch_number: string | null
  quantity_remaining: number
  unit_cost: number
  valuation_method: string
  received_at: string
  subtotal: number
}

export interface ValuationRow {
  item_type: InventoryItemType
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  outlet_id: number
  outlet_name: string
  unit_code: string
  total_quantity: number
  total_value: number
  average_cost: number
  valuation_method: string
  layers: ValuationLayerRow[]
}

export interface ValuationFilter {
  search?: string
  outlet_id?: number | ''
  item_type?: InventoryItemType | ''
  method?: string
  landed_period?: string
  landed_from?: string
  landed_to?: string
  page?: number
  limit?: number
}

export interface ValuationReport {
  items: ValuationRow[]
  total_value: number
  total_sku: number
  landed_cost_this_month: number
  landed_cost_period_total: number
  landed_period: string
  page: number
  limit: number
  total: number
}

export interface CostAdjustmentRow {
  id: string
  item_type: InventoryItemType
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  outlet_id: number
  outlet_name: string
  batch_id: string | null
  batch_number: string | null
  adjustment_type: string
  amount: number
  notes: string | null
  posted_by_name: string | null
  posted_at: string
  source_document_type: string | null
}

export interface CostAdjustmentFilter {
  search?: string
  outlet_id?: number | ''
  adjustment_type?: string
  date_from?: string
  date_to?: string
  sort_by?: string
  sort_dir?: 'asc' | 'desc'
  page?: number
  limit?: number
}

export interface CostAdjustmentPage {
  items: CostAdjustmentRow[]
  total: number
  page: number
  limit: number
}

export interface CostAdjustmentPayload {
  item_type: InventoryItemType
  product_id: number | null
  ingredient_id: number | null
  outlet_id: number | null
  batch_id: string | null
  adjustment_type: string
  amount: number
  notes: string | null
}

export type SerialStatus = 'IN_STOCK' | 'RESERVED' | 'SOLD' | 'RETURNED' | 'SCRAPPED' | 'IN_TRANSIT'

export interface SerialNumberRow {
  id: string
  product_id: number
  product_code: string
  product_name: string
  serial_number: string
  batch_id: string | null
  batch_number: string | null
  outlet_id: number | null
  outlet_name: string | null
  status: string
  warranty_start: string | null
  warranty_end: string | null
  warranty_state: string
  created_at: string
  updated_at: string
}

export interface SerialNumberFilter {
  search?: string
  product_id?: number | ''
  outlet_id?: number | ''
  status?: string
  page?: number
  limit?: number
}

export interface SerialNumberCreatePayload {
  product_id: number
  serial_number: string
  batch_id: string | null
  outlet_id: number | null
  warranty_start: string | null
  warranty_end: string | null
}

export interface SerialNumberUpdatePayload {
  status?: string
  outlet_id?: number | null
  warranty_start?: string | null
  warranty_end?: string | null
  batch_id?: string | null
}

export interface CourierOption {
  id: number
  code: string
  name: string
  courier_type: string
  driver_name: string | null
  driver_phone: string | null
  vehicle_plate_number: string | null
  vehicle_type: string | null
  outlet_id: number | null
}

// --- Sprint 3.3: Permintaan Barang (Item Request) & Triage ------------------

export interface ItemRequestItemRow {
  id: string
  item_request_id: string
  item_type: RequestItemType
  product_id: number | null
  ingredient_id: number | null
  device_type?: string | null
  device_name?: string | null
  device_brand?: string | null
  device_model?: string | null
  reference_device_id?: number | null
  item_code: string
  item_name: string
  unit_id: number
  unit_code: string
  unit_name: string
  quantity_requested: number
  quantity_transferred: number
  quantity_purchased: number
  quantity_delivered: number
  remaining_quantity: number
  notes: string | null
  real_atp: number
  source_outlet_id: number | null
  created_at: string
}

export interface ItemRequestFulfillmentRow {
  id: string
  item_request_id: string
  item_request_item_id: string
  fulfillment_channel: string
  source_outlet_id: number | null
  stock_transfer_id: string | null
  stock_transfer_number: string | null
  purchase_request_id: string | null
  purchase_request_number: string | null
  requested_item_type: string
  requested_product_id: number | null
  requested_ingredient_id: number | null
  fulfilled_item_type: string
  fulfilled_product_id: number | null
  fulfilled_ingredient_id: number | null
  fulfilled_item_name: string
  unit_id: number
  allocated_quantity: number
  is_substituted: boolean
  substitution_reason: string | null
  created_at: string
}

export interface ItemRequestRow {
  id: string
  item_request_number: string
  requesting_outlet_id: number
  requesting_outlet_name: string
  requesting_department_id: number
  department_name: string
  requested_by_user_id: string
  requested_by_name: string | null
  requested_by_role: string | null
  purpose: string
  urgency: string
  needed_by_date: string | null
  notes: string | null
  status: string
  validated_by_manager_user_id: string | null
  validated_by_manager_name: string | null
  validated_by_manager_at: string | null
  approved_by_head_office_user_id: string | null
  approved_by_head_office_name: string | null
  approved_by_head_office_at: string | null
  rejection_reason: string | null
  forwarded_to_purchasing_at: string | null
  forward_notes: string | null
  created_at: string
  updated_at: string
  item_count: number
  total_requested_quantity: number
  items?: ItemRequestItemRow[]
  fulfillments?: ItemRequestFulfillmentRow[]
}

export interface ItemRequestSummary {
  pending_validation: number
  ready_to_process: number
  partially_fulfilled: number
  fulfilled_this_month: number
}

export interface ItemRequestFilter {
  search?: string
  outlet_id?: number | ''
  department_id?: number | ''
  urgency?: string
  status?: string
  date_from?: string
  date_to?: string
  page?: number
  limit?: number
  sort_by?: string
  sort_dir?: 'asc' | 'desc' | ''
}

export interface ItemRequestItemPayload {
  item_type: RequestItemType
  product_id: number | null
  ingredient_id: number | null
  device_type?: string | null
  device_name?: string | null
  device_brand?: string | null
  device_model?: string | null
  reference_device_id?: number | null
  unit_id: number
  quantity_requested: number
  notes: string | null
}

export interface ItemRequestPayload {
  requesting_outlet_id: number | null
  requesting_department_id: number | null
  purpose: string
  urgency: string
  needed_by_date: string | null
  notes: string | null
  items: ItemRequestItemPayload[]
}

export interface FulfillAllocationPayload {
  item_request_item_id: string
  channel: 'STOCK_TRANSFER' | 'PURCHASE_REQUEST'
  quantity: number
  source_outlet_id: number | null
  target_stock_transfer_id: string | null
  target_purchase_request_id: string | null
  fulfilled_item_type: string
  fulfilled_product_id: number | null
  fulfilled_ingredient_id: number | null
  unit_id: number
  substitution_reason: string | null
  fulfilled_device_ids?: number[]
}

export interface FulfillPayload {
  notes: string | null
  allocations: FulfillAllocationPayload[]
}

export interface TriageLineRow {
  id: string
  item_request_id: string
  item_request_number: string
  requesting_outlet_id: number
  requesting_outlet_name: string
  department_name: string
  urgency: string
  needed_by_date: string | null
  item_type: RequestItemType
  product_id: number | null
  ingredient_id: number | null
  device_type?: string | null
  device_name?: string | null
  device_brand?: string | null
  device_model?: string | null
  reference_device_id?: number | null
  item_code: string
  item_name: string
  unit_id: number
  unit_code: string
  quantity_requested: number
  quantity_remaining: number
  quantity_transferred?: number
  quantity_purchased?: number
  quantity_delivered: number
  quantity_processed?: number
  quantity_unprocessed?: number
  belum_diproses?: number
  quantity_good?: number
  quantity_damaged?: number
  quantity_deficit?: number
  quantity_remaining_real?: number
  sisa_kebutuhan?: number
  real_atp: number
  source_outlet_id: number | null
  default_source_outlet_id: number | null
  requesting_department_id: number
  status: string
  procurement_stage?: string
  purchase_request_numbers?: string[]
  purchase_order_numbers?: string[]
  goods_receipt_numbers?: string[]
  vendor_bill_numbers?: string[]
  transfer_numbers?: string[]
  created_at: string
}

export interface TriageSummary {
  pending_lines: number
  requested_quantity: number
  available_quantity: number
  shortage_quantity: number
}

export interface TriageDeviceUnit {
  id: number
  device_code: string
  device_name: string
  device_type: string
  device_brand: string | null
  device_model: string | null
  serial_number: string | null
  operational_status: string
}

export interface TriageFilter {
  search?: string
  outlet_id?: number | ''
  source_outlet_id?: number | ''
  status?: string
  forwarded?: boolean | ''
  date_from?: string
  date_to?: string
  page?: number
  limit?: number
  sort_by?: string
  sort_dir?: 'asc' | 'desc' | ''
}

export interface ItemRequestOptions {
  outlets: Array<{ id: number; code: string; name: string; city: string; company_id: number; is_central_warehouse: boolean; default_source_outlet_id: number | null }>
  departments: Array<{ id: number; code: string; name: string; company_id: number }>
  companies: Array<{ id: number; code: string; name: string }>
  central_warehouse: { id: number; code: string; name: string; city: string; is_central_warehouse: boolean } | null
}

export interface BulkTriagePurchaseRequestPayload {
  line_ids: string[]
  destination_outlet_id: number | null
  buyer_company_id?: number | null
  requesting_department_id?: number | null
  urgency?: string | null
  expected_delivery_date?: string | null
  notes: string | null
  items?: Array<{ item_request_item_id: string; quantity: number }>
}

export interface BulkTriageResult {
  purchase_request_id?: string
  purchase_request_number?: string
  transfer_ids: string[]
  transfer_numbers: string[]
  line_count: number
}
