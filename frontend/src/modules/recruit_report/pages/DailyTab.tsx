import { useState } from 'react'
import { Alert, Box, Button, Card, CardContent, Chip, Link, Typography } from '@mui/material'
import { AccessTime as ClockIcon, CheckCircle as CheckIcon, Description as ResumeIcon, EventBusy as NoShowIcon, Groups as GroupsIcon } from '@mui/icons-material'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { LoadErrorAlert } from '@/modules/recruit/components/LoadErrorAlert'
import { ReportLayout } from '@/modules/report/components/ReportLayout'
import { recruitReportApi, type DayCandidate } from '../api'
import { DateField } from '../components/DateField'
import { KpiCard, KpiRow } from '../components/KpiCard'
import { dataOf, loadFailed, REPORT_KEY, useFreshRefresh, useRecruitExport } from '../hooks'
import { isDay, timeBeijing, todayBeijing } from '../utils'
import type { TabProps } from './tabProps'

interface PersonListProps {
  title: string
  icon: React.ReactNode
  rows: DayCandidate[]
  truncated: boolean
  empty: string
  testId: string
  detail: (c: DayCandidate) => React.ReactNode
  aside?: (c: DayCandidate) => React.ReactNode
  onOpenCandidate?: (id: number) => void
}

// One of the lists of the day: who, their phone, a detail line and something on the right. Past the server's limit it
// says that the list is cut.
function PersonList({ title, icon, rows, truncated, empty, testId, detail, aside, onOpenCandidate }: PersonListProps) {
  const { t } = useTranslation()
  return (
    <Card variant="outlined" data-testid={testId}>
      <CardContent>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, mb: 1.5 }}>
          {icon}
          <Typography variant="subtitle1" sx={{ fontWeight: 600 }}>{title}</Typography>
        </Box>
        {rows.length === 0 ? (
          <Typography variant="body2" color="text.secondary">{empty}</Typography>
        ) : (
          <Box component="ul" sx={{ listStyle: 'none', m: 0, p: 0, display: 'flex', flexDirection: 'column', gap: 1, maxHeight: 360, overflow: 'auto' }}>
            {rows.map((c, i) => (
              <Box component="li" key={`${c.candidate_id}-${i}`} sx={{ display: 'flex', alignItems: 'center', gap: 1, fontSize: 13 }}>
                {onOpenCandidate ? (
                  <Link component="button" type="button" underline="hover" onClick={() => onOpenCandidate(c.candidate_id)} sx={{ fontWeight: 600, textAlign: 'left' }}>{c.name}</Link>
                ) : (
                  <Box component="span" sx={{ fontWeight: 600 }}>{c.name}</Box>
                )}
                <Typography variant="caption" color="text.secondary">{c.phone}</Typography>
                <Typography variant="caption" sx={{ flex: 1, minWidth: 0 }} noWrap>{detail(c)}</Typography>
                {aside?.(c)}
              </Box>
            ))}
          </Box>
        )}
        {truncated && <Alert severity="info" sx={{ mt: 1.5, py: 0 }}>{t('recruitReport.message.listTruncated')}</Alert>}
      </CardContent>
    </Card>
  )
}

// The report of one day: what came in, the interviews of the day by result, and the people behind them.
export function DailyTab({ onOpenCandidate }: TabProps) {
  const { t } = useTranslation()
  const [day, setDay] = useState(todayBeijing())
  const valid = isDay(day)
  const { isFresh, refresh } = useFreshRefresh([...REPORT_KEY, 'daily'])
  const exp = useRecruitExport()

  const { data: res, isLoading, isError } = useQuery({
    queryKey: [...REPORT_KEY, 'daily', day],
    queryFn: () => recruitReportApi.daily(day, isFresh()),
    enabled: valid,
    placeholderData: keepPreviousData,
  })
  const data = dataOf(res)
  const failed = loadFailed(isError, res)
  const roundAndWho = (c: DayCandidate) => t('recruitReport.label.roundAndInterviewer', { round: c.round ?? '—', interviewer: c.interviewer || '—' })

  return (
    <ReportLayout
      filters={
        <>
          <DateField label={t('recruitReport.filter.day')} value={day} onChange={setDay} error={!valid} />
          <Button onClick={() => setDay(todayBeijing())}>{t('recruitReport.action.today')}</Button>
        </>
      }
      onRefresh={refresh}
      onExport={() => valid && exp.run('daily', { day })}
      exportLoading={exp.exporting}
      exportFormat={exp.format}
      onFormatChange={exp.setFormat}
    >
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pb: 1 }}>
        {failed && <LoadErrorAlert onRetry={refresh} />}
        {isLoading && !data && <Typography color="text.secondary">{t('common.message.loading')}</Typography>}
        {data && (
          <>
            <KpiRow>
              <KpiCard testId="kpi-new-resumes" label={t('recruitReport.kpi.dayNewResumes')} value={data.new_resumes} color="secondary.main" icon={<ResumeIcon />} hint={t('recruitReport.kpi.dayNewPool', { pool: data.new_pool })} />
              <KpiCard testId="kpi-pending" label={t('recruitReport.kpi.dayPending')} value={data.pending_count} color="text.secondary" icon={<ClockIcon />} />
              <KpiCard testId="kpi-held" label={t('recruitReport.kpi.dayHeld')} value={data.interviews_held} color="info.main" icon={<GroupsIcon />} />
              <KpiCard testId="kpi-passfail" label={t('recruitReport.kpi.dayPassFail')} value={`${data.passed_count} / ${data.failed_count}`} color="success.main" icon={<CheckIcon />} />
              <KpiCard testId="kpi-noshow" label={t('recruitReport.kpi.dayNoShow')} value={data.no_show_count} color="error.main" icon={<NoShowIcon />} />
            </KpiRow>
            <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', lg: 'repeat(3, 1fr)' }, gap: 2 }}>
              <PersonList
                testId="list-new-resumes"
                title={t('recruitReport.label.dayNewResumeList')}
                icon={<ResumeIcon fontSize="small" />}
                rows={data.new_resume_candidates}
                truncated={data.new_resume_candidates_truncated}
                empty={t('recruitReport.empty.dayNewResumes')}
                detail={(c) => c.job_title || '—'}
                aside={(c) => (c.ai_score != null && c.ai_score > 0 ? <Chip size="small" variant="outlined" color="warning" label={t('recruitReport.label.aiScore', { score: c.ai_score })} /> : null)}
                onOpenCandidate={onOpenCandidate}
              />
              <PersonList
                testId="list-pending"
                title={t('recruitReport.label.dayPendingList')}
                icon={<ClockIcon fontSize="small" />}
                rows={data.pending_candidates}
                truncated={data.pending_candidates_truncated}
                empty={t('recruitReport.empty.dayPending')}
                detail={roundAndWho}
                aside={(c) => <Typography variant="caption" color="text.secondary" sx={{ fontFamily: 'monospace' }}>{timeBeijing(c.appointment_time)}</Typography>}
                onOpenCandidate={onOpenCandidate}
              />
              <PersonList
                testId="list-no-show"
                title={t('recruitReport.label.dayNoShowList')}
                icon={<NoShowIcon fontSize="small" color="error" />}
                rows={data.no_show_candidates}
                truncated={data.no_show_candidates_truncated}
                empty={t('recruitReport.empty.dayNoShow')}
                detail={roundAndWho}
                onOpenCandidate={onOpenCandidate}
              />
            </Box>
          </>
        )}
      </Box>
    </ReportLayout>
  )
}
