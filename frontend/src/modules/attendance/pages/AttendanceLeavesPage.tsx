import { useMemo, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { CalendarHeart, CalendarPlus, CheckCircle2, Clock4, Upload, XCircle } from 'lucide-react'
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
  TextArea,
  TextInput,
} from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { formatDate, formatDateTime } from '../../catalog/format'
import { DocumentActionMenu } from '../../documents/DocumentActionMenu'
import {
  useAttendanceOptions,
  useDebouncedValue,
  useLeaveBalances,
  useLeaveRequests,
  useLeaveTypes,
} from '../hooks/useAttendanceQueries'
import { attendanceApi } from '../services/attendanceApi'
import { FilterActions, Modal, Pagination, StatusBadge } from '../components/shared'
import type { LeaveRequest } from '../types'

const TABS = [
  { id: 'requests', label: 'Pengajuan Cuti', icon: CalendarHeart },
  { id: 'balances', label: 'Saldo Kuota', icon: Clock4 },
]

interface RequestFilters {
  status: string
  leave_type_id: string
  outlet_id: string
  date_from: string
  date_to: string
  search: string
}

const DEFAULT_REQUEST_FILTERS: RequestFilters = {
  status: '',
  leave_type_id: '',
  outlet_id: '',
  date_from: '',
  date_to: '',
  search: '',
}

export function AttendanceLeavesPage() {
  const qc = useQueryClient()
  const [tab, setTab] = useState('requests')
  const options = useAttendanceOptions()
  const leaveTypes = useLeaveTypes()

  // ---------------------------------------------------------------- requests
  const [draft, setDraft] = useState<RequestFilters>(DEFAULT_REQUEST_FILTERS)
  const [applied, setApplied] = useState<RequestFilters>(DEFAULT_REQUEST_FILTERS)
  const [page, setPage] = useState(1)
  const debouncedSearch = useDebouncedValue(draft.search, 350)

  const requestParams = useMemo(
    () => ({
      status: applied.status || undefined,
      leave_type_id: applied.leave_type_id ? Number(applied.leave_type_id) : undefined,
      outlet_id: applied.outlet_id ? Number(applied.outlet_id) : undefined,
      date_from: applied.date_from || undefined,
      date_to: applied.date_to || undefined,
      search: debouncedSearch || undefined,
      page,
      limit: 20,
    }),
    [applied, debouncedSearch, page],
  )
  const requests = useLeaveRequests(requestParams)
  const requestRows = requests.data?.items ?? []
  const requestMeta = requests.data?.meta

  const [createOpen, setCreateOpen] = useState(false)
  const [createForm, setCreateForm] = useState({
    employee_id: '',
    leave_type_id: '',
    start_date: '',
    end_date: '',
    days_requested: '1',
    reason: '',
    attachment_url: '',
  })
  const [uploading, setUploading] = useState(false)
  const [deciding, setDeciding] = useState<{ request: LeaveRequest; decision: 'APPROVED' | 'REJECTED' } | null>(null)
  const [decisionNote, setDecisionNote] = useState('')
  const [banner, setBanner] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  const invalidateRequests = () => {
    void qc.invalidateQueries({ queryKey: ['attendance-leave-requests'] })
    void qc.invalidateQueries({ queryKey: ['attendance-leave-balances'] })
    void qc.invalidateQueries({ queryKey: ['attendance-daily'] })
    void qc.invalidateQueries({ queryKey: ['attendance-audit'] })
  }

  const create = useMutation({
    mutationFn: () =>
      attendanceApi.createLeaveRequest({
        employee_id: createForm.employee_id || undefined,
        leave_type_id: Number(createForm.leave_type_id),
        start_date: createForm.start_date,
        end_date: createForm.end_date,
        days_requested: Number(createForm.days_requested || '1'),
        reason: createForm.reason.trim(),
        attachment_url: createForm.attachment_url || null,
      }),
    onSuccess: () => {
      setBanner('Pengajuan cuti berhasil dikirim dan menunggu persetujuan atasan.')
      setError(null)
      setCreateOpen(false)
      setCreateForm({ employee_id: '', leave_type_id: '', start_date: '', end_date: '', days_requested: '1', reason: '', attachment_url: '' })
      invalidateRequests()
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal mengirim pengajuan cuti')),
  })

  const decide = useMutation({
    mutationFn: () => attendanceApi.decideLeaveRequest(deciding!.request.id, deciding!.decision, decisionNote.trim()),
    onSuccess: () => {
      setBanner(deciding!.decision === 'APPROVED' ? 'Pengajuan cuti disetujui dan kuota cuti telah dipotong.' : 'Pengajuan cuti ditolak.')
      setError(null)
      setDeciding(null)
      setDecisionNote('')
      invalidateRequests()
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal memproses keputusan cuti')),
  })

  const uploadAttachment = async (file: File) => {
    setUploading(true)
    setError(null)
    try {
      const url = await attendanceApi.uploadAttachment(file)
      setCreateForm((prev) => ({ ...prev, attachment_url: url }))
    } catch (e) {
      setError(extractErrorMessage(e, 'Gagal mengunggah lampiran'))
    } finally {
      setUploading(false)
    }
  }

  // ---------------------------------------------------------------- balances
  const [balanceYear, setBalanceYear] = useState(String(new Date().getFullYear()))
  const [balanceSearch, setBalanceSearch] = useState('')
  const [balancePage, setBalancePage] = useState(1)
  const debouncedBalanceSearch = useDebouncedValue(balanceSearch, 350)
  const balanceParams = useMemo(
    () => ({ period_year: Number(balanceYear), search: debouncedBalanceSearch || undefined, page: balancePage, limit: 20 }),
    [balanceYear, debouncedBalanceSearch, balancePage],
  )
  const balances = useLeaveBalances(balanceParams)
  const balanceRows = balances.data?.items ?? []
  const balanceMeta = balances.data?.meta

  const [balanceTarget, setBalanceTarget] = useState<{ employee_id: string; leave_type_id: string; entitled: string } | null>(null)
  const upsertBalance = useMutation({
    mutationFn: () =>
      attendanceApi.upsertLeaveBalance({
        employee_id: balanceTarget!.employee_id,
        leave_type_id: Number(balanceTarget!.leave_type_id),
        period_year: Number(balanceYear),
        entitled_days: Number(balanceTarget!.entitled),
      }),
    onSuccess: () => {
      setBanner('Kuota cuti berhasil diperbarui.')
      setError(null)
      setBalanceTarget(null)
      void qc.invalidateQueries({ queryKey: ['attendance-leave-balances'] })
      void qc.invalidateQueries({ queryKey: ['attendance-audit'] })
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal menyimpan kuota cuti')),
  })

  const pendingCount = requestRows.filter((row) => row.status === 'PENDING').length
  const approvedCount = requestRows.filter((row) => row.status === 'APPROVED').length

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="Attendance"
        title="Cuti & Izin"
        description="Kelola pengajuan cuti, izin, dan sakit beserta saldo kuota tahunan. Persetujuan otomatis memotong kuota dan menandai rekap harian."
      />

      {banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}
      {error && <Alert tone="error" onClose={() => setError(null)}>{error}</Alert>}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-4">
        <StatCard label="Menunggu Persetujuan" value={String(pendingCount)} tone="warning" subtext="Perlu tindakan" />
        <StatCard label="Disetujui" value={String(approvedCount)} tone="success" subtext="Pengajuan aktif" />
        <StatCard label="Jenis Cuti" value={String(leaveTypes.data?.length ?? 0)} tone="info" subtext="Master aktif" />
        <StatCard label="Saldo Ditampilkan" value={String(balanceMeta?.total_items ?? balanceRows.length)} tone="neutral" subtext={`Tahun ${balanceYear}`} />
      </div>

      <TabBar tabs={TABS} active={tab} onChange={setTab} />

      {tab === 'requests' && (
        <>
          <SectionCard
            title="Filter Pengajuan"
            actions={<Button variant="primary" onClick={() => setCreateOpen(true)} data-testid="attendance-leave-create"><CalendarPlus className="h-4 w-4" /> Ajukan Cuti</Button>}
          >
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-3">
              <Field label="Status">
                <SelectInput value={draft.status} onChange={(e) => setDraft({ ...draft, status: e.target.value })}>
                  <option value="">Semua Status</option>
                  <option value="PENDING">Menunggu</option>
                  <option value="APPROVED">Disetujui</option>
                  <option value="REJECTED">Ditolak</option>
                  <option value="CANCELLED">Dibatalkan</option>
                </SelectInput>
              </Field>
              <Field label="Jenis Cuti">
                <SelectInput value={draft.leave_type_id} onChange={(e) => setDraft({ ...draft, leave_type_id: e.target.value })}>
                  <option value="">Semua Jenis</option>
                  {(leaveTypes.data ?? []).map((type) => (
                    <option key={type.id} value={type.id}>{type.name}</option>
                  ))}
                </SelectInput>
              </Field>
              <Field label="Cabang / Outlet">
                <SelectInput value={draft.outlet_id} onChange={(e) => setDraft({ ...draft, outlet_id: e.target.value })}>
                  <option value="">Semua Cabang</option>
                  {(options.data?.outlets ?? []).map((outlet) => (
                    <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
                  ))}
                </SelectInput>
              </Field>
              <Field label="Dari Tanggal"><TextInput type="date" value={draft.date_from} onChange={(e) => setDraft({ ...draft, date_from: e.target.value })} /></Field>
              <Field label="Sampai Tanggal"><TextInput type="date" value={draft.date_to} onChange={(e) => setDraft({ ...draft, date_to: e.target.value })} /></Field>
              <Field label="Cari Karyawan">
                <TextInput placeholder="Nama atau nomor karyawan" value={draft.search} onChange={(e) => setDraft({ ...draft, search: e.target.value })} />
              </Field>
            </div>
            <div className="mt-4">
              <FilterActions
                onApply={() => { setApplied(draft); setPage(1) }}
                onReset={() => { setDraft(DEFAULT_REQUEST_FILTERS); setApplied(DEFAULT_REQUEST_FILTERS); setPage(1) }}
              />
            </div>
          </SectionCard>

          <SectionCard title="Daftar Pengajuan Cuti">
            {requests.isLoading ? (
              <LoadingBlock />
            ) : requestRows.length === 0 ? (
              <EmptyState icon={CalendarHeart} title="Belum ada pengajuan cuti" description="Ajukan cuti baru atau ubah filter untuk melihat data lain." />
            ) : (
              <div className="space-y-4">
                <div className="grid grid-cols-1 gap-3 md:hidden">
                  {requestRows.map((row) => (
                    <div key={row.id} className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
                      <div className="flex items-start justify-between gap-2">
                        <div>
                          <p className="text-sm font-semibold text-[var(--text-primary)]">{row.employee_name}</p>
                          <p className="text-[11px] text-[var(--text-secondary)]">{row.leave_number} • {row.leave_type_name}</p>
                        </div>
                        <StatusBadge value={row.status} />
                      </div>
                      <p className="mt-2 text-[11px] text-[var(--text-secondary)]">{formatDate(row.start_date)} — {formatDate(row.end_date)} ({row.days_requested} hari)</p>
                      <p className="mt-1 text-[11px] text-[var(--text-secondary)]">{row.reason}</p>
                      {row.status === 'PENDING' && (
                        <div className="mt-3 flex gap-2">
                          <Button variant="primary" onClick={() => { setDeciding({ request: row, decision: 'APPROVED' }); setDecisionNote('') }}>Setujui</Button>
                          <Button variant="danger" onClick={() => { setDeciding({ request: row, decision: 'REJECTED' }); setDecisionNote('') }}>Tolak</Button>
                        </div>
                      )}
                      <div className="mt-3">
                        <DocumentActionMenu docType="LEAVE_REQUEST" sourceRef={row.id} documentNumber={row.leave_number} label="Dokumen Cuti" />
                      </div>
                    </div>
                  ))}
                </div>

                <div className="hidden overflow-x-auto md:block">
                  <table className="w-full min-w-[960px] text-left text-xs">
                    <thead>
                      <tr className="border-b border-[var(--border-card)] text-[11px] uppercase tracking-wider text-[var(--text-secondary)]">
                        <th className="px-2 py-2">Nomor</th>
                        <th className="px-2 py-2">Karyawan</th>
                        <th className="px-2 py-2">Jenis</th>
                        <th className="px-2 py-2">Periode</th>
                        <th className="px-2 py-2 text-right">Hari</th>
                        <th className="px-2 py-2">Alasan</th>
                        <th className="px-2 py-2">Status</th>
                        <th className="px-2 py-2 text-right">Aksi</th>
                      </tr>
                    </thead>
                    <tbody>
                      {requestRows.map((row) => (
                        <tr key={row.id} className="border-b border-[var(--border-card)]/60">
                          <td className="px-2 py-2.5 font-mono text-[11px] text-[var(--text-secondary)]">{row.leave_number}</td>
                          <td className="px-2 py-2.5">
                            <p className="font-semibold text-[var(--text-primary)]">{row.employee_name}</p>
                            <p className="text-[11px] text-[var(--text-secondary)]">{row.employee_number} • {row.outlet_name ?? '-'}</p>
                          </td>
                          <td className="px-2 py-2.5 text-[var(--text-secondary)]">{row.leave_type_name}</td>
                          <td className="px-2 py-2.5 text-[var(--text-secondary)]">{formatDate(row.start_date)} — {formatDate(row.end_date)}</td>
                          <td className="px-2 py-2.5 text-right text-[var(--text-primary)]">{row.days_requested}</td>
                          <td className="px-2 py-2.5 text-[var(--text-secondary)]">{row.reason}</td>
                          <td className="px-2 py-2.5"><StatusBadge value={row.status} /></td>
                          <td className="px-2 py-2.5 text-right">
                            <div className="flex flex-col items-end gap-1.5">
                              {row.status === 'PENDING' ? (
                                <div className="flex justify-end gap-1.5">
                                  <Button variant="primary" onClick={() => { setDeciding({ request: row, decision: 'APPROVED' }); setDecisionNote('') }}>
                                    <CheckCircle2 className="h-3.5 w-3.5" /> Setujui
                                  </Button>
                                  <Button variant="danger" onClick={() => { setDeciding({ request: row, decision: 'REJECTED' }); setDecisionNote('') }}>
                                    <XCircle className="h-3.5 w-3.5" /> Tolak
                                  </Button>
                                </div>
                              ) : (
                                <span className="text-[11px] text-[var(--text-secondary)]">
                                  {row.approvals && row.approvals.length > 0 ? formatDateTime(row.approvals[0].decided_at) : '-'}
                                </span>
                              )}
                              <DocumentActionMenu docType="LEAVE_REQUEST" sourceRef={row.id} documentNumber={row.leave_number} label="Dokumen Cuti" />
                            </div>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
                {requestMeta && <Pagination page={requestMeta.page} totalPages={requestMeta.total_pages} totalItems={requestMeta.total_items} onChange={setPage} />}
              </div>
            )}
          </SectionCard>
        </>
      )}

      {tab === 'balances' && (
        <>
          <SectionCard
            title="Filter Saldo Kuota"
            actions={<Button variant="primary" onClick={() => setBalanceTarget({ employee_id: '', leave_type_id: '', entitled: '12' })}>Atur Kuota</Button>}
          >
            <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
              <Field label="Tahun Periode">
                <TextInput type="number" value={balanceYear} onChange={(e) => { setBalanceYear(e.target.value); setBalancePage(1) }} />
              </Field>
              <Field label="Cari Karyawan">
                <TextInput placeholder="Nama atau nomor karyawan" value={balanceSearch} onChange={(e) => { setBalanceSearch(e.target.value); setBalancePage(1) }} />
              </Field>
            </div>
          </SectionCard>

          <SectionCard title="Saldo Kuota Cuti">
            {balances.isLoading ? (
              <LoadingBlock />
            ) : balanceRows.length === 0 ? (
              <EmptyState icon={Clock4} title="Belum ada saldo kuota" description="Atur kuota cuti untuk karyawan pada tahun periode ini." />
            ) : (
              <div className="space-y-4">
                <div className="overflow-x-auto">
                  <table className="w-full min-w-[720px] text-left text-xs">
                    <thead>
                      <tr className="border-b border-[var(--border-card)] text-[11px] uppercase tracking-wider text-[var(--text-secondary)]">
                        <th className="px-2 py-2">Karyawan</th>
                        <th className="px-2 py-2">Jenis Cuti</th>
                        <th className="px-2 py-2 text-right">Hak</th>
                        <th className="px-2 py-2 text-right">Terpakai</th>
                        <th className="px-2 py-2 text-right">Sisa</th>
                        <th className="px-2 py-2">Status</th>
                      </tr>
                    </thead>
                    <tbody>
                      {balanceRows.map((row) => (
                        <tr key={row.id} className="border-b border-[var(--border-card)]/60">
                          <td className="px-2 py-2.5">
                            <p className="font-semibold text-[var(--text-primary)]">{row.employee_name}</p>
                            <p className="text-[11px] text-[var(--text-secondary)]">{row.employee_number}</p>
                          </td>
                          <td className="px-2 py-2.5 text-[var(--text-secondary)]">{row.leave_type_name}</td>
                          <td className="px-2 py-2.5 text-right text-[var(--text-primary)]">{row.entitled_days} hari</td>
                          <td className="px-2 py-2.5 text-right text-[var(--text-secondary)]">{row.used_days} hari</td>
                          <td className="px-2 py-2.5 text-right">
                            <Badge tone={row.remaining_days > 0 ? 'success' : 'danger'}>{row.remaining_days} hari</Badge>
                          </td>
                          <td className="px-2 py-2.5">
                            <StatusBadge value={row.remaining_days > 0 ? 'ACTIVE' : 'INACTIVE'} />
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
                {balanceMeta && <Pagination page={balanceMeta.page} totalPages={balanceMeta.total_pages} totalItems={balanceMeta.total_items} onChange={setBalancePage} />}
              </div>
            )}
          </SectionCard>
        </>
      )}

      {createOpen && (
        <Modal
          title="Ajukan Cuti / Izin"
          description="Pengajuan akan masuk antrean persetujuan atasan."
          onClose={() => setCreateOpen(false)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setCreateOpen(false)}>Batal</Button>
              <Button
                variant="primary"
                disabled={!createForm.leave_type_id || !createForm.start_date || !createForm.end_date || !createForm.reason.trim() || create.isPending}
                onClick={() => create.mutate()}
                data-testid="attendance-leave-submit"
              >
                {create.isPending ? 'Mengirim...' : 'Kirim Pengajuan'}
              </Button>
            </>
          }
        >
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <Field label="Karyawan" hint="Kosongkan untuk mengajukan atas nama akun Anda.">
              <SelectInput value={createForm.employee_id} onChange={(e) => setCreateForm({ ...createForm, employee_id: e.target.value })}>
                <option value="">Saya sendiri</option>
                {(options.data?.employees ?? []).map((emp) => (
                  <option key={emp.id} value={emp.id}>{emp.full_name} ({emp.employee_number})</option>
                ))}
              </SelectInput>
            </Field>
            <Field label="Jenis Cuti" required>
              <SelectInput value={createForm.leave_type_id} onChange={(e) => setCreateForm({ ...createForm, leave_type_id: e.target.value })}>
                <option value="">Pilih jenis</option>
                {(leaveTypes.data ?? []).map((type) => (
                  <option key={type.id} value={type.id}>{type.name}</option>
                ))}
              </SelectInput>
            </Field>
            <Field label="Tanggal Mulai" required>
              <TextInput type="date" value={createForm.start_date} onChange={(e) => setCreateForm({ ...createForm, start_date: e.target.value })} />
            </Field>
            <Field label="Tanggal Selesai" required>
              <TextInput type="date" value={createForm.end_date} onChange={(e) => setCreateForm({ ...createForm, end_date: e.target.value })} />
            </Field>
            <Field label="Jumlah Hari" required>
              <TextInput type="number" step="0.5" value={createForm.days_requested} onChange={(e) => setCreateForm({ ...createForm, days_requested: e.target.value })} />
            </Field>
            <Field label="Lampiran" hint="Opsional. Surat dokter untuk cuti sakit maksimal 5MB.">
              <label className="flex cursor-pointer items-center justify-between gap-3 rounded-xl border border-dashed border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-xs text-[var(--text-secondary)]">
                <span className="flex items-center gap-2">
                  <Upload className="h-4 w-4" />
                  {uploading ? 'Mengunggah...' : createForm.attachment_url ? 'Lampiran terunggah' : 'Pilih berkas'}
                </span>
                <span className="font-semibold text-[var(--primary)]">Telusuri</span>
                <input
                  type="file"
                  accept="image/jpeg,image/png,image/webp,application/pdf"
                  className="hidden"
                  onChange={(e) => { const file = e.target.files?.[0]; if (file) void uploadAttachment(file) }}
                />
              </label>
            </Field>
            <div className="md:col-span-2">
              <Field label="Alasan Pengajuan" required>
                <TextArea rows={3} value={createForm.reason} onChange={(e) => setCreateForm({ ...createForm, reason: e.target.value })} placeholder="Contoh: Acara keluarga yang sudah direncanakan." />
              </Field>
            </div>
          </div>
        </Modal>
      )}

      {deciding && (
        <Modal
          title={deciding.decision === 'APPROVED' ? 'Setujui Pengajuan Cuti' : 'Tolak Pengajuan Cuti'}
          description={`${deciding.request.employee_name} • ${deciding.request.leave_type_name} • ${deciding.request.days_requested} hari`}
          onClose={() => setDeciding(null)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setDeciding(null)}>Batal</Button>
              <Button variant={deciding.decision === 'APPROVED' ? 'primary' : 'danger'} disabled={decide.isPending} onClick={() => decide.mutate()}>
                {decide.isPending ? 'Memproses...' : deciding.decision === 'APPROVED' ? 'Setujui' : 'Tolak'}
              </Button>
            </>
          }
        >
          <div className="space-y-3">
            {deciding.decision === 'APPROVED' && (
              <Alert tone="info">Persetujuan akan memotong saldo kuota cuti dan menandai rekap harian pada tanggal terkait sebagai Cuti / Izin.</Alert>
            )}
            <Field label="Catatan Keputusan" hint="Catatan tersimpan pada riwayat persetujuan.">
              <TextArea rows={3} value={decisionNote} onChange={(e) => setDecisionNote(e.target.value)} />
            </Field>
          </div>
        </Modal>
      )}

      {balanceTarget && (
        <Modal
          title="Atur Kuota Cuti"
          description={`Tahun periode ${balanceYear}`}
          onClose={() => setBalanceTarget(null)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setBalanceTarget(null)}>Batal</Button>
              <Button
                variant="primary"
                disabled={!balanceTarget.employee_id || !balanceTarget.leave_type_id || upsertBalance.isPending}
                onClick={() => upsertBalance.mutate()}
              >
                {upsertBalance.isPending ? 'Menyimpan...' : 'Simpan Kuota'}
              </Button>
            </>
          }
        >
          <div className="space-y-3">
            <Field label="Karyawan" required>
              <SelectInput value={balanceTarget.employee_id} onChange={(e) => setBalanceTarget({ ...balanceTarget, employee_id: e.target.value })}>
                <option value="">Pilih karyawan</option>
                {(options.data?.employees ?? []).map((emp) => (
                  <option key={emp.id} value={emp.id}>{emp.full_name} ({emp.employee_number})</option>
                ))}
              </SelectInput>
            </Field>
            <Field label="Jenis Cuti" required>
              <SelectInput value={balanceTarget.leave_type_id} onChange={(e) => setBalanceTarget({ ...balanceTarget, leave_type_id: e.target.value })}>
                <option value="">Pilih jenis</option>
                {(leaveTypes.data ?? []).map((type) => (
                  <option key={type.id} value={type.id}>{type.name}</option>
                ))}
              </SelectInput>
            </Field>
            <Field label="Hak Kuota (hari)" required>
              <TextInput type="number" step="0.5" value={balanceTarget.entitled} onChange={(e) => setBalanceTarget({ ...balanceTarget, entitled: e.target.value })} />
            </Field>
          </div>
        </Modal>
      )}
    </div>
  )
}
