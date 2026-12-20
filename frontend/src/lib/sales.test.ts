import 'fake-indexeddb/auto'

import { describe, expect, it } from 'vitest'

import { listPending, openTillDB } from './db'
import { normalizePhone } from './phone'
import { lineTotalKobo } from './pricing'
import { finishSale, SaleError, type CartLine } from './sales'
import { parseWeight } from './weight'

const chicken = (grams: number): CartLine => ({ sku: 'FRZ-CHK', name: 'Chicken', unitType: 'weight_grams', unitPriceKobo: 450_000, quantityOrGrams: grams })

describe('ringing up a sale', () => {
  it('stores 1.5 kg as 1,500 g, priced by the server rule', () => {
    const grams = parseWeight('1.5', 'kg')
    expect(grams).toBe(1_500)
    expect(lineTotalKobo('weight_grams', grams!, 450_000)).toBe(675_000)
  })

  it.each(['08012345601', '+2348012345601', '2348012345601', '0801 234 5601'])('shows %s as +234…', (raw) => {
    expect(normalizePhone(raw)).toBe('+2348012345601')
  })

  it('keeps a finished sale waiting to sync after the browser is closed and reopened', async () => {
    const db = await openTillDB('test-reopen')
    const sale = await finishSale(db, [chicken(1_500)], '+2348012345601', 'cash')
    db.close()

    const reopened = await openTillDB('test-reopen')
    const pending = await listPending(reopened)
    expect(pending).toHaveLength(1)
    expect(pending[0]).toMatchObject({
      idempotency_key: sale.idempotency_key,
      total_amount_kobo: 675_000,
      items: [{ sku: 'FRZ-CHK', quantity_or_grams: 1_500, unit_price_kobo: 450_000 }],
    })
  })

  it('blocks finishing until a payment method is picked', async () => {
    const db = await openTillDB('test-payment')
    await expect(finishSale(db, [chicken(1_000)], null, null)).rejects.toThrow(SaleError)
    expect(await listPending(db)).toHaveLength(0)
  })
})
