import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Building2, Save, Trash2 } from 'lucide-react'
import { Alert, Badge, Button, EmptyState, Field, LoadingBlock, PageHeader, SectionCard, SelectInput, TabBar, TextInput, Toggle } from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { hrApi } from '../services/hrApi'

const TABS = [
  { id: 'positions', label: 'Posisi' },
  { id: 'levels', label: 'Level' },
  { id: 'employment-types', label: 'Tipe Kerja' },
  { id: 'salary-grades', label: 'Grade Gaji' },
  { id: 'allowance-types', label: 'Tipe Tunjangan' },
  { id: 'commission-rules', label: 'Aturan Komisi' },
  { id: 'termination-reasons', label: 'Alasan Terminasi' },
]

export function MasterHRPage() {
  const qc = useQueryClient()
  const [tab, setTab] = useState('positions')
  const [err, setErr] = useState<string | null>(null)
  const [ok, setOk] = useState<string | null>(null)
  const [editingId, setEditingId] = useState<number | null>(null)

  const positions = useQuery({ queryKey: ['hr-job-positions'], queryFn: hrApi.listJobPositions, enabled: tab==='positions' })
  const levels = useQuery({ queryKey: ['hr-job-levels'], queryFn: hrApi.listJobLevels, enabled: tab==='levels' })
  const empTypes = useQuery({ queryKey: ['hr-employment-types'], queryFn: hrApi.listEmploymentTypes, enabled: tab==='employment-types' })
  const grades = useQuery({ queryKey: ['hr-salary-grades'], queryFn: hrApi.listSalaryGrades, enabled: tab==='salary-grades' })
  const allowanceTypes = useQuery({ queryKey: ['hr-allowance-types'], queryFn: hrApi.listAllowanceTypes, enabled: tab==='allowance-types' })
  const commRules = useQuery({ queryKey: ['hr-commission-rules'], queryFn: hrApi.listCommissionRules, enabled: tab==='commission-rules' })
  const termReasons = useQuery({ queryKey: ['hr-termination-reasons'], queryFn: hrApi.listTerminationReasons, enabled: tab==='termination-reasons' })

  const [pos, setPos] = useState({ code:'', name:'', job_category:'OPERATIONAL', department_id:'', is_active:true })
  const [lvl, setLvl] = useState({ code:'', name:'', level_order:'1', is_active:true })
  const [etype, setEtype] = useState({ code:'', name:'', is_contract_based:false, default_duration_months:'', is_active:true })
  const [grade, setGrade] = useState({ code:'', position_id:'', job_level_id:'', min_salary:'', max_salary:'', is_active:true })
  const [alw, setAlw] = useState<{ code:string; name:string; allowance_category:'FIXED'|'VARIABLE'|'REIMBURSEMENT'; is_taxable:boolean; is_active:boolean }>({ code:'', name:'', allowance_category:'FIXED', is_taxable:true, is_active:true })
  const [comm, setComm] = useState({ code:'', name:'', role_type:'SALES', position_id:'', min_tenure_months:'0', min_target_amount:'0', is_active:true })
  const [reason, setReason] = useState({ code:'', name:'', reason_category:'RESIGN', is_active:true })

  const invalidate = () => { void qc.invalidateQueries({ queryKey: ['hr-job-positions'] }); void qc.invalidateQueries({ queryKey: ['hr-job-levels'] }); void qc.invalidateQueries({ queryKey: ['hr-employment-types'] }); void qc.invalidateQueries({ queryKey: ['hr-salary-grades'] }); void qc.invalidateQueries({ queryKey: ['hr-allowance-types'] }); void qc.invalidateQueries({ queryKey: ['hr-commission-rules'] }); void qc.invalidateQueries({ queryKey: ['hr-termination-reasons'] }) }
  const onErr = (e: unknown, fallback: string) => { setOk(null); setErr(extractErrorMessage(e, fallback)) }

  const savePosition = useMutation({ mutationFn: () => editingId ? hrApi.updateJobPosition(editingId, { ...pos, department_id: pos.department_id?Number(pos.department_id):null }) : hrApi.createJobPosition({ ...pos, department_id: pos.department_id?Number(pos.department_id):null }), onSuccess: () => { setOk('Posisi tersimpan.'); setEditingId(null); setPos({code:'',name:'',job_category:'OPERATIONAL',department_id:'',is_active:true}); invalidate() }, onError: (e)=>onErr(e,'Gagal simpan posisi') })
  const delPosition = useMutation({ mutationFn: (id:number) => hrApi.deactivateJobPosition(id), onSuccess: ()=>{ setOk('Posisi dinonaktifkan.'); invalidate() }, onError:(e)=>onErr(e,'Gagal nonaktifkan posisi') })

  const saveLevel = useMutation({ mutationFn: () => editingId ? hrApi.updateJobLevel(editingId, { ...lvl, level_order: Number(lvl.level_order||1) }) : hrApi.createJobLevel({ ...lvl, level_order: Number(lvl.level_order||1) }), onSuccess: () => { setOk('Level tersimpan.'); setEditingId(null); setLvl({code:'',name:'',level_order:'1',is_active:true}); invalidate() }, onError:(e)=>onErr(e,'Gagal simpan level') })
  const delLevel = useMutation({ mutationFn: (id:number) => hrApi.deactivateJobLevel(id), onSuccess: ()=>{ setOk('Level dinonaktifkan.'); invalidate() }, onError:(e)=>onErr(e,'Gagal nonaktifkan level') })

  const saveType = useMutation({ mutationFn: () => editingId ? hrApi.updateEmploymentType(editingId, { ...etype }) : hrApi.createEmploymentType({ ...etype }), onSuccess:()=>{ setOk('Tipe kerja tersimpan.'); setEditingId(null); setEtype({code:'',name:'',is_contract_based:false,default_duration_months:'',is_active:true}); invalidate() }, onError:(e)=>onErr(e,'Gagal simpan tipe kerja') })
  const delType = useMutation({ mutationFn:(id:number)=>hrApi.deactivateEmploymentType(id), onSuccess:()=>{setOk('Tipe kerja dinonaktifkan.'); invalidate()}, onError:(e)=>onErr(e,'Gagal nonaktifkan tipe kerja') })

  const saveGrade = useMutation({ mutationFn: () => editingId ? hrApi.updateSalaryGrade(editingId, { ...grade, position_id: grade.position_id?Number(grade.position_id):null, job_level_id: grade.job_level_id?Number(grade.job_level_id):null, min_salary:grade.min_salary, max_salary:grade.max_salary }) : hrApi.createSalaryGrade({ ...grade, position_id: grade.position_id?Number(grade.position_id):null, job_level_id: grade.job_level_id?Number(grade.job_level_id):null }), onSuccess:()=>{ setOk('Grade gaji tersimpan.'); setEditingId(null); setGrade({code:'',position_id:'',job_level_id:'',min_salary:'',max_salary:'',is_active:true}); invalidate() }, onError:(e)=>onErr(e,'Gagal simpan grade gaji') })
  const delGrade = useMutation({ mutationFn:(id:number)=>hrApi.deactivateSalaryGrade(id), onSuccess:()=>{setOk('Grade gaji dinonaktifkan.'); invalidate()}, onError:(e)=>onErr(e,'Gagal nonaktifkan grade') })

  const saveAlw = useMutation({ mutationFn: () => editingId ? hrApi.updateAllowanceType(editingId, alw) : hrApi.createAllowanceType(alw), onSuccess:()=>{ setOk('Tipe tunjangan tersimpan.'); setEditingId(null); setAlw({code:'',name:'',allowance_category:'FIXED',is_taxable:true,is_active:true}); invalidate() }, onError:(e)=>onErr(e,'Gagal simpan tipe tunjangan') })
  const delAlw = useMutation({ mutationFn:(id:number)=>hrApi.deactivateAllowanceType(id), onSuccess:()=>{setOk('Tipe tunjangan dinonaktifkan.'); invalidate()}, onError:(e)=>onErr(e,'Gagal nonaktifkan tipe tunjangan') })

  const saveComm = useMutation({ mutationFn: () => editingId ? hrApi.updateCommissionRule(editingId, { ...comm, position_id: comm.position_id?Number(comm.position_id):null, min_tenure_months:Number(comm.min_tenure_months||0), min_target_amount:comm.min_target_amount||'0' }) : hrApi.createCommissionRule({ ...comm, position_id: comm.position_id?Number(comm.position_id):null, min_tenure_months:Number(comm.min_tenure_months||0), min_target_amount:comm.min_target_amount||'0' }), onSuccess:()=>{ setOk('Aturan komisi tersimpan.'); setEditingId(null); setComm({code:'',name:'',role_type:'SALES',position_id:'',min_tenure_months:'0',min_target_amount:'0',is_active:true}); invalidate() }, onError:(e)=>onErr(e,'Gagal simpan aturan komisi') })
  const delComm = useMutation({ mutationFn:(id:number)=>hrApi.deactivateCommissionRule(id), onSuccess:()=>{setOk('Aturan komisi dinonaktifkan.'); invalidate()}, onError:(e)=>onErr(e,'Gagal nonaktifkan aturan komisi') })

  const saveReason = useMutation({ mutationFn: () => editingId ? hrApi.updateTerminationReason(editingId, reason) : hrApi.createTerminationReason(reason), onSuccess:()=>{ setOk('Alasan terminasi tersimpan.'); setEditingId(null); setReason({code:'',name:'',reason_category:'RESIGN',is_active:true}); invalidate() }, onError:(e)=>onErr(e,'Gagal simpan alasan terminasi') })
  const delReason = useMutation({ mutationFn:(id:number)=>hrApi.deactivateTerminationReason(id), onSuccess:()=>{setOk('Alasan terminasi dinonaktifkan.'); invalidate()}, onError:(e)=>onErr(e,'Gagal nonaktifkan alasan terminasi') })

  const list = (q: any) => (q.data ?? []) as any[]

  return (
    <div className="space-y-5">
      <PageHeader eyebrow="HR & Attendance" title="Master Data HR" description="Kelola master HR (Posisi, Level, Tipe Kerja, Grade Gaji, Tipe Tunjangan, Aturan Komisi, Alasan Terminasi). Hapus = nonaktifkan (soft)."/>
      {err && <Alert tone="error" onClose={()=>setErr(null)}>{err}</Alert>}
      {ok && <Alert tone="success" onClose={()=>setOk(null)}>{ok}</Alert>}
      <TabBar tabs={TABS} active={tab} onChange={(v)=>{setTab(v); setEditingId(null); setErr(null); setOk(null)}} />

      {tab==='positions' && <SectionCard title="Posisi / Jabatan" description="CRUD posisi (ID integer).">
        <div className="grid gap-3 md:grid-cols-5 mb-4">
          <Field label="Kode"><TextInput value={pos.code} onChange={e=>setPos({...pos,code:e.target.value})} /></Field>
          <Field label="Nama"><TextInput value={pos.name} onChange={e=>setPos({...pos,name:e.target.value})} /></Field>
          <Field label="Kategori"><SelectInput value={pos.job_category} onChange={e=>setPos({...pos,job_category:e.target.value})}><option value="OPERATIONAL">OPERATIONAL</option><option value="MEDICAL">MEDICAL</option><option value="MANAGEMENT">MANAGEMENT</option></SelectInput></Field>
          <div className="flex items-end"><Toggle checked={pos.is_active} onChange={v=>setPos({...pos,is_active:v})} label="Aktif" /></div>
          <div className="flex items-end gap-2"><Button variant="primary" disabled={savePosition.isPending} onClick={()=>{ if(!pos.code||!pos.name){setErr('Kode dan nama wajib diisi.'); return;} savePosition.mutate() }}><Save className="h-4 w-4"/>{editingId?'Update':'Tambah'}</Button>{editingId && <Button variant="secondary" onClick={()=>{setEditingId(null); setPos({code:'',name:'',job_category:'OPERATIONAL',department_id:'',is_active:true})}}>Batal</Button>}</div>
        </div>
        {positions.isLoading ? <LoadingBlock label="Memuat..." /> : <div className="space-y-2">{list(positions).map((r:any)=>(<div key={r.id} className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-mono text-xs text-[var(--text-secondary)]">#{r.id}</span> <span className="font-semibold">{r.name}</span> <span className="text-[var(--text-secondary)]">({r.code}) • {r.job_category}</span></div><div className="flex items-center gap-2"><Badge tone={r.is_active?'success':'neutral'}>{r.is_active?'Aktif':'Nonaktif'}</Badge><Button variant="ghost" onClick={()=>{setEditingId(r.id); setPos({code:r.code,name:r.name,job_category:r.job_category||'OPERATIONAL',department_id:r.department_id?String(r.department_id):'',is_active:r.is_active})}}>Edit</Button><Button variant="ghost" onClick={()=>{if(confirm('Nonaktifkan posisi ini?')) delPosition.mutate(r.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>))}{list(positions).length===0 && <EmptyState icon={Building2} title="Belum ada data" description="Tambahkan posisi pertama."/>}</div>}
      </SectionCard>}

      {tab==='levels' && <SectionCard title="Level Jabatan" description="CRUD level (ID integer).">
        <div className="grid gap-3 md:grid-cols-5 mb-4">
          <Field label="Kode"><TextInput value={lvl.code} onChange={e=>setLvl({...lvl,code:e.target.value})} /></Field>
          <Field label="Nama"><TextInput value={lvl.name} onChange={e=>setLvl({...lvl,name:e.target.value})} /></Field>
          <Field label="Urutan"><TextInput type="number" value={lvl.level_order} onChange={e=>setLvl({...lvl,level_order:e.target.value})} /></Field>
          <div className="flex items-end"><Toggle checked={lvl.is_active} onChange={v=>setLvl({...lvl,is_active:v})} label="Aktif" /></div>
          <div className="flex items-end gap-2"><Button variant="primary" disabled={saveLevel.isPending} onClick={()=>{ if(!lvl.code||!lvl.name){setErr('Kode dan nama wajib diisi.'); return;} saveLevel.mutate() }}><Save className="h-4 w-4"/>{editingId?'Update':'Tambah'}</Button>{editingId && <Button variant="secondary" onClick={()=>{setEditingId(null); setLvl({code:'',name:'',level_order:'1',is_active:true})}}>Batal</Button>}</div>
        </div>
        {levels.isLoading ? <LoadingBlock label="Memuat..." /> : <div className="space-y-2">{list(levels).map((r:any)=>(<div key={r.id} className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-mono text-xs text-[var(--text-secondary)]">#{r.id}</span> <span className="font-semibold">{r.name}</span> <span className="text-[var(--text-secondary)]">({r.code}) • order {r.level_order}</span></div><div className="flex items-center gap-2"><Badge tone={r.is_active?'success':'neutral'}>{r.is_active?'Aktif':'Nonaktif'}</Badge><Button variant="ghost" onClick={()=>{setEditingId(r.id); setLvl({code:r.code,name:r.name,level_order:String(r.level_order??1),is_active:r.is_active})}}>Edit</Button><Button variant="ghost" onClick={()=>{if(confirm('Nonaktifkan level ini?')) delLevel.mutate(r.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>))}</div>}
      </SectionCard>}

      {tab==='employment-types' && <SectionCard title="Tipe Pekerjaan" description="CRUD tipe kerja (ID integer).">
        <div className="grid gap-3 md:grid-cols-5 mb-4">
          <Field label="Kode"><TextInput value={etype.code} onChange={e=>setEtype({...etype,code:e.target.value})} /></Field>
          <Field label="Nama"><TextInput value={etype.name} onChange={e=>setEtype({...etype,name:e.target.value})} /></Field>
          <Field label="Durasi Default (bln)"><TextInput type="number" value={etype.default_duration_months} onChange={e=>setEtype({...etype,default_duration_months:e.target.value})} /></Field>
          <div className="flex items-end gap-3"><Toggle checked={etype.is_contract_based} onChange={v=>setEtype({...etype,is_contract_based:v})} label="Kontrak" /><Toggle checked={etype.is_active} onChange={v=>setEtype({...etype,is_active:v})} label="Aktif" /></div>
          <div className="flex items-end gap-2"><Button variant="primary" disabled={saveType.isPending} onClick={()=>{ if(!etype.code||!etype.name){setErr('Kode dan nama wajib diisi.'); return;} saveType.mutate() }}><Save className="h-4 w-4"/>{editingId?'Update':'Tambah'}</Button>{editingId && <Button variant="secondary" onClick={()=>{setEditingId(null); setEtype({code:'',name:'',is_contract_based:false,default_duration_months:'',is_active:true})}}>Batal</Button>}</div>
        </div>
        {empTypes.isLoading ? <LoadingBlock label="Memuat..." /> : <div className="space-y-2">{list(empTypes).map((r:any)=>(<div key={r.id} className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-mono text-xs text-[var(--text-secondary)]">#{r.id}</span> <span className="font-semibold">{r.name}</span> <span className="text-[var(--text-secondary)]">({r.code})</span></div><div className="flex items-center gap-2"><Badge tone={r.is_active?'success':'neutral'}>{r.is_active?'Aktif':'Nonaktif'}</Badge><Button variant="ghost" onClick={()=>{setEditingId(r.id); setEtype({code:r.code,name:r.name,is_contract_based:!!r.is_contract_based,default_duration_months:r.default_duration_months?String(r.default_duration_months):'',is_active:r.is_active})}}>Edit</Button><Button variant="ghost" onClick={()=>{if(confirm('Nonaktifkan tipe kerja ini?')) delType.mutate(r.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>))}</div>}
      </SectionCard>}

      {tab==='salary-grades' && <SectionCard title="Grade Gaji" description="CRUD grade gaji (ID integer).">
        <div className="grid gap-3 md:grid-cols-6 mb-4">
          <Field label="Kode"><TextInput value={grade.code} onChange={e=>setGrade({...grade,code:e.target.value})} /></Field>
          <Field label="Min Gaji"><TextInput type="number" value={grade.min_salary} onChange={e=>setGrade({...grade,min_salary:e.target.value})} /></Field>
          <Field label="Max Gaji"><TextInput type="number" value={grade.max_salary} onChange={e=>setGrade({...grade,max_salary:e.target.value})} /></Field>
          <Field label="Position ID"><TextInput type="number" value={grade.position_id} onChange={e=>setGrade({...grade,position_id:e.target.value})} placeholder="opsional" /></Field>
          <div className="flex items-end"><Toggle checked={grade.is_active} onChange={v=>setGrade({...grade,is_active:v})} label="Aktif" /></div>
          <div className="flex items-end gap-2"><Button variant="primary" disabled={saveGrade.isPending} onClick={()=>{ if(!grade.code||!grade.min_salary||!grade.max_salary){setErr('Kode, min, max wajib diisi.'); return;} saveGrade.mutate() }}><Save className="h-4 w-4"/>{editingId?'Update':'Tambah'}</Button>{editingId && <Button variant="secondary" onClick={()=>{setEditingId(null); setGrade({code:'',position_id:'',job_level_id:'',min_salary:'',max_salary:'',is_active:true})}}>Batal</Button>}</div>
        </div>
        {grades.isLoading ? <LoadingBlock label="Memuat..." /> : <div className="space-y-2">{list(grades).map((r:any)=>(<div key={r.id} className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-mono text-xs text-[var(--text-secondary)]">#{r.id}</span> <span className="font-semibold">{r.code}</span> <span className="text-[var(--text-secondary)]">Rp {r.min_salary} - {r.max_salary}</span></div><div className="flex items-center gap-2"><Badge tone={r.is_active?'success':'neutral'}>{r.is_active?'Aktif':'Nonaktif'}</Badge><Button variant="ghost" onClick={()=>{setEditingId(r.id); setGrade({code:r.code, position_id:r.position_id?String(r.position_id):'', job_level_id:r.job_level_id?String(r.job_level_id):'', min_salary:String(r.min_salary), max_salary:String(r.max_salary), is_active:r.is_active})}}>Edit</Button><Button variant="ghost" onClick={()=>{if(confirm('Nonaktifkan grade ini?')) delGrade.mutate(r.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>))}</div>}
      </SectionCard>}

      {tab==='allowance-types' && <SectionCard title="Tipe Tunjangan" description="CRUD tipe tunjangan (ID integer).">
        <div className="grid gap-3 md:grid-cols-6 mb-4">
          <Field label="Kode"><TextInput value={alw.code} onChange={e=>setAlw({...alw,code:e.target.value})} /></Field>
          <Field label="Nama"><TextInput value={alw.name} onChange={e=>setAlw({...alw,name:e.target.value})} /></Field>
          <Field label="Kategori"><SelectInput value={alw.allowance_category} onChange={e=>setAlw({...alw,allowance_category:e.target.value as 'FIXED'|'VARIABLE'|'REIMBURSEMENT'})}><option value="FIXED">FIXED</option><option value="VARIABLE">VARIABLE</option><option value="REIMBURSEMENT">REIMBURSEMENT</option></SelectInput></Field>
          <div className="flex items-end gap-3"><Toggle checked={alw.is_taxable} onChange={v=>setAlw({...alw,is_taxable:v})} label="Kena Pajak" /><Toggle checked={alw.is_active} onChange={v=>setAlw({...alw,is_active:v})} label="Aktif" /></div>
          <div className="md:col-span-2 flex items-end gap-2"><Button variant="primary" disabled={saveAlw.isPending} onClick={()=>{ if(!alw.code||!alw.name){setErr('Kode dan nama wajib diisi.'); return;} saveAlw.mutate() }}><Save className="h-4 w-4"/>{editingId?'Update':'Tambah'}</Button>{editingId && <Button variant="secondary" onClick={()=>{setEditingId(null); setAlw({code:'',name:'',allowance_category:'FIXED',is_taxable:true,is_active:true})}}>Batal</Button>}</div>
        </div>
        {allowanceTypes.isLoading ? <LoadingBlock label="Memuat..." /> : <div className="space-y-2">{list(allowanceTypes).map((r:any)=>(<div key={r.id} className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-mono text-xs text-[var(--text-secondary)]">#{r.id}</span> <span className="font-semibold">{r.name}</span> <span className="text-[var(--text-secondary)]">({r.code}) • {r.allowance_category}</span></div><div className="flex items-center gap-2"><Badge tone={r.is_active?'success':'neutral'}>{r.is_active?'Aktif':'Nonaktif'}</Badge><Button variant="ghost" onClick={()=>{setEditingId(r.id); setAlw({code:r.code,name:r.name,allowance_category:r.allowance_category,is_taxable:!!r.is_taxable,is_active:r.is_active})}}>Edit</Button><Button variant="ghost" onClick={()=>{if(confirm('Nonaktifkan tipe tunjangan ini?')) delAlw.mutate(r.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>))}</div>}
      </SectionCard>}

      {tab==='commission-rules' && <SectionCard title="Aturan Komisi" description="CRUD aturan kelayakan komisi (ID integer).">
        <div className="grid gap-3 md:grid-cols-6 mb-4">
          <Field label="Kode"><TextInput value={comm.code} onChange={e=>setComm({...comm,code:e.target.value})} /></Field>
          <Field label="Nama"><TextInput value={comm.name} onChange={e=>setComm({...comm,name:e.target.value})} /></Field>
          <Field label="Role"><SelectInput value={comm.role_type} onChange={e=>setComm({...comm,role_type:e.target.value})}><option value="SALES">SALES</option><option value="THERAPIST">THERAPIST</option><option value="DOCTOR">DOCTOR</option><option value="NURSE">NURSE</option></SelectInput></Field>
          <Field label="Min Tenure (bln)"><TextInput type="number" value={comm.min_tenure_months} onChange={e=>setComm({...comm,min_tenure_months:e.target.value})} /></Field>
          <div className="flex items-end"><Toggle checked={comm.is_active} onChange={v=>setComm({...comm,is_active:v})} label="Aktif" /></div>
          <div className="flex items-end gap-2"><Button variant="primary" disabled={saveComm.isPending} onClick={()=>{ if(!comm.code||!comm.name){setErr('Kode dan nama wajib diisi.'); return;} saveComm.mutate() }}><Save className="h-4 w-4"/>{editingId?'Update':'Tambah'}</Button>{editingId && <Button variant="secondary" onClick={()=>{setEditingId(null); setComm({code:'',name:'',role_type:'SALES',position_id:'',min_tenure_months:'0',min_target_amount:'0',is_active:true})}}>Batal</Button>}</div>
        </div>
        {commRules.isLoading ? <LoadingBlock label="Memuat..." /> : <div className="space-y-2">{list(commRules).map((r:any)=>(<div key={r.id} className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-mono text-xs text-[var(--text-secondary)]">#{r.id}</span> <span className="font-semibold">{r.name}</span> <span className="text-[var(--text-secondary)]">({r.code}) • {r.role_type}</span></div><div className="flex items-center gap-2"><Badge tone={r.is_active?'success':'neutral'}>{r.is_active?'Aktif':'Nonaktif'}</Badge><Button variant="ghost" onClick={()=>{setEditingId(r.id); setComm({code:r.code,name:r.name,role_type:r.role_type,position_id:r.position_id?String(r.position_id):'',min_tenure_months:String(r.min_tenure_months??0),min_target_amount:String(r.min_target_amount??0),is_active:r.is_active})}}>Edit</Button><Button variant="ghost" onClick={()=>{if(confirm('Nonaktifkan aturan komisi ini?')) delComm.mutate(r.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>))}</div>}
      </SectionCard>}

      {tab==='termination-reasons' && <SectionCard title="Alasan Terminasi" description="CRUD alasan terminasi (ID integer).">
        <div className="grid gap-3 md:grid-cols-5 mb-4">
          <Field label="Kode"><TextInput value={reason.code} onChange={e=>setReason({...reason,code:e.target.value})} /></Field>
          <Field label="Nama"><TextInput value={reason.name} onChange={e=>setReason({...reason,name:e.target.value})} /></Field>
          <Field label="Kategori"><SelectInput value={reason.reason_category} onChange={e=>setReason({...reason,reason_category:e.target.value})}><option value="RESIGN">RESIGN</option><option value="END_CONTRACT">END_CONTRACT</option><option value="TERMINATED">TERMINATED</option><option value="RETIRED">RETIRED</option><option value="OTHER">OTHER</option></SelectInput></Field>
          <div className="flex items-end"><Toggle checked={reason.is_active} onChange={v=>setReason({...reason,is_active:v})} label="Aktif" /></div>
          <div className="flex items-end gap-2"><Button variant="primary" disabled={saveReason.isPending} onClick={()=>{ if(!reason.code||!reason.name){setErr('Kode dan nama wajib diisi.'); return;} saveReason.mutate() }}><Save className="h-4 w-4"/>{editingId?'Update':'Tambah'}</Button>{editingId && <Button variant="secondary" onClick={()=>{setEditingId(null); setReason({code:'',name:'',reason_category:'RESIGN',is_active:true})}}>Batal</Button>}</div>
        </div>
        {termReasons.isLoading ? <LoadingBlock label="Memuat..." /> : <div className="space-y-2">{list(termReasons).map((r:any)=>(<div key={r.id} className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-mono text-xs text-[var(--text-secondary)]">#{r.id}</span> <span className="font-semibold">{r.name}</span> <span className="text-[var(--text-secondary)]">({r.code}) • {r.reason_category}</span></div><div className="flex items-center gap-2"><Badge tone={r.is_active?'success':'neutral'}>{r.is_active?'Aktif':'Nonaktif'}</Badge><Button variant="ghost" onClick={()=>{setEditingId(r.id); setReason({code:r.code,name:r.name,reason_category:r.reason_category,is_active:r.is_active})}}>Edit</Button><Button variant="ghost" onClick={()=>{if(confirm('Nonaktifkan alasan ini?')) delReason.mutate(r.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>))}</div>}
      </SectionCard>}
    </div>
  )
}
