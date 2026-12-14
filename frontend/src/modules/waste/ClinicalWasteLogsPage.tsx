import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AlertTriangle, Clock, PackageCheck, Plus, Search, Trash2, Truck } from 'lucide-react'
import { useEffect, useState } from 'react'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { useAuth } from '../../contexts/auth-context'
import { formatDate } from '../catalog/format'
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
import { ConfirmActionModal } from '../purchasing/components/ConfirmActionModal'
import { usePurchasingToast } from '../purchasing/components/ToastNotification'
import { wasteApi } from './api'
import {
  CLINICAL_STATUS_LABELS,
  clinicalStatusTone,
  CONTAINER_TYPE_LABELS,
  formatDateTimeID,
  formatKg,
  formatQty,
  labelOf,
  SOURCE_TYPE_LABELS,
} from './format'
import type { ClinicalWasteLogRow, ClinicalWasteLogSummary, WasteOptions } from './types'

const PAGE_SIZE = 20

function emptySummary(): ClinicalWasteLogSummary {
  return {
    active_weight: 0,
    near_deadline_count: 0,
    ready_for_pickup_count: 0,
    handed_over_weight: 0,
    total_active_logs: 0,
  }
}

function countdownBadge(row: ClinicalWasteLogRow) {
  if (row.status === 'HANDED_OVER' || row.status === 'CERTIFIED_DESTROYED') {
    return <Badge tone="success">Sudah terangkut</Badge>
  }
  if (row.status === 'SCHEDULED_FOR_PICKUP') {
    return <Badge tone="info">Terjadwal diangkut</Badge>
  }
  if (row.days_remaining <= 0) {
    return <Badge tone="danger">Melewati batas simpan</Badge>
  }
  if (row.days_remaining <= 3) {
    return <Badge tone="warning">Sisa {row.days_remaining} hari</Badge>
  }
  return <Badge tone="success">Sisa {row.days_remaining} hari</Badge>
}

export function ClinicalWasteLogsPage() {
  const { activeOutletId } = useAuth()
  const toast = usePurchasingToast()
  const queryClient = useQueryClient()

  const [outletId, setOutletId] = useState<number | ''>(() => activeOutletId ?? '')
  const [categoryId, setCategoryId] = useState('')
  const [status, setStatus] = useState('')
  const [sourceType, setSourceType] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [searchInput, setSearchInput] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<SortDirection | ''>('')
  const [createOpen, setCreateOpen] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<ClinicalWasteLogRow | null>(null)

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
    waste_category_id: categoryId,
    status,
    source_type: sourceType,
    date_from: dateFrom,
    date_to: dateTo,
    search,
    page,
    limit: PAGE_SIZE,
    sort_by: sortBy,
    sort_dir: sortDir,
  }

  const listQuery = useQuery({
    queryKey: ['waste-clinical-logs', filter],
    queryFn: () => wasteApi.listClinicalLogs(filter),
  })

  const rows = listQuery.data?.items ?? []
  const summary = listQuery.data?.summary ?? emptySummary()
  const total = listQuery.data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  const deleteMutation = useMutation({
    mutationFn: (id: string) => wasteApi.deleteClinicalLog(id),
    onSuccess: () => {
      toast.success('Catatan timbulan limbah berhasil dihapus.')
      setDeleteTarget(null)
      void queryClient.invalidateQueries({ queryKey: ['waste-clinical-logs'] })
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Gagal menghapus timbulan limbah')),
  })

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setOutletId(activeOutletId ?? '')
    setCategoryId('')
    setStatus('')
    setSourceType('')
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
        title="Buku TPS Limbah Medis B3"
        description="Catat timbulan limbah medis B3 di Tempat Penyimpanan Sementara (TPS) setiap cabang, pantau batas masa simpan KLHK, dan siapkan pengangkutan oleh transporter berizin."
        actions={
          <PermissionGuard permission="waste:log:create">
            <Button variant="primary" onClick={() => setCreateOpen(true)} data-testid="create-clinical-log">
              <Plus className="h-3.5 w-3.5" />
              Catat Timbulan Manual
            </Button>
          </PermissionGuard>
        }
      />

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard
          label="Total Berat TPS Aktif"
          value={formatKg(summary.active_weight)}
          subtext={`${summary.total_active_logs} catatan tersimpan`}
          tone="primary"
        />
        <StatCard
          label="Mendekati Batas Simpan"
          value={String(summary.near_deadline_count)}
          subtext={summary.near_deadline_count > 0 ? '≤ 3 hari menuju batas' : 'Semua aman'}
          tone={summary.near_deadline_count > 0 ? 'warning' : 'success'}
        />
        <StatCard
          label="Siap Diangkut"
          value={String(summary.ready_for_pickup_count)}
          subtext="Tersimpan lebih dari 1 hari"
          tone={summary.ready_for_pickup_count > 0 ? 'info' : 'neutral'}
        />
        <StatCard
          label="Total Terangkut Bulan Ini"
          value={formatKg(summary.handed_over_weight)}
          subtext="Diserahterimakan / bersertifikat"
          tone="success"
        />
      </div>

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-2">
            <Field label="Cabang">
              <SelectInput
                aria-label="Filter cabang TPS limbah"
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
          <div className="lg:col-span-3">
            <Field label="Kategori Limbah">
              <SelectInput
                aria-label="Filter kategori limbah"
                value={categoryId}
                onChange={(event) => {
                  setCategoryId(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua kategori</option>
                {(optionsQuery.data?.categories ?? []).map((category) => (
                  <option key={category.id} value={category.id}>
                    {category.category_code} · {category.category_name}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Status">
              <SelectInput
                aria-label="Filter status TPS limbah"
                value={status}
                onChange={(event) => {
                  setStatus(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua status</option>
                {Object.entries(CLINICAL_STATUS_LABELS).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Sumber Timbulan">
              <SelectInput
                aria-label="Filter sumber timbulan"
                value={sourceType}
                onChange={(event) => {
                  setSourceType(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua sumber</option>
                {Object.entries(SOURCE_TYPE_LABELS).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-1">
            <Field label="Dari">
              <TextInput
                type="date"
                aria-label="Filter timbulan dari tanggal"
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
                aria-label="Filter timbulan sampai tanggal"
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
                  placeholder="Nomor buku TPS, nomor dokumen sumber, atau catatan..."
                  className="pl-10"
                  aria-label="Cari catatan TPS limbah"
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

      {listQuery.isError && <Alert tone="error">{extractErrorMessage(listQuery.error, 'Gagal memuat buku TPS limbah')}</Alert>}

      {listQuery.isLoading ? (
        <LoadingBlock label="Memuat buku TPS limbah..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={PackageCheck}
          title="Belum ada timbulan di TPS"
          description="Timbulan dari pemusnahan stok yang disetujui otomatis tercatat di sini, atau catat timbulan media medis bekas secara manual."
          action={
            <PermissionGuard permission="waste:log:create">
              <Button variant="primary" onClick={() => setCreateOpen(true)}>
                <Plus className="h-3.5 w-3.5" />
                Catat Timbulan Manual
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
                  <SortableHeader column="waste_log_number" label="Nomor Buku TPS" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="category" label="Kategori Limbah" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="outlet_name" label="Cabang" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="weight_kilogram" label="Berat" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="container_count" label="Kemasan" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="generated_at" label="Ditimbulkan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="storage_deadline_at" label="Batas Simpan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="status" label="Status & Hitung Mundur" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                    <td className="px-3 py-3">
                      <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.waste_log_number}</p>
                      <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{row.source_type_label}</p>
                      {row.source_document_number && (
                        <p className="mt-0.5 font-mono text-[10px] text-[var(--text-secondary)]">{row.source_document_number}</p>
                      )}
                    </td>
                    <td className="px-3 py-3 text-xs">
                      <p className="font-semibold text-[var(--text-primary)]">{row.waste_category_name}</p>
                      <p className="mt-0.5 font-mono text-[10px] text-[var(--text-secondary)]">{row.waste_category_code}</p>
                      <Badge tone={row.hazard_label === 'Infeksius' ? 'danger' : 'warning'}>{row.hazard_label}</Badge>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.outlet_name}</td>
                    <td className="px-3 py-3 text-right text-xs font-semibold">{formatKg(row.weight_kilogram)}</td>
                    <td className="px-3 py-3 text-right text-xs">
                      {formatQty(row.container_count)}
                      <span className="mt-0.5 block text-[10px] text-[var(--text-secondary)]">{row.container_type_label}</span>
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDateTimeID(row.generated_at)}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDate(row.storage_deadline_at)}</td>
                    <td className="px-3 py-3">
                      <div className="flex flex-col items-start gap-1">
                        <Badge tone={clinicalStatusTone(row.status, row.days_remaining)}>
                          {labelOf(CLINICAL_STATUS_LABELS, row.status)}
                        </Badge>
                        {countdownBadge(row)}
                        {row.manifest_number && (
                          <span className="font-mono text-[10px] text-[var(--text-secondary)]">{row.manifest_number}</span>
                        )}
                      </div>
                    </td>
                    <td className="px-3 py-3">
                      <div className="flex justify-end">
                        {row.status === 'STORED_IN_TPS' && (
                          <PermissionGuard permission="waste:log:create">
                            <Button variant="ghost" aria-label={`Hapus ${row.waste_log_number}`} onClick={() => setDeleteTarget(row)}>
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
          <Pagination page={page} totalPages={totalPages} totalItems={total} onChange={setPage} />
        </div>
      )}

      {createOpen && optionsQuery.data && (
        <ClinicalLogFormModal
          options={optionsQuery.data}
          defaultOutletId={outletId === '' ? (activeOutletId ?? 0) : outletId}
          onClose={() => setCreateOpen(false)}
          onSaved={() => {
            setCreateOpen(false)
            toast.success('Timbulan limbah berhasil dicatat ke Buku TPS.')
            void queryClient.invalidateQueries({ queryKey: ['waste-clinical-logs'] })
          }}
          onError={(message) => toast.error(message)}
        />
      )}

      {deleteTarget && (
        <ConfirmActionModal
          title="Hapus Catatan Timbulan TPS"
          description={`Catatan ${deleteTarget.waste_log_number} seberat ${formatKg(deleteTarget.weight_kilogram)} akan dihapus dari buku TPS.`}
          confirmLabel="Hapus Catatan"
          tone="danger"
          loading={deleteMutation.isPending}
          onCancel={() => setDeleteTarget(null)}
          onConfirm={() => deleteMutation.mutate(deleteTarget.id)}
        />
      )}
    </div>
  )
}

function ClinicalLogFormModal({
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
  const [categoryId, setCategoryId] = useState(options.categories[0]?.id ?? '')
  const [weight, setWeight] = useState('')
  const [containerCount, setContainerCount] = useState('1')
  const [containerType, setContainerType] = useState('YELLOW_BIOHAZARD_BAG')
  const [storageLocation, setStorageLocation] = useState('TPS-01')
  const [generatedAt, setGeneratedAt] = useState('')
  const [notes, setNotes] = useState('')
  const [localError, setLocalError] = useState<string | null>(null)

  const saveMutation = useMutation({
    mutationFn: async () => {
      const weightValue = Number(weight)
      const containers = Number(containerCount)
      if (!outletId) throw new Error('Cabang wajib dipilih.')
      if (!categoryId) throw new Error('Kategori limbah wajib dipilih.')
      if (!Number.isFinite(weightValue) || weightValue <= 0) throw new Error('Berat timbulan harus lebih dari nol.')
      if (!Number.isFinite(containers) || containers <= 0) throw new Error('Jumlah kemasan minimal 1.')
      await wasteApi.createClinicalLog({
        outlet_id: outletId,
        waste_category_id: categoryId,
        source_type: 'MANUAL_TPS_ENTRY',
        source_document_id: null,
        source_document_number: null,
        weight_kilogram: weightValue,
        container_count: containers,
        container_type: containerType,
        storage_location_code: storageLocation.trim() || null,
        generated_at: generatedAt ? new Date(`${generatedAt}T08:00:00`).toISOString() : null,
        notes: notes.trim() || null,
      })
    },
    onSuccess: () => onSaved(),
    onError: (err) => {
      const message = extractErrorMessage(err, 'Gagal mencatat timbulan limbah')
      setLocalError(message)
      onError(message)
    },
  })

  return (
    <Modal
      title="Catat Timbulan Limbah TPS"
      description="Catat limbah medis B3 yang dihasilkan cabang. Batas masa simpan dihitung otomatis dari kategori KLHK."
      onClose={onClose}
      footer={
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose} disabled={saveMutation.isPending}>
            Batal
          </Button>
          <Button variant="primary" onClick={() => saveMutation.mutate()} disabled={saveMutation.isPending}>
            {saveMutation.isPending ? 'Menyimpan...' : 'Simpan Timbulan'}
          </Button>
        </div>
      }
    >
      <div className="space-y-3">
        {localError && <Alert tone="error">{localError}</Alert>}
        <div className="grid gap-3 md:grid-cols-2">
          <Field label="Cabang" required>
            <SelectInput aria-label="Cabang timbulan limbah" value={outletId} onChange={(event) => setOutletId(Number(event.target.value))}>
              <option value={0}>Pilih cabang</option>
              {options.outlets.map((outlet) => (
                <option key={outlet.id} value={outlet.id}>
                  {outlet.name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Kategori Limbah B3" required>
            <SelectInput
              aria-label="Kategori limbah timbulan"
              value={categoryId}
              onChange={(event) => setCategoryId(event.target.value)}
            >
              <option value="">Pilih kategori</option>
              {options.categories.map((category) => (
                <option key={category.id} value={category.id}>
                  {category.category_code} · {category.category_name} ({category.max_storage_days} hari)
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Berat Timbulan (kg)" required>
            <TextInput
              type="number"
              min={0}
              step="0.0001"
              aria-label="Berat timbulan kilogram"
              value={weight}
              onChange={(event) => setWeight(event.target.value)}
              placeholder="Contoh: 2.5"
            />
          </Field>
          <Field label="Jumlah Kemasan" required>
            <TextInput
              type="number"
              min={1}
              aria-label="Jumlah kemasan timbulan"
              value={containerCount}
              onChange={(event) => setContainerCount(event.target.value)}
            />
          </Field>
          <Field label="Jenis Kemasan">
            <SelectInput
              aria-label="Jenis kemasan timbulan"
              value={containerType}
              onChange={(event) => setContainerType(event.target.value)}
            >
              {(options.container_types.length > 0
                ? options.container_types
                : Object.entries(CONTAINER_TYPE_LABELS).map(([code, name]) => ({ id: 0, code, name }))
              ).map((item) => (
                <option key={item.code} value={item.code}>
                  {item.name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Lokasi Penyimpanan TPS">
            <TextInput
              aria-label="Lokasi penyimpanan TPS"
              value={storageLocation}
              onChange={(event) => setStorageLocation(event.target.value)}
              placeholder="Contoh: TPS-01"
            />
          </Field>
          <Field label="Tanggal Ditimbulkan">
            <TextInput
              type="date"
              aria-label="Tanggal timbulan"
              value={generatedAt}
              onChange={(event) => setGeneratedAt(event.target.value)}
            />
          </Field>
        </div>
        <Field label="Catatan">
          <TextArea
            rows={2}
            aria-label="Catatan timbulan limbah"
            value={notes}
            onChange={(event) => setNotes(event.target.value)}
            placeholder="Contoh: Limbah kapas dan sarung tangan bekas tindakan estetika."
          />
        </Field>
        <div className="flex items-start gap-2 rounded-xl border border-amber-500/30 bg-amber-500/10 px-3 py-2.5 text-[11px] text-amber-700 dark:text-amber-300">
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
          <p>
            Limbah infeksius wajib disimpan di TPS bersuhu dingin maksimal 2 hari sesuai regulasi KLHK. Sistem akan menandai timbulan
            yang mendekati batas simpan.
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2 text-[11px] text-[var(--text-secondary)]">
          <Clock className="h-3.5 w-3.5" />
          Batas simpan dihitung otomatis saat catatan disimpan.
          <Truck className="h-3.5 w-3.5" />
          Timbulan siap diangkut dapat dipilih pada menu Manifest Pengangkutan B3.
        </div>
      </div>
    </Modal>
  )
}
