import { useQuery } from '@tanstack/react-query'
import { ArrowRight, ChevronDown, ChevronRight, RotateCcw, ScrollText, Search } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { extractErrorMessage } from '../../api/client'
import { useAuth } from '../../contexts/auth-context'
import {
  Alert,
  Badge,
  Button,
  EmptyState,
  Field,
  LoadingBlock,
  PageHeader,
  SelectInput,
  StatCard,
  TextInput,
  type BadgeTone,
} from '../catalog/ui'
import { deliveryApi } from './api'
import {
  DELIVERY_ACTION_LABELS,
  DELIVERY_ENTITY_LABELS,
  auditEntries,
  fieldLabel,
  formatAuditValue,
  formatDateTimeID,
  labelOf,
} from './format'
import type { DeliveryAuditFilter, DeliveryAuditRow } from './types'

const PAGE_SIZE = 20
const ACTION_OPTIONS = ['CREATED', 'UPDATED', 'MANIFESTED', 'DISPATCHED', 'DELIVERED', 'CANCELLED', 'FREIGHT_ADDED', 'ALLOCATED']
const ENTITY_OPTIONS = ['SHIPMENT', 'FREIGHT_COST', 'COST_ALLOCATION', 'PROOF_OF_DELIVERY']

function actionTone(action: string): BadgeTone {
  switch (action) {
    case 'CREATED':
    case 'DELIVERED':
    case 'ALLOCATED':
      return 'success'
    case 'CANCELLED':
      return 'danger'
    case 'MANIFESTED':
    case 'DISPATCHED':
    case 'FREIGHT_ADDED':
      return 'warning'
    default:
      return 'info'
  }
}

interface DiffRow {
  key: string
  label: string
  before: string
  after: string
  changed: boolean
}

function buildDiffs(row: DeliveryAuditRow): DiffRow[] {
  const before = new Map(auditEntries(row.old_values))
  const after = new Map(auditEntries(row.new_values))
  const keys: string[] = []
  before.forEach((_value, key) => keys.push(key))
  after.forEach((_value, key) => {
    if (!keys.includes(key)) keys.push(key)
  })
  return keys.map((key) => {
    const beforeValue = before.get(key)
    const afterValue = after.get(key)
    return {
      key,
      label: fieldLabel(key),
      before: formatAuditValue(beforeValue, key),
      after: formatAuditValue(afterValue, key),
      changed: String(beforeValue ?? '') !== String(afterValue ?? ''),
    }
  })
}

export function DeliveryAuditLogsPage() {
  const { activeOutletId } = useAuth()
  const [entityType, setEntityType] = useState('')
  const [action, setAction] = useState('')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [searchInput, setSearchInput] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [expanded, setExpanded] = useState<Record<number, boolean>>({})

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setSearch(searchInput.trim())
      setPage(1)
    }, 300)
    return () => window.clearTimeout(timer)
  }, [searchInput])

  const filter: DeliveryAuditFilter = {
    search,
    outlet_id: activeOutletId ?? '',
    entity_type: entityType,
    action,
    date_from: dateFrom,
    date_to: dateTo,
    page,
    limit: PAGE_SIZE,
  }

  const query = useQuery({ queryKey: ['delivery-audit', filter], queryFn: () => deliveryApi.listAuditLogs(filter) })
  const rows = query.data?.items ?? []
  const total = query.data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))
  const currentPage = Math.min(page, totalPages)

  const summary = useMemo(() => {
    const counts = { created: 0, delivered: 0, cancelled: 0, cost: 0 }
    for (const row of rows) {
      if (row.action === 'CREATED') counts.created += 1
      if (row.action === 'DELIVERED') counts.delivered += 1
      if (row.action === 'CANCELLED') counts.cancelled += 1
      if (row.action === 'FREIGHT_ADDED' || row.action === 'ALLOCATED') counts.cost += 1
    }
    return counts
  }, [rows])

  const resetFilter = () => {
    setEntityType('')
    setAction('')
    setDateFrom('')
    setDateTo('')
    setSearchInput('')
    setSearch('')
    setPage(1)
  }

  const toggleAll = () => {
    const next: Record<number, boolean> = {}
    const shouldExpand = Object.keys(expanded).length < rows.length
    if (shouldExpand) rows.forEach((row) => (next[row.id] = true))
    setExpanded(next)
  }

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Logistik"
        title="Jejak Audit Pengiriman"
        description="Riwayat lengkap perubahan surat jalan, biaya pengiriman, alokasi landed cost, dan bukti terima dalam bahasa yang mudah dipahami."
        actions={
          <Button variant="secondary" onClick={toggleAll}>
            {Object.keys(expanded).length < rows.length ? 'Buka Semua Detail' : 'Tutup Semua Detail'}
          </Button>
        }
      />

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard label="Surat Jalan Dibuat" value={String(summary.created)} subtext="Pada halaman ini" tone="info" />
        <StatCard label="Pengiriman Diterima" value={String(summary.delivered)} subtext="Dengan bukti terima" tone="success" />
        <StatCard label="Aktivitas Biaya" value={String(summary.cost)} subtext="Tambah biaya & alokasi" tone="warning" />
        <StatCard label="Pembatalan" value={String(summary.cancelled)} subtext="Surat jalan dibatalkan" tone="danger" />
      </div>

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <Field label="Entitas">
              <SelectInput
                aria-label="Filter entitas audit pengiriman"
                value={entityType}
                onChange={(event) => {
                  setEntityType(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua entitas</option>
                {ENTITY_OPTIONS.map((value) => (
                  <option key={value} value={value}>{labelOf(DELIVERY_ENTITY_LABELS, value)}</option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-3">
            <Field label="Aksi">
              <SelectInput
                aria-label="Filter aksi audit pengiriman"
                value={action}
                onChange={(event) => {
                  setAction(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua aksi</option>
                {ACTION_OPTIONS.map((value) => (
                  <option key={value} value={value}>{labelOf(DELIVERY_ACTION_LABELS, value)}</option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Dari Tanggal">
              <TextInput type="date" value={dateFrom} onChange={(event) => { setDateFrom(event.target.value); setPage(1) }} />
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Sampai Tanggal">
              <TextInput type="date" value={dateTo} onChange={(event) => { setDateTo(event.target.value); setPage(1) }} />
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Field label="Cari">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                <TextInput
                  value={searchInput}
                  onChange={(event) => setSearchInput(event.target.value)}
                  placeholder="Nomor dokumen / aktor..."
                  className="pl-10"
                  aria-label="Cari audit pengiriman"
                />
              </div>
            </Field>
          </div>
          <div className="flex justify-end md:col-span-2 lg:col-span-12">
            <Button variant="ghost" onClick={resetFilter}>
              <RotateCcw className="h-4 w-4" />
              Reset Filter
            </Button>
          </div>
        </div>
      </div>

      {query.isError && <Alert tone="error">{extractErrorMessage(query.error, 'Gagal memuat audit pengiriman')}</Alert>}

      {query.isLoading ? (
        <LoadingBlock label="Memuat jejak audit pengiriman..." />
      ) : rows.length === 0 ? (
        <EmptyState icon={ScrollText} title="Belum ada jejak audit" description="Aktivitas surat jalan, biaya, dan bukti terima akan tampil di sini." />
      ) : (
        <div className="space-y-3">
          {rows.map((row) => {
            const diffs = buildDiffs(row)
            const open = Boolean(expanded[row.id])
            return (
              <div key={row.id} className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
                <button
                  type="button"
                  onClick={() => setExpanded((current) => ({ ...current, [row.id]: !current[row.id] }))}
                  className="flex w-full flex-wrap items-center gap-3 px-4 py-3 text-left transition hover:bg-[var(--bg-muted)]/30"
                  aria-expanded={open}
                >
                  <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-[var(--primary-soft-bg)] text-[var(--primary)]">
                    {open ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />}
                  </span>
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge tone={actionTone(row.action)}>{labelOf(DELIVERY_ACTION_LABELS, row.action)}</Badge>
                      <span className="text-xs font-semibold text-[var(--text-primary)]">
                        {labelOf(DELIVERY_ENTITY_LABELS, row.entity_type)}
                      </span>
                      {row.document_number && (
                        <span className="font-mono text-[11px] text-[var(--text-secondary)]">{row.document_number}</span>
                      )}
                    </div>
                    <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
                      {row.actor_name ?? 'Sistem'} · {formatDateTimeID(row.created_at)}
                      {row.outlet_name ? ` · ${row.outlet_name}` : ''}
                    </p>
                    {row.reason && <p className="mt-1 text-[11px] text-[var(--text-secondary)]">Catatan: {row.reason}</p>}
                  </div>
                  <span className="text-[11px] text-[var(--text-secondary)]">{diffs.length} perubahan</span>
                </button>
                {open && (
                  <div className="border-t border-[var(--border-card)] px-4 py-3">
                    {diffs.length === 0 ? (
                      <p className="text-xs text-[var(--text-secondary)]">Tidak ada rincian perubahan atribut.</p>
                    ) : (
                      <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
                        <table className="w-full min-w-[520px] text-left text-xs">
                          <thead className="bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                            <tr>
                              <th className="px-3 py-2">Atribut</th>
                              <th className="px-3 py-2">Sebelum</th>
                              <th className="px-3 py-2">Sesudah</th>
                            </tr>
                          </thead>
                          <tbody>
                            {diffs.map((diff) => (
                              <tr key={diff.key} className="border-t border-[var(--border-card)]">
                                <td className="px-3 py-2 font-semibold text-[var(--text-primary)]">{diff.label}</td>
                                <td className="px-3 py-2 text-[var(--text-secondary)]">{diff.before}</td>
                                <td className="px-3 py-2 text-[var(--text-secondary)]">
                                  {diff.changed && <ArrowRight className="mr-1 inline h-3 w-3 text-[var(--primary)]" />}
                                  {diff.after}
                                </td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </div>
                    )}
                  </div>
                )}
              </div>
            )
          })}
        </div>
      )}

      {total > 0 && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-4 py-3 text-xs text-[var(--text-secondary)]">
          <span>Menampilkan halaman <strong className="text-[var(--text-primary)]">{currentPage}</strong> dari <strong className="text-[var(--text-primary)]">{totalPages}</strong> · {total} aktivitas</span>
          <div className="flex gap-2">
            <Button variant="secondary" disabled={currentPage <= 1} onClick={() => setPage(currentPage - 1)}>Sebelumnya</Button>
            <Button variant="secondary" disabled={currentPage >= totalPages} onClick={() => setPage(currentPage + 1)}>Berikutnya</Button>
          </div>
        </div>
      )}
    </div>
  )
}
