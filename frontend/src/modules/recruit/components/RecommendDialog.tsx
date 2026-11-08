import { useMemo, useState } from 'react'
import { Alert, Button, Input, Modal } from 'antd'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Trans, useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { Box, Field, Text } from '@/ui'
import { candidateApi, jobApi, type CandidateDetail, type Job } from '../api'
import { errorMessage, listOf } from '../utils'

interface RecommendDialogProps {
  candidate: CandidateDetail
  onClose: () => void
  onSaved?: () => void
}

// One row of the vacancy list, chosen or not; the chosen one keeps the highlight the list had.
const rowSx = (selected: boolean) => ({
  px: 2,
  py: 1,
  cursor: 'pointer',
  bgcolor: selected ? 'rgba(79, 70, 229, 0.10)' : 'transparent',
  '&:hover': { bgcolor: selected ? 'rgba(79, 70, 229, 0.14)' : 'rgba(0, 0, 0, 0.04)' },
})

// Moves a rejected candidate, or one from the talent pool, to another vacancy that is still hiring; the status
// goes back to "review".
export function RecommendDialog({ candidate, onClose, onSaved }: RecommendDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const activating = candidate.candidate_scope === 'pool'
  const [query, setQuery] = useState('')
  const [picked, setPicked] = useState<Job | null>(null)
  const [note, setNote] = useState('')

  const { data, isLoading } = useQuery({ queryKey: ['jobs', 'open'], queryFn: () => jobApi.list({ status: '招聘中' }) })
  const jobs = useMemo(() => {
    const q = query.trim().toLowerCase()
    return listOf<Job>(data)
      .filter((j) => !candidate.job_id || j.id !== candidate.job_id)
      .filter((j) => !q || [j.title, j.project_team_name, j.base_location].some((s) => (s || '').toLowerCase().includes(q)))
  }, [data, query, candidate.job_id])

  const mutation = useMutation({
    mutationFn: () => candidateApi.recommend(candidate.id, { job_id: picked!.id, note: note.trim() || undefined }),
    onSuccess: () => {
      for (const key of ['candidates', 'jobs', 'project-teams', 'candidate-timeline']) queryClient.invalidateQueries({ queryKey: [key] })
      toast.success(t(activating ? 'recruit.toast.activateSuccess' : 'recruit.toast.recommendSuccess'))
      onSaved?.()
      onClose()
    },
    onError: (err) => toast.error(errorMessage(t, err, t(activating ? 'recruit.toast.activateFailed' : 'recruit.toast.recommendFailed'))),
  })

  return (
    <Modal
      open
      title={t(activating ? 'recruit.dialog.activate' : 'recruit.dialog.recommend')}
      width={640}
      onCancel={mutation.isPending ? undefined : onClose}
      footer={[
        <Button key="cancel" onClick={onClose} disabled={mutation.isPending}>{t('common.action.cancel')}</Button>,
        <Button key="ok" type="primary" onClick={() => mutation.mutate()} disabled={!picked || mutation.isPending}>
          {t(activating ? 'recruit.action.activate' : 'recruit.action.recommend')}
        </Button>,
      ]}
    >
      <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
        <Alert
          type="info"
          showIcon
          title={activating ? (
            t('recruit.dialog.activateHint')
          ) : (
            <Trans
              i18nKey="recruit.dialog.recommendHint"
              values={{ job: candidate.job_title || '—', team: candidate.project_team_name ? `（${candidate.project_team_name}）` : '' }}
              components={{ b: <b /> }}
            />
          )}
        />
        <Field label={t('recruit.filter.searchJob')}>
          <Input autoFocus value={query} onChange={(e) => setQuery(e.target.value)} />
        </Field>
        {/* One of these vacancies is the one: the rows are the choices, the chosen row is marked. */}
        <Box
          role="radiogroup"
          aria-label={t('recruit.filter.searchJob')}
          sx={{ maxHeight: 260, overflow: 'auto', border: '1px solid', borderColor: 'divider', borderRadius: '6px', py: 0 }}
        >
          {isLoading && <Text sx={{ p: 2 }} color="text.secondary">{t('common.message.loading')}</Text>}
          {!isLoading && jobs.length === 0 && (
            <Text sx={{ p: 2 }} color="text.secondary" align="center">{t('recruit.message.noOpenJob')}</Text>
          )}
          {jobs.map((j) => (
            <Box
              key={j.id}
              role="radio"
              tabIndex={0}
              aria-checked={picked?.id === j.id}
              aria-label={j.title}
              sx={rowSx(picked?.id === j.id)}
              onClick={() => setPicked(j)}
              onKeyDown={(event) => {
                if (event.key !== 'Enter' && event.key !== ' ') return
                event.preventDefault()
                setPicked(j)
              }}
            >
              <Text variant="body2">{j.title}</Text>
              <Text variant="caption" color="text.secondary" sx={{ display: 'block' }}>
                {`${j.project_team_name || '—'} · ${j.base_location || '—'} · ${j.department || '—'}`}
              </Text>
            </Box>
          ))}
        </Box>
        <Field label={t('recruit.field.recommendNote')}>
          <Input.TextArea
            autoSize={{ minRows: 2 }}
            placeholder={t('recruit.placeholder.recommendNote')}
            value={note}
            onChange={(e) => setNote(e.target.value)}
          />
        </Field>
        {picked && (
          <Alert
            type="warning"
            showIcon
            title={t(activating ? 'recruit.label.willActivateTo' : 'recruit.label.willRecommendTo', { job: picked.title, team: picked.project_team_name || '—' })}
          />
        )}
      </Box>
    </Modal>
  )
}
