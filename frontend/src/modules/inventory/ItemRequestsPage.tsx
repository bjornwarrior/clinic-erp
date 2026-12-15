import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ClipboardList, Plus, Search, Send, ShieldCheck, Trash2 } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { apiClient, extractErrorMessage, type ApiEnvelope } from '../../api/client'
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
  TextInput,
} from '../catalog/ui'
import { formatDate, formatDateTime, formatNumber } from '../catalog/format'
import { humanize } from '../inventory/format'
import {
  FULFILLMENT_CHANNEL_LABEL,
  ITEM_REQUEST_PURPOSE_LABEL,
  ITEM_REQUEST_URGENCY_LABEL,
  fulfillmentChannelLabel,
  itemRequestStatusLabel,
  itemRequestStatusTone,
} from '../inventory/format'
import { inventoryApi } from '../inventory/api'
import { DebouncedItemSelect } from '../inventory/ItemPicker'
import { nextSortState, SortableHeader } from '../inventory/SortableHeader'
import { deviceApi } from '../master/device/api'
import { DEVICE_TYPE_OPTIONS, deviceTypeLabel } from '../master/device/labels'
import type { ItemRequestFilter, ItemRequestOptions, ItemRequestRow, ItemRequestSummary, SearchItem } from '../inventory/types'
import { MetaItem, MetaList, Modal, Pagination } from '../purchasing/components'
import { todayISO } from '../purchasing/format'
import { ConfirmActionModal } from '../purchasing/components/ConfirmActionModal'
import { PurchasingToastProvider, usePurchasingToast } from '../purchasing/components/ToastNotification'

const PAGE_SIZE = 20

interface DraftDeviceSpec {
  device_type: string
  device_name: string
  device_brand: string
  device_model: string
  reference_device_id: number | null
}

interface DraftLine {
  key: number
  kind: 'item' | 'device'
  item: SearchItem | null
  device: DraftDeviceSpec
  quantity: string
  notes: string
}

const emptyDeviceSpec = (): DraftDeviceSpec => ({
  device_type: 'MEDICAL',
  device_name: '',
  device_brand: '',
  device_model: '',
  reference_device_id: null,
})

const newDraftLine = (kind: 'item' | 'device'): DraftLine => ({
  key: draftSeq++,
  kind,
  item: null,
  device: emptyDeviceSpec(),
  quantity: kind === 'device' ? '1' : '',
  notes: '',
})

let draftSeq = 1

export function ItemRequestsPage() {
  return (
    <PurchasingToastProvider>
      <ItemRequestsContent />
    </PurchasingToastProvider>
  )
}

function ItemRequestsContent() {
  const { activeOutletId } = useAuth()
  const queryClient = useQueryClient()
  const toast = usePurchasingToast()

  const [outletId, setOutletId] = useState<number | ''>('')
  const [departmentId, setDepartmentId] = useState<number | ''>('')
  const [urgency, setUrgency] = useState('')
  const [status, setStatus] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [searchInput, setSearchInput] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<'asc' | 'desc' | ''>('')
  const [createOpen, setCreateOpen] = useState(false)
  const [detailId, setDetailId] = useState<string | null>(null)
  const [confirmAction, setConfirmAction] = useState<{ row: ItemRequestRow; kind: 'reject' | 'cancel' | 'forward' } | null>(null)

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setSearch(searchInput.trim())
      setPage(1)
    }, 300)
    return () => window.clearTimeout(timer)
  }, [searchInput])

  const optionsQuery = useQuery({ queryKey: ['item-request-options'], queryFn: inventoryApi.itemRequestOptions })
  const options = optionsQuery.data

  const filter: ItemRequestFilter = {
    search,
    outlet_id: outletId !== '' ? outletId : activeOutletId ?? '',
    department_id: departmentId,
    urgency,
    status,
    date_from: dateFrom,
    date_to: dateTo,
    sort_by: sortBy || undefined,
    sort_dir: sortDir || undefined,
    page,
    limit: PAGE_SIZE,
  }

  const listQuery = useQuery({ queryKey: ['item-requests', filter], queryFn: () => inventoryApi.listItemRequests(filter) })
  const rows = listQuery.data?.data ?? []
  const summary = listQuery.data?.meta?.summary as unknown as ItemRequestSummary | undefined
  const totalPages = listQuery.data?.meta?.total_pages ?? 1
  const currentPage = Math.min(page, Math.max(1, totalPages))

  const detailQuery = useQuery({
    queryKey: ['item-request', detailId],
    queryFn: () => inventoryApi.getItemRequest(detailId as string),
    enabled: Boolean(detailId),
  })
  const detail = detailQuery.data ?? null

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['item-requests'] })
    void queryClient.invalidateQueries({ queryKey: ['item-request'] })
    void queryClient.invalidateQueries({ queryKey: ['item-request-triage'] })
  }

  const simpleAction = useMutation({
    mutationFn: ({ row, action }: { row: ItemRequestRow; action: 'submit' | 'validate' | 'approve' }) => {
      if (action === 'submit') return inventoryApi.submitItemRequest(row.id)
      if (action === 'validate') return inventoryApi.validateItemRequest(row.id)
      return inventoryApi.approveItemRequest(row.id)
    },
    onSuccess: (_res, variables) => {
      const labels = { submit: 'diajukan', validate: 'divalidasi', approve: 'disetujui' }
      toast.success(`Permintaan barang berhasil ${labels[variables.action]}.`)
      setDetailId(null)
      invalidate()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Gagal memproses permintaan barang')),
  })

  const reasonAction = useMutation({
    mutationFn: ({ row, kind, reason }: { row: ItemRequestRow; kind: 'reject' | 'cancel' | 'forward'; reason: string }) => {
      if (kind === 'reject') return inventoryApi.rejectItemRequest(row.id, reason)
      if (kind === 'cancel') return inventoryApi.cancelItemRequest(row.id, reason)
      return inventoryApi.forwardItemRequest(row.id, reason)
    },
    onSuccess: (_res, variables) => {
      const labels = { reject: 'ditolak', cancel: 'dibatalkan', forward: 'diteruskan ke Purchasing' }
      toast.success(`Permintaan barang berhasil ${labels[variables.kind]}.`)
      setConfirmAction(null)
      setDetailId(null)
      invalidate()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Gagal memproses permintaan barang')),
  })

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setOutletId('')
    setDepartmentId('')
    setUrgency('')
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
        eyebrow="Persediaan"
        title="Permintaan Barang Cabang"
        description="Ajukan kebutuhan barang dari cabang, validasi manajer, setujui Head Office, lalu proses pemenuhan melalui transfer stok atau pembelian."
        actions={
          <PermissionGuard permission="inventory:item_request:create">
            <Button variant="primary" onClick={() => setCreateOpen(true)}>
              <Plus className="h-4 w-4" />
              Buat Permintaan
            </Button>
          </PermissionGuard>
        }
      />

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard label="Menunggu Validasi" value={formatNumber(summary?.pending_validation ?? 0)} subtext="Belum divalidasi manajer" tone="warning" />
        <StatCard label="Siap Diproses" value={formatNumber(summary?.ready_to_process ?? 0)} subtext="Sudah disetujui HO" tone="info" />
        <StatCard label="Dipenuhi Sebagian" value={formatNumber(summary?.partially_fulfilled ?? 0)} subtext="Perlu tindak lanjut" tone="primary" />
        <StatCard label="Selesai Bulan Ini" value={formatNumber(summary?.fulfilled_this_month ?? 0)} subtext="Seluruh item terpenuhi" tone="success" />
      </div>

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <Field label="Cabang Peminta">
              <SelectInput
                value={outletId}
                aria-label="Filter cabang peminta"
                onChange={(event) => { setOutletId(event.target.value === '' ? '' : Number(event.target.value)); setPage(1) }}
              >
                <option value="">Cabang aktif</option>
                {(options?.outlets ?? []).map((outlet) => (
                  <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Departemen">
              <SelectInput
                value={departmentId}
                aria-label="Filter departemen peminta"
                onChange={(event) => { setDepartmentId(event.target.value === '' ? '' : Number(event.target.value)); setPage(1) }}
              >
                <option value="">Semua departemen</option>
                {(options?.departments ?? []).map((department) => (
                  <option key={department.id} value={department.id}>{department.name}</option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Urgensi">
              <SelectInput value={urgency} aria-label="Filter urgensi" onChange={(event) => { setUrgency(event.target.value); setPage(1) }}>
                <option value="">Semua urgensi</option>
                {Object.keys(ITEM_REQUEST_URGENCY_LABEL).map((value) => (
                  <option key={value} value={value}>{ITEM_REQUEST_URGENCY_LABEL[value]}</option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Status">
              <SelectInput value={status} aria-label="Filter status permintaan" onChange={(event) => { setStatus(event.target.value); setPage(1) }}>
                <option value="">Semua status</option>
                {['DRAFT', 'SUBMITTED', 'VALIDATED_BY_MANAGER', 'APPROVED', 'PARTIALLY_FULFILLED', 'FULFILLED', 'REJECTED', 'CANCELLED'].map((value) => (
                  <option key={value} value={value}>{itemRequestStatusLabel(value)}</option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Dari Tanggal">
              <TextInput type="date" value={dateFrom} aria-label="Dari tanggal" onChange={(event) => { setDateFrom(event.target.value); setPage(1) }} />
            </Field>
          </div>
          <div className="lg:col-span-1">
            <Field label="Sampai">
              <TextInput type="date" value={dateTo} aria-label="Sampai tanggal" onChange={(event) => { setDateTo(event.target.value); setPage(1) }} />
            </Field>
          </div>
          <div className="lg:col-span-3">
            <Field label="Cari">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                <TextInput
                  value={searchInput}
                  onChange={(event) => setSearchInput(event.target.value)}
                  placeholder="Nomor permintaan / item..."
                  className="pl-10"
                  aria-label="Cari permintaan barang"
                />
              </div>
            </Field>
          </div>
          <div className="flex justify-end md:col-span-2 lg:col-span-12">
            <Button variant="ghost" onClick={resetFilter}>Reset Filter</Button>
          </div>
        </div>
      </div>

      {listQuery.isError && <Alert tone="error">{extractErrorMessage(listQuery.error, 'Gagal memuat permintaan barang')}</Alert>}

      {listQuery.isLoading ? (
        <LoadingBlock label="Memuat permintaan barang..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={ClipboardList}
          title="Belum ada permintaan barang"
          description="Buat permintaan barang untuk kebutuhan operasional cabang Anda."
          action={
            <PermissionGuard permission="inventory:item_request:create">
              <Button variant="primary" onClick={() => setCreateOpen(true)}>
                <Plus className="h-3.5 w-3.5" />
                Buat Permintaan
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
                  <SortableHeader column="item_request_number" label="Nomor Permintaan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="requesting_outlet_name" label="Cabang / Departemen" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="urgency" label="Urgensi" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="needed_by_date" label="Perlu Tiba" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="status" label="Status" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="item_count" label="Item" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="created_at" label="Diajukan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                    <td className="px-3 py-3">
                      <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.item_request_number}</p>
                      <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{row.requested_by_name ?? 'Staf'}</p>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      {row.requesting_outlet_name}
                      <span className="mt-0.5 block text-[10px]">{row.department_name}</span>
                    </td>
                    <td className="px-3 py-3">
                      <Badge tone={row.urgency === 'EMERGENCY' ? 'danger' : row.urgency === 'URGENT' ? 'warning' : 'neutral'}>
                        {ITEM_REQUEST_URGENCY_LABEL[row.urgency] ?? humanize(row.urgency)}
                      </Badge>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDate(row.needed_by_date)}</td>
                    <td className="px-3 py-3">
                      <Badge tone={itemRequestStatusTone(row.status)}>{itemRequestStatusLabel(row.status)}</Badge>
                    </td>
                    <td className="px-3 py-3 text-right text-xs">{formatNumber(row.item_count)}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDateTime(row.created_at)}</td>
                    <td className="px-3 py-3">
                      <div className="flex flex-wrap items-center justify-end gap-1.5">
                        <Button variant="secondary" onClick={() => setDetailId(row.id)}>Detail</Button>
                        {row.status === 'DRAFT' && (
                          <PermissionGuard permission="inventory:item_request:create">
                            <Button variant="primary" disabled={simpleAction.isPending} onClick={() => simpleAction.mutate({ row, action: 'submit' })}>
                              <Send className="h-3.5 w-3.5" />
                              Ajukan
                            </Button>
                          </PermissionGuard>
                        )}
                        {row.status === 'SUBMITTED' && (
                          <PermissionGuard permission="inventory:item_request:validate">
                            <Button variant="primary" disabled={simpleAction.isPending} onClick={() => simpleAction.mutate({ row, action: 'validate' })}>
                              <ShieldCheck className="h-3.5 w-3.5" />
                              Validasi
                            </Button>
                          </PermissionGuard>
                        )}
                        {row.status === 'VALIDATED_BY_MANAGER' && (
                          <PermissionGuard permission="inventory:item_request:approve">
                            <Button variant="primary" disabled={simpleAction.isPending} onClick={() => simpleAction.mutate({ row, action: 'approve' })}>
                              <ShieldCheck className="h-3.5 w-3.5" />
                              Setujui
                            </Button>
                          </PermissionGuard>
                        )}
                        {(row.status === 'DRAFT' || row.status === 'SUBMITTED') && (
                          <PermissionGuard permission="inventory:item_request:create">
                            <Button variant="ghost" onClick={() => setConfirmAction({ row, kind: 'cancel' })}>
                              <Trash2 className="h-3.5 w-3.5" />
                              Batalkan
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
          <Pagination page={currentPage} totalPages={totalPages} totalItems={listQuery.data?.meta?.total_items ?? rows.length} onChange={setPage} />
        </div>
      )}

      {createOpen && options && (
        <CreateItemRequestModal
          options={options}
          defaultOutletId={activeOutletId ?? options.outlets[0]?.id ?? null}
          onClose={() => setCreateOpen(false)}
          onCreated={() => {
            setCreateOpen(false)
            invalidate()
            toast.success('Permintaan barang berhasil dibuat sebagai draf.')
          }}
          onError={(message) => toast.error(message)}
        />
      )}

      {detailId && (
        <ItemRequestDetailModal
          row={detail}
          loading={detailQuery.isLoading}
          onClose={() => setDetailId(null)}
          onSimpleAction={(row, action) => simpleAction.mutate({ row, action })}
          onReasonAction={(row, kind) => setConfirmAction({ row, kind })}
          busy={simpleAction.isPending}
        />
      )}

      {confirmAction && (
        <ConfirmActionModal
          title={confirmAction.kind === 'reject' ? 'Tolak Permintaan Barang' : confirmAction.kind === 'cancel' ? 'Batalkan Permintaan Barang' : 'Teruskan ke Purchasing'}
          description={
            confirmAction.kind === 'reject'
              ? `Permintaan ${confirmAction.row.item_request_number} akan ditolak dan tidak dapat diproses kembali.`
              : confirmAction.kind === 'cancel'
                ? `Permintaan ${confirmAction.row.item_request_number} akan dibatalkan.`
                : `Permintaan ${confirmAction.row.item_request_number} akan diteruskan ke tim Purchasing untuk diproses menjadi permintaan pembelian.`
          }
          confirmLabel={confirmAction.kind === 'reject' ? 'Tolak Permintaan' : confirmAction.kind === 'cancel' ? 'Batalkan' : 'Teruskan'}
          tone={confirmAction.kind === 'reject' ? 'danger' : 'primary'}
          withReason
          reasonRequired={confirmAction.kind === 'reject'}
          reasonLabel={confirmAction.kind === 'forward' ? 'Catatan untuk Purchasing' : 'Alasan / Catatan'}
          loading={reasonAction.isPending}
          onCancel={() => setConfirmAction(null)}
          onConfirm={(reason) => reasonAction.mutate({ row: confirmAction.row, kind: confirmAction.kind, reason })}
        />
      )}
    </div>
  )
}

// --- Detail modal -----------------------------------------------------------

function ItemRequestDetailModal({
  row,
  loading,
  onClose,
  onSimpleAction,
  onReasonAction,
  busy,
}: {
  row: ItemRequestRow | null
  loading: boolean
  onClose: () => void
  onSimpleAction: (row: ItemRequestRow, action: 'submit' | 'validate' | 'approve') => void
  onReasonAction: (row: ItemRequestRow, kind: 'reject' | 'cancel' | 'forward') => void
  busy: boolean
}) {
  if (loading || !row) {
    return (
      <Modal title="Detail Permintaan Barang" onClose={onClose}>
        <LoadingBlock label="Memuat detail permintaan..." />
      </Modal>
    )
  }

  return (
    <Modal
      title={row.item_request_number}
      description={`${row.requesting_outlet_name} · ${row.department_name}`}
      badge={<Badge tone={itemRequestStatusTone(row.status)}>{itemRequestStatusLabel(row.status)}</Badge>}
      onClose={onClose}
      width="max-w-5xl"
      footer={
        <div className="flex flex-wrap justify-end gap-2">
          {row.status === 'DRAFT' && (
            <PermissionGuard permission="inventory:item_request:create">
              <Button variant="primary" disabled={busy} onClick={() => onSimpleAction(row, 'submit')}>Ajukan</Button>
            </PermissionGuard>
          )}
          {row.status === 'SUBMITTED' && (
            <PermissionGuard permission="inventory:item_request:validate">
              <Button variant="primary" disabled={busy} onClick={() => onSimpleAction(row, 'validate')}>Validasi Manajer</Button>
            </PermissionGuard>
          )}
          {row.status === 'VALIDATED_BY_MANAGER' && (
            <PermissionGuard permission="inventory:item_request:approve">
              <Button variant="primary" disabled={busy} onClick={() => onSimpleAction(row, 'approve')}>Setujui HO</Button>
            </PermissionGuard>
          )}
          {(row.status === 'SUBMITTED' || row.status === 'VALIDATED_BY_MANAGER') && (
            <PermissionGuard permission="inventory:item_request:approve">
              <Button variant="secondary" onClick={() => onReasonAction(row, 'reject')}>Tolak</Button>
            </PermissionGuard>
          )}
          {row.status === 'APPROVED' && (
            <PermissionGuard permission="inventory:item_request:forward">
              <Button variant="secondary" onClick={() => onReasonAction(row, 'forward')}>Teruskan ke Purchasing</Button>
            </PermissionGuard>
          )}
          {(row.status === 'DRAFT' || row.status === 'SUBMITTED') && (
            <PermissionGuard permission="inventory:item_request:create">
              <Button variant="ghost" onClick={() => onReasonAction(row, 'cancel')}>Batalkan</Button>
            </PermissionGuard>
          )}
        </div>
      }
    >
      <div className="space-y-4">
        <MetaList>
          <MetaItem label="Tujuan" value={ITEM_REQUEST_PURPOSE_LABEL[row.purpose] ?? humanize(row.purpose)} />
          <MetaItem label="Urgensi" value={ITEM_REQUEST_URGENCY_LABEL[row.urgency] ?? humanize(row.urgency)} />
          <MetaItem label="Perlu Tiba" value={formatDate(row.needed_by_date)} />
          <MetaItem label="Diajukan Oleh" value={row.requested_by_name ?? '-'} />
          <MetaItem label="Divalidasi Oleh" value={row.validated_by_manager_name ?? '-'} />
          <MetaItem label="Disetujui Oleh" value={row.approved_by_head_office_name ?? '-'} />
          <MetaItem label="Diajukan Pada" value={formatDateTime(row.created_at)} />
          <MetaItem label="Diteruskan ke Purchasing" value={formatDateTime(row.forwarded_to_purchasing_at)} />
        </MetaList>

        {row.rejection_reason && (
          <Alert tone="error">Alasan penolakan: {row.rejection_reason}</Alert>
        )}
        {row.forward_notes && (
          <Alert tone="info">Catatan Purchasing: {row.forward_notes}</Alert>
        )}
        {row.notes && <p className="text-xs text-[var(--text-secondary)]">Catatan pemohon: {row.notes}</p>}

        <section>
          <h3 className="mb-2 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Rincian Item</h3>
          <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
            <table className="w-full min-w-[720px] text-left text-xs">
              <thead className="bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                <tr>
                  <th className="px-3 py-2">Item</th>
                  <th className="px-3 py-2 text-right">Diminta</th>
                  <th className="px-3 py-2 text-right">Transfer</th>
                  <th className="px-3 py-2 text-right">Pembelian</th>
                  <th className="px-3 py-2 text-right">Sisa</th>
                  <th className="px-3 py-2 text-right">Real ATP Pusat</th>
                </tr>
              </thead>
              <tbody>
                {(row.items ?? []).map((item) => (
                  <tr key={item.id} className="border-t border-[var(--border-card)]">
                    <td className="px-3 py-2">
                      <span className="font-semibold text-[var(--text-primary)]">{item.item_name}</span>
                      <span className="mt-0.5 block font-mono text-[10px] text-[var(--text-secondary)]">{item.item_code}</span>
                      {item.item_type === 'DEVICE' && (
                        <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">
                          {[item.device_type ? deviceTypeLabel(item.device_type) : null, item.device_brand, item.device_model]
                            .filter(Boolean)
                            .join(' · ') || 'Perangkat'}
                        </span>
                      )}
                    </td>
                    <td className="px-3 py-2 text-right">{formatNumber(item.quantity_requested)} {item.unit_code}</td>
                    <td className="px-3 py-2 text-right">{formatNumber(item.quantity_transferred)}</td>
                    <td className="px-3 py-2 text-right">{formatNumber(item.quantity_purchased)}</td>
                    <td className="px-3 py-2 text-right font-semibold">{formatNumber(item.remaining_quantity)}</td>
                    <td className="px-3 py-2 text-right">{formatNumber(item.real_atp)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>

        {(row.fulfillments ?? []).length > 0 && (
          <section>
            <h3 className="mb-2 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Riwayat Pemenuhan</h3>
            <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
              <table className="w-full min-w-[720px] text-left text-xs">
                <thead className="bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <tr>
                    <th className="px-3 py-2">Saluran</th>
                    <th className="px-3 py-2">Dokumen</th>
                    <th className="px-3 py-2">Item Terpenuhi</th>
                    <th className="px-3 py-2 text-right">Kuantitas</th>
                    <th className="px-3 py-2">Substitusi</th>
                  </tr>
                </thead>
                <tbody>
                  {(row.fulfillments ?? []).map((fulfillment) => (
                    <tr key={fulfillment.id} className="border-t border-[var(--border-card)]">
                      <td className="px-3 py-2">{fulfillmentChannelLabel(fulfillment.fulfillment_channel)}</td>
                      <td className="px-3 py-2 font-mono text-[10px]">{fulfillment.stock_transfer_number ?? fulfillment.purchase_request_number ?? '-'}</td>
                      <td className="px-3 py-2">{fulfillment.fulfilled_item_name}</td>
                      <td className="px-3 py-2 text-right">{formatNumber(fulfillment.allocated_quantity)}</td>
                      <td className="px-3 py-2">
                        {fulfillment.is_substituted ? (
                          <span>
                            <Badge tone="warning">Substitusi</Badge>
                            {fulfillment.substitution_reason && <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">{fulfillment.substitution_reason}</span>}
                          </span>
                        ) : (
                          'Sesuai permintaan'
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
        )}
      </div>
    </Modal>
  )
}

// --- Create modal -----------------------------------------------------------

function CreateItemRequestModal({
  options,
  defaultOutletId,
  onClose,
  onCreated,
  onError,
}: {
  options: ItemRequestOptions
  defaultOutletId: number | null
  onClose: () => void
  onCreated: () => void
  onError: (message: string) => void
}) {
  const [outletId, setOutletId] = useState<number | ''>(defaultOutletId ?? '')
  const [departmentId, setDepartmentId] = useState<number | ''>(options.departments[0]?.id ?? '')
  const [purpose, setPurpose] = useState('OUTLET_REPLENISHMENT')
  const [urgency, setUrgency] = useState('NORMAL')
  const [neededBy, setNeededBy] = useState('')
  const [notes, setNotes] = useState('')
  const [lines, setLines] = useState<DraftLine[]>([newDraftLine('item')])

  const unitsQuery = useQuery({
    queryKey: ['reference-options', '/master/units'],
    queryFn: async () => {
      const res = await apiClient.get<ApiEnvelope<Array<{ id: number; code?: string | null; name?: string | null }>>>(
        '/master/units',
        { params: { limit: 100 } },
      )
      return res.data.data ?? []
    },
    staleTime: 60_000,
  })
  const units = unitsQuery.data ?? []
  const deviceUnitId = useMemo(() => {
    const pcs = units.find((unit) => String(unit.code ?? unit.name ?? '').toUpperCase() === 'PCS')
    return pcs?.id ?? units[0]?.id ?? 0
  }, [units])

  const deviceRefQuery = useQuery({
    queryKey: ['item-request-device-refs'],
    queryFn: () => deviceApi.list({ limit: 100 }),
    staleTime: 60_000,
  })

  const isLineValid = (line: DraftLine) => {
    if (Number(line.quantity) <= 0) return false
    if (line.kind === 'device') return line.device.device_name.trim().length > 0
    return Boolean(line.item)
  }

  const mutation = useMutation({
    mutationFn: () =>
      inventoryApi.createItemRequest({
        requesting_outlet_id: outletId === '' ? null : Number(outletId),
        requesting_department_id: departmentId === '' ? null : Number(departmentId),
        purpose,
        urgency,
        needed_by_date: neededBy || null,
        notes: notes.trim() || null,
        items: lines.filter(isLineValid).map((line) => {
          if (line.kind === 'device') {
            return {
              item_type: 'DEVICE' as const,
              product_id: null,
              ingredient_id: null,
              device_type: line.device.device_type || 'MEDICAL',
              device_name: line.device.device_name.trim(),
              device_brand: line.device.device_brand.trim() || null,
              device_model: line.device.device_model.trim() || null,
              reference_device_id: line.device.reference_device_id,
              unit_id: deviceUnitId,
              quantity_requested: Number(line.quantity),
              notes: line.notes.trim() || null,
            }
          }
          return {
            item_type: line.item!.item_type,
            product_id: line.item!.product_id,
            ingredient_id: line.item!.ingredient_id,
            unit_id: line.item!.unit_id,
            quantity_requested: Number(line.quantity),
            notes: line.notes.trim() || null,
          }
        }),
      }),
    onSuccess: onCreated,
    onError: (err) => onError(extractErrorMessage(err, 'Gagal membuat permintaan barang')),
  })

  const submit = () => {
    if (outletId === '' || departmentId === '') {
      onError('Cabang dan departemen peminta wajib dipilih.')
      return
    }
    if (lines.filter(isLineValid).length === 0) {
      onError('Tambahkan minimal satu item dengan kuantitas valid.')
      return
    }
    if (lines.some((line) => line.kind === 'device') && deviceUnitId <= 0) {
      onError('Satuan dasar perangkat belum tersedia. Hubungi administrator satuan.')
      return
    }
    if (neededBy && neededBy < todayISO()) {
      onError('Tanggal perlu tiba tidak boleh lebih awal dari hari ini.')
      return
    }
    mutation.mutate()
  }

  const outletIdForSearch = outletId === '' ? '' : Number(outletId)

  return (
    <Modal
      title="Buat Permintaan Barang"
      description="Ajukan kebutuhan barang cabang; permintaan akan berstatus draf sampai diajukan."
      onClose={onClose}
      width="max-w-5xl"
      footer={
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>Batal</Button>
          <Button variant="primary" disabled={mutation.isPending} onClick={submit}>Simpan Draf</Button>
        </div>
      }
    >
      <div className="space-y-4">
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          <Field label="Cabang Peminta" required>
            <SelectInput aria-label="Cabang peminta" value={outletId} onChange={(event) => setOutletId(event.target.value === '' ? '' : Number(event.target.value))}>
              <option value="">Pilih cabang</option>
              {options.outlets.map((outlet) => (
                <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Departemen" required>
            <SelectInput aria-label="Departemen peminta" value={departmentId} onChange={(event) => setDepartmentId(event.target.value === '' ? '' : Number(event.target.value))}>
              <option value="">Pilih departemen</option>
              {options.departments.map((department) => (
                <option key={department.id} value={department.id}>{department.name}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Tujuan Permintaan">
            <SelectInput value={purpose} onChange={(event) => setPurpose(event.target.value)}>
              {Object.keys(ITEM_REQUEST_PURPOSE_LABEL).map((value) => (
                <option key={value} value={value}>{ITEM_REQUEST_PURPOSE_LABEL[value]}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Urgensi">
            <SelectInput value={urgency} onChange={(event) => setUrgency(event.target.value)}>
              {Object.keys(ITEM_REQUEST_URGENCY_LABEL).map((value) => (
                <option key={value} value={value}>{ITEM_REQUEST_URGENCY_LABEL[value]}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Perlu Tiba">
            <TextInput type="date" min={todayISO()} value={neededBy} onChange={(event) => setNeededBy(event.target.value)} />
          </Field>
          <Field label="Catatan">
            <TextInput value={notes} onChange={(event) => setNotes(event.target.value)} placeholder="Opsional" />
          </Field>
        </div>

        <section>
          <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
            <h3 className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Item yang Diminta</h3>
            <div className="flex flex-wrap gap-2">
              <Button variant="secondary" onClick={() => setLines((current) => [...current, newDraftLine('item')])}>
                <Plus className="h-3.5 w-3.5" />
                Tambah Barang
              </Button>
              <Button variant="secondary" onClick={() => setLines((current) => [...current, newDraftLine('device')])}>
                <Plus className="h-3.5 w-3.5" />
                Tambah Perangkat
              </Button>
            </div>
          </div>
          <div className="space-y-3">
            {lines.map((line, index) => {
              const updateLine = (patch: Partial<DraftLine>) =>
                setLines((current) => current.map((row, i) => (i === index ? { ...row, ...patch } : row)))
              const updateDevice = (patch: Partial<DraftDeviceSpec>) =>
                updateLine({ device: { ...line.device, ...patch } })

              if (line.kind === 'device') {
                return (
                  <div key={line.key} className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)]/40 p-3">
                    <div className="mb-2 flex items-center justify-between">
                      <Badge tone="info">Perangkat / Alat Klinik</Badge>
                      <Button
                        variant="ghost"
                        disabled={lines.length === 1}
                        onClick={() => setLines((current) => current.filter((_row, i) => i !== index))}
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </Button>
                    </div>
                    <div className="grid gap-2 lg:grid-cols-12 lg:items-end">
                      <div className="lg:col-span-4">
                        <Field label="Spesifikasi Acuan">
                          <SelectInput
                            aria-label={`Spesifikasi acuan perangkat baris ${index + 1}`}
                            value={line.device.reference_device_id ?? ''}
                            onChange={(event) => {
                              const selectedId = event.target.value === '' ? null : Number(event.target.value)
                              if (selectedId === null) {
                                updateDevice({ reference_device_id: null })
                                return
                              }
                              const reference = (deviceRefQuery.data?.data ?? []).find((device) => device.id === selectedId)
                              if (!reference) {
                                updateDevice({ reference_device_id: selectedId })
                                return
                              }
                              updateDevice({
                                reference_device_id: selectedId,
                                device_type: reference.device_type || 'MEDICAL',
                                device_name: reference.device_name || '',
                                device_brand: reference.brand ?? '',
                                device_model: reference.model_name ?? '',
                              })
                            }}
                          >
                            <option value="">Tulis spesifikasi baru</option>
                            {(deviceRefQuery.data?.data ?? []).map((device) => (
                              <option key={device.id} value={device.id}>
                                {[device.device_code, device.device_name, device.serial_number].filter(Boolean).join(' · ')}
                              </option>
                            ))}
                          </SelectInput>
                        </Field>
                      </div>
                      <div className="lg:col-span-2">
                        <Field label="Jenis Perangkat">
                          <SelectInput aria-label={`Jenis perangkat baris ${index + 1}`} value={line.device.device_type} onChange={(event) => updateDevice({ device_type: event.target.value })}>
                            {DEVICE_TYPE_OPTIONS.map((option) => (
                              <option key={option.value} value={option.value}>{option.label}</option>
                            ))}
                          </SelectInput>
                        </Field>
                      </div>
                      <div className="lg:col-span-3">
                        <Field label="Nama Perangkat" required>
                          <TextInput
                            aria-label={`Nama perangkat baris ${index + 1}`}
                            value={line.device.device_name}
                            onChange={(event) => updateDevice({ device_name: event.target.value })}
                            placeholder="Contoh: USG Portable"
                          />
                        </Field>
                      </div>
                      <div className="lg:col-span-1">
                        <Field label="Jumlah">
                          <TextInput
                            aria-label={`Jumlah perangkat baris ${index + 1}`}
                            type="number"
                            min={1}
                            value={line.quantity}
                            onChange={(event) => updateLine({ quantity: event.target.value })}
                          />
                        </Field>
                      </div>
                      <div className="lg:col-span-1">
                        <Field label="Merek">
                          <TextInput aria-label={`Merek perangkat baris ${index + 1}`} value={line.device.device_brand} onChange={(event) => updateDevice({ device_brand: event.target.value })} />
                        </Field>
                      </div>
                      <div className="lg:col-span-1">
                        <Field label="Model">
                          <TextInput aria-label={`Model perangkat baris ${index + 1}`} value={line.device.device_model} onChange={(event) => updateDevice({ device_model: event.target.value })} />
                        </Field>
                      </div>
                      <div className="lg:col-span-12">
                        <Field label="Catatan">
                          <TextInput
                            value={line.notes}
                            onChange={(event) => updateLine({ notes: event.target.value })}
                            placeholder="Opsional, misalnya kebutuhan ruangan atau kelengkapan"
                          />
                        </Field>
                      </div>
                    </div>
                  </div>
                )
              }

              return (
                <div key={line.key} className="rounded-xl border border-[var(--border-card)] p-3">
                  <div className="grid gap-2 lg:grid-cols-12 lg:items-end">
                    <div className="lg:col-span-6">
                      <Field label="Item">
                        <DebouncedItemSelect
                          outletId={outletIdForSearch}
                          value={line.item}
                          onChange={(item) => updateLine({ item })}
                          ariaLabel={`Pilih item baris ${index + 1}`}
                        />
                      </Field>
                    </div>
                    <div className="lg:col-span-2">
                      <Field label={`Kuantitas${line.item ? ` (${line.item.unit_code})` : ''}`}>
                        <TextInput
                          type="number"
                          min={0}
                          value={line.quantity}
                          onChange={(event) => updateLine({ quantity: event.target.value })}
                        />
                      </Field>
                    </div>
                    <div className="lg:col-span-3">
                      <Field label="Catatan">
                        <TextInput
                          value={line.notes}
                          onChange={(event) => updateLine({ notes: event.target.value })}
                          placeholder="Opsional"
                        />
                      </Field>
                    </div>
                    <div className="lg:col-span-1">
                      <Button
                        variant="ghost"
                        disabled={lines.length === 1}
                        onClick={() => setLines((current) => current.filter((_row, i) => i !== index))}
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </Button>
                    </div>
                  </div>
                </div>
              )
            })}
          </div>
        </section>

        <div className="flex flex-wrap gap-2 text-[11px] text-[var(--text-secondary)]">
          {Object.entries(FULFILLMENT_CHANNEL_LABEL).map(([key, label]) => (
            <Badge key={key} tone="info">{label}</Badge>
          ))}
        </div>
      </div>
    </Modal>
  )
}
