import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Award, FileCheck2, Plus, Search, Send, Truck } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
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
import { MetaItem, MetaList, Modal, Pagination } from '../purchasing/components'
import { ConfirmActionModal } from '../purchasing/components/ConfirmActionModal'
import { usePurchasingToast } from '../purchasing/components/ToastNotification'
import { wasteApi } from './api'
import {
  formatDateTimeID,
  formatKg,
  formatQty,
  MANIFEST_STATUS_LABELS,
  manifestStatusTone,
} from './format'
import type {
  ClinicalWasteLogRow,
  WasteManifestRow,
  WasteManifestSummary,
  WasteOptions,
} from './types'

const PAGE_SIZE = 20

function emptySummary(): WasteManifestSummary {
  return {
    total_manifests: 0,
    draft_count: 0,
    handed_over_count: 0,
    certified_count: 0,
    total_weight_kilogram: 0,
    total_containers: 0,
  }
}

type ManifestFormMode = 'handover' | 'certify' | null

export function WasteManifestsPage() {
  const { activeOutletId } = useAuth()
  const toast = usePurchasingToast()
  const queryClient = useQueryClient()

  const [outletId, setOutletId] = useState<number | ''>(() => activeOutletId ?? '')
  const [status, setStatus] = useState('')
  const [transporterId, setTransporterId] = useState<number | ''>('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [searchInput, setSearchInput] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<SortDirection | ''>('')
  const [createOpen, setCreateOpen] = useState(false)
  const [detailId, setDetailId] = useState<string | null>(null)
  const [formMode, setFormMode] = useState<ManifestFormMode>(null)
  const [cancelTarget, setCancelTarget] = useState<WasteManifestRow | null>(null)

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
    transporter_vendor_id: transporterId,
    date_from: dateFrom,
    date_to: dateTo,
    search,
    page,
    limit: PAGE_SIZE,
    sort_by: sortBy,
    sort_dir: sortDir,
  }

  const listQuery = useQuery({
    queryKey: ['waste-manifests', filter],
    queryFn: () => wasteApi.listManifests(filter),
  })

  const detailQuery = useQuery({
    queryKey: ['waste-manifest', detailId],
    queryFn: () => wasteApi.getManifest(detailId as string),
    enabled: detailId !== null,
  })

  const rows = listQuery.data?.items ?? []
  const summary = listQuery.data?.summary ?? emptySummary()
  const total = listQuery.data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ['waste-manifests'] })
    if (detailId) void queryClient.invalidateQueries({ queryKey: ['waste-manifest', detailId] })
    void queryClient.invalidateQueries({ queryKey: ['waste-clinical-logs'] })
    void queryClient.invalidateQueries({ queryKey: ['waste-available-logs'] })
  }

  const cancelMutation = useMutation({
    mutationFn: (id: string) => wasteApi.cancelManifest(id),
    onSuccess: () => {
      toast.success('Manifest pengangkutan B3 berhasil dibatalkan.')
      setCancelTarget(null)
      invalidate()
    },
    onError: (err) => toast.error(extractErrorMessage(err, 'Gagal membatalkan manifest B3')),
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
    setTransporterId('')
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
        title="Manifest Pengangkutan Limbah B3"
        description="Kelompokkan timbulan TPS yang siap diangkut, catat serah terima kepada transporter berizin beserta nomor Festronik, dan unggah sertifikat pemusnahan akhir."
        actions={
          <PermissionGuard permission="waste:manifest:create">
            <Button variant="primary" onClick={() => setCreateOpen(true)} data-testid="create-manifest">
              <Plus className="h-3.5 w-3.5" />
              Buat Manifest
            </Button>
          </PermissionGuard>
        }
      />

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard
          label="Total Manifest"
          value={String(summary.total_manifests)}
          subtext={`${formatKg(summary.total_weight_kilogram)} total berat`}
          tone="primary"
        />
        <StatCard
          label="Draf Belum Diserahkan"
          value={String(summary.draft_count)}
          subtext="Menunggu serah terima"
          tone={summary.draft_count > 0 ? 'warning' : 'success'}
        />
        <StatCard
          label="Sudah Diserahterimakan"
          value={String(summary.handed_over_count)}
          subtext="Menunggu sertifikat pemusnahan"
          tone={summary.handed_over_count > 0 ? 'info' : 'neutral'}
        />
        <StatCard
          label="Bersertifikat Dimusnahkan"
          value={String(summary.certified_count)}
          subtext="Bukti pemusnahan lengkap"
          tone="success"
        />
      </div>

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <Field label="Cabang">
              <SelectInput
                aria-label="Filter cabang manifest B3"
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
                aria-label="Filter status manifest B3"
                value={status}
                onChange={(event) => {
                  setStatus(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua status</option>
                {Object.entries(MANIFEST_STATUS_LABELS).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-3">
            <Field label="Transporter Limbah B3">
              <SelectInput
                aria-label="Filter transporter limbah B3"
                value={transporterId}
                onChange={(event) => {
                  setTransporterId(event.target.value === '' ? '' : Number(event.target.value))
                  setPage(1)
                }}
              >
                <option value="">Semua transporter</option>
                {(optionsQuery.data?.transporters ?? []).map((transporter) => (
                  <option key={transporter.id} value={transporter.id}>
                    {transporter.name}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Dari Tanggal">
              <TextInput
                type="date"
                aria-label="Filter manifest dari tanggal"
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
                aria-label="Filter manifest sampai tanggal"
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
                  placeholder="Nomor manifest, Festronik, nopol, pengemudi, atau transporter..."
                  className="pl-10"
                  aria-label="Cari manifest B3"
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

      {listQuery.isError && <Alert tone="error">{extractErrorMessage(listQuery.error, 'Gagal memuat manifest B3')}</Alert>}

      {listQuery.isLoading ? (
        <LoadingBlock label="Memuat manifest B3..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={Truck}
          title="Belum ada manifest pengangkutan"
          description="Pilih timbulan TPS yang siap diangkut, lalu catat serah terima kepada transporter limbah B3 berizin."
          action={
            <PermissionGuard permission="waste:manifest:create">
              <Button variant="primary" onClick={() => setCreateOpen(true)}>
                <Plus className="h-3.5 w-3.5" />
                Buat Manifest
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
                  <SortableHeader column="manifest_number" label="Nomor Manifest" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="festronik_manifest_number" label="Festronik" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="outlet_name" label="Cabang" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="transporter_name" label="Transporter" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="total_weight_kilogram" label="Berat" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="total_containers" label="Kemasan" align="right" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="handed_over_at" label="Serah Terima" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="status" label="Status" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                    <td className="px-3 py-3">
                      <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{row.manifest_number}</p>
                      <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{row.item_count} timbulan TPS</p>
                    </td>
                    <td className="px-3 py-3 font-mono text-[11px] text-[var(--text-secondary)]">
                      {row.festronik_manifest_number || '-'}
                    </td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.outlet_name}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                      <p className="font-semibold text-[var(--text-primary)]">{row.transporter_vendor_name}</p>
                      <p className="mt-0.5 text-[10px]">{row.vehicle_plate_number} · {row.driver_name}</p>
                    </td>
                    <td className="px-3 py-3 text-right text-xs font-semibold">{formatKg(row.total_weight_kilogram)}</td>
                    <td className="px-3 py-3 text-right text-xs">{formatQty(row.total_containers)}</td>
                    <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDateTimeID(row.handed_over_at)}</td>
                    <td className="px-3 py-3">
                      <Badge tone={manifestStatusTone(row.status)}>{row.status_label}</Badge>
                    </td>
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

      {createOpen && optionsQuery.data && (
        <ManifestCreateModal
          options={optionsQuery.data}
          defaultOutletId={outletId === '' ? (activeOutletId ?? 0) : outletId}
          onClose={() => setCreateOpen(false)}
          onSaved={() => {
            setCreateOpen(false)
            toast.success('Manifest pengangkutan B3 berhasil dibuat.')
            invalidate()
          }}
          onError={(message) => toast.error(message)}
        />
      )}

      {detailId && (
        <ManifestDetailModal
          row={detail}
          loading={detailQuery.isLoading}
          onClose={() => setDetailId(null)}
          onHandover={() => setFormMode('handover')}
          onCertify={() => setFormMode('certify')}
          onCancel={() => detail && setCancelTarget(detail)}
        />
      )}

      {formMode === 'handover' && detail && (
        <ManifestHandoverModal
          row={detail}
          onClose={() => setFormMode(null)}
          onSaved={() => {
            setFormMode(null)
            toast.success('Serah terima limbah B3 berhasil dicatat.')
            invalidate()
          }}
          onError={(message) => toast.error(message)}
        />
      )}

      {formMode === 'certify' && detail && (
        <ManifestCertifyModal
          row={detail}
          onClose={() => setFormMode(null)}
          onSaved={() => {
            setFormMode(null)
            toast.success('Sertifikat pemusnahan berhasil disimpan.')
            invalidate()
          }}
          onError={(message) => toast.error(message)}
        />
      )}

      {cancelTarget && (
        <ConfirmActionModal
          title="Batalkan Manifest B3"
          description={`Manifest ${cancelTarget.manifest_number} akan dibatalkan dan timbulan TPS dikembalikan ke status tersimpan.`}
          confirmLabel="Batalkan Manifest"
          tone="danger"
          loading={cancelMutation.isPending}
          onCancel={() => setCancelTarget(null)}
          onConfirm={() => cancelMutation.mutate(cancelTarget.id)}
        />
      )}
    </div>
  )
}

function ManifestDetailModal({
  row,
  loading,
  onClose,
  onHandover,
  onCertify,
  onCancel,
}: {
  row: WasteManifestRow | null
  loading: boolean
  onClose: () => void
  onHandover: () => void
  onCertify: () => void
  onCancel: () => void
}) {
  if (loading || !row) {
    return (
      <Modal title="Detail Manifest B3" onClose={onClose}>
        <LoadingBlock label="Memuat detail manifest..." />
      </Modal>
    )
  }

  return (
    <Modal
      title={row.manifest_number}
      description={`${row.outlet_name} · ${row.transporter_vendor_name}`}
      badge={<Badge tone={manifestStatusTone(row.status)}>{row.status_label}</Badge>}
      onClose={onClose}
      width="max-w-5xl"
      footer={
        <div className="flex flex-wrap justify-end gap-2">
          {row.status === 'DRAFT' && (
            <PermissionGuard permission="waste:manifest:handover">
              <Button variant="primary" onClick={onHandover}>
                <Send className="h-4 w-4" />
                Catat Serah Terima
              </Button>
            </PermissionGuard>
          )}
          {row.status === 'DRAFT' && (
            <PermissionGuard permission="waste:manifest:create">
              <Button variant="ghost" onClick={onCancel}>
                Batalkan
              </Button>
            </PermissionGuard>
          )}
          {row.status === 'HANDED_OVER' && (
            <PermissionGuard permission="waste:manifest:certify">
              <Button variant="primary" onClick={onCertify}>
                <Award className="h-4 w-4" />
                Unggah Sertifikat Pemusnahan
              </Button>
            </PermissionGuard>
          )}
        </div>
      }
    >
      <div className="space-y-4">
        <MetaList>
          <MetaItem label="Nomor Festronik" value={row.festronik_manifest_number || '-'} />
          <MetaItem label="Izin Lingkungan Transporter" value={row.environmental_license_number || '-'} />
          <MetaItem label="Kendaraan" value={row.vehicle_plate_number} />
          <MetaItem label="Pengemudi" value={row.driver_name} />
          <MetaItem label="Saksi Internal" value={row.internal_witness_name} />
          <MetaItem label="Rencana Angkut" value={row.pickup_scheduled_at ? formatDateTimeID(row.pickup_scheduled_at) : '-'} />
          <MetaItem label="Diserahterimakan" value={row.handed_over_at ? formatDateTimeID(row.handed_over_at) : '-'} />
          <MetaItem label="Total Berat" value={formatKg(row.total_weight_kilogram)} />
          <MetaItem label="Sertifikat Pemusnahan" value={row.destruction_certificate_number || '-'} />
          <MetaItem label="Tanggal Sertifikat" value={row.certified_destroyed_at ? formatDateTimeID(row.certified_destroyed_at) : '-'} />
        </MetaList>

        {row.notes && (
          <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-4 py-3">
            <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Catatan</p>
            <p className="mt-1 text-xs text-[var(--text-primary)]">{row.notes}</p>
          </div>
        )}

        <section>
          <h3 className="mb-2 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">
            Timbulan TPS yang Diangkut ({row.items?.length ?? 0})
          </h3>
          <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
            <table className="w-full min-w-[640px] text-left text-xs">
              <thead className="bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                <tr>
                  <th className="px-3 py-2">Nomor Buku TPS</th>
                  <th className="px-3 py-2">Kategori Limbah</th>
                  <th className="px-3 py-2 text-right">Berat</th>
                  <th className="px-3 py-2 text-right">Kemasan</th>
                </tr>
              </thead>
              <tbody>
                {(row.items ?? []).map((item) => (
                  <tr key={item.id} className="border-t border-[var(--border-card)]">
                    <td className="px-3 py-2 font-mono text-[11px] font-semibold text-[var(--text-primary)]">{item.waste_log_number}</td>
                    <td className="px-3 py-2 text-[11px] text-[var(--text-secondary)]">
                      {item.waste_category_code} · {item.waste_category_name}
                    </td>
                    <td className="px-3 py-2 text-right font-semibold">{formatKg(item.weight_kilogram)}</td>
                    <td className="px-3 py-2 text-right">{formatQty(item.container_count)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>

        <div className="flex flex-wrap gap-4 text-[11px] text-[var(--text-secondary)]">
          {row.handover_photo_url && (
            <span className="inline-flex items-center gap-1">
              <FileCheck2 className="h-3.5 w-3.5" />
              Foto serah terima tersedia
            </span>
          )}
          {row.destruction_certificate_url && (
            <span className="inline-flex items-center gap-1">
              <Award className="h-3.5 w-3.5" />
              Sertifikat pemusnahan tersedia
            </span>
          )}
        </div>
      </div>
    </Modal>
  )
}

function ManifestCreateModal({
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
  const [transporterId, setTransporterId] = useState(options.transporters[0]?.id ?? 0)
  const [vehiclePlate, setVehiclePlate] = useState('')
  const [driverName, setDriverName] = useState('')
  const [driverLicense, setDriverLicense] = useState('')
  const [witnessName, setWitnessName] = useState('')
  const [pickupAt, setPickupAt] = useState('')
  const [notes, setNotes] = useState('')
  const [selected, setSelected] = useState<string[]>([])
  const [localError, setLocalError] = useState<string | null>(null)

  const availableQuery = useQuery({
    queryKey: ['waste-available-logs', outletId],
    queryFn: () => wasteApi.availableLogs(outletId),
    enabled: outletId > 0,
  })

  const availableLogs = availableQuery.data ?? []
  const selectedWeight = useMemo(() => {
    return availableLogs
      .filter((log) => selected.includes(log.id))
      .reduce((sum, log) => sum + Number(log.weight_kilogram), 0)
  }, [availableLogs, selected])

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (!outletId) throw new Error('Cabang wajib dipilih.')
      if (!transporterId) throw new Error('Transporter limbah B3 wajib dipilih.')
      if (vehiclePlate.trim() === '') throw new Error('Nomor polisi kendaraan wajib diisi.')
      if (driverName.trim() === '') throw new Error('Nama pengemudi wajib diisi.')
      if (witnessName.trim() === '') throw new Error('Nama saksi internal wajib diisi.')
      if (selected.length === 0) throw new Error('Pilih minimal satu timbulan TPS yang akan diangkut.')
      await wasteApi.createManifest({
        outlet_id: outletId,
        transporter_vendor_id: transporterId,
        vehicle_plate_number: vehiclePlate.trim(),
        driver_name: driverName.trim(),
        driver_license_number: driverLicense.trim() || null,
        internal_witness_name: witnessName.trim(),
        pickup_scheduled_at: pickupAt ? new Date(`${pickupAt}T08:00:00`).toISOString() : null,
        clinical_waste_log_ids: selected,
        notes: notes.trim() || null,
      })
    },
    onSuccess: () => onSaved(),
    onError: (err) => {
      const message = extractErrorMessage(err, 'Gagal membuat manifest B3')
      setLocalError(message)
      onError(message)
    },
  })

  const toggleLog = (id: string) => {
    setSelected((prev) => (prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id]))
  }

  return (
    <Modal
      title="Buat Manifest Pengangkutan B3"
      description="Pilih timbulan TPS yang siap diangkut dan tentukan transporter berizin beserta kendaraannya."
      onClose={onClose}
      width="max-w-5xl"
      footer={
        <div className="flex flex-wrap items-center justify-end gap-2">
          <span className="mr-auto text-xs text-[var(--text-secondary)]">
            {selected.length} timbulan dipilih · {formatKg(selectedWeight)}
          </span>
          <Button variant="secondary" onClick={onClose} disabled={saveMutation.isPending}>
            Batal
          </Button>
          <Button variant="primary" onClick={() => saveMutation.mutate()} disabled={saveMutation.isPending}>
            {saveMutation.isPending ? 'Menyimpan...' : 'Simpan Manifest'}
          </Button>
        </div>
      }
    >
      <div className="space-y-4">
        {localError && <Alert tone="error">{localError}</Alert>}
        <div className="grid gap-3 md:grid-cols-2">
          <Field label="Cabang" required>
            <SelectInput
              aria-label="Cabang manifest B3"
              value={outletId}
              onChange={(event) => {
                setOutletId(Number(event.target.value))
                setSelected([])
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
          <Field label="Transporter Limbah B3" required>
            <SelectInput
              aria-label="Transporter manifest B3"
              value={transporterId}
              onChange={(event) => setTransporterId(Number(event.target.value))}
            >
              <option value={0}>Pilih transporter</option>
              {options.transporters.map((transporter) => (
                <option key={transporter.id} value={transporter.id}>
                  {transporter.name}
                  {transporter.environmental_license_number ? ` · ${transporter.environmental_license_number}` : ''}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Nomor Polisi Kendaraan" required>
            <TextInput
              aria-label="Nomor polisi kendaraan manifest"
              value={vehiclePlate}
              onChange={(event) => setVehiclePlate(event.target.value)}
              placeholder="Contoh: B 1234 CD"
            />
          </Field>
          <Field label="Nama Pengemudi" required>
            <TextInput
              aria-label="Nama pengemudi manifest"
              value={driverName}
              onChange={(event) => setDriverName(event.target.value)}
              placeholder="Nama lengkap pengemudi"
            />
          </Field>
          <Field label="Nomor SIM Pengemudi">
            <TextInput
              aria-label="Nomor SIM pengemudi manifest"
              value={driverLicense}
              onChange={(event) => setDriverLicense(event.target.value)}
              placeholder="Opsional"
            />
          </Field>
          <Field label="Saksi Internal" required>
            <TextInput
              aria-label="Nama saksi internal manifest"
              value={witnessName}
              onChange={(event) => setWitnessName(event.target.value)}
              placeholder="Perawat / apoteker yang menyaksikan"
            />
          </Field>
          <Field label="Rencana Tanggal Angkut">
            <TextInput
              type="date"
              aria-label="Rencana tanggal angkut"
              value={pickupAt}
              onChange={(event) => setPickupAt(event.target.value)}
            />
          </Field>
        </div>

        <section>
          <div className="mb-2 flex items-end justify-between gap-2">
            <h3 className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Timbulan TPS Siap Diangkut</h3>
            <span className="text-[11px] text-[var(--text-secondary)]">Pilih satu atau lebih</span>
          </div>
          {availableQuery.isLoading ? (
            <LoadingBlock label="Memuat timbulan siap angkut..." />
          ) : availableLogs.length === 0 ? (
            <div className="rounded-xl border border-dashed border-[var(--border-card)] px-4 py-6 text-center text-xs text-[var(--text-secondary)]">
              Belum ada timbulan TPS yang siap diangkut pada cabang ini.
            </div>
          ) : (
            <div className="max-h-72 overflow-y-auto rounded-xl border border-[var(--border-card)]">
              {availableLogs.map((log: ClinicalWasteLogRow) => (
                <label
                  key={log.id}
                  className="flex cursor-pointer items-start gap-3 border-b border-[var(--border-card)] px-3 py-2.5 last:border-b-0 hover:bg-[var(--bg-muted)]/40"
                >
                  <input
                    type="checkbox"
                    className="mt-1 h-4 w-4 accent-[var(--primary)]"
                    checked={selected.includes(log.id)}
                    onChange={() => toggleLog(log.id)}
                    aria-label={`Pilih timbulan ${log.waste_log_number}`}
                  />
                  <div className="min-w-0 flex-1">
                    <p className="font-mono text-xs font-semibold text-[var(--text-primary)]">{log.waste_log_number}</p>
                    <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">
                      {log.waste_category_code} · {log.waste_category_name} · {formatKg(log.weight_kilogram)} · {log.container_type_label}
                    </p>
                    <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">
                      Ditimbulkan {formatDateTimeID(log.generated_at)} · Batas simpan {formatDate(log.storage_deadline_at)}
                    </p>
                  </div>
                  <Badge tone={log.days_remaining <= 3 ? 'warning' : 'neutral'}>
                    {log.days_remaining <= 0 ? 'Lewat batas' : `Sisa ${log.days_remaining} hari`}
                  </Badge>
                </label>
              ))}
            </div>
          )}
        </section>

        <Field label="Catatan">
          <TextArea
            rows={2}
            aria-label="Catatan manifest B3"
            value={notes}
            onChange={(event) => setNotes(event.target.value)}
            placeholder="Catatan tambahan untuk transporter atau berita acara..."
          />
        </Field>
        <div className="flex items-start gap-2 rounded-xl border border-sky-500/30 bg-sky-500/10 px-3 py-2.5 text-[11px] text-sky-700 dark:text-sky-300">
          <Truck className="mt-0.5 h-4 w-4 shrink-0" />
          <p>
            Setelah manifest disimpan, timbulan TPS berubah menjadi Terjadwal Diangkut. Serah terima dan nomor Festronik dicatat pada
            langkah berikutnya.
          </p>
        </div>
      </div>
    </Modal>
  )
}

function ManifestHandoverModal({
  row,
  onClose,
  onSaved,
  onError,
}: {
  row: WasteManifestRow
  onClose: () => void
  onSaved: () => void
  onError: (message: string) => void
}) {
  const [festronikNumber, setFestronikNumber] = useState(row.festronik_manifest_number ?? '')
  const [vehiclePlate, setVehiclePlate] = useState(row.vehicle_plate_number)
  const [driverName, setDriverName] = useState(row.driver_name)
  const [driverLicense, setDriverLicense] = useState(row.driver_license_number ?? '')
  const [witnessName, setWitnessName] = useState(row.internal_witness_name)
  const [handoverAt, setHandoverAt] = useState(new Date().toISOString().slice(0, 16))
  const [photoUrl, setPhotoUrl] = useState(row.handover_photo_url ?? '')
  const [notes, setNotes] = useState(row.notes ?? '')
  const [localError, setLocalError] = useState<string | null>(null)

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (festronikNumber.trim() === '') throw new Error('Nomor manifest Festronik wajib diisi.')
      if (vehiclePlate.trim() === '' || driverName.trim() === '' || witnessName.trim() === '') {
        throw new Error('Nomor polisi, pengemudi, dan saksi internal wajib diisi.')
      }
      if (photoUrl.trim() === '') throw new Error('Foto serah terima wajib diisi.')
      await wasteApi.handoverManifest(row.id, {
        festronik_manifest_number: festronikNumber.trim(),
        vehicle_plate_number: vehiclePlate.trim(),
        driver_name: driverName.trim(),
        driver_license_number: driverLicense.trim() || null,
        internal_witness_name: witnessName.trim(),
        handed_over_at: handoverAt ? new Date(handoverAt).toISOString() : null,
        handover_photo_url: photoUrl.trim(),
        notes: notes.trim() || null,
      })
    },
    onSuccess: () => onSaved(),
    onError: (err) => {
      const message = extractErrorMessage(err, 'Gagal mencatat serah terima')
      setLocalError(message)
      onError(message)
    },
  })

  return (
    <Modal
      title="Catat Serah Terima Limbah B3"
      description={`Manifest ${row.manifest_number} · ${formatKg(row.total_weight_kilogram)} · ${row.transporter_vendor_name}`}
      onClose={onClose}
      footer={
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose} disabled={saveMutation.isPending}>
            Batal
          </Button>
          <Button variant="primary" onClick={() => saveMutation.mutate()} disabled={saveMutation.isPending}>
            {saveMutation.isPending ? 'Menyimpan...' : 'Simpan Serah Terima'}
          </Button>
        </div>
      }
    >
      <div className="space-y-3">
        {localError && <Alert tone="error">{localError}</Alert>}
        <div className="grid gap-3 md:grid-cols-2">
          <Field label="Nomor Manifest Festronik" required>
            <TextInput
              aria-label="Nomor manifest Festronik"
              value={festronikNumber}
              onChange={(event) => setFestronikNumber(event.target.value)}
              placeholder="Nomor manifest pada aplikasi Festronik"
            />
          </Field>
          <Field label="Waktu Serah Terima" required>
            <TextInput
              type="datetime-local"
              aria-label="Waktu serah terima limbah"
              value={handoverAt}
              onChange={(event) => setHandoverAt(event.target.value)}
            />
          </Field>
          <Field label="Nomor Polisi Kendaraan" required>
            <TextInput aria-label="Nomor polisi serah terima" value={vehiclePlate} onChange={(event) => setVehiclePlate(event.target.value)} />
          </Field>
          <Field label="Nama Pengemudi" required>
            <TextInput aria-label="Nama pengemudi serah terima" value={driverName} onChange={(event) => setDriverName(event.target.value)} />
          </Field>
          <Field label="Nomor SIM Pengemudi">
            <TextInput aria-label="Nomor SIM pengemudi serah terima" value={driverLicense} onChange={(event) => setDriverLicense(event.target.value)} />
          </Field>
          <Field label="Saksi Internal" required>
            <TextInput aria-label="Saksi internal serah terima" value={witnessName} onChange={(event) => setWitnessName(event.target.value)} />
          </Field>
        </div>
        <Field label="Foto Serah Terima" required hint="Unggah foto ke penyimpanan dokumen lalu tempelkan tautannya di sini.">
          <TextInput
            aria-label="Tautan foto serah terima"
            value={photoUrl}
            onChange={(event) => setPhotoUrl(event.target.value)}
            placeholder="https://... atau /uploads/waste/handover-....jpg"
          />
        </Field>
        <Field label="Catatan">
          <TextArea rows={2} aria-label="Catatan serah terima" value={notes} onChange={(event) => setNotes(event.target.value)} />
        </Field>
        <div className="flex items-start gap-2 rounded-xl border border-emerald-500/30 bg-emerald-500/10 px-3 py-2.5 text-[11px] text-emerald-700 dark:text-emerald-300">
          <Send className="mt-0.5 h-4 w-4 shrink-0" />
          <p>Pastikan jumlah kemasan dan berat sesuai berita acara sebelum limbah diserahkan kepada transporter.</p>
        </div>
      </div>
    </Modal>
  )
}

function ManifestCertifyModal({
  row,
  onClose,
  onSaved,
  onError,
}: {
  row: WasteManifestRow
  onClose: () => void
  onSaved: () => void
  onError: (message: string) => void
}) {
  const [certificateNumber, setCertificateNumber] = useState(row.destruction_certificate_number ?? '')
  const [certificateUrl, setCertificateUrl] = useState(row.destruction_certificate_url ?? '')
  const [certifiedAt, setCertifiedAt] = useState(new Date().toISOString().slice(0, 16))
  const [notes, setNotes] = useState(row.notes ?? '')
  const [localError, setLocalError] = useState<string | null>(null)

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (certificateNumber.trim() === '') throw new Error('Nomor sertifikat pemusnahan wajib diisi.')
      await wasteApi.certifyManifest(row.id, {
        destruction_certificate_number: certificateNumber.trim(),
        destruction_certificate_url: certificateUrl.trim() || null,
        certified_destroyed_at: certifiedAt ? new Date(certifiedAt).toISOString() : null,
        notes: notes.trim() || null,
      })
    },
    onSuccess: () => onSaved(),
    onError: (err) => {
      const message = extractErrorMessage(err, 'Gagal menyimpan sertifikat pemusnahan')
      setLocalError(message)
      onError(message)
    },
  })

  return (
    <Modal
      title="Unggah Sertifikat Pemusnahan"
      description={`Manifest ${row.manifest_number} · ${row.transporter_vendor_name}`}
      onClose={onClose}
      footer={
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose} disabled={saveMutation.isPending}>
            Batal
          </Button>
          <Button variant="primary" onClick={() => saveMutation.mutate()} disabled={saveMutation.isPending}>
            {saveMutation.isPending ? 'Menyimpan...' : 'Simpan Sertifikat'}
          </Button>
        </div>
      }
    >
      <div className="space-y-3">
        {localError && <Alert tone="error">{localError}</Alert>}
        <Field label="Nomor Sertifikat Pemusnahan" required>
          <TextInput
            aria-label="Nomor sertifikat pemusnahan"
            value={certificateNumber}
            onChange={(event) => setCertificateNumber(event.target.value)}
            placeholder="Nomor sertifikat dari fasilitas pengolah B3"
          />
        </Field>
        <Field label="Tanggal Pemusnahan">
          <TextInput
            type="datetime-local"
            aria-label="Tanggal pemusnahan"
            value={certifiedAt}
            onChange={(event) => setCertifiedAt(event.target.value)}
          />
        </Field>
        <Field label="Tautan Sertifikat" hint="Tempelkan tautan dokumen sertifikat yang telah diunggah.">
          <TextInput
            aria-label="Tautan sertifikat pemusnahan"
            value={certificateUrl}
            onChange={(event) => setCertificateUrl(event.target.value)}
            placeholder="https://..."
          />
        </Field>
        <Field label="Catatan">
          <TextArea rows={2} aria-label="Catatan sertifikat pemusnahan" value={notes} onChange={(event) => setNotes(event.target.value)} />
        </Field>
        <div className="flex items-start gap-2 rounded-xl border border-emerald-500/30 bg-emerald-500/10 px-3 py-2.5 text-[11px] text-emerald-700 dark:text-emerald-300">
          <Award className="mt-0.5 h-4 w-4 shrink-0" />
          <p>Sertifikat menutup rantai pengelolaan limbah B3 dan menjadi bukti kepatuhan lingkungan untuk audit KLHK.</p>
        </div>
      </div>
    </Modal>
  )
}
