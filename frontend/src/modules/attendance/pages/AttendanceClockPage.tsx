import { useCallback, useEffect, useRef, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  Camera,
  CameraOff,
  Clock3,
  LogIn,
  LogOut,
  MapPin,
  RefreshCw,
  RotateCcw,
  ShieldCheck,
} from 'lucide-react'
import { Alert, Button, EmptyState, LoadingBlock, PageHeader, SectionCard, StatCard } from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { formatDateTime } from '../../catalog/format'
import { useClockToday } from '../hooks/useAttendanceQueries'
import { attendanceApi } from '../services/attendanceApi'
import { hoursLabel, humanMinutes, StatusBadge, statusLabel } from '../components/shared'

interface Coordinates {
  lat: number
  lng: number
  accuracy: number
}

/** Great-circle distance in meters between two WGS84 points. */
function haversineMeters(lat1: number, lng1: number, lat2: number, lng2: number): number {
  const earthRadius = 6_371_000
  const toRad = (value: number) => (value * Math.PI) / 180
  const dLat = toRad(lat2 - lat1)
  const dLng = toRad(lng2 - lng1)
  const a =
    Math.sin(dLat / 2) ** 2 +
    Math.cos(toRad(lat1)) * Math.cos(toRad(lat2)) * Math.sin(dLng / 2) ** 2
  return 2 * earthRadius * Math.asin(Math.min(1, Math.sqrt(a)))
}

function cameraErrorMessage(err: unknown): string {
  const name = (err as { name?: string } | null)?.name
  switch (name) {
    case 'NotAllowedError':
    case 'SecurityError':
      return 'Izin kamera ditolak. Aktifkan izin kamera pada browser lalu muat ulang halaman.'
    case 'NotFoundError':
    case 'DevicesNotFoundError':
      return 'Kamera tidak ditemukan pada perangkat ini. Hubungkan kamera lalu coba lagi.'
    case 'NotReadableError':
    case 'TrackStartError':
      return 'Kamera sedang dipakai aplikasi lain. Tutup aplikasi tersebut lalu coba lagi.'
    default:
      return 'Kamera tidak dapat diakses. Periksa izin kamera pada browser Anda.'
  }
}

function gpsErrorMessage(err: GeolocationPositionError): string {
  if (err.code === err.PERMISSION_DENIED) {
    return 'Izin lokasi ditolak. Aktifkan izin lokasi pada browser untuk mencatat presensi.'
  }
  if (err.code === err.POSITION_UNAVAILABLE) {
    return 'Lokasi GPS tidak tersedia saat ini. Pastikan layanan lokasi perangkat aktif.'
  }
  return 'Waktu deteksi lokasi habis. Tekan Perbarui untuk mencoba lagi.'
}

export function AttendanceClockPage() {
  const qc = useQueryClient()
  const today = useClockToday()
  const [selfie, setSelfie] = useState<File | null>(null)
  const [preview, setPreview] = useState<string | null>(null)
  const [coords, setCoords] = useState<Coordinates | null>(null)
  const [gpsLoading, setGpsLoading] = useState(false)
  const [gpsError, setGpsError] = useState<string | null>(null)
  const [cameraError, setCameraError] = useState<string | null>(null)
  const [cameraReady, setCameraReady] = useState(false)
  const [banner, setBanner] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const videoRef = useRef<HTMLVideoElement | null>(null)
  const streamRef = useRef<MediaStream | null>(null)

  const stopCamera = useCallback(() => {
    streamRef.current?.getTracks().forEach((track) => track.stop())
    streamRef.current = null
    if (videoRef.current) videoRef.current.srcObject = null
    setCameraReady(false)
  }, [])

  // Live camera: only after the employee context is loaded and while no selfie exists.
  const attendanceReady = today.isSuccess
  useEffect(() => {
    if (!attendanceReady || selfie) return
    let cancelled = false
    const start = async () => {
      setCameraError(null)
      if (!navigator.mediaDevices?.getUserMedia) {
        setCameraError('Kamera tidak didukung pada perangkat atau koneksi ini (butuh HTTPS atau localhost).')
        return
      }
      try {
        const stream = await navigator.mediaDevices.getUserMedia({
          video: { facingMode: 'user', width: { ideal: 640 }, height: { ideal: 480 } },
          audio: false,
        })
        if (cancelled) {
          stream.getTracks().forEach((track) => track.stop())
          return
        }
        streamRef.current = stream
        if (videoRef.current) {
          videoRef.current.srcObject = stream
          await videoRef.current.play().catch(() => undefined)
        }
        setCameraReady(true)
      } catch (err) {
        if (!cancelled) setCameraError(cameraErrorMessage(err))
      }
    }
    void start()
    return () => {
      cancelled = true
      stopCamera()
    }
  }, [attendanceReady, selfie, stopCamera])

  const locate = useCallback(() => {
    setGpsError(null)
    if (!navigator.geolocation) {
      setGpsError('Perangkat Anda tidak mendukung layanan lokasi GPS.')
      return
    }
    setGpsLoading(true)
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        setCoords({ lat: pos.coords.latitude, lng: pos.coords.longitude, accuracy: pos.coords.accuracy })
        setGpsLoading(false)
      },
      (err) => {
        setGpsError(gpsErrorMessage(err))
        setGpsLoading(false)
      },
      { enableHighAccuracy: true, timeout: 15_000, maximumAge: 0 },
    )
  }, [])

  useEffect(() => {
    locate()
  }, [locate])

  // Release the preview object URL when it is replaced or the page unmounts.
  useEffect(() => () => {
    if (preview) URL.revokeObjectURL(preview)
  }, [preview])

  const capture = () => {
    const video = videoRef.current
    if (!video || !video.videoWidth || !video.videoHeight) {
      setCameraError('Kamera belum siap. Tunggu sebentar lalu coba lagi.')
      return
    }
    const canvas = document.createElement('canvas')
    canvas.width = video.videoWidth
    canvas.height = video.videoHeight
    const ctx = canvas.getContext('2d')
    if (!ctx) {
      setCameraError('Perangkat tidak mendukung pengambilan foto. Coba browser lain.')
      return
    }
    // Draw the natural frame; only the live preview is mirrored through CSS.
    ctx.drawImage(video, 0, 0, canvas.width, canvas.height)
    canvas.toBlob(
      (blob) => {
        if (!blob) {
          setCameraError('Gagal mengambil foto selfie. Coba lagi.')
          return
        }
        const fileName = today.data?.can_clock_out ? 'selfie-clock-out.jpg' : 'selfie-clock-in.jpg'
        setSelfie(new File([blob], fileName, { type: 'image/jpeg' }))
        setPreview((prev) => {
          if (prev) URL.revokeObjectURL(prev)
          return URL.createObjectURL(blob)
        })
      },
      'image/jpeg',
      0.92,
    )
  }

  const retake = () => {
    setSelfie(null)
    setPreview((prev) => {
      if (prev) URL.revokeObjectURL(prev)
      return null
    })
    setCameraError(null)
  }

  const submit = useMutation({
    mutationFn: async (mode: 'in' | 'out') => {
      if (!coords) throw new Error('Lokasi GPS belum terdeteksi. Tunggu deteksi lokasi selesai terlebih dahulu.')
      if (!selfie) throw new Error('Selfie kamera wajib diambil terlebih dahulu.')
      const url = await attendanceApi.uploadClockPhoto(selfie)
      if (mode === 'in') return attendanceApi.clockIn(coords.lat, coords.lng, url)
      return attendanceApi.clockOut(coords.lat, coords.lng, url)
    },
    onSuccess: (_, mode) => {
      setBanner(mode === 'in' ? 'Clock-in berhasil dicatat. Selamat bekerja!' : 'Clock-out berhasil dicatat. Terima kasih atas kerja hari ini.')
      setError(null)
      setSelfie(null)
      setPreview((prev) => {
        if (prev) URL.revokeObjectURL(prev)
        return null
      })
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
  const workLocation = data.work_location
  const canSubmit = Boolean(selfie && coords) && !submit.isPending

  let geofence: { label: string; className: string } | null = null
  if (coords) {
    if (workLocation?.latitude != null && workLocation?.longitude != null) {
      const distance = haversineMeters(coords.lat, coords.lng, workLocation.latitude, workLocation.longitude)
      const within = distance <= workLocation.radius_meters
      geofence = {
        label: `${within ? 'Dalam' : 'Di luar'} radius geofence • ${Math.round(distance)} m dari ${workLocation.name} (radius ${workLocation.radius_meters} m)`,
        className: within
          ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
          : 'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-400',
      }
    } else {
      geofence = {
        label: 'Titik geofence cabang belum dikonfigurasi',
        className: 'border-[var(--border-card)] bg-[var(--bg-surface)] text-[var(--text-secondary)]',
      }
    }
  }

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="Attendance"
        title="Presensi Mandiri"
        description="Lakukan clock-in dan clock-out dengan selfie kamera langsung serta verifikasi GPS geofence."
        actions={<StatusBadge value={daily?.status ?? (data.schedule ? 'SCHEDULED' : 'NOT_SCHEDULED')} />}
      />

      {banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}
      {error && <Alert tone="error" onClose={() => setError(null)}>{error}</Alert>}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-4">
        <StatCard label="Karyawan" value={data.employee.full_name} subtext={data.employee.employee_number} />
        <StatCard label="Jabatan" value={data.employee.position_name ?? '-'} subtext={data.employee.outlet_name ?? 'Tanpa cabang'} />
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
              description="Ambil selfie lewat kamera, pastikan lokasi GPS terdeteksi, lalu tekan tombol Clock-In."
            />
          )}
        </SectionCard>

        <SectionCard title="Ambil Presensi" description="Selfie kamera dan lokasi GPS wajib dilampirkan.">
          <div className="space-y-4">
            <div>
              <p className="mb-1.5 text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                Selfie Kamera <span className="text-rose-500">*</span>
              </p>
              <div className="relative overflow-hidden rounded-xl border border-[var(--border-card)] bg-slate-950">
                {selfie ? (
                  preview && (
                    <img
                      src={preview}
                      alt="Pratinjau selfie presensi"
                      className="aspect-[4/3] w-full object-cover"
                      data-testid="attendance-selfie-preview"
                    />
                  )
                ) : (
                  <>
                    <video
                      ref={videoRef}
                      autoPlay
                      playsInline
                      muted
                      className="aspect-[4/3] w-full -scale-x-100 object-cover"
                      data-testid="attendance-camera-video"
                    />
                    {!cameraReady && !cameraError && (
                      <div className="absolute inset-0 flex items-center justify-center text-xs text-slate-300">
                        Menyalakan kamera...
                      </div>
                    )}
                    {cameraError && (
                      <div className="absolute inset-0 flex flex-col items-center justify-center gap-2 bg-slate-950/85 p-4 text-center text-xs text-rose-300">
                        <CameraOff className="h-5 w-5" /> {cameraError}
                      </div>
                    )}
                  </>
                )}
                <span className="absolute left-3 top-3 inline-flex items-center gap-1 rounded-full bg-slate-950/70 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wider text-white">
                  <Camera className="h-3 w-3" /> Kamera Langsung
                </span>
              </div>
              <div className="mt-2 flex flex-wrap gap-2">
                {selfie ? (
                  <Button variant="secondary" onClick={retake} data-testid="attendance-retake-selfie">
                    <RotateCcw className="h-4 w-4" /> Ambil Ulang
                  </Button>
                ) : (
                  <Button
                    variant="primary"
                    onClick={capture}
                    disabled={!cameraReady}
                    data-testid="attendance-capture-selfie"
                  >
                    <Camera className="h-4 w-4" /> Ambil Foto Selfie
                  </Button>
                )}
              </div>
              <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
                Foto wajib diambil langsung dari kamera perangkat. Memilih gambar dari galeri tidak diterima.
              </p>
            </div>

            <div
              className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-3"
              data-testid="attendance-gps-status"
            >
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <p className="text-xs font-semibold text-[var(--text-primary)]">Lokasi GPS <span className="text-rose-500">*</span></p>
                  {gpsError ? (
                    <p className="mt-1 text-[11px] font-medium text-rose-500">{gpsError}</p>
                  ) : coords ? (
                    <>
                      <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
                        Koordinat: {coords.lat.toFixed(6)} , {coords.lng.toFixed(6)}
                      </p>
                      <p className="text-[11px] text-[var(--text-secondary)]">Akurasi ±{Math.round(coords.accuracy)} m</p>
                    </>
                  ) : (
                    <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
                      {gpsLoading ? 'Mendeteksi lokasi...' : 'Lokasi belum terdeteksi'}
                    </p>
                  )}
                </div>
                <Button variant="secondary" onClick={locate} disabled={gpsLoading}>
                  {gpsLoading ? <RefreshCw className="h-4 w-4 animate-spin" /> : <MapPin className="h-4 w-4" />}
                  {gpsLoading ? 'Mendeteksi...' : 'Perbarui'}
                </Button>
              </div>
              {geofence && (
                <p className={`mt-2 inline-flex rounded-full border px-2.5 py-0.5 text-[11px] font-semibold ${geofence.className}`}>
                  {geofence.label}
                </p>
              )}
            </div>

            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <Button
                variant="primary"
                disabled={!data.can_clock_in || !canSubmit}
                onClick={() => submit.mutate('in')}
                data-testid="attendance-clock-in"
              >
                <LogIn className="h-4 w-4" /> {submit.isPending ? 'Memproses...' : 'Clock-In'}
              </Button>
              <Button
                variant="secondary"
                disabled={!data.can_clock_out || !canSubmit}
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
            {daily && (
              <p className="text-[11px] text-[var(--text-secondary)]">
                Status saat ini: <span className="font-semibold">{statusLabel(daily.status)}</span>
              </p>
            )}
          </div>
        </SectionCard>
      </div>
    </div>
  )
}
