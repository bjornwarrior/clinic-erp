import { useQuery } from '@tanstack/react-query'
import { GitBranch, Waypoints } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { Alert, Badge, EmptyState, LoadingBlock, PageHeader } from '../catalog/ui'
import type { BadgeTone } from '../catalog/ui'
import { formatRupiah } from '../catalog/format'
import { LineageAuditMatrix } from './LineageAuditMatrix'
import { LineageSearchBar } from './LineageSearchBar'
import { LineageSwimlaneGraph } from './LineageSwimlaneGraph'
import { supplyChainApi } from './api'
import type { LineageDocument, LineageDocumentType, LineageResult, LineageSearchResult } from './types'

const STATUS_TONE: Record<string, BadgeTone> = {
  MATCHED: 'success',
  DISCREPANCY: 'warning',
  PENDING: 'neutral',
}

const STATUS_LABEL: Record<string, string> = {
  MATCHED: 'Cocok',
  DISCREPANCY: 'Selisih',
  PENDING: 'Menunggu',
}

export function SupplyChainLineagePage() {
  const [searchParams, setSearchParams] = useSearchParams()
  const documentType = (searchParams.get('type') ?? '') as LineageDocumentType | ''
  const documentId = searchParams.get('id') ?? ''
  const [selected, setSelected] = useState<LineageSearchResult | null>(null)

  const lineageQuery = useQuery({
    queryKey: ['lineage', documentType, documentId],
    queryFn: () => supplyChainApi.lineage({ document_type: documentType as LineageDocumentType, document_id: documentId }),
    enabled: Boolean(documentType && documentId),
    retry: false,
  })

  const result = lineageQuery.data ?? null

  useEffect(() => {
    if (!result) return
    setSelected({
      document_type: result.focal_node.document_type,
      document_type_label: result.focal_node.document_type_label,
      document_id: result.focal_node.document_id,
      document_number: result.focal_node.document_number,
      status: result.focal_node.status,
      status_label: result.focal_node.status_label,
      status_tone: result.focal_node.status_tone,
      counterparty_name: result.focal_node.counterparty_name,
      document_date: result.focal_node.document_date,
      total_amount: result.focal_node.total_amount,
    })
  }, [result])

  const selectSearchResult = (next: LineageSearchResult) => {
    const params = new URLSearchParams()
    params.set('type', next.document_type)
    params.set('id', next.document_id)
    setSearchParams(params, { replace: true })
    setSelected(next)
  }

  const focusDocument = (document: LineageDocument) => {
    const params = new URLSearchParams()
    params.set('type', document.document_type)
    params.set('id', document.document_id)
    setSearchParams(params, { replace: true })
  }

  const resetSelection = () => {
    setSearchParams(new URLSearchParams(), { replace: true })
    setSelected(null)
  }

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="Rantai Pasok"
        title="Alur Dokumen Terpadu"
        description="Telusuri delapan tahap rantai pasok—permintaan barang, transit internal, permintaan pembelian, pesanan, penerimaan, penagihan, distribusi pasca-GRN, hingga limbah B3—beserta matriks three-way matching."
        actions={
          <Badge tone="info">
            <GitBranch className="mr-1 inline h-3 w-3" />
            Visualisasi Delapan Tahap
          </Badge>
        }
      />

      <LineageSearchBar selected={selected} onSelect={selectSearchResult} onReset={resetSelection} />

      {!documentId ? (
        <EmptyState
          icon={Waypoints}
          title="Pilih dokumen untuk menelusuri alur"
          description="Pilih salah satu dokumen dari pencarian atau filter jenis dokumen. Sistem akan menyusun delapan tahap alur, menyorot jalur relasi, dan menampilkan matriks item three-way matching."
        />
      ) : lineageQuery.isLoading ? (
        <LoadingBlock label="Menyusun alur dokumen dan matriks three-way matching..." />
      ) : lineageQuery.isError ? (
        <Alert tone="error">{extractErrorMessage(lineageQuery.error, 'Gagal memuat alur dokumen')}</Alert>
      ) : result ? (
        <LineageContent result={result} onFocusDocument={focusDocument} />
      ) : null}
    </div>
  )
}

function LineageContent({ result, onFocusDocument }: { result: LineageResult; onFocusDocument: (document: LineageDocument) => void }) {
  const documents = useMemo(() => result.lanes.flatMap((lane) => lane.documents), [result.lanes])
  const debitNoteCount = documents.filter((document) => document.document_type === 'DEBIT_NOTE').length
  const writeOffCount = documents.filter((document) => document.document_type === 'STOCK_WRITE_OFF').length
  const summary = result.summary
  const anchors = result.three_way_matching

  const anchorText = anchors.purchase_order_numbers.length
    ? `${anchors.purchase_order_numbers.join(', ')} ↔ ${anchors.goods_receipt_numbers.length || 0} GRN ↔ ${
        anchors.vendor_bill_numbers.length ? anchors.vendor_bill_numbers.join(', ') : 'Faktur belum terbit'
      }`
    : 'Belum ada pesanan pembelian pada rantai dokumen ini'

  return (
    <div className="space-y-5">
      <section aria-label="Ringkasan KPI Alur Dokumen" className="grid grid-cols-1 items-stretch gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <KpiCard
          label="Dokumen Terhubung"
          badge="Tersambung"
          badgeTone="info"
          value={`${summary.connected_documents_count} Dokumen`}
          description={summary.connected_breakdown_label}
        />
        <KpiCard
          label="Status Three-Way Matching"
          badge={STATUS_LABEL[summary.three_way_match_status] ?? summary.three_way_match_status}
          badgeTone={STATUS_TONE[summary.three_way_match_status] ?? 'neutral'}
          value={`${STATUS_LABEL[summary.three_way_match_status] ?? summary.three_way_match_status} ${summary.match_percentage}%`}
          valueClassName={
            summary.three_way_match_status === 'MATCHED'
              ? 'text-emerald-600 dark:text-emerald-400'
              : summary.three_way_match_status === 'DISCREPANCY'
                ? 'text-amber-600 dark:text-amber-400'
                : 'text-[var(--text-primary)]'
          }
          description={<span className="font-mono text-[10px]">{anchorText}</span>}
        />
        <KpiCard
          label="Total Nilai Pengadaan"
          badge="Terverifikasi"
          badgeTone={summary.three_way_match_status === 'MATCHED' ? 'success' : 'warning'}
          value={formatRupiah(Number(summary.total_procurement_amount))}
          valueClassName="font-mono"
          description={`${summary.billing_status_label} · Kecocokan ${summary.match_percentage}%`}
        />
        <KpiCard
          label="Distribusi & Penyesuaian"
          badge={debitNoteCount + writeOffCount > 0 ? 'Tindak Lanjut' : 'Tanpa Penyesuaian'}
          badgeTone={debitNoteCount + writeOffCount > 0 ? 'warning' : 'success'}
          value={`${summary.destination_outlets_count} Cabang Tujuan`}
          description={
            <span>
              {debitNoteCount} Nota Debit ({formatRupiah(Number(summary.debit_note_total_amount))}) · {writeOffCount} Pemusnahan (
              {formatRupiah(Number(summary.write_off_total_amount))})
            </span>
          }
        />
      </section>

      <LineageSwimlaneGraph result={result} onFocusDocument={onFocusDocument} />

      <LineageAuditMatrix matrices={result.item_matrices} />

      <p className="text-[11px] text-[var(--text-secondary)]">
        {summary.three_way_match_subtitle}. Gunakan pencarian di atas untuk berpindah perspektif dari dokumen mana pun, atau
        klik kartu pada kanvas lalu pilih “Fokus ke Dokumen Ini”.
      </p>
    </div>
  )
}

function KpiCard({
  label,
  badge,
  badgeTone,
  value,
  valueClassName = '',
  description,
}: {
  label: string
  badge: string
  badgeTone: BadgeTone
  value: string
  valueClassName?: string
  description: React.ReactNode
}) {
  return (
    <article className="flex h-full flex-col justify-between gap-2 rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4 shadow-xs">
      <header className="flex items-start justify-between gap-2">
        <h2 className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">{label}</h2>
        <Badge tone={badgeTone}>{badge}</Badge>
      </header>
      <div>
        <p className={`text-lg font-bold tabular-nums text-[var(--text-primary)] ${valueClassName}`}>{value}</p>
        <p className="mt-1 text-[11px] leading-snug text-[var(--text-secondary)]">{description}</p>
      </div>
    </article>
  )
}
