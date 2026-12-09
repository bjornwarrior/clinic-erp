import { useMemo, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { CalendarClock, Lock, LockOpen, RefreshCw } from 'lucide-react'
import {
  Alert,
  Badge,
  Button,
  EmptyState,
  Field,
  LoadingBlock,
  PageHeader,
  SectionCard,
  SelectInput,
  StatCard,
  TextArea,
  TextInput,
} from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { formatDateTime, formatNumber } from '../../catalog/format'
import { useAttendanceOptions, useDebouncedValue, useMonthlySummaries } from '../hooks/useAttendanceQueries'
import { attendanceApi } from '../services/attendanceApi'
import { currentPeriod, FilterActions, Modal, Pagination, periodLabel, StatusBadge } from '../components/shared'

export function AttendanceMonthlyPage() {
  const qc = useQueryClient()
  const [draft, setDraft] = useState({ period: currentPeriod(), outlet_id: '', is_locked: '', search: '' })
  const [applied, setApplied] = useState(draft)
  const [page, setPage] = useState(1)
  const debouncedSearch = useDebouncedValue(draft.search, 350)
  const options = useAttendanceOptions()
  const [lockTarget, setLockTarget] = useState<{ lock: boolean } | null>(null)
  const [reason, setReason] = useState('')
  const [banner, setBanner] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  const params = useMemo(
    () => ({
      period: applied.period,
      outlet_id: applied.outlet_id ? Number(applied.outlet_id) : undefined,
      is_locked: applied.is_locked === '' ? undefined : applied.is_locked === 'true',
      search: debouncedSearch || undefined,
      page,
      limit: 25,
    }),
    [applied, debouncedSearch, page],
  )
  const monthly = useMonthlySummaries(params)
  const rows = monthly.data?.items ?? []
  const meta = monthly.data?.meta

  const totals = rows.reduce(
    (acc, row) => ({
      workDays: acc.workDays + row.total_work_days,
      late: acc.late + row.total_late_minutes,
      early: acc.early + (row.total_early_leave_minutes ?? 0),
      excusedLate: acc.excusedLate + (row.total_excused_late_minutes ?? 0),
      excusedEarly: acc.excusedEarly + (row.total_excused_early_leave_minutes ?? 0),
      permitCount: acc.permitCount + (row.total_time_permit_count ?? 0),
      leave: acc.leave + row.total_leave_days,
      absent: acc.absent + row.total_absent_days,
      overtime: acc.overtime + row.total_overtime_minutes,
    }),
    { workDays: 0, late: 0, early: 0, excusedLate: 0, excusedEarly: 0, permitCount: 0, leave: 0, absent: 0, overtime: 0 },
  )

  const generate = useMutation({
    mutationFn: () => attendanceApi.generateMonthly(applied.period, applied.outlet_id ? Number(applied.outlet_id) : undefined),
    onSuccess: (result) => {
      setBanner(`Rekap bulanan ${periodLabel(result.period)} berhasil dihitung ulang untuk ${result.processed} karyawan.`)
      setError(null)
      void qc.invalidateQueries({ queryKey: ['attendance-monthly'] })
      void qc.invalidateQueries({ queryKey: ['attendance-audit'] })
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal menghitung ulang rekap bulanan')),
  })

  const lock = useMutation({
    mutationFn: () => attendanceApi.lockMonthly(applied.period, lockTarget!.lock, reason.trim(), applied.outlet_id ? Number(applied.outlet_id) : undefined),
    onSuccess: (result) => {
      setBanner(
        result.is_locked
          ? `Periode ${periodLabel(result.period)} dikunci untuk payroll (${result.affected} karyawan).`
          : `Periode ${periodLabel(result.period)} dibuka kembali (${result.affected} karyawan).`,
      )
      setError(null)
      setLockTarget(null)
      setReason('')
      void qc.invalidateQueries({ queryKey: ['attendance-monthly'] })
      void qc.invalidateQueries({ queryKey: ['attendance-audit'] })
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal mengubah status penguncian periode')),
  })

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="Attendance"
        title="Monthly Summary"
        description="Matriks rekapitulasi kehadiran bulanan siap payroll. Hitung ulang dari rekap harian lalu kunci periode sebelum proses penggajian."
        actions={
          <>
            <Button variant="secondary" onClick={() => generate.mutate()} disabled={generate.isPending || !applied.period} data-testid="attendance-monthly-generate">
              <RefreshCw className="h-4 w-4" /> {generate.isPending ? 'Menghitung...' : 'Hitung Ulang'}
            </Button>
            <Button variant="primary" onClick={() => { setLockTarget({ lock: true }); setReason('') }} disabled={!applied.period}>
              <Lock className="h-4 w-4" /> Kunci Periode
            </Button>
            <Button variant="secondary" onClick={() => { setLockTarget({ lock: false }); setReason('') }} disabled={!applied.period}>
              <LockOpen className="h-4 w-4" /> Buka Kunci
            </Button>
          </>
        }
      />

      {banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}
      {error && <Alert tone="error" onClose={() => setError(null)}>{error}</Alert>}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-4">
        <StatCard label="Total Hari Kerja" value={formatNumber(totals.workDays)} subtext={periodLabel(applied.period)} />
        <StatCard label="Total Keterlambatan" value={`${formatNumber(totals.late)} menit`} tone="warning" subtext="Akumulasi" />
        <StatCard label="Total Cuti / Izin" value={`${formatNumber(totals.leave)} hari`} tone="info" subtext="Disetujui" />
        <StatCard label="Total Absen" value={`${formatNumber(totals.absent)} hari`} tone="danger" subtext="Perlu tindak lanjut" />
        <StatCard label="Total Pulang Cepat" value={`${formatNumber(totals.early)} menit`} tone="warning" subtext="Tanpa izin" />
        <StatCard label="Telat Terizin" value={`${formatNumber(totals.excusedLate)} menit`} tone="info" subtext="Izin disetujui" />
        <StatCard label="Pulang Cepat Terizin" value={`${formatNumber(totals.excusedEarly)} menit`} tone="info" subtext="Izin disetujui" />
        <StatCard label="Jumlah Izin Waktu" value={formatNumber(totals.permitCount)} tone="neutral" subtext="Hari kerja berizin" />
      </div>

      <SectionCard title="Filter Rekap Bulanan">
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-4">
          <Field label="Periode Bulan">
            <TextInput type="month" value={draft.period} onChange={(e) => setDraft({ ...draft, period: e.target.value })} />
          </Field>
          <Field label="Cabang / Outlet">
            <SelectInput value={draft.outlet_id} onChange={(e) => setDraft({ ...draft, outlet_id: e.target.value })}>
              <option value="">Semua Cabang</option>
              {(options.data?.outlets ?? []).map((outlet) => (
                <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Status Periode">
            <SelectInput value={draft.is_locked} onChange={(e) => setDraft({ ...draft, is_locked: e.target.value })}>
              <option value="">Semua</option>
              <option value="true">Terkunci</option>
              <option value="false">Terbuka</option>
            </SelectInput>
          </Field>
          <Field label="Cari Karyawan">
            <TextInput placeholder="Nama atau nomor karyawan" value={draft.search} onChange={(e) => setDraft({ ...draft, search: e.target.value })} />
          </Field>
        </div>
        <div className="mt-4">
          <FilterActions
            onApply={() => { setApplied(draft); setPage(1) }}
            onReset={() => { const reset = { period: currentPeriod(), outlet_id: '', is_locked: '', search: '' }; setDraft(reset); setApplied(reset); setPage(1) }}
          />
        </div>
      </SectionCard>

      <SectionCard title={`Matriks Rekap ${periodLabel(applied.period)}`} description="Angka dihasilkan dari agregasi rekap harian di service layer, bukan stored procedure.">
        {monthly.isLoading ? (
          <LoadingBlock />
        ) : rows.length === 0 ? (
          <EmptyState
            icon={CalendarClock}
            title="Rekap bulanan belum tersedia"
            description="Tekan Hitung Ulang untuk membentuk rekap dari data kehadiran harian pada periode ini."
          />
        ) : (
          <div className="space-y-4">
            <div className="overflow-x-auto">
              <table className="w-full min-w-[1280px] text-left text-xs">
                <thead>
                  <tr className="border-b border-[var(--border-card)] text-[11px] uppercase tracking-wider text-[var(--text-secondary)]">
                    <th className="px-2 py-2">Karyawan</th>
                    <th className="px-2 py-2">Jabatan</th>
                    <th className="px-2 py-2 text-right">Hadir</th>
                    <th className="px-2 py-2 text-right">Telat</th>
                    <th className="px-2 py-2 text-right">Pulang Cepat</th>
                    <th className="px-2 py-2 text-right">Telat Terizin</th>
                    <th className="px-2 py-2 text-right">Pulang Cepat Terizin</th>
                    <th className="px-2 py-2 text-right">Jumlah Izin Waktu</th>
                    <th className="px-2 py-2 text-right">Cuti</th>
                    <th className="px-2 py-2 text-right">Absen</th>
                    <th className="px-2 py-2 text-right">Lembur</th>
                    <th className="px-2 py-2">Diproses</th>
                    <th className="px-2 py-2">Status</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row) => (
                    <tr key={row.id} className="border-b border-[var(--border-card)]/60">
                      <td className="px-2 py-2.5">
                        <p className="font-semibold text-[var(--text-primary)]">{row.employee_name}</p>
                        <p className="text-[11px] text-[var(--text-secondary)]">{row.employee_number} • {row.outlet_name ?? '-'}</p>
                      </td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{row.position_name ?? '-'}</td>
                      <td className="px-2 py-2.5 text-right text-[var(--text-primary)]">{formatNumber(row.total_work_days)}</td>
                      <td className="px-2 py-2.5 text-right text-[var(--text-secondary)]">{formatNumber(row.total_late_minutes)} menit</td>
                      <td className="px-2 py-2.5 text-right text-[var(--text-secondary)]">{formatNumber(row.total_early_leave_minutes ?? 0)} menit</td>
                      <td className="px-2 py-2.5 text-right text-sky-600 dark:text-sky-400" data-testid="monthly-excused-late">{formatNumber(row.total_excused_late_minutes ?? 0)} menit</td>
                      <td className="px-2 py-2.5 text-right text-amber-600 dark:text-amber-400" data-testid="monthly-excused-early">{formatNumber(row.total_excused_early_leave_minutes ?? 0)} menit</td>
                      <td className="px-2 py-2.5 text-right text-[var(--text-primary)]" data-testid="monthly-permit-count">{formatNumber(row.total_time_permit_count ?? 0)}</td>
                      <td className="px-2 py-2.5 text-right text-[var(--text-secondary)]">{formatNumber(row.total_leave_days)} hari</td>
                      <td className="px-2 py-2.5 text-right text-[var(--text-secondary)]">{formatNumber(row.total_absent_days)} hari</td>
                      <td className="px-2 py-2.5 text-right text-[var(--text-secondary)]">{formatNumber(row.total_overtime_minutes)} menit</td>
                      <td className="px-2 py-2.5 text-[11px] text-[var(--text-secondary)]">{formatDateTime(row.processed_at)}</td>
                      <td className="px-2 py-2.5">
                        {row.is_locked ? <Badge tone="danger">Terkunci</Badge> : <StatusBadge value="UNLOCKED" />}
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

      {lockTarget && (
        <Modal
          title={lockTarget.lock ? 'Kunci Periode Payroll' : 'Buka Kunci Periode'}
          description={`Periode ${periodLabel(applied.period)}${applied.outlet_id ? ' • cabang terpilih' : ' • seluruh cabang'}`}
          onClose={() => setLockTarget(null)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setLockTarget(null)}>Batal</Button>
              <Button variant={lockTarget.lock ? 'primary' : 'danger'} disabled={!reason.trim() || lock.isPending} onClick={() => lock.mutate()}>
                {lock.isPending ? 'Memproses...' : lockTarget.lock ? 'Kunci Periode' : 'Buka Kunci'}
              </Button>
            </>
          }
        >
          <div className="space-y-4">
            <Alert tone={lockTarget.lock ? 'warning' : 'info'}>
              {lockTarget.lock
                ? 'Setelah dikunci, perubahan shift, koreksi, dan approval cuti pada periode ini akan ditolak hingga kunci dibuka.'
                : 'Membuka kunci mengizinkan kembali perubahan data kehadiran pada periode ini.'}
            </Alert>
            <Field label="Alasan" required hint="Alasan wajib diisi dan tercatat pada audit log.">
              <TextArea rows={3} value={reason} onChange={(e) => setReason(e.target.value)} data-testid="attendance-lock-reason" />
            </Field>
          </div>
        </Modal>
      )}
    </div>
  )
}
