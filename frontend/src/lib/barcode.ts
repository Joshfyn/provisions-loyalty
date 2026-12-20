/** checkDigit returns the GS1 mod-10 check digit for the digits before it, like the server's barcode.CheckDigit. */
export function checkDigit(body: string): number {
  let sum = 0
  for (let i = body.length - 1; i >= 0; i--) {
    const d = Number(body[i])
    sum += (body.length - 1 - i) % 2 === 0 ? d * 3 : d
  }
  return (10 - (sum % 10)) % 10
}

/** BarcodeProblem says why a code can't be read: wrong length, or a check digit that doesn't match (a misread). */
export type BarcodeProblem = 'not_a_barcode' | 'bad_check_digit'

/**
 * normalizeGTIN checks an EAN-8, UPC-A, EAN-13 or GTIN-14 code and pads it to 14 digits, the server's form,
 * so the same item scanned with or without leading zeros matches.
 */
export function normalizeGTIN(raw: string): { gtin: string } | { problem: BarcodeProblem } {
  const code = raw.trim()
  if (!/^(\d{8}|\d{12}|\d{13}|\d{14})$/.test(code)) {
    return { problem: 'not_a_barcode' }
  }
  if (checkDigit(code.slice(0, -1)) !== Number(code.at(-1))) {
    return { problem: 'bad_check_digit' }
  }
  return { gtin: code.padStart(14, '0') }
}
