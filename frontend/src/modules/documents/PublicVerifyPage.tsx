import { useQuery } from '@tanstack/react-query'
import {
  Building2,
  CalendarDays,
  CheckCircle2,
  Clock3,
  FileText,
  Fingerprint,
  Hash,
  MapPin,
  ShieldAlert,
  ShieldCheck,
  ShieldX,
} from 'lucide-react'
import { useEffect } from 'react'
import { useParams } from 'react-router-dom'
import { extractErrorMessage, extractHttpStatus } from '../../api/client'
import { formatDateTime } from '../catalog/format'
import { documentsApi } from './api'
import type { PublicVerificationDTO } from './types'

const STATUS_META: Record<
  string,
  {
    title: string
    description: string
    wrapper: string
    iconWrapper: string
    badge: string
    Icon: typeof ShieldCheck
  }
> = {
  ACTIVE: {
    title: 'Dokumen Asli & Tercatat',
    description:
      'Dokumen ini terdaftar dalam arsip resmi penerbit dan belum pernah dibatalkan maupun digantikan.',
    wrapper: 'border-emerald-500/30 bg-emerald-500/10',
    iconWrapper: 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400',
    badge: 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-400',
    Icon: ShieldCheck,
  },
  SUPERSEDED: {
    title: 'Telah Digantikan',
    description:
      'Dokumen ini pernah diterbitkan, namun telah digantikan oleh versi yang lebih baru. Gunakan versi terbaru untuk keperluan resmi.',
    wrapper: 'border-amber-500/30 bg-amber-500/10',
    iconWrapper: 'bg-amber-500/15 text-amber-600 dark:text-amber-400',
    badge: 'bg-amber-500/15 text-amber-700 dark:text-amber-400',
    Icon: Clock3,
  },
  REVOKED: {
    title: 'Telah Dibatalkan',
    description:
      'Dokumen ini telah dibatalkan oleh penerbit dan tidak lagi berlaku sebagai dokumen resmi.',
    wrapper: 'border-rose-500/30 bg-rose-500/10',
    iconWrapper: 'bg-rose-500/15 text-rose-600 dark:text-rose-400',
    badge: 'bg-rose-500/15 text-rose-700 dark:text-rose-400',
    Icon: ShieldX,
  },
}

const FALLBACK_META = {
  title: 'Status Dokumen Tidak Dikenal',
  description: 'Status verifikasi dokumen tidak dapat dipastikan. Hubungi penerbit dokumen untuk konfirmasi.',
  wrapper: 'border-slate-500/30 bg-slate-500/10',
  iconWrapper: 'bg-slate-500/15 text-slate-600 dark:text-slate-300',
  badge: 'bg-slate-500/15 text-slate-700 dark:text-slate-300',
  Icon: ShieldAlert,
}

function statusMeta(status: string) {
  return STATUS_META[status.toUpperCase()] ?? FALLBACK_META
}

function DetailRow({
  icon: Icon,
  label,
  value,
  mono = false,
}: {
  icon: typeof FileText
  label: string
  value: string
  mono?: boolean
}) {
  return (
    <div className="flex items-start gap-3 rounded-xl border border-slate-200/80 bg-white px-3.5 py-3 dark:border-slate-700 dark:bg-slate-900">
      <span className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-300">
        <Icon className="h-4 w-4" />
      </span>
      <div className="min-w-0">
        <p className="text-[10px] font-bold uppercase tracking-wider text-slate-500 dark:text-slate-400">{label}</p>
        <p
          className={`mt-0.5 break-words text-sm font-semibold text-slate-900 dark:text-slate-100 ${
            mono ? 'font-mono' : ''
          }`}
        >
          {value}
        </p>
      </div>
    </div>
  )
}

function PublicResultCard({ data }: { data: PublicVerificationDTO }) {
  const meta = statusMeta(data.verification_status)
  const MetaIcon = meta.Icon
  const isInactive = data.verification_status === 'REVOKED' || data.verification_status === 'SUPERSEDED'

  return (
    <div className="space-y-4">
      <div className={`rounded-2xl border px-5 py-5 text-center ${meta.wrapper}`}>
        <span
          className={`mx-auto flex h-14 w-14 items-center justify-center rounded-full ${meta.iconWrapper}`}
        >
          <MetaIcon className="h-7 w-7" />
        </span>
        <h2 className="mt-3 text-lg font-black tracking-tight text-slate-900 dark:text-slate-50">{meta.title}</h2>
        <p className="mx-auto mt-1 max-w-md text-xs leading-relaxed text-slate-600 dark:text-slate-300">
          {meta.description}
        </p>
        <div className="mt-3 flex flex-wrap items-center justify-center gap-2">
          <span
            className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-[11px] font-bold ${meta.badge}`}
          >
            <MetaIcon className="h-3.5 w-3.5" />
            {data.status_label || meta.title}
          </span>
          <span className="inline-flex items-center gap-1.5 rounded-full bg-white/80 px-3 py-1 font-mono text-[11px] font-semibold text-slate-700 dark:bg-slate-900/70 dark:text-slate-200">
            {data.document_number}
          </span>
        </div>
      </div>

      {isInactive && (data.revoked_reason || data.revoked_date) ? (
        <div
          className={`rounded-2xl border px-4 py-3 text-xs ${
            data.verification_status === 'REVOKED'
              ? 'border-rose-500/30 bg-rose-500/10 text-rose-700 dark:text-rose-300'
              : 'border-amber-500/30 bg-amber-500/10 text-amber-800 dark:text-amber-300'
          }`}
        >
          {data.revoked_reason ? <p className="font-semibold">{data.revoked_reason}</p> : null}
          {data.revoked_date ? <p className="mt-1">Tanggal perubahan status: {data.revoked_date}</p> : null}
        </div>
      ) : null}

      <section className="rounded-2xl border border-slate-200 bg-white p-4 shadow-xs dark:border-slate-800 dark:bg-slate-950/40">
        <h3 className="mb-3 text-[11px] font-bold uppercase tracking-wider text-slate-500 dark:text-slate-400">
          Ringkasan Dokumen
        </h3>
        <div className="grid gap-2.5 sm:grid-cols-2">
          <DetailRow icon={FileText} label="Jenis Dokumen" value={data.document_type_name || '-'} />
          <DetailRow icon={Hash} label="Nomor Dokumen" value={data.document_number || '-'} mono />
          <DetailRow icon={Building2} label="Penerbit" value={data.company_name || '-'} />
          {data.outlet_name ? (
            <DetailRow icon={MapPin} label="Cabang Penerbit" value={data.outlet_name} />
          ) : null}
          <DetailRow icon={CalendarDays} label="Tanggal Terbit" value={data.issued_date || '-'} />
          <DetailRow
            icon={FileText}
            label="Versi Template"
            value={data.template_version ? `Versi ${data.template_version}` : '-'}
          />
          {data.summary_amount ? (
            <DetailRow icon={CheckCircle2} label="Ringkasan Nominal" value={data.summary_amount} />
          ) : null}
          <DetailRow
            icon={Fingerprint}
            label="Sidik Jari Dokumen (SHA-256)"
            value={data.fingerprint_short || '-'}
            mono
          />
        </div>
      </section>

      {data.signatories && data.signatories.length > 0 ? (
        <section className="rounded-2xl border border-slate-200 bg-white p-4 shadow-xs dark:border-slate-800 dark:bg-slate-950/40">
          <h3 className="mb-3 text-[11px] font-bold uppercase tracking-wider text-slate-500 dark:text-slate-400">
            Penanda Tangan Resmi
          </h3>
          <ul className="space-y-2">
            {data.signatories.map((signatory, index) => (
              <li
                key={`${signatory.label}-${index}`}
                className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200/80 px-3.5 py-2.5 dark:border-slate-700"
              >
                <div className="min-w-0">
                  <p className="text-xs font-bold text-slate-900 dark:text-slate-100">{signatory.name}</p>
                  <p className="mt-0.5 text-[10px] text-slate-500 dark:text-slate-400">
                    {[signatory.label, signatory.role].filter(Boolean).join(' · ')}
                  </p>
                </div>
                <span
                  className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-[10px] font-semibold ${
                    signatory.status === 'Ditandatangani'
                      ? 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-400'
                      : signatory.status === 'Menolak Menandatangani'
                        ? 'bg-rose-500/15 text-rose-700 dark:text-rose-400'
                        : 'bg-slate-500/15 text-slate-600 dark:text-slate-300'
                  }`}
                >
                  {signatory.status || 'Menunggu'}
                </span>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      <p className="text-center text-[10px] leading-relaxed text-slate-500 dark:text-slate-400">
        Diverifikasi pada {formatDateTime(data.verified_at)}. Halaman ini hanya menampilkan ringkasan resmi yang
        diizinkan untuk verifikasi publik.
      </p>
    </div>
  )
}

export function PublicVerifyPage() {
  const { token = '' } = useParams<{ token: string }>()
  const query = useQuery({
    queryKey: ['public-document-verify', token],
    queryFn: () => documentsApi.publicVerify(token),
    enabled: token.length > 0,
    retry: false,
    staleTime: 0,
    gcTime: 0,
  })

  useEffect(() => {
    document.title = 'Verifikasi Dokumen Digital'
  }, [])

  const status = extractHttpStatus(query.error)

  return (
    <div className="flex min-h-screen flex-col bg-slate-50 px-4 py-8 text-slate-900 dark:bg-slate-950 dark:text-slate-100">
      <main className="mx-auto w-full max-w-2xl">
        <header className="mb-5 flex flex-col items-center text-center">
          <span className="flex h-14 w-14 items-center justify-center rounded-2xl bg-[var(--primary)] text-white shadow-sm">
            <ShieldCheck className="h-7 w-7" />
          </span>
          <p className="mt-3 text-[11px] font-bold uppercase tracking-[0.18em] text-[var(--primary)]">
            Portal Verifikasi Dokumen Resmi
          </p>
          <h1 className="mt-1 text-xl font-black tracking-tight">Verifikasi Keaslian Dokumen Digital</h1>
          <p className="mt-1 max-w-md text-xs leading-relaxed text-slate-500 dark:text-slate-400">
            Pindai kode QR pada dokumen atau buka tautan verifikasi untuk memastikan keaslian dokumen yang Anda
            terima.
          </p>
        </header>

        {query.isLoading ? (
          <div className="rounded-2xl border border-slate-200 bg-white px-6 py-12 text-center shadow-xs dark:border-slate-800 dark:bg-slate-900">
            <span className="mx-auto block h-8 w-8 animate-spin rounded-full border-2 border-[var(--primary)] border-t-transparent" />
            <p className="mt-3 text-sm font-semibold">Memverifikasi keaslian dokumen...</p>
            <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">Mohon tunggu beberapa saat.</p>
          </div>
        ) : query.isError ? (
          <div className="rounded-2xl border border-slate-200 bg-white px-6 py-10 text-center shadow-xs dark:border-slate-800 dark:bg-slate-900">
            <span className="mx-auto flex h-14 w-14 items-center justify-center rounded-full bg-rose-500/15 text-rose-600 dark:text-rose-400">
              <ShieldAlert className="h-7 w-7" />
            </span>
            <h2 className="mt-3 text-base font-bold">
              {status === 429
                ? 'Terlalu Banyak Permintaan Verifikasi'
                : status === 404
                  ? 'Dokumen Tidak Ditemukan'
                  : 'Verifikasi Belum Dapat Diproses'}
            </h2>
            <p className="mx-auto mt-1 max-w-md text-xs leading-relaxed text-slate-500 dark:text-slate-400">
              {status === 429
                ? 'Anda telah melakukan terlalu banyak permintaan verifikasi dalam waktu singkat. Silakan coba lagi beberapa saat lagi.'
                : status === 404
                  ? 'Tautan verifikasi tidak valid, dokumen tidak terdaftar untuk verifikasi publik, atau data verifikasi tidak tersedia.'
                  : extractErrorMessage(
                      query.error,
                      'Terjadi kendala saat menghubungi layanan verifikasi. Silakan coba lagi beberapa saat lagi.',
                    )}
            </p>
            <button
              type="button"
              onClick={() => void query.refetch()}
              className="mt-4 inline-flex items-center justify-center gap-1.5 rounded-xl bg-[var(--primary)] px-4 py-2 text-xs font-semibold text-white transition hover:bg-[var(--primary-hover)]"
            >
              Coba Verifikasi Ulang
            </button>
          </div>
        ) : query.data ? (
          <PublicResultCard data={query.data} />
        ) : null}

        <footer className="mt-6 text-center text-[10px] text-slate-400 dark:text-slate-500">
          Layanan verifikasi dokumen digital · Tidak memerlukan akun atau login.
        </footer>
      </main>
    </div>
  )
}
