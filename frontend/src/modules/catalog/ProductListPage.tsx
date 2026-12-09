import { useQuery } from '@tanstack/react-query'
import { ArrowRight, Boxes, FlaskConical, Package, Plus, Search, Sparkles } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { ingredientApi } from '../master/ingredient/api'
import type { Ingredient } from '../master/ingredient/types'
import { productApi } from '../master/product/api'
import type { Product } from '../master/product/types'
import { formatNumber, formatRupiah } from './format'
import { useAllCatalogPrices } from './hooks'
import {
  Alert,
  Badge,
  Button,
  EmptyState,
  LoadingBlock,
  PageHeader,
  TextInput,
  type BadgeTone,
} from './ui'

type CatalogFilter = 'all' | 'goods' | 'ingredients' | 'recipe' | 'sellable' | 'not_sellable' | 'preorder'

interface GoodsRow {
  kind: 'goods'
  id: number
  code: string
  name: string
  description: string | null
  categoryName: string | null
  unitName: string | null
  typeLabel: string
  isActive: boolean
  isPreorder: boolean
  isRecipe: boolean
  isSellable: boolean
  recipeVersion: number
  preorderLead: number | null
  updatedAt: string
}

interface IngredientRow {
  kind: 'ingredient'
  id: number
  code: string
  name: string
  description: string | null
  categoryName: string | null
  unitName: string | null
  typeLabel: string
  isActive: boolean
  isPreorder: false
  isRecipe: false
  isSellable: false
  recipeVersion: 0
  preorderLead: null
  updatedAt: string
}

type CatalogRow = GoodsRow | IngredientRow

const PRODUCT_TYPE_LABEL: Record<string, string> = {
  RETAIL: 'Retail',
  PHARMACY: 'Farmasi',
  RECIPE: 'Racikan',
  COMPOUND_RECIPE: 'Racikan',
  DEVICE_RETAIL: 'Alat Kesehatan',
}

const INGREDIENT_TYPE_LABEL: Record<string, string> = {
  INJECTABLE: 'Injeksi',
  TOPICAL: 'Topikal',
  SURGICAL: 'Bedah',
  RAW_MATERIAL: 'Bahan Baku',
  DISPOSABLE: 'Disposable',
  LABORATORY: 'Laboratorium',
}

function toGoodsRow(product: Product): GoodsRow {
  return {
    kind: 'goods',
    id: product.id,
    code: product.sku,
    name: product.name,
    description: product.description,
    categoryName: product.category_name ?? null,
    unitName: product.unit_name ?? null,
    typeLabel: PRODUCT_TYPE_LABEL[product.product_type] ?? product.product_type,
    isActive: product.is_active,
    isPreorder: product.is_preorder,
    isRecipe: product.is_recipe || product.product_type === 'RECIPE' || product.product_type === 'COMPOUND_RECIPE',
    isSellable: product.is_sellable,
    recipeVersion: product.recipe_version ?? 1,
    preorderLead: product.preorder_lead_time_days,
    updatedAt: product.updated_at,
  }
}

function toIngredientRow(ingredient: Ingredient): IngredientRow {
  return {
    kind: 'ingredient',
    id: ingredient.id,
    code: ingredient.code,
    name: ingredient.name,
    description: ingredient.description,
    categoryName: ingredient.category_name ?? null,
    unitName: ingredient.unit_name ?? null,
    typeLabel: INGREDIENT_TYPE_LABEL[ingredient.ingredient_type] ?? ingredient.ingredient_type,
    isActive: ingredient.is_active,
    isPreorder: false,
    isRecipe: false,
    isSellable: false,
    recipeVersion: 0,
    preorderLead: null,
    updatedAt: ingredient.updated_at,
  }
}

const PAGE_SIZE = 10

export function ProductListPage({ initialFilter = 'all' }: { initialFilter?: CatalogFilter }) {
  const [filter, setFilter] = useState<CatalogFilter>(initialFilter)
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)

  const productsQuery = useQuery({
    queryKey: ['catalog-products'],
    queryFn: () => productApi.list({ limit: 100, sort_by: 'name', sort_order: 'asc' }),
  })
  const ingredientsQuery = useQuery({
    queryKey: ['catalog-ingredients'],
    queryFn: () => ingredientApi.list({ limit: 100, sort_by: 'name', sort_order: 'asc' }),
  })
  const pricesQuery = useAllCatalogPrices()

  const pricesByProduct = useMemo(() => {
    const map = new Map<number, { regular: number; bottom: number; currency: string; overrides: number; hasGlobal: boolean }>()
    for (const price of pricesQuery.data ?? []) {
      if (!price.product_id || !price.is_active) continue
      const current = map.get(price.product_id) ?? {
        regular: 0,
        bottom: 0,
        currency: price.currency_code ?? 'IDR',
        overrides: 0,
        hasGlobal: false,
      }
      if (price.outlet_id === null) {
        current.regular = price.regular_price
        current.bottom = price.bottom_price
        current.currency = price.currency_code ?? current.currency
        current.hasGlobal = true
      } else {
        current.overrides += 1
      }
      map.set(price.product_id, current)
    }
    return map
  }, [pricesQuery.data])

  const rows = useMemo(() => {
    const goods = (productsQuery.data?.data ?? []).map(toGoodsRow)
    const ingredients = (ingredientsQuery.data?.data ?? []).map(toIngredientRow)
    const merged: CatalogRow[] = [...goods, ...ingredients]
    const term = search.trim().toLowerCase()
    return merged
      .filter((row) => {
        if (filter === 'goods' && row.kind !== 'goods') return false
        if (filter === 'ingredients' && row.kind !== 'ingredient') return false
        if (filter === 'recipe' && (row.kind !== 'goods' || !row.isRecipe)) return false
        if (filter === 'sellable' && (row.kind !== 'goods' || !row.isSellable)) return false
        if (filter === 'not_sellable' && (row.kind !== 'goods' || row.isSellable)) return false
        if (filter === 'preorder' && (row.kind !== 'goods' || !row.isPreorder)) return false
        if (!term) return true
        return [row.name, row.code, row.categoryName ?? '', row.typeLabel]
          .join(' ')
          .toLowerCase()
          .includes(term)
      })
      .sort((a, b) => a.name.localeCompare(b.name))
  }, [productsQuery.data, ingredientsQuery.data, filter, search])

  const totalPages = Math.max(1, Math.ceil(rows.length / PAGE_SIZE))
  const currentPage = Math.min(page, totalPages)
  const pageRows = rows.slice((currentPage - 1) * PAGE_SIZE, currentPage * PAGE_SIZE)

  const isLoading = productsQuery.isLoading || ingredientsQuery.isLoading
  const error = productsQuery.error ?? ingredientsQuery.error

  const pills: Array<{ id: CatalogFilter; label: string; icon: typeof Boxes; count: number }> = [
    { id: 'all', label: 'Semua', icon: Boxes, count: (productsQuery.data?.data.length ?? 0) + (ingredientsQuery.data?.data.length ?? 0) },
    { id: 'goods', label: 'Produk Jual (Goods)', icon: Package, count: productsQuery.data?.data.length ?? 0 },
    { id: 'ingredients', label: 'Bahan Baku (Ingredients)', icon: FlaskConical, count: ingredientsQuery.data?.data.length ?? 0 },
    { id: 'recipe', label: 'Produk Racikan (RECIPE)', icon: FlaskConical, count: (productsQuery.data?.data ?? []).filter((p) => p.is_recipe || p.product_type === 'RECIPE' || p.product_type === 'COMPOUND_RECIPE').length },
    { id: 'sellable', label: 'Dapat Dijual', icon: Package, count: (productsQuery.data?.data ?? []).filter((p) => p.is_sellable).length },
    { id: 'not_sellable', label: 'Tidak Dijual', icon: Package, count: (productsQuery.data?.data ?? []).filter((p) => !p.is_sellable).length },
    { id: 'preorder', label: 'Pre-Order Only', icon: Sparkles, count: (productsQuery.data?.data ?? []).filter((p) => p.is_preorder).length },
  ]

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Master Catalog"
        title="Products"
        description="Katalog terpadu produk jual (retail goods) dan bahan baku (ingredients) dengan harga nasional, floor price, dan override cabang."
        actions={
          <PermissionGuard permission="master:product:create">
            <Link to={filter === 'ingredients' ? '/master/ingredients/new' : '/master/products/new'}>
              <Button variant="primary">
                <Plus className="h-4 w-4" />
                {filter === 'ingredients' ? 'Tambah Bahan Baku' : 'Tambah Produk'}
              </Button>
            </Link>
          </PermissionGuard>
        }
      />

      {error && <Alert tone="error">{extractErrorMessage(error, 'Gagal memuat katalog produk')}</Alert>}

      <div className="flex flex-col gap-3 rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4 shadow-xs lg:flex-row lg:items-center lg:justify-between">
        <div className="flex flex-wrap items-center gap-2">
          {pills.map((pill) => {
            const Icon = pill.icon
            const active = filter === pill.id
            return (
              <button
                key={pill.id}
                type="button"
                onClick={() => {
                  setFilter(pill.id)
                  setPage(1)
                }}
                className={
                  'inline-flex items-center gap-1.5 rounded-full border px-3 py-1.5 text-xs font-semibold transition ' +
                  (active
                    ? 'border-[var(--primary)] bg-[var(--primary)] text-white shadow-xs'
                    : 'border-[var(--border-card)] text-[var(--text-secondary)] hover:border-[var(--primary)] hover:text-[var(--primary)]')
                }
              >
                <Icon className="h-3.5 w-3.5" />
                {pill.label}
                <span className={'rounded-full px-1.5 text-[10px] ' + (active ? 'bg-white/20' : 'bg-[var(--bg-muted)]')}>
                  {pill.count}
                </span>
              </button>
            )
          })}
        </div>
        <div className="relative w-full lg:max-w-xs">
          <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
          <TextInput
            value={search}
            onChange={(event) => {
              setSearch(event.target.value)
              setPage(1)
            }}
            placeholder="Cari nama, SKU, atau kategori..."
            className="pl-10"
            aria-label="Cari katalog"
          />
        </div>
      </div>

      {isLoading ? (
        <LoadingBlock label="Memuat katalog..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={Boxes}
          title="Tidak ada item katalog"
          description="Ubah filter atau tambahkan produk/bahan baku baru untuk mulai membangun katalog."
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[980px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="px-5 py-3">Nama Item</th>
                  <th className="px-3 py-3">Tipe</th>
                  <th className="px-3 py-3">Kategori</th>
                  <th className="px-3 py-3">Satuan</th>
                  <th className="px-3 py-3 text-right">Harga Regular</th>
                  <th className="px-3 py-3 text-right">Floor Price</th>
                  <th className="px-3 py-3 text-center">Override</th>
                  <th className="px-3 py-3 text-center">Status</th>
                  <th className="px-5 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {pageRows.map((row) => {
                  const price = row.kind === 'goods' ? pricesByProduct.get(row.id) : undefined
                  const editPath = row.kind === 'goods' ? `/master/products/${row.id}` : `/master/ingredients/${row.id}`
                  return (
                    <tr key={`${row.kind}-${row.id}`} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                      <td className="px-5 py-3">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <Link to={editPath} className="text-sm font-semibold text-[var(--text-primary)] hover:text-[var(--primary)]">
                            {row.name}
                          </Link>
                          {row.kind === 'goods' && row.isPreorder && (
                            <Badge tone="warning">PO • {formatNumber(row.preorderLead ?? 0)} Hari</Badge>
                          )}
                          {row.kind === 'goods' && row.isRecipe && (
                            <Badge tone="primary">Racikan · Formula v{row.recipeVersion || 1}</Badge>
                          )}
                          {row.kind === 'goods' && !row.isSellable && <Badge tone="warning">Tidak Dijual</Badge>}
                          {row.kind === 'ingredient' && <Badge tone="info">Bahan Baku</Badge>}
                        </div>
                        <p className="mt-0.5 font-mono text-[11px] text-[var(--text-secondary)]">{row.code}</p>
                      </td>
                      <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.typeLabel}</td>
                      <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.categoryName || '-'}</td>
                      <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.unitName || '-'}</td>
                      <td className="px-3 py-3 text-right">
                        {row.kind === 'ingredient' ? (
                          <span className="text-xs text-[var(--text-secondary)]">Bahan baku</span>
                        ) : price?.hasGlobal ? (
                          <span className="text-xs font-semibold text-[var(--text-primary)]">
                            {formatRupiah(price.regular, price.currency)}
                          </span>
                        ) : (
                          <span className="text-xs text-[var(--text-secondary)]">Belum diatur</span>
                        )}
                      </td>
                      <td className="px-3 py-3 text-right">
                        {row.kind === 'goods' && price?.hasGlobal ? (
                          <span className="text-[11px] text-[var(--text-secondary)]">Floor: {formatRupiah(price.bottom, price.currency)}</span>
                        ) : (
                          <span className="text-[11px] text-[var(--text-secondary)]">-</span>
                        )}
                      </td>
                      <td className="px-3 py-3 text-center">
                        {row.kind === 'goods' && price && price.overrides > 0 ? (
                          <Badge tone="primary">{price.overrides} cabang</Badge>
                        ) : (
                          <span className="text-[11px] text-[var(--text-secondary)]">—</span>
                        )}
                      </td>
                      <td className="px-3 py-3 text-center">
                        <Badge tone={(row.isActive ? 'success' : 'danger') as BadgeTone}>{row.isActive ? 'Aktif' : 'Nonaktif'}</Badge>
                      </td>
                      <td className="px-5 py-3 text-right">
                        <Link to={editPath}>
                          <Button variant="secondary">
                            Buka <ArrowRight className="h-3.5 w-3.5" />
                          </Button>
                        </Link>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
          <div className="flex flex-col items-center justify-between gap-2 border-t border-[var(--border-card)] px-5 py-3 text-xs text-[var(--text-secondary)] sm:flex-row">
            <span>
              Menampilkan {pageRows.length} dari {rows.length} item
            </span>
            <div className="flex items-center gap-2">
              <Button variant="ghost" onClick={() => setPage((p) => Math.max(1, p - 1))} disabled={currentPage <= 1}>
                Sebelumnya
              </Button>
              <span className="font-semibold text-[var(--text-primary)]">
                {currentPage} / {totalPages}
              </span>
              <Button variant="ghost" onClick={() => setPage((p) => Math.min(totalPages, p + 1))} disabled={currentPage >= totalPages}>
                Berikutnya
              </Button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
