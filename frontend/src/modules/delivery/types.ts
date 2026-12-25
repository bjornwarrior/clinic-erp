// Kontrak data modul Logistik Pengiriman (delivery).
// Kolom NUMERIC dikirim backend sebagai string desimal; konversi lewat `toNumber`.

export type DecimalValue = string | number

export interface DeliveryOptionItem {
  id: number
  code: string
  name: string
}

export interface DeliveryOutletOption {
  id: number
  code: string
  name: string
  city: string
  address: string
  is_central_warehouse: boolean
}

export interface DeliveryCourierOption {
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

export interface DeliveryReferenceOption {
  id: string
  number: string
  document_number?: string
  reference_type: string
  reference_type_label?: string
  inferred_shipment_scope?: string
  status: string
  status_label?: string
  document_date?: string | null
  item_count?: number
  total_amount?: number | null
  outlet_id: number
  outlet_name: string
  source_outlet_id: number | null
  source_outlet_name: string | null
  target_outlet_id: number | null
  target_outlet_name: string | null
  destination_outlet_id?: number | null
  destination_outlet_name?: string | null
  vendor_id: number | null
  vendor_name: string | null
  partner_name: string | null
  partner_address: string | null
  partner_phone: string | null
}

export interface DeliveryReferenceItem {
  id: string
  item_type: string
  product_id: number | null
  ingredient_id: number | null
  device_id?: number | null
  device_type?: string | null
  device_name?: string | null
  serial_number?: string | null
  device_serial_number?: string | null
  item_code: string
  item_name: string
  unit_id: number
  unit_code: string
  batch_id: string | null
  batch_number: string | null
  expiry_date: string | null
  quantity_reference: DecimalValue
  quantity_shipped: DecimalValue
  remaining_quantity: DecimalValue
  unit_value_amount: DecimalValue
  weight_gram: DecimalValue
  volume_cubic_centimeter: DecimalValue
}

export interface DeliveryReferenceDetail {
  reference_type: string
  reference_id: string
  number: string
  status: string
  scope: string
  source_outlet_id: number | null
  source_outlet_name: string | null
  target_outlet_id: number | null
  target_outlet_name: string | null
  vendor_id: number | null
  vendor_name: string | null
  partner_name: string | null
  partner_address: string | null
  partner_phone: string | null
  company_id: number | null
  items: DeliveryReferenceItem[]
}

export interface DeliveryOptions {
  companies: DeliveryOptionItem[]
  outlets: DeliveryOutletOption[]
  couriers: DeliveryCourierOption[]
  vendors: DeliveryOptionItem[]
  references: DeliveryReferenceOption[]
  central_warehouse: DeliveryOutletOption | null
}

export interface ShipmentItemRow {
  id: string
  shipment_id: string
  item_type: string
  product_id: number | null
  ingredient_id: number | null
  device_id?: number | null
  device_type?: string | null
  device_name?: string | null
  serial_number?: string | null
  item_code: string
  item_name: string
  unit_id: number
  unit_code: string
  batch_id: string | null
  batch_number: string | null
  quantity_shipped: DecimalValue
  quantity_received: DecimalValue
  quantity_damaged: DecimalValue
  unit_value_amount: DecimalValue
  weight_gram: DecimalValue
  volume_cubic_centimeter: DecimalValue
  created_at: string
}

export interface FreightCostRow {
  id: string
  shipment_id: string
  company_id: number
  cost_type: string
  amount: DecimalValue
  currency_code: string
  exchange_rate: DecimalValue
  payment_bearer: string
  payment_status: string
  vendor_bill_id: string | null
  notes: string | null
  created_at: string
}

export interface CostAllocationRow {
  id: string
  shipment_id: string
  shipment_item_id: string
  item_type: string
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  batch_id: string | null
  allocation_method: string
  allocated_cost_amount: DecimalValue
  valuation_layer_id: string | null
  cost_adjustment_id: string | null
  is_applied_to_cost_of_goods_sold: boolean
  created_at: string
}

export interface ProofOfDeliveryRow {
  id: string
  shipment_id: string
  received_by_name: string
  received_at: string
  recipient_relation: string | null
  signature_image_url: string | null
  photo_proof_url: string | null
  damage_evidence_photo_url: string | null
  latitude: DecimalValue | null
  longitude: DecimalValue | null
  notes: string | null
  created_at: string
}

export interface ShipmentRow {
  id: string
  shipment_number: string
  tracking_number: string | null
  company_id: number
  company_name: string
  reference_type: string
  reference_id: string
  reference_number: string
  shipment_scope: string
  courier_id: number
  courier_name: string
  courier_type: string
  driver_name: string | null
  driver_phone: string | null
  vehicle_plate_number: string | null
  vehicle_type: string | null
  source_outlet_id: number | null
  source_outlet_name: string | null
  target_outlet_id: number | null
  target_outlet_name: string | null
  vendor_id: number | null
  vendor_name: string | null
  external_party_name: string | null
  external_party_address: string | null
  external_party_phone: string | null
  origin_address: string
  origin_city: string | null
  destination_address: string
  destination_city: string | null
  status: string
  shipped_at: string | null
  estimated_arrival_at: string | null
  delivered_at: string | null
  total_weight_gram: DecimalValue
  total_volume_cubic_centimeter: DecimalValue
  total_packages: number
  notes: string | null
  created_by_user_id: string
  created_by_name: string | null
  created_at: string
  updated_at: string
  total_shipping_cost: DecimalValue
  item_count: number
  billing_status?: string
  billing_status_label?: string
  freight_bill_id?: string | null
  freight_bill_number?: string | null
  has_active_grn?: boolean
  grn_id?: string | null
  grn_number?: string | null
  total_ordered_qty?: DecimalValue
  total_received_qty?: DecimalValue
  total_remaining_qty?: DecimalValue
  items?: ShipmentItemRow[]
  freight_costs?: FreightCostRow[]
  cost_allocations?: CostAllocationRow[]
  proof_of_delivery?: ProofOfDeliveryRow | null
  write_offs?: ShipmentWriteOff[]
}

export interface ShipmentWriteOff {
  id: string
  write_off_number: string
  status: string
  status_label: string
}

export interface ShipmentSummary {
  ready_to_ship: number
  in_transit: number
  delivered_this_month: number
  total_freight_cost: DecimalValue
}

export interface ShipmentFilter {
  search?: string
  outlet_id?: number | ''
  source_outlet_id?: number | ''
  target_outlet_id?: number | ''
  reference_type?: string
  shipment_scope?: string
  courier_id?: number | ''
  status?: string
  unbilled_freight?: boolean
  date_from?: string
  date_to?: string
  page?: number
  limit?: number
  sort_by?: string
  sort_dir?: 'asc' | 'desc' | ''
}

export interface ShipmentItemInput {
  item_type: string
  product_id: number | null
  ingredient_id: number | null
  device_id?: number | null
  device_type?: string | null
  device_name?: string | null
  serial_number?: string | null
  unit_id: number
  batch_id: string | null
  quantity_shipped: number
  unit_value_amount: number
  weight_gram: number
  volume_cubic_centimeter: number
}

export interface FreightCostInput {
  cost_type: string
  amount: number
  currency_code: string
  exchange_rate: number
  payment_bearer: string
  notes: string | null
}

export interface ShipmentInput {
  reference_type: string
  reference_id: string
  shipment_scope: string
  courier_id: number
  driver_name: string | null
  driver_phone: string | null
  vehicle_plate_number: string | null
  vehicle_type: string | null
  company_id: number
  source_outlet_id: number | null
  target_outlet_id: number | null
  vendor_id: number | null
  external_party_name: string | null
  external_party_address: string | null
  external_party_phone: string | null
  origin_address: string
  origin_city: string | null
  destination_address: string
  destination_city: string | null
  estimated_arrival_at: string | null
  total_packages: number
  tracking_number: string | null
  notes: string | null
  items: ShipmentItemInput[]
  freight_costs: FreightCostInput[]
}

export interface DeliverItemInput {
  id: string
  quantity_received: number
  quantity_damaged: number
}

export interface DeliverInput {
  received_by_name: string
  recipient_relation: string | null
  signature_image_url: string | null
  photo_proof_url: string | null
  damage_evidence_photo_url: string | null
  latitude: number | null
  longitude: number | null
  notes: string | null
  items: DeliverItemInput[]
}

export interface AllocationRequest {
  method: string
  freight_amount: number
  freight_cost_ids: string[]
}

export interface AllocationLine {
  shipment_item_id: string
  item_type: string
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  batch_id: string | null
  quantity_shipped: DecimalValue
  unit_value_amount: DecimalValue
  weight_gram: DecimalValue
  volume_cubic_centimeter: DecimalValue
  weight: DecimalValue
  portion_percent: DecimalValue
  allocated_cost_amount: DecimalValue
  unit_cost_increase: DecimalValue
}

export interface AllocationResult {
  method: string
  freight_amount: DecimalValue
  total_weight: DecimalValue
  lines: AllocationLine[]
}

export interface DeliveryAuditRow {
  id: number
  entity_type: string
  entity_id: string
  document_number: string
  action: string
  actor_user_id: string | null
  actor_name: string | null
  outlet_id: number | null
  outlet_name: string | null
  reason: string | null
  old_values: Record<string, unknown> | null
  new_values: Record<string, unknown> | null
  created_at: string
}

export interface DeliveryAuditFilter {
  search?: string
  entity_type?: string
  action?: string
  outlet_id?: number | ''
  date_from?: string
  date_to?: string
  page?: number
  limit?: number
}
