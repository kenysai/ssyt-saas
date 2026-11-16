import { Alert, Button, Form, Input, Modal, Select } from 'antd'
import { Box } from '@/ui'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { RESERVE_DIRECTIONS, RESERVE_REASONS, poolApi, type CandidateListItem } from '../api'
import { buildPoolEdit, type PoolFields } from '../poolUtils'
import { directionLabel, errorMessage, parseTags, reasonLabel } from '../utils'
import { useFormValues } from '@/hooks/useFormValues'

interface PoolEditDialogProps {
  candidate: Pick<CandidateListItem, 'id' | 'name' | 'reserve_reason' | 'reserve_direction' | 'reserve_tags' | 'reserve_note'>
  onClose: () => void
  onSaved?: () => void
}

interface PoolEditValues {
  reason: string
  direction: string
  tags: string
  note: string
}

// A column of fields spaces its rows with its own gap, so a form item in one adds no margin of its own.
const NO_ITEM_MARGIN = { marginBottom: 0 }

// Changes the reserve record of a person who is in the talent pool: the direction, the reason, the tags and the note.
// Only what was changed goes to the server, and when it was put in the pool does not move.
export function PoolEditDialog({ candidate, onClose, onSaved }: PoolEditDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  // The fields live in the form; `initial` is what the record holds now, and the form starts at it.
  const [form] = Form.useForm<PoolEditValues>()
  const initial: PoolFields = {
    reason: candidate.reserve_reason ?? '',
    direction: candidate.reserve_direction ?? '',
    tags: Array.isArray(candidate.reserve_tags) ? candidate.reserve_tags : [],
    note: candidate.reserve_note ?? '',
  }
  const initialValues: PoolEditValues = { reason: initial.reason, direction: initial.direction, tags: initial.tags.join(', '), note: initial.note }
  // What is in the boxes now: the form's own values, told one task late, so the start answers for the first render.
  const values = useFormValues(form, initialValues)
  const changed = Object.keys(buildPoolEdit(initial, { reason: values.reason, direction: values.direction, tags: parseTags(values.tags), note: values.note })).length > 0

  const changeOf = (v: PoolEditValues): ReturnType<typeof buildPoolEdit> =>
    buildPoolEdit(initial, { reason: v.reason, direction: v.direction, tags: parseTags(v.tags), note: v.note })

  const mutation = useMutation({
    mutationFn: (v: PoolEditValues) => poolApi.edit(candidate.id, changeOf(v)),
    onSuccess: () => {
      for (const key of ['candidates', 'candidate-timeline']) queryClient.invalidateQueries({ queryKey: [key] })
      toast.success(t('recruit.pool.edit.saved'))
      onSaved?.()
      onClose()
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.pool.edit.failed'))),
  })

  // a value stored by an older version that the pickers do not list stays selectable
  const reasons: string[] = values.reason && !(RESERVE_REASONS as readonly string[]).includes(values.reason) ? [...RESERVE_REASONS, values.reason] : [...RESERVE_REASONS]
  const directions: string[] = values.direction && !(RESERVE_DIRECTIONS as readonly string[]).includes(values.direction) ? [...RESERVE_DIRECTIONS, values.direction] : [...RESERVE_DIRECTIONS]

  return (
    <Modal
      open
      title={t('recruit.pool.edit.title')}
      width={360}
      onCancel={() => { if (!mutation.isPending) onClose() }}
      footer={[
        <Button key="cancel" onClick={onClose} disabled={mutation.isPending}>{t('common.action.cancel')}</Button>,
        <Button key="submit" type="primary" onClick={() => form.submit()} disabled={!changed || mutation.isPending}>{t('common.action.save')}</Button>,
      ]}
    >
      <Form form={form} layout="vertical" onFinish={(v) => mutation.mutate(v)} initialValues={initialValues}>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Alert type="info" title={t('recruit.pool.edit.hint', { name: candidate.name })} />
          <Box sx={{ display: 'flex', gap: 2 }}>
            <Box sx={{ flex: 1 }}>
              <Form.Item name="direction" label={t('recruit.field.direction')} style={NO_ITEM_MARGIN}>
                <Select
                  options={[
                    { value: '', label: t('recruit.label.directionAny') },
                    ...directions.map((d) => ({ value: d, label: directionLabel(t, d) })),
                  ]}
                />
              </Form.Item>
            </Box>
            <Box sx={{ flex: 1 }}>
              <Form.Item name="reason" label={t('recruit.field.reserveReason')} style={NO_ITEM_MARGIN}>
                <Select
                  options={[
                    { value: '', label: t('recruit.label.reasonUnset') },
                    ...reasons.map((r) => ({ value: r, label: reasonLabel(t, r) })),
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
