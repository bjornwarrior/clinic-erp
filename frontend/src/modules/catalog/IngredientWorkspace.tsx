import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, FlaskConical, Info, Ruler, Save } from 'lucide-react'
import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { ingredientApi } from '../master/ingredient/api'
import type { CreateIngredientPayload, Ingredient } from '../master/ingredient/types'
import { formatOptionLabel, useBrands, useCatalogCategories, useUnits, useWasteTypes } from './hooks'
import { ItemUnitConversionTab } from './ItemUnitConversionTab'
import { Alert, Badge, Button, Field, SectionCard, SelectInput, TabBar, TextArea, TextInput, Toggle } from './ui'

interface IngredientFormState {
  code: string
  barcode: string
  name: string
  description: string
  ingredientType: string
  categoryId: number | ''
  brandId: number | ''
  unitId: number | ''
  defaultWasteTypeId: number | ''
  isTrackedBatch: boolean
  isTrackedExpiry: boolean
  requiresColdChain: boolean
  requiresDoctorApproval: boolean
  minStockAlert: string
  isActive: boolean
}

function emptyIngredientForm(): IngredientFormState {
  return {
    code: '',
    barcode: '',
    name: '',
    description: '',
    ingredientType: 'DISPOSABLE',
    categoryId: '',
    brandId: '',
    unitId: '',
    defaultWasteTypeId: '',
    isTrackedBatch: false,
    isTrackedExpiry: false,
    requiresColdChain: false,
    requiresDoctorApproval: false,
    minStockAlert: '0',
    isActive: true,
  }
}

function fromIngredient(ingredient: Ingredient): IngredientFormState {
  return {
    code: ingredient.code,
    barcode: ingredient.barcode ?? '',
    name: ingredient.name,
    description: ingredient.description ?? '',
    ingredientType: ingredient.ingredient_type,
    categoryId: ingredient.category_id ?? '',
    brandId: ingredient.brand_id ?? '',
    unitId: ingredient.unit_id,
    defaultWasteTypeId: ingredient.default_waste_type_id ?? '',
    isTrackedBatch: ingredient.is_tracked_batch,
    isTrackedExpiry: ingredient.is_tracked_expiry,
    requiresColdChain: ingredient.requires_cold_chain,
    requiresDoctorApproval: ingredient.requires_doctor_approval,
    minStockAlert: String(ingredient.min_stock_alert),
    isActive: ingredient.is_active,
  }
}

function toIngredientPayload(form: IngredientFormState): CreateIngredientPayload {
  return {
    code: form.code.trim(),
    barcode: form.barcode.trim() ? form.barcode.trim() : null,
    name: form.name.trim(),
    description: form.description.trim() ? form.description.trim() : null,
    ingredient_type: form.ingredientType,
    category_id: form.categoryId === '' ? null : Number(form.categoryId),
    brand_id: form.brandId === '' ? null : Number(form.brandId),
    unit_id: Number(form.unitId),
    default_waste_type_id: form.defaultWasteTypeId === '' ? null : Number(form.defaultWasteTypeId),
    is_tracked_batch: form.isTrackedBatch,
    is_tracked_expiry: form.isTrackedExpiry,
    requires_cold_chain: form.requiresColdChain,
    requires_doctor_approval: form.requiresDoctorApproval,
    min_stock_alert: Number(form.minStockAlert || 0),
    is_active: form.isActive,
  }
}

const TABS = [
  { id: 'general', label: 'Identitas & Kontrol', icon: Info },
  { id: 'uom', label: 'Konversi Satuan', icon: Ruler },
]

export function IngredientWorkspace() {
  const { id } = useParams<{ id: string }>()
  const isNew = !id
  const ingredientId = id ? Number(id) : 0
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [tab, setTab] = useState('general')
  const [form, setForm] = useState<IngredientFormState>(emptyIngredientForm)
  const [error, setError] = useState<string | null>(null)
  const [banner, setBanner] = useState<string | null>(null)

  const categories = useCatalogCategories()
  const brands = useBrands()
  const units = useUnits()
  const wasteTypes = useWasteTypes()

  const ingredientQuery = useQuery({
    queryKey: ['catalog-ingredient', ingredientId],
    queryFn: () => ingredientApi.getById(ingredientId),
    enabled: ingredientId > 0,
  })

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    if (ingredientQuery.data) setForm(fromIngredient(ingredientQuery.data))
  }, [ingredientQuery.data])

  const saveMutation = useMutation({
    mutationFn: () => {
      const payload = toIngredientPayload(form)
      return ingredientId > 0 ? ingredientApi.update(ingredientId, payload) : ingredientApi.create(payload)
    },
    onSuccess: (saved) => {
      setError(null)
      setBanner(isNew ? 'Bahan baku berhasil dibuat.' : 'Bahan baku berhasil diperbarui.')
      setForm(fromIngredient(saved))
      void queryClient.invalidateQueries({ queryKey: ['catalog-ingredients'] })
      void queryClient.invalidateQueries({ queryKey: ['catalog-ingredient', saved.id] })
      if (isNew) navigate(`/master/ingredients/${saved.id}`, { replace: true })
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan bahan baku')),
  })

  const validation = (() => {
    if (!form.code.trim()) return 'Kode bahan baku wajib diisi.'
    if (!form.name.trim()) return 'Nama bahan baku wajib diisi.'
    if (form.unitId === '') return 'Satuan wajib dipilih.'
    return null
  })()

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-center gap-3">
          <Link
            to="/master/products"
            className="inline-flex h-9 w-9 items-center justify-center rounded-xl border border-[var(--border-card)] text-[var(--text-secondary)] hover:border-[var(--primary)] hover:text-[var(--primary)]"
            aria-label="Kembali ke katalog"
          >
            <ArrowLeft className="h-4 w-4" />
          </Link>
          <div>
            <p className="text-[11px] font-bold uppercase tracking-[0.18em] text-[var(--primary)]">Ingredient Workspace</p>
            <h1 className="flex items-center gap-2 text-xl font-bold text-[var(--text-primary)]">
              <FlaskConical className="h-5 w-5 text-[var(--primary)]" />
              {isNew ? 'Bahan Baku Baru' : ingredientQuery.data?.name ?? 'Bahan Baku'}
            </h1>
          </div>
        </div>
        <div className="flex items-center gap-2">
          {!isNew && <Badge tone={form.isActive ? 'success' : 'danger'}>{form.isActive ? 'Aktif' : 'Nonaktif'}</Badge>}
          <PermissionGuard permission={isNew ? 'master:ingredient:create' : 'master:ingredient:update'}>
            <Button
              variant="primary"
              onClick={() => {
                setError(null)
                if (validation) {
                  setError(validation)
                  return
                }
                saveMutation.mutate()
              }}
              disabled={saveMutation.isPending}
            >
              <Save className="h-4 w-4" />
              {saveMutation.isPending ? 'Menyimpan...' : isNew ? 'Simpan Bahan Baku' : 'Simpan Perubahan'}
            </Button>
          </PermissionGuard>
        </div>
      </div>

      {banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}
      {error && <Alert tone="error" onClose={() => setError(null)}>{error}</Alert>}

      <TabBar
        tabs={TABS.map((item) => ({ ...item, disabled: isNew && item.id === 'uom' }))}
        active={tab}
        onChange={setTab}
      />

      {tab === 'uom' && !isNew && (
        <ItemUnitConversionTab itemType="INGREDIENT" itemId={ingredientId} itemLabel={form.name} />
      )}

      {tab === 'general' && (
      <div className="grid gap-4 lg:grid-cols-3">
        <div className="space-y-4 lg:col-span-2">
          <SectionCard title="Identitas Bahan Baku" description="Kode unik, nama, dan tipe bahan untuk formularium treatment.">
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label="Kode" required>
                <TextInput
                  value={form.code}
                  onChange={(event) => setForm((prev) => ({ ...prev, code: event.target.value }))}
                  placeholder="ING-0001"
                />
              </Field>
              <Field label="Barcode">
                <TextInput
                  value={form.barcode}
                  onChange={(event) => setForm((prev) => ({ ...prev, barcode: event.target.value }))}
                  placeholder="Opsional"
                />
              </Field>
              <div className="sm:col-span-2">
                <Field label="Nama Bahan Baku" required>
                  <TextInput
                    value={form.name}
                    onChange={(event) => setForm((prev) => ({ ...prev, name: event.target.value }))}
                    placeholder="Contoh: Hyaluronic Acid 2%"
                  />
                </Field>
              </div>
              <div className="sm:col-span-2">
                <Field label="Deskripsi">
                  <TextArea
                    rows={3}
                    value={form.description}
                    onChange={(event) => setForm((prev) => ({ ...prev, description: event.target.value }))}
                    placeholder="Deskripsi / catatan bahan"
                  />
                </Field>
              </div>
              <Field label="Tipe Bahan" required>
                <SelectInput
                  value={form.ingredientType}
                  onChange={(event) => setForm((prev) => ({ ...prev, ingredientType: event.target.value }))}
                >
                  <option value="INJECTABLE">Injeksi</option>
                  <option value="TOPICAL">Topikal</option>
                  <option value="SURGICAL">Bedah</option>
                  <option value="DISPOSABLE">Disposable</option>
                  <option value="RAW_MATERIAL">Bahan Baku</option>
                  <option value="LABORATORY">Laboratorium</option>
                </SelectInput>
              </Field>
              <Field label="Satuan" required>
                <SelectInput
                  value={form.unitId}
                  onChange={(event) =>
                    setForm((prev) => ({ ...prev, unitId: event.target.value === '' ? '' : Number(event.target.value) }))
                  }
                >
                  <option value="">Pilih satuan...</option>
                  {(units.data ?? []).map((option) => (
                    <option key={option.id} value={option.id}>
                      {formatOptionLabel(option)}
                    </option>
                  ))}
                </SelectInput>
              </Field>
              <Field label="Kategori">
                <SelectInput
                  value={form.categoryId}
                  onChange={(event) =>
                    setForm((prev) => ({ ...prev, categoryId: event.target.value === '' ? '' : Number(event.target.value) }))
                  }
                >
                  <option value="">Tanpa kategori</option>
                  {(categories.data ?? []).map((option) => (
                    <option key={option.id} value={option.id}>
                      {formatOptionLabel(option)}
                    </option>
                  ))}
                </SelectInput>
              </Field>
              <Field label="Brand">
                <SelectInput
                  value={form.brandId}
                  onChange={(event) =>
                    setForm((prev) => ({ ...prev, brandId: event.target.value === '' ? '' : Number(event.target.value) }))
                  }
                >
                  <option value="">Tanpa brand</option>
                  {(brands.data ?? []).map((option) => (
                    <option key={option.id} value={option.id}>
                      {formatOptionLabel(option)}
                    </option>
                  ))}
                </SelectInput>
              </Field>
              <Field label="Jenis Limbah B3 Default">
                <SelectInput
                  value={form.defaultWasteTypeId}
                  onChange={(event) =>
                    setForm((prev) => ({ ...prev, defaultWasteTypeId: event.target.value === '' ? '' : Number(event.target.value) }))
                  }
                >
                  <option value="">Tidak ada default</option>
                  {(wasteTypes.data ?? []).map((option) => (
                    <option key={option.id} value={option.id}>
                      {formatOptionLabel(option)}
                    </option>
                  ))}
                </SelectInput>
              </Field>
            </div>
          </SectionCard>

          <SectionCard title="Kontrol & Penyimpanan" description="Atribut batch, expiry, dan suhu penyimpanan bahan.">
            <div className="grid gap-3 sm:grid-cols-2">
              <Toggle
                label="Track Batch"
                description="Wajib nomor batch saat stok masuk."
                checked={form.isTrackedBatch}
                onChange={(next) => setForm((prev) => ({ ...prev, isTrackedBatch: next }))}
              />
              <Toggle
                label="Track Expiry"
                description="Wajib tanggal kedaluwarsa."
                checked={form.isTrackedExpiry}
                onChange={(next) => setForm((prev) => ({ ...prev, isTrackedExpiry: next }))}
              />
              <Toggle
                label="Cold Chain"
                description="Harus disimpan pada suhu terkontrol."
                checked={form.requiresColdChain}
                onChange={(next) => setForm((prev) => ({ ...prev, requiresColdChain: next }))}
              />
              <Toggle
                label="Approval Dokter"
                description="Penggunaan bahan memerlukan approval dokter."
                checked={form.requiresDoctorApproval}
                onChange={(next) => setForm((prev) => ({ ...prev, requiresDoctorApproval: next }))}
              />
            </div>
          </SectionCard>
        </div>

        <div className="space-y-4">
          <SectionCard title="Status & Stok">
            <Toggle
              label="Bahan Baku Aktif"
              description="Nonaktif menyembunyikan bahan dari builder BOM."
              checked={form.isActive}
              onChange={(next) => setForm((prev) => ({ ...prev, isActive: next }))}
            />
            <div className="mt-4">
              <Field label="Min. Stok Alert" hint="Ambang batas peringatan stok rendah.">
                <TextInput
                  type="number"
                  min="0"
                  value={form.minStockAlert}
                  onChange={(event) => setForm((prev) => ({ ...prev, minStockAlert: event.target.value }))}
                />
              </Field>
            </div>
          </SectionCard>
          <SectionCard title="Info">
            <p className="text-[11px] text-[var(--text-secondary)]">
              Bahan baku digunakan di dalam BOM treatment. Setelah disimpan, bahan akan muncul di ingredient picker pada tab
              Formularium treatment.
            </p>
          </SectionCard>
        </div>
      </div>
      )}
    </div>
  )
}
