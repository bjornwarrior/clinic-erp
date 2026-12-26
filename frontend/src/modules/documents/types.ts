export interface PlaceholderDef {
  key: string
  label: string
}

export interface ColumnDef {
  key: string
  label: string
  align?: string
}

export interface LabelValue {
  label: string
  value: string
}

export interface PartyBlock {
  name: string
  code?: string
  legal_name?: string
  address?: string
  phone?: string
  email?: string
  tax_id?: string
  contact?: string
}

export interface DocumentSection {
  key: string
  title: string
  layout: string
  fields?: LabelValue[]
  columns?: ColumnDef[]
  rows?: Array<Record<string, unknown>>
  text?: string
}

export interface NormalizedDocumentData {
  document_number: string
  document_date: string
  status_label: string
  company_id: number
  outlet_id: number
  company: PartyBlock
  outlet: PartyBlock
  counterparty?: PartyBlock
  photo_ref?: string
  meta_fields: LabelValue[]
  sections?: DocumentSection[]
  columns?: ColumnDef[]
  rows?: Array<Record<string, unknown>>
  totals?: LabelValue[]
  notes?: string
  signatories?: Record<string, string>
  placeholders?: Record<string, string>
  summary_amount?: string
}

export interface DocumentType {
  id: number
  code: string
  name: string
  module: string
  required_permission: string
  default_render_mode: string
  is_public_verifiable: boolean
  public_masking_policy: string
  available_placeholders: PlaceholderDef[]
  available_columns: ColumnDef[]
  supports_copy_text: boolean
  is_system: boolean
  is_active: boolean
  created_at: string
  updated_at: string
}

export interface Signatory {
  id?: number
  template_id?: number
  slot_key: string
  label: string
  role_hint: string | null
  signer_source: string
  is_required: boolean
  sort_order: number
}

export interface SignatoryInput {
  slot_key: string
  label: string
  role_hint: string | null
  signer_source: string
  is_required: boolean
  sort_order: number
}

export interface LayoutConfig {
  paper_size?: 'A4' | 'A5' | '80mm' | string
  orientation?: 'portrait' | 'landscape' | string
  margin_mm?: {
    top?: number
    right?: number
    bottom?: number
    left?: number
  }
  show_logo?: boolean
  show_company_header?: boolean
  show_qr_verification?: boolean
  show_copy_watermark?: boolean
  show_page_number?: boolean
  show_printed_meta?: boolean
}

export interface DocumentTemplate {
  id: number
  document_type_id: number
  document_type_code: string
  document_type_name: string
  source_system_template_id: number | null
  has_system_update: boolean
  company_id: number | null
  company_name?: string | null
  outlet_id: number | null
  outlet_name?: string | null
  template_code: string
  name: string
  version: number
  header_text: string | null
  title_template: string
  subtitle_template: string | null
  body_intro_text: string | null
  body_closing_text: string | null
  is_need_consent: boolean
  consent_title: string | null
  consent_text: string | null
  footer_text: string | null
  end_note_text: string | null
  is_need_sign: boolean
  layout_config: LayoutConfig | null
  columns_config: unknown
  is_system: boolean
  is_default: boolean
  is_active: boolean
  effective_from: string
  created_by: string | null
  updated_by: string | null
  created_at: string
  updated_at: string
  signatories: Signatory[]
}

export interface TemplateInput {
  document_type_code: string
  company_id: number | null
  outlet_id: number | null
  template_code: string
  name: string
  header_text: string | null
  title_template: string
  subtitle_template: string | null
  body_intro_text: string | null
  body_closing_text: string | null
  is_need_consent: boolean
  consent_title: string | null
  consent_text: string | null
  footer_text: string | null
  end_note_text: string | null
  is_need_sign: boolean
  layout_config: LayoutConfig | null
  columns_config: unknown
  is_system?: boolean
  is_default?: boolean
  is_active?: boolean
  signatories: SignatoryInput[]
}

export interface DuplicateTemplateInput {
  template_code?: string
  name?: string
  company_id?: number | null
  outlet_id?: number | null
  is_default?: boolean
}

export interface TemplateFilter {
  document_type_code?: string
  company_id?: number
  outlet_id?: number
  is_system?: boolean
  is_active?: boolean
  search?: string
  sort_by?: string
  sort_dir?: string
}

export interface RenderedSignatory {
  slot_key: string
  label: string
  role_hint: string
  signer_source: string
  is_required: boolean
  sort_order: number
  signer_name: string
}

export interface SignatureRecord {
  id: string
  snapshot_id: string
  slot_key: string
  signer_user_id?: string | null
  assigned_user_id?: string | null
  captured_by_user_id?: string | null
  captured_by_name?: string
  signing_mode?: 'SELF_DEVICE' | 'SHARED_DEVICE' | string
  capture_method?: 'DRAW' | 'UPLOAD' | 'NONE' | string | null
  has_image?: boolean
  signature_sha256?: string | null
  signer_name: string
  signer_role?: string
  signature_status: 'SIGNED' | 'REFUSED_TO_SIGN' | 'PENDING' | string
  consent_accepted: boolean
  notes?: string
  signed_at: string
}

export type SignatureCaptureMethod = 'DRAW' | 'UPLOAD' | 'NONE'

export interface RecordSignaturePayload {
  slot_key: string
  signature_status: 'SIGNED' | 'REFUSED_TO_SIGN' | 'PENDING'
  signing_mode?: 'SELF_DEVICE' | 'SHARED_DEVICE'
  capture_method?: SignatureCaptureMethod
  signer_name?: string
  signer_role?: string
  consent_accepted?: boolean
  notes?: string
  image?: File | Blob | null
}

export interface SignerOption {
  employee_id: string
  user_id: string | null
  full_name: string
  employee_number: string
  position_name: string
  department_name: string
  outlet_name: string
  has_erp_account: boolean
  role_badge: string
  is_active: boolean
}

export interface SignerSearchParams {
  q?: string
  signer_source?: string
  company_id?: number
  outlet_id?: number
  strict_role?: boolean
  limit?: number
  offset?: number
  page?: number
}

export interface AssignSignatoryPayload {
  assigned_user_id?: string | null
  employee_id?: string | null
  signer_name?: string
  signer_role?: string
}

export interface PendingSignatureItem {
  snapshot_id: string
  document_type_code: string
  document_type_name: string
  module: string
  document_number: string
  source_document_ref: string
  slot_key: string
  slot_label: string
  is_required: boolean
  company_name: string
  outlet_name: string
  issued_at: string
  signer_name: string
  signer_role: string
}

export interface PendingSignatureSummary {
  pending_count: number
  required_count: number
  optional_count: number
}

export interface PendingSignatureFilter {
  q?: string
  doc_type?: string
  module?: string
  page?: number
  limit?: number
}

export interface PaginatedResult<T, M = Record<string, unknown>> {
  items: T[]
  meta?: (M & {
    page?: number
    limit?: number
    total_items?: number
    total_pages?: number
    total?: number
  }) | null
}

export interface RenderedTemplate {
  id: number
  template_code: string
  name: string
  version: number
  is_system: boolean
  company_id: number | null
  outlet_id: number | null
  header_text: string
  title: string
  subtitle: string
  body_intro_text: string
  body_closing_text: string
  is_need_consent: boolean
  consent_title: string
  consent_text: string
  footer_text: string
  end_note_text: string
  is_need_sign: boolean
  layout_config: LayoutConfig | null
  columns_config: unknown
  signatories: RenderedSignatory[]
}

export interface SnapshotMeta {
  id: string
  document_number: string
  template_id: number
  template_version: number
  verification_status: string
  verification_url?: string
  issued_at: string
  print_count: number
  last_printed_at?: string | null
  is_copy: boolean
  content_sha256?: string
  issued_by?: string | null
}

export interface SignatureCompletionSummary {
  pending_count: number
  signed_count: number
  refused_count: number
  required_remaining: number
  completion_status: string
}

export interface RenderResponse {
  document_type: DocumentType
  resolved_template: RenderedTemplate
  data: NormalizedDocumentData
  copy_text: string
  snapshot_meta?: SnapshotMeta | null
  verification_url?: string
  signatures?: SignatureRecord[]
  is_copy: boolean
  pending_count?: number
  signed_count?: number
  refused_count?: number
  required_remaining?: number
  completion_status?: string
  completion_summary?: SignatureCompletionSummary | null
}

export interface PublicSignatoryItem {
  label: string
  name: string
  role?: string
  status: string
}

export interface PublicVerificationDTO {
  verification_status: 'ACTIVE' | 'REVOKED' | 'SUPERSEDED' | string
  status_label: string
  document_type_name: string
  document_number: string
  company_name: string
  outlet_name?: string
  issued_date: string
  template_version: number
  fingerprint_short: string
  summary_amount?: string
  revoked_reason?: string
  revoked_date?: string
  signatories?: PublicSignatoryItem[]
  verified_at: string
}
