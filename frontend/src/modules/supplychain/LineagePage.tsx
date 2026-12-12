import { useQuery } from '@tanstack/react-query'
import { ArrowRight, FileStack, GitBranch, Search, Waypoints } from 'lucide-react'
import { useMemo } from 'react'
import { useSearchParams } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import {
  Alert,
  Badge,
  Button,
  EmptyState,
  Field,
  LoadingBlock,
  PageHeader,
  SelectInput,
  StatCard,
} from '../catalog/ui'
import { formatRupiah } from '../catalog/format'
import { formatDateID, formatDateTimeID } from '../purchasing/format'
import { deliveryApi } from '../delivery/api'
import { shipmentStatusLabel, shipmentStatusTone } from '../delivery/format'
import { inventoryApi } from '../inventory/api'
import { itemRequestStatusLabel, itemRequestStatusTone, transferStatusLabel, transferStatusTone } from '../inventory/format'
import { purchasingApi } from '../purchasing/api'
import { LINEAGE_DOCUMENT_LABELS, LINEAGE_STAGE_ORDER, supplyChainApi } from './api'
import type { LineageDocumentOption, LineageNode, LineageResult } from './types'
import type { LineageDocumentType } from './types'

const MAX_OPTIONS = 100

function purchaseStatusTone(status: string) {
  if (['APPROVED', 'POSTED', 'PAID', 'RECEIVED', 'COMPLETED', 'ISSUED', 'ACCEPTED', 'FULFILLED'].includes(status)) return 'success' as const
  if (['DRAFT', 'SUBMITTED', 'PARTIALLY_RECEIVED', 'PARTIALLY_ORDERED', 'PARTIALLY_PAID', 'PARTIALLY_FULFILLED'].includes(status)) return 'warning' as const
  if (['CANCELLED', 'REJECTED', 'RETURNED', 'VOID'].includes(status)) return 'danger' as const
  return 'info' as const
}

function statusLabel(type: LineageDocumentType, status: string): string {
  if (type === 'SHIPMENT') return shipmentStatusLabel(status)
  if (type === 'ITEM_REQUEST') return itemRequestStatusLabel(status)
  if (type === 'STOCK_TRANSFER') return transferStatusLabel(status)
  return status.replaceAll('_', ' ').toLowerCase().replace(/^\w/, (char) => char.toUpperCase())
}

function statusTone(type: LineageDocumentType, status: string) {
  if (type === 'SHIPMENT') return shipmentStatusTone(status)
  if (type === 'ITEM_REQUEST') return itemRequestStatusTone(status)
  if (type === 'STOCK_TRANSFER') return transferStatusTone(status)
  return purchaseStatusTone(status)
}

async function loadDocumentOptions(type: LineageDocumentType): Promise<LineageDocumentOption[]> {
  const filter = { page: 1, limit: MAX_OPTIONS }
  if (type === 'PURCHASE_ORDER') {
    const res = await purchasingApi.listOrders(filter)
    return res.data.map((row) => ({
      id: row.id,
      number: row.purchase_order_number,
      subtitle: `${row.vendor_name} · ${row.outlet_name}`,
      status: row.status,
    }))
  }
  if (type === 'PURCHASE_REQUEST') {
    const res = await purchasingApi.listRequests(filter)
    return res.data.map((row) => ({
      id: row.id,
      number: row.purchase_request_number,
      subtitle: `${row.department_name} · ${row.outlet_name}`,
      status: row.status,
    }))
  }
  if (type === 'GOODS_RECEIPT') {
    const res = await purchasingApi.listReceipts(filter)
    return res.data.map((row) => ({
      id: row.id,
      number: row.goods_receipt_number,
      subtitle: `${row.vendor_name} · ${row.outlet_name}`,
      status: row.status,
    }))
  }
  if (type === 'VENDOR_BILL') {
    const res = await purchasingApi.listBills(filter)
    return res.data.map((row) => ({
      id: row.id,
      number: row.vendor_bill_number,
      subtitle: `${row.vendor_name} · ${row.outlet_name}`,
      status: row.payment_status,
    }))
  }
  if (type === 'DEBIT_NOTE') {
    const res = await purchasingApi.listReturns(filter)
    return res.data.map((row) => ({
      id: row.id,
      number: row.debit_note_number,
      subtitle: `${row.vendor_name} · ${row.outlet_name}`,
      status: row.status,
    }))
  }
  if (type === 'ITEM_REQUEST') {
    const res = await inventoryApi.listItemRequests(filter)
    return res.data.map((row) => ({
      id: row.id,
      number: row.item_request_number,
      subtitle: `${row.department_name} · ${row.requesting_outlet_name}`,
      status: row.status,
    }))
  }
  if (type === 'STOCK_TRANSFER') {
    const res = await inventoryApi.listTransfers(filter)
    return res.data.map((row) => ({
      id: row.id,
      number: row.transfer_number,
      subtitle: `${row.source_outlet_name} → ${row.target_outlet_name}`,
      status: row.status,
    }))
  }
  const res = await deliveryApi.listShipments(filter)
  return res.items.map((row) => ({
    id: row.id,
    number: row.shipment_number,
    subtitle: `${row.courier_name} · ${row.target_outlet_name ?? row.destination_city ?? '-'}`,
    status: row.status,
  }))
}

export function SupplyChainLineagePage() {
  const [searchParams, setSearchParams] = useSearchParams()
  const documentType = (searchParams.get('type') ?? 'PURCHASE_ORDER') as LineageDocumentType
  const documentId = searchParams.get('id') ?? ''

  const optionsQuery = useQuery({
    queryKey: ['lineage-document-options', documentType],
    queryFn: () => loadDocumentOptions(documentType),
    staleTime: 30_000,
  })

  const lineageQuery = useQuery({
    queryKey: ['lineage', documentType, documentId],
    queryFn: () => supplyChainApi.lineage({ document_type: documentType, document_id: documentId }),
    enabled: Boolean(documentId),
    retry: false,
  })

  const result = lineageQuery.data ?? null

  const stats = useMemo(() => {
    if (!result) return { documents: 0, stages: 0, amount: 0, lastDate: null as string | null }
    const stages = new Set(result.nodes.map((node) => node.document_type))
    const amount = result.nodes.reduce((total, node) => total + Number(node.amount ?? 0), 0)
    const last = [...result.timeline].sort((a, b) => b.occurred_at.localeCompare(a.occurred_at))[0]
    return { documents: result.nodes.length, stages: stages.size, amount, lastDate: last?.occurred_at ?? null }
  }, [result])

  const setParam = (type: LineageDocumentType, id: string) => {
    const next = new URLSearchParams()
    next.set('type', type)
    if (id) next.set('id', id)
    setSearchParams(next, { replace: true })
  }

  const selectedOption = (optionsQuery.data ?? []).find((option) => option.id === documentId)
  const stageGroups = useMemo(() => {
    if (!result) return []
    return LINEAGE_STAGE_ORDER.map((type) => ({
      type,
      nodes: result.nodes.filter((node) => node.document_type === type),
    })).filter((group) => group.nodes.length > 0)
  }, [result])

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Rantai Pasok"
        title="Alur Dokumen Terpadu"
        description="Telusuri keterkaitan dua arah dari permintaan barang, permintaan pembelian, pesanan, penerimaan, transfer, surat jalan, hingga faktur pemasok dan nota debit."
        actions={
          <Badge tone="info">
            <GitBranch className="mr-1 inline h-3 w-3" />
            Graf Dua Arah
          </Badge>
        }
      />

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard label="Dokumen Terkait" value={String(stats.documents)} subtext="Dalam rantai ini" tone="info" />
        <StatCard label="Jenis Dokumen" value={String(stats.stages)} subtext="Tahapan terlibat" tone="primary" />
        <StatCard label="Nilai Dokumen" value={formatRupiah(stats.amount)} subtext="Akumulasi nominal" tone="success" />
        <StatCard label="Aktivitas Terakhir" value={stats.lastDate ? formatDateID(stats.lastDate) : '-'} subtext="Peristiwa terbaru" tone="neutral" />
      </div>

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <Field label="Jenis Dokumen">
              <SelectInput
                aria-label="Pilih jenis dokumen alur"
                value={documentType}
                onChange={(event) => setParam(event.target.value as LineageDocumentType, '')}
              >
                {LINEAGE_STAGE_ORDER.map((type) => (
                  <option key={type} value={type}>{LINEAGE_DOCUMENT_LABELS[type]}</option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-7">
            <Field label="Dokumen Sumber">
              <SelectInput
                aria-label="Pilih dokumen alur"
                value={documentId}
                onChange={(event) => setParam(documentType, event.target.value)}
                disabled={optionsQuery.isLoading}
              >
                <option value="">{optionsQuery.isLoading ? 'Memuat dokumen...' : 'Pilih dokumen'}</option>
                {(optionsQuery.data ?? []).map((option) => (
                  <option key={option.id} value={option.id}>{option.number}</option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="flex justify-end md:col-span-2 lg:col-span-2">
            <Button variant="ghost" onClick={() => setParam(documentType, '')}>
              Reset Filter
            </Button>
          </div>
        </div>
        {selectedOption && (
          <p className="mt-3 text-xs text-[var(--text-secondary)]">
            <span className="font-semibold text-[var(--text-primary)]">{selectedOption.number}</span> · {selectedOption.subtitle} ·{' '}
            {statusLabel(documentType, selectedOption.status)}
          </p>
        )}
      </div>

      {optionsQuery.isError && (
        <Alert tone="error">{extractErrorMessage(optionsQuery.error, 'Gagal memuat pilihan dokumen')}</Alert>
      )}

      {!documentId ? (
        <EmptyState
          icon={Waypoints}
          title="Pilih dokumen untuk menelusuri alur"
          description="Pilih jenis dan nomor dokumen; sistem akan menampilkan seluruh dokumen hulu dan hilir yang saling terkait."
        />
      ) : lineageQuery.isLoading ? (
        <LoadingBlock label="Menelusuri alur dokumen..." />
      ) : lineageQuery.isError ? (
        <Alert tone="error">{extractErrorMessage(lineageQuery.error, 'Gagal memuat alur dokumen')}</Alert>
      ) : result ? (
        <LineageView result={result} stageGroups={stageGroups} />
      ) : null}
    </div>
  )
}

function LineageView({
  result,
  stageGroups,
}: {
  result: LineageResult
  stageGroups: Array<{ type: LineageDocumentType; nodes: LineageNode[] }>
}) {
  return (
    <div className="space-y-4">
      <section className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <h3 className="mb-3 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">Rantai Dokumen</h3>
        <div className="space-y-3">
          {stageGroups.map((group, index) => (
            <div key={group.type} className="relative">
              <div className="mb-1.5 flex items-center gap-2">
                <span className="flex h-6 w-6 items-center justify-center rounded-full bg-[var(--primary-soft-bg)] text-[10px] font-bold text-[var(--primary)]">
                  {index + 1}
                </span>
                <span className="text-xs font-semibold text-[var(--text-primary)]">{LINEAGE_DOCUMENT_LABELS[group.type]}</span>
                <span className="text-[10px] text-[var(--text-secondary)]">{group.nodes.length} dokumen</span>
              </div>
              <div className="ml-3 grid gap-2 border-l border-dashed border-[var(--border-card)] pl-4 sm:grid-cols-2 xl:grid-cols-3">
                {group.nodes.map((node) => (
                  <div
                    key={node.key}
                    className={`rounded-xl border p-3 ${node.is_root ? 'border-[var(--primary)] bg-[var(--primary-soft-bg)]' : 'border-[var(--border-card)] bg-[var(--bg-app-alt)]'}`}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-mono text-[11px] font-semibold text-[var(--text-primary)]">{node.document_number}</span>
                      <Badge tone={statusTone(node.document_type, node.status)}>{statusLabel(node.document_type, node.status)}</Badge>
                    </div>
                    <p className="mt-1 text-[11px] text-[var(--text-secondary)]">{node.description || node.outlet_name || '-'}</p>
                    {node.vendor_name && <p className="text-[10px] text-[var(--text-secondary)]">Pemasok: {node.vendor_name}</p>}
                    <div className="mt-1 flex items-center justify-between text-[10px] text-[var(--text-secondary)]">
                      <span>{formatDateTimeID(node.document_date)}</span>
                      {Number(node.amount) > 0 && <span className="font-semibold">{formatRupiah(Number(node.amount))}</span>}
                    </div>
                    {node.is_root && <span className="mt-1 inline-block text-[10px] font-semibold text-[var(--primary)]">Dokumen sumber</span>}
                  </div>
                ))}
              </div>
            </div>
          ))}
        </div>
      </section>

      <section className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <h3 className="mb-3 flex items-center gap-2 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">
          <FileStack className="h-3.5 w-3.5" />
          Riwayat Peristiwa
        </h3>
        {result.timeline.length === 0 ? (
          <p className="text-xs text-[var(--text-secondary)]">Belum ada peristiwa tercatat pada rantai dokumen ini.</p>
        ) : (
          <ol className="space-y-2">
            {result.timeline.map((event, index) => (
              <li key={`${event.document_number}-${event.occurred_at}-${index}`} className="flex items-start gap-3 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-3">
                <span className="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-[var(--primary-soft-bg)] text-[10px] font-bold text-[var(--primary)]">
                  {index + 1}
                </span>
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-[11px] font-semibold text-[var(--text-primary)]">{LINEAGE_DOCUMENT_LABELS[event.document_type] ?? event.document_type}</span>
                    <span className="font-mono text-[10px] text-[var(--text-secondary)]">{event.document_number}</span>
                    <ArrowRight className="h-3 w-3 text-[var(--primary)]" />
                    <span className="text-[10px] text-[var(--text-secondary)]">{statusLabel(event.document_type, event.status)}</span>
                  </div>
                  <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{event.description}</p>
                </div>
                <span className="shrink-0 text-[10px] text-[var(--text-secondary)]">{formatDateTimeID(event.occurred_at)}</span>
              </li>
            ))}
          </ol>
        )}
      </section>

      <p className="flex items-center gap-1.5 text-[11px] text-[var(--text-secondary)]">
        <Search className="h-3 w-3" />
        Gunakan tombol “Lihat Alur Dokumen” pada detail pesanan, penerimaan, faktur, transfer, atau surat jalan untuk membuka rantai ini secara langsung.
      </p>
    </div>
  )
}
