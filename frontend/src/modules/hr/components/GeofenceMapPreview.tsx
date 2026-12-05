import { MapPin, Navigation } from 'lucide-react'
import { Badge } from '../../catalog/ui'
import type { WorkLocation } from '../types/hr'

export function GeofenceMapPreview({ location }: { location: WorkLocation }) {
  const hasCoords = location.latitude !== null && location.longitude !== null

  return (
    <div className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] p-4">
      <div className="flex items-start justify-between gap-2">
        <div className="flex items-center gap-2.5">
          <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-[var(--primary-soft-bg)] text-[var(--primary)]">
            <MapPin className="h-4 w-4" />
          </span>
          <div>
            <p className="text-sm font-bold text-[var(--text-primary)]">{location.name}</p>
            <p className="text-xs text-[var(--text-secondary)]">
              {location.outlet_name || `Outlet #${location.outlet_id}`} &bull; <span className="font-mono">{location.code}</span>
            </p>
          </div>
        </div>
        <Badge tone={location.is_active ? 'success' : 'neutral'}>Radius {location.radius_meters} m</Badge>
      </div>

      <div className="mt-3 flex items-center justify-between rounded-xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-3 py-2 text-xs">
        <span className="inline-flex items-center gap-1.5 font-mono text-[var(--text-secondary)]">
          <Navigation className="h-3.5 w-3.5 text-[var(--primary)]" />
          {hasCoords ? `${location.latitude?.toFixed(6)}, ${location.longitude?.toFixed(6)}` : 'Koordinat belum diisi'}
        </span>
        {hasCoords && (
          <a
            href={`https://maps.google.com/?q=${location.latitude},${location.longitude}`}
            target="_blank"
            rel="noreferrer"
            className="font-semibold text-[var(--primary)] hover:underline"
          >
            Buka Peta
          </a>
        )}
      </div>
    </div>
  )
}
