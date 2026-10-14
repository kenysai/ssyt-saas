import { useMemo, useState } from 'react'
import { Alert, Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, List, ListItemButton, ListItemText, TextField, Typography } from '@mui/material'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Trans, useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { candidateApi, jobApi, type CandidateDetail, type Job } from '../api'
import { errorMessage, listOf } from '../utils'

interface RecommendDialogProps {
  candidate: CandidateDetail
  onClose: () => void
  onSaved?: () => void
}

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
    <Dialog open onClose={mutation.isPending ? undefined : onClose} maxWidth="sm" fullWidth>
      <DialogTitle>{t(activating ? 'recruit.dialog.activate' : 'recruit.dialog.recommend')}</DialogTitle>
      <DialogContent>
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Alert severity="info">
            {activating ? (
              t('recruit.dialog.activateHint')
            ) : (
              <Trans
                i18nKey="recruit.dialog.recommendHint"
                values={{ job: candidate.job_title || '—', team: candidate.project_team_name ? `（${candidate.project_team_name}）` : '' }}
                components={{ b: <b /> }}
              />
            )}
          </Alert>
          <TextField autoFocus label={t('recruit.filter.searchJob')} fullWidth value={query} onChange={(e) => setQuery(e.target.value)} />
          <List dense sx={{ maxHeight: 260, overflow: 'auto', border: 1, borderColor: 'divider', borderRadius: 1, py: 0 }}>
            {isLoading && <Typography sx={{ p: 2 }} color="text.secondary">{t('common.message.loading')}</Typography>}
            {!isLoading && jobs.length === 0 && (
              <Typography sx={{ p: 2 }} color="text.secondary" align="center">{t('recruit.message.noOpenJob')}</Typography>
            )}
            {jobs.map((j) => (
              <ListItemButton key={j.id} selected={picked?.id === j.id} onClick={() => setPicked(j)}>
                <ListItemText
                  primary={j.title}
                  secondary={`${j.project_team_name || '—'} · ${j.base_location || '—'} · ${j.department || '—'}`}
                />
              </ListItemButton>
            ))}
          </List>
          <TextField
            label={t('recruit.field.recommendNote')}
            placeholder={t('recruit.placeholder.recommendNote')}
            multiline
            minRows={2}
            fullWidth
            value={note}
            onChange={(e) => setNote(e.target.value)}
          />
          {picked && (
            <Alert severity="warning">
              {t(activating ? 'recruit.label.willActivateTo' : 'recruit.label.willRecommendTo', { job: picked.title, team: picked.project_team_name || '—' })}
            </Alert>
          )}
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={mutation.isPending}>{t('common.action.cancel')}</Button>
        <Button variant="contained" onClick={() => mutation.mutate()} disabled={!picked || mutation.isPending}>
          {t(activating ? 'recruit.action.activate' : 'recruit.action.recommend')}
        </Button>
      </DialogActions>
    </Dialog>
  )
}
