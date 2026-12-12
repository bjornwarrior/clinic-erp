import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { BadgePercent, Pencil, Plus, Power, Search } from 'lucide-react'
import { useEffect, useState } from 'react'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import {
  Alert,
  Badge,
  Button,
  EmptyState,
  Field,
  LoadingBlock,
  PageHeader,
  SelectInput,
  StatCard,
  TextArea,
  TextInput,
} from '../catalog/ui'
import { nextSortState, SortableHeader } from '../inventory/SortableHeader'
import { formatNumber, formatRupiah } from '../catalog/format'
import { formatPct } from './format'
import { MetaItem, MetaList, Modal, Pagination } from './components'
import { ConfirmActionModal } from './components/ConfirmActionModal'
import { PurchasingToastProvider, usePurchasingToast } from './components/ToastNotification'
import { purchasingApi } from './api'
import {
  DISCOUNT_CATEGORY_LABEL,
  DISCOUNT_VALUE_TYPE_LABEL,
  discountCategoryLabel,
  formatDateID,
  toNumber,
} from './format'
import type {
  DiscountCategory,
  DiscountValueType,
  ItemType,
  VendorDiscountOptions,
  VendorDiscountRuleFilter,
  VendorDiscountRuleInput,
  VendorDiscountRuleRow,
  VendorDiscountRuleSummary,
} from './types'

const PAGE_SIZE = 20
const CATEGORY_OPTIONS = Object.keys(DISCOUNT_CATEGORY_LABEL)

export function VendorDiscountsPage() {
  return (
    <PurchasingToastProvider>
      <VendorDiscountsContent />
    </PurchasingToastProvider>
  )
}

function VendorDiscountsContent() {
  const queryClient = useQueryClient()
  const toast = usePurchasingToast()

  const [vendorId, setVendorId] = useState<number | ''>('')
  const [category, setCategory] = useState('')
  const [activeOnly, setActiveOnly] = useState('')
  const [searchInput, setSearchInput] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<'asc' | 'desc' | ''>('')
  const [editor, setEditor] = useState<{ mode: 'create' } | { mode: 'edit'; row: VendorDiscountRuleRow } | null>(null)
  const [detail, setDetail] = useState<VendorDiscountRuleRow | null>(null)
  const [toggleTarget, setToggleTarget] = useState<VendorDiscountRuleRow | null>(null)

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setSearch(searchInput.trim())
      setPage(1)
    }, 300)
    return () => window.clearTimeout(timer)
  }, [searchInput])

  const optionsQuery = useQuery({ queryKey: ['discount-options'], queryFn: purchasingApi.discountOptions })
  const options = optionsQuery.data

  const filter: VendorDiscountRuleFilter = {
    search,
    vendor_id: vendorId,
    discount_category: category,
    active_only: activeOnly === 'true',
    sort_by: sortBy || undefined,
    sort_dir: sortDir || undefined,
    page,
    limit: PAGE_SIZE,
  }

  const listQuery = useQuery({ queryKey: ['vendor-discounts', filter], queryFn: () => purchasingApi.listDiscounts(filter) })
  const rows = listQuery.data?.data ?? []
  const summary = listQuery.data?.meta?.summary as unknown as VendorDiscountRuleSummary | undefined
  const totalPages = listQuery.data?.meta?.total_pages ?? 1
  const currentPage = Math.min(page, Math.max(1, totalPages))

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['vendor-discounts'] })
    void queryClient.invalidateQueries({ queryKey: ['discount-options'] })
  }

  const toggleMutation = useMutation({
    mutationFn: (row: VendorDiscountRuleRow) => purchasingApi.toggleDiscount(row.id, !row.is_active),
    onSuccess: (_res, row) => {
      toast.success(row.is_active ? 'Aturan diskon berhasil dinonaktifkan.' : 'Aturan diskon berhasil diaktifkan.')
      setToggleTarget(null)
      setDetail(null)
      invalidate()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Gagal mengubah status aturan diskon')),
  })

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setVendorId('')
    setCategory('')
    setActiveOnly('')
    setSearchInput('')
    setSearch('')
    setSortBy('')
    setSortDir('')
    setPage(1)
  }

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Pengadaan"
        title="Aturan Diskon Vendor"
        description="Kelola empat jenis diskon pengadaan: diskon per baris item, bertingkat kuantitas, nilai pesanan minimum, dan pembayaran cepat. Diskon otomatis diterapkan saat pesanan divalidasi."
        actions={
          <PermissionGuard permission="purchasing:discount:create">
            <Button variant="primary" onClick={() => setEditor({ mode: 'create' })}>
              <Plus className="h-4 w-4" />
              Tambah Aturan Diskon
            </Button>
          </PermissionGuard>
        }
      />

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard label="Total Aturan" value={formatNumber(summary?.total_rules ?? 0)} subtext="Seluruh aturan diskon" tone="neutral" />
        <StatCard label="Aturan Aktif" value={formatNumber(summary?.active_rules ?? 0)} subtext="Diterapkan otomatis" tone="success" />
        <StatCard label="Diskon Item" value={formatNumber(summary?.item_level_rules ?? 0)} subtext="Baris item & kuantitas" tone="info" />
        <StatCard label="Pembayaran Cepat" value={formatNumber(summary?.early_payment_rules ?? 0)} subtext="Berbasis termin" tone="warning" />
      </div>

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <Field label="Vendor">
              <SelectInput
                aria-label="Filter vendor aturan diskon"
                value={vendorId}
                onChange={(event) => {
                  setVendorId(event.target.value === '' ? '' : Number(event.target.value))
                  setPage(1)
                }}
              >
                <option value="">Semua vendor</option>
                {(options?.vendors ?? []).map((vendor) => (
                  <option key={vendor.id} value={vendor.id}>{vendor.name}</option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-3">
            <Field label="Kategori Diskon">
              <SelectInput
                aria-label="Filter kategori diskon"
                value={category}
                onChange={(event) => {
                  setCategory(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua kategori</option>
                {CATEGORY_OPTIONS.map((value) => (
                  <option key={value} value={value}>{DISCOUNT_CATEGORY_LABEL[value]}</option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Status">
              <SelectInput
                aria-label="Filter status aturan diskon"
                value={activeOnly}
                onChange={(event) => {
                  setActiveOnly(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua status</option>
                <option value="true">Aktif Saja</option>
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-4">
            <Field label="Cari">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                <TextInput
                  value={searchInput}
                  onChange={(event) => setSearchInput(event.target.value)}
                  placeholder="Kode / nama aturan..."
                  className="pl-10"
                  aria-label="Cari aturan diskon"
                />
              </div>
            </Field>
          </div>
          <div className="flex justify-end md:col-span-2 lg:col-span-12">
            <Button variant="ghost" onClick={resetFilter}>Reset Filter</Button>
          </div>
        </div>
      </div>

      {listQuery.isError && <Alert tone="error">{extractErrorMessage(listQuery.error, 'Gagal memuat aturan diskon')}</Alert>}

      {listQuery.isLoading ? (
        <LoadingBlock label="Memuat aturan diskon..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={BadgePercent}
          title="Belum ada aturan diskon"
          description="Tambahkan aturan diskon agar harga pesanan pembelian dihitung otomatis sesuai kesepakatan vendor."
          action={
            <PermissionGuard permission="purchasing:discount:create">
              <Button variant="primary" onClick={() => setEditor({ mode: 'create' })}>
                <Plus className="h-3.5 w-3.5" />
                Tambah Aturan Diskon
              </Button>
            </PermissionGuard>
          }
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1120px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <SortableHeader column="rule_code" label="Kode Aturan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="vendor_name" label="Vendor" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="discount_category" label="Kategori" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="discount_percentage" label="Nilai Diskon" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="valid_from" label="Berlaku" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="is_active" label="Status" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                    <td className="px-3 py-3">
                      <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.rule_code}</p>
                      <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{row.rule_name}</p>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.vendor_name}</td>
                    <td className="px-3 py-3">
                      <Badge tone={row.discount_category === 'EARLY_PAYMENT_TERM' ? 'warning' : 'info'}>
                        {discountCategoryLabel(row.discount_category)}
                      </Badge>
                      {row.discount_category === 'EARLY_PAYMENT_TERM' && (
                        <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">
                          {row.normal_payment_term_days} hari → {row.discount_payment_term_days} hari
                        </span>
                      )}
                      {row.item_name && <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">{row.item_name}</span>}
                    </td>
                    <td className="px-3 py-3 text-right text-xs font-semibold">
                      {row.discount_value_type === 'PERCENTAGE'
                        ? formatPct(row.discount_percentage)
                        : formatRupiah(toNumber(row.discount_fixed_amount))}
                      {toNumber(row.minimum_quantity) > 0 && row.discount_category === 'MINIMUM_QUANTITY_TIER' && (
                        <span className="mt-0.5 block text-[10px] font-normal text-[var(--text-secondary)]">Min {formatNumber(toNumber(row.minimum_quantity))}</span>
                      )}
                      {toNumber(row.minimum_order_amount) > 0 && row.discount_category === 'MINIMUM_ORDER_AMOUNT' && (
                        <span className="mt-0.5 block text-[10px] font-normal text-[var(--text-secondary)]">Min {formatRupiah(toNumber(row.minimum_order_amount))}</span>
                      )}
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      {formatDateID(row.valid_from)}
                      <span className="mt-0.5 block text-[10px]">s/d {row.valid_until ? formatDateID(row.valid_until) : 'Tanpa Batas'}</span>
                    </td>
                    <td className="px-3 py-3">
                      <Badge tone={row.is_active ? 'success' : 'neutral'}>{row.is_active ? 'Aktif' : 'Nonaktif'}</Badge>
                    </td>
                    <td className="px-3 py-3">
                      <div className="flex justify-end gap-1.5">
                        <Button variant="secondary" onClick={() => setDetail(row)}>Detail</Button>
                        <PermissionGuard permission="purchasing:discount:create">
                          <Button variant="ghost" onClick={() => setEditor({ mode: 'edit', row })}>
                            <Pencil className="h-3.5 w-3.5" />
                          </Button>
                        </PermissionGuard>
                        <PermissionGuard permission="purchasing:discount:toggle">
                          <Button variant="ghost" onClick={() => setToggleTarget(row)}>
                            <Power className="h-3.5 w-3.5" />
                          </Button>
                        </PermissionGuard>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <Pagination page={currentPage} totalPages={totalPages} totalItems={listQuery.data?.meta?.total_items ?? rows.length} onChange={setPage} />
        </div>
      )}

      {editor && options && (
        <DiscountEditorModal
          mode={editor.mode}
          initial={editor.mode === 'edit' ? editor.row : null}
          options={options}
          onClose={() => setEditor(null)}
          onSaved={() => {
            setEditor(null)
            invalidate()
            toast.success(editor.mode === 'edit' ? 'Aturan diskon berhasil diperbarui.' : 'Aturan diskon berhasil dibuat.')
          }}
          onError={(message) => toast.error(message)}
        />
      )}

      {detail && (
        <Modal
          title={detail.rule_code}
          description={detail.rule_name}
          badge={<Badge tone={detail.is_active ? 'success' : 'neutral'}>{detail.is_active ? 'Aktif' : 'Nonaktif'}</Badge>}
          onClose={() => setDetail(null)}
          width="max-w-3xl"
          footer={
            <div className="flex justify-end gap-2">
              <Button variant="secondary" onClick={() => setDetail(null)}>Tutup</Button>
              <PermissionGuard permission="purchasing:discount:toggle">
                <Button
                  variant={detail.is_active ? 'secondary' : 'primary'}
                  onClick={() => setToggleTarget(detail)}
                >
                  {detail.is_active ? 'Nonaktifkan Aturan' : 'Aktifkan Aturan'}
                </Button>
              </PermissionGuard>
            </div>
          }
        >
          <MetaList>
            <MetaItem label="Vendor" value={detail.vendor_name} />
            <MetaItem label="Kategori Diskon" value={discountCategoryLabel(detail.discount_category)} />
            <MetaItem label="Jenis Nilai" value={DISCOUNT_VALUE_TYPE_LABEL[detail.discount_value_type] ?? detail.discount_value_type} />
            <MetaItem
              label="Nilai Diskon"
              value={
                detail.discount_value_type === 'PERCENTAGE'
                  ? formatPct(detail.discount_percentage)
                  : formatRupiah(toNumber(detail.discount_fixed_amount))
              }
            />
            <MetaItem label="Item Spesifik" value={detail.item_name ?? 'Semua item vendor'} />
            <MetaItem label="Satuan" value={detail.unit_name ?? '-'} />
            <MetaItem label="Kuantitas Minimum" value={toNumber(detail.minimum_quantity) > 0 ? formatNumber(toNumber(detail.minimum_quantity)) : '-'} />
            <MetaItem label="Nilai Pesanan Minimum" value={toNumber(detail.minimum_order_amount) > 0 ? formatRupiah(toNumber(detail.minimum_order_amount)) : '-'} />
            <MetaItem label="Termin Normal" value={`${detail.normal_payment_term_days} hari`} />
            <MetaItem label="Termin Diskon" value={`${detail.discount_payment_term_days} hari`} />
            <MetaItem label="Berlaku Mulai" value={formatDateID(detail.valid_from)} />
            <MetaItem label="Berlaku Sampai" value={detail.valid_until ? formatDateID(detail.valid_until) : 'Tanpa Batas'} />
            <MetaItem label="Dibuat Oleh" value={detail.created_by_name ?? 'Sistem'} />
            <MetaItem label="Terakhir Diubah" value={formatDateID(detail.updated_at)} />
          </MetaList>
          {detail.notes && <p className="mt-3 text-xs text-[var(--text-secondary)]">Catatan: {detail.notes}</p>}
        </Modal>
      )}

      {toggleTarget && (
        <ConfirmActionModal
          title={toggleTarget.is_active ? 'Nonaktifkan Aturan Diskon' : 'Aktifkan Aturan Diskon'}
          description={
            toggleTarget.is_active
              ? `Aturan ${toggleTarget.rule_code} tidak akan lagi diterapkan otomatis pada pesanan pembelian baru.`
              : `Aturan ${toggleTarget.rule_code} akan diterapkan otomatis pada pesanan pembelian baru yang memenuhi syarat.`
          }
          confirmLabel={toggleTarget.is_active ? 'Nonaktifkan' : 'Aktifkan'}
          tone={toggleTarget.is_active ? 'warning' : 'primary'}
          loading={toggleMutation.isPending}
          onCancel={() => setToggleTarget(null)}
          onConfirm={() => toggleMutation.mutate(toggleTarget)}
        />
      )}
    </div>
  )
}

// --- Editor modal -----------------------------------------------------------

function DiscountEditorModal({
  mode,
  initial,
  options,
  onClose,
  onSaved,
  onError,
}: {
  mode: 'create' | 'edit'
  initial: VendorDiscountRuleRow | null
  options: VendorDiscountOptions
  onClose: () => void
  onSaved: () => void
  onError: (message: string) => void
}) {
  const [ruleCode, setRuleCode] = useState(initial?.rule_code ?? '')
  const [ruleName, setRuleName] = useState(initial?.rule_name ?? '')
  const [vendorId, setVendorId] = useState<number | ''>(initial?.vendor_id ?? '')
  const [category, setCategory] = useState<DiscountCategory>(initial?.discount_category ?? 'ITEM_LINE_DISCOUNT')
  const [itemType, setItemType] = useState<ItemType | ''>(initial?.item_type ?? '')
  const [productId, setProductId] = useState<number | ''>(initial?.product_id ?? '')
  const [ingredientId, setIngredientId] = useState<number | ''>(initial?.ingredient_id ?? '')
  const [unitId, setUnitId] = useState<number | ''>(initial?.unit_id ?? '')
  const [minimumQuantity, setMinimumQuantity] = useState(initial ? String(toNumber(initial.minimum_quantity)) : '0')
  const [minimumOrderAmount, setMinimumOrderAmount] = useState(initial ? String(toNumber(initial.minimum_order_amount)) : '0')
  const [valueType, setValueType] = useState<DiscountValueType>(initial?.discount_value_type ?? 'PERCENTAGE')
  const [percentage, setPercentage] = useState(initial ? String(toNumber(initial.discount_percentage)) : '0')
  const [fixedAmount, setFixedAmount] = useState(initial ? String(toNumber(initial.discount_fixed_amount)) : '0')
  const [normalTerm, setNormalTerm] = useState(String(initial?.normal_payment_term_days ?? 30))
  const [discountTerm, setDiscountTerm] = useState(String(initial?.discount_payment_term_days ?? 10))
  const [validFrom, setValidFrom] = useState(initial?.valid_from?.slice(0, 10) ?? new Date().toISOString().slice(0, 10))
  const [validUntil, setValidUntil] = useState(initial?.valid_until?.slice(0, 10) ?? '')
  const [notes, setNotes] = useState(initial?.notes ?? '')

  const isItemCategory = category === 'ITEM_LINE_DISCOUNT' || category === 'MINIMUM_QUANTITY_TIER'
  const isEarlyPayment = category === 'EARLY_PAYMENT_TERM'

  const mutation = useMutation({
    mutationFn: async (payload: VendorDiscountRuleInput): Promise<unknown> => {
      if (mode === 'edit' && initial) return purchasingApi.updateDiscount(initial.id, payload)
      return purchasingApi.createDiscount(payload)
    },
    onSuccess: onSaved,
    onError: (err) => onError(extractErrorMessage(err, 'Gagal menyimpan aturan diskon')),
  })

  const submit = () => {
    if (ruleCode.trim() === '' || ruleName.trim() === '' || vendorId === '') {
      onError('Kode, nama aturan, dan vendor wajib diisi.')
      return
    }
    mutation.mutate({
      rule_code: ruleCode.trim(),
      rule_name: ruleName.trim(),
      vendor_id: Number(vendorId),
      discount_category: category,
      item_type: isItemCategory && itemType !== '' ? itemType : null,
      product_id: isItemCategory && itemType === 'PRODUCT' && productId !== '' ? Number(productId) : null,
      ingredient_id: isItemCategory && itemType === 'INGREDIENT' && ingredientId !== '' ? Number(ingredientId) : null,
      unit_id: isItemCategory && unitId !== '' ? Number(unitId) : null,
      minimum_quantity: category === 'MINIMUM_QUANTITY_TIER' ? Number(minimumQuantity) || 0 : 0,
      minimum_order_amount: category === 'MINIMUM_ORDER_AMOUNT' ? Number(minimumOrderAmount) || 0 : 0,
      discount_value_type: valueType,
      discount_percentage: valueType === 'PERCENTAGE' ? Number(percentage) || 0 : 0,
      discount_fixed_amount: valueType === 'FIXED_AMOUNT' ? Number(fixedAmount) || 0 : 0,
      normal_payment_term_days: isEarlyPayment ? Number(normalTerm) || 0 : 0,
      discount_payment_term_days: isEarlyPayment ? Number(discountTerm) || 0 : 0,
      valid_from: validFrom,
      valid_until: validUntil || null,
      is_active: initial?.is_active ?? true,
      notes: notes.trim() || null,
    })
  }

  return (
    <Modal
      title={mode === 'edit' ? 'Ubah Aturan Diskon' : 'Tambah Aturan Diskon'}
      description="Diskon dihitung otomatis pada validasi pesanan dan memengaruhi harga pokok penerimaan barang."
      onClose={onClose}
      width="max-w-4xl"
      footer={
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Batal</Button>
          <Button variant="primary" disabled={mutation.isPending} onClick={submit}>Simpan Aturan</Button>
        </div>
      }
    >
      <div className="space-y-4">
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          <Field label="Kode Aturan" required>
            <TextInput value={ruleCode} onChange={(event) => setRuleCode(event.target.value)} placeholder="Contoh: DISC-VND1-01" />
          </Field>
          <Field label="Nama Aturan" required>
            <TextInput value={ruleName} onChange={(event) => setRuleName(event.target.value)} placeholder="Deskripsi singkat aturan" />
          </Field>
          <Field label="Vendor" required>
            <SelectInput value={vendorId} onChange={(event) => setVendorId(event.target.value === '' ? '' : Number(event.target.value))}>
              <option value="">Pilih vendor</option>
              {options.vendors.map((vendor) => (
                <option key={vendor.id} value={vendor.id}>{vendor.name}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Kategori Diskon" required>
            <SelectInput value={category} onChange={(event) => setCategory(event.target.value as DiscountCategory)}>
              {CATEGORY_OPTIONS.map((value) => (
                <option key={value} value={value}>{DISCOUNT_CATEGORY_LABEL[value]}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Jenis Nilai" required>
            <SelectInput value={valueType} onChange={(event) => setValueType(event.target.value as DiscountValueType)}>
              {Object.keys(DISCOUNT_VALUE_TYPE_LABEL).map((value) => (
                <option key={value} value={value}>{DISCOUNT_VALUE_TYPE_LABEL[value]}</option>
              ))}
            </SelectInput>
          </Field>
          {valueType === 'PERCENTAGE' ? (
            <Field label="Persentase Diskon" required>
              <TextInput type="number" min={0} max={100} value={percentage} onChange={(event) => setPercentage(event.target.value)} />
            </Field>
          ) : (
            <Field label="Nominal Diskon" required>
              <TextInput type="number" min={0} value={fixedAmount} onChange={(event) => setFixedAmount(event.target.value)} />
            </Field>
          )}
        </div>

        {isItemCategory && (
          <section>
            <h3 className="mb-2 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Batasan Item</h3>
            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
              <Field label="Jenis Item">
                <SelectInput value={itemType} onChange={(event) => { setItemType(event.target.value as ItemType | ''); setProductId(''); setIngredientId('') }}>
                  <option value="">Semua jenis</option>
                  <option value="PRODUCT">Produk</option>
                  <option value="INGREDIENT">Bahan Baku</option>
                </SelectInput>
              </Field>
              {itemType === 'PRODUCT' && (
                <Field label="Produk">
                  <SelectInput value={productId} onChange={(event) => setProductId(event.target.value === '' ? '' : Number(event.target.value))}>
                    <option value="">Semua produk</option>
                    {options.products.map((product) => (
                      <option key={product.id} value={product.id}>{product.name}</option>
                    ))}
                  </SelectInput>
                </Field>
              )}
              {itemType === 'INGREDIENT' && (
                <Field label="Bahan Baku">
                  <SelectInput value={ingredientId} onChange={(event) => setIngredientId(event.target.value === '' ? '' : Number(event.target.value))}>
                    <option value="">Semua bahan baku</option>
                    {options.ingredients.map((ingredient) => (
                      <option key={ingredient.id} value={ingredient.id}>{ingredient.name}</option>
                    ))}
                  </SelectInput>
                </Field>
              )}
              <Field label="Satuan">
                <SelectInput value={unitId} onChange={(event) => setUnitId(event.target.value === '' ? '' : Number(event.target.value))}>
                  <option value="">Semua satuan</option>
                  {options.units.map((unit) => (
                    <option key={unit.id} value={unit.id}>{unit.name}</option>
                  ))}
                </SelectInput>
              </Field>
              {category === 'MINIMUM_QUANTITY_TIER' && (
                <Field label="Kuantitas Minimum" required>
                  <TextInput type="number" min={0} value={minimumQuantity} onChange={(event) => setMinimumQuantity(event.target.value)} />
                </Field>
              )}
            </div>
          </section>
        )}

        {category === 'MINIMUM_ORDER_AMOUNT' && (
          <Field label="Nilai Pesanan Minimum" required>
            <TextInput type="number" min={0} value={minimumOrderAmount} onChange={(event) => setMinimumOrderAmount(event.target.value)} />
          </Field>
        )}

        {isEarlyPayment && (
          <section>
            <h3 className="mb-2 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Ketentuan Termin</h3>
            <div className="grid gap-3 sm:grid-cols-2">
              <Field label="Termin Normal (hari)" required>
                <TextInput type="number" min={0} value={normalTerm} onChange={(event) => setNormalTerm(event.target.value)} />
              </Field>
              <Field label="Termin Diskon (hari)" required>
                <TextInput type="number" min={0} value={discountTerm} onChange={(event) => setDiscountTerm(event.target.value)} />
              </Field>
            </div>
          </section>
        )}

        <div className="grid gap-3 sm:grid-cols-2">
          <Field label="Berlaku Mulai" required>
            <TextInput type="date" value={validFrom} onChange={(event) => setValidFrom(event.target.value)} />
          </Field>
          <Field label="Berlaku Sampai">
            <TextInput type="date" value={validUntil} onChange={(event) => setValidUntil(event.target.value)} />
          </Field>
        </div>

        <Field label="Catatan">
          <TextArea rows={2} value={notes} onChange={(event) => setNotes(event.target.value)} placeholder="Opsional" />
        </Field>
      </div>
    </Modal>
  )
}
