import { useState } from 'react'
import { Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, Grid, MenuItem, TextField } from '@mui/material'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { SOURCES, candidateApi, jobApi, type CandidateDetail, type Job } from '../api'
import { errorMessage, listOf, sourceLabel } from '../utils'

interface CandidateFormDialogProps {
  // The candidate being edited; absent when a new one is entered by hand.
  candidate?: CandidateDetail
  onClose: () => void
  onSaved?: (candidate: CandidateDetail) => void
}

const toNumber = (s: string): number | null => (s.trim() === '' || Number.isNaN(Number(s)) ? null : Number(s))

export function CandidateFormDialog({ candidate, onClose, onSaved }: CandidateFormDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const editing = !!candidate
  const [form, setForm] = useState({
    name: candidate?.name ?? '',
    phone: candidate?.phone ?? '',
    email: candidate?.email ?? '',
    base_city: candidate?.base_city ?? '',
    job_id: candidate?.job_id ? String(candidate.job_id) : '',
    age: candidate?.age != null ? String(candidate.age) : '',
    years_of_experience: candidate?.years_of_experience != null ? String(candidate.years_of_experience) : '',
    expected_salary: candidate?.expected_salary ?? '',
    source: candidate?.source ?? '',
    resume_text: '',
  })
  const set = (patch: Partial<typeof form>) => setForm((f) => ({ ...f, ...patch }))

  // Only a vacancy that is still hiring can be picked; the one the candidate already has stays in the list.
  const { data: jobsRes } = useQuery({ queryKey: ['jobs', 'open'], queryFn: () => jobApi.list({ status: '招聘中' }) })
  const jobs = listOf<Job>(jobsRes)
  const currentMissing = candidate?.job_id && !jobs.some((j) => j.id === candidate.job_id)
  // A candidate in the talent pool has no vacancy: it gets one by being activated, not by editing.
  const jobLocked = candidate?.candidate_scope === 'pool'
  // A source typed by hand (older records) stays selectable.
  const sources: string[] = [...SOURCES]
  if (form.source && !sources.includes(form.source)) sources.push(form.source)

  const mutation = useMutation({
    mutationFn: async () => {
      const common = {
        name: form.name.trim(),
        phone: form.phone.trim(),
        email: form.email.trim() || null,
        base_city: form.base_city.trim() || '未知',
        age: toNumber(form.age),
        years_of_experience: toNumber(form.years_of_experience),
        expected_salary: form.expected_salary.trim(),
        source: form.source.trim(),
      }
      const jobId = form.job_id ? Number(form.job_id) : null
      if (candidate) {
        return candidateApi.update(candidate.id, { ...common, ...(jobLocked ? {} : { job_id: jobId }) })
      }
      return candidateApi.create({ ...common, email: common.email ?? undefined, job_id: jobId, resume_text: form.resume_text.trim() })
    },
    onSuccess: (res) => {
      queryClient.invalidateQueries({ queryKey: ['candidates'] })
      queryClient.invalidateQueries({ queryKey: ['jobs'] })
      queryClient.invalidateQueries({ queryKey: ['project-teams'] })
      queryClient.invalidateQueries({ queryKey: ['candidate-timeline'] })
      toast.success(t(editing ? 'recruit.toast.updateSuccess' : 'recruit.toast.createSuccess'))
      onSaved?.(res.data)
      onClose()
    },
    onError: (err) => toast.error(errorMessage(t, err, t(editing ? 'recruit.toast.updateFailed' : 'recruit.toast.createFailed'))),
  })

  const submit = () => {
    if (!form.name.trim()) return toast.error(t('recruit.message.nameRequired'))
    if (!form.phone.trim()) return toast.error(t('recruit.message.phoneRequired'))
    if (!editing && !form.resume_text.trim()) return toast.error(t('recruit.message.resumeTextRequired'))
    mutation.mutate()
  }

  return (
    <Dialog open onClose={onClose} maxWidth="sm" fullWidth>
      <DialogTitle>{t(editing ? 'recruit.dialog.editCandidate' : 'recruit.dialog.createCandidate')}</DialogTitle>
      <DialogContent>
        <Box sx={{ pt: 1 }}>
          <Grid container spacing={2}>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField label={t('recruit.field.name')} required fullWidth value={form.name} onChange={(e) => set({ name: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField label={t('recruit.field.phone')} required fullWidth value={form.phone} onChange={(e) => set({ phone: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField label={t('recruit.field.email')} fullWidth value={form.email} onChange={(e) => set({ email: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField label={t('recruit.field.base_city')} fullWidth value={form.base_city} onChange={(e) => set({ base_city: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12 }}>
              <TextField
                select
                label={t('recruit.field.job_id')}
                fullWidth
                disabled={jobLocked}
                helperText={jobLocked ? t('recruit.message.poolJobLocked') : undefined}
                value={form.job_id}
                onChange={(e) => set({ job_id: e.target.value })}
              >
                <MenuItem value="">{t('recruit.label.noJob')}</MenuItem>
                {currentMissing && candidate && <MenuItem value={String(candidate.job_id)}>{candidate.job_title}</MenuItem>}
                {jobs.map((j) => (
                  <MenuItem key={j.id} value={String(j.id)}>
                    {`${j.project_team_name} - ${j.title}`}
                  </MenuItem>
                ))}
              </TextField>
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField label={t('recruit.field.age')} type="number" fullWidth value={form.age} onChange={(e) => set({ age: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField
                label={t('recruit.field.years_of_experience')}
                type="number"
                fullWidth
                value={form.years_of_experience}
                onChange={(e) => set({ years_of_experience: e.target.value })}
              />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField
                label={t('recruit.field.expected_salary')}
                placeholder={t('recruit.placeholder.expectedSalary')}
                fullWidth
                value={form.expected_salary}
                onChange={(e) => set({ expected_salary: e.target.value })}
              />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField select label={t('recruit.field.source')} fullWidth value={form.source} onChange={(e) => set({ source: e.target.value })}>
                <MenuItem value="">{t('common.option.none')}</MenuItem>
                {sources.map((s) => (
                  <MenuItem key={s} value={s}>{sourceLabel(t, s)}</MenuItem>
                ))}
              </TextField>
            </Grid>
            {!editing && (
              <Grid size={{ xs: 12 }}>
                <TextField
                  label={t('recruit.field.resume_text')}
                  required
                  multiline
                  minRows={6}
                  maxRows={14}
                  fullWidth
                  placeholder={t('recruit.placeholder.resumeText')}
                  value={form.resume_text}
                  onChange={(e) => set({ resume_text: e.target.value })}
                />
              </Grid>
            )}
          </Grid>
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={mutation.isPending}>{t('common.action.cancel')}</Button>
        <Button variant="contained" onClick={submit} disabled={mutation.isPending}>
          {t(editing ? 'common.action.save' : 'common.action.create')}
        </Button>
      </DialogActions>
    </Dialog>
  )
}
