import { useState } from 'react'
import { Box, Typography } from '@mui/material'
import type { ColumnDef } from '@/components/table/types'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { PageStats } from '@/components'
import { offerReasonLabel } from '@/modules/recruit/offerUtils'
import { reasonLabel } from '@/modules/recruit/utils'
import { recruitReportApi, type GroupBy, type OfferGroup, type ReasonCount } from '../../api'
import { AnalysisBlock, OptionSelect } from '../../components/AnalysisBlock'
import { DistBars } from '../../components/DistBars'
import { MiniTable } from '../../components/MiniTable'
import { dataOf, loadFailed, REPORT_KEY } from '../../hooks'
import { fmtDays, fmtPct } from '../../utils'
import { groupLabel, type BlockProps } from './shared'

const GROUPS: GroupBy[] = ['none', 'job', 'team']

// The offers of the window (sent, accepted, declined, withdrawn, still waiting), the acceptance rate, how long the
// answer took, and the reasons given: why offers were declined and why candidates were turned down.
export function OffersBlock({ range, isFresh, onExport, exporting, onRetry }: BlockProps) {
  const { t } = useTranslation()
  const [group, setGroup] = useState<GroupBy>('none')
  const { data: res, isLoading, isError } = useQuery({
    queryKey: [...REPORT_KEY, 'offers', range, group],
    queryFn: () => recruitReportApi.offers({ ...range, group_by: group }, isFresh()),
    placeholderData: keepPreviousData,
  })
  const data = dataOf(res)

  const columns: ColumnDef<OfferGroup>[] = [
    { field: 'label', headerName: t(`recruitReport.filter.group_${group}`), flex: 1, minWidth: 160, valueGetter: (_, row) => groupLabel(t, group, row) },
    { field: 'sent', headerName: t('recruitReport.column.sent'), width: 90, type: 'number' },
    { field: 'accepted', headerName: t('recruitReport.column.accepted'), width: 90, type: 'number' },
    { field: 'declined', headerName: t('recruitReport.column.declined'), width: 90, type: 'number' },
    { field: 'withdrawn', headerName: t('recruitReport.column.withdrawn'), width: 90, type: 'number' },
    { field: 'awaiting', headerName: t('recruitReport.column.awaiting'), width: 100, type: 'number' },
    { field: 'acceptance_rate_pct', headerName: t('recruitReport.column.acceptRate'), width: 110, type: 'number', valueFormatter: (v: number | null) => fmtPct(v) },
  ]
  const reasons = (rows: ReasonCount[], word: (reason: string) => string) =>
    rows.map((r) => ({ key: r.reason || '-', label: r.reason ? word(r.reason) : t('recruitReport.label.reasonUnfilled'), count: r.count }))
  const totals = data?.totals

  return (
    <AnalysisBlock
      testId="block-offers"
      title={t('recruitReport.analysis.offers')}
      hint={t('recruitReport.analysis.offersHint')}
      controls={<OptionSelect label={t('recruitReport.filter.groupBy')} value={group} options={GROUPS.map((g) => ({ value: g, label: t(`recruitReport.filter.group_${g}`) }))} onChange={setGroup} />}
      onExport={() => onExport('offers', { ...range, group_by: group })}
      exporting={exporting}
      loading={isLoading && !data}
      failed={loadFailed(isError, res)}
      onRetry={onRetry}
    >
      {data && totals && (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
          <PageStats
            items={[
              { label: t('recruitReport.column.sent'), value: totals.sent },
              { label: t('recruitReport.column.accepted'), value: totals.accepted, color: 'success.main' },
              { label: t('recruitReport.column.declined'), value: totals.declined, color: 'error.main' },
              { label: t('recruitReport.column.withdrawn'), value: totals.withdrawn },
              { label: t('recruitReport.column.awaiting'), value: totals.awaiting },
              { label: t('recruitReport.column.acceptRate'), value: fmtPct(totals.acceptance_rate_pct) },
              { label: t('recruitReport.label.decisionDays'), value: data.decision_days.n > 0 ? t('recruitReport.label.daysOfSample', { value: fmtDays(data.decision_days.median), n: data.decision_days.n }) : '—' },
            ]}
          />
          <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', lg: '1fr 1fr' }, gap: 3 }}>
            <Box>
              <Typography variant="subtitle2" sx={{ mb: 1 }}>{t('recruitReport.label.declineReasons')}</Typography>
              <DistBars testId="decline-reasons" rows={reasons(data.decline_reasons, (r) => offerReasonLabel(t, r))} empty={t('recruitReport.empty.reasons')} />
            </Box>
            <Box>
              <Typography variant="subtitle2" sx={{ mb: 1 }}>{t('recruitReport.label.rejectReasons')}</Typography>
              <Typography variant="caption" color="text.secondary" component="div" sx={{ mb: 1 }}>{t('recruitReport.analysis.rejectReasonsHint')}</Typography>
              <DistBars testId="reject-reasons" rows={reasons(data.reject_reasons, (r) => reasonLabel(t, r))} empty={t('recruitReport.empty.reasons')} />
            </Box>
          </Box>
          {group !== 'none' && <MiniTable testId="offer-groups" rows={data.groups} columns={columns} getRowId={(r) => r.key} />}
        </Box>
      )}
    </AnalysisBlock>
  )
}
