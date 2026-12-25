import { useEffect, useMemo, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ArrowLeft,
  Building2,
  CalendarRange,
  Check,
  ChevronLeft,
  ChevronRight,
  ChevronsLeft,
  ChevronsRight,
  Clock,
  Columns3,
  Eye,
  Loader2,
  RefreshCw,
  RotateCcw,
  Search,
  ShieldAlert,
  ShieldCheck,
  SlidersHorizontal,
  Stethoscope,
  UserRound,
  X,
} from 'lucide-react'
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
  TextInput,
  Toggle,
} from '../../catalog/ui'
import { extractErrorMessage } from '../../../api/client'
import { MedicalLicenseBadge } from '../components/MedicalLicenseBadge'
import { PractitionerQuotaCard } from '../components/PractitionerQuotaCard'
import {
  useDebouncedValue,
  useMedicalPractitioners,
  useOutlets,
  useSpecialties,
} from '../hooks/useHrQueries'
import { hrApi } from '../services/hrApi'

const DAYS_OF_WEEK = ['Minggu', 'Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu']
const PAGE_SIZE_OPTIONS = [10, 20, 30, 50]
const COLUMNS_STORAGE_KEY = 'hr.medical_compliance.columns.v1'
const EXPIRING_SOON_DAYS = 90

type LicenseStatusKey = 'VALID' | 'EXPIRING_SOON' | 'EXPIRED' | 'MISSING'
type RoleFilter = '' | 'DOCTOR' | 'THERAPIST' | 'BOTH'

type ColumnKey =
  | 'practitioner'
  | 'employee_number'
  | 'specialty'
  | 'role'
  | 'sip_number'
  | 'sip_expiry_date'
  | 'str_number'
  | 'str_expiry_date'
  | 'license_status'
  | 'actions'

interface ColumnDef {
  key: ColumnKey
  label: string
  group: 'Utama' | 'Lisensi STR & SIP' | 'Peran'
  defaultVisible: boolean
  locked?: boolean
}

interface SecondaryFilters {
  specialtyFilter: string
  roleFilter: RoleFilter
  sipFrom: string
  sipTo: string
  strFrom: string
  strTo: string
  sipRangeInvalid: boolean
  strRangeInvalid: boolean
}

const COLUMN_DEFS: ColumnDef[] = [
  { key: 'practitioner', label: 'Praktisi', group: 'Utama', defaultVisible: true, locked: true },
  { key: 'employee_number', label: 'NIP', group: 'Utama', defaultVisible: true },
  { key: 'specialty', label: 'Spesialisasi', group: 'Utama', defaultVisible: true },
  { key: 'role', label: 'Peran', group: 'Peran', defaultVisible: true },
  { key: 'sip_number', label: 'No. SIP', group: 'Lisensi STR & SIP', defaultVisible: true },
  { key: 'sip_expiry_date', label: 'Exp. SIP', group: 'Lisensi STR & SIP', defaultVisible: true },
  { key: 'str_number', label: 'No. STR', group: 'Lisensi STR & SIP', defaultVisible: false },
  { key: 'str_expiry_date', label: 'Exp. STR', group: 'Lisensi STR & SIP', defaultVisible: false },
  { key: 'license_status', label: 'Status Lisensi', group: 'Utama', defaultVisible: true },
  { key: 'actions', label: 'Aksi', group: 'Utama', defaultVisible: true, locked: true },
]

const COLUMN_GROUPS: ColumnDef['group'][] = ['Utama', 'Lisensi STR & SIP', 'Peran']

const STATUS_LABEL: Record<LicenseStatusKey, string> = {
  VALID: 'Aktif / Valid',
  EXPIRING_SOON: 'Segera Kedaluwarsa',
  EXPIRED: 'Kedaluwarsa',
  MISSING: 'Belum Lengkap',
}

const STATUS_TONE: Record<LicenseStatusKey, 'success' | 'warning' | 'danger' | 'neutral'> = {
  VALID: 'success',
  EXPIRING_SOON: 'warning',
  EXPIRED: 'danger',
  MISSING: 'danger',
}

const ROLE_LABEL: Record<Exclude<RoleFilter, ''>, string> = {
  DOCTOR: 'Dokter',
  THERAPIST: 'Terapis',
  BOTH: 'Dokter & Terapis',
}

const getDefaultVisibleColumns = (): Record<ColumnKey, boolean> => {
  const map = {} as Record<ColumnKey, boolean>
  for (const col of COLUMN_DEFS) map[col.key] = col.defaultVisible
  return map
}

const loadStoredColumns = (): Record<ColumnKey, boolean> => {
  const defaults = getDefaultVisibleColumns()
  if (typeof window === 'undefined') return defaults
  try {
    const raw = window.localStorage.getItem(COLUMNS_STORAGE_KEY)
    if (!raw) return defaults
    const parsed = JSON.parse(raw) as Partial<Record<ColumnKey, boolean>>
    for (const col of COLUMN_DEFS) {
      if (col.locked) {
        defaults[col.key] = true
      } else if (typeof parsed?.[col.key] === 'boolean') {
        defaults[col.key] = parsed[col.key] as boolean
      }
    }
    return defaults
  } catch {
    return defaults
  }
}

const toDateInput = (v?: string | null) => (v ? String(v).trim().slice(0, 10) : '')

const parseDisplayDate = (v?: string | null): Date | null => {
  if (!v) return null
  const dateOnly = /^(\d{4})-(\d{2})-(\d{2})$/.exec(String(v).trim())
  if (dateOnly) {
    return new Date(Number(dateOnly[1]), Number(dateOnly[2]) - 1, Number(dateOnly[3]))
  }
  const d = new Date(v)
  return Number.isNaN(d.getTime()) ? null : d
}

const fmtShortDate = (v?: string | null) => {
  if (!v) return '-'
  const d = parseDisplayDate(v)
  if (!d) return String(v)
  return d.toLocaleDateString('id-ID', { day: '2-digit', month: 'short', year: 'numeric' })
}

const diffDaysFromToday = (dateStr?: string | null): number | null => {
  const d = parseDisplayDate(dateStr)
  if (!d) return null
  const now = new Date()
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  const target = new Date(d.getFullYear(), d.getMonth(), d.getDate())
  return Math.round((target.getTime() - today.getTime()) / (1000 * 60 * 60 * 24))
}

const resolveLicenseStatus = (p: {
  str_number?: string | null
  sip_number?: string | null
  str_expiry_date?: string | null
  sip_expiry_date?: string | null
  license_status?: unknown
  compliance_status?: unknown
  status?: unknown
}): LicenseStatusKey => {
  const raw = String(p?.license_status ?? p?.compliance_status ?? p?.status ?? '')
    .trim()
    .toUpperCase()
  if (raw === 'VALID' || raw === 'ACTIVE') return 'VALID'
  if (raw === 'EXPIRING_SOON' || raw === 'EXPIRING') return 'EXPIRING_SOON'
  if (raw === 'EXPIRED') return 'EXPIRED'
  if (raw === 'MISSING') return 'MISSING'

  const strNum = String(p?.str_number ?? '').trim()
  const sipNum = String(p?.sip_number ?? '').trim()
  const strExp = toDateInput(p?.str_expiry_date)
  const sipExp = toDateInput(p?.sip_expiry_date)

  if (!strNum || !sipNum || !sipExp) return 'MISSING'

  const strDays = strExp ? diffDaysFromToday(strExp) : null
  const sipDays = diffDaysFromToday(sipExp)

  if ((strDays !== null && strDays < 0) || (sipDays !== null && sipDays < 0)) return 'EXPIRED'
  if (
    (strDays !== null && strDays <= EXPIRING_SOON_DAYS) ||
    (sipDays !== null && sipDays <= EXPIRING_SOON_DAYS)
  ) {
    return 'EXPIRING_SOON'
  }
  return 'VALID'
}

const matchesSecondaryFilters = (
  p: {
    specialty_id?: number | string | null
    is_doctor?: boolean
    is_therapist?: boolean
    sip_expiry_date?: string | null
    str_expiry_date?: string | null
  },
  f: SecondaryFilters,
) => {
  if (f.specialtyFilter && String(p.specialty_id ?? '') !== f.specialtyFilter) return false
  if (f.roleFilter === 'DOCTOR' && !p.is_doctor) return false
  if (f.roleFilter === 'THERAPIST' && !p.is_therapist) return false
  if (f.roleFilter === 'BOTH' && !(p.is_doctor && p.is_therapist)) return false

  if ((f.sipFrom || f.sipTo) && !f.sipRangeInvalid) {
    const sipDate = toDateInput(p.sip_expiry_date)
    if (!sipDate) return false
    if (f.sipFrom && sipDate < f.sipFrom) return false
    if (f.sipTo && sipDate > f.sipTo) return false
  }
  if ((f.strFrom || f.strTo) && !f.strRangeInvalid) {
    const strDate = toDateInput(p.str_expiry_date)
    if (!strDate) return false
    if (f.strFrom && strDate < f.strFrom) return false
    if (f.strTo && strDate > f.strTo) return false
  }
  return true
}

const formatRangeLabel = (from: string, to: string) => {
  if (from && to) return `${fmtShortDate(from)} – ${fmtShortDate(to)}`
  if (from) return `≥ ${fmtShortDate(from)}`
  return `≤ ${fmtShortDate(to)}`
}

const getPageNumbers = (current: number, total: number): (number | 'ellipsis')[] => {
  if (total <= 7) return Array.from({ length: total }, (_, i) => i + 1)
  const pages: (number | 'ellipsis')[] = [1]
  if (current > 3) pages.push('ellipsis')
  const start = Math.max(2, current - 1)
  const end = Math.min(total - 1, current + 1)
  for (let i = start; i <= end; i += 1) pages.push(i)
  if (current < total - 2) pages.push('ellipsis')
  pages.push(total)
  return pages
}

const toPercent = (part: number, total: number) => (total > 0 ? Math.round((part / total) * 100) : 0)

const defaultForm = () => ({
  str_number: '',
  str_expiry_date: '',
  sip_number: '',
  sip_expiry_date: '',
  specialty_id: '',
  is_doctor: true,
  is_therapist: false,
})

const defaultQuota = () => ({
  outlet_id: '',
  max_daily_slots: '10',
  day_of_week: '',
  start_time: '',
  end_time: '',
})

const mapPractitionerToForm = (p: {
  str_number?: string | null
  str_expiry_date?: string | null
  sip_number?: string | null
  sip_expiry_date?: string | null
  specialty_id?: number | string | null
  is_doctor?: boolean
  is_therapist?: boolean
}) => ({
  str_number: p.str_number || '',
  str_expiry_date: toDateInput(p.str_expiry_date),
  sip_number: p.sip_number || '',
  sip_expiry_date: toDateInput(p.sip_expiry_date),
  specialty_id:
    p.specialty_id != null && String(p.specialty_id) !== '' ? String(p.specialty_id) : '',
  is_doctor: Boolean(p.is_doctor),
  is_therapist: Boolean(p.is_therapist),
})

const isSameForm = (a: ReturnType<typeof defaultForm>, b: ReturnType<typeof defaultForm>) =>
  a.str_number === b.str_number &&
  a.str_expiry_date === b.str_expiry_date &&
  a.sip_number === b.sip_number &&
  a.sip_expiry_date === b.sip_expiry_date &&
  a.specialty_id === b.specialty_id &&
  a.is_doctor === b.is_doctor &&
  a.is_therapist === b.is_therapist

const renderExpiryHint = (days: number | null) => {
  if (days === null) return null
  if (days < 0) {
    return <span className="ml-1.5 text-[10px] font-semibold text-red-600">(Lewat)</span>
  }
  if (days <= EXPIRING_SOON_DAYS) {
    return <span className="ml-1.5 text-[10px] font-semibold text-amber-700">({days} hr)</span>
  }
  return null
}

export function MedicalCompliancePage() {
  const qc = useQueryClient()

  // Filter utama
  const [search, setSearch] = useState('')
  const debouncedSearch = useDebouncedValue(search, 350)
  const [licenseStatus, setLicenseStatus] = useState<'' | LicenseStatusKey>('')
  const [specialtyFilter, setSpecialtyFilter] = useState('')
  const [roleFilter, setRoleFilter] = useState<RoleFilter>('')

  // Filter Tanggal (Exp. SIP & Exp. STR)
  const [showDateFilters, setShowDateFilters] = useState(false)
  const [sipFrom, setSipFrom] = useState('')
  const [sipTo, setSipTo] = useState('')
  const [strFrom, setStrFrom] = useState('')
  const [strTo, setStrTo] = useState('')

  // Pagination (client-side mengikuti array dari useMedicalPractitioners)
  const [page, setPage] = useState(1)
  const [limit, setLimit] = useState(20)

  // Column visibility toggle ala Filament (persist localStorage)
  const [visibleCols, setVisibleCols] = useState<Record<ColumnKey, boolean>>(loadStoredColumns)
  const [colMenuOpen, setColMenuOpen] = useState(false)
  const colMenuRef = useRef<HTMLDivElement | null>(null)
  const prevDebouncedSearchRef = useRef(debouncedSearch)

  // Query data
  const searchParams = useMemo(
    () => ({ search: debouncedSearch.trim() || undefined }),
    [debouncedSearch],
  )
  const listParams = useMemo(
    () => (licenseStatus ? { ...searchParams, status: licenseStatus } : searchParams),
    [searchParams, licenseStatus],
  )

  const allPractitioners = useMedicalPractitioners(searchParams)
  const practitioners = useMedicalPractitioners(listParams)
  const outlets = useOutlets()
  const specialties = useSpecialties()

  type PractitionerItem = NonNullable<typeof practitioners.data>[number]

  // Mode Halaman Detail (selectedId !== '' menampilkan halaman detail praktisi)
  const [selectedId, setSelectedId] = useState('')
  const [selectedSnapshot, setSelectedSnapshot] = useState<PractitionerItem | null>(null)
  const selectedIdRef = useRef(selectedId)

  const [banner, setBanner] = useState<string | null>(null)
  const [err, setErr] = useState<string | null>(null)

  const [form, setForm] = useState(defaultForm)
  const [quota, setQuota] = useState(defaultQuota)

  useEffect(() => {
    selectedIdRef.current = selectedId
  }, [selectedId])

  const configsQuery = useQuery({
    queryKey: ['hr-schedule-configs', selectedId],
    queryFn: () => hrApi.listScheduleConfigs({ employee_id: selectedId }),
    enabled: Boolean(selectedId),
  })
  const configs = configsQuery.data ?? []

  // Reset halaman ke 1 saat debounced search berubah
  useEffect(() => {
    if (prevDebouncedSearchRef.current !== debouncedSearch) {
      prevDebouncedSearchRef.current = debouncedSearch
      setPage(1)
    }
  }, [debouncedSearch])

  // Simpan preferensi kolom ke localStorage
  useEffect(() => {
    try {
      window.localStorage.setItem(COLUMNS_STORAGE_KEY, JSON.stringify(visibleCols))
    } catch {
      // Abaikan error kuota / private mode
    }
  }, [visibleCols])

  // Tutup popover kolom saat klik di luar atau tekan Escape
  useEffect(() => {
    if (!colMenuOpen) return
    const handlePointer = (event: MouseEvent) => {
      if (colMenuRef.current && !colMenuRef.current.contains(event.target as Node)) {
        setColMenuOpen(false)
      }
    }
    const handleKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setColMenuOpen(false)
    }
    document.addEventListener('mousedown', handlePointer)
    document.addEventListener('keydown', handleKey)
    return () => {
      document.removeEventListener('mousedown', handlePointer)
      document.removeEventListener('keydown', handleKey)
    }
  }, [colMenuOpen])

  // Auto-reveal kolom tanggal jika filter tanggal diaktifkan
  useEffect(() => {
    if (!sipFrom && !sipTo) return
    setVisibleCols((prev) => (prev.sip_expiry_date ? prev : { ...prev, sip_expiry_date: true }))
  }, [sipFrom, sipTo])

  useEffect(() => {
    if (!strFrom && !strTo) return
    setVisibleCols((prev) => (prev.str_expiry_date ? prev : { ...prev, str_expiry_date: true }))
  }, [strFrom, strTo])

  const sipRangeInvalid = Boolean(sipFrom && sipTo && sipTo < sipFrom)
  const strRangeInvalid = Boolean(strFrom && strTo && strTo < strFrom)

  const secondaryFilters = useMemo<SecondaryFilters>(
    () => ({
      specialtyFilter,
      roleFilter,
      sipFrom,
      sipTo,
      strFrom,
      strTo,
      sipRangeInvalid,
      strRangeInvalid,
    }),
    [specialtyFilter, roleFilter, sipFrom, sipTo, strFrom, strTo, sipRangeInvalid, strRangeInvalid],
  )

  const summaryBaseList = useMemo(
    () => (allPractitioners.data ?? []).filter((p) => matchesSecondaryFilters(p, secondaryFilters)),
    [allPractitioners.data, secondaryFilters],
  )

  const stats = useMemo(() => {
    let valid = 0
    let expiringSoon = 0
    let expired = 0
    let missing = 0
    for (const p of summaryBaseList) {
      const s = resolveLicenseStatus(p)
      if (s === 'VALID') valid += 1
      else if (s === 'EXPIRING_SOON') expiringSoon += 1
      else if (s === 'EXPIRED') expired += 1
      else missing += 1
    }
    return {
      total: summaryBaseList.length,
      valid,
      expiringSoon,
      expired,
      missing,
      issueTotal: expired + missing,
    }
  }, [summaryBaseList])

  const filteredList = useMemo(
    () => (practitioners.data ?? []).filter((p) => matchesSecondaryFilters(p, secondaryFilters)),
    [practitioners.data, secondaryFilters],
  )

  const selectedFromList = useMemo(
    () => (selectedId ? filteredList.find((p) => p.employee_id === selectedId) ?? null : null),
    [filteredList, selectedId],
  )
  const selectedFromAll = useMemo(
    () =>
      selectedId
        ? (allPractitioners.data ?? []).find((p) => p.employee_id === selectedId) ?? null
        : null,
    [allPractitioners.data, selectedId],
  )
  const selected =
    selectedFromList ??
    selectedFromAll ??
    (selectedSnapshot?.employee_id === selectedId ? selectedSnapshot : null)

  // Sinkronkan metadata header detail saat data refetch tanpa menimpa input form yang sedang diedit.
  useEffect(() => {
    const latest = selectedFromList ?? selectedFromAll
    if (latest) {
      setSelectedSnapshot(latest)
    }
  }, [selectedFromList, selectedFromAll])

  const currentIndexInList = useMemo(
    () => (selectedId ? filteredList.findIndex((p) => p.employee_id === selectedId) : -1),
    [filteredList, selectedId],
  )
  const prevPractitioner = currentIndexInList > 0 ? filteredList[currentIndexInList - 1] : null
  const nextPractitioner =
    currentIndexInList >= 0 && currentIndexInList < filteredList.length - 1
      ? filteredList[currentIndexInList + 1]
      : null

  const totalItems = filteredList.length
  const totalPages = Math.max(1, Math.ceil(totalItems / limit))
  const safePage = Math.min(page, totalPages)
  const pagedList = useMemo(
    () => filteredList.slice((safePage - 1) * limit, safePage * limit),
    [filteredList, safePage, limit],
  )
  const startRowIndex = totalItems === 0 ? 0 : (safePage - 1) * limit + 1
  const endRowIndex = totalItems === 0 ? 0 : (safePage - 1) * limit + pagedList.length
  const hasPrevPage = safePage > 1
  const hasNextPage = safePage < totalPages
  const pageNumbers = useMemo(() => getPageNumbers(safePage, totalPages), [safePage, totalPages])

  useEffect(() => {
    if (page > totalPages) setPage(totalPages)
  }, [page, totalPages])

  const specialtyNameById = useMemo(() => {
    const m = new Map<string, string>()
    for (const s of specialties.data ?? []) {
      if (s.id != null) {
        m.set(String(s.id), s.name || String(s.id))
      }
    }
    return m
  }, [specialties.data])

  const visibleColumns = useMemo(
    () => COLUMN_DEFS.filter((col) => col.locked || visibleCols[col.key]),
    [visibleCols],
  )

  const activeDateFilterCount = (sipFrom || sipTo ? 1 : 0) + (strFrom || strTo ? 1 : 0)
  const hasSummaryFilter =
    search.trim() !== '' || specialtyFilter !== '' || roleFilter !== '' || activeDateFilterCount > 0
  const hasActiveFilter = licenseStatus !== '' || hasSummaryFilter

  const hiddenActiveFilterLabels = useMemo(() => {
    const labels: string[] = []
    if ((sipFrom || sipTo) && !visibleCols.sip_expiry_date) labels.push('Exp. SIP')
    if ((strFrom || strTo) && !visibleCols.str_expiry_date) labels.push('Exp. STR')
    return labels
  }, [sipFrom, sipTo, strFrom, strTo, visibleCols.sip_expiry_date, visibleCols.str_expiry_date])

  const sipExceedsStr = Boolean(
    form.str_expiry_date && form.sip_expiry_date && form.sip_expiry_date > form.str_expiry_date,
  )
  const quotaTimeInvalid = Boolean(
    quota.start_time && quota.end_time && quota.end_time <= quota.start_time,
  )
  const formIsDirty = Boolean(selected && !isSameForm(form, mapPractitionerToForm(selected)))

  const clearFeedback = () => {
    setErr(null)
    setBanner(null)
  }

  const openDetail = (p: PractitionerItem) => {
    clearFeedback()
    setSelectedId(p.employee_id)
    setSelectedSnapshot(p)
    setForm(mapPractitionerToForm(p))
    setQuota(defaultQuota())
    if (typeof window !== 'undefined') {
      window.scrollTo({ top: 0, behavior: 'smooth' })
    }
  }

  const backToList = () => {
    clearFeedback()
    setSelectedId('')
    setSelectedSnapshot(null)
    if (typeof window !== 'undefined') {
      window.scrollTo({ top: 0, behavior: 'smooth' })
    }
  }

  const toggleColumn = (key: ColumnKey) => {
    const def = COLUMN_DEFS.find((c) => c.key === key)
    if (!def || def.locked) return
    setVisibleCols((prev) => ({ ...prev, [key]: !prev[key] }))
  }

  const showAllColumns = () => {
    const all = {} as Record<ColumnKey, boolean>
    for (const col of COLUMN_DEFS) all[col.key] = true
    setVisibleCols(all)
  }

  const resetColumns = () => setVisibleCols(getDefaultVisibleColumns())

  const clearDateFilters = () => {
    setSipFrom('')
    setSipTo('')
    setStrFrom('')
    setStrTo('')
    setPage(1)
  }

  const resetAllFilters = () => {
    setSearch('')
    setLicenseStatus('')
    setSpecialtyFilter('')
    setRoleFilter('')
    setSipFrom('')
    setSipTo('')
    setStrFrom('')
    setStrTo('')
    setPage(1)
  }

  const saveMedical = useMutation({
    mutationFn: ({
      employeeId,
      body,
    }: {
      employeeId: string
      body: {
        str_number: string | null
        str_expiry_date: string | null
        sip_number: string | null
        sip_expiry_date: string | null
        specialty_id: number | null
        is_doctor: boolean
        is_therapist: boolean
      }
    }) => hrApi.upsertMedicalDetail(employeeId, body),
    onSuccess: (_res, variables) => {
      setErr(null)
      setBanner('Data STR/SIP berhasil disimpan. Validasi: SIP ≤ STR (jika STR berakhir).')
      if (selectedIdRef.current === variables.employeeId) {
        setForm({
          str_number: variables.body.str_number || '',
          str_expiry_date: variables.body.str_expiry_date || '',
          sip_number: variables.body.sip_number || '',
          sip_expiry_date: variables.body.sip_expiry_date || '',
          specialty_id:
            variables.body.specialty_id != null ? String(variables.body.specialty_id) : '',
          is_doctor: variables.body.is_doctor,
          is_therapist: variables.body.is_therapist,
        })
      }
      void qc.invalidateQueries({ queryKey: ['hr-medical-practitioners'] })
      void qc.invalidateQueries({ queryKey: ['hr-employee-profile', variables.employeeId] })
      void qc.invalidateQueries({ queryKey: ['hr-employees'] })
      void qc.invalidateQueries({ queryKey: ['hr-employee-summary'] })
    },
    onError: (e) => {
      setBanner(null)
      setErr(extractErrorMessage(e, 'Gagal menyimpan data medis (cek aturan STR/SIP)'))
    },
  })

  const saveQuota = useMutation({
    mutationFn: ({
      body,
    }: {
      employeeId: string
      body: {
        employee_id: string
        outlet_id: number
        max_daily_slots: number
        day_of_week: number | null
        start_time: string | null
        end_time: string | null
        is_active: boolean
      }
    }) => hrApi.createScheduleConfig(body),
    onSuccess: (_res, variables) => {
      setErr(null)
      setBanner('Kuota/jadwal praktik berhasil ditambahkan.')
      if (selectedIdRef.current === variables.employeeId) {
        setQuota(defaultQuota())
      }
      void qc.invalidateQueries({ queryKey: ['hr-schedule-configs', variables.employeeId] })
      void qc.invalidateQueries({ queryKey: ['hr-employee-profile', variables.employeeId] })
    },
    onError: (e) => {
      setBanner(null)
      setErr(extractErrorMessage(e, 'Gagal menambah kuota praktik'))
    },
  })

  const removeConfig = useMutation({
    mutationFn: ({ id }: { id: string; employeeId: string }) => hrApi.deleteScheduleConfig(id),
    onSuccess: (_res, variables) => {
      setErr(null)
      setBanner('Aturan kuota dihapus.')
      void qc.invalidateQueries({ queryKey: ['hr-schedule-configs', variables.employeeId] })
      void qc.invalidateQueries({ queryKey: ['hr-employee-profile', variables.employeeId] })
    },
    onError: (e) => {
      setBanner(null)
      setErr(extractErrorMessage(e, 'Gagal menghapus kuota'))
    },
  })

  const handleSaveMedical = (employeeId: string) => {
    clearFeedback()

    const strNumber = form.str_number.trim()
    const strExpiry = form.str_expiry_date.trim()
    const sipNumber = form.sip_number.trim()
    const sipExpiry = form.sip_expiry_date.trim()

    if (strExpiry && !strNumber) {
      setErr('Isi nomor STR jika mengisi masa berlaku STR.')
      return
    }
    if (sipExpiry && !sipNumber) {
      setErr('Isi nomor SIP jika mengisi masa berlaku SIP.')
      return
    }
    if (strExpiry && sipExpiry && sipExpiry > strExpiry) {
      setErr('Masa berlaku SIP tidak boleh melewati masa berlaku STR.')
      return
    }

    saveMedical.mutate({
      employeeId,
      body: {
        str_number: strNumber || null,
        str_expiry_date: strExpiry || null, // NULL = STR seumur hidup
        sip_number: sipNumber || null,
        sip_expiry_date: sipExpiry || null,
        specialty_id: form.specialty_id ? Number(form.specialty_id) : null,
        is_doctor: form.is_doctor,
        is_therapist: form.is_therapist,
      },
    })
  }

  const handleSaveQuota = (employeeId: string) => {
    clearFeedback()

    if (!quota.outlet_id) {
      setErr('Pilih cabang untuk kuota.')
      return
    }
    const maxSlots = Number(quota.max_daily_slots)
    if (!Number.isInteger(maxSlots) || maxSlots < 1) {
      setErr('Maks. slot/hari harus berupa angka bulat minimal 1.')
      return
    }
    const startTime = quota.start_time.trim()
    const endTime = quota.end_time.trim()
    if ((startTime && !endTime) || (!startTime && endTime)) {
      setErr('Jam mulai dan jam selesai harus diisi berpasangan (atau kosongkan keduanya).')
      return
    }
    if (startTime && endTime && endTime <= startTime) {
      setErr('Jam selesai praktik harus lebih besar dari jam mulai.')
      return
    }

    saveQuota.mutate({
      employeeId,
      body: {
        employee_id: employeeId,
        outlet_id: Number(quota.outlet_id),
        max_daily_slots: maxSlots,
        day_of_week: quota.day_of_week === '' ? null : Number(quota.day_of_week),
        start_time: startTime || null,
        end_time: endTime || null,
        is_active: true,
      },
    })
  }

  // ===================== HALAMAN DETAIL PRAKTISI =====================
  if (selectedId && selected) {
    const detailStatus = resolveLicenseStatus(selected)
    const strDays = selected.str_expiry_date
      ? diffDaysFromToday(toDateInput(selected.str_expiry_date))
      : null
    const sipDays = selected.sip_expiry_date
      ? diffDaysFromToday(toDateInput(selected.sip_expiry_date))
      : null
    const activeConfigs = configs.filter((c) => c.is_active !== false)
    const distinctOutletCount = new Set(
      activeConfigs.filter((c) => c.outlet_id != null).map((c) => String(c.outlet_id)),
    ).size

    return (
      <div className="space-y-5">
        <PageHeader
          eyebrow="Medical Compliance / Detail Praktisi"
          title={selected.employee_name || 'Detail Praktisi'}
          description="Kelola nomor & masa berlaku STR/SIP serta aturan kuota praktik per cabang untuk praktisi ini."
          actions={
            <div className="flex flex-wrap items-center gap-2">
              <Button type="button" variant="secondary" onClick={backToList}>
                <ArrowLeft className="h-4 w-4" />
                Kembali ke Daftar
              </Button>
              <Button
                type="button"
                variant="secondary"
                disabled={practitioners.isFetching || configsQuery.isFetching}
                onClick={() => {
                  void qc.invalidateQueries({ queryKey: ['hr-medical-practitioners'] })
                  void qc.invalidateQueries({ queryKey: ['hr-schedule-configs', selectedId] })
                }}
              >
                <RefreshCw
                  className={`h-4 w-4 ${
                    practitioners.isFetching || configsQuery.isFetching ? 'animate-spin' : ''
                  }`}
                />
                Muat Ulang
              </Button>
            </div>
          }
        />

        {/* Bar identitas & navigasi antar praktisi */}
        <div className="flex flex-col gap-4 rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4 sm:flex-row sm:items-center sm:justify-between sm:p-5">
          <div className="flex min-w-0 items-center gap-4">
            <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-2xl border border-[var(--primary)]/30 bg-[var(--primary-soft-bg)] text-[var(--primary)]">
              <UserRound className="h-6 w-6" />
            </div>
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="truncate text-base font-bold text-[var(--text-primary)]">
                  {selected.employee_name || 'Praktisi'}
                </h2>
                <MedicalLicenseBadge detail={selected} />
              </div>
              <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-[var(--text-secondary)]">
                <span className="font-mono">{selected.employee_number || 'NIP belum diisi'}</span>
                <span>•</span>
                <span>{selected.specialty_name || 'Tanpa spesialisasi'}</span>
                {selected.is_doctor && <Badge tone="primary">Dokter</Badge>}
                {selected.is_therapist && <Badge tone="info">Terapis</Badge>}
              </div>
            </div>
          </div>

          {currentIndexInList >= 0 && (
            <div className="flex shrink-0 items-center gap-2">
              <span className="text-[11px] font-medium tabular-nums text-[var(--text-secondary)]">
                {currentIndexInList + 1} / {filteredList.length}
              </span>
              <button
                type="button"
                disabled={!prevPractitioner}
                onClick={() => prevPractitioner && openDetail(prevPractitioner)}
                aria-label="Praktisi sebelumnya"
                className="inline-flex h-8 items-center gap-1 rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-2.5 text-xs font-semibold text-[var(--text-primary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)] disabled:cursor-not-allowed disabled:opacity-40"
              >
                <ChevronLeft className="h-3.5 w-3.5" />
                Sebelumnya
              </button>
              <button
                type="button"
                disabled={!nextPractitioner}
                onClick={() => nextPractitioner && openDetail(nextPractitioner)}
                aria-label="Praktisi berikutnya"
                className="inline-flex h-8 items-center gap-1 rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-2.5 text-xs font-semibold text-[var(--text-primary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)] disabled:cursor-not-allowed disabled:opacity-40"
              >
                Berikutnya
                <ChevronRight className="h-3.5 w-3.5" />
              </button>
            </div>
          )}
        </div>

        {/* 4 Ringkasan Cepat Lisensi & Kuota */}
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
          <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
            <div className="flex items-center justify-between gap-2">
              <p className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                Status Kepatuhan
              </p>
              <Badge tone={STATUS_TONE[detailStatus]}>{STATUS_LABEL[detailStatus]}</Badge>
            </div>
            <p className="mt-2 text-sm font-bold text-[var(--text-primary)]">
              {detailStatus === 'VALID'
                ? 'Siap Praktik'
                : detailStatus === 'EXPIRING_SOON'
                  ? 'Perlu Perpanjangan'
                  : detailStatus === 'EXPIRED'
                    ? 'Izin Kedaluwarsa'
                    : 'Data Belum Lengkap'}
            </p>
            <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
              Evaluasi otomatis dari STR & SIP
            </p>
          </div>

          <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
            <div className="flex items-center justify-between gap-2">
              <p className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                Masa Berlaku STR
              </p>
              <CalendarRange className="h-4 w-4 text-indigo-500" />
            </div>
            <p className="mt-2 text-sm font-bold text-[var(--text-primary)]">
              {selected.str_expiry_date
                ? fmtShortDate(selected.str_expiry_date)
                : selected.str_number
                  ? 'Seumur hidup'
                  : 'Belum diisi'}
              {renderExpiryHint(strDays)}
            </p>
            <p className="mt-1 truncate font-mono text-[11px] text-[var(--text-secondary)]">
              {selected.str_number || 'No. STR belum tersedia'}
            </p>
          </div>

          <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
            <div className="flex items-center justify-between gap-2">
              <p className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                Masa Berlaku SIP
              </p>
              <CalendarRange className="h-4 w-4 text-amber-500" />
            </div>
            <p className="mt-2 text-sm font-bold text-[var(--text-primary)]">
              {selected.sip_expiry_date ? fmtShortDate(selected.sip_expiry_date) : 'Belum diisi'}
              {renderExpiryHint(sipDays)}
            </p>
            <p className="mt-1 truncate font-mono text-[11px] text-[var(--text-secondary)]">
              {selected.sip_number || 'No. SIP belum tersedia'}
            </p>
          </div>

          <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4">
            <div className="flex items-center justify-between gap-2">
              <p className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                Kuota Praktik Aktif
              </p>
              <Building2 className="h-4 w-4 text-emerald-500" />
            </div>
            <p className="mt-2 text-sm font-bold tabular-nums text-[var(--text-primary)]">
              {configsQuery.isLoading ? 'Memuat...' : `${activeConfigs.length} aturan kuota`}
            </p>
            <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
              {configsQuery.isLoading
                ? 'Mengambil data cabang...'
                : distinctOutletCount > 0
                  ? `Tersebar di ${distinctOutletCount} cabang`
                  : 'Belum ada cabang terdaftar'}
            </p>
          </div>
        </div>

        {err && (
          <Alert tone="error" onClose={clearFeedback}>
            {err}
          </Alert>
        )}
        {banner && (
          <Alert tone="success" onClose={clearFeedback}>
            {banner}
          </Alert>
        )}

        <div className="grid gap-5 xl:grid-cols-[1fr_1.15fr]">
          <SectionCard
            title="Form STR / SIP"
            description="Aturan: SIP wajib ≤ STR. Masa berlaku STR kosong berarti seumur hidup."
            actions={formIsDirty ? <Badge tone="warning">Belum disimpan</Badge> : undefined}
          >
            <div className="space-y-4">
              <div className="grid gap-3 md:grid-cols-2">
                <Field label="Nomor STR">
                  <TextInput
                    value={form.str_number}
                    onChange={(e) => setForm({ ...form, str_number: e.target.value })}
                  />
                </Field>
                <Field label="Masa Berlaku STR (kosong = seumur hidup)">
                  <TextInput
                    type="date"
                    value={form.str_expiry_date}
                    onChange={(e) => setForm({ ...form, str_expiry_date: e.target.value })}
                  />
                </Field>
                <Field label="Nomor SIP">
                  <TextInput
                    value={form.sip_number}
                    onChange={(e) => setForm({ ...form, sip_number: e.target.value })}
                  />
                </Field>
                <Field label="Masa Berlaku SIP">
                  <TextInput
                    type="date"
                    value={form.sip_expiry_date}
                    max={form.str_expiry_date || undefined}
                    onChange={(e) => setForm({ ...form, sip_expiry_date: e.target.value })}
                  />
                </Field>
                <Field label="Spesialisasi">
                  <SelectInput
                    value={form.specialty_id}
                    onChange={(e) => setForm({ ...form, specialty_id: e.target.value })}
                  >
                    <option value="">(Opsional)</option>
                    {(specialties.data ?? []).map((s) => (
                      <option key={String(s.id)} value={String(s.id)}>
                        {s.name || String(s.id)}
                      </option>
                    ))}
                  </SelectInput>
                </Field>
                <div className="flex items-end gap-4 pb-1">
                  <Toggle
                    checked={form.is_doctor}
                    onChange={(v) => setForm({ ...form, is_doctor: v })}
                    label="Dokter"
                  />
                  <Toggle
                    checked={form.is_therapist}
                    onChange={(v) => setForm({ ...form, is_therapist: v })}
                    label="Terapis"
                  />
                </div>
              </div>

              {sipExceedsStr && (
                <p className="text-xs font-medium text-red-600">
                  Masa berlaku SIP tidak boleh melewati masa berlaku STR.
                </p>
              )}

              <div className="flex flex-wrap justify-end gap-2 border-t border-[var(--border-card)] pt-3">
                <Button
                  type="button"
                  variant="secondary"
                  disabled={!formIsDirty}
                  onClick={() => {
                    setForm(mapPractitionerToForm(selected))
                    clearFeedback()
                  }}
                >
                  <RotateCcw className="h-4 w-4" />
                  Reset Form
                </Button>
                <Button
                  type="button"
                  variant="primary"
                  disabled={saveMedical.isPending}
                  onClick={() => handleSaveMedical(selected.employee_id)}
                >
                  {saveMedical.isPending ? (
                    <Loader2 className="h-4 w-4 animate-spin" />
                  ) : (
                    <ShieldCheck className="h-4 w-4" />
                  )}
                  Simpan STR/SIP
                </Button>
              </div>
            </div>
          </SectionCard>

          <SectionCard
            title="Kuota Praktik per Cabang"
            description="Atur slot harian & jam praktik (mendukung dokter perbantuan/floating)."
            actions={
              <Button
                type="button"
                variant="secondary"
                disabled={configsQuery.isFetching}
                onClick={() => void configsQuery.refetch()}
              >
                <RefreshCw className={`h-4 w-4 ${configsQuery.isFetching ? 'animate-spin' : ''}`} />
                Muat Kuota
              </Button>
            }
          >
            <div className="space-y-4">
              <div className="grid gap-3 md:grid-cols-2">
                <Field label="Cabang" required>
                  <SelectInput
                    value={quota.outlet_id}
                    onChange={(e) => setQuota({ ...quota, outlet_id: e.target.value })}
                  >
                    <option value="">Pilih cabang</option>
                    {(outlets.data ?? []).map((o) => (
                      <option key={String(o.id)} value={String(o.id)}>
                        [{o.code || '-'}] {o.name || String(o.id)}
                      </option>
                    ))}
                  </SelectInput>
                </Field>
                <Field label="Maks. Slot / Hari" required>
                  <TextInput
                    type="number"
                    min={1}
                    value={quota.max_daily_slots}
                    onChange={(e) => setQuota({ ...quota, max_daily_slots: e.target.value })}
                  />
                </Field>
                <Field label="Hari (opsional)">
                  <SelectInput
                    value={quota.day_of_week}
                    onChange={(e) => setQuota({ ...quota, day_of_week: e.target.value })}
                  >
                    <option value="">Semua hari</option>
                    {DAYS_OF_WEEK.map((d, i) => (
                      <option key={d} value={String(i)}>
                        {d}
                      </option>
                    ))}
                  </SelectInput>
                </Field>
                <div className="grid grid-cols-2 gap-2">
                  <Field label="Mulai">
                    <TextInput
                      type="time"
                      value={quota.start_time}
                      onChange={(e) => setQuota({ ...quota, start_time: e.target.value })}
                    />
                  </Field>
                  <Field label="Selesai">
                    <TextInput
                      type="time"
                      value={quota.end_time}
                      onChange={(e) => setQuota({ ...quota, end_time: e.target.value })}
                    />
                  </Field>
                </div>
              </div>

              {quotaTimeInvalid && (
                <p className="text-xs font-medium text-red-600">
                  Jam selesai praktik harus lebih besar dari jam mulai.
                </p>
              )}

              <div className="flex justify-end">
                <Button
                  type="button"
                  variant="secondary"
                  disabled={saveQuota.isPending}
                  onClick={() => handleSaveQuota(selected.employee_id)}
                >
                  {saveQuota.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
                  Tambah Kuota
                </Button>
              </div>

              <div className="border-t border-[var(--border-card)] pt-4">
                {configsQuery.isLoading ? (
                  <LoadingBlock label="Memuat kuota praktik..." />
                ) : configsQuery.isError ? (
                  <Alert tone="error">
                    {extractErrorMessage(configsQuery.error, 'Gagal memuat kuota praktik')}
                  </Alert>
                ) : configs.length === 0 ? (
                  <EmptyState
                    icon={Stethoscope}
                    title="Belum ada kuota praktik"
                    description="Tambahkan aturan slot harian dan jam praktik per cabang untuk praktisi ini."
                  />
                ) : (
                  <div className="grid gap-3 md:grid-cols-2">
                    {configs.map((c) => (
                      <PractitionerQuotaCard
                        key={c.id}
                        config={c}
                        canEdit
                        onDelete={(id) => {
                          if (removeConfig.isPending) return
                          if (confirm('Hapus aturan kuota praktik ini?')) {
                            removeConfig.mutate({ id, employeeId: selected.employee_id })
                          }
                        }}
                      />
                    ))}
                  </div>
                )}
              </div>
            </div>
          </SectionCard>
        </div>
      </div>
    )
  }

  // ===================== HALAMAN DAFTAR PRAKTISI =====================
  const isSummaryLoading = allPractitioners.isLoading

  const renderCell = (p: PractitionerItem, key: ColumnKey) => {
    switch (key) {
      case 'practitioner':
        return (
          <td key={key} className="px-4 py-3">
            <div className="flex items-center gap-3">
              <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-[var(--border-card)] bg-[var(--bg-subtle)] text-[var(--text-secondary)]">
                <UserRound className="h-4 w-4" />
              </div>
              <div className="min-w-0">
                <p className="truncate text-sm font-semibold text-[var(--text-primary)]">
                  {p.employee_name || 'Praktisi'}
                </p>
                {!visibleCols.employee_number && p.employee_number ? (
                  <p className="truncate font-mono text-[11px] text-[var(--text-secondary)]">
                    {p.employee_number}
                  </p>
                ) : !visibleCols.specialty && p.specialty_name ? (
                  <p className="truncate text-[11px] text-[var(--text-secondary)]">
                    {p.specialty_name}
                  </p>
                ) : null}
              </div>
            </div>
          </td>
        )
      case 'employee_number':
        return (
          <td
            key={key}
            className="whitespace-nowrap px-4 py-3 font-mono text-xs text-[var(--text-secondary)]"
          >
            {p.employee_number || '-'}
          </td>
        )
      case 'specialty':
        return (
          <td key={key} className="px-4 py-3 text-xs text-[var(--text-primary)]">
            {p.specialty_name || (
              <span className="text-[var(--text-secondary)]">Tanpa spesialisasi</span>
            )}
          </td>
        )
      case 'role':
        return (
          <td key={key} className="whitespace-nowrap px-4 py-3">
            {p.is_doctor || p.is_therapist ? (
              <div className="flex flex-wrap items-center gap-1">
                {p.is_doctor && <Badge tone="primary">Dokter</Badge>}
                {p.is_therapist && <Badge tone="info">Terapis</Badge>}
              </div>
            ) : (
              <span className="text-xs text-[var(--text-secondary)]">-</span>
            )}
          </td>
        )
      case 'sip_number':
        return (
          <td
            key={key}
            className="whitespace-nowrap px-4 py-3 font-mono text-xs text-[var(--text-secondary)]"
          >
            {p.sip_number || '-'}
          </td>
        )
      case 'sip_expiry_date': {
        const days = p.sip_expiry_date ? diffDaysFromToday(toDateInput(p.sip_expiry_date)) : null
        return (
          <td key={key} className="whitespace-nowrap px-4 py-3 text-xs text-[var(--text-secondary)]">
            {p.sip_expiry_date ? (
              <>
                <span
                  className={
                    days !== null && days < 0
                      ? 'font-semibold text-red-600'
                      : days !== null && days <= EXPIRING_SOON_DAYS
                        ? 'font-semibold text-amber-700'
                        : ''
                  }
                >
                  {fmtShortDate(p.sip_expiry_date)}
                </span>
                {renderExpiryHint(days)}
              </>
            ) : (
              '-'
            )}
          </td>
        )
      }
      case 'str_number':
        return (
          <td
            key={key}
            className="whitespace-nowrap px-4 py-3 font-mono text-xs text-[var(--text-secondary)]"
          >
            {p.str_number || '-'}
          </td>
        )
      case 'str_expiry_date': {
        if (!p.str_expiry_date) {
          return (
            <td key={key} className="whitespace-nowrap px-4 py-3 text-xs text-[var(--text-secondary)]">
              {p.str_number ? <Badge tone="info">Seumur hidup</Badge> : '-'}
            </td>
          )
        }
        const days = diffDaysFromToday(toDateInput(p.str_expiry_date))
        return (
          <td key={key} className="whitespace-nowrap px-4 py-3 text-xs text-[var(--text-secondary)]">
            <span
              className={
                days !== null && days < 0
                  ? 'font-semibold text-red-600'
                  : days !== null && days <= EXPIRING_SOON_DAYS
                    ? 'font-semibold text-amber-700'
                    : ''
              }
            >
              {fmtShortDate(p.str_expiry_date)}
            </span>
            {renderExpiryHint(days)}
          </td>
        )
      }
      case 'license_status':
        return (
          <td key={key} className="whitespace-nowrap px-4 py-3">
            <MedicalLicenseBadge detail={p} />
          </td>
        )
      case 'actions':
        return (
          <td key={key} className="whitespace-nowrap px-4 py-3 text-right">
            <div
              className="inline-flex items-center justify-end"
              onClick={(event) => event.stopPropagation()}
            >
              <button
                type="button"
                onClick={() => openDetail(p)}
                className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] px-3 py-1.5 text-xs font-semibold text-[var(--text-primary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)]"
              >
                <Eye className="h-3.5 w-3.5" />
                Detail
              </button>
            </div>
          </td>
        )
    }
  }

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="HR & Attendance"
        title="Medical Compliance"
        description="Pantau STR/SIP dokter & terapis, masa berlaku, dan kuota praktik per cabang (floating doctor ready). Klik baris untuk membuka halaman detail."
        actions={
          <Button
            variant="secondary"
            disabled={practitioners.isFetching || allPractitioners.isFetching}
            onClick={() => {
              void qc.invalidateQueries({ queryKey: ['hr-medical-practitioners'] })
            }}
          >
            <RefreshCw
              className={`h-4 w-4 ${
                practitioners.isFetching || allPractitioners.isFetching ? 'animate-spin' : ''
              }`}
            />
            Muat Ulang
          </Button>
        }
      />

      {err && (
        <Alert tone="error" onClose={clearFeedback}>
          {err}
        </Alert>
      )}
      {banner && (
        <Alert tone="success" onClose={clearFeedback}>
          {banner}
        </Alert>
      )}

      {/* Summary Cards */}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <button
          type="button"
          onClick={() => {
            setLicenseStatus('')
            setPage(1)
          }}
          className={`group relative overflow-hidden rounded-2xl border bg-gradient-to-br from-indigo-50/75 via-[var(--bg-surface)] to-[var(--bg-surface)] text-left transition duration-200 hover:-translate-y-0.5 hover:shadow-sm ${
            licenseStatus === ''
              ? 'border-indigo-300 ring-2 ring-indigo-200/70'
              : 'border-indigo-200/70 hover:border-indigo-300'
          }`}
        >
          <div className="h-1 w-full bg-indigo-500/80" />
          <div className="p-4">
            <div className="flex items-start justify-between gap-3">
              <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-indigo-100/85 text-indigo-600 ring-1 ring-indigo-200/70 transition group-hover:scale-105">
                <Stethoscope className="h-5 w-5" />
              </div>
              <Badge tone="primary">Total</Badge>
            </div>
            <p className="mt-3 text-[11px] font-semibold uppercase tracking-wider text-indigo-700/80">
              Total Praktisi
            </p>
            <div className="mt-1 flex items-baseline justify-between gap-2">
              <p className="text-2xl font-bold tabular-nums text-[var(--text-primary)]">
                {isSummaryLoading ? '—' : stats.total}
              </p>
              <span className="text-[11px] text-[var(--text-secondary)]">
                {isSummaryLoading ? 'Memuat...' : hasSummaryFilter ? 'Hasil filter' : 'Semua status'}
              </span>
            </div>
            <div className="mt-2.5 h-1.5 w-full overflow-hidden rounded-full bg-indigo-100">
              <div className="h-full w-full rounded-full bg-indigo-500/80" />
            </div>
          </div>
        </button>

        <button
          type="button"
          onClick={() => {
            setLicenseStatus((prev) => (prev === 'VALID' ? '' : 'VALID'))
            setPage(1)
          }}
          className={`group relative overflow-hidden rounded-2xl border bg-gradient-to-br from-emerald-50/75 via-[var(--bg-surface)] to-[var(--bg-surface)] text-left transition duration-200 hover:-translate-y-0.5 hover:shadow-sm ${
            licenseStatus === 'VALID'
              ? 'border-emerald-300 ring-2 ring-emerald-200/70'
              : 'border-emerald-200/70 hover:border-emerald-300'
          }`}
        >
          <div className="h-1 w-full bg-emerald-500/80" />
          <div className="p-4">
            <div className="flex items-start justify-between gap-3">
              <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-emerald-100/85 text-emerald-600 ring-1 ring-emerald-200/70 transition group-hover:scale-105">
                <ShieldCheck className="h-5 w-5" />
              </div>
              <Badge tone="success">
                {isSummaryLoading ? '—' : `${toPercent(stats.valid, stats.total)}%`}
              </Badge>
            </div>
            <p className="mt-3 text-[11px] font-semibold uppercase tracking-wider text-emerald-700/85">
              Aktif / Valid
            </p>
            <div className="mt-1 flex items-baseline justify-between gap-2">
              <p className="text-2xl font-bold tabular-nums text-[var(--text-primary)]">
                {isSummaryLoading ? '—' : stats.valid}
              </p>
              <span className="text-[11px] text-[var(--text-secondary)]">
                {isSummaryLoading ? 'Memuat...' : 'STR & SIP valid'}
              </span>
            </div>
            <div className="mt-2.5 h-1.5 w-full overflow-hidden rounded-full bg-emerald-100">
              <div
                className="h-full rounded-full bg-emerald-500/85 transition-all duration-300"
                style={{ width: `${isSummaryLoading ? 0 : toPercent(stats.valid, stats.total)}%` }}
              />
            </div>
          </div>
        </button>

        <button
          type="button"
          onClick={() => {
            setLicenseStatus((prev) => (prev === 'EXPIRING_SOON' ? '' : 'EXPIRING_SOON'))
            setPage(1)
          }}
          className={`group relative overflow-hidden rounded-2xl border bg-gradient-to-br from-amber-50/75 via-[var(--bg-surface)] to-[var(--bg-surface)] text-left transition duration-200 hover:-translate-y-0.5 hover:shadow-sm ${
            licenseStatus === 'EXPIRING_SOON'
              ? 'border-amber-300 ring-2 ring-amber-200/70'
              : 'border-amber-200/70 hover:border-amber-300'
          }`}
        >
          <div className="h-1 w-full bg-amber-500/80" />
          <div className="p-4">
            <div className="flex items-start justify-between gap-3">
              <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-amber-100/85 text-amber-600 ring-1 ring-amber-200/70 transition group-hover:scale-105">
                <Clock className="h-5 w-5" />
              </div>
              <Badge tone="warning">
                {isSummaryLoading ? '—' : `${toPercent(stats.expiringSoon, stats.total)}%`}
              </Badge>
            </div>
            <p className="mt-3 text-[11px] font-semibold uppercase tracking-wider text-amber-700/85">
              Segera Kedaluwarsa
            </p>
            <div className="mt-1 flex items-baseline justify-between gap-2">
              <p className="text-2xl font-bold tabular-nums text-[var(--text-primary)]">
                {isSummaryLoading ? '—' : stats.expiringSoon}
              </p>
              <span className="text-[11px] text-[var(--text-secondary)]">
                {isSummaryLoading ? 'Memuat...' : `≤ ${EXPIRING_SOON_DAYS} hari`}
              </span>
            </div>
            <div className="mt-2.5 h-1.5 w-full overflow-hidden rounded-full bg-amber-100">
              <div
                className="h-full rounded-full bg-amber-500/85 transition-all duration-300"
                style={{
                  width: `${isSummaryLoading ? 0 : toPercent(stats.expiringSoon, stats.total)}%`,
                }}
              />
            </div>
          </div>
        </button>

        <div
          className={`relative overflow-hidden rounded-2xl border bg-gradient-to-br from-rose-50/75 via-[var(--bg-surface)] to-[var(--bg-surface)] transition duration-200 hover:-translate-y-0.5 hover:shadow-sm ${
            licenseStatus === 'EXPIRED' || licenseStatus === 'MISSING'
              ? 'border-rose-300 ring-2 ring-rose-200/70'
              : 'border-rose-200/70 hover:border-rose-300'
          }`}
        >
          <div className="h-1 w-full bg-rose-500/80" />
          <div className="p-4">
            <div className="flex items-start justify-between gap-3">
              <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-rose-100/85 text-rose-600 ring-1 ring-rose-200/70">
                <ShieldAlert className="h-5 w-5" />
              </div>
              <Badge tone="danger">
                {isSummaryLoading ? '—' : `${toPercent(stats.issueTotal, stats.total)}%`}
              </Badge>
            </div>
            <p className="mt-3 text-[11px] font-semibold uppercase tracking-wider text-rose-700/85">
              Kedaluwarsa / Kurang
            </p>
            <div className="mt-1 flex items-baseline justify-between gap-2">
              <p className="text-2xl font-bold tabular-nums text-[var(--text-primary)]">
                {isSummaryLoading ? '—' : stats.issueTotal}
              </p>
              {isSummaryLoading ? (
                <span className="text-[11px] text-[var(--text-secondary)]">Memuat...</span>
              ) : (
                <div className="flex items-center gap-1.5 text-[11px]">
                  <button
                    type="button"
                    onClick={() => {
                      setLicenseStatus((prev) => (prev === 'EXPIRED' ? '' : 'EXPIRED'))
                      setPage(1)
                    }}
                    className={`rounded px-1.5 py-0.5 font-medium transition ${
                      licenseStatus === 'EXPIRED'
                        ? 'bg-rose-600 text-white'
                        : 'text-rose-700 hover:bg-rose-100'
                    }`}
                  >
                    {stats.expired} exp
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setLicenseStatus((prev) => (prev === 'MISSING' ? '' : 'MISSING'))
                      setPage(1)
                    }}
                    className={`rounded px-1.5 py-0.5 font-medium transition ${
                      licenseStatus === 'MISSING'
                        ? 'bg-rose-600 text-white'
                        : 'text-[var(--text-secondary)] hover:bg-rose-100 hover:text-rose-700'
                    }`}
                  >
                    {stats.missing} kurang
                  </button>
                </div>
              )}
            </div>
            <div className="mt-2.5 h-1.5 w-full overflow-hidden rounded-full bg-rose-100">
              <div
                className="h-full rounded-full bg-rose-500/85 transition-all duration-300"
                style={{
                  width: `${isSummaryLoading ? 0 : toPercent(stats.issueTotal, stats.total)}%`,
                }}
              />
            </div>
          </div>
        </div>
      </div>

      <SectionCard
        title="Daftar Praktisi & Status Lisensi"
        description="Klik baris atau tombol Detail untuk membuka halaman Form STR/SIP dan Kuota Praktik. Atur kolom tampilan melalui tombol Kolom."
      >
        <div className="space-y-4">
          {/* Baris kontrol utama */}
          <div className="flex flex-col gap-3 lg:flex-row lg:items-center">
            <div className="relative min-w-0 flex-1">
              <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
              <TextInput
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="Cari nama / NIP / nomor STR / nomor SIP..."
                className="pl-9 pr-9"
                aria-label="Cari praktisi"
              />
              {practitioners.isFetching ? (
                <Loader2 className="pointer-events-none absolute right-3 top-1/2 h-4 w-4 -translate-y-1/2 animate-spin text-[var(--text-secondary)]" />
              ) : search ? (
                <button
                  type="button"
                  onClick={() => {
                    setSearch('')
                    setPage(1)
                  }}
                  aria-label="Bersihkan pencarian"
                  className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded p-0.5 text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              ) : null}
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <div className="w-44">
                <SelectInput
                  value={licenseStatus}
                  onChange={(e) => {
                    setLicenseStatus(e.target.value as '' | LicenseStatusKey)
                    setPage(1)
                  }}
                  aria-label="Filter status STR atau SIP"
                >
                  <option value="">Semua status STR/SIP</option>
                  <option value="VALID">Aktif / Valid</option>
                  <option value="EXPIRING_SOON">Segera Kedaluwarsa</option>
                  <option value="EXPIRED">Kedaluwarsa</option>
                  <option value="MISSING">Belum Lengkap</option>
                </SelectInput>
              </div>

              <div className="w-44">
                <SelectInput
                  value={specialtyFilter}
                  onChange={(e) => {
                    setSpecialtyFilter(e.target.value)
                    setPage(1)
                  }}
                  aria-label="Filter spesialisasi"
                >
                  <option value="">Semua spesialisasi</option>
                  {(specialties.data ?? []).map((s) => (
                    <option key={String(s.id)} value={String(s.id)}>
                      {s.name || String(s.id)}
                    </option>
                  ))}
                </SelectInput>
              </div>

              <div className="w-40">
                <SelectInput
                  value={roleFilter}
                  onChange={(e) => {
                    setRoleFilter(e.target.value as RoleFilter)
                    setPage(1)
                  }}
                  aria-label="Filter peran praktisi"
                >
                  <option value="">Semua peran</option>
                  <option value="DOCTOR">Dokter</option>
                  <option value="THERAPIST">Terapis</option>
                  <option value="BOTH">Dokter & Terapis</option>
                </SelectInput>
              </div>

              <Button
                type="button"
                variant={showDateFilters || activeDateFilterCount > 0 ? 'primary' : 'secondary'}
                onClick={() => setShowDateFilters((v) => !v)}
              >
                <SlidersHorizontal className="h-4 w-4" />
                Filter Tanggal
                {activeDateFilterCount > 0 ? (
                  <span className="ml-1 inline-flex h-5 min-w-5 items-center justify-center rounded-full bg-white/20 px-1.5 text-[10px] font-bold">
                    {activeDateFilterCount}
                  </span>
                ) : null}
              </Button>

              {/* Column visibility toggle ala Filament */}
              <div ref={colMenuRef} className="relative">
                <Button
                  type="button"
                  variant={colMenuOpen ? 'primary' : 'secondary'}
                  onClick={() => setColMenuOpen((v) => !v)}
                >
                  <Columns3 className="h-4 w-4" />
                  Kolom
                  <span
                    className={`ml-1 rounded-md px-1.5 py-0.5 text-[10px] font-bold ${
                      colMenuOpen
                        ? 'bg-white/20 text-white'
                        : 'bg-[var(--bg-subtle)] text-[var(--text-secondary)]'
                    }`}
                  >
                    {visibleColumns.length}/{COLUMN_DEFS.length}
                  </span>
                </Button>

                {colMenuOpen && (
                  <div className="absolute right-0 z-30 mt-2 w-72 rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-3 shadow-lg">
                    <div className="mb-2 flex items-center justify-between gap-2 border-b border-[var(--border-card)] pb-2">
                      <span className="text-xs font-bold text-[var(--text-primary)]">
                        Tampilkan Kolom
                      </span>
                      <div className="flex items-center gap-2 text-[11px]">
                        <button
                          type="button"
                          onClick={showAllColumns}
                          className="font-semibold text-[var(--primary)] hover:underline"
                        >
                          Semua
                        </button>
                        <span className="text-[var(--border-card)]">|</span>
                        <button
                          type="button"
                          onClick={resetColumns}
                          className="font-semibold text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:underline"
                        >
                          Default
                        </button>
                      </div>
                    </div>

                    <div className="max-h-72 space-y-3 overflow-y-auto pr-1">
                      {COLUMN_GROUPS.map((group) => (
                        <div key={group} className="space-y-1">
                          <p className="px-1 text-[10px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                            {group}
                          </p>
                          {COLUMN_DEFS.filter((c) => c.group === group).map((col) => {
                            const checked = Boolean(col.locked || visibleCols[col.key])
                            return (
                              <button
                                key={col.key}
                                type="button"
                                disabled={col.locked}
                                onClick={() => toggleColumn(col.key)}
                                className={`flex w-full items-center justify-between gap-2 rounded-lg px-2 py-1.5 text-left text-xs transition ${
                                  col.locked
                                    ? 'cursor-not-allowed opacity-60'
                                    : 'hover:bg-[var(--bg-subtle)]'
                                }`}
                              >
                                <span className="flex items-center gap-2">
                                  <span
                                    className={`flex h-4 w-4 shrink-0 items-center justify-center rounded border transition ${
                                      checked
                                        ? 'border-[var(--primary)] bg-[var(--primary)] text-white'
                                        : 'border-[var(--border-card)] bg-[var(--bg-surface)]'
                                    }`}
                                  >
                                    {checked && <Check className="h-3 w-3" />}
                                  </span>
                                  <span className="font-medium text-[var(--text-primary)]">
                                    {col.label}
                                  </span>
                                </span>
                                {col.locked ? (
                                  <span className="text-[10px] text-[var(--text-secondary)]">
                                    Wajib
                                  </span>
                                ) : !col.defaultVisible ? (
                                  <span className="rounded bg-[var(--bg-subtle)] px-1.5 py-0.5 text-[10px] text-[var(--text-secondary)]">
                                    Opsional
                                  </span>
                                ) : null}
                              </button>
                            )
                          })}
                        </div>
                      ))}
                    </div>
                  </div>
                )}
              </div>
            </div>
          </div>

          {/* Panel Filter Tanggal (Masa Berlaku SIP & STR) */}
          {showDateFilters && (
            <div className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-subtle)]/50 p-4">
              <div className="grid gap-4 xl:grid-cols-2">
                <div className="space-y-2.5">
                  <div className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                    <CalendarRange className="h-3.5 w-3.5" />
                    Masa Berlaku SIP
                  </div>
                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <Field label="Dari Tanggal">
                      <TextInput
                        type="date"
                        value={sipFrom}
                        onChange={(e) => {
                          setSipFrom(e.target.value)
                          setPage(1)
                        }}
                      />
                    </Field>
                    <Field label="Sampai Tanggal">
                      <TextInput
                        type="date"
                        value={sipTo}
                        onChange={(e) => {
                          setSipTo(e.target.value)
                          setPage(1)
                        }}
                      />
                    </Field>
                  </div>
                  {sipRangeInvalid && (
                    <p className="text-xs font-medium text-red-600">
                      Tanggal akhir SIP tidak boleh lebih awal dari tanggal awal.
                    </p>
                  )}
                </div>

                <div className="space-y-2.5">
                  <div className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                    <CalendarRange className="h-3.5 w-3.5" />
                    Masa Berlaku STR
                  </div>
                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <Field label="Dari Tanggal">
                      <TextInput
                        type="date"
                        value={strFrom}
                        onChange={(e) => {
                          setStrFrom(e.target.value)
                          setPage(1)
                        }}
                      />
                    </Field>
                    <Field label="Sampai Tanggal">
                      <TextInput
                        type="date"
                        value={strTo}
                        onChange={(e) => {
                          setStrTo(e.target.value)
                          setPage(1)
                        }}
                      />
                    </Field>
                  </div>
                  {strRangeInvalid && (
                    <p className="text-xs font-medium text-red-600">
                      Tanggal akhir STR tidak boleh lebih awal dari tanggal awal.
                    </p>
                  )}
                </div>
              </div>

              {activeDateFilterCount > 0 && (
                <div className="mt-3 flex justify-end border-t border-[var(--border-card)] pt-3">
                  <Button type="button" variant="ghost" onClick={clearDateFilters}>
                    <RotateCcw className="h-3.5 w-3.5" />
                    Bersihkan Filter Tanggal
                  </Button>
                </div>
              )}
            </div>
          )}

          {/* Indikator chip filter aktif */}
          {hasActiveFilter && (
            <div className="flex flex-wrap items-center gap-2">
              {search.trim() && (
                <button
                  type="button"
                  onClick={() => {
                    setSearch('')
                    setPage(1)
                  }}
                  className="inline-flex items-center gap-1 rounded-full border border-[var(--border-card)] bg-[var(--bg-subtle)] px-2.5 py-1 text-[11px] font-medium text-[var(--text-primary)] hover:border-[var(--primary)]"
                >
                  Cari: “{search.trim()}”
                  <X className="h-3 w-3 text-[var(--text-secondary)]" />
                </button>
              )}
              {licenseStatus && (
                <button
                  type="button"
                  onClick={() => {
                    setLicenseStatus('')
                    setPage(1)
                  }}
                  className="inline-flex items-center gap-1 rounded-full border border-[var(--border-card)] bg-[var(--bg-subtle)] px-2.5 py-1 text-[11px] font-medium text-[var(--text-primary)] hover:border-[var(--primary)]"
                >
                  Status: {STATUS_LABEL[licenseStatus]}
                  <X className="h-3 w-3 text-[var(--text-secondary)]" />
                </button>
              )}
              {specialtyFilter && (
                <button
                  type="button"
                  onClick={() => {
                    setSpecialtyFilter('')
                    setPage(1)
                  }}
                  className="inline-flex items-center gap-1 rounded-full border border-[var(--border-card)] bg-[var(--bg-subtle)] px-2.5 py-1 text-[11px] font-medium text-[var(--text-primary)] hover:border-[var(--primary)]"
                >
                  Spesialisasi: {specialtyNameById.get(specialtyFilter) || specialtyFilter}
                  <X className="h-3 w-3 text-[var(--text-secondary)]" />
                </button>
              )}
              {roleFilter && (
                <button
                  type="button"
                  onClick={() => {
                    setRoleFilter('')
                    setPage(1)
                  }}
                  className="inline-flex items-center gap-1 rounded-full border border-[var(--border-card)] bg-[var(--bg-subtle)] px-2.5 py-1 text-[11px] font-medium text-[var(--text-primary)] hover:border-[var(--primary)]"
                >
                  Peran: {ROLE_LABEL[roleFilter]}
                  <X className="h-3 w-3 text-[var(--text-secondary)]" />
                </button>
              )}
              {(sipFrom || sipTo) && (
                <button
                  type="button"
                  onClick={() => {
                    setSipFrom('')
                    setSipTo('')
                    setPage(1)
                  }}
                  className="inline-flex items-center gap-1 rounded-full border border-amber-200 bg-amber-50 px-2.5 py-1 text-[11px] font-medium text-amber-800 hover:border-amber-400"
                >
                  Exp. SIP: {formatRangeLabel(sipFrom, sipTo)}
                  <X className="h-3 w-3" />
                </button>
              )}
              {(strFrom || strTo) && (
                <button
                  type="button"
                  onClick={() => {
                    setStrFrom('')
                    setStrTo('')
                    setPage(1)
                  }}
                  className="inline-flex items-center gap-1 rounded-full border border-indigo-200 bg-indigo-50 px-2.5 py-1 text-[11px] font-medium text-indigo-800 hover:border-indigo-400"
                >
                  Exp. STR: {formatRangeLabel(strFrom, strTo)}
                  <X className="h-3 w-3" />
                </button>
              )}
              <button
                type="button"
                onClick={resetAllFilters}
                className="inline-flex items-center gap-1 px-2 py-1 text-[11px] font-semibold text-[var(--text-secondary)] hover:text-[var(--primary)]"
              >
                <RotateCcw className="h-3 w-3" />
                Reset semua
              </button>
            </div>
          )}

          {hiddenActiveFilterLabels.length > 0 && (
            <Alert tone="warning">
              Filter aktif pada kolom <strong>{hiddenActiveFilterLabels.join(', ')}</strong> yang
              sedang disembunyikan. Buka menu <strong>Kolom</strong> untuk menampilkannya kembali.
            </Alert>
          )}

          {practitioners.isLoading ? (
            <LoadingBlock label="Memuat praktisi..." />
          ) : practitioners.isError ? (
            <Alert tone="error">
              {extractErrorMessage(practitioners.error, 'Gagal memuat daftar praktisi medis')}
            </Alert>
          ) : filteredList.length === 0 ? (
            <EmptyState
              icon={Stethoscope}
              title="Tidak ada praktisi yang cocok"
              description={
                hasActiveFilter
                  ? 'Ubah kata kunci pencarian, filter status/spesialisasi/tanggal, atau reset filter.'
                  : 'Isi detail STR/SIP pada karyawan berperan dokter atau terapis.'
              }
            />
          ) : (
            <>
              <div className="overflow-x-auto rounded-xl border border-[var(--border-card)]">
                <table
                  className="w-full border-collapse text-left text-xs"
                  style={{ minWidth: `${Math.max(780, visibleColumns.length * 135)}px` }}
                >
                  <thead>
                    <tr className="border-b border-[var(--border-card)] bg-[var(--bg-subtle)] text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">
                      {visibleColumns.map((col) => (
                        <th
                          key={col.key}
                          className={`whitespace-nowrap px-4 py-3 ${
                            col.key === 'actions' ? 'text-right' : ''
                          }`}
                        >
                          {col.label}
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[var(--border-card)] bg-[var(--bg-surface)]">
                    {pagedList.map((p) => (
                      <tr
                        key={p.id}
                        onClick={() => openDetail(p)}
                        className="cursor-pointer transition hover:bg-[var(--bg-muted)]/40"
                      >
                        {visibleColumns.map((col) => renderCell(p, col.key))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>

              {/* Footer Pagination */}
              <div className="flex flex-col gap-3 border-t border-[var(--border-card)] pt-3 sm:flex-row sm:items-center sm:justify-between">
                <div className="flex flex-wrap items-center gap-2 text-xs text-[var(--text-secondary)]">
                  <span>
                    Menampilkan{' '}
                    <span className="font-semibold tabular-nums text-[var(--text-primary)]">
                      {startRowIndex}–{endRowIndex}
                    </span>{' '}
                    dari{' '}
                    <span className="font-semibold tabular-nums text-[var(--text-primary)]">
                      {totalItems}
                    </span>{' '}
                    praktisi
                  </span>
                  {practitioners.isFetching && !practitioners.isLoading && (
                    <span className="inline-flex items-center gap-1 text-[var(--primary)]">
                      <Loader2 className="h-3 w-3 animate-spin" />
                      Memuat...
                    </span>
                  )}
                </div>

                <div className="flex flex-wrap items-center gap-2">
                  <div className="flex items-center gap-1.5 text-xs text-[var(--text-secondary)]">
                    <span>Baris</span>
                    <div className="w-20">
                      <SelectInput
                        value={String(limit)}
                        onChange={(e) => {
                          setLimit(Number(e.target.value))
                          setPage(1)
                        }}
                        aria-label="Jumlah baris per halaman"
                      >
                        {PAGE_SIZE_OPTIONS.map((sz) => (
                          <option key={sz} value={String(sz)}>
                            {sz}
                          </option>
                        ))}
                      </SelectInput>
                    </div>
                  </div>

                  <div className="flex items-center gap-1">
                    <button
                      type="button"
                      disabled={!hasPrevPage}
                      onClick={() => setPage(1)}
                      aria-label="Halaman pertama"
                      className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] text-[var(--text-secondary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)] disabled:cursor-not-allowed disabled:opacity-40"
                    >
                      <ChevronsLeft className="h-4 w-4" />
                    </button>
                    <button
                      type="button"
                      disabled={!hasPrevPage}
                      onClick={() => setPage((p) => Math.max(1, p - 1))}
                      aria-label="Halaman sebelumnya"
                      className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] text-[var(--text-secondary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)] disabled:cursor-not-allowed disabled:opacity-40"
                    >
                      <ChevronLeft className="h-4 w-4" />
                    </button>

                    {pageNumbers.map((item, idx) =>
                      item === 'ellipsis' ? (
                        <span
                          key={`ellipsis-${idx}`}
                          className="px-1.5 text-xs text-[var(--text-secondary)]"
                        >
                          …
                        </span>
                      ) : (
                        <button
                          key={item}
                          type="button"
                          onClick={() => setPage(item)}
                          className={`inline-flex h-8 min-w-8 items-center justify-center rounded-lg border px-2 text-xs font-semibold tabular-nums transition ${
                            item === safePage
                              ? 'border-[var(--primary)] bg-[var(--primary)] text-white'
                              : 'border-[var(--border-card)] bg-[var(--bg-surface)] text-[var(--text-primary)] hover:border-[var(--primary)] hover:text-[var(--primary)]'
                          }`}
                        >
                          {item}
                        </button>
                      ),
                    )}

                    <button
                      type="button"
                      disabled={!hasNextPage}
                      onClick={() => setPage((p) => p + 1)}
                      aria-label="Halaman berikutnya"
                      className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] text-[var(--text-secondary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)] disabled:cursor-not-allowed disabled:opacity-40"
                    >
                      <ChevronRight className="h-4 w-4" />
                    </button>
                    <button
                      type="button"
                      disabled={!hasNextPage}
                      onClick={() => setPage(totalPages)}
                      aria-label="Halaman terakhir"
                      className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--border-card)] bg-[var(--bg-surface)] text-[var(--text-secondary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)] disabled:cursor-not-allowed disabled:opacity-40"
                    >
                      <ChevronsRight className="h-4 w-4" />
                    </button>
                  </div>
                </div>
              </div>
            </>
          )}
        </div>
      </SectionCard>
    </div>
  )
}