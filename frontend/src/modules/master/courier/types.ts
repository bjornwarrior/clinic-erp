// Kontrak data master kurir & logistik.
export type CourierType = 'INTERNAL' | 'EXTERNAL'

export interface Courier {
  id: number
  code: string
  name: string
  courier_type: string
  contact_person_name: string | null
  phone_number: string | null
  email_address: string | null
  driver_name: string | null
  driver_phone: string | null
  vehicle_plate_number: string | null
  vehicle_type: string | null
  outlet_id: number | null
  outlet_name: string | null
  is_active: boolean
  created_at: string
  updated_at: string
}

export interface CreateCourierPayload {
  code: string
  name: string
  courier_type: string
  contact_person_name: string | null
  phone_number: string | null
  email_address: string | null
  driver_name: string | null
  driver_phone: string | null
  vehicle_plate_number: string | null
  vehicle_type: string | null
  outlet_id: number | null
  is_active: boolean
}

export type UpdateCourierPayload = CreateCourierPayload

export interface ListCourierFilter {
  search?: string
  page?: number
  limit?: number
  sort_by?: string
  sort_order?: 'asc' | 'desc'
  is_active?: boolean | ''
  courier_type?: string
  outlet_id?: number | ''
}
