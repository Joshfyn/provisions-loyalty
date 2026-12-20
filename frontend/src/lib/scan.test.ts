import { describe, expect, it } from 'vitest'

import { checkDigit } from './barcode'
import type { Product } from './db'
import { lineTotalKobo } from './pricing'
import { indexCatalogue, resolveScan, ScanBuffer, type ScaleLayout } from './scan'

const withCheck = (body: string) => body + checkDigit(body)

const KINGS_EAN = withCheck('615000000005')

const catalogue = [
  {
    id: 1, sku: 'OIL-KINGS-5L', name: 'Kings Vegetable Oil 5L', category: 'oils', unit_type: 'unit', unit_price_kobo: 1_350_000,
    is_active: true, updated_at: '', plu: null, barcodes: [{ gtin: KINGS_EAN.padStart(14, '0'), pack_name: null }], pack_sizes: [],
  },
  {
    id: 2, sku: 'FRZ-CHK-HLAP', name: 'Hard Chicken Lap', category: 'poultry', unit_type: 'weight_grams', unit_price_kobo: 520_000,
    is_active: true, updated_at: '', plu: '10001', barcodes: [], pack_sizes: [],
  },
] as unknown as Product[]

const index = indexCatalogue(catalogue)
const layout: ScaleLayout = { pluLength: 5, value: 'grams' }

describe('resolveScan', () => {
  it('adds one unit for a manufacturer barcode, from the cached catalogue', () => {
    expect(resolveScan(KINGS_EAN, index, layout)).toMatchObject({ kind: 'item', quantityOrGrams: 1, product: { sku: 'OIL-KINGS-5L', unit_price_kobo: 1_350_000 } })
  })

  it('reads a scale label of 2 + PLU + grams, priced by the server rule', () => {
    const result = resolveScan(withCheck('20' + '10001' + '01500'), index, layout)
    expect(result).toMatchObject({ kind: 'item', quantityOrGrams: 1_500, product: { sku: 'FRZ-CHK-HLAP' } })
    expect(lineTotalKobo('weight_grams', 1_500, 520_000)).toBe(780_000)
  })

  it('asks for a rescan when the check digit is wrong', () => {
    const good = withCheck('20' + '10001' + '01500')
    const bad = good.slice(0, -1) + ((Number(good.at(-1)) + 1) % 10)
    expect(resolveScan(bad, index, layout)).toEqual({ kind: 'scan_again' })
  })

  it('reports a valid barcode it does not know, so the cashier can pick the item', () => {
    const code = withCheck('400638133393')
    expect(resolveScan(code, index, layout)).toEqual({ kind: 'unknown', code })
  })
})

describe('ScanBuffer', () => {
  it('takes fast keys ending in Enter as a scan, and ignores normal typing speed', () => {
    const fast = new ScanBuffer()
    const keys = [...KINGS_EAN, 'Enter']
    expect(keys.map((k, i) => fast.push(k, 1000 + i * 10)).at(-1)).toBe(KINGS_EAN)

    const slow = new ScanBuffer()
    expect(keys.map((k, i) => slow.push(k, 1000 + i * 200)).at(-1)).toBeNull()
  })
})
