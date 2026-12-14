import { ArrowRight } from 'lucide-react'
import { formatNumber, formatRupiah } from '../catalog/format'
import { Field, SelectInput, TextInput } from '../catalog/ui'
import type { ItemUnitOption, SearchItem } from './types'

export function defaultUnitForItem(item: SearchItem | null): number | '' {
  if (!item) return ''
  const preferred = item.conversions.find((conversion) => conversion.is_default_purchase) ?? item.conversions.find((conversion) => conversion.is_base)
  return preferred?.unit_id ?? item.unit_id
}

export function unitFactor(item: SearchItem | null, unitId: number | ''): number {
  if (!item || unitId === '') return 1
  return item.conversions.find((conversion) => conversion.unit_id === unitId)?.conversion_factor ?? 1
}

export function baseQuantity(item: SearchItem | null, unitId: number | '', quantity: string): number {
  const parsed = Number(quantity)
  if (!item || unitId === '' || !Number.isFinite(parsed)) return 0
  return parsed * unitFactor(item, unitId)
}

/**
 * Quantity + packaging-unit fields with a live conversion preview to the item
 * base unit. Used by opening balance, manual movement, and FEFO simulation.
 */
export function UnitQuantityFields({
  item,
  unitId,
  onUnitIdChange,
  quantity,
  onQuantityChange,
  unitCost,
  onUnitCostChange,
  showCost = true,
  quantityLabel = 'Kuantitas',
  disabled,
}: {
  item: SearchItem | null
  unitId: number | ''
  onUnitIdChange: (value: number | '') => void
  quantity: string
  onQuantityChange: (value: string) => void
  unitCost?: string
  onUnitCostChange?: (value: string) => void
  showCost?: boolean
  quantityLabel?: string
  disabled?: boolean
}) {
  const factor = unitFactor(item, unitId)
  const baseQty = baseQuantity(item, unitId, quantity)
  const selectedUnit = item?.conversions.find((conversion) => conversion.unit_id === unitId) as ItemUnitOption | undefined
  const parsedCost = unitCost !== undefined && unitCost.trim() !== '' ? Number(unitCost) : null
  const baseCost = parsedCost !== null && factor > 0 ? parsedCost / factor : null

  return (
    <>
      <Field label={quantityLabel} required>
        <TextInput
          type="number"
          min="0"
          step="0.0001"
          value={quantity}
          onChange={(event) => onQuantityChange(event.target.value)}
          disabled={disabled}
        />
      </Field>
      <Field label="Satuan Input" hint={item ? `Satuan dasar: ${item.unit_name} (${item.unit_code})` : 'Pilih item terlebih dahulu.'}>
        <SelectInput
          value={unitId}
          onChange={(event) => onUnitIdChange(event.target.value === '' ? '' : Number(event.target.value))}
          disabled={disabled || !item}
        >
          <option value="">Pilih satuan...</option>
          {(item?.conversions ?? []).map((conversion) => (
            <option key={conversion.unit_id} value={conversion.unit_id}>
              {conversion.unit_name} ({conversion.unit_code})
              {conversion.is_base ? ' — satuan dasar' : ` — 1 ${conversion.unit_code} = ${formatNumber(conversion.conversion_factor)} ${item?.unit_code ?? ''}`}
            </option>
          ))}
        </SelectInput>
      </Field>
      {showCost && onUnitCostChange && (
        <Field
          label={`Harga per ${selectedUnit?.unit_code ?? 'Satuan'}`}
          hint={baseCost !== null ? `Setara ${formatRupiah(baseCost)} / ${item?.unit_code ?? 'satuan dasar'}` : 'Opsional, untuk valuasi stok.'}
        >
          <TextInput
            type="number"
            min="0"
            step="0.01"
            value={unitCost ?? ''}
            onChange={(event) => onUnitCostChange(event.target.value)}
            disabled={disabled}
          />
        </Field>
      )}
      {item && (
        <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5 text-[11px] text-[var(--text-secondary)] sm:col-span-2">
          <p className="flex flex-wrap items-center gap-1.5">
            <span className="font-semibold text-[var(--text-primary)]">Konversi:</span>
            <span>
              {formatNumber(Number(quantity) || 0)} {selectedUnit?.unit_code ?? item.unit_code}
            </span>
            <ArrowRight className="h-3 w-3" />
            <span className="font-semibold text-[var(--text-primary)]">
              {formatNumber(baseQty)} {item.unit_code}
            </span>
            <span>ke satuan dasar{selectedUnit && !selectedUnit.is_base ? ` (rasio ×${formatNumber(factor)})` : ''}</span>
          </p>
        </div>
      )}
    </>
  )
}
