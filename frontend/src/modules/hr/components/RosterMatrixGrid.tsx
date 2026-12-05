import { ArrowLeftRight, CalendarDays } from 'lucide-react'
import { Badge, Button, EmptyState } from '../../catalog/ui'
import type { WorkSchedule } from '../types/hr'

export function RosterMatrixGrid({
  schedules,
  onChangeStatus,
  canEdit,
}: {
  schedules: WorkSchedule[]
  onChangeStatus?: (id: string, status: string) => void
  canEdit?: boolean
}) {
  if (schedules.length === 0) {
    return (
      <EmptyState
        icon={CalendarDays}
        title="Belum ada jadwal shift pada filter ini"
        description="Tambahkan jadwal shift baru untuk menyusun roster operasional cabang dan dokter perbantuan."
      />
    )
  }

  return (
    <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)]">
      <div className="overflow-x-auto">
        <table className="w-full border-collapse text-left text-xs">
          <thead>
            <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
              <th className="px-4 py-3">Tanggal</th>
              <th className="px-4 py-3">Karyawan</th>
              <th className="px-4 py-3">Cabang Praktik</th>
              <th className="px-4 py-3">Shift &amp; Jam</th>
              <th className="px-4 py-3">Tipe</th>
              <th className="px-4 py-3">Status</th>
              {canEdit && <th className="px-4 py-3 text-right">Aksi</th>}
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--border-card)]">
            {schedules.map((ws) => (
              <tr key={ws.id} className="hover:bg-[var(--bg-muted)]/40">
                <td className="px-4 py-3 font-mono font-semibold text-[var(--text-primary)]">{ws.work_date}</td>
                <td className="px-4 py-3">
                  <div className="font-semibold text-[var(--text-primary)]">{ws.employee_name}</div>
                  <div className="font-mono text-[11px] text-[var(--text-secondary)]">{ws.employee_number}</div>
                </td>
                <td className="px-4 py-3 text-[var(--text-primary)]">
                  [{ws.outlet_code}] {ws.outlet_name}
                </td>
                <td className="px-4 py-3">
                  <div className="font-semibold text-[var(--text-primary)]">{ws.shift_name}</div>
                  <div className="font-mono text-[11px] text-[var(--text-secondary)]">
                    {ws.shift_start?.slice(0, 5)} – {ws.shift_end?.slice(0, 5)} {ws.is_overnight ? '(Overnight)' : ''}
                  </div>
                </td>
                <td className="px-4 py-3">
                  <div className="flex flex-wrap gap-1">
                    {ws.is_floating ? (
                      <Badge tone="warning">
                        <ArrowLeftRight className="h-3 w-3" />
                        Floating
                      </Badge>
                    ) : (
                      <Badge tone="neutral">Reguler</Badge>
                    )}
                    {ws.source === 'SHIFT_SWAP' && <Badge tone="info">Tukar Shift</Badge>}
                  </div>
                </td>
                <td className="px-4 py-3">
                  <Badge
                    tone={
                      ws.status === 'CONFIRMED' || ws.status === 'COMPLETED'
                        ? 'success'
                        : ws.status === 'CANCELLED'
                          ? 'danger'
                          : 'primary'
                    }
                  >
                    {ws.status}
                  </Badge>
                </td>
                {canEdit && (
                  <td className="px-4 py-3 text-right">
                    <div className="flex justify-end gap-1.5">
                      {ws.status === 'SCHEDULED' && (
                        <Button variant="secondary" onClick={() => onChangeStatus?.(ws.id, 'CONFIRMED')}>
                          Konfirmasi
                        </Button>
                      )}
                      {ws.status !== 'CANCELLED' && (
                        <Button variant="danger" onClick={() => onChangeStatus?.(ws.id, 'CANCELLED')}>
                          Batalkan
                        </Button>
                      )}
                    </div>
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}
