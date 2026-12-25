import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ArrowDown,
  ArrowLeft,
  ArrowUp,
  CheckCircle2,
  Copy,
  Eye,
  FileText,
  Pencil,
  Plus,
  RefreshCw,
  RotateCcw,
  Save,
  Search,
  ShieldCheck,
  Trash2,
  Undo2,
} from 'lucide-react'
import { type Dispatch, type SetStateAction, useEffect, useMemo, useRef, useState } from 'react'
import { apiClient, extractErrorMessage, type ApiEnvelope } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { useToast } from '../../components/ui/ToastProvider'
import { useAuth } from '../../contexts/auth-context'
import { formatDateTime } from '../catalog/format'
import {
  Alert,
  Badge,
  Button,
  EmptyState,
  Field,
  LoadingBlock,
  PageHeader,
  SectionCard,
  SelectInput,
  TextArea,
  TextInput,
  Toggle,
} from '../catalog/ui'
import { ConfirmActionModal } from '../purchasing/components/ConfirmActionModal'
import { documentsApi } from './api'
import { DocumentSheet, DocumentSheetFrame } from './DocumentSheet'
import {
  humanizeKey,
  maskingPolicyLabel,
  ORIENTATION_OPTIONS,
  PAPER_SIZE_OPTIONS,
  renderModeLabel,
  SIGNER_SOURCE_OPTIONS,
  templateScopeLabel,
} from './format'
import type {
  ColumnDef,
  DocumentTemplate,
  DocumentType,
  LayoutConfig,
  TemplateInput,
} from './types'

interface OutletScopeOption {
  id: number
  code?: string | null
  name?: string | null
  company_id?: number | null
  company_name?: string | null
}

interface CompanyScopeOption {
  id: number
  name: string
}

interface ScopeOptionState {
  companies: CompanyScopeOption[]
  outlets: OutletScopeOption[]
}

type EditorTab = 'content' | 'layout' | 'columns' | 'signatures'
type DetailViewMode = 'split' | 'editor' | 'preview'

const MODULE_LABELS: Record<string, string> = {
  inventory: 'Inventaris',
  purchasing: 'Pengadaan',
  delivery: 'Pengiriman',
  waste: 'Limbah',
  accounting: 'Akuntansi',
  hr: 'SDM',
  attendance: 'Presensi',
  master: 'Master Data',
}

function useDebouncedValue<T>(value: T, delayMs = 550): T {
  const [debounced, setDebounced] = useState(value)
  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(value), delayMs)
    return () => window.clearTimeout(timer)
  }, [value, delayMs])
  return debounced
}

function moduleLabel(value: string): string {
  return MODULE_LABELS[value.toLowerCase()] ?? humanizeKey(value)
}

interface EditorLayoutConfig {
  paper_size: string
  orientation: string
  margin_mm: { top: number; right: number; bottom: number; left: number }
  show_logo: boolean
  show_company_header: boolean
  show_qr_verification: boolean
  show_copy_watermark: boolean
  show_page_number: boolean
  show_printed_meta: boolean
}

function parseLayoutConfig(raw: LayoutConfig | null | undefined): EditorLayoutConfig {
  const margins = raw?.margin_mm ?? {}
  return {
    paper_size: raw?.paper_size || 'A4',
    orientation: raw?.orientation || 'portrait',
    margin_mm: {
      top: margins.top ?? 12,
      right: margins.right ?? 12,
      bottom: margins.bottom ?? 12,
      left: margins.left ?? 12,
    },
    show_logo: raw?.show_logo ?? true,
    show_company_header: raw?.show_company_header ?? true,
    show_qr_verification: raw?.show_qr_verification ?? true,
    show_copy_watermark: raw?.show_copy_watermark ?? true,
    show_page_number: raw?.show_page_number ?? true,
    show_printed_meta: raw?.show_printed_meta ?? true,
  }
}

function parseColumnsConfig(raw: unknown, available: ColumnDef[]): ColumnDef[] {
  if (Array.isArray(raw) && raw.length > 0) {
    const parsed = raw
      .filter((item): item is Record<string, unknown> => Boolean(item) && typeof item === 'object')
      .map((item) => ({
        key: String(item.key ?? ''),
        label: String(item.label ?? ''),
        align: typeof item.align === 'string' ? item.align : '',
      }))
      .filter((item) => item.key !== '')
    if (parsed.length > 0) return parsed
  }
  return available.map((column) => ({
    key: column.key,
    label: column.label,
    align: column.align ?? '',
  }))
}

interface EditorFormState {
  template_code: string
  name: string
  title_template: string
  subtitle_template: string
  header_text: string
  body_intro_text: string
  body_closing_text: string
  is_need_consent: boolean
  consent_title: string
  consent_text: string
  footer_text: string
  end_note_text: string
  is_need_sign: boolean
  is_active: boolean
  company_id: string
  outlet_id: string
  layout: EditorLayoutConfig
  columns: ColumnDef[]
  signatories: Array<{
    localKey: string
    slot_key: string
    label: string
    role_hint: string
    signer_source: string
    is_required: boolean
  }>
}

let signatoryLocalSeq = 1

function formFromTemplate(template: DocumentTemplate, availableColumns: ColumnDef[]): EditorFormState {
  const layout = parseLayoutConfig(template.layout_config)
  return {
    template_code: template.template_code,
    name: template.name,
    title_template: template.title_template,
    subtitle_template: template.subtitle_template ?? '',
    header_text: template.header_text ?? '',
    body_intro_text: template.body_intro_text ?? '',
    body_closing_text: template.body_closing_text ?? '',
    is_need_consent: template.is_need_consent,
    consent_title: template.consent_title ?? '',
    consent_text: template.consent_text ?? '',
    footer_text: template.footer_text ?? '',
    end_note_text: template.end_note_text ?? '',
    is_need_sign: template.is_need_sign,
    is_active: template.is_active,
    company_id: template.company_id === null ? '' : String(template.company_id),
    outlet_id: template.outlet_id === null ? '' : String(template.outlet_id),
    layout,
    columns: parseColumnsConfig(template.columns_config, availableColumns),
    signatories: template.signatories
      .slice()
      .sort((a, b) => a.sort_order - b.sort_order)
      .map((signatory) => ({
        localKey: `s-${signatoryLocalSeq++}`,
        slot_key: signatory.slot_key,
        label: signatory.label,
        role_hint: signatory.role_hint ?? '',
        signer_source: signatory.signer_source || 'MANUAL',
        is_required: signatory.is_required,
      })),
  }
}

function nullableText(value: string): string | null {
  const trimmed = value.trim()
  return trimmed === '' ? null : trimmed
}

function buildTemplateInput(
  template: DocumentTemplate,
  form: EditorFormState,
  documentType: DocumentType | undefined,
): TemplateInput {
  const availableColumnMap = new Map((documentType?.available_columns ?? []).map((item) => [item.key, item]))
  const columns = form.columns.map((column) => ({
    key: column.key,
    label: column.label.trim() || availableColumnMap.get(column.key)?.label || humanizeKey(column.key),
    align: column.align || 'left',
  }))
  const signatories = form.signatories.map((signatory, index) => ({
    slot_key: signatory.slot_key.trim(),
    label: signatory.label.trim(),
    role_hint: nullableText(signatory.role_hint),
    signer_source: signatory.signer_source || 'MANUAL',
    is_required: signatory.is_required,
    sort_order: index + 1,
  }))
  return {
    document_type_code: template.document_type_code,
    company_id: form.company_id === '' ? null : Number(form.company_id),
    outlet_id: form.outlet_id === '' ? null : Number(form.outlet_id),
    template_code: form.template_code.trim(),
    name: form.name.trim(),
    title_template: form.title_template.trim(),
    subtitle_template: nullableText(form.subtitle_template),
    header_text: nullableText(form.header_text),
    body_intro_text: nullableText(form.body_intro_text),
    body_closing_text: nullableText(form.body_closing_text),
    is_need_consent: form.is_need_consent,
    consent_title: nullableText(form.consent_title),
    consent_text: nullableText(form.consent_text),
    footer_text: nullableText(form.footer_text),
    end_note_text: nullableText(form.end_note_text),
    is_need_sign: form.is_need_sign,
    is_active: form.is_active,
    layout_config: {
      ...form.layout,
      margin_mm: {
        top: Math.max(0, Number(form.layout.margin_mm.top) || 0),
        right: Math.max(0, Number(form.layout.margin_mm.right) || 0),
        bottom: Math.max(0, Number(form.layout.margin_mm.bottom) || 0),
        left: Math.max(0, Number(form.layout.margin_mm.left) || 0),
      },
    },
    columns_config: columns,
    signatories,
  }
}

function validateTemplateForm(form: EditorFormState, documentType: DocumentType | undefined): string | null {
  if (!form.template_code.trim()) return 'Kode template wajib diisi.'
  if (form.template_code.trim().length > 60) return 'Kode template maksimal 60 karakter.'
  if (!form.name.trim()) return 'Nama template wajib diisi.'
  if (!form.title_template.trim()) return 'Judul dokumen wajib diisi.'
  if (form.outlet_id !== '' && form.company_id === '') {
    return 'Cabang hanya boleh dipilih bersama perusahaan.'
  }
  const allowed = new Set((documentType?.available_placeholders ?? []).map((item) => item.key))
  const textFields: Array<[string, string]> = [
    ['Judul', form.title_template],
    ['Subjudul', form.subtitle_template],
    ['Header', form.header_text],
    ['Pembuka', form.body_intro_text],
    ['Penutup', form.body_closing_text],
    ['Judul Persetujuan', form.consent_title],
    ['Teks Persetujuan', form.consent_text],
    ['Catatan Kaki', form.footer_text],
    ['Catatan Akhir', form.end_note_text],
  ]
  for (const [label, value] of textFields) {
    const matches = value.matchAll(/\{\{\s*([a-zA-Z0-9_]+)\s*\}\}/g)
    for (const match of matches) {
      if (!allowed.has(match[1])) {
        return `Placeholder {{${match[1]}}} pada kolom ${label} tidak tersedia untuk jenis dokumen ini.`
      }
    }
  }
  const seen = new Set<string>()
  for (const [index, signatory] of form.signatories.entries()) {
    const slotKey = signatory.slot_key.trim()
    if (!slotKey) return `Kunci slot tanda tangan baris ${index + 1} wajib diisi.`
    if (!signatory.label.trim()) return `Label tanda tangan baris ${index + 1} wajib diisi.`
    if (seen.has(slotKey)) return `Kunci slot tanda tangan ${slotKey} duplikat.`
    seen.add(slotKey)
  }
  return null
}

function useScopeOptions() {
  return useQuery({
    queryKey: ['documents-scope-options'],
    queryFn: async () => {
      try {
        const res = await apiClient.get<ApiEnvelope<OutletScopeOption[]>>('/master/outlets', {
          params: { limit: 100 },
        })
        const outlets = res.data.data ?? []
        const companyMap = new Map<number, string>()
        outlets.forEach((outlet) => {
          if (outlet.company_id) {
            companyMap.set(outlet.company_id, outlet.company_name || `Perusahaan ${outlet.company_id}`)
          }
        })
        return {
          outlets,
          companies: Array.from(companyMap.entries()).map(([id, name]) => ({ id, name })),
        } satisfies ScopeOptionState
      } catch {
        return { outlets: [], companies: [] } satisfies ScopeOptionState
      }
    },
    staleTime: 60_000,
  })
}

function ScopeSelects({
  form,
  setForm,
  scopeOptions,
  disabled,
}: {
  form: EditorFormState
  setForm: Dispatch<SetStateAction<EditorFormState>>
  scopeOptions: ScopeOptionState
  disabled: boolean
}) {
  const outletOptions = useMemo(
    () =>
      form.company_id === ''
        ? scopeOptions.outlets
        : scopeOptions.outlets.filter((outlet) => String(outlet.company_id) === form.company_id),
    [form.company_id, scopeOptions.outlets],
  )
  return (
    <div className="grid gap-3 md:grid-cols-2">
      <Field label="Cakupan Perusahaan" hint="Pilih Global untuk berlaku di semua perusahaan.">
        <SelectInput
          value={form.company_id}
          disabled={disabled}
          onChange={(event) => {
            const nextCompany = event.target.value
            setForm((prev) => {
              const stillValid =
                prev.outlet_id === '' ||
                scopeOptions.outlets.some(
                  (outlet) =>
                    String(outlet.id) === prev.outlet_id && String(outlet.company_id) === nextCompany,
                )
              return {
                ...prev,
                company_id: nextCompany,
                outlet_id: stillValid ? prev.outlet_id : '',
              }
            })
          }}
        >
          <option value="">Global (Semua Perusahaan)</option>
          {scopeOptions.companies.map((company) => (
            <option key={company.id} value={company.id}>
              {company.name}
            </option>
          ))}
        </SelectInput>
      </Field>
      <Field label="Cakupan Cabang" hint="Kosongkan untuk semua cabang pada perusahaan terpilih.">
        <SelectInput
          value={form.outlet_id}
          disabled={disabled || form.company_id === ''}
          onChange={(event) => setForm((prev) => ({ ...prev, outlet_id: event.target.value }))}
        >
          <option value="">Semua Cabang</option>
          {outletOptions.map((outlet) => (
            <option key={outlet.id} value={outlet.id}>
              {outlet.code ? `[${outlet.code}] ` : ''}
              {outlet.name || `Cabang ${outlet.id}`}
            </option>
          ))}
        </SelectInput>
      </Field>
    </div>
  )
}

interface DuplicateModalProps {
  sources: DocumentTemplate[]
  initialSourceId?: number
  allowChangeSource: boolean
  scopeOptions: ScopeOptionState
  onClose: () => void
  onDone: (created: DocumentTemplate) => void
}

function DuplicateTemplateModal({
  sources,
  initialSourceId,
  allowChangeSource,
  scopeOptions,
  onClose,
  onDone,
}: DuplicateModalProps) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const defaultSource = sources.find((item) => item.id === initialSourceId) ?? sources[0]
  const [selectedSourceId, setSelectedSourceId] = useState<number>(defaultSource?.id ?? 0)
  const source = sources.find((item) => item.id === selectedSourceId) ?? defaultSource
  const [templateCode, setTemplateCode] = useState(source ? `${source.template_code}-KUSTOM` : '')
  const [name, setName] = useState(source ? `${source.name} (Kustom)` : '')
  const [codeTouched, setCodeTouched] = useState(false)
  const [nameTouched, setNameTouched] = useState(false)
  const [companyId, setCompanyId] = useState('')
  const [outletId, setOutletId] = useState('')
  const [setDefault, setSetDefault] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const outletOptions = useMemo(
    () =>
      companyId === ''
        ? scopeOptions.outlets
        : scopeOptions.outlets.filter((outlet) => String(outlet.company_id) === companyId),
    [companyId, scopeOptions.outlets],
  )

  const handleSourceChange = (nextId: number) => {
    setSelectedSourceId(nextId)
    const nextSource = sources.find((item) => item.id === nextId)
    if (!nextSource) return
    if (!codeTouched) setTemplateCode(`${nextSource.template_code}-KUSTOM`)
    if (!nameTouched) setName(`${nextSource.name} (Kustom)`)
  }

  const duplicateMutation = useMutation({
    mutationFn: () => {
      if (!source) throw new Error('Template sumber tidak ditemukan.')
      return documentsApi.duplicateTemplate(source.id, {
        template_code: templateCode.trim(),
        name: name.trim(),
        company_id: companyId === '' ? null : Number(companyId),
        outlet_id: outletId === '' ? null : Number(outletId),
        is_default: setDefault,
      })
    },
    onSuccess: (created) => {
      toast.success('Template kustom berhasil dibuat dari duplikasi.')
      void queryClient.invalidateQueries({ queryKey: ['document-templates'] })
      onDone(created)
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menduplikasi template dokumen')),
  })

  if (!source) return null

  const submit = () => {
    setError(null)
    if (!templateCode.trim() || !name.trim()) {
      setError('Kode dan nama template wajib diisi.')
      return
    }
    if (outletId !== '' && companyId === '') {
      setError('Cabang hanya boleh dipilih bersama perusahaan.')
      return
    }
    duplicateMutation.mutate()
  }

  return (
    <div
      className="fixed inset-0 z-[90] flex items-start justify-center overflow-y-auto bg-slate-950/60 p-4 backdrop-blur-xs"
      role="dialog"
      aria-modal="true"
      aria-label="Duplikasi Template Kustom"
    >
      <div className="mt-10 w-full max-w-xl overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-2xl">
        <div className="flex items-start gap-3 border-b border-[var(--border-card)] px-5 py-4">
          <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]">
            <Copy className="h-5 w-5" />
          </span>
          <div className="min-w-0 flex-1">
            <h2 className="text-base font-bold text-[var(--text-primary)]">
              {allowChangeSource ? 'Buat Template Kustom Baru' : 'Duplikasi & Ubah Template'}
            </h2>
            <p className="mt-1 text-xs leading-relaxed text-[var(--text-secondary)]">
              Salinan kustom dibuat terpisah dari template bawaan sistem sehingga dapat disunting bebas.
            </p>
          </div>
        </div>

        <div className="space-y-4 px-5 py-4">
          {error ? <Alert tone="error" onClose={() => setError(null)}>{error}</Alert> : null}

          {allowChangeSource ? (
            <Field label="Jenis Dokumen Sumber" required>
              <SelectInput
                value={String(source.id)}
                onChange={(event) => handleSourceChange(Number(event.target.value))}
              >
                {sources.map((item) => (
                  <option key={item.id} value={item.id}>
                    {item.document_type_name} ({item.template_code})
                  </option>
                ))}
              </SelectInput>
            </Field>
          ) : (
            <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5 text-xs text-[var(--text-secondary)]">
              Sumber duplikasi:{' '}
              <span className="font-semibold text-[var(--text-primary)]">{source.name}</span>
              {' · '}
              {source.document_type_name}
            </div>
          )}

          <div className="grid gap-3 md:grid-cols-2">
            <Field label="Kode Template" required>
              <TextInput
                value={templateCode}
                maxLength={60}
                onChange={(event) => {
                  setCodeTouched(true)
                  setTemplateCode(event.target.value)
                }}
                placeholder="Contoh: PO-KUSTOM-CABANG"
              />
            </Field>
            <Field label="Nama Template" required>
              <TextInput
                value={name}
                maxLength={150}
                onChange={(event) => {
                  setNameTouched(true)
                  setName(event.target.value)
                }}
                placeholder="Nama tampilan template"
              />
            </Field>
          </div>

          <div className="grid gap-3 md:grid-cols-2">
            <Field label="Cakupan Perusahaan">
              <SelectInput
                value={companyId}
                onChange={(event) => {
                  const next = event.target.value
                  setCompanyId(next)
                  setOutletId('')
                }}
              >
                <option value="">Global (Semua Perusahaan)</option>
                {scopeOptions.companies.map((company) => (
                  <option key={company.id} value={company.id}>
                    {company.name}
                  </option>
                ))}
              </SelectInput>
            </Field>
            <Field label="Cakupan Cabang">
              <SelectInput
                value={outletId}
                disabled={companyId === ''}
                onChange={(event) => setOutletId(event.target.value)}
              >
                <option value="">Semua Cabang</option>
                {outletOptions.map((outlet) => (
                  <option key={outlet.id} value={outlet.id}>
                    {outlet.code ? `[${outlet.code}] ` : ''}
                    {outlet.name || `Cabang ${outlet.id}`}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>

          <Toggle
            checked={setDefault}
            onChange={setSetDefault}
            label="Jadikan Template Default"
            description="Template ini langsung dipakai pada cakupan yang dipilih."
          />
        </div>

        <div className="flex flex-wrap justify-end gap-2 border-t border-[var(--border-card)] px-5 py-4">
          <Button variant="secondary" onClick={onClose} disabled={duplicateMutation.isPending}>
            Batal
          </Button>
          <Button variant="primary" onClick={submit} disabled={duplicateMutation.isPending}>
            <Copy className="h-4 w-4" />
            {duplicateMutation.isPending ? 'Memproses...' : 'Duplikasi & Ubah'}
          </Button>
        </div>
      </div>
    </div>
  )
}

interface TemplateEditorPanelProps {
  template: DocumentTemplate
  documentType: DocumentType | undefined
  siblingTemplates: DocumentTemplate[]
  scopeOptions: ScopeOptionState
  canManage: boolean
  onBack: () => void
  onSelectTemplate: (templateId: number) => void
  onDuplicate: () => void
  onDeleted: () => void
}

function TemplateEditorPanel({
  template,
  documentType,
  siblingTemplates,
  scopeOptions,
  canManage,
  onBack,
  onSelectTemplate,
  onDuplicate,
  onDeleted,
}: TemplateEditorPanelProps) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const availableColumns = useMemo(() => documentType?.available_columns ?? [], [documentType])
  const [form, setForm] = useState<EditorFormState>(() => formFromTemplate(template, availableColumns))
  const [error, setError] = useState<string | null>(null)
  const [success, setSuccess] = useState<string | null>(null)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [confirmRestore, setConfirmRestore] = useState(false)
  const [activeTab, setActiveTab] = useState<EditorTab>('content')
  const [viewMode, setViewMode] = useState<DetailViewMode>('split')
  const activeFieldRef = useRef<string>('title_template')
  const lastTemplateIdRef = useRef<number>(template.id)

  useEffect(() => {
    setForm(formFromTemplate(template, availableColumns))
    if (lastTemplateIdRef.current !== template.id) {
      setError(null)
      setSuccess(null)
      setActiveTab('content')
      lastTemplateIdRef.current = template.id
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [template.id, template.updated_at, template.version])

  const readOnly = template.is_system || !canManage
  const debouncedForm = useDebouncedValue(form, 550)

  const buildOverride = (state: EditorFormState): Partial<TemplateInput> => {
    const built = buildTemplateInput(template, state, documentType)
    return {
      title_template: built.title_template,
      subtitle_template: built.subtitle_template,
      header_text: built.header_text,
      body_intro_text: built.body_intro_text,
      body_closing_text: built.body_closing_text,
      is_need_consent: built.is_need_consent,
      consent_title: built.consent_title,
      consent_text: built.consent_text,
      footer_text: built.footer_text,
      end_note_text: built.end_note_text,
      is_need_sign: built.is_need_sign,
      layout_config: built.layout_config,
      columns_config: built.columns_config,
      signatories: built.signatories,
    }
  }

  const previewQuery = useQuery({
    queryKey: ['document-template-preview', template.id, readOnly ? 'saved' : debouncedForm],
    queryFn: () =>
      documentsApi.previewSample(template.id, readOnly ? undefined : buildOverride(debouncedForm)),
    retry: false,
    placeholderData: (previous) => previous,
  })

  const updateMutation = useMutation({
    mutationFn: (input: TemplateInput) => documentsApi.updateTemplate(template.id, input),
    onSuccess: () => {
      setError(null)
      setSuccess('Perubahan template berhasil disimpan.')
      toast.success('Template dokumen berhasil diperbarui.')
      void queryClient.invalidateQueries({ queryKey: ['document-templates'] })
      void queryClient.invalidateQueries({ queryKey: ['document-template-preview', template.id] })
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan perubahan template')),
  })

  const setDefaultMutation = useMutation({
    mutationFn: () => documentsApi.setDefault(template.id),
    onSuccess: () => {
      setError(null)
      setSuccess('Template berhasil dijadikan default pada cakupannya.')
      toast.success('Template berhasil dijadikan default.')
      void queryClient.invalidateQueries({ queryKey: ['document-templates'] })
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menetapkan template default')),
  })

  const restoreMutation = useMutation({
    mutationFn: () => documentsApi.restoreSystemDefault(template.id),
    onSuccess: () => {
      setConfirmRestore(false)
      setError(null)
      toast.success('Template default sistem berhasil diaktifkan kembali.')
      void queryClient.invalidateQueries({ queryKey: ['document-templates'] })
    },
    onError: (err) => {
      setConfirmRestore(false)
      setError(extractErrorMessage(err, 'Gagal mengembalikan template default sistem'))
    },
  })

  const deleteMutation = useMutation({
    mutationFn: () => documentsApi.deleteTemplate(template.id),
    onSuccess: () => {
      setConfirmDelete(false)
      toast.success('Template kustom berhasil dihapus.')
      void queryClient.invalidateQueries({ queryKey: ['document-templates'] })
      onDeleted()
    },
    onError: (err) => {
      setConfirmDelete(false)
      setError(extractErrorMessage(err, 'Gagal menghapus template dokumen'))
    },
  })

  const handleSave = () => {
    setError(null)
    setSuccess(null)
    const validation = validateTemplateForm(form, documentType)
    if (validation) {
      setError(validation)
      return
    }
    updateMutation.mutate(buildTemplateInput(template, form, documentType))
  }

  const insertPlaceholder = (key: string) => {
    if (readOnly) return
    const token = `{{${key}}}`
    const field = activeFieldRef.current
    setForm((prev) => {
      const current = String((prev as unknown as Record<string, unknown>)[field] ?? '')
      const spacer = current.length > 0 && !current.endsWith(' ') && !current.endsWith('\n') ? ' ' : ''
      return { ...prev, [field]: `${current}${spacer}${token}` }
    })
  }

  const fieldFocus = (field: string) => () => {
    activeFieldRef.current = field
  }

  const toggleColumn = (column: ColumnDef, checked: boolean) => {
    setForm((prev) => {
      if (checked) {
        if (prev.columns.some((item) => item.key === column.key)) return prev
        return {
          ...prev,
          columns: [...prev.columns, { key: column.key, label: column.label, align: column.align ?? '' }],
        }
      }
      return { ...prev, columns: prev.columns.filter((item) => item.key !== column.key) }
    })
  }

  const updateColumn = (key: string, patch: Partial<ColumnDef>) => {
    setForm((prev) => ({
      ...prev,
      columns: prev.columns.map((column) => (column.key === key ? { ...column, ...patch } : column)),
    }))
  }

  const moveColumn = (key: string, direction: -1 | 1) => {
    setForm((prev) => {
      const index = prev.columns.findIndex((column) => column.key === key)
      const target = index + direction
      if (index < 0 || target < 0 || target >= prev.columns.length) return prev
      const next = prev.columns.slice()
      const [moved] = next.splice(index, 1)
      next.splice(target, 0, moved)
      return { ...prev, columns: next }
    })
  }

  const addSignatory = () => {
    setForm((prev) => {
      const nextNumber = prev.signatories.length + 1
      return {
        ...prev,
        signatories: [
          ...prev.signatories,
          {
            localKey: `s-${signatoryLocalSeq++}`,
            slot_key: `ttd_${nextNumber}`,
            label: `Penanda Tangan ${nextNumber}`,
            role_hint: '',
            signer_source: 'MANUAL',
            is_required: false,
          },
        ],
      }
    })
  }

  const updateSignatory = (
    localKey: string,
    patch: Partial<EditorFormState['signatories'][number]>,
  ) => {
    setForm((prev) => ({
      ...prev,
      signatories: prev.signatories.map((signatory) =>
        signatory.localKey === localKey ? { ...signatory, ...patch } : signatory,
      ),
    }))
  }

  const removeSignatory = (localKey: string) => {
    setForm((prev) => ({
      ...prev,
      signatories: prev.signatories.filter((signatory) => signatory.localKey !== localKey),
    }))
  }

  const placeholderChips = documentType?.available_placeholders ?? []
  const previewData = previewQuery.data

  const availableMap = useMemo(
    () => new Map(availableColumns.map((column) => [column.key, column])),
    [availableColumns],
  )
  const activeOrderedColumns = useMemo(
    () =>
      form.columns
        .map((column) => ({ column, available: availableMap.get(column.key) }))
        .filter((item): item is { column: ColumnDef; available: ColumnDef } => Boolean(item.available)),
    [form.columns, availableMap],
  )
  const inactiveColumns = useMemo(() => {
    const selectedKeys = new Set(form.columns.map((column) => column.key))
    return availableColumns.filter((column) => !selectedKeys.has(column.key))
  }, [availableColumns, form.columns])

  const tabs: Array<{ id: EditorTab; label: string; count?: number }> = [
    { id: 'content', label: 'Umum & Redaksi' },
    { id: 'layout', label: 'Tata Letak' },
    { id: 'columns', label: 'Kolom Tabel', count: activeOrderedColumns.length },
    { id: 'signatures', label: 'Persetujuan & TTD', count: form.signatories.length },
  ]

  const showEditor = viewMode !== 'preview'
  const showPreview = viewMode !== 'editor'

  return (
    <div className="space-y-5">
      <div>
        <button
          type="button"
          onClick={onBack}
          className="inline-flex items-center gap-1.5 rounded-lg px-2 py-1 text-xs font-semibold text-[var(--text-secondary)] transition hover:bg-[var(--bg-muted)]/70 hover:text-[var(--text-primary)]"
        >
          <ArrowLeft className="h-3.5 w-3.5" />
          Kembali ke Daftar Template
        </button>
      </div>

      <PageHeader
        eyebrow={`${moduleLabel(documentType?.module || '')} · ${documentType?.name || template.document_type_name}`}
        title={template.name}
        description={`${template.template_code} · Versi ${template.version} · ${templateScopeLabel(template)}`}
        actions={
          <>
            {template.is_system ? (
              <PermissionGuard permission="documents:template:manage">
                <Button variant="primary" onClick={onDuplicate}>
                  <Copy className="h-4 w-4" />
                  Duplikasi & Ubah
                </Button>
              </PermissionGuard>
            ) : (
              <>
                <PermissionGuard permission="documents:template:manage">
                  <Button
                    variant="primary"
                    disabled={readOnly || updateMutation.isPending}
                    onClick={handleSave}
                  >
                    <Save className="h-4 w-4" />
                    {updateMutation.isPending ? 'Menyimpan...' : 'Simpan Perubahan'}
                  </Button>
                </PermissionGuard>
                {!template.is_default ? (
                  <PermissionGuard permission="documents:template:manage">
                    <Button
                      variant="secondary"
                      disabled={setDefaultMutation.isPending || !template.is_active}
                      onClick={() => setDefaultMutation.mutate()}
                    >
                      <CheckCircle2 className="h-4 w-4" />
                      {setDefaultMutation.isPending ? 'Memproses...' : 'Jadikan Default'}
                    </Button>
                  </PermissionGuard>
                ) : null}
                <PermissionGuard permission="documents:template:manage">
                  <Button
                    variant="secondary"
                    disabled={restoreMutation.isPending || !template.is_active}
                    onClick={() => setConfirmRestore(true)}
                  >
                    <Undo2 className="h-4 w-4" />
                    Kembalikan ke Default Sistem
                  </Button>
                </PermissionGuard>
                <PermissionGuard permission="documents:template:manage">
                  <Button variant="danger" onClick={() => setConfirmDelete(true)}>
                    <Trash2 className="h-4 w-4" />
                    Hapus
                  </Button>
                </PermissionGuard>
              </>
            )}
            <Button
              variant="ghost"
              onClick={() => void previewQuery.refetch()}
              disabled={previewQuery.isFetching}
            >
              <RefreshCw className={`h-3.5 w-3.5 ${previewQuery.isFetching ? 'animate-spin' : ''}`} />
              Perbarui Pratinjau
            </Button>
          </>
        }
      />

      <div className="space-y-3 rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-5 py-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2">
            {template.is_system ? (
              <Badge tone="info">Bawaan Sistem (Baca-Saja)</Badge>
            ) : (
              <Badge tone="primary">Kustom</Badge>
            )}
            {template.is_default ? <Badge tone="success">Default</Badge> : null}
            {!template.is_active ? <Badge tone="neutral">Nonaktif</Badge> : null}
            {template.has_system_update ? <Badge tone="warning">Pembaruan Sistem Tersedia</Badge> : null}
          </div>

          {siblingTemplates.length > 1 ? (
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[11px] font-semibold text-[var(--text-secondary)]">
                Versi lain jenis ini:
              </span>
              <div className="w-64 max-w-full">
                <SelectInput
                  aria-label="Pilih versi template lain untuk jenis dokumen ini"
                  value={String(template.id)}
                  onChange={(event) => onSelectTemplate(Number(event.target.value))}
                >
                  {siblingTemplates.map((sibling) => (
                    <option key={sibling.id} value={sibling.id}>
                      {sibling.name} ({sibling.is_system ? 'Sistem' : 'Kustom'}
                      {sibling.is_default ? ' · Default' : ''})
                    </option>
                  ))}
                </SelectInput>
              </div>
            </div>
          ) : null}
        </div>

        <div className="flex flex-wrap items-center gap-x-6 gap-y-1.5 border-t border-[var(--border-card)] pt-3 text-xs text-[var(--text-secondary)]">
          <span>
            Mode Render:{' '}
            <strong className="text-[var(--text-primary)]">
              {renderModeLabel(documentType?.default_render_mode)}
            </strong>
          </span>
          <span>
            Verifikasi Publik:{' '}
            <strong className="text-[var(--text-primary)]">
              {documentType?.is_public_verifiable
                ? maskingPolicyLabel(documentType.public_masking_policy)
                : 'Tidak Tersedia'}
            </strong>
          </span>
          <span>
            Terakhir diperbarui:{' '}
            <strong className="text-[var(--text-primary)]">{formatDateTime(template.updated_at)}</strong>
          </span>
        </div>

        {template.is_system ? (
          <p className="flex items-center gap-1.5 rounded-xl bg-[var(--bg-app-alt)] px-3 py-2 text-xs text-[var(--text-secondary)]">
            <ShieldCheck className="h-4 w-4 shrink-0 text-sky-500" />
            Template bawaan sistem bersifat baca-saja. Gunakan tombol Duplikasi & Ubah untuk membuat versi
            kustom yang dapat disunting.
          </p>
        ) : null}

        {template.has_system_update ? (
          <Alert tone="warning">
            Template bawaan sistem telah diperbarui ke versi yang lebih baru. Anda dapat menduplikasi ulang atau
            menyesuaikan template kustom ini agar mengikuti format terbaru.
          </Alert>
        ) : null}

        {error ? <Alert tone="error" onClose={() => setError(null)}>{error}</Alert> : null}
        {success ? <Alert tone="success" onClose={() => setSuccess(null)}>{success}</Alert> : null}
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-xs font-medium text-[var(--text-secondary)]">
          Pilih mode tampilan ruang kerja sesuai lebar layar Anda.
        </p>
        <div
          className="inline-flex rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-1"
          role="group"
          aria-label="Mode tampilan detail template"
        >
          {(
            [
              { id: 'split', label: 'Berdampingan', icon: Copy },
              { id: 'editor', label: 'Fokus Editor', icon: Pencil },
              { id: 'preview', label: 'Fokus Pratinjau', icon: Eye },
            ] as const
          ).map((item) => {
            const Icon = item.icon
            const active = viewMode === item.id
            return (
              <button
                key={item.id}
                type="button"
                aria-pressed={active}
                onClick={() => setViewMode(item.id)}
                className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition ${
                  active
                    ? 'bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]'
                    : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                <Icon className="h-3.5 w-3.5" />
                {item.label}
              </button>
            )
          })}
        </div>
      </div>

      <div
        className={
          viewMode === 'split'
            ? 'grid gap-5 xl:grid-cols-[minmax(0,1.08fr)_minmax(0,0.92fr)] 2xl:grid-cols-[minmax(0,1fr)_minmax(0,1.05fr)]'
            : 'block'
        }
      >
        {showEditor ? (
          <div className="min-w-0">
            <SectionCard
              title="Pengaturan Template"
              description="Gunakan tab di bawah agar penyuntingan lebih ringkas dan tidak menumpuk."
            >
              <div className="space-y-5">
                <div
                  className="flex flex-wrap gap-1.5 border-b border-[var(--border-card)] pb-3"
                  role="tablist"
                  aria-label="Bagian editor template"
                >
                  {tabs.map((tab) => {
                    const active = activeTab === tab.id
                    return (
                      <button
                        key={tab.id}
                        type="button"
                        role="tab"
                        aria-selected={active}
                        onClick={() => setActiveTab(tab.id)}
                        className={`inline-flex items-center gap-1.5 rounded-xl border px-3 py-2 text-xs font-semibold transition ${
                          active
                            ? 'border-[var(--primary)] bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]'
                            : 'border-[var(--border-card)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:border-[var(--primary)]/50 hover:text-[var(--text-primary)]'
                        }`}
                      >
                        <span>{tab.label}</span>
                        {typeof tab.count === 'number' ? (
                          <span className="rounded-full bg-[var(--bg-muted)] px-1.5 py-0.5 text-[10px] font-bold text-[var(--text-secondary)]">
                            {tab.count}
                          </span>
                        ) : null}
                      </button>
                    )
                  })}
                </div>

                {activeTab === 'content' ? (
                  <div className="space-y-5">
                    <div className="grid gap-3 md:grid-cols-2">
                      <Field label="Kode Template" required>
                        <TextInput
                          value={form.template_code}
                          disabled={readOnly}
                          maxLength={60}
                          onChange={(event) =>
                            setForm((prev) => ({ ...prev, template_code: event.target.value }))
                          }
                        />
                      </Field>
                      <Field label="Nama Template" required>
                        <TextInput
                          value={form.name}
                          disabled={readOnly}
                          maxLength={150}
                          onChange={(event) => setForm((prev) => ({ ...prev, name: event.target.value }))}
                        />
                      </Field>
                    </div>

                    <ScopeSelects
                      form={form}
                      setForm={setForm}
                      scopeOptions={scopeOptions}
                      disabled={readOnly}
                    />

                    <div>
                      <p className="mb-2 text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                        Chip Placeholder Tersedia
                      </p>
                      {placeholderChips.length === 0 ? (
                        <p className="text-xs text-[var(--text-secondary)]">
                          Jenis dokumen ini belum memiliki placeholder dinamis.
                        </p>
                      ) : (
                        <div className="flex max-h-40 flex-wrap gap-1.5 overflow-y-auto rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-3">
                          {placeholderChips.map((placeholder) => (
                            <button
                              key={placeholder.key}
                              type="button"
                              disabled={readOnly}
                              onClick={() => insertPlaceholder(placeholder.key)}
                              title={`Sisipkan {{${placeholder.key}}}`}
                              className="inline-flex max-w-full items-center gap-1.5 rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-2.5 py-1 text-[11px] font-semibold text-[var(--text-primary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)] disabled:cursor-not-allowed disabled:opacity-50"
                            >
                              <span>{placeholder.label}</span>
                              <span className="font-mono text-[10px] text-[var(--text-secondary)]">
                                {`{{${placeholder.key}}}`}
                              </span>
                            </button>
                          ))}
                        </div>
                      )}
                      <p className="mt-1.5 text-[11px] text-[var(--text-secondary)]">
                        Klik chip untuk menyisipkan ke kolom teks terakhir yang aktif.
                      </p>
                    </div>

                    <div className="grid gap-3 md:grid-cols-2">
                      <Field
                        label="Judul Dokumen"
                        required
                        hint="Boleh memakai placeholder, misalnya {{document_number}}."
                      >
                        <TextInput
                          value={form.title_template}
                          disabled={readOnly}
                          maxLength={200}
                          onFocus={fieldFocus('title_template')}
                          onChange={(event) =>
                            setForm((prev) => ({ ...prev, title_template: event.target.value }))
                          }
                        />
                      </Field>
                      <Field label="Subjudul Dokumen" hint="Opsional.">
                        <TextInput
                          value={form.subtitle_template}
                          disabled={readOnly}
                          maxLength={250}
                          onFocus={fieldFocus('subtitle_template')}
                          onChange={(event) =>
                            setForm((prev) => ({ ...prev, subtitle_template: event.target.value }))
                          }
                        />
                      </Field>
                    </div>

                    <Field label="Teks Header" hint="Opsional, tampil di bawah kop perusahaan.">
                      <TextArea
                        rows={2}
                        value={form.header_text}
                        disabled={readOnly}
                        onFocus={fieldFocus('header_text')}
                        onChange={(event) =>
                          setForm((prev) => ({ ...prev, header_text: event.target.value }))
                        }
                      />
                    </Field>
                    <Field label="Paragraf Pembuka" hint="Opsional.">
                      <TextArea
                        rows={3}
                        value={form.body_intro_text}
                        disabled={readOnly}
                        onFocus={fieldFocus('body_intro_text')}
                        onChange={(event) =>
                          setForm((prev) => ({ ...prev, body_intro_text: event.target.value }))
                        }
                      />
                    </Field>
                    <Field label="Paragraf Penutup" hint="Opsional.">
                      <TextArea
                        rows={2}
                        value={form.body_closing_text}
                        disabled={readOnly}
                        onFocus={fieldFocus('body_closing_text')}
                        onChange={(event) =>
                          setForm((prev) => ({ ...prev, body_closing_text: event.target.value }))
                        }
                      />
                    </Field>
                    <div className="grid gap-3 md:grid-cols-2">
                      <Field label="Catatan Kaki" hint="Opsional, tampil di bagian bawah dokumen.">
                        <TextArea
                          rows={2}
                          value={form.footer_text}
                          disabled={readOnly}
                          onFocus={fieldFocus('footer_text')}
                          onChange={(event) =>
                            setForm((prev) => ({ ...prev, footer_text: event.target.value }))
                          }
                        />
                      </Field>
                      <Field label="Catatan Akhir" hint="Opsional, dicetak miring di bawah catatan kaki.">
                        <TextArea
                          rows={2}
                          value={form.end_note_text}
                          disabled={readOnly}
                          onFocus={fieldFocus('end_note_text')}
                          onChange={(event) =>
                            setForm((prev) => ({ ...prev, end_note_text: event.target.value }))
                          }
                        />
                      </Field>
                    </div>

                    <div className="rounded-xl border border-[var(--border-card)] p-4">
                      <Toggle
                        checked={form.is_active}
                        disabled={readOnly || (template.is_default && form.is_active)}
                        onChange={(next) => setForm((prev) => ({ ...prev, is_active: next }))}
                        label="Template Aktif"
                        description={
                          template.is_default && form.is_active
                            ? 'Template default harus tetap aktif. Kembalikan ke default sistem bila ingin menonaktifkan.'
                            : 'Template nonaktif tidak dipilih saat dokumen dirender.'
                        }
                      />
                    </div>
                  </div>
                ) : null}

                {activeTab === 'layout' ? (
                  <div className="space-y-5">
                    <div className="grid gap-3 md:grid-cols-2">
                      <Field label="Ukuran Kertas">
                        <SelectInput
                          value={form.layout.paper_size}
                          disabled={readOnly}
                          onChange={(event) =>
                            setForm((prev) => ({
                              ...prev,
                              layout: { ...prev.layout, paper_size: event.target.value },
                            }))
                          }
                        >
                          {PAPER_SIZE_OPTIONS.map((option) => (
                            <option key={option.value} value={option.value}>
                              {option.label}
                            </option>
                          ))}
                        </SelectInput>
                      </Field>
                      <Field label="Orientasi">
                        <SelectInput
                          value={form.layout.orientation}
                          disabled={readOnly}
                          onChange={(event) =>
                            setForm((prev) => ({
                              ...prev,
                              layout: { ...prev.layout, orientation: event.target.value },
                            }))
                          }
                        >
                          {ORIENTATION_OPTIONS.map((option) => (
                            <option key={option.value} value={option.value}>
                              {option.label}
                            </option>
                          ))}
                        </SelectInput>
                      </Field>
                    </div>

                    <div className="rounded-xl border border-[var(--border-card)] p-4">
                      <p className="mb-3 text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                        Margin Halaman (mm)
                      </p>
                      <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
                        {(['top', 'right', 'bottom', 'left'] as const).map((side) => (
                          <Field key={side} label={humanizeKey(side)}>
                            <TextInput
                              type="number"
                              min={0}
                              max={50}
                              value={form.layout.margin_mm[side]}
                              disabled={readOnly}
                              onChange={(event) =>
                                setForm((prev) => ({
                                  ...prev,
                                  layout: {
                                    ...prev.layout,
                                    margin_mm: {
                                      ...prev.layout.margin_mm,
                                      [side]: Number(event.target.value),
                                    },
                                  },
                                }))
                              }
                            />
                          </Field>
                        ))}
                      </div>
                    </div>

                    <div className="rounded-xl border border-[var(--border-card)] p-4">
                      <p className="mb-3 text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                        Elemen Tampilan
                      </p>
                      <div className="grid gap-3 md:grid-cols-2">
                        <Toggle
                          checked={Boolean(form.layout.show_company_header)}
                          disabled={readOnly}
                          onChange={(next) =>
                            setForm((prev) => ({
                              ...prev,
                              layout: { ...prev.layout, show_company_header: next },
                            }))
                          }
                          label="Tampilkan Kop Perusahaan"
                        />
                        <Toggle
                          checked={Boolean(form.layout.show_logo)}
                          disabled={readOnly}
                          onChange={(next) =>
                            setForm((prev) => ({ ...prev, layout: { ...prev.layout, show_logo: next } }))
                          }
                          label="Tampilkan Logo Inisial"
                        />
                        <Toggle
                          checked={Boolean(form.layout.show_qr_verification)}
                          disabled={readOnly}
                          onChange={(next) =>
                            setForm((prev) => ({
                              ...prev,
                              layout: { ...prev.layout, show_qr_verification: next },
                            }))
                          }
                          label="Tampilkan QR Verifikasi"
                        />
                        <Toggle
                          checked={Boolean(form.layout.show_copy_watermark)}
                          disabled={readOnly}
                          onChange={(next) =>
                            setForm((prev) => ({
                              ...prev,
                              layout: { ...prev.layout, show_copy_watermark: next },
                            }))
                          }
                          label="Tampilkan Watermark Salinan"
                        />
                        <Toggle
                          checked={Boolean(form.layout.show_printed_meta)}
                          disabled={readOnly}
                          onChange={(next) =>
                            setForm((prev) => ({
                              ...prev,
                              layout: { ...prev.layout, show_printed_meta: next },
                            }))
                          }
                          label="Tampilkan Metadata Cetak"
                        />
                        <Toggle
                          checked={Boolean(form.layout.show_page_number)}
                          disabled={readOnly}
                          onChange={(next) =>
                            setForm((prev) => ({
                              ...prev,
                              layout: { ...prev.layout, show_page_number: next },
                            }))
                          }
                          label="Tampilkan Nomor Halaman"
                        />
                      </div>
                    </div>
                  </div>
                ) : null}

                {activeTab === 'columns' ? (
                  <div className="space-y-4">
                    {availableColumns.length === 0 ? (
                      <EmptyState
                        icon={FileText}
                        title="Tidak ada tabel rincian"
                        description="Jenis dokumen ini tidak memiliki kolom tabel barang untuk diatur."
                      />
                    ) : (
                      <>
                        <div className="space-y-2">
                          <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                            Kolom Aktif (sesuai urutan tampil)
                          </p>
                          {activeOrderedColumns.length === 0 ? (
                            <p className="rounded-xl border border-dashed border-[var(--border-card)] p-4 text-xs text-[var(--text-secondary)]">
                              Belum ada kolom aktif. Centang kolom pada daftar di bawah untuk menampilkannya.
                            </p>
                          ) : (
                            activeOrderedColumns.map(({ column, available }, index) => (
                              <div
                                key={column.key}
                                className="grid gap-3 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-3 md:grid-cols-[auto_minmax(0,1fr)_130px_auto] md:items-center"
                              >
                                <input
                                  type="checkbox"
                                  aria-label={`Tampilkan kolom ${available.label}`}
                                  checked
                                  disabled={readOnly}
                                  onChange={(event) => toggleColumn(available, event.target.checked)}
                                  className="h-4 w-4 rounded border-[var(--border-card)]"
                                />
                                <div className="min-w-0">
                                  <TextInput
                                    value={column.label}
                                    disabled={readOnly}
                                    onChange={(event) =>
                                      updateColumn(column.key, { label: event.target.value })
                                    }
                                    placeholder={available.label}
                                  />
                                  <p className="mt-1 font-mono text-[10px] text-[var(--text-secondary)]">
                                    {available.key}
                                  </p>
                                </div>
                                <SelectInput
                                  value={column.align || 'left'}
                                  disabled={readOnly}
                                  onChange={(event) =>
                                    updateColumn(column.key, { align: event.target.value })
                                  }
                                  aria-label={`Perataan kolom ${available.label}`}
                                >
                                  <option value="left">Kiri</option>
                                  <option value="center">Tengah</option>
                                  <option value="right">Kanan</option>
                                </SelectInput>
                                <div className="flex items-center gap-1">
                                  <button
                                    type="button"
                                    disabled={readOnly || index === 0}
                                    onClick={() => moveColumn(column.key, -1)}
                                    aria-label={`Naikkan kolom ${available.label}`}
                                    className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] text-[var(--text-secondary)] transition hover:border-[var(--primary)] hover:text-[var(--text-primary)] disabled:cursor-not-allowed disabled:opacity-40"
                                  >
                                    <ArrowUp className="h-3.5 w-3.5" />
                                  </button>
                                  <button
                                    type="button"
                                    disabled={readOnly || index === activeOrderedColumns.length - 1}
                                    onClick={() => moveColumn(column.key, 1)}
                                    aria-label={`Turunkan kolom ${available.label}`}
                                    className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] text-[var(--text-secondary)] transition hover:border-[var(--primary)] hover:text-[var(--text-primary)] disabled:cursor-not-allowed disabled:opacity-40"
                                  >
                                    <ArrowDown className="h-3.5 w-3.5" />
                                  </button>
                                </div>
                              </div>
                            ))
                          )}
                        </div>

                        {inactiveColumns.length > 0 ? (
                          <div className="space-y-2 border-t border-[var(--border-card)] pt-4">
                            <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                              Kolom Tersedia (tidak ditampilkan)
                            </p>
                            <div className="grid gap-2 md:grid-cols-2">
                              {inactiveColumns.map((available) => (
                                <label
                                  key={available.key}
                                  className="flex cursor-pointer items-center gap-2.5 rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-3 py-2.5 text-xs text-[var(--text-primary)] hover:border-[var(--primary)]/60"
                                >
                                  <input
                                    type="checkbox"
                                    aria-label={`Tampilkan kolom ${available.label}`}
                                    checked={false}
                                    disabled={readOnly}
                                    onChange={(event) => toggleColumn(available, event.target.checked)}
                                    className="h-4 w-4 rounded border-[var(--border-card)]"
                                  />
                                  <span className="min-w-0 flex-1 truncate font-medium">
                                    {available.label}
                                  </span>
                                  <span className="font-mono text-[10px] text-[var(--text-secondary)]">
                                    {available.key}
                                  </span>
                                </label>
                              ))}
                            </div>
                          </div>
                        ) : null}
                      </>
                    )}
                  </div>
                ) : null}

                {activeTab === 'signatures' ? (
                  <div className="space-y-4">
                    <div className="space-y-4 rounded-xl border border-[var(--border-card)] p-4">
                      <Toggle
                        checked={form.is_need_consent}
                        disabled={readOnly}
                        onChange={(next) => setForm((prev) => ({ ...prev, is_need_consent: next }))}
                        label="Membutuhkan Pernyataan Persetujuan"
                        description="Menampilkan kotak pernyataan persetujuan pada dokumen."
                      />
                      {form.is_need_consent ? (
                        <div className="space-y-3 border-t border-[var(--border-card)] pt-3">
                          <Field label="Judul Persetujuan">
                            <TextInput
                              value={form.consent_title}
                              disabled={readOnly}
                              maxLength={180}
                              onFocus={fieldFocus('consent_title')}
                              onChange={(event) =>
                                setForm((prev) => ({ ...prev, consent_title: event.target.value }))
                              }
                            />
                          </Field>
                          <Field label="Teks Persetujuan">
                            <TextArea
                              rows={3}
                              value={form.consent_text}
                              disabled={readOnly}
                              onFocus={fieldFocus('consent_text')}
                              onChange={(event) =>
                                setForm((prev) => ({ ...prev, consent_text: event.target.value }))
                              }
                            />
                          </Field>
                        </div>
                      ) : null}
                    </div>

                    <div className="space-y-4 rounded-xl border border-[var(--border-card)] p-4">
                      <div className="flex flex-wrap items-center justify-between gap-3">
                        <Toggle
                          checked={form.is_need_sign}
                          disabled={readOnly}
                          onChange={(next) => setForm((prev) => ({ ...prev, is_need_sign: next }))}
                          label="Membutuhkan Tanda Tangan"
                          description="Menampilkan blok tanda tangan penanda tangan resmi."
                        />
                        <Button variant="secondary" disabled={readOnly} onClick={addSignatory}>
                          <Plus className="h-3.5 w-3.5" />
                          Tambah Slot
                        </Button>
                      </div>

                      {form.signatories.length === 0 ? (
                        <p className="rounded-xl border border-dashed border-[var(--border-card)] p-4 text-xs text-[var(--text-secondary)]">
                          Belum ada slot tanda tangan. Tambahkan slot bila dokumen membutuhkan tanda tangan
                          pihak terkait.
                        </p>
                      ) : (
                        <div className="space-y-3">
                          {form.signatories.map((signatory, index) => (
                            <div
                              key={signatory.localKey}
                              className="space-y-3 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-3.5"
                            >
                              <div className="flex items-center justify-between">
                                <p className="text-xs font-bold text-[var(--text-primary)]">
                                  Slot {index + 1}
                                </p>
                                <Button
                                  variant="danger"
                                  disabled={readOnly}
                                  onClick={() => removeSignatory(signatory.localKey)}
                                >
                                  <Trash2 className="h-3.5 w-3.5" />
                                  Hapus Slot
                                </Button>
                              </div>
                              <div className="grid gap-3 md:grid-cols-2">
                                <Field label="Kunci Slot" required>
                                  <TextInput
                                    value={signatory.slot_key}
                                    disabled={readOnly}
                                    maxLength={40}
                                    onChange={(event) =>
                                      updateSignatory(signatory.localKey, { slot_key: event.target.value })
                                    }
                                  />
                                </Field>
                                <Field label="Label Tampil" required>
                                  <TextInput
                                    value={signatory.label}
                                    disabled={readOnly}
                                    maxLength={100}
                                    onChange={(event) =>
                                      updateSignatory(signatory.localKey, { label: event.target.value })
                                    }
                                  />
                                </Field>
                                <Field label="Keterangan Jabatan" hint="Opsional.">
                                  <TextInput
                                    value={signatory.role_hint}
                                    disabled={readOnly}
                                    maxLength={100}
                                    onChange={(event) =>
                                      updateSignatory(signatory.localKey, { role_hint: event.target.value })
                                    }
                                  />
                                </Field>
                                <Field label="Sumber Penanda Tangan">
                                  <SelectInput
                                    value={signatory.signer_source}
                                    disabled={readOnly}
                                    onChange={(event) =>
                                      updateSignatory(signatory.localKey, {
                                        signer_source: event.target.value,
                                      })
                                    }
                                  >
                                    {SIGNER_SOURCE_OPTIONS.map((option) => (
                                      <option key={option.value} value={option.value}>
                                        {option.label}
                                      </option>
                                    ))}
                                  </SelectInput>
                                </Field>
                              </div>
                              <Toggle
                                checked={signatory.is_required}
                                disabled={readOnly}
                                onChange={(next) =>
                                  updateSignatory(signatory.localKey, { is_required: next })
                                }
                                label="Wajib Ditandatangani"
                              />
                            </div>
                          ))}
                        </div>
                      )}
                    </div>
                  </div>
                ) : null}
              </div>
            </SectionCard>
          </div>
        ) : null}

        {showPreview ? (
          <div className={viewMode === 'split' ? 'min-w-0 xl:sticky xl:top-4 xl:self-start' : 'min-w-0'}>
            <SectionCard
              title="Pratinjau Langsung"
              description="Pratinjau memakai data contoh sesuai jenis dokumen."
              actions={
                previewQuery.isFetching ? (
                  <span className="inline-flex items-center gap-1.5 text-[11px] text-[var(--text-secondary)]">
                    <RefreshCw className="h-3 w-3 animate-spin" />
                    Memperbarui...
                  </span>
                ) : null
              }
            >
              {previewQuery.isLoading && !previewData ? (
                <LoadingBlock label="Menyiapkan pratinjau dokumen..." />
              ) : previewQuery.isError && !previewData ? (
                <Alert tone="error">
                  {extractErrorMessage(previewQuery.error, 'Gagal memuat pratinjau dokumen')}
                </Alert>
              ) : previewData ? (
                <div className="space-y-3">
                  {previewQuery.isError ? (
                    <Alert tone="warning">
                      {extractErrorMessage(previewQuery.error, 'Pratinjau belum dapat diperbarui')}
                    </Alert>
                  ) : null}
                  <DocumentSheetFrame>
                    <DocumentSheet
                      data={previewData.data}
                      template={previewData.resolved_template}
                      documentType={previewData.document_type}
                      fitWidth
                    />
                  </DocumentSheetFrame>
                  <p className="text-[11px] text-[var(--text-secondary)]">
                    Pratinjau mengikuti perubahan yang sedang disunting dan belum tentu sudah tersimpan.
                  </p>
                </div>
              ) : null}
            </SectionCard>
          </div>
        ) : null}
      </div>

      {confirmDelete ? (
        <ConfirmActionModal
          title="Hapus Template Kustom"
          description={`Template "${template.name}" akan dihapus. Jika pernah dipakai pada snapshot resmi, template hanya dinonaktifkan agar arsip tetap utuh.`}
          confirmLabel="Hapus Template"
          tone="danger"
          loading={deleteMutation.isPending}
          onCancel={() => setConfirmDelete(false)}
          onConfirm={() => deleteMutation.mutate()}
        />
      ) : null}

      {confirmRestore ? (
        <ConfirmActionModal
          title="Kembalikan ke Default Sistem"
          description={`Template "${template.name}" akan dinonaktifkan dan template bawaan sistem untuk jenis ${documentType?.name || template.document_type_name} diaktifkan kembali sebagai default.`}
          confirmLabel="Kembalikan ke Default Sistem"
          tone="warning"
          loading={restoreMutation.isPending}
          onCancel={() => setConfirmRestore(false)}
          onConfirm={() => restoreMutation.mutate()}
        />
      ) : null}
    </div>
  )
}

export function DocumentTemplatesPage() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { hasPermission } = useAuth()
  const canManage = hasPermission('documents:template:manage')

  const [search, setSearch] = useState('')
  const [moduleFilter, setModuleFilter] = useState('all')
  const [kindFilter, setKindFilter] = useState<'all' | 'system' | 'custom'>('all')
  const [statusFilter, setStatusFilter] = useState<'all' | 'active' | 'inactive'>('all')
  const [selectedTemplateId, setSelectedTemplateId] = useState<number | null>(null)
  const [duplicateModal, setDuplicateModal] = useState<{
    sources: DocumentTemplate[]
    initialSourceId?: number
    allowChangeSource: boolean
  } | null>(null)
  const pendingTemplateSelectionRef = useRef<number | null>(null)

  const typesQuery = useQuery({
    queryKey: ['document-types'],
    queryFn: () => documentsApi.listTypes(),
  })
  const templatesQuery = useQuery({
    queryKey: ['document-templates', 'all'],
    queryFn: () => documentsApi.listTemplates({ sort_by: 'document_type_code', sort_dir: 'ASC' }),
  })
  const scopeQuery = useScopeOptions()

  const types = typesQuery.data ?? []
  const templates = templatesQuery.data ?? []
  const scopeOptions = scopeQuery.data ?? { companies: [], outlets: [] }

  const typeMap = useMemo(() => new Map(types.map((type) => [type.code, type])), [types])

  const moduleOptions = useMemo(() => {
    const unique = Array.from(new Set(types.map((type) => type.module.toLowerCase()).filter(Boolean)))
    return unique
      .sort((a, b) => moduleLabel(a).localeCompare(moduleLabel(b), 'id'))
      .map((value) => ({ value, label: moduleLabel(value) }))
  }, [types])

  const systemTemplates = useMemo(
    () =>
      templates
        .filter((template) => template.is_system)
        .slice()
        .sort((a, b) => {
          const modA = moduleLabel(typeMap.get(a.document_type_code)?.module ?? '')
          const modB = moduleLabel(typeMap.get(b.document_type_code)?.module ?? '')
          const modDiff = modA.localeCompare(modB, 'id')
          if (modDiff !== 0) return modDiff
          return a.document_type_name.localeCompare(b.document_type_name, 'id')
        }),
    [templates, typeMap],
  )

  const rows = useMemo(() => {
    const term = search.trim().toLowerCase()
    return templates
      .map((template) => ({
        template,
        documentType: typeMap.get(template.document_type_code),
      }))
      .filter(({ template, documentType }) => {
        if (moduleFilter !== 'all' && (documentType?.module.toLowerCase() ?? '') !== moduleFilter) {
          return false
        }
        if (kindFilter === 'system' && !template.is_system) return false
        if (kindFilter === 'custom' && template.is_system) return false
        if (statusFilter === 'active' && !template.is_active) return false
        if (statusFilter === 'inactive' && template.is_active) return false
        if (!term) return true
        const modText = moduleLabel(documentType?.module ?? '').toLowerCase()
        return (
          template.name.toLowerCase().includes(term) ||
          template.template_code.toLowerCase().includes(term) ||
          template.document_type_name.toLowerCase().includes(term) ||
          template.document_type_code.toLowerCase().includes(term) ||
          modText.includes(term)
        )
      })
      .sort((a, b) => {
        const modA = moduleLabel(a.documentType?.module ?? '')
        const modB = moduleLabel(b.documentType?.module ?? '')
        const modDiff = modA.localeCompare(modB, 'id')
        if (modDiff !== 0) return modDiff
        const typeDiff = a.template.document_type_name.localeCompare(b.template.document_type_name, 'id')
        if (typeDiff !== 0) return typeDiff
        if (a.template.is_system !== b.template.is_system) return a.template.is_system ? -1 : 1
        if (a.template.is_default !== b.template.is_default) return a.template.is_default ? -1 : 1
        return a.template.name.localeCompare(b.template.name, 'id')
      })
  }, [kindFilter, moduleFilter, search, statusFilter, templates, typeMap])

  const stats = useMemo(
    () => ({
      totalTypes: types.length,
      totalTemplates: templates.length,
      systemCount: templates.filter((item) => item.is_system).length,
      customCount: templates.filter((item) => !item.is_system).length,
    }),
    [templates, types],
  )

  useEffect(() => {
    const pendingId = pendingTemplateSelectionRef.current
    if (pendingId === null) return
    if (templates.some((template) => template.id === pendingId)) {
      pendingTemplateSelectionRef.current = null
      setSelectedTemplateId(pendingId)
      return
    }
    if (!templatesQuery.isFetching) {
      pendingTemplateSelectionRef.current = null
    }
  }, [templates, templatesQuery.isFetching])

  useEffect(() => {
    if (
      selectedTemplateId !== null &&
      pendingTemplateSelectionRef.current === null &&
      !templatesQuery.isLoading &&
      !templatesQuery.isFetching &&
      !templates.some((template) => template.id === selectedTemplateId)
    ) {
      setSelectedTemplateId(null)
    }
  }, [selectedTemplateId, templates, templatesQuery.isFetching, templatesQuery.isLoading])

  const selectedTemplate =
    selectedTemplateId === null
      ? null
      : (templates.find((template) => template.id === selectedTemplateId) ?? null)

  const selectedDocumentType = selectedTemplate
    ? typeMap.get(selectedTemplate.document_type_code)
    : undefined

  const siblingTemplates = useMemo(() => {
    if (!selectedTemplate) return []
    return templates
      .filter((template) => template.document_type_code === selectedTemplate.document_type_code)
      .slice()
      .sort((a, b) => {
        if (a.is_system !== b.is_system) return a.is_system ? -1 : 1
        if (a.is_default !== b.is_default) return a.is_default ? -1 : 1
        return a.name.localeCompare(b.name, 'id')
      })
  }, [selectedTemplate, templates])

  const hasActiveFilter =
    search.trim() !== '' ||
    moduleFilter !== 'all' ||
    kindFilter !== 'all' ||
    statusFilter !== 'all'

  const openDetail = (templateId: number) => {
    setSelectedTemplateId(templateId)
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  const openNewCustom = () => {
    if (systemTemplates.length === 0) {
      toast.error('Template bawaan sistem belum tersedia.')
      return
    }
    const preferred =
      moduleFilter === 'all'
        ? systemTemplates[0]
        : (systemTemplates.find(
            (item) => (typeMap.get(item.document_type_code)?.module.toLowerCase() ?? '') === moduleFilter,
          ) ?? systemTemplates[0])
    setDuplicateModal({
      sources: systemTemplates,
      initialSourceId: preferred.id,
      allowChangeSource: true,
    })
  }

  const resetFilters = () => {
    setSearch('')
    setModuleFilter('all')
    setKindFilter('all')
    setStatusFilter('all')
  }

  const isLoading = typesQuery.isLoading || templatesQuery.isLoading

  return (
    <div className="space-y-5">
      {selectedTemplate ? (
        <TemplateEditorPanel
          key={selectedTemplate.id}
          template={selectedTemplate}
          documentType={selectedDocumentType}
          siblingTemplates={siblingTemplates}
          scopeOptions={scopeOptions}
          canManage={canManage}
          onBack={() => {
            pendingTemplateSelectionRef.current = null
            setSelectedTemplateId(null)
            window.scrollTo({ top: 0, behavior: 'smooth' })
          }}
          onSelectTemplate={openDetail}
          onDuplicate={() =>
            setDuplicateModal({
              sources: [selectedTemplate],
              initialSourceId: selectedTemplate.id,
              allowChangeSource: false,
            })
          }
          onDeleted={() => {
            pendingTemplateSelectionRef.current = null
            setSelectedTemplateId(null)
          }}
        />
      ) : (
        <>
          <PageHeader
            eyebrow="Dokumen Digital"
            title="Master Template Dokumen"
            description="Kelola format dokumen resmi lintas modul. Pilih baris template pada tabel untuk membuka halaman detail, editor, dan pratinjau langsung."
            actions={
              <>
                <Button
                  variant="secondary"
                  onClick={() => {
                    void queryClient.invalidateQueries({ queryKey: ['document-types'] })
                    void queryClient.invalidateQueries({ queryKey: ['document-templates'] })
                  }}
                >
                  <RefreshCw className="h-4 w-4" />
                  Muat Ulang
                </Button>
                <PermissionGuard permission="documents:template:manage">
                  <Button
                    variant="primary"
                    onClick={openNewCustom}
                    disabled={systemTemplates.length === 0}
                  >
                    <Plus className="h-4 w-4" />
                    Template Kustom Baru
                  </Button>
                </PermissionGuard>
              </>
            }
          />

          <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
            <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-4 py-3.5">
              <p className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                Jenis Dokumen
              </p>
              <p className="mt-1 text-2xl font-bold text-[var(--text-primary)]">{stats.totalTypes}</p>
            </div>
            <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-4 py-3.5">
              <p className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                Total Template
              </p>
              <p className="mt-1 text-2xl font-bold text-[var(--text-primary)]">{stats.totalTemplates}</p>
            </div>
            <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-4 py-3.5">
              <p className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                Bawaan Sistem
              </p>
              <p className="mt-1 text-2xl font-bold text-[var(--text-primary)]">{stats.systemCount}</p>
            </div>
            <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-4 py-3.5">
              <p className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                Template Kustom
              </p>
              <p className="mt-1 text-2xl font-bold text-[var(--text-primary)]">{stats.customCount}</p>
            </div>
          </div>

          <SectionCard
            title="Daftar Template Dokumen"
            description={`Menampilkan ${rows.length} dari ${templates.length} template (${types.length} jenis dokumen terdaftar lintas modul).`}
            actions={
              hasActiveFilter ? (
                <Button variant="ghost" onClick={resetFilters}>
                  <RotateCcw className="h-3.5 w-3.5" />
                  Reset Filter
                </Button>
              ) : null
            }
          >
            <div className="space-y-4">
              <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-[minmax(0,1.4fr)_200px_190px_170px]">
                <div className="relative">
                  <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                  <TextInput
                    value={search}
                    onChange={(event) => setSearch(event.target.value)}
                    placeholder="Cari nama template, kode, jenis dokumen, atau modul..."
                    className="pl-9"
                    aria-label="Cari template dokumen"
                  />
                </div>
                <SelectInput
                  aria-label="Filter modul"
                  value={moduleFilter}
                  onChange={(event) => setModuleFilter(event.target.value)}
                >
                  <option value="all">Semua Modul</option>
                  {moduleOptions.map((option) => (
                    <option key={option.value} value={option.value}>
                      {option.label}
                    </option>
                  ))}
                </SelectInput>
                <SelectInput
                  aria-label="Filter jenis template"
                  value={kindFilter}
                  onChange={(event) =>
                    setKindFilter(event.target.value as 'all' | 'system' | 'custom')
                  }
                >
                  <option value="all">Semua Jenis</option>
                  <option value="system">Bawaan Sistem</option>
                  <option value="custom">Kustom</option>
                </SelectInput>
                <SelectInput
                  aria-label="Filter status template"
                  value={statusFilter}
                  onChange={(event) =>
                    setStatusFilter(event.target.value as 'all' | 'active' | 'inactive')
                  }
                >
                  <option value="all">Semua Status</option>
                  <option value="active">Aktif</option>
                  <option value="inactive">Nonaktif</option>
                </SelectInput>
              </div>

              {isLoading ? (
                <LoadingBlock label="Memuat daftar template dokumen..." />
              ) : typesQuery.isError || templatesQuery.isError ? (
                <Alert tone="error">
                  {extractErrorMessage(
                    typesQuery.error ?? templatesQuery.error,
                    'Gagal memuat master template dokumen',
                  )}
                </Alert>
              ) : rows.length === 0 ? (
                <EmptyState
                  icon={FileText}
                  title="Template dokumen tidak ditemukan"
                  description="Ubah kata kunci pencarian atau sesuaikan filter di atas."
                />
              ) : (
                <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
                  <table className="w-full min-w-[920px] border-collapse text-left text-xs">
                    <thead>
                      <tr className="border-b border-[var(--border-card)] bg-[var(--bg-app-alt)] text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                        <th className="px-4 py-3">Template</th>
                        <th className="px-4 py-3">Jenis Dokumen</th>
                        <th className="px-4 py-3">Cakupan</th>
                        <th className="px-4 py-3">Verifikasi Publik</th>
                        <th className="px-4 py-3">Status</th>
                        <th className="px-4 py-3">Diperbarui</th>
                        <th className="px-4 py-3 text-right">Aksi</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-[var(--border-card)] bg-[var(--bg-surface)]">
                      {rows.map(({ template, documentType }) => (
                        <tr
                          key={template.id}
                          onClick={() => openDetail(template.id)}
                          className="cursor-pointer transition hover:bg-[var(--bg-muted)]/40"
                        >
                          <td className="px-4 py-3.5 align-top">
                            <p className="font-bold text-[var(--text-primary)]">{template.name}</p>
                            <p className="mt-0.5 font-mono text-[11px] text-[var(--text-secondary)]">
                              {template.template_code} · v{template.version}
                            </p>
                          </td>
                          <td className="px-4 py-3.5 align-top">
                            <p className="font-semibold text-[var(--text-primary)]">
                              {documentType?.name || template.document_type_name}
                            </p>
                            <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">
                              {moduleLabel(documentType?.module || '')} ·{' '}
                              {renderModeLabel(documentType?.default_render_mode)}
                            </p>
                          </td>
                          <td className="px-4 py-3.5 align-top text-[var(--text-secondary)]">
                            {templateScopeLabel(template)}
                          </td>
                          <td className="px-4 py-3.5 align-top text-[var(--text-secondary)]">
                            {documentType?.is_public_verifiable
                              ? maskingPolicyLabel(documentType.public_masking_policy)
                              : 'Tidak Tersedia'}
                          </td>
                          <td className="px-4 py-3.5 align-top">
                            <div className="flex flex-wrap gap-1.5">
                              {template.is_system ? (
                                <Badge tone="info">Bawaan Sistem (Baca-Saja)</Badge>
                              ) : (
                                <Badge tone="primary">Kustom</Badge>
                              )}
                              {template.is_default ? <Badge tone="success">Default</Badge> : null}
                              {!template.is_active ? <Badge tone="neutral">Nonaktif</Badge> : null}
                              {template.has_system_update ? (
                                <Badge tone="warning">Pembaruan Sistem</Badge>
                              ) : null}
                            </div>
                          </td>
                          <td className="whitespace-nowrap px-4 py-3.5 align-top text-[11px] text-[var(--text-secondary)]">
                            {formatDateTime(template.updated_at)}
                          </td>
                          <td className="whitespace-nowrap px-4 py-3.5 text-right align-top">
                            <div
                              className="inline-flex items-center justify-end gap-1.5"
                              onClick={(event) => event.stopPropagation()}
                            >
                              <button
                                type="button"
                                onClick={() => openDetail(template.id)}
                                className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-3 py-1.5 text-xs font-semibold text-[var(--text-primary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)]"
                              >
                                {template.is_system || !canManage ? (
                                  <>
                                    <Eye className="h-3.5 w-3.5" />
                                    Detail
                                  </>
                                ) : (
                                  <>
                                    <Pencil className="h-3.5 w-3.5" />
                                    Ubah
                                  </>
                                )}
                              </button>
                              {template.is_system ? (
                                <PermissionGuard permission="documents:template:manage">
                                  <button
                                    type="button"
                                    aria-label={`Duplikasi ${template.name}`}
                                    title="Duplikasi & Ubah"
                                    onClick={() =>
                                      setDuplicateModal({
                                        sources: [template],
                                        initialSourceId: template.id,
                                        allowChangeSource: false,
                                      })
                                    }
                                    className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] text-[var(--text-secondary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)]"
                                  >
                                    <Copy className="h-3.5 w-3.5" />
                                  </button>
                                </PermissionGuard>
                              ) : null}
                            </div>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </SectionCard>
        </>
      )}

      {duplicateModal ? (
        <DuplicateTemplateModal
          sources={duplicateModal.sources}
          initialSourceId={duplicateModal.initialSourceId}
          allowChangeSource={duplicateModal.allowChangeSource}
          scopeOptions={scopeOptions}
          onClose={() => setDuplicateModal(null)}
          onDone={(created) => {
            pendingTemplateSelectionRef.current = created.id
            queryClient.setQueryData<DocumentTemplate[]>(['document-templates', 'all'], (previous) =>
              previous ? [...previous.filter((item) => item.id !== created.id), created] : [created],
            )
            setDuplicateModal(null)
            setSelectedTemplateId(created.id)
            window.scrollTo({ top: 0, behavior: 'smooth' })
          }}
        />
      ) : null}
    </div>
  )
}