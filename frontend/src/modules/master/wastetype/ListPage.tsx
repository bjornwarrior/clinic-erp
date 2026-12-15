import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Package, Pencil, Plus, Search, ShieldAlert, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { extractErrorMessage } from '../../../api/client'
import { PermissionGuard } from '../../../components/PermissionGuard'
import {
  Badge,
  Button,
  EmptyState,
  LoadingBlock,
  PageHeader,
  SelectInput,
  TabBar,
  TextInput,
} from '../../catalog/ui'
import { nextSortState, SortableHeader, type SortDirection } from '../../inventory/SortableHeader'
import { ConfirmActionModal } from '../../purchasing/components/ConfirmActionModal'
import { Pagination } from '../../purchasing/components'
import { usePurchasingToast } from '../../purchasing/components/ToastNotification'
import { wastetypeApi, wasteContainerTypeApi } from './api'
import { ContainerTypeFormModal } from './ContainerTypeFormModal'
import { HAZARD_CLASSIFICATION_OPTIONS, WASTE_CLASS_OPTIONS, WasteTypeFormModal } from './FormModal'
import type {
  ListWasteContainerTypeFilter,
  ListWasteTypeFilter,
  WasteContainerType,
  WasteType,
} from './types'

const PAGE_SIZE = 10

const WASTE_CLASS_LABELS: Record<string, string> = Object.fromEntries(
  WASTE_CLASS_OPTIONS.map((option) => [option.value, option.label]),
)

const HAZARD_LABELS: Record<string, string> = Object.fromEntries(
  HAZARD_CLASSIFICATION_OPTIONS.map((option) => [option.value, option.label]),
)

function hazardLabel(value: string): string {
  return HAZARD_LABELS[value] ?? value
}

function wasteClassLabel(value: string): string {
  return WASTE_CLASS_LABELS[value] ?? value
}

function ActiveBadge({ active }: { active: boolean }) {
  return active ? <Badge tone="success">Aktif</Badge> : <Badge tone="neutral">Nonaktif</Badge>
}

function WasteTypeTab() {
  const toast = usePurchasingToast()
  const queryClient = useQueryClient()
  const [searchInput, setSearchInput] = useState('')
  const [search, setSearch] = useState('')
  const [filterIsActive, setFilterIsActive] = useState<'true' | 'false' | ''>('')
  const [filterHazard, setFilterHazard] = useState('')
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<SortDirection | ''>('')
  const [modalOpen, setModalOpen] = useState(false)
  const [editing, setEditing] = useState<WasteType | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<WasteType | null>(null)

  const filterParams: ListWasteTypeFilter = {
    search,
    page,
    limit: PAGE_SIZE,
    sort_by: sortBy || undefined,
    sort_order: sortDir || undefined,
    is_active: filterIsActive === '' ? '' : filterIsActive === 'true',
    hazard_classification: filterHazard || undefined,
  }

  const listQuery = useQuery({
    queryKey: ['master-waste-types', search, page, filterIsActive, filterHazard, sortBy, sortDir],
    queryFn: () => wastetypeApi.list(filterParams),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => wastetypeApi.delete(id),
    onSuccess: () => {
      setDeleteTarget(null)
      toast.success('Jenis limbah B3 berhasil dihapus.')
      void queryClient.invalidateQueries({ queryKey: ['master-waste-types'] })
      void queryClient.invalidateQueries({ queryKey: ['waste-options'] })
    },
    onError: (err) => {
      setDeleteTarget(null)
      toast.error(extractErrorMessage(err, 'Gagal menghapus jenis limbah B3'))
    },
  })

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setSearchInput('')
    setSearch('')
    setFilterIsActive('')
    setFilterHazard('')
    setSortBy('')
    setSortDir('')
    setPage(1)
  }

  const meta = listQuery.data?.meta
  const items = listQuery.data?.data ?? []
  const totalPages = Math.max(1, meta?.total_pages ?? 1)
  const hasFilter = search !== '' || filterIsActive !== '' || filterHazard !== '' || sortBy !== ''

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-base font-bold text-[var(--text-primary)]">Daftar Jenis Limbah B3</h2>
          <p className="text-xs text-[var(--text-secondary)]">
            Jenis limbah aktif tersedia pada pilihan pencatatan timbulan, pemusnahan, dan manifest.
          </p>
        </div>
        <PermissionGuard permission="master:waste_type:create">
          <Button
            variant="primary"
            onClick={() => {
              setEditing(null)
              setModalOpen(true)
            }}
          >
            <Plus className="h-4 w-4" />
            Tambah Jenis Limbah
          </Button>
        </PermissionGuard>
      </div>

      <div className="grid gap-3 rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
        <div className="lg:col-span-4">
          <label htmlFor="filter-waste-type-search" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
            Cari Jenis Limbah
          </label>
          <div className="relative">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
            <TextInput
              id="filter-waste-type-search"
              value={searchInput}
              onChange={(event) => {
                const value = event.target.value
                setSearchInput(value)
                setSearch(value.trim())
                setPage(1)
              }}
              placeholder="Kode atau nama jenis limbah"
              className="pl-9"
            />
          </div>
        </div>
        <div className="lg:col-span-3">
          <label htmlFor="filter-waste-type-hazard" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
            Klasifikasi Bahaya
          </label>
          <SelectInput
            id="filter-waste-type-hazard"
            value={filterHazard}
            onChange={(event) => {
              setFilterHazard(event.target.value)
              setPage(1)
            }}
          >
            <option value="">Semua klasifikasi</option>
            {HAZARD_CLASSIFICATION_OPTIONS.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </SelectInput>
        </div>
        <div className="lg:col-span-2">
          <label htmlFor="filter-waste-type-status" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
            Status
          </label>
          <SelectInput
            id="filter-waste-type-status"
            value={filterIsActive}
            onChange={(event) => {
              setFilterIsActive(event.target.value as 'true' | 'false' | '')
              setPage(1)
            }}
          >
            <option value="">Semua status</option>
            <option value="true">Aktif</option>
            <option value="false">Nonaktif</option>
          </SelectInput>
        </div>
        <div className="flex lg:col-span-3 lg:justify-end">
          <Button variant="secondary" onClick={resetFilter} disabled={!hasFilter} className="w-full lg:w-auto">
            Reset Filter
          </Button>
        </div>
      </div>

      {listQuery.isError && (
        <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-600 dark:text-rose-400">
          {extractErrorMessage(listQuery.error, 'Gagal memuat daftar jenis limbah B3')}
        </div>
      )}

      {listQuery.isLoading ? (
        <LoadingBlock label="Memuat jenis limbah B3..." />
      ) : items.length === 0 ? (
        <EmptyState
          icon={ShieldAlert}
          title="Belum ada jenis limbah B3"
          description={hasFilter ? 'Tidak ada data yang sesuai filter. Coba ubah atau reset filter.' : 'Tambahkan jenis limbah B3 untuk dipakai pada pencatatan timbulan dan pemusnahan.'}
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                  <SortableHeader column="code" label="Kode" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="name" label="Nama Jenis Limbah" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="waste_class" label="Kelas Limbah" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="hazard_classification" label="Klasifikasi Bahaya" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="max_storage_days" label="Maks. Hari Simpan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="default_unit_code" label="Satuan Default" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="is_active" label="Status" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border-card)]">
                {items.map((item) => (
                  <tr key={item.id} className="transition hover:bg-[var(--bg-muted)]/40">
                    <td className="px-3 py-3 align-top">
                      <Badge tone="primary">{item.code}</Badge>
                    </td>
                    <td className="px-3 py-3 align-top">
                      <p className="font-semibold text-[var(--text-primary)]">{item.name}</p>
                      {item.handling_instructions ? (
                        <p className="mt-0.5 line-clamp-2 max-w-md text-xs text-[var(--text-secondary)]">
                          {item.handling_instructions}
                        </p>
                      ) : null}
                    </td>
                    <td className="px-3 py-3 align-top text-xs text-[var(--text-primary)]">
                      {wasteClassLabel(item.waste_class)}
                    </td>
                    <td className="px-3 py-3 align-top">
                      <Badge tone={item.hazard_classification === 'INFECTIOUS' ? 'danger' : 'warning'}>
                        {hazardLabel(item.hazard_classification)}
                      </Badge>
                    </td>
                    <td className="px-3 py-3 align-top text-xs text-[var(--text-primary)]">
                      {item.max_storage_days} hari
                    </td>
                    <td className="px-3 py-3 align-top text-xs text-[var(--text-primary)]">
                      {item.default_unit_code}
                    </td>
                    <td className="px-3 py-3 align-top">
                      <ActiveBadge active={item.is_active} />
                    </td>
                    <td className="px-3 py-3 align-top">
                      <div className="flex items-center justify-end gap-2">
                        <PermissionGuard permission="master:waste_type:update">
                          <Button
                            variant="secondary"
                            onClick={() => {
                              setEditing(item)
                              setModalOpen(true)
                            }}
                          >
                            <Pencil className="h-3.5 w-3.5" />
                            Ubah
                          </Button>
                        </PermissionGuard>
                        <PermissionGuard permission="master:waste_type:delete">
                          <Button variant="danger" onClick={() => setDeleteTarget(item)}>
                            <Trash2 className="h-3.5 w-3.5" />
                            Hapus
                          </Button>
                        </PermissionGuard>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <Pagination
            page={meta?.page ?? page}
            totalPages={totalPages}
            totalItems={meta?.total_items ?? items.length}
            onChange={setPage}
          />
        </div>
      )}

      {modalOpen && (
        <WasteTypeFormModal
          key={editing?.id ?? 'new'}
          item={editing}
          onClose={() => setModalOpen(false)}
          onSaved={(message) => {
            setModalOpen(false)
            toast.success(message)
            void queryClient.invalidateQueries({ queryKey: ['master-waste-types'] })
            void queryClient.invalidateQueries({ queryKey: ['waste-options'] })
          }}
        />
      )}

      {deleteTarget && (
        <ConfirmActionModal
          title="Hapus Jenis Limbah B3"
          description={`Jenis limbah ${deleteTarget.code} · ${deleteTarget.name} akan dihapus permanen. Data yang sudah dipakai transaksi tidak dapat dihapus.`}
          confirmLabel="Hapus Jenis Limbah"
          tone="danger"
          loading={deleteMutation.isPending}
          onCancel={() => setDeleteTarget(null)}
          onConfirm={() => deleteMutation.mutate(deleteTarget.id)}
        />
      )}
    </div>
  )
}

function ContainerTypeTab() {
  const toast = usePurchasingToast()
  const queryClient = useQueryClient()
  const [searchInput, setSearchInput] = useState('')
  const [search, setSearch] = useState('')
  const [filterIsActive, setFilterIsActive] = useState<'true' | 'false' | ''>('')
  const [page, setPage] = useState(1)
  const [sortBy, setSortBy] = useState('')
  const [sortDir, setSortDir] = useState<SortDirection | ''>('')
  const [modalOpen, setModalOpen] = useState(false)
  const [editing, setEditing] = useState<WasteContainerType | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<WasteContainerType | null>(null)

  const filterParams: ListWasteContainerTypeFilter = {
    search,
    page,
    limit: PAGE_SIZE,
    sort_by: sortBy || undefined,
    sort_order: sortDir || undefined,
    is_active: filterIsActive === '' ? '' : filterIsActive === 'true',
  }

  const listQuery = useQuery({
    queryKey: ['master-waste-container-types', search, page, filterIsActive, sortBy, sortDir],
    queryFn: () => wasteContainerTypeApi.list(filterParams),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => wasteContainerTypeApi.delete(id),
    onSuccess: () => {
      setDeleteTarget(null)
      toast.success('Kemasan TPS berhasil dihapus.')
      void queryClient.invalidateQueries({ queryKey: ['master-waste-container-types'] })
      void queryClient.invalidateQueries({ queryKey: ['waste-options'] })
    },
    onError: (err) => {
      setDeleteTarget(null)
      toast.error(extractErrorMessage(err, 'Gagal menghapus kemasan TPS'))
    },
  })

  const changeSort = (column: string) => {
    const next = nextSortState(sortBy, sortDir, column)
    setSortBy(next.sortBy)
    setSortDir(next.sortDir)
    setPage(1)
  }

  const resetFilter = () => {
    setSearchInput('')
    setSearch('')
    setFilterIsActive('')
    setSortBy('')
    setSortDir('')
    setPage(1)
  }

  const meta = listQuery.data?.meta
  const items = listQuery.data?.data ?? []
  const totalPages = Math.max(1, meta?.total_pages ?? 1)
  const hasFilter = search !== '' || filterIsActive !== '' || sortBy !== ''

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-base font-bold text-[var(--text-primary)]">Daftar Kemasan TPS</h2>
          <p className="text-xs text-[var(--text-secondary)]">
            Kemasan aktif tersedia pada pilihan wadah pencatatan timbulan limbah B3.
          </p>
        </div>
        <PermissionGuard permission="master:waste_type:create">
          <Button
            variant="primary"
            onClick={() => {
              setEditing(null)
              setModalOpen(true)
            }}
          >
            <Plus className="h-4 w-4" />
            Tambah Kemasan TPS
          </Button>
        </PermissionGuard>
      </div>

      <div className="grid gap-3 rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4 md:grid-cols-2 lg:grid-cols-12 lg:items-end">
        <div className="lg:col-span-4">
          <label htmlFor="filter-container-type-search" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
            Cari Kemasan TPS
          </label>
          <div className="relative">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
            <TextInput
              id="filter-container-type-search"
              value={searchInput}
              onChange={(event) => {
                const value = event.target.value
                setSearchInput(value)
                setSearch(value.trim())
                setPage(1)
              }}
              placeholder="Kode atau nama kemasan"
              className="pl-9"
            />
          </div>
        </div>
        <div className="lg:col-span-3">
          <label htmlFor="filter-container-type-status" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
            Status
          </label>
          <SelectInput
            id="filter-container-type-status"
            value={filterIsActive}
            onChange={(event) => {
              setFilterIsActive(event.target.value as 'true' | 'false' | '')
              setPage(1)
            }}
          >
            <option value="">Semua status</option>
            <option value="true">Aktif</option>
            <option value="false">Nonaktif</option>
          </SelectInput>
        </div>
        <div className="flex lg:col-span-5 lg:justify-end">
          <Button variant="secondary" onClick={resetFilter} disabled={!hasFilter} className="w-full lg:w-auto">
            Reset Filter
          </Button>
        </div>
      </div>

      {listQuery.isError && (
        <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-600 dark:text-rose-400">
          {extractErrorMessage(listQuery.error, 'Gagal memuat daftar kemasan TPS')}
        </div>
      )}

      {listQuery.isLoading ? (
        <LoadingBlock label="Memuat kemasan TPS..." />
      ) : items.length === 0 ? (
        <EmptyState
          icon={Package}
          title="Belum ada kemasan TPS"
          description={hasFilter ? 'Tidak ada data yang sesuai filter. Coba ubah atau reset filter.' : 'Tambahkan jenis kemasan untuk wadah penyimpanan limbah B3 di TPS.'}
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                  <SortableHeader column="code" label="Kode Kemasan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <SortableHeader column="name" label="Nama Kemasan" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3">Deskripsi</th>
                  <SortableHeader column="is_active" label="Status" sortBy={sortBy} sortDir={sortDir} onSort={changeSort} />
                  <th className="px-3 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border-card)]">
                {items.map((item) => (
                  <tr key={item.id} className="transition hover:bg-[var(--bg-muted)]/40">
                    <td className="px-3 py-3 align-top">
                      <Badge tone="primary">{item.code}</Badge>
                    </td>
                    <td className="px-3 py-3 align-top font-semibold text-[var(--text-primary)]">{item.name}</td>
                    <td className="px-3 py-3 align-top text-xs text-[var(--text-secondary)]">
                      {item.description ? item.description : '-'}
                    </td>
                    <td className="px-3 py-3 align-top">
                      <ActiveBadge active={item.is_active} />
                    </td>
                    <td className="px-3 py-3 align-top">
                      <div className="flex items-center justify-end gap-2">
                        <PermissionGuard permission="master:waste_type:update">
                          <Button
                            variant="secondary"
                            onClick={() => {
                              setEditing(item)
                              setModalOpen(true)
                            }}
                          >
                            <Pencil className="h-3.5 w-3.5" />
                            Ubah
                          </Button>
                        </PermissionGuard>
                        <PermissionGuard permission="master:waste_type:delete">
                          <Button variant="danger" onClick={() => setDeleteTarget(item)}>
                            <Trash2 className="h-3.5 w-3.5" />
                            Hapus
                          </Button>
                        </PermissionGuard>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <Pagination
            page={meta?.page ?? page}
            totalPages={totalPages}
            totalItems={meta?.total_items ?? items.length}
            onChange={setPage}
          />
        </div>
      )}

      {modalOpen && (
        <ContainerTypeFormModal
          key={editing?.id ?? 'new'}
          item={editing}
          onClose={() => setModalOpen(false)}
          onSaved={(message) => {
            setModalOpen(false)
            toast.success(message)
            void queryClient.invalidateQueries({ queryKey: ['master-waste-container-types'] })
            void queryClient.invalidateQueries({ queryKey: ['waste-options'] })
          }}
        />
      )}

      {deleteTarget && (
        <ConfirmActionModal
          title="Hapus Kemasan TPS"
          description={`Kemasan ${deleteTarget.code} · ${deleteTarget.name} akan dihapus permanen. Kemasan yang sudah dipakai catatan timbulan tidak dapat dihapus.`}
          confirmLabel="Hapus Kemasan"
          tone="danger"
          loading={deleteMutation.isPending}
          onCancel={() => setDeleteTarget(null)}
          onConfirm={() => deleteMutation.mutate(deleteTarget.id)}
        />
      )}
    </div>
  )
}

export function WasteTypeListPage() {
  const [tab, setTab] = useState<'waste-types' | 'container-types'>('waste-types')

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="Master Data"
        title="Jenis Limbah B3 & Kemasan TPS"
        description="Kelola klasifikasi jenis limbah B3 beserta batas masa simpan dan kemasan yang digunakan di Tempat Penyimpanan Sementara."
      />

      <TabBar
        tabs={[
          { id: 'waste-types', label: 'Jenis Limbah B3', icon: ShieldAlert },
          { id: 'container-types', label: 'Kemasan TPS', icon: Package },
        ]}
        active={tab}
        onChange={(id) => setTab(id as 'waste-types' | 'container-types')}
      />

      {tab === 'waste-types' ? <WasteTypeTab /> : <ContainerTypeTab />}
    </div>
  )
}
