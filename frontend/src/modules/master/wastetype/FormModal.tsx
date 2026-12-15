import { useMutation } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { extractErrorMessage } from '../../../api/client'
import { Alert, Button, Field, SelectInput, TextArea, TextInput, Toggle } from '../../catalog/ui'
import { Modal } from '../../purchasing/components'
import { wastetypeApi } from './api'
import type { CreateWasteTypePayload, WasteType } from './types'

export const WASTE_CLASS_OPTIONS: Array<{ value: string; label: string }> = [
  { value: 'B3', label: 'Limbah B3' },
  { value: 'MEDICAL', label: 'Limbah Medis' },
  { value: 'NON_B3', label: 'Non-B3' },
  { value: 'SHARP', label: 'Benda Tajam' },
  { value: 'LIQUID', label: 'Limbah Cair' },
  { value: 'OTHER', label: 'Lainnya' },
]

export const HAZARD_CLASSIFICATION_OPTIONS: Array<{ value: string; label: string }> = [
  { value: 'INFECTIOUS', label: 'Infeksius' },
  { value: 'SHARPS', label: 'Benda Tajam' },
  { value: 'PHARMACEUTICAL', label: 'Sediaan Farmasi' },
  { value: 'CONTAMINATED_PACKAGING', label: 'Kemasan Terkontaminasi' },
  { value: 'CHEMICAL', label: 'Bahan Kimia' },
  { value: 'GENERAL_MEDICAL', label: 'Limbah Medis Umum' },
]

function emptyForm(): CreateWasteTypePayload {
  return {
    code: '',
    name: '',
    waste_class: 'B3',
    hazard_classification: 'INFECTIOUS',
    max_storage_days: 90,
    default_unit_code: 'KG',
    handling_instructions: '',
    is_active: true,
  }
}

function toForm(item: WasteType): CreateWasteTypePayload {
  return {
    code: item.code,
    name: item.name,
    waste_class: item.waste_class || 'B3',
    hazard_classification: item.hazard_classification || 'INFECTIOUS',
    max_storage_days: item.max_storage_days ?? 90,
    default_unit_code: item.default_unit_code || 'KG',
    handling_instructions: item.handling_instructions ?? '',
    is_active: item.is_active,
  }
}

interface WasteTypeFormModalProps {
  item: WasteType | null
  onClose: () => void
  onSaved: (message: string) => void
}

export function WasteTypeFormModal({ item, onClose, onSaved }: WasteTypeFormModalProps) {
  const isEdit = Boolean(item)
  const [form, setForm] = useState<CreateWasteTypePayload>(() => (item ? toForm(item) : emptyForm()))
  const [error, setError] = useState<string | null>(null)

  const saveMutation = useMutation({
    mutationFn: () => {
      const payload: CreateWasteTypePayload = {
        ...form,
        code: form.code.trim().toUpperCase(),
        name: form.name.trim(),
        default_unit_code: form.default_unit_code.trim().toUpperCase(),
        handling_instructions: form.handling_instructions.trim(),
        max_storage_days: Number(form.max_storage_days),
      }
      if (!payload.code) throw new Error('Kode jenis limbah wajib diisi.')
      if (!payload.name) throw new Error('Nama jenis limbah wajib diisi.')
      if (!Number.isFinite(payload.max_storage_days) || payload.max_storage_days < 1) {
        throw new Error('Maksimal hari simpan minimal 1 hari.')
      }
      if (!payload.default_unit_code) throw new Error('Satuan default wajib diisi.')
      return item ? wastetypeApi.update(item.id, payload) : wastetypeApi.create(payload)
    },
    onSuccess: () => onSaved(isEdit ? 'Jenis limbah B3 berhasil diperbarui.' : 'Jenis limbah B3 berhasil ditambahkan.'),
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan jenis limbah B3')),
  })

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    saveMutation.mutate()
  }

  return (
    <Modal
      title={isEdit ? 'Ubah Jenis Limbah B3' : 'Tambah Jenis Limbah B3'}
      description="Lengkapi klasifikasi limbah sesuai aturan KLHK. Batas simpan dipakai untuk menghitung tenggat TPS."
      onClose={onClose}
      width="max-w-2xl"
      footer={
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose} disabled={saveMutation.isPending}>
            Batal
          </Button>
          <Button variant="primary" form="waste-type-form" type="submit" disabled={saveMutation.isPending}>
            {saveMutation.isPending ? 'Menyimpan...' : 'Simpan Data'}
          </Button>
        </div>
      }
    >
      <form id="waste-type-form" onSubmit={handleSubmit} className="space-y-4">
        {error && <Alert tone="error" onClose={() => setError(null)}>{error}</Alert>}
        <div className="grid gap-4 md:grid-cols-2">
          <Field label="Kode Jenis Limbah" htmlFor="field-waste-code" required hint="Contoh: A337-1 atau B104d">
            <TextInput
              id="field-waste-code"
              required
              maxLength={30}
              value={form.code}
              onChange={(e) => setForm((prev) => ({ ...prev, code: e.target.value }))}
              placeholder="Kode klasifikasi KLHK"
            />
          </Field>
          <Field label="Nama Jenis Limbah" htmlFor="field-waste-name" required>
            <TextInput
              id="field-waste-name"
              required
              maxLength={150}
              value={form.name}
              onChange={(e) => setForm((prev) => ({ ...prev, name: e.target.value }))}
              placeholder="Nama jenis limbah B3"
            />
          </Field>
          <Field label="Kelas Limbah" htmlFor="field-waste-class">
            <SelectInput
              id="field-waste-class"
              value={form.waste_class}
              onChange={(e) => setForm((prev) => ({ ...prev, waste_class: e.target.value }))}
            >
              {WASTE_CLASS_OPTIONS.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Klasifikasi Bahaya" htmlFor="field-hazard-classification" required>
            <SelectInput
              id="field-hazard-classification"
              required
              value={form.hazard_classification}
              onChange={(e) => setForm((prev) => ({ ...prev, hazard_classification: e.target.value }))}
            >
              {HAZARD_CLASSIFICATION_OPTIONS.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Maksimal Hari Simpan" htmlFor="field-max-storage-days" required hint="Batas penyimpanan di TPS sesuai regulasi">
            <TextInput
              id="field-max-storage-days"
              type="number"
              min={1}
              required
              value={form.max_storage_days}
              onChange={(e) => setForm((prev) => ({ ...prev, max_storage_days: Number(e.target.value) }))}
            />
          </Field>
          <Field label="Satuan Default" htmlFor="field-default-unit-code" required hint="Contoh: KG, LITER, PCS">
            <TextInput
              id="field-default-unit-code"
              required
              maxLength={20}
              value={form.default_unit_code}
              onChange={(e) => setForm((prev) => ({ ...prev, default_unit_code: e.target.value }))}
              placeholder="KG"
            />
          </Field>
        </div>
        <Field label="Instruksi Penanganan" htmlFor="field-handling-instructions" hint="Panduan singkat penanganan dan pengemasan limbah">
          <TextArea
            id="field-handling-instructions"
            rows={3}
            maxLength={2000}
            value={form.handling_instructions}
            onChange={(e) => setForm((prev) => ({ ...prev, handling_instructions: e.target.value }))}
            placeholder="Contoh: Kemas dalam kantong kuning biohazard, ikat rapat, simpan di rak terpisah."
          />
        </Field>
        <Toggle
          checked={form.is_active}
          onChange={(next) => setForm((prev) => ({ ...prev, is_active: next }))}
          label="Status Aktif"
          description="Jenis limbah nonaktif tidak muncul pada pilihan transaksi baru."
        />
      </form>
    </Modal>
  )
}
