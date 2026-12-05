import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { CalendarRange, MapPin, Plus } from 'lucide-react'
import { Alert, Button, EmptyState, Field, LoadingBlock, PageHeader, SectionCard, SelectInput, TabBar, TextInput, Toggle } from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { AttendanceSummaryLockModal } from '../components/AttendanceSummaryLockModal'
import { GeofenceMapPreview } from '../components/GeofenceMapPreview'
import { RosterMatrixGrid } from '../components/RosterMatrixGrid'
import { useEmployees, useOutlets, useShifts, useWorkLocations, useWorkSchedules } from '../hooks/useHrQueries'
import { attendanceApi } from '../services/hrApi'

const TABS = [
  { id: 'roster', label: 'Roster Shift', icon: CalendarRange },
  { id: 'geofence', label: 'Lokasi & Geofence', icon: MapPin },
]

export function RosterAndAttendancePage() {
  const qc = useQueryClient()
  const [tab, setTab] = useState('roster')
  const outlets = useOutlets()
  const employees = useEmployees({ limit: 100 })
  const shifts = useShifts()
  const [outletId, setOutletId] = useState<number | ''>('')
  const [month, setMonth] = useState(new Date().toISOString().slice(0, 7))
  const startDate = `${month}-01`
  const endDate = `${month}-31`
  const schedules = useWorkSchedules({ outlet_id: outletId === '' ? undefined : outletId, start_date: startDate, end_date: endDate })
  const locations = useWorkLocations(outletId === '' ? undefined : outletId)

  const [banner, setBanner] = useState<string | null>(null)
  const [err, setErr] = useState<string | null>(null)
  const [showLock, setShowLock] = useState(false)

  const [sched, setSched] = useState({ employee_id: '', outlet_id: '', shift_id: '', work_date: new Date().toISOString().slice(0,10), is_floating: false })
  const [loc, setLoc] = useState({ outlet_id: '', code: '', name: '', latitude: '', longitude: '', radius_meters: '100' })

  const createSchedule = useMutation({
    mutationFn: () => attendanceApi.createSchedule({
      employee_id: sched.employee_id, outlet_id: Number(sched.outlet_id), shift_id: sched.shift_id,
      work_date: sched.work_date, is_floating: sched.is_floating, source: 'MANUAL', status: 'SCHEDULED',
    }),
    onSuccess: () => { setBanner('Jadwal shift berhasil dibuat (validasi anti-bentrok aktif).'); void qc.invalidateQueries({ queryKey: ['att-work-schedules'] }) },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal membuat jadwal (mungkin bentrok shift di outlet/cabang berbeda)')),
  })

  const updateStatus = useMutation({
    mutationFn: ({ id, status }: { id: string; status: string }) => attendanceApi.updateScheduleStatus(id, { status }),
    onSuccess: () => { void qc.invalidateQueries({ queryKey: ['att-work-schedules'] }) },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal update status jadwal')),
  })

  const createLocation = useMutation({
    mutationFn: () => attendanceApi.createWorkLocation({
      outlet_id: Number(loc.outlet_id), code: loc.code.trim(), name: loc.name.trim(),
      latitude: loc.latitude ? Number(loc.latitude) : null, longitude: loc.longitude ? Number(loc.longitude) : null,
      radius_meters: Number(loc.radius_meters || 100), is_active: true,
    }),
    onSuccess: () => { setBanner('Lokasi/geofence berhasil ditambahkan.'); void qc.invalidateQueries({ queryKey: ['att-work-locations'] }); setLoc({ ...loc, code: '', name: '' }) },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal menambah lokasi')),
  })

  const genSummary = useMutation({
    mutationFn: () => attendanceApi.generateMonthlySummaries({ period: month, outlet_id: outletId === '' ? null : outletId }),
    onSuccess: (rows) => { setBanner(`Rekap bulanan ${month} berhasil digenerate (${rows.length} karyawan).`); },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal generate rekap bulanan')),
  })
  const lockSummary = useMutation({
    mutationFn: (lock: boolean) => attendanceApi.lockMonthlySummaries({ period: month, outlet_id: outletId === '' ? null : outletId, lock }),
    onSuccess: (r) => { setBanner(`Rekap ${month} ${r.affected_rows >= 0 ? 'berhasil diperbarui' : ''}. Baris terpengaruh: ${r.affected_rows}.`); setShowLock(false) },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal mengunci/membuka rekap')),
  })

  return (
    <div className="space-y-5">
      <PageHeader eyebrow="HR & Attendance" title="Roster & Kehadiran" description="Jadwal shift (termasuk floating dokter perbantuan), geofence, dan kunci rekap bulanan untuk payroll." actions={<Button variant="secondary" onClick={() => setShowLock(true)}>Kunci / Generate Rekap</Button>} />

      {err && <Alert tone="error" onClose={() => setErr(null)}>{err}</Alert>}
      {banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}

      <div className="flex flex-wrap gap-3 rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <Field label="Cabang">
          <SelectInput value={outletId === '' ? '' : String(outletId)} onChange={(e) => setOutletId(e.target.value ? Number(e.target.value) : '')}>
            <option value="">Semua cabang</option>
            {(outlets.data ?? []).map((o) => <option key={String(o.id)} value={String(o.id)}>[{o.code}] {o.name}</option>)}
          </SelectInput>
        </Field>
        <Field label="Periode (bulan)">
          <TextInput type="month" value={month} onChange={(e) => setMonth(e.target.value)} />
        </Field>
      </div>

      <TabBar tabs={TABS} active={tab} onChange={setTab} />

      {tab === 'roster' && (
        <div className="space-y-4">
          <SectionCard title="Buat Jadwal Shift" description="Sistem menolak jadwal bentrok (lintas outlet) pada tanggal yang sama.">
            <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-6">
              <Field label="Karyawan"><SelectInput value={sched.employee_id} onChange={(e) => setSched({ ...sched, employee_id: e.target.value })}><option value="">Pilih</option>{(employees.data?.data ?? []).map((e) => <option key={e.id} value={e.id}>{e.full_name}</option>)}</SelectInput></Field>
              <Field label="Cabang Praktik"><SelectInput value={sched.outlet_id} onChange={(e) => setSched({ ...sched, outlet_id: e.target.value })}><option value="">Pilih</option>{(outlets.data ?? []).map((o) => <option key={String(o.id)} value={String(o.id)}>[{o.code}] {o.name}</option>)}</SelectInput></Field>
              <Field label="Shift"><SelectInput value={sched.shift_id} onChange={(e) => setSched({ ...sched, shift_id: e.target.value })}><option value="">Pilih</option>{(shifts.data ?? []).map((s) => <option key={s.id} value={s.id}>{s.name} ({s.start_time.slice(0,5)}-{s.end_time.slice(0,5)})</option>)}</SelectInput></Field>
              <Field label="Tanggal"><TextInput type="date" value={sched.work_date} onChange={(e) => setSched({ ...sched, work_date: e.target.value })} /></Field>
              <div className="flex items-end"><Toggle checked={sched.is_floating} onChange={(v) => setSched({ ...sched, is_floating: v })} label="Floating / Perbantuan" description="Dokter tugas luar homebase" /></div>
              <div className="flex items-end"><Button variant="primary" disabled={createSchedule.isPending} onClick={() => { if (!sched.employee_id || !sched.outlet_id || !sched.shift_id) { setErr('Karyawan, cabang, dan shift wajib diisi.'); return; } createSchedule.mutate() }}><Plus className="h-4 w-4" />Tambah Jadwal</Button></div>
            </div>
          </SectionCard>

          <SectionCard title="Matriks Roster" description="Jadwal shift pada periode terpilih.">
            {schedules.isLoading ? <LoadingBlock label="Memuat jadwal..." /> : (
              <RosterMatrixGrid schedules={schedules.data ?? []} canEdit onChangeStatus={(id, status) => updateStatus.mutate({ id, status })} />
            )}
          </SectionCard>
        </div>
      )}

      {tab === 'geofence' && (
        <div className="space-y-4">
          <SectionCard title="Tambah Lokasi Kerja (Geofence)" description="Titik koordinat & radius absensi per cabang.">
            <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-6">
              <Field label="Cabang"><SelectInput value={loc.outlet_id} onChange={(e) => setLoc({ ...loc, outlet_id: e.target.value })}><option value="">Pilih</option>{(outlets.data ?? []).map((o) => <option key={String(o.id)} value={String(o.id)}>[{o.code}] {o.name}</option>)}</SelectInput></Field>
              <Field label="Kode"><TextInput value={loc.code} onChange={(e) => setLoc({ ...loc, code: e.target.value })} placeholder="GEOF-01" /></Field>
              <Field label="Nama Lokasi"><TextInput value={loc.name} onChange={(e) => setLoc({ ...loc, name: e.target.value })} placeholder="Klinik Utama" /></Field>
              <Field label="Latitude"><TextInput value={loc.latitude} onChange={(e) => setLoc({ ...loc, latitude: e.target.value })} placeholder="-6.2" /></Field>
              <Field label="Longitude"><TextInput value={loc.longitude} onChange={(e) => setLoc({ ...loc, longitude: e.target.value })} placeholder="106.8" /></Field>
              <Field label="Radius (m)"><TextInput type="number" value={loc.radius_meters} onChange={(e) => setLoc({ ...loc, radius_meters: e.target.value })} /></Field>
            </div>
            <div className="mt-3 flex justify-end"><Button variant="primary" disabled={createLocation.isPending} onClick={() => { if (!loc.outlet_id || !loc.code || !loc.name) { setErr('Cabang, kode, dan nama lokasi wajib diisi.'); return; } createLocation.mutate() }}>Simpan Lokasi</Button></div>
          </SectionCard>

          <SectionCard title="Daftar Geofence" description="Lokasi absensi yang aktif.">
            {locations.isLoading ? <LoadingBlock label="Memuat lokasi..." /> : (locations.data ?? []).length === 0 ? <EmptyState icon={MapPin} title="Belum ada lokasi" description="Tambahkan geofence cabang." /> : (
              <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">{(locations.data ?? []).map((l) => <GeofenceMapPreview key={l.id} location={l} />)}</div>
            )}
          </SectionCard>
        </div>
      )}

      {showLock && (
        <AttendanceSummaryLockModal
          period={month} outletId={outletId} outlets={outlets.data ?? []}
          onChangePeriod={setMonth} onChangeOutletId={setOutletId}
          onGenerate={() => genSummary.mutate()} onLock={() => lockSummary.mutate(true)} onUnlock={() => lockSummary.mutate(false)}
          onClose={() => setShowLock(false)} isBusy={genSummary.isPending || lockSummary.isPending}
        />
      )}
    </div>
  )
}
