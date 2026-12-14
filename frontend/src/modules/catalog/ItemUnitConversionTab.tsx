import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowRight, Plus, Ruler, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { formatDateTime, formatNumber } from './format'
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
  Toggle,
} from './ui'
import { uomApi } from './uomApi'
import type { InventoryItemType, ItemUnitConversion } from '../inventory/types'

/**
 * Reusable "Konversi Satuan" panel for products and ingredients. The packaging
 * ratio always converts into the item's locked stock base unit; the backend
 * rejects `to_unit_id` overrides and writes an audit trail for every change.
 */
export function ItemUnitConversionTab({
  itemType,
  itemId,
  itemLabel,
}: {
  itemType: InventoryItemType
  itemId: number
  itemLabel?: string
}) {
  const queryClient = useQueryClient()
  const [fromUnitId, setFromUnitId] = useState<number | ''>('')
  const [factor, setFactor] = useState('')
  const [isDefaultPurchase, setIsDefaultPurchase] = useState(false)
  const [isDefaultSales, setIsDefaultSales] = useState(false)
  const [reason, setReason] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<ItemUnitConversion | null>(null)

  const detailQuery = useQuery({
    queryKey: ['catalog-uom', itemType, itemId],
    queryFn: () => uomApi.get(itemType, itemId),
    enabled: itemId > 0,
  })

  const createMutation = useMutation({
    mutationFn: () =>
      uomApi.create(itemType, itemId, {
        from_unit_id: Number(fromUnitId),
        conversion_factor: Number(factor),
        is_default_purchase: isDefaultPurchase,
        is_default_sales: isDefaultSales,
        reason: reason.trim() ? reason.trim() : null,
      }),
    onSuccess: () => {
      setError(null)
      setFromUnitId('')
      setFactor('')
      setIsDefaultPurchase(false)
      setIsDefaultSales(false)
      setReason('')
      void queryClient.invalidateQueries({ queryKey: ['catalog-uom', itemType, itemId] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-item-search'] })
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan konversi satuan')),
  })

  const detail = detailQuery.data
  const baseUnit = detail?.base_unit
  const activeConversions = detail?.conversions ?? []
  const usedUnitIds = new Set(activeConversions.map((conversion) => conversion.from_unit_id))
  const selectableUnits = (detail?.available_units ?? []).filter(
    (unit) => unit.id !== baseUnit?.id && !usedUnitIds.has(unit.id),
  )

  const validation = (() => {
    if (fromUnitId === '') return 'Satuan kemasan wajib dipilih.'
    if (factor.trim() === '' || Number(factor) <= 0) return 'Rasio konversi harus lebih besar dari 0.'
    return null
  })()

  return (
    <div className="space-y-4">
      <SectionCard
        title="Konversi Satuan"
        description={
          baseUnit
            ? `Satuan dasar stok ${itemLabel ?? detail?.item_name ?? 'item'} adalah ${baseUnit.name} (${baseUnit.code}). Rasio kemasan selalu dikonversi ke satuan ini.`
            : 'Kelola rasio satuan kemasan (mis. 1 Box = 10 Vial) untuk input stok dan BOM.'
        }
        actions={
          baseUnit ? (
            <Badge tone="primary">
              Satuan Dasar: {baseUnit.name} ({baseUnit.code})
            </Badge>
          ) : null
        }
      >
        {detailQuery.isLoading ? (
          <LoadingBlock label="Memuat konversi satuan..." />
        ) : detailQuery.isError ? (
          <Alert tone="error">{extractErrorMessage(detailQuery.error, 'Gagal memuat konversi satuan')}</Alert>
        ) : activeConversions.length === 0 ? (
          <EmptyState
            icon={Ruler}
            title="Belum ada konversi satuan"
            description="Tambahkan rasio kemasan di bawah agar pembelian Box/Botol/Pack dapat dicatat otomatis ke satuan dasar."
          />
        ) : (
          <div className="overflow-hidden rounded-xl border border-[var(--border-card)]">
            <table className="w-full border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="px-4 py-2.5">Satuan Kemasan</th>
                  <th className="px-4 py-2.5">Rasio ke Satuan Dasar</th>
                  <th className="px-4 py-2.5 text-center">Default Beli</th>
                  <th className="px-4 py-2.5 text-center">Default Jual</th>
                  <th className="px-4 py-2.5">Diperbarui</th>
                  <th className="px-4 py-2.5 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {activeConversions.map((conversion) => (
                  <tr key={conversion.id} className="border-b border-[var(--border-card)] last:border-b-0">
                    <td className="px-4 py-3">
                      <p className="text-sm font-semibold text-[var(--text-primary)]">{conversion.from_unit_name}</p>
                      <p className="font-mono text-[11px] text-[var(--text-secondary)]">{conversion.from_unit_code}</p>
                    </td>
                    <td className="px-4 py-3">
                      <span className="inline-flex items-center gap-2 text-xs text-[var(--text-primary)]">
                        1 {conversion.from_unit_code}
                        <ArrowRight className="h-3 w-3 text-[var(--text-secondary)]" />
                        <span className="font-semibold">{formatNumber(conversion.conversion_factor)}</span>
                        {conversion.to_unit_code}
                      </span>
                    </td>
                    <td className="px-4 py-3 text-center">
                      <Badge tone={conversion.is_default_purchase ? 'success' : 'neutral'}>
                        {conversion.is_default_purchase ? 'Ya' : 'Tidak'}
                      </Badge>
                    </td>
                    <td className="px-4 py-3 text-center">
                      <Badge tone={conversion.is_default_sales ? 'success' : 'neutral'}>
                        {conversion.is_default_sales ? 'Ya' : 'Tidak'}
                      </Badge>
                    </td>
                    <td className="px-4 py-3 text-xs text-[var(--text-secondary)]">{formatDateTime(conversion.updated_at)}</td>
                    <td className="px-4 py-3 text-right">
                      <PermissionGuard permission={itemType === 'PRODUCT' ? 'master:product:update' : 'master:ingredient:update'}>
                        <Button variant="danger" onClick={() => setDeleteTarget(conversion)}>
                          <Trash2 className="h-3.5 w-3.5" />
                          Nonaktifkan
                        </Button>
                      </PermissionGuard>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </SectionCard>

      <SectionCard
        title="Tambah Konversi Satuan"
        description="Contoh: 1 Box berisi 10 Vial. Rasio dipakai untuk konversi input pembelian dan pemakaian BOM."
      >
        {error && (
          <div className="mb-4">
            <Alert tone="error" onClose={() => setError(null)}>
              {error}
            </Alert>
          </div>
        )}
        <div className="grid gap-4 lg:grid-cols-12">
          <div className="lg:col-span-4">
            <Field label="Satuan Kemasan" required>
              <SelectInput
                value={fromUnitId}
                onChange={(event) => setFromUnitId(event.target.value === '' ? '' : Number(event.target.value))}
              >
                <option value="">Pilih satuan...</option>
                {selectableUnits.map((unit) => (
                  <option key={unit.id} value={unit.id}>
                    {unit.name} ({unit.code})
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-3">
            <Field label="Rasio Konversi" required hint={baseUnit ? `Jumlah ${baseUnit.code} per 1 satuan kemasan.` : undefined}>
              <TextInput
                type="number"
                min="0"
                step="0.0001"
                value={factor}
                onChange={(event) => setFactor(event.target.value)}
                placeholder="Contoh: 10"
              />
            </Field>
          </div>
          <div className="lg:col-span-5">
            <div className="mt-6 grid gap-2 sm:grid-cols-2">
              <Toggle
                label="Default Pembelian"
                checked={isDefaultPurchase}
                onChange={setIsDefaultPurchase}
              />
              <Toggle label="Default Penjualan" checked={isDefaultSales} onChange={setIsDefaultSales} />
            </div>
          </div>
          <div className="lg:col-span-12">
            <Field label="Alasan Perubahan" hint="Tersimpan pada audit inventory.">
              <TextArea
                rows={2}
                value={reason}
                onChange={(event) => setReason(event.target.value)}
                placeholder="Contoh: penyesuaian kemasan dari pemasok"
              />
            </Field>
          </div>
        </div>
        <div className="mt-4 flex justify-end">
          <PermissionGuard permission={itemType === 'PRODUCT' ? 'master:product:update' : 'master:ingredient:update'}>
            <Button
              variant="primary"
              disabled={createMutation.isPending || !detail}
              onClick={() => {
                const nextError = validation
                setError(nextError)
                if (!nextError) createMutation.mutate()
              }}
            >
              <Plus className="h-4 w-4" />
              {createMutation.isPending ? 'Menyimpan...' : 'Tambah Konversi'}
            </Button>
          </PermissionGuard>
        </div>
      </SectionCard>

      {deleteTarget && (
        <ConversionDeleteDialog
          itemType={itemType}
          itemId={itemId}
          conversion={deleteTarget}
          onClose={() => setDeleteTarget(null)}
        />
      )}
    </div>
  )
}

function ConversionDeleteDialog({
  itemType,
  itemId,
  conversion,
  onClose,
}: {
  itemType: InventoryItemType
  itemId: number
  conversion: ItemUnitConversion
  onClose: () => void
}) {
  const queryClient = useQueryClient()
  const [reason, setReason] = useState('')
  const [error, setError] = useState<string | null>(null)

  const mutation = useMutation({
    mutationFn: () => uomApi.remove(itemType, itemId, conversion.id, reason.trim() ? reason.trim() : null),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['catalog-uom', itemType, itemId] })
      void queryClient.invalidateQueries({ queryKey: ['inventory-item-search'] })
      onClose()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menonaktifkan konversi satuan')),
  })

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="w-full max-w-lg rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <h2 className="text-lg font-bold text-[var(--text-primary)]">Nonaktifkan Konversi Satuan</h2>
        <p className="mt-1 text-xs text-[var(--text-secondary)]">
          Rasio 1 {conversion.from_unit_code} = {formatNumber(conversion.conversion_factor)} {conversion.to_unit_code} akan
          dinonaktifkan. Riwayat tetap tersimpan pada audit.
        </p>
        {error && (
          <div className="mt-4">
            <Alert tone="error" onClose={() => setError(null)}>
              {error}
            </Alert>
          </div>
        )}
        <div className="mt-4">
          <Field label="Alasan" hint="Alasan akan tersimpan pada audit inventory.">
            <TextArea rows={3} value={reason} onChange={(event) => setReason(event.target.value)} />
          </Field>
        </div>
        <div className="mt-5 flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose} disabled={mutation.isPending}>
            Batal
          </Button>
          <Button variant="danger" onClick={() => mutation.mutate()} disabled={mutation.isPending}>
            {mutation.isPending ? 'Menyimpan...' : 'Nonaktifkan Konversi'}
          </Button>
        </div>
      </div>
    </div>
  )
}
