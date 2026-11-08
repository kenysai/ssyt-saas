import { useState } from 'react'
import { Box } from '@mui/material'
import type { ColumnDef } from '@/components/table/types'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { PageStats } from '@/components'
import { recruitReportApi, type GroupBy, type InterviewGroup } from '../../api'
import { AnalysisBlock, OptionSelect } from '../../components/AnalysisBlock'
import { MiniTable } from '../../components/MiniTable'
import { dataOf, loadFailed, REPORT_KEY } from '../../hooks'
import { fmtPct } from '../../utils'
import { groupLabel, type BlockProps } from './shared'

const GROUPS: GroupBy[] = ['round', 'job', 'team', 'interviewer']

// The interviews held in the window by result: how many pass, fail, do not come, and the rates, grouped by round,
// job, project team or interviewer.
export function InterviewsBlock({ range, isFresh, onExport, exporting, onRetry }: BlockProps) {
  const { t } = useTranslation()
  const [group, setGroup] = useState<GroupBy>('round')
  const { data: res, isLoading, isError } = useQuery({
    queryKey: [...REPORT_KEY, 'interviews', range, group],
    queryFn: () => recruitReportApi.interviews({ ...range, group_by: group }, isFresh()),
    placeholderData: keepPreviousData,
  })
  const data = dataOf(res)

  const columns: ColumnDef<InterviewGroup>[] = [
    { field: 'label', headerName: t(`recruitReport.filter.group_${group}`), flex: 1, minWidth: 160, valueGetter: (_, row) => groupLabel(t, group, row) },
    { field: 'pass', headerName: t('recruitReport.column.pass'), width: 90, type: 'number' },
    { field: 'fail', headerName: t('recruitReport.column.fail'), width: 90, type: 'number' },
    { field: 'no_show', headerName: t('recruitReport.column.noShow'), width: 90, type: 'number' },
    { field: 'hold', headerName: t('recruitReport.column.hold'), width: 90, type: 'number' },
    { field: 'pending', headerName: t('recruitReport.column.pending'), width: 90, type: 'number' },
    { field: 'pass_rate_pct', headerName: t('recruitReport.column.passRate'), width: 110, type: 'number', valueFormatter: (v: number | null) => fmtPct(v) },
    { field: 'no_show_rate_pct', headerName: t('recruitReport.column.noShowRate'), width: 110, type: 'number', valueFormatter: (v: number | null) => fmtPct(v) },
  ]
  const totals = data?.totals

  return (
    <AnalysisBlock
      testId="block-interviews"
      title={t('recruitReport.analysis.interviews')}
      hint={t('recruitReport.analysis.interviewsHint')}
      controls={<OptionSelect label={t('recruitReport.filter.groupBy')} value={group} options={GROUPS.map((g) => ({ value: g, label: t(`recruitReport.filter.group_${g}`) }))} onChange={setGroup} />}
      onExport={() => onExport('interviews', { ...range, group_by: group })}
      exporting={exporting}
      loading={isLoading && !data}
      failed={loadFailed(isError, res)}
      onRetry={onRetry}
    >
      {data && totals && (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
          <PageStats
            items={[
              { label: t('recruitReport.column.pass'), value: totals.pass, color: 'success.main' },
              { label: t('recruitReport.column.fail'), value: totals.fail },
              { label: t('recruitReport.column.noShow'), value: totals.no_show, color: 'error.main' },
              { label: t('recruitReport.column.hold'), value: totals.hold },
              { label: t('recruitReport.column.pending'), value: totals.pending },
              { label: t('recruitReport.column.passRate'), value: fmtPct(totals.pass_rate_pct) },
              { label: t('recruitReport.column.noShowRate'), value: fmtPct(totals.no_show_rate_pct) },
            ]}
          />
          <MiniTable testId="interview-groups" rows={data.groups} columns={columns} getRowId={(r) => r.key} />
        </Box>
      )}
    </AnalysisBlock>
  )
}
