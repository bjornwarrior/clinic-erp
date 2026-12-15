import { useQuery } from '@tanstack/react-query'
import { CalendarDays, FileSearch, Filter, Search, X } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { Badge } from '../catalog/ui'
import { formatDate, formatRupiah } from '../catalog/format'
import { supplyChainApi } from './api'
import type { LineageDocumentType, LineageSearchResult } from './types'

const SEARCH_DEBOUNCE_MS = 300

interface FilterOption {
  value: string
  label: string
  documentType?: LineageDocumentType
}

const FILTER_OPTIONS: FilterOption[] = [
  { value: 'ALL', label: 'Semua' },
  { value: 'ITEM_REQUEST', label: 'IR', documentType: 'ITEM_REQUEST' },
  { value: 'STOCK_TRANSFER', label: 'IT', documentType: 'STOCK_TRANSFER' },
  { value: 'PURCHASE_REQUEST', label: 'PR', documentType: 'PURCHASE_REQUEST' },
  { value: 'PURCHASE_ORDER', label: 'PO', documentType: 'PURCHASE_ORDER' },
  { value: 'GOODS_RECEIPT', label: 'GRN', documentType: 'GOODS_RECEIPT' },
  { value: 'SHIPMENT', label: 'Surat Jalan', documentType: 'SHIPMENT' },
  { value: 'VENDOR_BILL', label: 'Faktur', documentType: 'VENDOR_BILL' },
  { value: 'DEBIT_NOTE', label: 'Nota Debit', documentType: 'DEBIT_NOTE' },
  { value: 'STOCK_OPNAME', label: 'Opname', documentType: 'STOCK_OPNAME' },
  { value: 'STOCK_WRITE_OFF', label: 'Write-Off', documentType: 'STOCK_WRITE_OFF' },
  { value: 'WASTE_MANIFEST', label: 'Manifest', documentType: 'WASTE_MANIFEST' },
]

export interface LineageSearchBarProps {
  selected: LineageSearchResult | null
  onSelect: (result: LineageSearchResult) => void
  onReset: () => void
}

export function LineageSearchBar({ selected, onSelect, onReset }: LineageSearchBarProps) {
  const [input, setInput] = useState('')
  const [keyword, setKeyword] = useState('')
  const [activeFilter, setActiveFilter] = useState('ALL')
  const [open, setOpen] = useState(false)
  const containerRef = useRef<HTMLDivElement | null>(null)

  useEffect(() => {
    const timer = window.setTimeout(() => setKeyword(input.trim()), SEARCH_DEBOUNCE_MS)
    return () => window.clearTimeout(timer)
  }, [input])

  useEffect(() => {
    if (!selected) return
    setInput(selected.document_number)
    setKeyword('')
    setActiveFilter(selected.document_type)
  }, [selected])

  useEffect(() => {
    const handlePointerDown = (event: MouseEvent) => {
      if (!containerRef.current?.contains(event.target as Node)) {
        setOpen(false)
      }
    }
    document.addEventListener('mousedown', handlePointerDown)
    return () => document.removeEventListener('mousedown', handlePointerDown)
  }, [])

  const searchQuery = useQuery({
    queryKey: ['lineage-search', keyword, activeFilter],
    queryFn: () => supplyChainApi.searchDocuments(keyword, activeFilter, 15),
    enabled: open || keyword.length > 0,
    staleTime: 15_000,
    retry: false,
  })

  const results = useMemo(() => searchQuery.data ?? [], [searchQuery.data])
  const activeLabel = FILTER_OPTIONS.find((option) => option.value === activeFilter)?.label ?? 'Semua'

  const choose = (result: LineageSearchResult) => {
    onSelect(result)
    setInput(result.document_number)
    setKeyword('')
    setOpen(false)
  }

  const clear = () => {
    setInput('')
    setKeyword('')
    setActiveFilter('ALL')
    setOpen(false)
    onReset()
  }

  return (
    <section
      aria-label="Pencarian Dokumen dan Perspektif Pelacakan"
      className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4"
    >
      <div ref={containerRef} className="relative">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0 flex-1">
            <div className="relative">
              <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
              <input
                type="search"
                aria-label="Cari nomor dokumen alur"
                placeholder="Ketik nomor permintaan, pesanan, penerimaan, transfer, surat jalan, faktur, nota debit, atau manifest..."
                value={input}
                onFocus={() => setOpen(true)}
                onChange={(event) => {
                  setInput(event.target.value)
                  setOpen(true)
                }}
                className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] py-2.5 pl-9 pr-10 text-sm text-[var(--text-primary)] outline-none transition focus:border-[var(--primary)]"
              />
              {input ? (
                <button
                  type="button"
                  aria-label="Bersihkan pencarian dokumen"
                  onClick={clear}
                  className="absolute right-2 top-1/2 -translate-y-1/2 rounded-lg p-1.5 text-[var(--text-secondary)] transition hover:bg-[var(--bg-muted)]"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              ) : null}
            </div>
          </div>
          <button
            type="button"
            onClick={clear}
            className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-card)] px-3.5 py-2.5 text-xs font-semibold text-[var(--text-secondary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)]"
          >
            <Filter className="h-3.5 w-3.5" />
            Reset Filter
          </button>
        </div>

        <div className="mt-3 flex flex-wrap items-center gap-1.5" role="group" aria-label="Filter Tipe Dokumen">
          {FILTER_OPTIONS.map((option) => {
            const isActive = activeFilter === option.value
            return (
              <button
                key={option.value}
                type="button"
                aria-pressed={isActive}
                onClick={() => {
                  setActiveFilter(option.value)
                  setOpen(true)
                }}
                className={`rounded-full border px-2.5 py-1 text-[11px] font-semibold transition ${
                  isActive
                    ? 'border-[var(--primary)] bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]'
                    : 'border-[var(--border-card)] bg-[var(--bg-app-alt)] text-[var(--text-secondary)] hover:border-[var(--primary)] hover:text-[var(--primary)]'
                }`}
              >
                {option.label}
              </button>
            )
          })}
          <span className="ml-auto inline-flex items-center gap-1.5 rounded-full bg-[var(--primary-soft-bg)] px-2.5 py-1 text-[11px] font-semibold text-[var(--primary-soft-text)]">
            <FileSearch className="h-3 w-3" />
            {activeLabel}
          </span>
        </div>

        {open ? (
          <div
            role="listbox"
            aria-label="Hasil pencarian dokumen rantai pasok"
            className="absolute z-40 mt-2 max-h-96 w-full overflow-y-auto rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xl"
          >
            <div className="flex items-center justify-between border-b border-[var(--border-card)] px-3 py-2 text-[11px] text-[var(--text-secondary)]">
              <span>{keyword ? `Hasil untuk “${keyword}”` : `15 dokumen terbaru · ${activeLabel}`}</span>
              <span>{results.length} dokumen</span>
            </div>
            {searchQuery.isLoading ? (
              <p className="px-3 py-4 text-xs text-[var(--text-secondary)]">Mencari dokumen...</p>
            ) : searchQuery.isError ? (
              <p className="px-3 py-4 text-xs text-rose-600">Gagal mencari dokumen. Periksa koneksi lalu coba lagi.</p>
            ) : results.length === 0 ? (
              <p className="px-3 py-4 text-xs text-[var(--text-secondary)]">
                Tidak ada dokumen yang cocok. Ubah kata kunci atau pilih filter jenis dokumen lain.
              </p>
            ) : (
              <ul className="divide-y divide-[var(--border-card)]">
                {results.map((result) => (
                  <li key={`${result.document_type}-${result.document_id}`}>
                    <button
                      type="button"
                      role="option"
                      aria-selected={selected?.document_id === result.document_id && selected?.document_type === result.document_type}
                      onClick={() => choose(result)}
                      className="flex w-full items-start justify-between gap-3 px-3 py-2.5 text-left transition hover:bg-[var(--bg-muted)]"
                    >
                      <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="font-mono text-[11px] font-semibold text-[var(--text-primary)]">{result.document_number}</span>
                          <span className="text-[10px] font-semibold uppercase tracking-wide text-[var(--text-secondary)]">
                            {result.document_type_label}
                          </span>
                        </div>
                        <p className="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 truncate text-[11px] text-[var(--text-secondary)]">
                          <span>{result.counterparty_name || 'Tanpa pihak terkait'}</span>
                          {result.document_date ? (
                            <span className="inline-flex items-center gap-1">
                              <CalendarDays className="h-3 w-3" />
                              {formatDate(result.document_date)}
                            </span>
                          ) : null}
                          {Number(result.total_amount) > 0 ? (
                            <span className="font-mono tabular-nums">{formatRupiah(Number(result.total_amount))}</span>
                          ) : null}
                        </p>
                      </div>
                      <Badge tone={result.status_tone}>{result.status_label}</Badge>
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        ) : null}
      </div>

      {selected ? (
        <div className="mt-3 flex flex-wrap items-center gap-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-2 text-[11px] text-[var(--text-secondary)]">
          <span className="font-semibold text-[var(--text-primary)]">{selected.document_number}</span>
          <span>·</span>
          <span>{selected.document_type_label}</span>
          <span>·</span>
          <span>{selected.status_label}</span>
          <span className="ml-auto inline-flex items-center gap-1 font-mono tabular-nums">
            {selected.document_date ? formatDate(selected.document_date) : 'Tanpa tanggal'}
          </span>
        </div>
      ) : null}
    </section>
  )
}
