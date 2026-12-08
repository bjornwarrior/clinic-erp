import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { CalendarOff, Clock3, Layers, MapPinned, PencilLine, Plus, Tags } from 'lucide-react'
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
  TabBar,
  TextInput,
  Toggle,
} from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { formatDate } from '../../catalog/format'
import {
  useAttendanceOptions,
  useHolidays,
  useLeaveTypes,
  useShiftPatterns,
  useShifts,
  useWorkLocations,
} from '../hooks/useAttendanceQueries'
import { attendanceApi } from '../services/attendanceApi'
import { hoursLabel, Modal } from '../components/shared'
import type { HolidayCalendar, LeaveType, Shift, ShiftPattern, WorkLocation } from '../types'

const TABS = [
  { id: 'shifts', label: 'Master Shift', icon: Clock3 },
  { id: 'patterns', label: 'Pola Shift', icon: Layers },
  { id: 'locations', label: 'Lokasi Kerja', icon: MapPinned },
  { id: 'holidays', label: 'Kalender Libur', icon: CalendarOff },
  { id: 'leave-types', label: 'Jenis Cuti', icon: Tags },
]

type ModalState =
  | { kind: 'shift'; item: Shift | null }
  | { kind: 'pattern'; item: ShiftPattern | null }
  | { kind: 'location'; item: WorkLocation | null }
  | { kind: 'holiday'; item: HolidayCalendar | null }
  | { kind: 'leave-type'; item: LeaveType | null }
  | null

const emptyShift = { code: '', name: '', start_time: '08:00', end_time: '17:00', grace_minutes: '10', break_start: '', break_end: '', is_overnight: false, is_active: true }
const emptyPattern = { code: '', name: '', pattern_days: '7', description: '', is_active: true }
const emptyLocation = { outlet_id: '', code: '', name: '', latitude: '', longitude: '', radius_meters: '150', is_active: true }
const emptyHoliday = { holiday_date: '', name: '', is_national: true, is_cuti_bersama: false }
const emptyLeaveType = { code: '', name: '', is_paid: true, max_days_per_year: '12', requires_attachment: false, is_active: true }

export function AttendanceMasterPage() {
  const qc = useQueryClient()
  const [tab, setTab] = useState('shifts')
  const options = useAttendanceOptions()
  const shifts = useShifts()
  const patterns = useShiftPatterns()
  const locations = useWorkLocations()
  const [holidayYear, setHolidayYear] = useState(String(new Date().getFullYear()))
  const holidays = useHolidays(Number(holidayYear) || new Date().getFullYear())
  const leaveTypes = useLeaveTypes()

  const [modal, setModal] = useState<ModalState>(null)
  const [banner, setBanner] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  // ---- form state (single shared shape, mirrors the active entity)
  const [shiftForm, setShiftForm] = useState(emptyShift)
  const [patternForm, setPatternForm] = useState(emptyPattern)
  const [locationForm, setLocationForm] = useState(emptyLocation)
  const [holidayForm, setHolidayForm] = useState(emptyHoliday)
  const [leaveTypeForm, setLeaveTypeForm] = useState(emptyLeaveType)

  const invalidateAll = () => {
    void qc.invalidateQueries({ queryKey: ['attendance-shifts'] })
    void qc.invalidateQueries({ queryKey: ['attendance-shift-patterns'] })
    void qc.invalidateQueries({ queryKey: ['attendance-work-locations'] })
    void qc.invalidateQueries({ queryKey: ['attendance-holidays'] })
    void qc.invalidateQueries({ queryKey: ['attendance-leave-types'] })
    void qc.invalidateQueries({ queryKey: ['attendance-options'] })
    void qc.invalidateQueries({ queryKey: ['attendance-audit'] })
  }

  const saveShift = useMutation({
    mutationFn: async () => {
      const payload = {
        code: shiftForm.code.trim().toUpperCase(),
        name: shiftForm.name.trim(),
        start_time: shiftForm.start_time,
        end_time: shiftForm.end_time,
        grace_minutes: Number(shiftForm.grace_minutes || '0'),
        break_start: shiftForm.break_start || null,
        break_end: shiftForm.break_end || null,
        is_overnight: shiftForm.is_overnight,
        is_active: shiftForm.is_active,
      }
      if (modal?.kind === 'shift' && modal.item) return attendanceApi.updateShift(modal.item.id, payload)
      return attendanceApi.createShift(payload)
    },
    onSuccess: () => {
      setBanner(modal?.kind === 'shift' && modal.item ? 'Master shift berhasil diperbarui.' : 'Master shift berhasil ditambahkan.')
      setError(null)
      setModal(null)
      invalidateAll()
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal menyimpan master shift')),
  })

  const savePattern = useMutation({
    mutationFn: async () => {
      const payload = {
        code: patternForm.code.trim().toUpperCase(),
        name: patternForm.name.trim(),
        pattern_days: Number(patternForm.pattern_days || '7'),
        description: patternForm.description || null,
        is_active: patternForm.is_active,
      }
      if (modal?.kind === 'pattern' && modal.item) return attendanceApi.updateShiftPattern(modal.item.id, payload)
      return attendanceApi.createShiftPattern(payload)
    },
    onSuccess: () => {
      setBanner('Pola shift berhasil disimpan.')
      setError(null)
      setModal(null)
      invalidateAll()
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal menyimpan pola shift')),
  })

  const saveLocation = useMutation({
    mutationFn: async () => {
      const payload = {
        outlet_id: Number(locationForm.outlet_id),
        code: locationForm.code.trim().toUpperCase(),
        name: locationForm.name.trim(),
        latitude: locationForm.latitude ? Number(locationForm.latitude) : null,
        longitude: locationForm.longitude ? Number(locationForm.longitude) : null,
        radius_meters: Number(locationForm.radius_meters || '0'),
        is_active: locationForm.is_active,
      }
      if (modal?.kind === 'location' && modal.item) return attendanceApi.updateWorkLocation(modal.item.id, payload)
      return attendanceApi.createWorkLocation(payload)
    },
    onSuccess: () => {
      setBanner('Lokasi kerja berhasil disimpan.')
      setError(null)
      setModal(null)
      invalidateAll()
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal menyimpan lokasi kerja')),
  })

  const saveHoliday = useMutation({
    mutationFn: async () => {
      const payload = {
        holiday_date: holidayForm.holiday_date,
        name: holidayForm.name.trim(),
        is_national: holidayForm.is_national,
        is_cuti_bersama: holidayForm.is_cuti_bersama,
      }
      if (modal?.kind === 'holiday' && modal.item) return attendanceApi.updateHoliday(modal.item.id, payload)
      return attendanceApi.createHoliday(payload)
    },
    onSuccess: () => {
      setBanner('Kalender hari libur berhasil disimpan.')
      setError(null)
      setModal(null)
      invalidateAll()
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal menyimpan kalender hari libur')),
  })

  const saveLeaveType = useMutation({
    mutationFn: async () => {
      const payload = {
        code: leaveTypeForm.code.trim().toUpperCase(),
        name: leaveTypeForm.name.trim(),
        is_paid: leaveTypeForm.is_paid,
        max_days_per_year: leaveTypeForm.max_days_per_year ? Number(leaveTypeForm.max_days_per_year) : null,
        requires_attachment: leaveTypeForm.requires_attachment,
        is_active: leaveTypeForm.is_active,
      }
      if (modal?.kind === 'leave-type' && modal.item) return attendanceApi.updateLeaveType(modal.item.id, payload)
      return attendanceApi.createLeaveType(payload)
    },
    onSuccess: () => {
      setBanner('Jenis cuti berhasil disimpan.')
      setError(null)
      setModal(null)
      invalidateAll()
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal menyimpan jenis cuti')),
  })

  const deactivate = useMutation({
    mutationFn: async (payload: { kind: string; id: number; label: string }) => {
      if (payload.kind === 'shift') return attendanceApi.deactivateShift(payload.id)
      if (payload.kind === 'pattern') return attendanceApi.deactivateShiftPattern(payload.id)
      if (payload.kind === 'location') return attendanceApi.deactivateWorkLocation(payload.id)
      if (payload.kind === 'holiday') return attendanceApi.deleteHoliday(payload.id)
      return attendanceApi.deactivateLeaveType(payload.id)
    },
    onSuccess: (_, payload) => {
      setBanner(`${payload.label} berhasil dinonaktifkan.`)
      setError(null)
      invalidateAll()
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal menonaktifkan data master')),
  })

  const openShift = (item: Shift | null) => {
    setShiftForm(
      item
        ? {
            code: item.code,
            name: item.name,
            start_time: hoursLabel(item.start_time),
            end_time: hoursLabel(item.end_time),
            grace_minutes: String(item.grace_minutes),
            break_start: item.break_start ? hoursLabel(item.break_start) : '',
            break_end: item.break_end ? hoursLabel(item.break_end) : '',
            is_overnight: item.is_overnight,
            is_active: item.is_active,
          }
        : emptyShift,
    )
    setModal({ kind: 'shift', item })
  }
  const openPattern = (item: ShiftPattern | null) => {
    setPatternForm(
      item
        ? { code: item.code, name: item.name, pattern_days: String(item.pattern_days), description: item.description ?? '', is_active: item.is_active }
        : emptyPattern,
    )
    setModal({ kind: 'pattern', item })
  }
  const openLocation = (item: WorkLocation | null) => {
    setLocationForm(
      item
        ? {
            outlet_id: String(item.outlet_id),
            code: item.code,
            name: item.name,
            latitude: item.latitude !== null ? String(item.latitude) : '',
            longitude: item.longitude !== null ? String(item.longitude) : '',
            radius_meters: String(item.radius_meters),
            is_active: item.is_active,
          }
        : { ...emptyLocation, outlet_id: options.data?.outlets[0] ? String(options.data.outlets[0].id) : '' },
    )
    setModal({ kind: 'location', item })
  }
  const openHoliday = (item: HolidayCalendar | null) => {
    setHolidayForm(
      item
        ? { holiday_date: item.holiday_date.slice(0, 10), name: item.name, is_national: item.is_national, is_cuti_bersama: item.is_cuti_bersama }
        : emptyHoliday,
    )
    setModal({ kind: 'holiday', item })
  }
  const openLeaveType = (item: LeaveType | null) => {
    setLeaveTypeForm(
      item
        ? {
            code: item.code,
            name: item.name,
            is_paid: item.is_paid,
            max_days_per_year: item.max_days_per_year !== null ? String(item.max_days_per_year) : '',
            requires_attachment: item.requires_attachment,
            is_active: item.is_active,
          }
        : emptyLeaveType,
    )
    setModal({ kind: 'leave-type', item })
  }

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="Attendance"
        title="Master Data Attendance"
        description="Kelola master shift, pola shift, lokasi geofence, kalender hari libur, dan jenis cuti. Semua perubahan tercatat pada audit log."
      />

      {banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}
      {error && <Alert tone="error" onClose={() => setError(null)}>{error}</Alert>}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-5">
        <StatCard label="Shift" value={String(shifts.data?.length ?? 0)} tone="primary" subtext="Master aktif" />
        <StatCard label="Pola Shift" value={String(patterns.data?.length ?? 0)} tone="info" subtext="Konfigurasi" />
        <StatCard label="Lokasi Kerja" value={String(locations.data?.length ?? 0)} tone="success" subtext="Titik geofence" />
        <StatCard label="Hari Libur" value={String(holidays.data?.length ?? 0)} tone="warning" subtext={`Tahun ${holidayYear}`} />
        <StatCard label="Jenis Cuti" value={String(leaveTypes.data?.length ?? 0)} tone="neutral" subtext="Kategori" />
      </div>

      <TabBar tabs={TABS} active={tab} onChange={setTab} />

      {tab === 'shifts' && (
        <SectionCard
          title="Master Shift"
          description="Definisi jam kerja, toleransi keterlambatan, dan jam istirahat."
          actions={<Button variant="primary" onClick={() => openShift(null)} data-testid="attendance-master-add-shift"><Plus className="h-4 w-4" /> Tambah Shift</Button>}
        >
          {shifts.isLoading ? <LoadingBlock /> : (shifts.data ?? []).length === 0 ? (
            <EmptyState icon={Clock3} title="Belum ada master shift" description="Tambahkan shift pertama untuk mulai menyusun roster." />
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full min-w-[820px] text-left text-xs">
                <thead>
                  <tr className="border-b border-[var(--border-card)] text-[11px] uppercase tracking-wider text-[var(--text-secondary)]">
                    <th className="px-2 py-2">Kode</th>
                    <th className="px-2 py-2">Nama Shift</th>
                    <th className="px-2 py-2">Jam Kerja</th>
                    <th className="px-2 py-2">Istirahat</th>
                    <th className="px-2 py-2 text-right">Toleransi</th>
                    <th className="px-2 py-2">Lintas Hari</th>
                    <th className="px-2 py-2">Status</th>
                    <th className="px-2 py-2 text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody>
                  {(shifts.data ?? []).map((item) => (
                    <tr key={item.id} className="border-b border-[var(--border-card)]/60">
                      <td className="px-2 py-2.5 font-mono text-[11px] text-[var(--text-secondary)]">{item.code}</td>
                      <td className="px-2 py-2.5 font-semibold text-[var(--text-primary)]">{item.name}</td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{hoursLabel(item.start_time)} - {hoursLabel(item.end_time)}</td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{item.break_start ? `${hoursLabel(item.break_start)} - ${hoursLabel(item.break_end)}` : '-'}</td>
                      <td className="px-2 py-2.5 text-right text-[var(--text-secondary)]">{item.grace_minutes} menit</td>
                      <td className="px-2 py-2.5">{item.is_overnight ? <Badge tone="info">Ya</Badge> : <span className="text-[var(--text-secondary)]">Tidak</span>}</td>
                      <td className="px-2 py-2.5">{item.is_active ? <Badge tone="success">Aktif</Badge> : <Badge tone="neutral">Nonaktif</Badge>}</td>
                      <td className="px-2 py-2.5 text-right">
                        <div className="flex justify-end gap-1.5">
                          <Button variant="secondary" onClick={() => openShift(item)}><PencilLine className="h-3.5 w-3.5" /> Ubah</Button>
                          {item.is_active && (
                            <Button variant="danger" onClick={() => deactivate.mutate({ kind: 'shift', id: item.id, label: `Shift ${item.name}` })}>Nonaktifkan</Button>
                          )}
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </SectionCard>
      )}

      {tab === 'patterns' && (
        <SectionCard
          title="Pola Shift"
          description="Pola rotasi kerja mingguan yang dapat diterapkan ke roster."
          actions={<Button variant="primary" onClick={() => openPattern(null)}><Plus className="h-4 w-4" /> Tambah Pola</Button>}
        >
          {patterns.isLoading ? <LoadingBlock /> : (patterns.data ?? []).length === 0 ? (
            <EmptyState icon={Layers} title="Belum ada pola shift" description="Tambahkan pola rotasi kerja untuk mempermudah penyusunan roster." />
          ) : (
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-3">
              {(patterns.data ?? []).map((item) => (
                <div key={item.id} className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <p className="text-sm font-semibold text-[var(--text-primary)]">{item.name}</p>
                      <p className="text-[11px] text-[var(--text-secondary)]">{item.code} • {item.pattern_days} hari</p>
                    </div>
                    {item.is_active ? <Badge tone="success">Aktif</Badge> : <Badge tone="neutral">Nonaktif</Badge>}
                  </div>
                  <p className="mt-2 text-[11px] text-[var(--text-secondary)]">{item.description ?? 'Tanpa deskripsi'}</p>
                  <div className="mt-3 flex gap-2">
                    <Button variant="secondary" onClick={() => openPattern(item)}>Ubah</Button>
                    {item.is_active && (
                      <Button variant="danger" onClick={() => deactivate.mutate({ kind: 'pattern', id: item.id, label: `Pola ${item.name}` })}>Nonaktifkan</Button>
                    )}
                  </div>
                </div>
              ))}
            </div>
          )}
        </SectionCard>
      )}

      {tab === 'locations' && (
        <SectionCard
          title="Lokasi Kerja & Geofence"
          description="Titik koordinat dan radius untuk validasi presensi berbasis GPS."
          actions={<Button variant="primary" onClick={() => openLocation(null)}><Plus className="h-4 w-4" /> Tambah Lokasi</Button>}
        >
          {locations.isLoading ? <LoadingBlock /> : (locations.data ?? []).length === 0 ? (
            <EmptyState icon={MapPinned} title="Belum ada lokasi kerja" description="Tambahkan titik lokasi agar presensi dapat divalidasi terhadap geofence." />
          ) : (
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-3">
              {(locations.data ?? []).map((item) => (
                <div key={item.id} className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <p className="text-sm font-semibold text-[var(--text-primary)]">{item.name}</p>
                      <p className="text-[11px] text-[var(--text-secondary)]">{item.code} • {item.outlet_name ?? 'Cabang'}</p>
                    </div>
                    {item.is_active ? <Badge tone="success">Aktif</Badge> : <Badge tone="neutral">Nonaktif</Badge>}
                  </div>
                  <div className="mt-2 space-y-1 text-[11px] text-[var(--text-secondary)]">
                    <p>Koordinat: {item.latitude !== null ? item.latitude : '-'} , {item.longitude !== null ? item.longitude : '-'}</p>
                    <p>Radius: {item.radius_meters} meter</p>
                  </div>
                  <div className="mt-3 flex gap-2">
                    <Button variant="secondary" onClick={() => openLocation(item)}>Ubah</Button>
                    {item.is_active && (
                      <Button variant="danger" onClick={() => deactivate.mutate({ kind: 'location', id: item.id, label: `Lokasi ${item.name}` })}>Nonaktifkan</Button>
                    )}
                  </div>
                </div>
              ))}
            </div>
          )}
        </SectionCard>
      )}

      {tab === 'holidays' && (
        <SectionCard
          title="Kalender Hari Libur"
          description="Hari libur nasional dan cuti bersama yang dilewati saat pembentukan roster."
          actions={
            <div className="flex items-center gap-2">
              <TextInput type="number" className="w-24" value={holidayYear} onChange={(e) => setHolidayYear(e.target.value)} />
              <Button variant="primary" onClick={() => openHoliday(null)}><Plus className="h-4 w-4" /> Tambah Libur</Button>
            </div>
          }
        >
          {holidays.isLoading ? <LoadingBlock /> : (holidays.data ?? []).length === 0 ? (
            <EmptyState icon={CalendarOff} title={`Belum ada hari libur tahun ${holidayYear}`} description="Tambahkan hari libur agar roster otomatis melewati tanggal tersebut." />
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full min-w-[720px] text-left text-xs">
                <thead>
                  <tr className="border-b border-[var(--border-card)] text-[11px] uppercase tracking-wider text-[var(--text-secondary)]">
                    <th className="px-2 py-2">Tanggal</th>
                    <th className="px-2 py-2">Nama Hari Libur</th>
                    <th className="px-2 py-2">Kategori</th>
                    <th className="px-2 py-2 text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody>
                  {(holidays.data ?? []).map((item) => (
                    <tr key={item.id} className="border-b border-[var(--border-card)]/60">
                      <td className="px-2 py-2.5 text-[var(--text-primary)]">{formatDate(item.holiday_date)}</td>
                      <td className="px-2 py-2.5 font-semibold text-[var(--text-primary)]">{item.name}</td>
                      <td className="px-2 py-2.5">
                        <div className="flex flex-wrap gap-1.5">
                          {item.is_national && <Badge tone="info">Libur Nasional</Badge>}
                          {item.is_cuti_bersama && <Badge tone="warning">Cuti Bersama</Badge>}
                        </div>
                      </td>
                      <td className="px-2 py-2.5 text-right">
                        <div className="flex justify-end gap-1.5">
                          <Button variant="secondary" onClick={() => openHoliday(item)}>Ubah</Button>
                          <Button variant="danger" onClick={() => deactivate.mutate({ kind: 'holiday', id: item.id, label: `Hari libur ${item.name}` })}>Hapus</Button>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </SectionCard>
      )}

      {tab === 'leave-types' && (
        <SectionCard
          title="Jenis Cuti, Izin & Sakit"
          description="Kategori pengajuan beserta status berbayar dan kebutuhan lampiran."
          actions={<Button variant="primary" onClick={() => openLeaveType(null)}><Plus className="h-4 w-4" /> Tambah Jenis</Button>}
        >
          {leaveTypes.isLoading ? <LoadingBlock /> : (leaveTypes.data ?? []).length === 0 ? (
            <EmptyState icon={Tags} title="Belum ada jenis cuti" description="Tambahkan kategori cuti agar karyawan dapat mengajukan izin." />
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full min-w-[820px] text-left text-xs">
                <thead>
                  <tr className="border-b border-[var(--border-card)] text-[11px] uppercase tracking-wider text-[var(--text-secondary)]">
                    <th className="px-2 py-2">Kode</th>
                    <th className="px-2 py-2">Nama</th>
                    <th className="px-2 py-2">Berbayar</th>
                    <th className="px-2 py-2 text-right">Maks Hari</th>
                    <th className="px-2 py-2">Lampiran Wajib</th>
                    <th className="px-2 py-2">Status</th>
                    <th className="px-2 py-2 text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody>
                  {(leaveTypes.data ?? []).map((item) => (
                    <tr key={item.id} className="border-b border-[var(--border-card)]/60">
                      <td className="px-2 py-2.5 font-mono text-[11px] text-[var(--text-secondary)]">{item.code}</td>
                      <td className="px-2 py-2.5 font-semibold text-[var(--text-primary)]">{item.name}</td>
                      <td className="px-2 py-2.5">{item.is_paid ? <Badge tone="success">Ya</Badge> : <Badge tone="neutral">Tidak</Badge>}</td>
                      <td className="px-2 py-2.5 text-right text-[var(--text-secondary)]">{item.max_days_per_year ?? '-'} hari</td>
                      <td className="px-2 py-2.5">{item.requires_attachment ? <Badge tone="warning">Wajib</Badge> : <span className="text-[var(--text-secondary)]">Tidak</span>}</td>
                      <td className="px-2 py-2.5">{item.is_active ? <Badge tone="success">Aktif</Badge> : <Badge tone="neutral">Nonaktif</Badge>}</td>
                      <td className="px-2 py-2.5 text-right">
                        <div className="flex justify-end gap-1.5">
                          <Button variant="secondary" onClick={() => openLeaveType(item)}>Ubah</Button>
                          {item.is_active && (
                            <Button variant="danger" onClick={() => deactivate.mutate({ kind: 'leave-type', id: item.id, label: `Jenis cuti ${item.name}` })}>Nonaktifkan</Button>
                          )}
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </SectionCard>
      )}

      {modal?.kind === 'shift' && (
        <Modal
          title={modal.item ? 'Ubah Master Shift' : 'Tambah Master Shift'}
          onClose={() => setModal(null)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setModal(null)}>Batal</Button>
              <Button variant="primary" disabled={!shiftForm.code.trim() || !shiftForm.name.trim() || saveShift.isPending} onClick={() => saveShift.mutate()}>
                {saveShift.isPending ? 'Menyimpan...' : 'Simpan'}
              </Button>
            </>
          }
        >
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <Field label="Kode" required><TextInput value={shiftForm.code} onChange={(e) => setShiftForm({ ...shiftForm, code: e.target.value })} /></Field>
            <Field label="Nama Shift" required><TextInput value={shiftForm.name} onChange={(e) => setShiftForm({ ...shiftForm, name: e.target.value })} /></Field>
            <Field label="Jam Mulai" required><TextInput type="time" value={shiftForm.start_time} onChange={(e) => setShiftForm({ ...shiftForm, start_time: e.target.value })} /></Field>
            <Field label="Jam Selesai" required><TextInput type="time" value={shiftForm.end_time} onChange={(e) => setShiftForm({ ...shiftForm, end_time: e.target.value })} /></Field>
            <Field label="Istirahat Mulai"><TextInput type="time" value={shiftForm.break_start} onChange={(e) => setShiftForm({ ...shiftForm, break_start: e.target.value })} /></Field>
            <Field label="Istirahat Selesai"><TextInput type="time" value={shiftForm.break_end} onChange={(e) => setShiftForm({ ...shiftForm, break_end: e.target.value })} /></Field>
            <Field label="Toleransi Keterlambatan (menit)"><TextInput type="number" value={shiftForm.grace_minutes} onChange={(e) => setShiftForm({ ...shiftForm, grace_minutes: e.target.value })} /></Field>
            <div className="space-y-2">
              <Toggle checked={shiftForm.is_overnight} onChange={(next) => setShiftForm({ ...shiftForm, is_overnight: next })} label="Lintas Hari" description="Shift melewati tengah malam" />
              <Toggle checked={shiftForm.is_active} onChange={(next) => setShiftForm({ ...shiftForm, is_active: next })} label="Status Aktif" />
            </div>
          </div>
        </Modal>
      )}

      {modal?.kind === 'pattern' && (
        <Modal
          title={modal.item ? 'Ubah Pola Shift' : 'Tambah Pola Shift'}
          onClose={() => setModal(null)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setModal(null)}>Batal</Button>
              <Button variant="primary" disabled={!patternForm.code.trim() || !patternForm.name.trim() || savePattern.isPending} onClick={() => savePattern.mutate()}>
                {savePattern.isPending ? 'Menyimpan...' : 'Simpan'}
              </Button>
            </>
          }
        >
          <div className="space-y-3">
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
              <Field label="Kode" required><TextInput value={patternForm.code} onChange={(e) => setPatternForm({ ...patternForm, code: e.target.value })} /></Field>
              <Field label="Nama Pola" required><TextInput value={patternForm.name} onChange={(e) => setPatternForm({ ...patternForm, name: e.target.value })} /></Field>
              <Field label="Jumlah Hari Siklus" required><TextInput type="number" value={patternForm.pattern_days} onChange={(e) => setPatternForm({ ...patternForm, pattern_days: e.target.value })} /></Field>
            </div>
            <Field label="Deskripsi"><TextInput value={patternForm.description} onChange={(e) => setPatternForm({ ...patternForm, description: e.target.value })} /></Field>
            <Toggle checked={patternForm.is_active} onChange={(next) => setPatternForm({ ...patternForm, is_active: next })} label="Status Aktif" />
          </div>
        </Modal>
      )}

      {modal?.kind === 'location' && (
        <Modal
          title={modal.item ? 'Ubah Lokasi Kerja' : 'Tambah Lokasi Kerja'}
          onClose={() => setModal(null)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setModal(null)}>Batal</Button>
              <Button variant="primary" disabled={!locationForm.code.trim() || !locationForm.name.trim() || !locationForm.outlet_id || saveLocation.isPending} onClick={() => saveLocation.mutate()}>
                {saveLocation.isPending ? 'Menyimpan...' : 'Simpan'}
              </Button>
            </>
          }
        >
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <Field label="Cabang / Outlet" required>
              <SelectInput value={locationForm.outlet_id} onChange={(e) => setLocationForm({ ...locationForm, outlet_id: e.target.value })}>
                <option value="">Pilih cabang</option>
                {(options.data?.outlets ?? []).map((outlet) => (
                  <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
                ))}
              </SelectInput>
            </Field>
            <Field label="Kode Lokasi" required><TextInput value={locationForm.code} onChange={(e) => setLocationForm({ ...locationForm, code: e.target.value })} /></Field>
            <Field label="Nama Lokasi" required><TextInput value={locationForm.name} onChange={(e) => setLocationForm({ ...locationForm, name: e.target.value })} /></Field>
            <Field label="Radius Geofence (meter)" required><TextInput type="number" value={locationForm.radius_meters} onChange={(e) => setLocationForm({ ...locationForm, radius_meters: e.target.value })} /></Field>
            <Field label="Latitude"><TextInput type="number" step="0.0000001" value={locationForm.latitude} onChange={(e) => setLocationForm({ ...locationForm, latitude: e.target.value })} /></Field>
            <Field label="Longitude"><TextInput type="number" step="0.0000001" value={locationForm.longitude} onChange={(e) => setLocationForm({ ...locationForm, longitude: e.target.value })} /></Field>
            <div className="md:col-span-2">
              <Toggle checked={locationForm.is_active} onChange={(next) => setLocationForm({ ...locationForm, is_active: next })} label="Status Aktif" />
            </div>
          </div>
        </Modal>
      )}

      {modal?.kind === 'holiday' && (
        <Modal
          title={modal.item ? 'Ubah Hari Libur' : 'Tambah Hari Libur'}
          onClose={() => setModal(null)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setModal(null)}>Batal</Button>
              <Button variant="primary" disabled={!holidayForm.holiday_date || !holidayForm.name.trim() || saveHoliday.isPending} onClick={() => saveHoliday.mutate()}>
                {saveHoliday.isPending ? 'Menyimpan...' : 'Simpan'}
              </Button>
            </>
          }
        >
          <div className="space-y-3">
            <Field label="Tanggal Libur" required><TextInput type="date" value={holidayForm.holiday_date} onChange={(e) => setHolidayForm({ ...holidayForm, holiday_date: e.target.value })} /></Field>
            <Field label="Nama Hari Libur" required><TextInput value={holidayForm.name} onChange={(e) => setHolidayForm({ ...holidayForm, name: e.target.value })} /></Field>
            <Toggle checked={holidayForm.is_national} onChange={(next) => setHolidayForm({ ...holidayForm, is_national: next })} label="Libur Nasional" />
            <Toggle checked={holidayForm.is_cuti_bersama} onChange={(next) => setHolidayForm({ ...holidayForm, is_cuti_bersama: next })} label="Cuti Bersama" />
          </div>
        </Modal>
      )}

      {modal?.kind === 'leave-type' && (
        <Modal
          title={modal.item ? 'Ubah Jenis Cuti' : 'Tambah Jenis Cuti'}
          onClose={() => setModal(null)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setModal(null)}>Batal</Button>
              <Button variant="primary" disabled={!leaveTypeForm.code.trim() || !leaveTypeForm.name.trim() || saveLeaveType.isPending} onClick={() => saveLeaveType.mutate()}>
                {saveLeaveType.isPending ? 'Menyimpan...' : 'Simpan'}
              </Button>
            </>
          }
        >
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <Field label="Kode" required><TextInput value={leaveTypeForm.code} onChange={(e) => setLeaveTypeForm({ ...leaveTypeForm, code: e.target.value })} /></Field>
            <Field label="Nama Jenis Cuti" required><TextInput value={leaveTypeForm.name} onChange={(e) => setLeaveTypeForm({ ...leaveTypeForm, name: e.target.value })} /></Field>
            <Field label="Maksimal Hari per Tahun"><TextInput type="number" value={leaveTypeForm.max_days_per_year} onChange={(e) => setLeaveTypeForm({ ...leaveTypeForm, max_days_per_year: e.target.value })} /></Field>
            <div className="space-y-2 md:col-span-2">
              <Toggle checked={leaveTypeForm.is_paid} onChange={(next) => setLeaveTypeForm({ ...leaveTypeForm, is_paid: next })} label="Cuti Berbayar" />
              <Toggle checked={leaveTypeForm.requires_attachment} onChange={(next) => setLeaveTypeForm({ ...leaveTypeForm, requires_attachment: next })} label="Wajib Lampiran" description="Contoh: surat keterangan dokter" />
              <Toggle checked={leaveTypeForm.is_active} onChange={(next) => setLeaveTypeForm({ ...leaveTypeForm, is_active: next })} label="Status Aktif" />
            </div>
          </div>
        </Modal>
      )}
    </div>
  )
}
