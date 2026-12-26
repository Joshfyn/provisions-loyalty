import 'fake-indexeddb/auto'

import { describe, expect, it } from 'vitest'

import { getSyncState, listPending, listRejected, openTillDB, queueConsent, saveSettings, type TillDatabase } from './db'
import { finishSale } from './sales'
import { hasClockWarning, retryDelay, syncOutbox } from './sync'

type Reply = { status: number; results?: (keys: string[]) => object[]; date?: Date; notOurs?: boolean }

/** fakeServer answers each sync request with the next reply and keeps every idempotency key it was sent. */
function fakeServer(replies: Reply[]) {
  const seen: string[][] = []
  const fetcher = (async (_url: string, init?: RequestInit) => {
    const keys = JSON.parse(String(init?.body)).transactions.map((t: { idempotency_key: string }) => t.idempotency_key)
    seen.push(keys)
    const reply = replies.shift() ?? { status: 200 }
    const results = reply.results ? reply.results(keys) : keys.map((k: string) => ({ idempotency_key: k, status: 'created' }))
    return new Response(reply.status === 200 ? JSON.stringify({ results }) : 'server error', {
      status: reply.status,
      headers: { Date: (reply.date ?? new Date()).toUTCString(), ...(reply.notOurs ? {} : { 'X-Request-ID': 'test' }) },
    })
  }) as typeof fetch
  return { fetcher, seen }
}

async function tillWithSales(name: string, count: number): Promise<TillDatabase> {
  const db = await openTillDB(name)
  await saveSettings(db, { deviceKey: 'till_test' })
  for (let i = 0; i < count; i++) {
    await finishSale(db, [{ sku: 'SEA-MAGGI-STAR', name: 'Maggi', unitType: 'unit', unitPriceKobo: 190_000, quantityOrGrams: 1 }], null, 'cash')
  }
  return db
}

describe('syncOutbox', () => {
  it('sends 20 offline sales once and empties the outbox', async () => {
    const db = await tillWithSales('sync-20', 20)
    const server = fakeServer([])

    const report = await syncOutbox(db, server.fetcher)

    expect(report).toMatchObject({ sent: 20, accepted: 20, retryLater: false })
    expect(new Set(server.seen.flat()).size).toBe(20)
    expect(await listPending(db)).toHaveLength(0)
  })

  it('after a 5xx, retries with the same idempotency keys and backs off', async () => {
    const db = await tillWithSales('sync-5xx', 3)
    const server = fakeServer([{ status: 503 }, { status: 200 }])

    const first = await syncOutbox(db, server.fetcher, () => 1_000_000)
    expect(first.retryLater).toBe(true)
    expect((await getSyncState(db)).nextAttemptAt).toBe(1_000_000 + retryDelay(1))
    expect(await listPending(db)).toHaveLength(3)

    await syncOutbox(db, server.fetcher)
    expect(server.seen[1].sort()).toEqual(server.seen[0].sort())
    expect(retryDelay(3)).toBeGreaterThan(retryDelay(2))
    expect(await listPending(db)).toHaveLength(0)
  })

  it('moves a sale the server refuses to the rejected list with its reason', async () => {
    const db = await tillWithSales('sync-rejected', 1)
    const server = fakeServer([{ status: 200, results: (keys) => [{ idempotency_key: keys[0], status: 'rejected', error: { code: 'TOTAL_MISMATCH', message: 'total does not match the items' } }] }])

    await syncOutbox(db, server.fetcher)

    const rejected = await listRejected(db)
    expect(rejected).toHaveLength(1)
    expect(rejected[0].rejection?.code).toBe('TOTAL_MISMATCH')
    expect(await listPending(db)).toHaveLength(0)
  })

  it('on 401 keeps the waiting sales and asks to pair again', async () => {
    const db = await tillWithSales('sync-401', 2)
    const server = fakeServer([{ status: 401 }])

    await syncOutbox(db, server.fetcher)

    expect((await getSyncState(db)).needsPairing).toBe(true)
    expect(await listPending(db)).toHaveLength(2)
  })

  it('a 401 from something in between, such as a codespace sign-in, does not ask to pair again', async () => {
    const db = await tillWithSales('sync-401-proxy', 1)
    const server = fakeServer([{ status: 401, notOurs: true }])

    await syncOutbox(db, server.fetcher)

    expect((await getSyncState(db)).needsPairing).toBeFalsy()
    expect(await listPending(db)).toHaveLength(1)
  })

  it('warns when the till clock is 3 minutes off the server', async () => {
    const db = await tillWithSales('sync-clock', 1)
    const server = fakeServer([{ status: 200, date: new Date(Date.now() - 3 * 60_000) }])

    await syncOutbox(db, server.fetcher)

    expect(hasClockWarning(await getSyncState(db))).toBe(true)
  })
})

describe('consent taken at the till', () => {
  it('is sent after the sales and kept while the server does not know the customer yet', async () => {
    const db = await tillWithSales('sync-consent', 1)
    await queueConsent(db, '+2348012345601', 'whatsapp')
    let answer = 404
    const sales = fakeServer([{ status: 200 }, { status: 200 }]).fetcher
    const fetcher = (async (url: string, init?: RequestInit) => {
      if (String(url).includes('/consent')) {
        return new Response('{}', { status: answer, headers: { 'X-Request-ID': 'test' } })
      }
      return sales(url, init)
    }) as typeof fetch

    await syncOutbox(db, fetcher)
    expect(await db.count('consents')).toBe(1)

    answer = 200
    await syncOutbox(db, fetcher)
    expect(await db.count('consents')).toBe(0)
  })
})
