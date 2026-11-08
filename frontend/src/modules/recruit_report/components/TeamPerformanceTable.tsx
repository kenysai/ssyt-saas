import type { ColumnDef } from '@/components/table/types'
import { useTranslation } from 'react-i18next'
import { Box, Text } from '@/ui'
import type { TeamPerf } from '../api'
import { fmtDays, fmtPct } from '../utils'
import { MiniTable } from './MiniTable'

// The outlined panel of a card: the border, radius and padding the theme gave MUI's cards.
const CARD = { border: '1px solid', borderColor: 'divider', borderRadius: '12px', p: 2 }

// The project teams ranked by how many of their candidates were hired. `hint` says which candidates the figures count
// (the whole stock, a week's batch, a month's batch).
export function TeamPerformanceTable({ rows, hint }: { rows: TeamPerf[]; hint: string }) {
  const { t } = useTranslation()
  const columns: ColumnDef<TeamPerf>[] = [
    { field: 'rank', headerName: t('recruitReport.column.rank'), width: 80, sortable: false, valueGetter: (_, row) => rows.indexOf(row) + 1 },
    { field: 'project_team', headerName: t('recruitReport.column.team'), flex: 1, minWidth: 160 },
    { field: 'total', headerName: t('recruitReport.column.candidates'), width: 110, type: 'number' },
    { field: 'onboarded', headerName: t('recruitReport.column.onboarded'), width: 110, type: 'number' },
    { field: 'rate_pct', headerName: t('recruitReport.column.rate'), width: 110, type: 'number', valueFormatter: (v: number, row) => (row.total > 0 ? fmtPct(v) : '—') },
    { field: 'avg_cycle_days', headerName: t('recruitReport.column.avgCycle'), width: 130, type: 'number', valueFormatter: (v: number, row) => (row.onboarded > 0 ? t('recruitReport.label.days', { value: fmtDays(v) }) : '—') },
  ]
  return (
    <Box sx={CARD} data-testid="team-performance">
      <Text variant="subtitle1" sx={{ fontWeight: 600 }}>{t('recruitReport.label.teamPerformance')}</Text>
      <Text variant="caption" color="text.secondary" component="div" sx={{ mb: 1.5 }}>{hint}</Text>
      <MiniTable rows={rows} columns={columns} getRowId={(r) => r.project_team_id} />
    </Box>
  )
}
