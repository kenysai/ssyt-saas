import { useState } from 'react'
import { Alert, Button } from 'antd'
import {
  CalendarOutlined as RiskIcon,
  CheckCircleOutlined as CheckIcon,
  ClockCircleOutlined as ScheduleIcon,
  FileTextOutlined as ResumeIcon,
  MailOutlined as OfferIcon,
  ProjectOutlined as WorkIcon,
  TeamOutlined as PeopleIcon,
} from '@ant-design/icons'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { Link as RouterLink } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { Box, Text, sxClass, type Sx } from '@/ui'
import { statusLabel } from '@/modules/recruit/utils'
import { LoadErrorAlert } from '@/modules/recruit/components/LoadErrorAlert'
import { ReportLayout } from '@/modules/report/components/ReportLayout'
import { recruitReportApi, type RangeParams } from '../api'
import { DateField } from '../components/DateField'
import { DistBars } from '../components/DistBars'
import { FunnelBars } from '../components/FunnelBars'
import { KpiCard } from '../components/KpiCard'
import { TeamPerformanceTable } from '../components/TeamPerformanceTable'
import { dataOf, loadFailed, REPORT_KEY, useFreshRefresh, useRecruitExport } from '../hooks'
import { fmtNum, rangeProblem } from '../utils'
import type { TabProps } from './tabProps'

// The seven figures make two lines: the four of the pipeline, then the three outcomes. The grid has twelve columns, so
// the lines split 4 × 3 and 3 × 4 and both reach the edge; on a phone the last one takes the whole line; on a wide
// screen all seven stand on one line. `gridAutoRows: 1fr` gives every card of both lines the same height.
const kpiGrid: Sx = {
  display: 'grid',
  gap: 2,
  gridAutoRows: '1fr',
  gridTemplateColumns: { xs: 'repeat(2, 1fr)', md: 'repeat(12, 1fr)', xl: 'repeat(7, 1fr)' },
}
const pipelineKpi: Sx = { gridColumn: { md: 'span 3', xl: 'span 1' } }
const outcomeKpi: Sx = { gridColumn: { md: 'span 4', xl: 'span 1' } }
// the only card with a hint: a whole line on a phone, where the breakdown would not fit in half of one
const hintedKpi: Sx = { gridColumn: { xs: 'span 2', md: 'span 4', xl: 'span 1' } }

// The outlined panel of a card: the border, radius and padding the theme gave MUI's cards.
const CARD = { border: '1px solid', borderColor: 'divider', borderRadius: '12px', p: 2 }
// A link into another page, in the colour of the theme's links.
const linkClass = sxClass({ color: 'primary.main', textDecoration: 'none', '&:hover': { textDecoration: 'underline' } })

// The recruitment dashboard: the figures that matter now, the funnel, the candidates by status and the project teams.
// The dates limit only the funnel and the project teams (the batch of resumes that entered in them).
export function OverviewTab({ onOpenFunnel }: TabProps) {
  const { t } = useTranslation()
  const [from, setFrom] = useState('')
  const [to, setTo] = useState('')
  const problem = rangeProblem(from, to)
  const range: RangeParams = { date_from: from, date_to: to }
  const { isFresh, refresh } = useFreshRefresh([...REPORT_KEY, 'overview'])
  const exp = useRecruitExport()

  const { data: res, isLoading, isError } = useQuery({
    queryKey: [...REPORT_KEY, 'overview', range],
    queryFn: () => recruitReportApi.overview(range, isFresh()),
    enabled: !problem,
    placeholderData: keepPreviousData,
  })
  const data = dataOf(res)
  const failed = loadFailed(isError, res)
  const kpi = data?.kpi

  return (
    <ReportLayout
      filters={
        <>
          <DateField label={t('recruitReport.filter.dateFrom')} value={from} onChange={setFrom} error={problem !== null} />
          <DateField label={t('recruitReport.filter.dateTo')} value={to} onChange={setTo} error={problem !== null} helperText={problem ? t(`recruitReport.message.range_${problem}`) : undefined} />
          {(from || to) && <Button onClick={() => { setFrom(''); setTo('') }}>{t('recruitReport.action.clearRange')}</Button>}
        </>
      }
      onRefresh={refresh}
      onExport={() => exp.run('overview', range)}
      exportLoading={exp.exporting}
      exportFormat={exp.format}
      onFormatChange={exp.setFormat}
    >
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pb: 1 }}>
        {failed && <LoadErrorAlert onRetry={refresh} />}
        {isLoading && !data && <Text color="text.secondary">{t('common.message.loading')}</Text>}
        {kpi && (
          <Box data-testid="kpi-grid" sx={kpiGrid}>
            <KpiCard sx={pipelineKpi} testId="kpi-open-jobs" label={t('recruitReport.kpi.openJobs')} value={fmtNum(kpi.open_jobs)} color="info.main" icon={<WorkIcon aria-hidden />} />
            <KpiCard sx={pipelineKpi} testId="kpi-recent-resumes" label={t('recruitReport.kpi.recentResumes')} value={fmtNum(kpi.recent_resumes_30d)} color="secondary.main" icon={<ResumeIcon aria-hidden />} />
            <KpiCard sx={pipelineKpi} testId="kpi-pending-slots" label={t('recruitReport.kpi.pendingSlots')} value={fmtNum(kpi.pending_interview_slots)} color="text.secondary" icon={<ScheduleIcon aria-hidden />} />
            <KpiCard sx={pipelineKpi} testId="kpi-interviewing" label={t('recruitReport.kpi.interviewing')} value={fmtNum(kpi.interviewing_candidates)} color="warning.main" icon={<PeopleIcon aria-hidden />} />
            <KpiCard sx={outcomeKpi} testId="kpi-onboarded" label={t('recruitReport.kpi.totalOnboarded')} value={fmtNum(kpi.total_onboarded)} color="success.main" icon={<CheckIcon aria-hidden />} />
            <KpiCard sx={outcomeKpi} testId="kpi-offers-awaiting" label={t('recruitReport.kpi.offersAwaiting')} value={fmtNum(kpi.offers_awaiting_decision)} color="primary.main" icon={<OfferIcon aria-hidden />} />
            <KpiCard
              sx={hintedKpi}
              testId="kpi-onboarding"
              label={t('recruitReport.kpi.onboarding')}
              value={fmtNum(kpi.onboarding.total)}
              color="error.main"
              icon={<RiskIcon aria-hidden />}
              hint={
                <>
                  <Box component="span" sx={{ display: 'block' }}>
                    {t('recruitReport.kpi.onboardingBreakdown', { overdue: kpi.onboarding.overdue, within7: kpi.onboarding.within7, noDate: kpi.onboarding.no_date })}
                  </Box>
                  <RouterLink to="/hr/onboarding" className={linkClass}>{t('recruitReport.kpi.onboardingView')}</RouterLink>
                </>
              }
            />
          </Box>
        )}
        {data && (
          <>
            {(from || to) && <Alert type="info" showIcon title={t('recruitReport.message.rangeOnlyFunnel')} />}
            <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', lg: '2fr 1fr' }, gap: 2 }}>
              <Box sx={CARD}>
                <Text variant="subtitle1" sx={{ fontWeight: 600, mb: 2 }}>{t('recruitReport.funnel.title')}</Text>
                <FunnelBars funnel={data.funnel} onOpen={onOpenFunnel && ((stage, loss) => onOpenFunnel(stage, loss, range))} />
              </Box>
              <Box sx={[CARD, { display: 'flex', flexDirection: 'column' }]}>
                <Box sx={{ flex: 1, display: 'flex', flexDirection: 'column' }}>
                  <Text variant="subtitle1" sx={{ fontWeight: 600, mb: 2 }}>{t('recruitReport.label.statusDistribution')}</Text>
                  <DistBars
                    fill
                    testId="status-distribution"
                    rows={data.status_distribution.map((s) => ({ key: s.status, label: statusLabel(t, s.status), count: s.count }))}
                    empty={t('recruitReport.empty.table')}
                  />
                </Box>
              </Box>
            </Box>
            <TeamPerformanceTable rows={data.team_performance} hint={t('recruitReport.message.teamHintOverview')} />
          </>
        )}
      </Box>
    </ReportLayout>
  )
}
