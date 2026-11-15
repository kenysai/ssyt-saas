import { Button, Form, Input, Modal, Select } from 'antd'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { Box } from '@/ui'
import { SOURCES, candidateApi, jobApi, type CandidateDetail, type Job } from '../api'
import { errorMessage, listOf, sourceLabel } from '../utils'

interface CandidateFormDialogProps {
  // The candidate being edited; absent when a new one is entered by hand.
  candidate?: CandidateDetail
  onClose: () => void
  onSaved?: (candidate: CandidateDetail) => void
}

const toNumber = (s: string): number | null => (s.trim() === '' || Number.isNaN(Number(s)) ? null : Number(s))

interface CandidateFormValues {
  name: string
  phone: string
  email: string
  base_city: string
  job_id: string
  age: string
  years_of_experience: string
  expected_salary: string
  source: string
  resume_text: string
}

// Two fields to a row from `sm` up, one below it; the vacancy and the resume text take a whole row. The rows are
// spaced by the form's own item margin, so the grid only needs the column gap.
const GRID = { display: 'grid', gridTemplateColumns: { xs: '1fr', sm: 'repeat(2, 1fr)' }, columnGap: 2 }
const WIDE = { gridColumn: '1 / -1' }

export function CandidateFormDialog({ candidate, onClose, onSaved }: CandidateFormDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const editing = !!candidate
  // The fields live in the form: it holds the values, marks the name, the phone and the resume text when they are
  // empty, and hands over only a filled form.
  const [form] = Form.useForm<CandidateFormValues>()

  // Only a vacancy that is still hiring can be picked; the one the candidate already has stays in the list.
  const { data: jobsRes } = useQuery({ queryKey: ['jobs', 'open'], queryFn: () => jobApi.list({ status: '招聘中' }) })
  const jobs = listOf<Job>(jobsRes)
  const currentMissing = candidate?.job_id && !jobs.some((j) => j.id === candidate.job_id)
  // A candidate in the talent pool has no vacancy: it gets one by being activated, not by editing.
  const jobLocked = candidate?.candidate_scope === 'pool'
  // A source typed by hand (older records) stays selectable.
  const source = Form.useWatch('source', form) ?? (candidate?.source ?? '')
  const sources: string[] = [...SOURCES]
  if (source && !sources.includes(source)) sources.push(source)

  const mutation = useMutation({
    mutationFn: async (values: CandidateFormValues) => {
      const common = {
        name: values.name.trim(),
        phone: values.phone.trim(),
        email: values.email.trim() || null,
        base_city: values.base_city.trim() || '未知',
        age: toNumber(values.age),
        years_of_experience: toNumber(values.years_of_experience),
        expected_salary: values.expected_salary.trim(),
        source: values.source.trim(),
      }
      const jobId = values.job_id ? Number(values.job_id) : null
      if (candidate) {
        return candidateApi.update(candidate.id, { ...common, ...(jobLocked ? {} : { job_id: jobId }) })
      }
      return candidateApi.create({ ...common, email: common.email ?? undefined, job_id: jobId, resume_text: values.resume_text.trim() })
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
        <Button key="ok" type="primary" onClick={() => form.submit()} disabled={mutation.isPending}>
          {t(editing ? 'common.action.save' : 'common.action.create')}
        </Button>,
      ]}
    >
      <Form
        form={form}
        layout="vertical"
        onFinish={(values) => mutation.mutate(values)}
        initialValues={{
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
        }}
      >
        <Box sx={GRID}>
          <Form.Item name="name" label={t('recruit.field.name')} rules={[{ required: true, message: t('recruit.message.nameRequired') }]}>
            <Input />
          </Form.Item>
          <Form.Item name="phone" label={t('recruit.field.phone')} rules={[{ required: true, message: t('recruit.message.phoneRequired') }]}>
            <Input />
          </Form.Item>
          <Form.Item name="email" label={t('recruit.field.email')}>
            <Input />
          </Form.Item>
          <Form.Item name="base_city" label={t('recruit.field.base_city')}>
            <Input />
          </Form.Item>
          <Box sx={WIDE}>
            <Form.Item
              name="job_id"
              label={t('recruit.field.job_id')}
              extra={jobLocked ? t('recruit.message.poolJobLocked') : undefined}
            >
              <Select disabled={jobLocked} options={jobOptions} />
            </Form.Item>
          </Box>
          <Form.Item name="age" label={t('recruit.field.age')}>
            <Input type="number" />
          </Form.Item>
          <Form.Item name="years_of_experience" label={t('recruit.field.years_of_experience')}>
            <Input type="number" />
          </Form.Item>
          <Form.Item name="expected_salary" label={t('recruit.field.expected_salary')}>
            <Input placeholder={t('recruit.placeholder.expectedSalary')} />
          </Form.Item>
          <Form.Item name="source" label={t('recruit.field.source')}>
            <Select
              options={[
                { value: '', label: t('common.option.none') },
                ...sources.map((s) => ({ value: s, label: sourceLabel(t, s) })),
              ]}
            />
          </Form.Item>
          {!editing && (
            <Box sx={WIDE}>
              <Form.Item name="resume_text" label={t('recruit.field.resume_text')} rules={[{ required: true, message: t('recruit.message.resumeTextRequired') }]}>
                <Input.TextArea
                  autoSize={{ minRows: 6, maxRows: 14 }}
                  placeholder={t('recruit.placeholder.resumeText')}
                />
              </Form.Item>
            </Box>
          )}
        </Box>
      </Form>
    </Modal>
  )
}
