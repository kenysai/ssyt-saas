import { Card, CardContent, Typography } from '@mui/material'
import type { ColumnDef } from '@/components/table/types'
import { useTranslation } from 'react-i18next'
import type { TeamPerf } from '../api'
import { fmtDays, fmtPct } from '../utils'
import { MiniTable } from './MiniTable'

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
    <Card variant="outlined" data-testid="team-performance">
      <CardContent>
        <Typography variant="subtitle1" sx={{ fontWeight: 600 }}>{t('recruitReport.label.teamPerformance')}</Typography>
        <Typography variant="caption" color="text.secondary" component="div" sx={{ mb: 1.5 }}>{hint}</Typography>
        <MiniTable rows={rows} columns={columns} getRowId={(r) => r.project_team_id} />
      </CardContent>
    </Card>
  )
}
