import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Camera, Clock3, LogIn, LogOut, MapPin, ShieldCheck } from 'lucide-react'
import { Alert, Button, EmptyState, Field, LoadingBlock, PageHeader, SectionCard, StatCard } from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { formatDateTime, formatNumber } from '../../catalog/format'
import { useClockToday } from '../hooks/useAttendanceQueries'
import { attendanceApi } from '../services/attendanceApi'
import { hoursLabel, humanMinutes, StatusBadge, statusLabel } from '../components/shared'

export function AttendanceClockPage() {
  const qc = useQueryClient()
  const today = useClockToday()
  const [photo, setPhoto] = useState<File | null>(null)
  const [coords, setCoords] = useState<{ lat: number; lng: number } | null>(null)
  const [locating, setLocating] = useState(false)
  const [banner, setBanner] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  const locate = () => {
    setError(null)
    if (!navigator.geolocation) {
      setError('Perangkat Anda tidak mendukung layanan lokasi GPS.')
      return
    }
    setLocating(true)
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        setCoords({ lat: pos.coords.latitude, lng: pos.coords.longitude })
        setLocating(false)
      },
      () => {
        setError('Gagal membaca lokasi GPS. Aktifkan izin lokasi pada perangkat Anda.')
        setLocating(false)
      },
      { enableHighAccuracy: true, timeout: 10_000 },
    )
  }

  const submit = useMutation({
    mutationFn: async (mode: 'in' | 'out') => {
      if (!coords) throw new Error('Lokasi GPS belum terdeteksi. Tekan "Deteksi Lokasi" terlebih dahulu.')
      if (!photo) throw new Error('Foto bukti presensi wajib diunggah terlebih dahulu.')
      const url = await attendanceApi.uploadClockPhoto(photo)
      if (mode === 'in') return attendanceApi.clockIn(coords.lat, coords.lng, url)
      return attendanceApi.clockOut(coords.lat, coords.lng, url)
    },
    onSuccess: (_, mode) => {
      setBanner(mode === 'in' ? 'Clock-in berhasil dicatat. Selamat bekerja!' : 'Clock-out berhasil dicatat. Terima kasih atas kerja hari ini.')
      setError(null)
      setPhoto(null)
      void qc.invalidateQueries({ queryKey: ['attendance-clock-today'] })
      void qc.invalidateQueries({ queryKey: ['attendance-daily'] })
      void qc.invalidateQueries({ queryKey: ['attendance-logs'] })
    },
    onError: (e) => setError(extractErrorMessage(e, 'Presensi gagal dicatat')),
  })

  if (today.isLoading) return <LoadingBlock label="Memuat status presensi hari ini..." />
  if (today.isError || !today.data) {
    return (
      <EmptyState
        icon={Clock3}
        title="Status presensi tidak tersedia"
        description={extractErrorMessage(today.error, 'Akun Anda belum terhubung dengan data karyawan. Hubungi HR Administrator.')}
      />
    )
  }

  const data = today.data
  const daily = data.daily
  const within = data.employee.outlet_name

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="Attendance"
        title="Presensi Mandiri"
        description="Lakukan clock-in dan clock-out dengan verifikasi GPS geofence serta foto bukti kehadiran."
        actions={<StatusBadge value={daily?.status ?? (data.schedule ? 'SCHEDULED' : 'NOT_SCHEDULED')} />}
      />

      {banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}
      {error && <Alert tone="error" onClose={() => setError(null)}>{error}</Alert>}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-4">
        <StatCard label="Karyawan" value={data.employee.full_name} subtext={data.employee.employee_number} />
        <StatCard label="Jabatan" value={data.employee.position_name ?? '-'} subtext={within ?? 'Tanpa cabang'} />
        <StatCard label="Shift Hari Ini" value={data.shift ? data.shift.name : 'Belum dijadwalkan'} subtext={data.shift ? `${hoursLabel(data.shift.start_time)} - ${hoursLabel(data.shift.end_time)}` : 'Hubungi HR'} />
        <StatCard label="Jam Server" value={formatDateTime(data.server_time)} subtext={data.work_date} />
      </div>

      <div className="grid grid-cols-1 gap-5 lg:grid-cols-3">
        <SectionCard title="Ringkasan Kehadiran" description="Data presensi Anda pada hari ini." className="lg:col-span-2">
          {daily ? (
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-4 py-3">
                <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Clock-In</p>
                <p className="mt-1 text-sm font-semibold text-[var(--text-primary)]">{formatDateTime(daily.clock_in_at)}</p>
                <p className="mt-1 text-[11px] text-[var(--text-secondary)]">Keterlambatan: {humanMinutes(daily.late_minutes)}</p>
              </div>
              <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-4 py-3">
                <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Clock-Out</p>
                <p className="mt-1 text-sm font-semibold text-[var(--text-primary)]">{formatDateTime(daily.clock_out_at)}</p>
                <p className="mt-1 text-[11px] text-[var(--text-secondary)]">Total kerja: {humanMinutes(daily.total_work_minutes)}</p>
              </div>
              <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-4 py-3">
                <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Shift</p>
                <p className="mt-1 text-sm font-semibold text-[var(--text-primary)]">{daily.shift_name ?? '-'}</p>
              </div>
              <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-4 py-3">
                <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Verifikasi</p>
                <p className="mt-1 text-sm font-semibold text-[var(--text-primary)]">{daily.is_verified ? `Terverifikasi oleh ${daily.verified_by_name ?? 'Atasan'}` : 'Menunggu verifikasi'}</p>
              </div>
            </div>
          ) : (
            <EmptyState
              icon={Clock3}
              title="Belum ada presensi hari ini"
              description="Lengkapi lokasi GPS dan foto, lalu tekan tombol Clock-In."
            />
          )}
        </SectionCard>

        <SectionCard title="Ambil Presensi" description="Foto dan lokasi wajib dilampirkan.">
          <div className="space-y-4">
            <Field label="Foto Bukti Kehadiran" required hint="Format JPG/PNG/WEBP maksimal 5MB.">
              <label className="flex cursor-pointer items-center justify-between gap-3 rounded-xl border border-dashed border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-3 text-xs text-[var(--text-secondary)]">
                <span className="flex items-center gap-2">
                  <Camera className="h-4 w-4" /> {photo ? photo.name : 'Pilih / ambil foto'}
                </span>
                <span className="font-semibold text-[var(--primary)]">Telusuri</span>
                <input
                  type="file"
                  accept="image/jpeg,image/png,image/webp"
                  capture="user"
                  className="hidden"
                  onChange={(e) => setPhoto(e.target.files?.[0] ?? null)}
                />
              </label>
            </Field>

            <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-3">
              <div className="flex items-start justify-between gap-2">
                <div>
                  <p className="text-xs font-semibold text-[var(--text-primary)]">Lokasi GPS</p>
                  <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
                    {coords ? `${formatNumber(coords.lat)} , ${formatNumber(coords.lng)}` : 'Lokasi belum terdeteksi'}
                  </p>
                  {data.work_location && (
                    <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
                      Geofence: {data.work_location.name} (radius {data.work_location.radius_meters} m)
                    </p>
                  )}
                </div>
                <Button variant="secondary" onClick={locate} disabled={locating}>
                  <MapPin className="h-4 w-4" /> {locating ? 'Mendeteksi...' : 'Deteksi Lokasi'}
                </Button>
              </div>
            </div>

            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <Button
                variant="primary"
                disabled={!data.can_clock_in || submit.isPending}
                onClick={() => submit.mutate('in')}
                data-testid="attendance-clock-in"
              >
                <LogIn className="h-4 w-4" /> {submit.isPending ? 'Memproses...' : 'Clock-In'}
              </Button>
              <Button
                variant="secondary"
                disabled={!data.can_clock_out || submit.isPending}
                onClick={() => submit.mutate('out')}
                data-testid="attendance-clock-out"
              >
                <LogOut className="h-4 w-4" /> Clock-Out
              </Button>
            </div>

            <p className="flex items-start gap-2 text-[11px] text-[var(--text-secondary)]">
              <ShieldCheck className="mt-0.5 h-3.5 w-3.5 shrink-0" />
              Koordinat dan foto disimpan sebagai bukti audit. Presensi di luar radius geofence tetap tercatat dan ditandai untuk verifikasi atasan.
            </p>
            {daily && <p className="text-[11px] text-[var(--text-secondary)]">Status saat ini: <span className="font-semibold">{statusLabel(daily.status)}</span></p>}
          </div>
        </SectionCard>
      </div>
    </div>
  )
}
