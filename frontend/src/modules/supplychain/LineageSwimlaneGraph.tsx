import { toJpeg, toPng } from 'html-to-image'
import {
  ArrowUpRight,
  ChevronDown,
  Download,
  Focus,
  Image as ImageIcon,
  Link2,
  Maximize2,
  Minus,
  Move,
  Plus,
  RotateCcw,
} from 'lucide-react'
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type PointerEvent as ReactPointerEvent } from 'react'
import { Link } from 'react-router-dom'
import { PermissionGuard } from '../../components/PermissionGuard'
import { useToast } from '../../components/ui/ToastProvider'
import { Badge } from '../catalog/ui'
import { formatDate, formatRupiah } from '../catalog/format'
import { JournalEntriesPanel } from '../accounting/JournalEntriesPanel'
import { DocumentActionMenu } from '../documents'
import { LINEAGE_DOCUMENT_PAGES } from './api'
import type { LineageDocument, LineageEdge, LineageRelationType, LineageResult } from './types'

const JOURNAL_EVENT_LABELS: Record<string, string> = {
  GRN_POST: 'Penerimaan Barang',
  VENDOR_BILL_POST: 'Faktur Pemasok',
  VENDOR_BILL_PAYMENT: 'Pembayaran Faktur',
  DEBIT_NOTE_ISSUE: 'Nota Debit Terbit',
  FREIGHT_ALLOCATE: 'Alokasi Ongkos Kirim',
  WRITE_OFF_APPROVE: 'Pemusnahan Stok',
  STOCK_TRANSFER_COMPLETE: 'Transfer Antar-Cabang',
}

function journalEventLabel(value: string): string {
  const key = value.trim().toUpperCase()
  if (JOURNAL_EVENT_LABELS[key]) return JOURNAL_EVENT_LABELS[key]
  return key
    .toLowerCase()
    .split('_')
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(' ')
}

const CANVAS_WIDTH = 1860
const MIN_ZOOM = 0.4
const MAX_ZOOM = 2
const ZOOM_STEP = 0.15
const DRAG_THRESHOLD = 5

interface Rect {
  x: number
  y: number
  width: number
  height: number
}

interface ViewState {
  zoom: number
  x: number
  y: number
}

interface EdgePath extends LineageEdge {
  path: string
}

const RELATION_STYLES: Record<LineageRelationType, { color: string; dash?: string; label: string }> = {
  PROCUREMENT: { color: '#2563EB', label: 'Alur Pengadaan' },
  INTERNAL_TRANSFER: { color: '#047857', dash: '6 4', label: 'Transfer Internal' },
  BILLING: { color: '#7C3AED', label: 'Penagihan' },
  WASTE_OR_RETURN: { color: '#D97706', dash: '5 4', label: 'Limbah & Retur' },
}

function clampZoom(value: number): number {
  return Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, Math.round(value * 100) / 100))
}

function sanitizeFileName(value: string): string {
  return value.replace(/[^A-Za-z0-9-]+/g, '-').replace(/-+/g, '-').replace(/^-|-$/g, '') || 'dokumen'
}

function nextFrame(): Promise<void> {
  return new Promise((resolve) => {
    window.requestAnimationFrame(() => window.requestAnimationFrame(() => resolve()))
  })
}

export interface LineageSwimlaneGraphProps {
  result: LineageResult
  onFocusDocument: (document: LineageDocument) => void
}

export function LineageSwimlaneGraph({ result, onFocusDocument }: LineageSwimlaneGraphProps) {
  const toast = useToast()
  const viewportRef = useRef<HTMLDivElement | null>(null)
  const canvasRef = useRef<HTMLDivElement | null>(null)
  const cardRefs = useRef<Map<string, HTMLElement>>(new Map())
  const dragState = useRef<{ startX: number; startY: number; originX: number; originY: number; moved: boolean } | null>(null)

  const [view, setView] = useState<ViewState>({ zoom: 1, x: 0, y: 0 })
  const [layout, setLayout] = useState<Record<string, Rect>>({})
  const [hoverKey, setHoverKey] = useState<string | null>(null)
  const [selectedKey, setSelectedKey] = useState<string | null>(null)
  const [dragging, setDragging] = useState(false)
  const [exportOpen, setExportOpen] = useState(false)
  const [capturing, setCapturing] = useState(false)
  const [exporting, setExporting] = useState(false)

  const documents = useMemo(() => result.lanes.flatMap((lane) => lane.documents), [result.lanes])
  const selectedDocument = useMemo(
    () => documents.find((document) => document.node_key === selectedKey) ?? null,
    [documents, selectedKey],
  )
  const activeKey = hoverKey ?? selectedKey

  const relatedKeys = useMemo(() => {
    if (!activeKey) return null
    const keys = new Set<string>([activeKey])
    for (const edge of result.edges) {
      if (edge.from_id === activeKey) keys.add(edge.to_id)
      if (edge.to_id === activeKey) keys.add(edge.from_id)
    }
    return keys
  }, [activeKey, result.edges])

  const selectedJournalSummaries = useMemo(() => {
    if (!selectedDocument) return []
    return (result.journal_entries ?? []).filter(
      (entry) =>
        entry.source_document_id === selectedDocument.document_id ||
        entry.linked_document_id === selectedDocument.document_id,
    )
  }, [result.journal_entries, selectedDocument])

  useEffect(() => {
    setSelectedKey(null)
    setHoverKey(null)
  }, [result.focal_node.document_id])

  const measure = useCallback(() => {
    const canvas = canvasRef.current
    if (!canvas) return
    const canvasRect = canvas.getBoundingClientRect()
    const next: Record<string, Rect> = {}
    cardRefs.current.forEach((element, key) => {
      const rect = element.getBoundingClientRect()
      next[key] = {
        x: (rect.left - canvasRect.left) / view.zoom,
        y: (rect.top - canvasRect.top) / view.zoom,
        width: rect.width / view.zoom,
        height: rect.height / view.zoom,
      }
    })
    setLayout(next)
  }, [view.zoom])

  useLayoutEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) return
    let frame = 0
    const run = () => {
      window.cancelAnimationFrame(frame)
      frame = window.requestAnimationFrame(measure)
    }
    run()
    const observer = new ResizeObserver(run)
    observer.observe(canvas)
    cardRefs.current.forEach((element) => observer.observe(element))
    void document.fonts?.ready.then(run)
    return () => {
      window.cancelAnimationFrame(frame)
      observer.disconnect()
    }
  }, [measure, result])

  const edgePaths = useMemo<EdgePath[]>(() => {
    const paths: EdgePath[] = []
    for (const edge of result.edges) {
      const from = layout[edge.from_id]
      const to = layout[edge.to_id]
      if (!from || !to) continue
      const fromCenterX = from.x + from.width / 2
      const toCenterX = to.x + to.width / 2
      const sameColumn = Math.abs(fromCenterX - toCenterX) < 40

      let path = ''
      if (sameColumn) {
        const downward = to.y >= from.y
        const startX = fromCenterX
        const startY = downward ? from.y + from.height : from.y
        const endX = toCenterX
        const endY = downward ? to.y : to.y + to.height
        const bend = Math.max(28, Math.abs(endY - startY) * 0.45) * (downward ? 1 : -1)
        path = `M ${startX} ${startY} C ${startX} ${startY + bend}, ${endX} ${endY - bend}, ${endX} ${endY}`
      } else {
        const toRight = to.x > from.x
        const startX = toRight ? from.x + from.width : from.x
        const startY = from.y + from.height / 2
        const endX = toRight ? to.x : to.x + to.width
        const endY = to.y + to.height / 2
        const bend = Math.max(40, Math.abs(endX - startX) * 0.5) * (toRight ? 1 : -1)
        path = `M ${startX} ${startY} C ${startX + bend} ${startY}, ${endX - bend} ${endY}, ${endX} ${endY}`
      }
      paths.push({ ...edge, path })
    }
    return paths
  }, [layout, result.edges])

  useEffect(() => {
    const viewport = viewportRef.current
    if (!viewport) return
    const handleWheel = (event: WheelEvent) => {
      event.preventDefault()
      const rect = viewport.getBoundingClientRect()
      const pointerX = event.clientX - rect.left
      const pointerY = event.clientY - rect.top
      setView((current) => {
        const zoom = clampZoom(current.zoom + (event.deltaY < 0 ? ZOOM_STEP : -ZOOM_STEP))
        if (zoom === current.zoom) return current
        const ratio = zoom / current.zoom
        return {
          zoom,
          x: pointerX - (pointerX - current.x) * ratio,
          y: pointerY - (pointerY - current.y) * ratio,
        }
      })
    }
    viewport.addEventListener('wheel', handleWheel, { passive: false })
    return () => viewport.removeEventListener('wheel', handleWheel)
  }, [])

  const fitToScreen = () => {
    const viewport = viewportRef.current
    if (!viewport) return
    const zoom = clampZoom((viewport.clientWidth - 32) / CANVAS_WIDTH)
    setView({ zoom, x: 0, y: 0 })
  }

  const resetPosition = () => setView({ zoom: 1, x: 0, y: 0 })

  const handlePointerDown = (event: ReactPointerEvent<HTMLDivElement>) => {
    if (event.button !== 0) return
    const target = event.target as HTMLElement
    if (target.closest('[data-dag-card="true"], button, a, input, select, [role="menu"]')) return
    dragState.current = {
      startX: event.clientX,
      startY: event.clientY,
      originX: view.x,
      originY: view.y,
      moved: false,
    }
    event.currentTarget.setPointerCapture(event.pointerId)
  }

  const handlePointerMove = (event: ReactPointerEvent<HTMLDivElement>) => {
    const drag = dragState.current
    if (!drag) return
    const deltaX = event.clientX - drag.startX
    const deltaY = event.clientY - drag.startY
    if (!drag.moved && Math.hypot(deltaX, deltaY) <= DRAG_THRESHOLD) return
    drag.moved = true
    setDragging(true)
    setView((current) => ({ ...current, x: drag.originX + deltaX, y: drag.originY + deltaY }))
  }

  const endDrag = () => {
    dragState.current = null
    setDragging(false)
  }

  const exportImage = async (format: 'png' | 'jpeg') => {
    if (!canvasRef.current || exporting) return
    setExporting(true)
    setExportOpen(false)
    try {
      setCapturing(true)
      await nextFrame()
      const canvas = canvasRef.current
      if (!canvas) return
      const options = {
        pixelRatio: 2,
        backgroundColor: '#FFFFFF',
        width: canvas.scrollWidth,
        height: canvas.scrollHeight,
        cacheBust: true,
      }
      const dataUrl = format === 'png' ? await toPng(canvas, options) : await toJpeg(canvas, options)
      const download = document.createElement('a')
      download.download = `alur-dokumen-${sanitizeFileName(result.focal_node.document_number)}.${format === 'png' ? 'png' : 'jpg'}`
      download.href = dataUrl
      download.click()
      toast.success('Gambar visualisasi berhasil diunduh')
    } catch {
      toast.error('Gagal mengunduh gambar visualisasi')
    } finally {
      setCapturing(false)
      setExporting(false)
    }
  }

  const registerCard = (key: string) => (element: HTMLElement | null) => {
    if (element) cardRefs.current.set(key, element)
    else cardRefs.current.delete(key)
  }

  const statusTone = result.summary.three_way_match_status
  const bannerTone =
    statusTone === 'MATCHED'
      ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
      : statusTone === 'DISCREPANCY'
        ? 'border-amber-500/40 bg-amber-500/10 text-amber-700 dark:text-amber-300'
        : 'border-[var(--border-card)] bg-[var(--bg-muted)] text-[var(--text-secondary)]'
  const bannerLabel =
    statusTone === 'MATCHED'
      ? `Cocok ${result.summary.match_percentage}%`
      : statusTone === 'DISCREPANCY'
        ? `Selisih · Kecocokan ${result.summary.match_percentage}%`
        : `Menunggu Faktur · Kecocokan ${result.summary.match_percentage}%`

  return (
    <section
      aria-label="Peta Alur Dokumen Terpadu"
      className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)]"
    >
      <header className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-card)] bg-[var(--bg-muted)]/40 px-4 py-3">
        <div className="min-w-0">
          <h2 className="flex items-center gap-2 text-sm font-bold text-[var(--text-primary)]">
            <Move className="h-4 w-4 text-[var(--primary)]" />
            Rantai Dokumen Delapan Tahap
          </h2>
          <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">
            Seret kanvas untuk menggeser, gulir untuk memperbesar, lalu pilih dokumen untuk menyorot jalurnya.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="flex flex-wrap items-center gap-2 rounded-full border border-[var(--border-card)] bg-[var(--bg-surface)] px-3 py-1.5">
            {(Object.keys(RELATION_STYLES) as LineageRelationType[]).map((relation) => (
              <span key={relation} className="inline-flex items-center gap-1.5 text-[10px] font-semibold text-[var(--text-secondary)]">
                <span
                  aria-hidden="true"
                  className="inline-block h-0.5 w-4 rounded-full"
                  style={{
                    backgroundColor: RELATION_STYLES[relation].color,
                    backgroundImage: RELATION_STYLES[relation].dash
                      ? `repeating-linear-gradient(90deg, ${RELATION_STYLES[relation].color} 0 4px, transparent 4px 7px)`
                      : undefined,
                  }}
                />
                {RELATION_STYLES[relation].label}
              </span>
            ))}
          </div>

          <div className="flex items-center gap-1 rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-1">
            <button
              type="button"
              aria-label="Perkecil tampilan"
              onClick={() => setView((current) => ({ ...current, zoom: clampZoom(current.zoom - ZOOM_STEP) }))}
              className="rounded-lg p-1.5 text-[var(--text-secondary)] transition hover:bg-[var(--bg-muted)] hover:text-[var(--primary)]"
            >
              <Minus className="h-3.5 w-3.5" />
            </button>
            <span
              data-testid="zoom-indicator"
              className="min-w-[3.25rem] text-center font-mono text-[11px] font-semibold tabular-nums text-[var(--text-primary)]"
            >
              {Math.round(view.zoom * 100)}%
            </span>
            <button
              type="button"
              aria-label="Perbesar tampilan"
              onClick={() => setView((current) => ({ ...current, zoom: clampZoom(current.zoom + ZOOM_STEP) }))}
              className="rounded-lg p-1.5 text-[var(--text-secondary)] transition hover:bg-[var(--bg-muted)] hover:text-[var(--primary)]"
            >
              <Plus className="h-3.5 w-3.5" />
            </button>
          </div>

          <button
            type="button"
            onClick={fitToScreen}
            className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-2.5 py-2 text-[11px] font-semibold text-[var(--text-secondary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)]"
          >
            <Maximize2 className="h-3.5 w-3.5" />
            Sesuaikan Layar
          </button>
          <button
            type="button"
            onClick={resetPosition}
            className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-2.5 py-2 text-[11px] font-semibold text-[var(--text-secondary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)]"
          >
            <RotateCcw className="h-3.5 w-3.5" />
            Atur Ulang Posisi
          </button>

          <div className="relative">
            <button
              type="button"
              aria-haspopup="menu"
              aria-expanded={exportOpen}
              onClick={() => setExportOpen((open) => !open)}
              disabled={exporting}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--primary)] px-3 py-2 text-[11px] font-semibold text-white transition hover:bg-[var(--primary-hover)] disabled:opacity-60"
            >
              <Download className="h-3.5 w-3.5" />
              {exporting ? 'Menyiapkan...' : 'Unduh Gambar'}
              <ChevronDown className="h-3 w-3" />
            </button>
            {exportOpen ? (
              <div
                role="menu"
                aria-label="Pilihan format unduhan"
                className="absolute right-0 z-50 mt-1 w-44 overflow-hidden rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xl"
              >
                <button
                  type="button"
                  role="menuitem"
                  onClick={() => void exportImage('png')}
                  className="flex w-full items-center gap-2 px-3 py-2 text-left text-[11px] font-semibold text-[var(--text-primary)] transition hover:bg-[var(--bg-muted)]"
                >
                  <ImageIcon className="h-3.5 w-3.5 text-[var(--primary)]" />
                  Unduh sebagai PNG
                </button>
                <button
                  type="button"
                  role="menuitem"
                  onClick={() => void exportImage('jpeg')}
                  className="flex w-full items-center gap-2 border-t border-[var(--border-card)] px-3 py-2 text-left text-[11px] font-semibold text-[var(--text-primary)] transition hover:bg-[var(--bg-muted)]"
                >
                  <ImageIcon className="h-3.5 w-3.5 text-[var(--text-secondary)]" />
                  Unduh sebagai JPEG
                </button>
              </div>
            ) : null}
          </div>
        </div>
      </header>

      {selectedDocument ? (
        <div className="flex flex-wrap items-center gap-2 border-b border-[var(--border-card)] bg-[var(--primary-soft-bg)]/60 px-4 py-2">
          <span className="text-[11px] font-semibold text-[var(--primary-soft-text)]">
            Dokumen terpilih
          </span>
          <span className="font-mono text-[11px] font-semibold text-[var(--text-primary)]">{selectedDocument.document_number}</span>
          <Badge tone={selectedDocument.status_tone}>{selectedDocument.status_label}</Badge>
          <div className="ml-auto flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => onFocusDocument(selectedDocument)}
              className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--primary)] px-2.5 py-1.5 text-[11px] font-semibold text-[var(--primary)] transition hover:bg-[var(--primary-soft-bg)]"
            >
              <Focus className="h-3.5 w-3.5" />
              Fokus ke Dokumen Ini
            </button>
            <Link
              to={LINEAGE_DOCUMENT_PAGES[selectedDocument.document_type]}
              className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--primary)] px-2.5 py-1.5 text-[11px] font-semibold text-white transition hover:bg-[var(--primary-hover)]"
            >
              <ArrowUpRight className="h-3.5 w-3.5" />
              Buka Halaman Dokumen
            </Link>
          </div>
        </div>
      ) : null}

      <div
        ref={viewportRef}
        data-testid="lineage-canvas"
        onPointerDown={handlePointerDown}
        onPointerMove={handlePointerMove}
        onPointerUp={endDrag}
        onPointerCancel={endDrag}
        className={`relative h-[30vh] select-none overflow-hidden bg-[var(--bg-app-alt)] lg:h-[40vh] ${
          dragging ? 'cursor-grabbing' : 'cursor-grab'
        }`}
      >
        <div
          ref={canvasRef}
          style={{
            width: CANVAS_WIDTH,
            transform: capturing ? 'none' : `translate(${view.x}px, ${view.y}px) scale(${view.zoom})`,
            transformOrigin: 'top left',
          }}
          className="absolute left-0 top-0 p-5"
        >
          <div className="relative z-10 mb-4 grid grid-cols-8 gap-4">
            <div className="col-span-3" />
            <div className="col-span-3">
              <div
                data-testid="three-way-banner"
                className={`flex items-center justify-center gap-2 rounded-lg border px-3 py-2 text-center text-[10px] font-bold uppercase tracking-wider ${bannerTone}`}
              >
                <Link2 className="h-3.5 w-3.5" aria-hidden="true" />
                Three-Way Matching Triangle — {bannerLabel}
              </div>
            </div>
            <div className="col-span-2" />
          </div>

          <div className="relative z-10 grid grid-cols-8 items-start gap-4">
            {result.lanes.map((lane, index) => {
              const isAnchorStage = index === 3
              const isWasteStage = index === 7
              return (
                <div key={lane.stage_key} data-testid="lineage-lane" data-lane-key={lane.stage_key} className="flex min-w-0 flex-col gap-3">
                  <div
                    className={`rounded-lg border px-2 py-1.5 text-center ${
                      isAnchorStage
                        ? 'border-[var(--primary)] bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]'
                        : isWasteStage
                          ? 'border-[var(--border-card)] bg-[var(--bg-muted)] text-[var(--text-secondary)]'
                          : 'border-[var(--border-card)] bg-[var(--bg-surface)] text-[var(--text-secondary)]'
                    }`}
                  >
                    <p className="text-[10px] font-bold uppercase tracking-wider">
                      {index + 1}. {lane.title}
                    </p>
                    <p className="mt-0.5 text-[9px] leading-tight opacity-80">{lane.subtitle}</p>
                  </div>

                  <div className="flex flex-col gap-2.5">
                    {lane.documents.length === 0 ? (
                      <div className="rounded-lg border border-dashed border-[var(--border-card)] px-2 py-4 text-center text-[10px] text-[var(--text-secondary)]">
                        Tidak ada dokumen
                      </div>
                    ) : (
                      lane.documents.map((document) => {
                        const isActive = activeKey === document.node_key
                        const isDimmed = relatedKeys ? !relatedKeys.has(document.node_key) : false
                        return (
                          <article
                            key={document.node_key}
                            ref={registerCard(document.node_key)}
                            data-dag-card="true"
                            data-node-key={document.node_key}
                            data-document-number={document.document_number}
                            role="button"
                            tabIndex={0}
                            aria-label={`Dokumen ${document.document_number} ${document.document_type_label}`}
                            onClick={() => setSelectedKey(document.node_key)}
                            onMouseEnter={() => setHoverKey(document.node_key)}
                            onMouseLeave={() => setHoverKey(null)}
                            onFocus={() => setHoverKey(document.node_key)}
                            onBlur={() => setHoverKey(null)}
                            onKeyDown={(event) => {
                              if (event.key === 'Enter' || event.key === ' ') {
                                event.preventDefault()
                                setSelectedKey(document.node_key)
                              }
                            }}
                            className={`flex cursor-pointer flex-col gap-1.5 rounded-xl border bg-[var(--bg-surface)] p-2.5 text-left transition ${
                              document.is_focal
                                ? 'border-blue-600 ring-2 ring-blue-600'
                                : selectedKey === document.node_key
                                  ? 'border-[var(--primary)] ring-1 ring-[var(--primary)]'
                                  : isActive
                                    ? 'border-[var(--primary)]'
                                    : 'border-[var(--border-card)]'
                            } ${isDimmed ? 'opacity-40' : 'opacity-100'} hover:border-blue-600`}
                          >
                            <div className="flex items-start justify-between gap-1">
                              <span className="font-mono text-[11px] font-semibold leading-tight text-[var(--text-primary)]">
                                {document.document_number}
                              </span>
                              <Badge tone={document.status_tone}>{document.status_label}</Badge>
                            </div>

                            {document.badge ? (
                              <span className="inline-flex w-fit items-center rounded-full bg-[var(--primary-soft-bg)] px-1.5 py-0.5 text-[9px] font-semibold text-[var(--primary-soft-text)]">
                                {document.badge}
                              </span>
                            ) : null}

                            <p className="line-clamp-2 text-[10px] leading-snug text-[var(--text-secondary)]">
                              {document.description || document.counterparty_name || 'Tanpa keterangan'}
                            </p>

                            {document.paired_document_number ? (
                              <span className="inline-flex items-center gap-1 text-[9px] font-semibold text-[var(--text-secondary)]">
                                <Link2 className="h-2.5 w-2.5" aria-hidden="true" />
                                Berpasangan dengan {document.paired_document_number}
                              </span>
                            ) : null}

                            {document.delivery_sequence > 1 ? (
                              <span className="text-[9px] text-[var(--text-secondary)]">Pengiriman ke-{document.delivery_sequence}</span>
                            ) : null}

                            <div className="mt-0.5 flex items-center justify-between gap-1 border-t border-[var(--border-card)] pt-1.5 text-[9px] text-[var(--text-secondary)]">
                              <span className="truncate">
                                {document.document_date ? formatDate(document.document_date) : 'Tanpa tanggal'}
                              </span>
                              {Number(document.total_amount) > 0 ? (
                                <span className="shrink-0 font-mono font-semibold tabular-nums text-[var(--text-primary)]">
                                  {formatRupiah(Number(document.total_amount))}
                                </span>
                              ) : null}
                            </div>

                            {document.is_focal ? (
                              <span className="text-[9px] font-bold uppercase tracking-wide text-blue-600">Dokumen sumber</span>
                            ) : null}
                          </article>
                        )
                      })
                    )}
                  </div>
                </div>
              )
            })}
          </div>

          <svg
            aria-hidden="true"
            className="pointer-events-none absolute inset-0 z-0 h-full w-full"
          >
            {edgePaths.map((edge) => {
              const style = RELATION_STYLES[edge.relation_type] ?? RELATION_STYLES.PROCUREMENT
              const isActiveEdge =
                !activeKey || edge.from_id === activeKey || edge.to_id === activeKey
              return (
                <path
                  key={`${edge.from_id}-${edge.to_id}`}
                  d={edge.path}
                  fill="none"
                  stroke={style.color}
                  strokeWidth={isActiveEdge && activeKey ? 2.2 : 1.5}
                  strokeDasharray={style.dash}
                  opacity={isActiveEdge ? 0.9 : 0.12}
                  strokeLinecap="round"
                />
              )
            })}
          </svg>
        </div>
      </div>

      {selectedDocument ? (
        <div className="border-b border-[var(--border-card)] bg-[var(--bg-surface)] px-4 py-3">
          <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_minmax(0,2fr)] lg:items-start">
            <div className="min-w-0">
              <p className="text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                Detail Kartu Dokumen
              </p>
              <p className="mt-1 text-sm font-bold text-[var(--text-primary)]">
                {selectedDocument.document_type_label}
              </p>
              <p className="font-mono text-xs font-semibold text-[var(--primary)]">
                {selectedDocument.document_number}
              </p>
              <div className="mt-2 flex flex-wrap items-center gap-1.5">
                <Badge tone={selectedDocument.status_tone}>{selectedDocument.status_label}</Badge>
                {selectedDocument.badge ? <Badge tone="info">{selectedDocument.badge}</Badge> : null}
                {selectedDocument.is_focal ? <Badge tone="primary">Dokumen Sumber</Badge> : null}
              </div>
              <dl className="mt-3 grid grid-cols-2 gap-x-4 gap-y-2 text-[11px]">
                <div className="min-w-0">
                  <dt className="text-[9px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Pihak Terkait</dt>
                  <dd className="mt-0.5 break-words font-semibold text-[var(--text-primary)]">
                    {selectedDocument.counterparty_name || '-'}
                  </dd>
                </div>
                <div className="min-w-0">
                  <dt className="text-[9px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Cabang</dt>
                  <dd className="mt-0.5 break-words font-semibold text-[var(--text-primary)]">
                    {selectedDocument.outlet_name || '-'}
                  </dd>
                </div>
                <div className="min-w-0">
                  <dt className="text-[9px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Tanggal Dokumen</dt>
                  <dd className="mt-0.5 font-semibold text-[var(--text-primary)]">
                    {selectedDocument.document_date ? formatDate(selectedDocument.document_date) : '-'}
                  </dd>
                </div>
                <div className="min-w-0">
                  <dt className="text-[9px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">Nilai Dokumen</dt>
                  <dd className="mt-0.5 font-mono font-semibold text-[var(--text-primary)]">
                    {Number(selectedDocument.total_amount) > 0 ? formatRupiah(Number(selectedDocument.total_amount)) : '-'}
                  </dd>
                </div>
              </dl>
              {selectedDocument.description ? (
                <p className="mt-2 text-[11px] leading-relaxed text-[var(--text-secondary)]">
                  {selectedDocument.description}
                </p>
              ) : null}

              <PermissionGuard permission="accounting:journal:read">
                {selectedJournalSummaries.length > 0 ? (
                  <div className="mt-3 rounded-lg border border-[var(--border-card)] bg-[var(--bg-muted)]/30 p-2.5">
                    <p className="text-[9px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                      Ringkasan Jurnal ({selectedJournalSummaries.length})
                    </p>
                    <ul className="mt-1.5 space-y-1">
                      {selectedJournalSummaries.map((entry) => (
                        <li key={entry.id} className="flex flex-wrap items-center gap-x-2 gap-y-1 text-[10px]">
                          <span className="font-mono font-semibold text-[var(--text-primary)]">{entry.journal_number}</span>
                          <span className="text-[var(--text-secondary)]">{journalEventLabel(entry.event_type)}</span>
                          <span className="ml-auto font-mono font-semibold tabular-nums text-[var(--text-primary)]">
                            {formatRupiah(Number(entry.total_debit_amount))}
                          </span>
                          {entry.is_reversed ? <Badge tone="danger">Telah Dibalik</Badge> : null}
                          <DocumentActionMenu
                            docType="JOURNAL_ENTRY"
                            sourceRef={entry.id}
                            documentNumber={entry.journal_number}
                            variant="ghost"
                            menuPosition="bottom"
                          />
                        </li>
                      ))}
                    </ul>
                  </div>
                ) : null}
              </PermissionGuard>
            </div>

            <PermissionGuard permission="accounting:journal:read">
              <JournalEntriesPanel
                documentType={selectedDocument.document_type}
                documentId={selectedDocument.document_id}
              />
            </PermissionGuard>
          </div>
        </div>
      ) : null}

      <footer className="flex flex-wrap items-center gap-x-4 gap-y-1 border-t border-[var(--border-card)] px-4 py-2 text-[10px] text-[var(--text-secondary)]">
        <span className="font-semibold text-[var(--text-primary)]">{documents.length} dokumen</span>
        <span>{result.edges.length} relasi</span>
        <span className="inline-flex items-center gap-1">
          <Maximize2 className="h-3 w-3" />
          Zoom 40%–200%
        </span>
        <span className="ml-auto">Klik kartu untuk menyorot jalur dan membuka aksi dokumen.</span>
      </footer>
    </section>
  )
}
