import { useQuery } from '@tanstack/react-query'
import { Check, ChevronDown, Loader2, Search, X } from 'lucide-react'
import { useEffect, useId, useMemo, useRef, useState, type ReactNode } from 'react'
import { iamUsersApi } from '../../api/iam'
import type { EmployeeSearchItem } from '../../types/iam'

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

function isSelectableForUser(option: EmployeeSearchItem, currentUserId?: string | null): boolean {
  if (!option.linked_user_id) return true
  return Boolean(currentUserId && option.linked_user_id === currentUserId)
}

function nextSelectableIndex(
  options: EmployeeSearchItem[],
  start: number,
  direction: 1 | -1,
  currentUserId?: string | null,
): number {
  if (options.length === 0) return 0
  let idx = start
  for (let step = 0; step < options.length; step += 1) {
    idx = (idx + direction + options.length) % options.length
    if (isSelectableForUser(options[idx], currentUserId)) return idx
  }
  return start
}

export interface DebouncedEmployeeSelectProps {
  value?: EmployeeSearchItem | null
  onChange: (employee: EmployeeSearchItem | null) => void
  currentUserId?: string | null
  placeholder?: string
  ariaLabel?: string
  disabled?: boolean
  required?: boolean
  testId?: string
}

/**
 * AJAX Searchable Select untuk menautkan akun Internal ke data karyawan.
 * Mengikuti standar DESIGN.md: debounce 300ms, 15 data awal, staleTime 15 detik,
 * opsi dua baris + indikator status akun, navigasi keyboard penuh, dan
 * penonaktifan karyawan yang sudah tertaut ke akun lain.
 */
export function DebouncedEmployeeSelect({
  value = null,
  onChange,
  currentUserId = null,
  placeholder = 'Cari nama, NIP, atau email karyawan...',
  ariaLabel = 'Tautkan Karyawan',
  disabled = false,
  required = false,
  testId = 'employee-select',
}: DebouncedEmployeeSelectProps) {
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [debounced, setDebounced] = useState('')
  const [activeIndex, setActiveIndex] = useState(0)

  const wrapRef = useRef<HTMLDivElement | null>(null)
  const inputRef = useRef<HTMLInputElement | null>(null)
  const listboxId = useId()

  useEffect(() => {
    if (query.trim() === '') {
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
    queryKey: ['iam-employee-select', debounced, currentUserId ?? ''],
    queryFn: () =>
      iamUsersApi.searchEmployees({
        q: debounced || undefined,
        unlinked_only: false,
        include_user_id: currentUserId ?? undefined,
        limit: DEFAULT_LIMIT,
        page: 1,
      }),
    enabled: open && !disabled,
    staleTime: QUERY_STALE_MS,
  })

  const results = useMemo(() => searchQuery.data?.items ?? [], [searchQuery.data])

  useEffect(() => {
    setActiveIndex(0)
  }, [debounced, searchQuery.data])

  useEffect(() => {
    if (!open || results.length === 0) return
    if (!isSelectableForUser(results[activeIndex], currentUserId)) {
      setActiveIndex(nextSelectableIndex(results, activeIndex, 1, currentUserId))
    }
  }, [open, results, activeIndex, currentUserId])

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

  const selectOption = (option: EmployeeSearchItem) => {
    if (!isSelectableForUser(option, currentUserId)) return
    onChange(option)
    setQuery('')
    setDebounced('')
    setOpen(false)
    inputRef.current?.blur()
  }

  const showSummary = !open && value !== null
  const loading = searchQuery.isFetching
  const displayLabel = value
    ? [value.full_name, value.employee_number].filter(Boolean).join(' · ')
    : ''
  const displayTitle = value
    ? [value.full_name, value.employee_number, value.position_name, value.department_name, value.outlet_name]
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
              aria-label="Lepas tautan karyawan"
              title="Lepas tautan karyawan"
              data-testid="clear-employee-link"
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
                setActiveIndex((prev) => nextSelectableIndex(results, prev + 1, 1, currentUserId))
              } else if (event.key === 'ArrowUp') {
                event.preventDefault()
                setActiveIndex((prev) => nextSelectableIndex(results, prev - 1, -1, currentUserId))
              } else if (event.key === 'Enter') {
                if (open && results[activeIndex] && isSelectableForUser(results[activeIndex], currentUserId)) {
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
              aria-label="Memuat daftar karyawan"
              className="pointer-events-none absolute right-3 top-1/2 h-4 w-4 -translate-y-1/2 animate-spin text-[var(--primary)]"
            />
          ) : query !== '' ? (
            <button
              type="button"
              aria-label="Bersihkan pencarian karyawan"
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
          {searchQuery.isFetching && results.length === 0 ? (
            <div className="flex items-center justify-center gap-2 px-3 py-6 text-xs text-[var(--text-secondary)]">
              <Loader2 className="h-4 w-4 animate-spin text-[var(--primary)]" />
              Memuat daftar karyawan...
            </div>
          ) : searchQuery.isError ? (
            <div className="px-3 py-4 text-center text-xs font-medium text-rose-600 dark:text-rose-400">
              Gagal memuat daftar karyawan. Silakan coba ketik ulang.
            </div>
          ) : results.length === 0 ? (
            <div className="px-3 py-5 text-center">
              <p className="text-xs font-semibold text-[var(--text-primary)]">Karyawan tidak ditemukan</p>
              <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
                Coba cari dengan nama, NIP, atau email karyawan.
              </p>
            </div>
          ) : (
            results.map((option, index) => {
              const selected = value?.employee_id === option.employee_id
              const highlighted = index === activeIndex
              const linkedToOther = Boolean(option.linked_user_id && option.linked_user_id !== currentUserId)
              const linkedToCurrent = Boolean(option.linked_user_id && currentUserId && option.linked_user_id === currentUserId)
              const selectable = !linkedToOther
              return (
                <button
                  key={option.employee_id}
                  type="button"
                  role="option"
                  aria-selected={selected}
                  aria-disabled={!selectable}
                  disabled={!selectable}
                  onMouseEnter={() => {
                    if (selectable) setActiveIndex(index)
                  }}
                  onMouseDown={(event) => event.preventDefault()}
                  onClick={() => selectOption(option)}
                  className={`flex w-full flex-col gap-1 rounded-lg px-3 py-2 text-left transition-colors ${
                    !selectable
                      ? 'cursor-not-allowed opacity-55'
                      : highlighted
                        ? 'bg-[var(--primary-soft-bg)]/80'
                        : selected
                          ? 'bg-[var(--primary-soft-bg)]/40'
                          : 'hover:bg-[var(--bg-muted)]/60'
                  }`}
                >
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                      <span className="text-xs font-semibold text-[var(--text-primary)]">{option.full_name}</span>
                      {linkedToOther ? (
                        <Badge tone="warning">Sudah punya akun</Badge>
                      ) : linkedToCurrent ? (
                        <Badge tone="success">Akun saat ini</Badge>
                      ) : (
                        <Badge tone="info">Belum punya akun</Badge>
                      )}
                      {!option.is_active && <Badge tone="danger">Karyawan nonaktif</Badge>}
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
