import { useMemo, useState } from 'react'
import { Alert, Button, Form, Input, Modal } from 'antd'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Trans, useTranslation } from 'react-i18next'
import { useToast, cityLabel } from '@/components'
import { Box, Loading, Text } from '@/ui'
import { candidateApi, jobApi, type CandidateDetail, type Job } from '../api'
import { errorMessage, listOf } from '../utils'

interface RecommendDialogProps {
  candidate: CandidateDetail
  onClose: () => void
  onSaved?: () => void
}

interface RecommendValues {
  query: string
  note: string
}

// A column of fields spaces its rows with its own gap, so a form item in one adds no margin of its own.
const NO_ITEM_MARGIN = { marginBottom: 0 }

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
  const [form] = Form.useForm<RecommendValues>()
  const [picked, setPicked] = useState<Job | null>(null)
  // The search box and the note live in the form; the list below is narrowed by what is typed in the box.
  const query = Form.useWatch('query', form) ?? ''

  const { data, isLoading } = useQuery({ queryKey: ['jobs', 'open'], queryFn: () => jobApi.list({ status: '招聘中' }) })
  const jobs = useMemo(() => {
    const q = query.trim().toLowerCase()
    return listOf<Job>(data)
      .filter((j) => !candidate.job_id || j.id !== candidate.job_id)
      .filter((j) => !q || [j.title, j.project_team_name, cityLabel(j.district_name, j.district_name_en, j.base_location)].some((s) => (s || '').toLowerCase().includes(q)))
  }, [data, query, candidate.job_id])

  const mutation = useMutation({
    mutationFn: (values: RecommendValues) => candidateApi.recommend(candidate.id, { job_id: picked!.id, note: values.note.trim() || undefined }),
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
        <Button key="ok" type="primary" onClick={() => form.submit()} disabled={!picked || mutation.isPending}>
          {t(activating ? 'recruit.action.activate' : 'recruit.action.recommend')}
        </Button>,
      ]}
    >
      <Form form={form} layout="vertical" onFinish={(values) => mutation.mutate(values)} initialValues={{ query: '', note: '' }}>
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
          <Form.Item name="query" label={t('recruit.filter.searchJob')} style={NO_ITEM_MARGIN}>
            <Input autoFocus />
          </Form.Item>
          {/* One of these vacancies is the one: the rows are the choices, the chosen row is marked. */}
          <Box
            role="radiogroup"
            aria-label={t('recruit.filter.searchJob')}
            sx={{ maxHeight: 260, overflow: 'auto', border: '1px solid', borderColor: 'divider', borderRadius: '6px', py: 0 }}
          >
            {isLoading && <Loading size="small" />}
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
                  {`${j.project_team_name || '—'} · ${cityLabel(j.district_name, j.district_name_en, j.base_location) || '—'} · ${j.department || '—'}`}
                </Text>
              </Box>
            ))}
          </Box>
          <Form.Item name="note" label={t('recruit.field.recommendNote')} style={NO_ITEM_MARGIN}>
            <Input.TextArea
              autoSize={{ minRows: 2 }}
              placeholder={t('recruit.placeholder.recommendNote')}
            />
          </Form.Item>
          {picked && (
            <Alert
              type="warning"
              showIcon
              title={t(activating ? 'recruit.label.willActivateTo' : 'recruit.label.willRecommendTo', { job: picked.title, team: picked.project_team_name || '—' })}
            />
          )}
        </Box>
      </Form>
    </Modal>
  )
}
