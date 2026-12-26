import { apiClient, type ApiEnvelope } from './client'
import type {
  AccessibleOutlet,
  CreateUserPayload,
  EmployeeSearchItem,
  EmployeeSearchParams,
  LinkStatus,
  LoginPayload,
  LoginResponse,
  MeResponse,
  ModulePermissionGroup,
  RoleScope,
  RoleDetail,
  RoleFormPayload,
  RoleSummary,
  SessionInfo,
  UpdateUserPayload,
  UserDetail,
  UserListItem,
  UserType,
} from '../types/iam'

export const authApi = {
  login: async (payload: LoginPayload) => {
    const res = await apiClient.post<ApiEnvelope<LoginResponse>>('/auth/login', payload)
    return res.data.data
  },
  refresh: async () => {
    const res = await apiClient.post<ApiEnvelope<LoginResponse>>('/auth/refresh', {})
    return res.data.data
  },
  logout: async () => {
    const res = await apiClient.post<ApiEnvelope<null>>('/auth/logout', {})
    return res.data
  },
  me: async () => {
    const res = await apiClient.get<ApiEnvelope<MeResponse>>('/auth/me')
    return res.data.data
  },
  mySessions: async () => {
    const res = await apiClient.get<ApiEnvelope<SessionInfo[]>>('/auth/me/sessions')
    return res.data.data
  },
  revokeMySession: async (sessionId: string) => {
    const res = await apiClient.delete<ApiEnvelope<null>>(`/auth/me/sessions/${sessionId}`)
    return res.data
  },
}

export const iamRolesApi = {
  getGroupedPermissions: async () => {
    const res = await apiClient.get<ApiEnvelope<ModulePermissionGroup[]>>('/iam/permissions/grouped')
    return res.data.data
  },
  listRoles: async (params: { role_scope?: RoleScope | '' } = {}) => {
    const query: Record<string, string> = {}
    if (params.role_scope) query.role_scope = params.role_scope
    const res = await apiClient.get<ApiEnvelope<RoleSummary[]>>('/iam/roles', { params: query })
    return res.data.data
  },
  getRole: async (id: number) => {
    const res = await apiClient.get<ApiEnvelope<RoleDetail>>(`/iam/roles/${id}`)
    return res.data.data
  },
  createRole: async (payload: RoleFormPayload) => {
    const res = await apiClient.post<ApiEnvelope<RoleDetail>>('/iam/roles', payload)
    return res.data.data
  },
  updateRole: async (id: number, payload: RoleFormPayload) => {
    const res = await apiClient.put<ApiEnvelope<RoleDetail>>(`/iam/roles/${id}`, payload)
    return res.data.data
  },
  deleteRole: async (id: number) => {
    const res = await apiClient.delete<ApiEnvelope<null>>(`/iam/roles/${id}`)
    return res.data
  },
}

export interface ListUsersParams {
  search?: string
  is_active?: 'true' | 'false' | ''
  user_type?: UserType | ''
  link_status?: LinkStatus | ''
  expired?: 'true' | 'false' | ''
  page?: number
  limit?: number
}

export const iamUsersApi = {
  listUsers: async (params: ListUsersParams) => {
    const cleanParams: Record<string, string | number> = {
      page: params.page ?? 1,
      limit: params.limit ?? 15,
    }
    if (params.search?.trim()) {
      cleanParams.q = params.search.trim()
    }
    if (params.is_active === 'true' || params.is_active === 'false') {
      cleanParams.is_active = params.is_active
    }
    if (params.user_type) {
      cleanParams.user_type = params.user_type
    }
    if (params.link_status) {
      cleanParams.link_status = params.link_status
    }
    if (params.expired === 'true' || params.expired === 'false') {
      cleanParams.expired = params.expired
    }
    const res = await apiClient.get<ApiEnvelope<UserListItem[]>>('/iam/users', { params: cleanParams })
    return res.data
  },
  searchEmployees: async (params: EmployeeSearchParams = {}) => {
    const query: Record<string, string | number | boolean> = {
      limit: params.limit ?? 15,
    }
    if (params.q && params.q.trim() !== '') query.q = params.q.trim()
    if (typeof params.unlinked_only === 'boolean') query.unlinked_only = params.unlinked_only
    if (params.include_user_id) query.include_user_id = params.include_user_id
    if (typeof params.offset === 'number') query.offset = params.offset
    if (typeof params.page === 'number') query.page = params.page
    const res = await apiClient.get<ApiEnvelope<EmployeeSearchItem[]>>('/iam/employees/search', { params: query })
    return {
      items: res.data.data ?? [],
      meta: res.data.meta,
    }
  },
  getUser: async (id: string) => {
    const res = await apiClient.get<ApiEnvelope<UserDetail>>(`/iam/users/${id}`)
    return res.data.data
  },
  createUser: async (payload: CreateUserPayload) => {
    const res = await apiClient.post<ApiEnvelope<UserDetail>>('/iam/users', payload)
    return res.data.data
  },
  updateUser: async (id: string, payload: UpdateUserPayload) => {
    const res = await apiClient.put<ApiEnvelope<UserDetail>>(`/iam/users/${id}`, payload)
    return res.data.data
  },
  listUserSessions: async (id: string) => {
    const res = await apiClient.get<ApiEnvelope<SessionInfo[]>>(`/iam/users/${id}/sessions`)
    return res.data.data
  },
  revokeAllUserSessions: async (id: string) => {
    const res = await apiClient.post<ApiEnvelope<{ revoked_count: number }>>(`/iam/users/${id}/revoke-sessions`, {})
    return res.data.data
  },
  listOutlets: async () => {
    const res = await apiClient.get<ApiEnvelope<AccessibleOutlet[]>>('/iam/outlets')
    return res.data.data
  },
}
