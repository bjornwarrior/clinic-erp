import type {
  ButtonHTMLAttributes,
  InputHTMLAttributes,
  ReactNode,
  SelectHTMLAttributes,
  TextareaHTMLAttributes,
} from 'react'
import type { LucideIcon } from 'lucide-react'
import { Check, Minus, X } from 'lucide-react'

export type BadgeTone = 'primary' | 'success' | 'warning' | 'orange' | 'danger' | 'neutral' | 'info'

const badgeToneClasses: Record<BadgeTone, string> = {
  primary: 'bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]',
  success: 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400',
  warning: 'bg-amber-500/15 text-amber-600 dark:text-amber-400',
  orange: 'bg-orange-500/15 text-orange-600 dark:text-orange-400',
  danger: 'bg-rose-500/15 text-rose-600 dark:text-rose-400',
  neutral: 'bg-slate-500/15 text-slate-600 dark:text-slate-300',
  info: 'bg-sky-500/15 text-sky-600 dark:text-sky-400',
}

export function Badge({ children, tone = 'neutral' }: { children: ReactNode; tone?: BadgeTone }) {
  return (
    <span className={`inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-semibold ${badgeToneClasses[tone]}`}>
      {children}
    </span>
  )
}

export function PageHeader({
  title,
  description,
  actions,
  eyebrow,
}: {
  title: string
  description?: string
  actions?: ReactNode
  eyebrow?: string
}) {
  return (
    <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
      <div>
        {eyebrow && <p className="mb-1 text-[11px] font-bold uppercase tracking-[0.18em] text-[var(--primary)]">{eyebrow}</p>}
        <h1 className="text-2xl font-bold tracking-tight text-[var(--text-primary)]">{title}</h1>
        {description && <p className="mt-1 max-w-3xl text-sm text-[var(--text-secondary)]">{description}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </div>
  )
}

export function SectionCard({
  title,
  description,
  actions,
  children,
  className = '',
}: {
  title?: string
  description?: string
  actions?: ReactNode
  children: ReactNode
  className?: string
}) {
  return (
    <section className={`rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs ${className}`}>
      {(title || description || actions) && (
        <div className="flex flex-col gap-2 border-b border-[var(--border-card)] px-5 py-4 sm:flex-row sm:items-center sm:justify-between">
          <div>
            {title && <h2 className="text-sm font-bold uppercase tracking-wider text-[var(--text-primary)]">{title}</h2>}
            {description && <p className="mt-1 text-xs text-[var(--text-secondary)]">{description}</p>}
          </div>
          {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
        </div>
      )}
      <div className="p-5">{children}</div>
    </section>
  )
}

export function Field({
  label,
  htmlFor,
  required,
  hint,
  error,
  children,
}: {
  label: string
  htmlFor?: string
  required?: boolean
  hint?: string
  error?: string | null
  children: ReactNode
}) {
  return (
    <div>
      <label htmlFor={htmlFor} className="mb-1.5 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
        {label} {required && <span className="text-rose-500">*</span>}
      </label>
      {children}
      {hint && !error && <p className="mt-1 text-[11px] text-[var(--text-secondary)]">{hint}</p>}
      {error && <p className="mt-1 text-[11px] font-semibold text-rose-500">{error}</p>}
    </div>
  )
}

const inputClass =
  'w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none disabled:cursor-not-allowed disabled:opacity-60'

export function TextInput(props: InputHTMLAttributes<HTMLInputElement>) {
  const { className = '', ...rest } = props
  return <input {...rest} className={`${inputClass} ${className}`} />
}

export function TextArea(props: TextareaHTMLAttributes<HTMLTextAreaElement>) {
  const { className = '', ...rest } = props
  return <textarea {...rest} className={`${inputClass} ${className}`} />
}

export function SelectInput(props: SelectHTMLAttributes<HTMLSelectElement>) {
  const { className = '', children, ...rest } = props
  return (
    <select {...rest} className={`${inputClass} ${className}`}>
      {children}
    </select>
  )
}

export function Button({
  variant = 'secondary',
  className = '',
  children,
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: 'primary' | 'secondary' | 'danger' | 'ghost'
}) {
  const variants: Record<string, string> = {
    primary: 'bg-[var(--primary)] text-white hover:bg-[var(--primary-hover)]',
    secondary: 'border border-[var(--border-card)] text-[var(--text-primary)] hover:border-[var(--primary)] hover:text-[var(--primary)]',
    danger: 'border border-rose-500/30 text-rose-600 hover:bg-rose-500/10 dark:text-rose-400',
    ghost: 'text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]',
  }
  return (
    <button
      type="button"
      {...rest}
      className={`inline-flex items-center justify-center gap-1.5 rounded-xl px-3.5 py-2 text-xs font-semibold transition disabled:cursor-not-allowed disabled:opacity-50 ${variants[variant]} ${className}`}
    >
      {children}
    </button>
  )
}

export function Toggle({
  checked,
  onChange,
  label,
  description,
  disabled,
}: {
  checked: boolean
  onChange: (next: boolean) => void
  label: string
  description?: string
  disabled?: boolean
}) {
  return (
    <div className="flex items-start justify-between gap-4 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-3">
      <div>
        <p className="text-xs font-semibold text-[var(--text-primary)]">{label}</p>
        {description && <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{description}</p>}
      </div>
      <button
        type="button"
        role="switch"
        aria-checked={checked}
        aria-label={label}
        disabled={disabled}
        onClick={() => onChange(!checked)}
        className={
          'relative mt-0.5 inline-flex h-6 w-11 shrink-0 items-center rounded-full border transition-colors disabled:opacity-50 ' +
          (checked ? 'border-[var(--primary)] bg-[var(--primary)]' : 'border-[var(--border-card)] bg-[var(--bg-muted)]')
        }
      >
        <span
          className={
            'inline-flex h-4 w-4 items-center justify-center rounded-full bg-white text-[var(--primary)] shadow-xs transition-transform ' +
            (checked ? 'translate-x-5' : 'translate-x-1')
          }
        >
          {checked ? <Check className="h-2.5 w-2.5 stroke-[3]" /> : <Minus className="h-2.5 w-2.5 stroke-[3]" />}
        </span>
      </button>
    </div>
  )
}

export interface TabItem {
  id: string
  label: string
  icon?: LucideIcon
  disabled?: boolean
}

export function TabBar({
  tabs,
  active,
  onChange,
}: {
  tabs: TabItem[]
  active: string
  onChange: (id: string) => void
}) {
  return (
    <div className="overflow-x-auto rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-1.5 shadow-xs">
      <div className="flex min-w-max items-center gap-1">
        {tabs.map((tab) => {
          const Icon = tab.icon
          const isActive = tab.id === active
          return (
            <button
              key={tab.id}
              type="button"
              disabled={tab.disabled}
              onClick={() => onChange(tab.id)}
              className={
                'inline-flex items-center gap-2 rounded-xl px-4 py-2.5 text-xs font-semibold transition ' +
                (isActive
                  ? 'bg-[var(--primary)] text-white shadow-sm'
                  : 'text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)]') +
                (tab.disabled ? ' cursor-not-allowed opacity-45' : '')
              }
            >
              {Icon && <Icon className="h-4 w-4" />}
              {tab.label}
            </button>
          )
        })}
      </div>
    </div>
  )
}

export function Alert({
  tone = 'info',
  children,
  onClose,
}: {
  tone?: 'success' | 'error' | 'info' | 'warning'
  children: ReactNode
  onClose?: () => void
}) {
  const tones: Record<string, string> = {
    success: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400',
    error: 'border-rose-500/30 bg-rose-500/10 text-rose-600 dark:text-rose-400',
    info: 'border-sky-500/30 bg-sky-500/10 text-sky-600 dark:text-sky-400',
    warning: 'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-400',
  }
  return (
    <div className={`flex items-start justify-between gap-3 rounded-xl border px-4 py-3 text-sm ${tones[tone]}`}>
      <div className="whitespace-pre-line">{children}</div>
      {onClose && (
        <button type="button" onClick={onClose} className="mt-0.5 opacity-70 hover:opacity-100" aria-label="Tutup notifikasi">
          <X className="h-4 w-4" />
        </button>
      )}
    </div>
  )
}

export function EmptyState({
  icon: Icon,
  title,
  description,
  action,
}: {
  icon?: LucideIcon
  title: string
  description?: string
  action?: ReactNode
}) {
  return (
    <div className="flex flex-col items-center justify-center rounded-2xl border border-dashed border-[var(--border-card)] bg-[var(--bg-app-alt)] px-6 py-10 text-center">
      {Icon && (
        <span className="mb-3 flex h-11 w-11 items-center justify-center rounded-full bg-[var(--primary-soft-bg)] text-[var(--primary)]">
          <Icon className="h-5 w-5" />
        </span>
      )}
      <p className="text-sm font-semibold text-[var(--text-primary)]">{title}</p>
      {description && <p className="mt-1 max-w-md text-xs text-[var(--text-secondary)]">{description}</p>}
      {action && <div className="mt-4">{action}</div>}
    </div>
  )
}

export function LoadingBlock({ label = 'Memuat data...' }: { label?: string }) {
  return (
    <div className="flex items-center justify-center rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-6 py-10 text-sm text-[var(--text-secondary)]">
      <span className="mr-3 h-4 w-4 animate-spin rounded-full border-2 border-[var(--primary)] border-t-transparent" />
      {label}
    </div>
  )
}

export function StatCard({
  label,
  value,
  subtext,
  tone = 'neutral',
}: {
  label: string
  value: string
  subtext?: string
  tone?: BadgeTone
}) {
  return (
    <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-4 py-3.5 shadow-xs">
      <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--text-secondary)]">{label}</p>
      <p className="mt-1 text-lg font-bold text-[var(--text-primary)]">{value}</p>
      {subtext && (
        <div className="mt-1">
          <Badge tone={tone}>{subtext}</Badge>
        </div>
      )}
    </div>
  )
}
