// "1,234.00": the settlement pages are read by finance, so amounts carry the two places the API rounds to.
export const money = (n: number) => n.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
