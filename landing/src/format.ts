// Argentine number format: 4.820.000 and 12,7.
export function fmt(n: number, decimals = 0): string {
  const [int, dec] = Math.abs(n).toFixed(decimals).split('.')
  const withDots = int.replace(/\B(?=(\d{3})+(?!\d))/g, '.')
  return (n < 0 ? '−' : '') + (dec ? withDots + ',' + dec : withDots)
}

export const ars = (n: number) => '$' + fmt(n)
export const pct = (n: number) => fmt(n, 1) + ' %'
export const signedPct = (n: number) => (n < 0 ? '−' : '+') + fmt(Math.abs(n), 1) + ' %'
