const number = new Intl.NumberFormat('en-US', { maximumFractionDigits: 2 })
export const fmt = (n: number) => number.format(n)
export const money = (n: number) => '¥' + fmt(n)
export const pct = (n: number) => (n * 100).toFixed(1) + '%'
