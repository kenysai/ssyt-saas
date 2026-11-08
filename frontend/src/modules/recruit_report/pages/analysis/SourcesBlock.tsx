import { Box } from '@mui/material'
import type { ColumnDef } from '@/components/table/types'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { PageStats } from '@/components'
import { sourceLabel } from '@/modules/recruit/utils'
import { recruitReportApi, type SourceRow } from '../../api'
import { AnalysisBlock } from '../../components/AnalysisBlock'
import { MiniTable } from '../../components/MiniTable'
import { dataOf, loadFailed, REPORT_KEY } from '../../hooks'
import { fmtPct } from '../../utils'
import type { BlockProps } from './shared'

// The channels the resumes of the window came from, and how far each channel's people got.
export function SourcesBlock({ range, isFresh, onExport, exporting, onRetry }: BlockProps) {
  const { t } = useTranslation()
  const { data: res, isLoading, isError } = useQuery({
    queryKey: [...REPORT_KEY, 'sources', range],
    queryFn: () => recruitReportApi.sources(range, isFresh()),
    placeholderData: keepPreviousData,
  })
  const data = dataOf(res)

  const name = (r: SourceRow) => (r.kind === 'unfilled' ? t('recruitReport.label.sourceUnfilled') : r.kind === 'other' ? t('recruitReport.label.sourceOther') : sourceLabel(t, r.source))
  const columns: ColumnDef<SourceRow>[] = [
    { field: 'source', headerName: t('recruitReport.column.source'), flex: 1, minWidth: 160, valueGetter: (_, row) => name(row) },
    { field: 'intake', headerName: t('recruitReport.stage.intake'), width: 110, type: 'number' },
    { field: 'interview', headerName: t('recruitReport.stage.interview'), width: 110, type: 'number' },
    { field: 'offer', headerName: t('recruitReport.stage.offer'), width: 110, type: 'number' },
    { field: 'onboarded', headerName: t('recruitReport.stage.onboarded'), width: 110, type: 'number' },
    { field: 'rate_pct', headerName: t('recruitReport.column.rate'), width: 110, type: 'number', valueFormatter: (v: number | null) => fmtPct(v) },
  ]

  return (
    <AnalysisBlock
      testId="block-sources"
      title={t('recruitReport.analysis.sources')}
      hint={t('recruitReport.analysis.sourcesHint')}
      onExport={() => onExport('sources', range)}
      exporting={exporting}
      loading={isLoading && !data}
      failed={loadFailed(isError, res)}
      onRetry={onRetry}
    >
      {data && (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
          <PageStats items={[{ label: t('recruitReport.label.poolIntake'), value: data.pool_intake }]} />
          <MiniTable testId="source-rows" rows={data.rows} columns={columns} getRowId={(r) => `${r.kind}:${r.source}`} />
        </Box>
      )}
    </AnalysisBlock>
  )
}
