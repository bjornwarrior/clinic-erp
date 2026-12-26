import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, FlaskConical, History, Info, Save, Stethoscope, Wallet } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { DocumentActionMenu } from '../documents/DocumentActionMenu'
import { treatmentApi } from '../master/treatment/api'
import type { CreateTreatmentPayload, Treatment } from '../master/treatment/types'
import { AuditTimeline } from './AuditTimeline'
import { BomBuilderTab } from './BomBuilderTab'
import { PriceMatrixTab } from './PriceMatrixTab'
import { formatOptionLabel, useCatalogCategories } from './hooks'
import {
  Alert,
  Badge,
  Button,
  Field,
  SectionCard,
  SelectInput,
  TabBar,
  TextArea,
  TextInput,
  Toggle,
} from './ui'

interface TreatmentFormState {
  code: string
  name: string
  description: string
  categoryId: number | ''
  durationMinutes: string
  validityMonths: string
  bomVersion: number
  requiresDoctor: boolean
  requiresConsent: boolean
  isActive: boolean
}

function emptyTreatmentForm(): TreatmentFormState {
  return {
    code: '',
    name: '',
    description: '',
    categoryId: '',
    durationMinutes: '30',
    validityMonths: '12',
    bomVersion: 1,
    requiresDoctor: false,
    requiresConsent: false,
    isActive: true,
  }
}

function fromTreatment(treatment: Treatment): TreatmentFormState {
  return {
    code: treatment.code,
    name: treatment.name,
    description: treatment.description ?? '',
    categoryId: treatment.category_id ?? '',
    durationMinutes: String(treatment.duration_minutes),
    validityMonths: treatment.validity_months === null ? '' : String(treatment.validity_months),
    bomVersion: treatment.bom_version,
    requiresDoctor: treatment.requires_doctor,
    requiresConsent: treatment.requires_consent,
    isActive: treatment.is_active,
  }
}

function toTreatmentPayload(form: TreatmentFormState): CreateTreatmentPayload {
  return {
    code: form.code.trim(),
    name: form.name.trim(),
    description: form.description.trim() ? form.description.trim() : null,
    category_id: form.categoryId === '' ? null : Number(form.categoryId),
    duration_minutes: Number(form.durationMinutes),
    validity_months: form.validityMonths.trim() === '' ? null : Number(form.validityMonths),
    bom_version: form.bomVersion,
    requires_doctor: form.requiresDoctor,
    requires_consent: form.requiresConsent,
    is_active: form.isActive,
  }
}

const TABS = [
  { id: 'general', label: 'General & Rules', icon: Info },
  { id: 'pricing', label: 'Pricing & Floor Price', icon: Wallet },
  { id: 'bom', label: 'Formularium (BOM)', icon: FlaskConical },
  { id: 'audit', label: 'Audit History', icon: History },
]

export function TreatmentWorkspace() {
  const { id } = useParams<{ id: string }>()
  const isNew = !id
  const treatmentId = id ? Number(id) : 0
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [tab, setTab] = useState('general')
  const [form, setForm] = useState<TreatmentFormState>(emptyTreatmentForm)
  const [error, setError] = useState<string | null>(null)
  const [banner, setBanner] = useState<string | null>(null)
  const categories = useCatalogCategories()

  const treatmentQuery = useQuery({
    queryKey: ['catalog-treatment', treatmentId],
    queryFn: () => treatmentApi.getById(treatmentId),
    enabled: treatmentId > 0,
  })

  useEffect(() => {
    if (treatmentQuery.data) {
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setForm(fromTreatment(treatmentQuery.data))
    }
  }, [treatmentQuery.data])

  const saveMutation = useMutation({
    mutationFn: () => {
      const payload = toTreatmentPayload(form)
      return treatmentId > 0 ? treatmentApi.update(treatmentId, payload) : treatmentApi.create(payload)
    },
    onSuccess: (saved) => {
      setError(null)
      setBanner(isNew ? 'Treatment berhasil dibuat. Lanjutkan menyusun BOM dan harga.' : 'Treatment berhasil diperbarui.')
      setForm(fromTreatment(saved))
      void queryClient.invalidateQueries({ queryKey: ['catalog-treatments'] })
      void queryClient.invalidateQueries({ queryKey: ['catalog-treatment', saved.id] })
      if (isNew) navigate(`/master/treatments/${saved.id}`, { replace: true })
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan treatment')),
  })

  const validation = useMemo(() => {
    if (!form.code.trim()) return 'Kode treatment wajib diisi.'
    if (!form.name.trim()) return 'Nama treatment wajib diisi.'
    if (!form.durationMinutes || Number(form.durationMinutes) <= 0) return 'Durasi harus lebih besar dari 0 menit.'
    if (form.validityMonths.trim() !== '' && Number(form.validityMonths) <= 0) return 'Masa berlaku harus lebih besar dari 0 bulan.'
    return null
  }, [form])

  const availableTabs = TABS.map((item) => ({
    ...item,
    disabled: isNew && (item.id === 'pricing' || item.id === 'bom' || item.id === 'audit'),
  }))

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-center gap-3">
          <Link
            to="/master/treatments"
            className="inline-flex h-9 w-9 items-center justify-center rounded-xl border border-[var(--border-card)] text-[var(--text-secondary)] hover:border-[var(--primary)] hover:text-[var(--primary)]"
            aria-label="Kembali ke daftar treatment"
          >
            <ArrowLeft className="h-4 w-4" />
          </Link>
          <div>
            <p className="text-[11px] font-bold uppercase tracking-[0.18em] text-[var(--primary)]">Treatment Workspace</p>
            <h1 className="flex items-center gap-2 text-xl font-bold text-[var(--text-primary)]">
              <Stethoscope className="h-5 w-5 text-[var(--primary)]" />
              {isNew ? 'Treatment Baru' : treatmentQuery.data?.name ?? 'Treatment'}
            </h1>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {!isNew && <Badge tone={form.isActive ? 'success' : 'danger'}>{form.isActive ? 'Aktif' : 'Nonaktif'}</Badge>}
          {!isNew && <Badge tone="primary">BOM v{form.bomVersion}</Badge>}
          {!isNew && <Badge tone="neutral">{form.durationMinutes || 0} mnt</Badge>}
          {!isNew && (
            <DocumentActionMenu
              docType="CATALOG_SKU_SHEET"
              sourceRef={`TREATMENT:${treatmentId}`}
              documentNumber={form.code || undefined}
              label="Dokumen SKU"
              menuPosition="bottom"
            />
          )}
          <PermissionGuard permission={isNew ? 'master:treatment:create' : 'master:treatment:update'}>
            <Button
              variant="primary"
              onClick={() => {
                setError(null)
                if (validation) {
                  setError(validation)
                  setTab('general')
                  return
                }
                saveMutation.mutate()
              }}
              disabled={saveMutation.isPending}
            >
              <Save className="h-4 w-4" />
              {saveMutation.isPending ? 'Menyimpan...' : isNew ? 'Simpan Treatment' : 'Simpan Perubahan'}
            </Button>
          </PermissionGuard>
        </div>
      </div>

      {banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}
      {error && <Alert tone="error" onClose={() => setError(null)}>{error}</Alert>}
      {treatmentQuery.isError && (
        <Alert tone="error">{extractErrorMessage(treatmentQuery.error, 'Gagal memuat treatment')}</Alert>
      )}

      <TabBar tabs={availableTabs} active={tab} onChange={setTab} />

      {tab === 'general' && (
        <div className="grid gap-4 lg:grid-cols-3">
          <div className="space-y-4 lg:col-span-2">
            <SectionCard title="Identitas Treatment" description="Kode unik, nama layanan, dan deskripsi yang tampil di POS.">
              <div className="grid gap-4 sm:grid-cols-2">
                <Field label="Kode" required>
                  <TextInput
                    value={form.code}
                    onChange={(event) => setForm((prev) => ({ ...prev, code: event.target.value }))}
                    placeholder="TRT-0001"
                  />
                </Field>
                <Field label="Kategori">
                  <SelectInput
                    value={form.categoryId}
                    onChange={(event) =>
                      setForm((prev) => ({ ...prev, categoryId: event.target.value === '' ? '' : Number(event.target.value) }))
                    }
                  >
                    <option value="">Tanpa kategori</option>
                    {(categories.data ?? []).map((option) => (
                      <option key={option.id} value={option.id}>
                        {formatOptionLabel(option)}
                      </option>
                    ))}
                  </SelectInput>
                </Field>
                <div className="sm:col-span-2">
                  <Field label="Nama Treatment" required>
                    <TextInput
                      value={form.name}
                      onChange={(event) => setForm((prev) => ({ ...prev, name: event.target.value }))}
                      placeholder="Contoh: Facial Glow Treatment"
                    />
                  </Field>
                </div>
                <div className="sm:col-span-2">
                  <Field label="Deskripsi">
                    <TextArea
                      rows={3}
                      value={form.description}
                      onChange={(event) => setForm((prev) => ({ ...prev, description: event.target.value }))}
                      placeholder="Deskripsi layanan, indikasi, dan catatan"
                    />
                  </Field>
                </div>
              </div>
            </SectionCard>

            <SectionCard title="Durasi & Validitas" description="Durasi sesi dan masa berlaku paket treatment.">
              <div className="grid gap-4 sm:grid-cols-2">
                <Field label="Durasi (Menit)" required hint="Badge durasi tampil pada daftar treatment.">
                  <TextInput
                    type="number"
                    min="1"
                    value={form.durationMinutes}
                    onChange={(event) => setForm((prev) => ({ ...prev, durationMinutes: event.target.value }))}
                  />
                </Field>
                <Field label="Masa Berlaku (Bulan)" hint="Kosongkan bila tidak memiliki masa berlaku.">
                  <TextInput
                    type="number"
                    min="1"
                    value={form.validityMonths}
                    onChange={(event) => setForm((prev) => ({ ...prev, validityMonths: event.target.value }))}
                    placeholder="12"
                  />
                </Field>
              </div>
            </SectionCard>

            <SectionCard title="Aturan Layanan" description="Persyaratan klinis sebelum treatment dijalankan.">
              <div className="grid gap-3 sm:grid-cols-2">
                <Toggle
                  label="Butuh Dokter"
                  description="Treatment harus dilakukan/diawasi dokter."
                  checked={form.requiresDoctor}
                  onChange={(next) => setForm((prev) => ({ ...prev, requiresDoctor: next }))}
                />
                <Toggle
                  label="Butuh Consent"
                  description="Pasien harus menandatangani informed consent."
                  checked={form.requiresConsent}
                  onChange={(next) => setForm((prev) => ({ ...prev, requiresConsent: next }))}
                />
              </div>
            </SectionCard>
          </div>

          <div className="space-y-4">
            <SectionCard title="Status">
              <Toggle
                label="Treatment Aktif"
                description="Treatment nonaktif tidak muncul di POS dan booking."
                checked={form.isActive}
                onChange={(next) => setForm((prev) => ({ ...prev, isActive: next }))}
              />
            </SectionCard>
            <SectionCard title="BOM Version">
              <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-3">
                <p className="text-2xl font-bold text-[var(--text-primary)]">v{form.bomVersion}</p>
                <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
                  Naik otomatis setiap kali bahan pada formularium ditambah, diubah, atau dihapus.
                </p>
              </div>
            </SectionCard>
            {!isNew && treatmentQuery.data && (
              <SectionCard title="Metadata">
                <dl className="space-y-2 text-[11px] text-[var(--text-secondary)]">
                  <div className="flex items-center justify-between gap-2">
                    <dt>ID</dt>
                    <dd className="font-mono text-[var(--text-primary)]">#{treatmentQuery.data.id}</dd>
                  </div>
                  <div className="flex items-center justify-between gap-2">
                    <dt>Dibuat</dt>
                    <dd className="text-[var(--text-primary)]">{treatmentQuery.data.created_at.slice(0, 10)}</dd>
                  </div>
                  <div className="flex items-center justify-between gap-2">
                    <dt>Diperbarui</dt>
                    <dd className="text-[var(--text-primary)]">{treatmentQuery.data.updated_at.slice(0, 10)}</dd>
                  </div>
                </dl>
              </SectionCard>
            )}
          </div>
        </div>
      )}

      {tab === 'pricing' && !isNew && (
        <PriceMatrixTab itemType="TREATMENT" ownerId={treatmentId} ownerLabel={form.name || `Treatment #${treatmentId}`} />
      )}

      {tab === 'bom' && !isNew && (
        <BomBuilderTab
          treatmentId={treatmentId}
          bomVersion={form.bomVersion}
          onChanged={() => {
            void queryClient.invalidateQueries({ queryKey: ['catalog-treatment', treatmentId] })
            void queryClient.invalidateQueries({ queryKey: ['catalog-treatments'] })
          }}
        />
      )}

      {tab === 'audit' && !isNew && <AuditTimeline itemType="TREATMENT" ownerId={treatmentId} showBom />}
    </div>
  )
}
