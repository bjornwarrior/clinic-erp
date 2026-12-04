import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Boxes, Layers, Plus, Save, Trash2, Users } from 'lucide-react'
import { useState } from 'react'
import { extractErrorMessage } from '../../api/client'
import { membershipbenefitApi } from '../master/membershipbenefit/api'
import { membershipbenefititemApi } from '../master/membershipbenefititem/api'
import { packagebenefitApi } from '../master/packagebenefit/api'
import { packagebenefititemApi } from '../master/packagebenefititem/api'
import type { MembershipBenefit } from '../master/membershipbenefit/types'
import type { MembershipBenefitItem } from '../master/membershipbenefititem/types'
import type { PackageBenefit } from '../master/packagebenefit/types'
import type { PackageBenefitItem } from '../master/packagebenefititem/types'
import { formatNumber, formatRupiah, humanizeEnum } from './format'
import {
  formatOptionLabel,
  useMembershipBenefitItems,
  useMembershipBenefits,
  usePackageBenefitItems,
  usePackageBenefits,
  useProductOptions,
  useTreatmentOptions,
  useUnits,
} from './hooks'
import {
  Alert,
  Badge,
  Button,
  EmptyState,
  Field,
  LoadingBlock,
  SectionCard,
  SelectInput,
  StatCard,
  TextInput,
} from './ui'

export type QuotaPoolMode = 'package' | 'membership'

interface BenefitView {
  id: number
  code: string
  name: string
  description: string | null
  quota: number
  unitId: number
  unitName: string | null
  allocatedPrice: number
  sortOrder: number
  isActive: boolean
  cycleNumber: number | null
}

interface ItemView {
  id: number
  itemType: string
  treatmentId: number | null
  productId: number | null
  treatmentName: string | null
  productName: string | null
  quotaWeight: number
  overridePrice: number | null
  isActive: boolean
}

function toBenefitView(benefit: PackageBenefit | MembershipBenefit): BenefitView {
  const membership = benefit as MembershipBenefit
  return {
    id: benefit.id,
    code: benefit.code,
    name: benefit.name,
    description: benefit.description,
    quota: 'quota_quantity' in benefit ? benefit.quota_quantity : membership.quota_per_cycle,
    unitId: benefit.unit_id,
    unitName: benefit.unit_name ?? null,
    allocatedPrice: benefit.allocated_price_per_quota,
    sortOrder: benefit.sort_order,
    isActive: benefit.is_active,
    cycleNumber: 'cycle_number' in benefit ? membership.cycle_number : null,
  }
}

function toItemView(item: PackageBenefitItem | MembershipBenefitItem): ItemView {
  return {
    id: item.id,
    itemType: item.item_type,
    treatmentId: item.treatment_id,
    productId: item.product_id,
    treatmentName: item.treatment_name ?? null,
    productName: item.product_name ?? null,
    quotaWeight: item.quota_weight,
    overridePrice: item.override_allocated_price,
    isActive: item.is_active,
  }
}

interface BenefitInput {
  code: string
  name: string
  description: string | null
  quota: number
  unitId: number
  allocatedPrice: number
  sortOrder: number
  isActive: boolean
  cycleNumber: number | null
}

interface ItemInput {
  itemType: string
  treatmentId: number | null
  productId: number | null
  quotaWeight: number
  overridePrice: number | null
  isActive: boolean
}

async function saveBenefit(mode: QuotaPoolMode, ownerId: number, benefitId: number | null, input: BenefitInput) {
  if (mode === 'package') {
    const payload = {
      package_id: ownerId,
      code: input.code,
      name: input.name,
      description: input.description,
      quota_quantity: input.quota,
      unit_id: input.unitId,
      allocated_price_per_quota: input.allocatedPrice,
      sort_order: input.sortOrder,
      is_active: input.isActive,
    }
    return benefitId ? packagebenefitApi.update(benefitId, payload) : packagebenefitApi.create(payload)
  }
  const payload = {
    membership_id: ownerId,
    code: input.code,
    name: input.name,
    description: input.description,
    cycle_number: input.cycleNumber,
    quota_per_cycle: input.quota,
    unit_id: input.unitId,
    allocated_price_per_quota: input.allocatedPrice,
    sort_order: input.sortOrder,
    is_active: input.isActive,
  }
  return benefitId ? membershipbenefitApi.update(benefitId, payload) : membershipbenefitApi.create(payload)
}

async function deleteBenefit(mode: QuotaPoolMode, benefitId: number) {
  return mode === 'package' ? packagebenefitApi.delete(benefitId) : membershipbenefitApi.delete(benefitId)
}

async function saveItem(mode: QuotaPoolMode, benefitId: number, itemId: number | null, input: ItemInput) {
  if (mode === 'package') {
    const payload = {
      package_benefit_id: benefitId,
      item_type: input.itemType,
      treatment_id: input.treatmentId,
      product_id: input.productId,
      quota_weight: input.quotaWeight,
      override_allocated_price: input.overridePrice,
      is_active: input.isActive,
    }
    return itemId ? packagebenefititemApi.update(itemId, payload) : packagebenefititemApi.create(payload)
  }
  const payload = {
    membership_benefit_id: benefitId,
    item_type: input.itemType,
    treatment_id: input.treatmentId,
    product_id: input.productId,
    quota_weight: input.quotaWeight,
    override_allocated_price: input.overridePrice,
    is_active: input.isActive,
  }
  return itemId ? membershipbenefititemApi.update(itemId, payload) : membershipbenefititemApi.create(payload)
}

async function deleteItem(mode: QuotaPoolMode, itemId: number) {
  return mode === 'package' ? packagebenefititemApi.delete(itemId) : membershipbenefititemApi.delete(itemId)
}

const ITEM_TYPE_OPTIONS: Array<{ value: string; label: string }> = [
  { value: 'TREATMENT', label: 'Treatment' },
  { value: 'PRODUCT', label: 'Produk' },
]

function ItemRow({
  mode,
  benefitId,
  item,
  onChanged,
  onCancel,
}: {
  mode: QuotaPoolMode
  benefitId: number
  item?: ItemView
  onChanged: () => void
  onCancel?: () => void
}) {
  const queryClient = useQueryClient()
  const treatments = useTreatmentOptions()
  const products = useProductOptions()
  const [form, setForm] = useState<ItemInput>(() => ({
    itemType: item?.itemType ?? 'TREATMENT',
    treatmentId: item?.treatmentId ?? null,
    productId: item?.productId ?? null,
    quotaWeight: item?.quotaWeight ?? 1,
    overridePrice: item?.overridePrice ?? null,
    isActive: item?.isActive ?? true,
  }))
  const [quotaWeight, setQuotaWeight] = useState(String(item?.quotaWeight ?? 1))
  const [overridePrice, setOverridePrice] = useState(item?.overridePrice === null || item?.overridePrice === undefined ? '' : String(item.overridePrice))
  const [error, setError] = useState<string | null>(null)

  const saveMutation = useMutation({
    mutationFn: () =>
      saveItem(mode, benefitId, item?.id ?? null, {
        ...form,
        quotaWeight: Number(quotaWeight || 0),
        overridePrice: overridePrice.trim() === '' ? null : Number(overridePrice),
      }),
    onSuccess: () => {
      setError(null)
      onChanged()
      onCancel?.()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan pilihan benefit')),
  })

  const deleteMutation = useMutation({
    mutationFn: () => {
      if (!item) throw new Error('Item belum tersimpan.')
      return deleteItem(mode, item.id)
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['catalog'] })
      onChanged()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menghapus pilihan benefit')),
  })

  return (
    <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-3">
      <div className="grid gap-2.5 lg:grid-cols-12 lg:items-end">
        <div className="lg:col-span-2">
          <Field label="Tipe Item">
            <SelectInput
              value={form.itemType}
              onChange={(event) =>
                setForm((prev) => ({
                  ...prev,
                  itemType: event.target.value,
                  treatmentId: null,
                  productId: null,
                }))
              }
            >
              {ITEM_TYPE_OPTIONS.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </SelectInput>
          </Field>
        </div>
        <div className="lg:col-span-4">
          <Field label={form.itemType === 'TREATMENT' ? 'Treatment' : 'Produk'}>
            {form.itemType === 'TREATMENT' ? (
              <SelectInput
                value={form.treatmentId ?? ''}
                onChange={(event) =>
                  setForm((prev) => ({
                    ...prev,
                    treatmentId: event.target.value === '' ? null : Number(event.target.value),
                  }))
                }
              >
                <option value="">Pilih treatment...</option>
                {(treatments.data ?? []).map((option) => (
                  <option key={option.id} value={option.id}>
                    {formatOptionLabel(option)}
                  </option>
                ))}
              </SelectInput>
            ) : (
              <SelectInput
                value={form.productId ?? ''}
                onChange={(event) =>
                  setForm((prev) => ({
                    ...prev,
                    productId: event.target.value === '' ? null : Number(event.target.value),
                  }))
                }
              >
                <option value="">Pilih produk...</option>
                {(products.data ?? []).map((option) => (
                  <option key={option.id} value={option.id}>
                    {formatOptionLabel(option)}
                  </option>
                ))}
              </SelectInput>
            )}
          </Field>
        </div>
        <div className="lg:col-span-2">
          <Field label="Quota Weight">
            <TextInput
              type="number"
              min="0.0001"
              step="0.01"
              value={quotaWeight}
              onChange={(event) => setQuotaWeight(event.target.value)}
            />
          </Field>
        </div>
        <div className="lg:col-span-2">
          <Field label="Override Price">
            <TextInput
              type="number"
              min="0"
              step="0.01"
              value={overridePrice}
              onChange={(event) => setOverridePrice(event.target.value)}
              placeholder="Opsional"
            />
          </Field>
        </div>
        <div className="lg:col-span-2">
          <label className="flex items-center gap-1.5 text-[11px] font-semibold text-[var(--text-secondary)]">
            <input
              type="checkbox"
              checked={form.isActive}
              onChange={(event) => setForm((prev) => ({ ...prev, isActive: event.target.checked }))}
              className="h-3.5 w-3.5 rounded border-[var(--border-card)]"
            />
            Aktif
          </label>
        </div>
      </div>
      <div className="mt-2.5 flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-1.5 text-[11px] text-[var(--text-secondary)]">
          <Badge tone={form.isActive ? 'success' : 'danger'}>{form.isActive ? 'Aktif' : 'Nonaktif'}</Badge>
          {item && <span>{item.treatmentName || item.productName || humanizeEnum(item.itemType)}</span>}
          {error && <span className="font-semibold text-rose-500">{error}</span>}
        </div>
        <div className="flex items-center gap-1.5">
          {onCancel && (
            <Button variant="ghost" onClick={onCancel} disabled={saveMutation.isPending}>
              Batal
            </Button>
          )}
          <Button
            variant="primary"
            disabled={saveMutation.isPending}
            onClick={() => {
              if (form.itemType === 'TREATMENT' && !form.treatmentId) {
                setError('Pilih treatment terlebih dahulu.')
                return
              }
              if (form.itemType === 'PRODUCT' && !form.productId) {
                setError('Pilih produk terlebih dahulu.')
                return
              }
              if (Number(quotaWeight) <= 0) {
                setError('Quota weight harus lebih besar dari 0.')
                return
              }
              setError(null)
              saveMutation.mutate()
            }}
          >
            <Save className="h-3.5 w-3.5" />
            {saveMutation.isPending ? 'Menyimpan...' : item ? 'Simpan' : 'Tambah Item'}
          </Button>
          {item && (
            <Button
              variant="danger"
              disabled={deleteMutation.isPending}
              onClick={() => {
                if (window.confirm('Hapus pilihan item ini?')) deleteMutation.mutate()
              }}
            >
              <Trash2 className="h-3.5 w-3.5" />
            </Button>
          )}
        </div>
      </div>
    </div>
  )
}

function BenefitItems({ mode, benefitId }: { mode: QuotaPoolMode; benefitId: number }) {
  const queryClient = useQueryClient()
  const packageItems = usePackageBenefitItems(benefitId, mode === 'package')
  const membershipItems = useMembershipBenefitItems(benefitId, mode === 'membership')
  const items = (mode === 'package' ? packageItems.data : membershipItems.data) ?? []
  const [adding, setAdding] = useState(false)

  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: ['catalog-package-benefit-items', benefitId] })
    void queryClient.invalidateQueries({ queryKey: ['catalog-membership-benefit-items', benefitId] })
  }

  return (
    <div className="mt-3 space-y-2.5 rounded-xl bg-[var(--bg-app-alt)] p-3">
      <div className="flex items-center justify-between gap-2">
        <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Choice Items (Level 3)</p>
        <Button variant="secondary" onClick={() => setAdding(true)} disabled={adding}>
          <Plus className="h-3.5 w-3.5" />
          Tambah Item
        </Button>
      </div>
      {items.length === 0 && !adding && (
        <p className="text-[11px] text-[var(--text-secondary)]">Belum ada treatment/produk yang bisa dipilih pada benefit ini.</p>
      )}
      {items.map((item) => (
        <ItemRow key={item.id} mode={mode} benefitId={benefitId} item={toItemView(item)} onChanged={refresh} />
      ))}
      {adding && (
        <ItemRow
          mode={mode}
          benefitId={benefitId}
          onChanged={refresh}
          onCancel={() => setAdding(false)}
        />
      )}
    </div>
  )
}

function BenefitCard({
  mode,
  ownerId,
  benefit,
  onChanged,
}: {
  mode: QuotaPoolMode
  ownerId: number
  benefit: BenefitView
  onChanged: () => void
}) {
  const queryClient = useQueryClient()
  const units = useUnits()
  const [form, setForm] = useState(() => ({
    code: benefit.code,
    name: benefit.name,
    description: benefit.description ?? '',
    quota: String(benefit.quota),
    unitId: benefit.unitId as number | '',
    allocatedPrice: String(benefit.allocatedPrice),
    sortOrder: String(benefit.sortOrder),
    cycleNumber: benefit.cycleNumber === null ? '' : String(benefit.cycleNumber),
    isActive: benefit.isActive,
  }))
  const [error, setError] = useState<string | null>(null)

  const saveMutation = useMutation({
    mutationFn: () =>
      saveBenefit(mode, ownerId, benefit.id, {
        code: form.code.trim(),
        name: form.name.trim(),
        description: form.description.trim() ? form.description.trim() : null,
        quota: Number(form.quota),
        unitId: Number(form.unitId),
        allocatedPrice: Number(form.allocatedPrice || 0),
        sortOrder: Number(form.sortOrder || 1),
        isActive: form.isActive,
        cycleNumber: form.cycleNumber.trim() === '' ? null : Number(form.cycleNumber),
      }),
    onSuccess: () => {
      setError(null)
      onChanged()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal memperbarui benefit')),
  })

  const deleteMutation = useMutation({
    mutationFn: () => deleteBenefit(mode, benefit.id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['catalog'] })
      onChanged()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menghapus benefit')),
  })

  return (
    <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4 shadow-xs">
      <div className="grid gap-3 lg:grid-cols-12 lg:items-end">
        <div className="lg:col-span-2">
          <Field label="Kode Benefit" required>
            <TextInput value={form.code} onChange={(event) => setForm((prev) => ({ ...prev, code: event.target.value }))} />
          </Field>
        </div>
        <div className="lg:col-span-3">
          <Field label="Nama Benefit" required>
            <TextInput value={form.name} onChange={(event) => setForm((prev) => ({ ...prev, name: event.target.value }))} />
          </Field>
        </div>
        <div className="lg:col-span-2">
          <Field label="Quota" required hint={mode === 'membership' ? 'Per siklus' : 'Total pool'}>
            <TextInput
              type="number"
              min="0.0001"
              step="0.01"
              value={form.quota}
              onChange={(event) => setForm((prev) => ({ ...prev, quota: event.target.value }))}
            />
          </Field>
        </div>
        <div className="lg:col-span-2">
          <Field label="Satuan" required>
            <SelectInput
              value={form.unitId}
              onChange={(event) =>
                setForm((prev) => ({ ...prev, unitId: event.target.value === '' ? '' : Number(event.target.value) }))
              }
            >
              <option value="">Pilih...</option>
              {(units.data ?? []).map((option) => (
                <option key={option.id} value={option.id}>
                  {formatOptionLabel(option)}
                </option>
              ))}
            </SelectInput>
          </Field>
        </div>
        <div className="lg:col-span-2">
          <Field label="Harga / Quota">
            <TextInput
              type="number"
              min="0"
              step="0.01"
              value={form.allocatedPrice}
              onChange={(event) => setForm((prev) => ({ ...prev, allocatedPrice: event.target.value }))}
            />
          </Field>
        </div>
        <div className="lg:col-span-1">
          <Field label="Urut">
            <TextInput
              type="number"
              min="1"
              value={form.sortOrder}
              onChange={(event) => setForm((prev) => ({ ...prev, sortOrder: event.target.value }))}
            />
          </Field>
        </div>
        {mode === 'membership' && (
          <div className="lg:col-span-2">
            <Field label="Siklus" hint="Kosong = semua siklus">
              <TextInput
                type="number"
                min="1"
                value={form.cycleNumber}
                onChange={(event) => setForm((prev) => ({ ...prev, cycleNumber: event.target.value }))}
                placeholder="Semua"
              />
            </Field>
          </div>
        )}
      </div>
      <div className="mt-3 flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-1.5">
          <Badge tone={form.isActive ? 'success' : 'danger'}>{form.isActive ? 'Aktif' : 'Nonaktif'}</Badge>
          <Badge tone="neutral">{formatNumber(Number(form.quota || 0))} {benefit.unitName || 'unit'}</Badge>
          <Badge tone="primary">{formatRupiah(Number(form.allocatedPrice || 0))} / quota</Badge>
          {benefit.cycleNumber !== null && <Badge tone="info">Siklus {benefit.cycleNumber}</Badge>}
          {error && <span className="text-[11px] font-semibold text-rose-500">{error}</span>}
        </div>
        <div className="flex items-center gap-1.5">
          <label className="mr-2 flex items-center gap-1.5 text-[11px] font-semibold text-[var(--text-secondary)]">
            <input
              type="checkbox"
              checked={form.isActive}
              onChange={(event) => setForm((prev) => ({ ...prev, isActive: event.target.checked }))}
              className="h-3.5 w-3.5 rounded border-[var(--border-card)]"
            />
            Aktif
          </label>
          <Button
            variant="primary"
            disabled={saveMutation.isPending}
            onClick={() => {
              if (!form.code.trim() || !form.name.trim()) {
                setError('Kode dan nama benefit wajib diisi.')
                return
              }
              if (form.unitId === '' || Number(form.quota) <= 0) {
                setError('Satuan dan quota wajib valid.')
                return
              }
              setError(null)
              saveMutation.mutate()
            }}
          >
            <Save className="h-3.5 w-3.5" />
            {saveMutation.isPending ? 'Menyimpan...' : 'Simpan Benefit'}
          </Button>
          <Button
            variant="danger"
            disabled={deleteMutation.isPending}
            onClick={() => {
              if (window.confirm('Hapus benefit beserta pilihan item di dalamnya?')) deleteMutation.mutate()
            }}
          >
            <Trash2 className="h-3.5 w-3.5" />
          </Button>
        </div>
      </div>
      <BenefitItems mode={mode} benefitId={benefit.id} />
    </div>
  )
}

function NewBenefitCard({
  mode,
  ownerId,
  onCreated,
  onCancel,
}: {
  mode: QuotaPoolMode
  ownerId: number
  onCreated: () => void
  onCancel: () => void
}) {
  const units = useUnits()
  const [form, setForm] = useState({
    code: '',
    name: '',
    description: '',
    quota: '1',
    unitId: '' as number | '',
    allocatedPrice: '0',
    sortOrder: '1',
    cycleNumber: '',
    isActive: true,
  })
  const [error, setError] = useState<string | null>(null)

  const createMutation = useMutation({
    mutationFn: () =>
      saveBenefit(mode, ownerId, null, {
        code: form.code.trim(),
        name: form.name.trim(),
        description: form.description.trim() ? form.description.trim() : null,
        quota: Number(form.quota),
        unitId: Number(form.unitId),
        allocatedPrice: Number(form.allocatedPrice || 0),
        sortOrder: Number(form.sortOrder || 1),
        isActive: form.isActive,
        cycleNumber: form.cycleNumber.trim() === '' ? null : Number(form.cycleNumber),
      }),
    onSuccess: () => {
      setError(null)
      onCreated()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menambah benefit')),
  })

  return (
    <div className="rounded-2xl border border-dashed border-[var(--primary)]/50 bg-[var(--primary-soft-bg)]/30 p-4">
      <p className="mb-3 text-xs font-bold uppercase tracking-wider text-[var(--primary)]">Benefit Baru</p>
      <div className="grid gap-3 lg:grid-cols-12 lg:items-end">
        <div className="lg:col-span-2">
          <Field label="Kode Benefit" required>
            <TextInput value={form.code} onChange={(event) => setForm((prev) => ({ ...prev, code: event.target.value }))} placeholder="BEN-01" />
          </Field>
        </div>
        <div className="lg:col-span-3">
          <Field label="Nama Benefit" required>
            <TextInput value={form.name} onChange={(event) => setForm((prev) => ({ ...prev, name: event.target.value }))} placeholder="Facial Session" />
          </Field>
        </div>
        <div className="lg:col-span-2">
          <Field label="Quota" required hint={mode === 'membership' ? 'Per siklus' : 'Total pool'}>
            <TextInput
              type="number"
              min="0.0001"
              step="0.01"
              value={form.quota}
              onChange={(event) => setForm((prev) => ({ ...prev, quota: event.target.value }))}
            />
          </Field>
        </div>
        <div className="lg:col-span-2">
          <Field label="Satuan" required>
            <SelectInput
              value={form.unitId}
              onChange={(event) =>
                setForm((prev) => ({ ...prev, unitId: event.target.value === '' ? '' : Number(event.target.value) }))
              }
            >
              <option value="">Pilih...</option>
              {(units.data ?? []).map((option) => (
                <option key={option.id} value={option.id}>
                  {formatOptionLabel(option)}
                </option>
              ))}
            </SelectInput>
          </Field>
        </div>
        <div className="lg:col-span-2">
          <Field label="Harga / Quota">
            <TextInput
              type="number"
              min="0"
              step="0.01"
              value={form.allocatedPrice}
              onChange={(event) => setForm((prev) => ({ ...prev, allocatedPrice: event.target.value }))}
            />
          </Field>
        </div>
        <div className="lg:col-span-1">
          <Field label="Urut">
            <TextInput
              type="number"
              min="1"
              value={form.sortOrder}
              onChange={(event) => setForm((prev) => ({ ...prev, sortOrder: event.target.value }))}
            />
          </Field>
        </div>
        {mode === 'membership' && (
          <div className="lg:col-span-2">
            <Field label="Siklus" hint="Kosong = semua">
              <TextInput
                type="number"
                min="1"
                value={form.cycleNumber}
                onChange={(event) => setForm((prev) => ({ ...prev, cycleNumber: event.target.value }))}
                placeholder="Semua"
              />
            </Field>
          </div>
        )}
      </div>
      {error && <p className="mt-2 text-[11px] font-semibold text-rose-500">{error}</p>}
      <div className="mt-3 flex items-center justify-end gap-2">
        <Button variant="ghost" onClick={onCancel} disabled={createMutation.isPending}>
          Batal
        </Button>
        <Button
          variant="primary"
          disabled={createMutation.isPending}
          onClick={() => {
            if (!form.code.trim() || !form.name.trim()) {
              setError('Kode dan nama benefit wajib diisi.')
              return
            }
            if (form.unitId === '' || Number(form.quota) <= 0) {
              setError('Satuan dan quota wajib valid.')
              return
            }
            setError(null)
            createMutation.mutate()
          }}
        >
          <Plus className="h-3.5 w-3.5" />
          {createMutation.isPending ? 'Menyimpan...' : 'Tambah Benefit'}
        </Button>
      </div>
    </div>
  )
}

export function QuotaPoolBuilder({
  mode,
  ownerId,
  cycleCount = 1,
}: {
  mode: QuotaPoolMode
  ownerId: number
  cycleCount?: number
}) {
  const queryClient = useQueryClient()
  const packageBenefits = usePackageBenefits(ownerId, mode === 'package')
  const membershipBenefits = useMembershipBenefits(ownerId, mode === 'membership')
  const [adding, setAdding] = useState(false)

  const benefits: BenefitView[] = (
    (mode === 'package' ? packageBenefits.data : membershipBenefits.data) ?? []
  ).map((benefit) => toBenefitView(benefit as PackageBenefit | MembershipBenefit))

  const activeBenefits = benefits.filter((benefit) => benefit.isActive)
  const totalQuota = activeBenefits.reduce((sum, benefit) => sum + benefit.quota, 0)
  const totalAllocated = activeBenefits.reduce((sum, benefit) => sum + benefit.quota * benefit.allocatedPrice, 0)
  const cycleOptions = Array.from({ length: Math.max(1, cycleCount) }, (_, index) => index + 1)

  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: ['catalog-package-benefits', ownerId] })
    void queryClient.invalidateQueries({ queryKey: ['catalog-membership-benefits', ownerId] })
  }

  const isLoading = mode === 'package' ? packageBenefits.isLoading : membershipBenefits.isLoading
  const error = mode === 'package' ? packageBenefits.error : membershipBenefits.error

  return (
    <div className="space-y-4">
      <div className="grid gap-3 sm:grid-cols-3">
        <StatCard label="Benefit Aktif" value={`${activeBenefits.length} benefit`} subtext={mode === 'package' ? 'Shared quota pool paket' : 'Pool per siklus membership'} tone="primary" />
        <StatCard label="Total Quota" value={formatNumber(totalQuota)} subtext="Akumulasi seluruh benefit aktif" tone="info" />
        <StatCard label="Nilai Alokasi" value={formatRupiah(totalAllocated)} subtext="Quota × harga per quota" tone="success" />
      </div>

      <SectionCard
        title={mode === 'package' ? 'Shared Quota Pool Builder' : 'Cycle Benefit Builder'}
        description={
          mode === 'package'
            ? 'Tiga level: benefit card → shared quota pool → choice item. Setiap benefit memiliki quota dan harga alokasi yang dihitung ke total paket.'
            : 'Susun benefit membership per siklus. Pilih "Berlaku Pada Siklus" untuk membatasi benefit pada bulan tertentu; kosongkan untuk semua siklus.'
        }
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Badge tone="primary">
              <Layers className="h-3 w-3" /> {benefits.length} benefit
            </Badge>
            <Button variant="primary" onClick={() => setAdding(true)} disabled={adding}>
              <Plus className="h-3.5 w-3.5" />
              Tambah Benefit
            </Button>
          </div>
        }
      >
        {isLoading ? (
          <LoadingBlock label="Memuat benefit..." />
        ) : benefits.length === 0 && !adding ? (
          <EmptyState
            icon={mode === 'package' ? Boxes : Users}
            title={mode === 'package' ? 'Belum ada benefit paket' : 'Belum ada benefit membership'}
            description={
              mode === 'package'
                ? 'Buat benefit card pertama, lalu tambahkan choice item (treatment/produk) dengan quota weight dan override price.'
                : 'Buat benefit membership, atur quota per siklus, lalu tambahkan treatment/produk yang dapat dipilih member.'
            }
            action={
              <Button variant="primary" onClick={() => setAdding(true)}>
                <Plus className="h-3.5 w-3.5" />
                Tambah Benefit Pertama
              </Button>
            }
          />
        ) : (
          <div className="space-y-3">
            {benefits.map((benefit) => (
              <BenefitCard
                key={benefit.id}
                mode={mode}
                ownerId={ownerId}
                benefit={benefit}
                onChanged={refresh}
              />
            ))}
            {adding && (
              <NewBenefitCard
                mode={mode}
                ownerId={ownerId}
                onCreated={() => {
                  refresh()
                  setAdding(false)
                }}
                onCancel={() => setAdding(false)}
              />
            )}
          </div>
        )}
        {error && (
          <div className="mt-3">
            <Alert tone="error">{extractErrorMessage(error, 'Gagal memuat benefit')}</Alert>
          </div>
        )}
      </SectionCard>

      {mode === 'membership' && cycleCount > 1 && (
        <div className="flex flex-wrap items-center gap-2 text-[11px] text-[var(--text-secondary)]">
          <Badge tone="info">Siklus</Badge>
          Benefit dengan siklus kosong berlaku pada semua {cycleOptions.length} siklus; benefit dengan nomor siklus hanya
          berlaku pada siklus tersebut.
        </div>
      )}
    </div>
  )
}
