export type DecimalValue = string | number

export interface WasteOption {
  id: number
  code: string
  name: string
}

export interface WasteCategory {
  id: string
  category_code: string
  category_name: string
  hazard_classification: string
  hazard_label: string
  max_storage_days: number
  default_unit_code: string
  handling_instructions: string | null
  is_active: boolean
  created_at: string
  updated_at: string
}

export interface TransporterOption {
  id: number
  code: string
  name: string
  environmental_license_number: string | null
}

export interface WasteOptions {
  categories: WasteCategory[]
  companies: WasteOption[]
  outlets: WasteOption[]
  transporters: TransporterOption[]
  container_types: WasteOption[]
  default_company_id?: number | null
  default_outlet_id?: number | null
}

export interface PageResult<T, S> {
  items: T[]
  total: number
  page: number
  limit: number
  summary?: S
}

export interface StockWriteOffFilter {
  search?: string
  outlet_id?: number | ''
  status?: string
  write_off_reason?: string
  date_from?: string
  date_to?: string
  page?: number
  limit?: number
  sort_by?: string
  sort_dir?: string
}

export interface StockWriteOffItem {
  id: string
  item_type: string
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  unit_id: number
  unit_code: string
  unit_name: string
  batch_id: string | null
  batch_number: string
  expiry_date: string | null
  waste_category_id: string
  waste_category_code: string
  waste_category_name: string
  quantity_written_off: DecimalValue
  unit_cost_of_goods_sold: DecimalValue
  total_cost_of_goods_sold_loss: DecimalValue
  estimated_weight_kilogram: DecimalValue
  stock_reservation_id: string | null
  notes: string | null
}

export interface StockWriteOffRow {
  id: string
  write_off_number: string
  company_id: number
  company_name: string
  outlet_id: number
  outlet_name: string
  write_off_reason: string
  reason_label: string
  reason_notes: string
  evidence_photo_url: string | null
  deducts_inventory: boolean
  source_type: string
  source_type_label: string
  source_document_id: string | null
  source_document_number: string | null
  settlement_scheme: string | null
  settlement_scheme_label: string
  status: string
  status_label: string
  total_cost_of_goods_sold_loss: DecimalValue
  total_estimated_weight_kilogram: DecimalValue
  requested_by_name: string
  submitted_at: string | null
  approved_by_name: string | null
  approved_at: string | null
  rejection_reason: string | null
  item_count: number
  total_quantity: DecimalValue
  created_at: string
  updated_at: string
  items?: StockWriteOffItem[]
}

export interface StockWriteOffSummary {
  total_documents: number
  submitted_count: number
  approved_count: number
  total_cost_of_goods_sold_loss: DecimalValue
  total_estimated_weight_kilogram: DecimalValue
  total_quantity: DecimalValue
}

export interface StockWriteOffItemInput {
  item_type: string
  product_id: number | null
  ingredient_id: number | null
  unit_id: number
  batch_id: string | null
  waste_category_id: string
  quantity_written_off: number
  estimated_weight_kilogram: number
  notes: string | null
}

export interface StockWriteOffInput {
  outlet_id: number
  write_off_reason: string
  reason_notes: string
  evidence_photo_url: string | null
  items: StockWriteOffItemInput[]
}

export interface BatchOption {
  batch_id: string
  batch_number: string
  item_type: string
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  unit_id: number
  unit_code: string
  unit_name: string
  expiry_date: string | null
  available_quantity: DecimalValue
  reserved_quantity: DecimalValue
  unit_cost_of_goods_sold: DecimalValue
}

export interface ClinicalWasteLogFilter {
  search?: string
  outlet_id?: number | ''
  waste_category_id?: string
  status?: string
  source_type?: string
  date_from?: string
  date_to?: string
  page?: number
  limit?: number
  sort_by?: string
  sort_dir?: string
}

export interface ClinicalWasteLogRow {
  id: string
  waste_log_number: string
  company_id: number
  company_name: string
  outlet_id: number
  outlet_name: string
  waste_category_id: string
  waste_category_code: string
  waste_category_name: string
  hazard_label: string
  source_type: string
  source_type_label: string
  source_document_id: string | null
  source_document_number: string | null
  weight_kilogram: DecimalValue
  container_count: number
  container_type: string
  container_type_label: string
  storage_location_code: string | null
  generated_at: string
  storage_deadline_at: string
  days_remaining: number
  status: string
  status_label: string
  recorded_by_name: string
  manifest_id: string | null
  manifest_number: string | null
  notes: string | null
  created_at: string
}

export interface ClinicalWasteLogSummary {
  active_weight: DecimalValue
  near_deadline_count: number
  ready_for_pickup_count: number
  handed_over_weight: DecimalValue
  total_active_logs: number
}

export interface ClinicalWasteLogInput {
  outlet_id: number
  waste_category_id: string
  source_type?: string
  source_document_id?: string | null
  source_document_number?: string | null
  weight_kilogram: number
  container_count: number
  container_type: string
  storage_location_code?: string | null
  generated_at?: string | null
  notes?: string | null
}

export interface WasteManifestFilter {
  search?: string
  outlet_id?: number | ''
  status?: string
  transporter_vendor_id?: number | ''
  date_from?: string
  date_to?: string
  page?: number
  limit?: number
  sort_by?: string
  sort_dir?: string
}

export interface WasteManifestItem {
  id: string
  clinical_waste_log_id: string
  waste_log_number: string
  waste_category_code: string
  waste_category_name: string
  weight_kilogram: DecimalValue
  container_count: number
}

export interface WasteManifestRow {
  id: string
  manifest_number: string
  festronik_manifest_number: string | null
  company_id: number
  company_name: string
  outlet_id: number
  outlet_name: string
  transporter_vendor_id: number
  transporter_vendor_name: string
  environmental_license_number: string | null
  vehicle_plate_number: string
  driver_name: string
  driver_license_number: string | null
  internal_witness_name: string
  pickup_scheduled_at: string | null
  handed_over_at: string | null
  total_weight_kilogram: DecimalValue
  total_containers: number
  handover_photo_url: string | null
  destruction_certificate_number: string | null
  destruction_certificate_url: string | null
  certified_destroyed_at: string | null
  status: string
  status_label: string
  created_by_name: string
  item_count: number
  notes: string | null
  created_at: string
  updated_at: string
  items?: WasteManifestItem[]
}

export interface WasteManifestSummary {
  total_manifests: number
  draft_count: number
  handed_over_count: number
  certified_count: number
  total_weight_kilogram: DecimalValue
  total_containers: number
}

export interface WasteManifestInput {
  outlet_id: number
  transporter_vendor_id: number
  vehicle_plate_number: string
  driver_name: string
  driver_license_number: string | null
  internal_witness_name: string
  pickup_scheduled_at: string | null
  clinical_waste_log_ids: string[]
  notes: string | null
}

export interface WasteManifestHandoverInput {
  festronik_manifest_number: string
  vehicle_plate_number: string
  driver_name: string
  driver_license_number: string | null
  internal_witness_name: string
  handed_over_at: string | null
  handover_photo_url: string | null
  notes: string | null
}

export interface WasteManifestCertifyInput {
  destruction_certificate_number: string
  destruction_certificate_url: string | null
  certified_destroyed_at: string | null
  notes: string | null
}

export interface EmptyContainerReconciliationFilter {
  search?: string
  outlet_id?: number | ''
  item_type?: string
  date_from?: string
  date_to?: string
  page?: number
  limit?: number
  sort_by?: string
  sort_dir?: string
}

export interface EmptyContainerReconciliationRow {
  id: string
  reconciliation_number: string
  company_id: number
  company_name: string
  outlet_id: number
  outlet_name: string
  reconciliation_date: string
  item_type: string
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  unit_id: number
  unit_code: string
  unit_name: string
  expected_consumed_quantity: DecimalValue
  returned_empty_quantity: DecimalValue
  variance_quantity: DecimalValue
  discrepancy_notes: string | null
  verified_by_name: string
  created_at: string
}

export interface EmptyContainerReconciliationSummary {
  total_reconciliations: number
  total_expected_consumed_quantity: DecimalValue
  total_returned_empty_quantity: DecimalValue
  total_variance_quantity: DecimalValue
  with_variance_count: number
}

export interface EmptyContainerItemOption {
  item_type: string
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  unit_id: number
  unit_code: string
  unit_name: string
}

export interface EmptyContainerReconciliationInput {
  outlet_id: number
  reconciliation_date: string
  period_start_date: string
  period_end_date: string
  item_type: string
  product_id: number | null
  ingredient_id: number | null
  unit_id: number
  expected_consumed_quantity: number
  returned_empty_quantity: number
  discrepancy_notes: string | null
}

export interface ExpectedConsumption {
  expected_consumed_quantity: DecimalValue
  unit_code: string
  unit_name: string
  period_start_date: string
  period_end_date: string
}

export interface WasteAuditFilter {
  search?: string
  outlet_id?: number | ''
  entity_type?: string
  action?: string
  date_from?: string
  date_to?: string
  page?: number
  limit?: number
  sort_by?: string
  sort_dir?: string
}

export interface WasteAuditRow {
  id: number
  entity_type: string
  entity_type_label: string
  entity_id: string
  action: string
  action_label: string
  actor_name: string
  outlet_id: number | null
  outlet_name: string | null
  document_number: string | null
  batch_number: string | null
  item_name: string | null
  item_code: string | null
  reason: string | null
  old_values: Record<string, unknown> | null
  new_values: Record<string, unknown> | null
  created_at: string
}
