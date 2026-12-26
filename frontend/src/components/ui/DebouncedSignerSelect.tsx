import { useQuery } from '@tanstack/react-query'
import { Check, ChevronDown, Loader2, Search, X } from 'lucide-react'
import { useEffect, useId, useMemo, useRef, useState, type ReactNode } from 'react'
import { documentsApi } from '../../modules/documents/api'
import type { SignerOption } from '../../modules/documents/types'

const DEBOUNCE_MS = 300
const QUERY_STALE_MS = 15_000
const DEFAULT_LIMIT = 15

type Tone = 'neutral' | 'info' | 'success' | 'warning' | 'danger' | 'primary'

const TONE_CLASSES: Record<Tone, string> = {
  neutral: 'border-[var(--border-card)] bg-[var(--bg-muted)] text-[var(--text-secondary)]',
  info: 'border-sky-500/20 bg-sky-500/10 text-sky-700 dark:text-sky-300',
  success: 'border-emerald-500/20 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300',
  warning: 'border-amber-500/25 bg-amber-500/10 text-amber-700 dark:text-amber-300',
  danger: 'border-rose-500/20 bg-rose-500/10 text-rose-700 dark:text-rose-300',
  primary: 'border-[var(--primary)]/25 bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]',
}

function Badge({ tone = 'neutral', children }: { tone?: Tone; children: ReactNode }) {
  return (
    <span
      className={`inline-flex shrink-0 items-center rounded-md border px-1.5 py-0.5 text-[10px] font-semibold ${TONE_CLASSES[tone]}`}
    >
      {children}
    </span>
  )
}

function roleTone(roleBadge?: string | null): Tone {
  const value = (roleBadge || '').toUpperCase()
  if (!value) return 'neutral'
  if (value.includes('HRD') || value.includes('HR ') || value.includes('PEOPLE')) return 'primary'
  if (value.includes('DOKTER') || value.includes('PERAWAT') || value.includes('TERAPIS') || value.includes('MEDIS')) {
    return 'info'
  }
  if (value.includes('SUPER') || value.includes('ADMIN')) return 'warning'
  if (value.includes('EKSTERNAL') || value.includes('EXTERNAL')) return 'warning'
  return 'neutral'
}

export interface DebouncedSignerSelectProps {
  /** Selected signer option (controlled). */
  value?: SignerOption | null
  onChange: (option: SignerOption | null) => void
  /** Slot context: HRD, SUPERVISOR, EMPLOYEE, WITNESS, APPROVER, ... */
  signerSource?: string
  companyId?: number | null
  outletId?: number | null
  placeholder?: string
  ariaLabel?: string
  disabled?: boolean
  required?: boolean
  testId?: string
}

/**
 * AJAX Searchable Select untuk memilih penanda tangan dokumen.
 * Mengikuti standar DESIGN.md: debounce 300ms, quick list 15 data,
 * TanStack Query staleTime 15s, kartu opsi dua baris + badge kontekstual,
 * navigasi keyboard penuh, dan filter otomatis sesuai konteks slot.
 */
export function DebouncedSignerSelect({
  value = null,
  onChange,
  signerSource = '',
  companyId,
  outletId,
  placeholder = 'Cari nama, NIP, atau jabatan penanda tangan...',
  ariaLabel = 'Pilih penanda tangan',
  disabled = false,
  required = false,
  testId = 'signer-select',
}: DebouncedSignerSelectProps) {
  const isHRDSlot = (signerSource || '').toUpperCase() === 'HRD'
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [debounced, setDebounced] = useState('')
  const [strictRole, setStrictRole] = useState(isHRDSlot)
  const [activeIndex, setActiveIndex] = useState(0)

  const wrapRef = useRef<HTMLDivElement | null>(null)
  const inputRef = useRef<HTMLInputElement | null>(null)
  const listboxId = useId()

  useEffect(() => {
    setStrictRole(isHRDSlot)
  }, [isHRDSlot])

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
    queryKey: [
      'document-signer-select',
      signerSource.toUpperCase(),
      companyId ?? 0,
      outletId ?? 0,
      isHRDSlot ? strictRole : false,
      debounced,
    ],
    queryFn: () =>
      documentsApi.searchSigners({
        q: debounced || undefined,
        signer_source: signerSource ? signerSource.toUpperCase() : undefined,
        company_id: companyId && companyId > 0 ? companyId : undefined,
        outlet_id: outletId && outletId > 0 ? outletId : undefined,
        strict_role: isHRDSlot ? strictRole : undefined,
        limit: DEFAULT_LIMIT,
        page: 1,
      }),
    enabled: open && !disabled,
    staleTime: QUERY_STALE_MS,
  })

  const results = useMemo(() => searchQuery.data?.items ?? [], [searchQuery.data])

  useEffect(() => {
    setActiveIndex(0)
  }, [debounced, strictRole, searchQuery.data])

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

  const selectOption = (option: SignerOption) => {
    onChange(option)
    setQuery('')
    setDebounced('')
    setOpen(false)
    inputRef.current?.blur()
  }

  const showSummary = !open && value !== null
  const loading = searchQuery.isFetching
  const displayLabel = value
    ? [value.full_name, value.position_name].filter(Boolean).join(' · ')
    : ''
  const displayTitle = value
    ? [
        value.full_name,
        value.role_badge,
        value.position_name,
        value.department_name,
        value.outlet_name,
        value.employee_number,
        value.has_erp_account ? 'Punya Akun ERP' : 'Tanpa Akun',
      ]
        .filter(Boolean)
        .join(' · ')
    : undefined

  return (
    <div ref={wrapRef} className="relative" data-testid={testId}>
      {showSummary && value ? (
        <div className="relative">
          <div
            role="combobox"
            tabIndex={disabled ? -1 : 0}
            aria-expanded={false}
            aria-controls={listboxId}
            aria-label={ariaLabel}
            aria-required={required || undefined}
            title={displayTitle}
            onClick={openDropdown}
            onKeyDown={(event) => {
              if (event.key === 'Enter' || event.key === ' ' || event.key === 'ArrowDown') {
                event.preventDefault()
                openDropdown()
              }
            }}
            className={`w-full truncate rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] py-2 pl-3 text-sm leading-5 text-[var(--text-primary)] transition-colors focus:border-[var(--primary)] focus:outline-none ${
              disabled
                ? 'cursor-not-allowed pr-3 opacity-60'
                : 'cursor-pointer pr-9 hover:border-[var(--primary)]'
            }`}
          >
            {displayLabel}
          </div>
          {!disabled && (
            <button
              type="button"
              aria-label="Hapus pilihan penanda tangan"
              onClick={clearSelection}
              className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded-full p-1 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)]"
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
            aria-required={required || undefined}
            value={query}
            disabled={disabled}
            placeholder={placeholder}
            onFocus={() => {
              if (!disabled) setOpen(true)
            }}
            onClick={() => {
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
            className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] py-2 pl-10 pr-9 text-sm leading-5 text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none disabled:cursor-not-allowed disabled:opacity-60"
          />
          {loading ? (
            <Loader2
              aria-label="Memuat daftar penanda tangan"
              className="pointer-events-none absolute right-3 top-1/2 h-4 w-4 -translate-y-1/2 animate-spin text-[var(--primary)]"
            />
          ) : query !== '' ? (
            <button
              type="button"
              aria-label="Bersihkan pencarian"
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
          aria-label={ariaLabel}
          className="absolute left-0 right-0 z-50 mt-1.5 max-h-80 overflow-y-auto rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-1.5 shadow-xl"
        >
          {isHRDSlot && (
            <label
              className="mb-1 flex cursor-pointer items-center justify-between gap-2 rounded-lg border border-[var(--border-card)] bg-[var(--bg-muted)]/40 px-2.5 py-1.5 text-[11px] text-[var(--text-secondary)]"
              data-testid="signer-strict-toggle"
            >
              <span>Tampilkan semua jabatan (termasuk non-HRD)</span>
              <input
                type="checkbox"
                className="h-3.5 w-3.5 accent-[var(--primary)]"
                checked={!strictRole}
                onChange={(event) => {
                  setStrictRole(!event.target.checked)
                  setActiveIndex(0)
                }}
              />
            </label>
          )}

          {searchQuery.isFetching && results.length === 0 ? (
            <div className="flex items-center justify-center gap-2 px-3 py-6 text-xs text-[var(--text-secondary)]">
              <Loader2 className="h-4 w-4 animate-spin text-[var(--primary)]" />
              Memuat penanda tangan...
            </div>
          ) : searchQuery.isError ? (
            <div className="px-3 py-4 text-center text-xs font-medium text-rose-600 dark:text-rose-400">
              Gagal memuat daftar penanda tangan. Silakan coba ketik ulang.
            </div>
          ) : results.length === 0 ? (
            <div className="px-3 py-5 text-center">
              <p className="text-xs font-semibold text-[var(--text-primary)]">Penanda tangan tidak ditemukan</p>
              <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
                {isHRDSlot && strictRole
                  ? 'Coba ubah kata kunci atau centang opsi menampilkan semua jabatan.'
                  : 'Coba cari dengan nama, NIP, atau nama jabatan.'}
              </p>
            </div>
          ) : (
            results.map((option, index) => {
              const optionKey = option.employee_id || option.user_id || option.employee_number || option.full_name
              const selectedKey = value ? value.employee_id || value.user_id || value.employee_number || value.full_name : ''
              const selected = selectedKey === optionKey
              const highlighted = index === activeIndex
              return (
                <button
                  key={optionKey}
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
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                      <span className="text-xs font-semibold text-[var(--text-primary)]">{option.full_name}</span>
                      {option.role_badge ? (
                        <Badge tone={roleTone(option.role_badge)}>{option.role_badge}</Badge>
                      ) : null}
                      <Badge tone={option.has_erp_account ? 'success' : 'neutral'}>
                        {option.has_erp_account ? 'Punya Akun ERP' : 'Tanpa Akun'}
                      </Badge>
                    </div>
                    {selected && <Check className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--primary)]" />}
                  </div>
                  <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] text-[var(--text-secondary)]">
                    <span className="font-mono font-semibold text-[var(--text-primary)]">
                      {option.employee_number}
                    </span>
                    {option.position_name && <span>{option.position_name}</span>}
                    {option.department_name && <span>{option.department_name}</span>}
                    {option.outlet_name && <span>{option.outlet_name}</span>}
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
