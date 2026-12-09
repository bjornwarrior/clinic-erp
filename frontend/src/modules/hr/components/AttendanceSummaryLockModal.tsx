import { Lock, Unlock, X } from 'lucide-react'
import { Button, Field, SelectInput, TextInput } from '../../catalog/ui'
import type { SimpleOption } from '../hooks/useHrQueries'

export function AttendanceSummaryLockModal({
  period,
  outletId,
  outlets,
  onChangePeriod,
  onChangeOutletId,
  onGenerate,
  onLock,
  onUnlock,
  onClose,
  isBusy,
}: {
  period: string
  outletId: number | ''
  outlets: SimpleOption[]
  onChangePeriod: (v: string) => void
  onChangeOutletId: (v: number | '') => void
  onGenerate: () => void
  onLock: () => void
  onUnlock: () => void
  onClose: () => void
  isBusy: boolean
}) {
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="w-full max-w-lg rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <div className="mb-4 flex items-center justify-between border-b border-[var(--border-card)] pb-3">
          <div>
            <h3 className="text-base font-bold text-[var(--text-primary)]">Kompilasi &amp; Kunci Rekap Bulanan</h3>
            <p className="text-xs text-[var(--text-secondary)]">
              Mengunci rekap presensi agar siap diimpor ke modul Payroll.
            </p>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg p-1.5 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]">
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="space-y-4">
          <Field label="Periode (YYYY-MM)" required>
            <TextInput value={period} onChange={(e) => onChangePeriod(e.target.value)} placeholder="2026-12" />
          </Field>

          <Field label="Cabang (Opsional)">
            <SelectInput
              value={outletId === '' ? '' : String(outletId)}
              onChange={(e) => onChangeOutletId(e.target.value ? Number(e.target.value) : '')}
            >
              <option value="">Semua Cabang</option>
              {outlets.map((o) => (
                <option key={String(o.id)} value={String(o.id)}>
                  [{o.code}] {o.name}
                </option>
              ))}
            </SelectInput>
          </Field>
        </div>

        <div className="mt-6 flex flex-wrap justify-end gap-2 border-t border-[var(--border-card)] pt-4">
          <Button variant="secondary" disabled={isBusy} onClick={onGenerate}>
            Generate / Hitung Ulang
          </Button>
          <Button variant="secondary" disabled={isBusy} onClick={onUnlock}>
            <Unlock className="h-3.5 w-3.5" />
            Buka Kunci
          </Button>
          <Button variant="primary" disabled={isBusy} onClick={onLock}>
            <Lock className="h-3.5 w-3.5" />
            Kunci Periode
          </Button>
        </div>
      </div>
    </div>
  )
}
