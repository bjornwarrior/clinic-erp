import { useQuery } from '@tanstack/react-query'
import { ChevronDown, ChevronRight, Search, ScrollText } from 'lucide-react'
import { useState } from 'react'
import { extractErrorMessage } from '../../api/client'
import { useAuth } from '../../contexts/auth-context'
import { formatDateTime, formatNumber } from '../catalog/format'
import {
  Alert,
  Badge,
  Button,
  EmptyState,
  Field,
  LoadingBlock,
  PageHeader,
  SelectInput,
  TextInput,
  type BadgeTone,
} from '../catalog/ui'
import { inventoryApi } from './api'
import { auditEntries, auditKeyLabel, formatAuditValue } from './format'
import type { AuditFilter, InventoryAuditRow } from './types'

const PAGE_SIZE = 20

const ENTITY_LABEL: Record<string, string> = {
  ITEM_BATCH: 'Batch Persediaan',
  STOCK_MOVEMENT: 'Mutasi Stok',
  PRODUCT_RECIPE: 'Formula Racikan',
  PRODUCT_STOCK: 'Saldo Stok',
  ITEM_UOM: 'Konversi Satuan',
}

const ACTION_LABEL: Record<string, string> = {
  CREATED: 'Dibuat',
  UPDATED: 'Diperbarui',
  DEACTIVATED: 'Dinonaktifkan',
  ACTIVATED: 'Diaktifkan',
  POSTED: 'Dicatat',
  QUARANTINED: 'Dikarantina',
  DELETED: 'Dihapus',
}

function actionTone(action: string): BadgeTone {
  switch (action) {
    case 'CREATED':
    case 'ACTIVATED':
    case 'POSTED':
      return 'success'
    case 'DEACTIVATED':
    case 'DELETED':
    case 'QUARANTINED':
      return 'danger'
    default:
      return 'info'
  }
}

export function InventoryAuditLogsPage() {
  const { activeOutletId } = useAuth()
  const [outletId, setOutletId] = useState<number | ''>(activeOutletId ?? '')
  const [entityType, setEntityType] = useState('')
  const [action, setAction] = useState('')
  const [startDate, setStartDate] = useState('')
  const [endDate, setEndDate] = useState('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [expanded, setExpanded] = useState<Set<number>>(() => new Set())

  const optionsQuery = useQuery({ queryKey: ['inventory-options'], queryFn: inventoryApi.options })
  const filter: AuditFilter = {
    outlet_id: outletId,
    entity_type: entityType,
    action,
    start_date: startDate,
    end_date: endDate,
    search,
    page,
    limit: PAGE_SIZE,
  }
  const auditQuery = useQuery({
    queryKey: ['inventory-audit', filter],
    queryFn: () => inventoryApi.listAuditLogs(filter),
  })

  const rows = auditQuery.data?.data ?? []
  const meta = auditQuery.data?.meta
  const totalPages = meta?.total_pages ?? 1
  const currentPage = Math.min(page, Math.max(1, totalPages))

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
        eyebrow="Inventory"
        title="Audit Inventory"
        description="Jejak audit persediaan dalam Bahasa Indonesia: batch, mutasi stok, dan formula racikan. Nilai sensitif disajikan sebagai perbandingan Sebelum → Sesudah."
      />

      <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-3">
            <Field label="Cabang">
              <SelectInput
                aria-label="Filter cabang"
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
          <div className="lg:col-span-3">
            <Field label="Entitas">
              <SelectInput
                aria-label="Filter entitas"
                value={entityType}
                onChange={(event) => {
                  setEntityType(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua entitas</option>
                {Object.entries(ENTITY_LABEL).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-3">
            <Field label="Aksi">
              <SelectInput
                aria-label="Filter aksi"
                value={action}
                onChange={(event) => {
                  setAction(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua aksi</option>
                {Object.entries(ACTION_LABEL).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-3">
            <Field label="Cari">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                <TextInput
                  value={search}
                  onChange={(event) => {
                    setSearch(event.target.value)
                    setPage(1)
                  }}
                  placeholder="Cari alasan atau pelaku..."
                  className="pl-10"
                  aria-label="Cari audit"
                />
              </div>
            </Field>
          </div>
          <div className="lg:col-span-3">
            <Field label="Dari Tanggal">
              <TextInput
                type="date"
                aria-label="Tanggal awal"
                value={startDate}
                onChange={(event) => {
                  setStartDate(event.target.value)
                  setPage(1)
                }}
              />
            </Field>
          </div>
          <div className="lg:col-span-3">
            <Field label="Sampai Tanggal">
              <TextInput
                type="date"
                aria-label="Tanggal akhir"
                value={endDate}
                onChange={(event) => {
                  setEndDate(event.target.value)
                  setPage(1)
                }}
              />
            </Field>
          </div>
        </div>
      </div>

      {auditQuery.isError && <Alert tone="error">{extractErrorMessage(auditQuery.error, 'Gagal memuat audit inventory')}</Alert>}

      {auditQuery.isLoading ? (
        <LoadingBlock label="Memuat audit inventory..." />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={ScrollText}
          title="Belum ada catatan audit"
          description="Audit tercatat otomatis setiap saldo awal, mutasi stok, karantina batch, atau perubahan formula racikan."
        />
      ) : (
        <div className="space-y-3">
          {rows.map((entry) => (
            <AuditCard
              key={entry.id}
              entry={entry}
              isOpen={expanded.has(entry.id)}
              onToggle={() => toggle(entry.id)}
            />
          ))}
          <div className="flex flex-col items-center justify-between gap-2 rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-5 py-3 text-xs text-[var(--text-secondary)] sm:flex-row">
            <span>
              Menampilkan {rows.length} dari {formatNumber(meta?.total_items ?? rows.length)} catatan
            </span>
            <div className="flex items-center gap-2">
              <Button variant="ghost" onClick={() => setPage((p) => Math.max(1, p - 1))} disabled={currentPage <= 1}>
                Sebelumnya
              </Button>
              <span className="font-semibold text-[var(--text-primary)]">
                {currentPage} / {Math.max(1, totalPages)}
              </span>
              <Button
                variant="ghost"
                onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                disabled={currentPage >= totalPages}
              >
                Berikutnya
              </Button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}

function AuditCard({
  entry,
  isOpen,
  onToggle,
}: {
  entry: InventoryAuditRow
  isOpen: boolean
  onToggle: () => void
}) {
  const before = auditEntries(entry.old_values)
  const after = auditEntries(entry.new_values)
  const hasDetail = before.length > 0 || after.length > 0

  return (
    <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
      <button
        type="button"
        onClick={onToggle}
        className="flex w-full flex-col gap-2 px-5 py-4 text-left sm:flex-row sm:items-center sm:justify-between"
      >
        <div className="flex flex-wrap items-center gap-2">
          <span className="rounded-lg bg-[var(--primary-soft-bg)] px-2 py-0.5 text-[11px] font-bold uppercase tracking-wide text-[var(--primary-soft-text)]">
            {ENTITY_LABEL[entry.entity_type] ?? 'Persediaan'}
          </span>
          <Badge tone={actionTone(entry.action)}>{ACTION_LABEL[entry.action] ?? 'Perubahan'}</Badge>
          <span className="text-sm font-semibold text-[var(--text-primary)]">{entry.actor_name || 'Sistem'}</span>
          {entry.outlet_name && <Badge tone="neutral">{entry.outlet_name}</Badge>}
        </div>
        <div className="flex items-center gap-2 text-[11px] text-[var(--text-secondary)]">
          {formatDateTime(entry.created_at)}
          {hasDetail ? (
            isOpen ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />
          ) : null}
        </div>
      </button>
      {entry.reason && (
        <p className="border-t border-[var(--border-card)] px-5 py-2.5 text-[11px] text-[var(--text-secondary)]">
          <span className="font-semibold text-[var(--text-primary)]">Alasan:</span> {entry.reason}
        </p>
      )}
      {isOpen && hasDetail && (
        <div className="border-t border-[var(--border-card)] px-5 py-4">
          <div className="grid gap-4 lg:grid-cols-2">
            <ComparisonColumn title="Sebelum" entries={before} tone="danger" />
            <ComparisonColumn title="Sesudah" entries={after} tone="success" />
          </div>
        </div>
      )}
    </div>
  )
}

function ComparisonColumn({
  title,
  entries,
  tone,
}: {
  title: string
  entries: Array<[string, unknown]>
  tone: 'danger' | 'success'
}) {
  return (
    <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-3">
      <p className="mb-2 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">{title}</p>
      {entries.length === 0 ? (
        <p className="text-[11px] text-[var(--text-secondary)]">Tidak ada data.</p>
      ) : (
        <dl className="space-y-1.5">
          {entries.map(([key, value]) => (
            <div key={key} className="flex flex-wrap items-start justify-between gap-2 text-[11px]">
              <dt className="font-semibold text-[var(--text-secondary)]">{auditKeyLabel(key)}</dt>
              <dd
                className={
                  'max-w-[65%] break-words rounded-md px-2 py-0.5 text-right font-medium ' +
                  (tone === 'danger' ? 'bg-rose-500/10 text-rose-600 dark:text-rose-400' : 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400')
                }
              >
                {formatAuditValue(value)}
              </dd>
            </div>
          ))}
        </dl>
      )}
    </div>
  )
}
