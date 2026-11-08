import { useMemo, useState } from 'react'
import { Alert, Button, Spin, Tag } from 'antd'
import {
  CheckSquareOutlined as RecordIcon, ClockCircleOutlined as PendingIcon, PlusOutlined as AddIcon, ProjectOutlined as JobIcon,
} from '@ant-design/icons'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, useToast } from '@/components'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'
import { interviewApi, type CandidateDetail, type Interview } from '../api'
import { groupInterviewsByJob, nextRoundNumber, type InterviewFormMode } from '../interviewUtils'
import { errorMessage, isBrokenResponse, listOf } from '../utils'
import { InterviewCard } from './InterviewCard'
import { InterviewFormDialog } from './InterviewFormDialog'
import { LoadErrorAlert } from './LoadErrorAlert'

interface InterviewPanelProps {
  candidate: CandidateDetail
  canEdit: boolean
}

type FormState = { mode: InterviewFormMode; interview?: Interview } | null

// The interview tab of a candidate: every interview, grouped by the vacancy it was for, with the dialogs to
// schedule, edit and record them. A candidate in the talent pool cannot be scheduled (activate them to a vacancy first).
export function InterviewPanel({ candidate, canEdit }: InterviewPanelProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [form, setForm] = useState<FormState>(null)
  const [deleting, setDeleting] = useState<Interview | null>(null)
  const inPool = candidate.candidate_scope === 'pool'

  const { data, isLoading, isError } = useQuery({
    queryKey: ['interviews', 'candidate', candidate.id],
    queryFn: () => interviewApi.list(candidate.id),
  })
  const interviews = useMemo(() => listOf<Interview>(data), [data])
  const loadFailed = isError || isBrokenResponse(data, 'list')
  const groups = useMemo(
    () => groupInterviewsByJob(interviews, { job_title: candidate.job_title, project_team_name: candidate.project_team_name }, t('recruit.label.noJobAttached')),
    [interviews, candidate.job_title, candidate.project_team_name, t],
  )
  const waiting = interviews.filter((i) => i.result === '待面试').length

  const remove = useMutation({
    mutationFn: (id: number) => interviewApi.remove(candidate.id, id),
    onSuccess: () => {
      setDeleting(null)
      for (const key of ['interviews', 'candidates', 'candidate-timeline']) queryClient.invalidateQueries({ queryKey: [key] })
      toast.success(t('recruit.toast.interviewDeleted'))
    },
    onError: (err) => {
      setDeleting(null)
      toast.error(errorMessage(t, err, t('recruit.toast.deleteFailed')))
    },
  })

  const open = (interview: Interview, record: boolean) => setForm({ mode: record ? 'result' : interview.result === '待面试' ? 'edit' : 'result', interview })

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, flexWrap: 'wrap' }}>
        <Text variant="subtitle1" sx={{ fontWeight: 600, display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
          <RecordIcon style={{ fontSize: 20, color: palette.primary.main }} />
          {t('recruit.label.interviewTotal', { count: interviews.length })}
          {waiting > 0 && <Tag icon={<PendingIcon />}>{t('recruit.label.interviewWaiting', { count: waiting })}</Tag>}
        </Text>
        {canEdit && !inPool && (
          <Button size="small" type="primary" icon={<AddIcon aria-hidden />} onClick={() => setForm({ mode: 'schedule' })}>{t('recruit.action.scheduleInterview')}</Button>
        )}
      </Box>
      {canEdit && inPool && <Alert type="info" title={t('recruit.message.poolNoInterview')} />}

      {isLoading && (
        <Box role="progressbar" aria-label={t('common.label.loading')} sx={{ py: 4, display: 'flex', justifyContent: 'center' }}>
          <Spin />
        </Box>
      )}
      {!isLoading && loadFailed && <LoadErrorAlert onRetry={() => queryClient.invalidateQueries({ queryKey: ['interviews'] })} />}
      {!isLoading && !loadFailed && interviews.length === 0 && (
        <Box sx={{ p: 3, textAlign: 'center', border: '1px solid', borderColor: 'divider', borderRadius: 1, bgcolor: 'background.paper' }}>
          <Text variant="body2" color="text.secondary">{t('recruit.message.noInterviews')}</Text>
        </Box>
      )}

      {!loadFailed && groups.map((g) => (
        <Box key={g.key} sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
          {groups.length > 1 && (
            <Text
              variant="caption"
              color="text.secondary"
              sx={{ display: 'flex', alignItems: 'center', gap: 0.75, pt: 1, borderBottom: 1, borderColor: 'divider', borderStyle: 'dashed', pb: 0.5 }}
            >
              <JobIcon style={{ fontSize: 14 }} />
              <b>{g.jobTitle}</b>
              {g.projectTeamName && <span>· {g.projectTeamName}</span>}
            </Text>
          )}
          {g.items.map((i) => (
            <InterviewCard
              key={i.id}
              interview={i}
              candidate={{ id: candidate.id, name: candidate.name, job_title: candidate.job_title }}
              canEdit={canEdit}
              onEdit={() => open(i, false)}
              onRecord={() => open(i, true)}
              onDelete={() => setDeleting(i)}
            />
          ))}
        </Box>
      ))}

      {form && (
        <InterviewFormDialog
          candidateId={candidate.id}
          mode={form.mode}
          interview={form.interview}
          nextRound={nextRoundNumber(interviews)}
          onClose={() => setForm(null)}
        />
      )}
      <ConfirmDialog
        open={!!deleting}
        title={t('recruit.dialog.interviewDelete')}
        message={t('recruit.dialog.interviewDeleteConfirm')}
        confirmText={t('common.action.delete')}
        confirmColor="error"
        loading={remove.isPending}
        onConfirm={() => deleting && remove.mutate(deleting.id)}
        onCancel={() => setDeleting(null)}
      />
    </Box>
  )
}
