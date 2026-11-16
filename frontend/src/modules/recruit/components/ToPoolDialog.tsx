import { Alert, Button, Form, Input, Modal, Select } from 'antd'
import { Box } from '@/ui'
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

interface ToPoolValues {
  reason: string
  direction: string
  tags: string
  note: string
}

const EMPTY: ToPoolValues = { reason: '', direction: '', tags: '', note: '' }

// A column of fields spaces its rows with its own gap, so a form item in one adds no margin of its own.
const NO_ITEM_MARGIN = { marginBottom: 0 }

// Puts a candidate into the talent pool: out of the hiring pipeline, status and history kept.
export function ToPoolDialog({ candidate, onClose, onSaved }: ToPoolDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  // The fields live in the form: it holds the direction, the reason, the tags and the note.
  const [form] = Form.useForm<ToPoolValues>()

  // Interviews already booked stay on the calendar after the person is put in the pool (their feedback links keep
  // working); the dialog says how many there are. When they cannot be read the note is left out: it is only a hint.
  const { data: interviewsRes } = useQuery({ queryKey: ['interviews', 'candidate', candidate.id], queryFn: () => interviewApi.list(candidate.id) })
  const waiting = listOf<Interview>(interviewsRes).filter((i) => i.result === '待面试').length

  const mutation = useMutation({
    mutationFn: (values: ToPoolValues) => candidateApi.toPool(candidate.id, {
      reason: values.reason,
      direction: values.direction,
      tags: parseTags(values.tags),
      note: values.note.trim(),
    }),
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
        <Button key="submit" type="primary" onClick={() => form.submit()} disabled={mutation.isPending}>{t('recruit.action.toPool')}</Button>,
      ]}
    >
      <Form form={form} layout="vertical" onFinish={(values) => mutation.mutate(values)} initialValues={EMPTY}>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Alert type="info" title={t('recruit.dialog.toPoolHint', { name: candidate.name })} />
          {waiting > 0 && <Alert type="warning" title={t('recruit.pool.toPool.waitingInterviews', { count: waiting })} />}
          <Box sx={{ display: 'flex', gap: 2 }}>
            <Box sx={{ flex: 1 }}>
              <Form.Item name="direction" label={t('recruit.field.direction')} style={NO_ITEM_MARGIN}>
                <Select
                  options={[
                    { value: '', label: t('recruit.label.directionAny') },
                    ...RESERVE_DIRECTIONS.map((d) => ({ value: d, label: directionLabel(t, d) })),
                  ]}
                />
              </Form.Item>
            </Box>
            <Box sx={{ flex: 1 }}>
              <Form.Item name="reason" label={t('recruit.field.reserveReason')} style={NO_ITEM_MARGIN}>
                <Select
                  options={[
                    { value: '', label: t('recruit.label.reasonUnset') },
                    ...RESERVE_REASONS.map((r) => ({ value: r, label: reasonLabel(t, r) })),
                  ]}
                />
              </Form.Item>
            </Box>
          </Box>
          <Form.Item name="tags" label={t('recruit.field.tags')} style={NO_ITEM_MARGIN}>
            <Input placeholder={t('recruit.placeholder.tags')} />
          </Form.Item>
          <Form.Item name="note" label={t('recruit.field.poolNote')} style={NO_ITEM_MARGIN}>
            <Input.TextArea autoSize={{ minRows: 2, maxRows: 6 }} />
          </Form.Item>
        </Box>
      </Form>
    </Modal>
  )
}
