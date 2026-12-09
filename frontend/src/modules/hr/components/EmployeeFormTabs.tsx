import { useEffect, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Save, Trash2 } from 'lucide-react'
import { Alert, Badge, Button, Field, SectionCard, SelectInput, TextInput, Toggle } from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { hrApi } from '../services/hrApi'
import type { Employee, EmployeeFamily, EmployeePersonalDetail, EmployeeProfileBundle } from '../types/hr'
import { useBanks, useCompanies, useOutlets } from '../hooks/useHrQueries'
import { fileUrl } from '../utils/fileUrl'

const MAX_PHOTO_BYTES = 5 * 1024 * 1024
const ALLOWED_PHOTO_TYPES = ['image/jpeg', 'image/png', 'image/webp']

interface Props {
  selected: Employee | null
  profile: EmployeeProfileBundle | null | undefined
  onSaved: (employeeId: string) => void
}

const emptyEmp = {
  employee_number: '',
  company_id: '',
  home_outlet_id: '',
  full_name: '',
  legal_name: '',
  nickname: '',
  email: '',
  phone_number: '',
  photo_url: '',
  image_url_person: '',
  birth_date: '',
  gender: '',
  marital_status: 'SINGLE',
  employment_status: 'ACTIVE',
  joined_at: '',
  is_active: true,
}

const emptyPii = {
  nik: '', npwp: '', bpjs_kesehatan_no: '', bpjs_ketenagakerjaan_no: '',
  bank_id: '', bank_account_number: '', bank_account_name: '',
  emergency_contact_name: '', emergency_contact_phone: '',
}

export function EmployeeFormTabs({ selected, profile, onSaved }: Props) {
  const qc = useQueryClient()
  const companies = useCompanies()
  const outlets = useOutlets()
  const banks = useBanks()
  const [emp, setEmp] = useState(emptyEmp)
  const [pii, setPii] = useState(emptyPii)
  const [err, setErr] = useState<string | null>(null)
  const [ok, setOk] = useState<string | null>(null)

  useEffect(() => {
    if (selected) {
      setEmp({
        employee_number: selected.employee_number || '',
        company_id: String(selected.company_id || ''),
        home_outlet_id: selected.home_outlet_id ? String(selected.home_outlet_id) : '',
        full_name: selected.full_name || '',
        legal_name: selected.legal_name || '',
        nickname: selected.nickname || '',
        email: selected.email || '',
        phone_number: selected.phone_number || '',
        photo_url: selected.photo_url || '',
        image_url_person: selected.image_url_person || '',
        birth_date: selected.birth_date || '',
        gender: selected.gender || '',
        marital_status: selected.marital_status || 'SINGLE',
        employment_status: selected.employment_status || 'ACTIVE',
        joined_at: selected.joined_at || '',
        is_active: selected.is_active,
      })
    } else {
      setEmp(emptyEmp)
    }
  }, [selected])

  useEffect(() => {
    const d = profile?.personal_detail
    if (d) {
      setPii({
        nik: d.nik || '', npwp: d.npwp || '',
        bpjs_kesehatan_no: d.bpjs_kesehatan_no || '', bpjs_ketenagakerjaan_no: d.bpjs_ketenagakerjaan_no || '',
        bank_id: d.bank_id ? String(d.bank_id) : '',
        bank_account_number: d.bank_account_number || '', bank_account_name: d.bank_account_name || '',
        emergency_contact_name: d.emergency_contact_name || '', emergency_contact_phone: d.emergency_contact_phone || '',
      })
    } else {
      setPii(emptyPii)
    }
  }, [profile?.personal_detail])

  const saveEmp = useMutation({
    mutationFn: async () => {
      const payload: Partial<Employee> = {
        employee_number: emp.employee_number.trim(),
        company_id: Number(emp.company_id),
        home_outlet_id: emp.home_outlet_id ? Number(emp.home_outlet_id) : null,
        full_name: emp.full_name.trim(),
        legal_name: emp.legal_name || null,
        nickname: emp.nickname || null,
        email: emp.email || null,
        phone_number: emp.phone_number || null,
        photo_url: emp.photo_url || null,
        image_url_person: emp.image_url_person || null,
        birth_date: emp.birth_date || null,
        gender: (emp.gender || null) as Employee['gender'],
        marital_status: (emp.marital_status || null) as Employee['marital_status'],
        employment_status: emp.employment_status as Employee['employment_status'],
        joined_at: emp.joined_at || null,
        is_active: emp.is_active,
      }
      return selected ? hrApi.updateEmployee(selected.id, payload) : hrApi.createEmployee(payload)
    },
    onSuccess: (saved) => {
      setErr(null); setOk('Data karyawan berhasil disimpan.')
      void qc.invalidateQueries({ queryKey: ['hr-employees'] })
      void qc.invalidateQueries({ queryKey: ['hr-employee-profile', saved.id] })
      onSaved(saved.id)
    },
    onError: (e) => { setOk(null); setErr(extractErrorMessage(e, 'Gagal menyimpan data karyawan')) },
  })

  const [family, setFamily] = useState({ relation: 'CHILD', full_name: '', birth_date: '', nik: '', phone: '', is_tax_dependent: true, is_emergency_contact: false })
  const [editingFamily, setEditingFamily] = useState<string | null>(null)

  const savePii = useMutation({
    mutationFn: async () => {
      if (!selected) throw new Error('Pilih karyawan terlebih dahulu')
      const payload: Partial<EmployeePersonalDetail> = {
        nik: pii.nik || null, npwp: pii.npwp || null,
        bpjs_kesehatan_no: pii.bpjs_kesehatan_no || null, bpjs_ketenagakerjaan_no: pii.bpjs_ketenagakerjaan_no || null,
        bank_id: pii.bank_id ? Number(pii.bank_id) : null,
        bank_account_number: pii.bank_account_number || null, bank_account_name: pii.bank_account_name || null,
        emergency_contact_name: pii.emergency_contact_name || null, emergency_contact_phone: pii.emergency_contact_phone || null,
      }
      return hrApi.upsertPersonalDetail(selected.id, payload)
    },
    onSuccess: () => {
      setErr(null); setOk('Data PII & rekening berhasil disimpan (SSOT untuk Payroll).')
      void qc.invalidateQueries({ queryKey: ['hr-employee-profile', selected?.id] })
    },
    onError: (e) => { setOk(null); setErr(extractErrorMessage(e, 'Gagal menyimpan PII')) },
  })

  const saveFamily = useMutation({
    mutationFn: async () => {
      if (!selected) throw new Error('Pilih karyawan terlebih dahulu')
      const payload: Partial<EmployeeFamily> = {
        relation: family.relation as EmployeeFamily['relation'],
        full_name: family.full_name.trim(),
        birth_date: family.birth_date || null,
        nik: family.nik || null,
        phone: family.phone || null,
        is_tax_dependent: family.is_tax_dependent,
        is_emergency_contact: family.is_emergency_contact,
      }
      return editingFamily ? hrApi.updateFamily(selected.id, editingFamily, payload) : hrApi.createFamily(selected.id, payload)
    },
    onSuccess: () => {
      setErr(null); setOk(editingFamily ? 'Data keluarga diperbarui.' : 'Anggota keluarga ditambahkan.')
      setEditingFamily(null); setFamily({ relation:'CHILD', full_name:'', birth_date:'', nik:'', phone:'', is_tax_dependent:true, is_emergency_contact:false })
      void qc.invalidateQueries({ queryKey: ['hr-employee-profile', selected?.id] })
    },
    onError: (e) => { setOk(null); setErr(extractErrorMessage(e, 'Gagal menyimpan data keluarga')) },
  })
  const deleteFamily = useMutation({
    mutationFn: async (familyId: string) => { if (!selected) return; return hrApi.deleteFamily(selected.id, familyId) },
    onSuccess: () => { setOk('Data keluarga dihapus.'); void qc.invalidateQueries({ queryKey: ['hr-employee-profile', selected?.id] }) },
    onError: (e) => { setOk(null); setErr(extractErrorMessage(e, 'Gagal menghapus data keluarga')) },
  })

  const [uploadingPhoto, setUploadingPhoto] = useState<'avatar' | 'formal' | null>(null)
  const [clearingPhoto, setClearingPhoto] = useState<'avatar' | 'formal' | null>(null)

  const uploadPhoto = async (photoType: 'avatar' | 'formal', file: File | null) => {
    if (!file) return
    setErr(null); setOk(null)
    if (file.size > MAX_PHOTO_BYTES) {
      setErr('Ukuran foto maksimal 5MB. Pilih file yang lebih kecil.')
      return
    }
    if (file.type && !ALLOWED_PHOTO_TYPES.includes(file.type)) {
      setErr('Format foto harus JPG, PNG, atau WEBP.')
      return
    }
    setUploadingPhoto(photoType)
    try {
      if (selected) {
        const res = await hrApi.uploadPhoto(selected.id, photoType, file)
        if (photoType === 'avatar') setEmp((p) => ({ ...p, photo_url: res.url || p.photo_url }))
        else setEmp((p) => ({ ...p, image_url_person: res.url || p.image_url_person }))
        setOk(photoType === 'avatar' ? 'Foto avatar berhasil diunggah.' : 'Foto identitas berhasil diunggah.')
        await qc.invalidateQueries({ queryKey: ['hr-employee-profile', selected.id] })
        await qc.invalidateQueries({ queryKey: ['hr-employees'] })
        if (res?.employee) onSaved(res.employee.id)
      } else {
        const res = await hrApi.uploadPhotoFile(photoType, file)
        if (photoType === 'avatar') setEmp((p) => ({ ...p, photo_url: res.url }))
        else setEmp((p) => ({ ...p, image_url_person: res.url }))
        setOk(photoType === 'avatar' ? 'Foto avatar berhasil diunggah. URL foto akan ikut tersimpan saat Simpan Profil.' : 'Foto identitas berhasil diunggah. URL foto akan ikut tersimpan saat Simpan Profil.')
      }
    } catch (e) { setOk(null); setErr(extractErrorMessage(e, 'Gagal upload foto')) }
    finally { setUploadingPhoto(null) }
  }

  const removePhoto = async (photoType: 'avatar' | 'formal') => {
    setErr(null); setOk(null); setClearingPhoto(photoType)
    try {
      if (selected) {
        // Persist the removal immediately, keeping every other core field intact.
        const saved = await hrApi.updateEmployee(selected.id, {
          employee_number: selected.employee_number,
          company_id: selected.company_id,
          home_outlet_id: selected.home_outlet_id ?? null,
          full_name: selected.full_name,
          legal_name: selected.legal_name ?? null,
          nickname: selected.nickname ?? null,
          email: selected.email ?? null,
          phone_number: selected.phone_number ?? null,
          photo_url: photoType === 'avatar' ? null : selected.photo_url ?? null,
          image_url_person: photoType === 'formal' ? null : selected.image_url_person ?? null,
          birth_date: selected.birth_date ?? null,
          gender: selected.gender ?? null,
          marital_status: selected.marital_status ?? null,
          employment_status: selected.employment_status,
          joined_at: selected.joined_at ?? null,
          is_active: selected.is_active,
        })
        setEmp((p) => ({ ...p, photo_url: saved.photo_url || '', image_url_person: saved.image_url_person || '' }))
        setOk(photoType === 'avatar' ? 'Foto avatar dihapus.' : 'Foto identitas dihapus.')
        await qc.invalidateQueries({ queryKey: ['hr-employee-profile', selected.id] })
        await qc.invalidateQueries({ queryKey: ['hr-employees'] })
      } else {
        setEmp((p) => ({ ...p, ...(photoType === 'avatar' ? { photo_url: '' } : { image_url_person: '' }) }))
        setOk('Foto dihapus dari form. Simpan profil untuk menerapkan.')
      }
    } catch (e) { setOk(null); setErr(extractErrorMessage(e, 'Gagal menghapus foto')) }
    finally { setClearingPhoto(null) }
  }

  return (
    <div className="space-y-4">
      {err && <Alert tone="error" onClose={() => setErr(null)}>{err}</Alert>}
      {ok && <Alert tone="success" onClose={() => setOk(null)}>{ok}</Alert>}

      <SectionCard title={selected ? 'Edit Profil Karyawan' : 'Tambah Karyawan Baru'} description="Data inti karyawan (bukan PII sensitif).">
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          <Field label="NIK Karyawan (Employee No.)" required><TextInput value={emp.employee_number} onChange={(e) => setEmp({ ...emp, employee_number: e.target.value })} /></Field>
          <Field label="Nama Lengkap" required><TextInput value={emp.full_name} onChange={(e) => setEmp({ ...emp, full_name: e.target.value })} /></Field>
          <Field label="Nama Legal"><TextInput value={emp.legal_name} onChange={(e) => setEmp({ ...emp, legal_name: e.target.value })} /></Field>
          <Field label="Nama Panggilan"><TextInput value={emp.nickname} onChange={(e) => setEmp({ ...emp, nickname: e.target.value })} /></Field>
          <Field label="Email"><TextInput value={emp.email} onChange={(e) => setEmp({ ...emp, email: e.target.value })} placeholder="nama@clinic.com" /></Field>
          <Field label="No. HP"><TextInput value={emp.phone_number} onChange={(e) => setEmp({ ...emp, phone_number: e.target.value })} placeholder="08xxxxxxxxxx" /></Field>
          <Field label="Foto Profil / Avatar">
            <div className="space-y-2">
              {emp.photo_url ? (
                <img src={fileUrl(emp.photo_url)} alt="Foto profil" className="h-24 w-24 rounded-xl border border-[var(--border-card)] object-cover" />
              ) : (
                <div className="flex h-24 w-24 items-center justify-center rounded-xl border border-dashed border-[var(--border-card)] bg-[var(--bg-subtle)] text-[10px] text-[var(--text-secondary)]">Belum ada foto</div>
              )}
              <div className="flex flex-wrap items-center gap-2">
                <label className="inline-flex cursor-pointer items-center gap-2 rounded-lg border border-[var(--border-card)] bg-white px-3 py-2 text-sm font-medium text-[var(--text-primary)] hover:border-[var(--primary)]">
                  <input type="file" className="hidden" accept="image/jpeg,image/png,image/webp" disabled={uploadingPhoto==='avatar'} onChange={(e)=>{ const f=e.target.files?.[0]||null; void uploadPhoto('avatar', f); e.currentTarget.value=''; }} />
                  {uploadingPhoto==='avatar' ? 'Mengunggah...' : emp.photo_url ? 'Ganti Foto' : 'Pilih & Upload Foto'}
                </label>
                {emp.photo_url && <Button type="button" variant="ghost" disabled={clearingPhoto==='avatar'} onClick={() => void removePhoto('avatar')}>{clearingPhoto==='avatar' ? 'Menghapus...' : 'Hapus Foto'}</Button>}
              </div>
              <p className="text-xs text-[var(--text-secondary)]">JPG/PNG/WEBP maks 5MB. Bisa upload sebelum simpan karyawan baru.</p>
            </div>
          </Field>
          <Field label="Foto Formal Identitas">
            <div className="space-y-2">
              {emp.image_url_person ? (
                <img src={fileUrl(emp.image_url_person)} alt="Foto formal identitas" className="h-24 w-32 rounded-xl border border-[var(--border-card)] object-cover" />
              ) : (
                <div className="flex h-24 w-32 items-center justify-center rounded-xl border border-dashed border-[var(--border-card)] bg-[var(--bg-subtle)] text-[10px] text-[var(--text-secondary)]">Belum ada foto</div>
              )}
              <div className="flex flex-wrap items-center gap-2">
                <label className="inline-flex cursor-pointer items-center gap-2 rounded-lg border border-[var(--border-card)] bg-white px-3 py-2 text-sm font-medium text-[var(--text-primary)] hover:border-[var(--primary)]">
                  <input type="file" className="hidden" accept="image/jpeg,image/png,image/webp" disabled={uploadingPhoto==='formal'} onChange={(e)=>{ const f=e.target.files?.[0]||null; void uploadPhoto('formal', f); e.currentTarget.value=''; }} />
                  {uploadingPhoto==='formal' ? 'Mengunggah...' : emp.image_url_person ? 'Ganti Foto' : 'Pilih & Upload Foto'}
                </label>
                {emp.image_url_person && <Button type="button" variant="ghost" disabled={clearingPhoto==='formal'} onClick={() => void removePhoto('formal')}>{clearingPhoto==='formal' ? 'Menghapus...' : 'Hapus Foto'}</Button>}
              </div>
              <p className="text-xs text-[var(--text-secondary)]">JPG/PNG/WEBP maks 5MB. Bisa upload sebelum simpan karyawan baru.</p>
            </div>
          </Field>
          <Field label="Perusahaan" required>
            <SelectInput value={emp.company_id} onChange={(e) => setEmp({ ...emp, company_id: e.target.value })}>
              <option value="">Pilih perusahaan</option>
              {(companies.data ?? []).map((c) => <option key={String(c.id)} value={String(c.id)}>{c.name}</option>)}
            </SelectInput>
          </Field>
          <Field label="Cabang Homebase">
            <SelectInput value={emp.home_outlet_id} onChange={(e) => setEmp({ ...emp, home_outlet_id: e.target.value })}>
              <option value="">(Opsional)</option>
              {(outlets.data ?? []).map((o) => <option key={String(o.id)} value={String(o.id)}>[{o.code}] {o.name}</option>)}
            </SelectInput>
          </Field>
          <Field label="Tanggal Lahir"><TextInput type="date" value={emp.birth_date} onChange={(e) => setEmp({ ...emp, birth_date: e.target.value })} /></Field>
          <Field label="Jenis Kelamin">
            <SelectInput value={emp.gender} onChange={(e) => setEmp({ ...emp, gender: e.target.value })}>
              <option value="">-</option><option value="MALE">Laki-laki</option><option value="FEMALE">Perempuan</option><option value="OTHER">Lainnya</option>
            </SelectInput>
          </Field>
          <Field label="Status Pernikahan">
            <SelectInput value={emp.marital_status} onChange={(e) => setEmp({ ...emp, marital_status: e.target.value })}>
              <option value="SINGLE">Single</option><option value="MARRIED">Married</option><option value="DIVORCED">Divorced</option><option value="WIDOWED">Widowed</option>
            </SelectInput>
          </Field>
          <Field label="Status Kerja">
            <SelectInput value={emp.employment_status} onChange={(e) => setEmp({ ...emp, employment_status: e.target.value })}>
              {['ACTIVE','PROBATION','ON_LEAVE','RESIGNED','TERMINATED','RETIRED'].map((s) => <option key={s} value={s}>{s}</option>)}
            </SelectInput>
          </Field>
          <Field label="Tanggal Bergabung"><TextInput type="date" value={emp.joined_at} onChange={(e) => setEmp({ ...emp, joined_at: e.target.value })} /></Field>
          <div className="flex items-end"><Toggle checked={emp.is_active} onChange={(v) => setEmp({ ...emp, is_active: v })} label="Karyawan Aktif" description="Nonaktifkan untuk menyembunyikan dari operasi." /></div>
        </div>
        <div className="mt-4 flex justify-end">
          <Button variant="primary" disabled={saveEmp.isPending} onClick={() => { setErr(null); if (!emp.employee_number || !emp.full_name || !emp.company_id) { setErr('NIK karyawan, nama, dan perusahaan wajib diisi.'); return; } saveEmp.mutate(); }}>
            <Save className="h-4 w-4" />{saveEmp.isPending ? 'Menyimpan...' : 'Simpan Profil'}
          </Button>
        </div>
      </SectionCard>

      <SectionCard title="PII & Rekening (SSOT Payroll)" description="Data sensitif ini menjadi sumber tunggal untuk Payroll/Taxation (tanpa duplikasi).">
        {!selected ? <p className="text-sm text-[var(--text-secondary)]">Simpan profil karyawan terlebih dahulu untuk mengisi PII.</p> : (
          <>
            <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
              <Field label="NIK (KTP)"><TextInput value={pii.nik} onChange={(e) => setPii({ ...pii, nik: e.target.value })} /></Field>
              <Field label="NPWP"><TextInput value={pii.npwp} onChange={(e) => setPii({ ...pii, npwp: e.target.value })} /></Field>
              <Field label="BPJS Kesehatan"><TextInput value={pii.bpjs_kesehatan_no} onChange={(e) => setPii({ ...pii, bpjs_kesehatan_no: e.target.value })} /></Field>
              <Field label="BPJS Ketenagakerjaan"><TextInput value={pii.bpjs_ketenagakerjaan_no} onChange={(e) => setPii({ ...pii, bpjs_ketenagakerjaan_no: e.target.value })} /></Field>
              <Field label="Bank">
                <SelectInput value={pii.bank_id} onChange={(e) => setPii({ ...pii, bank_id: e.target.value })}>
                  <option value="">Pilih bank</option>
                  {(banks.data ?? []).map((b) => <option key={String(b.id)} value={String(b.id)}>{b.name || b.bank_code}</option>)}
                </SelectInput>
              </Field>
              <Field label="No. Rekening"><TextInput value={pii.bank_account_number} onChange={(e) => setPii({ ...pii, bank_account_number: e.target.value })} /></Field>
              <Field label="Nama Pemilik Rekening"><TextInput value={pii.bank_account_name} onChange={(e) => setPii({ ...pii, bank_account_name: e.target.value })} /></Field>
              <Field label="Kontak Darurat (Nama)"><TextInput value={pii.emergency_contact_name} onChange={(e) => setPii({ ...pii, emergency_contact_name: e.target.value })} /></Field>
              <Field label="Kontak Darurat (Telepon)"><TextInput value={pii.emergency_contact_phone} onChange={(e) => setPii({ ...pii, emergency_contact_phone: e.target.value })} /></Field>
            </div>
            <div className="mt-4 flex justify-end">
              <Button variant="secondary" disabled={savePii.isPending} onClick={() => savePii.mutate()}>
                <Save className="h-4 w-4" />{savePii.isPending ? 'Menyimpan...' : 'Simpan PII & Rekening'}
              </Button>
            </div>
          </>
        )}
      </SectionCard>

      <SectionCard title="Data Keluarga & Tanggungan" description="Daftar anggota keluarga (untuk PTKP, kontak darurat, dan profil karyawan).">
        {!selected ? <p className="text-sm text-[var(--text-secondary)]">Simpan profil karyawan terlebih dahulu untuk mengelola data keluarga.</p> : (
          <div className="space-y-4">
            <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-4">
              <Field label="Nama Lengkap" required><TextInput value={family.full_name} onChange={(e)=>setFamily({...family, full_name:e.target.value})} /></Field>
              <Field label="Hubungan"><SelectInput value={family.relation} onChange={(e)=>setFamily({...family, relation:e.target.value})}><option value="SPOUSE">Pasangan (Spouse)</option><option value="CHILD">Anak (Child)</option><option value="PARENT">Orang Tua (Parent)</option><option value="SIBLING">Saudara (Sibling)</option><option value="OTHER">Lainnya</option></SelectInput></Field>
              <Field label="NIK"><TextInput value={family.nik} onChange={(e)=>setFamily({...family, nik:e.target.value})} /></Field>
              <Field label="Tanggal Lahir"><TextInput type="date" value={family.birth_date} onChange={(e)=>setFamily({...family, birth_date:e.target.value})} /></Field>
              <Field label="No. Telepon"><TextInput value={family.phone} onChange={(e)=>setFamily({...family, phone:e.target.value})} placeholder="08xxxxxxxxxx" /></Field>
              <div className="flex items-end"><Toggle checked={family.is_tax_dependent} onChange={(v)=>setFamily({...family, is_tax_dependent:v})} label="Tanggungan PTKP" description="Masuk hitungan PTKP (maks 3)." /></div>
              <div className="flex items-end"><Toggle checked={family.is_emergency_contact} onChange={(v)=>setFamily({...family, is_emergency_contact:v})} label="Kontak Darurat" description="Prioritas saat kondisi darurat." /></div>
              <div className="flex items-end gap-2"><Button variant="primary" disabled={saveFamily.isPending} onClick={()=>{ if(!family.full_name.trim()){ setErr('Nama anggota keluarga wajib diisi.'); return; } saveFamily.mutate() }}><Save className="h-4 w-4"/>{editingFamily ? 'Update' : 'Tambah'}</Button>{editingFamily && <Button variant="secondary" onClick={()=>{ setEditingFamily(null); setFamily({relation:'CHILD',full_name:'',birth_date:'',nik:'',phone:'',is_tax_dependent:true,is_emergency_contact:false}) }}>Batal</Button>}</div>
            </div>
            <div className="space-y-2">{(profile?.families ?? []).map((f)=> (
              <div key={f.id} className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm">
                <div className="space-y-0.5">
                  <div className="flex flex-wrap items-center gap-2"><span className="font-semibold text-[var(--text-primary)]">{f.full_name}</span><Badge tone="neutral">{f.relation}</Badge>{f.is_tax_dependent && <Badge tone="info">Tanggungan PTKP</Badge>}{f.is_emergency_contact && <Badge tone="warning">Kontak Darurat</Badge>}</div>
                  <p className="text-[var(--text-secondary)]">NIK: {f.nik || '-'} • Lahir: {f.birth_date || '-'} • Telp: {f.phone || '-'}</p>
                </div>
                <div className="flex gap-2"><Button variant="ghost" onClick={()=>{ setEditingFamily(f.id); setFamily({ relation:f.relation, full_name:f.full_name, birth_date:f.birth_date||'', nik:f.nik||'', phone:f.phone||'', is_tax_dependent:!!f.is_tax_dependent, is_emergency_contact:!!f.is_emergency_contact }) }}>Edit</Button><Button variant="ghost" onClick={()=>{ if(confirm('Hapus data keluarga ini?')) deleteFamily.mutate(f.id) }}><Trash2 className="h-4 w-4"/></Button></div>
              </div>
            ))}{(profile?.families ?? []).length === 0 && <p className="text-sm text-[var(--text-secondary)]">Belum ada data keluarga.</p>}</div>
            {profile?.recommended_ptkp && <p className="text-xs text-[var(--text-secondary)]">Rekomendasi PTKP: <span className="font-semibold">{profile.recommended_ptkp}</span></p>}
          </div>
        )}
      </SectionCard>
    </div>
  )
}
