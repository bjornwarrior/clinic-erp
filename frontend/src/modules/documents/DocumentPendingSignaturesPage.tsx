import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ChevronLeft,
  ChevronRight,
  Clock,
  Eye,
  FileText,
  Inbox,
  Loader2,
  RefreshCw,
  Search,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { extractErrorMessage } from '../../api/client'
import {
  Alert,
  Badge,
  Button,
  EmptyState,
  Field,
  LoadingBlock,
  PageHeader,
  SectionCard,
  SelectInput,
  StatCard,
  TextInput,
} from '../catalog/ui'
import { formatDateTime } from '../catalog/format'
import { DocumentPreviewModal } from './DocumentPreviewModal'
import { documentsApi } from './api'
import { DOCUMENT_MODULE_LABELS, DOCUMENT_TYPE_OPTIONS, documentModuleLabel } from './format'
import type { PendingSignatureItem } from './types'

const PAGE_SIZE = 15

function useDebouncedValue<T>(value: T, delayMs = 300): T {
  const [debounced, setDebounced] = useState(value)
  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(value), delayMs)
    return () => window.clearTimeout(timer)
  }, [value, delayMs])
  return debounced
}

interface SelectedDocument {
  docType: string
  sourceRef: string
  documentNumber: string
}

export function DocumentPendingSignaturesPage() {
  const queryClient = useQueryClient()
  const [page, setPage] = useState(1)
  const [moduleFilter, setModuleFilter] = useState('')
  const [docTypeFilter, setDocTypeFilter] = useState('')
  const [search, setSearch] = useState('')
  const debouncedSearch = useDebouncedValue(search, 300)
  const [selectedDocument, setSelectedDocument] = useState<SelectedDocument | null>(null)

  const params = useMemo(
    () => ({
      q: debouncedSearch.trim() || undefined,
      module: moduleFilter || undefined,
      doc_type: docTypeFilter || undefined,
      page,
      limit: PAGE_SIZE,
    }),
    [debouncedSearch, moduleFilter, docTypeFilter, page],
  )

  const inboxQuery = useQuery({
    queryKey: ['document-pending-signatures', params],
    queryFn: () => documentsApi.pendingSignatures(params),
    staleTime: 15_000,
  })

  const items = inboxQuery.data?.items ?? []
  const meta = inboxQuery.data?.meta ?? null
  const summary = meta?.summary
  const totalItems = meta?.total_items ?? meta?.total ?? items.length
  const totalPages = Math.max(1, (meta?.total_pages ?? Math.ceil(totalItems / PAGE_SIZE)) || 1)
  const currentPage = meta?.page ?? page

  useEffect(() => {
    if (currentPage > totalPages && totalPages >= 1) {
      setPage(totalPages)
    }
  }, [currentPage, totalPages])

  const docTypeOptions = useMemo(() => {
    const list = DOCUMENT_TYPE_OPTIONS.filter((opt) => !moduleFilter || opt.module === moduleFilter)
    return [...list].sort((a, b) => a.label.localeCompare(b.label))
  }, [moduleFilter])

  const hasActiveFilter = Boolean(moduleFilter || docTypeFilter || search.trim())

  const resetFilters = () => {
    setModuleFilter('')
    setDocTypeFilter('')
    setSearch('')
    setPage(1)
  }

  const openDocument = (item: PendingSignatureItem) => {
    setSelectedDocument({
      docType: item.document_type_code,
      sourceRef: item.source_document_ref,
      documentNumber: item.document_number,
    })
  }

  const closeDocument = () => {
    setSelectedDocument(null)
    void queryClient.invalidateQueries({ queryKey: ['document-pending-signatures'] })
  }

  const moduleOptions = Object.entries(DOCUMENT_MODULE_LABELS).sort((a, b) => a[1].localeCompare(b[1]))

  return (
    <div className="min-w-0 space-y-5">
      <PageHeader
        eyebrow="Dokumen Digital"
        title="Tanda Tangan Saya"
        description="Daftar slot dokumen yang ditugaskan kepada akun Anda dan masih menunggu konfirmasi atau penolakan tanda tangan."
        actions={
          <Button
            variant="secondary"
            disabled={inboxQuery.isFetching}
            onClick={() => void inboxQuery.refetch()}
          >
            {inboxQuery.isFetching ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <RefreshCw className="h-3.5 w-3.5" />
            )}
            Muat Ulang
          </Button>
        }
      />

      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        <StatCard
          label="Total Menunggu"
          value={String(summary?.pending_count ?? totalItems)}
          subtext="Slot ditugaskan ke Anda"
          tone="info"
        />
        <StatCard
          label="Wajib Ditandatangani"
          value={String(summary?.required_count ?? 0)}
          subtext="Slot wajib"
          tone="warning"
        />
        <StatCard
          label="Opsional"
          value={String(summary?.optional_count ?? 0)}
          subtext="Slot opsional"
          tone="neutral"
        />
      </div>

      <SectionCard>
        <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
          <div className="lg:col-span-4">
            <Field label="Cari Dokumen" htmlFor="pending-search">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
                <TextInput
                  id="pending-search"
                  value={search}
                  onChange={(event) => {
                    setSearch(event.target.value)
                    setPage(1)
                  }}
                  placeholder="Cari nomor dokumen, tipe, atau slot..."
                  className="pl-10 pr-9"
                />
                {inboxQuery.isFetching ? (
                  <Loader2 className="pointer-events-none absolute right-3 top-1/2 h-4 w-4 -translate-y-1/2 animate-spin text-[var(--primary)]" />
                ) : null}
              </div>
            </Field>
          </div>
          <div className="lg:col-span-3">
            <Field label="Modul" htmlFor="pending-module">
              <SelectInput
                id="pending-module"
                value={moduleFilter}
                onChange={(event) => {
                  setModuleFilter(event.target.value)
                  setDocTypeFilter('')
                  setPage(1)
                }}
              >
                <option value="">Semua modul</option>
                {moduleOptions.map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-3">
            <Field label="Tipe Dokumen" htmlFor="pending-doc-type">
              <SelectInput
                id="pending-doc-type"
                value={docTypeFilter}
                onChange={(event) => {
                  setDocTypeFilter(event.target.value)
                  setPage(1)
                }}
              >
                <option value="">Semua tipe dokumen</option>
                {docTypeOptions.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </SelectInput>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <Button
              variant="secondary"
              className="w-full"
              disabled={!hasActiveFilter}
              onClick={resetFilters}
            >
              Reset Filter
            </Button>
          </div>
        </div>
      </SectionCard>

      {inboxQuery.isLoading ? (
        <LoadingBlock label="Memuat inbox tanda tangan..." />
      ) : inboxQuery.isError ? (
        <Alert tone="error">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <span>{extractErrorMessage(inboxQuery.error, 'Gagal memuat inbox tanda tangan.')}</span>
            <Button variant="secondary" onClick={() => void inboxQuery.refetch()}>
              Coba Lagi
            </Button>
          </div>
        </Alert>
      ) : items.length === 0 ? (
        <EmptyState
          icon={Inbox}
          title={hasActiveFilter ? 'Tidak ada dokumen yang cocok dengan filter' : 'Belum ada tanda tangan yang menunggu'}
          description={
            hasActiveFilter
              ? 'Ubah kata kunci atau filter modul/tipe dokumen untuk melihat antrean tanda tangan lainnya.'
              : 'Saat operator menugaskan Anda sebagai penanda tangan pada snapshot dokumen resmi, dokumen tersebut akan muncul di sini.'
          }
          action={
            hasActiveFilter ? (
              <Button variant="secondary" onClick={resetFilters}>
                Reset Filter
              </Button>
            ) : undefined
          }
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <table className="w-full table-fixed text-left text-xs">
            <caption className="sr-only">Daftar slot dokumen yang menunggu tanda tangan Anda</caption>
            <thead>
              <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/40 text-[11px] uppercase tracking-wider text-[var(--text-secondary)]">
                <th scope="col" className="w-[46%] px-4 py-3 font-semibold md:w-[32%]">
                  Dokumen
                </th>
                <th scope="col" className="hidden px-4 py-3 font-semibold md:table-cell md:w-[26%]">
                  Slot Penanda Tangan
                </th>
                <th scope="col" className="hidden px-4 py-3 font-semibold lg:table-cell lg:w-[20%]">
                  Perusahaan / Cabang
                </th>
                <th scope="col" className="hidden px-4 py-3 font-semibold xl:table-cell xl:w-[12%]">
                  Diterbitkan
                </th>
                <th scope="col" className="w-[32%] px-4 py-3 text-right font-semibold md:w-[22%]">
                  Aksi
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border-card)]">
              {items.map((item) => (
                <tr
                  key={`${item.snapshot_id}-${item.slot_key}`}
                  data-testid={`pending-signature-row-${item.snapshot_id}-${item.slot_key}`}
                  className="align-top"
                >
                  <td className="min-w-0 px-4 py-3">
                    <p className="break-words font-semibold text-[var(--text-primary)]">
                      {item.document_type_name}
                    </p>
                    <p className="mt-0.5 break-all font-mono text-[11px] text-[var(--text-secondary)]">
                      {item.document_number}
                    </p>
                    <div className="mt-1 flex flex-wrap items-center gap-1.5">
                      <Badge tone="info">{documentModuleLabel(item.module)}</Badge>
                      <Badge tone={item.is_required ? 'warning' : 'neutral'}>
                        {item.is_required ? 'Wajib' : 'Opsional'}
                      </Badge>
                    </div>
                    <div className="mt-1.5 space-y-0.5 text-[11px] text-[var(--text-secondary)] md:hidden">
                      <p className="font-semibold text-[var(--text-primary)]">{item.slot_label}</p>
                      <p>{item.signer_name || 'Nama penanda tangan belum tersedia'}</p>
                      {item.signer_role ? <p>{item.signer_role}</p> : null}
                      <p>
                        {[item.company_name, item.outlet_name].filter(Boolean).join(' · ') || '-'}
                      </p>
                    </div>
                  </td>
                  <td className="hidden min-w-0 px-4 py-3 md:table-cell">
                    <p className="break-words font-semibold text-[var(--text-primary)]">{item.slot_label}</p>
                    <p className="mt-0.5 break-words text-[11px] text-[var(--text-secondary)]">
                      {item.signer_name || 'Nama penanda tangan belum tersedia'}
                    </p>
                    {item.signer_role ? (
                      <p className="mt-0.5 break-words text-[11px] text-[var(--text-secondary)]">
                        {item.signer_role}
                      </p>
                    ) : null}
                  </td>
                  <td className="hidden min-w-0 px-4 py-3 lg:table-cell">
                    <p className="break-words text-[var(--text-primary)]">{item.company_name || '-'}</p>
                    <p className="mt-0.5 break-words text-[11px] text-[var(--text-secondary)]">
                      {item.outlet_name || '-'}
                    </p>
                  </td>
                  <td className="hidden px-4 py-3 text-[11px] text-[var(--text-secondary)] xl:table-cell">
                    <span className="inline-flex items-center gap-1">
                      <Clock className="h-3 w-3 shrink-0" />
                      <span className="break-words">{formatDateTime(item.issued_at)}</span>
                    </span>
                  </td>
                  <td className="px-4 py-3 text-right">
                    <Button
                      variant="primary"
                      className="w-full sm:w-auto"
                      data-testid={`open-pending-signature-${item.snapshot_id}-${item.slot_key}`}
                      onClick={() => openDocument(item)}
                    >
                      <Eye className="h-3.5 w-3.5" />
                      Lihat &amp; Tanda Tangani
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>

          <div className="flex flex-col items-center justify-between gap-3 border-t border-[var(--border-card)] px-4 py-3 text-xs text-[var(--text-secondary)] sm:flex-row">
            <p>
              Menampilkan halaman{' '}
              <span className="font-semibold text-[var(--text-primary)]">{currentPage}</span> dari{' '}
              <span className="font-semibold text-[var(--text-primary)]">{totalPages}</span> — total{' '}
              <span className="font-semibold text-[var(--text-primary)]">{totalItems}</span> data
            </p>
            <div className="flex items-center gap-2">
              <Button
                variant="secondary"
                disabled={currentPage <= 1}
                onClick={() => setPage((prev) => Math.max(1, prev - 1))}
              >
                <ChevronLeft className="h-4 w-4" />
                Sebelumnya
              </Button>
              <Button
                variant="secondary"
                disabled={currentPage >= totalPages}
                onClick={() => setPage((prev) => Math.min(totalPages, prev + 1))}
              >
                Berikutnya
                <ChevronRight className="h-4 w-4" />
              </Button>
            </div>
          </div>
        </div>
      )}

      <div className="flex items-start gap-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-muted)]/30 px-3 py-2 text-[11px] text-[var(--text-secondary)]">
        <FileText className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--primary)]" />
        <p>
          Dokumen di inbox ini hanya menampilkan metadata ringkas. Buka pratinjau untuk membaca isi dokumen
          dan menandatangani melalui mode <span className="font-semibold">Perangkat Sendiri</span>.
        </p>
      </div>

      {selectedDocument ? (
        <DocumentPreviewModal
          docType={selectedDocument.docType}
          sourceRef={selectedDocument.sourceRef}
          documentNumber={selectedDocument.documentNumber}
          onClose={closeDocument}
        />
      ) : null}
    </div>
  )
}
