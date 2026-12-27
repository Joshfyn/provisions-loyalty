import { formatGrams, parseWeight } from './weight'

export type UnitType = 'unit' | 'weight_grams'

/** OrderLine is an order line as staff see it: what to expect, with no cost. */
export interface OrderLine {
  id: number
  sku: string
  name: string
  unit_type: UnitType
  pack_name: string | null
  pack_quantity: number
  quantity_ordered: number
  quantity_received: number
}

/** countsInGrams is true when a line is counted by weight: a weighed item bought loose, not in packs. */
export function countsInGrams(unitType: UnitType, packName: string | null): boolean {
  return unitType === 'weight_grams' && packName === null
}

/**
 * parseCount turns what staff typed into the line's own quantity: packs when bought in packs,
 * grams when weighed loose (typed in kg), otherwise items. It returns null for anything else.
 */
export function parseCount(input: string, unitType: UnitType, packName: string | null): number | null {
  if (countsInGrams(unitType, packName)) {
    return parseWeight(input, 'kg')
  }
  const text = input.trim()
  return /^\d{1,6}$/.test(text) && Number(text) > 0 ? Number(text) : null
}

/** describeCount writes a line quantity the way staff count it, such as "20 × carton 10kg", "1.5 kg" or "12". */
export function describeCount(quantity: number, unitType: UnitType, packName: string | null): string {
  if (countsInGrams(unitType, packName)) {
    return formatGrams(quantity)
  }
  return packName ? `${quantity} × ${packName}` : `${quantity}`
}

/** outstanding is what is still expected on a line. */
export function outstanding(line: OrderLine): number {
  return Math.max(0, line.quantity_ordered - line.quantity_received)
}

/** parseNaira turns typed naira, such as "8,500" or "8500.5", into whole kobo, or null. */
export function parseNaira(input: string): number | null {
  const text = input.trim().replace(/,/g, '').replace(/^₦/, '')
  const match = /^(\d{1,9})(?:\.(\d{0,2}))?$/.exec(text)
  if (!match) {
    return null
  }
  return Number(match[1]) * 100 + Number((match[2] ?? '').padEnd(2, '0'))
}

/** costUnit names what a line's cost is per: "kg" for a weighed item bought loose, the pack, or "item". */
export function costUnit(unitType: UnitType, packName: string | null): string {
  if (packName) return packName
  return unitType === 'weight_grams' ? 'kg' : 'item'
}

/**
 * unitCostFromTotal turns what was paid for a whole line into the cost per pack, item or kg (quantity is grams
 * for a weighed item bought loose), rounded half up to the kobo. It returns null when nothing was bought.
 */
export function unitCostFromTotal(totalKobo: number, quantity: number, unitType: UnitType, packName: string | null): number | null {
  if (quantity <= 0) return null
  const paid = countsInGrams(unitType, packName) ? totalKobo * 1000 : totalKobo
  return Math.floor((2 * paid + quantity) / (2 * quantity))
}
