import { ClipboardList, History, PackageCheck, Split } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Badge } from '../catalog/ui'
import { formatDateTime, formatNumber, formatRupiah } from '../catalog/format'
import type { BadgeTone } from '../catalog/ui'
import type { BranchFulfillmentItem, LineageItemMatrices, ThreeWayItem } from './types'

type MatrixTab = 'three-way' | 'branch' | 'audit'

const TABS: Array<{ key: MatrixTab; label: string; icon: typeof ClipboardList }> = [
  { key: 'three-way', label: 'Matriks Item Three-Way Matching', icon: ClipboardList },
  { key: 'branch', label: 'Rincian Pemenuhan Cabang (IR → IT / PR)', icon: Split },
  { key: 'audit', label: 'Jejak Audit Dokumen', icon: History },
]

function quantity(value: string, unit: string): string {
  const formatted = formatNumber(Number(value))
  return unit ? `${formatted} ${unit}` : formatted
}

function matchTone(status: ThreeWayItem['match_status']): BadgeTone {
  switch (status) {
    case 'MATCHED':
      return 'success'
    case 'DISCREPANCY':
      return 'warning'
    case 'PENDING':
      return 'warning'
    default:
      return 'neutral'
  }
}

function branchTone(label: string): BadgeTone {
  if (label.startsWith('Terpenuhi') && !label.includes('Sebagian')) return 'success'
  if (label.startsWith('Terpenuhi Sebagian') || label.includes('Proses')) return 'warning'
  if (label.startsWith('Tidak')) return 'neutral'
  return 'info'
}

export interface LineageAuditMatrixProps {
  matrices: LineageItemMatrices
}

export function LineageAuditMatrix({ matrices }: LineageAuditMatrixProps) {
  const [activeTab, setActiveTab] = useState<MatrixTab>('three-way')
  const threeWayItems = matrices.three_way_items ?? []
  const branchItems = matrices.branch_fulfillment_items ?? []
  const auditEvents = matrices.audit_events ?? []

  const branchGroups = useMemo(() => {
    const groups = new Map<string, { irNumber: string; outletName: string; items: BranchFulfillmentItem[] }>()
    for (const item of branchItems) {
      const group = groups.get(item.ir_number) ?? { irNumber: item.ir_number, outletName: item.outlet_name, items: [] }
      group.items.push(item)
      groups.set(item.ir_number, group)
    }
    return Array.from(groups.values())
  }, [branchItems])

  const rowCount = activeTab === 'three-way' ? threeWayItems.length : activeTab === 'branch' ? branchItems.length : auditEvents.length

  return (
    <section
      aria-label="Matriks Item dan Jejak Audit"
      className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)]"
    >
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-card)] px-4 pt-3">
        <div role="tablist" aria-label="Tampilan Matriks" className="flex flex-wrap items-center gap-4">
          {TABS.map((tab) => {
            const Icon = tab.icon
            const isActive = activeTab === tab.key
            return (
              <button
                key={tab.key}
                type="button"
                role="tab"
                aria-selected={isActive}
                aria-controls={`lineage-tab-${tab.key}`}
                id={`lineage-tab-button-${tab.key}`}
                onClick={() => setActiveTab(tab.key)}
                className={`inline-flex items-center gap-1.5 border-b-2 pb-3 text-xs font-semibold transition ${
                  isActive
                    ? 'border-[var(--primary)] text-[var(--primary)]'
                    : 'border-transparent text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                <Icon className="h-3.5 w-3.5" />
                {tab.label}
              </button>
            )
          })}
        </div>
        <span className="pb-3 text-[11px] text-[var(--text-secondary)]">
          {rowCount} {activeTab === 'audit' ? 'peristiwa' : 'baris data'}
        </span>
      </div>

      <div
        role="tabpanel"
        id={`lineage-tab-${activeTab}`}
        aria-labelledby={`lineage-tab-button-${activeTab}`}
        className="p-4"
      >
        {activeTab === 'three-way' ? (
          threeWayItems.length === 0 ? (
            <p className="rounded-xl border border-dashed border-[var(--border-card)] px-4 py-6 text-center text-xs text-[var(--text-secondary)]">
              Belum ada item pesanan pembelian yang dapat dicocokkan pada rantai dokumen ini.
            </p>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full min-w-[980px] border-collapse text-left">
                <thead>
                  <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/50 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                    <th scope="col" className="px-3 py-2">Kode &amp; Nama Item</th>
                    <th scope="col" className="px-3 py-2">Sumber IR / PR</th>
                    <th scope="col" className="px-3 py-2">Qty &amp; Nilai PO</th>
                    <th scope="col" className="px-3 py-2">Qty &amp; Nilai GRN</th>
                    <th scope="col" className="px-3 py-2">Qty &amp; Nilai Faktur</th>
                    <th scope="col" className="px-3 py-2">Status Match</th>
                    <th scope="col" className="px-3 py-2">Distribusi Pasca-GRN</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--border-card)]">
                  {threeWayItems.map((item) => (
                    <ThreeWayRow key={`${item.item_code}-${item.item_name}`} item={item} onViewAudit={() => setActiveTab('audit')} />
                  ))}
                </tbody>
              </table>
            </div>
          )
        ) : null}

        {activeTab === 'branch' ? (
          branchGroups.length === 0 ? (
            <p className="rounded-xl border border-dashed border-[var(--border-card)] px-4 py-6 text-center text-xs text-[var(--text-secondary)]">
              Rantai dokumen ini tidak memuat permintaan barang cabang yang perlu dirinci.
            </p>
          ) : (
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
              {branchGroups.map((group) => {
                const transferCount = group.items.filter((item) => Number(item.fulfilled_via_transfer_quantity) > 0).length
                const purchaseCount = group.items.filter((item) => Number(item.fulfilled_via_pr_quantity) > 0).length
                const tone = group.items.every((item) => Number(item.delivered_quantity) >= Number(item.requested_quantity) && Number(item.requested_quantity) > 0)
                  ? 'success'
                  : 'warning'
                return (
                  <article key={group.irNumber} className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-3">
                    <header className="flex flex-wrap items-center justify-between gap-2">
                      <div>
                        <p className="font-mono text-[11px] font-semibold text-[var(--text-primary)]">{group.irNumber}</p>
                        <p className="text-[10px] text-[var(--text-secondary)]">{group.outletName}</p>
                      </div>
                      <Badge tone={tone}>{tone === 'success' ? 'Terpenuhi' : 'Dalam Proses'}</Badge>
                    </header>
                    <p className="mt-1.5 text-[10px] text-[var(--text-secondary)]">
                      {transferCount > 0 ? `${transferCount} item dipenuhi transfer stok` : 'Tanpa transfer stok'}
                      {purchaseCount > 0 ? `, ${purchaseCount} item melalui pengadaan` : ', tanpa pengadaan'}
                      {' · '}
                      {group.items.length} item diminta
                    </p>
                    <div className="mt-2 overflow-x-auto">
                      <table className="w-full min-w-[420px] border-collapse text-left">
                        <thead>
                          <tr className="text-[9px] font-bold uppercase tracking-wide text-[var(--text-secondary)]">
                            <th scope="col" className="py-1 pr-2">Item</th>
                            <th scope="col" className="py-1 pr-2">Diminta</th>
                            <th scope="col" className="py-1 pr-2">Transfer</th>
                            <th scope="col" className="py-1 pr-2">Pengadaan</th>
                            <th scope="col" className="py-1 pr-2">Diterima</th>
                            <th scope="col" className="py-1">Status</th>
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-[var(--border-card)]">
                          {group.items.map((item) => (
                            <tr key={`${item.ir_number}-${item.item_code}-${item.item_name}`} className="text-[10px] text-[var(--text-primary)]">
                              <td className="py-1.5 pr-2">
                                <p className="font-semibold">{item.item_name}</p>
                                <p className="font-mono text-[9px] text-[var(--text-secondary)]">{item.item_code}</p>
                              </td>
                              <td className="py-1.5 pr-2 font-mono tabular-nums">{quantity(item.requested_quantity, item.unit_code)}</td>
                              <td className="py-1.5 pr-2 font-mono tabular-nums">{quantity(item.fulfilled_via_transfer_quantity, item.unit_code)}</td>
                              <td className="py-1.5 pr-2 font-mono tabular-nums">{quantity(item.fulfilled_via_pr_quantity, item.unit_code)}</td>
                              <td className="py-1.5 pr-2 font-mono tabular-nums">{quantity(item.delivered_quantity, item.unit_code)}</td>
                              <td className="py-1.5">
                                <Badge tone={branchTone(item.fulfillment_status_label)}>{item.fulfillment_status_label}</Badge>
                              </td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  </article>
                )
              })}
            </div>
          )
        ) : null}

        {activeTab === 'audit' ? (
          auditEvents.length === 0 ? (
            <p className="rounded-xl border border-dashed border-[var(--border-card)] px-4 py-6 text-center text-xs text-[var(--text-secondary)]">
              Belum ada jejak audit yang tercatat untuk dokumen pada rantai ini.
            </p>
          ) : (
            <ul className="flex flex-col gap-2">
              {auditEvents.map((event, index) => (
                <li
                  key={`${event.document_number}-${event.action}-${event.occurred_at}-${index}`}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-2"
                >
                  <div className="min-w-0">
                    <p className="text-[11px] text-[var(--text-primary)]">
                      <span className="font-mono text-[10px] font-semibold text-[var(--primary)]">{formatDateTime(event.occurred_at)}</span>
                      <span className="mx-1.5 text-[var(--text-secondary)]">—</span>
                      {event.summary}
                    </p>
                    <p className="mt-0.5 text-[10px] text-[var(--text-secondary)]">
                      {event.actor_name} · {event.document_type_label}
                      {event.document_number ? ` · ${event.document_number}` : ''}
                    </p>
                  </div>
                  <Badge tone={event.status_tone}>{event.action_label}</Badge>
                </li>
              ))}
            </ul>
          )
        ) : null}
      </div>
    </section>
  )
}

function ThreeWayRow({ item, onViewAudit }: { item: ThreeWayItem; onViewAudit: () => void }) {
  const destinations = item.post_grn_destinations ?? []
  return (
    <tr className="align-top transition hover:bg-[var(--bg-muted)]/40">
      <td className="px-3 py-2.5">
        <p className="text-[11px] font-semibold text-[var(--text-primary)]">{item.item_name}</p>
        <p className="font-mono text-[10px] text-[var(--text-secondary)]">{item.item_code}</p>
        <p className="text-[9px] text-[var(--text-secondary)]">{item.item_type_label}</p>
        {(item.device_codes ?? []).length > 0 && (
          <p className="mt-0.5 font-mono text-[9px] text-[var(--text-secondary)]">
            {(item.device_codes ?? []).join(', ')}
          </p>
        )}
        {(item.device_serials ?? []).length > 0 && (
          <p className="font-mono text-[9px] text-[var(--text-secondary)]">
            SN: {(item.device_serials ?? []).join(', ')}
          </p>
        )}
      </td>
      <td className="px-3 py-2.5">
        <p className="font-mono text-[10px] font-semibold text-[var(--text-primary)]">
          {(item.source_ir_numbers ?? []).length > 0 ? item.source_ir_numbers.join(', ') : '-'}
        </p>
        <p className="font-mono text-[10px] text-[var(--text-secondary)]">
          → {(item.source_pr_numbers ?? []).length > 0 ? item.source_pr_numbers.join(', ') : 'Tanpa PR'}
        </p>
      </td>
      <td className="px-3 py-2.5">
        <p className="text-[10px] text-[var(--text-primary)]">{quantity(item.po_quantity, item.unit_code)}</p>
        <p className="font-mono text-[10px] tabular-nums text-[var(--text-primary)]">{formatRupiah(Number(item.po_amount))}</p>
      </td>
      <td className="px-3 py-2.5">
        <p className="text-[10px] text-[var(--text-primary)]">
          {quantity(item.grn_quantity, item.unit_code)}
          {item.grn_delivery_count > 1 ? ` (${item.grn_delivery_count} pengiriman)` : ''}
        </p>
        <p className="font-mono text-[10px] tabular-nums text-[var(--text-primary)]">{formatRupiah(Number(item.grn_amount))}</p>
      </td>
      <td className="px-3 py-2.5">
        <p className="text-[10px] text-[var(--text-primary)]">{quantity(item.bill_quantity, item.unit_code)}</p>
        <p className="font-mono text-[10px] tabular-nums text-[var(--text-primary)]">{formatRupiah(Number(item.bill_amount))}</p>
      </td>
      <td className="px-3 py-2.5">
        <Badge tone={matchTone(item.match_status)}>{item.match_status_label}</Badge>
        {item.debit_note_number ? (
          <p className="mt-1 font-mono text-[9px] text-[var(--text-secondary)]">
            {item.debit_note_number} · {formatRupiah(Number(item.debit_note_amount))}
          </p>
        ) : null}
      </td>
      <td className="px-3 py-2.5">
        {destinations.length === 0 ? (
          <span className="text-[10px] text-[var(--text-secondary)]">Belum didistribusikan</span>
        ) : (
          <ul className="flex flex-col gap-0.5">
            {destinations.map((destination) => (
              <li key={`${destination.document_number}-${destination.outlet_name}`} className="text-[10px] text-[var(--text-primary)]">
                <span className="font-mono">{destination.document_number}</span>{' '}
                <span className="text-[var(--text-secondary)]">
                  ({formatNumber(Number(destination.quantity))}) · {destination.outlet_name}
                </span>
              </li>
            ))}
          </ul>
        )}
        <button
          type="button"
          onClick={onViewAudit}
          className="mt-1 inline-flex items-center gap-1 text-[9px] font-semibold text-[var(--primary)] hover:underline"
        >
          <PackageCheck className="h-2.5 w-2.5" />
          Lihat Jejak Audit
        </button>
      </td>
    </tr>
  )
}
