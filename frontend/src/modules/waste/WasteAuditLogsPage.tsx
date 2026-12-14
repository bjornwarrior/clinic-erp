import { useQuery } from '@tanstack/react-query'
import { ChevronDown, ChevronRight, FileText, History, Search } from 'lucide-react'
import { Fragment, useEffect, useMemo, useState } from 'react'
import { extractErrorMessage } from '../../api/client'
import { useAuth } from '../../contexts/auth-context'
import { formatDate, formatNumber } from '../catalog/format'
import {
  Alert,
  Badge,
  EmptyState,
  Field,
  LoadingBlock,
  PageHeader,
  SelectInput,
  StatCard,
  TextInput,
} from '../catalog/ui'
import { nextSortState, SortableHeader, type SortDirection } from '../inventory/SortableHeader'
import { Pagination } from '../purchasing/components'
import { wasteApi } from './api'
import {
  actionTone,
  auditEntries,
  auditKeyLabel,
  ENTITY_TYPE_LABELS,
  entityTone,
  formatAuditValue,
  formatDateTimeID,
  WASTE_ACTION_LABELS,
} from './format'
import type { WasteAuditRow } from './types'

const PAGE_SIZE = 20

interface DiffRow {
  key: string
  label: string
  before: string | null
  after: string | null
  changed: boolean
}

function buildDiff(row: WasteAuditRow): DiffRow[] {
  const before = new Map<string, string>()
  const after = new Map<string, string>()
  const keys: string[] = []
  for (const [key, value] of auditEntries(row.old_values)) {
    before.set(key, formatAuditValue(value, key))
    if (!keys.includes(key)) keys.push(key)
  }
  for (const [key, value] of auditEntries(row.new_values)) {
    after.set(key, formatAuditValue(value, key))
    if (!keys.includes(key)) keys.push(key)
  }
  return keys.map((key) => {
    const beforeText = before.get(key) ?? null
    const afterText = after.get(key) ?? null
    return {
      key,
      label: auditKeyLabel(key),
      before: beforeText,
      after: afterText,
      changed: beforeText !== null && afterText !== null && beforeText !== afterText,
    }
  })
}

export function WasteAuditLogsPage() {
  const { activeOutletId } = useAuth()
  const [outletId, setOutletId] = useState<number | ''>(() => activeOutletId ?? '')
  const [entityType, setEntityType] = useState('')
  const [action, setAction] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [searchInput, setSearchInput] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<SortDirection | ''>('')
  const [expanded, setExpanded] = useState<Set<number>>(() => new Set())

  useEffect(() => {
    setOutletId(activeOutletId ?? '')
    setPage(1)
  }, [activeOutletId])

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setSearch(searchInput.trim())
      setPage(1)
    }, 300)
    return () => window.clearTimeout(timer)
  }, [searchInput])

  const optionsQuery = useQuery({ queryKey: ['waste-options'], queryFn: wasteApi.options })

  const filter = {
    outlet_id: outletId,
    entity_type: entityType,
    action,
    date_from: dateFrom,
    date_to: dateTo,
    search,
    page,
    limit: PAGE_SIZE,
    sort_by: sortBy,
    sort_dir: sortDir,
  }

  const auditQuery = useQuery({
    queryKey: ['waste-audit-logs', filter],
    queryFn: () => wasteApi.listAuditLogs(filter),
  })

  const rows = auditQuery.data?.items ?? []
  const total = auditQuery.data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  const stats = useMemo(() => {
    const actors = new Set(rows.map((row) => row.actor_name || 'Sistem')).size
    const withBatch = rows.filter((row) => (row.batch_number ?? '').trim() !== '').length
    const withReason = rows.filter((row) => (row.reason ?? '').trim() !== '').length
    return { actors, withBatch, withReason }
  }, [rows])

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setOutletId(activeOutletId ?? '')
    setEntityType('')
    setAction('')
    setDateFrom('')
    setDateTo('')
    setSearchInput('')
    setSearch('')
    setSortBy('')
    setSortDir('')
    setPage(1)
  }

  const toggle = (id: number) => {
    setExpanded((prev) => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  }

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Limbah Medis & Pemusnahan"
        title="Jejak Audit Limbah Medis"
        description="Riwayat pemusnahan stok, timbulan TPS, manifest B3, dan rekonsiliasi vial dalam format manusiawi: nomor dokumen, batch, serta perbandingan sebelum dan sesudah tanpa ID mentah."
      />

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard
          label="Total Catatan Audit"
          value={formatNumber(total)}
          subtext={outletId === '' ? 'Seluruh cabang' : 'Sesuai cabang & filter aktif'}
          tone="primary"
        />
        <StatCard
          label="Aktor Halaman Ini"
          value={String(stats.actors)}
          subtext={`Dari ${rows.length} aktivitas ditampilkan`}
          tone="info"
        />
        <StatCard
          label="Aktivitas Berbasis Batch"
          value={String(stats.withBatch)}
          subtext="Pemusnahan / timbulan per batch"
          tone={stats.withBatch > 0 ? 'warning' : 'neutral'}
        />
        <StatCard
          label="Aktivitas Bercatatan"
          value={String(stats.withReason)}
          subtext="Alasan atau catatan tersimpan"
          tone={stats.withReason > 0 ? 'success' : 'neutral'}
        />
      </div>

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <Field label="Cabang">
              <SelectInput
                aria-label="Filter cabang audit limbah"
                value={outletId}
                onChange={(event) => {
                  setOutletId(event.target.value === '' ? '' : Number(event.target.value))
                  setPage(1)
                }}
              >
                <option value="">Semua cabang</option>
                {(optionsQuery.data?.outlets ?? []).map((outlet) => (
                  <option key={outlet.id} value={outlet.id}>
                    {outlet.name}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Dokumen">
              <SelectInput
                aria-label="Filter jenis dokumen audit limbah"
                value={entityType}
                onChange={(event) => {
                  setEntityType(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua dokumen</option>
                {Object.entries(ENTITY_TYPE_LABELS).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Jenis Aksi">
              <SelectInput
                aria-label="Filter aksi audit limbah"
                value={action}
                onChange={(event) => {
                  setAction(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua aksi</option>
                {Object.entries(WASTE_ACTION_LABELS).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Dari Tanggal">
              <TextInput
                type="date"
                aria-label="Filter audit limbah dari tanggal"
                value={dateFrom}
                onChange={(event) => {
                  setDateFrom(event.target.value)
                  setPage(1)
                }}
              />
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Sampai Tanggal">
              <TextInput
                type="date"
                aria-label="Filter audit limbah sampai tanggal"
                value={dateTo}
                onChange={(event) => {
                  setDateTo(event.target.value)
                  setPage(1)
                }}
              />
            </Field>
          </div>
          <div className="lg:col-span-9">
            <Field label="Cari">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                <TextInput
                  value={searchInput}
                  onChange={(event) => setSearchInput(event.target.value)}
                  placeholder="Nomor dokumen, batch, item, atau nama aktor..."
                  className="pl-10"
                  aria-label="Cari audit limbah"
                />
              </div>
            </Field>
          </div>
          <div className="flex justify-end lg:col-span-3">
            <ButtonReset onReset={resetFilter} />
          </div>
        </div>
      </div>

      {auditQuery.isError && <Alert tone="error">{extractErrorMessage(auditQuery.error, 'Gagal memuat audit limbah')}</Alert>}

      {auditQuery.isLoading ? (
        <LoadingBlock label="Memuat audit limbah..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={History}
          title="Belum ada jejak audit"
          description="Aktivitas pemusnahan, timbulan TPS, manifest, dan rekonsiliasi vial akan tercatat otomatis di sini."
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[980px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="px-3 py-3"> </th>
                  <SortableHeader column="created_at" label="Waktu" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="entity_type" label="Dokumen" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="action" label="Aksi" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="actor_name" label="Aktor" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3">Nomor Dokumen</th>
                  <th className="px-3 py-3">Batch & Item</th>
                  <th className="px-3 py-3">Cabang</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => {
                  const open = expanded.has(row.id)
                  const diff = open ? buildDiff(row) : []
                  return (
                    <Fragment key={row.id}>
                      <tr className="border-b border-[var(--border-card)] align-top hover:bg-[var(--bg-muted)]/30">
                        <td className="px-3 py-3">
                          <button
                            type="button"
                            onClick={() => toggle(row.id)}
                            aria-label={open ? 'Tutup perbandingan audit' : 'Buka perbandingan audit'}
                            aria-expanded={open}
                            className="rounded-lg p-1 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"
                          >
                            {open ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />}
                          </button>
                        </td>
                        <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{formatDateTimeID(row.created_at)}</td>
                        <td className="px-3 py-3">
                          <Badge tone={entityTone(row.entity_type)}>{row.entity_type_label}</Badge>
                        </td>
                        <td className="px-3 py-3">
                          <Badge tone={actionTone(row.action)}>{row.action_label}</Badge>
                        </td>
                        <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.actor_name || 'Sistem'}</td>
                        <td className="px-3 py-3 font-mono text-[11px] font-semibold text-[var(--text-primary)]">
                          {row.document_number || '-'}
                        </td>
                        <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">
                          {row.batch_number && <span className="block font-mono text-[11px] text-[var(--text-primary)]">{row.batch_number}</span>}
                          {row.item_name && (
                            <span className="mt-0.5 block">
                              {row.item_name}
                              {row.item_code ? ` (${row.item_code})` : ''}
                            </span>
                          )}
                          {!row.batch_number && !row.item_name && '-'}
                        </td>
                        <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{row.outlet_name || '-'}</td>
                      </tr>
                      {open && (
                        <tr className="border-b border-[var(--border-card)] bg-[var(--bg-app-alt)]/60">
                          <td colSpan={8} className="px-4 py-3">
                            {row.reason && (
                              <div className="mb-3 rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-3 py-2 text-xs text-[var(--text-primary)]">
                                <span className="font-semibold">Alasan / catatan: </span>
                                {row.reason}
                              </div>
                            )}
                            {diff.length === 0 ? (
                              <p className="text-xs text-[var(--text-secondary)]">Tidak ada atribut perubahan yang dapat dibandingkan.</p>
                            ) : (
                              <table className="w-full text-left text-xs">
                                <thead className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                                  <tr>
                                    <th className="w-1/4 px-2 py-2">Atribut</th>
                                    <th className="w-3/8 px-2 py-2">Sebelum</th>
                                    <th className="w-3/8 px-2 py-2">Sesudah</th>
                                  </tr>
                                </thead>
                                <tbody>
                                  {diff.map((item) => (
                                    <tr key={item.key} className="border-t border-[var(--border-card)]">
                                      <td className="px-2 py-2 text-[var(--text-secondary)]">{item.label}</td>
                                      <td className={`px-2 py-2 ${item.changed ? 'text-rose-600 dark:text-rose-400' : 'text-[var(--text-primary)]'}`}>
                                        {item.before ?? '—'}
                                      </td>
                                      <td className={`px-2 py-2 font-semibold ${item.changed ? 'text-emerald-600 dark:text-emerald-400' : 'text-[var(--text-primary)]'}`}>
                                        {item.after ?? '—'}
                                      </td>
                                    </tr>
                                  ))}
                                </tbody>
                              </table>
                            )}
                            <p className="mt-2 text-[10px] text-[var(--text-secondary)]">
                              <FileText className="mr-1 inline h-3 w-3" />
                              {row.entity_type_label} · {formatDate(row.created_at)} · {row.actor_name || 'Sistem'}
                            </p>
                          </td>
                        </tr>
                      )}
                    </Fragment>
                  )
                })}
              </tbody>
            </table>
          </div>
          <Pagination page={page} totalPages={totalPages} totalItems={total} onChange={setPage} />
        </div>
      )}
    </div>
  )
}

function ButtonReset({ onReset }: { onReset: () => void }) {
  return (
    <button
      type="button"
      onClick={onReset}
      className="inline-flex items-center justify-center rounded-xl px-3.5 py-2 text-xs font-semibold text-[var(--text-secondary)] transition hover:bg-[var(--bg-muted)]"
    >
      Reset Filter
    </button>
  )
}
