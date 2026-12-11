import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  BadgeCheck,
  FileText,
  Plus,
  RotateCcw,
  Search,
  Send,
  Undo2,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { useAuth } from '../../contexts/auth-context'
import { formatDateTime, formatRupiah } from '../catalog/format'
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
import { purchasingApi } from './api'
import { Modal, Pagination } from './components'
import {
  RETURN_REASON_LABELS,
  debitNoteStatusLabel,
  debitNoteStatusTone,
  formatDateID,
  formatQty,
  labelOf,
  toNumber,
} from './format'
import type {
  DebitNoteFilter,
  DebitNoteItem,
  DebitNoteRow,
  DebitNoteSummary,
  GoodsReceiptItem,
  GoodsReceiptRow,
  ItemType,
  VendorBillRow,
} from './types'

const PAGE_SIZE = 20
const RETURN_REASONS = ['DAMAGED_GOODS', 'WRONG_ITEM', 'OVER_BILLED', 'EXPIRED', 'OTHER']

export function DebitNotesPage() {
  const { activeOutletId } = useAuth()
  const queryClient = useQueryClient()

  const [vendorId, setVendorId] = useState<number | ''>('')
  const [reason, setReason] = useState('')
  const [status, setStatus] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [searchInput, setSearchInput] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<'asc' | 'desc' | ''>('')
  const [formOpen, setFormOpen] = useState(false)
  const [detail, setDetail] = useState<DebitNoteRow | null>(null)
  const [banner, setBanner] = useState<{ tone: 'success' | 'error'; text: string } | null>(null)

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setSearch(searchInput.trim())
      setPage(1)
    }, 300)
    return () => window.clearTimeout(timer)
  }, [searchInput])

  const optionsQuery = useQuery({ queryKey: ['purchasing-options'], queryFn: purchasingApi.options })
  const options = optionsQuery.data

  const filter: DebitNoteFilter = {
    search,
    outlet_id: activeOutletId ?? '',
    vendor_id: vendorId,
    return_reason: reason,
    status,
    date_from: dateFrom,
    date_to: dateTo,
    sort_by: sortBy || undefined,
    sort_dir: sortDir || undefined,
    page,
    limit: PAGE_SIZE,
  }

  const listQuery = useQuery({ queryKey: ['purchasing-returns', filter], queryFn: () => purchasingApi.listReturns(filter) })
  const rows = listQuery.data?.data ?? []
  const meta = listQuery.data?.meta
  const summary = meta?.summary as unknown as DebitNoteSummary | undefined
  const totalPages = meta?.total_pages ?? 1
  const currentPage = Math.min(page, Math.max(1, totalPages))

  const notify = (tone: 'success' | 'error', text: string) => setBanner({ tone, text })
  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['purchasing-returns'] })
    void queryClient.invalidateQueries({ queryKey: ['purchasing-return'] })
  }

  const issueMutation = useMutation({
    mutationFn: (row: DebitNoteRow) => purchasingApi.issueReturn(row.id),
    onSuccess: (_res, row) => {
      notify('success', `Nota debit ${row.debit_note_number} berhasil diterbitkan ke vendor.`)
      invalidate()
    },
    onError: (err) => notify('error', extractErrorMessage(err, 'Gagal menerbitkan nota debit')),
  })

  const acceptMutation = useMutation({
    mutationFn: (row: DebitNoteRow) => purchasingApi.acceptReturn(row.id),
    onSuccess: (_res, row) => {
      notify('success', `Persetujuan vendor untuk nota debit ${row.debit_note_number} berhasil dicatat.`)
      invalidate()
    },
    onError: (err) => notify('error', extractErrorMessage(err, 'Gagal mencatat persetujuan vendor')),
  })

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setVendorId('')
    setReason('')
    setStatus('')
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
        eyebrow="Pengadaan"
        title="Nota Debit & Retur Pembelian"
        description="Ajukan retur barang rusak, salah kirim, atau kelebihan tagih ke pemasok. Penerbitan nota debit memotong stok batch secara atomik, sedangkan persetujuan vendor mengurangi utang faktur terkait."
        actions={
          <PermissionGuard permission="purchasing:return:create">
            <Button variant="primary" onClick={() => setFormOpen(true)}>
              <Plus className="h-4 w-4" />
              Buat Nota Debit
            </Button>
          </PermissionGuard>
        }
      />

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard
          label="Total Nota Debit"
          value={formatQty(summary?.total_debit_notes ?? 0)}
          subtext="Sesuai filter aktif"
          tone="primary"
        />
        <StatCard
          label="Menunggu Konfirmasi Vendor"
          value={formatQty(summary?.awaiting_vendor_confirmation ?? 0)}
          subtext="Sudah diterbitkan, belum disetujui"
          tone="warning"
        />
        <StatCard
          label="Total Nilai Retur"
          value={formatRupiah(toNumber(summary?.total_return_value))}
          subtext="Akumulasi nota debit aktif"
          tone="danger"
        />
        <StatCard
          label="Sudah Potong Tagihan"
          value={formatQty(summary?.bill_credited_count ?? 0)}
          subtext="Disetujui vendor / dikembalikan"
          tone="success"
        />
      </div>

      {banner && (
        <Alert tone={banner.tone} onClose={() => setBanner(null)}>
          {banner.text}
        </Alert>
      )}

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <Field label="Pemasok">
              <SelectInput
                aria-label="Filter pemasok nota debit"
                value={vendorId}
                onChange={(event) => {
                  setVendorId(event.target.value === '' ? '' : Number(event.target.value))
                  setPage(1)
                }}
              >
                <option value="">Semua pemasok</option>
                {(options?.vendors ?? []).map((vendor) => (
                  <option key={vendor.id} value={vendor.id}>
                    {vendor.name}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Alasan Retur">
              <SelectInput
                aria-label="Filter alasan retur"
                value={reason}
                onChange={(event) => {
                  setReason(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua alasan</option>
                {RETURN_REASONS.map((value) => (
                  <option key={value} value={value}>
                    {labelOf(RETURN_REASON_LABELS, value)}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Status">
              <SelectInput
                aria-label="Filter status nota debit"
                value={status}
                onChange={(event) => {
                  setStatus(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua status</option>
                {['DRAFT', 'ISSUED_TO_VENDOR', 'ACCEPTED_BY_VENDOR', 'REFUNDED', 'CANCELLED'].map((value) => (
                  <option key={value} value={value}>
                    {debitNoteStatusLabel(value)}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Dari Tanggal">
              <TextInput
                type="date"
                aria-label="Filter nota debit dari tanggal"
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
                aria-label="Filter nota debit sampai tanggal"
                value={dateTo}
                onChange={(event) => {
                  setDateTo(event.target.value)
                  setPage(1)
                }}
              />
            </Field>
          </div>
          <div className="lg:col-span-5">
            <Field label="Cari">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                <TextInput
                  value={searchInput}
                  onChange={(event) => setSearchInput(event.target.value)}
                  placeholder="Nomor nota debit / GRN / batch / pemasok..."
                  className="pl-10"
                  aria-label="Cari nota debit"
                />
              </div>
            </Field>
          </div>
          <div className="flex justify-end md:col-span-2 lg:col-span-7">
            <Button variant="ghost" onClick={resetFilter}>
              <RotateCcw className="h-3.5 w-3.5" />
              Reset Filter
            </Button>
          </div>
        </div>
      </div>

      {listQuery.isError && <Alert tone="error">{extractErrorMessage(listQuery.error, 'Gagal memuat nota debit')}</Alert>}

      {listQuery.isLoading ? (
        <LoadingBlock label="Memuat nota debit..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={Undo2}
          title="Belum ada nota debit"
          description="Buat retur dari penerimaan barang yang sudah diposting atau dari faktur pemasok yang kelebihan tagih."
          action={
            <PermissionGuard permission="purchasing:return:create">
              <Button variant="primary" onClick={() => setFormOpen(true)}>
                <Plus className="h-3.5 w-3.5" />
                Buat Nota Debit
              </Button>
            </PermissionGuard>
          }
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1180px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <SortableHeader column="debit_note_number" label="Nomor Nota Debit" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="vendor_name" label="Pemasok" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="return_reason" label="Alasan Retur" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="created_at" label="Tanggal" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="total_amount" label="Total Nilai" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="status" label="Status" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                    <td className="px-3 py-3">
                      <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.debit_note_number}</p>
                      <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">
                        {row.goods_receipt_number ? `GRN ${row.goods_receipt_number}` : 'Tanpa penerimaan'}
                      </p>
                      {row.vendor_bill_number && (
                        <p className="mt-0.5 font-mono text-[10px] text-[var(--text-secondary)]">Faktur {row.vendor_bill_number}</p>
                      )}
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      {row.vendor_name}
                      <span className="mt-0.5 block text-[10px]">{row.outlet_name}</span>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      {labelOf(RETURN_REASON_LABELS, row.return_reason)}
                      <span className="mt-0.5 block text-[10px]">{row.item_count} item</span>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDateID(row.created_at)}</td>
                    <td className="px-3 py-3 text-right text-xs font-semibold">{formatRupiah(toNumber(row.total_amount))}</td>
                    <td className="px-3 py-3">
                      <Badge tone={debitNoteStatusTone(row.status)}>{debitNoteStatusLabel(row.status)}</Badge>
                    </td>
                    <td className="px-3 py-3">
                      <div className="flex flex-wrap items-center justify-end gap-1.5">
                        <Button variant="secondary" onClick={() => setDetail(row)}>
                          Detail
                        </Button>
                        {row.status === 'DRAFT' && (
                          <PermissionGuard permission="purchasing:return:approve">
                            <Button variant="primary" disabled={issueMutation.isPending} onClick={() => issueMutation.mutate(row)}>
                              <Send className="h-3.5 w-3.5" />
                              Terbitkan ke Vendor
                            </Button>
                          </PermissionGuard>
                        )}
                        {row.status === 'ISSUED_TO_VENDOR' && (
                          <PermissionGuard permission="purchasing:return:approve">
                            <Button variant="primary" disabled={acceptMutation.isPending} onClick={() => acceptMutation.mutate(row)}>
                              <BadgeCheck className="h-3.5 w-3.5" />
                              Konfirmasi Persetujuan Vendor
                            </Button>
                          </PermissionGuard>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <Pagination page={currentPage} totalPages={totalPages} totalItems={meta?.total_items ?? rows.length} onChange={setPage} />
        </div>
      )}

      {formOpen && (
        <DebitNoteFormModal
          outletId={activeOutletId}
          onClose={() => setFormOpen(false)}
          onSaved={(text) => {
            setFormOpen(false)
            notify('success', text)
            invalidate()
          }}
        />
      )}

      {detail && (
        <DebitNoteDetailModal
          note={detail}
          onClose={() => setDetail(null)}
          onChanged={notify}
          onIssue={(row) => issueMutation.mutate(row)}
          onAccept={(row) => acceptMutation.mutate(row)}
          issuing={issueMutation.isPending}
          accepting={acceptMutation.isPending}
        />
      )}
    </div>
  )
}

function Info({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-2">
      <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">{label}</p>
      <p className="mt-0.5 text-xs font-semibold text-[var(--text-primary)]">{value}</p>
    </div>
  )
}

function DebitNoteDetailModal({
  note,
  onClose,
  onChanged,
  onIssue,
  onAccept,
  issuing,
  accepting,
}: {
  note: DebitNoteRow
  onClose: () => void
  onChanged: (tone: 'success' | 'error', text: string) => void
  onIssue: (row: DebitNoteRow) => void
  onAccept: (row: DebitNoteRow) => void
  issuing: boolean
  accepting: boolean
}) {
  const detailQuery = useQuery({ queryKey: ['purchasing-return', note.id], queryFn: () => purchasingApi.getReturn(note.id) })
  const data = detailQuery.data ?? note

  return (
    <Modal
      title={data.debit_note_number}
      description={`${data.vendor_name} · ${data.outlet_name} · ${labelOf(RETURN_REASON_LABELS, data.return_reason)}`}
      onClose={onClose}
      width="max-w-5xl"
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            Tutup
          </Button>
          {data.status === 'DRAFT' && (
            <PermissionGuard permission="purchasing:return:approve">
              <Button variant="primary" disabled={issuing} onClick={() => { onIssue(data); onChanged('success', 'Perintah penerbitan nota debit dikirim.') }}>
                <Send className="h-4 w-4" />
                Terbitkan ke Vendor
              </Button>
            </PermissionGuard>
          )}
          {data.status === 'ISSUED_TO_VENDOR' && (
            <PermissionGuard permission="purchasing:return:approve">
              <Button variant="primary" disabled={accepting} onClick={() => { onAccept(data); onChanged('success', 'Perintah persetujuan vendor dikirim.') }}>
                <BadgeCheck className="h-4 w-4" />
                Konfirmasi Persetujuan Vendor
              </Button>
            </PermissionGuard>
          )}
        </>
      }
    >
      <div className="space-y-4">
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <Info label="Status" value={debitNoteStatusLabel(data.status)} />
          <Info label="Pemasok" value={data.vendor_name} />
          <Info label="PT Pembeli" value={data.company_name} />
          <Info label="Cabang" value={data.outlet_name} />
          <Info label="Penerimaan Acuan" value={data.goods_receipt_number ?? 'Tidak terhubung GRN'} />
          <Info label="Faktur Acuan" value={data.vendor_bill_number ?? 'Tidak terhubung faktur'} />
          <Info label="Alasan Retur" value={labelOf(RETURN_REASON_LABELS, data.return_reason)} />
          <Info label="Dibuat Oleh" value={`${data.created_by_name ?? '-'} · ${formatDateTime(data.created_at)}`} />
          <Info label="Subtotal" value={formatRupiah(toNumber(data.subtotal_amount))} />
          <Info label="Pajak" value={formatRupiah(toNumber(data.tax_amount))} />
          <Info label="Total Nilai Retur" value={formatRupiah(toNumber(data.total_amount))} />
          <Info label="Jumlah Item" value={`${data.item_count} item`} />
        </div>

        {data.notes && <Alert tone="info">{data.notes}</Alert>}

        {detailQuery.isLoading ? (
          <LoadingBlock label="Memuat item retur..." />
        ) : (
          <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
            <table className="w-full min-w-[900px] text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="px-3 py-2.5">Item</th>
                  <th className="px-3 py-2.5">Batch</th>
                  <th className="px-3 py-2.5 text-right">Kuantitas</th>
                  <th className="px-3 py-2.5 text-right">Harga Satuan</th>
                  <th className="px-3 py-2.5 text-right">Subtotal</th>
                </tr>
              </thead>
              <tbody>
                {(data.items ?? []).map((item: DebitNoteItem) => (
                  <tr key={item.id} className="border-b border-[var(--border-card)] last:border-b-0">
                    <td className="px-3 py-2.5">
                      <p className="text-xs font-semibold text-[var(--text-primary)]">{item.item_name}</p>
                      <p className="font-mono text-[10px] text-[var(--text-secondary)]">{item.item_code} · {item.unit_name}</p>
                    </td>
                    <td className="px-3 py-2.5">
                      {item.batch_number ? (
                        <span className="rounded-md bg-[var(--bg-muted)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--text-secondary)]">
                          {item.batch_number}
                        </span>
                      ) : (
                        <span className="text-[11px] text-[var(--text-secondary)]">Retur finansial</span>
                      )}
                    </td>
                    <td className="px-3 py-2.5 text-right text-xs">
                      {formatQty(item.quantity_returned)} {item.unit_name}
                      {toNumber(item.base_quantity) > 0 && (
                        <span className="block text-[10px] text-[var(--text-secondary)]">
                          {formatQty(item.base_quantity)} satuan dasar
                        </span>
                      )}
                    </td>
                    <td className="px-3 py-2.5 text-right text-xs">{formatRupiah(toNumber(item.unit_price))}</td>
                    <td className="px-3 py-2.5 text-right text-xs font-semibold">{formatRupiah(toNumber(item.subtotal_amount))}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </Modal>
  )
}

interface DraftLine {
  key: string
  item_type: ItemType
  product_id: number | null
  ingredient_id: number | null
  item_code: string
  item_name: string
  unit_id: number
  unit_name: string
  batch_id: string | null
  batch_number: string | null
  max_quantity: number
  quantity: string
  unit_price: string
  selected: boolean
}

function DebitNoteFormModal({
  outletId,
  onClose,
  onSaved,
}: {
  outletId: number | null
  onClose: () => void
  onSaved: (message: string) => void
}) {
  const [receiptId, setReceiptId] = useState('')
  const [billId, setBillId] = useState('')
  const [reason, setReason] = useState('DAMAGED_GOODS')
  const [tax, setTax] = useState('0')
  const [notes, setNotes] = useState('')
  const [lines, setLines] = useState<DraftLine[]>([])
  const [error, setError] = useState<string | null>(null)

  const receiptsQuery = useQuery({
    queryKey: ['purchasing-return-receipts', outletId],
    queryFn: () => purchasingApi.listReceipts({ outlet_id: outletId ?? '', limit: 100 }),
  })
  const receipts = (receiptsQuery.data?.data ?? []).filter((row) =>
    ['RECEIVED', 'INSPECTED', 'RETURNED_PARTIAL'].includes(row.status),
  )

  const billsQuery = useQuery({
    queryKey: ['purchasing-return-bills', outletId],
    queryFn: () => purchasingApi.listBills({ outlet_id: outletId ?? '', limit: 100 }),
  })
  const bills = billsQuery.data?.data ?? []

  const receiptQuery = useQuery({
    queryKey: ['purchasing-return-receipt', receiptId],
    queryFn: () => purchasingApi.getReceipt(receiptId),
    enabled: receiptId !== '',
  })
  const billQuery = useQuery({
    queryKey: ['purchasing-return-bill', billId],
    queryFn: () => purchasingApi.getBill(billId),
    enabled: billId !== '',
  })

  const selectedReceipt: GoodsReceiptRow | undefined = receipts.find((row) => row.id === receiptId)
  const selectedBill: VendorBillRow | undefined = bills.find((row) => row.id === billId)

  useEffect(() => {
    const detail = receiptQuery.data
    if (!detail) return
    const next: DraftLine[] = (detail.items ?? [])
      .filter((item: GoodsReceiptItem) => item.batch_id && toNumber(item.quantity_accepted) > 0)
      .map((item: GoodsReceiptItem, index: number) => ({
        key: `grn-${item.id}-${index}`,
        item_type: item.item_type,
        product_id: item.product_id,
        ingredient_id: item.ingredient_id,
        item_code: item.item_code,
        item_name: item.item_name,
        unit_id: item.unit_id,
        unit_name: item.unit_name,
        batch_id: item.batch_id,
        batch_number: item.batch_number,
        max_quantity: toNumber(item.quantity_accepted),
        quantity: String(toNumber(item.quantity_accepted)),
        unit_price: String(toNumber(item.unit_price)),
        selected: false,
      }))
    setLines(next)
    setError(null)
  }, [receiptQuery.data])

  useEffect(() => {
    if (receiptId) return
    const bill = billQuery.data
    if (!bill?.items) return
    const next: DraftLine[] = bill.items
      .filter((item) => toNumber(item.quantity_billed) > 0)
      .map((item, index) => ({
        key: `bill-${item.item_type}-${item.item_code}-${index}`,
        item_type: item.item_type,
        product_id: item.product_id,
        ingredient_id: item.ingredient_id,
        item_code: item.item_code,
        item_name: item.item_name,
        unit_id: item.unit_id,
        unit_name: item.unit_name,
        batch_id: null,
        batch_number: null,
        max_quantity: toNumber(item.quantity_billed),
        quantity: String(toNumber(item.quantity_billed)),
        unit_price: String(toNumber(item.unit_price)),
        selected: false,
      }))
    setLines(next)
    setError(null)
  }, [billQuery.data, receiptId])

  const selectReceipt = (id: string) => {
    setReceiptId(id)
    if (!id) {
      setLines([])
    }
    const row = receipts.find((item) => item.id === id)
    if (row && !billId) {
      const bill = bills.find((item) => item.purchase_order_id === row.purchase_order_id)
      if (bill) setBillId(bill.id)
    }
  }

  const selectBill = (id: string) => {
    setBillId(id)
    if (receiptId) return
    setLines([])
  }

  const toggleLine = (key: string) => {
    setLines((prev) => prev.map((line) => (line.key === key ? { ...line, selected: !line.selected } : line)))
  }

  const updateLine = (key: string, field: 'quantity' | 'unit_price', value: string) => {
    setLines((prev) => prev.map((line) => (line.key === key ? { ...line, [field]: value } : line)))
  }

  const selectedLines = lines.filter((line) => line.selected && Number(line.quantity) > 0)
  const subtotal = useMemo(
    () => selectedLines.reduce((sum, line) => sum + Number(line.quantity || 0) * Number(line.unit_price || 0), 0),
    [selectedLines],
  )
  const total = subtotal + Number(tax || 0)

  const sourceVendorID = selectedReceipt?.vendor_id ?? selectedBill?.vendor_id ?? null
  const sourceCompanyID = selectedReceipt?.receiver_company_id ?? selectedBill?.buyer_company_id ?? null
  const sourceOutletID = selectedReceipt?.destination_outlet_id ?? selectedBill?.destination_outlet_id ?? outletId

  const saveMutation = useMutation({
    mutationFn: () =>
      purchasingApi.createReturn({
        vendor_id: sourceVendorID,
        buyer_company_id: sourceCompanyID,
        outlet_id: sourceOutletID ?? null,
        goods_receipt_id: receiptId || null,
        vendor_bill_id: billId || null,
        return_reason: reason,
        tax_amount: Number(tax || 0),
        notes: notes.trim() || null,
        items: selectedLines.map((line) => ({
          item_type: line.item_type,
          product_id: line.product_id,
          ingredient_id: line.ingredient_id,
          unit_id: line.unit_id,
          batch_id: line.batch_id,
          batch_number: line.batch_number,
          quantity_returned: Number(line.quantity || 0),
          unit_price: Number(line.unit_price || 0),
          notes: null,
        })),
      }),
    onSuccess: () => onSaved('Nota debit berhasil disimpan sebagai draf dan siap diterbitkan.'),
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan nota debit')),
  })

  const submit = () => {
    setError(null)
    if (!receiptId && !billId) return setError('Pilih penerimaan barang dan/atau faktur pemasok sebagai acuan retur.')
    if (selectedLines.length === 0) return setError('Pilih minimal satu item yang akan diretur.')
    for (const line of selectedLines) {
      const qty = Number(line.quantity || 0)
      if (!Number.isFinite(qty) || qty <= 0) return setError(`Kuantitas retur ${line.item_name} harus lebih dari 0.`)
      if (qty > line.max_quantity) return setError(`Kuantitas retur ${line.item_name} melebihi jumlah yang tersedia (${formatQty(line.max_quantity)}).`)
      if (Number(line.unit_price || 0) < 0) return setError(`Harga satuan ${line.item_name} tidak boleh negatif.`)
    }
    saveMutation.mutate()
  }

  return (
    <Modal
      title="Buat Nota Debit / Retur Pembelian"
      description="Pilih penerimaan barang untuk retur fisik (stok batch dipotong saat diterbitkan) atau faktur pemasok untuk retur finansial kelebihan tagih."
      onClose={onClose}
      width="max-w-6xl"
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            Batal
          </Button>
          <Button variant="primary" disabled={saveMutation.isPending} onClick={submit}>
            <FileText className="h-4 w-4" />
            Simpan Draf Nota Debit
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {error && <Alert tone="error">{error}</Alert>}

        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-4">
          <Field label="Penerimaan Barang (GRN)">
            <SelectInput value={receiptId} onChange={(event) => selectReceipt(event.target.value)} aria-label="Pilih penerimaan barang">
              <option value="">Tanpa penerimaan / retur finansial</option>
              {receipts.map((row) => (
                <option key={row.id} value={row.id}>
                  {row.goods_receipt_number} · {row.vendor_name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Faktur Pemasok">
            <SelectInput value={billId} onChange={(event) => selectBill(event.target.value)} aria-label="Pilih faktur pemasok">
              <option value="">Tanpa faktur</option>
              {bills.map((row) => (
                <option key={row.id} value={row.id}>
                  {row.vendor_bill_number} · {row.vendor_name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Alasan Retur" required>
            <SelectInput value={reason} onChange={(event) => setReason(event.target.value)} aria-label="Alasan retur">
              {RETURN_REASONS.map((value) => (
                <option key={value} value={value}>
                  {labelOf(RETURN_REASON_LABELS, value)}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Pajak Retur (Rp)">
            <TextInput
              type="number"
              min="0"
              step="0.0001"
              value={tax}
              onChange={(event) => setTax(event.target.value)}
              aria-label="Pajak retur"
            />
          </Field>
        </div>

        {selectedReceipt && (
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <Info label="Pemasok" value={selectedReceipt.vendor_name} />
            <Info label="PT Pembeli" value={selectedReceipt.company_name} />
            <Info label="Cabang" value={selectedReceipt.outlet_name} />
            <Info label="Status GRN" value={selectedReceipt.status.replaceAll('_', ' ')} />
          </div>
        )}
        {!selectedReceipt && selectedBill && (
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <Info label="Pemasok" value={selectedBill.vendor_name} />
            <Info label="PT Pembeli" value={selectedBill.company_name} />
            <Info label="Cabang" value={selectedBill.outlet_name} />
            <Info label="Sisa Tagihan" value={formatRupiah(toNumber(selectedBill.total_amount) - toNumber(selectedBill.credited_amount))} />
          </div>
        )}

        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <p className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Pilih Item Retur</p>
            <p className="text-[11px] text-[var(--text-secondary)]">
              {receiptId
                ? 'Retur fisik: batch dan saldo stok akan dipotong saat nota diterbitkan.'
                : billId
                  ? 'Retur finansial: hanya mengurangi nilai utang faktur, tanpa pergerakan stok.'
                  : 'Pilih penerimaan barang atau faktur terlebih dahulu.'}
            </p>
          </div>

          {receiptQuery.isLoading || billQuery.isLoading ? (
            <LoadingBlock label="Memuat item sumber retur..." />
          ) : lines.length === 0 ? (
            <div className="rounded-xl border border-dashed border-[var(--border-card)] bg-[var(--bg-app-alt)] px-4 py-6 text-center text-xs text-[var(--text-secondary)]">
              {receiptId || billId
                ? 'Tidak ada item yang dapat diretur dari dokumen ini.'
                : 'Pilih dokumen acuan untuk menampilkan item dan batch yang dapat diretur.'}
            </div>
          ) : (
            <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
              <table className="w-full min-w-[900px] text-left text-sm">
                <thead>
                  <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                    <th className="px-3 py-2.5">Pilih</th>
                    <th className="px-3 py-2.5">Item</th>
                    <th className="px-3 py-2.5">Batch</th>
                    <th className="px-3 py-2.5 text-right">Maks. Retur</th>
                    <th className="px-3 py-2.5 text-right">Kuantitas</th>
                    <th className="px-3 py-2.5 text-right">Harga Satuan</th>
                    <th className="px-3 py-2.5 text-right">Subtotal</th>
                  </tr>
                </thead>
                <tbody>
                  {lines.map((line) => (
                    <tr key={line.key} className="border-b border-[var(--border-card)] last:border-b-0">
                      <td className="px-3 py-2.5">
                        <input
                          type="checkbox"
                          checked={line.selected}
                          onChange={() => toggleLine(line.key)}
                          aria-label={`Pilih item ${line.item_name}`}
                          className="h-4 w-4 rounded border-[var(--border-card)]"
                        />
                      </td>
                      <td className="px-3 py-2.5">
                        <p className="text-xs font-semibold text-[var(--text-primary)]">{line.item_name}</p>
                        <p className="font-mono text-[10px] text-[var(--text-secondary)]">{line.item_code} · {line.unit_name}</p>
                      </td>
                      <td className="px-3 py-2.5">
                        {line.batch_number ? (
                          <span className="rounded-md bg-[var(--bg-muted)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--text-secondary)]">
                            {line.batch_number}
                          </span>
                        ) : (
                          <span className="text-[11px] text-[var(--text-secondary)]">Finansial</span>
                        )}
                      </td>
                      <td className="px-3 py-2.5 text-right text-xs text-[var(--text-secondary)]">
                        {formatQty(line.max_quantity)} {line.unit_name}
                      </td>
                      <td className="px-3 py-2.5 text-right">
                        <TextInput
                          type="number"
                          min="0"
                          step="0.0001"
                          max={line.max_quantity}
                          value={line.quantity}
                          disabled={!line.selected}
                          onChange={(event) => updateLine(line.key, 'quantity', event.target.value)}
                          className="ml-auto w-24 text-right"
                          aria-label={`Kuantitas retur ${line.item_name}`}
                        />
                      </td>
                      <td className="px-3 py-2.5 text-right">
                        <TextInput
                          type="number"
                          min="0"
                          step="0.0001"
                          value={line.unit_price}
                          disabled={!line.selected}
                          onChange={(event) => updateLine(line.key, 'unit_price', event.target.value)}
                          className="ml-auto w-32 text-right"
                          aria-label={`Harga satuan retur ${line.item_name}`}
                        />
                      </td>
                      <td className="px-3 py-2.5 text-right text-xs font-semibold">
                        {line.selected
                          ? formatRupiah(Number(line.quantity || 0) * Number(line.unit_price || 0))
                          : '-'}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>

        <div className="grid gap-3 md:grid-cols-3">
          <div className="md:col-span-2">
            <Field label="Catatan Retur">
              <TextArea
                rows={3}
                value={notes}
                onChange={(event) => setNotes(event.target.value)}
                placeholder="Contoh: dua vial pecah saat inspeksi dan telah difoto untuk lampiran klaim."
                aria-label="Catatan retur"
              />
            </Field>
          </div>
          <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-3 text-xs">
            <div className="flex items-center justify-between py-1">
              <span className="text-[var(--text-secondary)]">Subtotal retur</span>
              <span className="font-semibold">{formatRupiah(subtotal)}</span>
            </div>
            <div className="flex items-center justify-between py-1">
              <span className="text-[var(--text-secondary)]">Pajak</span>
              <span className="font-semibold">{formatRupiah(Number(tax || 0))}</span>
            </div>
            <div className="mt-2 flex items-center justify-between border-t border-[var(--border-card)] pt-2 text-sm">
              <span className="font-bold">Total Nilai Retur</span>
              <span className="font-bold text-[var(--text-primary)]">{formatRupiah(total)}</span>
            </div>
          </div>
        </div>
      </div>
    </Modal>
  )
}
