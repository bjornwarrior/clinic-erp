import { ArrowDown, ArrowUp, ArrowUpDown } from 'lucide-react'

export type SortDirection = 'asc' | 'desc'

/**
 * Server-side sortable table header. Cycles ASC -> DESC -> default through the
 * parent's onSort handler and exposes aria-sort for assistive technology.
 */
export function SortableHeader({
  column,
  label,
  align = 'left',
  sortBy,
  sortDir,
  onSort,
}: {
  column: string
  label: string
  align?: 'left' | 'right' | 'center'
  sortBy: string
  sortDir: SortDirection | ''
  onSort: (column: string) => void
}) {
  const active = sortBy === column && sortDir !== ''
  const ariaSort = active ? (sortDir === 'asc' ? 'ascending' : 'descending') : 'none'
  const alignment = align === 'right' ? 'justify-end' : align === 'center' ? 'justify-center' : 'justify-start'
  return (
    <th aria-sort={ariaSort} className={`px-3 py-3 ${align === 'right' ? 'text-right' : align === 'center' ? 'text-center' : ''}`}>
      <button
        type="button"
        onClick={() => onSort(column)}
        className={`inline-flex w-full items-center gap-1 uppercase tracking-wider transition-colors hover:text-[var(--primary)] ${alignment} ${
          active ? 'text-[var(--primary)]' : ''
        }`}
      >
        <span>{label}</span>
        {active ? (
          sortDir === 'asc' ? (
            <ArrowUp className="h-3 w-3" />
          ) : (
            <ArrowDown className="h-3 w-3" />
          )
        ) : (
          <ArrowUpDown className="h-3 w-3 opacity-50" />
        )}
      </button>
    </th>
  )
}

/** Helper that mirrors the table sort cycle: first click ASC, then DESC, then reset. */
export function nextSortState(
  currentBy: string,
  currentDir: SortDirection | '',
  column: string,
): { sortBy: string; sortDir: SortDirection | '' } {
  if (currentBy !== column) return { sortBy: column, sortDir: 'asc' }
  if (currentDir === 'asc') return { sortBy: column, sortDir: 'desc' }
  return { sortBy: '', sortDir: '' }
}
