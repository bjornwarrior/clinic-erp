import { useQuery } from '@tanstack/react-query'
import {
  ArrowRight,
  ChevronDown,
  ChevronRight,
  ChevronsDownUp,
  ChevronsUpDown,
  FileText,
  Package,
  RotateCcw,
  ScrollText,
  Search,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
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
  StatCard,
  TextInput,
  type BadgeTone,
} from '../catalog/ui'
import { inventoryApi } from './api'
import { auditEntries, auditKeyLabel, formatAuditValue } from './format'
import type { AuditFilter, InventoryAuditRow } from './types'

const PAGE_SIZE = 20

const ENTITY_LABEL: Record<string, string> = {
  PRODUCT_STOCK: 'Saldo Stok',
  ITEM_BATCH: 'Batch Persediaan',
  STOCK_MOVEMENT: 'Mutasi Stok',
  STOCK_RESERVATION: 'Reservasi / Kunci Stok',
  STOCK_TRANSFER: 'Transfer Antar-Cabang',
  STOCK_COUNT: 'Stock Opname',
  STOCK_ADJUSTMENT: 'Berita Acara Penyesuaian',
  COST_ADJUSTMENT: 'Penyesuaian Biaya (Landed Cost)',
  ITEM_SERIAL_NUMBER: 'Nomor Seri & Garansi',
  ITEM_SERIAL: 'Nomor Seri & Garansi',
  PRODUCT_RECIPE: 'Formula Racikan',
  ITEM_UOM: 'Konversi Satuan',
}

const ACTION_LABEL: Record<string, string> = {
  CREATED: 'Dibuat',
  UPDATED: 'Diperbarui',
  POSTED: 'Diposting',
  APPROVED: 'Disetujui',
  SHIPPED: 'Dikirim (In-Transit)',
  RECEIVED: 'Diterima',
  RECONCILED: 'Direkonsiliasi',
  RESERVED: 'Dikunci',
  RELEASED: 'Dilepas',
  EXPIRED: 'Kedaluwarsa',
  ACTIVATED: 'Diaktifkan',
  QUARANTINED: 'Dikarantina',
  DEACTIVATED: 'Dinonaktifkan',
  REJECTED: 'Ditolak',
  CANCELLED: 'Dibatalkan',
  DELETED: 'Dihapus',
}

function humanizeCode(raw?: string | null): string {
  if (!raw) return 'Perubahan'
  return raw
    .trim()
    .replace(/_/g, ' ')
    .toLowerCase()
    .replace(/\b\w/g, (char) => char.toUpperCase())
}

function actionTone(action: string): BadgeTone {
  switch (action) {
    case 'CREATED':
    case 'ACTIVATED':
    case 'POSTED':
    case 'APPROVED':
    case 'RECEIVED':
    case 'RECONCILED':
      return 'success'
    case 'DEACTIVATED':
    case 'DELETED':
    case 'QUARANTINED':
    case 'REJECTED':
    case 'CANCELLED':
      return 'danger'
    case 'RESERVED':
    case 'EXPIRED':
    case 'SHIPPED':
      return 'warning'
    default:
      return 'info'
  }
}

interface FieldDiffRow {
  key: string
  label: string
  beforeText: string | null
  afterText: string | null
  changed: boolean
}

function readStringField(record: Record<string, unknown> | null | undefined, keys: string[]): string | null {
  if (!record) return null
  for (const key of keys) {
    const val = record[key]
    if (typeof val === 'string' && val.trim() !== '') {
      return val.trim()
    }
    if (typeof val === 'number' && Number.isFinite(val)) {
      return String(val)
    }
  }
  return null
}

function extractAuditSubject(entry: InventoryAuditRow): {
  title: string
  subtitle: string | null
  documentNumber: string | null
  batchNumber: string | null
} {
  const merged: Record<string, unknown> = {
    ...(entry.old_values ?? {}),
    ...(entry.new_values ?? {}),
  }

  const documentNumber =
    entry.document_number ??
    readStringField(merged, [
      'document_number',
      'transfer_number',
      'count_number',
      'adjustment_number',
      'movement_number',
      'reference_number',
      'serial_number',
    ])
  const batchNumber = entry.batch_number ?? readStringField(merged, ['batch_number'])
  const itemName = entry.item_name ?? readStringField(merged, ['item_name', 'product_name', 'ingredient_name'])
  const itemCode =
    entry.item_code ?? readStringField(merged, ['item_code', 'sku', 'product_code', 'ingredient_code'])
  const sourceOutlet = readStringField(merged, ['source_outlet_name'])
  const targetOutlet = readStringField(merged, ['target_outlet_name'])
  const fromUnit = readStringField(merged, ['from_unit_name', 'from_unit_code'])
  const toUnit = readStringField(merged, ['to_unit_name', 'to_unit_code'])
  const factor = readStringField(merged, ['conversion_factor'])

  let title: string
  if (itemName) {
    title = itemCode ? `${itemName} (${itemCode})` : itemName
  } else if (itemCode) {
    title = itemCode
  } else {
    title = `${ENTITY_LABEL[entry.entity_type] ?? humanizeCode(entry.entity_type)} #${formatNumber(entry.id)}`
  }

  const subParts: string[] = []
  if (sourceOutlet && targetOutlet) {
    subParts.push(`${sourceOutlet} → ${targetOutlet}`)
  }
  if (fromUnit && toUnit) {
    subParts.push(factor ? `1 ${fromUnit} = ${factor} ${toUnit}` : `${fromUnit} → ${toUnit}`)
  }

  return {
    title,
    subtitle: subParts.length > 0 ? subParts.join(' · ') : null,
    documentNumber,
    batchNumber,
  }
}

function buildFieldDiffs(
  oldValues?: Record<string, unknown> | null,
  newValues?: Record<string, unknown> | null,
): FieldDiffRow[] {
  const beforeEntries = auditEntries(oldValues)
  const afterEntries = auditEntries(newValues)

  const beforeMap = new Map<string, string>()
  const afterMap = new Map<string, string>()
  const orderedKeys: string[] = []

  for (const [key, val] of beforeEntries) {
    beforeMap.set(key, formatAuditValue(val))
    if (!orderedKeys.includes(key)) orderedKeys.push(key)
  }
  for (const [key, val] of afterEntries) {
    afterMap.set(key, formatAuditValue(val))
    if (!orderedKeys.includes(key)) orderedKeys.push(key)
  }

  return orderedKeys.map((key) => {
    const beforeText = beforeMap.get(key) ?? null
    const afterText = afterMap.get(key) ?? null
    const changed = beforeText !== null && afterText !== null && beforeText !== afterText
    return {
      key,
      label: auditKeyLabel(key),
      beforeText,
      afterText,
      changed,
    }
  })
}

export function InventoryAuditLogsPage() {
  const { activeOutletId } = useAuth()
  const [outletId, setOutletId] = useState<number | ''>(() => activeOutletId ?? '')
  const [entityType, setEntityType] = useState('')
  const [action, setAction] = useState('')
  const [startDate, setStartDate] = useState('')
  const [endDate, setEndDate] = useState('')
  const [searchInput, setSearchInput] = useState('')
  const [debouncedSearch, setDebouncedSearch] = useState('')
  const [page, setPage] = useState(1)
  const [expanded, setExpanded] = useState<Set<number>>(() => new Set())

  useEffect(() => {
    setOutletId(activeOutletId ?? '')
    setPage(1)
  }, [activeOutletId])

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setDebouncedSearch(searchInput.trim())
      setPage(1)
    }, 300)
    return () => window.clearTimeout(timer)
  }, [searchInput])

  const optionsQuery = useQuery({ queryKey: ['inventory-options'], queryFn: inventoryApi.options })
  const filter: AuditFilter = {
    outlet_id: outletId,
    entity_type: entityType,
    action,
    start_date: startDate,
    end_date: endDate,
    search: debouncedSearch,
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

  const activeFilterCount = useMemo(() => {
    let count = 0
    if (outletId !== (activeOutletId ?? '')) count += 1
    if (entityType !== '') count += 1
    if (action !== '') count += 1
    if (startDate !== '') count += 1
    if (endDate !== '') count += 1
    if (debouncedSearch !== '') count += 1
    return count
  }, [outletId, activeOutletId, entityType, action, startDate, endDate, debouncedSearch])

  const pageStats = useMemo(() => {
    const uniqueActors = new Set(rows.map((r) => r.actor_name || 'Sistem')).size
    const criticalCount = rows.filter((r) =>
      ['QUARANTINED', 'REJECTED', 'CANCELLED', 'DELETED', 'DEACTIVATED'].includes(r.action),
    ).length
    return { uniqueActors, criticalCount }
  }, [rows])

  const allExpanded = rows.length > 0 && rows.every((row) => expanded.has(row.id))

  const toggle = (id: number) => {
    setExpanded((prev) => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  }

  const toggleExpandAll = () => {
    if (allExpanded) {
      setExpanded(new Set())
    } else {
      setExpanded(new Set(rows.map((row) => row.id)))
    }
  }

  const resetFilters = () => {
    setOutletId(activeOutletId ?? '')
    setEntityType('')
    setAction('')
    setStartDate('')
    setEndDate('')
    setSearchInput('')
    setDebouncedSearch('')
    setPage(1)
  }

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Inventory"
        title="Audit Inventory"
        description="Jejak audit lengkap persediaan lintas modul (saldo, batch, transfer, opname, reservasi, valuasi, dan racikan) dengan perbandingan Sebelum → Sesudah."
      />

      <div className="grid gap-3 sm:grid-cols-3">
        <StatCard
          label="Total Catatan Audit"
          value={formatNumber(meta?.total_items ?? rows.length)}
          subtext={outletId === '' ? 'Seluruh cabang' : 'Sesuai cabang & filter aktif'}
          tone="primary"
        />
        <StatCard
          label="Aktor pada Halaman Ini"
          value={formatNumber(pageStats.uniqueActors)}
          subtext={`Dari ${formatNumber(rows.length)} aktivitas ditampilkan`}
          tone="info"
        />
        <StatCard
          label="Aksi Pembatalan / Karantina"
          value={formatNumber(pageStats.criticalCount)}
          subtext="Karantina, tolak, batal, atau hapus"
          tone={pageStats.criticalCount > 0 ? 'warning' : 'success'}
        />
      </div>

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
            <Field label="Modul / Entitas">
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
            <Field label="Jenis Aksi">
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
                  value={searchInput}
                  onChange={(event) => setSearchInput(event.target.value)}
                  placeholder="Nomor dokumen, batch, item, pelaku, atau alasan..."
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
          <div className="flex flex-wrap items-center justify-end gap-2 lg:col-span-6">
            {rows.length > 0 && (
              <Button variant="ghost" onClick={toggleExpandAll}>
                {allExpanded ? (
                  <>
                    <ChevronsDownUp className="h-3.5 w-3.5" />
                    Tutup Semua Detail
                  </>
                ) : (
                  <>
                    <ChevronsUpDown className="h-3.5 w-3.5" />
                    Buka Semua Detail
                  </>
                )}
              </Button>
            )}
            <Button variant="ghost" onClick={resetFilters} disabled={activeFilterCount === 0}>
              <RotateCcw className="h-3.5 w-3.5" />
              Reset Filter{activeFilterCount > 0 ? ` (${activeFilterCount})` : ''}
            </Button>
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
          description="Audit tercatat otomatis setiap saldo awal, mutasi stok, transfer, opname, reservasi, penyesuaian biaya, maupun perubahan formula."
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
  const subject = useMemo(() => extractAuditSubject(entry), [entry])
  const diffs = useMemo(() => buildFieldDiffs(entry.old_values, entry.new_values), [entry.old_values, entry.new_values])
  const previewDiffs = useMemo(() => {
    const changed = diffs.filter((d) => d.changed)
    return (changed.length > 0 ? changed : diffs).slice(0, 3)
  }, [diffs])

  const hasDetail = diffs.length > 0

  return (
    <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs transition-colors hover:border-[var(--primary)]/40">
      <button
        type="button"
        onClick={onToggle}
        className="flex w-full flex-col gap-3 px-5 py-4 text-left sm:flex-row sm:items-start sm:justify-between"
      >
        <div className="min-w-0 flex-1 space-y-1.5">
          <div className="flex flex-wrap items-center gap-2">
            <span className="rounded-lg bg-[var(--primary-soft-bg)] px-2 py-0.5 text-[11px] font-bold uppercase tracking-wide text-[var(--primary-soft-text)]">
              {ENTITY_LABEL[entry.entity_type] ?? humanizeCode(entry.entity_type)}
            </span>
            <Badge tone={actionTone(entry.action)}>{ACTION_LABEL[entry.action] ?? humanizeCode(entry.action)}</Badge>
            {entry.outlet_name && <Badge tone="neutral">{entry.outlet_name}</Badge>}
            {subject.documentNumber && (
              <span
                data-testid="audit-document-number"
                title={`Nomor dokumen ${subject.documentNumber}`}
                className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-2 py-0.5 font-mono text-[11px] font-semibold text-[var(--text-primary)]"
              >
                <FileText className="h-3 w-3 text-[var(--primary)]" />
                Dokumen: {subject.documentNumber}
              </span>
            )}
            {subject.batchNumber && (
              <span
                data-testid="audit-batch-number"
                title={`Nomor batch ${subject.batchNumber}`}
                className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-2 py-0.5 font-mono text-[11px] font-semibold text-[var(--text-primary)]"
              >
                <Package className="h-3 w-3 text-[var(--primary)]" />
                Batch: {subject.batchNumber}
              </span>
            )}
            <span className="text-xs text-[var(--text-secondary)]">
              oleh <strong className="font-semibold text-[var(--text-primary)]">{entry.actor_name || 'Sistem'}</strong>
            </span>
          </div>

          <div>
            <p className="text-sm font-semibold text-[var(--text-primary)]">{subject.title}</p>
            {subject.subtitle && <p className="text-xs text-[var(--text-secondary)]">{subject.subtitle}</p>}
          </div>

          {!isOpen && previewDiffs.length > 0 && (
            <div className="flex flex-wrap items-center gap-1.5 pt-0.5">
              {previewDiffs.map((item) => (
                <span
                  key={item.key}
                  className="inline-flex items-center gap-1 rounded-md border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-2 py-0.5 text-[11px] text-[var(--text-secondary)]"
                >
                  <span className="font-medium text-[var(--text-primary)]">{item.label}:</span>
                  {item.changed ? (
                    <>
                      <span className="line-through opacity-75">{item.beforeText}</span>
                      <ArrowRight className="h-3 w-3 text-[var(--primary)]" />
                      <span className="font-semibold text-emerald-600 dark:text-emerald-400">{item.afterText}</span>
                    </>
                  ) : (
                    <span className="font-medium text-[var(--text-primary)]">{item.afterText ?? item.beforeText}</span>
                  )}
                </span>
              ))}
              {diffs.length > previewDiffs.length && (
                <span className="text-[11px] font-medium text-[var(--primary)]">
                  +{formatNumber(diffs.length - previewDiffs.length)} atribut lainnya
                </span>
              )}
            </div>
          )}
        </div>

        <div className="flex shrink-0 items-center gap-2 text-[11px] text-[var(--text-secondary)] sm:pt-0.5">
          <span>{formatDateTime(entry.created_at)}</span>
          {hasDetail ? (
            <span className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-card)] px-2 py-1 text-[11px] font-medium text-[var(--text-primary)]">
              {isOpen ? (
                <>
                  Tutup
                  <ChevronDown className="h-3.5 w-3.5" />
                </>
              ) : (
                <>
                  Rincian
                  <ChevronRight className="h-3.5 w-3.5" />
                </>
              )}
            </span>
          ) : null}
        </div>
      </button>

      {entry.reason && (
        <p className="border-t border-[var(--border-card)] bg-[var(--bg-muted)]/30 px-5 py-2 text-xs text-[var(--text-secondary)]">
          <span className="font-semibold text-[var(--text-primary)]">Catatan / Alasan:</span> {entry.reason}
        </p>
      )}

      {isOpen && hasDetail && (
        <div className="border-t border-[var(--border-card)] bg-[var(--bg-app-alt)]/60 px-5 py-4">
          <div className="overflow-hidden rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)]">
            <table className="w-full text-left text-xs">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/50 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="w-1/3 px-3.5 py-2.5">Atribut</th>
                  <th className="w-1/3 px-3.5 py-2.5">Sebelum</th>
                  <th className="w-1/3 px-3.5 py-2.5">Sesudah</th>
                </tr>
              </thead>
              <tbody>
                {diffs.map((row) => (
                  <tr
                    key={row.key}
                    className={
                      'border-b border-[var(--border-card)] last:border-b-0 ' +
                      (row.changed ? 'bg-amber-500/5' : '')
                    }
                  >
                    <td className="px-3.5 py-2 font-semibold text-[var(--text-primary)]">{row.label}</td>
                    <td className="px-3.5 py-2">
                      {row.beforeText !== null ? (
                        <span
                          className={
                            'inline-block rounded-md px-2 py-0.5 font-medium ' +
                            (row.changed
                              ? 'bg-rose-500/10 text-rose-600 dark:text-rose-400'
                              : 'text-[var(--text-secondary)]')
                          }
                        >
                          {row.beforeText}
                        </span>
                      ) : (
                        <span className="text-[11px] italic text-[var(--text-secondary)]">Tidak ada sebelumnya</span>
                      )}
                    </td>
                    <td className="px-3.5 py-2">
                      {row.afterText !== null ? (
                        <span
                          className={
                            'inline-block rounded-md px-2 py-0.5 font-medium ' +
                            (row.changed || row.beforeText === null
                              ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
                              : 'text-[var(--text-primary)]')
                          }
                        >
                          {row.afterText}
                        </span>
                      ) : (
                        <span className="text-[11px] italic text-[var(--text-secondary)]">Dihapus / Kosong</span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  )
}