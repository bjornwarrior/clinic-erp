import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, Gift, History, Info, Layers, Save, Wallet } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { DocumentActionMenu } from '../documents/DocumentActionMenu'
import { packagecatalogApi } from '../master/packagecatalog/api'
import type { CreatePackagePayload, Package } from '../master/packagecatalog/types'
import { AuditTimeline } from './AuditTimeline'
import { PriceMatrixTab } from './PriceMatrixTab'
import { QuotaPoolBuilder } from './QuotaPoolBuilder'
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

interface PackageFormState {
  code: string
  name: string
  description: string
  categoryId: number | ''
  validityMonths: string
  isShareable: boolean
  isActive: boolean
}

function emptyPackageForm(): PackageFormState {
  return {
    code: '',
    name: '',
    description: '',
    categoryId: '',
    validityMonths: '12',
    isShareable: false,
    isActive: true,
  }
}

function fromPackage(item: Package): PackageFormState {
  return {
    code: item.code,
    name: item.name,
    description: item.description ?? '',
    categoryId: item.category_id ?? '',
    validityMonths: item.validity_months === null ? '' : String(item.validity_months),
    isShareable: item.is_shareable,
    isActive: item.is_active,
  }
}

function toPackagePayload(form: PackageFormState): CreatePackagePayload {
  return {
    code: form.code.trim(),
    name: form.name.trim(),
    description: form.description.trim() ? form.description.trim() : null,
    category_id: form.categoryId === '' ? null : Number(form.categoryId),
    validity_months: form.validityMonths.trim() === '' ? null : Number(form.validityMonths),
    is_shareable: form.isShareable,
    is_active: form.isActive,
  }
}

const TABS = [
  { id: 'general', label: 'General & Rules', icon: Info },
  { id: 'pricing', label: 'Pricing & Floor Price', icon: Wallet },
  { id: 'benefits', label: 'Shared Quota Pool', icon: Layers },
  { id: 'audit', label: 'Audit History', icon: History },
]

export function PackageWorkspace() {
  const { id } = useParams<{ id: string }>()
  const isNew = !id
  const packageId = id ? Number(id) : 0
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [tab, setTab] = useState('general')
  const [form, setForm] = useState<PackageFormState>(emptyPackageForm)
  const [error, setError] = useState<string | null>(null)
  const [banner, setBanner] = useState<string | null>(null)
  const categories = useCatalogCategories()

  const packageQuery = useQuery({
    queryKey: ['catalog-package', packageId],
    queryFn: () => packagecatalogApi.getById(packageId),
    enabled: packageId > 0,
  })

  useEffect(() => {
    if (packageQuery.data) {
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setForm(fromPackage(packageQuery.data))
    }
  }, [packageQuery.data])

  const saveMutation = useMutation({
    mutationFn: () => {
      const payload = toPackagePayload(form)
      return packageId > 0 ? packagecatalogApi.update(packageId, payload) : packagecatalogApi.create(payload)
    },
    onSuccess: (saved) => {
      setError(null)
      setBanner(isNew ? 'Paket berhasil dibuat. Lanjutkan menyusun shared quota pool.' : 'Paket berhasil diperbarui.')
      setForm(fromPackage(saved))
      void queryClient.invalidateQueries({ queryKey: ['catalog-packages'] })
      void queryClient.invalidateQueries({ queryKey: ['catalog-package', saved.id] })
      if (isNew) navigate(`/master/packages/${saved.id}`, { replace: true })
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan paket')),
  })

  const validation = useMemo(() => {
    if (!form.code.trim()) return 'Kode paket wajib diisi.'
    if (!form.name.trim()) return 'Nama paket wajib diisi.'
    if (form.validityMonths.trim() !== '' && Number(form.validityMonths) <= 0) return 'Masa berlaku harus lebih besar dari 0 bulan.'
    return null
  }, [form])

  const availableTabs = TABS.map((item) => ({
    ...item,
    disabled: isNew && (item.id === 'pricing' || item.id === 'benefits' || item.id === 'audit'),
  }))

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-center gap-3">
          <Link
            to="/master/packages"
            className="inline-flex h-9 w-9 items-center justify-center rounded-xl border border-[var(--border-card)] text-[var(--text-secondary)] hover:border-[var(--primary)] hover:text-[var(--primary)]"
            aria-label="Kembali ke daftar paket"
          >
            <ArrowLeft className="h-4 w-4" />
          </Link>
          <div>
            <p className="text-[11px] font-bold uppercase tracking-[0.18em] text-[var(--primary)]">Package Workspace</p>
            <h1 className="flex items-center gap-2 text-xl font-bold text-[var(--text-primary)]">
              <Gift className="h-5 w-5 text-[var(--primary)]" />
              {isNew ? 'Paket Baru' : packageQuery.data?.name ?? 'Paket'}
            </h1>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {!isNew && <Badge tone={form.isActive ? 'success' : 'danger'}>{form.isActive ? 'Aktif' : 'Nonaktif'}</Badge>}
          {form.isShareable && <Badge tone="info">Shareable</Badge>}
          {!isNew && (
            <DocumentActionMenu
              docType="CATALOG_SKU_SHEET"
              sourceRef={`PACKAGE:${packageId}`}
              documentNumber={form.code || undefined}
              label="Dokumen SKU"
              menuPosition="bottom"
            />
          )}
          <PermissionGuard permission={isNew ? 'master:package:create' : 'master:package:update'}>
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
              {saveMutation.isPending ? 'Menyimpan...' : isNew ? 'Simpan Paket' : 'Simpan Perubahan'}
            </Button>
          </PermissionGuard>
        </div>
      </div>

      {banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}
      {error && <Alert tone="error" onClose={() => setError(null)}>{error}</Alert>}
      {packageQuery.isError && (
        <Alert tone="error">{extractErrorMessage(packageQuery.error, 'Gagal memuat paket')}</Alert>
      )}

      <TabBar tabs={availableTabs} active={tab} onChange={setTab} />

      {tab === 'general' && (
        <div className="grid gap-4 lg:grid-cols-3">
          <div className="space-y-4 lg:col-span-2">
            <SectionCard title="Identitas Paket" description="Kode unik, nama bundle, dan deskripsi untuk katalog.">
              <div className="grid gap-4 sm:grid-cols-2">
                <Field label="Kode Paket" required>
                  <TextInput value={form.code} onChange={(event) => setForm((prev) => ({ ...prev, code: event.target.value }))} placeholder="PKG-0001" />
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
                  <Field label="Nama Paket" required>
                    <TextInput
                      value={form.name}
                      onChange={(event) => setForm((prev) => ({ ...prev, name: event.target.value }))}
                      placeholder="Contoh: Glow Bundle 3x"
                    />
                  </Field>
                </div>
                <div className="sm:col-span-2">
                  <Field label="Deskripsi">
                    <TextArea
                      rows={3}
                      value={form.description}
                      onChange={(event) => setForm((prev) => ({ ...prev, description: event.target.value }))}
                      placeholder="Deskripsi isi paket dan benefit utama"
                    />
                  </Field>
                </div>
              </div>
            </SectionCard>

            <SectionCard title="Aturan Paket" description="Masa berlaku dan apakah kuota dapat dibagikan antar anggota.">
              <div className="grid gap-4 sm:grid-cols-2">
                <Field label="Masa Berlaku (Bulan)" hint="Kosongkan bila paket tanpa batas waktu.">
                  <TextInput
                    type="number"
                    min="1"
                    value={form.validityMonths}
                    onChange={(event) => setForm((prev) => ({ ...prev, validityMonths: event.target.value }))}
                    placeholder="12"
                  />
                </Field>
                <div className="flex items-end">
                  <Toggle
                    label="Shareable antar anggota"
                    description="Kuota paket dapat digunakan oleh anggota keluarga/group."
                    checked={form.isShareable}
                    onChange={(next) => setForm((prev) => ({ ...prev, isShareable: next }))}
                  />
                </div>
              </div>
            </SectionCard>
          </div>

          <div className="space-y-4">
            <SectionCard title="Status">
              <Toggle
                label="Paket Aktif"
                description="Paket nonaktif tidak dapat dijual di POS."
                checked={form.isActive}
                onChange={(next) => setForm((prev) => ({ ...prev, isActive: next }))}
              />
            </SectionCard>
            <SectionCard title="Alur Penyusunan">
              <ol className="space-y-2 text-[11px] text-[var(--text-secondary)]">
                <li><span className="font-semibold text-[var(--text-primary)]">1. General & Rules</span> — identitas dan masa berlaku paket.</li>
                <li><span className="font-semibold text-[var(--text-primary)]">2. Pricing</span> — harga nasional, floor, dan override cabang.</li>
                <li><span className="font-semibold text-[var(--text-primary)]">3. Shared Quota Pool</span> — benefit card, quota, dan choice item.</li>
                <li><span className="font-semibold text-[var(--text-primary)]">4. Audit</span> — riwayat perubahan harga.</li>
              </ol>
            </SectionCard>
            {!isNew && packageQuery.data && (
              <SectionCard title="Metadata">
                <dl className="space-y-2 text-[11px] text-[var(--text-secondary)]">
                  <div className="flex items-center justify-between gap-2">
                    <dt>ID</dt>
                    <dd className="font-mono text-[var(--text-primary)]">#{packageQuery.data.id}</dd>
                  </div>
                  <div className="flex items-center justify-between gap-2">
                    <dt>Dibuat</dt>
                    <dd className="text-[var(--text-primary)]">{packageQuery.data.created_at.slice(0, 10)}</dd>
                  </div>
                </dl>
              </SectionCard>
            )}
          </div>
        </div>
      )}

      {tab === 'pricing' && !isNew && (
        <PriceMatrixTab itemType="PACKAGE" ownerId={packageId} ownerLabel={form.name || `Paket #${packageId}`} />
      )}

      {tab === 'benefits' && !isNew && <QuotaPoolBuilder mode="package" ownerId={packageId} />}

      {tab === 'audit' && !isNew && <AuditTimeline itemType="PACKAGE" ownerId={packageId} />}
    </div>
  )
}
