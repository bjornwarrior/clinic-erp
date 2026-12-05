import { CheckCircle2, Clock, Forward, XCircle } from 'lucide-react'
import { Badge } from '../../catalog/ui'
import type { LeaveApproval } from '../types/hr'

export function LeaveApprovalStepper({ approvals }: { approvals?: LeaveApproval[] }) {
  if (!approvals || approvals.length === 0) {
    return (
      <div className="inline-flex items-center gap-1.5 text-xs text-[var(--text-secondary)]">
        <Clock className="h-3.5 w-3.5" />
        <span>Menunggu persetujuan atasan level 1</span>
      </div>
    )
  }

  return (
    <div className="flex flex-wrap items-center gap-2">
      {approvals.map((step) => {
        const icon =
          step.decision === 'APPROVED' ? (
            <CheckCircle2 className="h-3 w-3" />
          ) : step.decision === 'REJECTED' ? (
            <XCircle className="h-3 w-3" />
          ) : (
            <Forward className="h-3 w-3" />
          )
        const tone = step.decision === 'APPROVED' ? 'success' : step.decision === 'REJECTED' ? 'danger' : 'info'
        return (
          <Badge key={step.id} tone={tone}>
            {icon}
            L{step.approval_level}: {step.approver_name || 'Approver'} ({step.decision})
          </Badge>
        )
      })}
    </div>
  )
}
