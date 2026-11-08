import { useState } from 'react'
import { Button, Input, Modal, Select } from 'antd'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { Box, Field } from '@/ui'
import { SOURCES, candidateApi, jobApi, type CandidateDetail, type Job } from '../api'
import { errorMessage, listOf, sourceLabel } from '../utils'

interface CandidateFormDialogProps {
  // The candidate being edited; absent when a new one is entered by hand.
  candidate?: CandidateDetail
  onClose: () => void
  onSaved?: (candidate: CandidateDetail) => void
}

const toNumber = (s: string): number | null => (s.trim() === '' || Number.isNaN(Number(s)) ? null : Number(s))

// Two fields to a row from `sm` up, one below it; the vacancy and the resume text take a whole row.
const GRID = { display: 'grid', gridTemplateColumns: { xs: '1fr', sm: 'repeat(2, 1fr)' }, gap: 2 }
const WIDE = { gridColumn: '1 / -1' }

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

  const jobOptions = [
    { value: '', label: t('recruit.label.noJob') },
    ...(currentMissing && candidate ? [{ value: String(candidate.job_id), label: candidate.job_title ?? '' }] : []),
    ...jobs.map((j) => ({ value: String(j.id), label: `${j.project_team_name} - ${j.title}` })),
  ]

  return (
    <Modal
      open
      title={t(editing ? 'recruit.dialog.editCandidate' : 'recruit.dialog.createCandidate')}
      width={480}
      onCancel={onClose}
      footer={[
        <Button key="cancel" onClick={onClose} disabled={mutation.isPending}>{t('common.action.cancel')}</Button>,
        <Button key="ok" type="primary" onClick={submit} disabled={mutation.isPending}>
          {t(editing ? 'common.action.save' : 'common.action.create')}
        </Button>,
      ]}
    >
      <Box sx={GRID}>
        <Field label={t('recruit.field.name')} required>
          <Input value={form.name} onChange={(e) => set({ name: e.target.value })} />
        </Field>
        <Field label={t('recruit.field.phone')} required>
          <Input value={form.phone} onChange={(e) => set({ phone: e.target.value })} />
        </Field>
        <Field label={t('recruit.field.email')}>
          <Input value={form.email} onChange={(e) => set({ email: e.target.value })} />
        </Field>
        <Field label={t('recruit.field.base_city')}>
          <Input value={form.base_city} onChange={(e) => set({ base_city: e.target.value })} />
        </Field>
        <Box sx={WIDE}>
          <Field
            label={t('recruit.field.job_id')}
            helperText={jobLocked ? t('recruit.message.poolJobLocked') : undefined}
          >
            <Select
              disabled={jobLocked}
              value={form.job_id}
              onChange={(value: string) => set({ job_id: value })}
              options={jobOptions}
            />
          </Field>
        </Box>
        <Field label={t('recruit.field.age')}>
          <Input type="number" value={form.age} onChange={(e) => set({ age: e.target.value })} />
        </Field>
        <Field label={t('recruit.field.years_of_experience')}>
          <Input
            type="number"
            value={form.years_of_experience}
            onChange={(e) => set({ years_of_experience: e.target.value })}
          />
        </Field>
        <Field label={t('recruit.field.expected_salary')}>
          <Input
            placeholder={t('recruit.placeholder.expectedSalary')}
            value={form.expected_salary}
            onChange={(e) => set({ expected_salary: e.target.value })}
          />
        </Field>
        <Field label={t('recruit.field.source')}>
          <Select
            value={form.source}
            onChange={(value: string) => set({ source: value })}
            options={[
              { value: '', label: t('common.option.none') },
              ...sources.map((s) => ({ value: s, label: sourceLabel(t, s) })),
            ]}
          />
        </Field>
        {!editing && (
          <Box sx={WIDE}>
            <Field label={t('recruit.field.resume_text')} required>
              <Input.TextArea
                autoSize={{ minRows: 6, maxRows: 14 }}
                placeholder={t('recruit.placeholder.resumeText')}
                value={form.resume_text}
                onChange={(e) => set({ resume_text: e.target.value })}
              />
            </Field>
          </Box>
        )}
      </Box>
    </Modal>
  )
}
