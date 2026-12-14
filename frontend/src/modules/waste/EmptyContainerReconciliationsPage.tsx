import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Calculator, FlaskConical, Plus, Search } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { useAuth } from '../../contexts/auth-context'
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
import { nextSortState, SortableHeader, type SortDirection } from '../inventory/SortableHeader'
import { Modal, Pagination } from '../purchasing/components'
import { usePurchasingToast } from '../purchasing/components/ToastNotification'
import { wasteApi } from './api'
import {
  formatDateID,
  formatQty,
  ITEM_TYPE_LABELS,
  labelOf,
  toNumber,
} from './format'
import type {
  EmptyContainerItemOption,
  EmptyContainerReconciliationSummary,
  WasteOptions,
} from './types'

const PAGE_SIZE = 20

function emptySummary(): EmptyContainerReconciliationSummary {
  return {
    total_reconciliations: 0,
    total_expected_consumed_quantity: 0,
    total_returned_empty_quantity: 0,
    total_variance_quantity: 0,
    with_variance_count: 0,
  }
}

function itemKey(item: EmptyContainerItemOption): string {
  return `${item.item_type}:${item.product_id ?? item.ingredient_id ?? 0}`
}

export function EmptyContainerReconciliationsPage() {
  const { activeOutletId } = useAuth()
  const toast = usePurchasingToast()
  const queryClient = useQueryClient()

  const [outletId, setOutletId] = useState<number | ''>(() => activeOutletId ?? '')
  const [itemType, setItemType] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [searchInput, setSearchInput] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<SortDirection | ''>('')
  const [createOpen, setCreateOpen] = useState(false)

  useEffect(() => {
    setOutletId(activeOutletId ?? '')
    setPage(1)
  }, [activeOutletId])

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setSearch(searchInput.trim())
      setPage(1)
    }, 300)
    return () => window.clearTimeout(timer)
  }, [searchInput])

  const optionsQuery = useQuery({ queryKey: ['waste-options'], queryFn: wasteApi.options })

  const filter = {
    outlet_id: outletId,
    item_type: itemType,
    date_from: dateFrom,
    date_to: dateTo,
    search,
    page,
    limit: PAGE_SIZE,
    sort_by: sortBy,
    sort_dir: sortDir,
  }

  const listQuery = useQuery({
    queryKey: ['waste-reconciliations', filter],
    queryFn: () => wasteApi.listReconciliations(filter),
  })

  const rows = listQuery.data?.items ?? []
  const summary = listQuery.data?.summary ?? emptySummary()
  const total = listQuery.data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setOutletId(activeOutletId ?? '')
    setItemType('')
    setDateFrom('')
    setDateTo('')
    setSearchInput('')
    setSearch('')
    setSortBy('')
    setSortDir('')
    setPage(1)
  }

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Limbah Medis & Pemusnahan"
        title="Rekonsiliasi Vial & Kemasan Bekas"
        description="Bandingkan pemakaian vial atau kemasan bertanda wajib kembali dengan jumlah fisik yang dikembalikan ke TPS. Selisih wajib disertai catatan investigasi."
        actions={
          <PermissionGuard permission="waste:reconciliation:create">
            <Button variant="primary" onClick={() => setCreateOpen(true)} data-testid="create-reconciliation">
              <Plus className="h-3.5 w-3.5" />
              Catat Rekonsiliasi
            </Button>
          </PermissionGuard>
        }
      />

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard
          label="Total Rekonsiliasi"
          value={String(summary.total_reconciliations)}
          subtext="Sesuai cabang & filter aktif"
          tone="primary"
        />
        <StatCard
          label="Pemakaian Seharusnya"
          value={formatQty(summary.total_expected_consumed_quantity)}
          subtext="Berdasarkan mutasi pemakaian"
          tone="info"
        />
        <StatCard
          label="Vial Kosong Kembali"
          value={formatQty(summary.total_returned_empty_quantity)}
          subtext="Fisik diterima di TPS"
          tone="success"
        />
        <StatCard
          label="Total Selisih"
          value={formatQty(summary.total_variance_quantity)}
          subtext={`${summary.with_variance_count} rekonsiliasi berselisih`}
          tone={summary.with_variance_count > 0 ? 'danger' : 'success'}
        />
      </div>

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <Field label="Cabang">
              <SelectInput
                aria-label="Filter cabang rekonsiliasi"
                value={outletId}
                onChange={(event) => {
                  setOutletId(event.target.value === '' ? '' : Number(event.target.value))
                  setPage(1)
                }}
              >
                <option value="">Semua cabang</option>
                {(optionsQuery.data?.outlets ?? []).map((outlet) => (
                  <option key={outlet.id} value={outlet.id}>
                    {outlet.name}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Jenis Item">
              <SelectInput
                aria-label="Filter jenis item rekonsiliasi"
                value={itemType}
                onChange={(event) => {
                  setItemType(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua jenis</option>
                {Object.entries(ITEM_TYPE_LABELS).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Dari Tanggal">
              <TextInput
                type="date"
                aria-label="Filter rekonsiliasi dari tanggal"
                value={dateFrom}
                onChange={(event) => {
                  setDateFrom(event.target.value)
                  setPage(1)
                }}
              />
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Sampai Tanggal">
              <TextInput
                type="date"
                aria-label="Filter rekonsiliasi sampai tanggal"
                value={dateTo}
                onChange={(event) => {
                  setDateTo(event.target.value)
                  setPage(1)
                }}
              />
            </Field>
          </div>
          <div className="lg:col-span-9">
            <Field label="Cari">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                <TextInput
                  value={searchInput}
                  onChange={(event) => setSearchInput(event.target.value)}
                  placeholder="Nomor rekonsiliasi, nama item, atau kode item..."
                  className="pl-10"
                  aria-label="Cari rekonsiliasi vial"
                />
              </div>
            </Field>
          </div>
          <div className="flex justify-end lg:col-span-3">
            <Button variant="ghost" onClick={resetFilter}>
              Reset Filter
            </Button>
          </div>
        </div>
      </div>

      {listQuery.isError && <Alert tone="error">{extractErrorMessage(listQuery.error, 'Gagal memuat rekonsiliasi vial')}</Alert>}

      {listQuery.isLoading ? (
        <LoadingBlock label="Memuat rekonsiliasi vial..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={FlaskConical}
          title="Belum ada rekonsiliasi vial"
          description="Catat pengembalian vial kosong untuk item yang ditandai wajib kembali kemasan. Sistem menghitung pemakaian dari mutasi stok pada rentang tanggal."
          action={
            <PermissionGuard permission="waste:reconciliation:create">
              <Button variant="primary" onClick={() => setCreateOpen(true)}>
                <Plus className="h-3.5 w-3.5" />
                Catat Rekonsiliasi
              </Button>
            </PermissionGuard>
          }
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1080px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <SortableHeader column="reconciliation_number" label="Nomor Rekonsiliasi" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="reconciliation_date" label="Tanggal" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="outlet_name" label="Cabang" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="item_name" label="Item" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="expected_consumed_quantity" label="Seharusnya" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="returned_empty_quantity" label="Kembali" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="variance_quantity" label="Selisih" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3">Catatan Investigasi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => {
                  const variance = toNumber(row.variance_quantity)
                  return (
                    <tr key={row.id} className="border-b border-[var(--border-card)] align-top last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                      <td className="px-3 py-3">
                        <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.reconciliation_number}</p>
                        <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">{row.verified_by_name || 'Sistem'}</p>
                      </td>
                      <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDateID(row.reconciliation_date)}</td>
                      <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.outlet_name}</td>
                      <td className="px-3 py-3 text-xs">
                        <p className="font-semibold text-[var(--text-primary)]">{row.item_name}</p>
                        <p className="mt-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
                          {row.item_code} · {labelOf(ITEM_TYPE_LABELS, row.item_type)}
                        </p>
                      </td>
                      <td className="px-3 py-3 text-right text-xs font-semibold">
                        {formatQty(row.expected_consumed_quantity)} {row.unit_code}
                      </td>
                      <td className="px-3 py-3 text-right text-xs font-semibold">
                        {formatQty(row.returned_empty_quantity)} {row.unit_code}
                      </td>
                      <td className="px-3 py-3 text-right">
                        {variance === 0 ? (
                          <Badge tone="success">Sesuai</Badge>
                        ) : (
                          <div className="flex flex-col items-end gap-1">
                            <Badge tone="danger">{variance > 0 ? '+' : ''}{formatQty(row.variance_quantity)}</Badge>
                            <span className="text-[10px] text-[var(--text-secondary)]">
                              {variance > 0 ? 'Belum kembali' : 'Kelebihan kembali'}
                            </span>
                          </div>
                        )}
                      </td>
                      <td className="max-w-[260px] px-3 py-3 text-xs text-[var(--text-secondary)]">
                        {row.discrepancy_notes || <span className="text-[var(--text-secondary)]">-</span>}
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
          <Pagination page={page} totalPages={totalPages} totalItems={total} onChange={setPage} />
        </div>
      )}

      {createOpen && optionsQuery.data && (
        <ReconciliationFormModal
          options={optionsQuery.data}
          defaultOutletId={outletId === '' ? (activeOutletId ?? 0) : outletId}
          onClose={() => setCreateOpen(false)}
          onSaved={() => {
            setCreateOpen(false)
            toast.success('Rekonsiliasi vial bekas berhasil dicatat.')
            void queryClient.invalidateQueries({ queryKey: ['waste-reconciliations'] })
          }}
          onError={(message) => toast.error(message)}
        />
      )}
    </div>
  )
}

function ReconciliationFormModal({
  options,
  defaultOutletId,
  onClose,
  onSaved,
  onError,
}: {
  options: WasteOptions
  defaultOutletId: number
  onClose: () => void
  onSaved: () => void
  onError: (message: string) => void
}) {
  const [outletId, setOutletId] = useState(defaultOutletId || options.outlets[0]?.id || 0)
  const [reconciliationDate, setReconciliationDate] = useState(new Date().toISOString().slice(0, 10))
  const [periodStart, setPeriodStart] = useState('')
  const [periodEnd, setPeriodEnd] = useState('')
  const [selectedKey, setSelectedKey] = useState('')
  const [expected, setExpected] = useState('')
  const [returned, setReturned] = useState('')
  const [notes, setNotes] = useState('')
  const [previewUnit, setPreviewUnit] = useState('')
  const [localError, setLocalError] = useState<string | null>(null)
  const [previewing, setPreviewing] = useState(false)

  const itemsQuery = useQuery({ queryKey: ['waste-vial-items'], queryFn: wasteApi.vialItems })

  const items = itemsQuery.data ?? []
  const selected = useMemo(
    () => items.find((item) => itemKey(item) === selectedKey) ?? null,
    [items, selectedKey],
  )

  const variance = (Number(expected) || 0) - (Number(returned) || 0)

  const previewExpected = async () => {
    if (!selected) {
      setLocalError('Pilih item vial terlebih dahulu.')
      return
    }
    if (!periodStart || !periodEnd) {
      setLocalError('Isi rentang tanggal pemakaian untuk menghitung pemakaian seharusnya.')
      return
    }
    setLocalError(null)
    setPreviewing(true)
    try {
      const result = await wasteApi.expectedConsumption({
        outlet_id: outletId,
        item_type: selected.item_type,
        product_id: selected.product_id,
        ingredient_id: selected.ingredient_id,
        period_start_date: periodStart,
        period_end_date: periodEnd,
      })
      setExpected(String(toNumber(result.expected_consumed_quantity)))
      setPreviewUnit(result.unit_code)
    } catch (err) {
      setLocalError(extractErrorMessage(err, 'Gagal menghitung pemakaian seharusnya'))
    } finally {
      setPreviewing(false)
    }
  }

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (!outletId) throw new Error('Cabang wajib dipilih.')
      if (!selected) throw new Error('Item vial wajib dipilih.')
      if (!reconciliationDate) throw new Error('Tanggal rekonsiliasi wajib diisi.')
      if (!periodStart || !periodEnd) throw new Error('Rentang tanggal pemakaian wajib diisi.')
      const expectedValue = Number(expected)
      const returnedValue = Number(returned)
      if (!Number.isFinite(expectedValue) || expectedValue < 0) throw new Error('Pemakaian seharusnya tidak boleh negatif.')
      if (!Number.isFinite(returnedValue) || returnedValue < 0) throw new Error('Jumlah vial kembali tidak boleh negatif.')
      if (Math.abs(expectedValue - returnedValue) > 0.0001 && notes.trim() === '') {
        throw new Error('Catatan investigasi wajib diisi ketika terdapat selisih.')
      }
      await wasteApi.createReconciliation({
        outlet_id: outletId,
        reconciliation_date: reconciliationDate,
        period_start_date: periodStart,
        period_end_date: periodEnd,
        item_type: selected.item_type,
        product_id: selected.product_id,
        ingredient_id: selected.ingredient_id,
        unit_id: selected.unit_id,
        expected_consumed_quantity: expectedValue,
        returned_empty_quantity: returnedValue,
        discrepancy_notes: notes.trim() || null,
      })
    },
    onSuccess: () => onSaved(),
    onError: (err) => {
      const message = extractErrorMessage(err, 'Gagal mencatat rekonsiliasi vial')
      setLocalError(message)
      onError(message)
    },
  })

  return (
    <Modal
      title="Catat Rekonsiliasi Vial Bekas"
      description="Hitung pemakaian seharusnya dari mutasi stok, lalu bandingkan dengan vial kosong yang benar-benar kembali ke TPS."
      onClose={onClose}
      width="max-w-3xl"
      footer={
        <div className="flex flex-wrap items-center justify-end gap-2">
          <span className="mr-auto text-xs text-[var(--text-secondary)]">
            Selisih <strong className={variance === 0 ? 'text-emerald-600' : 'text-rose-500'}>{variance > 0 ? '+' : ''}{formatQty(variance)}</strong>{' '}
            {selected?.unit_code ?? ''}
          </span>
          <Button variant="secondary" onClick={onClose} disabled={saveMutation.isPending}>
            Batal
          </Button>
          <Button variant="primary" onClick={() => saveMutation.mutate()} disabled={saveMutation.isPending}>
            {saveMutation.isPending ? 'Menyimpan...' : 'Simpan Rekonsiliasi'}
          </Button>
        </div>
      }
    >
      <div className="space-y-3">
        {localError && <Alert tone="error">{localError}</Alert>}
        <div className="grid gap-3 md:grid-cols-2">
          <Field label="Cabang" required>
            <SelectInput aria-label="Cabang rekonsiliasi vial" value={outletId} onChange={(event) => setOutletId(Number(event.target.value))}>
              <option value={0}>Pilih cabang</option>
              {options.outlets.map((outlet) => (
                <option key={outlet.id} value={outlet.id}>
                  {outlet.name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Tanggal Rekonsiliasi" required>
            <TextInput
              type="date"
              aria-label="Tanggal rekonsiliasi vial"
              value={reconciliationDate}
              onChange={(event) => setReconciliationDate(event.target.value)}
            />
          </Field>
          <div className="md:col-span-2">
            <Field label="Item Wajib Kembali Kemasan" required>
              <SelectInput
                aria-label="Item vial wajib kembali"
                value={selectedKey}
                onChange={(event) => {
                  setSelectedKey(event.target.value)
                  setExpected('')
                  setPreviewUnit('')
                }}
              >
                <option value="">Pilih item</option>
                {items.map((item) => (
                  <option key={itemKey(item)} value={itemKey(item)}>
                    {item.item_name} ({item.item_code}) · {labelOf(ITEM_TYPE_LABELS, item.item_type)}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <Field label="Periode Pemakaian Mulai" required>
            <TextInput
              type="date"
              aria-label="Periode pemakaian mulai"
              value={periodStart}
              onChange={(event) => setPeriodStart(event.target.value)}
            />
          </Field>
          <Field label="Periode Pemakaian Selesai" required>
            <TextInput
              type="date"
              aria-label="Periode pemakaian selesai"
              value={periodEnd}
              onChange={(event) => setPeriodEnd(event.target.value)}
            />
          </Field>
          <div className="md:col-span-2">
            <div className="flex flex-wrap items-end gap-2">
              <div className="min-w-[200px] flex-1">
                <Field label="Pemakaian Seharusnya" required hint="Dihitung dari mutasi keluar pada rentang tanggal.">
                  <TextInput
                    type="number"
                    min={0}
                    step="0.0001"
                    aria-label="Pemakaian seharusnya vial"
                    value={expected}
                    onChange={(event) => setExpected(event.target.value)}
                  />
                </Field>
              </div>
              <Button variant="secondary" onClick={previewExpected} disabled={previewing || !selected}>
                <Calculator className="h-3.5 w-3.5" />
                {previewing ? 'Menghitung...' : 'Hitung Otomatis'}
              </Button>
              {previewUnit && <Badge tone="info">Satuan {previewUnit}</Badge>}
            </div>
          </div>
          <Field label="Vial / Kemasan Kosong Kembali" required>
            <TextInput
              type="number"
              min={0}
              step="0.0001"
              aria-label="Jumlah vial kosong kembali"
              value={returned}
              onChange={(event) => setReturned(event.target.value)}
            />
          </Field>
        </div>

        <Field
          label="Catatan Investigasi"
          required={Math.abs(variance) > 0.0001}
          hint="Wajib diisi jika terdapat selisih antara pemakaian seharusnya dan vial yang kembali."
        >
          <TextArea
            rows={3}
            aria-label="Catatan investigasi selisih vial"
            value={notes}
            onChange={(event) => setNotes(event.target.value)}
            placeholder="Contoh: Dua vial pecah saat penanganan dan telah dicatat pada berita acara insiden."
          />
        </Field>
      </div>
    </Modal>
  )
}
