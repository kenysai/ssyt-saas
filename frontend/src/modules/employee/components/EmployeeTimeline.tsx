import { useTranslation } from 'react-i18next'
import { useQuery } from '@tanstack/react-query'
import { Box, Chip, Typography } from '@mui/material'
import { DetailSection } from '@/components'
import { employeeApi, type TimelineAssignment, type TimelinePosting } from '../api'

interface Props {
  employeeId: number
}

// A stay on a project is read with the plan apart from the record: a planned leave is a wish, the leave date is
// what happened, and a month's report only ever counted the days between them.
function AssignmentRow({ a }: { a: TimelineAssignment }) {
  const { t } = useTranslation()
  const end = a.leave_date ?? t('employee.timeline.ongoing')
  return (
    <Box component="li" sx={{ display: 'flex', alignItems: 'baseline', gap: 1, py: 1, borderBottom: '1px solid', borderColor: 'divider' }}>
      <Box sx={{ flex: 1, minWidth: 0 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, flexWrap: 'wrap' }}>
          <Typography variant="body2" sx={{ fontWeight: 600 }}>{a.project_name}</Typography>
          <Chip size="small" variant="outlined" label={t(`allocation.status.${a.status}`, { defaultValue: a.status })} />
        </Box>
        <Typography variant="caption" color="text.secondary">
          {a.join_date} — {end} · {t('employee.timeline.percentage', { pct: a.percentage })}
          {a.planned_leave && ` · ${t('employee.timeline.plannedLeave', { date: a.planned_leave })}`}
        </Typography>
      </Box>
    </Box>
  )
}

function PostingRow({ p }: { p: TimelinePosting }) {
  const { t } = useTranslation()
  return (
    <Box component="li" sx={{ display: 'flex', alignItems: 'baseline', gap: 1, py: 1, borderBottom: '1px solid', borderColor: 'divider' }}>
      <Box sx={{ flex: 1, minWidth: 0 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, flexWrap: 'wrap' }}>
          <Typography variant="body2" sx={{ fontWeight: 600 }}>{p.department_name}</Typography>
          {p.is_primary && <Chip size="small" color="primary" variant="outlined" label={t('employee.timeline.primary')} />}
        </Box>
        <Typography variant="caption" color="text.secondary">
          {p.from} — {p.to ?? t('employee.timeline.ongoing')}
        </Typography>
      </Box>
    </Box>
  )
}

/** Where an employee was posted and what they worked on, as the record has it — the two tabs above show only today. */
export function EmployeeTimeline({ employeeId }: Props) {
  const { t } = useTranslation()
  const { data, isError } = useQuery({
    queryKey: ['employees', employeeId, 'timeline'],
    queryFn: () => employeeApi.timeline(employeeId),
  })
  const timeline = data?.success ? data.data : undefined

  if (isError) return <Typography variant="body2" color="error">{t('employee.timeline.loadError')}</Typography>
  if (!timeline) return <Typography variant="body2" color="text.secondary">{t('common.message.loading')}</Typography>

  return (
    <>
      <DetailSection title={t('employee.timeline.postings')}>
        {timeline.postings.length === 0 ? (
          <Typography variant="body2" color="text.secondary">{t('employee.timeline.noPostings')}</Typography>
        ) : (
          <Box component="ul" data-testid="employee-timeline-postings" sx={{ listStyle: 'none', m: 0, p: 0 }}>
            {timeline.postings.map((p) => (
              <PostingRow key={`${p.department_id}-${p.from}`} p={p} />
            ))}
          </Box>
        )}
      </DetailSection>

      <DetailSection title={t('employee.timeline.assignments')}>
        {timeline.assignments.length === 0 ? (
          <Typography variant="body2" color="text.secondary">{t('employee.timeline.noAssignments')}</Typography>
        ) : (
          <Box component="ul" data-testid="employee-timeline-assignments" sx={{ listStyle: 'none', m: 0, p: 0 }}>
            {timeline.assignments.map((a) => <AssignmentRow key={a.id} a={a} />)}
          </Box>
        )}
      </DetailSection>
    </>
  )
}
