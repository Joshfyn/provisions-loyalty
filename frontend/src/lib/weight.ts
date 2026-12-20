export type WeightUnit = 'kg' | 'g'

/**
 * parseWeight turns what the cashier typed into whole grams, or null. Kilograms keep three decimals
 * and round half up on the fourth, like the server; grams must be whole.
 */
export function parseWeight(input: string, unit: WeightUnit): number | null {
  const text = input.trim()
  if (unit === 'g') {
    return /^\d{1,7}$/.test(text) && Number(text) > 0 ? Number(text) : null
  }
  const match = /^(\d{0,4})(?:\.(\d*))?$/.exec(text)
  if (!match || text === '' || text === '.') {
    return null
  }
  const frac = (match[2] ?? '').padEnd(4, '0')
  const grams = Number(match[1] || '0') * 1000 + Number(frac.slice(0, 3)) + (Number(frac[3]) >= 5 ? 1 : 0)
  return grams > 0 ? grams : null
}

/** formatGrams writes grams as kg without trailing zeros, such as 1.5 kg. */
export function formatGrams(grams: number): string {
  return `${(grams / 1000).toFixed(3).replace(/\.?0+$/, '')} kg`
}
