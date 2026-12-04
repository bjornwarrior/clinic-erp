import { History, Layers, ReceiptText } from 'lucide-react'
import { formatDateTime, formatNumber, formatRupiah, humanizeEnum } from './format'
import {
  useCatalogStructureHistory,
  usePriceHistory,
  useTreatmentIngredientHistory,
  type CatalogItemType,
} from './hooks'
import { Alert, Badge, EmptyState, LoadingBlock, type BadgeTone } from './ui'

function actionTone(action: string): BadgeTone {
  switch (action) {
    case 'CREATE':
    case 'ADD':
      return 'success'
    case 'DEACTIVATE':
    case 'REMOVE':
      return 'danger'
    default:
      return 'info'
  }
}

function DiffValue({ label, before, after }: { label: string; before: string; after: string }) {
  return (
    <div className="flex flex-wrap items-center gap-2 text-xs">
      <span className="min-w-[92px] font-semibold text-[var(--text-secondary)]">{label}</span>
      <span className="rounded-md bg-rose-500/10 px-2 py-0.5 font-mono text-[11px] text-rose-600 line-through dark:text-rose-400">
        {before}
      </span>
      <span className="text-[var(--text-secondary)]">→</span>
      <span className="rounded-md bg-emerald-500/10 px-2 py-0.5 font-mono text-[11px] font-semibold text-emerald-600 dark:text-emerald-400">
        {after}
      </span>
    </div>
  )
}

export function AuditTimeline({
  itemType,
  ownerId,
  showBom = false,
  showStructure,
}: {
  itemType: CatalogItemType
  ownerId: number
  showBom?: boolean
  showStructure?: boolean
}) {
  const isStructureDomain = itemType === 'PACKAGE' || itemType === 'MEMBERSHIP'
  const shouldShowStructure = showStructure ?? isStructureDomain

  const priceHistory = usePriceHistory(itemType, ownerId)
  const bomHistory = useTreatmentIngredientHistory(ownerId, showBom && itemType === 'TREATMENT')
  const structureHistory = useCatalogStructureHistory(
    itemType === 'MEMBERSHIP' ? 'MEMBERSHIP' : 'PACKAGE',
    ownerId,
    shouldShowStructure && isStructureDomain,
  )

  return (
    <div className="space-y-5">
      <section className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-5 shadow-xs">
        <div className="mb-4 flex items-center gap-2">
          <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-[var(--primary-soft-bg)] text-[var(--primary)]">
            <ReceiptText className="h-4.5 w-4.5" />
          </span>
          <div>
            <h2 className="text-sm font-bold uppercase tracking-wider text-[var(--text-primary)]">
              Riwayat Perubahan Harga
            </h2>
            <p className="text-xs text-[var(--text-secondary)]">
              Timeline append-only dari logs.catalog_price_histories.
            </p>
          </div>
        </div>

        {priceHistory.isLoading ? (
          <LoadingBlock label="Memuat riwayat harga..." />
        ) : priceHistory.isError ? (
          <Alert tone="error">Gagal memuat riwayat harga.</Alert>
        ) : (priceHistory.data ?? []).length === 0 ? (
          <EmptyState
            icon={History}
            title="Belum ada riwayat harga"
            description="Riwayat akan muncul otomatis setelah harga nasional atau override cabang disimpan/diubah."
          />
        ) : (
          <ol className="relative space-y-4 border-l border-[var(--border-card)] pl-5">
            {(priceHistory.data ?? []).map((entry) => (
              <li
                key={entry.id}
                className="relative rounded-2xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4"
              >
                <span className="absolute -left-[27px] top-5 h-3 w-3 rounded-full border-2 border-[var(--bg-surface)] bg-[var(--primary)]" />
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge tone={actionTone(entry.action_type)}>{entry.action_type}</Badge>
                    <span className="text-xs font-semibold text-[var(--text-primary)]">
                      {entry.changed_by_user_name || 'Sistem / Trigger'}
                    </span>
                    {entry.outlet_name && <Badge tone="neutral">{entry.outlet_name}</Badge>}
                    {!entry.outlet_id && <Badge tone="primary">Global / Default</Badge>}
                  </div>
                  <span className="text-[11px] text-[var(--text-secondary)]">{formatDateTime(entry.changed_at)}</span>
                </div>
                <div className="mt-3 space-y-1.5">
                  <DiffValue
                    label="Regular Price"
                    before={entry.old_regular_price === null ? '—' : formatRupiah(entry.old_regular_price)}
                    after={formatRupiah(entry.new_regular_price)}
                  />
                  <DiffValue
                    label="Bottom Price"
                    before={entry.old_bottom_price === null ? '—' : formatRupiah(entry.old_bottom_price)}
                    after={formatRupiah(entry.new_bottom_price)}
                  />
                </div>
                {entry.change_reason && (
                  <p className="mt-3 rounded-lg bg-[var(--bg-surface)] px-3 py-2 text-[11px] text-[var(--text-secondary)]">
                    <span className="font-semibold text-[var(--text-primary)]">Alasan: </span>
                    {entry.change_reason}
                  </p>
                )}
              </li>
            ))}
          </ol>
        )}
      </section>

      {shouldShowStructure && isStructureDomain && (
        <section className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-5 shadow-xs">
          <div className="mb-4 flex items-center gap-2">
            <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-[var(--primary-soft-bg)] text-[var(--primary)]">
              <Layers className="h-4.5 w-4.5" />
            </span>
            <div>
              <h2 className="text-sm font-bold uppercase tracking-wider text-[var(--text-primary)]">
                Riwayat Perubahan Benefit & Opsi
              </h2>
              <p className="text-xs text-[var(--text-secondary)]">
                Timeline ringan perubahan wadah benefit & pilihan item dari logs.catalog_structure_histories.
              </p>
            </div>
          </div>

          {structureHistory.isLoading ? (
            <LoadingBlock label="Memuat riwayat benefit & opsi..." />
          ) : structureHistory.isError ? (
            <Alert tone="error">Gagal memuat riwayat struktur benefit.</Alert>
          ) : (structureHistory.data ?? []).length === 0 ? (
            <EmptyState
              icon={Layers}
              title="Belum ada riwayat perubahan benefit"
              description="Perubahan kuota, alokasi harga, atau opsi treatment/produk di dalam benefit akan tercatat otomatis di sini."
            />
          ) : (
            <ol className="relative space-y-4 border-l border-[var(--border-card)] pl-5">
              {(structureHistory.data ?? []).map((entry) => (
                <li
                  key={entry.id}
                  className="relative rounded-2xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4"
                >
                  <span className="absolute -left-[27px] top-5 h-3 w-3 rounded-full border-2 border-[var(--bg-surface)] bg-[var(--primary)]" />
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge tone={actionTone(entry.action_type)}>{entry.action_type}</Badge>
                      <Badge tone={entry.target_level === 'BENEFIT' ? 'primary' : 'neutral'}>
                        {entry.target_level === 'BENEFIT' ? 'Benefit Group' : 'Choice Item'}
                      </Badge>
                      <span className="text-xs font-semibold text-[var(--text-primary)]">
                        {entry.changed_by_user_name || 'Sistem / Trigger'}
                      </span>
                    </div>
                    <span className="text-[11px] text-[var(--text-secondary)]">{formatDateTime(entry.changed_at)}</span>
                  </div>

                  <p className="mt-2.5 rounded-lg bg-[var(--bg-surface)] px-3 py-2 text-xs font-medium text-[var(--text-primary)]">
                    {entry.summary}
                  </p>

                  {(entry.old_data || entry.new_data) && (
                    <details className="mt-2 text-[11px] text-[var(--text-secondary)]">
                      <summary className="cursor-pointer select-none font-medium hover:text-[var(--text-primary)]">
                        Lihat detail snapshot data
                      </summary>
                      <div className="mt-2 grid gap-2 sm:grid-cols-2">
                        {entry.old_data && (
                          <pre className="max-h-40 overflow-auto rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] p-2 font-mono text-[10px]">
                            {JSON.stringify(entry.old_data, null, 2)}
                          </pre>
                        )}
                        {entry.new_data && (
                          <pre className="max-h-40 overflow-auto rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] p-2 font-mono text-[10px]">
                            {JSON.stringify(entry.new_data, null, 2)}
                          </pre>
                        )}
                      </div>
                    </details>
                  )}
                </li>
              ))}
            </ol>
          )}
        </section>
      )}

      {showBom && itemType === 'TREATMENT' && (
        <section className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-5 shadow-xs">
          <div className="mb-4 flex items-center gap-2">
            <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-[var(--primary-soft-bg)] text-[var(--primary)]">
              <History className="h-4.5 w-4.5" />
            </span>
            <div>
              <h2 className="text-sm font-bold uppercase tracking-wider text-[var(--text-primary)]">
                Riwayat Formularium (BOM)
              </h2>
              <p className="text-xs text-[var(--text-secondary)]">
                Timeline append-only dari logs.treatment_ingredient_histories.
              </p>
            </div>
          </div>

          {bomHistory.isLoading ? (
            <LoadingBlock label="Memuat riwayat BOM..." />
          ) : bomHistory.isError ? (
            <Alert tone="error">Gagal memuat riwayat formularium.</Alert>
          ) : (bomHistory.data ?? []).length === 0 ? (
            <EmptyState
              icon={History}
              title="Belum ada riwayat BOM"
              description="Riwayat akan tercatat otomatis saat bahan treatment ditambahkan, diubah, atau dinonaktifkan."
            />
          ) : (
            <ol className="relative space-y-4 border-l border-[var(--border-card)] pl-5">
              {(bomHistory.data ?? []).map((entry) => (
                <li
                  key={entry.id}
                  className="relative rounded-2xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4"
                >
                  <span className="absolute -left-[27px] top-5 h-3 w-3 rounded-full border-2 border-[var(--bg-surface)] bg-[var(--primary)]" />
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge tone={actionTone(entry.action_type)}>{entry.action_type}</Badge>
                      <Badge tone="primary">BOM v{entry.bom_version}</Badge>
                      <span className="text-xs font-semibold text-[var(--text-primary)]">
                        {entry.ingredient_name || entry.ingredient_code || 'Bahan dihapus'}
                      </span>
                      <span className="text-[11px] text-[var(--text-secondary)]">
                        {entry.changed_by_user_name || 'Sistem / Trigger'}
                      </span>
                    </div>
                    <span className="text-[11px] text-[var(--text-secondary)]">{formatDateTime(entry.changed_at)}</span>
                  </div>
                  <div className="mt-3 space-y-1.5">
                    <DiffValue
                      label="Takaran"
                      before={entry.old_standard_quantity === null ? '—' : formatNumber(entry.old_standard_quantity)}
                      after={entry.new_standard_quantity === null ? '—' : formatNumber(entry.new_standard_quantity)}
                    />
                    <DiffValue
                      label="Satuan"
                      before={entry.old_unit_name || '—'}
                      after={entry.new_unit_name || '—'}
                    />
                    <DiffValue
                      label="Wajib"
                      before={entry.old_is_mandatory === null ? '—' : humanizeEnum(String(entry.old_is_mandatory))}
                      after={entry.new_is_mandatory === null ? '—' : humanizeEnum(String(entry.new_is_mandatory))}
                    />
                    <DiffValue
                      label="Tagih Ekstra"
                      before={
                        entry.old_is_billable_extra === null ? '—' : humanizeEnum(String(entry.old_is_billable_extra))
                      }
                      after={
                        entry.new_is_billable_extra === null ? '—' : humanizeEnum(String(entry.new_is_billable_extra))
                      }
                    />
                  </div>
                  {entry.change_reason && (
                    <p className="mt-3 rounded-lg bg-[var(--bg-surface)] px-3 py-2 text-[11px] text-[var(--text-secondary)]">
                      <span className="font-semibold text-[var(--text-primary)]">Alasan perubahan BOM: </span>
                      {entry.change_reason}
                    </p>
                  )}
                </li>
              ))}
            </ol>
          )}
        </section>
      )}
    </div>
  )
}