import { useState } from 'react'
import { Alert, Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, IconButton, TextField, Tooltip, Typography } from '@mui/material'
import { Add as AddIcon, ArrowDownward as DownIcon, ArrowUpward as UpIcon, AutoAwesome as SampleIcon, Delete as DeleteIcon } from '@mui/icons-material'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, useToast } from '@/components'
import { SAMPLE_STABILITY_TEMPLATE, teamApi, type ProjectTeam } from '../api'
import { errorMessage } from '../utils'

interface StabilityTemplateDialogProps {
  team: ProjectTeam
  onClose: () => void
}

// The question list HR goes through on the phone with a candidate of this team: edit, reorder, delete, add.
export function StabilityTemplateDialog({ team, onClose }: StabilityTemplateDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [questions, setQuestions] = useState<string[]>(team.stability_template ?? [])
  const [draft, setDraft] = useState('')
  const [confirmSample, setConfirmSample] = useState(false)

  const add = () => {
    const q = draft.trim()
    if (!q) return
    setQuestions((qs) => [...qs, q])
    setDraft('')
  }
  const move = (i: number, delta: number) =>
    setQuestions((qs) => {
      const j = i + delta
      if (j < 0 || j >= qs.length) return qs
      const next = [...qs]
      ;[next[i], next[j]] = [next[j], next[i]]
      return next
    })

  const save = useMutation({
    mutationFn: () => teamApi.update(team.id, { stability_template: questions.map((q) => q.trim()).filter(Boolean) }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['project-teams'] })
      queryClient.invalidateQueries({ queryKey: ['candidates'] })
      toast.success(t('recruit.toast.templateSaved'))
      onClose()
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.toast.saveFailed'))),
  })

  const fillSample = () => {
    if (questions.length) setConfirmSample(true)
    else setQuestions([...SAMPLE_STABILITY_TEMPLATE])
  }

  return (
    <Dialog open onClose={onClose} maxWidth="md" fullWidth>
      <DialogTitle>
        {t('recruit.dialog.stabilityTemplate')}
        <Typography variant="body2" color="text.secondary">{t('recruit.label.teamIs', { name: team.name })}</Typography>
      </DialogTitle>
      <DialogContent>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pt: 1 }}>
          <Alert severity="info">{t('recruit.dialog.stabilityTemplateHint')}</Alert>
          {questions.length === 0 && (
            <Typography variant="body2" color="text.secondary" align="center" sx={{ py: 2 }}>{t('recruit.message.noQuestions')}</Typography>
          )}
          {questions.map((q, i) => (
            // The row's position is its identity here: a question can be edited into a duplicate of another.
            <Box key={i} sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
              <Typography variant="caption" sx={{ width: 24 }}>{i + 1}.</Typography>
              <TextField
                size="small"
                fullWidth
                value={q}
                slotProps={{ htmlInput: { 'aria-label': t('recruit.label.questionN', { n: i + 1 }) } }}
                onChange={(e) => setQuestions((qs) => qs.map((x, j) => (j === i ? e.target.value : x)))}
              />
              <Tooltip title={t('recruit.action.moveUp')}>
                <span><IconButton size="small" disabled={i === 0} onClick={() => move(i, -1)} aria-label={t('recruit.action.moveUp')}><UpIcon fontSize="small" /></IconButton></span>
              </Tooltip>
              <Tooltip title={t('recruit.action.moveDown')}>
                <span><IconButton size="small" disabled={i === questions.length - 1} onClick={() => move(i, 1)} aria-label={t('recruit.action.moveDown')}><DownIcon fontSize="small" /></IconButton></span>
              </Tooltip>
              <Tooltip title={t('common.action.delete')}>
                <IconButton size="small" color="error" onClick={() => setQuestions((qs) => qs.filter((_, j) => j !== i))} aria-label={`${t('common.action.delete')} ${i + 1}`}>
                  <DeleteIcon fontSize="small" />
                </IconButton>
              </Tooltip>
            </Box>
          ))}
          <Box sx={{ display: 'flex', gap: 1 }}>
            <TextField
              size="small"
              fullWidth
              placeholder={t('recruit.placeholder.newQuestion')}
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault()
                  add()
                }
              }}
            />
            <Button variant="outlined" startIcon={<AddIcon />} onClick={add} sx={{ flexShrink: 0, whiteSpace: 'nowrap' }}>{t('common.action.add')}</Button>
          </Box>
          <Button size="small" startIcon={<SampleIcon />} sx={{ alignSelf: 'flex-start' }} onClick={fillSample}>{t('recruit.action.fillSample')}</Button>
        </Box>
      </DialogContent>
      <DialogActions sx={{ justifyContent: 'space-between' }}>
        <Typography variant="caption" color="text.secondary" sx={{ pl: 1 }}>{t('recruit.label.questionCount', { count: questions.length })}</Typography>
        <Box>
          <Button onClick={onClose} disabled={save.isPending}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={() => save.mutate()} disabled={save.isPending}>{t('recruit.action.saveTemplate')}</Button>
        </Box>
      </DialogActions>
      <ConfirmDialog
        open={confirmSample}
        title={t('recruit.dialog.replaceSample')}
        message={t('recruit.dialog.replaceSampleConfirm')}
        confirmText={t('recruit.action.replace')}
        onConfirm={() => {
          setQuestions([...SAMPLE_STABILITY_TEMPLATE])
          setConfirmSample(false)
        }}
        onCancel={() => setConfirmSample(false)}
      />
    </Dialog>
  )
}
