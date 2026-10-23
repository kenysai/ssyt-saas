import { useState } from 'react'
import { Alert, Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, MenuItem, TextField } from '@mui/material'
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
    <Dialog open onClose={mutation.isPending ? undefined : onClose} maxWidth="xs" fullWidth>
      <DialogTitle>{t('recruit.pool.edit.title')}</DialogTitle>
      <DialogContent>
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Alert severity="info">{t('recruit.pool.edit.hint', { name: candidate.name })}</Alert>
          <Box sx={{ display: 'flex', gap: 2 }}>
            <TextField select fullWidth label={t('recruit.field.direction')} value={direction} onChange={(e) => setDirection(e.target.value)}>
              <MenuItem value="">{t('recruit.label.directionAny')}</MenuItem>
              {directions.map((d) => <MenuItem key={d} value={d}>{directionLabel(t, d)}</MenuItem>)}
            </TextField>
            <TextField select fullWidth label={t('recruit.field.reserveReason')} value={reason} onChange={(e) => setReason(e.target.value)}>
              <MenuItem value="">{t('recruit.label.reasonUnset')}</MenuItem>
              {reasons.map((r) => <MenuItem key={r} value={r}>{reasonLabel(t, r)}</MenuItem>)}
            </TextField>
          </Box>
          <TextField label={t('recruit.field.tags')} placeholder={t('recruit.placeholder.tags')} fullWidth value={tags} onChange={(e) => setTags(e.target.value)} />
          <TextField label={t('recruit.field.poolNote')} multiline minRows={2} fullWidth value={note} onChange={(e) => setNote(e.target.value)} />
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={mutation.isPending}>{t('common.action.cancel')}</Button>
        <Button variant="contained" onClick={() => mutation.mutate()} disabled={!changed || mutation.isPending}>{t('common.action.save')}</Button>
      </DialogActions>
    </Dialog>
  )
}
