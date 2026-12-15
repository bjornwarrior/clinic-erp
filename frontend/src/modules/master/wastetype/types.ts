export interface WasteType {
  id: number
  code: string
  name: string
  waste_class: string
  hazard_classification: string
  max_storage_days: number
  default_unit_code: string
  handling_instructions: string
  is_active: boolean
  created_at: string
  updated_at: string
}

export interface CreateWasteTypePayload {
  code: string
  name: string
  waste_class: string
  hazard_classification: string
  max_storage_days: number
  default_unit_code: string
  handling_instructions: string
  is_active: boolean
}

export type UpdateWasteTypePayload = CreateWasteTypePayload

export interface ListWasteTypeFilter {
  search?: string
  page?: number
  limit?: number
  sort_by?: string
  sort_order?: 'asc' | 'desc'
  is_active?: boolean | ''
  hazard_classification?: string
}

export interface WasteContainerType {
  id: number
  code: string
  name: string
  description: string
  is_active: boolean
  created_at: string
  updated_at: string
}

export interface CreateWasteContainerTypePayload {
  code: string
  name: string
  description: string
  is_active: boolean
}

export type UpdateWasteContainerTypePayload = CreateWasteContainerTypePayload

export interface ListWasteContainerTypeFilter {
  search?: string
  page?: number
  limit?: number
  sort_by?: string
  sort_order?: 'asc' | 'desc'
  is_active?: boolean | ''
}
