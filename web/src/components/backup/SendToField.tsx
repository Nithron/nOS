/**
 * A schedule's destination (pre-v1 F-10, part b): where each new snapshot
 * is sent, incrementally.
 */
import { Link } from 'react-router-dom'
import { WarningIcon } from '@/components/icons'
import type { Destination } from '@/api/backup.types'
import { recoveryUnconfirmed } from './destinations/cloudModel'

const kind = (d: Destination) =>
  d.type === 'ssh' ? 'SSH' : d.type === 'local' ? 'local disk' : 'cloud'

/** "office-nas (SSH)". */
export const destinationLabel = (d: Destination) => `${d.name} (${kind(d)})`

interface SendToFieldProps {
  value: string
  onChange: (id: string) => void
  destinations: Destination[]
  /** The schedule named a destination that was removed since. */
  removed: boolean
}

export function SendToField({ value, onChange, destinations, removed }: SendToFieldProps) {
  return (
    <div>
      {removed && (
        <p className="mb-2 flex items-start gap-2 text-sm">
          <WarningIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-warning" />
          <span>This schedule sent its snapshots to a destination that was removed.</span>
        </p>
      )}
      <label htmlFor="send-to" className="mb-2 block text-sm font-medium">
        Send each snapshot to
      </label>
      <select
        id="send-to"
        className="field"
        value={removed ? '' : value}
        onChange={(e) => onChange(e.target.value)}
        aria-describedby="send-to-help"
      >
        <option value="">Nowhere</option>
        {/* Nothing goes to a cloud destination whose recovery text is unsaved. */}
        {destinations
          .filter((d) => !recoveryUnconfirmed(d))
          .map((d) => (
            <option key={d.id} value={d.id}>
              {destinationLabel(d)}
            </option>
          ))}
      </select>
      <p id="send-to-help" className="mt-1 text-sm text-ink-2">
        {destinations.length === 0 ? (
          <>
            No destination exists yet. Add one under{' '}
            <Link
              to="/backup/remote"
              className="underline decoration-ink-2 underline-offset-4 hover:decoration-ink"
            >
              Backup &gt; Off-site copies
            </Link>
            .
          </>
        ) : (
          <>
            After each snapshot this schedule makes, nOS sends it there. Only what changed since the
            newest snapshot already there is sent. Snapshots there are not removed by this schedule.
          </>
        )}
      </p>
    </div>
  )
}
