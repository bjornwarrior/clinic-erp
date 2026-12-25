export const DEVICE_TYPE_OPTIONS: Array<{ value: string; label: string }> = [
  { value: 'MEDICAL', label: 'Alat Medis' },
  { value: 'POS', label: 'Mesin Kasir' },
  { value: 'EDC', label: 'Mesin EDC' },
  { value: 'SCANNER', label: 'Pemindai' },
  { value: 'RFID', label: 'Pembaca RFID' },
  { value: 'PRINTER', label: 'Pencetak' },
  { value: 'OTHER', label: 'Lainnya' },
]

const DEVICE_TYPE_LABELS: Record<string, string> = Object.fromEntries(
  DEVICE_TYPE_OPTIONS.map((option) => [option.value, option.label]),
)

const DEVICE_STATUS_LABELS: Record<string, string> = {
  AVAILABLE: 'Tersedia',
  IN_TRANSIT: 'Dalam Perjalanan',
  IN_USE: 'Digunakan',
  MAINTENANCE: 'Perawatan',
  RETIRED: 'Dipensiunkan',
}

export function deviceTypeLabel(value?: string | null): string {
  if (!value) return '-'
  return DEVICE_TYPE_LABELS[value.toUpperCase()] ?? value
}

export function deviceStatusLabel(value?: string | null): string {
  if (!value) return '-'
  return DEVICE_STATUS_LABELS[value.toUpperCase()] ?? value
}

export const DEVICE_STATUS_OPTIONS = Object.keys(DEVICE_STATUS_LABELS)
