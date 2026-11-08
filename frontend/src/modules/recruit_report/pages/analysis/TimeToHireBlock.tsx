import { useState } from 'react'
import { Box } from '@mui/material'
import type { ColumnDef } from '@/components/table/types'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { PageStats } from '@/components'
import { recruitReportApi, type CycleSegment, type DayStats, type GroupBy } from '../../api'
import { AnalysisBlock, OptionSelect } from '../../components/AnalysisBlock'
import { MiniTable } from '../../components/MiniTable'
import { dataOf, loadFailed, REPORT_KEY } from '../../hooks'
import { fmtDays } from '../../utils'
import { groupLabel, type BlockProps } from './shared'

const GROUPS: GroupBy[] = ['none', 'job', 'team']

interface StatRow extends DayStats {
  id: string
  name: string
}

// How long hiring takes, from the first record to the first day, and in which stretch the time goes: the people who
// started in the window, each stretch counted from the people who have both of its ends.
export function TimeToHireBlock({ range, isFresh, onExport, exporting, onRetry }: BlockProps) {
  const { t } = useTranslation()
  const [group, setGroup] = useState<GroupBy>('none')
  const { data: res, isLoading, isError } = useQuery({
    queryKey: [...REPORT_KEY, 'time-to-hire', range, group],
    queryFn: () => recruitReportApi.timeToHire({ ...range, group_by: group }, isFresh()),
    placeholderData: keepPreviousData,
  })
  const data = dataOf(res)

  const statColumns = (nameHeader: string): ColumnDef<StatRow>[] => [
    { field: 'name', headerName: nameHeader, flex: 1, minWidth: 180 },
    { field: 'n', headerName: t('recruitReport.column.sample'), width: 100, type: 'number' },
    { field: 'avg_days', headerName: t('recruitReport.column.avgDays'), width: 110, type: 'number', valueFormatter: (v: number, row) => fmtDays(v, row.n) },
    { field: 'median_days', headerName: t('recruitReport.column.medianDays'), width: 110, type: 'number', valueFormatter: (v: number, row) => fmtDays(v, row.n) },
    { field: 'p90_days', headerName: t('recruitReport.column.p90Days'), width: 110, type: 'number', valueFormatter: (v: number, row) => fmtDays(v, row.n) },
  ]
  const segmentRows: StatRow[] = (data?.segments ?? []).map((s: CycleSegment) => ({ ...s, id: s.key, name: t(`recruitReport.label.segment_${s.key}`) }))
  const groupRows: StatRow[] = (data?.groups ?? []).map((g) => ({ ...g.total, id: g.key, name: groupLabel(t, group, g) }))

  return (
    <AnalysisBlock
      testId="block-time-to-hire"
      title={t('recruitReport.analysis.timeToHire')}
      hint={t('recruitReport.analysis.timeToHireHint')}
      controls={<OptionSelect label={t('recruitReport.filter.groupBy')} value={group} options={GROUPS.map((g) => ({ value: g, label: t(`recruitReport.filter.group_${g}`) }))} onChange={setGroup} />}
      onExport={() => onExport('time_to_hire', { ...range, group_by: group })}
      exporting={exporting}
      loading={isLoading && !data}
      failed={loadFailed(isError, res)}
      onRetry={onRetry}
    >
      {data && (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
          <PageStats
            items={[
              { label: t('recruitReport.column.sample'), value: data.total.n },
              { label: t('recruitReport.column.avgDays'), value: fmtDays(data.total.avg_days, data.total.n) },
              { label: t('recruitReport.column.medianDays'), value: fmtDays(data.total.median_days, data.total.n) },
              { label: t('recruitReport.column.p90Days'), value: fmtDays(data.total.p90_days, data.total.n) },
            ]}
          />
          <MiniTable testId="segments-table" rows={segmentRows} columns={statColumns(t('recruitReport.column.segment'))} getRowId={(r) => r.id} />
          {group !== 'none' && <MiniTable testId="groups-table" rows={groupRows} columns={statColumns(t(`recruitReport.filter.group_${group}`))} getRowId={(r) => r.id} />}
        </Box>
      )}
    </AnalysisBlock>
  )
}
