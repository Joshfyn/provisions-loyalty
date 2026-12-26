export type UnitType = 'unit' | 'weight_grams'

export const GRAMS_PER_KG = 1000

/**
 * lineTotalKobo prices unit items per item and weighed items per kilogram, rounding half up to the kobo.
 * It is the same rule as the server's pricing.LineTotalKobo. Inputs stay well inside safe integers
 * (at most 1,000,000 g × ₦10,000,000), so plain numbers are exact.
 */
export function lineTotalKobo(unitType: UnitType, quantityOrGrams: number, unitPriceKobo: number): number {
  if (!Number.isSafeInteger(quantityOrGrams) || !Number.isSafeInteger(unitPriceKobo) || quantityOrGrams < 0 || unitPriceKobo < 0) {
    throw new RangeError('quantity and price must be whole numbers, not negative')
  }
  if (unitType === 'unit') {
    return quantityOrGrams * unitPriceKobo
  }
  return Math.floor((quantityOrGrams * unitPriceKobo + GRAMS_PER_KG / 2) / GRAMS_PER_KG)
}

/** Promotion is a sale price for a set time: percent off, or kobo off per item (per kilogram when weighed). */
export interface Promotion {
  id: number
  kind: 'percent' | 'amount'
  value: number
  starts_at: string
  ends_at: string
}

/** promoPrice is the server's model.PromoPrice: the percent discount rounds half up to the kobo; never below zero. */
export function promoPrice(priceKobo: number, kind: Promotion['kind'], value: number): number {
  if (kind === 'percent') {
    return priceKobo - Math.floor((priceKobo * value + 50) / 100)
  }
  return Math.max(0, priceKobo - value)
}

/** priceAt is the price to charge at a time: the sale price running then, else the normal price. */
export function priceAt(
  product: { unit_price_kobo: number; promotions?: Promotion[] },
  at: Date,
): { priceKobo: number; promo: Promotion | null } {
  const t = at.getTime()
  const running = (product.promotions ?? [])
    .filter((p) => Date.parse(p.starts_at) <= t && t < Date.parse(p.ends_at))
    .sort((a, b) => b.id - a.id)[0]
  return running
    ? { priceKobo: promoPrice(product.unit_price_kobo, running.kind, running.value), promo: running }
    : { priceKobo: product.unit_price_kobo, promo: null }
}

/** promoLabel is how a sale price reads on a tile, e.g. "10% off" or "₦500 off". */
export function promoLabel(p: Promotion): string {
  return p.kind === 'percent' ? `${p.value}% off` : `₦${(p.value / 100).toLocaleString('en-NG')} off`
}
