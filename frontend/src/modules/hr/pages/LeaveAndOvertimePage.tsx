import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CalendarCheck, Clock3 } from 'lucide-react'
import { Alert, Badge, Button, EmptyState, Field, LoadingBlock, PageHeader, SectionCard, SelectInput, TabBar, TextInput } from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { LeaveApprovalStepper } from '../components/LeaveApprovalStepper'
import { useEmployees } from '../hooks/useHrQueries'
import { attendanceApi } from '../services/hrApi'

const TABS = [
  { id: 'leave', label: 'Cuti & Izin', icon: CalendarCheck },
  { id: 'overtime', label: 'Lembur', icon: Clock3 },
]

export function LeaveAndOvertimePage() {
  const qc = useQueryClient()
  const [tab, setTab] = useState('leave')
  const employees = useEmployees({ limit: 100 })
  const leaveTypes = useQuery({ queryKey: ['att-leave-types'], queryFn: attendanceApi.listLeaveTypes })
  const leaves = useQuery({ queryKey: ['att-leave-requests'], queryFn: () => attendanceApi.listLeaveRequests() })
  const ots = useQuery({ queryKey: ['att-overtime-requests'], queryFn: attendanceApi.listOvertimeRequests })
  const [banner, setBanner] = useState<string | null>(null)
  const [err, setErr] = useState<string | null>(null)

  const [leaveForm, setLeaveForm] = useState({ employee_id: '', leave_type_id: '', start_date: '', end_date: '', reason: '' })
  const [otForm, setOtForm] = useState({ employee_id: '', work_date: '', requested_minutes: '60', reason: '' })

  const createLeave = useMutation({
    mutationFn: () => attendanceApi.createLeaveRequest({ ...leaveForm }),
    onSuccess: () => { setBanner('Pengajuan cuti/izin berhasil dibuat.'); void qc.invalidateQueries({ queryKey: ['att-leave-requests'] }) },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal mengajukan cuti')),
  })
  const decideLeave = useMutation({
    mutationFn: ({ id, decision }: { id: string; decision: 'APPROVED' | 'REJECTED' }) => attendanceApi.decideLeaveRequest(id, { decision, note: decision === 'APPROVED' ? 'Disetujui' : 'Ditolak' }),
    onSuccess: () => { void qc.invalidateQueries({ queryKey: ['att-leave-requests'] }) },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal memproses cuti')),
  })

  const createOt = useMutation({
    mutationFn: () => attendanceApi.createOvertimeRequest({ ...otForm, requested_minutes: Number(otForm.requested_minutes || 0) }),
    onSuccess: () => { setBanner('Pengajuan lembur berhasil dibuat.'); void qc.invalidateQueries({ queryKey: ['att-overtime-requests'] }) },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal mengajukan lembur')),
  })
  const decideOt = useMutation({
    mutationFn: ({ id, decision }: { id: string; decision: 'APPROVED' | 'REJECTED' }) => attendanceApi.decideOvertimeRequest(id, { decision }),
    onSuccess: () => { void qc.invalidateQueries({ queryKey: ['att-overtime-requests'] }) },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal memproses lembur')),
  })

  return (
    <div className="space-y-5">
      <PageHeader eyebrow="HR & Attendance" title="Cuti & Lembur" description="Pengajuan cuti (dengan step approval) dan lembur yang terverifikasi untuk payroll." />
      {err && <Alert tone="error" onClose={() => setErr(null)}>{err}</Alert>}
      {banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}

      <TabBar tabs={TABS} active={tab} onChange={setTab} />

      {tab === 'leave' && (
        <div className="space-y-4">
          <SectionCard title="Ajukan Cuti / Izin" description="Saldo cuti dihitung per tipe & tahun.">
            <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-5">
              <Field label="Karyawan"><SelectInput value={leaveForm.employee_id} onChange={(e) => setLeaveForm({ ...leaveForm, employee_id: e.target.value })}><option value="">Pilih</option>{(employees.data?.data ?? []).map((e) => <option key={e.id} value={e.id}>{e.full_name}</option>)}</SelectInput></Field>
              <Field label="Tipe Cuti"><SelectInput value={leaveForm.leave_type_id} onChange={(e) => setLeaveForm({ ...leaveForm, leave_type_id: e.target.value })}><option value="">Pilih</option>{(leaveTypes.data ?? []).map((t) => <option key={t.id} value={t.id}>{t.name} ({t.code})</option>)}</SelectInput></Field>
              <Field label="Mulai"><TextInput type="date" value={leaveForm.start_date} onChange={(e) => setLeaveForm({ ...leaveForm, start_date: e.target.value })} /></Field>
              <Field label="Selesai"><TextInput type="date" value={leaveForm.end_date} onChange={(e) => setLeaveForm({ ...leaveForm, end_date: e.target.value })} /></Field>
              <Field label="Alasan"><TextInput value={leaveForm.reason} onChange={(e) => setLeaveForm({ ...leaveForm, reason: e.target.value })} /></Field>
            </div>
            <div className="mt-3 flex justify-end"><Button variant="primary" disabled={createLeave.isPending} onClick={() => { if (!leaveForm.employee_id || !leaveForm.leave_type_id || !leaveForm.start_date || !leaveForm.end_date) { setErr('Lengkapi data pengajuan cuti.'); return; } createLeave.mutate() }}>Ajukan Cuti</Button></div>
          </SectionCard>

          <SectionCard title="Daftar Pengajuan Cuti" description="Persetujuan berjenjang (approval stepper).">
            {leaves.isLoading ? <LoadingBlock label="Memuat cuti..." /> : (leaves.data ?? []).length === 0 ? <EmptyState icon={CalendarCheck} title="Belum ada pengajuan cuti" /> : (
              <div className="space-y-2">
                {(leaves.data ?? []).map((r) => (
                  <div key={r.id} className="rounded-xl border border-[var(--border-card)] px-4 py-3">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div>
                        <p className="text-sm font-semibold text-[var(--text-primary)]">{r.employee_name} <span className="font-normal text-[var(--text-secondary)]">• {r.leave_type_name}</span></p>
                        <p className="text-xs text-[var(--text-secondary)]">{r.start_date} s/d {r.end_date} ({r.days_requested} hari) — {r.reason}</p>
                      </div>
                      <div className="flex items-center gap-2">
                        <Badge tone={r.status === 'APPROVED' ? 'success' : r.status === 'REJECTED' ? 'danger' : r.status === 'CANCELLED' ? 'neutral' : 'warning'}>{r.status}</Badge>
                        {r.status === 'PENDING' || r.status === 'PARTIALLY_APPROVED' ? (
                          <>
                            <Button variant="secondary" onClick={() => decideLeave.mutate({ id: r.id, decision: 'APPROVED' })}>Approve</Button>
                            <Button variant="danger" onClick={() => decideLeave.mutate({ id: r.id, decision: 'REJECTED' })}>Reject</Button>
                          </>
                        ) : null}
                      </div>
                    </div>
                    <div className="mt-2"><LeaveApprovalStepper approvals={r.approvals} /></div>
                  </div>
                ))}
              </div>
            )}
          </SectionCard>
        </div>
      )}

      {tab === 'overtime' && (
        <div className="space-y-4">
          <SectionCard title="Ajukan Lembur" description="Lembur yang disetujui & diverifikasi masuk ke kalkulasi payroll.">
            <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-4">
              <Field label="Karyawan"><SelectInput value={otForm.employee_id} onChange={(e) => setOtForm({ ...otForm, employee_id: e.target.value })}><option value="">Pilih</option>{(employees.data?.data ?? []).map((e) => <option key={e.id} value={e.id}>{e.full_name}</option>)}</SelectInput></Field>
              <Field label="Tanggal Kerja"><TextInput type="date" value={otForm.work_date} onChange={(e) => setOtForm({ ...otForm, work_date: e.target.value })} /></Field>
              <Field label="Durasi (menit)"><TextInput type="number" value={otForm.requested_minutes} onChange={(e) => setOtForm({ ...otForm, requested_minutes: e.target.value })} /></Field>
              <Field label="Alasan"><TextInput value={otForm.reason} onChange={(e) => setOtForm({ ...otForm, reason: e.target.value })} /></Field>
            </div>
            <div className="mt-3 flex justify-end"><Button variant="primary" disabled={createOt.isPending} onClick={() => { if (!otForm.employee_id || !otForm.work_date) { setErr('Karyawan dan tanggal wajib diisi.'); return; } createOt.mutate() }}>Ajukan Lembur</Button></div>
          </SectionCard>

          <SectionCard title="Daftar Pengajuan Lembur">
            {ots.isLoading ? <LoadingBlock label="Memuat lembur..." /> : (ots.data ?? []).length === 0 ? <EmptyState icon={Clock3} title="Belum ada pengajuan lembur" /> : (
              <div className="space-y-2">{(ots.data ?? []).map((o) => (
                <div key={o.id} className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-4 py-3 text-sm">
                  <div><p className="font-semibold text-[var(--text-primary)]">{o.employee_name} <span className="font-normal text-[var(--text-secondary)]">• {o.work_date} • {o.requested_minutes} menit</span></p><p className="text-xs text-[var(--text-secondary)]">{o.reason}</p></div>
                  <div className="flex items-center gap-2">
                    <Badge tone={o.status === 'APPROVED' ? 'success' : o.status === 'REJECTED' ? 'danger' : o.status === 'CANCELLED' ? 'neutral' : 'warning'}>{o.status}</Badge>
                    {o.status === 'PENDING' && (<><Button variant="secondary" onClick={() => decideOt.mutate({ id: o.id, decision: 'APPROVED' })}>Approve</Button><Button variant="danger" onClick={() => decideOt.mutate({ id: o.id, decision: 'REJECTED' })}>Reject</Button></>)}
                  </div>
                </div>
              ))}</div>
            )}
          </SectionCard>
        </div>
      )}
    </div>
  )
}
