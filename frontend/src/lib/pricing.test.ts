import { describe, expect, it } from 'vitest'

import fixtures from '../../../docs/fixtures/pricing.json'
import { lineTotalKobo, type UnitType } from './pricing'

interface PricingCase {
  name: string
  unit_type: UnitType
  quantity_or_grams: number
  unit_price_kobo: number
  line_total_kobo: number
}

describe('lineTotalKobo', () => {
  it.each(fixtures as PricingCase[])('matches the server: $name', (c) => {
    expect(lineTotalKobo(c.unit_type, c.quantity_or_grams, c.unit_price_kobo)).toBe(c.line_total_kobo)
  })
})
