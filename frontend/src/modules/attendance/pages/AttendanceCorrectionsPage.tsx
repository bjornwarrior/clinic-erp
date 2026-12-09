import { useMemo, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { CheckCircle2, ClipboardEdit, Plus, XCircle } from 'lucide-react'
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
} from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { formatDate, formatDateTime } from '../../catalog/format'
import { useAttendanceOptions, useCorrections, useDebouncedValue } from '../hooks/useAttendanceQueries'
import { attendanceApi } from '../services/attendanceApi'
import { FilterActions, Modal, Pagination, StatusBadge } from '../components/shared'
import type { AttendanceCorrection } from '../types'

interface Filters {
  status: string
  outlet_id: string
  date_from: string
  date_to: string
  search: string
}

const DEFAULT_FILTERS: Filters = {
  status: '',
  outlet_id: '',
  date_from: '',
  date_to: '',
  search: '',
}

export function AttendanceCorrectionsPage() {
  const qc = useQueryClient()
  const options = useAttendanceOptions()
  const [draft, setDraft] = useState<Filters>(DEFAULT_FILTERS)
  const [applied, setApplied] = useState<Filters>(DEFAULT_FILTERS)
  const [page, setPage] = useState(1)
  const debouncedSearch = useDebouncedValue(draft.search, 350)

  const [createOpen, setCreateOpen] = useState(false)
  const [createForm, setCreateForm] = useState({
    employee_id: '',
    correction_type: 'FORGOT_CLOCK',
    proposed_clock_in_at: '',
    proposed_clock_out_at: '',
    reason: '',
  })
  const [deciding, setDeciding] = useState<{ correction: AttendanceCorrection; decision: 'APPROVED' | 'REJECTED' } | null>(null)
  const [decisionNote, setDecisionNote] = useState('')
  const [banner, setBanner] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  const params = useMemo(
    () => ({
      status: applied.status || undefined,
      outlet_id: applied.outlet_id ? Number(applied.outlet_id) : undefined,
      date_from: applied.date_from || undefined,
      date_to: applied.date_to || undefined,
      search: debouncedSearch || undefined,
      page,
      limit: 20,
    }),
    [applied, debouncedSearch, page],
  )
  const corrections = useCorrections(params)
  const rows = corrections.data?.items ?? []
  const meta = corrections.data?.meta

  const invalidate = () => {
    void qc.invalidateQueries({ queryKey: ['attendance-corrections'] })
    void qc.invalidateQueries({ queryKey: ['attendance-daily'] })
    void qc.invalidateQueries({ queryKey: ['attendance-logs'] })
    void qc.invalidateQueries({ queryKey: ['attendance-audit'] })
  }

  const create = useMutation({
    mutationFn: () =>
      attendanceApi.createCorrection({
        employee_id: createForm.employee_id || undefined,
        correction_type: createForm.correction_type,
        proposed_clock_in_at: createForm.proposed_clock_in_at || undefined,
        proposed_clock_out_at: createForm.proposed_clock_out_at || undefined,
        reason: createForm.reason.trim(),
      }),
    onSuccess: () => {
      setBanner('Pengajuan koreksi absensi berhasil dikirim dan menunggu persetujuan.')
      setError(null)
      setCreateOpen(false)
      setCreateForm({ employee_id: '', correction_type: 'FORGOT_CLOCK', proposed_clock_in_at: '', proposed_clock_out_at: '', reason: '' })
      invalidate()
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal mengirim pengajuan koreksi')),
  })

  const decide = useMutation({
    mutationFn: () => attendanceApi.decideCorrection(deciding!.correction.id, deciding!.decision, decisionNote.trim()),
    onSuccess: () => {
      setBanner(deciding!.decision === 'APPROVED' ? 'Koreksi disetujui dan rekap harian telah dihitung ulang.' : 'Koreksi absensi ditolak.')
      setError(null)
      setDeciding(null)
      setDecisionNote('')
      invalidate()
    },
    onError: (e) => setError(extractErrorMessage(e, 'Gagal memproses keputusan koreksi')),
  })

  const pending = rows.filter((row) => row.status === 'PENDING').length
  const approved = rows.filter((row) => row.status === 'APPROVED').length

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="Attendance"
        title="Koreksi Absensi"
        description="Ajukan dan setujui koreksi jam presensi. Koreksi yang disetujui otomatis menghitung ulang rekap harian dalam transaksi yang sama."
        actions={<Button variant="primary" onClick={() => setCreateOpen(true)} data-testid="attendance-correction-create"><Plus className="h-4 w-4" /> Ajukan Koreksi</Button>}
      />

      {banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}
      {error && <Alert tone="error" onClose={() => setError(null)}>{error}</Alert>}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-4">
        <StatCard label="Menunggu" value={String(pending)} tone="warning" subtext="Perlu ditinjau" />
        <StatCard label="Disetujui" value={String(approved)} tone="success" subtext="Sudah diterapkan" />
        <StatCard label="Total Baris" value={String(meta?.total_items ?? rows.length)} tone="neutral" subtext="Filter aktif" />
        <StatCard label="Karyawan" value={String(options.data?.employees.length ?? 0)} tone="info" subtext="Dapat mengajukan" />
      </div>

      <SectionCard title="Filter Koreksi">
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-3">
          <Field label="Status">
            <SelectInput value={draft.status} onChange={(e) => setDraft({ ...draft, status: e.target.value })}>
              <option value="">Semua Status</option>
              <option value="PENDING">Menunggu</option>
              <option value="APPROVED">Disetujui</option>
              <option value="REJECTED">Ditolak</option>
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
            onReset={() => { setDraft(DEFAULT_FILTERS); setApplied(DEFAULT_FILTERS); setPage(1) }}
          />
        </div>
      </SectionCard>

      <SectionCard title="Daftar Koreksi Absensi">
        {corrections.isLoading ? (
          <LoadingBlock />
        ) : rows.length === 0 ? (
          <EmptyState icon={ClipboardEdit} title="Belum ada koreksi absensi" description="Ajukan koreksi baru atau ubah filter untuk melihat data lain." />
        ) : (
          <div className="space-y-4">
            <div className="grid grid-cols-1 gap-3 md:hidden">
              {rows.map((row) => (
                <div key={row.id} className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <p className="text-sm font-semibold text-[var(--text-primary)]">{row.employee_name}</p>
                      <p className="text-[11px] text-[var(--text-secondary)]">{row.employee_number} • {row.work_date ? formatDate(row.work_date) : '-'}</p>
                    </div>
                    <StatusBadge value={row.status} />
                  </div>
                  <div className="mt-2 space-y-1 text-[11px] text-[var(--text-secondary)]">
                    <p>Jenis: {row.correction_type}</p>
                    <p>Diajukan masuk: {formatDateTime(row.proposed_clock_in_at)}</p>
                    <p>Diajukan keluar: {formatDateTime(row.proposed_clock_out_at)}</p>
                    <p>Alasan: {row.reason}</p>
                  </div>
                  {row.status === 'PENDING' && (
                    <div className="mt-3 flex gap-2">
                      <Button variant="primary" onClick={() => { setDeciding({ correction: row, decision: 'APPROVED' }); setDecisionNote('') }}>Setujui</Button>
                      <Button variant="danger" onClick={() => { setDeciding({ correction: row, decision: 'REJECTED' }); setDecisionNote('') }}>Tolak</Button>
                    </div>
                  )}
                </div>
              ))}
            </div>

            <div className="hidden overflow-x-auto md:block">
              <table className="w-full min-w-[960px] text-left text-xs">
                <thead>
                  <tr className="border-b border-[var(--border-card)] text-[11px] uppercase tracking-wider text-[var(--text-secondary)]">
                    <th className="px-2 py-2">Karyawan</th>
                    <th className="px-2 py-2">Tanggal Kerja</th>
                    <th className="px-2 py-2">Jenis</th>
                    <th className="px-2 py-2">Usulan Masuk</th>
                    <th className="px-2 py-2">Usulan Keluar</th>
                    <th className="px-2 py-2">Alasan</th>
                    <th className="px-2 py-2">Status</th>
                    <th className="px-2 py-2 text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row) => (
                    <tr key={row.id} className="border-b border-[var(--border-card)]/60">
                      <td className="px-2 py-2.5">
                        <p className="font-semibold text-[var(--text-primary)]">{row.employee_name}</p>
                        <p className="text-[11px] text-[var(--text-secondary)]">{row.employee_number}</p>
                      </td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{row.work_date ? formatDate(row.work_date) : '-'}</td>
                      <td className="px-2 py-2.5"><StatusBadge value={row.correction_type} /></td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{formatDateTime(row.proposed_clock_in_at)}</td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{formatDateTime(row.proposed_clock_out_at)}</td>
                      <td className="px-2 py-2.5 text-[var(--text-secondary)]">{row.reason}</td>
                      <td className="px-2 py-2.5"><StatusBadge value={row.status} /></td>
                      <td className="px-2 py-2.5 text-right">
                        {row.status === 'PENDING' ? (
                          <div className="flex justify-end gap-1.5">
                            <Button variant="primary" onClick={() => { setDeciding({ correction: row, decision: 'APPROVED' }); setDecisionNote('') }}>
                              <CheckCircle2 className="h-3.5 w-3.5" /> Setujui
                            </Button>
                            <Button variant="danger" onClick={() => { setDeciding({ correction: row, decision: 'REJECTED' }); setDecisionNote('') }}>
                              <XCircle className="h-3.5 w-3.5" /> Tolak
                            </Button>
                          </div>
                        ) : (
                          <span className="text-[11px] text-[var(--text-secondary)]">Oleh {row.reviewed_by_name ?? '-'}</span>
                        )}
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
          title="Ajukan Koreksi Absensi"
          description="Isi minimal salah satu jam usulan. Alasan wajib diisi."
          onClose={() => setCreateOpen(false)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setCreateOpen(false)}>Batal</Button>
              <Button
                variant="primary"
                disabled={(!createForm.proposed_clock_in_at && !createForm.proposed_clock_out_at) || !createForm.reason.trim() || create.isPending}
                onClick={() => create.mutate()}
                data-testid="attendance-correction-submit"
              >
                {create.isPending ? 'Mengirim...' : 'Kirim Koreksi'}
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
            <Field label="Jenis Koreksi" required>
              <SelectInput value={createForm.correction_type} onChange={(e) => setCreateForm({ ...createForm, correction_type: e.target.value })}>
                <option value="FORGOT_CLOCK">Lupa Clock-In / Clock-Out</option>
                <option value="CLOCK_IN">Perbaikan Clock-In</option>
                <option value="CLOCK_OUT">Perbaikan Clock-Out</option>
                <option value="WRONG_LOCATION">Lokasi Salah</option>
                <option value="OTHER">Lainnya</option>
              </SelectInput>
            </Field>
            <Field label="Usulan Jam Masuk">
              <TextInput
                type="datetime-local"
                value={createForm.proposed_clock_in_at}
                onChange={(e) => setCreateForm({ ...createForm, proposed_clock_in_at: e.target.value })}
              />
            </Field>
            <Field label="Usulan Jam Keluar">
              <TextInput
                type="datetime-local"
                value={createForm.proposed_clock_out_at}
                onChange={(e) => setCreateForm({ ...createForm, proposed_clock_out_at: e.target.value })}
              />
            </Field>
            <div className="md:col-span-2">
              <Field label="Alasan Koreksi" required>
                <TextArea rows={3} value={createForm.reason} onChange={(e) => setCreateForm({ ...createForm, reason: e.target.value })} placeholder="Contoh: Mesin presensi bermasalah saat jam masuk." />
              </Field>
            </div>
          </div>
        </Modal>
      )}

      {deciding && (
        <Modal
          title={deciding.decision === 'APPROVED' ? 'Setujui Koreksi Absensi' : 'Tolak Koreksi Absensi'}
          description={`${deciding.correction.employee_name} • ${deciding.correction.work_date ? formatDate(deciding.correction.work_date) : '-'}`}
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
              <Alert tone="info">Persetujuan akan menerapkan jam usulan ke log presensi dan menghitung ulang rekap harian dalam transaksi yang sama.</Alert>
            )}
            <Field label="Catatan Keputusan" hint="Catatan tersimpan pada data koreksi.">
              <TextArea rows={3} value={decisionNote} onChange={(e) => setDecisionNote(e.target.value)} />
            </Field>
          </div>
        </Modal>
      )}
    </div>
  )
}
