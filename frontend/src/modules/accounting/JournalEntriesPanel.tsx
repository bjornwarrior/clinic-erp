import { useQuery } from '@tanstack/react-query'
import { BookOpenText, RefreshCw } from 'lucide-react'
import { extractErrorMessage } from '../../api/client'
import { Alert, Badge, LoadingBlock, type BadgeTone } from '../catalog/ui'
import { formatDate, formatRupiah } from '../catalog/format'
import { accountingApi } from './api'
import type { JournalEntry } from './types'

const ENTRY_TYPE_LABELS: Record<string, string> = {
  AUTO: 'Otomatis',
  MANUAL: 'Manual',
  REVERSAL: 'Pembalik',
  OPENING_BALANCE: 'Saldo Awal',
  CLOSING: 'Penutup',
}

const STATUS_LABELS: Record<string, { label: string; tone: BadgeTone }> = {
  POSTED: { label: 'Tercatat', tone: 'success' },
  DRAFT: { label: 'Draf', tone: 'warning' },
}

const EVENT_TYPE_LABELS: Record<string, string> = {
  GRN_POST: 'Penerimaan Barang',
  VENDOR_BILL_POST: 'Faktur Pemasok',
  VENDOR_BILL_PAYMENT: 'Pembayaran Faktur',
  DEBIT_NOTE_ISSUE: 'Nota Debit Terbit',
  DEBIT_NOTE_REVERSAL: 'Pembalik Nota Debit',
  FREIGHT_ALLOCATE: 'Alokasi Ongkos Kirim',
  WRITE_OFF_APPROVE: 'Pemusnahan Stok Disetujui',
  STOCK_TRANSFER_COMPLETE: 'Transfer Antar-Cabang Selesai',
}

function toNumber(value: string | number | null | undefined): number {
  if (value === null || value === undefined) return 0
  const parsed = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(parsed) ? parsed : 0
}

function eventLabel(value: string): string {
  const key = value.trim().toUpperCase()
  if (EVENT_TYPE_LABELS[key]) return EVENT_TYPE_LABELS[key]
  return key
    .toLowerCase()
    .split('_')
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(' ')
}

function entryTypeLabel(value: string): string {
  const key = value.trim().toUpperCase()
  return ENTRY_TYPE_LABELS[key] ?? eventLabel(key)
}

export function JournalEntriesPanel({
  documentType,
  documentId,
}: {
  documentType: string
  documentId: string
}) {
  const query = useQuery({
    queryKey: ['accounting-journal-entries', documentType, documentId],
    queryFn: () => accountingApi.journalsBySource(documentType, documentId),
    enabled: Boolean(documentType && documentId),
  })

  const entries = query.data ?? []

  return (
    <section
      aria-label="Jurnal Akuntansi Dokumen"
      className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)]"
    >
      <header className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-card)] px-4 py-3">
        <div className="flex items-center gap-2">
          <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]">
            <BookOpenText className="h-4 w-4" />
          </span>
          <div>
            <h3 className="text-xs font-bold text-[var(--text-primary)]">Jurnal Akuntansi</h3>
            <p className="text-[10px] text-[var(--text-secondary)]">
              Catatan otomatis yang terbentuk dari dokumen ini.
            </p>
          </div>
        </div>
        <button
          type="button"
          onClick={() => void query.refetch()}
          disabled={query.isFetching}
          aria-label="Muat ulang jurnal akuntansi"
          className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-card)] px-2.5 py-1.5 text-[10px] font-semibold text-[var(--text-secondary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)] disabled:opacity-50"
        >
          <RefreshCw className={`h-3 w-3 ${query.isFetching ? 'animate-spin' : ''}`} />
          Muat Ulang
        </button>
      </header>

      <div className="space-y-3 p-4">
        {query.isLoading ? (
          <LoadingBlock label="Memuat jurnal akuntansi..." />
        ) : query.isError ? (
          <Alert tone="error">{extractErrorMessage(query.error, 'Gagal memuat jurnal akuntansi dokumen')}</Alert>
        ) : entries.length === 0 ? (
          <div className="rounded-lg border border-dashed border-[var(--border-card)] px-4 py-5 text-center">
            <p className="text-xs font-semibold text-[var(--text-primary)]">Belum ada jurnal akuntansi</p>
            <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
              Jurnal akan terbentuk otomatis setelah dokumen mencapai tahap posting yang relevan.
            </p>
          </div>
        ) : (
          entries.map((entry) => <JournalEntryCard key={entry.id} entry={entry} />)
        )}
      </div>
    </section>
  )
}

function JournalEntryCard({ entry }: { entry: JournalEntry }) {
  const status = STATUS_LABELS[entry.status] ?? { label: 'Tercatat', tone: 'neutral' as BadgeTone }
  const lines = [...(entry.lines ?? [])].sort((a, b) => a.line_number - b.line_number)
  const totalDebit = toNumber(entry.total_debit_amount)
  const totalCredit = toNumber(entry.total_credit_amount)

  return (
    <article className="overflow-hidden rounded-lg border border-[var(--border-card)]">
      <div className="flex flex-wrap items-start justify-between gap-2 border-b border-[var(--border-card)] bg-[var(--bg-muted)]/40 px-3 py-2.5">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="font-mono text-[11px] font-bold text-[var(--text-primary)]">{entry.journal_number}</span>
            <Badge tone={entry.entry_type === 'REVERSAL' ? 'warning' : 'info'}>{entryTypeLabel(entry.entry_type)}</Badge>
            <Badge tone={status.tone}>{status.label}</Badge>
            {(entry.is_reversed || entry.entry_type === 'REVERSAL') && <Badge tone="danger">Telah Dibalik</Badge>}
          </div>
          <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
            {eventLabel(entry.event_type)} · Tanggal Posting {formatDate(entry.posting_date)} · {entry.company_name}
          </p>
          {entry.reversal_reason && (
            <p className="mt-0.5 text-[10px] text-amber-700 dark:text-amber-300">
              Alasan pembalikan: {entry.reversal_reason}
            </p>
          )}
          {entry.description && (
            <p className="mt-1 text-[11px] leading-relaxed text-[var(--text-secondary)]">{entry.description}</p>
          )}
        </div>
        <div className="text-right">
          <p className="text-[10px] font-semibold uppercase tracking-wider text-[var(--text-secondary)]">Total Jurnal</p>
          <p className="font-mono text-xs font-bold tabular-nums text-[var(--text-primary)]">{formatRupiah(totalDebit)}</p>
        </div>
      </div>

      <div className="overflow-x-auto">
        <table className="w-full min-w-[560px] text-left text-[11px]">
          <thead>
            <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/20 text-[9px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
              <th className="px-3 py-2">Kode Akun</th>
              <th className="px-3 py-2">Nama Akun</th>
              <th className="px-3 py-2">Cabang</th>
              <th className="px-3 py-2 text-right">Debit</th>
              <th className="px-3 py-2 text-right">Kredit</th>
            </tr>
          </thead>
          <tbody>
            {lines.length === 0 ? (
              <tr>
                <td colSpan={5} className="px-3 py-4 text-center text-[10px] text-[var(--text-secondary)]">
                  Tidak ada rincian baris jurnal.
                </td>
              </tr>
            ) : (
              lines.map((line) => (
                <tr key={line.id} className="border-b border-[var(--border-card)] last:border-b-0">
                  <td className="px-3 py-2 font-mono text-[10px] font-semibold text-[var(--text-primary)]">{line.account_code}</td>
                  <td className="px-3 py-2 text-[var(--text-primary)]">{line.account_name}</td>
                  <td className="px-3 py-2 text-[var(--text-secondary)]">{line.outlet_name ?? 'Konsolidasi'}</td>
                  <td className="px-3 py-2 text-right font-mono tabular-nums text-[var(--text-primary)]">
                    {toNumber(line.debit_amount) > 0 ? formatRupiah(toNumber(line.debit_amount)) : '-'}
                  </td>
                  <td className="px-3 py-2 text-right font-mono tabular-nums text-[var(--text-primary)]">
                    {toNumber(line.credit_amount) > 0 ? formatRupiah(toNumber(line.credit_amount)) : '-'}
                  </td>
                </tr>
              ))
            )}
          </tbody>
          <tfoot>
            <tr className="border-t border-[var(--border-card)] bg-[var(--bg-muted)]/40 text-[10px] font-bold">
              <td colSpan={3} className="px-3 py-2 text-right text-[var(--text-secondary)]">
                Total Seimbang
              </td>
              <td className="px-3 py-2 text-right font-mono tabular-nums text-[var(--text-primary)]">{formatRupiah(totalDebit)}</td>
              <td className="px-3 py-2 text-right font-mono tabular-nums text-[var(--text-primary)]">{formatRupiah(totalCredit)}</td>
            </tr>
          </tfoot>
        </table>
      </div>
    </article>
  )
}
