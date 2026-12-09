import { useMemo, useState } from 'react'
import { Camera, Fingerprint, ImageOff, Loader2, MapPin, ScrollText } from 'lucide-react'
import {
  Badge,
  Button,
  EmptyState,
  Field,
  LoadingBlock,
  PageHeader,
  SectionCard,
  SelectInput,
  TextInput,
} from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { formatDateTime, formatNumber } from '../../catalog/format'
import { useAttendanceLogs, useAttendanceOptions, useDebouncedValue } from '../hooks/useAttendanceQueries'
import { FilterActions, Modal, Pagination, StatusBadge, statusLabel } from '../components/shared'
import type { AttendanceLog } from '../types'
import { resolveFileUrl } from '../utils/fileUrl'

interface Filters {
  date_from: string
  date_to: string
  outlet_id: string
  log_type: string
  is_within_geofence: string
  search: string
}

function today(): string {
  return new Date().toISOString().slice(0, 10)
}

const DEFAULT_FILTERS: Filters = {
  date_from: today(),
  date_to: today(),
  outlet_id: '',
  log_type: '',
  is_within_geofence: '',
  search: '',
}

export function AttendanceLogsPage() {
  const [draft, setDraft] = useState<Filters>(DEFAULT_FILTERS)
  const [applied, setApplied] = useState<Filters>(DEFAULT_FILTERS)
  const [page, setPage] = useState(1)
  const [previewLog, setPreviewLog] = useState<AttendanceLog | null>(null)
  const [photoLoading, setPhotoLoading] = useState(false)
  const [photoError, setPhotoError] = useState(false)
  const debouncedSearch = useDebouncedValue(draft.search, 350)
  const options = useAttendanceOptions()

  const openPhotoModal = (log: AttendanceLog) => {
    setPreviewLog(log)
    setPhotoLoading(true)
    setPhotoError(false)
  }

  const params = useMemo(
    () => ({
      date_from: applied.date_from || undefined,
      date_to: applied.date_to || undefined,
      outlet_id: applied.outlet_id ? Number(applied.outlet_id) : undefined,
      log_type: applied.log_type || undefined,
      is_within_geofence: applied.is_within_geofence === '' ? undefined : applied.is_within_geofence === 'true',
      search: debouncedSearch || undefined,
      page,
      limit: 25,
    }),
    [applied, debouncedSearch, page],
  )
  const logs = useAttendanceLogs(params)
  const rows = logs.data?.items ?? []
  const meta = logs.data?.meta

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="Attendance"
        title="Log Presensi"
        description="Jejak mentah setiap clock-in dan clock-out beserta koordinat GPS, jarak geofence, dan foto bukti."
      />

      {logs.isError && <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-600 dark:text-rose-400">{extractErrorMessage(logs.error, 'Gagal memuat log presensi')}</div>}

      <SectionCard title="Filter Log Presensi">
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-3">
          <Field label="Dari Tanggal"><TextInput type="date" value={draft.date_from} onChange={(e) => setDraft({ ...draft, date_from: e.target.value })} /></Field>
          <Field label="Sampai Tanggal"><TextInput type="date" value={draft.date_to} onChange={(e) => setDraft({ ...draft, date_to: e.target.value })} /></Field>
          <Field label="Cabang / Outlet">
            <SelectInput value={draft.outlet_id} onChange={(e) => setDraft({ ...draft, outlet_id: e.target.value })}>
              <option value="">Semua Cabang</option>
              {(options.data?.outlets ?? []).map((outlet) => (
                <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Jenis Log">
            <SelectInput value={draft.log_type} onChange={(e) => setDraft({ ...draft, log_type: e.target.value })}>
              <option value="">Semua Jenis</option>
              <option value="CLOCK_IN">Clock-In</option>
              <option value="CLOCK_OUT">Clock-Out</option>
              <option value="GPS">GPS</option>
              <option value="FINGERPRINT">Sidik Jari</option>
              <option value="FACE">Wajah</option>
              <option value="RFID">Kartu RFID</option>
              <option value="MANUAL">Manual</option>
            </SelectInput>
          </Field>
          <Field label="Status Geofence">
            <SelectInput value={draft.is_within_geofence} onChange={(e) => setDraft({ ...draft, is_within_geofence: e.target.value })}>
              <option value="">Semua</option>
              <option value="true">Di Dalam Radius</option>
              <option value="false">Di Luar Radius</option>
            </SelectInput>
          </Field>
          <Field label="Cari Karyawan">
            <TextInput placeholder="Nama atau nomor karyawan" value={draft.search} onChange={(e) => setDraft({ ...draft, search: e.target.value })} />
          </Field>
        </div>
        <div className="mt-4">
          <FilterActions
            onApply={() => { setApplied(draft); setPage(1) }}
            onReset={() => { setDraft(DEFAULT_FILTERS); setApplied(DEFAULT_FILTERS); setPage(1) }}
          />
        </div>
      </SectionCard>

      <SectionCard title="Daftar Log Presensi" description="Setiap baris menampilkan entitas manusia, bukan ID mentah.">
        {logs.isLoading ? (
          <LoadingBlock />
        ) : rows.length === 0 ? (
          <EmptyState icon={ScrollText} title="Belum ada log presensi" description="Ubah rentang tanggal atau lakukan clock-in untuk menghasilkan log baru." />
        ) : (
          <div className="space-y-4">
            <div className="grid grid-cols-1 gap-3 md:hidden">
              {rows.map((row) => (
                <div key={row.id} className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <p className="text-sm font-semibold text-[var(--text-primary)]">{row.employee_name}</p>
                      <p className="text-[11px] text-[var(--text-secondary)]">{row.employee_number} • {row.outlet_name ?? '-'}</p>
                    </div>
                    <StatusBadge value={row.log_type} />
                  </div>
                  <p className="mt-2 text-[11px] text-[var(--text-secondary)]">{formatDateTime(row.logged_at)}</p>
                  <p className="mt-1 text-[11px] text-[var(--text-secondary)]">{row.work_location_name ?? 'Lokasi tidak tercatat'}</p>
                  <div className="mt-2 flex flex-wrap items-center justify-between gap-2">
                    {row.is_within_geofence !== null && (
                      <Badge tone={row.is_within_geofence ? 'success' : 'danger'}>
                        {row.is_within_geofence ? 'Dalam radius' : 'Di luar radius'}
                      </Badge>
                    )}
                    {row.photo_url && (
                      <Button type="button" variant="secondary" onClick={() => openPhotoModal(row)}>
                        <Camera className="h-3.5 w-3.5" /> Lihat Foto
                      </Button>
                    )}
                  </div>
                </div>
              ))}
            </div>

            <div className="hidden overflow-x-auto md:block">
              <table className="w-full min-w-[900px] text-left text-xs">
                <thead>
                  <tr className="border-b border-[var(--border-card)] text-[11px] uppercase tracking-wider text-[var(--text-secondary)]">
                    <th className="px-2 py-2">Waktu</th>
                    <th className="px-2 py-2">Karyawan</th>
                    <th className="px-2 py-2">Jenis</th>
                    <th className="px-2 py-2">Lokasi Kerja</th>
                    <th className="px-2 py-2">Koordinat</th>
                    <th className="px-2 py-2">Jarak</th>
                    <th className="px-2 py-2">Geofence</th>
                    <th className="px-2 py-2">Foto</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row) => (
                    <tr key={row.id} className="border-b border-[var(--border-card)]/60">
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{formatDateTime(row.logged_at)}</td>
                      <td className="px-2 py-2.5">
                        <p className="font-semibold text-[var(--text-primary)]">{row.employee_name}</p>
                        <p className="text-[11px] text-[var(--text-secondary)]">{row.employee_number} • {row.outlet_name ?? '-'}</p>
                      </td>
                      <td className="px-2 py-2.5"><StatusBadge value={row.log_type} /></td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{row.work_location_name ?? '-'}</td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">
                        {row.latitude !== null && row.longitude !== null ? (
                          <a
                            className="inline-flex items-center gap-1 text-[var(--primary)] hover:underline"
                            href={`https://www.openstreetmap.org/?mlat=${row.latitude}&mlon=${row.longitude}#map=17/${row.latitude}/${row.longitude}`}
                            target="_blank"
                            rel="noreferrer"
                          >
                            <MapPin className="h-3.5 w-3.5" /> {formatNumber(row.latitude)}, {formatNumber(row.longitude)}
                          </a>
                        ) : '-'}
                      </td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{row.distance_meters !== null ? `${formatNumber(row.distance_meters)} m` : '-'}</td>
                      <td className="px-2 py-2.5">
                        {row.is_within_geofence === null ? '-' : (
                          <Badge tone={row.is_within_geofence ? 'success' : 'danger'}>
                            {row.is_within_geofence ? 'Dalam radius' : 'Di luar radius'}
                          </Badge>
                        )}
                      </td>
                      <td className="px-2 py-2.5">
                        {row.photo_url ? (
                          <button
                            type="button"
                            onClick={() => openPhotoModal(row)}
                            className="inline-flex items-center gap-1 font-medium text-[var(--primary)] hover:underline"
                          >
                            <Camera className="h-3.5 w-3.5" /> Lihat Foto
                          </button>
                        ) : (
                          <span className="text-[var(--text-secondary)]">-</span>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            {meta && <Pagination page={meta.page} totalPages={meta.total_pages} totalItems={meta.total_items} onChange={setPage} />}
          </div>
        )}
      </SectionCard>

      <SectionCard title="Keterangan Jenis Log">
        <div className="flex flex-wrap items-center gap-2">
          {['CLOCK_IN', 'CLOCK_OUT', 'GPS', 'FINGERPRINT', 'FACE', 'RFID', 'MANUAL'].map((type) => (
            <Badge key={type} tone="neutral"><Fingerprint className="h-3 w-3" /> {statusLabel(type)}</Badge>
          ))}
        </div>
      </SectionCard>

      {previewLog && (
        <Modal
          title={`Bukti Foto ${statusLabel(previewLog.log_type)}`}
          description={`${previewLog.employee_name ?? '-'} • ${formatDateTime(previewLog.logged_at)} • ${previewLog.work_location_name ?? previewLog.outlet_name ?? 'Lokasi tidak tercatat'}`}
          onClose={() => setPreviewLog(null)}
          footer={
            <>
              {previewLog.photo_url && !photoError && (
                <a
                  href={resolveFileUrl(previewLog.photo_url)}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:bg-[var(--bg-muted)]"
                >
                  Buka di Tab Baru
                </a>
              )}
              <Button type="button" variant="secondary" onClick={() => setPreviewLog(null)}>
                Tutup
              </Button>
            </>
          }
        >
          <div className="space-y-3" data-testid="attendance-photo-modal">
            <div className="flex flex-wrap items-center gap-2 text-xs text-[var(--text-secondary)]">
              <StatusBadge value={previewLog.log_type} />
              {previewLog.is_within_geofence !== null && (
                <Badge tone={previewLog.is_within_geofence ? 'success' : 'danger'}>
                  {previewLog.is_within_geofence ? 'Dalam radius geofence' : 'Di luar radius geofence'}
                </Badge>
              )}
              {previewLog.distance_meters !== null && (
                <span>Jarak: {formatNumber(Math.round(previewLog.distance_meters))} m</span>
              )}
            </div>

            {photoLoading && !photoError && (
              <div className="flex flex-col items-center justify-center gap-2 rounded-xl border border-dashed border-[var(--border-card)] bg-[var(--bg-app-alt)] py-10 text-xs text-[var(--text-secondary)]">
                <Loader2 className="h-6 w-6 animate-spin text-[var(--primary)]" />
                <span>Memuat foto bukti presensi...</span>
              </div>
            )}

            {photoError ? (
              <div
                data-testid="attendance-photo-fallback"
                className="flex flex-col items-center justify-center gap-2 rounded-xl border border-rose-500/30 bg-rose-500/5 px-4 py-10 text-center text-xs text-rose-600 dark:text-rose-400"
              >
                <ImageOff className="h-8 w-8" />
                <p className="font-semibold">Foto bukti presensi tidak tersedia</p>
                <p className="text-[var(--text-secondary)]">
                  Berkas foto tidak dapat dimuat dari server ({previewLog.photo_url}). Kemungkinan file belum tersinkronisasi atau telah dihapus.
                </p>
              </div>
            ) : (
              <img
                src={resolveFileUrl(previewLog.photo_url)}
                alt={`Bukti presensi ${previewLog.employee_name ?? ''}`}
                onLoad={() => setPhotoLoading(false)}
                onError={() => {
                  setPhotoLoading(false)
                  setPhotoError(true)
                }}
                className={`mx-auto max-h-[52vh] w-full rounded-xl border border-[var(--border-card)] bg-slate-950/10 object-contain ${photoLoading ? 'hidden' : 'block'}`}
              />
            )}
          </div>
        </Modal>
      )}
    </div>
  )
}
