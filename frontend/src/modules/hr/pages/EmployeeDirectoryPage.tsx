import { useMemo, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { BadgeCheck, Building2, History, Plus, Search, Stethoscope, Trash2, UserRound, Wallet } from 'lucide-react'
import { Alert, Badge, Button, EmptyState, Field, LoadingBlock, PageHeader, SectionCard, SelectInput, TabBar, TextInput } from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { PermissionGuard } from '../../../components/PermissionGuard'
import { EmployeeFormTabs } from '../components/EmployeeFormTabs'
import { useQuery } from '@tanstack/react-query'
import { useEmployeeProfile, useEmployees, useEmploymentTypes, useJobLevels, useJobPositions, useOutlets, useSalaryGrades, useTerminationReasons } from '../hooks/useHrQueries'
import { hrApi } from '../services/hrApi'

const TABS = [
  { id: 'profile', label: 'Profil & PII', icon: UserRound },
  { id: 'assignment', label: 'Penempatan & Kontrak', icon: Building2 },
  { id: 'compensation', label: 'Kompensasi & Kinerja', icon: Wallet },
  { id: 'medical', label: 'Medis & Jadwal', icon: Stethoscope },
  { id: 'offboarding', label: 'Offboarding', icon: BadgeCheck },
  { id: 'audit', label: 'Audit Log', icon: History },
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
  const [editingAssignment, setEditingAssignment] = useState<string | null>(null)
  const [editingContract, setEditingContract] = useState<string | null>(null)
  const [editingSalary, setEditingSalary] = useState<string | null>(null)
  const [editingAllowance, setEditingAllowance] = useState<string | null>(null)
  const [allowance, setAllowance] = useState({ allowance_type_id: '', amount: '', effective_from: new Date().toISOString().slice(0,10) })
  const [med, setMed] = useState({ practitioner_type: 'DOCTOR', str_number: '', str_expiry_date: '', sip_number: '', sip_expiry_date: '', is_active: true })
  const [sched, setSched] = useState({ outlet_id: '', work_days_per_week: '5', work_days: [1,2,3,4,5] as number[], effective_from: new Date().toISOString().slice(0,10), is_active: true, notes: '' })
  const [wx, setWx] = useState({ company_name: '', position_title: '', start_date: '', end_date: '', is_current: false, notes: '' })
  const [edu, setEdu] = useState({ institution_name: '', degree: '', major: '', start_year: '', end_year: '', is_graduated: true })
  const [cert, setCert] = useState({ certificate_name: '', issuer: '', certificate_number: '', issued_at: '', expiry_date: '' })
  const [editingWx, setEditingWx] = useState<string | null>(null)
  const [editingEdu, setEditingEdu] = useState<string | null>(null)
  const [editingCert, setEditingCert] = useState<string | null>(null)
  const [auditAction, setAuditAction] = useState('')
  const [auditCategory, setAuditCategory] = useState('')
  const [appraisal, setAppraisal] = useState({ appraisal_period: '', score: '', rating: '', notes: '' })
  const [editingAppraisal, setEditingAppraisal] = useState<string | null>(null)
  const [disc, setDisc] = useState({ action_type: 'SP1', reason: '', action_date: new Date().toISOString().slice(0,10), document_url: '' })
  const [editingDisc, setEditingDisc] = useState<string | null>(null)
  const audit = useQuery({ queryKey: ['hr-audit', selectedId], queryFn: () => hrApi.listEmployeeAuditLogs(selectedId!, { limit: 50 }), enabled: !!selectedId && tab === 'audit' })
  const allowanceTypes = useQuery({ queryKey: ['hr-allowance-types'], queryFn: () => hrApi.listAllowanceTypes() })

  const invalidate = () => { void qc.invalidateQueries({ queryKey: ['hr-employee-profile', selectedId] }); void qc.invalidateQueries({ queryKey: ['hr-employees'] }) }

  const addAssignment = useMutation({
    mutationFn: () => editingAssignment
      ? hrApi.updateAssignment(selectedId!, editingAssignment, { ...assign, outlet_id: Number(assign.outlet_id), position_id: Number(assign.position_id), job_level_id: assign.job_level_id ? Number(assign.job_level_id) : null })
      : hrApi.createAssignment(selectedId!, { ...assign, outlet_id: Number(assign.outlet_id), position_id: Number(assign.position_id), job_level_id: assign.job_level_id ? Number(assign.job_level_id) : null }),
    onSuccess: () => { setBanner(editingAssignment ? 'Penempatan berhasil diperbarui.' : 'Penempatan cabang berhasil ditambahkan.'); setEditingAssignment(null); invalidate() },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal menyimpan penempatan')),
  })
  const deleteAssignment = useMutation({ mutationFn: (id: string) => hrApi.deleteAssignment(selectedId!, id), onSuccess: () => { setBanner('Penempatan dihapus.'); invalidate() }, onError: (e) => setErr(extractErrorMessage(e,'Gagal hapus penempatan')) })
  const addContract = useMutation({
    mutationFn: () => editingContract
      ? hrApi.updateContract(selectedId!, editingContract, { ...contract, employment_type_id: Number(contract.employment_type_id), end_date: contract.end_date || null, contract_number: contract.contract_number || null })
      : hrApi.createContract(selectedId!, { ...contract, employment_type_id: Number(contract.employment_type_id), end_date: contract.end_date || null, contract_number: contract.contract_number || null }),
    onSuccess: () => { setBanner(editingContract ? 'Kontrak diperbarui.' : 'Kontrak karyawan berhasil disimpan.'); setEditingContract(null); invalidate() },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal menyimpan kontrak')),
  })
  const deleteContract = useMutation({ mutationFn: (id: string) => hrApi.deleteContract(selectedId!, id), onSuccess: () => { setBanner('Kontrak dihapus.'); invalidate() }, onError: (e) => setErr(extractErrorMessage(e,'Gagal hapus kontrak')) })
  const addSalary = useMutation({
    mutationFn: () => editingSalary
      ? hrApi.updateSalary(selectedId!, editingSalary, { salary_grade_id: salary.salary_grade_id ? Number(salary.salary_grade_id) : null, basic_salary: Number(salary.basic_salary || 0), currency_id: null, effective_from: salary.effective_from, is_active: true })
      : hrApi.createSalary(selectedId!, { salary_grade_id: salary.salary_grade_id ? Number(salary.salary_grade_id) : null, basic_salary: Number(salary.basic_salary || 0), currency_id: null, effective_from: salary.effective_from, is_active: true }),
    onSuccess: () => { setBanner(editingSalary ? 'Gaji diperbarui.' : 'Data gaji pokok berhasil disimpan.'); setEditingSalary(null); invalidate() },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal menyimpan gaji')),
  })
  const deleteSalary = useMutation({ mutationFn: (id: string) => hrApi.deleteSalary(selectedId!, id), onSuccess: () => { setBanner('Gaji dihapus.'); invalidate() }, onError: (e) => setErr(extractErrorMessage(e,'Gagal hapus gaji')) })
  const addAllowance = useMutation({
    mutationFn: () => editingAllowance
      ? hrApi.updateAllowance(selectedId!, editingAllowance, { allowance_type_id: Number(allowance.allowance_type_id), amount: Number(allowance.amount||0), effective_from: allowance.effective_from, is_active: true })
      : hrApi.createAllowance(selectedId!, { allowance_type_id: Number(allowance.allowance_type_id), amount: Number(allowance.amount||0), effective_from: allowance.effective_from, is_active: true }),
    onSuccess: () => { setBanner(editingAllowance ? 'Tunjangan diperbarui.' : 'Tunjangan ditambahkan.'); setEditingAllowance(null); invalidate() },
    onError: (e) => setErr(extractErrorMessage(e,'Gagal simpan tunjangan')),
  })
  const deleteAllowance = useMutation({ mutationFn: (id: string) => hrApi.deleteAllowance(selectedId!, id), onSuccess: () => { setBanner('Tunjangan dihapus.'); invalidate() }, onError: (e) => setErr(extractErrorMessage(e,'Gagal hapus tunjangan')) })
  const saveTermination = useMutation({
    mutationFn: () => hrApi.upsertTermination(selectedId!, { ...term, termination_reason_id: Number(term.termination_reason_id), severance_amount: Number(term.severance_amount || 0) }),
    onSuccess: () => { setBanner('Data offboarding / terminasi berhasil disimpan.'); invalidate() },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal menyimpan terminasi')),
  })
  const deleteTermination = useMutation({ mutationFn: () => hrApi.deleteTermination(selectedId!), onSuccess: () => { setBanner('Data terminasi dihapus.'); invalidate() }, onError: (e) => setErr(extractErrorMessage(e,'Gagal hapus terminasi')) })
  const saveMedical = useMutation({ mutationFn: () => hrApi.upsertMedicalDetail(selectedId!, { ...med, str_expiry_date: med.str_expiry_date || null, sip_number: med.sip_number || null, sip_expiry_date: med.sip_expiry_date || null }), onSuccess: () => { setBanner('Data medis praktisi disimpan.'); invalidate() }, onError: (e) => setErr(extractErrorMessage(e,'Gagal simpan data medis')) })
  const saveEmpSched = useMutation({ mutationFn: () => hrApi.createEmployeeScheduleConfig({ employee_id: selectedId, outlet_id: Number(sched.outlet_id), work_days_per_week: Number(sched.work_days_per_week), work_days: sched.work_days, effective_from: sched.effective_from, is_active: sched.is_active, notes: sched.notes || null }), onSuccess: () => { setBanner('Jadwal kerja mingguan disimpan.'); invalidate() }, onError: (e) => setErr(extractErrorMessage(e,'Gagal simpan jadwal')) })
  const norm = (v?: string) => { const s = (v ?? '').trim(); return s === '' ? null : s }
  const saveWx = useMutation({
    mutationFn: () => {
      const payload = { company_name: wx.company_name.trim(), position_title: wx.position_title.trim(), start_date: wx.start_date, end_date: norm(wx.end_date), is_current: !!wx.is_current, notes: norm(wx.notes) }
      return editingWx ? hrApi.updateWorkExperience(selectedId!, editingWx, payload) : hrApi.createWorkExperience(selectedId!, payload)
    },
    onSuccess: () => { setBanner(editingWx ? 'Pengalaman kerja diperbarui.' : 'Pengalaman kerja ditambahkan.'); setEditingWx(null); setWx({ company_name:'', position_title:'', start_date:'', end_date:'', is_current:false, notes:'' }); invalidate() },
    onError: (e)=>setErr(extractErrorMessage(e,'Gagal simpan pengalaman kerja')),
  })
  const saveEdu = useMutation({
    mutationFn: () => {
      const payload = { institution_name: edu.institution_name.trim(), degree: norm(edu.degree), major: norm(edu.major), start_year: edu.start_year ? Number(edu.start_year) : null, end_year: edu.end_year ? Number(edu.end_year) : null, is_graduated: !!edu.is_graduated }
      return editingEdu ? hrApi.updateEducation(selectedId!, editingEdu, payload) : hrApi.createEducation(selectedId!, payload)
    },
    onSuccess: () => { setBanner(editingEdu ? 'Pendidikan diperbarui.' : 'Pendidikan ditambahkan.'); setEditingEdu(null); setEdu({ institution_name:'', degree:'', major:'', start_year:'', end_year:'', is_graduated:true }); invalidate() },
    onError: (e)=>setErr(extractErrorMessage(e,'Gagal simpan pendidikan')),
  })
  const saveCert = useMutation({
    mutationFn: () => {
      const payload = { certificate_name: cert.certificate_name.trim(), issuer: norm(cert.issuer), certificate_number: norm(cert.certificate_number), issued_at: norm(cert.issued_at), expiry_date: norm(cert.expiry_date) }
      return editingCert ? hrApi.updateCertification(selectedId!, editingCert, payload) : hrApi.createCertification(selectedId!, payload)
    },
    onSuccess: () => { setBanner(editingCert ? 'Sertifikasi diperbarui.' : 'Sertifikasi ditambahkan.'); setEditingCert(null); setCert({ certificate_name:'', issuer:'', certificate_number:'', issued_at:'', expiry_date:'' }); invalidate() },
    onError: (e)=>setErr(extractErrorMessage(e,'Gagal simpan sertifikasi')),
  })
  const deleteWx = useMutation({ mutationFn: (id:string)=>hrApi.deleteWorkExperience(selectedId!,id), onSuccess:()=>{setBanner('Pengalaman kerja dihapus.'); invalidate()}, onError:(e)=>setErr(extractErrorMessage(e,'Gagal hapus pengalaman kerja')) })
  const deleteEdu = useMutation({ mutationFn: (id:string)=>hrApi.deleteEducation(selectedId!,id), onSuccess:()=>{setBanner('Pendidikan dihapus.'); invalidate()}, onError:(e)=>setErr(extractErrorMessage(e,'Gagal hapus pendidikan')) })
  const deleteCert = useMutation({ mutationFn: (id:string)=>hrApi.deleteCertification(selectedId!,id), onSuccess:()=>{setBanner('Sertifikasi dihapus.'); invalidate()}, onError:(e)=>setErr(extractErrorMessage(e,'Gagal hapus sertifikasi')) })
  const deleteEmpSched = useMutation({ mutationFn: (id:string)=>hrApi.deleteEmployeeScheduleConfig(id), onSuccess:()=>{setBanner('Jadwal mingguan dihapus.'); invalidate()}, onError:(e)=>setErr(extractErrorMessage(e,'Gagal hapus jadwal')) })
  const savePractSched = useMutation({ mutationFn: () => hrApi.createScheduleConfig({ employee_id: selectedId, outlet_id: Number(sched.outlet_id), max_daily_slots: 10, max_weekly_hours: 40, day_of_week: null, is_active: true }), onSuccess:()=>{setBanner('Konfigurasi slot praktisi disimpan.'); invalidate()}, onError:(e)=>setErr(extractErrorMessage(e,'Gagal simpan slot praktisi')) })
  const saveAppraisal = useMutation({ mutationFn: () => editingAppraisal ? hrApi.updateAppraisal(selectedId!, editingAppraisal, { ...appraisal, score: Number(appraisal.score||0) }) : hrApi.createAppraisal(selectedId!, { ...appraisal, score: Number(appraisal.score||0) }), onSuccess: () => { setBanner(editingAppraisal?'Appraisal diperbarui.':'Appraisal ditambahkan.'); setEditingAppraisal(null); setAppraisal({appraisal_period:'',score:'',rating:'',notes:''}); invalidate() }, onError: (e) => setErr(extractErrorMessage(e,'Gagal simpan appraisal')) })
  const deleteAppraisal = useMutation({ mutationFn: (id:string) => hrApi.deleteAppraisal(selectedId!, id), onSuccess: () => { setBanner('Appraisal dihapus.'); invalidate() }, onError: (e)=>setErr(extractErrorMessage(e,'Gagal hapus appraisal')) })
  const saveDisc = useMutation({ mutationFn: () => editingDisc ? hrApi.updateDisciplinary(selectedId!, editingDisc, { ...disc }) : hrApi.createDisciplinary(selectedId!, { ...disc }), onSuccess: () => { setBanner(editingDisc?'Tindakan disipliner diperbarui.':'Tindakan disipliner ditambahkan.'); setEditingDisc(null); setDisc({action_type:'SP1',reason:'',action_date:new Date().toISOString().slice(0,10),document_url:''}); invalidate() }, onError: (e)=>setErr(extractErrorMessage(e,'Gagal simpan tindakan disipliner')) })
  const deleteDisc = useMutation({ mutationFn: (id:string) => hrApi.deleteDisciplinary(selectedId!, id), onSuccess: () => { setBanner('Tindakan disipliner dihapus.'); invalidate() }, onError: (e)=>setErr(extractErrorMessage(e,'Gagal hapus tindakan disipliner')) })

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
            <SectionCard title="Penempatan Cabang & Kontrak" description="Penempatan multi-outlet (utama/sekunder + periode efektif) dan kontrak kerja.">
              {!selectedId ? <p className="text-sm text-[var(--text-secondary)]">Pilih karyawan terlebih dahulu.</p> : (
                <div className="space-y-5">
                  <div className="grid grid-cols-12 gap-3">
                    <div className="col-span-12 md:col-span-6 xl:col-span-3"><Field label="Cabang"><SelectInput value={assign.outlet_id} onChange={(e) => setAssign({ ...assign, outlet_id: e.target.value })}><option value="">Pilih</option>{(outlets.data ?? []).map((o) => <option key={String(o.id)} value={String(o.id)}>[{o.code}] {o.name}</option>)}</SelectInput></Field></div>
                    <div className="col-span-12 md:col-span-6 xl:col-span-3"><Field label="Posisi"><SelectInput value={assign.position_id} onChange={(e) => setAssign({ ...assign, position_id: e.target.value })}><option value="">Pilih</option>{(positions.data ?? []).map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}</SelectInput></Field></div>
                    <div className="col-span-12 md:col-span-6 xl:col-span-2"><Field label="Level"><SelectInput value={assign.job_level_id} onChange={(e) => setAssign({ ...assign, job_level_id: e.target.value })}><option value="">(Opsional)</option>{(levels.data ?? []).map((l) => <option key={l.id} value={l.id}>{l.name}</option>)}</SelectInput></Field></div>
                    <div className="col-span-12 md:col-span-6 xl:col-span-2"><Field label="Efektif Dari"><TextInput type="date" value={assign.effective_from} onChange={(e) => setAssign({ ...assign, effective_from: e.target.value })} /></Field></div>
                    <div className="col-span-12 xl:col-span-2 flex items-end gap-2"><label className="flex items-center gap-2 text-sm text-[var(--text-secondary)]"><input type="checkbox" checked={!!assign.is_primary} onChange={(e)=>setAssign({...assign,is_primary:e.target.checked})}/>Utama</label></div>
                    <div className="col-span-12 flex gap-2"><Button variant="primary" disabled={addAssignment.isPending} onClick={() => { if (!assign.outlet_id || !assign.position_id) { setErr('Cabang dan posisi wajib dipilih.'); return; } addAssignment.mutate() }}>{editingAssignment ? 'Update Penempatan' : 'Tambah Penempatan'}</Button>{editingAssignment && <Button variant="secondary" onClick={()=>{setEditingAssignment(null); setAssign({outlet_id:'',position_id:'',job_level_id:'',is_primary:true,effective_from:new Date().toISOString().slice(0,10)})}}>Batal</Button>}</div>
                  </div>
                  <div className="space-y-2">{(profile.data?.assignments ?? []).map((a) => <div key={a.id} className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-semibold text-[var(--text-primary)]">[{a.outlet_code}] {a.outlet_name}</span> <span className="text-[var(--text-secondary)]">• {a.position_name} {a.job_level_name ? `(${a.job_level_name})` : ''}</span> <span className="text-[var(--text-secondary)]">• {a.effective_from}{a.effective_to ? ` s/d ${a.effective_to}` : ''}</span></div><div className="flex items-center gap-2"><Badge tone={a.is_primary ? 'primary' : 'neutral'}>{a.is_primary ? 'Utama' : 'Sekunder'}</Badge><Button variant="ghost" onClick={()=>{setEditingAssignment(a.id); setAssign({outlet_id:String(a.outlet_id), position_id:String(a.position_id), job_level_id:a.job_level_id?String(a.job_level_id):'', is_primary:a.is_primary, effective_from:a.effective_from})}}>Edit</Button><Button variant="ghost" onClick={()=>{ if(confirm('Hapus penempatan ini?')) deleteAssignment.mutate(a.id) }}><Trash2 className="h-4 w-4"/></Button></div></div>)}</div>

                  <div className="border-t border-[var(--border-card)] pt-4">
                    <p className="mb-3 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Kontrak Kerja</p>
                    <div className="grid grid-cols-12 gap-3">
                      <div className="col-span-12 md:col-span-6 xl:col-span-3"><Field label="Tipe Kerja"><SelectInput value={contract.employment_type_id} onChange={(e) => setContract({ ...contract, employment_type_id: e.target.value })}><option value="">Pilih</option>{(empTypes.data ?? []).map((t) => <option key={t.id} value={String(t.id)}>{t.name}</option>)}</SelectInput></Field></div>
                      <div className="col-span-12 md:col-span-6 xl:col-span-3"><Field label="No. Kontrak"><TextInput value={contract.contract_number} onChange={(e) => setContract({ ...contract, contract_number: e.target.value })} /></Field></div>
                      <div className="col-span-12 md:col-span-6 xl:col-span-2"><Field label="Mulai"><TextInput type="date" value={contract.start_date} onChange={(e) => setContract({ ...contract, start_date: e.target.value })} /></Field></div>
                      <div className="col-span-12 md:col-span-6 xl:col-span-2"><Field label="Berakhir"><TextInput type="date" value={contract.end_date} onChange={(e) => setContract({ ...contract, end_date: e.target.value })} /></Field></div>
                      <div className="col-span-12 xl:col-span-2 flex items-end"><Button variant="primary" disabled={addContract.isPending} onClick={() => { if (!contract.employment_type_id) { setErr('Tipe kerja wajib dipilih.'); return; } addContract.mutate() }}>{editingContract?'Update':'Simpan'} Kontrak</Button></div>
                    </div>
                    <div className="mt-3 space-y-2">{(profile.data?.contracts ?? []).map((c) => <div key={c.id} className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-semibold text-[var(--text-primary)]">{c.employment_type_name}</span> <span className="font-mono text-[var(--text-secondary)]">{c.contract_number || '-'}</span> <span className="text-[var(--text-secondary)]">({c.start_date} s/d {c.end_date || 'sekarang'})</span></div><div className="flex items-center gap-2"><Badge tone={c.status === 'ACTIVE' ? 'success' : c.status === 'DRAFT' ? 'warning' : 'neutral'}>{c.status}</Badge><Button variant="ghost" onClick={()=>{setEditingContract(c.id); setContract({employment_type_id:String(c.employment_type_id), contract_number:c.contract_number||'', start_date:c.start_date, end_date:c.end_date||'', status:c.status})}}>Edit</Button><Button variant="ghost" onClick={()=>{ if(confirm('Hapus kontrak ini?')) deleteContract.mutate(c.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>)}</div>
                  </div>
                </div>
              )}
            </SectionCard>
          )}

          {tab === 'compensation' && (
            <SectionCard title="Kompensasi, Tunjangan & Kinerja" description="Gaji pokok, tunjangan, appraisal, dan tindakan disipliner (CRUD).">
              {!selectedId ? <p className="text-sm text-[var(--text-secondary)]">Pilih karyawan terlebih dahulu.</p> : (
                <div className="space-y-5">
                  <div className="grid grid-cols-12 gap-3">
                    <div className="col-span-12 md:col-span-4"><Field label="Grade Gaji"><SelectInput value={salary.salary_grade_id} onChange={(e) => setSalary({ ...salary, salary_grade_id: e.target.value })}><option value="">(Opsional)</option>{(grades.data ?? []).map((g) => <option key={g.id} value={String(g.id)}>{g.code} ({g.min_salary} - {g.max_salary})</option>)}</SelectInput></Field></div>
                    <div className="col-span-12 md:col-span-4"><Field label="Gaji Pokok (IDR)" required><TextInput type="number" value={salary.basic_salary} onChange={(e) => setSalary({ ...salary, basic_salary: e.target.value })} placeholder="0.00" /></Field></div>
                    <div className="col-span-12 md:col-span-4"><Field label="Efektif Dari"><TextInput type="date" value={salary.effective_from} onChange={(e) => setSalary({ ...salary, effective_from: e.target.value })} /></Field></div>
                    <div className="col-span-12 flex gap-2"><Button variant="primary" disabled={addSalary.isPending} onClick={() => { if (!salary.basic_salary) { setErr('Gaji pokok wajib diisi.'); return; } addSalary.mutate() }}>{editingSalary?'Update Gaji':'Simpan Gaji'}</Button>{editingSalary && <Button variant="secondary" onClick={()=>{setEditingSalary(null); setSalary({salary_grade_id:'',basic_salary:'',effective_from:new Date().toISOString().slice(0,10)})}}>Batal</Button>}</div>
                  </div>
                  <div className="space-y-2">{(profile.data?.salaries ?? []).map((s) => (<div key={s.id} className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-mono font-semibold text-[var(--text-primary)]">Rp {s.basic_salary}</span> <span className="text-[var(--text-secondary)]">sejak {s.effective_from}</span></div><div className="flex items-center gap-2"><Badge tone={s.is_active ? 'success' : 'neutral'}>{s.is_active ? 'Aktif' : 'Riwayat'}</Badge><Button variant="ghost" onClick={()=>{setEditingSalary(s.id); setSalary({salary_grade_id:s.salary_grade_id?String(s.salary_grade_id):'', basic_salary:String(s.basic_salary), effective_from:s.effective_from})}}>Edit</Button><Button variant="ghost" onClick={()=>{if(confirm('Hapus data gaji ini?')) deleteSalary.mutate(s.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>))}{(profile.data?.salaries ?? []).length === 0 && <p className="text-sm text-[var(--text-secondary)]">Belum ada data gaji.</p>}</div>

                  <div className="border-t border-[var(--border-card)] pt-4 space-y-3">
                    <p className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Tunjangan</p>
                    <div className="grid grid-cols-12 gap-3">
                      <div className="col-span-12 md:col-span-4"><Field label="Tipe Tunjangan"><SelectInput value={allowance.allowance_type_id} onChange={(e)=>setAllowance({...allowance,allowance_type_id:e.target.value})}><option value="">Pilih</option>{(allowanceTypes.data ?? []).map((t:any)=><option key={t.id} value={String(t.id)}>{t.name}</option>)}</SelectInput></Field></div>
                      <div className="col-span-12 md:col-span-4"><Field label="Nominal"><TextInput type="number" value={allowance.amount} onChange={(e)=>setAllowance({...allowance,amount:e.target.value})} /></Field></div>
                      <div className="col-span-12 md:col-span-4"><Field label="Efektif Dari"><TextInput type="date" value={allowance.effective_from} onChange={(e)=>setAllowance({...allowance,effective_from:e.target.value})} /></Field></div>
                      <div className="col-span-12 flex gap-2"><Button variant="primary" disabled={addAllowance.isPending} onClick={()=>{ if(!allowance.allowance_type_id||!allowance.amount){setErr('Tipe dan nominal tunjangan wajib diisi.'); return;} addAllowance.mutate()}}>{editingAllowance?'Update Tunjangan':'Tambah Tunjangan'}</Button>{editingAllowance && <Button variant="secondary" onClick={()=>{setEditingAllowance(null); setAllowance({allowance_type_id:'',amount:'',effective_from:new Date().toISOString().slice(0,10)})}}>Batal</Button>}</div>
                    </div>
                    <div className="space-y-2">{(profile.data?.allowances ?? []).map((a) => (<div key={a.id} className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-semibold">{a.allowance_type_name || String(a.allowance_type_id)}</span> <span className="font-mono">Rp {a.amount}</span> <span className="text-[var(--text-secondary)]">({a.effective_from})</span></div><div className="flex gap-2"><Button variant="ghost" onClick={()=>{setEditingAllowance(a.id); setAllowance({allowance_type_id:String(a.allowance_type_id), amount:String(a.amount), effective_from:a.effective_from})}}>Edit</Button><Button variant="ghost" onClick={()=>{if(confirm('Hapus tunjangan ini?')) deleteAllowance.mutate(a.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>))}{(profile.data?.allowances ?? []).length===0 && <p className="text-sm text-[var(--text-secondary)]">Belum ada tunjangan.</p>}</div>
                  </div>

                  <div className="border-t border-[var(--border-card)] pt-4 space-y-3">
                    <p className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Riwayat Appraisal</p>
                    <div className="grid grid-cols-12 gap-2">
                      <div className="col-span-6 md:col-span-3"><Field label="Periode"><TextInput value={appraisal.appraisal_period} onChange={(e)=>setAppraisal({...appraisal,appraisal_period:e.target.value})} placeholder="2026-H1" /></Field></div>
                      <div className="col-span-6 md:col-span-2"><Field label="Skor"><TextInput type="number" value={appraisal.score} onChange={(e)=>setAppraisal({...appraisal,score:e.target.value})} /></Field></div>
                      <div className="col-span-6 md:col-span-3"><Field label="Rating"><TextInput value={appraisal.rating} onChange={(e)=>setAppraisal({...appraisal,rating:e.target.value})} /></Field></div>
                      <div className="col-span-6 md:col-span-4"><Field label="Catatan"><TextInput value={appraisal.notes} onChange={(e)=>setAppraisal({...appraisal,notes:e.target.value})} /></Field></div>
                      <div className="col-span-12 flex gap-2"><Button variant="secondary" disabled={saveAppraisal.isPending} onClick={()=>{ if(!appraisal.appraisal_period||!appraisal.score){setErr('Periode dan skor appraisal wajib diisi.'); return;} saveAppraisal.mutate() }}>{editingAppraisal?'Update':'Tambah'} Appraisal</Button>{editingAppraisal && <Button variant="ghost" onClick={()=>{setEditingAppraisal(null); setAppraisal({appraisal_period:'',score:'',rating:'',notes:''})}}>Batal</Button>}</div>
                    </div>
                    <div className="space-y-2">{(profile.data?.appraisals ?? []).map((a) => <div key={a.id} className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-semibold">{a.appraisal_period}</span> — {a.rating || '-'} ({a.score ?? '-'}) <span className="text-[var(--text-secondary)]">oleh {a.reviewer_name || '-'}</span></div><div className="flex gap-2"><Button variant="ghost" onClick={()=>{setEditingAppraisal(a.id); setAppraisal({appraisal_period:a.appraisal_period, score:String(a.score ?? ''), rating:a.rating||'', notes:a.notes||''})}}>Edit</Button><Button variant="ghost" onClick={()=>{if(confirm('Hapus appraisal?')) deleteAppraisal.mutate(a.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>)}{(profile.data?.appraisals ?? []).length === 0 && <p className="text-sm text-[var(--text-secondary)]">Belum ada appraisal.</p>}</div>
                  </div>
                  <div className="border-t border-[var(--border-card)] pt-4 space-y-3">
                    <p className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Tindakan Disipliner</p>
                    <div className="grid grid-cols-12 gap-2">
                      <div className="col-span-6 md:col-span-2"><Field label="Jenis"><SelectInput value={disc.action_type} onChange={(e)=>setDisc({...disc,action_type:e.target.value})}><option value="SP1">SP1</option><option value="SP2">SP2</option><option value="SP3">SP3</option><option value="WARNING">WARNING</option></SelectInput></Field></div>
                      <div className="col-span-6 md:col-span-3"><Field label="Tanggal"><TextInput type="date" value={disc.action_date} onChange={(e)=>setDisc({...disc,action_date:e.target.value})} /></Field></div>
                      <div className="col-span-12 md:col-span-7"><Field label="Alasan"><TextInput value={disc.reason} onChange={(e)=>setDisc({...disc,reason:e.target.value})} /></Field></div>
                      <div className="col-span-12 flex gap-2"><Button variant="secondary" disabled={saveDisc.isPending} onClick={()=>{ if(!disc.reason||!disc.action_date){setErr('Alasan dan tanggal tindakan wajib diisi.'); return;} saveDisc.mutate() }}>{editingDisc?'Update':'Tambah'} Tindakan</Button>{editingDisc && <Button variant="ghost" onClick={()=>{setEditingDisc(null); setDisc({action_type:'SP1',reason:'',action_date:new Date().toISOString().slice(0,10),document_url:''})}}>Batal</Button>}</div>
                    </div>
                    <div className="space-y-2">{(profile.data?.disciplinary_actions ?? []).map((d) => <div key={d.id} className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-semibold">{d.action_type}</span> — {d.reason} <span className="text-[var(--text-secondary)]">({d.action_date})</span></div><div className="flex gap-2"><Button variant="ghost" onClick={()=>{setEditingDisc(d.id); setDisc({action_type:d.action_type, reason:d.reason, action_date:d.action_date, document_url:d.document_url||''})}}>Edit</Button><Button variant="ghost" onClick={()=>{if(confirm('Hapus tindakan disipliner?')) deleteDisc.mutate(d.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>)}{(profile.data?.disciplinary_actions ?? []).length === 0 && <p className="text-sm text-[var(--text-secondary)]">Belum ada tindakan disipliner.</p>}</div>
                  </div>
                </div>
              )}
            </SectionCard>
          )}

          {tab === 'medical' && (
            <SectionCard title="Medis, Jadwal Praktisi & Riwayat Profesional" description="STR/SIP, jadwal mingguan Sen–Min (auto hitung hari kerja), pengalaman, pendidikan, sertifikasi.">
              {!selectedId ? <p className="text-sm text-[var(--text-secondary)]">Pilih karyawan terlebih dahulu.</p> : (
                <div className="space-y-5">
                  <div className="grid grid-cols-12 gap-3">
                    <div className="col-span-12 md:col-span-3"><Field label="Tipe Praktisi"><SelectInput value={med.practitioner_type} onChange={(e)=>setMed({...med,practitioner_type:e.target.value})}><option value="DOCTOR">DOCTOR</option><option value="NURSE">NURSE</option><option value="MIDWIFE">MIDWIFE</option><option value="PHARMACIST">PHARMACIST</option><option value="THERAPIST">THERAPIST</option></SelectInput></Field></div>
                    <div className="col-span-12 md:col-span-3"><Field label="No. STR"><TextInput value={med.str_number} onChange={(e)=>setMed({...med,str_number:e.target.value})} /></Field></div>
                    <div className="col-span-12 md:col-span-3"><Field label="Masa Berlaku STR"><TextInput type="date" value={med.str_expiry_date} onChange={(e)=>setMed({...med,str_expiry_date:e.target.value})} /></Field></div>
                    <div className="col-span-12 md:col-span-3"><Field label="No. SIP"><TextInput value={med.sip_number} onChange={(e)=>setMed({...med,sip_number:e.target.value})} /></Field></div>
                    <div className="col-span-12 md:col-span-3"><Field label="Masa Berlaku SIP"><TextInput type="date" value={med.sip_expiry_date} onChange={(e)=>setMed({...med,sip_expiry_date:e.target.value})} /></Field></div>
                    <div className="col-span-12 flex gap-2"><Button variant="primary" disabled={saveMedical.isPending} onClick={()=>{ if(!med.str_number||!med.str_expiry_date){setErr('STR number dan masa berlaku STR wajib diisi.'); return;} saveMedical.mutate()}}>Simpan Data Medis</Button></div>
                  </div>

                  <div className="border-t border-[var(--border-card)] pt-4 space-y-3">
                    <p className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Jadwal Kerja Mingguan (Semua Karyawan)</p>
                    <div className="grid grid-cols-12 gap-3">
                      <div className="col-span-12 md:col-span-3"><Field label="Cabang"><SelectInput value={sched.outlet_id} onChange={(e)=>setSched({...sched,outlet_id:e.target.value})}><option value="">Pilih</option>{(outlets.data ?? []).map((o)=><option key={String(o.id)} value={String(o.id)}>{o.name}</option>)}</SelectInput></Field></div>
                      <div className="col-span-12 md:col-span-3"><Field label="Hari Kerja/Minggu (auto)"><TextInput value={String(sched.work_days.length)} readOnly /></Field></div>
                      <div className="col-span-12 md:col-span-3"><Field label="Efektif Dari"><TextInput type="date" value={sched.effective_from} onChange={(e)=>setSched({...sched,effective_from:e.target.value})} /></Field></div>
                      <div className="col-span-12"><div className="flex flex-wrap gap-2">{[['Sen',1],['Sel',2],['Rab',3],['Kam',4],['Jum',5],['Sab',6],['Min',0]].map(([label,val])=>{ const n=Number(val); const active=sched.work_days.includes(n); return <button key={String(val)} type="button" onClick={()=>{ const next=active? sched.work_days.filter(x=>x!==n): [...sched.work_days,n].sort((a,b)=>a-b); setSched({...sched, work_days: next, work_days_per_week: String(next.length||1)}) }} className={`rounded-lg border px-3 py-1.5 text-xs font-semibold ${active?'border-[var(--primary)] bg-[var(--primary-soft-bg)] text-[var(--primary)]':'border-[var(--border-card)] text-[var(--text-secondary)]'}`}>{label}</button> })}</div></div>
                      <div className="col-span-12"><Button variant="primary" disabled={saveEmpSched.isPending} onClick={()=>{ if(!sched.outlet_id||sched.work_days.length===0){setErr('Cabang dan minimal 1 hari kerja wajib diisi.'); return;} saveEmpSched.mutate()}}>Simpan Jadwal Mingguan</Button></div>
                    </div>
                    <div className="flex gap-2"><Button variant="secondary" disabled={savePractSched.isPending} onClick={()=>{ if(!sched.outlet_id){setErr('Pilih cabang dulu.'); return;} savePractSched.mutate() }}>Simpan Slot Praktisi</Button></div>
                    <div className="space-y-2">{(profile.data?.employee_schedule_configs ?? []).map((sc)=> <div key={sc.id} className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-semibold">{sc.outlet_name}</span> <span className="text-[var(--text-secondary)]">• {sc.work_days_per_week} hari/minggu ({(sc.work_days||[]).join(',')}) • {sc.effective_from}</span></div><div className="flex items-center gap-2"><Badge tone={sc.is_active?'success':'neutral'}>{sc.is_active?'Aktif':'Nonaktif'}</Badge><Button variant="ghost" onClick={()=>{ if(confirm('Hapus jadwal mingguan ini?')) deleteEmpSched.mutate(sc.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>)}{(profile.data?.employee_schedule_configs ?? []).length===0 && <p className="text-sm text-[var(--text-secondary)]">Belum ada jadwal mingguan.</p>}</div>
                  </div>

                  <div className="border-t border-[var(--border-card)] pt-4 space-y-3">
                    <p className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Pengalaman Kerja (Timeline)</p>
                    <div className="grid grid-cols-12 gap-3">
                      <div className="col-span-12 md:col-span-4"><Field label="Perusahaan"><TextInput value={wx.company_name} onChange={(e)=>setWx({...wx,company_name:e.target.value})} /></Field></div>
                      <div className="col-span-12 md:col-span-4"><Field label="Jabatan"><TextInput value={wx.position_title} onChange={(e)=>setWx({...wx,position_title:e.target.value})} /></Field></div>
                      <div className="col-span-12 md:col-span-2"><Field label="Mulai"><TextInput type="date" value={wx.start_date} onChange={(e)=>setWx({...wx,start_date:e.target.value})} /></Field></div>
                      <div className="col-span-12 md:col-span-2"><Field label="Selesai"><TextInput type="date" value={wx.end_date} onChange={(e)=>setWx({...wx,end_date:e.target.value})} /></Field></div>
                      <div className="col-span-12 flex gap-2"><Button variant="primary" disabled={saveWx.isPending} onClick={()=>{ if(!wx.company_name||!wx.position_title||!wx.start_date){setErr('Perusahaan, jabatan, dan tanggal mulai wajib diisi.'); return;} if(wx.end_date && wx.end_date < wx.start_date){setErr('Tanggal selesai tidak boleh sebelum tanggal mulai.'); return;} saveWx.mutate()}}>{editingWx ? 'Update Pengalaman' : 'Tambah Pengalaman'}</Button>{editingWx && <Button variant="secondary" onClick={()=>{setEditingWx(null); setWx({company_name:'',position_title:'',start_date:'',end_date:'',is_current:false,notes:''})}}>Batal</Button>}</div>
                    </div>
                    <div className="space-y-2">{(profile.data?.work_experiences ?? []).map((w:any)=> <div key={w.id} className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-semibold">{w.position_title}</span> — {w.company_name} <span className="text-[var(--text-secondary)]">({w.start_date} s/d {w.end_date || 'sekarang'})</span></div><div className="flex gap-2"><Button variant="ghost" onClick={()=>{setEditingWx(w.id); setWx({company_name:w.company_name||'', position_title:w.position_title||'', start_date:w.start_date||'', end_date:w.end_date||'', is_current:!!w.is_current, notes:w.notes||''})}}>Edit</Button><Button variant="ghost" onClick={()=>{ if(confirm('Hapus pengalaman kerja ini?')) deleteWx.mutate(w.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>)}{(profile.data?.work_experiences ?? []).length===0 && <p className="text-sm text-[var(--text-secondary)]">Belum ada pengalaman kerja.</p>}</div>
                  </div>

                  <div className="border-t border-[var(--border-card)] pt-4 grid grid-cols-12 gap-4">
                    <div className="col-span-12 xl:col-span-6 space-y-3">
                      <p className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Pendidikan</p>
                      <div className="grid grid-cols-12 gap-2">
                        <div className="col-span-12 md:col-span-6"><Field label="Institusi"><TextInput value={edu.institution_name} onChange={(e)=>setEdu({...edu,institution_name:e.target.value})} /></Field></div>
                        <div className="col-span-6 md:col-span-3"><Field label="Gelar"><TextInput value={edu.degree} onChange={(e)=>setEdu({...edu,degree:e.target.value})} /></Field></div>
                        <div className="col-span-6 md:col-span-3"><Field label="Jurusan"><TextInput value={edu.major} onChange={(e)=>setEdu({...edu,major:e.target.value})} /></Field></div>
                        <div className="col-span-6 md:col-span-3"><Field label="Tahun Mulai"><TextInput type="number" value={edu.start_year} onChange={(e)=>setEdu({...edu,start_year:e.target.value})} /></Field></div>
                        <div className="col-span-6 md:col-span-3"><Field label="Tahun Selesai"><TextInput type="number" value={edu.end_year} onChange={(e)=>setEdu({...edu,end_year:e.target.value})} /></Field></div>
                        <div className="col-span-12 flex gap-2"><Button variant="secondary" disabled={saveEdu.isPending} onClick={()=>{ if(!edu.institution_name){setErr('Nama institusi wajib diisi.'); return;} if(edu.start_year&&edu.end_year&&Number(edu.end_year)<Number(edu.start_year)){setErr('Tahun selesai tidak boleh sebelum tahun mulai.'); return;} saveEdu.mutate()}}>{editingEdu?'Update Pendidikan':'Tambah Pendidikan'}</Button>{editingEdu && <Button variant="ghost" onClick={()=>{setEditingEdu(null); setEdu({institution_name:'',degree:'',major:'',start_year:'',end_year:'',is_graduated:true})}}>Batal</Button>}</div>
                      </div>
                      <div className="space-y-2">{(profile.data?.educations ?? []).map((ed:any)=> <div key={ed.id} className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-semibold">{ed.institution_name}</span> — {ed.degree || '-'} {ed.major || ''} <span className="text-[var(--text-secondary)]">{ed.start_year||''}{ed.end_year?`-${ed.end_year}`:''}</span></div><div className="flex gap-2"><Button variant="ghost" onClick={()=>{setEditingEdu(ed.id); setEdu({institution_name:ed.institution_name||'', degree:ed.degree||'', major:ed.major||'', start_year:ed.start_year!=null?String(ed.start_year):'', end_year:ed.end_year!=null?String(ed.end_year):'', is_graduated:!!ed.is_graduated})}}>Edit</Button><Button variant="ghost" onClick={()=>{ if(confirm('Hapus pendidikan ini?')) deleteEdu.mutate(ed.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>)}{(profile.data?.educations ?? []).length===0 && <p className="text-sm text-[var(--text-secondary)]">Belum ada pendidikan.</p>}</div>
                    </div>
                    <div className="col-span-12 xl:col-span-6 space-y-3">
                      <p className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Sertifikasi</p>
                      <div className="grid grid-cols-12 gap-2">
                        <div className="col-span-12 md:col-span-6"><Field label="Nama Sertifikat"><TextInput value={cert.certificate_name} onChange={(e)=>setCert({...cert,certificate_name:e.target.value})} /></Field></div>
                        <div className="col-span-6 md:col-span-3"><Field label="Penerbit"><TextInput value={cert.issuer} onChange={(e)=>setCert({...cert,issuer:e.target.value})} /></Field></div>
                        <div className="col-span-6 md:col-span-3"><Field label="Nomor"><TextInput value={cert.certificate_number} onChange={(e)=>setCert({...cert,certificate_number:e.target.value})} /></Field></div>
                        <div className="col-span-6 md:col-span-3"><Field label="Tanggal Terbit"><TextInput type="date" value={cert.issued_at} onChange={(e)=>setCert({...cert,issued_at:e.target.value})} /></Field></div>
                        <div className="col-span-6 md:col-span-3"><Field label="Tanggal Kedaluwarsa"><TextInput type="date" value={cert.expiry_date} onChange={(e)=>setCert({...cert,expiry_date:e.target.value})} /></Field></div>
                        <div className="col-span-12 flex gap-2"><Button variant="secondary" disabled={saveCert.isPending} onClick={()=>{ if(!cert.certificate_name){setErr('Nama sertifikat wajib diisi.'); return;} if(cert.issued_at&&cert.expiry_date&&cert.expiry_date<cert.issued_at){setErr('Tanggal kedaluwarsa tidak boleh sebelum tanggal terbit.'); return;} saveCert.mutate()}}>{editingCert?'Update Sertifikasi':'Tambah Sertifikasi'}</Button>{editingCert && <Button variant="ghost" onClick={()=>{setEditingCert(null); setCert({certificate_name:'',issuer:'',certificate_number:'',issued_at:'',expiry_date:''})}}>Batal</Button>}</div>
                      </div>
                      <div className="space-y-2">{(profile.data?.certifications ?? []).map((c:any)=> <div key={c.id} className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-semibold">{c.certificate_name}</span> — {c.issuer || '-'} <span className="text-[var(--text-secondary)]">({c.certificate_number || '-'}) {c.issued_at||''}{c.expiry_date?` s/d ${c.expiry_date}`:''}</span></div><div className="flex gap-2"><Button variant="ghost" onClick={()=>{setEditingCert(c.id); setCert({certificate_name:c.certificate_name||'', issuer:c.issuer||'', certificate_number:c.certificate_number||'', issued_at:c.issued_at||'', expiry_date:c.expiry_date||''})}}>Edit</Button><Button variant="ghost" onClick={()=>{ if(confirm('Hapus sertifikasi ini?')) deleteCert.mutate(c.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>)}{(profile.data?.certifications ?? []).length===0 && <p className="text-sm text-[var(--text-secondary)]">Belum ada sertifikasi.</p>}</div>
                    </div>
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
                    <Field label="Alasan Terminasi"><SelectInput value={term.termination_reason_id} onChange={(e) => setTerm({ ...term, termination_reason_id: e.target.value })}><option value="">Pilih alasan</option>{(termReasons.data ?? []).map((r) => <option key={r.id} value={String(r.id)}>{r.name} ({r.reason_category})</option>)}</SelectInput></Field>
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
                  <div className="flex justify-end gap-2"><PermissionGuard permission="hr:employee:offboard"><Button variant="secondary" disabled={deleteTermination.isPending} onClick={() => { if(confirm('Hapus data terminasi?')) deleteTermination.mutate() }}>Hapus Terminasi</Button><Button variant="danger" disabled={saveTermination.isPending} onClick={() => { if (!term.termination_reason_id || !term.termination_date || !term.last_working_date) { setErr('Alasan, tanggal terminasi, dan last working date wajib diisi.'); return; } saveTermination.mutate() }}>Simpan Offboarding</Button></PermissionGuard></div>
                  {profile.data?.termination && <Alert tone="warning">Status terminasi saat ini: {profile.data.termination.exit_clearance_status} (tanggal {profile.data.termination.termination_date}, alasan: {profile.data.termination.reason_name || '-'})</Alert>}
                </div>
              )}
            </SectionCard>
          )}

          {tab === 'audit' && (
            <SectionCard title="Riwayat Perubahan Data" description="Catatan perubahan data karyawan yang mudah dibaca. Data sensitif (NIK/NPWP/rekening) disamarkan otomatis.">
              {!selectedId ? <p className="text-sm text-[var(--text-secondary)]">Pilih karyawan terlebih dahulu.</p> : audit.isLoading ? <LoadingBlock label="Memuat riwayat perubahan..." /> : (() => {
                const logs = (((audit.data as any)?.data ?? []) as any[])
                const actionLabel: Record<string,string> = { CREATED:'Ditambahkan', UPDATED:'Diperbarui', DELETED:'Dihapus', ACTIVATED:'Diaktifkan', DEACTIVATED:'Dinonaktifkan', TERMINATED:'Terminasi', UPSERTED:'Disimpan' }
                const actionTone = (a:string) => a==='DELETED' ? 'danger' : a==='CREATED' ? 'success' : a==='DEACTIVATED' ? 'warning' : a==='ACTIVATED' ? 'success' : a==='TERMINATED' ? 'danger' : 'info'
                const entityLabel: Record<string,string> = { EMPLOYEE:'Data Karyawan', EMPLOYEE_PERSONAL_DETAIL:'Data Pribadi (PII)', EMPLOYEE_ADDRESS:'Alamat', EMPLOYEE_FAMILY:'Data Keluarga', EMPLOYEE_ASSIGNMENT:'Penempatan', EMPLOYEE_CONTRACT:'Kontrak', EMPLOYEE_SALARY:'Gaji Pokok', EMPLOYEE_ALLOWANCE:'Tunjangan', EMPLOYEE_MEDICAL_DETAIL:'Data Medis (STR/SIP)', EMPLOYEE_CERTIFICATION:'Sertifikasi', EMPLOYEE_EDUCATION:'Pendidikan', EMPLOYEE_WORK_EXPERIENCE:'Pengalaman Kerja', EMPLOYEE_SCHEDULE_CONFIG:'Jadwal Kerja', PRACTITIONER_SCHEDULE_CONFIG:'Jadwal Praktisi', PERFORMANCE_APPRAISAL:'Appraisal', DISCIPLINARY_ACTION:'Tindakan Disipliner', EMPLOYEE_TERMINATION:'Terminasi', EMPLOYEE_PHOTO:'Foto Karyawan', JOB_POSITION:'Posisi', JOB_LEVEL:'Level Jabatan', EMPLOYMENT_TYPE:'Tipe Kerja', SALARY_GRADE:'Grade Gaji', ALLOWANCE_TYPE:'Tipe Tunjangan', COMMISSION_RULE:'Aturan Komisi', TERMINATION_REASON:'Alasan Terminasi' }
                const fieldLabel: Record<string,string> = { full_name:'Nama Lengkap', nickname:'Nama Panggilan', legal_name:'Nama Legal', email:'Email', phone_number:'No. HP', birth_date:'Tanggal Lahir', gender:'Jenis Kelamin', marital_status:'Status Pernikahan', employment_status:'Status Kerja', joined_at:'Tanggal Bergabung', resigned_at:'Tanggal Resign', employee_number:'NIK Karyawan', company_id:'Perusahaan', home_outlet_id:'Cabang Homebase', is_active:'Status Aktif', photo_url:'Foto Avatar', image_url_person:'Foto Identitas', nik:'NIK (KTP)', npwp:'NPWP', bpjs_kesehatan_no:'BPJS Kesehatan', bpjs_ketenagakerjaan_no:'BPJS Ketenagakerjaan', bank_id:'Bank', bank_account_number:'No. Rekening', bank_account_name:'Nama Pemilik Rekening', emergency_contact_name:'Kontak Darurat', emergency_contact_phone:'Telepon Darurat', relation:'Hubungan', birth_date_:'Tanggal Lahir', is_tax_dependent:'Tanggungan PTKP', is_emergency_contact:'Kontak Darurat', phone:'No. Telepon', address:'Alamat', address_type:'Tipe Alamat', postal_code:'Kode Pos', is_primary:'Utama', outlet_id:'Cabang', position_id:'Posisi', job_level_id:'Level', effective_from:'Berlaku Dari', effective_to:'Berlaku Sampai', employment_type_id:'Tipe Kerja', contract_number:'No. Kontrak', start_date:'Tanggal Mulai', end_date:'Tanggal Selesai', status:'Status', basic_salary:'Gaji Pokok', salary_grade_id:'Grade Gaji', allowance_type_id:'Jenis Tunjangan', amount:'Nominal', certificate_name:'Nama Sertifikat', issuer:'Penerbit', certificate_number:'Nomor Sertifikat', issued_at:'Tanggal Terbit', expiry_date:'Tanggal Kedaluwarsa', institution_name:'Institusi', degree:'Gelar', major:'Jurusan', start_year:'Tahun Mulai', end_year:'Tahun Selesai', company_name:'Perusahaan', position:'Jabatan', position_title:'Jabatan', description:'Catatan', notes:'Catatan', termination_reason_id:'Alasan Terminasi', termination_date:'Tanggal Terminasi', last_working_date:'Hari Kerja Terakhir', severance_amount:'Pesangon', exit_clearance_status:'Status Clearance', str_number:'Nomor STR', str_expiry_date:'Masa Berlaku STR', sip_number:'Nomor SIP', sip_expiry_date:'Masa Berlaku SIP', code:'Kode', name:'Nama', job_category:'Kategori', level_order:'Urutan', is_contract_based:'Berbasis Kontrak', allowance_category:'Kategori Tunjangan', is_taxable:'Kena Pajak', reason_category:'Kategori Alasan', work_days_per_week:'Hari Kerja/Minggu', work_days:'Hari Kerja' }
                const hideKeys = new Set(['id','employee_id','created_at','updated_at','old_uuid'])
                const fmtVal = (k:string, v:any) => {
                  if (v === null || v === undefined || v === '') return '-'
                  if (typeof v === 'boolean') return v ? 'Ya' : 'Tidak'
                  if (Array.isArray(v)) return v.length ? v.join(', ') : '-'
                  if (typeof v === 'object') return JSON.stringify(v)
                  const key = k.toLowerCase()
                  if (key.includes('salary') || key === 'amount' || key === 'severance_amount' || key === 'basic_salary' || key === 'min_salary' || key === 'max_salary') {
                    const n = Number(v); if (!Number.isNaN(n) && String(v).trim() !== '') return 'Rp ' + n.toLocaleString('id-ID')
                  }
                  if ((key.includes('date') || key.endsWith('_at') || key === 'issued_at' || key === 'expiry_date') && typeof v === 'string' && /^\d{4}-\d{2}-\d{2}/.test(v)) {
                    const d = new Date(v); if (!Number.isNaN(d.getTime())) return d.toLocaleString('id-ID', { day:'2-digit', month:'short', year:'numeric', hour: v.includes('T')?'2-digit':undefined, minute: v.includes('T')?'2-digit':undefined, timeZoneName: v.includes('T')?'short':undefined })
                  }
                  return String(v)
                }
                const relTime = (iso:string) => { const d=new Date(iso); const diff=Math.floor((Date.now()-d.getTime())/1000); if(diff<60) return 'baru saja'; if(diff<3600) return `${Math.floor(diff/60)} menit lalu`; if(diff<86400) return `${Math.floor(diff/3600)} jam lalu`; if(diff<604800) return `${Math.floor(diff/86400)} hari lalu`; return d.toLocaleDateString('id-ID', {day:'2-digit', month:'short', year:'numeric'}) }
                const pickName = (obj:any) => obj?.full_name || obj?.name || obj?.certificate_name || obj?.institution_name || obj?.company_name || obj?.contract_number || obj?.code || obj?.employee_number || null
                const summary = (l:any) => { const n = pickName(l.new_values) || pickName(l.old_values); const ent = entityLabel[l.entity_type] || l.entity_type; return n ? `${ent}: ${n}` : ent }
                const rowsFor = (obj:any) => Object.entries(obj || {}).filter(([k]) => !hideKeys.has(k))
                const filtered = logs.filter((l:any)=> (auditAction ? l.action===auditAction : true) && (auditCategory ? (l.entity_type||'').includes(auditCategory) : true))
                return (
                  <div className="space-y-3">
                    <div className="flex flex-wrap gap-2">
                      <SelectInput value={auditAction} onChange={(e)=>setAuditAction(e.target.value)} className="max-w-[180px]"><option value="">Semua aksi</option>{['CREATED','UPDATED','DELETED','ACTIVATED','DEACTIVATED','TERMINATED'].map(a=><option key={a} value={a}>{actionLabel[a]||a}</option>)}</SelectInput>
                      <SelectInput value={auditCategory} onChange={(e)=>setAuditCategory(e.target.value)} className="max-w-[220px]"><option value="">Semua kategori</option><option value="EMPLOYEE">Karyawan</option><option value="FAMILY">Keluarga</option><option value="ADDRESS">Alamat</option><option value="SALARY">Gaji</option><option value="ALLOWANCE">Tunjangan</option><option value="CONTRACT">Kontrak</option><option value="CERTIFICATION">Sertifikasi</option><option value="EDUCATION">Pendidikan</option><option value="WORK_EXPERIENCE">Pengalaman Kerja</option><option value="MEDICAL">Medis</option></SelectInput>
                    </div>
                    {filtered.length === 0 && <EmptyState icon={History} title="Belum ada riwayat" description="Perubahan data karyawan akan muncul di sini." />}
                    {filtered.map((l:any) => {
                      const changed = Array.isArray(l.changed_fields) ? l.changed_fields.filter((k:string)=>!hideKeys.has(k)) : []
                      const oldV = l.old_values || {}
                      const newV = l.new_values || {}
                      return (
                        <div key={String(l.id)} className={`rounded-xl border px-4 py-3 text-sm ${l.action==='DELETED' ? 'border-red-200 bg-red-50/30' : 'border-[var(--border-card)]'}`}>
                          <div className="flex flex-wrap items-start justify-between gap-2">
                            <div className="space-y-1">
                              <div className="flex flex-wrap items-center gap-2"><Badge tone={actionTone(l.action) as any}>{actionLabel[l.action] || l.action}</Badge><span className="font-semibold text-[var(--text-primary)]">{summary(l)}</span></div>
                              <p className="text-xs text-[var(--text-secondary)]">Oleh: {l.actor_name || (l.actor_user_id ? `Pengguna` : 'Sistem')}{l.actor_user_id ? <span className="ml-1 opacity-60" title={String(l.actor_user_id)}>• ID singkat: {String(l.actor_user_id).slice(0,8)}</span> : null}</p>
                            </div>
                            <div className="text-right text-xs text-[var(--text-secondary)]"><div>{new Date(l.created_at).toLocaleString('id-ID', { day:'2-digit', month:'short', year:'numeric', hour:'2-digit', minute:'2-digit', timeZoneName:'short' })}</div><div>{relTime(l.created_at)}</div></div>
                          </div>

                          {l.action === 'UPDATED' && changed.length > 0 && (
                            <div className="mt-3 overflow-x-auto">
                              <table className="w-full text-xs"><thead><tr className="text-left text-[var(--text-secondary)]"><th className="py-1 pr-2">Field</th><th className="py-1 pr-2">Sebelum</th><th className="py-1">Sesudah</th></tr></thead><tbody>
                                {changed.map((k:string)=>(<tr key={k} className="border-t border-[var(--border-card)] align-top"><td className="py-1.5 pr-2 font-medium text-[var(--text-primary)]">{fieldLabel[k]||k}</td><td className="py-1.5 pr-2 text-[var(--text-secondary)] break-words">{fmtVal(k, oldV?.[k])}</td><td className="py-1.5 text-[var(--text-primary)] break-words">{fmtVal(k, newV?.[k])}</td></tr>))}
                              </tbody></table>
                            </div>
                          )}
                          {l.action === 'UPDATED' && changed.length === 0 && <p className="mt-2 text-xs text-[var(--text-secondary)]">Tidak ada detail field yang berubah.</p>}

                          {l.action === 'CREATED' && (
                            <div className="mt-3 grid gap-2 sm:grid-cols-2">
                              {rowsFor(newV).slice(0,12).map(([k,v])=> (<div key={k} className="rounded-lg bg-[var(--bg-subtle)] px-2 py-1.5 text-xs"><div className="text-[var(--text-secondary)]">{fieldLabel[k]||k}</div><div className="font-medium text-[var(--text-primary)] break-words">{fmtVal(k,v)}</div></div>))}
                            </div>
                          )}

                          {l.action === 'DELETED' && (
                            <div className="mt-3 grid gap-2 sm:grid-cols-2">
                              {rowsFor(oldV).slice(0,10).map(([k,v])=> (<div key={k} className="rounded-lg bg-red-50 px-2 py-1.5 text-xs"><div className="text-[var(--text-secondary)]">{fieldLabel[k]||k}</div><div className="font-medium text-[var(--text-primary)] break-words">{fmtVal(k,v)}</div></div>))}
                            </div>
                          )}

                          {!['CREATED','UPDATED','DELETED'].includes(l.action) && (l.new_values || l.old_values) && (
                            <div className="mt-3 grid gap-2 sm:grid-cols-2">{rowsFor(l.new_values || l.old_values).slice(0,10).map(([k,v])=> (<div key={k} className="rounded-lg bg-[var(--bg-subtle)] px-2 py-1.5 text-xs"><div className="text-[var(--text-secondary)]">{fieldLabel[k]||k}</div><div className="font-medium text-[var(--text-primary)] break-words">{fmtVal(k,v)}</div></div>))}</div>
                          )}

                          {l.reason && <div className="mt-3 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900"><span className="font-semibold">Catatan:</span> {l.reason}</div>}
                        </div>
                      )
                    })}
                  </div>
                )
              })()}
            </SectionCard>
          )}
        </div>
      </div>
    </div>
  )
}
