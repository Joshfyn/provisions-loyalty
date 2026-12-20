import { useCallback, useEffect, useRef } from 'react'

import { getSyncState, type TillDatabase } from './db'
import { syncOutbox } from './sync'

const EVERY_MS = 60 * 1000

/**
 * useSync sends the outbox when the till comes online, every minute, and when asked (after a sale).
 * A browser lock stops two tabs sending at once; a round that failed waits out its back-off.
 */
export function useSync(db: TillDatabase | null, online: boolean, onDone: () => void): (force?: boolean) => void {
  const running = useRef(false)

  const run = useCallback(
    async (force = false) => {
      if (!db || !navigator.onLine || running.current) {
        return
      }
      const state = await getSyncState(db)
      if (!force && state.nextAttemptAt && Date.now() < state.nextAttemptAt) {
        return
      }
      running.current = true
      try {
        const send = () => syncOutbox(db)
        await (navigator.locks ? navigator.locks.request('till-sync', { ifAvailable: true }, (lock) => (lock ? send() : null)) : send())
      } finally {
        running.current = false
        onDone()
      }
    },
    [db, onDone],
  )

  useEffect(() => {
    if (online) {
      void run(true)
    }
    const timer = window.setInterval(() => void run(), EVERY_MS)
    return () => window.clearInterval(timer)
  }, [online, run])

  return run
}
