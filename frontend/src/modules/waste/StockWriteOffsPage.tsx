import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CheckCircle2, FileText, PackageX, Plus, Search, ShieldCheck, Trash2, XCircle } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { useAuth } from '../../contexts/auth-context'
import { formatDate, formatNumber } from '../catalog/format'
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
import { MetaItem, MetaList, Modal, Pagination } from '../purchasing/components'
import { ConfirmActionModal } from '../purchasing/components/ConfirmActionModal'
import { usePurchasingToast } from '../purchasing/components/ToastNotification'
import { LineageLinkButton } from '../supplychain/LineageLinkButton'
import { JournalEntriesPanel } from '../accounting/JournalEntriesPanel'
import { DocumentActionMenu } from '../documents'
import { fileUrl } from '../hr/utils/fileUrl'
import { wasteApi } from './api'
import {
  formatDateTimeID,
  formatKg,
  formatQty,
  formatRupiah,
  ITEM_TYPE_LABELS,
  labelOf,
  toNumber,
  WRITE_OFF_REASON_LABELS,
  WRITE_OFF_STATUS_LABELS,
  writeOffStatusTone,
} from './format'
import type {
  BatchOption,
  StockWriteOffItem,
  StockWriteOffItemInput,
  StockWriteOffRow,
  StockWriteOffSummary,
  WasteOptions,
  WasteType,
} from './types'

const PAGE_SIZE = 20

type ActionKind = 'submit' | 'approve' | 'reject' | 'cancel'

interface PendingAction {
  kind: ActionKind
  row: StockWriteOffRow
}

const ACTION_COPY: Record<ActionKind, { title: string; description: string; confirm: string; tone: 'primary' | 'danger' | 'warning' }> = {
  submit: {
    title: 'Ajukan Pemusnahan Stok',
    description: 'Stok batch yang dipilih akan dikunci (Real ATP berkurang) sampai dokumen disetujui atau ditolak.',
    confirm: 'Ajukan Persetujuan',
    tone: 'warning',
  },
  approve: {
    title: 'Setujui Pemusnahan Stok',
    description: 'Stok fisik akan dipotong, nilai HPP dihapus, mutasi WASTE dicatat, dan timbulan otomatis masuk ke Buku TPS Limbah.',
    confirm: 'Setujui Pemusnahan',
    tone: 'primary',
  },
  reject: {
    title: 'Tolak Pemusnahan Stok',
    description: 'Kunci stok akan dilepas kembali dan dokumen ditandai ditolak. Alasan penolakan wajib diisi.',
    confirm: 'Tolak Pengajuan',
    tone: 'danger',
  },
  cancel: {
    title: 'Batalkan Draf Pemusnahan',
    description: 'Draf pemusnahan akan dibatalkan dan tidak dapat diajukan kembali.',
    confirm: 'Batalkan Draf',
    tone: 'danger',
  },
}

function emptySummary(): StockWriteOffSummary {
  return {
    total_documents: 0,
    submitted_count: 0,
    approved_count: 0,
    total_cost_of_goods_sold_loss: 0,
    total_estimated_weight_kilogram: 0,
    total_quantity: 0,
  }
}

export function StockWriteOffsPage() {
  const { activeOutletId } = useAuth()
  const toast = usePurchasingToast()
  const queryClient = useQueryClient()
  const [searchParams] = useSearchParams()
  // Deep links from stock opname, delivery POD and QC receipts land here with
  // the generated write-off number so the document is immediately visible.
  const linkedSearch = searchParams.get('search') ?? ''

  const [outletId, setOutletId] = useState<number | ''>(() => activeOutletId ?? '')
  const [status, setStatus] = useState('')
  const [reason, setReason] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [searchInput, setSearchInput] = useState(linkedSearch)
  const [search, setSearch] = useState(linkedSearch)
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<SortDirection | ''>('')
  const [createOpen, setCreateOpen] = useState(false)
  const [editRow, setEditRow] = useState<StockWriteOffRow | null>(null)
  const [detailId, setDetailId] = useState<string | null>(null)
  const [pendingAction, setPendingAction] = useState<PendingAction | null>(null)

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
    status,
    write_off_reason: reason,
    date_from: dateFrom,
    date_to: dateTo,
    search,
    page,
    limit: PAGE_SIZE,
    sort_by: sortBy,
    sort_dir: sortDir,
  }

  const listQuery = useQuery({
    queryKey: ['waste-write-offs', filter],
    queryFn: () => wasteApi.listWriteOffs(filter),
  })

  const detailQuery = useQuery({
    queryKey: ['waste-write-off', detailId],
    queryFn: () => wasteApi.getWriteOff(detailId as string),
    enabled: detailId !== null,
  })

  const rows = listQuery.data?.items ?? []
  const summary = listQuery.data?.summary ?? emptySummary()
  const total = listQuery.data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['waste-write-offs'] })
    if (detailId) void queryClient.invalidateQueries({ queryKey: ['waste-write-off', detailId] })
    void queryClient.invalidateQueries({ queryKey: ['waste-clinical-logs'] })
  }

  const actionMutation = useMutation({
    mutationFn: async ({ kind, row, reason: actionReason }: PendingAction & { reason: string }) => {
      switch (kind) {
        case 'submit':
          return wasteApi.submitWriteOff(row.id)
        case 'approve':
          return wasteApi.approveWriteOff(row.id)
        case 'reject':
          return wasteApi.rejectWriteOff(row.id, actionReason)
        case 'cancel':
          return wasteApi.cancelWriteOff(row.id)
      }
    },
    onSuccess: (_res, variables) => {
      const messages: Record<ActionKind, string> = {
        submit: `Pemusnahan ${variables.row.write_off_number} diajukan dan stok berhasil dikunci.`,
        approve: `Pemusnahan ${variables.row.write_off_number} disetujui dan timbulan TPS tercatat.`,
        reject: `Pemusnahan ${variables.row.write_off_number} ditolak dan kunci stok dilepas.`,
        cancel: `Draf ${variables.row.write_off_number} dibatalkan.`,
      }
      toast.success(messages[variables.kind])
      setPendingAction(null)
      invalidate()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Gagal memproses pemusnahan stok')),
  })

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setOutletId(activeOutletId ?? '')
    setStatus('')
    setReason('')
    setDateFrom('')
    setDateTo('')
    setSearchInput('')
    setSearch('')
    setSortBy('')
    setSortDir('')
    setPage(1)
  }

  const detail = detailQuery.data ?? null

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Limbah Medis & Pemusnahan"
        title="Pemusnahan Stok (Write-Off)"
        description="Musnahkan batch kedaluwarsa atau rusak dengan penguncian Real ATP, pemotongan stok FIFO, dan penelusuran alur dokumen sampai manifest B3."
        actions={
          <PermissionGuard permission="waste:write_off:create">
            <Button variant="primary" onClick={() => setCreateOpen(true)} data-testid="create-write-off">
              <Plus className="h-3.5 w-3.5" />
              Buat Pemusnahan
            </Button>
          </PermissionGuard>
        }
      />

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard
          label="Total Dokumen"
          value={formatNumber(summary.total_documents)}
          subtext="Sesuai cabang & filter aktif"
          tone="primary"
        />
        <StatCard
          label="Menunggu Persetujuan"
          value={formatNumber(summary.submitted_count)}
          subtext={summary.submitted_count > 0 ? 'Stok sedang dikunci' : 'Tidak ada antrean'}
          tone={summary.submitted_count > 0 ? 'warning' : 'success'}
        />
        <StatCard
          label="Disetujui"
          value={formatNumber(summary.approved_count)}
          subtext={`${formatKg(summary.total_estimated_weight_kilogram)} timbulan`}
          tone="success"
        />
        <StatCard
          label="Total Kerugian Persediaan"
          value={formatRupiah(summary.total_cost_of_goods_sold_loss)}
          subtext={`${formatQty(summary.total_quantity)} unit dimusnahkan`}
          tone="danger"
        />
      </div>

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <Field label="Cabang">
              <SelectInput
                aria-label="Filter cabang pemusnahan"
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
            <Field label="Status">
              <SelectInput
                aria-label="Filter status pemusnahan"
                value={status}
                onChange={(event) => {
                  setStatus(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua status</option>
                {Object.entries(WRITE_OFF_STATUS_LABELS).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-3">
            <Field label="Alasan Pemusnahan">
              <SelectInput
                aria-label="Filter alasan pemusnahan"
                value={reason}
                onChange={(event) => {
                  setReason(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua alasan</option>
                {Object.entries(WRITE_OFF_REASON_LABELS).map(([value, label]) => (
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
                aria-label="Filter pemusnahan dari tanggal"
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
                aria-label="Filter pemusnahan sampai tanggal"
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
                  placeholder="Nomor pemusnahan, nama item, kode item, atau catatan..."
                  className="pl-10"
                  aria-label="Cari pemusnahan stok"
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

      {listQuery.isError && <Alert tone="error">{extractErrorMessage(listQuery.error, 'Gagal memuat pemusnahan stok')}</Alert>}

      {listQuery.isLoading ? (
        <LoadingBlock label="Memuat pemusnahan stok..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={PackageX}
          title="Belum ada pemusnahan stok"
          description="Buat dokumen pemusnahan untuk batch kedaluwarsa, rusak, atau terkontaminasi. Setelah disetujui, timbulan otomatis masuk ke Buku TPS Limbah."
          action={
            <PermissionGuard permission="waste:write_off:create">
              <Button variant="primary" onClick={() => setCreateOpen(true)}>
                <Plus className="h-3.5 w-3.5" />
                Buat Pemusnahan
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
                  <SortableHeader column="write_off_number" label="Nomor Pemusnahan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="outlet_name" label="Cabang" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="write_off_reason" label="Alasan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="status" label="Status" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="total_cost_of_goods_sold_loss" label="Kerugian" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="total_estimated_weight_kilogram" label="Berat Limbah" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="created_at" label="Dibuat" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                    <td className="px-3 py-3">
                      <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.write_off_number}</p>
                      <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">
                        {row.item_count} baris · {formatQty(row.total_quantity)} unit
                      </p>
                      <div className="mt-1 flex flex-wrap gap-1">
                        <Badge tone={row.deducts_inventory ? 'neutral' : 'info'}>
                          {row.deducts_inventory ? row.source_type_label : 'Non-Stok (Tolak QC)'}
                        </Badge>
                        {row.source_document_number && (
                          <span className="font-mono text-[10px] text-[var(--text-secondary)]">{row.source_document_number}</span>
                        )}
                      </div>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.outlet_name}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      <span className="font-semibold text-[var(--text-primary)]">{row.reason_label}</span>
                      <span className="mt-0.5 block max-w-[220px] truncate text-[11px]">{row.reason_notes}</span>
                    </td>
                    <td className="px-3 py-3">
                      <Badge tone={writeOffStatusTone(row.status)}>{row.status_label}</Badge>
                    </td>
                    <td className="px-3 py-3 text-right text-xs font-semibold">{formatRupiah(row.total_cost_of_goods_sold_loss)}</td>
                    <td className="px-3 py-3 text-right text-xs">{formatKg(row.total_estimated_weight_kilogram)}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDate(row.created_at)}</td>
                    <td className="px-3 py-3">
                      <div className="flex justify-end">
                        <Button variant="secondary" onClick={() => setDetailId(row.id)}>
                          Detail
                        </Button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <Pagination page={page} totalPages={totalPages} totalItems={total} onChange={setPage} />
        </div>
      )}

      {(createOpen || editRow) && optionsQuery.data && (
        <WriteOffFormModal
          options={optionsQuery.data}
          defaultOutletId={outletId === '' ? (activeOutletId ?? 0) : outletId}
          editing={editRow}
          onClose={() => {
            setCreateOpen(false)
            setEditRow(null)
          }}
          onSaved={(message) => {
            setCreateOpen(false)
            setEditRow(null)
            toast.success(message)
            invalidate()
          }}
          onError={(message) => toast.error(message)}
        />
      )}

      {detailId && (
        <WriteOffDetailModal
          row={detail}
          loading={detailQuery.isLoading}
          onClose={() => setDetailId(null)}
          onAction={(kind, row) => setPendingAction({ kind, row })}
          onEdit={(row) => {
            setDetailId(null)
            setEditRow(row)
          }}
        />
      )}

      {pendingAction && (
        <ConfirmActionModal
          title={ACTION_COPY[pendingAction.kind].title}
          description={`${pendingAction.row.write_off_number} · ${ACTION_COPY[pendingAction.kind].description}`}
          confirmLabel={ACTION_COPY[pendingAction.kind].confirm}
          tone={ACTION_COPY[pendingAction.kind].tone}
          withReason={pendingAction.kind === 'reject'}
          reasonRequired={pendingAction.kind === 'reject'}
          reasonLabel="Alasan Penolakan"
          reasonPlaceholder="Tuliskan alasan penolakan pemusnahan stok..."
          loading={actionMutation.isPending}
          onCancel={() => setPendingAction(null)}
          onConfirm={(actionReason) => actionMutation.mutate({ ...pendingAction, reason: actionReason })}
        />
      )}
    </div>
  )
}

function WriteOffDetailModal({
  row,
  loading,
  onClose,
  onAction,
  onEdit,
}: {
  row: StockWriteOffRow | null
  loading: boolean
  onClose: () => void
  onAction: (kind: ActionKind, row: StockWriteOffRow) => void
  onEdit: (row: StockWriteOffRow) => void
}) {
  if (loading || !row) {
    return (
      <Modal title="Detail Pemusnahan Stok" onClose={onClose}>
        <LoadingBlock label="Memuat detail pemusnahan..." />
      </Modal>
    )
  }

  return (
    <Modal
      title={row.write_off_number}
      description={`${row.outlet_name} · ${row.reason_label}`}
      badge={<Badge tone={writeOffStatusTone(row.status)}>{row.status_label}</Badge>}
      onClose={onClose}
      width="max-w-5xl"
      footer={
        <div className="flex flex-wrap justify-end gap-2">
          <LineageLinkButton documentType="STOCK_WRITE_OFF" documentId={row.id} />
          <DocumentActionMenu
            docType="STOCK_WRITE_OFF"
            sourceRef={row.id}
            documentNumber={row.write_off_number}
          />
          {row.status === 'DRAFT' && (
            <>
              <PermissionGuard permission="waste:write_off:create">
                <Button variant="secondary" onClick={() => onEdit(row)}>
                  Ubah Draf
                </Button>
                <Button variant="primary" onClick={() => onAction('submit', row)}>
                  <ShieldCheck className="h-4 w-4" />
                  Ajukan Persetujuan
                </Button>
                <Button variant="ghost" onClick={() => onAction('cancel', row)}>
                  Batalkan
                </Button>
              </PermissionGuard>
            </>
          )}
          {row.status === 'SUBMITTED' && (
            <PermissionGuard permission="waste:write_off:approve">
              <Button variant="primary" onClick={() => onAction('approve', row)}>
                <CheckCircle2 className="h-4 w-4" />
                Setujui Pemusnahan
              </Button>
              <Button variant="danger" onClick={() => onAction('reject', row)}>
                <XCircle className="h-4 w-4" />
                Tolak
              </Button>
            </PermissionGuard>
          )}
        </div>
      }
    >
      <div className="space-y-4">
        <MetaList>
          <MetaItem label="Cabang" value={row.outlet_name} />
          <MetaItem label="Alasan" value={row.reason_label} />
          <MetaItem label="Pemohon" value={row.requested_by_name || '-'} />
          <MetaItem label="Diajukan" value={row.submitted_at ? formatDateTimeID(row.submitted_at) : '-'} />
          <MetaItem label="Penyetuju" value={row.approved_by_name || '-'} />
          <MetaItem label="Disetujui" value={row.approved_at ? formatDateTimeID(row.approved_at) : '-'} />
          <MetaItem label="Total Kerugian" value={formatRupiah(row.total_cost_of_goods_sold_loss)} />
          <MetaItem label="Berat Limbah" value={formatKg(row.total_estimated_weight_kilogram)} />
          <MetaItem label="Sumber Dokumen" value={row.source_document_number ? `${row.source_type_label} · ${row.source_document_number}` : row.source_type_label} />
          <MetaItem
            label="Skema Penyelesaian"
            value={row.settlement_scheme_label || (row.deducts_inventory ? 'Pemotongan Stok' : 'Tanpa Pemotongan Stok')}
          />
        </MetaList>

        <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-4 py-3">
          <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Catatan Alasan</p>
          <p className="mt-1 text-xs text-[var(--text-primary)]">{row.reason_notes || '-'}</p>
          {row.rejection_reason && (
            <p className="mt-2 text-xs font-semibold text-rose-500">Alasan penolakan: {row.rejection_reason}</p>
          )}
        </div>

        {!row.deducts_inventory && (
          <Alert tone="info">
            Pemusnahan ini berasal dari penolakan QC saat penerimaan barang (GRN). Barang tidak pernah masuk persediaan
            aktif sehingga tidak memotong stok dan tidak menerbitkan jurnal beban (0 jurnal WRITE_OFF_APPROVE). Nilai
            kerugian bersifat informasi untuk penyelesaian klaim dengan pemasok melalui Nota Debit.{' '}
            <Link
              to={row.source_document_number ? `/purchasing/returns?search=${encodeURIComponent(row.source_document_number)}` : '/purchasing/returns'}
              className="font-semibold underline"
            >
              Buka Nota Debit terkait
            </Link>
          </Alert>
        )}

        {row.evidence_photo_url && (
          <div className="rounded-xl border border-[var(--border-card)] p-4">
            <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Foto Bukti</p>
            <img
              src={fileUrl(row.evidence_photo_url)}
              alt="Foto bukti pemusnahan"
              className="mt-2 h-28 w-28 rounded-xl border border-[var(--border-card)] object-cover"
            />
            <a
              href={fileUrl(row.evidence_photo_url)}
              target="_blank"
              rel="noreferrer"
              className="mt-1 inline-block text-xs font-semibold text-[var(--accent-primary)] underline"
            >
              Lihat foto bukti pemusnahan
            </a>
          </div>
        )}

        <section>
          <h3 className="mb-2 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">
            Batch yang Dimusnahkan ({row.items?.length ?? 0} baris)
          </h3>
          <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
            <table className="w-full min-w-[820px] text-left text-xs">
              <thead className="bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                <tr>
                  <th className="px-3 py-2">Item</th>
                  <th className="px-3 py-2">Batch</th>
                  <th className="px-3 py-2">Jenis Limbah B3</th>
                  <th className="px-3 py-2 text-right">Kuantitas</th>
                  <th className="px-3 py-2 text-right">HPP Satuan</th>
                  <th className="px-3 py-2 text-right">Kerugian</th>
                  <th className="px-3 py-2 text-right">Berat</th>
                  <th className="px-3 py-2">Kunci Stok</th>
                </tr>
              </thead>
              <tbody>
                {(row.items ?? []).map((item) => (
                  <tr key={item.id} className="border-t border-[var(--border-card)] align-top">
                    <td className="px-3 py-2">
                      <span className="font-semibold text-[var(--text-primary)]">{item.item_name}</span>
                      <span className="mt-0.5 block font-mono text-[10px] text-[var(--text-secondary)]">
                        {item.item_code} · {labelOf(ITEM_TYPE_LABELS, item.item_type)}
                      </span>
                    </td>
                    <td className="px-3 py-2">
                      <span className="font-mono text-[11px] text-[var(--text-primary)]">{item.batch_number || 'Non-Stok'}</span>
                      <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">
                        {item.expiry_date ? `ED ${formatDate(item.expiry_date)}` : 'Tanpa batch'}
                      </span>
                    </td>
                    <td className="px-3 py-2 text-[11px] text-[var(--text-secondary)]">
                      {item.waste_type_name || item.waste_type_code}
                    </td>
                    <td className="px-3 py-2 text-right font-semibold">
                      {formatQty(item.quantity_written_off)} {item.unit_code}
                    </td>
                    <td className="px-3 py-2 text-right">{formatRupiah(item.unit_cost_of_goods_sold)}</td>
                    <td className="px-3 py-2 text-right font-semibold">{formatRupiah(item.total_cost_of_goods_sold_loss)}</td>
                    <td className="px-3 py-2 text-right">{formatKg(item.estimated_weight_kilogram)}</td>
                    <td className="px-3 py-2">
                      {item.stock_reservation_id ? <Badge tone="warning">Terkunci</Badge> : <Badge tone="neutral">Tidak</Badge>}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>

        <PermissionGuard permission="accounting:journal:read">
          <JournalEntriesPanel documentType="STOCK_WRITE_OFF" documentId={row.id} />
        </PermissionGuard>
      </div>
    </Modal>
  )
}

interface DraftLine {
  batch_id: string
  batch_number: string
  item_type: string
  item_code: string
  item_name: string
  unit_code: string
  unit_name: string
  expiry_date: string | null
  available_quantity: number
  reserved_quantity: number
  unit_cost: number
  quantity: string
  weight: string
  waste_type_id: number | null
}

function toDraftLine(option: BatchOption): DraftLine {
  return {
    batch_id: option.batch_id,
    batch_number: option.batch_number,
    item_type: option.item_type,
    item_code: option.item_code,
    item_name: option.item_name,
    unit_code: option.unit_code,
    unit_name: option.unit_name,
    expiry_date: option.expiry_date,
    available_quantity: toNumber(option.available_quantity),
    reserved_quantity: toNumber(option.reserved_quantity),
    unit_cost: toNumber(option.unit_cost_of_goods_sold),
    quantity: '',
    weight: '',
    waste_type_id: null,
  }
}

function itemToDraftLine(item: StockWriteOffItem): DraftLine {
  return {
    batch_id: item.batch_id ?? '',
    batch_number: item.batch_number,
    item_type: item.item_type,
    item_code: item.item_code,
    item_name: item.item_name,
    unit_code: item.unit_code,
    unit_name: item.unit_name,
    expiry_date: item.expiry_date,
    available_quantity: toNumber(item.quantity_written_off),
    reserved_quantity: 0,
    unit_cost: toNumber(item.unit_cost_of_goods_sold),
    quantity: String(toNumber(item.quantity_written_off)),
    weight: String(toNumber(item.estimated_weight_kilogram)),
    waste_type_id: item.waste_type_id,
  }
}

function WriteOffFormModal({
  options,
  defaultOutletId,
  editing,
  onClose,
  onSaved,
  onError,
}: {
  options: WasteOptions
  defaultOutletId: number
  editing: StockWriteOffRow | null
  onClose: () => void
  onSaved: (message: string) => void
  onError: (message: string) => void
}) {
  const [outletId, setOutletId] = useState<number>(editing?.outlet_id ?? defaultOutletId)
  const [reason, setReason] = useState(editing?.write_off_reason ?? 'EXPIRED')
  const [notes, setNotes] = useState(editing?.reason_notes ?? '')
  const [lines, setLines] = useState<DraftLine[]>(() => (editing?.items ?? []).map(itemToDraftLine))
  const [batchQuery, setBatchQuery] = useState('')
  const [debouncedBatchQuery, setDebouncedBatchQuery] = useState('')
  const [localError, setLocalError] = useState<string | null>(null)

  useEffect(() => {
    const timer = window.setTimeout(() => setDebouncedBatchQuery(batchQuery.trim()), 300)
    return () => window.clearTimeout(timer)
  }, [batchQuery])

  const batchQueryResult = useQuery({
    queryKey: ['waste-batch-search', outletId, debouncedBatchQuery],
    queryFn: () => wasteApi.searchBatches(outletId, debouncedBatchQuery, 15),
    enabled: outletId > 0,
    staleTime: 10_000,
  })

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (!outletId) throw new Error('Cabang pemusnahan wajib dipilih.')
      if (notes.trim() === '') throw new Error('Catatan alasan pemusnahan wajib diisi.')
      if (lines.length === 0) throw new Error('Pilih minimal satu batch untuk dimusnahkan.')
      const items: StockWriteOffItemInput[] = lines.map((line) => {
        const quantity = Number(line.quantity)
        const weight = Number(line.weight)
        if (!line.batch_id) throw new Error('Batch pada salah satu baris belum dipilih.')
        if (!Number.isFinite(quantity) || quantity <= 0) {
          throw new Error(`Kuantitas ${line.item_name} harus lebih dari nol.`)
        }
        if (!Number.isFinite(weight) || weight < 0) {
          throw new Error(`Perkiraan berat ${line.item_name} tidak boleh negatif.`)
        }
        return {
          item_type: line.item_type,
          product_id: null,
          ingredient_id: null,
          unit_id: 0,
          batch_id: line.batch_id,
          waste_type_id: line.waste_type_id,
          quantity_written_off: quantity,
          estimated_weight_kilogram: weight,
          notes: null,
        }
      })
      const payload = {
        outlet_id: outletId,
        write_off_reason: reason,
        reason_notes: notes.trim(),
        evidence_photo_url: null,
        items,
      }
      if (editing) {
        await wasteApi.updateWriteOff(editing.id, payload)
        return `Draf ${editing.write_off_number} berhasil diperbarui.`
      }
      const created = await wasteApi.createWriteOff(payload)
      return created?.id ? 'Draf pemusnahan stok berhasil dibuat.' : 'Draf pemusnahan stok berhasil dibuat.'
    },
    onSuccess: (message) => onSaved(message),
    onError: (err) => {
      const message = extractErrorMessage(err, 'Gagal menyimpan pemusnahan stok')
      setLocalError(message)
      onError(message)
    },
  })

  const addBatch = (batch: BatchOption) => {
    setLines((prev) => {
      if (prev.some((line) => line.batch_id === batch.batch_id)) return prev
      return [...prev, toDraftLine(batch)]
    })
    setBatchQuery('')
  }

  const updateLine = (batchID: string, patch: Partial<DraftLine>) => {
    setLines((prev) => prev.map((line) => (line.batch_id === batchID ? { ...line, ...patch } : line)))
  }

  const totals = useMemo(() => {
    return lines.reduce(
      (acc, line) => {
        const qty = Number(line.quantity) || 0
        const weight = Number(line.weight) || 0
        return { loss: acc.loss + qty * line.unit_cost, weight: acc.weight + weight }
      },
      { loss: 0, weight: 0 },
    )
  }, [lines])

  return (
    <Modal
      title={editing ? `Ubah Draf ${editing.write_off_number}` : 'Buat Pemusnahan Stok'}
      description="Pilih batch yang akan dimusnahkan. Real ATP dan nilai HPP ditampilkan agar keputusan pemusnahan dapat dipertanggungjawabkan."
      onClose={onClose}
      width="max-w-5xl"
      footer={
        <div className="flex flex-wrap items-center justify-end gap-2">
          <span className="mr-auto text-xs text-[var(--text-secondary)]">
            Estimasi kerugian <strong className="text-[var(--text-primary)]">{formatRupiah(totals.loss)}</strong> ·{' '}
            {formatKg(totals.weight)}
          </span>
          <Button variant="secondary" onClick={onClose} disabled={saveMutation.isPending}>
            Batal
          </Button>
          <Button variant="primary" onClick={() => saveMutation.mutate()} disabled={saveMutation.isPending}>
            {saveMutation.isPending ? 'Menyimpan...' : editing ? 'Simpan Perubahan' : 'Simpan Draf'}
          </Button>
        </div>
      }
    >
      <div className="space-y-4">
        {localError && <Alert tone="error">{localError}</Alert>}
        <div className="grid gap-3 md:grid-cols-2">
          <Field label="Cabang" required>
            <SelectInput
              aria-label="Cabang pemusnahan"
              value={outletId}
              disabled={Boolean(editing)}
              onChange={(event) => {
                setOutletId(Number(event.target.value))
                setLines([])
              }}
            >
              <option value={0}>Pilih cabang</option>
              {options.outlets.map((outlet) => (
                <option key={outlet.id} value={outlet.id}>
                  {outlet.name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Alasan Pemusnahan" required>
            <SelectInput aria-label="Alasan pemusnahan" value={reason} onChange={(event) => setReason(event.target.value)}>
              {Object.entries(WRITE_OFF_REASON_LABELS).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </SelectInput>
          </Field>
        </div>
        <Field label="Catatan Alasan" required hint="Jelaskan kondisi batch, nomor berita acara, atau dasar pemusnahan.">
          <TextArea
            rows={2}
            aria-label="Catatan alasan pemusnahan"
            value={notes}
            onChange={(event) => setNotes(event.target.value)}
            placeholder="Contoh: Batch kedaluwarsa ditemukan saat inspeksi rak dan telah diverifikasi apoteker."
          />
        </Field>

        <section>
          <div className="mb-2 flex items-end justify-between gap-3">
            <h3 className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Pilih Batch</h3>
            <span className="text-[11px] text-[var(--text-secondary)]">Cari nomor batch atau nama item</span>
          </div>
          <div className="relative">
            <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
            <TextInput
              className="pl-10"
              value={batchQuery}
              disabled={!outletId}
              onChange={(event) => setBatchQuery(event.target.value)}
              placeholder={outletId ? 'Cari batch yang akan dimusnahkan...' : 'Pilih cabang terlebih dahulu'}
              aria-label="Cari batch yang akan dimusnahkan"
            />
          </div>
          {outletId > 0 && debouncedBatchQuery !== '' && (
            <div className="mt-2 max-h-64 overflow-y-auto rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)]">
              {batchQueryResult.isLoading ? (
                <p className="px-3 py-3 text-xs text-[var(--text-secondary)]">Mencari batch...</p>
              ) : (batchQueryResult.data ?? []).length === 0 ? (
                <p className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                  Tidak ada batch tersedia. Pastikan saldo stok cabang mencukupi.
                </p>
              ) : (
                (batchQueryResult.data ?? []).map((batch) => {
                  const added = lines.some((line) => line.batch_id === batch.batch_id)
                  return (
                    <button
                      key={batch.batch_id}
                      type="button"
                      disabled={added}
                      onClick={() => addBatch(batch)}
                      className="flex w-full items-start justify-between gap-3 border-b border-[var(--border-card)] px-3 py-2.5 text-left last:border-b-0 hover:bg-[var(--bg-muted)]/50 disabled:opacity-50"
                    >
                      <div className="min-w-0">
                        <p className="text-xs font-semibold text-[var(--text-primary)]">{batch.item_name}</p>
                        <p className="mt-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
                          {batch.batch_number} · {batch.item_code}
                        </p>
                        <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">
                          ED {formatDate(batch.expiry_date)} · Real ATP {formatQty(batch.available_quantity)} {batch.unit_code}
                          {toNumber(batch.reserved_quantity) > 0 ? ` · Terkunci ${formatQty(batch.reserved_quantity)}` : ''}
                        </p>
                      </div>
                      <div className="text-right">
                        <p className="text-[11px] font-semibold text-[var(--text-primary)]">
                          HPP {formatRupiah(batch.unit_cost_of_goods_sold)}
                        </p>
                        <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">{added ? 'Sudah dipilih' : 'Klik untuk pilih'}</p>
                      </div>
                    </button>
                  )
                })
              )}
            </div>
          )}
        </section>

        {lines.length === 0 ? (
          <div className="rounded-xl border border-dashed border-[var(--border-card)] px-4 py-6 text-center text-xs text-[var(--text-secondary)]">
            Belum ada batch dipilih. Cari dan pilih batch di atas untuk mulai menyusun pemusnahan.
          </div>
        ) : (
          <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
            <table className="w-full min-w-[900px] text-left text-xs">
              <thead className="bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                <tr>
                  <th className="px-3 py-2">Item & Batch</th>
                  <th className="px-3 py-2 text-right">Real ATP</th>
                  <th className="px-3 py-2">Kuantitas</th>
                  <th className="px-3 py-2">Berat (kg)</th>
                  <th className="px-3 py-2">Jenis Limbah B3</th>
                  <th className="px-3 py-2 text-right">Kerugian</th>
                  <th className="px-3 py-2" />
                </tr>
              </thead>
              <tbody>
                {lines.map((line) => {
                  const loss = (Number(line.quantity) || 0) * line.unit_cost
                  return (
                    <tr key={line.batch_id} className="border-t border-[var(--border-card)] align-top">
                      <td className="px-3 py-2">
                        <p className="font-semibold text-[var(--text-primary)]">{line.item_name}</p>
                        <p className="mt-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
                          {line.batch_number} · ED {formatDate(line.expiry_date)}
                        </p>
                      </td>
                      <td className="px-3 py-2 text-right">
                        <p className="font-semibold">{formatQty(line.available_quantity)} {line.unit_code}</p>
                        <p className="text-[10px] text-[var(--text-secondary)]">HPP {formatRupiah(line.unit_cost)}</p>
                      </td>
                      <td className="px-3 py-2">
                        <TextInput
                          type="number"
                          min={0}
                          step="0.0001"
                          value={line.quantity}
                          aria-label={`Kuantitas ${line.item_name}`}
                          onChange={(event) => updateLine(line.batch_id, { quantity: event.target.value })}
                          className="w-28"
                        />
                      </td>
                      <td className="px-3 py-2">
                        <TextInput
                          type="number"
                          min={0}
                          step="0.0001"
                          value={line.weight}
                          aria-label={`Berat ${line.item_name}`}
                          onChange={(event) => updateLine(line.batch_id, { weight: event.target.value })}
                          className="w-24"
                        />
                      </td>
                      <td className="px-3 py-2">
                        <SelectInput
                          value={line.waste_type_id ?? ''}
                          aria-label={`Jenis limbah ${line.item_name}`}
                          onChange={(event) =>
                            updateLine(line.batch_id, {
                              waste_type_id: event.target.value === '' ? null : Number(event.target.value),
                            })
                          }
                          className="min-w-[190px]"
                        >
                          <option value="">Otomatis sesuai jenis item</option>
                          {options.waste_types.map((wasteType: WasteType) => (
                            <option key={wasteType.id} value={wasteType.id}>
                              {wasteType.code} · {wasteType.name}
                            </option>
                          ))}
                        </SelectInput>
                      </td>
                      <td className="px-3 py-2 text-right font-semibold">{formatRupiah(loss)}</td>
                      <td className="px-3 py-2 text-right">
                        <Button
                          variant="ghost"
                          aria-label={`Hapus ${line.item_name}`}
                          onClick={() => setLines((prev) => prev.filter((item) => item.batch_id !== line.batch_id))}
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </Button>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}

        <div className="flex items-start gap-2 rounded-xl border border-sky-500/30 bg-sky-500/10 px-3 py-2.5 text-[11px] text-sky-700 dark:text-sky-300">
          <FileText className="mt-0.5 h-4 w-4 shrink-0" />
          <p>
            Setelah diajukan, stok batch akan dikunci sehingga tidak dapat dipakai transaksi lain. Penyetujuan akan memotong stok
            dan otomatis membuat catatan timbulan di Buku TPS Limbah.
          </p>
        </div>
      </div>
    </Modal>
  )
}
