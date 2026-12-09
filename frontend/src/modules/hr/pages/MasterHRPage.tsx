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

  const positions = useQuery({ queryKey: ['hr-job-positions'], queryFn: hrApi.listJobPositions, enabled: ['positions','salary-grades','commission-rules'].includes(tab) })
  const levels = useQuery({ queryKey: ['hr-job-levels'], queryFn: hrApi.listJobLevels, enabled: ['levels','salary-grades'].includes(tab) })
  const empTypes = useQuery({ queryKey: ['hr-employment-types'], queryFn: hrApi.listEmploymentTypes, enabled: tab==='employment-types' })
  const grades = useQuery({ queryKey: ['hr-salary-grades'], queryFn: hrApi.listSalaryGrades, enabled: tab==='salary-grades' })
  const allowanceTypes = useQuery({ queryKey: ['hr-allowance-types'], queryFn: hrApi.listAllowanceTypes, enabled: tab==='allowance-types' })
  const commRules = useQuery({ queryKey: ['hr-commission-rules'], queryFn: hrApi.listCommissionRules, enabled: tab==='commission-rules' })
  const termReasons = useQuery({ queryKey: ['hr-termination-reasons'], queryFn: hrApi.listTerminationReasons, enabled: tab==='termination-reasons' })

  const [pos, setPos] = useState({ code:'', name:'', job_category:'OPERATIONAL', department_id:'', is_active:true })
  const [lvl, setLvl] = useState({ code:'', name:'', level_order:'1', is_active:true })
  const [etype, setEtype] = useState({ code:'', name:'', is_contract_based:false, is_active:true })
  const [grade, setGrade] = useState({ code:'', position_id:'', job_level_id:'', min_salary:'', max_salary:'', is_active:true })
  const [alw, setAlw] = useState<{ code:string; name:string; allowance_category:'FIXED'|'VARIABLE'|'REIMBURSEMENT'; is_taxable:boolean; is_active:boolean }>({ code:'', name:'', allowance_category:'FIXED', is_taxable:true, is_active:true })
  const [comm, setComm] = useState({ code:'', name:'', role_type:'BC', position_id:'', min_tenure_months:'0', min_target_amount:'0', is_active:true })
  const [reason, setReason] = useState({ code:'', name:'', reason_category:'RESIGNATION', is_active:true })

  const invalidate = () => { void qc.invalidateQueries({ queryKey: ['hr-job-positions'] }); void qc.invalidateQueries({ queryKey: ['hr-job-levels'] }); void qc.invalidateQueries({ queryKey: ['hr-employment-types'] }); void qc.invalidateQueries({ queryKey: ['hr-salary-grades'] }); void qc.invalidateQueries({ queryKey: ['hr-allowance-types'] }); void qc.invalidateQueries({ queryKey: ['hr-commission-rules'] }); void qc.invalidateQueries({ queryKey: ['hr-termination-reasons'] }) }
  const onErr = (e: unknown, fallback: string) => { setOk(null); setErr(extractErrorMessage(e, fallback)) }

  const savePosition = useMutation({ mutationFn: () => { const payload = { code: pos.code.trim(), name: pos.name.trim(), job_category: pos.job_category, department_id: pos.department_id?Number(pos.department_id):null, is_active: !!pos.is_active }; return editingId ? hrApi.updateJobPosition(editingId, payload) : hrApi.createJobPosition(payload) }, onSuccess: () => { setOk(editingId ? 'Posisi diperbarui.' : 'Posisi ditambahkan.'); setErr(null); setEditingId(null); setPos({code:'',name:'',job_category:'OPERATIONAL',department_id:'',is_active:true}); invalidate() }, onError: (e)=>onErr(e,'Gagal simpan posisi') })
  const delPosition = useMutation({ mutationFn: (id:number) => hrApi.deactivateJobPosition(id), onSuccess: ()=>{ setOk('Posisi dinonaktifkan.'); invalidate() }, onError:(e)=>onErr(e,'Gagal nonaktifkan posisi') })

  const saveLevel = useMutation({ mutationFn: () => { const payload = { code: lvl.code.trim(), name: lvl.name.trim(), level_order: Number(lvl.level_order||0), is_active: !!lvl.is_active }; return editingId ? hrApi.updateJobLevel(editingId, payload) : hrApi.createJobLevel(payload) }, onSuccess: () => { setOk(editingId ? 'Level diperbarui.' : 'Level ditambahkan.'); setErr(null); setEditingId(null); setLvl({code:'',name:'',level_order:'1',is_active:true}); invalidate() }, onError:(e)=>onErr(e,'Gagal simpan level') })
  const delLevel = useMutation({ mutationFn: (id:number) => hrApi.deactivateJobLevel(id), onSuccess: ()=>{ setOk('Level dinonaktifkan.'); invalidate() }, onError:(e)=>onErr(e,'Gagal nonaktifkan level') })

  const saveType = useMutation({ mutationFn: () => { const payload = { code: etype.code.trim(), name: etype.name.trim(), is_contract_based: !!etype.is_contract_based, is_active: !!etype.is_active }; return editingId ? hrApi.updateEmploymentType(editingId, payload) : hrApi.createEmploymentType(payload) }, onSuccess:()=>{ setOk(editingId ? 'Tipe kerja diperbarui.' : 'Tipe kerja ditambahkan.'); setErr(null); setEditingId(null); setEtype({code:'',name:'',is_contract_based:false,is_active:true}); invalidate() }, onError:(e)=>onErr(e,'Gagal simpan tipe kerja') })
  const delType = useMutation({ mutationFn:(id:number)=>hrApi.deactivateEmploymentType(id), onSuccess:()=>{setOk('Tipe kerja dinonaktifkan.'); invalidate()}, onError:(e)=>onErr(e,'Gagal nonaktifkan tipe kerja') })

  const saveGrade = useMutation({ mutationFn: () => { const payload: any = { code: grade.code.trim(), position_id: grade.position_id?Number(grade.position_id):null, job_level_id: grade.job_level_id?Number(grade.job_level_id):null, min_salary: Number(grade.min_salary || 0), max_salary: Number(grade.max_salary || 0), is_active: !!grade.is_active }; return editingId ? hrApi.updateSalaryGrade(editingId, payload) : hrApi.createSalaryGrade(payload) }, onSuccess:()=>{ setOk(editingId ? 'Grade gaji diperbarui.' : 'Grade gaji ditambahkan.'); setErr(null); setEditingId(null); setGrade({code:'',position_id:'',job_level_id:'',min_salary:'',max_salary:'',is_active:true}); invalidate() }, onError:(e)=>onErr(e,'Gagal simpan grade gaji') })
  const delGrade = useMutation({ mutationFn:(id:number)=>hrApi.deactivateSalaryGrade(id), onSuccess:()=>{setOk('Grade gaji dinonaktifkan.'); invalidate()}, onError:(e)=>onErr(e,'Gagal nonaktifkan grade') })

  const saveAlw = useMutation({ mutationFn: () => { const payload = { code: alw.code.trim(), name: alw.name.trim(), allowance_category: alw.allowance_category, is_taxable: !!alw.is_taxable, is_active: !!alw.is_active }; return editingId ? hrApi.updateAllowanceType(editingId, payload) : hrApi.createAllowanceType(payload) }, onSuccess:()=>{ setOk(editingId ? 'Tipe tunjangan diperbarui.' : 'Tipe tunjangan ditambahkan.'); setErr(null); setEditingId(null); setAlw({code:'',name:'',allowance_category:'FIXED',is_taxable:true,is_active:true}); invalidate() }, onError:(e)=>onErr(e,'Gagal simpan tipe tunjangan') })
  const delAlw = useMutation({ mutationFn:(id:number)=>hrApi.deactivateAllowanceType(id), onSuccess:()=>{setOk('Tipe tunjangan dinonaktifkan.'); invalidate()}, onError:(e)=>onErr(e,'Gagal nonaktifkan tipe tunjangan') })

  const saveComm = useMutation({ mutationFn: () => { const payload = { code: comm.code.trim(), name: comm.name.trim(), role_type: comm.role_type, position_id: comm.position_id?Number(comm.position_id):null, min_tenure_months: Number(comm.min_tenure_months||0), min_target_amount: Number(comm.min_target_amount||0), is_active: !!comm.is_active }; return editingId ? hrApi.updateCommissionRule(editingId, payload) : hrApi.createCommissionRule(payload) }, onSuccess:()=>{ setOk(editingId ? 'Aturan komisi diperbarui.' : 'Aturan komisi ditambahkan.'); setErr(null); setEditingId(null); setComm({code:'',name:'',role_type:'BC',position_id:'',min_tenure_months:'0',min_target_amount:'0',is_active:true}); invalidate() }, onError:(e)=>onErr(e,'Gagal simpan aturan komisi') })
  const delComm = useMutation({ mutationFn:(id:number)=>hrApi.deactivateCommissionRule(id), onSuccess:()=>{setOk('Aturan komisi dinonaktifkan.'); invalidate()}, onError:(e)=>onErr(e,'Gagal nonaktifkan aturan komisi') })

  const saveReason = useMutation({ mutationFn: () => { const payload = { code: reason.code.trim(), name: reason.name.trim(), reason_category: reason.reason_category, is_active: !!reason.is_active }; return editingId ? hrApi.updateTerminationReason(editingId, payload) : hrApi.createTerminationReason(payload) }, onSuccess:()=>{ setOk(editingId ? 'Alasan terminasi diperbarui.' : 'Alasan terminasi ditambahkan.'); setErr(null); setEditingId(null); setReason({code:'',name:'',reason_category:'RESIGNATION',is_active:true}); invalidate() }, onError:(e)=>onErr(e,'Gagal simpan alasan terminasi') })
  const delReason = useMutation({ mutationFn:(id:number)=>hrApi.deactivateTerminationReason(id), onSuccess:()=>{setOk('Alasan terminasi dinonaktifkan.'); invalidate()}, onError:(e)=>onErr(e,'Gagal nonaktifkan alasan terminasi') })

  const list = (q: any) => (q.data ?? []) as any[]

  return (
    <div className="space-y-5">
      <PageHeader eyebrow="HR & Attendance" title="Master Data HR" description="Kelola master HR (Posisi, Level, Tipe Kerja, Grade Gaji, Tipe Tunjangan, Aturan Komisi, Alasan Terminasi). Hapus = nonaktifkan (soft)."/>
      {err && <Alert tone="error" onClose={()=>setErr(null)}>{err}</Alert>}
      {ok && <Alert tone="success" onClose={()=>setOk(null)}>{ok}</Alert>}
      <TabBar tabs={TABS} active={tab} onChange={(v)=>{setTab(v); setEditingId(null); setErr(null); setOk(null)}} />

      {tab==='positions' && <SectionCard title="Posisi / Jabatan" description="CRUD posisi (ID integer).">
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-4 mb-4 items-end">
          <Field label="Kode" required><TextInput value={pos.code} onChange={e=>setPos({...pos,code:e.target.value})} /></Field>
          <Field label="Nama" required><TextInput value={pos.name} onChange={e=>setPos({...pos,name:e.target.value})} /></Field>
          <Field label="Kategori"><SelectInput value={pos.job_category} onChange={e=>setPos({...pos,job_category:e.target.value})}><option value="OPERATIONAL">OPERATIONAL</option><option value="MEDICAL">MEDICAL</option><option value="MANAGEMENT">MANAGEMENT</option><option value="SUPPORT">SUPPORT</option></SelectInput></Field>
          <div className="flex items-end pb-1"><Toggle checked={pos.is_active} onChange={v=>setPos({...pos,is_active:v})} label="Aktif" /></div>
          <div className="md:col-span-2 xl:col-span-4 flex flex-wrap items-center gap-2 pt-1"><Button type="button" variant="primary" disabled={savePosition.isPending} onClick={()=>{ setErr(null); if(!pos.code.trim()||!pos.name.trim()){setErr('Kode dan nama wajib diisi.'); return;} savePosition.mutate() }}><Save className="h-4 w-4"/>{editingId?'Update':'Simpan'}</Button>{editingId && <Button type="button" variant="secondary" onClick={()=>{setEditingId(null); setErr(null); setPos({code:'',name:'',job_category:'OPERATIONAL',department_id:'',is_active:true})}}>Batal</Button>}</div>
        </div>
        {positions.isLoading ? <LoadingBlock label="Memuat..." /> : <div className="space-y-2">{list(positions).map((r:any)=>(<div key={r.id} className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-semibold">{r.name}</span> <span className="text-[var(--text-secondary)]">({r.code}) • {r.job_category}</span></div><div className="flex items-center gap-2"><Badge tone={r.is_active?'success':'neutral'}>{r.is_active?'Aktif':'Nonaktif'}</Badge><Button type="button" variant="ghost" onClick={()=>{setEditingId(r.id); setErr(null); setOk(null); setPos({code:r.code,name:r.name,job_category:r.job_category||'OPERATIONAL',department_id:r.department_id?String(r.department_id):'',is_active:!!r.is_active})}}>Edit</Button><Button type="button" variant="ghost" onClick={()=>{if(confirm('Nonaktifkan posisi ini?')) delPosition.mutate(r.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>))}{list(positions).length===0 && <EmptyState icon={Building2} title="Belum ada data" description="Tambahkan posisi pertama."/>}</div>}
      </SectionCard>}

      {tab==='levels' && <SectionCard title="Level Jabatan" description="CRUD level (ID integer).">
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-4 mb-4 items-end">
          <Field label="Kode" required><TextInput value={lvl.code} onChange={e=>setLvl({...lvl,code:e.target.value})} /></Field>
          <Field label="Nama" required><TextInput value={lvl.name} onChange={e=>setLvl({...lvl,name:e.target.value})} /></Field>
          <Field label="Urutan" required><TextInput type="number" min={1} value={lvl.level_order} onChange={e=>setLvl({...lvl,level_order:e.target.value})} /></Field>
          <div className="flex items-end pb-1"><Toggle checked={lvl.is_active} onChange={v=>setLvl({...lvl,is_active:v})} label="Aktif" /></div>
          <div className="md:col-span-2 xl:col-span-4 flex flex-wrap items-center gap-2 pt-1"><Button type="button" variant="primary" disabled={saveLevel.isPending} onClick={()=>{ setErr(null); if(!lvl.code.trim()||!lvl.name.trim()||Number(lvl.level_order)<=0){setErr('Kode, nama, dan urutan (>0) wajib diisi.'); return;} saveLevel.mutate() }}><Save className="h-4 w-4"/>{editingId?'Update':'Simpan'}</Button>{editingId && <Button type="button" variant="secondary" onClick={()=>{setEditingId(null); setErr(null); setLvl({code:'',name:'',level_order:'1',is_active:true})}}>Batal</Button>}</div>
        </div>
        {levels.isLoading ? <LoadingBlock label="Memuat..." /> : <div className="space-y-2">{list(levels).map((r:any)=>(<div key={r.id} className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-semibold">{r.name}</span> <span className="text-[var(--text-secondary)]">({r.code}) • order {r.level_order}</span></div><div className="flex items-center gap-2"><Badge tone={r.is_active?'success':'neutral'}>{r.is_active?'Aktif':'Nonaktif'}</Badge><Button type="button" variant="ghost" onClick={()=>{setEditingId(r.id); setErr(null); setOk(null); setLvl({code:r.code,name:r.name,level_order:String(r.level_order??1),is_active:!!r.is_active})}}>Edit</Button><Button type="button" variant="ghost" onClick={()=>{if(confirm('Nonaktifkan level ini?')) delLevel.mutate(r.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>))}</div>}
      </SectionCard>}

      {tab==='employment-types' && <SectionCard title="Tipe Pekerjaan" description="CRUD tipe kerja (ID integer).">
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-4 mb-4 items-end">
          <Field label="Kode" required><TextInput value={etype.code} onChange={e=>setEtype({...etype,code:e.target.value})} /></Field>
          <Field label="Nama" required><TextInput value={etype.name} onChange={e=>setEtype({...etype,name:e.target.value})} /></Field>
          <div className="flex items-end gap-4 pb-1"><Toggle checked={etype.is_contract_based} onChange={v=>setEtype({...etype,is_contract_based:v})} label="Berbasis Kontrak" /><Toggle checked={etype.is_active} onChange={v=>setEtype({...etype,is_active:v})} label="Aktif" /></div>
          <div className="md:col-span-2 xl:col-span-4 flex flex-wrap items-center gap-2 pt-1"><Button type="button" variant="primary" disabled={saveType.isPending} onClick={()=>{ setErr(null); if(!etype.code.trim()||!etype.name.trim()){setErr('Kode dan nama wajib diisi.'); return;} saveType.mutate() }}><Save className="h-4 w-4"/>{editingId?'Update':'Simpan'}</Button>{editingId && <Button type="button" variant="secondary" onClick={()=>{setEditingId(null); setErr(null); setEtype({code:'',name:'',is_contract_based:false,is_active:true})}}>Batal</Button>}</div>
        </div>
        {empTypes.isLoading ? <LoadingBlock label="Memuat..." /> : <div className="space-y-2">{list(empTypes).map((r:any)=>(<div key={r.id} className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-semibold">{r.name}</span> <span className="text-[var(--text-secondary)]">({r.code})</span></div><div className="flex items-center gap-2"><Badge tone={r.is_active?'success':'neutral'}>{r.is_active?'Aktif':'Nonaktif'}</Badge><Button type="button" variant="ghost" onClick={()=>{setEditingId(r.id); setErr(null); setOk(null); setEtype({code:r.code,name:r.name,is_contract_based:!!r.is_contract_based,is_active:!!r.is_active})}}>Edit</Button><Button type="button" variant="ghost" onClick={()=>{if(confirm('Nonaktifkan tipe kerja ini?')) delType.mutate(r.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>))}</div>}
      </SectionCard>}

      {tab==='salary-grades' && <SectionCard title="Grade Gaji" description="CRUD grade gaji (ID integer).">
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-4 mb-4 items-end">
          <Field label="Kode" required><TextInput value={grade.code} onChange={e=>setGrade({...grade,code:e.target.value})} /></Field>
          <Field label="Min Gaji" required><TextInput type="number" min={0} value={grade.min_salary} onChange={e=>setGrade({...grade,min_salary:e.target.value})} /></Field>
          <Field label="Max Gaji" required><TextInput type="number" min={0} value={grade.max_salary} onChange={e=>setGrade({...grade,max_salary:e.target.value})} /></Field>
          <Field label="Posisi (opsional)"><SelectInput value={grade.position_id} onChange={e=>setGrade({...grade,position_id:e.target.value})}><option value="">Semua posisi</option>{list(positions).map((p:any)=><option key={p.id} value={p.id}>{p.name} ({p.code})</option>)}</SelectInput></Field>
          <Field label="Level Jabatan (opsional)"><SelectInput value={grade.job_level_id} onChange={e=>setGrade({...grade,job_level_id:e.target.value})}><option value="">Semua level</option>{list(levels).map((l:any)=><option key={l.id} value={l.id}>{l.name} ({l.code})</option>)}</SelectInput></Field>
          <div className="flex items-end pb-1"><Toggle checked={grade.is_active} onChange={v=>setGrade({...grade,is_active:v})} label="Aktif" /></div>
          <div className="md:col-span-2 xl:col-span-4 flex flex-wrap items-center gap-2 pt-1"><Button type="button" variant="primary" disabled={saveGrade.isPending} onClick={()=>{ setErr(null); if(!grade.code.trim()||grade.min_salary===''||grade.max_salary===''){setErr('Kode, min, dan max gaji wajib diisi.'); return;} if(Number(grade.max_salary) < Number(grade.min_salary)){setErr('Max gaji tidak boleh lebih kecil dari min gaji.'); return;} saveGrade.mutate() }}><Save className="h-4 w-4"/>{editingId?'Update':'Simpan'}</Button>{editingId && <Button type="button" variant="secondary" onClick={()=>{setEditingId(null); setErr(null); setGrade({code:'',position_id:'',job_level_id:'',min_salary:'',max_salary:'',is_active:true})}}>Batal</Button>}</div>
        </div>
        {grades.isLoading ? <LoadingBlock label="Memuat..." /> : <div className="space-y-2">{list(grades).map((r:any)=>(<div key={r.id} className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-semibold">{r.code}</span> <span className="text-[var(--text-secondary)]">Rp {r.min_salary} - {r.max_salary}</span>{r.position_name ? <span className="text-[var(--text-secondary)]"> • Posisi: {r.position_name}</span> : null}{r.job_level_name ? <span className="text-[var(--text-secondary)]"> • Level: {r.job_level_name}</span> : null}</div><div className="flex items-center gap-2"><Badge tone={r.is_active?'success':'neutral'}>{r.is_active?'Aktif':'Nonaktif'}</Badge><Button type="button" variant="ghost" onClick={()=>{setEditingId(r.id); setErr(null); setOk(null); setGrade({code:r.code, position_id:r.position_id!=null?String(r.position_id):'', job_level_id:r.job_level_id!=null?String(r.job_level_id):'', min_salary:String(r.min_salary), max_salary:String(r.max_salary), is_active:!!r.is_active})}}>Edit</Button><Button type="button" variant="ghost" onClick={()=>{if(confirm('Nonaktifkan grade ini?')) delGrade.mutate(r.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>))}</div>}
      </SectionCard>}

      {tab==='allowance-types' && <SectionCard title="Tipe Tunjangan" description="CRUD tipe tunjangan (ID integer).">
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-4 mb-4 items-end">
          <Field label="Kode" required><TextInput value={alw.code} onChange={e=>setAlw({...alw,code:e.target.value})} /></Field>
          <Field label="Nama" required><TextInput value={alw.name} onChange={e=>setAlw({...alw,name:e.target.value})} /></Field>
          <Field label="Kategori"><SelectInput value={alw.allowance_category} onChange={e=>setAlw({...alw,allowance_category:e.target.value as 'FIXED'|'VARIABLE'|'REIMBURSEMENT'})}><option value="FIXED">FIXED</option><option value="VARIABLE">VARIABLE</option><option value="REIMBURSEMENT">REIMBURSEMENT</option></SelectInput></Field>
          <div className="flex items-end gap-4 pb-1"><Toggle checked={alw.is_taxable} onChange={v=>setAlw({...alw,is_taxable:v})} label="Kena Pajak" /><Toggle checked={alw.is_active} onChange={v=>setAlw({...alw,is_active:v})} label="Aktif" /></div>
          <div className="md:col-span-2 xl:col-span-4 flex flex-wrap items-center gap-2 pt-1"><Button type="button" variant="primary" disabled={saveAlw.isPending} onClick={()=>{ setErr(null); if(!alw.code.trim()||!alw.name.trim()){setErr('Kode dan nama wajib diisi.'); return;} saveAlw.mutate() }}><Save className="h-4 w-4"/>{editingId?'Update':'Simpan'}</Button>{editingId && <Button type="button" variant="secondary" onClick={()=>{setEditingId(null); setErr(null); setAlw({code:'',name:'',allowance_category:'FIXED',is_taxable:true,is_active:true})}}>Batal</Button>}</div>
        </div>
        {allowanceTypes.isLoading ? <LoadingBlock label="Memuat..." /> : <div className="space-y-2">{list(allowanceTypes).map((r:any)=>(<div key={r.id} className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-semibold">{r.name}</span> <span className="text-[var(--text-secondary)]">({r.code}) • {r.allowance_category}</span></div><div className="flex items-center gap-2"><Badge tone={r.is_active?'success':'neutral'}>{r.is_active?'Aktif':'Nonaktif'}</Badge><Button type="button" variant="ghost" onClick={()=>{setEditingId(r.id); setErr(null); setOk(null); setAlw({code:r.code,name:r.name,allowance_category:r.allowance_category||'FIXED',is_taxable:!!r.is_taxable,is_active:!!r.is_active})}}>Edit</Button><Button type="button" variant="ghost" onClick={()=>{if(confirm('Nonaktifkan tipe tunjangan ini?')) delAlw.mutate(r.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>))}</div>}
      </SectionCard>}

      {tab==='commission-rules' && <SectionCard title="Aturan Komisi" description="CRUD aturan kelayakan komisi (ID integer).">
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-4 mb-4 items-end">
          <Field label="Kode" required><TextInput value={comm.code} onChange={e=>setComm({...comm,code:e.target.value})} /></Field>
          <Field label="Nama" required><TextInput value={comm.name} onChange={e=>setComm({...comm,name:e.target.value})} /></Field>
          <Field label="Role"><SelectInput value={comm.role_type} onChange={e=>setComm({...comm,role_type:e.target.value})}><option value="BC">BC</option><option value="OM">OM</option><option value="DOCTOR">DOCTOR</option><option value="THERAPIST">THERAPIST</option><option value="NURSE">NURSE</option><option value="HOS">HOS</option><option value="HOD">HOD</option><option value="NEW_STAR_CUSTOMER">NEW STAR CUSTOMER</option></SelectInput></Field>
          <Field label="Posisi (opsional)"><SelectInput value={comm.position_id} onChange={e=>setComm({...comm,position_id:e.target.value})}><option value="">Semua posisi</option>{list(positions).map((p:any)=><option key={p.id} value={p.id}>{p.name} ({p.code})</option>)}</SelectInput></Field>
          <Field label="Min Tenure (bln)"><TextInput type="number" min={0} value={comm.min_tenure_months} onChange={e=>setComm({...comm,min_tenure_months:e.target.value})} /></Field>
          <Field label="Min Target Amount"><TextInput type="number" min={0} value={comm.min_target_amount} onChange={e=>setComm({...comm,min_target_amount:e.target.value})} /></Field>
          <div className="flex items-end pb-1"><Toggle checked={comm.is_active} onChange={v=>setComm({...comm,is_active:v})} label="Aktif" /></div>
          <div className="md:col-span-2 xl:col-span-4 flex flex-wrap items-center gap-2 pt-1"><Button type="button" variant="primary" disabled={saveComm.isPending} onClick={()=>{ setErr(null); if(!comm.code.trim()||!comm.name.trim()){setErr('Kode dan nama wajib diisi.'); return;} saveComm.mutate() }}><Save className="h-4 w-4"/>{editingId?'Update':'Simpan'}</Button>{editingId && <Button type="button" variant="secondary" onClick={()=>{setEditingId(null); setErr(null); setComm({code:'',name:'',role_type:'BC',position_id:'',min_tenure_months:'0',min_target_amount:'0',is_active:true})}}>Batal</Button>}</div>
        </div>
        {commRules.isLoading ? <LoadingBlock label="Memuat..." /> : <div className="space-y-2">{list(commRules).map((r:any)=>(<div key={r.id} className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-semibold">{r.name}</span> <span className="text-[var(--text-secondary)]">({r.code}) • {r.role_type}</span>{r.position_name ? <span className="text-[var(--text-secondary)]"> • Posisi: {r.position_name}</span> : null}</div><div className="flex items-center gap-2"><Badge tone={r.is_active?'success':'neutral'}>{r.is_active?'Aktif':'Nonaktif'}</Badge><Button type="button" variant="ghost" onClick={()=>{setEditingId(r.id); setErr(null); setOk(null); setComm({code:r.code,name:r.name,role_type:r.role_type||'BC',position_id:r.position_id!=null?String(r.position_id):'',min_tenure_months:String(r.min_tenure_months??0),min_target_amount:String(r.min_target_amount??0),is_active:!!r.is_active})}}>Edit</Button><Button type="button" variant="ghost" onClick={()=>{if(confirm('Nonaktifkan aturan komisi ini?')) delComm.mutate(r.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>))}</div>}
      </SectionCard>}

      {tab==='termination-reasons' && <SectionCard title="Alasan Terminasi" description="CRUD alasan terminasi (ID integer).">
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-4 mb-4 items-end">
          <Field label="Kode" required><TextInput value={reason.code} onChange={e=>setReason({...reason,code:e.target.value})} /></Field>
          <Field label="Nama" required><TextInput value={reason.name} onChange={e=>setReason({...reason,name:e.target.value})} /></Field>
          <Field label="Kategori"><SelectInput value={reason.reason_category} onChange={e=>setReason({...reason,reason_category:e.target.value})}><option value="RESIGNATION">RESIGNATION</option><option value="TERMINATION">TERMINATION</option><option value="RETIREMENT">RETIREMENT</option><option value="MUTUAL">MUTUAL</option><option value="OTHER">OTHER</option></SelectInput></Field>
          <div className="flex items-end pb-1"><Toggle checked={reason.is_active} onChange={v=>setReason({...reason,is_active:v})} label="Aktif" /></div>
          <div className="md:col-span-2 xl:col-span-4 flex flex-wrap items-center gap-2 pt-1"><Button type="button" variant="primary" disabled={saveReason.isPending} onClick={()=>{ setErr(null); if(!reason.code.trim()||!reason.name.trim()){setErr('Kode dan nama wajib diisi.'); return;} saveReason.mutate() }}><Save className="h-4 w-4"/>{editingId?'Update':'Simpan'}</Button>{editingId && <Button type="button" variant="secondary" onClick={()=>{setEditingId(null); setErr(null); setReason({code:'',name:'',reason_category:'RESIGNATION',is_active:true})}}>Batal</Button>}</div>
        </div>
        {termReasons.isLoading ? <LoadingBlock label="Memuat..." /> : <div className="space-y-2">{list(termReasons).map((r:any)=>(<div key={r.id} className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"><div><span className="font-semibold">{r.name}</span> <span className="text-[var(--text-secondary)]">({r.code}) • {r.reason_category}</span></div><div className="flex items-center gap-2"><Badge tone={r.is_active?'success':'neutral'}>{r.is_active?'Aktif':'Nonaktif'}</Badge><Button type="button" variant="ghost" onClick={()=>{setEditingId(r.id); setErr(null); setOk(null); setReason({code:r.code,name:r.name,reason_category:r.reason_category||'OTHER',is_active:!!r.is_active})}}>Edit</Button><Button type="button" variant="ghost" onClick={()=>{if(confirm('Nonaktifkan alasan ini?')) delReason.mutate(r.id)}}><Trash2 className="h-4 w-4"/></Button></div></div>))}</div>}
      </SectionCard>}
    </div>
  )
}
