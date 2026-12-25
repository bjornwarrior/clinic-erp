import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CheckCircle2, ClipboardList, FileCheck2, Pencil, Plus, Search, Send, Trash2, XCircle } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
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
  TextInput,
} from '../catalog/ui'
import { formatDateTime } from '../catalog/format'
import { DocumentActionMenu } from '../documents'
import { inventoryApi } from '../inventory/api'
import { DebouncedItemSelect } from '../inventory/ItemPicker'
import { nextSortState, SortableHeader } from '../inventory/SortableHeader'
import { DebouncedDeviceSelect, DebouncedOutletSelect } from '../../components/ui/DebouncedMasterSelect'
import { DEVICE_TYPE_OPTIONS, deviceTypeLabel } from '../master/device/labels'
import type { SearchItem, TriageLineRow } from '../inventory/types'
import { purchasingApi } from './api'
import { MetaItem, MetaList, Modal, Pagination } from './components'
import { ConfirmActionModal, type ConfirmActionTone } from './components/ConfirmActionModal'
import { PurchasingToastProvider, usePurchasingToast } from './components/ToastNotification'
import {
  formatDateID,
  formatQty,
  PRIORITY_LABELS,
  PURPOSE_LABELS,
  requestStatusLabel,
  requestStatusTone,
  todayISO,
  toNumber,
  URGENCY_LABELS,
} from './format'
import type { PurchaseRequestFilter, PurchaseRequestItemPayload, PurchaseRequestPayload, PurchaseRequestRow } from './types'

const PAGE_SIZE = 20

type RequestAction = 'submit' | 'approve1' | 'approve2' | 'reject' | 'cancel'

interface ConfirmCopy {
  title: string
  description: string
  confirmLabel: string
  tone: ConfirmActionTone
  withReason: boolean
  reasonRequired: boolean
  reasonLabel?: string
}

function confirmCopy(action: RequestAction, row: PurchaseRequestRow): ConfirmCopy {
  const number = row.purchase_request_number
  switch (action) {
    case 'submit':
      return {
        title: `Ajukan ${number}?`,
        description:
          'Permintaan akan dikirim ke penyetuju tingkat pertama. Selama menunggu persetujuan, rincian item tidak dapat diubah dan cabang tujuan tidak dapat dipindahkan.',
        confirmLabel: 'Ajukan Sekarang',
        tone: 'primary',
        withReason: false,
        reasonRequired: false,
      }
    case 'approve1':
      return {
        title: `Setujui ${number} (Level 1)?`,
        description:
          'Persetujuan tingkat pertama akan dicatat atas nama Anda. Dokumen diteruskan ke penyetuju final sebelum dapat dikonversi menjadi pesanan pembelian.',
        confirmLabel: 'Setujui Level 1',
        tone: 'primary',
        withReason: false,
        reasonRequired: false,
      }
    case 'approve2':
      return {
        title: `Setujui Final ${number}?`,
        description:
          'Persetujuan final membuat permintaan berstatus disetujui penuh dan siap dikonversi menjadi pesanan pembelian oleh tim pengadaan.',
        confirmLabel: 'Setujui Final',
        tone: 'primary',
        withReason: false,
        reasonRequired: false,
      }
    case 'reject':
      return {
        title: `Tolak ${number}?`,
        description:
          'Permintaan akan ditolak dan tidak dapat dilanjutkan ke pesanan pembelian. Alasan penolakan wajib diisi agar pemohon memahami perbaikan yang diperlukan.',
        confirmLabel: 'Tolak Permintaan',
        tone: 'danger',
        withReason: true,
        reasonRequired: true,
        reasonLabel: 'Alasan Penolakan',
      }
    default:
      return {
        title: `Batalkan ${number}?`,
        description:
          row.status === 'APPROVED'
            ? 'Permintaan yang sudah disetujui namun belum memiliki PO aktif dapat dibatalkan. Alokasi ke Triage Item Request akan dilepas kembali sehingga kuantitas dapat diproses ulang. Alasan pembatalan wajib diisi.'
            : 'Dokumen akan dibatalkan dan keluar dari alur persetujuan. Tindakan ini tidak menghapus riwayat, namun permintaan tidak dapat diproses kembali.',
        confirmLabel: 'Batalkan Permintaan',
        tone: 'danger',
        withReason: true,
        reasonRequired: true,
        reasonLabel: 'Alasan Pembatalan',
      }
  }
}

interface DraftDeviceSpec {
  reference_device_id: number | null
  device_type: string
  device_name: string
  device_brand: string
  device_model: string
}

interface DraftLine {
  key: number
  kind: 'item' | 'device'
  item: SearchItem | null
  unitId: string
  unitName: string
  quantity: string
  notes: string
  device: DraftDeviceSpec
}

let lineSeq = 1
function emptyDeviceSpec(): DraftDeviceSpec {
  return { reference_device_id: null, device_type: 'MEDICAL', device_name: '', device_brand: '', device_model: '' }
}

function emptyLine(kind: 'item' | 'device' = 'item'): DraftLine {
  return { key: lineSeq++, kind, item: null, unitId: '', unitName: '', quantity: '', notes: '', device: emptyDeviceSpec() }
}

const emptyHeader = {
  departmentId: '',
  companyId: '',
  purpose: 'STOCK_REPLENISHMENT',
  urgency: 'NORMAL',
  priority: 'MEDIUM',
  expectedDate: '',
  notes: '',
}

export function PurchaseRequestsPage() {
  return (
    <PurchasingToastProvider>
      <PurchaseRequestsContent />
    </PurchasingToastProvider>
  )
}

function PurchaseRequestsContent() {
  const { activeOutletId } = useAuth()
  const queryClient = useQueryClient()
  const toast = usePurchasingToast()
  const [searchParams] = useSearchParams()
  const searchParam = searchParams.get('search') ?? ''

  const [departmentId, setDepartmentId] = useState<number | ''>('')
  const [outletFilter, setOutletFilter] = useState<number | ''>(activeOutletId ?? '')
  const [urgency, setUrgency] = useState('')
  const [status, setStatus] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [search, setSearch] = useState(searchParam)
  useEffect(() => {
    if (searchParam) setSearch(searchParam)
  }, [searchParam])
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<'asc' | 'desc' | ''>('')
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<PurchaseRequestRow | null>(null)
  const [editLoadingId, setEditLoadingId] = useState<string | null>(null)
  const [detail, setDetail] = useState<PurchaseRequestRow | null>(null)
  const [confirm, setConfirm] = useState<{ action: RequestAction; row: PurchaseRequestRow } | null>(null)

  const optionsQuery = useQuery({ queryKey: ['purchasing-options'], queryFn: purchasingApi.options })
  const options = optionsQuery.data

  useEffect(() => {
    setOutletFilter(activeOutletId ?? '')
  }, [activeOutletId])

  const filter: PurchaseRequestFilter = {
    search,
    outlet_id: outletFilter,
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

  const listQuery = useQuery({ queryKey: ['purchasing-requests', filter], queryFn: () => purchasingApi.listRequests(filter) })
  const rows = listQuery.data?.data ?? []
  const meta = listQuery.data?.meta
  const summary = meta?.summary as unknown as Record<string, number> | undefined
  const totalPages = meta?.total_pages ?? 1
  const currentPage = Math.min(page, Math.max(1, totalPages))

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['purchasing-requests'] })
    void queryClient.invalidateQueries({ queryKey: ['purchasing-audit'] })
    void queryClient.invalidateQueries({ queryKey: ['item-request-triage'] })
    void queryClient.invalidateQueries({ queryKey: ['item-requests'] })
  }

  const actionMutation = useMutation({
    mutationFn: async ({
      action,
      row,
      reason,
    }: {
      action: RequestAction
      row: PurchaseRequestRow
      reason: string
    }) => {
      switch (action) {
        case 'submit':
          return purchasingApi.submitRequest(row.id)
        case 'approve1':
          return purchasingApi.approveRequestLevel1(row.id)
        case 'approve2':
          return purchasingApi.approveRequestLevel2(row.id)
        case 'reject':
          return purchasingApi.rejectRequest(row.id, reason)
        default:
          return purchasingApi.cancelRequest(row.id, reason)
      }
    },
    onSuccess: (_res, variables) => {
      const labels: Record<RequestAction, string> = {
        submit: 'diajukan untuk persetujuan',
        approve1: 'disetujui pada tingkat pertama',
        approve2: 'disetujui penuh',
        reject: 'ditolak dengan alasan tercatat',
        cancel: 'dibatalkan dengan alasan tercatat',
      }
      toast.success(`Permintaan ${variables.row.purchase_request_number} berhasil ${labels[variables.action]}.`)
      setConfirm(null)
      invalidate()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Aksi permintaan pembelian gagal')),
  })

  /** Ambil detail lengkap (beserta items[]) sebelum membuka form ubah. */
  const openEdit = async (row: PurchaseRequestRow) => {
    setEditLoadingId(row.id)
    try {
      const full = await purchasingApi.getRequest(row.id)
      setEditing(full)
      setFormOpen(true)
    } catch (err) {
      toast.error(extractErrorMessage(err, 'Gagal memuat rincian permintaan untuk diubah'))
    } finally {
      setEditLoadingId(null)
    }
  }

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setDepartmentId('')
    setOutletFilter(activeOutletId ?? '')
    setUrgency('')
    setStatus('')
    setDateFrom('')
    setDateTo('')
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
        title="Permintaan Pembelian"
        description="Ajukan kebutuhan barang dan bahan baku, lalu jalankan persetujuan dua tingkat sebelum dikonversi menjadi pesanan pembelian."
        actions={
          <PermissionGuard permission="purchasing:request:create">
            <Button
              variant="primary"
              onClick={() => {
                setEditing(null)
                setFormOpen(true)
              }}
            >
              <Plus className="h-4 w-4" />
              Buat Permintaan
            </Button>
          </PermissionGuard>
        }
      />

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard label="Total Permintaan" value={formatQty(summary?.total_requests ?? 0)} subtext="Sesuai filter" tone="neutral" />
        <StatCard label="Menunggu Persetujuan" value={formatQty(summary?.pending_approval ?? 0)} subtext="Perlu ditinjau" tone="warning" />
        <StatCard label="Urgensi Tinggi" value={formatQty(summary?.urgent_requests ?? 0)} subtext="Mendesak / darurat" tone="danger" />
        <StatCard label="Siap Dipesan" value={formatQty(summary?.ready_for_order ?? 0)} subtext="Disetujui / sebagian" tone="success" />
      </div>

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <Field label="Departemen">
              <SelectInput
                aria-label="Filter departemen"
                value={departmentId}
                onChange={(event) => {
                  setDepartmentId(event.target.value === '' ? '' : Number(event.target.value))
                  setPage(1)
                }}
              >
                <option value="">Semua departemen</option>
                {(options?.departments ?? []).map((dept) => (
                  <option key={dept.id} value={dept.id}>
                    {dept.name}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Cabang Tujuan">
              <DebouncedOutletSelect
                valueId={outletFilter}
                onChange={(outlet) => {
                  setOutletFilter(outlet?.id ?? '')
                  setPage(1)
                }}
                placeholder="Semua Cabang"
                ariaLabel="Filter cabang permintaan pembelian"
                testId="pr-filter-outlet"
              />
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Urgensi">
              <SelectInput
                aria-label="Filter urgensi"
                value={urgency}
                onChange={(event) => {
                  setUrgency(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua urgensi</option>
                {Object.entries(URGENCY_LABELS).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Status">
              <SelectInput
                aria-label="Filter status permintaan"
                value={status}
                onChange={(event) => {
                  setStatus(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua status</option>
                {['DRAFT', 'SUBMITTED', 'APPROVED', 'PARTIALLY_ORDERED', 'ORDERED', 'REJECTED', 'CANCELLED'].map((value) => (
                  <option key={value} value={value}>
                    {requestStatusLabel(value)}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Dari Tanggal">
              <TextInput
                type="date"
                aria-label="Filter permintaan dari tanggal"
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
                aria-label="Filter permintaan sampai tanggal"
                value={dateTo}
                onChange={(event) => {
                  setDateTo(event.target.value)
                  setPage(1)
                }}
              />
            </Field>
          </div>
          <div className="lg:col-span-3">
            <Field label="Cari">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                <TextInput
                  value={search}
                  onChange={(event) => {
                    setSearch(event.target.value)
                    setPage(1)
                  }}
                  placeholder="Nomor PR / pemohon / catatan..."
                  className="pl-10"
                  aria-label="Cari permintaan pembelian"
                />
              </div>
            </Field>
          </div>
          <div className="flex justify-end md:col-span-2 lg:col-span-12">
            <Button variant="ghost" onClick={resetFilter}>
              Reset Filter
            </Button>
          </div>
        </div>
      </div>

      {listQuery.isError && <Alert tone="error">{extractErrorMessage(listQuery.error, 'Gagal memuat permintaan pembelian')}</Alert>}

      {listQuery.isLoading ? (
        <LoadingBlock label="Memuat permintaan pembelian..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={ClipboardList}
          title="Belum ada permintaan pembelian"
          description="Buat permintaan baru untuk memulai alur pengadaan barang dan bahan baku."
          action={
            <PermissionGuard permission="purchasing:request:create">
              <Button
                variant="primary"
                onClick={() => {
                  setEditing(null)
                  setFormOpen(true)
                }}
              >
                <Plus className="h-3.5 w-3.5" />
                Buat Permintaan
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
                  <SortableHeader column="purchase_request_number" label="Nomor PR" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3">Sumber Item Request</th>
                  <SortableHeader column="department_name" label="Departemen" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="outlet_name" label="Cabang Tujuan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="created_at" label="Diajukan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="expected_delivery_date" label="Perlu Tiba" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="urgency" label="Urgensi" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="status" label="Status" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                    <td className="px-3 py-3">
                      <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.purchase_request_number}</p>
                      <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{row.requester_name}</p>
                    </td>
                    <td className="px-3 py-3">
                      {(row.source_item_request_numbers ?? []).length > 0 ? (
                        <div className="flex flex-wrap gap-1">
                          {row.source_item_request_numbers.map((number) => (
                            <Badge key={number} tone="info">{number}</Badge>
                          ))}
                        </div>
                      ) : (
                        <Badge tone="neutral">Permintaan Langsung</Badge>
                      )}
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.department_name}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.outlet_name}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDateTime(row.created_at)}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDateID(row.expected_delivery_date)}</td>
                    <td className="px-3 py-3">
                      <Badge tone={row.urgency === 'NORMAL' ? 'neutral' : row.urgency === 'URGENT' ? 'warning' : 'danger'}>
                        {URGENCY_LABELS[row.urgency] ?? row.urgency}
                      </Badge>
                    </td>
                    <td className="px-3 py-3">
                      <Badge tone={requestStatusTone(row.status)}>{requestStatusLabel(row.status)}</Badge>
                    </td>
                    <td className="px-3 py-3">
                      <div className="flex flex-wrap items-center justify-end gap-1.5">
                        <Button variant="secondary" onClick={() => setDetail(row)}>
                          Detail
                        </Button>
                        {row.status === 'DRAFT' && (
                          <PermissionGuard permission="purchasing:request:create">
                            <Button
                              variant="ghost"
                              disabled={editLoadingId === row.id}
                              onClick={() => void openEdit(row)}
                            >
                              <Pencil className="h-3.5 w-3.5" />
                              {editLoadingId === row.id ? 'Memuat...' : 'Ubah'}
                            </Button>
                            <Button
                              variant="primary"
                              disabled={actionMutation.isPending}
                              onClick={() => setConfirm({ action: 'submit', row })}
                            >
                              <Send className="h-3.5 w-3.5" />
                              Ajukan
                            </Button>
                          </PermissionGuard>
                        )}
                        {row.status === 'SUBMITTED' && !row.approval_level_1_at && (
                          <PermissionGuard permission="purchasing:request:approve_l1">
                            <Button
                              variant="primary"
                              disabled={actionMutation.isPending}
                              onClick={() => setConfirm({ action: 'approve1', row })}
                            >
                              <CheckCircle2 className="h-3.5 w-3.5" />
                              Setujui Level 1
                            </Button>
                          </PermissionGuard>
                        )}
                        {row.status === 'SUBMITTED' && row.approval_level_1_at && !row.approval_level_2_at && (
                          <PermissionGuard permission="purchasing:request:approve_l2">
                            <Button
                              variant="primary"
                              disabled={actionMutation.isPending}
                              onClick={() => setConfirm({ action: 'approve2', row })}
                            >
                              <FileCheck2 className="h-3.5 w-3.5" />
                              Setujui Final
                            </Button>
                          </PermissionGuard>
                        )}
                        {row.status === 'SUBMITTED' && (
                          <PermissionGuard permission="purchasing:request:approve_l1">
                            <Button variant="danger" onClick={() => setConfirm({ action: 'reject', row })}>
                              <XCircle className="h-3.5 w-3.5" />
                              Tolak
                            </Button>
                          </PermissionGuard>
                        )}
                        {(row.status === 'DRAFT' || row.status === 'SUBMITTED' || (row.status === 'APPROVED' && !row.has_active_po)) && (
                          <PermissionGuard permission="purchasing:request:create">
                            <Button variant="ghost" disabled={actionMutation.isPending} onClick={() => setConfirm({ action: 'cancel', row })}>
                              <Trash2 className="h-3.5 w-3.5" />
                              Batalkan PR
                            </Button>
                          </PermissionGuard>
                        )}
                        {row.has_active_po && row.status !== 'CANCELLED' && (
                          <span className="max-w-[210px] text-right text-[10px] leading-snug text-[var(--text-secondary)]">
                            Sudah diproses menjadi PO — batalkan PO terkait terlebih dahulu.
                          </span>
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
        <RequestFormModal
          editing={editing}
          outletId={activeOutletId}
          onClose={() => setFormOpen(false)}
          onSaved={(text) => {
            setFormOpen(false)
            toast.success(text)
            invalidate()
          }}
          options={options}
        />
      )}

      {detail && <RequestDetailModal row={detail} onClose={() => setDetail(null)} />}

      {confirm && resolvedCopy && (
        <ConfirmActionModal
          title={resolvedCopy.title}
          description={resolvedCopy.description}
          confirmLabel={resolvedCopy.confirmLabel}
          tone={resolvedCopy.tone}
          withReason={resolvedCopy.withReason}
          reasonRequired={resolvedCopy.reasonRequired}
          reasonLabel={resolvedCopy.reasonLabel}
          loading={actionMutation.isPending}
          onCancel={() => setConfirm(null)}
          onConfirm={(reason) => actionMutation.mutate({ action: confirm.action, row: confirm.row, reason })}
        />
      )}
    </div>
  )
}

function RequestDetailModal({ row, onClose }: { row: PurchaseRequestRow; onClose: () => void }) {
  const detailQuery = useQuery({ queryKey: ['purchasing-request', row.id], queryFn: () => purchasingApi.getRequest(row.id) })
  const request = detailQuery.data ?? row
  const items = request.items ?? []
  const totalRequested = items.reduce((sum, item) => sum + toNumber(item.quantity_requested), 0)
  const totalOrdered = items.reduce((sum, item) => sum + toNumber(item.quantity_ordered), 0)
  const totalRemaining = items.reduce((sum, item) => sum + toNumber(item.remaining_quantity), 0)

  return (
    <Modal
      title={request.purchase_request_number}
      badge={<Badge tone={requestStatusTone(request.status)}>{requestStatusLabel(request.status)}</Badge>}
      description={`${request.department_name} → ${request.outlet_name} · ${request.company_name}`}
      onClose={onClose}
      width="max-w-5xl"
      footer={
        <>
          <DocumentActionMenu
            docType="PURCHASE_REQUEST"
            sourceRef={request.id}
            documentNumber={request.purchase_request_number}
          />
          <Button variant="secondary" onClick={onClose}>
            Tutup
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <MetaList>
          <MetaItem label="Pemohon" value={request.requester_name} />
          <MetaItem label="Tujuan" value={PURPOSE_LABELS[request.purpose] ?? request.purpose} />
          <MetaItem label="Urgensi" value={URGENCY_LABELS[request.urgency] ?? request.urgency} />
          <MetaItem label="Prioritas" value={PRIORITY_LABELS[request.priority] ?? request.priority} />
          <MetaItem label="Perlu Tiba" value={formatDateID(request.expected_delivery_date)} />
          <MetaItem label="Disetujui Level 1" value={request.approval_level_1_by_name ?? 'Belum disetujui'} />
          <MetaItem label="Disetujui Final" value={request.approval_level_2_by_name ?? 'Belum disetujui'} />
          <MetaItem label="Jumlah Baris" value={`${items.length || request.item_count} item`} />
        </MetaList>

        {request.rejection_reason && (
          <p className="rounded-lg bg-rose-500/10 px-3 py-2 text-xs leading-relaxed text-rose-700 dark:text-rose-300">
            <span className="font-bold">Alasan penolakan:</span> {request.rejection_reason}
          </p>
        )}
        {request.notes && (
          <p className="text-xs leading-relaxed text-[var(--text-secondary)]">
            <span className="font-semibold text-[var(--text-primary)]">Catatan:</span> {request.notes}
          </p>
        )}

        {detailQuery.isLoading ? (
          <LoadingBlock label="Memuat rincian item..." />
        ) : (
          <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
            <table className="w-full min-w-[620px] text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="px-3 py-2.5">Item</th>
                  <th className="px-3 py-2.5">Satuan</th>
                  <th className="px-3 py-2.5 text-right">Diminta</th>
                  <th className="px-3 py-2.5 text-right">Sudah Dipesan</th>
                  <th className="px-3 py-2.5 text-right">Sisa</th>
                </tr>
              </thead>
              <tbody>
                {items.map((item) => (
                  <tr key={item.id} className="border-b border-[var(--border-card)] last:border-b-0">
                    <td className="px-3 py-2.5">
                      <p className="text-xs font-semibold text-[var(--text-primary)]">{item.item_name}</p>
                      <p className="font-mono text-[10px] text-[var(--text-secondary)]">{item.item_code}</p>
                      {item.item_type === 'DEVICE' && (
                        <p className="text-[10px] text-[var(--text-secondary)]">
                          {[deviceTypeLabel(item.device_type), item.device_brand, item.device_model].filter(Boolean).join(' · ')}
                        </p>
                      )}
                    </td>
                    <td className="px-3 py-2.5 text-xs text-[var(--text-secondary)]">{item.unit_name}</td>
                    <td className="px-3 py-2.5 text-right text-xs font-semibold">{formatQty(item.quantity_requested)}</td>
                    <td className="px-3 py-2.5 text-right text-xs">{formatQty(item.quantity_ordered)}</td>
                    <td className="px-3 py-2.5 text-right text-xs">{formatQty(item.remaining_quantity)}</td>
                  </tr>
                ))}
                {items.length === 0 && (
                  <tr>
                    <td colSpan={5} className="px-3 py-6 text-center text-xs text-[var(--text-secondary)]">
                      Belum ada item pada permintaan ini.
                    </td>
                  </tr>
                )}
              </tbody>
              {items.length > 0 && (
                <tfoot>
                  <tr className="border-t border-[var(--border-card)] bg-[var(--bg-muted)]/40 text-xs font-bold text-[var(--text-primary)]">
                    <td className="px-3 py-2.5" colSpan={2}>
                      Total Kuantitas
                    </td>
                    <td className="px-3 py-2.5 text-right">{formatQty(totalRequested)}</td>
                    <td className="px-3 py-2.5 text-right">{formatQty(totalOrdered)}</td>
                    <td className="px-3 py-2.5 text-right">{formatQty(totalRemaining)}</td>
                  </tr>
                </tfoot>
              )}
            </table>
          </div>
        )}
      </div>
    </Modal>
  )
}

function RequestFormModal({
  editing,
  outletId,
  onClose,
  onSaved,
  options,
}: {
  editing: PurchaseRequestRow | null
  outletId: number | null
  onClose: () => void
  onSaved: (message: string) => void
  options: import('./types').PurchasingOptions | undefined
}) {
  const [header, setHeader] = useState(() =>
    editing
      ? {
          departmentId: String(editing.requesting_department_id),
          companyId: String(editing.buyer_company_id),
          purpose: editing.purpose,
          urgency: editing.urgency,
          priority: editing.priority,
          expectedDate: editing.expected_delivery_date ?? '',
          notes: editing.notes ?? '',
        }
      : emptyHeader,
  )
  const [destinationOutletId, setDestinationOutletId] = useState<number | ''>(
    editing?.destination_outlet_id ?? outletId ?? '',
  )
  const outletCompanyId = options?.outlets.find((outlet) => outlet.id === Number(destinationOutletId))?.company_id ?? null
  const defaultDepartmentId = options?.default_department_id ?? null
  const defaultCompanyId = outletCompanyId ?? options?.default_company_id ?? null

  useEffect(() => {
    if (editing) return
    setHeader((current) => ({
      ...current,
      departmentId: defaultDepartmentId ? String(defaultDepartmentId) : current.departmentId,
      companyId: defaultCompanyId ? String(defaultCompanyId) : current.companyId,
    }))
  }, [editing, defaultDepartmentId, defaultCompanyId])

  const [lines, setLines] = useState<DraftLine[]>(() =>
    editing?.items?.length
      ? editing.items.map((item) => ({
          key: lineSeq++,
          kind: item.item_type === 'DEVICE' ? ('device' as const) : ('item' as const),
          item:
            item.item_type === 'DEVICE'
              ? null
              : {
                  item_type: item.item_type as SearchItem['item_type'],
                  product_id: item.product_id,
                  ingredient_id: item.ingredient_id,
                  item_code: item.item_code,
                  item_name: item.item_name,
                  unit_id: item.unit_id,
                  unit_code: item.unit_code,
                  unit_name: item.unit_name,
                  quantity: 0,
                  available_quantity: 0,
                  conversions: [],
                },
          unitId: String(item.unit_id),
          unitName: item.unit_name,
          quantity: String(toNumber(item.quantity_requested)),
          notes: item.notes ?? '',
          device: {
            reference_device_id: item.reference_device_id ?? null,
            device_type: item.device_type ?? 'MEDICAL',
            device_name: item.device_name ?? item.item_name ?? '',
            device_brand: item.device_brand ?? '',
            device_model: item.device_model ?? '',
          },
        }))
      : [emptyLine()],
  )
  const [error, setError] = useState<string | null>(null)
  const [mode, setMode] = useState<'MANUAL' | 'CONVERT'>('MANUAL')
  const [selectedRequestLines, setSelectedRequestLines] = useState<Record<string, string>>({})

  const convertibleQuery = useQuery({
    queryKey: ['convertible-item-request-lines', destinationOutletId],
    queryFn: () =>
      inventoryApi.listConvertibleItemRequestLines({
        outlet_id: destinationOutletId === '' ? '' : destinationOutletId,
      }),
    enabled: mode === 'CONVERT' && !editing && destinationOutletId !== '',
  })
  const pcsUnit = (options?.units ?? []).find((unit) => unit.code.toUpperCase() === 'PCS') ?? (options?.units ?? [])[0]
  const pcsUnitId = pcsUnit?.id ?? 0
  const pcsUnitName = pcsUnit?.name ?? 'PCS'

  const convertMutation = useMutation({
    mutationFn: () => {
      const selected = (convertibleQuery.data ?? []).filter((line) => selectedRequestLines[line.id] !== undefined)
      const destination = (options?.outlets ?? []).find((outlet) => outlet.id === Number(destinationOutletId)) ?? null
      const urgencyRank: Record<string, number> = { NORMAL: 0, URGENT: 1, EMERGENCY: 2 }
      const urgency = selected.reduce(
        (best, line) => ((urgencyRank[line.urgency] ?? 0) > (urgencyRank[best] ?? 0) ? line.urgency : best),
        'NORMAL',
      )
      const neededDates = selected
        .map((line) => line.needed_by_date)
        .filter((value): value is string => Boolean(value))
        .sort()
      const today = todayISO()
      const expectedDate = neededDates.length > 0 && neededDates[0] >= today ? neededDates[0] : today
      return inventoryApi.bulkTriagePurchaseRequest({
        line_ids: Object.keys(selectedRequestLines),
        destination_outlet_id: destinationOutletId === '' ? null : destinationOutletId,
        buyer_company_id: destination?.company_id ?? null,
        requesting_department_id: selected[0]?.requesting_department_id ?? null,
        urgency,
        expected_delivery_date: expectedDate,
        notes: header.notes.trim() || null,
        items: selected.map((line) => ({
          item_request_item_id: line.id,
          quantity: Number(selectedRequestLines[line.id]) || line.quantity_remaining,
        })),
      })
    },
    onSuccess: (result) =>
      onSaved(
        `Permintaan pembelian ${result.purchase_request_number ?? ''} berhasil dibuat dari ${result.line_count} baris permintaan barang.`,
      ),
    onError: (err) => setError(extractErrorMessage(err, 'Gagal mengonversi permintaan barang')),
  })

  const toggleRequestLine = (line: TriageLineRow) => {
    setSelectedRequestLines((current) => {
      const next = { ...current }
      if (next[line.id] !== undefined) {
        delete next[line.id]
      } else {
        next[line.id] = String(line.quantity_remaining)
      }
      return next
    })
  }

  const submit = () => {
    if (mode === 'CONVERT' && !editing) {
      setError(null)
      if (Object.keys(selectedRequestLines).length === 0) {
        setError('Pilih minimal satu baris permintaan barang yang akan dikonversi.')
        return
      }
      convertMutation.mutate()
      return
    }
    setError(null)
    saveMutation.mutate()
  }

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (!header.departmentId) throw new Error('Departemen wajib dipilih.')
      if (!header.companyId) throw new Error('PT pembeli wajib dipilih.')
      if (!destinationOutletId) throw new Error('Cabang tujuan wajib dipilih.')
      if (header.expectedDate && header.expectedDate < todayISO()) {
        throw new Error('Tanggal perlu tiba tidak boleh lebih awal dari hari ini.')
      }
      const payload: PurchaseRequestPayload = {
        requesting_department_id: Number(header.departmentId),
        destination_outlet_id: Number(destinationOutletId),
        buyer_company_id: Number(header.companyId),
        purpose: header.purpose,
        urgency: header.urgency,
        priority: header.priority,
        expected_delivery_date: header.expectedDate || null,
        notes: header.notes.trim() || null,
        items: lines.map((line) => {
          const quantity = Number(line.quantity)
          if (!Number.isFinite(quantity) || quantity <= 0) throw new Error('Kuantitas permintaan harus lebih dari 0.')
          if (line.kind === 'device') {
            const deviceName = line.device.device_name.trim()
            if (!deviceName) throw new Error('Nama perangkat wajib diisi pada setiap baris perangkat.')
            if (!Number.isInteger(quantity) || quantity < 1) throw new Error('Kuantitas perangkat harus bilangan bulat minimal 1.')
            const unitId = Number(line.unitId) || pcsUnitId
            if (!unitId) throw new Error('Satuan perangkat belum tersedia pada master satuan.')
            const devicePayload: PurchaseRequestItemPayload = {
              item_type: 'DEVICE',
              product_id: null,
              ingredient_id: null,
              device_type: line.device.device_type || 'OTHER',
              device_name: deviceName,
              device_brand: line.device.device_brand.trim() || null,
              device_model: line.device.device_model.trim() || null,
              reference_device_id: line.device.reference_device_id,
              unit_id: unitId,
              quantity_requested: quantity,
              buyer_company_id: Number(header.companyId),
              notes: line.notes.trim() || null,
            }
            return devicePayload
          }
          if (!line.item) throw new Error('Setiap baris wajib memilih item.')
          if (!line.unitId) throw new Error('Satuan item wajib dipilih.')
          const itemPayload: PurchaseRequestItemPayload = {
            item_type: line.item.item_type,
            product_id: line.item.product_id,
            ingredient_id: line.item.ingredient_id,
            unit_id: Number(line.unitId),
            quantity_requested: quantity,
            buyer_company_id: Number(header.companyId),
            notes: line.notes.trim() || null,
          }
          return itemPayload
        }),
      }
      if (payload.items.length === 0) throw new Error('Minimal satu item permintaan.')
      return editing ? purchasingApi.updateRequest(editing.id, payload) : purchasingApi.createRequest(payload)
    },
    onSuccess: () => onSaved(editing ? 'Permintaan pembelian berhasil diubah.' : 'Permintaan pembelian berhasil dibuat sebagai draf.'),
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan permintaan pembelian')),
  })

  const updateLine = (key: number, patch: Partial<DraftLine>) =>
    setLines((current) => current.map((line) => (line.key === key ? { ...line, ...patch } : line)))

  return (
    <Modal
      title={editing ? `Ubah ${editing.purchase_request_number}` : 'Buat Permintaan Pembelian'}
      description="Item, satuan, dan kuantitas akan tersimpan sebagai draf sebelum diajukan."
      onClose={onClose}
      width="max-w-5xl"
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            Batal
          </Button>
          <Button
            variant="primary"
            disabled={saveMutation.isPending || convertMutation.isPending}
            onClick={submit}
          >
            {editing ? 'Simpan Perubahan' : mode === 'CONVERT' ? 'Konversi ke Permintaan Pembelian' : 'Simpan Draf'}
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
        {!editing && (
          <div className="grid gap-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-muted)]/40 p-1.5 sm:grid-cols-2">
            <button
              type="button"
              onClick={() => setMode('MANUAL')}
              className={`rounded-lg px-3 py-2 text-xs font-semibold transition ${
                mode === 'MANUAL'
                  ? 'bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-sm'
                  : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              Buat Manual
            </button>
            <button
              type="button"
              onClick={() => setMode('CONVERT')}
              className={`rounded-lg px-3 py-2 text-xs font-semibold transition ${
                mode === 'CONVERT'
                  ? 'bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-sm'
                  : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              Konversi dari Item Request
            </button>
          </div>
        )}
        {(mode === 'MANUAL' || editing) && (
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-3">
          <Field label="Departemen" required>
            <SelectInput value={header.departmentId} onChange={(event) => setHeader({ ...header, departmentId: event.target.value })}>
              <option value="">Pilih departemen</option>
              {(options?.departments ?? []).map((dept) => (
                <option key={dept.id} value={dept.id}>
                  {dept.name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="PT Pembeli" required>
            <SelectInput value={header.companyId} onChange={(event) => setHeader({ ...header, companyId: event.target.value })}>
              <option value="">Pilih perusahaan</option>
              {(options?.companies ?? []).map((company) => (
                <option key={company.id} value={company.id}>
                  {company.name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Cabang Tujuan" required>
            <DebouncedOutletSelect
              valueId={destinationOutletId}
              onChange={(outlet) => setDestinationOutletId(outlet?.id ?? '')}
              placeholder="Pilih cabang tujuan"
              ariaLabel="Cabang Tujuan"
              required
              testId="pr-form-outlet"
            />
          </Field>
          <Field label="Tujuan Permintaan" required>
            <SelectInput value={header.purpose} onChange={(event) => setHeader({ ...header, purpose: event.target.value })}>
              {Object.entries(PURPOSE_LABELS).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Urgensi" required>
            <SelectInput value={header.urgency} onChange={(event) => setHeader({ ...header, urgency: event.target.value })}>
              {Object.entries(URGENCY_LABELS).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Prioritas" required>
            <SelectInput value={header.priority} onChange={(event) => setHeader({ ...header, priority: event.target.value })}>
              {Object.entries(PRIORITY_LABELS).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Perlu Tiba" hint="Tidak boleh lebih awal dari hari ini.">
            <TextInput
              type="date"
              min={todayISO()}
              aria-label="Tanggal perlu tiba"
              value={header.expectedDate}
              onChange={(event) => setHeader({ ...header, expectedDate: event.target.value })}
            />
          </Field>
          <div className="md:col-span-2 lg:col-span-2">
            <Field label="Catatan">
              <TextInput value={header.notes} onChange={(event) => setHeader({ ...header, notes: event.target.value })} placeholder="Keterangan tambahan (opsional)" />
            </Field>
          </div>
        </div>
        )}

        {mode === 'CONVERT' && !editing ? (
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <h3 className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Baris Permintaan Barang yang Dapat Dikonversi</h3>
              <Badge tone="info">{Object.keys(selectedRequestLines).length} dipilih</Badge>
            </div>
            <div className="grid gap-3 md:grid-cols-2">
              <Field label="Cabang Tujuan Permintaan Pembelian">
                <DebouncedOutletSelect
                  valueId={destinationOutletId}
                  onChange={(outlet) => setDestinationOutletId(outlet?.id ?? '')}
                  placeholder="Pilih cabang tujuan"
                  ariaLabel="Cabang tujuan konversi permintaan"
                  testId="pr-convert-outlet"
                />
              </Field>
              <Field label="Catatan">
                <TextInput value={header.notes} onChange={(event) => setHeader({ ...header, notes: event.target.value })} placeholder="Keterangan tambahan (opsional)" />
              </Field>
            </div>
            {convertibleQuery.isLoading ? (
              <LoadingBlock label="Memuat baris permintaan barang..." />
            ) : (convertibleQuery.data ?? []).length === 0 ? (
              <p className="rounded-lg border border-[var(--border-card)] px-3 py-6 text-center text-xs text-[var(--text-secondary)]">
                Tidak ada baris permintaan barang yang masih memiliki sisa.
              </p>
            ) : (
              <div className="overflow-hidden rounded-xl border border-[var(--border-card)]">
                <table className="w-full border-collapse text-left text-xs">
                  <thead>
                    <tr className="bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                      <th className="w-10 px-3 py-2.5">Pilih</th>
                      <th className="px-3 py-2.5">Permintaan</th>
                      <th className="px-3 py-2.5">Item</th>
                      <th className="px-3 py-2.5">Cabang</th>
                      <th className="px-3 py-2.5 text-right">Sisa yang Dikonversi</th>
                    </tr>
                  </thead>
                  <tbody>
                    {(convertibleQuery.data ?? []).map((line) => {
                      const checked = selectedRequestLines[line.id] !== undefined
                      return (
                        <tr key={line.id} className="border-t border-[var(--border-card)]">
                          <td className="px-3 py-2.5">
                            <input
                              type="checkbox"
                              aria-label={`Konversi ${line.item_name} dari ${line.item_request_number}`}
                              checked={checked}
                              onChange={() => toggleRequestLine(line)}
                              className="h-4 w-4 cursor-pointer rounded border-slate-300"
                            />
                          </td>
                          <td className="px-3 py-2.5 font-mono text-[11px]">{line.item_request_number}</td>
                          <td className="px-3 py-2.5">
                            <span className="font-semibold">{line.item_name}</span>
                            <span className="mt-0.5 block font-mono text-[10px] text-[var(--text-secondary)]">{line.item_code}</span>
                          </td>
                          <td className="px-3 py-2.5 text-[var(--text-secondary)]">{line.requesting_outlet_name}</td>
                          <td className="px-3 py-2.5 text-right font-semibold">{formatQty(line.quantity_remaining)} {line.unit_code}</td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        ) : (
        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <h3 className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Item Permintaan</h3>
            <div className="flex flex-wrap gap-2">
              <Button variant="secondary" onClick={() => setLines((current) => [...current, emptyLine('item')])}>
                <Plus className="h-3.5 w-3.5" />
                Tambah Barang
              </Button>
              <Button variant="secondary" onClick={() => setLines((current) => [...current, emptyLine('device')])}>
                <Plus className="h-3.5 w-3.5" />
                Tambah Perangkat
              </Button>
            </div>
          </div>
          {lines.map((line, index) => {
            if (line.kind === 'device') {
              const updateDevice = (patch: Partial<DraftDeviceSpec>) =>
                updateLine(line.key, { device: { ...line.device, ...patch } })
              return (
                <div key={line.key} className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)]/40 p-3">
                  <div className="mb-2 flex items-center justify-between">
                    <Badge tone="info">Perangkat / Alat Klinik</Badge>
                    <Button
                      variant="ghost"
                      disabled={lines.length === 1}
                      onClick={() => setLines((current) => current.filter((row) => row.key !== line.key))}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                  <div className="grid gap-2 lg:grid-cols-12 lg:items-end">
                    <div className="lg:col-span-4">
                      <Field label="Spesifikasi Acuan">
                        <DebouncedDeviceSelect
                          mode="spec"
                          valueId={line.device.reference_device_id}
                          onChange={(reference) => {
                            if (!reference) {
                              updateDevice({ reference_device_id: null })
                              return
                            }
                            updateDevice({
                              reference_device_id: reference.id,
                              device_type: reference.device_type || 'MEDICAL',
                              device_name: reference.device_name || '',
                              device_brand: reference.brand ?? '',
                              device_model: reference.model_name ?? '',
                            })
                          }}
                          placeholder="Tulis spesifikasi baru atau cari perangkat..."
                          ariaLabel={`Spesifikasi acuan perangkat baris ${index + 1}`}
                          testId={`pr-device-ref-${index + 1}`}
                        />
                      </Field>
                    </div>
                    <div className="lg:col-span-2">
                      <Field label="Jenis Perangkat">
                        <SelectInput
                          aria-label={`Jenis perangkat baris ${index + 1}`}
                          value={line.device.device_type}
                          onChange={(event) => updateDevice({ device_type: event.target.value })}
                        >
                          {DEVICE_TYPE_OPTIONS.map((option) => (
                            <option key={option.value} value={option.value}>
                              {option.label}
                            </option>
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
                      <Field label="Jumlah" required>
                        <TextInput
                          aria-label={`Jumlah perangkat baris ${index + 1}`}
                          type="number"
                          min={1}
                          step={1}
                          value={line.quantity}
                          onChange={(event) => updateLine(line.key, { quantity: event.target.value })}
                        />
                      </Field>
                    </div>
                    <div className="lg:col-span-1">
                      <Field label="Merek">
                        <TextInput
                          aria-label={`Merek perangkat baris ${index + 1}`}
                          value={line.device.device_brand}
                          onChange={(event) => updateDevice({ device_brand: event.target.value })}
                        />
                      </Field>
                    </div>
                    <div className="lg:col-span-1">
                      <Field label="Model">
                        <TextInput
                          aria-label={`Model perangkat baris ${index + 1}`}
                          value={line.device.device_model}
                          onChange={(event) => updateDevice({ device_model: event.target.value })}
                        />
                      </Field>
                    </div>
                    <div className="lg:col-span-12">
                      <Field label="Catatan Baris">
                        <TextInput
                          value={line.notes}
                          onChange={(event) => updateLine(line.key, { notes: event.target.value })}
                          placeholder="Opsional, misalnya kebutuhan ruangan atau kelengkapan"
                        />
                      </Field>
                    </div>
                    <div className="lg:col-span-12">
                      <p className="text-[11px] text-[var(--text-secondary)]">
                        Satuan perangkat otomatis <span className="font-semibold text-[var(--text-primary)]">{pcsUnitName}</span> · kuantitas dalam unit utuh.
                      </p>
                    </div>
                  </div>
                </div>
              )
            }
            return (
              <div
                key={line.key}
                className="grid gap-2 border-b border-[var(--border-card)] pb-3 last:border-b-0 last:pb-0 md:grid-cols-12"
              >
              <div className="md:col-span-5">
                <Field label={`Item ${index + 1}`} required>
                  <DebouncedItemSelect
                    outletId={destinationOutletId}
                    value={line.item}
                    onChange={(item) =>
                      updateLine(line.key, {
                        item,
                        unitId: item ? String(item.unit_id) : '',
                        unitName: item ? item.unit_name : '',
                      })
                    }
                    ariaLabel={`Pilih item baris ${index + 1}`}
                  />
                </Field>
              </div>
              <div className="md:col-span-2">
                <Field label="Satuan" required>
                  <SelectInput
                    value={line.unitId}
                    onChange={(event) => {
                      const unitId = event.target.value
                      const chosen = unitChoices(line).find((choice) => String(choice.id) === unitId)
                      updateLine(line.key, { unitId, unitName: chosen?.name ?? line.unitName })
                    }}
                  >
                    <option value="">Satuan</option>
                    {unitChoices(line).map((choice) => (
                      <option key={choice.id} value={choice.id}>
                        {choice.name}
                      </option>
                    ))}
                  </SelectInput>
                </Field>
              </div>
              <div className="md:col-span-2">
                <Field label="Kuantitas" required>
                  <TextInput
                    type="number"
                    min="0"
                    step="any"
                    aria-label={`Kuantitas item ${index + 1}`}
                    value={line.quantity}
                    onChange={(event) => updateLine(line.key, { quantity: event.target.value })}
                  />
                </Field>
              </div>
              <div className="md:col-span-3">
                <Field label="Catatan Baris">
                  <TextInput value={line.notes} onChange={(event) => updateLine(line.key, { notes: event.target.value })} placeholder="Opsional" />
                </Field>
              </div>
              <div className="flex items-end md:col-span-12">
                <Button variant="ghost" disabled={lines.length === 1} onClick={() => setLines((current) => current.filter((row) => row.key !== line.key))}>
                  <Trash2 className="h-3.5 w-3.5" />
                  Hapus Baris
                </Button>
              </div>
              </div>
            )
          })}
        </div>
        )}
      </div>
    </Modal>
  )
}

/**
 * Satuan yang tersedia untuk satu baris. Satuan tersimpan pada dokumen lama tetap
 * ditampilkan walaupun daftar konversi belum termuat, agar dropdown tidak kosong.
 */
function unitChoices(line: DraftLine): Array<{ id: number; name: string }> {
  const choices: Array<{ id: number; name: string }> = []
  if (line.item) {
    choices.push({ id: line.item.unit_id, name: line.item.unit_name })
    for (const conversion of line.item.conversions ?? []) {
      choices.push({ id: conversion.unit_id, name: conversion.unit_name })
    }
  }
  if (line.unitId && line.unitName && !choices.some((choice) => String(choice.id) === line.unitId)) {
    choices.push({ id: Number(line.unitId), name: line.unitName })
  }
  return choices
}
