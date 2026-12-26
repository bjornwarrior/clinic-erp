import { QRCodeSVG } from 'qrcode.react'
import type { CSSProperties, ReactNode } from 'react'
import { useMemo } from 'react'
import { formatDate, formatDateTime } from '../catalog/format'
import { formatCellValue, humanizeKey, safeText, signerSourceLabel, verificationStatusLabel } from './format'
import type {
  ColumnDef,
  DocumentSection,
  DocumentType,
  LayoutConfig,
  NormalizedDocumentData,
  RenderedTemplate,
  SignatureRecord,
  SnapshotMeta,
} from './types'

interface DocumentSheetProps {
  data: NormalizedDocumentData
  template: RenderedTemplate
  documentType?: DocumentType
  snapshotMeta?: SnapshotMeta | null
  verificationUrl?: string
  signatures?: SignatureRecord[]
  signatureImages?: Record<string, string>
  isCopy?: boolean
  fitWidth?: boolean
  className?: string
}

interface ResolvedLayout {
  paper_size: string
  orientation: string
  margin_mm: { top: number; right: number; bottom: number; left: number }
  show_logo: boolean
  show_company_header: boolean
  show_qr_verification: boolean
  show_copy_watermark: boolean
  show_page_number: boolean
  show_printed_meta: boolean
}

function parseLayout(layout: LayoutConfig | null | undefined): ResolvedLayout {
  const margins = layout?.margin_mm ?? {}
  return {
    paper_size: layout?.paper_size || 'A4',
    orientation: layout?.orientation || 'portrait',
    margin_mm: {
      top: margins.top ?? 12,
      right: margins.right ?? 12,
      bottom: margins.bottom ?? 12,
      left: margins.left ?? 12,
    },
    show_logo: layout?.show_logo ?? true,
    show_company_header: layout?.show_company_header ?? true,
    show_qr_verification: layout?.show_qr_verification ?? true,
    show_copy_watermark: layout?.show_copy_watermark ?? true,
    show_page_number: layout?.show_page_number ?? true,
    show_printed_meta: layout?.show_printed_meta ?? true,
  }
}

function absoluteVerificationUrl(url: string | undefined): string {
  if (!url) return ''
  if (/^https?:\/\//i.test(url)) return url
  if (typeof window === 'undefined') return url
  return `${window.location.origin}${url.startsWith('/') ? '' : '/'}${url}`
}

function resolveEffectiveColumns(
  template: RenderedTemplate,
  data: NormalizedDocumentData,
): ColumnDef[] {
  const raw = template.columns_config
  if (Array.isArray(raw) && raw.length > 0) {
    const parsed = raw
      .filter((item): item is Record<string, unknown> => Boolean(item) && typeof item === 'object')
      .map((item) => ({
        key: String(item.key ?? ''),
        label: String(item.label ?? ''),
        align: typeof item.align === 'string' ? item.align : '',
      }))
      .filter((item) => item.key !== '')
    if (parsed.length > 0) {
      const available = new Map((data.columns ?? []).map((column) => [column.key, column]))
      return parsed.map((column) => ({
        ...column,
        label: column.label || available.get(column.key)?.label || humanizeKey(column.key),
      }))
    }
  }
  return data.columns ?? []
}

function SectionBlock({ section }: { section: DocumentSection }) {
  const layout = (section.layout || '').toLowerCase()
  if (layout === 'paragraph' || (!section.fields?.length && !section.rows?.length && section.text)) {
    return (
      <section className="document-sheet-block mt-4">
        {section.title ? (
          <h3 className="mb-1.5 text-[11px] font-bold uppercase tracking-wider text-slate-700">{safeText(section.title)}</h3>
        ) : null}
        <p className="whitespace-pre-line text-[11px] leading-relaxed text-slate-700">{safeText(section.text || '')}</p>
      </section>
    )
  }
  if (layout === 'table' || (section.columns && section.columns.length > 0)) {
    const columns = section.columns ?? []
    const rows = section.rows ?? []
    return (
      <section className="document-sheet-block mt-4">
        {section.title ? (
          <h3 className="mb-1.5 text-[11px] font-bold uppercase tracking-wider text-slate-700">{safeText(section.title)}</h3>
        ) : null}
        {columns.length > 0 ? (
          <table className="document-sheet-table w-full border-collapse text-left text-[10px]">
            <thead>
              <tr>
                {columns.map((col) => (
                  <th
                    key={col.key}
                    className={`border border-slate-300 bg-slate-100 px-2 py-1.5 font-bold text-slate-700 ${
                      col.align === 'right' ? 'text-right' : col.align === 'center' ? 'text-center' : ''
                    }`}
                  >
                    {safeText(col.label)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((row, rowIndex) => (
                <tr key={rowIndex}>
                  {columns.map((col) => (
                    <td
                      key={col.key}
                      className={`border border-slate-300 px-2 py-1.5 align-top text-slate-700 ${
                        col.align === 'right' ? 'text-right tabular-nums' : col.align === 'center' ? 'text-center' : ''
                      }`}
                    >
                      {formatCellValue(row[col.key])}
                    </td>
                  ))}
                </tr>
              ))}
              {rows.length === 0 ? (
                <tr>
                  <td colSpan={columns.length} className="border border-slate-300 px-2 py-3 text-center text-slate-500">
                    Tidak ada rincian.
                  </td>
                </tr>
              ) : null}
            </tbody>
          </table>
        ) : null}
      </section>
    )
  }
  const fields = section.fields ?? []
  return (
    <section className="document-sheet-block mt-4">
      {section.title ? (
        <h3 className="mb-1.5 text-[11px] font-bold uppercase tracking-wider text-slate-700">{safeText(section.title)}</h3>
      ) : null}
      <dl className="grid grid-cols-2 gap-x-4 gap-y-1.5 text-[10.5px]">
        {fields.map((field, index) => (
          <div key={`${field.label}-${index}`} className="min-w-0">
            <dt className="text-[9.5px] font-semibold uppercase tracking-wide text-slate-500">{safeText(field.label)}</dt>
            <dd className="break-words text-slate-800">{safeText(field.value) || '-'}</dd>
          </div>
        ))}
      </dl>
    </section>
  )
}

function TableBlock({
  columns,
  rows,
}: {
  columns: ColumnDef[]
  rows: Array<Record<string, unknown>>
}) {
  if (columns.length === 0) return null
  return (
    <table className="document-sheet-table mt-4 w-full border-collapse text-left text-[10px]">
      <thead>
        <tr>
          {columns.map((col) => (
            <th
              key={col.key}
              className={`border border-slate-300 bg-slate-100 px-2 py-1.5 font-bold text-slate-700 ${
                col.align === 'right' ? 'text-right' : col.align === 'center' ? 'text-center' : ''
              }`}
            >
              {safeText(col.label)}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map((row, rowIndex) => (
          <tr key={rowIndex}>
            {columns.map((col) => (
              <td
                key={col.key}
                className={`border border-slate-300 px-2 py-1.5 align-top text-slate-700 ${
                  col.align === 'right' ? 'text-right tabular-nums' : col.align === 'center' ? 'text-center' : ''
                }`}
              >
                {formatCellValue(row[col.key])}
              </td>
            ))}
          </tr>
        ))}
        {rows.length === 0 ? (
          <tr>
            <td colSpan={columns.length} className="border border-slate-300 px-2 py-3 text-center text-slate-500">
              Tidak ada rincian.
            </td>
          </tr>
        ) : null}
      </tbody>
    </table>
  )
}

export function DocumentSheet({
  data,
  template,
  documentType,
  snapshotMeta,
  verificationUrl,
  signatures = [],
  signatureImages = {},
  isCopy = false,
  fitWidth = false,
  className = '',
}: DocumentSheetProps) {
  const layout = useMemo(() => parseLayout(template.layout_config), [template.layout_config])
  const effectiveColumns = useMemo(
    () => resolveEffectiveColumns(template, data),
    [data, template],
  )
  const qrUrl = absoluteVerificationUrl(verificationUrl || snapshotMeta?.verification_url)
  const showQr =
    layout.show_qr_verification &&
    Boolean(qrUrl) &&
    (documentType?.is_public_verifiable ?? true) &&
    documentType?.default_render_mode !== 'LIVE'
  const showWatermark = isCopy && layout.show_copy_watermark

  const paperWidth = layout.paper_size === 'A5' ? '148mm' : layout.paper_size === '80mm' ? '80mm' : '210mm'
  const paperMinHeight = layout.paper_size === 'A5' ? '210mm' : layout.paper_size === '80mm' ? '120mm' : '297mm'
  const landscape = layout.orientation === 'landscape'
  const pageSizeRule =
    layout.paper_size === '80mm'
      ? `80mm auto`
      : `${layout.paper_size === 'A5' ? 'A5' : 'A4'} ${landscape ? 'landscape' : 'portrait'}`

  const sheetStyle: CSSProperties = fitWidth
    ? { width: '100%', minHeight: 'auto' }
    : {
        width: landscape ? `calc(${paperWidth} * 1.414)` : paperWidth,
        minHeight: landscape ? `calc(${paperMinHeight} / 1.414)` : paperMinHeight,
      }

  const margin = layout.margin_mm

  return (
    <div className={className}>
      <style>{`
        @page { size: ${pageSizeRule}; margin: ${margin.top}mm ${margin.right}mm ${margin.bottom}mm ${margin.left}mm; }
        @media print {
          html, body { background: #fff !important; }
          .document-sheet-print-root {
            box-shadow: none !important;
            border: none !important;
            border-radius: 0 !important;
            margin: 0 !important;
            max-width: none !important;
            width: 100% !important;
            min-height: auto !important;
          }
          .document-sheet-table thead { display: table-header-group; }
          .document-sheet-table tr, .document-sheet-block, .document-sheet-signatory, .document-sheet-totals {
            break-inside: avoid;
            page-break-inside: avoid;
          }
        }
      `}</style>
      <article
        className="document-sheet-print-root relative mx-auto overflow-hidden rounded-lg border border-slate-300 bg-white text-slate-900 shadow-sm"
        style={sheetStyle}
        data-testid="document-sheet"
      >
        {showWatermark ? (
          <div
            aria-hidden="true"
            className="pointer-events-none absolute inset-0 z-10 flex items-center justify-center overflow-hidden"
          >
            <span className="-rotate-30 text-[90px] font-black tracking-[0.25em] text-slate-900/[0.07] select-none">
              SALINAN
            </span>
          </div>
        ) : null}

        <div
          className="relative z-20"
          style={{
            paddingTop: `${Math.max(8, margin.top * 1.6)}mm`,
            paddingRight: `${Math.max(8, margin.right * 1.6)}mm`,
            paddingBottom: `${Math.max(8, margin.bottom * 1.6)}mm`,
            paddingLeft: `${Math.max(8, margin.left * 1.6)}mm`,
          }}
        >
          {layout.show_company_header ? (
            <header className="flex items-start justify-between gap-4 border-b-2 border-slate-800 pb-3">
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  {layout.show_logo ? (
                    <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-slate-900 text-xs font-black text-white">
                      {(data.company.name || 'K').slice(0, 2).toUpperCase()}
                    </div>
                  ) : null}
                  <div className="min-w-0">
                    <h1 className="truncate text-[15px] font-black leading-tight tracking-tight text-slate-900">
                      {safeText(data.company.name) || 'Perusahaan'}
                    </h1>
                    {data.company.legal_name ? (
                      <p className="text-[9.5px] text-slate-500">{safeText(data.company.legal_name)}</p>
                    ) : null}
                  </div>
                </div>
                <div className="mt-1.5 space-y-0.5 text-[9px] leading-snug text-slate-600">
                  {data.company.address ? <p>{safeText(data.company.address)}</p> : null}
                  <p>
                    {[data.company.phone, data.company.email, data.company.tax_id ? `NPWP ${data.company.tax_id}` : '']
                      .filter(Boolean)
                      .map((item) => safeText(item))
                      .join(' · ')}
                  </p>
                </div>
              </div>
              <div className="max-w-[45%] text-right">
                {data.outlet.name ? (
                  <>
                    <p className="text-[10px] font-bold uppercase tracking-wider text-slate-500">Cabang</p>
                    <p className="text-[11px] font-semibold text-slate-800">{safeText(data.outlet.name)}</p>
                    {data.outlet.address ? (
                      <p className="mt-0.5 text-[9px] leading-snug text-slate-500">{safeText(data.outlet.address)}</p>
                    ) : null}
                  </>
                ) : null}
              </div>
            </header>
          ) : null}

          {template.header_text ? (
            <p className="mt-3 whitespace-pre-line text-[9.5px] leading-relaxed text-slate-600">
              {safeText(template.header_text)}
            </p>
          ) : null}

          <section className="mt-4 text-center">
            <h2 className="text-[17px] font-black uppercase tracking-wide text-slate-900">
              {safeText(template.title) || safeText(documentType?.name) || 'Dokumen'}
            </h2>
            {template.subtitle ? (
              <p className="mt-1 text-[10.5px] font-medium text-slate-600">{safeText(template.subtitle)}</p>
            ) : null}
            <div className="mt-2 inline-flex flex-wrap items-center justify-center gap-x-4 gap-y-1 rounded-md bg-slate-100 px-3 py-1.5 text-[10px] text-slate-700">
              <span>
                <strong className="font-semibold">Nomor:</strong> {safeText(data.document_number)}
              </span>
              <span>
                <strong className="font-semibold">Tanggal:</strong> {formatDate(data.document_date)}
              </span>
              <span>
                <strong className="font-semibold">Status:</strong> {safeText(data.status_label)}
              </span>
              {snapshotMeta ? (
                <span>
                  <strong className="font-semibold">Versi Template:</strong> {snapshotMeta.template_version}
                </span>
              ) : null}
            </div>
          </section>

          {template.body_intro_text ? (
            <p className="mt-3 whitespace-pre-line text-[10.5px] leading-relaxed text-slate-700">
              {safeText(template.body_intro_text)}
            </p>
          ) : null}

          {data.counterparty ? (
            <section className="document-sheet-block mt-3 rounded-md border border-slate-300 bg-slate-50 px-3 py-2 text-[10px]">
              <p className="text-[9px] font-bold uppercase tracking-wider text-slate-500">Pihak Terkait</p>
              <p className="mt-0.5 text-[11px] font-semibold text-slate-800">{safeText(data.counterparty.name)}</p>
              <div className="mt-0.5 space-y-0.5 text-[9.5px] text-slate-600">
                {data.counterparty.address ? <p>{safeText(data.counterparty.address)}</p> : null}
                <p>
                  {[data.counterparty.contact, data.counterparty.phone, data.counterparty.email]
                    .filter(Boolean)
                    .map((item) => safeText(item))
                    .join(' · ')}
                </p>
              </div>
            </section>
          ) : null}

          {data.meta_fields && data.meta_fields.length > 0 ? (
            <dl className="document-sheet-block mt-4 grid grid-cols-2 gap-x-5 gap-y-1.5 text-[10px]">
              {data.meta_fields.map((field, index) => (
                <div key={`${field.label}-${index}`} className="min-w-0 border-b border-dashed border-slate-200 pb-1">
                  <dt className="text-[9px] font-semibold uppercase tracking-wide text-slate-500">
                    {safeText(field.label)}
                  </dt>
                  <dd className="mt-0.5 break-words font-medium text-slate-800">{safeText(field.value) || '-'}</dd>
                </div>
              ))}
            </dl>
          ) : null}

          {data.photo_ref ? (
            <figure className="document-sheet-block mt-4">
              <img
                src={data.photo_ref}
                alt="Foto dokumen"
                className="max-h-44 rounded-md border border-slate-300 object-contain"
              />
            </figure>
          ) : null}

          {(data.sections ?? []).map((section) => (
            <SectionBlock key={section.key} section={section} />
          ))}

          {effectiveColumns.length > 0 ? <TableBlock columns={effectiveColumns} rows={data.rows ?? []} /> : null}

          {data.totals && data.totals.length > 0 ? (
            <section className="document-sheet-totals mt-4 flex justify-end">
              <dl className="w-full max-w-[62%] space-y-1 text-[10.5px]">
                {data.totals.map((total, index) => (
                  <div
                    key={`${total.label}-${index}`}
                    className={`flex items-baseline justify-between gap-4 px-2 py-1 ${
                      index === data.totals!.length - 1
                        ? 'rounded-md bg-slate-900 px-2.5 py-1.5 font-bold text-white'
                        : 'border-b border-slate-200 text-slate-700'
                    }`}
                  >
                    <dt>{safeText(total.label)}</dt>
                    <dd className="tabular-nums">{safeText(total.value)}</dd>
                  </div>
                ))}
              </dl>
            </section>
          ) : null}

          {data.notes ? (
            <section className="document-sheet-block mt-4 rounded-md border border-slate-200 bg-slate-50 px-3 py-2">
              <p className="text-[9px] font-bold uppercase tracking-wider text-slate-500">Catatan</p>
              <p className="mt-0.5 whitespace-pre-line text-[10px] leading-relaxed text-slate-700">
                {safeText(data.notes)}
              </p>
            </section>
          ) : null}

          {template.body_closing_text ? (
            <p className="mt-3 whitespace-pre-line text-[10.5px] leading-relaxed text-slate-700">
              {safeText(template.body_closing_text)}
            </p>
          ) : null}

          {template.is_need_consent && template.consent_text ? (
            <section className="document-sheet-block mt-4 rounded-md border border-slate-300 px-3 py-2">
              <h3 className="text-[10px] font-bold uppercase tracking-wider text-slate-700">
                {safeText(template.consent_title) || 'Pernyataan Persetujuan'}
              </h3>
              <p className="mt-1 whitespace-pre-line text-[10px] leading-relaxed text-slate-700">
                {safeText(template.consent_text)}
              </p>
            </section>
          ) : null}

          <div className="mt-6 flex items-end justify-between gap-4">
            <div className="flex-1">
              {template.is_need_sign && template.signatories.length > 0 ? (
                <div
                  className="grid gap-4"
                  style={{
                    gridTemplateColumns: `repeat(${Math.min(Math.max(template.signatories.length, 1), 3)}, minmax(0, 1fr))`,
                  }}
                >
                  {[...template.signatories]
                    .sort((a, b) => a.sort_order - b.sort_order)
                    .map((signatory) => {
                      const signature = signatures.find((item) => item.slot_key === signatory.slot_key)
                      const name =
                        signature?.signer_name ||
                        signatory.signer_name ||
                        data.signatories?.[signatory.slot_key] ||
                        ''
                      const statusLabel =
                        signature?.signature_status === 'REFUSED_TO_SIGN'
                          ? 'Menolak Menandatangani'
                          : signature?.signature_status === 'SIGNED'
                            ? 'Ditandatangani'
                            : signature?.signature_status === 'PENDING'
                              ? 'Menunggu'
                              : name
                                ? 'Ditandatangani'
                                : 'Belum ditandatangani'
                      const statusTone =
                        signature?.signature_status === 'REFUSED_TO_SIGN'
                          ? 'bg-rose-50 text-rose-700 border-rose-200'
                          : signature?.signature_status === 'SIGNED' || name
                            ? 'bg-emerald-50 text-emerald-700 border-emerald-200'
                            : 'bg-slate-50 text-slate-500 border-slate-200'
                      return (
                        <div key={signatory.slot_key} className="document-sheet-signatory text-center">
                          <p className="text-[9.5px] font-semibold text-slate-600">{safeText(signatory.label)}</p>
                          {signatory.role_hint ? (
                            <p className="text-[8.5px] text-slate-400">{safeText(signatory.role_hint)}</p>
                          ) : null}
                          <div className="mx-auto mt-1 flex h-14 w-full max-w-[150px] items-center justify-center overflow-hidden border-b border-slate-400 text-[9px] text-slate-400">
                            {signature?.signature_status === 'REFUSED_TO_SIGN' ? (
                              'Ditolak'
                            ) : signature?.has_image && signatureImages[signature.id] ? (
                              <img
                                src={signatureImages[signature.id]}
                                alt={`Tanda tangan ${name || signatory.label}`}
                                className="max-h-14 max-w-full object-contain"
                                data-testid={`signature-image-${signatory.slot_key}`}
                              />
                            ) : signature?.signature_status === 'SIGNED' && !signature?.has_image ? (
                              <span className="text-center text-[8px] leading-tight text-slate-400">
                                Ditandatangani (tanpa gambar)
                              </span>
                            ) : name ? (
                              ''
                            ) : (
                              'Menunggu'
                            )}
                          </div>
                          <p className="mt-1 text-[10px] font-semibold text-slate-800">
                            {name || 'Belum ditandatangani'}
                          </p>
                          <span
                            className={`mt-1 inline-flex items-center rounded-full border px-2 py-0.5 text-[8px] font-semibold ${statusTone}`}
                          >
                            {statusLabel}
                          </span>
                          {signature?.notes ? (
                            <p className="mt-0.5 text-[8px] text-slate-500">{safeText(signature.notes)}</p>
                          ) : null}
                          {!signature && !name ? (
                            <p className="mt-0.5 text-[8px] text-slate-400">
                              {signerSourceLabel(signatory.signer_source)}
                            </p>
                          ) : null}
                        </div>
                      )
                    })}
                </div>
              ) : null}
            </div>

            {showQr ? (
              <div className="shrink-0 text-center" data-testid="document-qr-code">
                <div className="inline-flex rounded-md border border-slate-300 bg-white p-1.5">
                  <QRCodeSVG value={qrUrl} size={82} marginSize={1} level="M" />
                </div>
                <p className="mt-1 text-[8px] leading-tight text-slate-500">
                  Pindai untuk verifikasi
                  <br />
                  keaslian dokumen
                </p>
              </div>
            ) : null}
          </div>

          {snapshotMeta ? (
            <div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-slate-200 pt-2 text-[8.5px] text-slate-500">
              <span>
                Sidik jari dokumen: <span className="font-mono">{snapshotMeta.content_sha256?.slice(0, 16) || '-'}</span>
              </span>
              <span>
                Dibekukan {formatDateTime(snapshotMeta.issued_at)} · status{' '}
                {verificationStatusLabel(snapshotMeta.verification_status)}
              </span>
            </div>
          ) : null}

          {template.footer_text ? (
            <footer className="mt-3 border-t border-slate-200 pt-2 text-[8.5px] leading-relaxed text-slate-500">
              {safeText(template.footer_text)}
            </footer>
          ) : null}
          {template.end_note_text ? (
            <p className="mt-1 text-[8.5px] italic leading-relaxed text-slate-500">
              {safeText(template.end_note_text)}
            </p>
          ) : null}

          {layout.show_printed_meta ? (
            <p className="mt-2 text-[8px] text-slate-400">
              Dicetak melalui sistem ERP · {formatDateTime(new Date().toISOString())}
              {snapshotMeta?.print_count ? ` · Cetak ke-${snapshotMeta.print_count + 1}` : ''}
            </p>
          ) : null}

          {layout.show_page_number ? (
            <p className="mt-1 text-right text-[8px] text-slate-400">Halaman 1 dari 1</p>
          ) : null}
        </div>
      </article>
    </div>
  )
}

export function DocumentSheetFrame({ children }: { children: ReactNode }) {
  return (
    <div className="max-h-[65vh] overflow-auto rounded-xl border border-[var(--border-card)] bg-slate-200/70 p-4 dark:bg-slate-900/60">
      {children}
    </div>
  )
}

export function humanizeColumnLabel(column: ColumnDef): string {
  return safeText(column.label) || humanizeKey(column.key)
}
