import { useQuery } from '@tanstack/react-query'
import { apiClient, type ApiEnvelope } from '../../api/client'
import { useAuth } from '../../contexts/auth-context'
import { catalogpriceApi } from '../master/catalogprice/api'
import type { ListCatalogPriceFilter } from '../master/catalogprice/types'
import { catalogpricehistoryApi } from '../logs/catalogpricehistory/api'
import type { ListCatalogPriceHistoryFilter } from '../logs/catalogpricehistory/types'
import { treatmentingredientApi } from '../master/treatmentingredient/api'
import { treatmentingredienthistoryApi } from '../logs/treatmentingredienthistory/api'
import type { ListTreatmentIngredientHistoryFilter } from '../logs/treatmentingredienthistory/types'
import { packagebenefitApi } from '../master/packagebenefit/api'
import { packagebenefititemApi } from '../master/packagebenefititem/api'
import { membershipbenefitApi } from '../master/membershipbenefit/api'
import { membershipbenefititemApi } from '../master/membershipbenefititem/api'

export interface ReferenceOption {
  id: number
  code?: string | null
  name?: string | null
  full_name?: string | null
  title?: string | null
  is_active?: boolean
  [key: string]: unknown
}

export type CatalogItemType = 'PRODUCT' | 'TREATMENT' | 'ADMIN_FEE' | 'PACKAGE' | 'MEMBERSHIP'

export interface CatalogStructureHistoryEntry {
  id: number
  domain_type: 'PACKAGE' | 'MEMBERSHIP'
  parent_id: number
  target_level: 'BENEFIT' | 'ITEM'
  target_id: number | null
  action_type: 'ADD' | 'UPDATE' | 'REMOVE'
  summary: string
  old_data: Record<string, unknown> | null
  new_data: Record<string, unknown> | null
  changed_by_user_id: string | null
  changed_by_user_name?: string | null
  changed_at: string
}

export function useCatalogStructureHistory(
  domainType: 'PACKAGE' | 'MEMBERSHIP',
  parentId: number,
  enabled = true,
) {
  return useQuery({
    queryKey: ['logs', 'catalog-structure-histories', domainType, parentId],
    enabled: enabled && parentId > 0,
    queryFn: async () => {
      const { data } = await apiClient.get<
        CatalogStructureHistoryEntry[] | { items: CatalogStructureHistoryEntry[] }
      >('/logs/catalog-structure-histories', {
        params: {
          domain_type: domainType,
          parent_id: parentId,
          limit: 100,
        },
      })
      const list = Array.isArray(data) ? data : (data.items ?? [])
      return list
        .filter((row) => row.domain_type === domainType && row.parent_id === parentId)
        .sort((a, b) => new Date(b.changed_at).getTime() - new Date(a.changed_at).getTime())
    },
  })
}

async function fetchOptions(path: string): Promise<ReferenceOption[]> {
  const res = await apiClient.get<ApiEnvelope<ReferenceOption[] | { items?: ReferenceOption[] }>>(path, {
    params: { limit: 100 },
  })
  const payload = res.data.data
  if (Array.isArray(payload)) return payload
  return payload?.items ?? []
}

export function useCatalogCategories() {
  const { hasPermission } = useAuth()
  return useQuery({
    queryKey: ['catalog-ref', 'categories'],
    queryFn: () => fetchOptions('/master/catalog-categories'),
    staleTime: 60_000,
    enabled: hasPermission('master:catalog_category:read'),
  })
}

export function useBrands() {
  const { hasPermission } = useAuth()
  return useQuery({
    queryKey: ['catalog-ref', 'brands'],
    queryFn: () => fetchOptions('/master/brands'),
    staleTime: 60_000,
    enabled: hasPermission('master:brand:read'),
  })
}

export function useUnits() {
  const { hasPermission } = useAuth()
  return useQuery({
    queryKey: ['catalog-ref', 'units'],
    queryFn: () => fetchOptions('/master/units'),
    staleTime: 60_000,
    enabled: hasPermission('master:unit:read'),
  })
}

export function useWasteTypes() {
  const { hasPermission } = useAuth()
  return useQuery({
    queryKey: ['catalog-ref', 'waste-types'],
    queryFn: () => fetchOptions('/master/waste-types'),
    staleTime: 60_000,
    enabled: hasPermission('master:waste_type:read'),
  })
}

export function useOutlets() {
  const { hasPermission } = useAuth()
  return useQuery({
    queryKey: ['catalog-ref', 'outlets'],
    queryFn: () => fetchOptions('/master/outlets'),
    staleTime: 60_000,
    enabled: hasPermission('master:outlet:read'),
  })
}

export function useCurrencies() {
  const { hasPermission } = useAuth()
  return useQuery({
    queryKey: ['catalog-ref', 'currencies'],
    queryFn: () => fetchOptions('/master/currencies'),
    staleTime: 60_000,
    enabled: hasPermission('master:currency:read'),
  })
}

export function useTaxRates() {
  const { hasPermission } = useAuth()
  return useQuery({
    queryKey: ['catalog-ref', 'tax-rates'],
    queryFn: () => fetchOptions('/master/tax-rates'),
    staleTime: 60_000,
    enabled: hasPermission('master:tax_rate:read'),
  })
}

export function useProductOptions() {
  const { hasPermission } = useAuth()
  return useQuery({
    queryKey: ['catalog-ref', 'products'],
    queryFn: () => fetchOptions('/master/products'),
    staleTime: 60_000,
    enabled: hasPermission('master:product:read'),
  })
}

export function useTreatmentOptions() {
  const { hasPermission } = useAuth()
  return useQuery({
    queryKey: ['catalog-ref', 'treatments'],
    queryFn: () => fetchOptions('/master/treatments'),
    staleTime: 60_000,
    enabled: hasPermission('master:treatment:read'),
  })
}

export function useIngredientOptions() {
  const { hasPermission } = useAuth()
  return useQuery({
    queryKey: ['catalog-ref', 'ingredients'],
    queryFn: () => fetchOptions('/master/ingredients'),
    staleTime: 60_000,
    enabled: hasPermission('master:ingredient:read'),
  })
}

function priceFilter(itemType: CatalogItemType, ownerId: number): ListCatalogPriceFilter {
  switch (itemType) {
    case 'PRODUCT':
      return { product_id: ownerId }
    case 'TREATMENT':
      return { treatment_id: ownerId }
    case 'ADMIN_FEE':
      return { administration_fee_id: ownerId }
    case 'PACKAGE':
      return { package_id: ownerId }
    case 'MEMBERSHIP':
      return { membership_id: ownerId }
  }
}

function historyFilter(itemType: CatalogItemType, ownerId: number): ListCatalogPriceHistoryFilter {
  switch (itemType) {
    case 'PRODUCT':
      return { product_id: ownerId }
    case 'TREATMENT':
      return { treatment_id: ownerId }
    case 'ADMIN_FEE':
      return { administration_fee_id: ownerId }
    case 'PACKAGE':
      return { package_id: ownerId }
    case 'MEMBERSHIP':
      return { membership_id: ownerId }
  }
}

export function useAllCatalogPrices() {
  return useQuery({
    queryKey: ['catalog-prices', 'all'],
    queryFn: async () => {
      const envelope = await catalogpriceApi.list({ limit: 100, is_active: true, sort_by: 'id', sort_order: 'asc' })
      return envelope.data ?? []
    },
    staleTime: 30_000,
  })
}

export function useEntityPrices(itemType: CatalogItemType, ownerId: number, enabled = true) {
  return useQuery({
    queryKey: ['catalog-prices', itemType, ownerId],
    queryFn: async () => {
      const envelope = await catalogpriceApi.list({
        ...priceFilter(itemType, ownerId),
        limit: 100,
        sort_by: 'outlet_id',
        sort_order: 'asc',
      })
      return envelope.data ?? []
    },
    enabled: enabled && ownerId > 0,
  })
}

export function usePriceHistory(itemType: CatalogItemType, ownerId: number, enabled = true) {
  return useQuery({
    queryKey: ['catalog-price-history', itemType, ownerId],
    queryFn: async () => {
      const envelope = await catalogpricehistoryApi.list({
        ...historyFilter(itemType, ownerId),
        limit: 100,
        sort_by: 'changed_at',
        sort_order: 'desc',
      })
      return envelope.data ?? []
    },
    enabled: enabled && ownerId > 0,
  })
}

export function useTreatmentIngredients(treatmentId: number, enabled = true) {
  return useQuery({
    queryKey: ['catalog-treatment-ingredients', treatmentId],
    queryFn: async () => {
      const envelope = await treatmentingredientApi.list({
        treatment_id: treatmentId,
        limit: 100,
        sort_by: 'id',
        sort_order: 'asc',
      })
      return envelope.data ?? []
    },
    enabled: enabled && treatmentId > 0,
  })
}

export function useTreatmentIngredientHistory(treatmentId: number, enabled = true) {
  return useQuery({
    queryKey: ['catalog-treatment-ingredient-history', treatmentId],
    queryFn: async () => {
      const filter: ListTreatmentIngredientHistoryFilter = {
        treatment_id: treatmentId,
        limit: 100,
        sort_by: 'changed_at',
        sort_order: 'desc',
      }
      const envelope = await treatmentingredienthistoryApi.list(filter)
      return envelope.data ?? []
    },
    enabled: enabled && treatmentId > 0,
  })
}

export function usePackageBenefits(packageId: number, enabled = true) {
  return useQuery({
    queryKey: ['catalog-package-benefits', packageId],
    queryFn: async () => {
      const envelope = await packagebenefitApi.list({
        package_id: packageId,
        limit: 100,
        sort_by: 'sort_order',
        sort_order: 'asc',
      })
      return envelope.data ?? []
    },
    enabled: enabled && packageId > 0,
  })
}

export function usePackageBenefitItems(benefitId: number, enabled = true) {
  return useQuery({
    queryKey: ['catalog-package-benefit-items', benefitId],
    queryFn: async () => {
      const envelope = await packagebenefititemApi.list({
        package_benefit_id: benefitId,
        limit: 100,
        sort_by: 'id',
        sort_order: 'asc',
      })
      return envelope.data ?? []
    },
    enabled: enabled && benefitId > 0,
  })
}

export function useMembershipBenefits(membershipId: number, enabled = true) {
  return useQuery({
    queryKey: ['catalog-membership-benefits', membershipId],
    queryFn: async () => {
      const envelope = await membershipbenefitApi.list({
        membership_id: membershipId,
        limit: 100,
        sort_by: 'sort_order',
        sort_order: 'asc',
      })
      return envelope.data ?? []
    },
    enabled: enabled && membershipId > 0,
  })
}

export function useMembershipBenefitItems(benefitId: number, enabled = true) {
  return useQuery({
    queryKey: ['catalog-membership-benefit-items', benefitId],
    queryFn: async () => {
      const envelope = await membershipbenefititemApi.list({
        membership_benefit_id: benefitId,
        limit: 100,
        sort_by: 'id',
        sort_order: 'asc',
      })
      return envelope.data ?? []
    },
    enabled: enabled && benefitId > 0,
  })
}

export function formatOptionLabel(option: ReferenceOption): string {
  const code = option.code ? String(option.code) : ''
  const label = option.name ? String(option.name) : option.full_name ? String(option.full_name) : option.title ? String(option.title) : ''
  const parts = [code ? `[${code}]` : '', label].filter(Boolean)
  return parts.length > 0 ? parts.join(' ') : `#${option.id}`
}
