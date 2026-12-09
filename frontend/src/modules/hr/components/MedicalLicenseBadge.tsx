import { AlertTriangle, CheckCircle2, Clock, ShieldAlert } from 'lucide-react'
import { Badge, type BadgeTone } from '../../catalog/ui'
import type { MedicalPractitionerDetail } from '../types/hr'

export function MedicalLicenseBadge({ detail }: { detail: MedicalPractitionerDetail }) {
  const level = detail.alert_level ?? 'UNSET'
  const days = detail.days_until_sip

  const config: Record<string, { tone: BadgeTone; label: string; icon: typeof CheckCircle2 }> = {
    EXPIRED: { tone: 'danger', label: 'SIP Kedaluwarsa', icon: ShieldAlert },
    CRITICAL_30: { tone: 'danger', label: `H-${days ?? 0} Kritis`, icon: AlertTriangle },
    WARNING_60: { tone: 'warning', label: `H-${days ?? 0} Segera Perpanjang`, icon: Clock },
    NOTICE_90: { tone: 'info', label: `H-${days ?? 0} Pengingat`, icon: Clock },
    VALID: { tone: 'success', label: 'SIP Aktif', icon: CheckCircle2 },
    UNSET: { tone: 'neutral', label: 'Belum Diisi', icon: Clock },
  }

  const cfg = config[level] ?? config.UNSET
  const Icon = cfg.icon

  return (
    <div className="flex flex-wrap items-center gap-1.5">
      <Badge tone={cfg.tone}>
        <Icon className="h-3 w-3" />
        {cfg.label}
      </Badge>
      {detail.str_number && !detail.str_expiry_date && <Badge tone="primary">STR Seumur Hidup</Badge>}
    </div>
  )
}
