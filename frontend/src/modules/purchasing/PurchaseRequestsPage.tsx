import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CheckCircle2, ClipboardList, FileCheck2, Pencil, Plus, Search, Send, Trash2, XCircle } from 'lucide-react'
import { useEffect, useState } from 'react'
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
import { formatDateTime } from '../catalog/format'
import { DebouncedItemSelect } from '../inventory/ItemPicker'
import { nextSortState, SortableHeader } from '../inventory/SortableHeader'
import type { SearchItem } from '../inventory/types'
import { purchasingApi } from './api'
import { Modal, Pagination } from './components'
import {
  formatDateTimeID,
  formatQty,
  PRIORITY_LABELS,
  PURPOSE_LABELS,
  requestStatusLabel,
  requestStatusTone,
  URGENCY_LABELS,
} from './format'
import type { PurchaseRequestFilter, PurchaseRequestItemPayload, PurchaseRequestPayload, PurchaseRequestRow } from './types'

const PAGE_SIZE = 20

interface DraftLine {
  key: number
  item: SearchItem | null
  unitId: string
  quantity: string
  notes: string
}

let lineSeq = 1
function emptyLine(): DraftLine {
  return { key: lineSeq++, item: null, unitId: '', quantity: '', notes: '' }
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
  const { activeOutletId } = useAuth()
  const queryClient = useQueryClient()

  const [departmentId, setDepartmentId] = useState<number | ''>('')
  const [urgency, setUrgency] = useState('')
  const [status, setStatus] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<'asc' | 'desc' | ''>('')
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<PurchaseRequestRow | null>(null)
  const [detail, setDetail] = useState<PurchaseRequestRow | null>(null)
  const [rejectTarget, setRejectTarget] = useState<PurchaseRequestRow | null>(null)
  const [reason, setReason] = useState('')
  const [banner, setBanner] = useState<{ tone: 'success' | 'error'; text: string } | null>(null)

  const optionsQuery = useQuery({ queryKey: ['purchasing-options'], queryFn: purchasingApi.options })
  const options = optionsQuery.data

  const filter: PurchaseRequestFilter = {
    search,
    outlet_id: activeOutletId ?? '',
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
  }

  const notify = (tone: 'success' | 'error', text: string) => setBanner({ tone, text })

  const actionMutation = useMutation({
    mutationFn: async (action: { type: 'submit' | 'approve1' | 'approve2' | 'cancel'; row: PurchaseRequestRow }) => {
      switch (action.type) {
        case 'submit':
          return purchasingApi.submitRequest(action.row.id)
        case 'approve1':
          return purchasingApi.approveRequestLevel1(action.row.id)
        case 'approve2':
          return purchasingApi.approveRequestLevel2(action.row.id)
        default:
          return purchasingApi.cancelRequest(action.row.id)
      }
    },
    onSuccess: (_res, action) => {
      const labels = { submit: 'diajukan', approve1: 'disetujui tingkat pertama', approve2: 'disetujui penuh', cancel: 'dibatalkan' }
      notify('success', `Permintaan ${action.row.purchase_request_number} berhasil ${labels[action.type]}.`)
      invalidate()
    },
    onError: (err) => notify('error', extractErrorMessage(err, 'Aksi permintaan pembelian gagal')),
  })

  const rejectMutation = useMutation({
    mutationFn: () => purchasingApi.rejectRequest(rejectTarget!.id, reason.trim()),
    onSuccess: () => {
      notify('success', 'Permintaan pembelian ditolak dengan alasan tercatat.')
      setRejectTarget(null)
      setReason('')
      invalidate()
    },
    onError: (err) => notify('error', extractErrorMessage(err, 'Gagal menolak permintaan pembelian')),
  })

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setDepartmentId('')
    setUrgency('')
    setStatus('')
    setDateFrom('')
    setDateTo('')
    setSearch('')
    setSortBy('')
    setSortDir('')
    setPage(1)
  }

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

      {banner && (
        <Alert tone={banner.tone} onClose={() => setBanner(null)}>
          {banner.text}
        </Alert>
      )}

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
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.department_name}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.outlet_name}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDateTime(row.created_at)}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDateTimeID(row.expected_delivery_date)}</td>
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
                            <Button variant="ghost" onClick={() => { setEditing(row); setFormOpen(true) }}>
                              <Pencil className="h-3.5 w-3.5" />
                              Ubah
                            </Button>
                            <Button variant="primary" disabled={actionMutation.isPending} onClick={() => actionMutation.mutate({ type: 'submit', row })}>
                              <Send className="h-3.5 w-3.5" />
                              Ajukan
                            </Button>
                          </PermissionGuard>
                        )}
                        {row.status === 'SUBMITTED' && !row.approval_level_1_at && (
                          <PermissionGuard permission="purchasing:request:approve_l1">
                            <Button variant="primary" disabled={actionMutation.isPending} onClick={() => actionMutation.mutate({ type: 'approve1', row })}>
                              <CheckCircle2 className="h-3.5 w-3.5" />
                              Setujui L1
                            </Button>
                          </PermissionGuard>
                        )}
                        {row.status === 'SUBMITTED' && row.approval_level_1_at && !row.approval_level_2_at && (
                          <PermissionGuard permission="purchasing:request:approve_l2">
                            <Button variant="primary" disabled={actionMutation.isPending} onClick={() => actionMutation.mutate({ type: 'approve2', row })}>
                              <FileCheck2 className="h-3.5 w-3.5" />
                              Setujui Final
                            </Button>
                          </PermissionGuard>
                        )}
                        {row.status === 'SUBMITTED' && (
                          <PermissionGuard permission="purchasing:request:approve_l1">
                            <Button variant="danger" onClick={() => { setRejectTarget(row); setReason('') }}>
                              <XCircle className="h-3.5 w-3.5" />
                              Tolak
                            </Button>
                          </PermissionGuard>
                        )}
                        {(row.status === 'DRAFT' || row.status === 'SUBMITTED') && (
                          <PermissionGuard permission="purchasing:request:create">
                            <Button variant="ghost" disabled={actionMutation.isPending} onClick={() => actionMutation.mutate({ type: 'cancel', row })}>
                              <Trash2 className="h-3.5 w-3.5" />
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
        <RequestFormModal
          editing={editing}
          outletId={activeOutletId}
          onClose={() => setFormOpen(false)}
          onSaved={(text) => {
            setFormOpen(false)
            notify('success', text)
            invalidate()
          }}
          options={options}
        />
      )}

      {detail && <RequestDetailModal row={detail} onClose={() => setDetail(null)} />}

      {rejectTarget && (
        <Modal
          title={`Tolak ${rejectTarget.purchase_request_number}`}
          description="Alasan penolakan wajib diisi dan akan tercatat pada jejak audit."
          onClose={() => setRejectTarget(null)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setRejectTarget(null)}>
                Batal
              </Button>
              <Button
                variant="danger"
                disabled={!reason.trim() || rejectMutation.isPending}
                onClick={() => rejectMutation.mutate()}
              >
                Tolak Permintaan
              </Button>
            </>
          }
        >
          <Field label="Alasan Penolakan" required>
            <TextArea rows={4} value={reason} onChange={(event) => setReason(event.target.value)} placeholder="Contoh: anggaran bulan ini belum tersedia." />
          </Field>
        </Modal>
      )}
    </div>
  )
}

function RequestDetailModal({ row, onClose }: { row: PurchaseRequestRow; onClose: () => void }) {
  const detailQuery = useQuery({ queryKey: ['purchasing-request', row.id], queryFn: () => purchasingApi.getRequest(row.id) })
  const request = detailQuery.data ?? row
  return (
    <Modal
      title={request.purchase_request_number}
      description={`${request.department_name} → ${request.outlet_name} · ${request.company_name}`}
      onClose={onClose}
      width="max-w-4xl"
      footer={<Button variant="secondary" onClick={onClose}>Tutup</Button>}
    >
      <div className="space-y-4">
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <Info label="Status" value={requestStatusLabel(request.status)} />
          <Info label="Tujuan" value={PURPOSE_LABELS[request.purpose] ?? request.purpose} />
          <Info label="Urgensi" value={URGENCY_LABELS[request.urgency] ?? request.urgency} />
          <Info label="Prioritas" value={PRIORITY_LABELS[request.priority] ?? request.priority} />
          <Info label="Pemohon" value={request.requester_name} />
          <Info label="Perlu Tiba" value={formatDateTimeID(request.expected_delivery_date)} />
          <Info label="Persetujuan 1" value={request.approval_level_1_by_name ?? 'Belum disetujui'} />
          <Info label="Persetujuan 2" value={request.approval_level_2_by_name ?? 'Belum disetujui'} />
        </div>
        {request.rejection_reason && <Alert tone="error">Alasan penolakan: {request.rejection_reason}</Alert>}
        {request.notes && <p className="text-xs text-[var(--text-secondary)]">Catatan: {request.notes}</p>}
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
                {(request.items ?? []).map((item) => (
                  <tr key={item.id} className="border-b border-[var(--border-card)] last:border-b-0">
                    <td className="px-3 py-2.5">
                      <p className="text-xs font-semibold text-[var(--text-primary)]">{item.item_name}</p>
                      <p className="font-mono text-[10px] text-[var(--text-secondary)]">{item.item_code}</p>
                    </td>
                    <td className="px-3 py-2.5 text-xs text-[var(--text-secondary)]">{item.unit_name}</td>
                    <td className="px-3 py-2.5 text-right text-xs font-semibold">{formatQty(item.quantity_requested)}</td>
                    <td className="px-3 py-2.5 text-right text-xs">{formatQty(item.quantity_ordered)}</td>
                    <td className="px-3 py-2.5 text-right text-xs">{formatQty(item.remaining_quantity)}</td>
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

function Info({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-2">
      <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">{label}</p>
      <p className="mt-0.5 text-xs font-semibold text-[var(--text-primary)]">{value}</p>
    </div>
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
  const outletCompanyId = options?.outlets.find((outlet) => outlet.id === outletId)?.company_id ?? null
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
          item: {
            item_type: item.item_type,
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
          quantity: String(item.quantity_requested),
          notes: item.notes ?? '',
        }))
      : [emptyLine()],
  )
  const [error, setError] = useState<string | null>(null)

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (!header.departmentId) throw new Error('Departemen wajib dipilih.')
      if (!header.companyId) throw new Error('PT pembeli wajib dipilih.')
      if (!outletId) throw new Error('Cabang tujuan belum dipilih pada sesi aktif.')
      const payload: PurchaseRequestPayload = {
        requesting_department_id: Number(header.departmentId),
        destination_outlet_id: outletId,
        buyer_company_id: Number(header.companyId),
        purpose: header.purpose,
        urgency: header.urgency,
        priority: header.priority,
        expected_delivery_date: header.expectedDate || null,
        notes: header.notes.trim() || null,
        items: lines.map((line) => {
          if (!line.item) throw new Error('Setiap baris wajib memilih item.')
          if (!line.unitId) throw new Error('Satuan item wajib dipilih.')
          const quantity = Number(line.quantity)
          if (!Number.isFinite(quantity) || quantity <= 0) throw new Error('Kuantitas permintaan harus lebih dari 0.')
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
            disabled={saveMutation.isPending}
            onClick={() => {
              setError(null)
              saveMutation.mutate()
            }}
          >
            {editing ? 'Simpan Perubahan' : 'Simpan Draf'}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {error && <Alert tone="error">{error}</Alert>}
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
          <Field label="Cabang Tujuan" hint="Mengikuti cabang aktif pada sesi Anda.">
            <TextInput value={(options?.outlets ?? []).find((outlet) => outlet.id === outletId)?.name ?? 'Cabang aktif'} disabled />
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
          <Field label="Perlu Tiba">
            <TextInput type="date" value={header.expectedDate} onChange={(event) => setHeader({ ...header, expectedDate: event.target.value })} />
          </Field>
          <div className="md:col-span-2 lg:col-span-2">
            <Field label="Catatan">
              <TextInput value={header.notes} onChange={(event) => setHeader({ ...header, notes: event.target.value })} placeholder="Keterangan tambahan (opsional)" />
            </Field>
          </div>
        </div>

        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <h3 className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Item Permintaan</h3>
            <Button variant="secondary" onClick={() => setLines((current) => [...current, emptyLine()])}>
              <Plus className="h-3.5 w-3.5" />
              Tambah Item
            </Button>
          </div>
          {lines.map((line, index) => (
            <div key={line.key} className="grid gap-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-3 md:grid-cols-12">
              <div className="md:col-span-6">
                <Field label={`Item ${index + 1}`} required>
                  <DebouncedItemSelect
                    outletId={outletId ?? ''}
                    value={line.item}
                    onChange={(item) => updateLine(line.key, { item, unitId: item ? String(item.unit_id) : '' })}
                    ariaLabel={`Pilih item baris ${index + 1}`}
                  />
                </Field>
              </div>
              <div className="md:col-span-2">
                <Field label="Satuan" required>
                  <SelectInput value={line.unitId} onChange={(event) => updateLine(line.key, { unitId: event.target.value })}>
                    <option value="">Satuan</option>
                    {line.item && (
                      <>
                        <option value={line.item.unit_id}>{line.item.unit_name}</option>
                        {(line.item.conversions ?? []).map((conversion) => (
                          <option key={conversion.unit_id} value={conversion.unit_id}>
                            {conversion.unit_name}
                          </option>
                        ))}
                      </>
                    )}
                  </SelectInput>
                </Field>
              </div>
              <div className="md:col-span-2">
                <Field label="Kuantitas" required>
                  <TextInput type="number" min="0" step="any" value={line.quantity} onChange={(event) => updateLine(line.key, { quantity: event.target.value })} />
                </Field>
              </div>
              <div className="flex items-end md:col-span-2">
                <Button variant="ghost" disabled={lines.length === 1} onClick={() => setLines((current) => current.filter((row) => row.key !== line.key))}>
                  <Trash2 className="h-3.5 w-3.5" />
                  Hapus
                </Button>
              </div>
            </div>
          ))}
        </div>
      </div>
    </Modal>
  )
}
