import { useMemo } from 'react'
import { Box, Table, TableBody, TableCell, TableHead, TableRow, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import type { SettlementLine } from '../api'

// "1,234.00": the page is read by finance, so amounts carry the two places the API rounds to.
export const money = (n: number) => n.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })

// The month as a grid: one row per lending BU, one column per paying BU, and what one owes the other in between.
// Regular lines and adjustments are summed the same way - the matrix answers "who pays whom this month", and an
// adjustment is money owed in this month too.
export function BUMatrix({ lines }: { lines: SettlementLine[] }) {
  const { t } = useTranslation()

  const { supplies, demands, cells, rowTotals, colTotals, total } = useMemo(() => {
    const supplies = new Map<number, string>()
    const demands = new Map<number, string>()
    const cells = new Map<string, number>()
    const rowTotals = new Map<number, number>()
    const colTotals = new Map<number, number>()
    let total = 0
    for (const line of lines) {
      supplies.set(line.supply_bu.id, line.supply_bu.name)
      demands.set(line.demand_bu.id, line.demand_bu.name)
      const key = `${line.supply_bu.id}:${line.demand_bu.id}`
      cells.set(key, (cells.get(key) ?? 0) + line.amount)
      rowTotals.set(line.supply_bu.id, (rowTotals.get(line.supply_bu.id) ?? 0) + line.amount)
      colTotals.set(line.demand_bu.id, (colTotals.get(line.demand_bu.id) ?? 0) + line.amount)
      total += line.amount
    }
    const byName = (m: Map<number, string>) => [...m.entries()].sort((a, b) => a[1].localeCompare(b[1], 'zh-CN'))
    return { supplies: byName(supplies), demands: byName(demands), cells, rowTotals, colTotals, total }
  }, [lines])

  if (supplies.length === 0) {
    return <Typography variant="body2" color="text.secondary">{t('settlement.month.message.empty')}</Typography>
  }

  return (
    <Box sx={{ overflowX: 'auto' }}>
      <Table size="small">
        <TableHead>
          <TableRow>
            <TableCell sx={{ whiteSpace: 'nowrap' }}>{t('settlement.month.matrix.corner')}</TableCell>
            {demands.map(([id, name]) => (
              <TableCell key={id} align="right" sx={{ whiteSpace: 'nowrap' }}>{name}</TableCell>
            ))}
            <TableCell align="right" sx={{ whiteSpace: 'nowrap', fontWeight: 600 }}>{t('settlement.month.matrix.total')}</TableCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {supplies.map(([supplyId, supplyName]) => (
            <TableRow key={supplyId}>
              <TableCell sx={{ whiteSpace: 'nowrap' }}>{supplyName}</TableCell>
              {demands.map(([demandId]) => {
                const cell = cells.get(`${supplyId}:${demandId}`) ?? 0
                return (
                  <TableCell key={demandId} align="right" sx={{ fontVariantNumeric: 'tabular-nums' }}>
                    {cell === 0 ? '-' : money(cell)}
                  </TableCell>
                )
              })}
              <TableCell align="right" sx={{ fontWeight: 600, fontVariantNumeric: 'tabular-nums' }}>
                {money(rowTotals.get(supplyId) ?? 0)}
              </TableCell>
            </TableRow>
          ))}
          <TableRow>
            <TableCell sx={{ fontWeight: 600 }}>{t('settlement.month.matrix.total')}</TableCell>
            {demands.map(([demandId]) => (
              <TableCell key={demandId} align="right" sx={{ fontWeight: 600, fontVariantNumeric: 'tabular-nums' }}>
                {money(colTotals.get(demandId) ?? 0)}
              </TableCell>
            ))}
            <TableCell align="right" sx={{ fontWeight: 700, fontVariantNumeric: 'tabular-nums' }} data-testid="settlement-matrix-total">
              {money(total)}
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </Box>
  )
}
