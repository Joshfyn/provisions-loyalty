import { describe, expect, it } from 'vitest'

import { COLUMNS, receiptLines } from './receipt'

describe('receiptLines', () => {
  it.each([58, 80] as const)('prints a 1.5 kg sale to the kobo, inside a %i mm roll', (paper) => {
    const lines = receiptLines(
      {
        storeName: 'Provisions Store',
        saleID: '3f1c9a2e-0000-4000-8000-000000000000',
        when: new Date('2026-12-20T10:00:00Z'),
        // ₦5,199.99 a kg makes the half-kobo rounding matter: 1,500 g is ₦7,799.985, so ₦7,799.99
        lines: [{ sku: 'FRZ-CHK-HLAP', name: 'Hard Chicken Lap', unitType: 'weight_grams', unitPriceKobo: 519_999, quantityOrGrams: 1_500 }],
        paymentMethod: 'cash',
        customerPhone: '+2348012345601',
      },
      paper,
    )

    const text = lines.join('\n')
    expect(text).toContain('1.5 kg @ ₦5,199.99/kg')
    expect(lines.find((l) => l.startsWith('TOTAL'))).toMatch(/₦7,799\.99$/)
    expect(text).toContain('+234 *** *** 5601')
    expect(Math.max(...lines.map((l) => l.length))).toBeLessThanOrEqual(COLUMNS[paper])
  })
})
