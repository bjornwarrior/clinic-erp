import { useQuery } from '@tanstack/react-query'
import { Check, ChevronDown, Loader2, Search, X } from 'lucide-react'
import { useEffect, useId, useMemo, useRef, useState } from 'react'
import { formatNumber } from '../catalog/format'
import { inventoryApi } from './api'
import type { InventoryItemType, SearchItem } from './types'

const DEBOUNCE_MS = 320

interface DebouncedItemSelectProps {
  outletId: number | ''
  itemType?: InventoryItemType | ''
  value: SearchItem | null
  onChange: (item: SearchItem | null) => void
  placeholder?: string
  disabled?: boolean
  autoFocus?: boolean
  ariaLabel?: string
}

/**
 * AJAX item picker with a 320ms debounce against `/inventory/items/search`.
 * Shows SKU, name, item badge, base unit, and the current outlet balance while
 * remaining fully keyboard navigable (ArrowUp/ArrowDown/Enter/Escape).
 */
export function DebouncedItemSelect({
  outletId,
  itemType = '',
  value,
  onChange,
  placeholder = 'Cari nama atau kode item...',
  disabled,
  autoFocus,
  ariaLabel = 'Cari item',
}: DebouncedItemSelectProps) {
  const [query, setQuery] = useState('')
  const [debounced, setDebounced] = useState('')
  const [open, setOpen] = useState(false)
  const [activeIndex, setActiveIndex] = useState(0)
  const wrapRef = useRef<HTMLDivElement | null>(null)
  const inputRef = useRef<HTMLInputElement | null>(null)
  const listboxId = useId()

  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(query.trim()), DEBOUNCE_MS)
    return () => window.clearTimeout(timer)
  }, [query])

  useEffect(() => {
    const onClickOutside = (event: MouseEvent) => {
      if (wrapRef.current && !wrapRef.current.contains(event.target as Node)) {
        setOpen(false)
      }
    }
    document.addEventListener('mousedown', onClickOutside)
    return () => document.removeEventListener('mousedown', onClickOutside)
  }, [])

  const searchQuery = useQuery({
    queryKey: ['inventory-item-search', outletId, itemType, debounced],
    queryFn: () => inventoryApi.searchItems({ q: debounced, outlet_id: outletId, item_type: itemType, limit: 20 }),
    enabled: open,
    staleTime: 15_000,
  })

  const results = useMemo(() => searchQuery.data ?? [], [searchQuery.data])

  useEffect(() => {
    setActiveIndex(0)
  }, [debounced, searchQuery.data])

  const displayValue = open ? query : value ? `[${value.item_code}] ${value.item_name}` : ''

  const select = (item: SearchItem) => {
    onChange(item)
    setQuery('')
    setOpen(false)
    inputRef.current?.blur()
  }

  return (
    <div ref={wrapRef} className="relative">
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
          value={displayValue}
          disabled={disabled}
          autoFocus={autoFocus}
          placeholder={placeholder}
          onFocus={() => {
            setOpen(true)
            setQuery('')
          }}
          onChange={(event) => {
            setQuery(event.target.value)
            setOpen(true)
            if (value) onChange(null)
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
                select(results[activeIndex])
              }
            } else if (event.key === 'Escape') {
              setOpen(false)
            }
          }}
          className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] py-2 pl-10 pr-9 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none disabled:cursor-not-allowed disabled:opacity-60"
        />
        {value ? (
          <button
            type="button"
            aria-label="Kosongkan pilihan item"
            onClick={() => {
              onChange(null)
              setQuery('')
              inputRef.current?.focus()
            }}
            className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded-full p-1 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)]"
          >
            <X className="h-3.5 w-3.5" />
          </button>
        ) : (
          <ChevronDown className="pointer-events-none absolute right-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
        )}
      </div>

      {open && (
        <div
          id={listboxId}
          role="listbox"
          className="absolute z-40 mt-1.5 max-h-72 w-full overflow-y-auto rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-1.5 shadow-xl"
        >
          {searchQuery.isFetching && (
            <div className="flex items-center gap-2 px-3 py-2 text-xs text-[var(--text-secondary)]">
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
              Mencari item...
            </div>
          )}
          {!searchQuery.isFetching && results.length === 0 && (
            <p className="px-3 py-3 text-xs text-[var(--text-secondary)]">Tidak ada item yang cocok.</p>
          )}
          {results.map((item, index) => {
            const selected = value?.item_type === item.item_type && (item.product_id ?? item.ingredient_id) === (value?.product_id ?? value?.ingredient_id)
            return (
              <button
                key={`${item.item_type}-${item.product_id ?? item.ingredient_id}`}
                type="button"
                role="option"
                aria-selected={selected}
                onMouseEnter={() => setActiveIndex(index)}
                onClick={() => select(item)}
                className={
                  'flex w-full items-start justify-between gap-3 rounded-lg px-3 py-2 text-left transition ' +
                  (index === activeIndex ? 'bg-[var(--bg-muted)]' : '')
                }
              >
                <span className="min-w-0">
                  <span className="flex flex-wrap items-center gap-1.5">
                    <span className="text-sm font-semibold text-[var(--text-primary)]">{item.item_name}</span>
                    <span
                      className={
                        'rounded-full px-2 py-0.5 text-[10px] font-semibold ' +
                        (item.item_type === 'PRODUCT'
                          ? 'bg-sky-500/15 text-sky-600 dark:text-sky-400'
                          : 'bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]')
                      }
                    >
                      {item.item_type === 'PRODUCT' ? 'Produk' : 'Bahan Baku'}
                    </span>
                  </span>
                  <span className="mt-0.5 block font-mono text-[11px] text-[var(--text-secondary)]">{item.item_code}</span>
                </span>
                <span className="shrink-0 text-right text-[11px] text-[var(--text-secondary)]">
                  <span className="block font-semibold text-[var(--text-primary)]">
                    {formatNumber(item.available_quantity)} {item.unit_code}
                  </span>
                  <span>{item.quantity === item.available_quantity ? 'Saldo' : 'Tersedia'}</span>
                </span>
                {selected && <Check className="mt-1 h-3.5 w-3.5 shrink-0 text-[var(--primary)]" />}
              </button>
            )
          })}
        </div>
      )}
    </div>
  )
}
