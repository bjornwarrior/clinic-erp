import { useMemo, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  AlarmClockCheck,
  CalendarPlus,
  CheckCircle2,
  Clock4,
  FileText,
  Paperclip,
  TimerOff,
  XCircle,
} from 'lucide-react'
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
import { formatDate, formatDateTime } from '../../catalog/format'
import { DocumentActionMenu } from '../../documents/DocumentActionMenu'
import { useAuth } from '../../../contexts/auth-context'
import { useAttendanceOptions, useDebouncedValue, usePermits } from '../hooks/useAttendanceQueries'
import { attendanceApi } from '../services/attendanceApi'
import { FilterActions, Modal, Pagination, StatusBadge, statusLabel } from '../components/shared'
import type { AttendancePermit } from '../types'
import { resolveFileUrl } from '../utils/fileUrl'

interface Filters {
  search: string
  outlet_id: string
  permit_type: string
  status: string
  date_from: string
  date_to: string
}

const DEFAULT_FILTERS: Filters = {
  search: '',
  outlet_id: '',
  permit_type: '',
  status: '',
  date_from: '',
  date_to: '',
}

const PERMIT_TYPES = [
  { value: 'LATE_ARRIVAL', label: 'Izin Datang Terlambat' },
  { value: 'EARLY_LEAVE', label: 'Izin Pulang Cepat' },
]

const PERMIT_STATUSES = [
  { value: 'PENDING', label: 'Menunggu Persetujuan' },
  { value: 'APPROVED', label: 'Disetujui' },
  { value: 'REJECTED', label: 'Ditolak' },
  { value: 'CANCELLED', label: 'Dibatalkan' },
]

const todayInput = () => new Date().toISOString().slice(0, 10)

export function AttendancePermitsPage() {
  const qc = useQueryClient()
  const { hasPermission } = useAuth()
  const canApprove = hasPermission('attendance:permit:approve')
  const options = useAttendanceOptions()

  const [draft, setDraft] = useState<Filters>(DEFAULT_FILTERS)
  const [applied, setApplied] = useState<Filters>(DEFAULT_FILTERS)
  const [page, setPage] = useState(1)
  const debouncedSearch = useDebouncedValue(draft.search, 350)

  const dateRangeError = useMemo(
    () =>
      draft.date_from && draft.date_to && draft.date_to < draft.date_from
        ? 'Tanggal selesai tidak boleh lebih awal dari tanggal mulai.'
        : null,
    [draft.date_from, draft.date_to],
  )

  const params = useMemo(
    () => ({
      search: debouncedSearch || undefined,
      outlet_id: applied.outlet_id ? Number(applied.outlet_id) : undefined,
      permit_type: applied.permit_type || undefined,
      status: applied.status || undefined,
      date_from: applied.date_from || undefined,
      date_to: applied.date_to || undefined,
      page,
      limit: 20,
    }),
    [applied, debouncedSearch, page],
  )
  const permits = usePermits(params)
  const rows = permits.data?.items ?? []
  const meta = permits.data?.meta

  const [createOpen, setCreateOpen] = useState(false)
  const [createForm, setCreateForm] = useState({
    work_date: todayInput(),
    permit_type: 'LATE_ARRIVAL' as 'LATE_ARRIVAL' | 'EARLY_LEAVE',
    permitted_time: '',
    reason: '',
    attachment_url: '',
    attachment_name: '',
  })
  const [uploading, setUploading] = useState(false)
  const [decisionTarget, setDecisionTarget] = useState<{ permit: AttendancePermit; decision: 'APPROVED' | 'REJECTED' } | null>(null)
  const [decisionNote, setDecisionNote] = useState('')
  const [cancelTarget, setCancelTarget] = useState<AttendancePermit | null>(null)
  const [cancelReason, setCancelReason] = useState('')
  const [banner, setBanner] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  const invalidate = () => {
    void qc.invalidateQueries({ queryKey: ['attendance-permits'] })
    void qc.invalidateQueries({ queryKey: ['attendance-daily'] })
    void qc.invalidateQueries({ queryKey: ['attendance-monthly'] })
    void qc.invalidateQueries({ queryKey: ['attendance-audit'] })
  }

  const create = useMutation({
    mutationFn: () =>
      attendanceApi.createPermit({
        work_date: createForm.work_date,
        permit_type: createForm.permit_type,
        permitted_time: createForm.permitted_time,
        reason: createForm.reason.trim(),
        attachment_url: createForm.attachment_url || null,
      }),
    onSuccess: () => {
      setBanner('Pengajuan izin waktu berhasil dikirim dan menunggu persetujuan atasan.')
      setError(null)
      setCreateOpen(false)
      setCreateForm({ work_date: todayInput(), permit_type: 'LATE_ARRIVAL', permitted_time: '', reason: '', attachment_url: '', attachment_name: '' })
      invalidate()
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal mengirim pengajuan izin waktu')),
  })

  const decide = useMutation({
    mutationFn: () => attendanceApi.decidePermit(decisionTarget!.permit.id, decisionTarget!.decision, decisionNote.trim()),
    onSuccess: () => {
      setBanner(decisionTarget!.decision === 'APPROVED' ? 'Pengajuan izin disetujui dan rekap harian telah dihitung ulang.' : 'Pengajuan izin ditolak.')
      setError(null)
      setDecisionTarget(null)
      setDecisionNote('')
      invalidate()
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal memproses keputusan izin')),
  })

  const cancel = useMutation({
    mutationFn: () => attendanceApi.cancelPermit(cancelTarget!.id, cancelReason.trim() || undefined),
    onSuccess: () => {
      setBanner('Pengajuan izin waktu berhasil dibatalkan.')
      setError(null)
      setCancelTarget(null)
      setCancelReason('')
      invalidate()
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal membatalkan pengajuan izin')),
  })

  const uploadAttachment = async (file: File) => {
    setUploading(true)
    setError(null)
    try {
      const url = await attendanceApi.uploadPermitAttachment(file)
      setCreateForm((prev) => ({ ...prev, attachment_url: url, attachment_name: file.name }))
    } catch (e) {
      setError(extractErrorMessage(e, 'Gagal mengunggah lampiran bukti'))
    } finally {
      setUploading(false)
    }
  }

  const pendingCount = rows.filter((row) => row.status === 'PENDING').length
  const approvedCount = rows.filter((row) => row.status === 'APPROVED').length
  const rejectedCount = rows.filter((row) => row.status === 'REJECTED').length

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="Attendance"
        title="Izin Terlambat & Pulang Cepat"
        description="Ajukan izin datang terlambat atau pulang cepat agar keterlambatan dan kepulangan awal yang disetujui tidak dihitung sebagai pelanggaran pada rekap harian maupun bulanan."
        actions={
          <Button variant="primary" onClick={() => setCreateOpen(true)} data-testid="attendance-permit-create">
            <CalendarPlus className="h-4 w-4" /> Ajukan Izin
          </Button>
        }
      />

      {banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}
      {error && <Alert tone="error" onClose={() => setError(null)}>{error}</Alert>}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-4">
        <StatCard label="Menunggu Persetujuan" value={String(pendingCount)} tone="warning" subtext="Halaman ini" />
        <StatCard label="Disetujui" value={String(approvedCount)} tone="success" subtext="Telah direkalkulasi" />
        <StatCard label="Ditolak" value={String(rejectedCount)} tone="danger" subtext="Tidak berdampak" />
        <StatCard label="Total Pengajuan" value={String(meta?.total_items ?? rows.length)} tone="neutral" subtext="Sesuai filter" />
      </div>

      <SectionCard title="Filter Pengajuan Izin">
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-3">
          <Field label="Cari Karyawan" hint="Nama, NIP, atau nomor pengajuan (debounce 350 ms).">
            <TextInput
              placeholder="Nama / NIP karyawan"
              value={draft.search}
              onChange={(e) => setDraft({ ...draft, search: e.target.value })}
              data-testid="attendance-permit-search"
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
          <Field label="Jenis Izin">
            <SelectInput value={draft.permit_type} onChange={(e) => setDraft({ ...draft, permit_type: e.target.value })}>
              <option value="">Semua Jenis</option>
              {PERMIT_TYPES.map((type) => (
                <option key={type.value} value={type.value}>{type.label}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Status">
            <SelectInput value={draft.status} onChange={(e) => setDraft({ ...draft, status: e.target.value })}>
              <option value="">Semua Status</option>
              {PERMIT_STATUSES.map((status) => (
                <option key={status.value} value={status.value}>{status.label}</option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Tanggal Mulai">
            <TextInput
              type="date"
              value={draft.date_from}
              max={draft.date_to || undefined}
              onChange={(e) => setDraft({ ...draft, date_from: e.target.value })}
              data-testid="attendance-permit-date-from"
            />
          </Field>
          <Field label="Tanggal Selesai" error={dateRangeError}>
            <TextInput
              type="date"
              value={draft.date_to}
              min={draft.date_from || undefined}
              onChange={(e) => setDraft({ ...draft, date_to: e.target.value })}
              data-testid="attendance-permit-date-to"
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

      <SectionCard title="Daftar Pengajuan Izin" description="Menit terizin dipisahkan dari menit tanpa izin sehingga siap dikonsumsi modul Payroll.">
        {permits.isLoading ? (
          <LoadingBlock />
        ) : rows.length === 0 ? (
          <EmptyState
            icon={AlarmClockCheck}
            title="Belum ada pengajuan izin waktu"
            description="Ajukan izin datang terlambat atau pulang cepat melalui tombol Ajukan Izin."
          />
        ) : (
          <div className="space-y-4">
            <div className="overflow-x-auto">
              <table className="w-full min-w-[1100px] text-left text-xs">
                <thead>
                  <tr className="border-b border-[var(--border-card)] text-[11px] uppercase tracking-wider text-[var(--text-secondary)]">
                    <th className="px-2 py-2">Nomor</th>
                    <th className="px-2 py-2">Karyawan</th>
                    <th className="px-2 py-2">Tanggal Kerja</th>
                    <th className="px-2 py-2">Jenis Izin</th>
                    <th className="px-2 py-2">Batas Jam</th>
                    <th className="px-2 py-2 text-right">Menit Disetujui</th>
                    <th className="px-2 py-2">Status</th>
                    <th className="px-2 py-2 text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row) => (
                    <tr key={row.id} className="border-b border-[var(--border-card)]/60" data-testid="attendance-permit-row">
                      <td className="px-2 py-2.5">
                        <p className="font-semibold text-[var(--text-primary)]">{row.permit_number}</p>
                        <p className="max-w-[220px] truncate text-[11px] text-[var(--text-secondary)]" title={row.reason}>{row.reason}</p>
                        <p className="text-[11px] text-[var(--text-secondary)]">{formatDateTime(row.created_at)}</p>
                      </td>
                      <td className="px-2 py-2.5">
                        <p className="font-semibold text-[var(--text-primary)]">{row.employee_name ?? '-'}</p>
                        <p className="text-[11px] text-[var(--text-secondary)]">{row.employee_number ?? '-'} • {row.outlet_name ?? '-'}</p>
                      </td>
                      <td className="px-2 py-2.5 text-[var(--text-primary)]">{formatDate(row.work_date)}</td>
                      <td className="px-2 py-2.5">
                        <Badge tone={row.permit_type === 'LATE_ARRIVAL' ? 'info' : 'warning'}>
                          {row.permit_type === 'LATE_ARRIVAL' ? <Clock4 className="h-3 w-3" /> : <TimerOff className="h-3 w-3" />}
                          {statusLabel(row.permit_type)}
                        </Badge>
                      </td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{row.permitted_time?.slice(0, 5) ?? '-'}</td>
                      <td className="px-2 py-2.5 text-right text-[var(--text-secondary)]">{row.approved_minutes} menit</td>
                      <td className="px-2 py-2.5"><StatusBadge value={row.status} /></td>
                      <td className="px-2 py-2.5 text-right">
                        <div className="flex flex-wrap justify-end gap-1.5">
                          {canApprove && row.status === 'PENDING' && (
                            <>
                              <Button
                                variant="primary"
                                onClick={() => { setDecisionTarget({ permit: row, decision: 'APPROVED' }); setDecisionNote('') }}
                                data-testid="attendance-permit-approve"
                              >
                                <CheckCircle2 className="h-3.5 w-3.5" /> Setujui
                              </Button>
                              <Button
                                variant="danger"
                                onClick={() => { setDecisionTarget({ permit: row, decision: 'REJECTED' }); setDecisionNote('') }}
                                data-testid="attendance-permit-reject"
                              >
                                <XCircle className="h-3.5 w-3.5" /> Tolak
                              </Button>
                            </>
                          )}
                          {row.status === 'PENDING' && (
                            <Button variant="secondary" onClick={() => { setCancelTarget(row); setCancelReason('') }}>
                              Batalkan
                            </Button>
                          )}
                          <DocumentActionMenu docType="ATTENDANCE_PERMIT" sourceRef={row.id} documentNumber={row.permit_number} label="Dokumen Izin" />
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

      {createOpen && (
        <Modal
          title="Ajukan Izin Datang Terlambat / Pulang Cepat"
          description="Izin hanya berlaku untuk satu tanggal kerja dan satu jenis izin."
          onClose={() => setCreateOpen(false)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setCreateOpen(false)}>Batal</Button>
              <Button
                variant="primary"
                disabled={!createForm.work_date || !createForm.permitted_time || !createForm.reason.trim() || create.isPending}
                onClick={() => create.mutate()}
                data-testid="attendance-permit-submit"
              >
                {create.isPending ? 'Mengirim...' : 'Kirim Pengajuan'}
              </Button>
            </>
          }
        >
          <div className="space-y-4">
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <Field label="Tanggal Kerja" required>
                <TextInput
                  type="date"
                  value={createForm.work_date}
                  onChange={(e) => setCreateForm({ ...createForm, work_date: e.target.value })}
                  data-testid="attendance-permit-work-date"
                />
              </Field>
              <Field label="Jenis Izin" required>
                <SelectInput
                  value={createForm.permit_type}
                  onChange={(e) => setCreateForm({ ...createForm, permit_type: e.target.value as 'LATE_ARRIVAL' | 'EARLY_LEAVE' })}
                  data-testid="attendance-permit-type"
                >
                  {PERMIT_TYPES.map((type) => (
                    <option key={type.value} value={type.value}>{type.label}</option>
                  ))}
                </SelectInput>
              </Field>
              <Field
                label={createForm.permit_type === 'LATE_ARRIVAL' ? 'Batas Jam Kedatangan' : 'Batas Jam Kepulangan'}
                required
                hint={createForm.permit_type === 'LATE_ARRIVAL' ? 'Jam kedatangan paling lambat yang diizinkan.' : 'Jam kepulangan paling awal yang diizinkan.'}
              >
                <TextInput
                  type="time"
                  value={createForm.permitted_time}
                  onChange={(e) => setCreateForm({ ...createForm, permitted_time: e.target.value })}
                  data-testid="attendance-permit-time"
                />
              </Field>
              <Field label="Lampiran Bukti" hint="Opsional: PDF, JPG, atau PNG.">
                <label className="flex cursor-pointer items-center gap-2 rounded-xl border border-dashed border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-xs text-[var(--text-secondary)]">
                  <Paperclip className="h-4 w-4" />
                  {uploading ? 'Mengunggah...' : createForm.attachment_name || 'Pilih lampiran'}
                  <input
                    type="file"
                    accept="application/pdf,image/jpeg,image/png"
                    className="hidden"
                    disabled={uploading}
                    onChange={(e) => {
                      const file = e.target.files?.[0]
                      if (file) void uploadAttachment(file)
                    }}
                  />
                </label>
              </Field>
            </div>
            <Field label="Alasan Pengajuan" required hint="Alasan wajib diisi dan tercatat pada audit log.">
              <TextArea
                rows={3}
                value={createForm.reason}
                onChange={(e) => setCreateForm({ ...createForm, reason: e.target.value })}
                placeholder="Contoh: Terjebak banjir di jalan sehingga datang terlambat."
                data-testid="attendance-permit-reason"
              />
            </Field>
            {createForm.attachment_url && (
              <p className="inline-flex items-center gap-1 text-[11px] text-emerald-600 dark:text-emerald-400">
                <FileText className="h-3.5 w-3.5" /> Lampiran tersimpan: {createForm.attachment_name}
              </p>
            )}
            <Alert tone="info">
              Menit terlambat atau pulang cepat yang tertutup izin dicatat terpisah dari menit tanpa izin. Persetujuan otomatis menghitung ulang rekap harian.
            </Alert>
          </div>
        </Modal>
      )}

      {decisionTarget && (
        <Modal
          title={decisionTarget.decision === 'APPROVED' ? 'Setujui Pengajuan Izin' : 'Tolak Pengajuan Izin'}
          description={`${decisionTarget.permit.permit_number} • ${decisionTarget.permit.employee_name ?? '-'} • ${formatDate(decisionTarget.permit.work_date)}`}
          onClose={() => setDecisionTarget(null)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setDecisionTarget(null)}>Batal</Button>
              <Button
                variant={decisionTarget.decision === 'APPROVED' ? 'primary' : 'danger'}
                disabled={(decisionTarget.decision === 'REJECTED' && !decisionNote.trim()) || decide.isPending}
                onClick={() => decide.mutate()}
                data-testid="attendance-permit-decision-submit"
              >
                {decide.isPending ? 'Memproses...' : decisionTarget.decision === 'APPROVED' ? 'Setujui' : 'Tolak'}
              </Button>
            </>
          }
        >
          <div className="space-y-4">
            <div className="grid grid-cols-1 gap-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-3 text-[11px] text-[var(--text-secondary)] sm:grid-cols-2">
              <p>Jenis: <span className="font-semibold text-[var(--text-primary)]">{statusLabel(decisionTarget.permit.permit_type)}</span></p>
              <p>Batas jam: <span className="font-semibold text-[var(--text-primary)]">{decisionTarget.permit.permitted_time?.slice(0, 5)}</span></p>
              <p>Alasan: <span className="font-semibold text-[var(--text-primary)]">{decisionTarget.permit.reason}</span></p>
              {decisionTarget.permit.attachment_url && (
                <a href={resolveFileUrl(decisionTarget.permit.attachment_url)} target="_blank" rel="noreferrer" className="text-[var(--primary)] hover:underline">
                  Lihat lampiran bukti
                </a>
              )}
            </div>
            <Field
              label={decisionTarget.decision === 'REJECTED' ? 'Alasan Penolakan' : 'Catatan Keputusan'}
              required={decisionTarget.decision === 'REJECTED'}
              hint={decisionTarget.decision === 'REJECTED' ? 'Wajib diisi saat menolak pengajuan.' : 'Opsional.'}
            >
              <TextArea
                rows={3}
                value={decisionNote}
                onChange={(e) => setDecisionNote(e.target.value)}
                data-testid="attendance-permit-decision-note"
              />
            </Field>
          </div>
        </Modal>
      )}

      {cancelTarget && (
        <Modal
          title="Batalkan Pengajuan Izin"
          description={`${cancelTarget.permit_number} • ${cancelTarget.employee_name ?? '-'} • ${formatDate(cancelTarget.work_date)}`}
          onClose={() => setCancelTarget(null)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setCancelTarget(null)}>Tutup</Button>
              <Button variant="danger" disabled={cancel.isPending} onClick={() => cancel.mutate()}>
                {cancel.isPending ? 'Membatalkan...' : 'Batalkan Pengajuan'}
              </Button>
            </>
          }
        >
          <Field label="Alasan Pembatalan" hint="Opsional, tercatat pada audit log.">
            <TextArea rows={3} value={cancelReason} onChange={(e) => setCancelReason(e.target.value)} />
          </Field>
        </Modal>
      )}
    </div>
  )
}
