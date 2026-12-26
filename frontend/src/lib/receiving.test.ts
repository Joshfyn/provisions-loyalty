import { describe, expect, it } from 'vitest'

import { parseCount, parseNaira } from './receiving'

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
