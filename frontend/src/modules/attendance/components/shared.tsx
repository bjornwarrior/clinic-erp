import type { ReactNode } from 'react'
import { ChevronLeft, ChevronRight, Filter, RotateCcw, X } from 'lucide-react'
import { Badge, Button, type BadgeTone } from '../../catalog/ui'
import { humanizeEnum } from '../../catalog/format'

const STATUS_TONES: Record<string, BadgeTone> = {
  PRESENT: 'success',
  LATE: 'warning',
  ABSENT: 'danger',
  ON_LEAVE: 'info',
  OFFICIAL_DUTY: 'primary',
  HOLIDAY: 'neutral',
  NOT_SCHEDULED: 'neutral',
  PENDING: 'warning',
  APPROVED: 'success',
  REJECTED: 'danger',
  CANCELLED: 'neutral',
  TAKEN: 'info',
  DRAFT: 'neutral',
  SCHEDULED: 'info',
  CONFIRMED: 'primary',
  COMPLETED: 'success',
  ACTIVE: 'success',
  INACTIVE: 'neutral',
  LOCKED: 'danger',
  UNLOCKED: 'success',
  CLOCK_IN: 'success',
  CLOCK_OUT: 'info',
  FORGOT_CLOCK: 'warning',
  WRONG_LOCATION: 'danger',
  OTHER: 'neutral',
  LATE_ARRIVAL: 'info',
  EARLY_LEAVE: 'warning',
  ATTENDANCE_PERMIT: 'primary',
}

const STATUS_LABELS: Record<string, string> = {
  PRESENT: 'Hadir',
  LATE: 'Terlambat',
  ABSENT: 'Tidak Hadir',
  ON_LEAVE: 'Cuti / Izin',
  OFFICIAL_DUTY: 'Dinas Luar',
  HOLIDAY: 'Hari Libur',
  NOT_SCHEDULED: 'Tidak Terjadwal',
  PENDING: 'Menunggu',
  APPROVED: 'Disetujui',
  REJECTED: 'Ditolak',
  CANCELLED: 'Dibatalkan',
  TAKEN: 'Sudah Diambil',
  DRAFT: 'Draf',
  SCHEDULED: 'Terjadwal',
  CONFIRMED: 'Terkonfirmasi',
  COMPLETED: 'Selesai',
  ACTIVE: 'Aktif',
  INACTIVE: 'Nonaktif',
  LOCKED: 'Terkunci',
  UNLOCKED: 'Terbuka',
  CLOCK_IN: 'Clock-In',
  CLOCK_OUT: 'Clock-Out',
  GPS: 'GPS',
  FINGERPRINT: 'Sidik Jari',
  FACE: 'Wajah',
  RFID: 'Kartu RFID',
  MANUAL: 'Manual',
  FORGOT_CLOCK: 'Lupa Clock',
  WRONG_LOCATION: 'Lokasi Salah',
  OTHER: 'Lainnya',
  SHIFT_CHANGED: 'Perubahan Shift',
  VERIFIED: 'Terverifikasi',
  CREATED: 'Dibuat',
  UPDATED: 'Diperbarui',
  LOCKED_ACTION: 'Dikunci',
  WORK_SCHEDULE: 'Jadwal Kerja',
  DAILY_ATTENDANCE: 'Rekap Harian',
  LEAVE_REQUEST: 'Pengajuan Cuti',
  OVERTIME: 'Lembur',
  CORRECTION: 'Koreksi Absensi',
  SHIFT_SWAP: 'Tukar Shift',
  MONTHLY_SUMMARY: 'Rekap Bulanan',
  SHIFT: 'Master Shift',
  SHIFT_PATTERN: 'Pola Shift',
  WORK_LOCATION: 'Lokasi Kerja',
  HOLIDAY_CALENDAR: 'Kalender Libur',
  LEAVE_TYPE: 'Jenis Cuti',
  LATE_ARRIVAL: 'Izin Datang Terlambat',
  EARLY_LEAVE: 'Izin Pulang Cepat',
  ATTENDANCE_PERMIT: 'Izin Terlambat / Pulang Cepat',
}

export function statusLabel(value: string | null | undefined): string {
  if (!value) return '-'
  return STATUS_LABELS[value] ?? humanizeEnum(value)
}

export function StatusBadge({ value }: { value: string | null | undefined }) {
  if (!value) return <span className="text-[var(--text-secondary)]">-</span>
  return <Badge tone={STATUS_TONES[value] ?? 'neutral'}>{statusLabel(value)}</Badge>
}

export function FilterActions({ onApply, onReset }: { onApply: () => void; onReset: () => void }) {
  return (
    <div className="flex flex-wrap items-center gap-2">
      <Button variant="primary" onClick={onApply} data-testid="attendance-apply-filter">
        <Filter className="h-4 w-4" /> Terapkan Filter
      </Button>
      <Button variant="secondary" onClick={onReset}>
        <RotateCcw className="h-4 w-4" /> Reset Filter
      </Button>
    </div>
  )
}

export function Pagination({
  page,
  totalPages,
  totalItems,
  onChange,
}: {
  page: number
  totalPages: number
  totalItems: number
  onChange: (page: number) => void
}) {
  return (
    <div className="flex flex-col items-center justify-between gap-3 border-t border-[var(--border-card)] px-1 pt-4 text-xs text-[var(--text-secondary)] sm:flex-row">
      <p>
        Menampilkan halaman <span className="font-semibold text-[var(--text-primary)]">{page}</span> dari{' '}
        <span className="font-semibold text-[var(--text-primary)]">{Math.max(totalPages, 1)}</span> — total{' '}
        <span className="font-semibold text-[var(--text-primary)]">{totalItems}</span> data
      </p>
      <div className="flex items-center gap-2">
        <Button variant="secondary" disabled={page <= 1} onClick={() => onChange(page - 1)}>
          <ChevronLeft className="h-4 w-4" /> Sebelumnya
        </Button>
        <Button variant="secondary" disabled={page >= totalPages} onClick={() => onChange(page + 1)}>
          Berikutnya <ChevronRight className="h-4 w-4" />
        </Button>
      </div>
    </div>
  )
}

export function Modal({
  title,
  description,
  onClose,
  children,
  footer,
}: {
  title: string
  description?: string
  onClose: () => void
  children: ReactNode
  footer?: ReactNode
}) {
  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-slate-950/50 p-4 backdrop-blur-sm">
      <div className="mt-10 w-full max-w-2xl rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xl">
        <div className="flex items-start justify-between gap-4 border-b border-[var(--border-card)] px-5 py-4">
          <div>
            <h2 className="text-base font-bold text-[var(--text-primary)]">{title}</h2>
            {description && <p className="mt-1 text-xs text-[var(--text-secondary)]">{description}</p>}
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"
            aria-label="Tutup dialog"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
        <div className="max-h-[65vh] overflow-y-auto px-5 py-4">{children}</div>
        {footer && <div className="flex flex-wrap justify-end gap-2 border-t border-[var(--border-card)] px-5 py-3">{footer}</div>}
      </div>
    </div>
  )
}

export function humanMinutes(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(Number(value))) return '-'
  const minutes = Math.max(0, Math.round(Number(value)))
  const hours = Math.floor(minutes / 60)
  const rest = minutes % 60
  if (hours === 0) return `${rest} menit`
  if (rest === 0) return `${hours} jam`
  return `${hours} jam ${rest} menit`
}

export function currentPeriod(): string {
  const now = new Date()
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
}

export function periodLabel(period: string): string {
  if (!period) return '-'
  const [year, month] = period.split('-')
  if (!year || !month) return period
  const date = new Date(Number(year), Number(month) - 1, 1)
  if (Number.isNaN(date.getTime())) return period
  return new Intl.DateTimeFormat('id-ID', { month: 'long', year: 'numeric' }).format(date)
}

export function hoursLabel(value: string | null | undefined): string {
  if (!value) return '-'
  return value.slice(0, 5)
}

export function AuditValue({ value }: { value: unknown }): ReactNode {
  if (value === null || value === undefined || value === '') return <span className="text-[var(--text-secondary)]">-</span>
  if (typeof value === 'boolean') return value ? 'Ya' : 'Tidak'
  if (typeof value === 'number') {
    if (Number.isInteger(value) && Math.abs(value) > 999) {
      return new Intl.NumberFormat('id-ID').format(value)
    }
    return String(value)
  }
  if (typeof value === 'object') {
    return Object.entries(value as Record<string, unknown>)
      .map(([key, val]) => `${humanizeEnum(key)}: ${typeof val === 'object' ? JSON.stringify(val) : String(val ?? '-')}`)
      .join(' • ')
  }
  const text = String(value)
  if (value instanceof Date) return text
  if (/^\d{4}-\d{2}-\d{2}T/.test(text)) {
    const date = new Date(text)
    if (!Number.isNaN(date.getTime())) {
      return new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'short' }).format(date)
    }
  }
  return text
}
