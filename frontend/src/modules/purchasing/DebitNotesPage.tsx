import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { BadgeCheck, FileText, Plus, RotateCcw, Search, Send, ShieldAlert, Undo2, XCircle } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { DebouncedDocumentSelect, type DocumentSelectOption } from '../../components/ui/DebouncedDocumentSelect'
import { DebouncedOutletSelect, DebouncedVendorSelect } from '../../components/ui/DebouncedMasterSelect'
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
import { MetaItem, MetaList, Modal, Pagination } from './components'
import { ConfirmActionModal } from './components/ConfirmActionModal'
import { PurchasingToastProvider, usePurchasingToast } from './components/ToastNotification'
import {
  debitNoteStatusLabel,
  debitNoteStatusTone,
  formatDateID,
  formatQty,
  labelOf,
  RETURN_REASON_LABELS,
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
  ReturnableBillOption,
  ReturnableGoodsReceiptOption,
  VendorBillRow,
} from './types'
import { LineageLinkButton } from '../supplychain/LineageLinkButton'
import { JournalEntriesPanel } from '../accounting/JournalEntriesPanel'
import { DocumentActionMenu } from '../documents'

const PAGE_SIZE = 20
const RETURN_REASONS = ['DAMAGED_GOODS', 'WRONG_ITEM', 'OVER_BILLED', 'EXPIRED', 'OTHER']

function returnableReceiptToOption(
  row: ReturnableGoodsReceiptOption,
): DocumentSelectOption<ReturnableGoodsReceiptOption> {
  return {
    id: row.id,
    documentNumber: row.goods_receipt_number,
    documentTypeLabel: 'Penerimaan Barang',
    documentTypeTone: 'success',
    statusLabel: row.status_label,
    statusTone: row.status === 'RETURNED_PARTIAL' ? 'warning' : 'success',
    partyOrRoute: [row.vendor_name, row.outlet_name].filter(Boolean).join(' · '),
    documentDate: row.received_at,
    itemCount: row.item_count,
    totalAmount: row.total_amount,
    subtitleNote: row.purchase_order_number,
    raw: row,
  }
}

function returnableBillToOption(row: ReturnableBillOption): DocumentSelectOption<ReturnableBillOption> {
  return {
    id: row.bill_id,
    documentNumber: row.vendor_bill_number,
    documentTypeLabel: 'Faktur Pemasok',
    documentTypeTone: 'info',
    statusLabel: row.match_status_label,
    statusTone:
      row.match_status === 'MATCHED'
        ? 'success'
        : row.match_status === 'DISCREPANCY'
          ? 'warning'
          : 'neutral',
    partyOrRoute: row.vendor_name,
    documentDate: row.bill_date,
    totalAmount: row.remaining_creditable_amount,
    subtitleNote: `Invoice ${row.vendor_invoice_number || '-'} · PO ${row.purchase_order_number} · Sisa kredit ${formatRupiah(toNumber(row.remaining_creditable_amount))}`,
    raw: row,
  }
}

type DebitNoteAction = 'issue' | 'accept' | 'dispute' | 'reject'

interface DebitNoteConfirmCopy {
  title: string
  description: string
  confirmLabel: string
  withReason?: boolean
  reasonRequired?: boolean
  reasonLabel?: string
  reasonPlaceholder?: string
}

function confirmCopy(action: DebitNoteAction, note: DebitNoteRow): DebitNoteConfirmCopy {
  if (action === 'issue') {
    return {
      title: `Terbitkan ${note.debit_note_number} ke vendor?`,
      description:
        'Penerbitan nota debit akan mengurangi saldo batch dan stok cabang sebesar kuantitas retur secara atomik, lalu dokumen dikirim ke vendor untuk dikonfirmasi. Tindakan ini tidak dapat dibatalkan.',
      confirmLabel: 'Terbitkan Sekarang',
    }
  }
  if (action === 'dispute') {
    return {
      title: `Tandai sengketa ${note.debit_note_number}?`,
      description:
        'Status nota debit berubah menjadi Sengketa. Jurnal pembalik belum dibuat dan sisa tagihan faktur belum dipulihkan sampai Anda mencatat persetujuan atau penolakan vendor. Alasan sengketa wajib diisi.',
      confirmLabel: 'Tandai Sengketa',
      withReason: true,
      reasonRequired: true,
      reasonLabel: 'Alasan Sengketa Vendor',
      reasonPlaceholder: 'Contoh: vendor menyatakan barang retur tidak sesuai bukti atau menolak nilai klaim...',
    }
  }
  if (action === 'reject') {
    return {
      title: `Catat penolakan vendor ${note.debit_note_number}?`,
      description:
        'Status nota debit menjadi Ditolak Vendor. Sistem membuat jurnal pembalik (REVERSAL) atas jurnal penerbitan nota debit, memulihkan saldo utang/PPN/persediaan, dan membuka kembali sisa tagihan faktur. Tindakan ini final dan tidak dapat dibatalkan. Alasan penolakan wajib diisi.',
      confirmLabel: 'Catat Vendor Menolak',
      withReason: true,
      reasonRequired: true,
      reasonLabel: 'Alasan Penolakan Vendor',
      reasonPlaceholder: 'Contoh: vendor menolak retur karena barang sudah sesuai kesepakatan...',
    }
  }
  return {
    title: `Konfirmasi persetujuan vendor ${note.debit_note_number}?`,
    description: note.status === 'DISPUTED'
      ? 'Persetujuan vendor atas nota debit yang disengketakan akan memotong nilai utang pada faktur pemasok terkait sebesar total nilai retur. Pastikan konfirmasi vendor sudah diterima.'
      : 'Persetujuan vendor akan memotong nilai utang pada faktur pemasok terkait sebesar total nilai retur. Pastikan dokumen persetujuan vendor sudah diterima sebelum melanjutkan.',
    confirmLabel: 'Konfirmasi Persetujuan',
  }
}

export function DebitNotesPage() {
  return (
    <PurchasingToastProvider>
      <DebitNotesContent />
    </PurchasingToastProvider>
  )
}

function DebitNotesContent() {
  const { activeOutletId } = useAuth()
  const queryClient = useQueryClient()
  const toast = usePurchasingToast()
  const [searchParams] = useSearchParams()
  const searchParam = searchParams.get('search') ?? ''

  const [vendorId, setVendorId] = useState<number | ''>('')
  const [outletFilter, setOutletFilter] = useState<number | ''>(activeOutletId ?? '')
  const [reason, setReason] = useState('')
  const [status, setStatus] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [searchInput, setSearchInput] = useState(searchParam)
  const [search, setSearch] = useState(searchParam.trim())
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<'asc' | 'desc' | ''>('')
  const [formOpen, setFormOpen] = useState(false)
  const [detail, setDetail] = useState<DebitNoteRow | null>(null)
  const [confirm, setConfirm] = useState<{ action: DebitNoteAction; row: DebitNoteRow } | null>(null)

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setSearch(searchInput.trim())
      setPage(1)
    }, 300)
    return () => window.clearTimeout(timer)
  }, [searchInput])

  useEffect(() => {
    if (searchParam) {
      setSearchInput(searchParam)
      setSearch(searchParam.trim())
      setPage(1)
    }
  }, [searchParam])

  useEffect(() => {
    setOutletFilter(activeOutletId ?? '')
  }, [activeOutletId])

  const filter: DebitNoteFilter = {
    search,
    outlet_id: outletFilter,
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

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['purchasing-returns'] })
    void queryClient.invalidateQueries({ queryKey: ['purchasing-return'] })
    void queryClient.invalidateQueries({ queryKey: ['purchasing-audit'] })
  }

  const actionMutation = useMutation({
    mutationFn: ({ action, row, reason }: { action: DebitNoteAction; row: DebitNoteRow; reason?: string }) => {
      switch (action) {
        case 'issue':
          return purchasingApi.issueReturn(row.id)
        case 'accept':
          return purchasingApi.acceptReturn(row.id)
        case 'dispute':
          return purchasingApi.disputeReturn(row.id, reason ?? '')
        case 'reject':
          return purchasingApi.rejectReturn(row.id, reason ?? '')
      }
    },
    onSuccess: (_res, variables) => {
      const messages: Record<DebitNoteAction, string> = {
        issue: `Nota debit ${variables.row.debit_note_number} berhasil diterbitkan ke vendor dan stok telah disesuaikan.`,
        accept: `Persetujuan vendor untuk nota debit ${variables.row.debit_note_number} berhasil dicatat dan tagihan telah dipotong.`,
        dispute: `Nota debit ${variables.row.debit_note_number} ditandai sengketa. Sisa tagihan faktur belum berubah.`,
        reject: `Penolakan vendor untuk nota debit ${variables.row.debit_note_number} dicatat. Jurnal pembalik dibuat dan sisa tagihan faktur dipulihkan.`,
      }
      toast.success(messages[variables.action])
      setConfirm(null)
      invalidate()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Aksi nota debit gagal')),
  })

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setVendorId('')
    setOutletFilter(activeOutletId ?? '')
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

  const resolvedCopy = confirm ? confirmCopy(confirm.action, confirm.row) : null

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

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <Field label="Pemasok">
              <DebouncedVendorSelect
                valueId={vendorId}
                onChange={(vendor) => {
                  setVendorId(vendor?.id ?? '')
                  setPage(1)
                }}
                placeholder="Semua Pemasok"
                ariaLabel="Filter pemasok nota debit"
                testId="debit-filter-vendor"
              />
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Cabang">
              <DebouncedOutletSelect
                valueId={outletFilter}
                onChange={(outlet) => {
                  setOutletFilter(outlet?.id ?? '')
                  setPage(1)
                }}
                placeholder="Semua Cabang"
                ariaLabel="Filter cabang nota debit"
                testId="debit-filter-outlet"
              />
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
                {['DRAFT', 'ISSUED_TO_VENDOR', 'DISPUTED', 'ACCEPTED_BY_VENDOR', 'REJECTED_BY_VENDOR', 'REFUNDED', 'CANCELLED'].map((value) => (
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
                            <Button variant="primary" disabled={actionMutation.isPending} onClick={() => setConfirm({ action: 'issue', row })}>
                              <Send className="h-3.5 w-3.5" />
                              Terbitkan ke Vendor
                            </Button>
                          </PermissionGuard>
                        )}
                        {(row.status === 'ISSUED_TO_VENDOR' || row.status === 'DISPUTED') && (
                          <PermissionGuard permission="purchasing:return:approve">
                            <Button variant="primary" disabled={actionMutation.isPending} onClick={() => setConfirm({ action: 'accept', row })}>
                              <BadgeCheck className="h-3.5 w-3.5" />
                              {row.status === 'DISPUTED' ? 'Disetujui Vendor' : 'Konfirmasi Persetujuan Vendor'}
                            </Button>
                          </PermissionGuard>
                        )}
                        {row.status === 'ISSUED_TO_VENDOR' && (
                          <PermissionGuard permission="purchasing:return:approve">
                            <Button variant="secondary" disabled={actionMutation.isPending} onClick={() => setConfirm({ action: 'dispute', row })}>
                              <ShieldAlert className="h-3.5 w-3.5" />
                              Tandai Sengketa
                            </Button>
                          </PermissionGuard>
                        )}
                        {(row.status === 'ISSUED_TO_VENDOR' || row.status === 'DISPUTED') && (
                          <PermissionGuard permission="purchasing:return:approve">
                            <Button variant="danger" disabled={actionMutation.isPending} onClick={() => setConfirm({ action: 'reject', row })}>
                              <XCircle className="h-3.5 w-3.5" />
                              Vendor Menolak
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
            toast.success(text)
            invalidate()
          }}
        />
      )}

      {detail && <DebitNoteDetailModal note={detail} onClose={() => setDetail(null)} />}

      {confirm && resolvedCopy && (
        <ConfirmActionModal
          title={resolvedCopy.title}
          description={resolvedCopy.description}
          confirmLabel={resolvedCopy.confirmLabel}
          tone={confirm.action === 'issue' ? 'warning' : confirm.action === 'reject' ? 'danger' : confirm.action === 'dispute' ? 'warning' : 'primary'}
          withReason={resolvedCopy.withReason}
          reasonRequired={resolvedCopy.reasonRequired}
          reasonLabel={resolvedCopy.reasonLabel}
          reasonPlaceholder={resolvedCopy.reasonPlaceholder}
          loading={actionMutation.isPending}
          onCancel={() => setConfirm(null)}
          onConfirm={(actionReason) => actionMutation.mutate({ action: confirm.action, row: confirm.row, reason: actionReason })}
        />
      )}
    </div>
  )
}

function DebitNoteDetailModal({ note, onClose }: { note: DebitNoteRow; onClose: () => void }) {
  const queryClient = useQueryClient()
  const toast = usePurchasingToast()
  const detailQuery = useQuery({ queryKey: ['purchasing-return', note.id], queryFn: () => purchasingApi.getReturn(note.id) })
  const data = detailQuery.data ?? note
  const [confirmAction, setConfirmAction] = useState<DebitNoteAction | null>(null)
  const items = data.items ?? []

  const refreshDetail = () => {
    void queryClient.invalidateQueries({ queryKey: ['purchasing-returns'] })
    void queryClient.invalidateQueries({ queryKey: ['purchasing-return', note.id] })
    void queryClient.invalidateQueries({ queryKey: ['purchasing-audit'] })
    void queryClient.invalidateQueries({ queryKey: ['purchasing-bills'] })
    void queryClient.invalidateQueries({ queryKey: ['accounting-journal-entries'] })
    void queryClient.invalidateQueries({ queryKey: ['inventory-stock'] })
  }

  const issueMutation = useMutation({
    mutationFn: () => purchasingApi.issueReturn(note.id),
    onSuccess: () => {
      toast.success(`Nota debit ${data.debit_note_number} berhasil diterbitkan ke vendor dan stok telah disesuaikan.`)
      setConfirmAction(null)
      refreshDetail()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Gagal menerbitkan nota debit')),
  })

  const acceptMutation = useMutation({
    mutationFn: () => purchasingApi.acceptReturn(note.id),
    onSuccess: () => {
      toast.success(`Persetujuan vendor untuk nota debit ${data.debit_note_number} berhasil dicatat dan tagihan telah dipotong.`)
      setConfirmAction(null)
      refreshDetail()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Gagal mencatat persetujuan vendor')),
  })

  const disputeMutation = useMutation({
    mutationFn: (reason: string) => purchasingApi.disputeReturn(note.id, reason),
    onSuccess: () => {
      toast.success(`Nota debit ${data.debit_note_number} ditandai sengketa. Sisa tagihan faktur belum berubah.`)
      setConfirmAction(null)
      refreshDetail()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Gagal menandai sengketa nota debit')),
  })

  const rejectMutation = useMutation({
    mutationFn: (reason: string) => purchasingApi.rejectReturn(note.id, reason),
    onSuccess: () => {
      toast.success(`Penolakan vendor untuk nota debit ${data.debit_note_number} dicatat. Jurnal pembalik dibuat dan tagihan dipulihkan.`)
      setConfirmAction(null)
      refreshDetail()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Gagal mencatat penolakan vendor')),
  })

  const subtotalReturn = items.reduce((sum, item) => sum + toNumber(item.subtotal_amount), 0)
  const resolvedCopy = confirmAction ? confirmCopy(confirmAction, data) : null

  return (
    <Modal
      title={data.debit_note_number}
      badge={<Badge tone={debitNoteStatusTone(data.status)}>{debitNoteStatusLabel(data.status)}</Badge>}
      description={`${data.vendor_name} · ${data.outlet_name} · ${labelOf(RETURN_REASON_LABELS, data.return_reason)}`}
      onClose={onClose}
      width="max-w-5xl"
      footer={
        <>
          <LineageLinkButton documentType="DEBIT_NOTE" documentId={data.id} />
          <DocumentActionMenu
            docType="DEBIT_NOTE"
            sourceRef={data.id}
            documentNumber={data.debit_note_number}
          />
          <Button variant="secondary" onClick={onClose}>
            Tutup
          </Button>
          {data.status === 'DRAFT' && (
            <PermissionGuard permission="purchasing:return:approve">
              <Button variant="primary" disabled={issueMutation.isPending} onClick={() => setConfirmAction('issue')}>
                <Send className="h-4 w-4" />
                Terbitkan ke Vendor
              </Button>
            </PermissionGuard>
          )}
          {(data.status === 'ISSUED_TO_VENDOR' || data.status === 'DISPUTED') && (
            <PermissionGuard permission="purchasing:return:approve">
              <Button
                variant="primary"
                disabled={acceptMutation.isPending || disputeMutation.isPending || rejectMutation.isPending}
                onClick={() => setConfirmAction('accept')}
              >
                <BadgeCheck className="h-4 w-4" />
                {data.status === 'DISPUTED' ? 'Disetujui Vendor' : 'Konfirmasi Persetujuan Vendor'}
              </Button>
            </PermissionGuard>
          )}
          {data.status === 'ISSUED_TO_VENDOR' && (
            <PermissionGuard permission="purchasing:return:approve">
              <Button
                variant="secondary"
                disabled={acceptMutation.isPending || disputeMutation.isPending || rejectMutation.isPending}
                onClick={() => setConfirmAction('dispute')}
              >
                <ShieldAlert className="h-4 w-4" />
                Tandai Sengketa
              </Button>
            </PermissionGuard>
          )}
          {(data.status === 'ISSUED_TO_VENDOR' || data.status === 'DISPUTED') && (
            <PermissionGuard permission="purchasing:return:approve">
              <Button
                variant="danger"
                disabled={acceptMutation.isPending || disputeMutation.isPending || rejectMutation.isPending}
                onClick={() => setConfirmAction('reject')}
              >
                <XCircle className="h-4 w-4" />
                Vendor Menolak
              </Button>
            </PermissionGuard>
          )}
        </>
      }
    >
      <div className="space-y-4">
        <MetaList>
          <MetaItem label="Pemasok" value={data.vendor_name} />
          <MetaItem label="PT Pembeli" value={data.company_name} />
          <MetaItem label="Cabang" value={data.outlet_name} />
          <MetaItem label="Alasan Retur" value={labelOf(RETURN_REASON_LABELS, data.return_reason)} />
          <MetaItem label="Penerimaan Acuan" value={data.goods_receipt_number ?? 'Tidak terhubung GRN'} />
          <MetaItem label="Faktur Acuan" value={data.vendor_bill_number ?? 'Tidak terhubung faktur'} />
          <MetaItem label="Dibuat Oleh" value={data.created_by_name ?? '-'} />
          <MetaItem label="Jumlah Item" value={`${items.length || data.item_count} baris`} />
        </MetaList>

        <p className="text-xs text-[var(--text-secondary)]">
          <span className="font-semibold text-[var(--text-primary)]">Dibuat pada:</span> {formatDateTime(data.created_at)}
        </p>
        {data.notes && (
          <p className="text-xs leading-relaxed text-[var(--text-secondary)]">
            <span className="font-semibold text-[var(--text-primary)]">Catatan:</span> {data.notes}
          </p>
        )}

        {data.status === 'DISPUTED' && (
          <Alert tone="warning">
            <span className="font-semibold">Vendor mengajukan sengketa</span>
            {data.dispute_at ? ` pada ${formatDateTime(data.dispute_at)}` : ''}.
            {data.dispute_reason ? ` Alasan: ${data.dispute_reason}.` : ''} Jurnal nota debit belum dibalik dan sisa tagihan faktur
            belum dipulihkan. Pilih <strong>Disetujui Vendor</strong> bila vendor akhirnya setuju, atau <strong>Vendor Menolak</strong> untuk
            membalik jurnal dan memulihkan stok serta tagihan.
          </Alert>
        )}
        {data.status === 'REJECTED_BY_VENDOR' && (
          <Alert tone="warning">
            <span className="font-semibold">Vendor menolak nota debit</span>
            {data.rejected_at ? ` pada ${formatDateTime(data.rejected_at)}` : ''}.
            {data.rejection_reason ? ` Alasan: ${data.rejection_reason}.` : ''} Jurnal pembalik (REVERSAL) otomatis telah dibuat dan sisa
            tagihan faktur kembali terbuka. Untuk barang yang ditolak QC saat penerimaan, selesaikan klaim melalui akun 2100/utang usaha
            sesuai kesepakatan pemasok. Untuk retur stok aktif, lakukan pemeriksaan fisik agar stok dan saldo persediaan kembali sesuai.
          </Alert>
        )}

        {detailQuery.isLoading ? (
          <LoadingBlock label="Memuat item retur..." />
        ) : (
          <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
            <table className="w-full min-w-[720px] text-left text-sm">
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
                {items.map((item: DebitNoteItem) => (
                  <tr key={item.id} className="border-b border-[var(--border-card)] last:border-b-0">
                    <td className="px-3 py-2.5">
                      <p className="text-xs font-semibold text-[var(--text-primary)]">{item.item_name}</p>
                      <p className="font-mono text-[10px] text-[var(--text-secondary)]">
                        {item.item_code} · {item.unit_name}
                      </p>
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
                {items.length === 0 && (
                  <tr>
                    <td colSpan={5} className="px-3 py-6 text-center text-xs text-[var(--text-secondary)]">
                      Belum ada item pada nota debit ini.
                    </td>
                  </tr>
                )}
              </tbody>
              {items.length > 0 && (
                <tfoot className="text-xs">
                  <tr className="border-t border-[var(--border-card)]">
                    <td colSpan={4} className="px-3 py-1.5 text-right text-[var(--text-secondary)]">
                      Subtotal Retur
                    </td>
                    <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">{formatRupiah(subtotalReturn)}</td>
                  </tr>
                  <tr>
                    <td colSpan={4} className="px-3 py-1.5 text-right text-[var(--text-secondary)]">
                      Pajak Retur
                    </td>
                    <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">
                      {formatRupiah(toNumber(data.tax_amount))}
                    </td>
                  </tr>
                  <tr className="border-t border-[var(--border-card)] bg-[var(--bg-muted)]/40">
                    <td colSpan={4} className="px-3 py-2.5 text-right text-sm font-bold text-[var(--text-primary)]">
                      Total Nilai Retur
                    </td>
                    <td className="px-3 py-2.5 text-right text-sm font-bold text-[var(--text-primary)]">
                      {formatRupiah(toNumber(data.total_amount))}
                    </td>
                  </tr>
                </tfoot>
              )}
            </table>
          </div>
        )}
        <PermissionGuard permission="accounting:journal:read">
          <JournalEntriesPanel documentType="DEBIT_NOTE" documentId={data.id} />
        </PermissionGuard>
      </div>

      {confirmAction && resolvedCopy && (
        <ConfirmActionModal
          title={resolvedCopy.title}
          description={resolvedCopy.description}
          confirmLabel={resolvedCopy.confirmLabel}
          tone={
            confirmAction === 'issue'
              ? 'warning'
              : confirmAction === 'reject'
                ? 'danger'
                : confirmAction === 'dispute'
                  ? 'warning'
                  : 'primary'
          }
          withReason={resolvedCopy.withReason}
          reasonRequired={resolvedCopy.reasonRequired}
          reasonLabel={resolvedCopy.reasonLabel}
          reasonPlaceholder={resolvedCopy.reasonPlaceholder}
          loading={issueMutation.isPending || acceptMutation.isPending || disputeMutation.isPending || rejectMutation.isPending}
          onCancel={() => setConfirmAction(null)}
          onConfirm={(actionReason) => {
            switch (confirmAction) {
              case 'issue':
                issueMutation.mutate()
                break
              case 'accept':
                acceptMutation.mutate()
                break
              case 'dispute':
                disputeMutation.mutate(actionReason)
                break
              case 'reject':
                rejectMutation.mutate(actionReason)
                break
            }
          }}
        />
      )}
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
  const [selectedReceiptOption, setSelectedReceiptOption] =
    useState<DocumentSelectOption<ReturnableGoodsReceiptOption> | null>(null)
  const [billId, setBillId] = useState('')
  const [selectedBillOption, setSelectedBillOption] = useState<DocumentSelectOption<ReturnableBillOption> | null>(null)
  const [reason, setReason] = useState('DAMAGED_GOODS')
  const [tax, setTax] = useState('0')
  const [notes, setNotes] = useState('')
  const [lines, setLines] = useState<DraftLine[]>([])
  const [error, setError] = useState<string | null>(null)

  const fetchReceipts = async (query: string) => {
    const rows = await purchasingApi.returnableReceipts(outletId, query, 15)
    return rows.map(returnableReceiptToOption)
  }

  const selectedReceiptVendorID = selectedReceiptOption?.raw?.vendor_id ?? null
  const fetchBills = async (query: string) => {
    const rows = await purchasingApi.searchBillsForReturn({
      q: query,
      vendor_id: selectedReceiptVendorID,
      goods_receipt_id: receiptId || null,
      limit: 15,
    })
    return rows.map(returnableBillToOption)
  }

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

  const selectedReceipt: GoodsReceiptRow | undefined =
    receiptQuery.data ?? (selectedReceiptOption ? (selectedReceiptOption.raw as unknown as GoodsReceiptRow) : undefined)
  const selectedBill: VendorBillRow | undefined = billQuery.data

  useEffect(() => {
    const detail = receiptQuery.data
    if (!detail) return
    const next: DraftLine[] = (detail.items ?? [])
      .filter((item: GoodsReceiptItem) => item.batch_id && toNumber(item.quantity_accepted) > 0)
      .map((item: GoodsReceiptItem, index: number) => {
        const accepted = toNumber(item.quantity_accepted)
        const available =
          item.available_batch_quantity !== undefined && item.available_batch_quantity !== null
            ? toNumber(item.available_batch_quantity)
            : accepted
        const maxQuantity = Math.max(0, Math.min(accepted, available))
        return {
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
          max_quantity: maxQuantity,
          quantity: String(maxQuantity),
          unit_price: String(toNumber(item.unit_price)),
          selected: false,
        }
      })
      .filter((line) => line.max_quantity > 0)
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

  const selectReceipt = (option: DocumentSelectOption<ReturnableGoodsReceiptOption> | null) => {
    setSelectedReceiptOption(option)
    const id = option?.id ?? ''
    setReceiptId(id)
    if (!id) {
      setLines([])
    }
    const row = option?.raw
    if (!row) return
    void (async () => {
      try {
        const candidates = await purchasingApi.searchBillsForReturn({
          q: '',
          vendor_id: row.vendor_id,
          goods_receipt_id: row.id,
          limit: 15,
        })
        const match = row.vendor_bill_id
          ? candidates.find((item) => item.bill_id === row.vendor_bill_id)
          : candidates[0]
        if (match) {
          setSelectedBillOption(returnableBillToOption(match))
          setBillId(match.bill_id)
        } else if (row.vendor_bill_id) {
          setBillId(row.vendor_bill_id)
        }
      } catch {
        if (row.vendor_bill_id) setBillId(row.vendor_bill_id)
      }
    })()
  }

  const selectBillOption = (option: DocumentSelectOption<ReturnableBillOption> | null) => {
    setSelectedBillOption(option)
    setBillId(option?.id ?? '')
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
        {error && (
          <p className="rounded-lg bg-rose-500/10 px-3 py-2 text-xs font-semibold leading-relaxed text-rose-700 dark:text-rose-300">
            {error}
          </p>
        )}

        <div className="grid grid-cols-1 items-start gap-3 md:grid-cols-2">
          <div className="min-w-0">
            <Field label="Penerimaan Barang (GRN)">
              <DebouncedDocumentSelect
                value={selectedReceiptOption}
                onChange={selectReceipt}
                fetcher={fetchReceipts}
                queryKeyPrefix={['purchasing-return-receipts', outletId]}
                placeholder="Cari nomor GRN, PO, pemasok, atau cabang..."
                ariaLabel="Cari penerimaan barang yang dapat diretur"
                emptyTitle="Penerimaan barang tidak ditemukan"
                emptyDescription="Hanya GRN terposting dengan stok batch tersisa yang dapat diretur."
              />
            </Field>
          </div>
          <div className="min-w-0">
            <Field label="Faktur Pemasok">
              <DebouncedDocumentSelect
                value={selectedBillOption}
                onChange={selectBillOption}
                fetcher={fetchBills}
                queryKeyPrefix={['purchasing-return-bills', selectedReceiptVendorID, receiptId]}
                placeholder="Cari nomor faktur, invoice vendor, PO, atau pemasok..."
                ariaLabel="Cari faktur pemasok yang dapat dikreditkan"
                emptyTitle="Faktur pemasok tidak ditemukan"
                emptyDescription="Hanya faktur belum lunas penuh dengan sisa nilai kredit yang dapat dipilih."
                testId="debit-note-bill-select"
              />
            </Field>
          </div>
          <div className="min-w-0">
            <Field label="Alasan Retur" required>
              <SelectInput value={reason} onChange={(event) => setReason(event.target.value)} aria-label="Alasan retur">
                {RETURN_REASONS.map((value) => (
                  <option key={value} value={value}>
                    {labelOf(RETURN_REASON_LABELS, value)}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="min-w-0">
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
        </div>

        {selectedReceipt && (
          <MetaList>
            <MetaItem label="Pemasok" value={selectedReceipt.vendor_name} />
            <MetaItem label="PT Pembeli" value={selectedReceipt.company_name} />
            <MetaItem label="Cabang" value={selectedReceipt.outlet_name} />
            <MetaItem label="Status Penerimaan" value={STATUS_LABELS[selectedReceipt.status] ?? selectedReceipt.status} />
          </MetaList>
        )}
        {!selectedReceipt && selectedBill && (
          <MetaList>
            <MetaItem label="Pemasok" value={selectedBill.vendor_name} />
            <MetaItem label="PT Pembeli" value={selectedBill.company_name} />
            <MetaItem label="Cabang" value={selectedBill.outlet_name} />
            <MetaItem
              label="Sisa Tagihan"
              value={formatRupiah(toNumber(selectedBill.total_amount) - toNumber(selectedBill.credited_amount))}
            />
          </MetaList>
        )}

        <div className="space-y-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Pilih Item Retur</p>
            <p className="text-[11px] text-[var(--text-secondary)]">
              {receiptId
                ? 'Retur fisik: batch dan saldo stok akan dipotong saat nota diterbitkan.'
                : billId
                  ? 'Retur finansial: hanya mengurangi nilai utang faktur, tanpa pergerakan stok.'
                  : 'Pilih penerimaan barang atau faktur terlebih dahulu.'}
            </p>
          </div>

          {receiptQuery.isLoading || billQuery.isFetching ? (
            <LoadingBlock label="Memuat item sumber retur..." />
          ) : lines.length === 0 ? (
            <div className="rounded-xl border border-dashed border-[var(--border-card)] px-4 py-6 text-center text-xs text-[var(--text-secondary)]">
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
                        <p className="font-mono text-[10px] text-[var(--text-secondary)]">
                          {line.item_code} · {line.unit_name}
                        </p>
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
                        {line.selected ? formatRupiah(Number(line.quantity || 0) * Number(line.unit_price || 0)) : '-'}
                      </td>
                    </tr>
                  ))}
                </tbody>
                <tfoot className="text-xs">
                  <tr className="border-t border-[var(--border-card)]">
                    <td colSpan={6} className="px-3 py-1.5 text-right text-[var(--text-secondary)]">
                      Subtotal Retur
                    </td>
                    <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">{formatRupiah(subtotal)}</td>
                  </tr>
                  <tr>
                    <td colSpan={6} className="px-3 py-1.5 text-right text-[var(--text-secondary)]">
                      Pajak Retur
                    </td>
                    <td className="px-3 py-1.5 text-right font-semibold text-[var(--text-primary)]">{formatRupiah(Number(tax || 0))}</td>
                  </tr>
                  <tr className="border-t border-[var(--border-card)] bg-[var(--bg-muted)]/40">
                    <td colSpan={6} className="px-3 py-2.5 text-right text-sm font-bold text-[var(--text-primary)]">
                      Total Nilai Retur
                    </td>
                    <td className="px-3 py-2.5 text-right text-sm font-bold text-[var(--text-primary)]">{formatRupiah(total)}</td>
                  </tr>
                </tfoot>
              </table>
            </div>
          )}
        </div>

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
    </Modal>
  )
}

const STATUS_LABELS: Record<string, string> = {
  DRAFT: 'Draf',
  RECEIVED: 'Diterima',
  INSPECTED: 'Diperiksa',
  RETURNED_PARTIAL: 'Retur Sebagian',
  CANCELLED: 'Dibatalkan',
}
