import { CalendarClock, Trash2 } from 'lucide-react'
import { Badge, Button } from '../../catalog/ui'
import type { PractitionerScheduleConfig } from '../types/hr'

const DAYS = ['Minggu', 'Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu']

export function PractitionerQuotaCard({
  config,
  onDelete,
  canEdit,
}: {
  config: PractitionerScheduleConfig
  onDelete?: (id: string) => void
  canEdit?: boolean
}) {
  const dayLabel = config.day_of_week !== null && config.day_of_week >= 0 && config.day_of_week <= 6 ? DAYS[config.day_of_week] : 'Semua Hari'

  return (
    <div className="flex flex-col justify-between rounded-2xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
      <div>
        <div className="flex items-start justify-between gap-2">
          <div>
            <p className="text-sm font-bold text-[var(--text-primary)]">{config.employee_name || 'Praktisi'}</p>
            <p className="text-xs text-[var(--text-secondary)]">{config.outlet_name || `Outlet #${config.outlet_id}`}</p>
          </div>
          <Badge tone={config.is_active ? 'success' : 'neutral'}>{dayLabel}</Badge>
        </div>

        <div className="mt-3 grid grid-cols-2 gap-2 text-xs">
          <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-3 py-2">
            <span className="block text-[10px] font-semibold uppercase text-[var(--text-secondary)]">Kuota Harian</span>
            <span className="font-bold text-[var(--text-primary)]">{config.max_daily_slots} slot</span>
          </div>
          <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-3 py-2">
            <span className="block text-[10px] font-semibold uppercase text-[var(--text-secondary)]">Jam Praktik</span>
            <span className="inline-flex items-center gap-1 font-semibold text-[var(--text-primary)]">
              <CalendarClock className="h-3.5 w-3.5 text-[var(--primary)]" />
              {config.start_time && config.end_time ? `${config.start_time.slice(0, 5)}–${config.end_time.slice(0, 5)}` : 'Fleksibel'}
            </span>
          </div>
        </div>
      </div>

      {canEdit && onDelete && (
        <div className="mt-3 flex justify-end">
          <Button variant="danger" onClick={() => onDelete(config.id)}>
            <Trash2 className="h-3.5 w-3.5" />
            Hapus Aturan
          </Button>
        </div>
      )}
    </div>
  )
}
