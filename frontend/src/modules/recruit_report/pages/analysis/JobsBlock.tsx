import { useState } from 'react'
import { Box, Chip } from '@mui/material'
import type { ColumnDef } from '@/components/table/types'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { statusLabel } from '@/modules/recruit/utils'
import { teamApi } from '@/modules/recruit/api'
import { recruitReportApi, type JobRow } from '../../api'
import { AnalysisBlock, OptionSelect } from '../../components/AnalysisBlock'
import { MiniTable } from '../../components/MiniTable'
import { dataOf, loadFailed, REPORT_KEY } from '../../hooks'
import { fmtPct } from '../../utils'
import type { BlockProps } from './shared'

type JobStatusFilter = '招聘中' | '已结束' | 'all'
const STATUSES: JobStatusFilter[] = ['招聘中', '已结束', 'all']
const STATUS_KEYS: Record<JobStatusFilter, string> = { 招聘中: 'open', 已结束: 'closed', all: 'all' }
const STALE = ['7', '14', '30', '60']

// Every job with the people in hand now, the funnel of its batch in the window, how long it has been open, and the reasons
// the rules give for looking at it (each reason is listed, so nobody has to trust a score without knowing why).
export function JobsBlock({ range, isFresh, onExport, exporting, onRetry }: BlockProps) {
  const { t } = useTranslation()
  const [status, setStatus] = useState<JobStatusFilter>('招聘中')
  const [team, setTeam] = useState('0')
  const [stale, setStale] = useState('14')
  const params = { ...range, status, project_team_id: Number(team) || undefined, stale_days: Number(stale) }

  const { data: teamsRes } = useQuery({ queryKey: ['project-teams'], queryFn: teamApi.list })
  const teams = teamsRes?.success === true && Array.isArray(teamsRes.data) ? teamsRes.data : []
  const { data: res, isLoading, isError } = useQuery({
    queryKey: [...REPORT_KEY, 'jobs', params],
    queryFn: () => recruitReportApi.jobs(params, isFresh()),
    placeholderData: keepPreviousData,
  })
  const data = dataOf(res)

  const columns: ColumnDef<JobRow>[] = [
    { field: 'title', headerName: t('recruitReport.column.job'), flex: 1, minWidth: 180 },
    { field: 'project_team', headerName: t('recruitReport.column.team'), width: 130 },
    { field: 'headcount', headerName: t('recruitReport.column.headcount'), width: 90, type: 'number' },
    { field: 'onboarded', headerName: t('recruitReport.column.onboarded'), width: 120, valueGetter: (_, row) => `${row.onboarded} (${fmtPct(row.fill_pct)})` },
    { field: 'open_days', headerName: t('recruitReport.column.openDays'), width: 100, type: 'number' },
    {
      field: 'status_counts',
      headerName: t('recruitReport.column.inHand'),
      flex: 1,
      minWidth: 220,
      sortable: false,
      valueGetter: (_, row) => row.status_counts.filter((s) => s.count > 0).map((s) => `${statusLabel(t, s.status)} ${s.count}`).join(' · ') || '—',
    },
    { field: 'stale_count', headerName: t('recruitReport.column.stale'), width: 90, type: 'number' },
    {
      field: 'flags',
      headerName: t('recruitReport.column.attention'),
      flex: 1,
      minWidth: 260,
      sortable: false,
      renderCell: ({ row }) =>
        row.flags.length === 0 ? '—' : (
          <Box sx={{ display: 'flex', gap: 0.5, flexWrap: 'wrap' }}>
            {row.flags.map((f) => <Chip key={f} size="small" color="warning" variant="outlined" label={t(`recruitReport.attention.${f}`, { defaultValue: f })} />)}
          </Box>
        ),
    },
    { field: 'attention_score', headerName: t('recruitReport.column.score'), width: 90, type: 'number' },
  ]

  return (
    <AnalysisBlock
      testId="block-jobs"
      title={t('recruitReport.analysis.jobs')}
      hint={t('recruitReport.analysis.jobsHint')}
      controls={
        <>
          <OptionSelect label={t('recruitReport.filter.jobStatus')} value={status} options={STATUSES.map((s) => ({ value: s, label: t(`recruitReport.filter.jobStatus_${STATUS_KEYS[s]}`) }))} onChange={setStatus} />
          <OptionSelect label={t('recruitReport.filter.team')} value={team} options={[{ value: '0', label: t('recruitReport.filter.teamAll') }, ...teams.map((x) => ({ value: String(x.id), label: x.name }))]} onChange={setTeam} />
          <OptionSelect label={t('recruitReport.filter.staleDays')} value={stale} options={STALE.map((d) => ({ value: d, label: t('recruitReport.filter.staleOption', { count: Number(d) }) }))} onChange={setStale} />
        </>
      }
      onExport={() => onExport('jobs', params)}
      exporting={exporting}
      loading={isLoading && !data}
      failed={loadFailed(isError, res)}
      onRetry={onRetry}
    >
      {data && <MiniTable testId="job-rows" rows={data.rows} columns={columns} getRowId={(r) => r.job_id} />}
    </AnalysisBlock>
  )
}
