import { fromOurServer, UNREACHABLE } from './server'
import { getSettings, getSyncState, listPending, saveSyncState, type Sale, type SyncState, type TillDatabase } from './db'

/** BATCH_SIZE stays well under the server's limit of 500 sales per request. */
export const BATCH_SIZE = 100
/** CLOCK_WARNING_MS is how far the till clock may drift from the server's before the header warns. */
export const CLOCK_WARNING_MS = 2 * 60 * 1000
const FIRST_RETRY_MS = 30 * 1000
const MAX_RETRY_MS = 15 * 60 * 1000

interface SyncResult {
  idempotency_key: string | null
  status: 'created' | 'duplicate' | 'rejected' | 'failed'
  error?: { code: string; message: string }
}

/** SyncReport says what one sync round did. */
export interface SyncReport {
  sent: number
  accepted: number
  rejected: number
  retryLater: boolean
}

/** retryDelay doubles from 30 seconds after each failed round, up to 15 minutes. */
export function retryDelay(failures: number): number {
  return Math.min(FIRST_RETRY_MS * 2 ** Math.max(failures - 1, 0), MAX_RETRY_MS)
}

/** hasClockWarning reports whether the till clock is too far from the server's. */
export function hasClockWarning(state: SyncState): boolean {
  return Math.abs(state.clockSkewMs ?? 0) > CLOCK_WARNING_MS
}

/**
 * sendConsents sends customers' yes to messages after their sales, since a new customer only exists on the server
 * once a sale for them has synced. A 404 keeps the consent for the next round.
 */
async function sendConsents(db: TillDatabase, deviceKey: string, fetcher: typeof fetch): Promise<void> {
  const keys = await db.getAllKeys('consents')
  for (const key of keys) {
    const consent = await db.get('consents', key)
    if (!consent) continue
    const res = await fetcher(`/api/v1/customers/${encodeURIComponent(consent.phone)}/consent`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json', 'X-DEVICE-KEY': deviceKey },
      body: JSON.stringify({ channel: consent.channel, granted: true, note: 'agreed at the till' }),
    })
    if (!fromOurServer(res)) {
      throw new Error(UNREACHABLE)
    }
    if (res.ok) {
      await db.delete('consents', key)
    } else if (res.status !== 404) {
      throw new Error(`The server answered ${res.status} to a customer's consent.`)
    }
  }
}

/** wireSale is the sale as the server takes it, without the till's own fields. */
function wireSale(sale: Sale) {
  const { status: _status, rejection: _rejection, ...rest } = sale
  return rest
}

/**
 * syncOutbox sends waiting sales in batches, always with their own idempotency keys, so a resend after a crash
 * or a timeout can only be recorded once. Accepted and duplicate sales leave the outbox; refused ones move to the
 * rejected list with the server's reason; anything else stays for the next round, which waits longer each time.
 */
export async function syncOutbox(db: TillDatabase, fetcher: typeof fetch = fetch, now: () => number = Date.now): Promise<SyncReport> {
  const report: SyncReport = { sent: 0, accepted: 0, rejected: 0, retryLater: false }
  const settings = await getSettings(db)
  const state = await getSyncState(db)
  const pending = (await listPending(db)).sort((a, b) => a.occurred_at.localeCompare(b.occurred_at))
  if (!settings || (pending.length === 0 && (await db.count('consents')) === 0)) {
    return report
  }

  try {
    for (let i = 0; i < pending.length; i += BATCH_SIZE) {
      const batch = pending.slice(i, i + BATCH_SIZE)
      const sentAt = now()
      const res = await fetcher('/api/v1/transactions/sync', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-DEVICE-KEY': settings.deviceKey },
        body: JSON.stringify({ transactions: batch.map(wireSale) }),
      })
      const serverDate = Date.parse(res.headers.get('Date') ?? '')
      if (!Number.isNaN(serverDate)) {
        state.clockSkewMs = now() - (serverDate + (now() - sentAt) / 2)
      }
      if (!fromOurServer(res)) {
        throw new Error(UNREACHABLE)
      }
      if (res.status === 401) {
        // the waiting sales stay in the outbox until the till is paired again
        state.needsPairing = true
        throw new Error('The server no longer accepts this till key.')
      }
      if (!res.ok) {
        throw new Error(`The server answered ${res.status}.`)
      }
      report.sent += batch.length

      const { results } = (await res.json()) as { results: SyncResult[] }
      const tx = db.transaction('outbox', 'readwrite')
      for (const [j, result] of results.entries()) {
        const key = result.idempotency_key ?? batch[j]?.idempotency_key
        const sale = batch.find((s) => s.idempotency_key === key)
        if (!sale) {
          continue
        }
        if (result.status === 'created' || result.status === 'duplicate') {
          report.accepted++
          await tx.store.delete(sale.idempotency_key)
        } else if (result.status === 'rejected') {
          report.rejected++
          const rejection = { code: result.error?.code ?? 'REJECTED', message: result.error?.message ?? '', rejected_at: new Date(now()).toISOString() }
          await tx.store.put({ ...sale, status: 'rejected', rejection })
        } else {
          report.retryLater = true
        }
      }
      await tx.done
    }
    if (!report.retryLater) {
      await sendConsents(db, settings.deviceKey, fetcher)
    }
  } catch (err) {
    report.retryLater = true
    state.lastError = err instanceof Error ? err.message : 'Sync failed.'
  }

  if (report.retryLater) {
    state.failures += 1
    state.nextAttemptAt = now() + retryDelay(state.failures)
  } else {
    state.failures = 0
    state.needsPairing = false
    state.nextAttemptAt = undefined
    state.lastError = undefined
    state.lastSuccessAt = new Date(now()).toISOString()
  }
  await saveSyncState(db, state)
  return report
}
