// Modal terpadu pembuatan Surat Jalan (SHP) dari transfer antar-cabang.
// Mengirim payload ke API delivery dengan cakupan INTERNAL_TRANSFER tanpa
// meninggalkan halaman transfer.
import { useMutation, useQuery } from '@tanstack/react-query'
import { FileText, Truck } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { Badge, Button, Field, LoadingBlock, SelectInput, TextInput } from '../catalog/ui'
import { deliveryApi } from '../delivery/api'
import { formatDateID, formatQty, formatRupiah, toNumber } from '../delivery/format'
import type { ShipmentInput, ShipmentItemInput } from '../delivery/types'
import { Modal } from '../purchasing/components'
import type { TransferRow } from './types'

type StartAction = 'DRAFT' | 'MANIFESTED' | 'IN_TRANSIT'

interface DraftShipmentItem extends ShipmentItemInput {
  item_code: string
  item_name: string
  unit_code: string
  device_serial_number: string | null
  batch_number: string | null
  expiry_date: string | null
  quantity_reference: number
  remaining_quantity: number
}

export function TransferShipmentModal({
  transfer,
  onClose,
  onCreated,
}: {
  transfer: TransferRow
  onClose: () => void
  onCreated: () => void
}) {
  const optionsQuery = useQuery({ queryKey: ['delivery-options'], queryFn: deliveryApi.options })
  const options = optionsQuery.data

  const referenceQuery = useQuery({
    queryKey: ['delivery-reference-detail', 'STOCK_TRANSFER', transfer.id],
    queryFn: () => deliveryApi.getReferenceDetail('STOCK_TRANSFER', transfer.id),
  })
  const reference = referenceQuery.data

  const [courierId, setCourierId] = useState<number | ''>('')
  const [companyId, setCompanyId] = useState<number | ''>('')
  const [driverName, setDriverName] = useState('')
  const [driverPhone, setDriverPhone] = useState('')
  const [vehiclePlate, setVehiclePlate] = useState('')
  const [vehicleType, setVehicleType] = useState('')
  const [originAddress, setOriginAddress] = useState('')
  const [destinationAddress, setDestinationAddress] = useState('')
  const [estimatedArrival, setEstimatedArrival] = useState('')
  const [trackingNumber, setTrackingNumber] = useState('')
  const [totalPackages, setTotalPackages] = useState('1')
  const [freightAmount, setFreightAmount] = useState('')
  const [notes, setNotes] = useState('')
  const [startAction, setStartAction] = useState<StartAction>('DRAFT')
  const [items, setItems] = useState<DraftShipmentItem[]>([])
  const [error, setError] = useState<string | null>(null)
  const [created, setCreated] = useState<{ id: string } | null>(null)

  useEffect(() => {
    if (companyId !== '' || !options?.companies.length) return
    setCompanyId(options.companies[0].id)
  }, [companyId, options])

  const outletById = useMemo(() => {
    const map = new Map<number, { name: string; address: string }>()
    for (const outlet of options?.outlets ?? []) {
      map.set(outlet.id, { name: outlet.name, address: outlet.address || outlet.city || outlet.name })
    }
    return map
  }, [options])

  useEffect(() => {
    const source = outletById.get(transfer.source_outlet_id)
    const target = outletById.get(transfer.target_outlet_id)
    if (source) setOriginAddress((current) => current || source.address)
    if (target) setDestinationAddress((current) => current || target.address)
  }, [outletById, transfer.source_outlet_id, transfer.target_outlet_id])

  useEffect(() => {
    if (!reference) return
    setItems(
      reference.items.map<DraftShipmentItem>((item) => {
        const remaining = toNumber(item.remaining_quantity)
        return {
          item_type: item.item_type,
          product_id: item.product_id,
          ingredient_id: item.ingredient_id,
          device_id: item.device_id ?? null,
          unit_id: item.unit_id,
          batch_id: item.batch_id,
          quantity_shipped: remaining > 0 ? remaining : toNumber(item.quantity_reference),
          unit_value_amount: toNumber(item.unit_value_amount),
          weight_gram: toNumber(item.weight_gram),
          volume_cubic_centimeter: toNumber(item.volume_cubic_centimeter),
          item_code: item.item_code,
          item_name: item.item_name,
          unit_code: item.unit_code,
          device_serial_number: item.device_serial_number ?? null,
          batch_number: item.batch_number,
          expiry_date: item.expiry_date,
          quantity_reference: toNumber(item.quantity_reference),
          remaining_quantity: remaining,
        }
      }),
    )
  }, [reference])

  const selectedCourier = options?.couriers.find((courier) => courier.id === courierId)

  useEffect(() => {
    if (!selectedCourier || selectedCourier.courier_type !== 'INTERNAL') return
    setDriverName(selectedCourier.driver_name ?? '')
    setDriverPhone(selectedCourier.driver_phone ?? '')
    setVehiclePlate(selectedCourier.vehicle_plate_number ?? '')
    setVehicleType(selectedCourier.vehicle_type ?? '')
  }, [selectedCourier])

  const updateQuantity = (index: number, value: number) => {
    setItems((current) => current.map((row, i) => (i === index ? { ...row, quantity_shipped: value } : row)))
  }

  const mutation = useMutation({
    mutationFn: async (action: StartAction) => {
      const payload: ShipmentInput = {
        reference_type: 'STOCK_TRANSFER',
        reference_id: transfer.id,
        shipment_scope: 'INTERNAL_TRANSFER',
        courier_id: Number(courierId),
        company_id: Number(companyId),
        driver_name: driverName.trim() || null,
        driver_phone: driverPhone.trim() || null,
        vehicle_plate_number: vehiclePlate.trim() || null,
        vehicle_type: vehicleType.trim() || null,
        source_outlet_id: transfer.source_outlet_id,
        target_outlet_id: transfer.target_outlet_id,
        vendor_id: null,
        external_party_name: null,
        external_party_address: null,
        external_party_phone: null,
        origin_address: originAddress.trim(),
        origin_city: null,
        destination_address: destinationAddress.trim(),
        destination_city: null,
        estimated_arrival_at: estimatedArrival || null,
        total_packages: Number(totalPackages) || 1,
        tracking_number: trackingNumber.trim() || null,
        notes: notes.trim() || null,
        items: items.map((item) => ({
          item_type: item.item_type,
          product_id: item.product_id,
          ingredient_id: item.ingredient_id,
          device_id: item.device_id ?? null,
          unit_id: item.unit_id,
          batch_id: item.batch_id,
          quantity_shipped: item.quantity_shipped,
          unit_value_amount: item.unit_value_amount,
          weight_gram: item.weight_gram,
          volume_cubic_centimeter: item.volume_cubic_centimeter,
        })),
        freight_costs:
          freightAmount && Number(freightAmount) > 0
            ? [
                {
                  cost_type: 'BASE_FREIGHT',
                  amount: Number(freightAmount),
                  currency_code: 'IDR',
                  exchange_rate: 1,
                  payment_bearer: 'BUYER',
                  notes: null,
                },
              ]
            : [],
      }
      const shipment = await deliveryApi.createShipment(payload)
      if (action === 'MANIFESTED' || action === 'IN_TRANSIT') await deliveryApi.manifest(shipment.id)
      if (action === 'IN_TRANSIT') await deliveryApi.dispatch(shipment.id)
      return shipment
    },
    onSuccess: (shipment) => {
      setCreated(shipment)
      onCreated()
    },
    onError: (err) => setError(extractErrorMessage(err, 'Gagal membuat surat jalan')),
  })

  const submit = () => {
    setError(null)
    if (!courierId || !companyId) {
      setError('Perusahaan dan kurir wajib dipilih.')
      return
    }
    if (!originAddress.trim() || !destinationAddress.trim()) {
      setError('Alamat asal dan tujuan wajib terisi.')
      return
    }
    if (items.length === 0 || items.every((item) => item.quantity_shipped <= 0)) {
      setError('Surat jalan minimal memiliki satu item dengan kuantitas kirim.')
      return
    }
    mutation.mutate(startAction)
  }

  if (created) {
    return (
      <Modal
        title="Surat Jalan Berhasil Dibuat"
        description="Dokumen SHP telah terhubung ke transfer ini dan siap dicetak."
        onClose={onClose}
        footer={
          <div className="flex justify-end">
            <Button variant="primary" onClick={onClose}>
              Tutup
            </Button>
          </div>
        }
      >
        <div className="space-y-4">
          <div className="flex items-center gap-3 rounded-xl border border-emerald-500/30 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-700 dark:text-emerald-300">
            <Truck className="h-5 w-5" />
            <span>Surat jalan untuk {transfer.transfer_number} berhasil disimpan.</span>
          </div>
          <div className="flex flex-wrap gap-2">
            <Link
              to={`/delivery/shipments?shipment_id=${created.id}`}
              className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-card)] px-3.5 py-2 text-xs font-semibold text-[var(--text-primary)] hover:border-[var(--primary)] hover:text-[var(--primary)]"
            >
              <FileText className="h-4 w-4" />
              Lihat Surat Jalan
            </Link>
            <Link
              to={`/supply-chain/lineage?type=SHIPMENT&id=${created.id}`}
              className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-card)] px-3.5 py-2 text-xs font-semibold text-[var(--text-primary)] hover:border-[var(--primary)] hover:text-[var(--primary)]"
            >
              Lihat Alur Dokumen
            </Link>
          </div>
        </div>
      </Modal>
    )
  }

  return (
    <Modal
      title="Proses Pengiriman (Surat Jalan)"
      description={`${transfer.transfer_number} · ${transfer.source_outlet_name} → ${transfer.target_outlet_name}`}
      onClose={onClose}
      width="max-w-6xl"
      footer={
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="secondary" onClick={onClose} disabled={mutation.isPending}>
            Batal
          </Button>
          <Button variant="primary" onClick={submit} disabled={mutation.isPending || referenceQuery.isLoading}>
            {mutation.isPending
              ? 'Memproses...'
              : startAction === 'DRAFT'
                ? 'Simpan Draf'
                : startAction === 'MANIFESTED'
                  ? 'Simpan & Manifest'
                  : 'Simpan & Berangkatkan'}
          </Button>
        </div>
      }
    >
      <div className="space-y-4">
        {error && (
          <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-600 dark:text-rose-400">
            {error}
          </div>
        )}

        <div className="grid gap-3 md:grid-cols-2">
          <Field label="Cakupan Pengiriman">
            <TextInput value="Transfer Internal Antar-Cabang" readOnly disabled />
          </Field>
          <Field label="Status Awal">
            <SelectInput value={startAction} onChange={(event) => setStartAction(event.target.value as StartAction)}>
              <option value="DRAFT">Draf Surat Jalan</option>
              <option value="MANIFESTED">Siap Kirim (Manifest)</option>
              <option value="IN_TRANSIT">Langsung Berangkat (Dalam Perjalanan)</option>
            </SelectInput>
          </Field>
          <Field label="Cabang Asal">
            <TextInput value={transfer.source_outlet_name} readOnly disabled />
          </Field>
          <Field label="Cabang Tujuan">
            <TextInput value={transfer.target_outlet_name} readOnly disabled />
          </Field>
          <Field label="Kurir" required>
            <SelectInput
              value={courierId}
              onChange={(event) => setCourierId(event.target.value === '' ? '' : Number(event.target.value))}
            >
              <option value="">Pilih kurir</option>
              {(options?.couriers ?? []).map((courier) => (
                <option key={courier.id} value={courier.id}>
                  {courier.name}
                  {courier.courier_type === 'INTERNAL'
                    ? ` · Armada Internal${courier.vehicle_plate_number ? ` (${courier.vehicle_plate_number})` : ''}`
                    : ' · Ekspedisi Eksternal'}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="PT Pengirim" required>
            <SelectInput
              value={companyId}
              onChange={(event) => setCompanyId(event.target.value === '' ? '' : Number(event.target.value))}
            >
              <option value="">Pilih PT</option>
              {(options?.companies ?? []).map((company) => (
                <option key={company.id} value={company.id}>
                  {company.name}
                </option>
              ))}
            </SelectInput>
          </Field>
          <Field label="Alamat Asal" required>
            <TextInput value={originAddress} onChange={(event) => setOriginAddress(event.target.value)} />
          </Field>
          <Field label="Alamat Tujuan" required>
            <TextInput value={destinationAddress} onChange={(event) => setDestinationAddress(event.target.value)} />
          </Field>
          <Field label="Nama Pengemudi">
            <TextInput
              value={driverName}
              onChange={(event) => setDriverName(event.target.value)}
              placeholder={selectedCourier?.courier_type === 'INTERNAL' ? 'Terisi dari armada internal' : 'Opsional'}
            />
          </Field>
          <Field label="Telepon Pengemudi">
            <TextInput value={driverPhone} onChange={(event) => setDriverPhone(event.target.value)} />
          </Field>
          <Field label="Nomor Polisi">
            <TextInput value={vehiclePlate} onChange={(event) => setVehiclePlate(event.target.value)} />
          </Field>
          <Field label="Jenis Kendaraan">
            <TextInput value={vehicleType} onChange={(event) => setVehicleType(event.target.value)} />
          </Field>
          <Field label="Rencana Tiba">
            <TextInput type="date" value={estimatedArrival} onChange={(event) => setEstimatedArrival(event.target.value)} />
          </Field>
          <Field label="Jumlah Koli">
            <TextInput
              type="number"
              min={1}
              value={totalPackages}
              onChange={(event) => setTotalPackages(event.target.value)}
            />
          </Field>
          <Field label="Ongkos Kirim Awal (Rp)" hint="Opsional, dicatat sebagai biaya pengiriman awal.">
            <TextInput
              type="number"
              min={0}
              value={freightAmount}
              onChange={(event) => setFreightAmount(event.target.value)}
              placeholder="0"
            />
          </Field>
          <Field label="Nomor Resi">
            <TextInput
              value={trackingNumber}
              onChange={(event) => setTrackingNumber(event.target.value)}
              placeholder="Opsional"
            />
          </Field>
          <div className="md:col-span-2">
            <Field label="Catatan">
              <TextInput value={notes} onChange={(event) => setNotes(event.target.value)} placeholder="Opsional" />
            </Field>
          </div>
        </div>

        <section>
          <div className="mb-2 flex items-center justify-between">
            <h3 className="text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Rincian Barang</h3>
            <Badge tone="info">INTERNAL TRANSFER</Badge>
          </div>
          {referenceQuery.isLoading ? (
            <LoadingBlock label="Memuat rincian transfer..." />
          ) : items.length === 0 ? (
            <p className="text-xs text-[var(--text-secondary)]">
              Dokumen transfer tidak memiliki sisa barang yang dapat dikirim.
            </p>
          ) : (
            <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
              <table className="w-full min-w-[900px] text-left text-xs">
                <thead className="bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <tr>
                    <th className="px-3 py-2">Barang</th>
                    <th className="px-3 py-2">Batch / Kedaluwarsa</th>
                    <th className="px-3 py-2">Satuan</th>
                    <th className="px-3 py-2 text-right">Referensi</th>
                    <th className="px-3 py-2 text-right">Sisa</th>
                    <th className="px-3 py-2 text-right">Qty Kirim</th>
                    <th className="px-3 py-2 text-right">Berat / Volume</th>
                    <th className="px-3 py-2 text-right">Harga Satuan</th>
                    <th className="px-3 py-2 text-right">Subtotal</th>
                  </tr>
                </thead>
                <tbody>
                  {items.map((item, index) => (
                    <tr key={`${item.item_type}-${item.product_id ?? item.ingredient_id}-${index}`} className="border-t border-[var(--border-card)]">
                      <td className="px-3 py-2">
                        <span className="font-semibold text-[var(--text-primary)]">{item.item_name}</span>
                        <span className="mt-0.5 block font-mono text-[10px] text-[var(--text-secondary)]">{item.item_code}</span>
                        <Badge tone={item.item_type === 'PRODUCT' ? 'info' : 'neutral'}>
                          {item.item_type === 'PRODUCT' ? 'Produk' : item.item_type === 'DEVICE' ? 'Perangkat' : 'Bahan Baku'}
                        </Badge>
                      </td>
                      <td className="px-3 py-2 text-[11px] text-[var(--text-secondary)]">
                        {item.item_type === 'DEVICE' ? (
                          <span className="font-mono">{item.device_serial_number || 'Tanpa nomor seri'}</span>
                        ) : (
                          <>
                            <span className="block font-mono">{item.batch_number || '-'}</span>
                            <span>{item.expiry_date ? formatDateID(item.expiry_date) : 'Tanpa kedaluwarsa'}</span>
                          </>
                        )}
                      </td>
                      <td className="px-3 py-2">{item.unit_code || '-'}</td>
                      <td className="px-3 py-2 text-right">{formatQty(item.quantity_reference)}</td>
                      <td className="px-3 py-2 text-right font-semibold">{formatQty(item.remaining_quantity)}</td>
                      <td className="px-3 py-2 text-right">
                        <TextInput
                          type="number"
                          min={0}
                          max={item.remaining_quantity || undefined}
                          value={item.quantity_shipped}
                          onChange={(event) => updateQuantity(index, Number(event.target.value) || 0)}
                          className="min-w-[90px] text-right"
                        />
                      </td>
                      <td className="px-3 py-2 text-right text-[11px] text-[var(--text-secondary)]">
                        {formatQty(item.weight_gram)} g<br />
                        {formatQty(item.volume_cubic_centimeter)} cm³
                      </td>
                      <td className="px-3 py-2 text-right">{formatRupiah(item.unit_value_amount)}</td>
                      <td className="px-3 py-2 text-right font-semibold">
                        {formatRupiah(item.quantity_shipped * item.unit_value_amount)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      </div>
    </Modal>
  )
}
