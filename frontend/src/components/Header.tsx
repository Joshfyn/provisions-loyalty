import type { SyncState } from '../lib/db'
import { hasClockWarning } from '../lib/sync'

interface Props {
  online: boolean
  pending: number
  rejected: number
  sync: SyncState
  onShowRejected: () => void
  onShowSettings?: () => void
}

function timeAgo(iso?: string): string {
  if (!iso) {
    return 'never'
  }
  const minutes = Math.round((Date.now() - Date.parse(iso)) / 60_000)
  if (minutes < 1) {
    return 'just now'
  }
  return minutes < 60 ? `${minutes} min ago` : new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

/** Header shows the network, sales waiting to sync, the last good sync, rejected sales and any clock warning. */
export default function Header({ online, pending, rejected, sync, onShowRejected, onShowSettings }: Props) {
  const skewMinutes = Math.round(Math.abs(sync.clockSkewMs ?? 0) / 60_000)
  return (
    <>
      <header className="header">
        <div className="brand">Provisions Till</div>
        <div className="status">
          <span className={`dot ${online ? 'on' : 'off'}`} aria-hidden />
          {online ? 'Online' : 'Offline, still selling'}
          <span className="waiting">{pending === 1 ? '1 sale waiting' : `${pending} sales waiting`}</span>
          <span className="synced">Last sync {timeAgo(sync.lastSuccessAt)}</span>
          {rejected > 0 && (
            <button type="button" className="rejected-badge" onClick={onShowRejected}>
              {rejected} rejected
            </button>
          )}
          {onShowSettings && (
            <button type="button" className="settings-link" onClick={onShowSettings}>Settings</button>
          )}
        </div>
      </header>
      {hasClockWarning(sync) && (
        <div className="banner warn" role="alert">
          This till's clock is about {skewMinutes} minutes off. Fix the date and time in the device settings, or sales may be refused.
        </div>
      )}
      {sync.lastError && pending > 0 && online && (
        <div className="banner" role="status">
          Sync will try again soon: {sync.lastError}
        </div>
      )}
    </>
  )
}
