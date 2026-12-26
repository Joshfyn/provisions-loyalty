import 'fake-indexeddb/auto'

import { describe, expect, it } from 'vitest'

import { openTillDB, saveSettings, type Product } from './db'
import { finishSale } from './sales'
import { availableStock, refreshStock, stockProblem } from './stock'

const shawa = { sku: 'FRZ-FSH-SHAWA', name: 'Shawa', unit_type: 'weight_grams', unit_price_kobo: 398000 } as Product
const maggi = { sku: 'SEA-MAGGI-STAR', name: 'Maggi', unit_type: 'unit', unit_price_kobo: 190000 } as Product

describe('stock at the till', () => {
  it('blocks items that are out, or more than is left once the sale so far is counted', () => {
    const available = { [shawa.sku]: 0, [maggi.sku]: 3 }
    expect(stockProblem(shawa, 500, available, [])).toBe('Shawa is out of stock.')
    expect(stockProblem(maggi, 1, available, [{ sku: maggi.sku, quantityOrGrams: 2 }])).toBeNull()
    expect(stockProblem(maggi, 2, available, [{ sku: maggi.sku, quantityOrGrams: 2 }])).toBe('Only 1 of Maggi left.')
    expect(stockProblem(maggi, 1, null, [])).toBeNull()
  })

  it('takes this till’s sales that haven’t synced yet off the server’s level', async () => {
    const db = await openTillDB('stock-pending')
    await saveSettings(db, { deviceKey: 'till_test' })
    const server = (async () => new Response(JSON.stringify({ levels: [{ sku: shawa.sku, quantity_on_hand: 2000 }] }))) as typeof fetch
    await refreshStock(db, server)

    await finishSale(db, [{ sku: shawa.sku, name: shawa.name, unitType: 'weight_grams', unitPriceKobo: shawa.unit_price_kobo, quantityOrGrams: 1500 }], null, 'cash')

    expect((await availableStock(db))?.[shawa.sku]).toBe(500)
    expect(stockProblem(shawa, 1000, await availableStock(db), [])).toBe('Only 0.5 kg of Shawa left.')
  })
})
