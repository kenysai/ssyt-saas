import { useState } from 'react'
import { Button } from 'antd'
import type { ColumnDef } from '@/components/table/types'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { DataTable } from '@/components'
import { FilterSelect } from '@/components/antd/FilterControls'
import { Box, Text } from '@/ui'
import { LoadErrorAlert } from '@/modules/recruit/components/LoadErrorAlert'
import { ReportLayout } from '@/modules/report/components/ReportLayout'
import { recruitReportApi, type HRPerfRow } from '../api'
import { dataOf, loadFailed, REPORT_KEY, useFreshRefresh, useRecruitExport } from '../hooks'
import { fmtPct, HR_WINDOWS, STALE_OPTIONS } from '../utils'
import { KpiCard } from '../components/KpiCard'
import { DoneIcon, PeopleIcon, ResumeIcon, RiskIcon, TrendingUpIcon } from '@/ui/icons'

// The figures of this tab, as the cards the overview tab uses: the same five were a line of plain text here and
// coloured cards next door, in one dashboard.
const KPI_GRID = { display: 'grid', gap: 2, gridTemplateColumns: { xs: 'repeat(2, 1fr)', md: 'repeat(5, 1fr)' } } as const


// What each recruiter produced in a window and what they hold now. Only for who holds recruit:report-hr.
export function HrPerformanceTab() {
  const { t } = useTranslation()
  const [days, setDays] = useState(30)
  const [staleDays, setStaleDays] = useState(14)
  const params = { days, stale_days: staleDays }
  const { isFresh, refresh } = useFreshRefresh([...REPORT_KEY, 'hr-performance'])
  const exp = useRecruitExport()

  const { data: res, isLoading, isError } = useQuery({
    queryKey: [...REPORT_KEY, 'hr-performance', params],
    queryFn: () => recruitReportApi.hrPerformance(params, isFresh()),
    placeholderData: keepPreviousData,
  })
  const data = dataOf(res)
  const failed = loadFailed(isError, res)
  const windowLabel = days === 3650 ? t('recruitReport.filter.windowAll') : t('recruitReport.filter.windowDays', { count: days })

  // Eleven columns of numbers say who is producing only to someone who reads all of them; the first of them carries a
  // bar against the busiest recruiter, so the row that is doing the work is the row that looks longest.
  const busiest = Math.max(...(data?.rows ?? []).map((r) => r.new_resumes), 0)
  const num = (field: keyof HRPerfRow, headerName: string, width = 96): ColumnDef<HRPerfRow> => ({ field, headerName, width, type: 'number' })
  const columns: ColumnDef<HRPerfRow>[] = [
    { field: 'user_name', headerName: t('recruitReport.column.hr'), flex: 1, minWidth: 140 },
    {
      field: 'new_resumes',
      headerName: t('recruitReport.column.newResumes'),
      width: 150,
      type: 'number',
      renderCell: (params) => {
        const n = Number(params.value) || 0
        return (
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, justifyContent: 'flex-end' }}>
            <Box sx={{ width: 48, height: 6, borderRadius: 3, bgcolor: 'action.hover', overflow: 'hidden', flexShrink: 0 }}>
              <Box sx={{ height: '100%', width: `${busiest > 0 && n > 0 ? Math.max((n / busiest) * 100, 6) : 0}%`, bgcolor: 'primary.main' }} />
            </Box>
            <Text variant="caption">{n}</Text>
          </Box>
        )
      },
    },
    num('new_resumes_pool', t('recruitReport.column.newPool'), 120),
    num('interviews_scheduled', t('recruitReport.column.interviewsScheduled'), 100),
    num('offers_sent', t('recruitReport.column.offersSent'), 80),
    num('onboarded', t('recruitReport.column.onboardedCount'), 80),
    { field: 'resume_to_onboard_rate_pct', headerName: t('recruitReport.column.resumeToOnboard'), width: 110, type: 'number', valueFormatter: (v: number | null) => fmtPct(v) },
    {
      field: 'interview_pass_rate_pct',
      headerName: t('recruitReport.column.passRate'),
      width: 110,
      type: 'number',
      valueFormatter: (v: number | null) => fmtPct(v),
    },
    num('active_candidates', t('recruitReport.column.active'), 80),
    num('pending_review', t('recruitReport.column.pendingReview'), 80),
    num('stale_candidates', t('recruitReport.column.stale'), 80),
  ]

  return (
    <ReportLayout
      filters={
        <>
          {/* The window is one of four, so each is a button of its own: the chosen one is the primary one. */}
          <Box role="group" aria-label={t('recruitReport.filter.window')} sx={{ display: 'flex', gap: 1, alignItems: 'center' }}>
            {HR_WINDOWS.map((d) => (
              <Button
                key={d}
                size="small"
                type={days === d ? 'primary' : 'default'}
                aria-pressed={days === d}
                onClick={() => setDays(d)}
              >
                {d === 3650 ? t('recruitReport.filter.windowAll') : t('recruitReport.filter.windowDays', { count: d })}
              </Button>
            ))}
          </Box>
          {/* The name sits inside the box (antd's prefix): "14 天" on its own does not say what it thresholds. */}
          <FilterSelect style={{ width: 140 }}
            label={t('recruitReport.filter.staleDays')}
            value={staleDays}
            onChange={(value: number) => setStaleDays(Number(value))}
            options={STALE_OPTIONS.map((d) => ({ value: d, label: t('recruitReport.filter.staleOption', { count: d }) }))}
          />
        </>
      }
      summary={
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
          {failed && <LoadErrorAlert onRetry={refresh} />}
          <Box sx={KPI_GRID}>
            <KpiCard testId="kpi-team-resumes" label={t('recruitReport.label.teamNewResumes', { window: windowLabel })} value={data?.team_new_resumes ?? '—'} color="secondary.main" icon={<ResumeIcon aria-hidden />} />
            <KpiCard testId="kpi-team-onboarded" label={t('recruitReport.label.teamOnboarded', { window: windowLabel })} value={data?.team_onboarded ?? '—'} color="success.main" icon={<DoneIcon aria-hidden />} />
            <KpiCard testId="kpi-team-conversion" label={t('recruitReport.label.teamConversion')} value={fmtPct(data?.team_resume_to_onboard_rate_pct)} color="info.main" icon={<TrendingUpIcon aria-hidden />} />
            <KpiCard testId="kpi-team-stale" label={t('recruitReport.label.teamStale', { days: staleDays })} value={data?.team_stale_candidates ?? '—'} color="warning.main" icon={<RiskIcon aria-hidden />} />
            <KpiCard testId="kpi-team-active-hr" label={t('recruitReport.label.activeHr')} value={data ? `${data.active_user_count}/${data.rows.length}` : '—'} color="primary.main" icon={<PeopleIcon aria-hidden />} />
          </Box>
          <Text variant="caption" color="text.secondary">{t('recruitReport.message.hrHint', { window: windowLabel })}</Text>
        </Box>
      }
      onRefresh={refresh}
      onExport={() => exp.run('hr_performance', params)}
      exportLoading={exp.exporting}
      exportFormat={exp.format}
      onFormatChange={exp.setFormat}
    >
      <DataTable
        rows={data?.rows ?? []}
        columns={columns}
        getRowId={(r) => r.user_id}
        loading={isLoading}
        hideFooter
        localeText={{ noRowsLabel: t('recruitReport.empty.table') }}
      />
    </ReportLayout>
  )
}
