const NATIONAL = /^0[789][01]\d{8}$/
const E164 = /^\+234[789][01]\d{8}$/
const INTL_NO_PLUS = /^234[789][01]\d{8}$/

/** normalizePhone turns a Nigerian mobile number in any accepted form into +234…, or null. Same rules as the server. */
export function normalizePhone(raw: string): string | null {
  const cleaned = raw.trim().replace(/[\s\-().]/g, '')
  if (cleaned.startsWith('+')) {
    return E164.test(cleaned) ? cleaned : null
  }
  if (NATIONAL.test(cleaned)) {
    return '+234' + cleaned.slice(1)
  }
  if (INTL_NO_PLUS.test(cleaned)) {
    return '+' + cleaned
  }
  return null
}

/** displayPhone spaces a +234 number for reading aloud: +234 801 234 5601. */
export function displayPhone(e164: string): string {
  return e164.replace(/^(\+234)(\d{3})(\d{3})(\d{4})$/, '$1 $2 $3 $4')
}
