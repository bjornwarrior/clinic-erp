// Formulir master kurir & logistik.
import { useMutation, useQuery } from '@tanstack/react-query'
import { Check, Minus, X } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { extractErrorMessage } from '../../../api/client'
import { outletApi } from '../outlet/api'
import { courierApi } from './api'
import type { CreateCourierPayload, Courier } from './types'

interface FieldToggleProps {
  checked: boolean
  indeterminate?: boolean
  onChange: () => void
  label: string
}

function FieldToggle({ checked, indeterminate = false, onChange, label }: FieldToggleProps) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={indeterminate ? 'mixed' : checked}
      aria-label={label}
      onClick={onChange}
      className={'relative inline-flex h-6 w-11 shrink-0 items-center rounded-full border transition-colors ' + ((checked || indeterminate) ? 'border-[var(--primary)] bg-[var(--primary)]' : 'border-[var(--border-card)] bg-[var(--bg-muted)]')}
    >
      <span className={'inline-flex h-4 w-4 items-center justify-center rounded-full bg-white text-[var(--primary)] shadow-xs transition-transform ' + ((checked || indeterminate) ? 'translate-x-5' : 'translate-x-1')}>
        {indeterminate && <Minus className="h-2.5 w-2.5 stroke-[3]" />}
        {!indeterminate && checked && <Check className="h-2.5 w-2.5 stroke-[3]" />}
      </span>
    </button>
  )
}

function emptyForm(): CreateCourierPayload {
  return {
    code: '',
    name: '',
    courier_type: 'EXTERNAL',
    contact_person_name: null,
    phone_number: null,
    email_address: null,
    driver_name: null,
    driver_phone: null,
    vehicle_plate_number: null,
    vehicle_type: null,
    outlet_id: null,
    is_active: true,
  }
}

function toForm(item: Courier): CreateCourierPayload {
  return {
    code: item.code,
    name: item.name,
    courier_type: item.courier_type,
    contact_person_name: item.contact_person_name,
    phone_number: item.phone_number,
    email_address: item.email_address,
    driver_name: item.driver_name,
    driver_phone: item.driver_phone,
    vehicle_plate_number: item.vehicle_plate_number,
    vehicle_type: item.vehicle_type,
    outlet_id: item.outlet_id,
    is_active: item.is_active,
  }
}

function normalizeText(value: string): string | null {
  const trimmed = value.trim()
  return trimmed === '' ? null : trimmed
}

interface CourierFormModalProps {
  item: Courier | null
  onClose: () => void
  onSaved: (message: string) => void
}

export function CourierFormModal({ item, onClose, onSaved }: CourierFormModalProps) {
  const isEdit = Boolean(item)
  const [form, setForm] = useState<CreateCourierPayload>(() => (item ? toForm(item) : emptyForm()))
  const [error, setError] = useState<string | null>(null)

  const outletsQuery = useQuery({
    queryKey: ['courier-outlet-options'],
    queryFn: () => outletApi.list({ page: 1, limit: 100, is_active: true }),
    staleTime: 5 * 60 * 1000,
  })
  const outlets = outletsQuery.data?.data ?? []

  const isInternal = form.courier_type === 'INTERNAL'

  const saveMutation = useMutation({
    mutationFn: () => {
      const payload: CreateCourierPayload = isInternal
        ? { ...form }
        : {
            ...form,
            driver_name: null,
            driver_phone: null,
            vehicle_plate_number: null,
            vehicle_type: null,
          }
      return item ? courierApi.update(item.id, payload) : courierApi.create(payload)
    },
    onSuccess: () => onSaved(isEdit ? 'Data kurir berhasil diperbarui.' : 'Data kurir baru berhasil dibuat.'),
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan data kurir')),
  })

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    if (isInternal) {
      if (!form.driver_name?.trim() || !form.vehicle_plate_number?.trim()) {
        setError('Armada internal wajib memiliki nama pengemudi dan nomor polisi.')
        return
      }
    }
    saveMutation.mutate()
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="max-h-[90vh] w-full max-w-3xl overflow-y-auto rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <div className="mb-5 flex items-center justify-between border-b border-[var(--border-card)] pb-4">
          <div>
            <h2 className="text-lg font-bold text-[var(--text-primary)]">
              {isEdit ? 'Edit Kurir & Logistik' : 'Tambah Kurir & Logistik'}
            </h2>
            <p className="text-xs text-[var(--text-secondary)]">Lengkapi data kurir dan armada di bawah ini.</p>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg p-1.5 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]">
            <X className="h-5 w-5" />
          </button>
        </div>

        {error && (
          <div className="mb-4 rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-600 dark:text-rose-400">
            {error}
          </div>
        )}

        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="grid gap-3 md:grid-cols-2">
            <div>
              <label htmlFor="field-code" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                Kode <span className="text-rose-500">*</span>
              </label>
              <input
                id="field-code"
                type="text"
                required
                maxLength={30}
                value={form.code}
                onChange={(e) => setForm((prev) => ({ ...prev, code: e.target.value }))}
                className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
              />
            </div>
            <div>
              <label htmlFor="field-name" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                Nama Kurir <span className="text-rose-500">*</span>
              </label>
              <input
                id="field-name"
                type="text"
                required
                maxLength={150}
                value={form.name}
                onChange={(e) => setForm((prev) => ({ ...prev, name: e.target.value }))}
                className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
              />
            </div>
            <div>
              <label htmlFor="field-courier_type" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                Tipe Kurir <span className="text-rose-500">*</span>
              </label>
              <select
                id="field-courier_type"
                value={form.courier_type}
                onChange={(e) => setForm((prev) => ({ ...prev, courier_type: e.target.value }))}
                className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
              >
                <option value="INTERNAL">Armada Internal</option>
                <option value="EXTERNAL">Ekspedisi Eksternal</option>
              </select>
            </div>
            <div>
              <label htmlFor="field-contact_person_name" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                Nama Kontak
              </label>
              <input
                id="field-contact_person_name"
                type="text"
                maxLength={100}
                value={form.contact_person_name ?? ''}
                onChange={(e) => setForm((prev) => ({ ...prev, contact_person_name: normalizeText(e.target.value) }))}
                className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
              />
            </div>
            <div>
              <label htmlFor="field-phone_number" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                Telepon Kontak
              </label>
              <input
                id="field-phone_number"
                type="tel"
                maxLength={30}
                value={form.phone_number ?? ''}
                onChange={(e) => setForm((prev) => ({ ...prev, phone_number: normalizeText(e.target.value) }))}
                className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
              />
            </div>
            <div>
              <label htmlFor="field-email_address" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                Email
              </label>
              <input
                id="field-email_address"
                type="email"
                maxLength={150}
                value={form.email_address ?? ''}
                onChange={(e) => setForm((prev) => ({ ...prev, email_address: normalizeText(e.target.value) }))}
                className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
              />
            </div>
          </div>

          {isInternal ? (
            <section className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-app-alt)]/40 p-4">
              <div className="mb-3">
                <h3 className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Armada & Pengemudi</h3>
                <p className="text-[11px] text-[var(--text-secondary)]">Data ini otomatis terisi saat membuat surat jalan dengan armada internal.</p>
              </div>
              <div className="grid gap-3 md:grid-cols-2">
                <div>
                  <label htmlFor="field-driver_name" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                    Nama Pengemudi <span className="text-rose-500">*</span>
                  </label>
                  <input
                    id="field-driver_name"
                    type="text"
                    required
                    maxLength={100}
                    value={form.driver_name ?? ''}
                    onChange={(e) => setForm((prev) => ({ ...prev, driver_name: normalizeText(e.target.value) }))}
                    className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
                  />
                </div>
                <div>
                  <label htmlFor="field-driver_phone" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                    Telepon Pengemudi
                  </label>
                  <input
                    id="field-driver_phone"
                    type="tel"
                    maxLength={30}
                    value={form.driver_phone ?? ''}
                    onChange={(e) => setForm((prev) => ({ ...prev, driver_phone: normalizeText(e.target.value) }))}
                    className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
                  />
                </div>
                <div>
                  <label htmlFor="field-vehicle_plate_number" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                    Nomor Polisi <span className="text-rose-500">*</span>
                  </label>
                  <input
                    id="field-vehicle_plate_number"
                    type="text"
                    required
                    maxLength={20}
                    value={form.vehicle_plate_number ?? ''}
                    onChange={(e) => setForm((prev) => ({ ...prev, vehicle_plate_number: normalizeText(e.target.value.toUpperCase()) }))}
                    className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-3.5 py-2 text-sm uppercase text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
                  />
                </div>
                <div>
                  <label htmlFor="field-vehicle_type" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                    Jenis Kendaraan
                  </label>
                  <input
                    id="field-vehicle_type"
                    type="text"
                    maxLength={50}
                    value={form.vehicle_type ?? ''}
                    onChange={(e) => setForm((prev) => ({ ...prev, vehicle_type: normalizeText(e.target.value) }))}
                    placeholder="Contoh: Box Truck"
                    className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
                  />
                </div>
                <div className="md:col-span-2">
                  <label htmlFor="field-outlet_id" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                    Cabang Armada
                  </label>
                  <select
                    id="field-outlet_id"
                    value={form.outlet_id ?? ''}
                    onChange={(e) => setForm((prev) => ({ ...prev, outlet_id: e.target.value === '' ? null : Number(e.target.value) }))}
                    className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
                  >
                    <option value="">Semua cabang</option>
                    {outlets.map((outlet) => (
                      <option key={outlet.id} value={outlet.id}>{outlet.name}</option>
                    ))}
                  </select>
                </div>
              </div>
            </section>
          ) : (
            <p className="rounded-xl border border-dashed border-[var(--border-card)] px-4 py-3 text-xs text-[var(--text-secondary)]">
              Ekspedisi eksternal tidak menyimpan data pengemudi maupun kendaraan. Data armada hanya berlaku untuk kurir internal.
            </p>
          )}

          <div>
            <label htmlFor="field-is_active" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
              Status Aktif
            </label>
            <div className="flex items-center gap-3 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5">
              <FieldToggle
                checked={Boolean(form.is_active)}
                label="Status Aktif"
                onChange={() => setForm((prev) => ({ ...prev, is_active: !prev.is_active }))}
              />
              <span className="text-xs font-medium text-[var(--text-secondary)]">{form.is_active ? 'Aktif' : 'Nonaktif'}</span>
            </div>
          </div>

          <div className="flex justify-end gap-2.5 border-t border-[var(--border-card)] pt-4">
            <button
              type="button"
              onClick={onClose}
              className="rounded-xl border border-[var(--border-card)] px-4 py-2 text-xs font-semibold text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"
            >
              Batal
            </button>
            <button
              type="submit"
              disabled={saveMutation.isPending}
              className="rounded-xl bg-[var(--primary)] px-5 py-2 text-xs font-semibold text-white hover:bg-[var(--primary-hover)] disabled:opacity-60"
            >
              {saveMutation.isPending ? 'Menyimpan...' : 'Simpan Data'}
            </button>
          </div>
        </form>
      </div>
    </div>
  )
}
