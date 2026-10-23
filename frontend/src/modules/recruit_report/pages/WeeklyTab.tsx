import { useState } from 'react'
import { Box, Button, Card, CardContent, Typography } from '@mui/material'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { PageStats } from '@/components'
import { LoadErrorAlert } from '@/modules/recruit/components/LoadErrorAlert'
import { ReportLayout } from '@/modules/report/components/ReportLayout'
import { recruitReportApi } from '../api'
import { DateField } from '../components/DateField'
import { FunnelBars } from '../components/FunnelBars'
import { InsightBanner } from '../components/InsightBanner'
import { SignalList } from '../components/SignalList'
import { TeamPerformanceTable } from '../components/TeamPerformanceTable'
import { TrendBars } from '../components/TrendBars'
import { dataOf, loadFailed, REPORT_KEY, useFreshRefresh, useRecruitExport } from '../hooks'
import { isDay, mondayOf, sundayOf, todayBeijing } from '../utils'
import type { TabProps } from './tabProps'

// The report of one week (Monday to Sunday; any day picks its week): the resumes that came in, the funnel of that batch, the
// seven days, the project teams, what looks unusual, and the AI insight.
export function WeeklyTab({ onOpenFunnel }: TabProps) {
  const { t } = useTranslation()
  const [day, setDay] = useState(todayBeijing())
  const valid = isDay(day)
  const monday = valid ? mondayOf(day) : ''
  const { isFresh, refresh } = useFreshRefresh([...REPORT_KEY, 'weekly'])
  const exp = useRecruitExport()

  const { data: res, isLoading, isError } = useQuery({
    queryKey: [...REPORT_KEY, 'weekly', monday],
    queryFn: () => recruitReportApi.weekly(monday, isFresh()),
    enabled: valid,
    placeholderData: keepPreviousData,
  })
  const data = dataOf(res)
  const failed = loadFailed(isError, res)
  const b = data?.interview_breakdown

  return (
    <ReportLayout
      filters={
        <>
          <DateField label={t('recruitReport.filter.weekOf')} value={day} onChange={setDay} error={!valid} />
          <Button onClick={() => setDay(todayBeijing())}>{t('recruitReport.action.thisWeek')}</Button>
        </>
      }
      onRefresh={refresh}
      onExport={() => valid && exp.run('weekly', { week_start: monday })}
      exportLoading={exp.exporting}
      exportFormat={exp.format}
      onFormatChange={exp.setFormat}
    >
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pb: 1 }}>
        {valid && <InsightBanner period="weekly" start={monday} end={sundayOf(day)} />}
        {failed && <LoadErrorAlert onRetry={refresh} />}
        {isLoading && !data && <Typography color="text.secondary">{t('common.message.loading')}</Typography>}
        {data && b && (
          <>
            <PageStats
              items={[
                { label: t('recruitReport.label.weekRange'), value: `${data.week_start} → ${data.week_end}` },
                { label: t('recruitReport.label.weekNew'), value: t('recruitReport.label.copies', { count: data.total_new_resumes }) },
                { label: t('recruitReport.label.poolShare'), value: data.total_new_pool },
                { label: t('recruitReport.label.round', { round: 1 }), value: b.round_1 },
                { label: t('recruitReport.label.round', { round: 2 }), value: b.round_2 },
                { label: t('recruitReport.label.round', { round: 3 }), value: b.round_3 },
                { label: t('recruitReport.label.round4Plus'), value: b.round_4_plus },
              ]}
            />
            <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', lg: '2fr 1fr' }, gap: 2 }}>
              <Card variant="outlined">
                <CardContent>
                  <Typography variant="subtitle1" sx={{ fontWeight: 600, mb: 2 }}>{t('recruitReport.funnel.weeklyTitle')}</Typography>
                  <FunnelBars funnel={data.funnel} onOpen={onOpenFunnel && ((stage, loss) => onOpenFunnel(stage, loss, { date_from: data.week_start, date_to: data.week_end }))} />
                </CardContent>
              </Card>
              <Card variant="outlined">
                <CardContent>
                  <Typography variant="subtitle1" sx={{ fontWeight: 600, mb: 2 }}>{t('recruitReport.label.trend7')}</Typography>
                  <TrendBars trend={data.daily_resumes_trend} today={todayBeijing()} />
                </CardContent>
              </Card>
            </Box>
            <TeamPerformanceTable rows={data.team_performance} hint={t('recruitReport.message.teamHintWeekly')} />
            <SignalList signals={data.signals} />
          </>
        )}
      </Box>
    </ReportLayout>
  )
}
