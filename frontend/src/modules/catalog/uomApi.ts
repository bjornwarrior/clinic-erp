import { apiClient, type ApiEnvelope } from '../../api/client'
import type {
  CreateUnitConversionPayload,
  InventoryItemType,
  ItemUnitConversionDetail,
} from '../inventory/types'

function basePath(itemType: InventoryItemType): string {
  return itemType === 'PRODUCT' ? '/master/products' : '/master/ingredients'
}

export const uomApi = {
  get: async (itemType: InventoryItemType, itemId: number) => {
    const res = await apiClient.get<ApiEnvelope<ItemUnitConversionDetail>>(
      `${basePath(itemType)}/${itemId}/unit-conversions`,
    )
    return res.data.data
  },
  create: async (itemType: InventoryItemType, itemId: number, payload: CreateUnitConversionPayload) => {
    const res = await apiClient.post<ApiEnvelope<ItemUnitConversionDetail>>(
      `${basePath(itemType)}/${itemId}/unit-conversions`,
      payload,
    )
    return res.data.data
  },
  remove: async (itemType: InventoryItemType, itemId: number, conversionId: number, reason?: string | null) => {
    const res = await apiClient.delete<ApiEnvelope<null>>(
      `${basePath(itemType)}/${itemId}/unit-conversions/${conversionId}`,
      { params: reason ? { reason } : undefined },
    )
    return res.data
  },
}
