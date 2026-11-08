import { useState } from 'react'
import { Alert, Button, Input, Modal, Select } from 'antd'
import { Box, Field } from '@/ui'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { RESERVE_DIRECTIONS, RESERVE_REASONS, poolApi, type CandidateListItem } from '../api'
import { buildPoolEdit, type PoolFields } from '../poolUtils'
import { directionLabel, errorMessage, parseTags, reasonLabel } from '../utils'

interface PoolEditDialogProps {
  candidate: Pick<CandidateListItem, 'id' | 'name' | 'reserve_reason' | 'reserve_direction' | 'reserve_tags' | 'reserve_note'>
  onClose: () => void
  onSaved?: () => void
}

// Changes the reserve record of a person who is in the talent pool: the direction, the reason, the tags and the note.
// Only what was changed goes to the server, and when it was put in the pool does not move.
export function PoolEditDialog({ candidate, onClose, onSaved }: PoolEditDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const initial: PoolFields = {
    reason: candidate.reserve_reason ?? '',
    direction: candidate.reserve_direction ?? '',
    tags: Array.isArray(candidate.reserve_tags) ? candidate.reserve_tags : [],
    note: candidate.reserve_note ?? '',
  }
  const [reason, setReason] = useState(initial.reason)
  const [direction, setDirection] = useState(initial.direction)
  const [tags, setTags] = useState(initial.tags.join(', '))
  const [note, setNote] = useState(initial.note)

  const change = buildPoolEdit(initial, { reason, direction, tags: parseTags(tags), note })
  const changed = Object.keys(change).length > 0

  const mutation = useMutation({
    mutationFn: () => poolApi.edit(candidate.id, change),
    onSuccess: () => {
      for (const key of ['candidates', 'candidate-timeline']) queryClient.invalidateQueries({ queryKey: [key] })
      toast.success(t('recruit.pool.edit.saved'))
      onSaved?.()
      onClose()
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.pool.edit.failed'))),
  })

  // a value stored by an older version that the pickers do not list stays selectable
  const reasons: string[] = reason && !(RESERVE_REASONS as readonly string[]).includes(reason) ? [...RESERVE_REASONS, reason] : [...RESERVE_REASONS]
  const directions: string[] = direction && !(RESERVE_DIRECTIONS as readonly string[]).includes(direction) ? [...RESERVE_DIRECTIONS, direction] : [...RESERVE_DIRECTIONS]

  return (
    <Modal
      open
      title={t('recruit.pool.edit.title')}
      width={360}
      onCancel={() => { if (!mutation.isPending) onClose() }}
      footer={[
        <Button key="cancel" onClick={onClose} disabled={mutation.isPending}>{t('common.action.cancel')}</Button>,
        <Button key="submit" type="primary" onClick={() => mutation.mutate()} disabled={!changed || mutation.isPending}>{t('common.action.save')}</Button>,
      ]}
    >
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
        <Alert type="info" title={t('recruit.pool.edit.hint', { name: candidate.name })} />
        <Box sx={{ display: 'flex', gap: 2 }}>
          <Box sx={{ flex: 1 }}>
            <Field label={t('recruit.field.direction')}>
              <Select
                value={direction}
                onChange={(value: string) => setDirection(value)}
                options={[
                  { value: '', label: t('recruit.label.directionAny') },
                  ...directions.map((d) => ({ value: d, label: directionLabel(t, d) })),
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
                  ...reasons.map((r) => ({ value: r, label: reasonLabel(t, r) })),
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
