import { useState } from 'react'
import { Button, Input, Modal, Select } from 'antd'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { InfoHint, useToast } from '@/components'
import { Box, Field, Text } from '@/ui'
import { JOB_STATUSES, jobApi, teamApi, type Job, type JobStatus, type ProjectTeam } from '../api'
import { errorMessage, jobStatusLabel, listOf } from '../utils'

interface JobFormDialogProps {
  job?: Job // absent: a new vacancy
  defaultTeamId?: number
  defaultTitle?: string
  onClose: () => void
}

const toNumber = (s: string): number | null => (s.trim() === '' ? null : Number(s))

// The form is three fields to a row from `sm` up, one below it; the salary range and the description take a whole row.
const GRID = { display: 'grid', gridTemplateColumns: { xs: '1fr', sm: 'repeat(3, 1fr)' }, gap: 2 }
const WIDE = { gridColumn: '1 / -1' }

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
    <Modal
      open
      title={t(job ? 'recruit.dialog.editJob' : 'recruit.dialog.createJob')}
      width={640}
      onCancel={onClose}
      footer={[
        <Button key="cancel" onClick={onClose} disabled={mutation.isPending}>{t('common.action.cancel')}</Button>,
        <Button key="save" type="primary" onClick={submit} disabled={mutation.isPending}>{t('common.action.save')}</Button>,
      ]}
    >
      <Box sx={GRID}>
        <Field label={t('recruit.field.title')} required>
          <Input value={form.title} onChange={(e) => set({ title: e.target.value })} />
        </Field>
        <Field label={t('recruit.field.department')}>
          <Input value={form.department} onChange={(e) => set({ department: e.target.value })} />
        </Field>
        <Field label={t('recruit.field.project_team_id')} required>
          <Select
            value={teams.some((tm) => String(tm.id) === form.project_team_id) ? form.project_team_id : ''}
            onChange={(value: string) => set({ project_team_id: value })}
            options={[
              { value: '', label: t('common.placeholder.select') },
              ...teams.map((tm) => ({ value: String(tm.id), label: tm.name })),
            ]}
          />
        </Field>
        <Field label={t('recruit.field.base_location')} required>
          <Input
            placeholder={t('recruit.placeholder.baseLocation')}
            value={form.base_location}
            onChange={(e) => set({ base_location: e.target.value })}
          />
        </Field>
        <Field label={t('recruit.field.status')}>
          <Select
            value={form.status}
            onChange={(value: JobStatus) => set({ status: value })}
            options={JOB_STATUSES.map((s) => ({ value: s, label: jobStatusLabel(t, s) }))}
          />
        </Field>
        <Field label={t('recruit.field.headcount')}>
          <Input type="number" min={1} value={form.headcount} onChange={(e) => set({ headcount: e.target.value })} />
        </Field>
        <Box sx={{ ...WIDE, display: 'flex', alignItems: 'center', gap: 1 }}>
          <Text variant="body2" sx={{ whiteSpace: 'nowrap' }}>{t('recruit.field.salaryRange')}</Text>
          <Input
            type="number"
            placeholder="15"
            min={0}
            aria-label={t('recruit.field.salary_min')}
            style={{ width: 120 }}
            value={form.salary_min}
            onChange={(e) => set({ salary_min: e.target.value })}
          />
          <span>-</span>
          <Input
            type="number"
            placeholder="25"
            min={0}
            aria-label={t('recruit.field.salary_max')}
            style={{ width: 120 }}
            value={form.salary_max}
            onChange={(e) => set({ salary_max: e.target.value })}
          />
          <span>K</span>
        </Box>
        <Box sx={WIDE}>
          <Field
            label={
              <Box component="span" sx={{ display: 'inline-flex', alignItems: 'center' }}>
                {t('recruit.field.job_description')}
                <InfoHint
                  title={
                    <Box>
                      <Text variant="subtitle2">{t('recruit.dialog.jdGuideTitle')}</Text>
                      {[1, 2, 3, 4, 5].map((n) => (
                        <Text key={n} variant="caption" component="div">{t(`recruit.dialog.jdGuide${n}`)}</Text>
                      ))}
                    </Box>
                  }
                />
              </Box>
            }
          >
            <Input.TextArea
              autoSize={{ minRows: 10, maxRows: 16 }}
              placeholder={t('recruit.placeholder.jobDescription')}
              value={form.job_description}
              onChange={(e) => set({ job_description: e.target.value })}
              style={{ fontFamily: 'monospace', fontSize: 13 }}
            />
          </Field>
        </Box>
      </Box>
    </Modal>
  )
}
