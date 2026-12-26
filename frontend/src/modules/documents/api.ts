import axios from 'axios'
import { apiClient, extractErrorMessage, type ApiEnvelope } from '../../api/client'
import type {
  AssignSignatoryPayload,
  DocumentTemplate,
  DocumentType,
  DuplicateTemplateInput,
  PaginatedResult,
  PendingSignatureFilter,
  PendingSignatureItem,
  PendingSignatureSummary,
  PublicVerificationDTO,
  RecordSignaturePayload,
  RenderResponse,
  SignatureRecord,
  SignerOption,
  SignerSearchParams,
  TemplateFilter,
  TemplateInput,
} from './types'

export interface DocumentPdfDownload {
  blob: Blob
  filename: string
}

function sanitizePdfFilename(raw: string, fallback: string): string {
  const cleaned = raw
    .replace(/[\r\n\t]/g, ' ')
    .replace(/[\\/]/g, '-')
    .replace(/\.\.+/g, '-')
    .replace(/[^A-Za-z0-9._-]+/g, '-')
    .replace(/^[.-]+|[.-]+$/g, '')
    .slice(0, 120)
  const base = cleaned || fallback
  return /\.pdf$/i.test(base) ? base : `${base}.pdf`
}

function pdfFallbackFilename(docType: string, sourceRef: string): string {
  return sanitizePdfFilename(
    `${docType}-${sourceRef}`.replace(/[^A-Za-z0-9_-]+/g, '-'),
    'dokumen',
  )
}

export function pdfFilenameFromContentDisposition(
  header: string | undefined,
  docType: string,
  sourceRef: string,
): string {
  const fallback = pdfFallbackFilename(docType, sourceRef)
  if (!header) return fallback
  const utf8Match = header.match(/filename\*\s*=\s*UTF-8''([^;]+)/i)
  const plainMatch = header.match(/filename\s*=\s*"?([^";\r\n]+)"?/i)
  const raw = plainMatch?.[1] ?? utf8Match?.[1] ?? ''
  if (!raw) return fallback
  let decoded = raw
  try {
    decoded = decodeURIComponent(raw)
  } catch {
    decoded = raw
  }
  return sanitizePdfFilename(decoded, fallback)
}

export function triggerBlobDownload(blob: Blob, filename: string) {
  const objectUrl = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = objectUrl
  anchor.download = filename
  anchor.rel = 'noopener'
  anchor.style.display = 'none'
  document.body.appendChild(anchor)
  anchor.click()
  anchor.remove()
  window.setTimeout(() => URL.revokeObjectURL(objectUrl), 1000)
}

export async function extractPdfErrorMessage(err: unknown, fallback: string): Promise<string> {
  if (axios.isAxiosError(err)) {
    const status = err.response?.status
    const data = err.response?.data
    let serverMessage = ''
    if (data instanceof Blob) {
      try {
        const text = await data.text()
        const parsed = JSON.parse(text) as { message?: unknown }
        if (typeof parsed?.message === 'string') serverMessage = parsed.message
      } catch {
        serverMessage = ''
      }
    } else if (data && typeof data === 'object' && typeof (data as { message?: unknown }).message === 'string') {
      serverMessage = (data as { message: string }).message
    }
    if (serverMessage) return serverMessage
    if (status === 503) {
      return 'Layanan pembuat PDF sedang tidak tersedia. Silakan coba lagi beberapa saat.'
    }
    if (status === 504) {
      return 'Pembuatan PDF melebihi batas waktu. Silakan coba lagi.'
    }
    if (status === 413) {
      return 'Dokumen terlalu besar untuk dibuat PDF.'
    }
  }
  return extractErrorMessage(err, fallback)
}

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
    const form = new FormData()
    form.append('slot_key', payload.slot_key)
    form.append('signature_status', payload.signature_status)
    if (payload.signing_mode) form.append('signing_mode', payload.signing_mode)
    if (payload.capture_method) form.append('capture_method', payload.capture_method)
    if (payload.signer_name) form.append('signer_name', payload.signer_name)
    if (payload.signer_role) form.append('signer_role', payload.signer_role)
    if (payload.consent_accepted !== undefined) {
      form.append('consent_accepted', payload.consent_accepted ? 'true' : 'false')
    }
    if (payload.notes) form.append('notes', payload.notes)
    if (payload.image) {
      const fileName = payload.image instanceof File ? payload.image.name : 'tanda-tangan.png'
      form.append('file', payload.image, fileName)
    }
    const res = await apiClient.post<ApiEnvelope<SignatureRecord>>(
      `/documents/snapshots/${encodeURIComponent(snapshotId)}/signatures`,
      form,
    )
    return res.data.data
  },
  fetchSignatureImageBlob: async (signatureId: string) => {
    const res = await apiClient.get<Blob>(
      `/documents/signatures/${encodeURIComponent(signatureId)}/image`,
      { responseType: 'blob' },
    )
    return res.data
  },
  downloadPdf: async (docType: string, sourceRef: string): Promise<DocumentPdfDownload> => {
    const res = await apiClient.get<Blob>(
      `/documents/${encodeURIComponent(docType)}/${encodeURIComponent(sourceRef)}/pdf`,
      { responseType: 'blob' },
    )
    return {
      blob: res.data,
      filename: pdfFilenameFromContentDisposition(
        res.headers['content-disposition'] as string | undefined,
        docType,
        sourceRef,
      ),
    }
  },
  searchSigners: async (params: SignerSearchParams = {}): Promise<PaginatedResult<SignerOption>> => {
    const query: Record<string, string | number | boolean> = {}
    if (params.q && params.q.trim() !== '') query.q = params.q.trim()
    if (params.signer_source) query.signer_source = params.signer_source
    if (typeof params.company_id === 'number' && params.company_id > 0) query.company_id = params.company_id
    if (typeof params.outlet_id === 'number' && params.outlet_id > 0) query.outlet_id = params.outlet_id
    if (typeof params.strict_role === 'boolean') query.strict_role = params.strict_role
    if (typeof params.limit === 'number') query.limit = params.limit
    if (typeof params.offset === 'number') query.offset = params.offset
    if (typeof params.page === 'number') query.page = params.page
    const res = await apiClient.get<ApiEnvelope<SignerOption[]>>('/documents/signers/search', { params: query })
    return {
      items: res.data.data ?? [],
      meta: res.data.meta as PaginatedResult<SignerOption>['meta'],
    }
  },
  assignSignatory: async (snapshotId: string, slotKey: string, payload: AssignSignatoryPayload) => {
    const res = await apiClient.put<ApiEnvelope<SignatureRecord>>(
      `/documents/snapshots/${encodeURIComponent(snapshotId)}/signatories/${encodeURIComponent(slotKey)}`,
      payload,
    )
    return res.data.data
  },
  pendingSignatures: async (
    filter: PendingSignatureFilter = {},
  ): Promise<PaginatedResult<PendingSignatureItem, { summary?: PendingSignatureSummary }>> => {
    const params: Record<string, string | number> = {}
    if (filter.q && filter.q.trim() !== '') params.q = filter.q.trim()
    if (filter.doc_type) params.doc_type = filter.doc_type
    if (filter.module) params.module = filter.module
    if (typeof filter.page === 'number') params.page = filter.page
    if (typeof filter.limit === 'number') params.limit = filter.limit
    const res = await apiClient.get<ApiEnvelope<PendingSignatureItem[]>>('/documents/pending-signatures', { params })
    return {
      items: res.data.data ?? [],
      meta: res.data.meta as PaginatedResult<PendingSignatureItem, { summary?: PendingSignatureSummary }>['meta'],
    }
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
