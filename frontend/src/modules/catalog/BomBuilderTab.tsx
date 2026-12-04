import { useMutation, useQueryClient } from '@tanstack/react-query'
import { FlaskConical, Plus, Save, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { extractErrorMessage } from '../../api/client'
import { treatmentingredientApi } from '../master/treatmentingredient/api'
import type {
  CreateTreatmentIngredientPayload,
  TreatmentIngredient,
} from '../master/treatmentingredient/types'
import { formatOptionLabel, useIngredientOptions, useTreatmentIngredients, useUnits } from './hooks'
import {
  Alert,
  Badge,
  Button,
  EmptyState,
  Field,
  LoadingBlock,
  SectionCard,
  SelectInput,
  TextInput,
} from './ui'

interface BomRowState {
  ingredientId: number | ''
  unitId: number | ''
  quantity: string
  isMandatory: boolean
  isBillableExtra: boolean
  notes: string
  changeReason: string
  isActive: boolean
}

function fromIngredientRow(row: TreatmentIngredient): BomRowState {
  return {
    ingredientId: row.ingredient_id,
    unitId: row.unit_id,
    quantity: String(row.standard_quantity),
    isMandatory: row.is_mandatory,
    isBillableExtra: row.is_billable_extra,
    notes: row.notes ?? '',
    changeReason: '',
    isActive: row.is_active,
  }
}

function emptyBomRow(): BomRowState {
  return {
    ingredientId: '',
    unitId: '',
    quantity: '',
    isMandatory: true,
    isBillableExtra: false,
    notes: '',
    changeReason: '',
    isActive: true,
  }
}

function validateBomRow(state: BomRowState, isExisting: boolean): string | null {
  if (state.ingredientId === '') return 'Bahan wajib dipilih.'
  if (state.unitId === '') return 'Satuan wajib dipilih.'
  if (state.quantity.trim() === '') return 'Takaran wajib diisi.'
  if (Number(state.quantity) <= 0) return 'Takaran harus lebih besar dari 0.'
  if (isExisting && !state.changeReason.trim()) return 'Alasan perubahan wajib diisi.'
  return null
}

function BomRow({
  row,
  treatmentId,
  ingredientOptions,
  unitOptions,
  onChanged,
}: {
  row: TreatmentIngredient
  treatmentId: number
  ingredientOptions: { id: number; code?: string | null; name?: string | null }[]
  unitOptions: { id: number; code?: string | null; name?: string | null }[]
  onChanged: () => void
}) {
  const [form, setForm] = useState<BomRowState>(() => fromIngredientRow(row))
  const [error, setError] = useState<string | null>(null)
  const queryClient = useQueryClient()

  const saveMutation = useMutation({
    mutationFn: () => {
      const payload: CreateTreatmentIngredientPayload = {
        treatment_id: treatmentId,
        ingredient_id: Number(form.ingredientId),
        unit_id: Number(form.unitId),
        standard_quantity: Number(form.quantity),
        is_mandatory: form.isMandatory,
        is_billable_extra: form.isBillableExtra,
        notes: form.notes.trim() ? form.notes.trim() : null,
        change_reason: form.changeReason.trim() ? form.changeReason.trim() : null,
        is_active: form.isActive,
      }
      return treatmentingredientApi.update(row.id, payload)
    },
    onSuccess: () => {
      setError(null)
      setForm((prev) => ({ ...prev, changeReason: '' }))
      void queryClient.invalidateQueries({ queryKey: ['catalog-treatment-ingredients', treatmentId] })
      void queryClient.invalidateQueries({ queryKey: ['catalog-treatment-ingredient-history', treatmentId] })
      onChanged()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal memperbarui baris BOM')),
  })

  const deleteMutation = useMutation({
    mutationFn: () => treatmentingredientApi.delete(row.id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['catalog-treatment-ingredients', treatmentId] })
      void queryClient.invalidateQueries({ queryKey: ['catalog-treatment-ingredient-history', treatmentId] })
      onChanged()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menghapus baris BOM')),
  })

  return (
    <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-3.5">
      <div className="grid gap-3 lg:grid-cols-12 lg:items-end">
        <div className="lg:col-span-3">
          <Field label="Bahan">
            <SelectInput
              value={form.ingredientId}
              onChange={(event) =>
                setForm((prev) => ({ ...prev, ingredientId: event.target.value === '' ? '' : Number(event.target.value) }))
              }
            >
              <option value="">Pilih bahan...</option>
              {ingredientOptions.map((option) => (
                <option key={option.id} value={option.id}>
                  {formatOptionLabel(option)}
                </option>
              ))}
            </SelectInput>
          </Field>
        </div>
        <div className="lg:col-span-2">
          <Field label="Takaran">
            <TextInput
              type="number"
              min="0"
              step="0.001"
              value={form.quantity}
              onChange={(event) => setForm((prev) => ({ ...prev, quantity: event.target.value }))}
            />
          </Field>
        </div>
        <div className="lg:col-span-2">
          <Field label="Satuan">
            <SelectInput
              value={form.unitId}
              onChange={(event) =>
                setForm((prev) => ({ ...prev, unitId: event.target.value === '' ? '' : Number(event.target.value) }))
              }
            >
              <option value="">Pilih...</option>
              {unitOptions.map((option) => (
                <option key={option.id} value={option.id}>
                  {formatOptionLabel(option)}
                </option>
              ))}
            </SelectInput>
          </Field>
        </div>
        <div className="space-y-1.5 lg:col-span-2">
          <label className="flex items-center gap-1.5 text-[11px] font-semibold text-[var(--text-secondary)]">
            <input
              type="checkbox"
              checked={form.isMandatory}
              onChange={(event) => setForm((prev) => ({ ...prev, isMandatory: event.target.checked }))}
              className="h-3.5 w-3.5 rounded border-[var(--border-card)]"
            />
            Wajib
          </label>
          <label className="flex items-center gap-1.5 text-[11px] font-semibold text-[var(--text-secondary)]">
            <input
              type="checkbox"
              checked={form.isBillableExtra}
              onChange={(event) => setForm((prev) => ({ ...prev, isBillableExtra: event.target.checked }))}
              className="h-3.5 w-3.5 rounded border-[var(--border-card)]"
            />
            Tagih Ekstra
          </label>
          <label className="flex items-center gap-1.5 text-[11px] font-semibold text-[var(--text-secondary)]">
            <input
              type="checkbox"
              checked={form.isActive}
              onChange={(event) => setForm((prev) => ({ ...prev, isActive: event.target.checked }))}
              className="h-3.5 w-3.5 rounded border-[var(--border-card)]"
            />
            Aktif
          </label>
        </div>
        <div className="lg:col-span-3">
          <Field label="Alasan Perubahan" hint="Wajib saat mengubah baris existing.">
            <TextInput
              value={form.changeReason}
              onChange={(event) => setForm((prev) => ({ ...prev, changeReason: event.target.value }))}
              placeholder="Contoh: penyesuaian takaran"
            />
          </Field>
        </div>
      </div>
      <div className="mt-3 flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2 text-[11px] text-[var(--text-secondary)]">
          <Badge tone={form.isActive ? 'success' : 'danger'}>{form.isActive ? 'Aktif' : 'Nonaktif'}</Badge>
          {form.isMandatory && <Badge tone="warning">Wajib</Badge>}
          {form.isBillableExtra && <Badge tone="info">Billable Extra</Badge>}
          {row.updated_by_user_name && <span>Diubah oleh {row.updated_by_user_name}</span>}
          {error && <span className="font-semibold text-rose-500">{error}</span>}
        </div>
        <div className="flex items-center gap-1.5">
          <Button
            variant="primary"
            disabled={saveMutation.isPending}
            onClick={() => {
              const nextError = validateBomRow(form, true)
              setError(nextError)
              if (!nextError) saveMutation.mutate()
            }}
          >
            <Save className="h-3.5 w-3.5" />
            {saveMutation.isPending ? 'Menyimpan...' : 'Simpan Baris'}
          </Button>
          <Button
            variant="danger"
            disabled={deleteMutation.isPending}
            onClick={() => {
              if (window.confirm('Hapus bahan ini dari formularium? Tindakan ini tercatat di audit log.')) {
                deleteMutation.mutate()
              }
            }}
          >
            <Trash2 className="h-3.5 w-3.5" />
          </Button>
        </div>
      </div>
    </div>
  )
}

function AddBomRow({
  treatmentId,
  ingredientOptions,
  unitOptions,
  onChanged,
  onCancel,
}: {
  treatmentId: number
  ingredientOptions: { id: number; code?: string | null; name?: string | null }[]
  unitOptions: { id: number; code?: string | null; name?: string | null }[]
  onChanged: () => void
  onCancel: () => void
}) {
  const [form, setForm] = useState<BomRowState>(emptyBomRow)
  const [error, setError] = useState<string | null>(null)
  const queryClient = useQueryClient()

  const createMutation = useMutation({
    mutationFn: () => {
      const payload: CreateTreatmentIngredientPayload = {
        treatment_id: treatmentId,
        ingredient_id: Number(form.ingredientId),
        unit_id: Number(form.unitId),
        standard_quantity: Number(form.quantity),
        is_mandatory: form.isMandatory,
        is_billable_extra: form.isBillableExtra,
        notes: form.notes.trim() ? form.notes.trim() : null,
        change_reason: form.changeReason.trim() ? form.changeReason.trim() : null,
        is_active: true,
      }
      return treatmentingredientApi.create(payload)
    },
    onSuccess: () => {
      setError(null)
      void queryClient.invalidateQueries({ queryKey: ['catalog-treatment-ingredients', treatmentId] })
      void queryClient.invalidateQueries({ queryKey: ['catalog-treatment-ingredient-history', treatmentId] })
      onChanged()
      onCancel()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menambah bahan')),
  })

  return (
    <div className="rounded-xl border border-dashed border-[var(--primary)]/50 bg-[var(--primary-soft-bg)]/30 p-3.5">
      <div className="grid gap-3 lg:grid-cols-12 lg:items-end">
        <div className="lg:col-span-3">
          <Field label="Bahan" required>
            <SelectInput
              value={form.ingredientId}
              onChange={(event) =>
                setForm((prev) => ({ ...prev, ingredientId: event.target.value === '' ? '' : Number(event.target.value) }))
              }
            >
              <option value="">Pilih bahan...</option>
              {ingredientOptions.map((option) => (
                <option key={option.id} value={option.id}>
                  {formatOptionLabel(option)}
                </option>
              ))}
            </SelectInput>
          </Field>
        </div>
        <div className="lg:col-span-2">
          <Field label="Takaran" required>
            <TextInput
              type="number"
              min="0"
              step="0.001"
              value={form.quantity}
              onChange={(event) => setForm((prev) => ({ ...prev, quantity: event.target.value }))}
            />
          </Field>
        </div>
        <div className="lg:col-span-2">
          <Field label="Satuan" required>
            <SelectInput
              value={form.unitId}
              onChange={(event) =>
                setForm((prev) => ({ ...prev, unitId: event.target.value === '' ? '' : Number(event.target.value) }))
              }
            >
              <option value="">Pilih...</option>
              {unitOptions.map((option) => (
                <option key={option.id} value={option.id}>
                  {formatOptionLabel(option)}
                </option>
              ))}
            </SelectInput>
          </Field>
        </div>
        <div className="space-y-1.5 lg:col-span-2">
          <label className="flex items-center gap-1.5 text-[11px] font-semibold text-[var(--text-secondary)]">
            <input
              type="checkbox"
              checked={form.isMandatory}
              onChange={(event) => setForm((prev) => ({ ...prev, isMandatory: event.target.checked }))}
              className="h-3.5 w-3.5 rounded border-[var(--border-card)]"
            />
            Wajib
          </label>
          <label className="flex items-center gap-1.5 text-[11px] font-semibold text-[var(--text-secondary)]">
            <input
              type="checkbox"
              checked={form.isBillableExtra}
              onChange={(event) => setForm((prev) => ({ ...prev, isBillableExtra: event.target.checked }))}
              className="h-3.5 w-3.5 rounded border-[var(--border-card)]"
            />
            Tagih Ekstra
          </label>
        </div>
        <div className="lg:col-span-3">
          <Field label="Catatan / Alasan" hint="Opsional untuk baris baru.">
            <TextInput
              value={form.changeReason}
              onChange={(event) => setForm((prev) => ({ ...prev, changeReason: event.target.value }))}
              placeholder="Contoh: bahan baru"
            />
          </Field>
        </div>
      </div>
      {error && <p className="mt-2 text-[11px] font-semibold text-rose-500">{error}</p>}
      <div className="mt-3 flex items-center justify-end gap-2">
        <Button variant="ghost" onClick={onCancel} disabled={createMutation.isPending}>
          Batal
        </Button>
        <Button
          variant="primary"
          disabled={createMutation.isPending}
          onClick={() => {
            const nextError = validateBomRow(form, false)
            setError(nextError)
            if (!nextError) createMutation.mutate()
          }}
        >
          <Plus className="h-3.5 w-3.5" />
          {createMutation.isPending ? 'Menyimpan...' : 'Tambah Bahan'}
        </Button>
      </div>
    </div>
  )
}

export function BomBuilderTab({
  treatmentId,
  bomVersion,
  onChanged,
}: {
  treatmentId: number
  bomVersion: number
  onChanged: () => void
}) {
  const ingredients = useIngredientOptions()
  const units = useUnits()
  const rowsQuery = useTreatmentIngredients(treatmentId)
  const [adding, setAdding] = useState(false)

  const rows = rowsQuery.data ?? []
  const activeRows = rows.filter((row) => row.is_active)
  const mandatoryCount = activeRows.filter((row) => row.is_mandatory).length
  const billableCount = activeRows.filter((row) => row.is_billable_extra).length

  const ingredientOptions = (ingredients.data ?? []).filter((option) => option.is_active !== false)
  const unitOptions = units.data ?? []

  return (
    <div className="space-y-4">
      <div className="grid gap-3 sm:grid-cols-4">
        <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-4 py-3.5 shadow-xs">
          <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">BOM Version</p>
          <p className="mt-1 text-lg font-bold text-[var(--text-primary)]">v{bomVersion}</p>
          <p className="text-[11px] text-[var(--text-secondary)]">Naik otomatis saat formularium berubah</p>
        </div>
        <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-4 py-3.5 shadow-xs">
          <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Total Bahan</p>
          <p className="mt-1 text-lg font-bold text-[var(--text-primary)]">{activeRows.length}</p>
          <p className="text-[11px] text-[var(--text-secondary)]">Baris aktif di formularium</p>
        </div>
        <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-4 py-3.5 shadow-xs">
          <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Wajib</p>
          <p className="mt-1 text-lg font-bold text-[var(--text-primary)]">{mandatoryCount}</p>
          <p className="text-[11px] text-[var(--text-secondary)]">Selalu dipakai saat treatment</p>
        </div>
        <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-4 py-3.5 shadow-xs">
          <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Billable Extra</p>
          <p className="mt-1 text-lg font-bold text-[var(--text-primary)]">{billableCount}</p>
          <p className="text-[11px] text-[var(--text-secondary)]">Ditagih terpisah ke pasien</p>
        </div>
      </div>

      <SectionCard
        title="Formularium / BOM Builder"
        description="Susun bahan treatment, takaran, satuan, dan aturan penagihan. Setiap perubahan menaikkan BOM version dan tercatat di audit log."
        actions={
          <Button variant="primary" onClick={() => setAdding(true)} disabled={adding}>
            <Plus className="h-3.5 w-3.5" />
            Tambah Bahan
          </Button>
        }
      >
        {rowsQuery.isLoading ? (
          <LoadingBlock label="Memuat formularium..." />
        ) : rows.length === 0 && !adding ? (
          <EmptyState
            icon={FlaskConical}
            title="Formularium masih kosong"
            description="Tambahkan bahan baku yang dipakai pada treatment ini. BOM version akan naik otomatis setiap perubahan."
            action={
              <Button variant="primary" onClick={() => setAdding(true)}>
                <Plus className="h-3.5 w-3.5" />
                Tambah Bahan Pertama
              </Button>
            }
          />
        ) : (
          <div className="space-y-3">
            {rows.map((row) => (
              <BomRow
                key={row.id}
                row={row}
                treatmentId={treatmentId}
                ingredientOptions={ingredientOptions}
                unitOptions={unitOptions}
                onChanged={() => {
                  void rowsQuery.refetch()
                  onChanged()
                }}
              />
            ))}
            {adding && (
              <AddBomRow
                treatmentId={treatmentId}
                ingredientOptions={ingredientOptions}
                unitOptions={unitOptions}
                onChanged={() => {
                  void rowsQuery.refetch()
                  onChanged()
                }}
                onCancel={() => setAdding(false)}
              />
            )}
          </div>
        )}
        {rowsQuery.isError && (
          <div className="mt-3">
            <Alert tone="error">{extractErrorMessage(rowsQuery.error, 'Gagal memuat formularium')}</Alert>
          </div>
        )}
      </SectionCard>

      <div className="flex flex-wrap items-center gap-2 text-[11px] text-[var(--text-secondary)]">
        <Badge tone="warning">Audit Trail</Badge>
        Setiap perubahan takaran, satuan, mandatory, atau billable extra otomatis menaikkan <strong>BOM version</strong> dan
        tercatat pada tab Audit History.
      </div>
    </div>
  )
}
