import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, CalendarRange, Crown, History, Info, Layers, Save, Wallet } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { membershipApi } from '../master/membership/api'
import type { CreateMembershipPayload, Membership } from '../master/membership/types'
import { AuditTimeline } from './AuditTimeline'
import { PriceMatrixTab } from './PriceMatrixTab'
import { QuotaPoolBuilder } from './QuotaPoolBuilder'
import { formatNumber, formatRupiah } from './format'
import { formatOptionLabel, useCatalogCategories, useMembershipBenefits } from './hooks'
import {
  Alert,
  Badge,
  Button,
  Field,
  LoadingBlock,
  SectionCard,
  SelectInput,
  TabBar,
  TextArea,
  TextInput,
  Toggle,
} from './ui'

interface MembershipFormState {
  code: string
  name: string
  description: string
  categoryId: number | ''
  durationMonths: string
  cycleLengthMonths: string
  isQuotaRollover: boolean
  gracePeriodDays: string
  isActive: boolean
}

function emptyMembershipForm(): MembershipFormState {
  return {
    code: '',
    name: '',
    description: '',
    categoryId: '',
    durationMonths: '12',
    cycleLengthMonths: '1',
    isQuotaRollover: false,
    gracePeriodDays: '0',
    isActive: true,
  }
}

function fromMembership(item: Membership): MembershipFormState {
  return {
    code: item.code,
    name: item.name,
    description: item.description ?? '',
    categoryId: item.category_id ?? '',
    durationMonths: String(item.duration_months),
    cycleLengthMonths: String(item.cycle_length_months),
    isQuotaRollover: item.is_quota_rollover,
    gracePeriodDays: String(item.grace_period_days),
    isActive: item.is_active,
  }
}

function toMembershipPayload(form: MembershipFormState): CreateMembershipPayload {
  return {
    code: form.code.trim(),
    name: form.name.trim(),
    description: form.description.trim() ? form.description.trim() : null,
    category_id: form.categoryId === '' ? null : Number(form.categoryId),
    duration_months: Number(form.durationMonths),
    cycle_length_months: Number(form.cycleLengthMonths),
    is_quota_rollover: form.isQuotaRollover,
    grace_period_days: Number(form.gracePeriodDays || 0),
    is_active: form.isActive,
  }
}

function CyclePreview({ membershipId, durationMonths, cycleLengthMonths }: { membershipId: number; durationMonths: number; cycleLengthMonths: number }) {
  const benefitsQuery = useMembershipBenefits(membershipId)
  const duration = Math.max(1, durationMonths || 1)
  const cycleLength = Math.max(1, cycleLengthMonths || 1)
  const totalCycles = Math.ceil(duration / cycleLength)
  const benefits = (benefitsQuery.data ?? []).filter((benefit) => benefit.is_active)

  const cycles = Array.from({ length: totalCycles }, (_, index) => {
    const cycleNumber = index + 1
    const start = index * cycleLength + 1
    const end = Math.min((index + 1) * cycleLength, duration)
    const applicable = benefits.filter((benefit) => benefit.cycle_number === null || benefit.cycle_number === cycleNumber)
    return { cycleNumber, start, end, applicable }
  })

  return (
    <div className="space-y-4">
      <SectionCard
        title="Live Cycle Preview"
        description={`Simulasi ${totalCycles} siklus untuk durasi ${duration} bulan (${cycleLength} bulan per siklus). Benefit dengan siklus kosong berlaku di semua siklus.`}
        actions={<Badge tone="primary">{formatNumber(totalCycles)} siklus</Badge>}
      >
        {benefitsQuery.isLoading ? (
          <LoadingBlock label="Memuat benefit membership..." />
        ) : (
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            {cycles.map((cycle) => (
              <div key={cycle.cycleNumber} className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
                <div className="flex items-center justify-between gap-2">
                  <p className="text-xs font-bold uppercase tracking-wider text-[var(--text-primary)]">Siklus {cycle.cycleNumber}</p>
                  <Badge tone="info">Bulan {cycle.start}–{cycle.end}</Badge>
                </div>
                <div className="mt-3 space-y-1.5">
                  {cycle.applicable.length === 0 ? (
                    <p className="text-[11px] text-[var(--text-secondary)]">Belum ada benefit untuk siklus ini.</p>
                  ) : (
                    cycle.applicable.map((benefit) => (
                      <div key={`${cycle.cycleNumber}-${benefit.id}`} className="flex items-center justify-between gap-2 text-[11px]">
                        <span className="truncate text-[var(--text-secondary)]">
                          {benefit.name}
                          {benefit.cycle_number === null && <span className="ml-1 text-[var(--primary)]">• semua</span>}
                        </span>
                        <span className="shrink-0 font-semibold text-[var(--text-primary)]">
                          {formatNumber(benefit.quota_per_cycle)} {benefit.unit_name || 'kuota'}
                        </span>
                      </div>
                    ))
                  )}
                </div>
                <div className="mt-3 border-t border-[var(--border-card)] pt-2 text-[10px] text-[var(--text-secondary)]">
                  Total kuota siklus: {formatNumber(cycle.applicable.reduce((sum, benefit) => sum + benefit.quota_per_cycle, 0))}
                </div>
              </div>
            ))}
          </div>
        )}
      </SectionCard>

      <div className="grid gap-3 sm:grid-cols-3">
        <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-4 py-3.5 shadow-xs">
          <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Benefit Semua Siklus</p>
          <p className="mt-1 text-lg font-bold text-[var(--text-primary)]">
            {benefits.filter((benefit) => benefit.cycle_number === null).length}
          </p>
        </div>
        <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-4 py-3.5 shadow-xs">
          <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Benefit Spesifik Siklus</p>
          <p className="mt-1 text-lg font-bold text-[var(--text-primary)]">
            {benefits.filter((benefit) => benefit.cycle_number !== null).length}
          </p>
        </div>
        <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-4 py-3.5 shadow-xs">
          <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Nilai Alokasi / Siklus</p>
          <p className="mt-1 text-lg font-bold text-[var(--text-primary)]">
            {formatRupiah(benefits.reduce((sum, benefit) => sum + benefit.quota_per_cycle * benefit.allocated_price_per_quota, 0))}
          </p>
        </div>
      </div>
    </div>
  )
}

const TABS = [
  { id: 'general', label: 'General & Rules', icon: Info },
  { id: 'pricing', label: 'Pricing & Floor Price', icon: Wallet },
  { id: 'cycles', label: 'Cycle Builder', icon: Layers },
  { id: 'audit', label: 'Audit History', icon: History },
]

export function MembershipWorkspace() {
  const { id } = useParams<{ id: string }>()
  const isNew = !id
  const membershipId = id ? Number(id) : 0
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [tab, setTab] = useState('general')
  const [form, setForm] = useState<MembershipFormState>(emptyMembershipForm)
  const [error, setError] = useState<string | null>(null)
  const [banner, setBanner] = useState<string | null>(null)
  const categories = useCatalogCategories()

  const membershipQuery = useQuery({
    queryKey: ['catalog-membership', membershipId],
    queryFn: () => membershipApi.getById(membershipId),
    enabled: membershipId > 0,
  })

  useEffect(() => {
    if (membershipQuery.data) {
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setForm(fromMembership(membershipQuery.data))
    }
  }, [membershipQuery.data])

  const saveMutation = useMutation({
    mutationFn: () => {
      const payload = toMembershipPayload(form)
      return membershipId > 0 ? membershipApi.update(membershipId, payload) : membershipApi.create(payload)
    },
    onSuccess: (saved) => {
      setError(null)
      setBanner(isNew ? 'Membership berhasil dibuat. Lanjutkan menyusun benefit per siklus.' : 'Membership berhasil diperbarui.')
      setForm(fromMembership(saved))
      void queryClient.invalidateQueries({ queryKey: ['catalog-memberships'] })
      void queryClient.invalidateQueries({ queryKey: ['catalog-membership', saved.id] })
      if (isNew) navigate(`/master/memberships/${saved.id}`, { replace: true })
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan membership')),
  })

  const validation = useMemo(() => {
    if (!form.code.trim()) return 'Kode membership wajib diisi.'
    if (!form.name.trim()) return 'Nama membership wajib diisi.'
    if (!form.durationMonths || Number(form.durationMonths) <= 0) return 'Durasi harus lebih besar dari 0 bulan.'
    if (!form.cycleLengthMonths || Number(form.cycleLengthMonths) <= 0) return 'Panjang siklus harus lebih besar dari 0 bulan.'
    if (Number(form.gracePeriodDays) < 0) return 'Grace period tidak boleh negatif.'
    return null
  }, [form])

  const availableTabs = TABS.map((item) => ({
    ...item,
    disabled: isNew && (item.id === 'pricing' || item.id === 'cycles' || item.id === 'audit'),
  }))

  const durationMonths = Number(form.durationMonths || 0)
  const cycleLengthMonths = Number(form.cycleLengthMonths || 0)
  const totalCycles = Math.max(1, Math.ceil((durationMonths || 1) / (cycleLengthMonths || 1)))

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-center gap-3">
          <Link
            to="/master/memberships"
            className="inline-flex h-9 w-9 items-center justify-center rounded-xl border border-[var(--border-card)] text-[var(--text-secondary)] hover:border-[var(--primary)] hover:text-[var(--primary)]"
            aria-label="Kembali ke daftar membership"
          >
            <ArrowLeft className="h-4 w-4" />
          </Link>
          <div>
            <p className="text-[11px] font-bold uppercase tracking-[0.18em] text-[var(--primary)]">Membership Workspace</p>
            <h1 className="flex items-center gap-2 text-xl font-bold text-[var(--text-primary)]">
              <Crown className="h-5 w-5 text-[var(--primary)]" />
              {isNew ? 'Membership Baru' : membershipQuery.data?.name ?? 'Membership'}
            </h1>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {!isNew && <Badge tone={form.isActive ? 'success' : 'danger'}>{form.isActive ? 'Aktif' : 'Nonaktif'}</Badge>}
          {!isNew && <Badge tone="info">{totalCycles} siklus</Badge>}
          {form.isQuotaRollover && <Badge tone="warning">Rollover</Badge>}
          <PermissionGuard permission={isNew ? 'master:membership:create' : 'master:membership:update'}>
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
              {saveMutation.isPending ? 'Menyimpan...' : isNew ? 'Simpan Membership' : 'Simpan Perubahan'}
            </Button>
          </PermissionGuard>
        </div>
      </div>

      {banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}
      {error && <Alert tone="error" onClose={() => setError(null)}>{error}</Alert>}
      {membershipQuery.isError && (
        <Alert tone="error">{extractErrorMessage(membershipQuery.error, 'Gagal memuat membership')}</Alert>
      )}

      <TabBar tabs={availableTabs} active={tab} onChange={setTab} />

      {tab === 'general' && (
        <div className="grid gap-4 lg:grid-cols-3">
          <div className="space-y-4 lg:col-span-2">
            <SectionCard title="Identitas Membership" description="Kode unik, nama program, dan deskripsi.">
              <div className="grid gap-4 sm:grid-cols-2">
                <Field label="Kode Membership" required>
                  <TextInput value={form.code} onChange={(event) => setForm((prev) => ({ ...prev, code: event.target.value }))} placeholder="MEM-0001" />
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
                  <Field label="Nama Membership" required>
                    <TextInput
                      value={form.name}
                      onChange={(event) => setForm((prev) => ({ ...prev, name: event.target.value }))}
                      placeholder="Contoh: Glow Member Platinum"
                    />
                  </Field>
                </div>
                <div className="sm:col-span-2">
                  <Field label="Deskripsi">
                    <TextArea
                      rows={3}
                      value={form.description}
                      onChange={(event) => setForm((prev) => ({ ...prev, description: event.target.value }))}
                      placeholder="Deskripsi program dan keuntungan utama"
                    />
                  </Field>
                </div>
              </div>
            </SectionCard>

            <SectionCard title="Durasi & Siklus" description="Menentukan jumlah siklus dan kapan kuota diperbarui.">
              <div className="grid gap-4 sm:grid-cols-3">
                <Field label="Durasi (Bulan)" required>
                  <TextInput
                    type="number"
                    min="1"
                    value={form.durationMonths}
                    onChange={(event) => setForm((prev) => ({ ...prev, durationMonths: event.target.value }))}
                  />
                </Field>
                <Field label="Panjang Siklus (Bulan)" required hint="Contoh: 1 = bulanan.">
                  <TextInput
                    type="number"
                    min="1"
                    value={form.cycleLengthMonths}
                    onChange={(event) => setForm((prev) => ({ ...prev, cycleLengthMonths: event.target.value }))}
                  />
                </Field>
                <Field label="Grace Period (Hari)">
                  <TextInput
                    type="number"
                    min="0"
                    value={form.gracePeriodDays}
                    onChange={(event) => setForm((prev) => ({ ...prev, gracePeriodDays: event.target.value }))}
                  />
                </Field>
              </div>
              <div className="mt-4 flex flex-wrap items-center gap-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-3 text-[11px] text-[var(--text-secondary)]">
                <CalendarRange className="h-4 w-4 text-[var(--primary)]" />
                Durasi {formatNumber(durationMonths || 0)} bulan akan terbagi menjadi <strong className="mx-1 text-[var(--text-primary)]">{totalCycles} siklus</strong> dengan panjang {formatNumber(cycleLengthMonths || 0)} bulan per siklus.
              </div>
            </SectionCard>

            <SectionCard title="Aturan Kuota" description="Rollover menentukan apakah sisa kuota dibawa ke siklus berikutnya.">
              <Toggle
                label="Quota Rollover"
                description="Sisa kuota siklus sebelumnya otomatis dibawa ke siklus berikutnya."
                checked={form.isQuotaRollover}
                onChange={(next) => setForm((prev) => ({ ...prev, isQuotaRollover: next }))}
              />
            </SectionCard>
          </div>

          <div className="space-y-4">
            <SectionCard title="Status">
              <Toggle
                label="Membership Aktif"
                description="Membership nonaktif tidak dapat dijual atau diperpanjang."
                checked={form.isActive}
                onChange={(next) => setForm((prev) => ({ ...prev, isActive: next }))}
              />
            </SectionCard>
            <SectionCard title="Ringkasan Siklus">
              <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-3">
                <p className="text-2xl font-bold text-[var(--text-primary)]">{totalCycles} siklus</p>
                <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
                  {formatNumber(durationMonths || 0)} bulan ÷ {formatNumber(cycleLengthMonths || 1)} bulan per siklus.
                </p>
              </div>
            </SectionCard>
            {!isNew && membershipQuery.data && (
              <SectionCard title="Metadata">
                <dl className="space-y-2 text-[11px] text-[var(--text-secondary)]">
                  <div className="flex items-center justify-between gap-2">
                    <dt>ID</dt>
                    <dd className="font-mono text-[var(--text-primary)]">#{membershipQuery.data.id}</dd>
                  </div>
                  <div className="flex items-center justify-between gap-2">
                    <dt>Dibuat</dt>
                    <dd className="text-[var(--text-primary)]">{membershipQuery.data.created_at.slice(0, 10)}</dd>
                  </div>
                </dl>
              </SectionCard>
            )}
          </div>
        </div>
      )}

      {tab === 'pricing' && !isNew && (
        <PriceMatrixTab itemType="MEMBERSHIP" ownerId={membershipId} ownerLabel={form.name || `Membership #${membershipId}`} />
      )}

      {tab === 'cycles' && !isNew && (
        <div className="space-y-4">
          <QuotaPoolBuilder mode="membership" ownerId={membershipId} cycleCount={totalCycles} />
          <CyclePreview membershipId={membershipId} durationMonths={durationMonths} cycleLengthMonths={cycleLengthMonths} />
        </div>
      )}

      {tab === 'audit' && !isNew && <AuditTimeline itemType="MEMBERSHIP" ownerId={membershipId} />}
    </div>
  )
}
