import { useMemo, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { CalendarCheck2, CheckCircle2, PencilLine } from 'lucide-react'
import {
  Alert,
  Button,
  EmptyState,
  Field,
  LoadingBlock,
  PageHeader,
  SectionCard,
  SelectInput,
  TextArea,
  TextInput,
} from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { formatDate } from '../../catalog/format'
import { useAttendanceOptions, useDailySummaries, useDebouncedValue } from '../hooks/useAttendanceQueries'
import { attendanceApi } from '../services/attendanceApi'
import {
  currentPeriod,
  FilterActions,
  hoursLabel,
  humanMinutes,
  Modal,
  Pagination,
  StatusBadge,
} from '../components/shared'
import type { DailyAttendance } from '../types'

interface Filters {
  period: string
  date_from: string
  date_to: string
  outlet_id: string
  shift_id: string
  status: string
  is_verified: string
  search: string
}

const DEFAULT_FILTERS: Filters = {
  period: currentPeriod(),
  date_from: '',
  date_to: '',
  outlet_id: '',
  shift_id: '',
  status: '',
  is_verified: '',
  search: '',
}

/** Approved late-arrival / early-leave permit details with excused vs unexcused minutes. */
function PermitNotes({ row }: { row: DailyAttendance }) {
  const hasLate = Boolean(row.late_permit_id)
  const hasEarly = Boolean(row.early_leave_permit_id)
  if (!hasLate && !hasEarly) return <span className="text-[var(--text-secondary)]">-</span>
  return (
    <div className="space-y-1.5">
      {hasLate && (
        <div className="rounded-lg border border-sky-500/30 bg-sky-500/10 px-2 py-1 text-sky-700 dark:text-sky-300">
          <p className="font-semibold">Izin Datang Terlambat{row.late_permit_number ? ` · ${row.late_permit_number}` : ''}</p>
          <p className="text-[10px]">Terizin {humanMinutes(row.excused_late_minutes)} • Tanpa izin {humanMinutes(row.late_minutes)}</p>
        </div>
      )}
      {hasEarly && (
        <div className="rounded-lg border border-amber-500/30 bg-amber-500/10 px-2 py-1 text-amber-700 dark:text-amber-300">
          <p className="font-semibold">Izin Pulang Cepat{row.early_leave_permit_number ? ` · ${row.early_leave_permit_number}` : ''}</p>
          <p className="text-[10px]">Terizin {humanMinutes(row.excused_early_leave_minutes)} • Tanpa izin {humanMinutes(row.early_leave_minutes)}</p>
        </div>
      )}
    </div>
  )
}

export function AttendanceDailyPage() {
  const qc = useQueryClient()
  const [draft, setDraft] = useState<Filters>(DEFAULT_FILTERS)
  const [applied, setApplied] = useState<Filters>(DEFAULT_FILTERS)
  const [page, setPage] = useState(1)
  const debouncedSearch = useDebouncedValue(draft.search, 350)
  const options = useAttendanceOptions()
  const [editing, setEditing] = useState<DailyAttendance | null>(null)
  const [verifying, setVerifying] = useState<DailyAttendance | null>(null)
  const [shiftId, setShiftId] = useState('')
  const [reason, setReason] = useState('')
  const [verifyNote, setVerifyNote] = useState('')
  const [banner, setBanner] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  const params = useMemo(
    () => ({
      // An explicit date range overrides the month period on the backend.
      period: !applied.date_from && !applied.date_to ? applied.period || undefined : undefined,
      date_from: applied.date_from || undefined,
      date_to: applied.date_to || undefined,
      outlet_id: applied.outlet_id ? Number(applied.outlet_id) : undefined,
      shift_id: applied.shift_id ? Number(applied.shift_id) : undefined,
      status: applied.status || undefined,
      is_verified: applied.is_verified === '' ? undefined : applied.is_verified === 'true',
      search: debouncedSearch || undefined,
      page,
      limit: 25,
    }),
    [applied, debouncedSearch, page],
  )
  const daily = useDailySummaries(params)
  const dateRangeError = useMemo(
    () =>
      draft.date_from && draft.date_to && draft.date_to < draft.date_from
        ? 'Tanggal selesai tidak boleh lebih awal dari tanggal mulai.'
        : null,
    [draft.date_from, draft.date_to],
  )

  const editShift = useMutation({
    mutationFn: () => attendanceApi.editDailyShift(editing!.id, Number(shiftId), reason.trim()),
    onSuccess: () => {
      setBanner('Shift berhasil diubah. Keterlambatan, pulang cepat, dan status telah dihitung ulang.')
      setError(null)
      setEditing(null)
      setShiftId('')
      setReason('')
      void qc.invalidateQueries({ queryKey: ['attendance-daily'] })
      void qc.invalidateQueries({ queryKey: ['attendance-audit'] })
      void qc.invalidateQueries({ queryKey: ['attendance-schedules'] })
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal mengubah shift pada rekap harian')),
  })

  const verify = useMutation({
    mutationFn: () => attendanceApi.verifyDaily(verifying!.id, verifyNote.trim()),
    onSuccess: () => {
      setBanner('Rekap kehadiran berhasil diverifikasi.')
      setError(null)
      setVerifying(null)
      setVerifyNote('')
      void qc.invalidateQueries({ queryKey: ['attendance-daily'] })
      void qc.invalidateQueries({ queryKey: ['attendance-audit'] })
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal memverifikasi rekap kehadiran')),
  })

  const rows = daily.data?.items ?? []
  const meta = daily.data?.meta

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="Attendance"
        title="Summary Daily"
        description="Rekap kehadiran harian seluruh karyawan. Ubah shift langsung dari tabel dengan rekalkulasi otomatis dan jejak audit."
      />

      {banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}
      {error && <Alert tone="error" onClose={() => setError(null)}>{error}</Alert>}

      <SectionCard title="Filter Rekap Harian">
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-3">
          <Field label="Periode Bulan" hint="Diabaikan bila rentang tanggal diisi.">
            <TextInput type="month" value={draft.period} onChange={(e) => setDraft({ ...draft, period: e.target.value })} />
          </Field>
          <Field label="Tanggal Mulai">
            <TextInput
              type="date"
              value={draft.date_from}
              max={draft.date_to || undefined}
              onChange={(e) => setDraft({ ...draft, date_from: e.target.value })}
              data-testid="attendance-daily-date-from"
            />
          </Field>
          <Field label="Tanggal Selesai" error={dateRangeError}>
            <TextInput
              type="date"
              value={draft.date_to}
              min={draft.date_from || undefined}
              onChange={(e) => setDraft({ ...draft, date_to: e.target.value })}
              data-testid="attendance-daily-date-to"
            />
          </Field>
          <Field label="Cabang / Outlet">
            <SelectInput value={draft.outlet_id} onChange={(e) => setDraft({ ...draft, outlet_id: e.target.value })}>
              <option value="">Semua Cabang</option>
              {(options.data?.outlets ?? []).map((outlet) => (
                <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Shift">
            <SelectInput value={draft.shift_id} onChange={(e) => setDraft({ ...draft, shift_id: e.target.value })}>
              <option value="">Semua Shift</option>
              {(options.data?.shifts ?? []).map((shift) => (
                <option key={shift.id} value={shift.id}>{shift.name}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Status Kehadiran">
            <SelectInput value={draft.status} onChange={(e) => setDraft({ ...draft, status: e.target.value })}>
              <option value="">Semua Status</option>
              <option value="PRESENT">Hadir</option>
              <option value="LATE">Terlambat</option>
              <option value="ABSENT">Tidak Hadir</option>
              <option value="ON_LEAVE">Cuti / Izin</option>
              <option value="OFFICIAL_DUTY">Dinas Luar</option>
            </SelectInput>
          </Field>
          <Field label="Status Verifikasi">
            <SelectInput value={draft.is_verified} onChange={(e) => setDraft({ ...draft, is_verified: e.target.value })}>
              <option value="">Semua</option>
              <option value="true">Sudah Diverifikasi</option>
              <option value="false">Belum Diverifikasi</option>
            </SelectInput>
          </Field>
          <Field label="Cari Karyawan">
            <TextInput
              placeholder="Nama atau nomor karyawan"
              value={draft.search}
              onChange={(e) => setDraft({ ...draft, search: e.target.value })}
            />
          </Field>
        </div>
        <div className="mt-4">
          <FilterActions
            onApply={() => {
              if (dateRangeError) {
                setError(dateRangeError)
                return
              }
              setError(null)
              setApplied(draft)
              setPage(1)
            }}
            onReset={() => {
              setDraft(DEFAULT_FILTERS)
              setApplied(DEFAULT_FILTERS)
              setPage(1)
              setError(null)
            }}
          />
        </div>
      </SectionCard>

      <SectionCard title="Daftar Rekap Harian" description="Klik Ubah Shift untuk menyesuaikan jadwal beserta rekalkulasi.">
        {daily.isLoading ? (
          <LoadingBlock />
        ) : rows.length === 0 ? (
          <EmptyState icon={CalendarCheck2} title="Tidak ada rekap kehadiran" description="Sesuaikan filter periode atau cabang untuk melihat data lain." />
        ) : (
          <div className="space-y-4">
            <div className="grid grid-cols-1 gap-3 md:hidden">
              {rows.map((row) => (
                <div key={row.id} className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <p className="text-sm font-semibold text-[var(--text-primary)]">{row.employee_name}</p>
                      <p className="text-[11px] text-[var(--text-secondary)]">{row.employee_number} • {row.position_name ?? '-'}</p>
                    </div>
                    <StatusBadge value={row.status} />
                  </div>
                  <div className="mt-2 grid grid-cols-2 gap-2 text-[11px] text-[var(--text-secondary)]">
                    <p>Tanggal: {formatDate(row.work_date)}</p>
                    <p>Shift: {row.shift_name ?? '-'}</p>
                    <p>Masuk: {row.clock_in_at ? row.clock_in_at.slice(11, 16) : '-'}</p>
                    <p>Keluar: {row.clock_out_at ? row.clock_out_at.slice(11, 16) : '-'}</p>
                    <p>Telat: {humanMinutes(row.late_minutes)}</p>
                    <p>Durasi: {humanMinutes(row.total_work_minutes)}</p>
                  </div>
                  <div className="mt-2 text-[11px]">
                    <PermitNotes row={row} />
                  </div>
                  <div className="mt-3 flex gap-2">
                    <Button variant="secondary" onClick={() => { setEditing(row); setShiftId(String(row.shift_id ?? '')); setReason('') }}>
                      <PencilLine className="h-4 w-4" /> Ubah Shift
                    </Button>
                    {!row.is_verified && (
                      <Button variant="primary" onClick={() => setVerifying(row)}>
                        <CheckCircle2 className="h-4 w-4" /> Verifikasi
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
                    <th className="px-2 py-2">Tanggal</th>
                    <th className="px-2 py-2">Karyawan</th>
                    <th className="px-2 py-2">Shift</th>
                    <th className="px-2 py-2">Masuk</th>
                    <th className="px-2 py-2">Keluar</th>
                    <th className="px-2 py-2">Telat</th>
                    <th className="px-2 py-2">Durasi</th>
                    <th className="px-2 py-2">Izin Waktu</th>
                    <th className="px-2 py-2">Status</th>
                    <th className="px-2 py-2">Verifikasi</th>
                    <th className="px-2 py-2 text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row) => (
                    <tr key={row.id} className="border-b border-[var(--border-card)]/60">
                      <td className="px-2 py-2.5 text-[var(--text-primary)]">{formatDate(row.work_date)}</td>
                      <td className="px-2 py-2.5">
                        <p className="font-semibold text-[var(--text-primary)]">{row.employee_name}</p>
                        <p className="text-[11px] text-[var(--text-secondary)]">{row.employee_number} • {row.position_name ?? '-'}</p>
                      </td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">
                        {row.shift_name ?? '-'}
                        {row.shift_start && <span className="block text-[11px]">{hoursLabel(row.shift_start)} - {hoursLabel(row.shift_end)}</span>}
                      </td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{row.clock_in_at ? row.clock_in_at.slice(11, 16) : '-'}</td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{row.clock_out_at ? row.clock_out_at.slice(11, 16) : '-'}</td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{humanMinutes(row.late_minutes)}</td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{humanMinutes(row.total_work_minutes)}</td>
                      <td className="px-2 py-2.5">
                        <PermitNotes row={row} />
                      </td>
                      <td className="px-2 py-2.5"><StatusBadge value={row.status} /></td>
                      <td className="px-2 py-2.5">
                        {row.is_verified ? (
                          <span className="text-[11px] text-emerald-600 dark:text-emerald-400">Oleh {row.verified_by_name ?? 'Atasan'}</span>
                        ) : (
                          <span className="text-[11px] text-amber-600 dark:text-amber-400">Belum</span>
                        )}
                      </td>
                      <td className="px-2 py-2.5 text-right">
                        <div className="flex justify-end gap-1.5">
                          <Button variant="secondary" onClick={() => { setEditing(row); setShiftId(String(row.shift_id ?? '')); setReason('') }}>
                            Ubah Shift
                          </Button>
                          {!row.is_verified && (
                            <Button variant="primary" onClick={() => setVerifying(row)}>Verifikasi</Button>
                          )}
                        </div>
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

      {editing && (
        <Modal
          title="Ubah Shift Rekap Harian"
          description={`${editing.employee_name} • ${formatDate(editing.work_date)}`}
          onClose={() => setEditing(null)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setEditing(null)}>Batal</Button>
              <Button
                variant="primary"
                disabled={!shiftId || !reason.trim() || editShift.isPending}
                onClick={() => editShift.mutate()}
              >
                {editShift.isPending ? 'Menyimpan...' : 'Simpan Perubahan'}
              </Button>
            </>
          }
        >
          <div className="space-y-4">
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <Field label="Shift Saat Ini"><TextInput value={editing.shift_name ?? '-'} disabled /></Field>
              <Field label="Shift Pengganti" required>
                <SelectInput value={shiftId} onChange={(e) => setShiftId(e.target.value)} data-testid="attendance-shift-select">
                  <option value="">Pilih shift</option>
                  {(options.data?.shifts ?? []).map((shift) => (
                    <option key={shift.id} value={shift.id}>{shift.name} ({hoursLabel(shift.start_time)} - {hoursLabel(shift.end_time)})</option>
                  ))}
                </SelectInput>
              </Field>
            </div>
            <Field label="Alasan Perubahan" required hint="Alasan wajib diisi dan tercatat pada audit log.">
              <TextArea rows={3} value={reason} onChange={(e) => setReason(e.target.value)} placeholder="Contoh: Karyawan ditukar ke shift sore karena kebutuhan operasional klinik." data-testid="attendance-shift-reason" />
            </Field>
            <Alert tone="info">Perubahan shift akan menyinkronkan roster kerja dan menghitung ulang keterlambatan, pulang cepat, serta status kehadiran.</Alert>
          </div>
        </Modal>
      )}

      {verifying && (
        <Modal
          title="Verifikasi Rekap Kehadiran"
          description={`${verifying.employee_name} • ${formatDate(verifying.work_date)}`}
          onClose={() => setVerifying(null)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setVerifying(null)}>Batal</Button>
              <Button variant="primary" disabled={verify.isPending} onClick={() => verify.mutate()}>
                {verify.isPending ? 'Memverifikasi...' : 'Verifikasi'}
              </Button>
            </>
          }
        >
          <Field label="Catatan Verifikasi" hint="Opsional, misalnya penjelasan presensi di luar geofence.">
            <TextArea rows={3} value={verifyNote} onChange={(e) => setVerifyNote(e.target.value)} />
          </Field>
        </Modal>
      )}
    </div>
  )
}
