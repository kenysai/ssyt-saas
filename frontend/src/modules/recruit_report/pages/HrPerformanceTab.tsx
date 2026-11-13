import { useState } from 'react'
import { Button } from 'antd'
import type { ColumnDef } from '@/components/table/types'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { DataTable, PageStats } from '@/components'
import { FilterSelect } from '@/components/antd/FilterControls'
import { Box, Field, Text } from '@/ui'
import { LoadErrorAlert } from '@/modules/recruit/components/LoadErrorAlert'
import { ReportLayout } from '@/modules/report/components/ReportLayout'
import { recruitReportApi, type HRPerfRow } from '../api'
import { dataOf, loadFailed, REPORT_KEY, useFreshRefresh, useRecruitExport } from '../hooks'
import { fmtPct, HR_WINDOWS, STALE_OPTIONS } from '../utils'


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

  const num = (field: keyof HRPerfRow, headerName: string, width = 96): ColumnDef<HRPerfRow> => ({ field, headerName, width, type: 'number' })
  const columns: ColumnDef<HRPerfRow>[] = [
    { field: 'user_name', headerName: t('recruitReport.column.hr'), flex: 1, minWidth: 140 },
    num('new_resumes', t('recruitReport.column.newResumes'), 100),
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
          <Field sx={{ minWidth: 140 }}>
            <FilterSelect
              label={t('recruitReport.filter.staleDays')}
              value={staleDays}
              onChange={(value: number) => setStaleDays(Number(value))}
              options={STALE_OPTIONS.map((d) => ({ value: d, label: t('recruitReport.filter.staleOption', { count: d }) }))}
            />
          </Field>
        </>
      }
      summary={
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
          {failed && <LoadErrorAlert onRetry={refresh} />}
          <PageStats
            items={[
              { label: t('recruitReport.label.teamNewResumes', { window: windowLabel }), value: data?.team_new_resumes ?? '—' },
              { label: t('recruitReport.label.teamOnboarded', { window: windowLabel }), value: data?.team_onboarded ?? '—', color: 'success' },
              { label: t('recruitReport.label.teamConversion'), value: fmtPct(data?.team_resume_to_onboard_rate_pct) },
              { label: t('recruitReport.label.teamStale', { days: staleDays }), value: data?.team_stale_candidates ?? '—', color: 'warning' },
              { label: t('recruitReport.label.activeHr'), value: data ? `${data.active_user_count}/${data.rows.length}` : '—' },
            ]}
          />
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
