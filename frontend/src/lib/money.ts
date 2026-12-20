/** formatNaira writes kobo as naira with thousands commas, such as ₦10,550.00. */
export function formatNaira(kobo: number): string {
  const sign = kobo < 0 ? '-' : ''
  const abs = Math.abs(kobo)
  const whole = Math.floor(abs / 100).toString().replace(/\B(?=(\d{3})+(?!\d))/g, ',')
  return `${sign}₦${whole}.${String(abs % 100).padStart(2, '0')}`
}
