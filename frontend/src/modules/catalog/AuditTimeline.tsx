import { History, ReceiptText } from 'lucide-react'
import { formatDateTime, formatNumber, formatRupiah, humanizeEnum } from './format'
import { usePriceHistory, useTreatmentIngredientHistory, type CatalogItemType } from './hooks'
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
}: {
  itemType: CatalogItemType
  ownerId: number
  showBom?: boolean
}) {
  const priceHistory = usePriceHistory(itemType, ownerId)
  const bomHistory = useTreatmentIngredientHistory(ownerId, showBom && itemType === 'TREATMENT')

  return (
    <div className="space-y-5">
      <section className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-5 shadow-xs">
        <div className="mb-4 flex items-center gap-2">
          <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-[var(--primary-soft-bg)] text-[var(--primary)]">
            <ReceiptText className="h-4.5 w-4.5" />
          </span>
          <div>
            <h2 className="text-sm font-bold uppercase tracking-wider text-[var(--text-primary)]">Riwayat Perubahan Harga</h2>
            <p className="text-xs text-[var(--text-secondary)]">Timeline append-only dari logs.catalog_price_histories.</p>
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
              <li key={entry.id} className="relative rounded-2xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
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

      {showBom && itemType === 'TREATMENT' && (
        <section className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-5 shadow-xs">
          <div className="mb-4 flex items-center gap-2">
            <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-[var(--primary-soft-bg)] text-[var(--primary)]">
              <History className="h-4.5 w-4.5" />
            </span>
            <div>
              <h2 className="text-sm font-bold uppercase tracking-wider text-[var(--text-primary)]">Riwayat Formularium (BOM)</h2>
              <p className="text-xs text-[var(--text-secondary)]">Timeline append-only dari logs.treatment_ingredient_histories.</p>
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
                <li key={entry.id} className="relative rounded-2xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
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
                      before={entry.old_is_billable_extra === null ? '—' : humanizeEnum(String(entry.old_is_billable_extra))}
                      after={entry.new_is_billable_extra === null ? '—' : humanizeEnum(String(entry.new_is_billable_extra))}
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
