import { useMemo, useState } from 'react'
import { ArrowRight, History, ShieldCheck } from 'lucide-react'
import {
  Badge,
  EmptyState,
  Field,
  LoadingBlock,
  PageHeader,
  SectionCard,
  SelectInput,
  TextInput,
} from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { formatDateTime } from '../../catalog/format'
import { useAttendanceAuditLogs, useAttendanceOptions, useDebouncedValue } from '../hooks/useAttendanceQueries'
import { FilterActions, Pagination, StatusBadge, statusLabel } from '../components/shared'
import type { AttendanceAuditLog } from '../types'

interface Filters {
  entity_type: string
  action: string
  outlet_id: string
  date_from: string
  date_to: string
  employee_search: string
  actor_search: string
}

const DEFAULT_FILTERS: Filters = {
  entity_type: '',
  action: '',
  outlet_id: '',
  date_from: '',
  date_to: '',
  employee_search: '',
  actor_search: '',
}

const ENTITY_TYPES = [
  'WORK_SCHEDULE',
  'DAILY_ATTENDANCE',
  'LEAVE_REQUEST',
  'OVERTIME',
  'CORRECTION',
  'SHIFT_SWAP',
  'OFFICIAL_DUTY',
  'MONTHLY_SUMMARY',
  'SHIFT',
  'SHIFT_PATTERN',
  'WORK_LOCATION',
  'HOLIDAY_CALENDAR',
  'LEAVE_TYPE',
]

const ACTIONS = ['CREATED', 'UPDATED', 'SHIFT_CHANGED', 'APPROVED', 'REJECTED', 'CANCELLED', 'VERIFIED', 'LOCKED', 'UNLOCKED']

const FIELD_LABELS: Record<string, string> = {
  employee_name: 'Nama Karyawan',
  work_date: 'Tanggal Kerja',
  shift_name: 'Nama Shift',
  late_minutes: 'Keterlambatan',
  early_leave_minutes: 'Pulang Cepat',
  status: 'Status',
  is_verified: 'Status Verifikasi',
  leave_number: 'Nomor Pengajuan',
  leave_type_name: 'Jenis Cuti',
  start_date: 'Tanggal Mulai',
  end_date: 'Tanggal Selesai',
  days_requested: 'Jumlah Hari',
  period: 'Periode',
  period_year: 'Tahun Periode',
  entitled_days: 'Hak Kuota',
  used_days: 'Terpakai',
  remaining_days: 'Sisa Kuota',
  correction_type: 'Jenis Koreksi',
  reason: 'Alasan',
  total_work_days: 'Total Hari Kerja',
  total_late_minutes: 'Total Keterlambatan',
  total_leave_days: 'Total Cuti',
  total_absent_days: 'Total Absen',
  total_overtime_minutes: 'Total Lembur',
  is_locked: 'Status Kunci',
  total_rows: 'Total Baris',
  is_active: 'Status Aktif',
  shift_code: 'Kode Shift',
  shift_name_label: 'Nama Shift',
  start_time: 'Jam Mulai',
  end_time: 'Jam Selesai',
  grace_minutes: 'Toleransi',
  radius_meters: 'Radius Geofence',
  holiday_name: 'Nama Hari Libur',
  holiday_date: 'Tanggal Libur',
  leave_type_name_label: 'Jenis Cuti',
  max_days_per_year: 'Maks Hari per Tahun',
  is_paid: 'Berbayar',
  requires_attachment: 'Wajib Lampiran',
  name: 'Nama',
  code: 'Kode',
  description: 'Deskripsi',
  pattern_days: 'Jumlah Hari Siklus',
  latitude: 'Latitude',
  longitude: 'Longitude',
  outlet_name: 'Cabang',
}

const DATE_KEYS = new Set(['work_date', 'start_date', 'end_date', 'holiday_date'])
const MINUTE_KEYS = new Set(['late_minutes', 'early_leave_minutes', 'total_late_minutes', 'total_overtime_minutes'])
const DAY_KEYS = new Set(['entitled_days', 'used_days', 'remaining_days', 'days_requested', 'total_leave_days', 'total_absent_days', 'total_work_days'])

function formatFieldValue(key: string, value: unknown): string {
  if (value === null || value === undefined || value === '') return '-'
  if (typeof value === 'boolean') return value ? 'Ya' : 'Tidak'
  if (typeof value === 'number') {
    if (MINUTE_KEYS.has(key)) return `${new Intl.NumberFormat('id-ID').format(value)} menit`
    if (DAY_KEYS.has(key)) return `${new Intl.NumberFormat('id-ID').format(value)} hari`
    return new Intl.NumberFormat('id-ID').format(value)
  }
  const text = String(value)
  if (DATE_KEYS.has(key) && /^\d{4}-\d{2}-\d{2}/.test(text)) {
    const date = new Date(text)
    if (!Number.isNaN(date.getTime())) return new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium' }).format(date)
  }
  if (key === 'status' || key === 'correction_type' || key === 'entity_type' || key === 'action') {
    return statusLabel(text)
  }
  return text
}

function ComparisonRows({ log }: { log: AttendanceAuditLog }) {
  const oldValues = log.old_values ?? {}
  const newValues = log.new_values ?? {}
  const keys = Array.from(new Set([...Object.keys(newValues), ...Object.keys(oldValues)])).filter(
    (key) => key !== 'reason' && key !== 'entity_type',
  )
  if (keys.length === 0) {
    return <p className="text-[11px] text-[var(--text-secondary)]">Tidak ada detail nilai yang dicatat.</p>
  }
  return (
    <div className="space-y-1.5">
      {keys.map((key) => {
        const before = oldValues[key]
        const after = newValues[key]
        const hasBefore = before !== undefined && before !== null && before !== ''
        const hasAfter = after !== undefined && after !== null && after !== ''
        if (!hasBefore && !hasAfter) return null
        return (
          <div key={key} className="flex flex-wrap items-start gap-2 rounded-lg bg-[var(--bg-surface)] px-2.5 py-1.5 text-[11px]">
            <span className="w-40 shrink-0 font-semibold text-[var(--text-secondary)]">{FIELD_LABELS[key] ?? statusLabel(key)}</span>
            {hasBefore && (
              <span className="text-[var(--text-primary)]">
                <span className="text-[var(--text-secondary)]">Sebelum: </span>
                {formatFieldValue(key, before)}
              </span>
            )}
            {hasBefore && hasAfter && <ArrowRight className="mt-0.5 h-3 w-3 shrink-0 text-[var(--text-secondary)]" />}
            {hasAfter && (
              <span className="font-semibold text-[var(--text-primary)]">
                <span className="font-normal text-[var(--text-secondary)]">{hasBefore ? 'Sesudah: ' : ''}</span>
                {formatFieldValue(key, after)}
              </span>
            )}
          </div>
        )
      })}
    </div>
  )
}

export function AttendanceAuditLogsPage() {
  const options = useAttendanceOptions()
  const [draft, setDraft] = useState<Filters>(DEFAULT_FILTERS)
  const [applied, setApplied] = useState<Filters>(DEFAULT_FILTERS)
  const [page, setPage] = useState(1)
  const debouncedEmployee = useDebouncedValue(draft.employee_search, 350)
  const debouncedActor = useDebouncedValue(draft.actor_search, 350)

  const params = useMemo(
    () => ({
      entity_type: applied.entity_type || undefined,
      action: applied.action || undefined,
      outlet_id: applied.outlet_id ? Number(applied.outlet_id) : undefined,
      date_from: applied.date_from || undefined,
      date_to: applied.date_to || undefined,
      employee_search: debouncedEmployee || undefined,
      actor_search: debouncedActor || undefined,
      page,
      limit: 20,
    }),
    [applied, debouncedEmployee, debouncedActor, page],
  )
  const logs = useAttendanceAuditLogs(params)
  const rows = logs.data?.items ?? []
  const meta = logs.data?.meta

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="Attendance"
        title="Audit Log Attendance"
        description="Jejak audit granular setiap perubahan jadwal, rekap harian, cuti, koreksi, dan penguncian periode. Entitas ditampilkan dalam nama manusia, bukan ID."
      />

      {logs.isError && <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-600 dark:text-rose-400">{extractErrorMessage(logs.error, 'Gagal memuat audit log')}</div>}

      <SectionCard title="Filter Audit Log">
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-3">
          <Field label="Jenis Entitas">
            <SelectInput value={draft.entity_type} onChange={(e) => setDraft({ ...draft, entity_type: e.target.value })}>
              <option value="">Semua Entitas</option>
              {ENTITY_TYPES.map((type) => (
                <option key={type} value={type}>{statusLabel(type)}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Aksi">
            <SelectInput value={draft.action} onChange={(e) => setDraft({ ...draft, action: e.target.value })}>
              <option value="">Semua Aksi</option>
              {ACTIONS.map((action) => (
                <option key={action} value={action}>{statusLabel(action)}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Cabang / Outlet">
            <SelectInput value={draft.outlet_id} onChange={(e) => setDraft({ ...draft, outlet_id: e.target.value })}>
              <option value="">Semua Cabang</option>
              {(options.data?.outlets ?? []).map((outlet) => (
                <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Dari Tanggal"><TextInput type="date" value={draft.date_from} onChange={(e) => setDraft({ ...draft, date_from: e.target.value })} /></Field>
          <Field label="Sampai Tanggal"><TextInput type="date" value={draft.date_to} onChange={(e) => setDraft({ ...draft, date_to: e.target.value })} /></Field>
          <Field label="Karyawan Terkait">
            <TextInput placeholder="Nama atau nomor karyawan" value={draft.employee_search} onChange={(e) => setDraft({ ...draft, employee_search: e.target.value })} />
          </Field>
          <Field label="Aktor Perubahan">
            <TextInput placeholder="Nama pengguna yang mengubah" value={draft.actor_search} onChange={(e) => setDraft({ ...draft, actor_search: e.target.value })} />
          </Field>
        </div>
        <div className="mt-4">
          <FilterActions
            onApply={() => { setApplied(draft); setPage(1) }}
            onReset={() => { setDraft(DEFAULT_FILTERS); setApplied(DEFAULT_FILTERS); setPage(1) }}
          />
        </div>
      </SectionCard>

      <SectionCard title="Riwayat Perubahan" description="Setiap kartu menampilkan perbandingan Sebelum → Sesudah tanpa dump JSON mentah.">
        {logs.isLoading ? (
          <LoadingBlock />
        ) : rows.length === 0 ? (
          <EmptyState icon={History} title="Belum ada audit log" description="Ubah filter atau lakukan perubahan data untuk menghasilkan jejak audit." />
        ) : (
          <div className="space-y-4">
            <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
              {rows.map((row) => (
                <div key={row.id} className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <StatusBadge value={row.entity_type} />
                        <StatusBadge value={row.action} />
                      </div>
                      <p className="mt-2 text-sm font-semibold text-[var(--text-primary)]">
                        {row.employee_name ?? row.actor_name ?? 'Perubahan data master'}
                      </p>
                      <p className="text-[11px] text-[var(--text-secondary)]">
                        {row.employee_number ? `${row.employee_number} • ` : ''}
                        {row.outlet_name ?? 'Seluruh cabang'}
                      </p>
                    </div>
                    <p className="text-[11px] text-[var(--text-secondary)]">{formatDateTime(row.created_at)}</p>
                  </div>

                  <div className="mt-3">
                    <ComparisonRows log={row} />
                  </div>

                  {row.reason && (
                    <p className="mt-2 rounded-lg bg-[var(--bg-surface)] px-2.5 py-1.5 text-[11px] text-[var(--text-secondary)]">
                      <span className="font-semibold text-[var(--text-primary)]">Alasan: </span>
                      {row.reason}
                    </p>
                  )}

                  <div className="mt-2 flex flex-wrap items-center gap-1.5 text-[11px] text-[var(--text-secondary)]">
                    <ShieldCheck className="h-3.5 w-3.5" />
                    Oleh <span className="font-semibold text-[var(--text-primary)]">{row.actor_name ?? 'Sistem'}</span>
                    {row.actor_position && <span>• {row.actor_position}</span>}
                  </div>
                </div>
              ))}
            </div>
            {meta && <Pagination page={meta.page} totalPages={meta.total_pages} totalItems={meta.total_items} onChange={setPage} />}
          </div>
        )}
      </SectionCard>

      <SectionCard title="Keterangan">
        <div className="flex flex-wrap items-center gap-2">
          <Badge tone="info"><ShieldCheck className="h-3 w-3" /> Audit ditulis dalam transaksi yang sama dengan data bisnis</Badge>
          <Badge tone="neutral">Tanpa stored procedure</Badge>
          <Badge tone="success">Nama entitas & nilai terformat</Badge>
        </div>
      </SectionCard>
    </div>
  )
}
