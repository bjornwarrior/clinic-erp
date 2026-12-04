import { useQuery } from '@tanstack/react-query'
import { ArrowRight, Crown, Plus, Search } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { extractErrorMessage } from '../../api/client'
import { PermissionGuard } from '../../components/PermissionGuard'
import { membershipApi } from '../master/membership/api'
import { formatNumber, formatRupiah } from './format'
import { useAllCatalogPrices } from './hooks'
import { Alert, Badge, Button, EmptyState, LoadingBlock, PageHeader, TextInput } from './ui'

const PAGE_SIZE = 10

export function MembershipListPage() {
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const membershipsQuery = useQuery({
    queryKey: ['catalog-memberships'],
    queryFn: () => membershipApi.list({ limit: 100, sort_by: 'name', sort_order: 'asc' }),
  })
  const pricesQuery = useAllCatalogPrices()

  const pricesByMembership = useMemo(() => {
    const map = new Map<number, { regular: number; bottom: number; currency: string; overrides: number; hasGlobal: boolean }>()
    for (const price of pricesQuery.data ?? []) {
      if (!price.membership_id || !price.is_active) continue
      const current = map.get(price.membership_id) ?? {
        regular: 0,
        bottom: 0,
        currency: price.currency_code ?? 'IDR',
        overrides: 0,
        hasGlobal: false,
      }
      if (price.outlet_id === null) {
        current.regular = price.regular_price
        current.bottom = price.bottom_price
        current.currency = price.currency_code ?? current.currency
        current.hasGlobal = true
      } else {
        current.overrides += 1
      }
      map.set(price.membership_id, current)
    }
    return map
  }, [pricesQuery.data])

  const rows = useMemo(() => {
    const term = search.trim().toLowerCase()
    return (membershipsQuery.data?.data ?? [])
      .filter((item) => {
        if (!term) return true
        return [item.name, item.code, item.category_name ?? ''].join(' ').toLowerCase().includes(term)
      })
      .sort((a, b) => a.name.localeCompare(b.name))
  }, [membershipsQuery.data, search])

  const totalPages = Math.max(1, Math.ceil(rows.length / PAGE_SIZE))
  const currentPage = Math.min(page, totalPages)
  const pageRows = rows.slice((currentPage - 1) * PAGE_SIZE, currentPage * PAGE_SIZE)

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Master Catalog"
        title="Memberships"
        description="Paket membership dengan durasi, siklus kuota, rollover, grace period, dan benefit per siklus."
        actions={
          <PermissionGuard permission="master:membership:create">
            <Link to="/master/memberships/new">
              <Button variant="primary">
                <Plus className="h-4 w-4" />
                Tambah Membership
              </Button>
            </Link>
          </PermissionGuard>
        }
      />

      {membershipsQuery.isError && (
        <Alert tone="error">{extractErrorMessage(membershipsQuery.error, 'Gagal memuat membership')}</Alert>
      )}

      <div className="flex items-center justify-between gap-3 rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4 shadow-xs">
        <div className="flex flex-wrap items-center gap-2 text-xs text-[var(--text-secondary)]">
          <Badge tone="primary">{membershipsQuery.data?.data.length ?? 0} membership</Badge>
          <span>Benefit dan siklus dikelola dari workspace membership.</span>
        </div>
        <div className="relative w-full max-w-xs">
          <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
          <TextInput
            value={search}
            onChange={(event) => {
              setSearch(event.target.value)
              setPage(1)
            }}
            placeholder="Cari membership..."
            className="pl-10"
            aria-label="Cari membership"
          />
        </div>
      </div>

      {membershipsQuery.isLoading ? (
        <LoadingBlock label="Memuat membership..." />
      ) : rows.length === 0 ? (
        <EmptyState icon={Crown} title="Belum ada membership" description="Tambahkan membership untuk mulai menyusun benefit per siklus." />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[980px] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                  <th className="px-5 py-3">Nama Membership</th>
                  <th className="px-3 py-3">Kategori</th>
                  <th className="px-3 py-3 text-center">Durasi</th>
                  <th className="px-3 py-3 text-center">Siklus</th>
                  <th className="px-3 py-3 text-center">Rollover</th>
                  <th className="px-3 py-3 text-right">Harga Regular</th>
                  <th className="px-3 py-3 text-right">Floor Price</th>
                  <th className="px-3 py-3 text-center">Status</th>
                  <th className="px-5 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {pageRows.map((item) => {
                  const price = pricesByMembership.get(item.id)
                  return (
                    <tr key={item.id} className="border-b border-[var(--border-card)] last:border-b-0 hover:bg-[var(--bg-muted)]/30">
                      <td className="px-5 py-3">
                        <Link to={`/master/memberships/${item.id}`} className="text-sm font-semibold text-[var(--text-primary)] hover:text-[var(--primary)]">
                          {item.name}
                        </Link>
                        <p className="mt-0.5 font-mono text-[11px] text-[var(--text-secondary)]">{item.code}</p>
                      </td>
                      <td className="px-3 py-3 text-xs text-[var(--text-secondary)]">{item.category_name || '-'}</td>
                      <td className="px-3 py-3 text-center">
                        <Badge tone="neutral">{formatNumber(item.duration_months)} bln</Badge>
                      </td>
                      <td className="px-3 py-3 text-center text-xs text-[var(--text-secondary)]">
                        {formatNumber(item.cycle_length_months)} bln / siklus
                      </td>
                      <td className="px-3 py-3 text-center">
                        <Badge tone={item.is_quota_rollover ? 'success' : 'neutral'}>{item.is_quota_rollover ? 'Ya' : 'Tidak'}</Badge>
                      </td>
                      <td className="px-3 py-3 text-right">
                        {price?.hasGlobal ? (
                          <span className="text-xs font-semibold text-[var(--text-primary)]">{formatRupiah(price.regular, price.currency)}</span>
                        ) : (
                          <span className="text-xs text-[var(--text-secondary)]">Belum diatur</span>
                        )}
                      </td>
                      <td className="px-3 py-3 text-right">
                        {price?.hasGlobal ? (
                          <span className="text-[11px] text-[var(--text-secondary)]">Floor: {formatRupiah(price.bottom, price.currency)}</span>
                        ) : (
                          <span className="text-[11px] text-[var(--text-secondary)]">-</span>
                        )}
                      </td>
                      <td className="px-3 py-3 text-center">
                        <Badge tone={item.is_active ? 'success' : 'danger'}>{item.is_active ? 'Aktif' : 'Nonaktif'}</Badge>
                      </td>
                      <td className="px-5 py-3 text-right">
                        <Link to={`/master/memberships/${item.id}`}>
                          <Button variant="secondary">
                            Buka <ArrowRight className="h-3.5 w-3.5" />
                          </Button>
                        </Link>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
          <div className="flex flex-col items-center justify-between gap-2 border-t border-[var(--border-card)] px-5 py-3 text-xs text-[var(--text-secondary)] sm:flex-row">
            <span>Menampilkan {pageRows.length} dari {rows.length} membership</span>
            <div className="flex items-center gap-2">
              <Button variant="ghost" onClick={() => setPage((p) => Math.max(1, p - 1))} disabled={currentPage <= 1}>
                Sebelumnya
              </Button>
              <span className="font-semibold text-[var(--text-primary)]">{currentPage} / {totalPages}</span>
              <Button variant="ghost" onClick={() => setPage((p) => Math.min(totalPages, p + 1))} disabled={currentPage >= totalPages}>
                Berikutnya
              </Button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
