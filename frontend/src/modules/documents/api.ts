import axios from 'axios'
import { apiClient, type ApiEnvelope } from '../../api/client'
import type {
  DocumentTemplate,
  DocumentType,
  DuplicateTemplateInput,
  PublicVerificationDTO,
  RecordSignaturePayload,
  RenderResponse,
  SignatureRecord,
  TemplateFilter,
  TemplateInput,
} from './types'

const publicBaseUrl = (import.meta.env.VITE_API_BASE_URL as string | undefined) || '/api/v1'

const publicClient = axios.create({
  baseURL: publicBaseUrl,
  timeout: 15000,
  headers: {
    'Content-Type': 'application/json',
  },
})

export const documentsApi = {
  listTypes: async () => {
    const res = await apiClient.get<ApiEnvelope<DocumentType[]>>('/documents/types')
    return res.data.data ?? []
  },
  listTemplates: async (filter: TemplateFilter = {}) => {
    const params: Record<string, string | number | boolean> = {}
    Object.entries(filter).forEach(([key, value]) => {
      if (value !== undefined && value !== null && value !== '') {
        params[key] = value as string | number | boolean
      }
    })
    const res = await apiClient.get<ApiEnvelope<DocumentTemplate[]>>('/documents/templates', { params })
    return res.data.data ?? []
  },
  getTemplate: async (id: number) => {
    const res = await apiClient.get<ApiEnvelope<DocumentTemplate>>(`/documents/templates/${id}`)
    return res.data.data
  },
  createTemplate: async (input: TemplateInput) => {
    const res = await apiClient.post<ApiEnvelope<DocumentTemplate>>('/documents/templates', input)
    return res.data.data
  },
  duplicateTemplate: async (id: number, input: DuplicateTemplateInput) => {
    const res = await apiClient.post<ApiEnvelope<DocumentTemplate>>(`/documents/templates/${id}/duplicate`, input)
    return res.data.data
  },
  updateTemplate: async (id: number, input: TemplateInput) => {
    const res = await apiClient.put<ApiEnvelope<DocumentTemplate>>(`/documents/templates/${id}`, input)
    return res.data.data
  },
  setDefault: async (id: number) => {
    const res = await apiClient.post<ApiEnvelope<DocumentTemplate>>(`/documents/templates/${id}/set-default`)
    return res.data.data
  },
  restoreSystemDefault: async (id: number) => {
    const res = await apiClient.post<ApiEnvelope<DocumentTemplate>>(`/documents/templates/${id}/restore-system-default`)
    return res.data.data
  },
  deleteTemplate: async (id: number) => {
    await apiClient.delete<ApiEnvelope<null>>(`/documents/templates/${id}`)
  },
  previewSample: async (id: number, override?: Partial<TemplateInput>) => {
    const res = await apiClient.post<ApiEnvelope<RenderResponse>>(`/documents/templates/${id}/preview-sample`, override ?? {})
    return res.data.data
  },
  render: async (docType: string, sourceRef: string, mode: 'live' | 'archive' = 'live') => {
    const res = await apiClient.get<ApiEnvelope<RenderResponse>>(
      `/documents/${encodeURIComponent(docType)}/${encodeURIComponent(sourceRef)}/render`,
      { params: { mode } },
    )
    return res.data.data
  },
  snapshot: async (docType: string, sourceRef: string) => {
    const res = await apiClient.post<ApiEnvelope<RenderResponse>>(
      `/documents/${encodeURIComponent(docType)}/${encodeURIComponent(sourceRef)}/snapshot`,
    )
    return res.data.data
  },
  recordSignature: async (snapshotId: string, payload: RecordSignaturePayload) => {
    const res = await apiClient.post<ApiEnvelope<SignatureRecord>>(
      `/documents/snapshots/${encodeURIComponent(snapshotId)}/signatures`,
      payload,
    )
    return res.data.data
  },
  auditAccess: async (
    docType: string,
    sourceRef: string,
    payload: { action: 'PREVIEW' | 'PRINT' | 'DOWNLOAD_PDF' | 'COPY_TEXT'; snapshot_id?: string; notes?: string },
  ) => {
    await apiClient.post(`/documents/${encodeURIComponent(docType)}/${encodeURIComponent(sourceRef)}/audit-access`, payload)
  },
  publicVerify: async (token: string) => {
    const res = await publicClient.get<ApiEnvelope<PublicVerificationDTO>>(
      `/public/verify/${encodeURIComponent(token)}`,
    )
    return res.data.data
  },
}
