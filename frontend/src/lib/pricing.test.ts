import { describe, expect, it } from 'vitest'

import fixtures from '../../../docs/fixtures/pricing.json'
import { lineTotalKobo, priceAt, promoPrice, type UnitType } from './pricing'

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

describe('sale prices', () => {
  const promos = [
    { id: 1, kind: 'percent' as const, value: 10, starts_at: '2027-01-01T00:00:00+01:00', ends_at: '2027-01-08T00:00:00+01:00' },
  ]

  it('matches the server: 10% off ₦1,999.95 rounds the discount half up', () => {
    expect(promoPrice(199_995, 'percent', 10)).toBe(179_995)
    expect(promoPrice(100_000, 'amount', 150_000)).toBe(0)
  })

  it('applies only while the sale is running', () => {
    const product = { unit_price_kobo: 200_000, promotions: promos }
    expect(priceAt(product, new Date('2027-01-03T12:00:00+01:00')).priceKobo).toBe(180_000)
    expect(priceAt(product, new Date('2027-01-08T00:00:00+01:00')).priceKobo).toBe(200_000)
    expect(priceAt({ unit_price_kobo: 200_000 }, new Date()).promo).toBeNull()
  })
})
