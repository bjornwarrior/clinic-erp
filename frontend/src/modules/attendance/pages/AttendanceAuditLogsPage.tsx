import { useMemo, useState, type ComponentType } from 'react'
import {
  ArrowRight,
  Building2,
  CalendarClock,
  CheckCircle2,
  Clock3,
  History,
  Lock,
  PencilLine,
  PlusCircle,
  Quote,
  ShieldCheck,
  Unlock,
  UserRound,
  XCircle,
} from 'lucide-react'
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
import { FilterActions, Pagination, statusLabel } from '../components/shared'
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
  'ATTENDANCE_PERMIT',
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
  permit_number: 'Nomor Pengajuan Izin',
  permit_type: 'Jenis Izin Waktu',
  permitted_time: 'Batas Jam Izin',
  approved_minutes: 'Menit Disetujui',
  decision_note: 'Catatan Keputusan',
}

const DATE_KEYS = new Set(['work_date', 'start_date', 'end_date', 'holiday_date'])
const DATETIME_KEYS = new Set([
  'clock_in_at',
  'clock_out_at',
  'logged_at',
  'proposed_clock_in_at',
  'proposed_clock_out_at',
  'decided_at',
  'verified_at',
  'processed_at',
  'created_at',
  'updated_at',
])
const MINUTE_KEYS = new Set([
  'late_minutes',
  'early_leave_minutes',
  'excused_late_minutes',
  'excused_early_leave_minutes',
  'approved_minutes',
  'grace_minutes',
  'total_work_minutes',
  'total_late_minutes',
  'total_early_leave_minutes',
  'total_excused_late_minutes',
  'total_excused_early_leave_minutes',
  'total_overtime_minutes',
])
const DAY_KEYS = new Set([
  'entitled_days',
  'used_days',
  'remaining_days',
  'days_requested',
  'total_leave_days',
  'total_absent_days',
  'total_work_days',
  'total_official_duty_days',
])
const UUID_PATTERN = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i
const ISO_DATETIME_PATTERN = /^\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?(?:Z|[+-]\d{2}:?\d{2})?$/
const TIME_ONLY_PATTERN = /^(\d{2}):(\d{2})(?::\d{2})?$/

/** Removes raw IDs / enum separators so the audit UI never leaks machine values. */
function cleanText(value: string): string {
  return value.replace(UUID_PATTERN, '').replace(/_/g, ' ').replace(/\s{2,}/g, ' ').trim()
}

function formatAuditDateTime(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return cleanText(value)

  const parts = new Intl.DateTimeFormat('id-ID', {
    timeZone: 'Asia/Jakarta',
    day: '2-digit',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(date)

  const get = (type: Intl.DateTimeFormatPartTypes) => parts.find((p) => p.type === type)?.value ?? ''
  return `${get('day')} ${get('month')} ${get('year')}, ${get('hour')}:${get('minute')} WIB`
}

function formatFieldValue(key: string, value: unknown): string {
  if (value === null || value === undefined || value === '') return '-'
  if (typeof value === 'boolean') return value ? 'Ya' : 'Tidak'
  if (typeof value === 'object') return '-'
  if (typeof value === 'number') {
    if (MINUTE_KEYS.has(key)) return `${new Intl.NumberFormat('id-ID').format(value)} menit`
    if (DAY_KEYS.has(key)) return `${new Intl.NumberFormat('id-ID').format(value)} hari`
    return new Intl.NumberFormat('id-ID').format(value)
  }

  const text = String(value).trim()
  if (UUID_PATTERN.test(text)) return '-'

  // Format ISO DateTime (mis. "2026-12-09T00:30:24+07:00" -> "09 Des 2026, 00:30 WIB")
  if ((DATETIME_KEYS.has(key) || key.endsWith('_at') || ISO_DATETIME_PATTERN.test(text)) && ISO_DATETIME_PATTERN.test(text)) {
    return formatAuditDateTime(text)
  }

  // Format Tanggal saja (mis. "2026-12-09" -> "9 Des 2026")
  if (DATE_KEYS.has(key) && /^\d{4}-\d{2}-\d{2}/.test(text)) {
    const date = new Date(text)
    if (!Number.isNaN(date.getTime())) {
      return new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeZone: 'Asia/Jakarta' }).format(date)
    }
  }

  // Format Jam saja (mis. "08:30:00" -> "08:30 WIB")
  const timeMatch = text.match(TIME_ONLY_PATTERN)
  if (timeMatch) {
    return `${timeMatch[1]}:${timeMatch[2]} WIB`
  }

  if (key === 'status' || key === 'correction_type' || key === 'entity_type' || key === 'action' || key === 'permit_type') {
    return statusLabel(text)
  }

  return cleanText(text)
}

interface ActionStyle {
  badge: string
  accent: string
  icon: ComponentType<{ className?: string }>
}

const ACTION_STYLES: Record<string, ActionStyle> = {
  CREATED: {
    badge: 'bg-sky-500/10 text-sky-600 dark:text-sky-400 border-sky-500/30',
    accent: 'border-l-sky-500',
    icon: PlusCircle,
  },
  UPDATED: {
    badge: 'bg-amber-500/10 text-amber-600 dark:text-amber-400 border-amber-500/30',
    accent: 'border-l-amber-500',
    icon: PencilLine,
  },
  SHIFT_CHANGED: {
    badge: 'bg-amber-500/10 text-amber-600 dark:text-amber-400 border-amber-500/30',
    accent: 'border-l-amber-500',
    icon: PencilLine,
  },
  APPROVED: {
    badge: 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border-emerald-500/30',
    accent: 'border-l-emerald-500',
    icon: CheckCircle2,
  },
  VERIFIED: {
    badge: 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border-emerald-500/30',
    accent: 'border-l-emerald-500',
    icon: CheckCircle2,
  },
  REJECTED: {
    badge: 'bg-rose-500/10 text-rose-600 dark:text-rose-400 border-rose-500/30',
    accent: 'border-l-rose-500',
    icon: XCircle,
  },
  CANCELLED: {
    badge: 'bg-rose-500/10 text-rose-600 dark:text-rose-400 border-rose-500/30',
    accent: 'border-l-rose-500',
    icon: XCircle,
  },
  LOCKED: {
    badge: 'bg-violet-500/10 text-violet-600 dark:text-violet-400 border-violet-500/30',
    accent: 'border-l-violet-500',
    icon: Lock,
  },
  UNLOCKED: {
    badge: 'bg-violet-500/10 text-violet-600 dark:text-violet-400 border-violet-500/30',
    accent: 'border-l-violet-500',
    icon: Unlock,
  },
}

const DEFAULT_ACTION_STYLE: ActionStyle = {
  badge: 'bg-slate-500/10 text-slate-600 dark:text-slate-300 border-slate-500/30',
  accent: 'border-l-slate-400',
  icon: History,
}

interface EntityCategory {
  label: string
  className: string
}

const ENTITY_CATEGORIES: Record<string, EntityCategory> = {
  WORK_SCHEDULE: { label: 'Jadwal & Shift', className: 'bg-sky-500/10 text-sky-600 dark:text-sky-400 border-sky-500/20' },
  SHIFT: { label: 'Jadwal & Shift', className: 'bg-sky-500/10 text-sky-600 dark:text-sky-400 border-sky-500/20' },
  SHIFT_PATTERN: { label: 'Jadwal & Shift', className: 'bg-sky-500/10 text-sky-600 dark:text-sky-400 border-sky-500/20' },
  WORK_LOCATION: { label: 'Jadwal & Shift', className: 'bg-sky-500/10 text-sky-600 dark:text-sky-400 border-sky-500/20' },
  HOLIDAY_CALENDAR: { label: 'Jadwal & Shift', className: 'bg-sky-500/10 text-sky-600 dark:text-sky-400 border-sky-500/20' },
  DAILY_ATTENDANCE: { label: 'Presensi Harian', className: 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border-emerald-500/20' },
  OVERTIME: { label: 'Presensi Harian', className: 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border-emerald-500/20' },
  OFFICIAL_DUTY: { label: 'Presensi Harian', className: 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border-emerald-500/20' },
  SHIFT_SWAP: { label: 'Presensi Harian', className: 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border-emerald-500/20' },
  LEAVE_REQUEST: { label: 'Cuti & Izin', className: 'bg-violet-500/10 text-violet-600 dark:text-violet-400 border-violet-500/20' },
  LEAVE_TYPE: { label: 'Cuti & Izin', className: 'bg-violet-500/10 text-violet-600 dark:text-violet-400 border-violet-500/20' },
  CORRECTION: { label: 'Koreksi Absensi', className: 'bg-amber-500/10 text-amber-600 dark:text-amber-400 border-amber-500/20' },
  MONTHLY_SUMMARY: { label: 'Rekap Bulanan', className: 'bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 border-indigo-500/20' },
  ATTENDANCE_PERMIT: { label: 'Izin Waktu', className: 'bg-teal-500/10 text-teal-600 dark:text-teal-400 border-teal-500/20' },
}

const DEFAULT_ENTITY_CATEGORY: EntityCategory = {
  label: 'Lainnya',
  className: 'bg-slate-500/10 text-slate-600 dark:text-slate-300 border-slate-500/20',
}

function ComparisonRows({ log }: { log: AttendanceAuditLog }) {
  const oldValues = log.old_values ?? {}
  const newValues = log.new_values ?? {}

  const items = Array.from(new Set([...Object.keys(newValues), ...Object.keys(oldValues)]))
    .filter((key) => key !== 'reason' && key !== 'entity_type' && key !== 'id' && !key.endsWith('_id'))
    .map((key) => {
      const before = oldValues[key]
      const after = newValues[key]
      const hasBefore = before !== undefined && before !== null && before !== ''
      const hasAfter = after !== undefined && after !== null && after !== ''
      return { key, before, after, hasBefore, hasAfter }
    })
    .filter((item) => item.hasBefore || item.hasAfter)

  if (items.length === 0) {
    return <p className="text-[11px] text-[var(--text-secondary)]">Tidak ada detail nilai yang dicatat.</p>
  }

  return (
    <div className="grid grid-cols-1 gap-1.5 sm:grid-cols-2 lg:grid-cols-3">
      {items.map(({ key, before, after, hasBefore, hasAfter }) => (
        <div
          key={key}
          className="min-w-0 rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-2.5 py-1.5"
        >
          <p className="mb-1 truncate text-[10px] font-semibold uppercase tracking-wide text-[var(--text-secondary)]">
            {FIELD_LABELS[key] ?? statusLabel(key)}
          </p>

          <div className="flex flex-wrap items-center gap-1 text-[11px] leading-tight">
            <span
              className={`min-w-0 break-words rounded-md border px-1.5 py-0.5 ${
                hasBefore
                  ? 'border-rose-500/20 bg-rose-500/5 text-rose-700 dark:text-rose-300'
                  : 'border-[var(--border-card)] bg-[var(--bg-app-alt)] text-[var(--text-secondary)]'
              }`}
            >
              <span className="text-[10px] font-medium opacity-75">Sebelum: </span>
              <span className="font-medium">{hasBefore ? formatFieldValue(key, before) : '-'}</span>
            </span>

            <ArrowRight className="h-3 w-3 shrink-0 text-[var(--text-secondary)]" aria-hidden />

            <span
              className={`min-w-0 break-words rounded-md border px-1.5 py-0.5 ${
                hasAfter
                  ? 'border-emerald-500/20 bg-emerald-500/5 text-emerald-700 dark:text-emerald-300'
                  : 'border-[var(--border-card)] bg-[var(--bg-app-alt)] text-[var(--text-secondary)]'
              }`}
            >
              <span className="text-[10px] font-medium opacity-75">Sesudah: </span>
              <span className="font-medium">{hasAfter ? formatFieldValue(key, after) : '-'}</span>
            </span>
          </div>
        </div>
      ))}
    </div>
  )
}

function AuditCard({ log }: { log: AttendanceAuditLog }) {
  const action = ACTION_STYLES[log.action] ?? DEFAULT_ACTION_STYLE
  const entity = ENTITY_CATEGORIES[log.entity_type] ?? DEFAULT_ENTITY_CATEGORY
  const ActionIcon = action.icon

  return (
    <div
      className={`w-full min-w-0 rounded-xl border border-[var(--border-card)] border-l-4 ${action.accent} bg-[var(--bg-app-alt)] p-3 sm:p-4 transition-colors`}
      data-testid="attendance-audit-card"
      data-action={log.action}
      data-entity={log.entity_type}
    >
      {/* Header: Badge kategori/aksi + Nama & Cabang (kiri) + Timestamp (kanan di desktop, atas/bawah rapi di mobile) */}
      <div className="flex flex-col gap-2.5 sm:flex-row sm:items-start sm:justify-between sm:gap-3">
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-1.5">
            <span
              className={`inline-flex max-w-full items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11px] font-semibold leading-tight ${entity.className}`}
            >
              <span className="truncate">
                {entity.label} · {statusLabel(log.entity_type)}
              </span>
            </span>
            <span
              className={`inline-flex shrink-0 items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11px] font-semibold leading-tight ${action.badge}`}
            >
              <ActionIcon className="h-3 w-3 shrink-0" />
              <span>{statusLabel(log.action)}</span>
            </span>
          </div>

          <p className="mt-2 break-words text-sm font-semibold leading-snug text-[var(--text-primary)]">
            {log.employee_name ?? log.actor_name ?? 'Perubahan data master'}
          </p>
          <p className="mt-0.5 break-words text-[11px] text-[var(--text-secondary)]">
            {log.employee_number ? `${log.employee_number} • ` : ''}
            {log.outlet_name ?? 'Seluruh cabang'}
          </p>
        </div>

        <span className="inline-flex w-fit max-w-full shrink-0 items-center gap-1.5 self-start rounded-full border border-[var(--border-card)] bg-[var(--bg-surface)] px-2.5 py-1 text-[11px] text-[var(--text-secondary)]">
          <CalendarClock className="h-3 w-3 shrink-0" />
          <span className="truncate">{formatDateTime(log.created_at)}</span>
        </span>
      </div>

      {/* Konten Perbandingan Sebelum -> Sesudah */}
      <div className="mt-3 w-full min-w-0 overflow-x-auto">
        <ComparisonRows log={log} />
      </div>

      {/* Kotak Alasan / Catatan */}
      {log.reason && (
        <div className="mt-3 flex items-start gap-2 rounded-xl border border-amber-500/20 bg-amber-500/5 px-3 py-2 text-[11px] leading-relaxed text-[var(--text-primary)]">
          <Quote className="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-600 dark:text-amber-400" />
          <p className="min-w-0 flex-1 break-words">
            <span className="font-semibold">Alasan / Catatan: </span>
            {cleanText(log.reason)}
          </p>
        </div>
      )}

      {/* Footer Metadata: Stack rapi di mobile (<640px), inline pill di tablet/desktop */}
      <div className="mt-3 grid grid-cols-1 gap-1.5 text-[11px] sm:flex sm:flex-wrap sm:items-center sm:gap-2">
        <span className="inline-flex min-w-0 max-w-full items-center gap-1.5 rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-2.5 py-1 text-[var(--text-secondary)] sm:rounded-full sm:py-0.5">
          <UserRound className="h-3 w-3 shrink-0" />
          <span className="truncate">
            <span className="font-semibold text-[var(--text-primary)]">{log.actor_name ?? 'Sistem'}</span>
            {log.actor_position && <span> • {log.actor_position}</span>}
          </span>
        </span>

        {log.outlet_name && (
          <span className="inline-flex min-w-0 max-w-full items-center gap-1.5 rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-2.5 py-1 text-[var(--text-secondary)] sm:rounded-full sm:py-0.5">
            <Building2 className="h-3 w-3 shrink-0" />
            <span className="truncate">{log.outlet_name}</span>
          </span>
        )}

        <span className="inline-flex w-fit max-w-full items-center gap-1.5 rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-2.5 py-1 text-[var(--text-secondary)] sm:rounded-full sm:py-0.5">
          <Clock3 className="h-3 w-3 shrink-0" />
          <span>Waktu approval</span>
        </span>
      </div>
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
            <SelectInput
              value={draft.entity_type}
              onChange={(e) => setDraft({ ...draft, entity_type: e.target.value })}
              data-testid="attendance-audit-entity"
            >
              <option value="">Semua Entitas</option>
              {ENTITY_TYPES.map((type) => (
                <option key={type} value={type}>{statusLabel(type)}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Aksi">
            <SelectInput
              value={draft.action}
              onChange={(e) => setDraft({ ...draft, action: e.target.value })}
              data-testid="attendance-audit-action"
            >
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
            <div className="grid grid-cols-1 gap-3 ">
              {rows.map((row) => (
                <AuditCard key={row.id} log={row} />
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
