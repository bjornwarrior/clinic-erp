import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, Boxes, FlaskConical, History, Info, Ruler, Save, Wallet } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { DocumentActionMenu } from '../documents/DocumentActionMenu'
import { productApi } from '../master/product/api'
import type { CreateProductPayload, Product } from '../master/product/types'
import { AuditTimeline } from './AuditTimeline'
import { ItemUnitConversionTab } from './ItemUnitConversionTab'
import { PriceMatrixTab } from './PriceMatrixTab'
import { ProductRecipeTab } from './ProductRecipeTab'
import { formatOptionLabel, useBrands, useCatalogCategories, useUnits, useWasteTypes } from './hooks'
import {
  Alert,
  Badge,
  Button,
  Field,
  SectionCard,
  SelectInput,
  TabBar,
  TextArea,
  TextInput,
  Toggle,
} from './ui'

interface ProductFormState {
  sku: string
  barcode: string
  name: string
  description: string
  productType: string
  categoryId: number | ''
  brandId: number | ''
  unitId: number | ''
  defaultWasteTypeId: number | ''
  isTrackedSerial: boolean
  isTrackedBatch: boolean
  isRecipe: boolean
  isSellable: boolean
  requiresPrescription: boolean
  isPreorder: boolean
  preorderLeadTimeDays: string
  minStockAlert: string
  isActive: boolean
}

function emptyProductForm(): ProductFormState {
  return {
    sku: '',
    barcode: '',
    name: '',
    description: '',
    productType: 'RETAIL',
    categoryId: '',
    brandId: '',
    unitId: '',
    defaultWasteTypeId: '',
    isTrackedSerial: false,
    isTrackedBatch: false,
    isRecipe: false,
    isSellable: true,
    requiresPrescription: false,
    isPreorder: false,
    preorderLeadTimeDays: '',
    minStockAlert: '0',
    isActive: true,
  }
}

function fromProduct(product: Product): ProductFormState {
  return {
    sku: product.sku,
    barcode: product.barcode ?? '',
    name: product.name,
    description: product.description ?? '',
    productType: product.product_type,
    categoryId: product.category_id ?? '',
    brandId: product.brand_id ?? '',
    unitId: product.unit_id,
    defaultWasteTypeId: product.default_waste_type_id ?? '',
    isTrackedSerial: product.is_tracked_serial,
    isTrackedBatch: product.is_tracked_batch,
    isRecipe: product.is_recipe,
    isSellable: product.is_sellable,
    requiresPrescription: product.requires_prescription,
    isPreorder: product.is_preorder,
    preorderLeadTimeDays: product.preorder_lead_time_days === null ? '' : String(product.preorder_lead_time_days),
    minStockAlert: String(product.min_stock_alert),
    isActive: product.is_active,
  }
}

function toProductPayload(form: ProductFormState): CreateProductPayload {
  return {
    sku: form.sku.trim(),
    barcode: form.barcode.trim() ? form.barcode.trim() : null,
    name: form.name.trim(),
    description: form.description.trim() ? form.description.trim() : null,
    product_type: form.productType,
    category_id: form.categoryId === '' ? null : Number(form.categoryId),
    brand_id: form.brandId === '' ? null : Number(form.brandId),
    unit_id: Number(form.unitId),
    default_waste_type_id: form.defaultWasteTypeId === '' ? null : Number(form.defaultWasteTypeId),
    is_tracked_serial: form.isTrackedSerial,
    is_tracked_batch: form.isTrackedBatch,
    is_recipe: form.isRecipe,
    is_sellable: form.isSellable,
    requires_prescription: form.requiresPrescription,
    is_preorder: form.isPreorder,
    preorder_lead_time_days: form.isPreorder
      ? form.preorderLeadTimeDays === ''
        ? null
        : Number(form.preorderLeadTimeDays)
      : null,
    min_stock_alert: Number(form.minStockAlert || 0),
    is_active: form.isActive,
  }
}

const TABS = [
  { id: 'general', label: 'General & Rules', icon: Info },
  { id: 'pricing', label: 'Pricing & Floor Price', icon: Wallet },
  { id: 'recipe', label: 'Prescription / Recipes (BOM)', icon: FlaskConical },
  { id: 'uom', label: 'Konversi Satuan', icon: Ruler },
  { id: 'attributes', label: 'Atribut & Pelacakan', icon: Boxes },
  { id: 'audit', label: 'Audit History', icon: History },
]

export function ProductWorkspace() {
  const { id } = useParams<{ id: string }>()
  const isNew = !id
  const productId = id ? Number(id) : 0
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [tab, setTab] = useState('general')
  const [form, setForm] = useState<ProductFormState>(emptyProductForm)
  const [error, setError] = useState<string | null>(null)
  const [banner, setBanner] = useState<string | null>(null)

  const categories = useCatalogCategories()
  const brands = useBrands()
  const units = useUnits()
  const wasteTypes = useWasteTypes()

  const productQuery = useQuery({
    queryKey: ['catalog-product', productId],
    queryFn: () => productApi.getById(productId),
    enabled: productId > 0,
  })

  useEffect(() => {
    if (productQuery.data) {
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setForm(fromProduct(productQuery.data))
    }
  }, [productQuery.data])

  const saveMutation = useMutation({
    mutationFn: () => {
      const payload = toProductPayload(form)
      return productId > 0 ? productApi.update(productId, payload) : productApi.create(payload)
    },
    onSuccess: (saved) => {
      setError(null)
      setBanner(isNew ? 'Produk berhasil dibuat. Lanjutkan mengatur harga & atribut.' : 'Produk berhasil diperbarui.')
      setForm(fromProduct(saved))
      void queryClient.invalidateQueries({ queryKey: ['catalog-products'] })
      void queryClient.invalidateQueries({ queryKey: ['catalog-product', saved.id] })
      if (isNew) {
        navigate(`/master/products/${saved.id}`, { replace: true })
      }
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan produk')),
  })

  const validation = useMemo(() => {
    if (!form.sku.trim()) return 'SKU wajib diisi.'
    if (!form.name.trim()) return 'Nama produk wajib diisi.'
    if (form.unitId === '') return 'Satuan wajib dipilih.'
    if (form.isPreorder && form.preorderLeadTimeDays.trim() === '') {
      return 'Lead time pre-order wajib diisi (dalam hari).'
    }
    if (form.isPreorder && Number(form.preorderLeadTimeDays) < 0) {
      return 'Lead time pre-order tidak boleh negatif.'
    }
    return null
  }, [form])

  const recipeVisible = form.isRecipe || form.productType === 'RECIPE' || form.productType === 'COMPOUND_RECIPE'
  const availableTabs = TABS.filter((item) => item.id !== 'recipe' || recipeVisible).map((item) => ({
    ...item,
    disabled: isNew && (item.id === 'pricing' || item.id === 'audit' || item.id === 'recipe' || item.id === 'uom'),
  }))

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-center gap-3">
          <Link
            to="/master/products"
            className="inline-flex h-9 w-9 items-center justify-center rounded-xl border border-[var(--border-card)] text-[var(--text-secondary)] hover:border-[var(--primary)] hover:text-[var(--primary)]"
            aria-label="Kembali ke daftar produk"
          >
            <ArrowLeft className="h-4 w-4" />
          </Link>
          <div>
            <p className="text-[11px] font-bold uppercase tracking-[0.18em] text-[var(--primary)]">Product Workspace</p>
            <h1 className="text-xl font-bold text-[var(--text-primary)]">
              {isNew ? 'Produk Baru' : productQuery.data?.name ?? 'Produk'}
            </h1>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {!isNew && (
            <Badge tone={form.isActive ? 'success' : 'danger'}>{form.isActive ? 'Aktif' : 'Nonaktif'}</Badge>
          )}
          {form.isRecipe && <Badge tone="primary">Racikan</Badge>}
          {form.isPreorder && <Badge tone="warning">Pre-Order</Badge>}
          {!isNew && (
            <DocumentActionMenu
              docType="CATALOG_SKU_SHEET"
              sourceRef={`PRODUCT:${productId}`}
              documentNumber={form.sku || undefined}
              label="Dokumen SKU"
              menuPosition="bottom"
            />
          )}
          <PermissionGuard permission={isNew ? 'master:product:create' : 'master:product:update'}>
            <Button
              variant="primary"
              onClick={() => {
                setError(null)
                if (validation) {
                  setError(validation)
                  setTab('general')
                  return
                }
                saveMutation.mutate()
              }}
              disabled={saveMutation.isPending}
            >
              <Save className="h-4 w-4" />
              {saveMutation.isPending ? 'Menyimpan...' : isNew ? 'Simpan Produk' : 'Simpan Perubahan'}
            </Button>
          </PermissionGuard>
        </div>
      </div>

      {banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}
      {error && <Alert tone="error" onClose={() => setError(null)}>{error}</Alert>}
      {productQuery.isError && (
        <Alert tone="error">{extractErrorMessage(productQuery.error, 'Gagal memuat produk')}</Alert>
      )}

      <TabBar tabs={availableTabs} active={tab} onChange={setTab} />

      {tab === 'general' && (
        <div className="grid gap-4 lg:grid-cols-3">
          <div className="space-y-4 lg:col-span-2">
            <SectionCard title="Identitas Produk" description="SKU unik, nama tampilan, dan deskripsi katalog.">
              <div className="grid gap-4 sm:grid-cols-2">
                <Field label="SKU" required htmlFor="product-sku">
                  <TextInput
                    id="product-sku"
                    value={form.sku}
                    onChange={(event) => setForm((prev) => ({ ...prev, sku: event.target.value }))}
                    placeholder="PRD-0001"
                  />
                </Field>
                <Field label="Barcode" htmlFor="product-barcode">
                  <TextInput
                    id="product-barcode"
                    value={form.barcode}
                    onChange={(event) => setForm((prev) => ({ ...prev, barcode: event.target.value }))}
                    placeholder="Opsional"
                  />
                </Field>
                <div className="sm:col-span-2">
                  <Field label="Nama Produk" required htmlFor="product-name">
                    <TextInput
                      id="product-name"
                      value={form.name}
                      onChange={(event) => setForm((prev) => ({ ...prev, name: event.target.value }))}
                      placeholder="Contoh: Serum Vitamin C 30ml"
                    />
                  </Field>
                </div>
                <div className="sm:col-span-2">
                  <Field label="Deskripsi" htmlFor="product-description">
                    <TextArea
                      id="product-description"
                      rows={3}
                      value={form.description}
                      onChange={(event) => setForm((prev) => ({ ...prev, description: event.target.value }))}
                      placeholder="Deskripsi singkat untuk katalog dan POS"
                    />
                  </Field>
                </div>
              </div>
            </SectionCard>

            <SectionCard title="Klasifikasi & Satuan" description="Menentukan POS, kategori laporan, dan konversi satuan.">
              <div className="grid gap-4 sm:grid-cols-2">
                <Field label="Tipe Produk" required>
                  <SelectInput
                    value={form.productType}
                    onChange={(event) => {
                      const value = event.target.value
                      setForm((prev) => ({
                        ...prev,
                        productType: value,
                        isRecipe: value === 'RECIPE' ? true : prev.isRecipe,
                      }))
                    }}
                  >
                    <option value="RETAIL">Retail</option>
                    <option value="PHARMACY">Farmasi</option>
                    <option value="RECIPE">Racikan (RECIPE)</option>
                    <option value="COMPOUND_RECIPE">Racikan (Legacy)</option>
                    <option value="DEVICE_RETAIL">Alat Kesehatan</option>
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

            <SectionCard title="Pre-Order" description="Aktifkan bila produk dipesan lebih dulu (indent) dan tampilkan lead time.">
              <div className="space-y-3">
                <Toggle
                  label="Produk Pre-Order"
                  description="Barang indent / made-to-order yang dikirim setelah lead time."
                  checked={form.isPreorder}
                  onChange={(next) =>
                    setForm((prev) => ({
                      ...prev,
                      isPreorder: next,
                      preorderLeadTimeDays: next ? prev.preorderLeadTimeDays : '',
                    }))
                  }
                />
                {form.isPreorder && (
                  <Field
                    label="Lead Time (Hari)"
                    required
                    hint="Jumlah hari estimasi barang siap dikirim setelah pembayaran."
                    error={
                      form.preorderLeadTimeDays.trim() !== '' && Number(form.preorderLeadTimeDays) < 0
                        ? 'Lead time tidak boleh negatif.'
                        : null
                    }
                  >
                    <TextInput
                      type="number"
                      min="0"
                      value={form.preorderLeadTimeDays}
                      onChange={(event) => setForm((prev) => ({ ...prev, preorderLeadTimeDays: event.target.value }))}
                      placeholder="Contoh: 7"
                    />
                  </Field>
                )}
              </div>
            </SectionCard>
          </div>

          <div className="space-y-4">
            <SectionCard title="Status">
              <Toggle
                label="Produk Aktif"
                description="Produk nonaktif tidak tampil di POS dan tidak bisa dijual."
                checked={form.isActive}
                onChange={(next) => setForm((prev) => ({ ...prev, isActive: next }))}
              />
              <div className="mt-3">
                <Toggle
                  label="Dapat Dijual (Is Sellable)"
                  description="Matikan untuk produk internal yang hanya dipakai sebagai bahan racikan atau BOM."
                  checked={form.isSellable}
                  onChange={(next) => setForm((prev) => ({ ...prev, isSellable: next }))}
                />
              </div>
              <div className="mt-4 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-3 text-[11px] text-[var(--text-secondary)]">
                <p className="font-semibold text-[var(--text-primary)]">Tips</p>
                <p className="mt-1">Simpan identitas terlebih dahulu, lalu atur harga nasional di tab Pricing agar produk dapat dijual.</p>
              </div>
            </SectionCard>
            {!isNew && productQuery.data && (
              <SectionCard title="Metadata">
                <dl className="space-y-2 text-[11px] text-[var(--text-secondary)]">
                  <div className="flex items-center justify-between gap-2">
                    <dt>ID</dt>
                    <dd className="font-mono text-[var(--text-primary)]">#{productQuery.data.id}</dd>
                  </div>
                  <div className="flex items-center justify-between gap-2">
                    <dt>Dibuat</dt>
                    <dd className="text-[var(--text-primary)]">{productQuery.data.created_at.slice(0, 10)}</dd>
                  </div>
                  <div className="flex items-center justify-between gap-2">
                    <dt>Diperbarui</dt>
                    <dd className="text-[var(--text-primary)]">{productQuery.data.updated_at.slice(0, 10)}</dd>
                  </div>
                </dl>
              </SectionCard>
            )}
          </div>
        </div>
      )}

      {tab === 'pricing' && !isNew && (
        <PriceMatrixTab itemType="PRODUCT" ownerId={productId} ownerLabel={form.name || `Produk #${productId}`} />
      )}

      {tab === 'recipe' && !isNew && (
        <ProductRecipeTab
          productId={productId}
          isRecipe={form.isRecipe}
          onEnableRecipe={() => {
            setForm((prev) => ({ ...prev, isRecipe: true, productType: prev.productType === 'RECIPE' ? prev.productType : 'RECIPE' }))
            setBanner('Atribut racikan diaktifkan. Simpan produk untuk mulai mengelola formula.')
            setTab('general')
          }}
        />
      )}

      {tab === 'uom' && !isNew && (
        <ItemUnitConversionTab itemType="PRODUCT" itemId={productId} itemLabel={form.name} />
      )}

      {tab === 'attributes' && (
        <div className="grid gap-4 lg:grid-cols-3">
          <div className="space-y-4 lg:col-span-2">
            <SectionCard title="Pelacakan Inventori" description="Atribut ini memengaruhi pembuatan batch, serial, dan resep.">
              <div className="grid gap-3 sm:grid-cols-2">
                <Toggle
                  label="Track Serial Number"
                  description="Setiap unit memiliki nomor serial unik."
                  checked={form.isTrackedSerial}
                  onChange={(next) => setForm((prev) => ({ ...prev, isTrackedSerial: next }))}
                />
                <Toggle
                  label="Track Batch / Expiry"
                  description="Wajib batch dan tanggal kedaluwarsa saat penerimaan."
                  checked={form.isTrackedBatch}
                  onChange={(next) => setForm((prev) => ({ ...prev, isTrackedBatch: next }))}
                />
                <Toggle
                  label="Resep / Recipe"
                  description="Produk diracik dari bahan baku (BOM produk)."
                  checked={form.isRecipe}
                  onChange={(next) => setForm((prev) => ({ ...prev, isRecipe: next }))}
                />
                <Toggle
                  label="Butuh Resep Dokter"
                  description="Penjualan memerlukan resep/approval dokter."
                  checked={form.requiresPrescription}
                  onChange={(next) => setForm((prev) => ({ ...prev, requiresPrescription: next }))}
                />
              </div>
            </SectionCard>
            <SectionCard title="Stok Minimum" description="Ambang batas peringatan stok rendah.">
              <Field label="Min. Stok Alert" hint="Nilai 0 berarti tidak ada peringatan otomatis.">
                <TextInput
                  type="number"
                  min="0"
                  value={form.minStockAlert}
                  onChange={(event) => setForm((prev) => ({ ...prev, minStockAlert: event.target.value }))}
                />
              </Field>
            </SectionCard>
          </div>
          <SectionCard title="Ringkasan Atribut">
            <ul className="space-y-2 text-xs text-[var(--text-secondary)]">
              <li className="flex items-center justify-between gap-2">
                <span>Serial</span>
                <Badge tone={form.isTrackedSerial ? 'success' : 'neutral'}>{form.isTrackedSerial ? 'Ya' : 'Tidak'}</Badge>
              </li>
              <li className="flex items-center justify-between gap-2">
                <span>Batch / Expiry</span>
                <Badge tone={form.isTrackedBatch ? 'success' : 'neutral'}>{form.isTrackedBatch ? 'Ya' : 'Tidak'}</Badge>
              </li>
              <li className="flex items-center justify-between gap-2">
                <span>Recipe</span>
                <Badge tone={form.isRecipe ? 'success' : 'neutral'}>{form.isRecipe ? 'Ya' : 'Tidak'}</Badge>
              </li>
              <li className="flex items-center justify-between gap-2">
                <span>Resep Dokter</span>
                <Badge tone={form.requiresPrescription ? 'warning' : 'neutral'}>
                  {form.requiresPrescription ? 'Ya' : 'Tidak'}
                </Badge>
              </li>
            </ul>
          </SectionCard>
        </div>
      )}

      {tab === 'audit' && !isNew && (
        <AuditTimeline itemType="PRODUCT" ownerId={productId} />
      )}
    </div>
  )
}
