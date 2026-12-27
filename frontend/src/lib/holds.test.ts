import 'fake-indexeddb/auto'

import { describe, expect, it } from 'vitest'

import { openTillDB, saveSettings, type Product } from './db'
import { holdSale, listHeld, sendHolds, takeHeld } from './holds'
import { availableStock, refreshStock, stockProblem } from './stock'

const shawa = { sku: 'FRZ-FSH-SHAWA', name: 'Shawa', unit_type: 'weight_grams', unit_price_kobo: 398000 } as Product
const line = { sku: shawa.sku, name: shawa.name, unitType: 'weight_grams' as const, unitPriceKobo: 398000, quantityOrGrams: 1500 }
const held = { lines: [line], customer: { kind: 'walk-in' as const }, consent: false, payment: 'cash' as const, sell_anyway: [] }

describe('sales on hold', () => {
  it('survive a restart and keep their items taken until resumed', async () => {
    const db = await openTillDB('held-restart')
    await saveSettings(db, { deviceKey: 'till_test' })
    await refreshStock(db, (async () => new Response(JSON.stringify({ levels: [{ sku: shawa.sku, quantity_on_hand: 2000 }] }))) as typeof fetch)
    const sale = await holdSale(db, held)
    db.close()

    const reopened = await openTillDB('held-restart')
    expect(await listHeld(reopened)).toEqual([sale])
    expect((await availableStock(reopened))?.[shawa.sku]).toBe(500)

    await takeHeld(reopened, sale.id)
    expect((await availableStock(reopened))?.[shawa.sku]).toBe(2000)
  })

  it('count what other tills hold, and say so when it is all held', async () => {
    const db = await openTillDB('held-elsewhere')
    await saveSettings(db, { deviceKey: 'till_test' })
    const levels = { levels: [{ sku: shawa.sku, quantity_on_hand: 2000, held_elsewhere: 2000 }] }
    await refreshStock(db, (async () => new Response(JSON.stringify(levels))) as typeof fetch)

    const available = await availableStock(db)
    expect(available?.[shawa.sku]).toBe(0)
    expect(stockProblem(shawa, 500, available, [], { [shawa.sku]: 2000 })).toBe('Shawa: the rest is held for a sale that isn’t finished.')
  })

  it('send the full list to the server, so a release is sent too', async () => {
    const db = await openTillDB('held-send')
    await saveSettings(db, { deviceKey: 'till_test' })
    const bodies: unknown[] = []
    const server = (async (_url: string, init?: RequestInit) => {
      bodies.push(JSON.parse(String(init?.body)))
      return new Response('{}')
    }) as typeof fetch

    const sale = await holdSale(db, held)
    await sendHolds(db, server)
    await takeHeld(db, sale.id)
    await sendHolds(db, server)

    expect(bodies[0]).toEqual({ holds: [{ id: sale.id, held_at: sale.held_at, lines: [{ sku: shawa.sku, quantity_or_grams: 1500 }] }] })
    expect(bodies[1]).toEqual({ holds: [] })
  })
})
