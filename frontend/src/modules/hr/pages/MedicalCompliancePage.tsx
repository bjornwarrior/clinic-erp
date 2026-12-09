import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2, Search, ShieldCheck, Stethoscope } from 'lucide-react'
import { Alert, Button, EmptyState, Field, LoadingBlock, PageHeader, SectionCard, SelectInput, TextInput, Toggle } from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { MedicalLicenseBadge } from '../components/MedicalLicenseBadge'
import { PractitionerQuotaCard } from '../components/PractitionerQuotaCard'
import { useDebouncedValue, useMedicalPractitioners, useOutlets, useSpecialties } from '../hooks/useHrQueries'
import { hrApi } from '../services/hrApi'

export function MedicalCompliancePage() {
  const qc = useQueryClient()
  const [search, setSearch] = useState('')
  const debouncedSearch = useDebouncedValue(search, 350)
  const [licenseStatus, setLicenseStatus] = useState('')
  const practitioners = useMedicalPractitioners({ search: debouncedSearch.trim() || undefined, status: licenseStatus || undefined })
  const outlets = useOutlets()
  const specialties = useSpecialties()
  const [selectedId, setSelectedId] = useState('')
  const [banner, setBanner] = useState<string | null>(null)
  const [err, setErr] = useState<string | null>(null)

  const [form, setForm] = useState({ str_number: '', str_expiry_date: '', sip_number: '', sip_expiry_date: '', specialty_id: '', is_doctor: true, is_therapist: false })
  const [quota, setQuota] = useState({ outlet_id: '', max_daily_slots: '10', day_of_week: '', start_time: '', end_time: '' })


  const saveMedical = useMutation({
    mutationFn: () => hrApi.upsertMedicalDetail(selectedId, {
      str_number: form.str_number || null,
      str_expiry_date: form.str_expiry_date || null, // NULL = STR seumur hidup
      sip_number: form.sip_number || null,
      sip_expiry_date: form.sip_expiry_date || null,
      specialty_id: form.specialty_id ? Number(form.specialty_id) : null,
      is_doctor: form.is_doctor, is_therapist: form.is_therapist,
    }),
    onSuccess: () => { setBanner('Data STR/SIP berhasil disimpan. Validasi: SIP <= STR (jika STR berakhir).'); void qc.invalidateQueries({ queryKey: ['hr-medical-practitioners'] }) },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal menyimpan data medis (cek aturan STR/SIP)')),
  })

  const saveQuota = useMutation({
    mutationFn: () => hrApi.createScheduleConfig({
      employee_id: selectedId, outlet_id: Number(quota.outlet_id),
      max_daily_slots: Number(quota.max_daily_slots || 0),
      day_of_week: quota.day_of_week === '' ? null : Number(quota.day_of_week),
      start_time: quota.start_time || null, end_time: quota.end_time || null, is_active: true,
    }),
    onSuccess: () => { setBanner('Kuota/jadwal praktik berhasil ditambahkan.'); void qc.invalidateQueries({ queryKey: ['hr-schedule-configs', selectedId] }) },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal menambah kuota praktik')),
  })

  // lazy-load configs for selected practitioner
  const configsQuery = useMutation({ mutationFn: () => hrApi.listScheduleConfigs({ employee_id: selectedId }) })
  const [configs, setConfigs] = useState<import('../types/hr').PractitionerScheduleConfig[]>([])
  const loadConfigs = () => { if (!selectedId) return; configsQuery.mutate(undefined, { onSuccess: (d) => setConfigs(d) }) }

  const removeConfig = useMutation({
    mutationFn: (id: string) => hrApi.deleteScheduleConfig(id),
    onSuccess: () => { setBanner('Aturan kuota dihapus.'); loadConfigs() },
    onError: (e) => setErr(extractErrorMessage(e, 'Gagal menghapus kuota')),
  })

  return (
    <div className="space-y-5">
      <PageHeader eyebrow="HR & Attendance" title="Medical Compliance" description="Pantau STR/SIP dokter & terapis, masa berlaku, dan kuota praktik per cabang (floating doctor ready)." />

      {err && <Alert tone="error" onClose={() => setErr(null)}>{err}</Alert>}
      {banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}

      <div className="grid gap-5 xl:grid-cols-[1.1fr_0.9fr]">
        <SectionCard title="Daftar Praktisi & Status Lisensi" description="Badge merah = SIP kedaluwarsa / kritis. STR seumur hidup diizinkan (expiry NULL).">
          <div className="mb-3 grid gap-2 md:grid-cols-[1fr_220px]">
            <div className="relative">
              <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
              <TextInput
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="Cari nama / NIP / nomor STR / nomor SIP..."
                className="pl-9 pr-9"
              />
              {practitioners.isFetching && <Loader2 className="pointer-events-none absolute right-3 top-1/2 h-4 w-4 -translate-y-1/2 animate-spin text-[var(--text-secondary)]" />}
            </div>
            <SelectInput value={licenseStatus} onChange={(e) => setLicenseStatus(e.target.value)}>
              <option value="">Semua Status STR / SIP</option>
              <option value="VALID">Aktif / Valid</option>
              <option value="EXPIRING_SOON">Segera Kedaluwarsa</option>
              <option value="EXPIRED">Kedaluwarsa</option>
              <option value="MISSING">Belum Lengkap / Tidak Ada</option>
            </SelectInput>
          </div>
          {practitioners.isLoading ? <LoadingBlock label="Memuat praktisi..." /> : (practitioners.data ?? []).length === 0 ? (
            <EmptyState icon={Stethoscope} title="Tidak ada praktisi yang cocok" description={search.trim() || licenseStatus ? 'Ubah kata kunci atau filter status STR/SIP untuk melihat data lain.' : 'Isi detail STR/SIP pada karyawan berperan dokter/terapis.'} />
          ) : (
            <div className="space-y-2">
              {(practitioners.data ?? []).map((p) => (
                <button key={p.id} type="button" onClick={() => { setSelectedId(p.employee_id); setForm({ str_number: p.str_number || '', str_expiry_date: p.str_expiry_date || '', sip_number: p.sip_number || '', sip_expiry_date: p.sip_expiry_date || '', specialty_id: p.specialty_id ? String(p.specialty_id) : '', is_doctor: p.is_doctor, is_therapist: p.is_therapist }); setConfigs([]); }} className={`w-full rounded-xl border px-3 py-3 text-left transition ${selectedId === p.employee_id ? 'border-[var(--primary)] bg-[var(--primary-soft-bg)]' : 'border-[var(--border-card)] hover:border-[var(--primary)]/50'}`}>
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div>
                      <p className="text-sm font-semibold text-[var(--text-primary)]">{p.employee_name || 'Praktisi'} <span className="font-mono text-[11px] text-[var(--text-secondary)]">{p.employee_number || ''}</span></p>
                      <p className="text-xs text-[var(--text-secondary)]">{p.specialty_name || 'Tanpa spesialisasi'} • SIP: {p.sip_number || '-'} (exp: {p.sip_expiry_date || '-'})</p>
                    </div>
                    <MedicalLicenseBadge detail={p} />
                  </div>
                </button>
              ))}
            </div>
          )}
        </SectionCard>

        <div className="space-y-4">
          <SectionCard title="Form STR / SIP" description="Aturan: SIP wajib <= STR. STR boleh kosong masa berlaku (seumur hidup).">
            {!selectedId ? <p className="text-sm text-[var(--text-secondary)]">Pilih praktisi di kiri.</p> : (
              <div className="space-y-3">
                <div className="grid gap-3 md:grid-cols-2">
                  <Field label="Nomor STR"><TextInput value={form.str_number} onChange={(e) => setForm({ ...form, str_number: e.target.value })} /></Field>
                  <Field label="Masa Berlaku STR (kosong = seumur hidup)"><TextInput type="date" value={form.str_expiry_date} onChange={(e) => setForm({ ...form, str_expiry_date: e.target.value })} /></Field>
                  <Field label="Nomor SIP"><TextInput value={form.sip_number} onChange={(e) => setForm({ ...form, sip_number: e.target.value })} /></Field>
                  <Field label="Masa Berlaku SIP"><TextInput type="date" value={form.sip_expiry_date} onChange={(e) => setForm({ ...form, sip_expiry_date: e.target.value })} /></Field>
                  <Field label="Spesialisasi">
                    <SelectInput value={form.specialty_id} onChange={(e) => setForm({ ...form, specialty_id: e.target.value })}>
                      <option value="">(Opsional)</option>
                      {(specialties.data ?? []).map((s) => <option key={String(s.id)} value={String(s.id)}>{s.name}</option>)}
                    </SelectInput>
                  </Field>
                  <div className="flex items-end gap-4">
                    <Toggle checked={form.is_doctor} onChange={(v) => setForm({ ...form, is_doctor: v })} label="Dokter" />
                    <Toggle checked={form.is_therapist} onChange={(v) => setForm({ ...form, is_therapist: v })} label="Terapis" />
                  </div>
                </div>
                <div className="flex justify-end"><Button variant="primary" disabled={saveMedical.isPending} onClick={() => saveMedical.mutate()}><ShieldCheck className="h-4 w-4" />Simpan STR/SIP</Button></div>
              </div>
            )}
          </SectionCard>

          <SectionCard title="Kuota Praktik per Cabang" description="Atur slot harian & jam praktik (mendukung dokter perbantuan/floating)." actions={selectedId ? <Button variant="secondary" onClick={loadConfigs}>Muat Kuota</Button> : undefined}>
            {!selectedId ? <p className="text-sm text-[var(--text-secondary)]">Pilih praktisi untuk mengatur kuota.</p> : (
              <div className="space-y-3">
                <div className="grid gap-3 md:grid-cols-2">
                  <Field label="Cabang"><SelectInput value={quota.outlet_id} onChange={(e) => setQuota({ ...quota, outlet_id: e.target.value })}><option value="">Pilih cabang</option>{(outlets.data ?? []).map((o) => <option key={String(o.id)} value={String(o.id)}>[{o.code}] {o.name}</option>)}</SelectInput></Field>
                  <Field label="Maks. Slot / Hari"><TextInput type="number" value={quota.max_daily_slots} onChange={(e) => setQuota({ ...quota, max_daily_slots: e.target.value })} /></Field>
                  <Field label="Hari (opsional)"><SelectInput value={quota.day_of_week} onChange={(e) => setQuota({ ...quota, day_of_week: e.target.value })}><option value="">Semua hari</option>{['Minggu','Senin','Selasa','Rabu','Kamis','Jumat','Sabtu'].map((d, i) => <option key={d} value={String(i)}>{d}</option>)}</SelectInput></Field>
                  <div className="grid grid-cols-2 gap-2">
                    <Field label="Mulai"><TextInput type="time" value={quota.start_time} onChange={(e) => setQuota({ ...quota, start_time: e.target.value })} /></Field>
                    <Field label="Selesai"><TextInput type="time" value={quota.end_time} onChange={(e) => setQuota({ ...quota, end_time: e.target.value })} /></Field>
                  </div>
                </div>
                <div className="flex justify-end"><Button variant="secondary" disabled={saveQuota.isPending} onClick={() => { if (!quota.outlet_id) { setErr('Pilih cabang untuk kuota.'); return; } saveQuota.mutate() }}>Tambah Kuota</Button></div>
                <div className="grid gap-3 md:grid-cols-2">{configs.map((c) => <PractitionerQuotaCard key={c.id} config={c} canEdit onDelete={(id) => removeConfig.mutate(id)} />)}</div>
              </div>
            )}
          </SectionCard>
        </div>
      </div>
    </div>
  )
}
