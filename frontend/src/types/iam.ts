export type DataScope = 'GLOBAL' | 'OUTLET' | 'SELF'
export type UserType = 'INTERNAL' | 'EXTERNAL'
export type RoleScope = 'INTERNAL' | 'EXTERNAL'
export type LinkStatus = 'LINKED' | 'UNLINKED'
export type ExternalPartyType = 'VENDOR' | 'COURIER' | 'AUDITOR' | 'PATIENT' | 'OTHER'

export interface LinkedEmployee {
  id: string
  full_name: string
  employee_number: string
  position_name: string
  outlet_name: string
  email?: string | null
  is_active: boolean
}

export interface EmployeeSearchItem {
  employee_id: string
  full_name: string
  employee_number: string
  position_name: string
  department_name: string
  outlet_name: string
  email: string
  is_active: boolean
  linked_user_id: string | null
  linked_username: string | null
  linked_email: string | null
}

export interface EmployeeSearchParams {
  q?: string
  unlinked_only?: boolean
  include_user_id?: string
  limit?: number
  offset?: number
  page?: number
}

export interface ApiEnvelope<T> {
  success: boolean
  message: string
  data: T
  error?: unknown
  meta?: PaginationMeta
}

export interface PaginationMeta {
  page: number
  limit: number
  total_items: number
  total_pages: number
  summary?: Record<string, number>
}

export interface UserProfile {
  id: string
  employee_id: number | null
  user_type: UserType
  external_party_type: ExternalPartyType | string | null
  external_party_ref: string | null
  linked_employee: LinkedEmployee | null
  username: string
  email: string
  phone: string | null
  full_name: string
  is_active: boolean
  must_change_password: boolean
  access_expires_at: string | null
  last_login_at: string | null
  created_at: string
  updated_at: string
}

export interface UserRoleAssignment {
  id: number
  role_id: number
  role_code: string
  role_name: string
  data_scope: DataScope
  outlet_id: number | null
  outlet_code: string | null
  outlet_name: string | null
}

export interface AccessibleOutlet {
  id: number
  code: string
  name: string
  outlet_type: string
  is_headquarters: boolean
  is_active: boolean
}

export interface MeResponse {
  profile: UserProfile
  roles: UserRoleAssignment[]
  permissions: string[]
  accessible_outlets: AccessibleOutlet[]
  active_outlet_id: number | null
  effective_scope: DataScope
  has_global_role: boolean
}

export interface LoginPayload {
  identifier: string
  password: string
  device_info?: string
  force_takeover?: boolean
}

export interface ActiveSessionInfo {
  id: string
  device_info: string | null
  user_agent: string | null
  ip_address: string | null
  last_used_at: string
  created_at: string
}

export interface SessionLimitPayload {
  error_code: 'SESSION_LIMIT_REACHED'
  max_active_sessions: number
  active_sessions: ActiveSessionInfo[]
}

export interface LoginResponse {
  access_token: string
  token_type: string
  expires_in: number
  user: MeResponse
}

export interface SessionInfo {
  id: string
  device_info: string | null
  user_agent: string | null
  ip_address: string | null
  last_used_at: string
  expires_at: string
  created_at: string
  is_current: boolean
}

export interface PermissionItem {
  id: number
  code: string
  module: string
  resource: string
  action: string
  name: string
  description: string
}

export interface ResourcePermissionGroup {
  resource: string
  label: string
  permissions: PermissionItem[]
}

export interface ModulePermissionGroup {
  module: string
  label: string
  resources: ResourcePermissionGroup[]
}

export interface RoleSummary {
  id: number
  code: string
  name: string
  data_scope: DataScope
  max_active_sessions: number | null
  description: string | null
  is_system: boolean
  is_active: boolean
  role_scope: RoleScope
  is_internal: boolean
  user_count: number
  permission_count: number
  created_at: string
  updated_at: string
}

export interface RoleDetail extends RoleSummary {
  permission_ids: number[]
}

export interface RoleFormPayload {
  code: string
  name: string
  data_scope: DataScope
  role_scope: RoleScope
  max_active_sessions: number | null
  description: string | null
  is_active: boolean
  permission_ids: number[]
}

export interface UserRoleBadge {
  role_id: number
  role_code: string
  role_name: string
  outlet_id: number | null
  outlet_code: string | null
  outlet_name: string | null
}

export interface UserListItem {
  id: string
  username: string
  email: string
  phone: string | null
  full_name: string
  user_type: UserType
  external_party_type: ExternalPartyType | string | null
  external_party_ref: string | null
  linked_employee: LinkedEmployee | null
  is_active: boolean
  must_change_password: boolean
  access_expires_at: string | null
  last_login_at: string | null
  created_at: string
  roles: UserRoleBadge[]
  active_session_count: number
}

export interface UserDetail {
  profile: UserProfile
  linked_employee?: LinkedEmployee | null
  roles: UserRoleAssignment[]
  active_sessions: SessionInfo[]
}

export interface UserRoleInput {
  role_id: number
  outlet_id: number | null
}

export interface CreateUserPayload {
  employee_id?: string | null
  user_type?: UserType
  external_party_type?: ExternalPartyType | string | null
  external_party_ref?: string | null
  username: string
  email: string
  phone?: string | null
  password: string
  full_name: string
  is_active: boolean
  must_change_password: boolean
  access_expires_at?: string | null
  roles: UserRoleInput[]
}

export interface UpdateUserPayload {
  employee_id?: string | null
  user_type?: UserType
  external_party_type?: ExternalPartyType | string | null
  external_party_ref?: string | null
  email: string
  phone?: string | null
  password?: string
  full_name: string
  is_active: boolean
  must_change_password: boolean
  access_expires_at?: string | null
  roles: UserRoleInput[]
}
