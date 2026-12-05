import { useEffect, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Save } from 'lucide-react'
import { Alert, Button, Field, SectionCard, SelectInput, TextInput, Toggle } from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { hrApi } from '../services/hrApi'
import type { Employee, EmployeePersonalDetail, EmployeeProfileBundle } from '../types/hr'
import { useBanks, useCompanies, useOutlets } from '../hooks/useHrQueries'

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
          <Field label="Foto Avatar (URL)"><TextInput value={emp.photo_url} onChange={(e) => setEmp({ ...emp, photo_url: e.target.value })} placeholder="https://.../avatar.jpg" /></Field>
          <Field label="Foto Identitas (URL)"><TextInput value={emp.image_url_person} onChange={(e) => setEmp({ ...emp, image_url_person: e.target.value })} placeholder="https://.../foto-resmi.jpg" /></Field>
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
    </div>
  )
}
