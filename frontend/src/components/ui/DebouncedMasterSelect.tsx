import { useQuery } from '@tanstack/react-query'
import { Check, ChevronDown, Loader2, Search, X } from 'lucide-react'
import { useEffect, useId, useMemo, useRef, useState, type ReactNode } from 'react'
import { courierApi } from '../../modules/master/courier/api'
import type { Courier } from '../../modules/master/courier/types'
import { deviceApi } from '../../modules/master/device/api'
import { deviceStatusLabel, deviceTypeLabel } from '../../modules/master/device/labels'
import type { Device } from '../../modules/master/device/types'
import { outletApi } from '../../modules/master/outlet/api'
import type { Outlet } from '../../modules/master/outlet/types'
import { vendorApi } from '../../modules/master/vendor/api'
import type { Vendor } from '../../modules/master/vendor/types'

const DEBOUNCE_MS = 300
const QUERY_STALE_MS = 15_000
const DEFAULT_LIMIT = 15

type Tone = 'neutral' | 'info' | 'success' | 'warning' | 'danger' | 'primary'

const TONE_CLASSES: Record<Tone, string> = {
  neutral: 'border-[var(--border-card)] bg-[var(--bg-muted)] text-[var(--text-secondary)]',
  info: 'border-sky-500/20 bg-sky-500/10 text-sky-700 dark:text-sky-300',
  success: 'border-emerald-500/20 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300',
  warning: 'border-amber-500/25 bg-amber-500/10 text-amber-700 dark:text-amber-300',
  danger: 'border-rose-500/20 bg-rose-500/10 text-rose-700 dark:text-rose-300',
  primary: 'border-[var(--primary)]/25 bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]',
}

function Badge({ tone = 'neutral', children }: { tone?: Tone; children: ReactNode }) {
  return (
    <span
      className={`inline-flex shrink-0 items-center rounded-md border px-1.5 py-0.5 text-[10px] font-semibold ${TONE_CLASSES[tone]}`}
    >
      {children}
    </span>
  )
}

function statusTone(status?: string | null): Tone {
  switch ((status || '').toUpperCase()) {
    case 'AVAILABLE':
      return 'success'
    case 'IN_USE':
      return 'info'
    case 'IN_TRANSIT':
      return 'primary'
    case 'MAINTENANCE':
      return 'warning'
    case 'RETIRED':
      return 'danger'
    default:
      return 'neutral'
  }
}

function deviceTypeTone(type?: string | null): Tone {
  switch ((type || '').toUpperCase()) {
    case 'MEDICAL':
      return 'info'
    case 'POS':
    case 'EDC':
      return 'primary'
    case 'SCANNER':
    case 'RFID':
    case 'PRINTER':
      return 'neutral'
    default:
      return 'neutral'
  }
}

interface MasterSelectBaseProps<T extends { id: number }> {
  /** Selected object (if known). When omitted, `valueId` is hydrated through the detail endpoint. */
  value?: T | null
  /** Selected ID used for edit/prefill hydration even when the row is outside the initial 15 results. */
  valueId?: number | null | ''
  onChange: (option: T | null) => void
  placeholder?: string
  ariaLabel?: string
  disabled?: boolean
  required?: boolean
  testId?: string
}

interface MasterSelectShellProps<T extends { id: number }> extends MasterSelectBaseProps<T> {
  queryKeyPrefix: readonly unknown[]
  queryKeySuffix?: readonly unknown[]
  enabled?: boolean
  fetchList: (query: string) => Promise<T[]>
  fetchById: (id: number) => Promise<T>
  renderOption: (option: T, selected: boolean) => ReactNode
  renderSummary: (option: T) => ReactNode
  emptyTitle?: string
  emptyDescription?: string
}

function MasterSelectShell<T extends { id: number }>({
  value,
  valueId,
  onChange,
  placeholder = 'Cari data...',
  ariaLabel = 'Pilih data master',
  disabled = false,
  required = false,
  testId,
  queryKeyPrefix,
  queryKeySuffix = [],
  enabled = true,
  fetchList,
  fetchById,
  renderOption,
  renderSummary,
  emptyTitle = 'Data tidak ditemukan',
  emptyDescription = 'Ubah kata kunci pencarian atau filter yang digunakan.',
}: MasterSelectShellProps<T>) {
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [debounced, setDebounced] = useState('')
  const [activeIndex, setActiveIndex] = useState(0)

  const wrapRef = useRef<HTMLDivElement | null>(null)
  const inputRef = useRef<HTMLInputElement | null>(null)
  const listboxId = useId()

  useEffect(() => {
    if (query === '') {
      setDebounced('')
      return
    }
    const timer = window.setTimeout(() => setDebounced(query.trim()), DEBOUNCE_MS)
    return () => window.clearTimeout(timer)
  }, [query])

  useEffect(() => {
    const handlePointerDown = (event: MouseEvent) => {
      if (wrapRef.current && !wrapRef.current.contains(event.target as Node)) {
        setOpen(false)
      }
    }
    document.addEventListener('mousedown', handlePointerDown)
    return () => document.removeEventListener('mousedown', handlePointerDown)
  }, [])

  const resolvedId = typeof valueId === 'number' && valueId > 0 ? valueId : null
  const needsHydration = resolvedId !== null && (!value || value.id !== resolvedId)

  const hydrationQuery = useQuery({
    queryKey: [...queryKeyPrefix, 'by-id', resolvedId],
    queryFn: () => fetchById(resolvedId as number),
    enabled: needsHydration,
    staleTime: QUERY_STALE_MS,
  })

  const selectedOption = useMemo<T | null>(() => {
    if (value && (resolvedId === null || value.id === resolvedId)) return value
    if (hydrationQuery.data && hydrationQuery.data.id === resolvedId) return hydrationQuery.data
    return value ?? null
  }, [value, resolvedId, hydrationQuery.data])

  const searchQuery = useQuery({
    queryKey: [...queryKeyPrefix, 'list', ...queryKeySuffix, debounced],
    queryFn: () => fetchList(debounced),
    enabled: open && !disabled && enabled,
    staleTime: QUERY_STALE_MS,
  })

  const results = useMemo(() => searchQuery.data ?? [], [searchQuery.data])

  useEffect(() => {
    setActiveIndex(0)
  }, [debounced, searchQuery.data])

  const openDropdown = () => {
    if (disabled || !enabled) return
    setOpen(true)
    setQuery('')
    setDebounced('')
    window.setTimeout(() => inputRef.current?.focus(), 0)
  }

  const clearSelection = () => {
    onChange(null)
    setQuery('')
    setDebounced('')
    setOpen(false)
  }

  const selectOption = (option: T) => {
    onChange(option)
    setQuery('')
    setDebounced('')
    setOpen(false)
    inputRef.current?.blur()
  }

  const showSummary = !open && selectedOption !== null
  const loading = searchQuery.isFetching || (needsHydration && hydrationQuery.isFetching)

  return (
    <div ref={wrapRef} className="relative" data-testid={testId}>
      {showSummary && selectedOption ? (
        <div
          role="combobox"
          tabIndex={disabled ? -1 : 0}
          aria-expanded={false}
          aria-controls={listboxId}
          aria-label={ariaLabel}
          aria-required={required || undefined}
          onClick={openDropdown}
          onKeyDown={(event) => {
            if (event.key === 'Enter' || event.key === ' ' || event.key === 'ArrowDown') {
              event.preventDefault()
              openDropdown()
            }
          }}
          className={`flex min-h-[40px] w-full cursor-pointer items-center justify-between gap-2 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] py-1.5 pl-3 pr-2 text-sm transition-colors hover:border-[var(--primary)] focus:border-[var(--primary)] focus:outline-none ${
            disabled ? 'cursor-not-allowed opacity-60' : ''
          }`}
        >
          <div className="flex min-w-0 flex-1 items-center gap-2">{renderSummary(selectedOption)}</div>
          {!disabled && (
            <button
              type="button"
              aria-label="Hapus pilihan"
              onClick={(event) => {
                event.stopPropagation()
                clearSelection()
              }}
              className="shrink-0 rounded-full p-1 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)]"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          )}
        </div>
      ) : (
        <div className="relative">
          <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
          <input
            ref={inputRef}
            type="text"
            role="combobox"
            aria-expanded={open}
            aria-controls={listboxId}
            aria-autocomplete="list"
            aria-label={ariaLabel}
            aria-required={required || undefined}
            value={query}
            disabled={disabled || !enabled}
            placeholder={placeholder}
            onFocus={() => {
              if (!disabled && enabled) setOpen(true)
            }}
            onChange={(event) => {
              setQuery(event.target.value)
              setOpen(true)
            }}
            onKeyDown={(event) => {
              if (event.key === 'ArrowDown') {
                event.preventDefault()
                setOpen(true)
                setActiveIndex((prev) => Math.min(prev + 1, Math.max(0, results.length - 1)))
              } else if (event.key === 'ArrowUp') {
                event.preventDefault()
                setActiveIndex((prev) => Math.max(0, prev - 1))
              } else if (event.key === 'Enter') {
                if (open && results[activeIndex]) {
                  event.preventDefault()
                  selectOption(results[activeIndex])
                }
              } else if (event.key === 'Escape') {
                setOpen(false)
              }
            }}
            className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] py-2 pl-10 pr-9 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none disabled:cursor-not-allowed disabled:opacity-60"
          />
          {loading ? (
            <Loader2
              aria-label="Memuat data master"
              className="pointer-events-none absolute right-3 top-1/2 h-4 w-4 -translate-y-1/2 animate-spin text-[var(--primary)]"
            />
          ) : query !== '' ? (
            <button
              type="button"
              aria-label="Bersihkan pencarian"
              onClick={() => {
                setQuery('')
                setDebounced('')
                inputRef.current?.focus()
              }}
              className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded-full p-1 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)]"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          ) : (
            <ChevronDown className="pointer-events-none absolute right-3 top-1/2 h-4 w-4 text-[var(--text-secondary)]" />
          )}
        </div>
      )}

      {open && !disabled && enabled && (
        <div
          id={listboxId}
          role="listbox"
          className="absolute left-0 right-0 z-50 mt-1.5 max-h-80 overflow-y-auto rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-1.5 shadow-xl"
        >
          {searchQuery.isFetching && results.length === 0 ? (
            <div className="flex items-center justify-center gap-2 px-3 py-6 text-xs text-[var(--text-secondary)]">
              <Loader2 className="h-4 w-4 animate-spin text-[var(--primary)]" />
              Memuat data...
            </div>
          ) : searchQuery.isError ? (
            <div className="px-3 py-4 text-center text-xs font-medium text-rose-600 dark:text-rose-400">
              Gagal memuat data. Silakan coba ketik ulang.
            </div>
          ) : results.length === 0 ? (
            <div className="px-3 py-5 text-center">
              <p className="text-xs font-semibold text-[var(--text-primary)]">{emptyTitle}</p>
              <p className="mt-1 text-[11px] text-[var(--text-secondary)]">{emptyDescription}</p>
            </div>
          ) : (
            results.map((option, index) => {
              const selected = selectedOption?.id === option.id
              const highlighted = index === activeIndex
              return (
                <button
                  key={option.id}
                  type="button"
                  role="option"
                  aria-selected={selected}
                  onMouseEnter={() => setActiveIndex(index)}
                  onMouseDown={(event) => event.preventDefault()}
                  onClick={() => selectOption(option)}
                  className={`flex w-full flex-col gap-1 rounded-lg px-3 py-2 text-left transition-colors ${
                    highlighted
                      ? 'bg-[var(--primary-soft-bg)]/80'
                      : selected
                        ? 'bg-[var(--primary-soft-bg)]/40'
                        : 'hover:bg-[var(--bg-muted)]/60'
                  }`}
                >
                  {renderOption(option, selected)}
                </button>
              )
            })
          )}
        </div>
      )}
    </div>
  )
}

// ---------------------------------------------------------------------------
// Device select
// ---------------------------------------------------------------------------

export type DeviceSelectMode = 'unit' | 'spec'

export interface DebouncedDeviceSelectProps extends MasterSelectBaseProps<Device> {
  outletId?: number | '' | null
  operationalStatus?: string
  deviceType?: string
  /** Defaults to true (active devices only). Pass false to include inactive devices. */
  isActive?: boolean
  unassignedRoom?: boolean
  excludeDeviceIds?: Array<number | string | null | undefined>
  /** 'unit' selects a physical unit (device_id); 'spec' copies device specifications. */
  mode?: DeviceSelectMode
}

export function DebouncedDeviceSelect({
  outletId,
  operationalStatus = '',
  deviceType = '',
  isActive = true,
  unassignedRoom,
  excludeDeviceIds,
  mode = 'unit',
  placeholder,
  ariaLabel,
  testId,
  ...base
}: DebouncedDeviceSelectProps) {
  const excludedKey = useMemo(
    () =>
      Array.from(
        new Set(
          (excludeDeviceIds ?? [])
            .map((id) => (typeof id === 'string' ? Number(id) : id))
            .filter((id): id is number => typeof id === 'number' && Number.isFinite(id)),
        ),
      )
        .sort((a, b) => a - b)
        .join(','),
    [excludeDeviceIds],
  )

  const excludedSet = useMemo(
    () => new Set(excludedKey ? excludedKey.split(',').map((id) => Number(id)) : []),
    [excludedKey],
  )

  const resolvedOutletId = outletId === undefined || outletId === null ? '' : outletId

  return (
    <MasterSelectShell<Device>
      {...base}
      placeholder={placeholder ?? (mode === 'spec' ? 'Cari kode, nama, merek, model, atau nomor seri perangkat...' : 'Cari perangkat...')}
      ariaLabel={ariaLabel ?? (mode === 'spec' ? 'Salin spesifikasi perangkat' : 'Pilih perangkat')}
      testId={testId}
      queryKeyPrefix={['master-device-select']}
      queryKeySuffix={[
        resolvedOutletId,
        operationalStatus,
        deviceType,
        isActive,
        unassignedRoom ?? '',
        excludedKey,
        mode,
      ]}
      fetchList={async (search) => {
        const res = await deviceApi.list({
          search,
          page: 1,
          limit: DEFAULT_LIMIT,
          outlet_id: resolvedOutletId,
          operational_status: operationalStatus,
          device_type: deviceType,
          is_active: isActive,
          unassigned_room: unassignedRoom === undefined ? '' : unassignedRoom,
        })
        return (res.data ?? []).filter((device) => !excludedSet.has(device.id))
      }}
      fetchById={(id) => deviceApi.getById(id)}
      emptyTitle="Perangkat tidak ditemukan"
      emptyDescription="Coba cari dengan kode perangkat, nama alat, merek, model, atau nomor seri."
      renderOption={(device, selected) => {
        const specLine = [device.brand, device.model_name].filter(Boolean).join(' / ')
        const location = [device.outlet_name, device.room_name].filter(Boolean).join(' · ')
        return (
          <>
            <div className="flex items-start justify-between gap-2">
              <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                <span className="text-xs font-semibold text-[var(--text-primary)]">{device.device_name}</span>
                <Badge tone={deviceTypeTone(device.device_type)}>{deviceTypeLabel(device.device_type)}</Badge>
                <Badge tone={statusTone(device.operational_status)}>{deviceStatusLabel(device.operational_status)}</Badge>
              </div>
              {selected && <Check className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--primary)]" />}
            </div>
            <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] text-[var(--text-secondary)]">
              <span className="font-mono font-semibold text-[var(--text-primary)]">{device.device_code}</span>
              {specLine && <span>{specLine}</span>}
              {device.serial_number && <span className="font-mono">SN: {device.serial_number}</span>}
              {location && <span>{location}</span>}
            </div>
          </>
        )
      }}
      renderSummary={(device) => (
        <>
          <Search className="h-4 w-4 shrink-0 text-[var(--text-secondary)]" />
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="truncate text-xs font-semibold text-[var(--text-primary)]">{device.device_name}</span>
              <Badge tone={deviceTypeTone(device.device_type)}>{deviceTypeLabel(device.device_type)}</Badge>
              <Badge tone={statusTone(device.operational_status)}>{deviceStatusLabel(device.operational_status)}</Badge>
            </div>
            <div className="mt-0.5 flex flex-wrap items-center gap-x-2 text-[10px] text-[var(--text-secondary)]">
              <span className="font-mono font-semibold text-[var(--text-primary)]">{device.device_code}</span>
              {device.serial_number && <span className="font-mono">SN: {device.serial_number}</span>}
              {[device.brand, device.model_name].filter(Boolean).join(' / ') && (
                <span>{[device.brand, device.model_name].filter(Boolean).join(' / ')}</span>
              )}
            </div>
          </div>
        </>
      )}
    />
  )
}

// ---------------------------------------------------------------------------
// Vendor select
// ---------------------------------------------------------------------------

export interface DebouncedVendorSelectProps extends MasterSelectBaseProps<Vendor> {
  isActive?: boolean
}

export function DebouncedVendorSelect({
  isActive = true,
  placeholder,
  ariaLabel,
  testId,
  ...base
}: DebouncedVendorSelectProps) {
  return (
    <MasterSelectShell<Vendor>
      {...base}
      placeholder={placeholder ?? 'Cari nama, kode, atau kontak vendor...'}
      ariaLabel={ariaLabel ?? 'Pilih vendor'}
      testId={testId}
      queryKeyPrefix={['master-vendor-select']}
      queryKeySuffix={[isActive]}
      fetchList={async (search) => {
        const res = await vendorApi.list({ search, page: 1, limit: DEFAULT_LIMIT, is_active: isActive })
        return res.data ?? []
      }}
      fetchById={(id) => vendorApi.getById(id)}
      emptyTitle="Vendor tidak ditemukan"
      emptyDescription="Coba cari dengan nama pemasok, kode vendor, atau kontak."
      renderOption={(vendor, selected) => {
        const contact = [vendor.phone, vendor.email].filter(Boolean).join(' · ')
        return (
          <>
            <div className="flex items-start justify-between gap-2">
              <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                <span className="text-xs font-semibold text-[var(--text-primary)]">{vendor.name}</span>
                <span className="font-mono text-[10px] font-semibold text-[var(--text-secondary)]">{vendor.vendor_code}</span>
              </div>
              {selected && <Check className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--primary)]" />}
            </div>
            <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] text-[var(--text-secondary)]">
              {vendor.address && <span className="truncate">{vendor.address}</span>}
              {contact && <span>{contact}</span>}
              {!vendor.is_active && <Badge tone="danger">Nonaktif</Badge>}
            </div>
          </>
        )
      }}
      renderSummary={(vendor) => (
        <>
          <Search className="h-4 w-4 shrink-0 text-[var(--text-secondary)]" />
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="truncate text-xs font-semibold text-[var(--text-primary)]">{vendor.name}</span>
              <span className="font-mono text-[10px] font-semibold text-[var(--text-secondary)]">{vendor.vendor_code}</span>
            </div>
            {(vendor.address || vendor.phone) && (
              <p className="mt-0.5 truncate text-[10px] text-[var(--text-secondary)]">
                {[vendor.address, vendor.phone].filter(Boolean).join(' · ')}
              </p>
            )}
          </div>
        </>
      )}
    />
  )
}

// ---------------------------------------------------------------------------
// Courier select
// ---------------------------------------------------------------------------

export interface DebouncedCourierSelectProps extends MasterSelectBaseProps<Courier> {
  isActive?: boolean
  courierType?: string
  outletId?: number | '' | null
}

export function DebouncedCourierSelect({
  isActive = true,
  courierType = '',
  outletId,
  placeholder,
  ariaLabel,
  testId,
  ...base
}: DebouncedCourierSelectProps) {
  const resolvedOutletId = outletId === undefined || outletId === null ? '' : outletId
  return (
    <MasterSelectShell<Courier>
      {...base}
      placeholder={placeholder ?? 'Cari nama kurir, kode, pengemudi, atau nomor polisi...'}
      ariaLabel={ariaLabel ?? 'Pilih kurir'}
      testId={testId}
      queryKeyPrefix={['master-courier-select']}
      queryKeySuffix={[isActive, courierType, resolvedOutletId]}
      fetchList={async (search) => {
        const res = await courierApi.list({
          search,
          page: 1,
          limit: DEFAULT_LIMIT,
          is_active: isActive,
          courier_type: courierType,
          outlet_id: resolvedOutletId,
        })
        return res.data ?? []
      }}
      fetchById={(id) => courierApi.getById(id)}
      emptyTitle="Kurir tidak ditemukan"
      emptyDescription="Coba cari dengan nama kurir, pengemudi, atau nomor polisi armada."
      renderOption={(courier, selected) => {
        const internal = (courier.courier_type || '').toUpperCase() === 'INTERNAL'
        const fleet = [courier.vehicle_plate_number, courier.driver_name].filter(Boolean).join(' · ')
        return (
          <>
            <div className="flex items-start justify-between gap-2">
              <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                <span className="text-xs font-semibold text-[var(--text-primary)]">{courier.name}</span>
                <Badge tone={internal ? 'primary' : 'neutral'}>{internal ? 'Armada Internal' : 'Kurir Eksternal'}</Badge>
                <span className="font-mono text-[10px] font-semibold text-[var(--text-secondary)]">{courier.code}</span>
              </div>
              {selected && <Check className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--primary)]" />}
            </div>
            <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] text-[var(--text-secondary)]">
              {fleet && <span>{fleet}</span>}
              {courier.outlet_name && <span>{courier.outlet_name}</span>}
              {courier.contact_person_name && <span>{courier.contact_person_name}</span>}
              {!courier.is_active && <Badge tone="danger">Nonaktif</Badge>}
            </div>
          </>
        )
      }}
      renderSummary={(courier) => {
        const internal = (courier.courier_type || '').toUpperCase() === 'INTERNAL'
        const fleet = [courier.vehicle_plate_number, courier.driver_name].filter(Boolean).join(' · ')
        return (
          <>
            <Search className="h-4 w-4 shrink-0 text-[var(--text-secondary)]" />
            <div className="min-w-0 flex-1">
              <div className="flex flex-wrap items-center gap-1.5">
                <span className="truncate text-xs font-semibold text-[var(--text-primary)]">{courier.name}</span>
                <Badge tone={internal ? 'primary' : 'neutral'}>{internal ? 'Armada Internal' : 'Kurir Eksternal'}</Badge>
              </div>
              <p className="mt-0.5 truncate text-[10px] text-[var(--text-secondary)]">
                {[courier.code, fleet].filter(Boolean).join(' · ')}
              </p>
            </div>
          </>
        )
      }}
    />
  )
}

// ---------------------------------------------------------------------------
// Outlet select
// ---------------------------------------------------------------------------

export interface DebouncedOutletSelectProps extends MasterSelectBaseProps<Outlet> {
  isActive?: boolean
  companyId?: number | '' | null
}

export function DebouncedOutletSelect({
  isActive = true,
  companyId,
  placeholder,
  ariaLabel,
  testId,
  ...base
}: DebouncedOutletSelectProps) {
  const resolvedCompanyId = companyId === undefined || companyId === null ? '' : companyId
  return (
    <MasterSelectShell<Outlet>
      {...base}
      placeholder={placeholder ?? 'Cari nama, kode, atau kota cabang...'}
      ariaLabel={ariaLabel ?? 'Pilih cabang'}
      testId={testId}
      queryKeyPrefix={['master-outlet-select']}
      queryKeySuffix={[isActive, resolvedCompanyId]}
      fetchList={async (search) => {
        const res = await outletApi.list({
          search,
          page: 1,
          limit: DEFAULT_LIMIT,
          is_active: isActive,
          company_id: resolvedCompanyId,
        })
        return res.data ?? []
      }}
      fetchById={(id) => outletApi.getById(id)}
      emptyTitle="Cabang tidak ditemukan"
      emptyDescription="Coba cari dengan nama cabang, kode, atau kota."
      renderOption={(outlet, selected) => {
        const city = outlet.region_name || outlet.address || ''
        return (
          <>
            <div className="flex items-start justify-between gap-2">
              <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                <span className="text-xs font-semibold text-[var(--text-primary)]">{outlet.name}</span>
                <span className="font-mono text-[10px] font-semibold text-[var(--text-secondary)]">{outlet.code}</span>
                {outlet.is_central_warehouse && <Badge tone="primary">Gudang Pusat</Badge>}
              </div>
              {selected && <Check className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--primary)]" />}
            </div>
            <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] text-[var(--text-secondary)]">
              {city && <span className="truncate">{city}</span>}
              {outlet.company_name && <span>{outlet.company_name}</span>}
              {!outlet.is_active && <Badge tone="danger">Nonaktif</Badge>}
            </div>
          </>
        )
      }}
      renderSummary={(outlet) => {
        const city = outlet.region_name || outlet.address || ''
        return (
          <>
            <Search className="h-4 w-4 shrink-0 text-[var(--text-secondary)]" />
            <div className="min-w-0 flex-1">
              <div className="flex flex-wrap items-center gap-1.5">
                <span className="truncate text-xs font-semibold text-[var(--text-primary)]">{outlet.name}</span>
                <span className="font-mono text-[10px] font-semibold text-[var(--text-secondary)]">{outlet.code}</span>
                {outlet.is_central_warehouse && <Badge tone="primary">Gudang Pusat</Badge>}
              </div>
              {city && <p className="mt-0.5 truncate text-[10px] text-[var(--text-secondary)]">{city}</p>}
            </div>
          </>
        )
      }}
    />
  )
}
