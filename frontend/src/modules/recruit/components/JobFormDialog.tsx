import { useState } from 'react'
import { Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, Grid, MenuItem, TextField, Typography } from '@mui/material'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { InfoHint, useToast } from '@/components'
import { JOB_STATUSES, jobApi, teamApi, type Job, type JobStatus, type ProjectTeam } from '../api'
import { errorMessage, jobStatusLabel, listOf } from '../utils'

interface JobFormDialogProps {
  job?: Job // absent: a new vacancy
  defaultTeamId?: number
  defaultTitle?: string
  onClose: () => void
}

const toNumber = (s: string): number | null => (s.trim() === '' ? null : Number(s))

export function JobFormDialog({ job, defaultTeamId, defaultTitle, onClose }: JobFormDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [form, setForm] = useState({
    title: job?.title ?? defaultTitle ?? '',
    department: job?.department ?? '技术中心',
    project_team_id: job ? String(job.project_team_id) : defaultTeamId ? String(defaultTeamId) : '',
    base_location: job?.base_location ?? '',
    status: (job?.status ?? '招聘中') as JobStatus,
    headcount: String(job?.headcount ?? 1),
    salary_min: job?.salary_min != null ? String(job.salary_min) : '',
    salary_max: job?.salary_max != null ? String(job.salary_max) : '',
    job_description: job?.job_description ?? '',
  })
  const set = (patch: Partial<typeof form>) => setForm((f) => ({ ...f, ...patch }))

  const { data } = useQuery({ queryKey: ['project-teams'], queryFn: teamApi.list })
  const teams = listOf<ProjectTeam>(data)

  const mutation = useMutation({
    mutationFn: () => {
      const body = {
        title: form.title.trim(),
        department: form.department.trim(),
        project_team_id: Number(form.project_team_id),
        base_location: form.base_location.trim(),
        job_description: form.job_description,
        status: form.status,
        headcount: Math.max(1, Number(form.headcount) || 1),
        salary_min: toNumber(form.salary_min),
        salary_max: toNumber(form.salary_max),
      }
      return job ? jobApi.update(job.id, body) : jobApi.create(body)
    },
    onSuccess: () => {
      for (const key of ['jobs', 'project-teams', 'candidates']) queryClient.invalidateQueries({ queryKey: [key] })
      toast.success(t(job ? 'recruit.toast.jobUpdated' : 'recruit.toast.jobCreated'))
      onClose()
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.toast.saveFailed'))),
  })

  const submit = () => {
    if (!form.title.trim()) return toast.error(t('recruit.message.jobTitleRequired'))
    if (!form.project_team_id) return toast.error(t('recruit.message.teamRequired'))
    if (!form.base_location.trim()) return toast.error(t('recruit.message.baseRequired'))
    const lo = toNumber(form.salary_min)
    const hi = toNumber(form.salary_max)
    if (lo != null && hi != null && lo > hi) return toast.error(t('recruit.message.salaryRange'))
    mutation.mutate()
  }

  return (
    <Dialog open onClose={onClose} maxWidth="md" fullWidth>
      <DialogTitle>{t(job ? 'recruit.dialog.editJob' : 'recruit.dialog.createJob')}</DialogTitle>
      <DialogContent>
        <Box sx={{ pt: 1 }}>
          <Grid container spacing={2}>
            <Grid size={{ xs: 12, sm: 4 }}>
              <TextField label={t('recruit.field.title')} required fullWidth value={form.title} onChange={(e) => set({ title: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 4 }}>
              <TextField label={t('recruit.field.department')} fullWidth value={form.department} onChange={(e) => set({ department: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 4 }}>
              <TextField select label={t('recruit.field.project_team_id')} required fullWidth value={teams.some((tm) => String(tm.id) === form.project_team_id) ? form.project_team_id : ''} onChange={(e) => set({ project_team_id: e.target.value })}>
                <MenuItem value="">{t('common.placeholder.select')}</MenuItem>
                {teams.map((tm) => <MenuItem key={tm.id} value={String(tm.id)}>{tm.name}</MenuItem>)}
              </TextField>
            </Grid>
            <Grid size={{ xs: 12, sm: 4 }}>
              <TextField
                label={t('recruit.field.base_location')}
                required
                fullWidth
                placeholder={t('recruit.placeholder.baseLocation')}
                value={form.base_location}
                onChange={(e) => set({ base_location: e.target.value })}
              />
            </Grid>
            <Grid size={{ xs: 12, sm: 4 }}>
              <TextField select label={t('recruit.field.status')} fullWidth value={form.status} onChange={(e) => set({ status: e.target.value as JobStatus })}>
                {JOB_STATUSES.map((s) => <MenuItem key={s} value={s}>{jobStatusLabel(t, s)}</MenuItem>)}
              </TextField>
            </Grid>
            <Grid size={{ xs: 12, sm: 4 }}>
              <TextField label={t('recruit.field.headcount')} type="number" fullWidth slotProps={{ htmlInput: { min: 1 } }} value={form.headcount} onChange={(e) => set({ headcount: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12 }}>
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                <Typography variant="body2" sx={{ whiteSpace: 'nowrap' }}>{t('recruit.field.salaryRange')}</Typography>
                <TextField
                  size="small"
                  type="number"
                  placeholder="15"
                  slotProps={{ htmlInput: { min: 0, 'aria-label': t('recruit.field.salary_min') } }}
                  value={form.salary_min}
                  onChange={(e) => set({ salary_min: e.target.value })}
                />
                <span>-</span>
                <TextField
                  size="small"
                  type="number"
                  placeholder="25"
                  slotProps={{ htmlInput: { min: 0, 'aria-label': t('recruit.field.salary_max') } }}
                  value={form.salary_max}
                  onChange={(e) => set({ salary_max: e.target.value })}
                />
                <span>K</span>
              </Box>
            </Grid>
            <Grid size={{ xs: 12 }}>
              <TextField
                label={
                  <Box component="span" sx={{ display: 'inline-flex', alignItems: 'center' }}>
                    {t('recruit.field.job_description')}
                    <InfoHint
                      title={
                        <Box>
                          <Typography variant="subtitle2">{t('recruit.dialog.jdGuideTitle')}</Typography>
                          {[1, 2, 3, 4, 5].map((n) => (
                            <Typography key={n} variant="caption" component="div">{t(`recruit.dialog.jdGuide${n}`)}</Typography>
                          ))}
                        </Box>
                      }
                    />
                  </Box>
                }
                multiline
                minRows={10}
                maxRows={16}
                fullWidth
                placeholder={t('recruit.placeholder.jobDescription')}
                value={form.job_description}
                onChange={(e) => set({ job_description: e.target.value })}
                slotProps={{ input: { sx: { fontFamily: 'monospace', fontSize: 13 } } }}
              />
            </Grid>
          </Grid>
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={mutation.isPending}>{t('common.action.cancel')}</Button>
        <Button variant="contained" onClick={submit} disabled={mutation.isPending}>{t('common.action.save')}</Button>
      </DialogActions>
    </Dialog>
  )
}
