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
