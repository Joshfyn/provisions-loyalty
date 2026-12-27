import { describe, expect, it } from 'vitest'

import { parseCount, parseNaira, unitCostFromTotal } from './receiving'

describe('receiving counts', () => {
  it('reads kg for loose weighed items, and whole packs or items otherwise', () => {
    expect(parseCount('1.5', 'weight_grams', null)).toBe(1500)
    expect(parseCount('20', 'weight_grams', 'carton 10kg')).toBe(20)
    expect(parseCount('1.5', 'unit', null)).toBeNull()
    expect(parseCount('0', 'unit', null)).toBeNull()
  })

  it('reads naira prices as whole kobo', () => {
    expect(parseNaira('8,500')).toBe(850000)
    expect(parseNaira('₦5,199.99')).toBe(519999)
    expect(parseNaira('12.345')).toBeNull()
  })
})

describe('cost from what was paid', () => {
  it('works out the cost per kg, pack or item, rounded half up to the kobo', () => {
    expect(unitCostFromTotal(10_100_000, 20_000, 'weight_grams', null)).toBe(505_000)
    expect(unitCostFromTotal(1_000_000, 3, 'unit', 'carton of 24')).toBe(333_333)
    expect(unitCostFromTotal(500, 3, 'unit', null)).toBe(167)
    expect(unitCostFromTotal(500, 0, 'unit', null)).toBeNull()
  })
})
