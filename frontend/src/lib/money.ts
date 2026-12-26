/** formatNaira writes kobo as naira with thousands commas, such as ₦10,550.00. */
export function formatNaira(kobo: number): string {
  const sign = kobo < 0 ? '-' : ''
  const abs = Math.abs(kobo)
  const whole = Math.floor(abs / 100).toString().replace(/\B(?=(\d{3})+(?!\d))/g, ',')
  return `${sign}₦${whole}.${String(abs % 100).padStart(2, '0')}`
}

/** whenAt writes a time as "26 Dec at 23:12" in the store's time zone. */
export function whenAt(iso: string): string {
  const d = new Date(iso)
  const date = d.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', timeZone: 'Africa/Lagos' })
  const time = d.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit', hour12: false, timeZone: 'Africa/Lagos' })
  return `${date} at ${time}`
}
