import { useQuery } from '@tanstack/react-query'
import { Check, ChevronDown, FileText, Loader2, Search, X } from 'lucide-react'
import { useEffect, useId, useMemo, useRef, useState } from 'react'

export type DocumentOptionTone = 'neutral' | 'info' | 'success' | 'warning' | 'danger' | 'primary'

export interface DocumentSelectOption<T = unknown> {
  id: string
  documentNumber: string
  documentTypeLabel?: string
  documentTypeTone?: DocumentOptionTone
  statusLabel?: string
  statusTone?: DocumentOptionTone
  partyOrRoute?: string
  documentDate?: string | null
  itemCount?: number | null
  totalAmount?: string | number | null
  subtitleNote?: string | null
  raw: T
}

export interface DebouncedDocumentSelectProps<T = unknown> {
  value: DocumentSelectOption<T> | null
  onChange: (option: DocumentSelectOption<T> | null) => void
  fetcher: (query: string) => Promise<DocumentSelectOption<T>[]>
  queryKeyPrefix: readonly unknown[]
  placeholder?: string
  ariaLabel?: string
  emptyTitle?: string
  emptyDescription?: string
  disabled?: boolean
  manualOptionLabel?: string
  manualOptionDescription?: string
  isManualSelected?: boolean
  onSelectManual?: () => void
  testId?: string
}

const DEBOUNCE_MS = 300

const TONE_CLASSES: Record<DocumentOptionTone, string> = {
  neutral: 'border-[var(--border-card)] bg-[var(--bg-muted)] text-[var(--text-secondary)]',
  info: 'border-sky-500/20 bg-sky-500/10 text-sky-700 dark:text-sky-300',
  success: 'border-emerald-500/20 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300',
  warning: 'border-amber-500/25 bg-amber-500/10 text-amber-700 dark:text-amber-300',
  danger: 'border-rose-500/20 bg-rose-500/10 text-rose-700 dark:text-rose-300',
  primary: 'border-[var(--primary)]/25 bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]',
}

function formatDateShort(raw?: string | null): string | null {
  if (!raw) return null
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return null
  return new Intl.DateTimeFormat('id-ID', {
    day: '2-digit',
    month: 'short',
    year: 'numeric',
    timeZone: 'Asia/Jakarta',
  }).format(date)
}

function formatCurrencyIDR(raw?: string | number | null): string | null {
  if (raw === null || raw === undefined || raw === '') return null
  const num = typeof raw === 'number' ? raw : Number(raw)
  if (!Number.isFinite(num)) return null
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    minimumFractionDigits: 0,
    maximumFractionDigits: 0,
  }).format(num)
}

/**
 * Reusable 1-column AJAX searchable document combobox (300ms debounce).
 * Loads the latest 10-15 documents immediately on focus when empty, supports
 * click-outside / Escape dismissal, keyboard navigation, rich two-row option
 * cards, and a compact selected summary with clear button.
 */
export function DebouncedDocumentSelect<T>({
  value,
  onChange,
  fetcher,
  queryKeyPrefix,
  placeholder = 'Cari nomor dokumen, pemasok, atau cabang...',
  ariaLabel = 'Pilih dokumen referensi',
  emptyTitle = 'Dokumen tidak ditemukan',
  emptyDescription = 'Ubah kata kunci pencarian atau pastikan dokumen sudah memenuhi status.',
  disabled = false,
  manualOptionLabel,
  manualOptionDescription = 'Isi rute pengiriman dan daftar barang secara manual tanpa dokumen acuan',
  isManualSelected = false,
  onSelectManual,
  testId,
}: DebouncedDocumentSelectProps<T>) {
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [debounced, setDebounced] = useState('')
  const [activeIndex, setActiveIndex] = useState(0)

  const wrapRef = useRef<HTMLDivElement | null>(null)
  const inputRef = useRef<HTMLInputElement | null>(null)
  const listboxId = useId()

  useEffect(() => {
    if (query === '') {
      setDebounced('')
      return
    }
    const timer = window.setTimeout(() => setDebounced(query.trim()), DEBOUNCE_MS)
    return () => window.clearTimeout(timer)
  }, [query])

  useEffect(() => {
    const handlePointerDown = (event: MouseEvent) => {
      if (wrapRef.current && !wrapRef.current.contains(event.target as Node)) {
        setOpen(false)
      }
    }
    document.addEventListener('mousedown', handlePointerDown)
    return () => document.removeEventListener('mousedown', handlePointerDown)
  }, [])

  const searchQuery = useQuery({
    queryKey: [...queryKeyPrefix, debounced],
    queryFn: () => fetcher(debounced),
    enabled: open && !disabled,
    staleTime: 10_000,
  })

  const results = useMemo(() => searchQuery.data ?? [], [searchQuery.data])

  useEffect(() => {
    setActiveIndex(0)
  }, [debounced, searchQuery.data])

  const openDropdown = () => {
    if (disabled) return
    setOpen(true)
    setQuery('')
    setDebounced('')
    window.setTimeout(() => inputRef.current?.focus(), 0)
  }

  const clearSelection = () => {
    onChange(null)
    setQuery('')
    setDebounced('')
    setOpen(false)
  }

  const selectOption = (option: DocumentSelectOption<T>) => {
    onChange(option)
    setQuery('')
    setDebounced('')
    setOpen(false)
    inputRef.current?.blur()
  }

  const selectManual = () => {
    onChange(null)
    onSelectManual?.()
    setQuery('')
    setDebounced('')
    setOpen(false)
    inputRef.current?.blur()
  }

  const showSummary = !open && (value !== null || (Boolean(manualOptionLabel) && isManualSelected))

  return (
    <div ref={wrapRef} className="relative" data-testid={testId}>
      {showSummary ? (
        <div
          role="combobox"
          tabIndex={disabled ? -1 : 0}
          aria-expanded={false}
          aria-controls={listboxId}
          aria-label={ariaLabel}
          onClick={openDropdown}
          onKeyDown={(event) => {
            if (event.key === 'Enter' || event.key === ' ' || event.key === 'ArrowDown') {
              event.preventDefault()
              openDropdown()
            }
          }}
          className={`flex min-h-[40px] w-full cursor-pointer items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] py-1.5 pl-3 pr-2 text-sm transition-colors hover:border-[var(--primary)] focus:border-[var(--primary)] focus:outline-none ${
            disabled ? 'cursor-not-allowed opacity-60' : ''
          }`}
        >
          {value ? (
            <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2">
              <Search className="h-4 w-4 shrink-0 text-[var(--text-secondary)]" />
              <span className="font-mono text-xs font-bold text-[var(--text-primary)]">{value.documentNumber}</span>
              {value.documentTypeLabel && (
                <span
                  className={`inline-flex items-center rounded-md border px-1.5 py-0.5 text-[10px] font-semibold ${
                    TONE_CLASSES[value.documentTypeTone ?? 'info']
                  }`}
                >
                  {value.documentTypeLabel}
                </span>
              )}
              {value.partyOrRoute && (
                <span className="truncate text-xs text-[var(--text-secondary)]">{value.partyOrRoute}</span>
              )}
              {value.statusLabel && (
                <span
                  className={`inline-flex items-center rounded-md border px-1.5 py-0.5 text-[10px] font-semibold ${
                    TONE_CLASSES[value.statusTone ?? 'neutral']
                  }`}
                >
                  {value.statusLabel}
                </span>
              )}
            </div>
          ) : (
            <div className="flex min-w-0 flex-1 items-center gap-2">
              <FileText className="h-4 w-4 shrink-0 text-[var(--primary)]" />
              <span className="truncate text-xs font-semibold text-[var(--text-primary)]">{manualOptionLabel}</span>
            </div>
          )}

          {!disabled && (
            <button
              type="button"
              aria-label="Hapus pilihan dokumen"
              onClick={(event) => {
                event.stopPropagation()
                clearSelection()
              }}
              className="shrink-0 rounded-full p-1 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)]"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          )}
        </div>
      ) : (
        <div className="relative">
          <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
          <input
            ref={inputRef}
            type="text"
            role="combobox"
            aria-expanded={open}
            aria-controls={listboxId}
            aria-autocomplete="list"
            aria-label={ariaLabel}
            value={query}
            disabled={disabled}
            placeholder={placeholder}
            onFocus={() => {
              if (!disabled) setOpen(true)
            }}
            onChange={(event) => {
              setQuery(event.target.value)
              setOpen(true)
            }}
            onKeyDown={(event) => {
              if (event.key === 'ArrowDown') {
                event.preventDefault()
                setOpen(true)
                setActiveIndex((prev) => Math.min(prev + 1, Math.max(0, results.length - 1)))
              } else if (event.key === 'ArrowUp') {
                event.preventDefault()
                setActiveIndex((prev) => Math.max(0, prev - 1))
              } else if (event.key === 'Enter') {
                if (open && results[activeIndex]) {
                  event.preventDefault()
                  selectOption(results[activeIndex])
                }
              } else if (event.key === 'Escape') {
                setOpen(false)
              }
            }}
            className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] py-2 pl-10 pr-9 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none disabled:cursor-not-allowed disabled:opacity-60"
          />
          {searchQuery.isFetching ? (
            <Loader2
              aria-label="Memuat daftar dokumen"
              className="pointer-events-none absolute right-3 top-1/2 h-4 w-4 -translate-y-1/2 animate-spin text-[var(--primary)]"
            />
          ) : query !== '' ? (
            <button
              type="button"
              aria-label="Bersihkan pencarian dokumen"
              onClick={() => {
                setQuery('')
                setDebounced('')
                inputRef.current?.focus()
              }}
              className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded-full p-1 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)]"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          ) : (
            <ChevronDown className="pointer-events-none absolute right-3 top-1/2 h-4 w-4 text-[var(--text-secondary)]" />
          )}
        </div>
      )}

      {open && !disabled && (
        <div
          id={listboxId}
          role="listbox"
          className="absolute left-0 right-0 z-50 mt-1.5 max-h-80 overflow-y-auto rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-1.5 shadow-xl"
        >
          {manualOptionLabel && onSelectManual && (
            <button
              type="button"
              role="option"
              aria-selected={isManualSelected}
              onMouseDown={(event) => event.preventDefault()}
              onClick={selectManual}
              className={`mb-1 flex w-full items-center justify-between gap-2 rounded-lg border border-dashed border-[var(--border-card)] px-3 py-2 text-left transition-colors ${
                isManualSelected
                  ? 'bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]'
                  : 'text-[var(--text-primary)] hover:bg-[var(--bg-muted)]/70'
              }`}
            >
              <div>
                <p className="text-xs font-semibold">{manualOptionLabel}</p>
                <p className="text-[11px] text-[var(--text-secondary)]">{manualOptionDescription}</p>
              </div>
              {isManualSelected && <Check className="h-4 w-4 shrink-0 text-[var(--primary)]" />}
            </button>
          )}

          {searchQuery.isFetching && results.length === 0 ? (
            <div className="flex items-center justify-center gap-2 px-3 py-6 text-xs text-[var(--text-secondary)]">
              <Loader2 className="h-4 w-4 animate-spin text-[var(--primary)]" />
              Memuat dokumen referensi...
            </div>
          ) : searchQuery.isError ? (
            <div className="px-3 py-4 text-center text-xs font-medium text-rose-600 dark:text-rose-400">
              Gagal memuat daftar dokumen. Silakan coba ketik ulang.
            </div>
          ) : results.length === 0 ? (
            <div className="px-3 py-5 text-center">
              <p className="text-xs font-semibold text-[var(--text-primary)]">{emptyTitle}</p>
              <p className="mt-1 text-[11px] text-[var(--text-secondary)]">{emptyDescription}</p>
            </div>
          ) : (
            results.map((option, index) => {
              const selected = value?.id === option.id
              const highlighted = index === activeIndex
              const dateText = formatDateShort(option.documentDate)
              const amountText = formatCurrencyIDR(option.totalAmount)
              return (
                <button
                  key={`${option.id}-${index}`}
                  type="button"
                  role="option"
                  aria-selected={selected}
                  onMouseEnter={() => setActiveIndex(index)}
                  onMouseDown={(event) => event.preventDefault()}
                  onClick={() => selectOption(option)}
                  className={`flex w-full flex-col gap-1 rounded-lg px-3 py-2 text-left transition-colors ${
                    highlighted
                      ? 'bg-[var(--primary-soft-bg)]/80'
                      : selected
                        ? 'bg-[var(--primary-soft-bg)]/40'
                        : 'hover:bg-[var(--bg-muted)]/60'
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex min-w-0 items-center gap-2">
                      <span className="font-mono text-xs font-bold text-[var(--text-primary)]">
                        {option.documentNumber}
                      </span>
                      {option.documentTypeLabel && (
                        <span
                          className={`inline-flex shrink-0 items-center rounded-md border px-1.5 py-0.5 text-[10px] font-semibold ${
                            TONE_CLASSES[option.documentTypeTone ?? 'info']
                          }`}
                        >
                          {option.documentTypeLabel}
                        </span>
                      )}
                    </div>
                    <div className="flex shrink-0 items-center gap-1.5">
                      {option.statusLabel && (
                        <span
                          className={`inline-flex items-center rounded-md border px-1.5 py-0.5 text-[10px] font-semibold ${
                            TONE_CLASSES[option.statusTone ?? 'neutral']
                          }`}
                        >
                          {option.statusLabel}
                        </span>
                      )}
                      {selected && <Check className="h-3.5 w-3.5 text-[var(--primary)]" />}
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-0.5 text-[11px] text-[var(--text-secondary)]">
                    <span className="truncate">
                      {option.partyOrRoute || '-'}
                      {option.subtitleNote ? ` · ${option.subtitleNote}` : ''}
                    </span>
                    <span className="shrink-0 tabular-nums">
                      {[
                        dateText,
                        option.itemCount != null ? `${option.itemCount} item` : null,
                        amountText,
                      ]
                        .filter(Boolean)
                        .join(' · ')}
                    </span>
                  </div>
                </button>
              )
            })
          )}
        </div>
      )}
    </div>
  )
}
