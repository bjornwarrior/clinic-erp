import { useMutation } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { extractErrorMessage } from '../../../api/client'
import { Alert, Button, Field, TextArea, TextInput, Toggle } from '../../catalog/ui'
import { Modal } from '../../purchasing/components'
import { wasteContainerTypeApi } from './api'
import type { CreateWasteContainerTypePayload, WasteContainerType } from './types'

function emptyForm(): CreateWasteContainerTypePayload {
  return {
    code: '',
    name: '',
    description: '',
    is_active: true,
  }
}

function toForm(item: WasteContainerType): CreateWasteContainerTypePayload {
  return {
    code: item.code,
    name: item.name,
    description: item.description ?? '',
    is_active: item.is_active,
  }
}

interface ContainerTypeFormModalProps {
  item: WasteContainerType | null
  onClose: () => void
  onSaved: (message: string) => void
}

export function ContainerTypeFormModal({ item, onClose, onSaved }: ContainerTypeFormModalProps) {
  const isEdit = Boolean(item)
  const [form, setForm] = useState<CreateWasteContainerTypePayload>(() => (item ? toForm(item) : emptyForm()))
  const [error, setError] = useState<string | null>(null)

  const saveMutation = useMutation({
    mutationFn: () => {
      const payload: CreateWasteContainerTypePayload = {
        ...form,
        code: form.code.trim().toUpperCase().replace(/\s+/g, '_'),
        name: form.name.trim(),
        description: form.description.trim(),
      }
      if (!payload.code) throw new Error('Kode kemasan wajib diisi.')
      if (!payload.name) throw new Error('Nama kemasan wajib diisi.')
      return item ? wasteContainerTypeApi.update(item.id, payload) : wasteContainerTypeApi.create(payload)
    },
    onSuccess: () => onSaved(isEdit ? 'Kemasan TPS berhasil diperbarui.' : 'Kemasan TPS berhasil ditambahkan.'),
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan kemasan TPS')),
  })

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    saveMutation.mutate()
  }

  return (
    <Modal
      title={isEdit ? 'Ubah Kemasan TPS' : 'Tambah Kemasan TPS'}
      description="Kelola wadah atau kemasan yang digunakan untuk menyimpan limbah B3 di Tempat Penyimpanan Sementara."
      onClose={onClose}
      width="max-w-xl"
      footer={
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose} disabled={saveMutation.isPending}>
            Batal
          </Button>
          <Button variant="primary" form="waste-container-type-form" type="submit" disabled={saveMutation.isPending}>
            {saveMutation.isPending ? 'Menyimpan...' : 'Simpan Data'}
          </Button>
        </div>
      }
    >
      <form id="waste-container-type-form" onSubmit={handleSubmit} className="space-y-4">
        {error && <Alert tone="error" onClose={() => setError(null)}>{error}</Alert>}
        <div className="grid gap-4 md:grid-cols-2">
          <Field label="Kode Kemasan" htmlFor="field-container-code" required hint="Contoh: KANTONG_KUNING">
            <TextInput
              id="field-container-code"
              required
              maxLength={40}
              value={form.code}
              onChange={(e) => setForm((prev) => ({ ...prev, code: e.target.value }))}
              placeholder="Kode kemasan"
            />
          </Field>
          <Field label="Nama Kemasan" htmlFor="field-container-name" required>
            <TextInput
              id="field-container-name"
              required
              maxLength={120}
              value={form.name}
              onChange={(e) => setForm((prev) => ({ ...prev, name: e.target.value }))}
              placeholder="Nama kemasan TPS"
            />
          </Field>
        </div>
        <Field label="Deskripsi" htmlFor="field-container-description">
          <TextArea
            id="field-container-description"
            rows={3}
            maxLength={1000}
            value={form.description}
            onChange={(e) => setForm((prev) => ({ ...prev, description: e.target.value }))}
            placeholder="Fungsi dan bahan kemasan"
          />
        </Field>
        <Toggle
          checked={form.is_active}
          onChange={(next) => setForm((prev) => ({ ...prev, is_active: next }))}
          label="Status Aktif"
          description="Kemasan nonaktif tidak muncul pada pilihan pencatatan timbulan baru."
        />
      </form>
    </Modal>
  )
}
