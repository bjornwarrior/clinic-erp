import { useMemo, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { BadgeCheck, Building2, Plus, Search, UserRound, Wallet } from 'lucide-react'
import { Alert, Badge, Button, EmptyState, Field, LoadingBlock, PageHeader, SectionCard, SelectInput, TabBar, TextInput } from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { PermissionGuard } from '../../../components/PermissionGuard'
import { EmployeeFormTabs } from '../components/EmployeeFormTabs'
import { useEmployeeProfile, useEmployees, useEmploymentTypes, useJobLevels, useJobPositions, useOutlets, useSalaryGrades, useTerminationReasons } from '../hooks/useHrQueries'
import { hrApi } from '../services/hrApi'

const TABS = [
  { id: 'profile', label: 'Profil & PII', icon: UserRound },
  { id: 'assignment', label: 'Penempatan & Kontrak', icon: Building2 },
  { id: 'compensation', label: 'Kompensasi & Kinerja', icon: Wallet },
  { id: 'offboarding', label: 'Offboarding', icon: BadgeCheck },
]

export function EmployeeDirectoryPage() {
  const qc = useQueryClient()
  const [search, setSearch] = useState('')
  const [status, setStatus] = useState('')
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [tab, setTab] = useState('profile')
  const [banner, setBanner] = useState<string | null>(null)
  const [err, setErr] = useState<string | null>(null)

  const employees = useEmployees({ search: search || undefined, employment_status: status || undefined, limit: 30 })
  const profile = useEmployeeProfile(selectedId)
  const outlets = useOutlets()
  const positions = useJobPositions()
  const levels = useJobLevels()
  const empTypes = useEmploymentTypes()
  const grades = useSalaryGrades()
  const termReasons = useTerminationReasons()

  const selected = useMemo(() => (employees.data?.data ?? []).find((e) => e.id === selectedId) ?? null, [employees.data, selectedId])

  const [assign, setAssign] = useState({ outlet_id: '', position_id: '', job_level_id: '', is_primary: true, effective_from: new Date().toISOString().slice(0,10) })
  const [contract, setContract] = useState({ employment_type_id: '', contract_number: '', start_date: new Date().toISOString().slice(0,10), end_date: '', status: 'DRAFT' })
  const [salary, setSalary] = useState({ salary_grade_id: '', basic_salary: '', effective_from: new Date().toISOString().slice(0,10) })
  const [term, setTerm] = useState({ termination_reason_id: '', termination_date: '', last_working_date: '', severance_amount: '0', exit_clearance_status: 'PENDING', handover_notes: '' })

  const invalidate = () => { void qc.invalidateQueries({ queryKey: ['hr-employee-profile', selectedId] }); void qc.invalidateQueries({ queryKey: ['hr-employees'] }) }

  const addAssignment = useMutation({
    mutationFn: () => hrApi.createAssignment(selectedId!, { ...assign, outlet_id: Number(assign.outlet_id), position_id: Number(assign.position_id), job_level_id: assign.job_level_id ? Number(assign.job_level_id) : null }),
    onSuccess: () => { setBanner('Penempatan cabang berhasil ditambahkan.'); invalidate() },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal menambah penempatan')),
  })
  const addContract = useMutation({
    mutationFn: () => hrApi.createContract(selectedId!, { ...contract, end_date: contract.end_date || null, contract_number: contract.contract_number || null }),
    onSuccess: () => { setBanner('Kontrak karyawan berhasil disimpan.'); invalidate() },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal menambah kontrak')),
  })
  const addSalary = useMutation({
    mutationFn: () => hrApi.createSalary(selectedId!, { salary_grade_id: salary.salary_grade_id || null, basic_salary: Number(salary.basic_salary || 0), currency_id: null, effective_from: salary.effective_from, is_active: true }),
    onSuccess: () => { setBanner('Data gaji pokok berhasil disimpan.'); invalidate() },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal menambah gaji')),
  })
  const saveTermination = useMutation({
    mutationFn: () => hrApi.upsertTermination(selectedId!, { ...term, severance_amount: Number(term.severance_amount || 0) }),
    onSuccess: () => { setBanner('Data offboarding / terminasi berhasil disimpan.'); invalidate() },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal menyimpan terminasi')),
  })

  const list = employees.data?.data ?? []

  return (
    <div className="space-y-5">
      <PageHeader eyebrow="HR & Attendance" title="Employee Directory" description="Master karyawan, PII SSOT, penempatan multi-cabang, kontrak, kompensasi, dan offboarding." actions={
        <Button variant="secondary" onClick={() => { setSelectedId(null); setTab('profile') }}><Plus className="h-4 w-4" />Karyawan Baru</Button>
      } />

      {err && <Alert tone="error" onClose={() => setErr(null)}>{err}</Alert>}
      {banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}

      <div className="grid gap-5 xl:grid-cols-[340px_minmax(0,1fr)]">
        <SectionCard title="Daftar Karyawan" description="Cari dan pilih karyawan untuk dikelola.">
          <div className="space-y-3">
            <div className="relative">
              <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
              <TextInput value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Cari nama / NIK..." className="pl-9" />
            </div>
            <SelectInput value={status} onChange={(e) => setStatus(e.target.value)}>
              <option value="">Semua status</option>
              {['ACTIVE','PROBATION','ON_LEAVE','RESIGNED','TERMINATED','RETIRED'].map((s) => <option key={s} value={s}>{s}</option>)}
            </SelectInput>
            <div className="max-h-[62vh] space-y-2 overflow-auto pr-1">
              {employees.isLoading ? <LoadingBlock label="Memuat karyawan..." /> : list.length === 0 ? <EmptyState icon={UserRound} title="Belum ada karyawan" description="Tambahkan karyawan pertama Anda." /> : list.map((e) => (
                <button key={e.id} type="button" onClick={() => setSelectedId(e.id)} className={`w-full rounded-xl border px-3 py-2.5 text-left transition ${selectedId === e.id ? 'border-[var(--primary)] bg-[var(--primary-soft-bg)]' : 'border-[var(--border-card)] hover:border-[var(--primary)]/50'}`}>
                  <div className="flex items-center justify-between gap-2">
                    <p className="truncate text-sm font-semibold text-[var(--text-primary)]">{e.full_name}</p>
                    <Badge tone={e.employment_status === 'ACTIVE' ? 'success' : e.employment_status === 'PROBATION' ? 'info' : 'neutral'}>{e.employment_status}</Badge>
                  </div>
                  <p className="mt-0.5 font-mono text-[11px] text-[var(--text-secondary)]">{e.employee_number} {e.home_outlet_name ? `• ${e.home_outlet_name}` : ''}</p>
                </button>
              ))}
            </div>
          </div>
        </SectionCard>

        <div className="space-y-4">
          <TabBar tabs={TABS} active={tab} onChange={setTab} />

          {tab === 'profile' && <EmployeeFormTabs selected={selected} profile={profile.data} onSaved={(id) => setSelectedId(id)} />}

          {tab === 'assignment' && (
            <SectionCard title="Penempatan Cabang & Kontrak" description="Riwayat penempatan multi-outlet (floating dokter) dan kontrak kerja.">
              {!selectedId ? <p className="text-sm text-[var(--text-secondary)]">Pilih karyawan terlebih dahulu.</p> : (
                <div className="space-y-5">
                  <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-5">
                    <Field label="Cabang"><SelectInput value={assign.outlet_id} onChange={(e) => setAssign({ ...assign, outlet_id: e.target.value })}><option value="">Pilih</option>{(outlets.data ?? []).map((o) => <option key={String(o.id)} value={String(o.id)}>[{o.code}] {o.name}</option>)}</SelectInput></Field>
                    <Field label="Posisi"><SelectInput value={assign.position_id} onChange={(e) => setAssign({ ...assign, position_id: e.target.value })}><option value="">Pilih</option>{(positions.data ?? []).map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}</SelectInput></Field>
                    <Field label="Level"><SelectInput value={assign.job_level_id} onChange={(e) => setAssign({ ...assign, job_level_id: e.target.value })}><option value="">(Opsional)</option>{(levels.data ?? []).map((l) => <option key={l.id} value={l.id}>{l.name}</option>)}</SelectInput></Field>
                    <Field label="Efektif Dari"><TextInput type="date" value={assign.effective_from} onChange={(e) => setAssign({ ...assign, effective_from: e.target.value })} /></Field>
                    <div className="flex items-end"><Button variant="primary" disabled={addAssignment.isPending} onClick={() => { if (!assign.outlet_id || !assign.position_id) { setErr('Cabang dan posisi wajib dipilih.'); return; } addAssignment.mutate() }}>Tambah</Button></div>
                  </div>
                  <div className="space-y-2">{(profile.data?.assignments ?? []).map((a) => <div key={a.id} className="flex items-center justify-between rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-semibold text-[var(--text-primary)]">[{a.outlet_code}] {a.outlet_name}</span> <span className="text-[var(--text-secondary)]">• {a.position_name} {a.job_level_name ? `(${a.job_level_name})` : ''}</span></div><Badge tone={a.is_primary ? 'primary' : 'neutral'}>{a.is_primary ? 'Utama' : 'Sekunder'}</Badge></div>)}</div>

                  <div className="border-t border-[var(--border-card)] pt-4">
                    <p className="mb-3 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Kontrak Kerja</p>
                    <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-5">
                      <Field label="Tipe Kerja"><SelectInput value={contract.employment_type_id} onChange={(e) => setContract({ ...contract, employment_type_id: e.target.value })}><option value="">Pilih</option>{(empTypes.data ?? []).map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}</SelectInput></Field>
                      <Field label="No. Kontrak"><TextInput value={contract.contract_number} onChange={(e) => setContract({ ...contract, contract_number: e.target.value })} /></Field>
                      <Field label="Mulai"><TextInput type="date" value={contract.start_date} onChange={(e) => setContract({ ...contract, start_date: e.target.value })} /></Field>
                      <Field label="Berakhir"><TextInput type="date" value={contract.end_date} onChange={(e) => setContract({ ...contract, end_date: e.target.value })} /></Field>
                      <div className="flex items-end"><Button variant="primary" disabled={addContract.isPending} onClick={() => { if (!contract.employment_type_id) { setErr('Tipe kerja wajib dipilih.'); return; } addContract.mutate() }}>Simpan Kontrak</Button></div>
                    </div>
                    <div className="mt-3 space-y-2">{(profile.data?.contracts ?? []).map((c) => <div key={c.id} className="flex items-center justify-between rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-semibold text-[var(--text-primary)]">{c.employment_type_name}</span> <span className="font-mono text-[var(--text-secondary)]">{c.contract_number || '-'}</span> <span className="text-[var(--text-secondary)]">({c.start_date} s/d {c.end_date || 'sekarang'})</span></div><Badge tone={c.status === 'ACTIVE' ? 'success' : c.status === 'DRAFT' ? 'warning' : 'neutral'}>{c.status}</Badge></div>)}</div>
                  </div>
                </div>
              )}
            </SectionCard>
          )}

          {tab === 'compensation' && (
            <SectionCard title="Kompensasi (Gaji Pokok) & Kinerja" description="Gaji pokok SSOT untuk kalkulasi payroll. Angka ditampilkan apa adanya (decimal presisi).">
              {!selectedId ? <p className="text-sm text-[var(--text-secondary)]">Pilih karyawan terlebih dahulu.</p> : (
                <div className="space-y-5">
                  <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-4">
                    <Field label="Grade Gaji"><SelectInput value={salary.salary_grade_id} onChange={(e) => setSalary({ ...salary, salary_grade_id: e.target.value })}><option value="">(Opsional)</option>{(grades.data ?? []).map((g) => <option key={g.id} value={g.id}>{g.code} ({g.min_salary} - {g.max_salary})</option>)}</SelectInput></Field>
                    <Field label="Gaji Pokok (IDR)" required><TextInput type="number" value={salary.basic_salary} onChange={(e) => setSalary({ ...salary, basic_salary: e.target.value })} placeholder="0.00" /></Field>
                    <Field label="Efektif Dari"><TextInput type="date" value={salary.effective_from} onChange={(e) => setSalary({ ...salary, effective_from: e.target.value })} /></Field>
                    <div className="flex items-end"><Button variant="primary" disabled={addSalary.isPending} onClick={() => { if (!salary.basic_salary) { setErr('Gaji pokok wajib diisi.'); return; } addSalary.mutate() }}>Simpan Gaji</Button></div>
                  </div>
                  <div className="space-y-2">
                    {(profile.data?.salaries ?? []).map((s) => (
                      <div key={s.id} className="flex items-center justify-between rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm">
                        <div><span className="font-mono font-semibold text-[var(--text-primary)]">Rp {s.basic_salary}</span> <span className="text-[var(--text-secondary)]">sejak {s.effective_from}</span></div>
                        <Badge tone={s.is_active ? 'success' : 'neutral'}>{s.is_active ? 'Aktif' : 'Riwayat'}</Badge>
                      </div>
                    ))}
                    {(profile.data?.salaries ?? []).length === 0 && <p className="text-sm text-[var(--text-secondary)]">Belum ada data gaji.</p>}
                  </div>
                  <div className="border-t border-[var(--border-card)] pt-4">
                    <p className="mb-2 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Riwayat Appraisal</p>
                    <div className="space-y-2">{(profile.data?.appraisals ?? []).map((a) => <div key={a.id} className="rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><span className="font-semibold">{a.appraisal_period}</span> — {a.rating || '-'} ({a.score ?? '-'}) <span className="text-[var(--text-secondary)]">oleh {a.reviewer_name || '-'}</span></div>)}{(profile.data?.appraisals ?? []).length === 0 && <p className="text-sm text-[var(--text-secondary)]">Belum ada appraisal.</p>}</div>
                  </div>
                </div>
              )}
            </SectionCard>
          )}

          {tab === 'offboarding' && (
            <SectionCard title="Offboarding / Terminasi" description="Catat terminasi dan bersihkan akses (status berubah menjadi RESIGNED/TERMINATED).">
              {!selectedId ? <p className="text-sm text-[var(--text-secondary)]">Pilih karyawan terlebih dahulu.</p> : (
                <div className="space-y-4">
                  <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
                    <Field label="Alasan Terminasi"><SelectInput value={term.termination_reason_id} onChange={(e) => setTerm({ ...term, termination_reason_id: e.target.value })}><option value="">Pilih alasan</option>{(termReasons.data ?? []).map((r) => <option key={r.id} value={r.id}>{r.name} ({r.reason_category})</option>)}</SelectInput></Field>
                    <Field label="Tanggal Terminasi"><TextInput type="date" value={term.termination_date} onChange={(e) => setTerm({ ...term, termination_date: e.target.value })} /></Field>
                    <Field label="Hari Kerja Terakhir"><TextInput type="date" value={term.last_working_date} onChange={(e) => setTerm({ ...term, last_working_date: e.target.value })} /></Field>
                    <Field label="Severance (IDR)"><TextInput type="number" value={term.severance_amount} onChange={(e) => setTerm({ ...term, severance_amount: e.target.value })} /></Field>
                    <Field label="Exit Clearance">
                      <SelectInput value={term.exit_clearance_status} onChange={(e) => setTerm({ ...term, exit_clearance_status: e.target.value })}>
                        <option value="PENDING">PENDING</option><option value="IN_PROGRESS">IN_PROGRESS</option><option value="CLEARED">CLEARED</option>
                      </SelectInput>
                    </Field>
                    <Field label="Catatan Handover"><TextInput value={term.handover_notes} onChange={(e) => setTerm({ ...term, handover_notes: e.target.value })} /></Field>
                  </div>
                  <div className="flex justify-end"><PermissionGuard permission="hr:employee:offboard"><Button variant="danger" disabled={saveTermination.isPending} onClick={() => { if (!term.termination_reason_id || !term.termination_date || !term.last_working_date) { setErr('Alasan, tanggal terminasi, dan last working date wajib diisi.'); return; } saveTermination.mutate() }}>Simpan Offboarding</Button></PermissionGuard></div>
                  {profile.data?.termination && <Alert tone="warning">Status terminasi saat ini: {profile.data.termination.exit_clearance_status} (tanggal {profile.data.termination.termination_date}, alasan: {profile.data.termination.reason_name || '-'})</Alert>}
                </div>
              )}
            </SectionCard>
          )}
        </div>
      </div>
    </div>
  )
}
