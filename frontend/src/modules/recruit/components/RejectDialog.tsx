import { useState } from 'react'
import {
  Box, Button, Checkbox, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, TextField, ToggleButton, ToggleButtonGroup, Typography,
} from '@mui/material'
import { useTranslation } from 'react-i18next'
import { REJECTION_REASONS, REJECTION_REASON_OTHER } from '../api'
import { reasonLabel } from '../utils'

interface RejectDialogProps {
  busy?: boolean
  onClose: () => void
  onConfirm: (reason: string, note: string, alsoToPool: boolean) => void
}

// Marking a candidate rejected needs one of the eight reasons; "other" also needs a note. It can also put the
// candidate into the talent pool at the same time.
export function RejectDialog({ busy, onClose, onConfirm }: RejectDialogProps) {
  const { t } = useTranslation()
  const [reason, setReason] = useState('')
  const [note, setNote] = useState('')
  const [toPool, setToPool] = useState(false)
  const noteRequired = reason === REJECTION_REASON_OTHER
  const noteMissing = noteRequired && !note.trim()
  const canSubmit = !!reason && !noteMissing

  return (
    <Dialog open onClose={busy ? undefined : onClose} maxWidth="xs" fullWidth>
      <DialogTitle>{t('recruit.dialog.reject')}</DialogTitle>
      <DialogContent>
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Box>
            <Typography variant="body2" sx={{ mb: 1 }}>
              {t('recruit.field.rejectReason')} <span aria-hidden>*</span>
            </Typography>
            <ToggleButtonGroup
              exclusive
              value={reason}
              onChange={(_, v: string | null) => v && setReason(v)}
              aria-label={t('recruit.field.rejectReason')}
              sx={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 1, '& .MuiToggleButton-root': { border: 1, borderColor: 'divider', borderRadius: 1, justifyContent: 'flex-start' } }}
            >
              {REJECTION_REASONS.map((r) => (
                <ToggleButton key={r} value={r} color="error" size="small">{reasonLabel(t, r)}</ToggleButton>
              ))}
            </ToggleButtonGroup>
          </Box>
          <TextField
            label={t('recruit.field.rejectNote')}
            required={noteRequired}
            multiline
            minRows={2}
            fullWidth
            value={note}
            error={noteMissing}
            helperText={noteMissing ? t('recruit.warning.rejectNoteRequired') : undefined}
            placeholder={t(noteRequired ? 'recruit.placeholder.rejectNoteRequired' : 'recruit.placeholder.rejectNote')}
            onChange={(e) => setNote(e.target.value)}
          />
          <FormControlLabel
            control={<Checkbox checked={toPool} onChange={(e) => setToPool(e.target.checked)} />}
            label={<Typography variant="body2">{t('recruit.label.alsoToPool')}</Typography>}
          />
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={busy}>{t('common.action.cancel')}</Button>
        <Button color="error" variant="contained" disabled={!canSubmit || busy} onClick={() => onConfirm(reason, note.trim(), toPool)}>
          {t('recruit.action.confirmReject')}
        </Button>
      </DialogActions>
    </Dialog>
  )
}
