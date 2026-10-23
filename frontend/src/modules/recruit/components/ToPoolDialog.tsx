import { useState } from 'react'
import { Alert, Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, MenuItem, TextField } from '@mui/material'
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
    <Dialog open onClose={mutation.isPending ? undefined : onClose} maxWidth="xs" fullWidth>
      <DialogTitle>{t('recruit.dialog.toPool')}</DialogTitle>
      <DialogContent>
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Alert severity="info">{t('recruit.dialog.toPoolHint', { name: candidate.name })}</Alert>
          {waiting > 0 && <Alert severity="warning">{t('recruit.pool.toPool.waitingInterviews', { count: waiting })}</Alert>}
          <Box sx={{ display: 'flex', gap: 2 }}>
            <TextField select fullWidth label={t('recruit.field.direction')} value={direction} onChange={(e) => setDirection(e.target.value)}>
              <MenuItem value="">{t('recruit.label.directionAny')}</MenuItem>
              {RESERVE_DIRECTIONS.map((d) => <MenuItem key={d} value={d}>{directionLabel(t, d)}</MenuItem>)}
            </TextField>
            <TextField select fullWidth label={t('recruit.field.reserveReason')} value={reason} onChange={(e) => setReason(e.target.value)}>
              <MenuItem value="">{t('recruit.label.reasonUnset')}</MenuItem>
              {RESERVE_REASONS.map((r) => <MenuItem key={r} value={r}>{reasonLabel(t, r)}</MenuItem>)}
            </TextField>
          </Box>
          <TextField label={t('recruit.field.tags')} placeholder={t('recruit.placeholder.tags')} fullWidth value={tags} onChange={(e) => setTags(e.target.value)} />
          <TextField label={t('recruit.field.poolNote')} multiline minRows={2} fullWidth value={note} onChange={(e) => setNote(e.target.value)} />
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={mutation.isPending}>{t('common.action.cancel')}</Button>
        <Button variant="contained" onClick={() => mutation.mutate()} disabled={mutation.isPending}>{t('recruit.action.toPool')}</Button>
      </DialogActions>
    </Dialog>
  )
}
