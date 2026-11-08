import { useState } from 'react'
import { Alert, Button, Input, Modal, Select } from 'antd'
import { Box, Field } from '@/ui'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { RESERVE_DIRECTIONS, RESERVE_REASONS, candidateApi, interviewApi, type CandidateListItem, type Interview } from '../api'
import { directionLabel, errorMessage, listOf, parseTags, reasonLabel } from '../utils'

interface ToPoolDialogProps {
  candidate: Pick<CandidateListItem, 'id' | 'name'>
  onClose: () => void
  onSaved?: () => void
}

// Puts a candidate into the talent pool: out of the hiring pipeline, status and history kept.
export function ToPoolDialog({ candidate, onClose, onSaved }: ToPoolDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [reason, setReason] = useState('')
  const [direction, setDirection] = useState('')
  const [tags, setTags] = useState('')
  const [note, setNote] = useState('')

  // Interviews already booked stay on the calendar after the person is put in the pool (their feedback links keep
  // working); the dialog says how many there are. When they cannot be read the note is left out: it is only a hint.
  const { data: interviewsRes } = useQuery({ queryKey: ['interviews', 'candidate', candidate.id], queryFn: () => interviewApi.list(candidate.id) })
  const waiting = listOf<Interview>(interviewsRes).filter((i) => i.result === '待面试').length

  const mutation = useMutation({
    mutationFn: () => candidateApi.toPool(candidate.id, { reason, direction, tags: parseTags(tags), note: note.trim() }),
    onSuccess: () => {
      for (const key of ['candidates', 'jobs', 'project-teams', 'candidate-timeline']) queryClient.invalidateQueries({ queryKey: [key] })
      toast.success(t('recruit.toast.poolSuccess'))
      onSaved?.()
      onClose()
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.toast.poolFailed'))),
  })

  return (
    <Modal
      open
      title={t('recruit.dialog.toPool')}
      width={360}
      onCancel={() => { if (!mutation.isPending) onClose() }}
      footer={[
        <Button key="cancel" onClick={onClose} disabled={mutation.isPending}>{t('common.action.cancel')}</Button>,
        <Button key="submit" type="primary" onClick={() => mutation.mutate()} disabled={mutation.isPending}>{t('recruit.action.toPool')}</Button>,
      ]}
    >
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
        <Alert type="info" title={t('recruit.dialog.toPoolHint', { name: candidate.name })} />
        {waiting > 0 && <Alert type="warning" title={t('recruit.pool.toPool.waitingInterviews', { count: waiting })} />}
        <Box sx={{ display: 'flex', gap: 2 }}>
          <Box sx={{ flex: 1 }}>
            <Field label={t('recruit.field.direction')}>
              <Select
                value={direction}
                onChange={(value: string) => setDirection(value)}
                options={[
                  { value: '', label: t('recruit.label.directionAny') },
                  ...RESERVE_DIRECTIONS.map((d) => ({ value: d, label: directionLabel(t, d) })),
                ]}
              />
            </Field>
          </Box>
          <Box sx={{ flex: 1 }}>
            <Field label={t('recruit.field.reserveReason')}>
              <Select
                value={reason}
                onChange={(value: string) => setReason(value)}
                options={[
                  { value: '', label: t('recruit.label.reasonUnset') },
                  ...RESERVE_REASONS.map((r) => ({ value: r, label: reasonLabel(t, r) })),
                ]}
              />
            </Field>
          </Box>
        </Box>
        <Field label={t('recruit.field.tags')}>
          <Input placeholder={t('recruit.placeholder.tags')} value={tags} onChange={(e) => setTags(e.target.value)} />
        </Field>
        <Field label={t('recruit.field.poolNote')}>
          <Input.TextArea autoSize={{ minRows: 2, maxRows: 6 }} value={note} onChange={(e) => setNote(e.target.value)} />
        </Field>
      </Box>
    </Modal>
  )
}
