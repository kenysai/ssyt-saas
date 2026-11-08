import { useState } from 'react'
import { Box, Button, Card, CardContent, FormControl, InputLabel, MenuItem, Select, Typography } from '@mui/material'
import { CheckCircle as CheckIcon, Description as ResumeIcon } from '@mui/icons-material'
import type { ColumnDef } from '@/components/table/types'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { LoadErrorAlert } from '@/modules/recruit/components/LoadErrorAlert'
import { ReportLayout } from '@/modules/report/components/ReportLayout'
import { recruitReportApi, type JobCycle } from '../api'
import { DistBars } from '../components/DistBars'
import { InsightBanner } from '../components/InsightBanner'
import { KpiCard, KpiRow } from '../components/KpiCard'
import { MiniTable } from '../components/MiniTable'
import { SignalList } from '../components/SignalList'
import { TeamPerformanceTable } from '../components/TeamPerformanceTable'
import { dataOf, loadFailed, REPORT_KEY, useFreshRefresh, useRecruitExport } from '../hooks'
import { fmtDays, monthEnd, monthOf, monthStart, monthText, todayBeijing } from '../utils'

// The report of one month: the resumes that came in and the people who started, the salary and experience of the
// month's batch, how long each job took to fill, the project teams, what looks unusual, and the AI insight.
export function MonthlyTab() {
  const { t } = useTranslation()
  const [month, setMonth] = useState(monthOf(todayBeijing()))
  const year = +month.slice(0, 4)
  const monthNo = +month.slice(5, 7)
  const thisYear = +todayBeijing().slice(0, 4)
  const years = Array.from({ length: 5 }, (_, i) => thisYear - 3 + i)
  const { isFresh, refresh } = useFreshRefresh([...REPORT_KEY, 'monthly'])
  const exp = useRecruitExport()

  const { data: res, isLoading, isError } = useQuery({
    queryKey: [...REPORT_KEY, 'monthly', month],
    queryFn: () => recruitReportApi.monthly(month, isFresh()),
    placeholderData: keepPreviousData,
  })
  const data = dataOf(res)
  const failed = loadFailed(isError, res)

  const cycleColumns: ColumnDef<JobCycle>[] = [
    { field: 'job_title', headerName: t('recruitReport.column.job'), flex: 1, minWidth: 200, valueGetter: (_, row) => t('recruitReport.label.jobAndTeam', { job: row.job_title, team: row.project_team }) },
    { field: 'onboarded_count', headerName: t('recruitReport.column.onboarded'), width: 110, type: 'number' },
    { field: 'avg_days', headerName: t('recruitReport.column.avgCycle'), width: 150, type: 'number', valueFormatter: (v: number) => t('recruitReport.label.days', { value: fmtDays(v) }) },
  ]

  return (
    <ReportLayout
      filters={
        <>
          <FormControl size="small" sx={{ minWidth: 110 }}>
            <InputLabel id="report-year-label">{t('recruitReport.filter.year')}</InputLabel>
            <Select labelId="report-year-label" value={year} label={t('recruitReport.filter.year')} onChange={(e) => setMonth(monthText(Number(e.target.value), monthNo))}>
              {years.map((y) => <MenuItem key={y} value={y}>{t('recruitReport.filter.yearOption', { year: y })}</MenuItem>)}
            </Select>
          </FormControl>
          <FormControl size="small" sx={{ minWidth: 100 }}>
            <InputLabel id="report-month-label">{t('recruitReport.filter.month')}</InputLabel>
            <Select labelId="report-month-label" value={monthNo} label={t('recruitReport.filter.month')} onChange={(e) => setMonth(monthText(year, Number(e.target.value)))}>
              {Array.from({ length: 12 }, (_, i) => i + 1).map((m) => <MenuItem key={m} value={m}>{t('recruitReport.filter.monthOption', { month: m })}</MenuItem>)}
            </Select>
          </FormControl>
          <Button onClick={() => setMonth(monthOf(todayBeijing()))}>{t('recruitReport.action.thisMonth')}</Button>
        </>
      }
      onRefresh={refresh}
      onExport={() => exp.run('monthly', { month })}
      exportLoading={exp.exporting}
      exportFormat={exp.format}
      onFormatChange={exp.setFormat}
    >
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pb: 1 }}>
        <InsightBanner period="monthly" start={monthStart(month)} end={monthEnd(month)} />
        {failed && <LoadErrorAlert onRetry={refresh} />}
        {isLoading && !data && <Typography color="text.secondary">{t('common.message.loading')}</Typography>}
        {data && (
          <>
            <KpiRow>
              <KpiCard testId="kpi-month-new" label={t('recruitReport.kpi.monthNew')} value={data.total_new_resumes} color="secondary.main" icon={<ResumeIcon />} hint={t('recruitReport.kpi.dayNewPool', { pool: data.total_new_pool })} />
              <KpiCard testId="kpi-month-onboarded" label={t('recruitReport.kpi.monthOnboarded')} value={data.total_onboarded} color="success.main" icon={<CheckIcon />} />
            </KpiRow>
            <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', lg: '1fr 1fr' }, gap: 2 }}>
              <Card variant="outlined">
                <CardContent>
                  <Typography variant="subtitle1" sx={{ fontWeight: 600, mb: 2 }}>{t('recruitReport.label.salaryDistribution')}</Typography>
                  <DistBars testId="salary-distribution" rows={data.salary_distribution.map((r) => ({ key: r.bucket, label: t(`recruitReport.label.salary_${r.bucket}`, { defaultValue: r.bucket }), count: r.count }))} empty={t('recruitReport.empty.table')} />
                </CardContent>
              </Card>
              <Card variant="outlined">
                <CardContent>
                  <Typography variant="subtitle1" sx={{ fontWeight: 600, mb: 2 }}>{t('recruitReport.label.experienceDistribution')}</Typography>
                  <DistBars testId="experience-distribution" rows={data.experience_distribution.map((r) => ({ key: r.bucket, label: t(`recruitReport.label.exp_${r.bucket}`, { defaultValue: r.bucket }), count: r.count }))} empty={t('recruitReport.empty.table')} />
                </CardContent>
              </Card>
            </Box>
            <Card variant="outlined">
              <CardContent>
                <Typography variant="subtitle1" sx={{ fontWeight: 600 }}>{t('recruitReport.label.cycleByJob')}</Typography>
                <Typography variant="caption" color="text.secondary" component="div" sx={{ mb: 1.5 }}>{t('recruitReport.message.cycleHint')}</Typography>
                <MiniTable testId="cycle-by-job" rows={data.avg_cycle_days_by_job} columns={cycleColumns} getRowId={(r) => r.job_id} />
              </CardContent>
            </Card>
            <TeamPerformanceTable rows={data.team_performance} hint={t('recruitReport.message.teamHintMonthly')} />
            <SignalList signals={data.signals} />
          </>
        )}
      </Box>
    </ReportLayout>
  )
}
