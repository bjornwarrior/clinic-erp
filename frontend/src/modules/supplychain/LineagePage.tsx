import { useQuery } from '@tanstack/react-query'
import { ArrowRight, FileStack, GitBranch, Search, Waypoints, X } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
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
  StatCard,
  TextInput,
} from '../catalog/ui'
import { formatRupiah } from '../catalog/format'
import { formatDateID, formatDateTimeID } from '../purchasing/format'
import { shipmentStatusLabel, shipmentStatusTone } from '../delivery/format'
import { itemRequestStatusLabel, itemRequestStatusTone, transferStatusLabel, transferStatusTone } from '../inventory/format'
import { LINEAGE_DOCUMENT_LABELS, LINEAGE_STAGE_ORDER, supplyChainApi } from './api'
import type { LineageDocumentType, LineageNode, LineageResult, LineageSearchResult } from './types'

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

export function SupplyChainLineagePage() {
  const [searchParams, setSearchParams] = useSearchParams()
  const documentType = (searchParams.get('type') ?? 'PURCHASE_ORDER') as LineageDocumentType
  const documentId = searchParams.get('id') ?? ''

  const [searchInput, setSearchInput] = useState('')
  const [searchTerm, setSearchTerm] = useState('')
  const [searchOpen, setSearchOpen] = useState(false)
  const [selected, setSelected] = useState<LineageSearchResult | null>(null)

  useEffect(() => {
    const timer = window.setTimeout(() => setSearchTerm(searchInput.trim()), 300)
    return () => window.clearTimeout(timer)
  }, [searchInput])

  const searchQuery = useQuery({
    queryKey: ['lineage-search', searchTerm],
    queryFn: () => supplyChainApi.searchDocuments(searchTerm),
    enabled: searchTerm.length >= 2,
    staleTime: 15_000,
    retry: false,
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

  const chooseDocument = (result: LineageSearchResult) => {
    const next = new URLSearchParams()
    next.set('type', result.document_type)
    next.set('id', result.document_id)
    setSearchParams(next, { replace: true })
    setSelected(result)
    setSearchInput(result.document_number)
    setSearchTerm('')
    setSearchOpen(false)
  }

  const resetSelection = () => {
    setSearchParams(new URLSearchParams(), { replace: true })
    setSelected(null)
    setSearchInput('')
    setSearchTerm('')
    setSearchOpen(false)
  }

  const results = searchQuery.data ?? []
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
          <div className="relative md:col-span-2 lg:col-span-10">
            <Field label="Cari Dokumen Rantai Pasok">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                <TextInput
                  aria-label="Cari nomor dokumen alur"
                  className="pl-9"
                  placeholder="Ketik nomor permintaan, pesanan, penerimaan, transfer, surat jalan, faktur, atau nota debit..."
                  value={searchInput}
                  onChange={(event) => {
                    setSearchInput(event.target.value)
                    setSearchOpen(true)
                  }}
                  onFocus={() => setSearchOpen(true)}
                />
                {searchInput && (
                  <button
                    type="button"
                    aria-label="Bersihkan pencarian dokumen"
                    onClick={() => {
                      setSearchInput('')
                      setSearchTerm('')
                      setSearchOpen(false)
                    }}
                    className="absolute right-2 top-1/2 -translate-y-1/2 rounded p-1 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                )}
              </div>
            </Field>
            {searchOpen && searchTerm.length >= 2 && (
              <div className="absolute z-30 mt-1 max-h-80 w-full overflow-y-auto rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-lg">
                {searchQuery.isLoading ? (
                  <p className="px-3 py-3 text-xs text-[var(--text-secondary)]">Mencari dokumen...</p>
                ) : searchQuery.isError ? (
                  <p className="px-3 py-3 text-xs text-rose-600">Gagal mencari dokumen. Coba lagi.</p>
                ) : results.length === 0 ? (
                  <p className="px-3 py-3 text-xs text-[var(--text-secondary)]">Tidak ada dokumen yang cocok dengan kata kunci tersebut.</p>
                ) : (
                  <ul className="divide-y divide-[var(--border-card)]">
                    {results.map((result) => (
                      <li key={`${result.document_type}-${result.document_id}`}>
                        <button
                          type="button"
                          onClick={() => chooseDocument(result)}
                          className="flex w-full items-start justify-between gap-3 px-3 py-2.5 text-left transition hover:bg-[var(--bg-muted)]"
                        >
                          <div className="min-w-0">
                            <div className="flex flex-wrap items-center gap-2">
                              <span className="font-mono text-[11px] font-semibold text-[var(--text-primary)]">{result.document_number}</span>
                              <span className="text-[10px] uppercase tracking-wide text-[var(--text-secondary)]">{result.document_type_label}</span>
                            </div>
                            <p className="mt-0.5 truncate text-[11px] text-[var(--text-secondary)]">
                              {result.counterparty_name || '-'}
                              {result.document_date ? ` · ${formatDateID(result.document_date)}` : ''}
                              {Number(result.total_amount) > 0 ? ` · ${formatRupiah(Number(result.total_amount))}` : ''}
                            </p>
                          </div>
                          <Badge tone={result.status_tone}>{result.status_label}</Badge>
                        </button>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            )}
          </div>
          <div className="flex justify-end md:col-span-2 lg:col-span-2">
            <Button variant="ghost" onClick={resetSelection}>
              Reset Filter
            </Button>
          </div>
        </div>
        {selected && (
          <p className="mt-3 text-xs text-[var(--text-secondary)]">
            <span className="font-semibold text-[var(--text-primary)]">{selected.document_number}</span> · {selected.document_type_label} ·{' '}
            {selected.status_label}
          </p>
        )}
      </div>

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
