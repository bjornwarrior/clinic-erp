export type InventoryItemType = 'PRODUCT' | 'INGREDIENT'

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
  quantity: number
  outlet_id: number
  outlet_name: string
  is_active: boolean
  days_to_expiry: number | null
  expiry_status: string
}

export interface MovementDetail {
  id: string
  item_type: InventoryItemType
  product_id: number | null
  ingredient_id: number | null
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
  item_type: InventoryItemType
  product_id?: number | null
  ingredient_id?: number | null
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
