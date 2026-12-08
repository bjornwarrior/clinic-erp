import { useMemo, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { CalendarDays, CalendarPlus, PencilLine, Sparkles } from 'lucide-react'
import {
  Alert,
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
  Toggle,
} from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { formatDate } from '../../catalog/format'
import { useAttendanceOptions, useDebouncedValue, useWorkSchedules } from '../hooks/useAttendanceQueries'
import { attendanceApi } from '../services/attendanceApi'
import { currentPeriod, FilterActions, hoursLabel, Modal, Pagination, periodLabel, StatusBadge } from '../components/shared'
import type { WorkSchedule } from '../types'

interface Filters {
  period: string
  date_from: string
  date_to: string
  outlet_id: string
  search: string
}

function defaultFilters(): Filters {
  return { period: currentPeriod(), date_from: '', date_to: '', outlet_id: '', search: '' }
}

interface ScheduleDraft {
  employee_id: string
  outlet_id: string
  shift_id: string
  work_date: string
  is_floating: boolean
  status: string
}

function emptyDraft(outletId: string): ScheduleDraft {
  return {
    employee_id: '',
    outlet_id: outletId,
    shift_id: '',
    work_date: new Date().toISOString().slice(0, 10),
    is_floating: false,
    status: 'SCHEDULED',
  }
}

export function AttendanceSchedulesPage() {
  const qc = useQueryClient()
  const [draft, setDraft] = useState<Filters>(defaultFilters)
  const [applied, setApplied] = useState<Filters>(defaultFilters)
  const [page, setPage] = useState(1)
  const debouncedSearch = useDebouncedValue(draft.search, 350)
  const options = useAttendanceOptions()

  const [createOpen, setCreateOpen] = useState(false)
  const [createDraft, setCreateDraft] = useState<ScheduleDraft>(emptyDraft(''))
  const [generateOpen, setGenerateOpen] = useState(false)
  const [generateForm, setGenerateForm] = useState({ period: currentPeriod(), outlet_id: '', shift_id: '', overwrite: false })
  const [editing, setEditing] = useState<WorkSchedule | null>(null)
  const [editForm, setEditForm] = useState({ shift_id: '', status: 'SCHEDULED', reason: '' })
  const [banner, setBanner] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  const params = useMemo(
    () => ({
      period: !applied.date_from && !applied.date_to ? applied.period || undefined : undefined,
      date_from: applied.date_from || undefined,
      date_to: applied.date_to || undefined,
      outlet_id: applied.outlet_id ? Number(applied.outlet_id) : undefined,
      search: debouncedSearch || undefined,
      page,
      limit: 25,
    }),
    [applied, debouncedSearch, page],
  )
  const schedules = useWorkSchedules(params)
  const dateRangeError = useMemo(
    () =>
      draft.date_from && draft.date_to && draft.date_to < draft.date_from
        ? 'Tanggal selesai tidak boleh lebih awal dari tanggal mulai.'
        : null,
    [draft.date_from, draft.date_to],
  )
  const rows = schedules.data?.items ?? []
  const meta = schedules.data?.meta

  const invalidate = () => {
    void qc.invalidateQueries({ queryKey: ['attendance-schedules'] })
    void qc.invalidateQueries({ queryKey: ['attendance-daily'] })
    void qc.invalidateQueries({ queryKey: ['attendance-audit'] })
  }

  const create = useMutation({
    mutationFn: () =>
      attendanceApi.createSchedule({
        employee_id: createDraft.employee_id,
        outlet_id: Number(createDraft.outlet_id),
        shift_id: Number(createDraft.shift_id),
        work_date: createDraft.work_date,
        is_floating: createDraft.is_floating,
        source: 'MANUAL',
        status: createDraft.status,
      }),
    onSuccess: () => {
      setBanner('Jadwal kerja berhasil ditambahkan ke roster.')
      setError(null)
      setCreateOpen(false)
      setCreateDraft(emptyDraft(''))
      invalidate()
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal menambah jadwal kerja')),
  })

  const generate = useMutation({
    mutationFn: () =>
      attendanceApi.generateSchedules({
        period: generateForm.period,
        outlet_id: generateForm.outlet_id ? Number(generateForm.outlet_id) : undefined,
        shift_id: generateForm.shift_id ? Number(generateForm.shift_id) : undefined,
        overwrite: generateForm.overwrite,
      }),
    onSuccess: (result) => {
      setBanner(
        `Roster ${periodLabel(result.period)} dibentuk untuk ${result.employees} karyawan: ${result.created} jadwal baru, ${result.skipped_holiday} dilewati karena hari libur.`,
      )
      setError(null)
      setGenerateOpen(false)
      invalidate()
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal membentuk roster otomatis')),
  })

  const update = useMutation({
    mutationFn: () =>
      attendanceApi.updateSchedule(editing!.id, {
        shift_id: editForm.shift_id ? Number(editForm.shift_id) : undefined,
        status: editForm.status,
        reason: editForm.reason.trim(),
      }),
    onSuccess: () => {
      setBanner('Jadwal kerja berhasil diperbarui dan disinkronkan ke rekap harian.')
      setError(null)
      setEditing(null)
      invalidate()
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal memperbarui jadwal kerja')),
  })

  const totalScheduled = rows.filter((row) => row.status !== 'CANCELLED').length

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="Attendance"
        title="Roster & Jadwal Kerja"
        description="Susun roster shift karyawan per periode. Roster otomatis mengikuti konfigurasi jadwal dan kalender hari libur."
        actions={
          <>
            <Button variant="secondary" onClick={() => setGenerateOpen(true)} data-testid="attendance-generate-roster">
              <Sparkles className="h-4 w-4" /> Bentuk Roster Otomatis
            </Button>
            <Button variant="primary" onClick={() => { setCreateDraft(emptyDraft(applied.outlet_id)); setCreateOpen(true) }}>
              <CalendarPlus className="h-4 w-4" /> Tambah Jadwal
            </Button>
          </>
        }
      />

      {banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}
      {error && <Alert tone="error" onClose={() => setError(null)}>{error}</Alert>}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-4">
        <StatCard label="Periode" value={periodLabel(applied.period)} subtext="Roster aktif" />
        <StatCard label="Jadwal Tampil" value={String(totalScheduled)} tone="info" subtext="Pada halaman ini" />
        <StatCard label="Total Baris" value={String(meta?.total_items ?? rows.length)} tone="neutral" subtext="Seluruh periode" />
        <StatCard label="Karyawan Terdaftar" value={String(options.data?.employees.length ?? 0)} tone="primary" subtext="Siap dijadwalkan" />
      </div>

      <SectionCard title="Filter Roster">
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
              data-testid="attendance-schedule-date-from"
            />
          </Field>
          <Field label="Tanggal Selesai" error={dateRangeError}>
            <TextInput
              type="date"
              value={draft.date_to}
              min={draft.date_from || undefined}
              onChange={(e) => setDraft({ ...draft, date_to: e.target.value })}
              data-testid="attendance-schedule-date-to"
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
              const reset = defaultFilters()
              setDraft(reset)
              setApplied(reset)
              setPage(1)
              setError(null)
            }}
          />
        </div>
      </SectionCard>

      <SectionCard title="Daftar Roster Kerja" description="Setiap jadwal menampilkan nama karyawan, shift, dan cabang secara manusiawi.">
        {schedules.isLoading ? (
          <LoadingBlock />
        ) : rows.length === 0 ? (
          <EmptyState
            icon={CalendarDays}
            title="Roster belum terbentuk"
            description="Gunakan tombol Bentuk Roster Otomatis untuk mengisi jadwal sesuai konfigurasi kerja karyawan."
            action={<Button variant="primary" onClick={() => setGenerateOpen(true)}>Bentuk Roster Otomatis</Button>}
          />
        ) : (
          <div className="space-y-4">
            <div className="grid grid-cols-1 gap-3 md:hidden">
              {rows.map((row) => (
                <div key={row.id} className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <p className="text-sm font-semibold text-[var(--text-primary)]">{row.employee_name}</p>
                      <p className="text-[11px] text-[var(--text-secondary)]">{row.employee_number} • {row.outlet_name}</p>
                    </div>
                    <StatusBadge value={row.status} />
                  </div>
                  <div className="mt-2 grid grid-cols-2 gap-2 text-[11px] text-[var(--text-secondary)]">
                    <p>Tanggal: {formatDate(row.work_date)}</p>
                    <p>Shift: {row.shift_name ?? '-'}</p>
                    <p>Jam: {hoursLabel(row.shift_start)} - {hoursLabel(row.shift_end)}</p>
                    <p>Sumber: {row.source}</p>
                  </div>
                  <div className="mt-3">
                    <Button
                      variant="secondary"
                      onClick={() => {
                        setEditing(row)
                        setEditForm({ shift_id: String(row.shift_id), status: row.status, reason: '' })
                      }}
                    >
                      <PencilLine className="h-4 w-4" /> Ubah
                    </Button>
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
                    <th className="px-2 py-2">Jam Kerja</th>
                    <th className="px-2 py-2">Cabang</th>
                    <th className="px-2 py-2">Sumber</th>
                    <th className="px-2 py-2">Status</th>
                    <th className="px-2 py-2 text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row) => (
                    <tr key={row.id} className="border-b border-[var(--border-card)]/60">
                      <td className="px-2 py-2.5 text-[var(--text-primary)]">{formatDate(row.work_date)}</td>
                      <td className="px-2 py-2.5">
                        <p className="font-semibold text-[var(--text-primary)]">{row.employee_name}</p>
                        <p className="text-[11px] text-[var(--text-secondary)]">{row.employee_number}</p>
                      </td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{row.shift_name ?? '-'}</td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{hoursLabel(row.shift_start)} - {hoursLabel(row.shift_end)}</td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{row.outlet_name ?? '-'}</td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{row.source}</td>
                      <td className="px-2 py-2.5"><StatusBadge value={row.status} /></td>
                      <td className="px-2 py-2.5 text-right">
                        <Button
                          variant="secondary"
                          onClick={() => {
                            setEditing(row)
                            setEditForm({ shift_id: String(row.shift_id), status: row.status, reason: '' })
                          }}
                        >
                          Ubah
                        </Button>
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

      {createOpen && (
        <Modal
          title="Tambah Jadwal Kerja"
          description="Jadwal manual untuk satu karyawan pada satu tanggal."
          onClose={() => setCreateOpen(false)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setCreateOpen(false)}>Batal</Button>
              <Button
                variant="primary"
                disabled={!createDraft.employee_id || !createDraft.shift_id || !createDraft.outlet_id || create.isPending}
                onClick={() => create.mutate()}
              >
                {create.isPending ? 'Menyimpan...' : 'Simpan Jadwal'}
              </Button>
            </>
          }
        >
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <Field label="Karyawan" required>
              <SelectInput
                value={createDraft.employee_id}
                onChange={(e) => {
                  const emp = options.data?.employees.find((item) => item.id === e.target.value)
                  setCreateDraft({
                    ...createDraft,
                    employee_id: e.target.value,
                    outlet_id: emp?.outlet_id ? String(emp.outlet_id) : createDraft.outlet_id,
                  })
                }}
              >
                <option value="">Pilih karyawan</option>
                {(options.data?.employees ?? []).map((emp) => (
                  <option key={emp.id} value={emp.id}>{emp.full_name} ({emp.employee_number})</option>
                ))}
              </SelectInput>
            </Field>
            <Field label="Cabang / Outlet" required>
              <SelectInput value={createDraft.outlet_id} onChange={(e) => setCreateDraft({ ...createDraft, outlet_id: e.target.value })}>
                <option value="">Pilih cabang</option>
                {(options.data?.outlets ?? []).map((outlet) => (
                  <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
                ))}
              </SelectInput>
            </Field>
            <Field label="Shift" required>
              <SelectInput value={createDraft.shift_id} onChange={(e) => setCreateDraft({ ...createDraft, shift_id: e.target.value })}>
                <option value="">Pilih shift</option>
                {(options.data?.shifts ?? []).map((shift) => (
                  <option key={shift.id} value={shift.id}>{shift.name} ({hoursLabel(shift.start_time)} - {hoursLabel(shift.end_time)})</option>
                ))}
              </SelectInput>
            </Field>
            <Field label="Tanggal Kerja" required>
              <TextInput type="date" value={createDraft.work_date} onChange={(e) => setCreateDraft({ ...createDraft, work_date: e.target.value })} />
            </Field>
            <Field label="Status Jadwal">
              <SelectInput value={createDraft.status} onChange={(e) => setCreateDraft({ ...createDraft, status: e.target.value })}>
                <option value="SCHEDULED">Terjadwal</option>
                <option value="CONFIRMED">Terkonfirmasi</option>
                <option value="CANCELLED">Dibatalkan</option>
              </SelectInput>
            </Field>
            <div className="flex items-end">
              <Toggle
                checked={createDraft.is_floating}
                onChange={(next) => setCreateDraft({ ...createDraft, is_floating: next })}
                label="Shift Fleksibel"
                description="Ditugaskan tanpa titik kerja tetap"
              />
            </div>
          </div>
        </Modal>
      )}

      {generateOpen && (
        <Modal
          title="Bentuk Roster Otomatis"
          description="Roster dibentuk dari konfigurasi jadwal kerja seluruh karyawan aktif pada periode terpilih."
          onClose={() => setGenerateOpen(false)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setGenerateOpen(false)}>Batal</Button>
              <Button variant="primary" disabled={!generateForm.period || generate.isPending} onClick={() => generate.mutate()} data-testid="attendance-generate-submit">
                {generate.isPending ? 'Membentuk...' : 'Bentuk Roster'}
              </Button>
            </>
          }
        >
          <div className="space-y-3">
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
              <Field label="Periode Bulan" required>
                <TextInput type="month" value={generateForm.period} onChange={(e) => setGenerateForm({ ...generateForm, period: e.target.value })} />
              </Field>
              <Field label="Cabang / Outlet">
                <SelectInput value={generateForm.outlet_id} onChange={(e) => setGenerateForm({ ...generateForm, outlet_id: e.target.value })}>
                  <option value="">Semua Cabang</option>
                  {(options.data?.outlets ?? []).map((outlet) => (
                    <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
                  ))}
                </SelectInput>
              </Field>
              <Field label="Shift Default" hint="Kosongkan untuk memakai shift reguler.">
                <SelectInput value={generateForm.shift_id} onChange={(e) => setGenerateForm({ ...generateForm, shift_id: e.target.value })}>
                  <option value="">Shift Reguler</option>
                  {(options.data?.shifts ?? []).map((shift) => (
                    <option key={shift.id} value={shift.id}>{shift.name}</option>
                  ))}
                </SelectInput>
              </Field>
              <div className="flex items-end">
                <Toggle
                  checked={generateForm.overwrite}
                  onChange={(next) => setGenerateForm({ ...generateForm, overwrite: next })}
                  label="Timpa Jadwal yang Ada"
                  description="Bila aktif, jadwal lama pada periode diganti"
                />
              </div>
            </div>
            <Alert tone="info">
              Hari libur pada kalender perusahaan otomatis dilewati. Semua jadwal dihitung di service layer Go tanpa stored procedure.
            </Alert>
          </div>
        </Modal>
      )}

      {editing && (
        <Modal
          title="Ubah Jadwal Kerja"
          description={`${editing.employee_name} • ${formatDate(editing.work_date)}`}
          onClose={() => setEditing(null)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setEditing(null)}>Batal</Button>
              <Button variant="primary" disabled={!editForm.reason.trim() || update.isPending} onClick={() => update.mutate()}>
                {update.isPending ? 'Menyimpan...' : 'Simpan Perubahan'}
              </Button>
            </>
          }
        >
          <div className="space-y-3">
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
              <Field label="Shift Pengganti">
                <SelectInput value={editForm.shift_id} onChange={(e) => setEditForm({ ...editForm, shift_id: e.target.value })}>
                  {(options.data?.shifts ?? []).map((shift) => (
                    <option key={shift.id} value={shift.id}>{shift.name}</option>
                  ))}
                </SelectInput>
              </Field>
              <Field label="Status Jadwal">
                <SelectInput value={editForm.status} onChange={(e) => setEditForm({ ...editForm, status: e.target.value })}>
                  <option value="SCHEDULED">Terjadwal</option>
                  <option value="CONFIRMED">Terkonfirmasi</option>
                  <option value="CANCELLED">Dibatalkan</option>
                </SelectInput>
              </Field>
            </div>
            <Field label="Alasan Perubahan" required hint="Alasan wajib diisi dan tercatat pada audit log.">
              <TextArea rows={3} value={editForm.reason} onChange={(e) => setEditForm({ ...editForm, reason: e.target.value })} />
            </Field>
          </div>
        </Modal>
      )}
    </div>
  )
}
