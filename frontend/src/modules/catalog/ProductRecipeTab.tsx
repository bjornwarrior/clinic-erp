import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { FlaskConical, History, Plus, Save, Trash2 } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { productApi } from '../master/product/api'
import type { RecipeItem, RecipeItemInput } from '../master/product/types'
import { formatDateTime } from './format'
import { formatOptionLabel, useIngredientOptions, useUnits } from './hooks'
import {
  Alert,
  Badge,
  Button,
  EmptyState,
  Field,
  LoadingBlock,
  SectionCard,
  SelectInput,
  TextArea,
  TextInput,
} from './ui'

interface RecipeRowState {
  key: string
  ingredientId: number | ''
  unitId: number | ''
  quantity: string
  wastagePercent: string
  isMandatory: boolean
  notes: string
}

function toRowState(item: RecipeItem, index: number): RecipeRowState {
  return {
    key: item.id || `existing-${index}`,
    ingredientId: item.ingredient_id ?? '',
    unitId: item.unit_id ?? '',
    quantity: String(item.quantity),
    wastagePercent: String(item.wastage_percent ?? 0),
    isMandatory: item.is_mandatory,
    notes: item.notes ?? '',
  }
}

function emptyRow(index: number): RecipeRowState {
  return {
    key: `new-${Date.now()}-${index}`,
    ingredientId: '',
    unitId: '',
    quantity: '',
    wastagePercent: '0',
    isMandatory: true,
    notes: '',
  }
}

function validateRows(rows: RecipeRowState[], hasExisting: boolean, reason: string): string | null {
  if (rows.length === 0) return 'Minimal satu bahan harus ada pada formula racikan.'
  for (let i = 0; i < rows.length; i += 1) {
    const row = rows[i]
    if (row.ingredientId === '') return `Bahan pada baris ${i + 1} belum dipilih.`
    if (row.quantity.trim() === '' || Number(row.quantity) <= 0) {
      return `Takaran pada baris ${i + 1} harus lebih besar dari 0.`
    }
    if (Number(row.wastagePercent || 0) < 0) return `Wastage pada baris ${i + 1} tidak boleh negatif.`
  }
  if (hasExisting && !reason.trim()) return 'Alasan perubahan formula wajib diisi.'
  return null
}

export function ProductRecipeTab({
  productId,
  isRecipe,
  onEnableRecipe,
}: {
  productId: number
  isRecipe: boolean
  onEnableRecipe: () => void
}) {
  const queryClient = useQueryClient()
  const ingredients = useIngredientOptions()
  const units = useUnits()
  const recipeQuery = useQuery({
    queryKey: ['catalog-product-recipe', productId],
    queryFn: () => productApi.getRecipe(productId),
    enabled: productId > 0,
  })
  const historyQuery = useQuery({
    queryKey: ['catalog-product-recipe-history', productId],
    queryFn: () => productApi.getRecipeHistory(productId),
    enabled: productId > 0,
  })

  const [rows, setRows] = useState<RecipeRowState[]>([])
  const [reason, setReason] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [banner, setBanner] = useState<string | null>(null)
  const [dirty, setDirty] = useState(false)

  useEffect(() => {
    if (recipeQuery.data && !dirty) {
      setRows(recipeQuery.data.items.map(toRowState))
    }
  }, [recipeQuery.data, dirty])

  const ingredientOptions = (ingredients.data ?? []).filter((option) => option.is_active !== false)
  const unitOptions = units.data ?? []
  const currentVersion = recipeQuery.data?.recipe_version ?? 0
  const activeCount = rows.length
  const mandatoryCount = rows.filter((row) => row.isMandatory).length

  const saveMutation = useMutation({
    mutationFn: () => {
      const items: RecipeItemInput[] = rows.map((row, index) => ({
        ingredient_id: Number(row.ingredientId),
        quantity: Number(row.quantity),
        unit_id: row.unitId === '' ? null : Number(row.unitId),
        wastage_percent: Number(row.wastagePercent || 0),
        is_mandatory: row.isMandatory,
        notes: row.notes.trim() ? row.notes.trim() : null,
        line_number: index + 1,
      }))
      return productApi.saveRecipe(productId, {
        reason: reason.trim() ? reason.trim() : null,
        items,
      })
    },
    onSuccess: (saved) => {
      setError(null)
      setDirty(false)
      setReason('')
      setBanner(`Formula racikan tersimpan sebagai versi ${saved.recipe_version}.`)
      setRows(saved.items.map(toRowState))
      void queryClient.invalidateQueries({ queryKey: ['catalog-product', productId] })
      void queryClient.invalidateQueries({ queryKey: ['catalog-products'] })
      void queryClient.invalidateQueries({ queryKey: ['catalog-product-recipe', productId] })
      void queryClient.invalidateQueries({ queryKey: ['catalog-product-recipe-history', productId] })
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan formula racikan')),
  })

  const history = useMemo(() => historyQuery.data ?? [], [historyQuery.data])

  if (!isRecipe) {
    return (
      <SectionCard
        title="Prescription / Recipes (BOM)"
        description="Produk racikan dirakit dari bahan baku dengan formula berversi."
      >
        <EmptyState
          icon={FlaskConical}
          title="Produk ini belum ditandai sebagai racikan"
          description="Aktifkan atribut resep pada tab Atribut & Pelacakan, lalu simpan produk untuk mulai menyusun formula."
          action={
            <PermissionGuard permission="master:product:update">
              <Button variant="primary" onClick={onEnableRecipe}>
                <FlaskConical className="h-3.5 w-3.5" />
                Aktifkan Formula Racikan
              </Button>
            </PermissionGuard>
          }
        />
      </SectionCard>
    )
  }

  return (
    <div className="space-y-4">
      {banner && (
        <Alert tone="success" onClose={() => setBanner(null)}>
          {banner}
        </Alert>
      )}
      {error && (
        <Alert tone="error" onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      <div className="grid gap-3 sm:grid-cols-3">
        <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-4 py-3.5 shadow-xs">
          <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Versi Formula</p>
          <p className="mt-1 text-lg font-bold text-[var(--text-primary)]">v{currentVersion || 1}</p>
          <p className="text-[11px] text-[var(--text-secondary)]">Naik otomatis setiap perubahan</p>
        </div>
        <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-4 py-3.5 shadow-xs">
          <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Total Bahan</p>
          <p className="mt-1 text-lg font-bold text-[var(--text-primary)]">{activeCount}</p>
          <p className="text-[11px] text-[var(--text-secondary)]">Bahan baku pada formula</p>
        </div>
        <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-4 py-3.5 shadow-xs">
          <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Wajib</p>
          <p className="mt-1 text-lg font-bold text-[var(--text-primary)]">{mandatoryCount}</p>
          <p className="text-[11px] text-[var(--text-secondary)]">Selalu dipakai saat peracikan</p>
        </div>
      </div>

      <SectionCard
        title="Formula Racikan"
        description="Susun bahan baku, takaran, satuan, dan wastage. Setiap penyimpanan menaikkan versi formula dan tercatat di riwayat."
        actions={
          <PermissionGuard permission="master:product:update">
            <Button
              variant="secondary"
              onClick={() => {
                setDirty(true)
                setRows((prev) => [...prev, emptyRow(prev.length)])
              }}
            >
              <Plus className="h-3.5 w-3.5" />
              Tambah Bahan
            </Button>
          </PermissionGuard>
        }
      >
        {recipeQuery.isLoading ? (
          <LoadingBlock label="Memuat formula racikan..." />
        ) : recipeQuery.isError ? (
          <Alert tone="error">{extractErrorMessage(recipeQuery.error, 'Gagal memuat formula racikan')}</Alert>
        ) : rows.length === 0 ? (
          <EmptyState
            icon={FlaskConical}
            title="Formula masih kosong"
            description="Tambahkan bahan baku yang dipakai untuk meracik produk ini."
            action={
              <PermissionGuard permission="master:product:update">
                <Button
                  variant="primary"
                  onClick={() => {
                    setDirty(true)
                    setRows([emptyRow(0)])
                  }}
                >
                  <Plus className="h-3.5 w-3.5" />
                  Tambah Bahan Pertama
                </Button>
              </PermissionGuard>
            }
          />
        ) : (
          <div className="space-y-3">
            {rows.map((row, index) => (
              <div key={row.key} className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-3.5">
                <div className="grid gap-3 lg:grid-cols-12 lg:items-end">
                  <div className="lg:col-span-3">
                    <Field label={`Bahan #${index + 1}`}>
                      <SelectInput
                        value={row.ingredientId}
                        onChange={(event) => {
                          setDirty(true)
                          const value = event.target.value === '' ? '' : Number(event.target.value)
                          const option = ingredientOptions.find((item) => item.id === value)
                          const defaultUnit = option?.unit_id ? Number(option.unit_id) : ''
                          setRows((prev) =>
                            prev.map((item) =>
                              item.key === row.key
                                ? { ...item, ingredientId: value, unitId: item.unitId === '' ? defaultUnit : item.unitId }
                                : item,
                            ),
                          )
                        }}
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
                        value={row.quantity}
                        onChange={(event) => {
                          setDirty(true)
                          setRows((prev) => prev.map((item) => (item.key === row.key ? { ...item, quantity: event.target.value } : item)))
                        }}
                      />
                    </Field>
                  </div>
                  <div className="lg:col-span-2">
                    <Field label="Satuan">
                      <SelectInput
                        value={row.unitId}
                        onChange={(event) => {
                          setDirty(true)
                          setRows((prev) =>
                            prev.map((item) =>
                              item.key === row.key
                                ? { ...item, unitId: event.target.value === '' ? '' : Number(event.target.value) }
                                : item,
                            ),
                          )
                        }}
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
                  <div className="lg:col-span-2">
                    <Field label="Wastage (%)">
                      <TextInput
                        type="number"
                        min="0"
                        step="0.01"
                        value={row.wastagePercent}
                        onChange={(event) => {
                          setDirty(true)
                          setRows((prev) =>
                            prev.map((item) => (item.key === row.key ? { ...item, wastagePercent: event.target.value } : item)),
                          )
                        }}
                      />
                    </Field>
                  </div>
                  <div className="lg:col-span-2">
                    <label className="flex items-center gap-1.5 text-[11px] font-semibold text-[var(--text-secondary)]">
                      <input
                        type="checkbox"
                        checked={row.isMandatory}
                        onChange={(event) => {
                          setDirty(true)
                          setRows((prev) =>
                            prev.map((item) => (item.key === row.key ? { ...item, isMandatory: event.target.checked } : item)),
                          )
                        }}
                        className="h-3.5 w-3.5 rounded border-[var(--border-card)]"
                      />
                      Bahan wajib
                    </label>
                  </div>
                  <div className="flex justify-end lg:col-span-1">
                    <Button
                      variant="danger"
                      aria-label="Hapus bahan"
                      onClick={() => {
                        setDirty(true)
                        setRows((prev) => prev.filter((item) => item.key !== row.key))
                      }}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}
      </SectionCard>

      <SectionCard title="Simpan Formula" description="Perubahan formula wajib disertai alasan untuk jejak audit.">
        <div className="grid gap-4 lg:grid-cols-3 lg:items-end">
          <div className="lg:col-span-2">
            <Field label="Alasan Perubahan" required={rows.length > 0}>
              <TextArea
                rows={2}
                value={reason}
                onChange={(event) => setReason(event.target.value)}
                placeholder="Contoh: penyesuaian takaran bahan aktif"
              />
            </Field>
          </div>
          <div className="flex justify-end">
            <PermissionGuard permission="master:product:update">
              <Button
                variant="primary"
                disabled={saveMutation.isPending || rows.length === 0}
                onClick={() => {
                  const nextError = validateRows(rows, (recipeQuery.data?.items.length ?? 0) > 0, reason)
                  setError(nextError)
                  if (!nextError) saveMutation.mutate()
                }}
              >
                <Save className="h-4 w-4" />
                {saveMutation.isPending ? 'Menyimpan...' : `Simpan Formula v${(currentVersion || 1) + 1}`}
              </Button>
            </PermissionGuard>
          </div>
        </div>
      </SectionCard>

      <SectionCard
        title="Riwayat Versi Formula"
        description="Timeline append-only dari logs.product_recipe_histories."
      >
        {historyQuery.isLoading ? (
          <LoadingBlock label="Memuat riwayat formula..." />
        ) : history.length === 0 ? (
          <EmptyState
            icon={History}
            title="Belum ada riwayat formula"
            description="Riwayat muncul otomatis setelah formula racikan disimpan pertama kali."
          />
        ) : (
          <ol className="relative space-y-4 border-l border-[var(--border-card)] pl-5">
            {history.map((entry) => {
              const newItems = Array.isArray(entry.new_items) ? entry.new_items.length : 0
              return (
                <li key={entry.id} className="relative rounded-2xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
                  <span className="absolute -left-[27px] top-5 h-3 w-3 rounded-full border-2 border-[var(--bg-surface)] bg-[var(--primary)]" />
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge tone="primary">Versi {entry.recipe_version}</Badge>
                      <Badge tone={entry.action === 'CREATED' ? 'success' : 'info'}>{humanizeAction(entry.action)}</Badge>
                      <span className="text-xs font-semibold text-[var(--text-primary)]">
                        {entry.changed_by_user_name || 'Sistem'}
                      </span>
                    </div>
                    <span className="text-[11px] text-[var(--text-secondary)]">{formatDateTime(entry.created_at)}</span>
                  </div>
                  <p className="mt-2 text-xs text-[var(--text-secondary)]">
                    {newItems} bahan pada versi ini
                    {entry.reason ? ` · ${entry.reason}` : ''}
                  </p>
                </li>
              )
            })}
          </ol>
        )}
      </SectionCard>
    </div>
  )
}

function humanizeAction(action: string): string {
  switch (action) {
    case 'CREATED':
      return 'Dibuat'
    case 'UPDATED':
      return 'Diperbarui'
    case 'DEACTIVATED':
      return 'Dinonaktifkan'
    default:
      return 'Perubahan'
  }
}
