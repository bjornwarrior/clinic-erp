import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Plus, Save, Trash2, Wallet } from 'lucide-react'
import { useState } from 'react'
import { extractErrorMessage } from '../../api/client'
import { catalogpriceApi } from '../master/catalogprice/api'
import type { CatalogPrice, CreateCatalogPricePayload } from '../master/catalogprice/types'
import { formatRupiah, toDateInputValue, toIsoTimestamp, todayDateInput } from './format'
import {
  formatOptionLabel,
  useCurrencies,
  useEntityPrices,
  useOutlets,
  useTaxRates,
  type CatalogItemType,
} from './hooks'
import { Alert, Badge, Button, EmptyState, LoadingBlock, SectionCard, SelectInput, StatCard, TextInput } from './ui'

function ownerFields(itemType: CatalogItemType, ownerId: number): Partial<CreateCatalogPricePayload> {
  switch (itemType) {
    case 'PRODUCT':
      return { item_type: 'PRODUCT', product_id: ownerId }
    case 'TREATMENT':
      return { item_type: 'TREATMENT', treatment_id: ownerId }
    case 'ADMIN_FEE':
      return { item_type: 'ADMIN_FEE', administration_fee_id: ownerId }
    case 'PACKAGE':
      return { item_type: 'PACKAGE', package_id: ownerId }
    case 'MEMBERSHIP':
      return { item_type: 'MEMBERSHIP', membership_id: ownerId }
  }
}

interface PriceFormState {
  outletId: number | null
  currencyId: number | ''
  taxRateId: number | ''
  isTaxInclusive: boolean
  regularPrice: string
  bottomPrice: string
  effectiveFrom: string
  changeReason: string
  isActive: boolean
}

function fromPrice(price: CatalogPrice): PriceFormState {
  return {
    outletId: price.outlet_id,
    currencyId: price.currency_id,
    taxRateId: price.tax_rate_id ?? '',
    isTaxInclusive: price.is_tax_inclusive,
    regularPrice: String(price.regular_price),
    bottomPrice: String(price.bottom_price),
    effectiveFrom: toDateInputValue(price.effective_from),
    changeReason: price.change_reason ?? '',
    isActive: price.is_active,
  }
}

function emptyPriceState(defaultCurrencyId?: number): PriceFormState {
  return {
    outletId: null,
    currencyId: defaultCurrencyId ?? '',
    taxRateId: '',
    isTaxInclusive: false,
    regularPrice: '',
    bottomPrice: '',
    effectiveFrom: todayDateInput(),
    changeReason: '',
    isActive: true,
  }
}

function buildPricePayload(
  state: PriceFormState,
  itemType: CatalogItemType,
  ownerId: number,
): CreateCatalogPricePayload {
  return {
    ...ownerFields(itemType, ownerId),
    item_type: itemType,
    product_id: itemType === 'PRODUCT' ? ownerId : null,
    treatment_id: itemType === 'TREATMENT' ? ownerId : null,
    administration_fee_id: itemType === 'ADMIN_FEE' ? ownerId : null,
    package_id: itemType === 'PACKAGE' ? ownerId : null,
    membership_id: itemType === 'MEMBERSHIP' ? ownerId : null,
    outlet_id: state.outletId,
    currency_id: Number(state.currencyId),
    tax_rate_id: state.taxRateId === '' ? null : Number(state.taxRateId),
    is_tax_inclusive: state.isTaxInclusive,
    regular_price: Number(state.regularPrice || 0),
    bottom_price: Number(state.bottomPrice || 0),
    effective_from: toIsoTimestamp(state.effectiveFrom),
    effective_to: null,
    change_reason: state.changeReason.trim() ? state.changeReason.trim() : null,
    is_active: state.isActive,
  } as CreateCatalogPricePayload
}

function validatePrice(state: PriceFormState, isExisting: boolean): string | null {
  if (state.currencyId === '') return 'Mata uang wajib dipilih.'
  if (state.regularPrice.trim() === '') return 'Regular price wajib diisi.'
  if (state.bottomPrice.trim() === '') return 'Bottom price (floor) wajib diisi.'
  const regular = Number(state.regularPrice)
  const bottom = Number(state.bottomPrice)
  if (Number.isNaN(regular) || regular < 0) return 'Regular price harus berupa angka >= 0.'
  if (Number.isNaN(bottom) || bottom < 0) return 'Bottom price harus berupa angka >= 0.'
  if (bottom > regular) return 'Bottom price (floor) tidak boleh lebih besar dari regular price.'
  if (!state.effectiveFrom) return 'Tanggal berlaku mulai wajib diisi.'
  if (isExisting && !state.changeReason.trim()) return 'Alasan perubahan wajib diisi saat mengubah harga existing.'
  return null
}

function PriceRow({
  price,
  itemType,
  ownerId,
  mode,
  defaultCurrencyId,
  usedOutletIds,
  onSaved,
  onCancel,
}: {
  price?: CatalogPrice
  itemType: CatalogItemType
  ownerId: number
  mode: 'global' | 'override' | 'existing'
  defaultCurrencyId?: number
  usedOutletIds: number[]
  onSaved: () => void
  onCancel?: () => void
}) {
  const queryClient = useQueryClient()
  const [form, setForm] = useState<PriceFormState>(() => (price ? fromPrice(price) : emptyPriceState(defaultCurrencyId)))
  const [error, setError] = useState<string | null>(null)
  const currencies = useCurrencies()
  const taxRates = useTaxRates()
  const outlets = useOutlets()
  const validation = validatePrice(form, Boolean(price))

  const saveMutation = useMutation({
    mutationFn: () => {
      const payload = buildPricePayload(form, itemType, ownerId)
      return price ? catalogpriceApi.update(price.id, payload) : catalogpriceApi.create(payload)
    },
    onSuccess: () => {
      setError(null)
      void queryClient.invalidateQueries({ queryKey: ['catalog-prices', itemType, ownerId] })
      void queryClient.invalidateQueries({ queryKey: ['catalog-price-history', itemType, ownerId] })
      onSaved()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan harga catalog')),
  })

  const deleteMutation = useMutation({
    mutationFn: () => {
      if (!price) throw new Error('Harga belum tersimpan.')
      return catalogpriceApi.delete(price.id)
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['catalog-prices', itemType, ownerId] })
      void queryClient.invalidateQueries({ queryKey: ['catalog-price-history', itemType, ownerId] })
      onSaved()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menghapus harga catalog')),
  })

  const matchedOutlet = form.outletId === null
    ? undefined
    : (outlets.data ?? []).find((outlet) => outlet.id === form.outletId)
  const outletLabel = form.outletId === null
    ? 'Global / Default'
    : matchedOutlet
      ? formatOptionLabel(matchedOutlet)
      : `Cabang #${form.outletId}`

  const outletOptions = (outlets.data ?? []).filter(
    (outlet) => !usedOutletIds.includes(outlet.id) || outlet.id === form.outletId,
  )

  return (
    <tr className="border-b border-[var(--border-card)] align-top last:border-b-0">
      <td className="min-w-[170px] px-3 py-3">
        {mode === 'existing' ? (
          <span className="text-xs font-semibold text-[var(--text-primary)]">{outletLabel}</span>
        ) : mode === 'global' ? (
          <span className="text-xs font-semibold text-[var(--text-primary)]">Global / Default</span>
        ) : (
          <SelectInput
            aria-label="Cabang harga"
            value={form.outletId === null ? '' : String(form.outletId)}
            onChange={(event) =>
              setForm((prev) => ({ ...prev, outletId: event.target.value === '' ? null : Number(event.target.value) }))
            }
          >
            <option value="">Pilih cabang override...</option>
            {outletOptions.map((outlet) => (
              <option key={outlet.id} value={outlet.id}>
                {formatOptionLabel(outlet)}
              </option>
            ))}
          </SelectInput>
        )}
      </td>
      <td className="min-w-[150px] px-3 py-3">
        <SelectInput
          aria-label="Mata uang"
          value={form.currencyId}
          onChange={(event) =>
            setForm((prev) => ({ ...prev, currencyId: event.target.value === '' ? '' : Number(event.target.value) }))
          }
        >
          <option value="">Mata uang...</option>
          {(currencies.data ?? []).map((currency) => (
            <option key={currency.id} value={currency.id}>
              {formatOptionLabel(currency)}
            </option>
          ))}
        </SelectInput>
      </td>
      <td className="min-w-[150px] px-3 py-3">
        <SelectInput
          aria-label="Pajak"
          value={form.taxRateId}
          onChange={(event) =>
            setForm((prev) => ({ ...prev, taxRateId: event.target.value === '' ? '' : Number(event.target.value) }))
          }
        >
          <option value="">Tanpa pajak</option>
          {(taxRates.data ?? []).map((taxRate) => (
            <option key={taxRate.id} value={taxRate.id}>
              {formatOptionLabel(taxRate)}
            </option>
          ))}
        </SelectInput>
        <label className="mt-1.5 flex items-center gap-1.5 text-[11px] text-[var(--text-secondary)]">
          <input
            type="checkbox"
            checked={form.isTaxInclusive}
            onChange={(event) => setForm((prev) => ({ ...prev, isTaxInclusive: event.target.checked }))}
            className="h-3.5 w-3.5 rounded border-[var(--border-card)]"
          />
          Harga termasuk pajak
        </label>
      </td>
      <td className="min-w-[140px] px-3 py-3">
        <TextInput
          aria-label="Regular price"
          type="number"
          min="0"
          step="0.01"
          value={form.regularPrice}
          onChange={(event) => setForm((prev) => ({ ...prev, regularPrice: event.target.value }))}
          placeholder="0"
        />
      </td>
      <td className="min-w-[140px] px-3 py-3">
        <TextInput
          aria-label="Bottom price"
          type="number"
          min="0"
          step="0.01"
          value={form.bottomPrice}
          onChange={(event) => setForm((prev) => ({ ...prev, bottomPrice: event.target.value }))}
          placeholder="0"
        />
        {Number(form.bottomPrice) > Number(form.regularPrice) && form.regularPrice !== '' && form.bottomPrice !== '' && (
          <p className="mt-1 text-[10px] font-semibold text-rose-500">Floor &gt; regular price</p>
        )}
      </td>
      <td className="min-w-[150px] px-3 py-3">
        <TextInput
          aria-label="Berlaku mulai"
          type="date"
          value={form.effectiveFrom}
          onChange={(event) => setForm((prev) => ({ ...prev, effectiveFrom: event.target.value }))}
        />
      </td>
      <td className="min-w-[200px] px-3 py-3">
        <TextInput
          aria-label="Alasan perubahan"
          value={form.changeReason}
          onChange={(event) => setForm((prev) => ({ ...prev, changeReason: event.target.value }))}
          placeholder={price ? 'Wajib saat mengubah harga' : 'Catatan perubahan (opsional)'}
        />
      </td>
      <td className="min-w-[90px] px-3 py-3 text-center">
        <label className="inline-flex items-center gap-1.5 text-[11px] font-semibold text-[var(--text-secondary)]">
          <input
            type="checkbox"
            checked={form.isActive}
            onChange={(event) => setForm((prev) => ({ ...prev, isActive: event.target.checked }))}
            className="h-3.5 w-3.5 rounded border-[var(--border-card)]"
          />
          Aktif
        </label>
      </td>
      <td className="min-w-[150px] px-3 py-3">
        <div className="flex flex-wrap items-center justify-end gap-1.5">
          {onCancel && (
            <Button variant="ghost" onClick={onCancel} disabled={saveMutation.isPending}>
              Batal
            </Button>
          )}
          <Button
            variant="primary"
            onClick={() => {
              const nextError = validatePrice(form, Boolean(price))
              setError(nextError)
              if (!nextError) saveMutation.mutate()
            }}
            disabled={saveMutation.isPending || Boolean(validation && form.regularPrice !== '' && form.bottomPrice !== '')}
          >
            <Save className="h-3.5 w-3.5" />
            {saveMutation.isPending ? 'Menyimpan...' : 'Simpan'}
          </Button>
          {price && (
            <Button
              variant="danger"
              disabled={deleteMutation.isPending}
              onClick={() => {
                if (window.confirm('Hapus baris harga ini?')) deleteMutation.mutate()
              }}
            >
              <Trash2 className="h-3.5 w-3.5" />
            </Button>
          )}
        </div>
        {error && <p className="mt-1.5 max-w-[240px] text-right text-[10px] font-semibold text-rose-500">{error}</p>}
      </td>
    </tr>
  )
}

export function PriceMatrixTab({
  itemType,
  ownerId,
  ownerLabel,
}: {
  itemType: CatalogItemType
  ownerId: number
  ownerLabel: string
}) {
  const prices = useEntityPrices(itemType, ownerId)
  const currencies = useCurrencies()
  const [addMode, setAddMode] = useState<'none' | 'global' | 'override'>('none')

  const sortedPrices = [...(prices.data ?? [])].sort((a, b) => {
    const outletA = a.outlet_id ?? -1
    const outletB = b.outlet_id ?? -1
    if (outletA !== outletB) return outletA - outletB
    return Number(b.is_active) - Number(a.is_active)
  })
  const globalPrice = sortedPrices.find((price) => price.outlet_id === null && price.is_active)
    ?? sortedPrices.find((price) => price.outlet_id === null)
  const overrideCount = sortedPrices.filter((price) => price.outlet_id !== null && price.is_active).length
  const defaultCurrencyId = currencies.data?.[0]?.id

  return (
    <div className="space-y-4">
      <div className="grid gap-3 sm:grid-cols-3">
        <StatCard
          label="Regular Price (Global)"
          value={globalPrice ? formatRupiah(globalPrice.regular_price, globalPrice.currency_code ?? 'IDR') : 'Belum diatur'}
          subtext={globalPrice ? (globalPrice.currency_code ?? 'IDR') : 'Tambahkan harga nasional'}
          tone={globalPrice ? 'success' : 'warning'}
        />
        <StatCard
          label="Floor Price (Global)"
          value={globalPrice ? formatRupiah(globalPrice.bottom_price, globalPrice.currency_code ?? 'IDR') : '-'}
          subtext="Batas bawah harga"
          tone="info"
        />
        <StatCard
          label="Override Cabang"
          value={`${overrideCount} cabang`}
          subtext={overrideCount > 0 ? 'Harga khusus cabang aktif' : 'Belum ada override'}
          tone={overrideCount > 0 ? 'primary' : 'neutral'}
        />
      </div>

      <SectionCard
        title={`Matriks Harga — ${ownerLabel}`}
        description="Baris pertama adalah Harga Nasional (Global / Default). Gunakan override cabang untuk harga khusus per outlet."
        actions={
          <div className="flex flex-wrap gap-2">
            <Button
              variant="secondary"
              onClick={() => setAddMode('override')}
              disabled={addMode === 'override'}
            >
              <Plus className="h-3.5 w-3.5" />
              Tambah Override Cabang
            </Button>
          </div>
        }
      >
        {prices.isLoading ? (
          <LoadingBlock label="Memuat matriks harga..." />
        ) : sortedPrices.length === 0 && addMode !== 'global' ? (
          <EmptyState
            icon={Wallet}
            title="Belum ada harga untuk item ini"
            description="Atur Harga Nasional terlebih dahulu agar item dapat dijual dan masuk ke laporan omzet."
            action={
              <Button variant="primary" onClick={() => setAddMode('global')}>
                <Plus className="h-3.5 w-3.5" />
                Tambah Harga Nasional
              </Button>
            }
          />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1180px] border-collapse text-left text-xs">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="px-3 py-3">Cabang</th>
                  <th className="px-3 py-3">Mata Uang</th>
                  <th className="px-3 py-3">Pajak</th>
                  <th className="px-3 py-3">Regular Price</th>
                  <th className="px-3 py-3">Bottom Price (Floor)</th>
                  <th className="px-3 py-3">Berlaku Mulai</th>
                  <th className="px-3 py-3">Alasan Perubahan</th>
                  <th className="px-3 py-3 text-center">Status</th>
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {sortedPrices.map((price) => (
                  <PriceRow
                    key={price.id}
                    price={price}
                    itemType={itemType}
                    ownerId={ownerId}
                    mode="existing"
                    usedOutletIds={sortedPrices
                      .filter((row) => row.id !== price.id)
                      .map((row) => row.outlet_id)
                      .filter((id): id is number => id !== null)}
                    onSaved={() => setAddMode('none')}
                  />
                ))}
                {addMode === 'global' && (
                  <PriceRow
                    itemType={itemType}
                    ownerId={ownerId}
                    mode="global"
                    defaultCurrencyId={defaultCurrencyId}
                    usedOutletIds={[]}
                    onSaved={() => setAddMode('none')}
                    onCancel={() => setAddMode('none')}
                  />
                )}
                {addMode === 'override' && (
                  <PriceRow
                    itemType={itemType}
                    ownerId={ownerId}
                    mode="override"
                    defaultCurrencyId={defaultCurrencyId}
                    usedOutletIds={sortedPrices
                      .map((row) => row.outlet_id)
                      .filter((id): id is number => id !== null)}
                    onSaved={() => setAddMode('none')}
                    onCancel={() => setAddMode('none')}
                  />
                )}
              </tbody>
            </table>
          </div>
        )}

        {addMode === 'none' && sortedPrices.length > 0 && !globalPrice && (
          <div className="mt-3">
            <Alert tone="warning">Belum ada Harga Nasional aktif. Tambahkan baris global agar item dapat dijual.</Alert>
            <div className="mt-3">
              <Button variant="primary" onClick={() => setAddMode('global')}>
                <Plus className="h-3.5 w-3.5" />
                Tambah Harga Nasional
              </Button>
            </div>
          </div>
        )}

        {prices.isError && (
          <div className="mt-3">
            <Alert tone="error">{extractErrorMessage(prices.error, 'Gagal memuat matriks harga')}</Alert>
          </div>
        )}
      </SectionCard>

      <div className="flex flex-wrap items-center gap-2 text-[11px] text-[var(--text-secondary)]">
        <Badge tone="warning">Validasi UI</Badge>
        Bottom price tidak boleh melebihi regular price. Alasan perubahan wajib diisi saat mengubah harga existing agar tercatat di audit log.
      </div>
    </div>
  )
}
