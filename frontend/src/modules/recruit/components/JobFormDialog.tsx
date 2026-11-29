import { Button, Form, Input, Modal, Select } from 'antd'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { CityField, EMPTY_CITY, CITY_OTHER, InfoHint, cityFields, useToast, type CityValue } from '@/components'
import { Box, Text } from '@/ui'
import { JOB_STATUSES, jobApi, teamApi, type Job, type JobStatus, type ProjectTeam } from '../api'
import { errorMessage, jobStatusLabel, listOf } from '../utils'

interface JobFormDialogProps {
  job?: Job // absent: a new vacancy
  defaultTeamId?: number
  defaultTitle?: string
  onClose: () => void
}

interface JobFormValues {
  title: string
  department: string
  project_team_id: string
  city: CityValue
  status: JobStatus
  headcount: string
  salary_min: string
  salary_max: string
  job_description: string
}

// What the 省-市 control sends: the dictionary's code, or the text of 其他（手填）, which for a vacancy is the
// `base_location` column. Only one of the two is ever sent - the server refuses both.
function cityBody(value: CityValue) {
  const fields = cityFields(value)
  return fields.district_code ? { district_code: fields.district_code } : { base_location: fields.base_city ?? '' }
}

// The Base城市 the form starts from: the district the vacancy has, else the city that was typed.
const cityOf = (job?: Job): CityValue =>
  job ? { code: job.district_code ?? (job.base_location ? CITY_OTHER : null), text: job.district_code ? '' : job.base_location || '' } : { ...EMPTY_CITY }

const toNumber = (s: string): number | null => (s.trim() === '' ? null : Number(s))

// The form is three fields to a row from `sm` up, one below it; the salary range and the description take a whole row.
// The rows are spaced by the form's own item margin, so the grid only needs the column gap.
const GRID = { display: 'grid', gridTemplateColumns: { xs: '1fr', sm: 'repeat(3, 1fr)' }, columnGap: 2 }
const WIDE = { gridColumn: '1 / -1' }
// The words and the dashes beside the two boxes sit level with the 32px controls they share a row with.
const LEVEL_WITH_INPUT = { marginTop: 6 }

export function JobFormDialog({ job, defaultTeamId, defaultTitle, onClose }: JobFormDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [form] = Form.useForm<JobFormValues>()
  // What the 省-市 control holds: the form owns the value, and the control is handed it and hands it back.
  const cityValue = Form.useWatch('city', form) ?? EMPTY_CITY

  const { data } = useQuery({ queryKey: ['project-teams'], queryFn: teamApi.list })
  const teams = listOf<ProjectTeam>(data)

  const mutation = useMutation({
    mutationFn: (values: JobFormValues) => {
      const body = {
        title: values.title.trim(),
        department: values.department.trim(),
        project_team_id: Number(values.project_team_id),
        ...cityBody(values.city),
        job_description: values.job_description,
        status: values.status,
        headcount: Math.max(1, Number(values.headcount) || 1),
        salary_min: toNumber(values.salary_min),
        salary_max: toNumber(values.salary_max),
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

  return (
    <Modal
      open
      title={t(job ? 'recruit.dialog.editJob' : 'recruit.dialog.createJob')}
      width={640}
      onCancel={onClose}
      footer={[
        <Button key="cancel" onClick={onClose} disabled={mutation.isPending}>{t('common.action.cancel')}</Button>,
        <Button key="save" type="primary" onClick={() => form.submit()} disabled={mutation.isPending}>{t('common.action.save')}</Button>,
      ]}
    >
      <Form
        form={form}
        layout="vertical"
        onFinish={(values) => mutation.mutate(values)}
        initialValues={{
          title: job?.title ?? defaultTitle ?? '',
          department: job?.department ?? '技术中心',
          project_team_id: job ? String(job.project_team_id) : defaultTeamId ? String(defaultTeamId) : '',
          city: cityOf(job),
          status: job?.status ?? '招聘中',
          headcount: String(job?.headcount ?? 1),
          salary_min: job?.salary_min != null ? String(job.salary_min) : '',
          salary_max: job?.salary_max != null ? String(job.salary_max) : '',
          job_description: job?.job_description ?? '',
        }}
      >
        <Box sx={GRID}>
          <Form.Item name="title" label={t('recruit.field.title')} rules={[{ required: true, message: t('recruit.message.jobTitleRequired') }]}>
            <Input />
          </Form.Item>
          <Form.Item name="department" label={t('recruit.field.department')}>
            <Input />
          </Form.Item>
          <Form.Item name="project_team_id" label={t('recruit.field.project_team_id')} rules={[{ required: true, message: t('recruit.message.teamRequired') }]}>
            <Select
              options={[
                { value: '', label: t('common.placeholder.select') },
                ...teams.map((tm) => ({ value: String(tm.id), label: tm.name })),
              ]}
            />
          </Form.Item>
          <Form.Item
            name="city"
            label={t('recruit.field.base_location')}
            // A vacancy must say where it is: a district of the dictionary, or a city typed as 其他（手填）.
            rules={[{
              validator: (_, value: CityValue) =>
                value?.code || value?.text?.trim() ? Promise.resolve() : Promise.reject(new Error(t('recruit.message.baseRequired'))),
            }]}
          >
            <CityField
              label={t('recruit.field.base_location')}
              value={cityValue}
              onChange={(city) => form.setFieldValue('city', city)}
            />
          </Form.Item>
          <Form.Item name="status" label={t('recruit.field.status')}>
            <Select options={JOB_STATUSES.map((s) => ({ value: s, label: jobStatusLabel(t, s) }))} />
          </Form.Item>
          <Form.Item name="headcount" label={t('recruit.field.headcount')}>
            <Input type="number" min={1} />
          </Form.Item>
          <Box sx={{ ...WIDE, display: 'flex', alignItems: 'flex-start', gap: 1 }}>
            <Text variant="body2" sx={{ whiteSpace: 'nowrap', ...LEVEL_WITH_INPUT }}>{t('recruit.field.salaryRange')}</Text>
            <Form.Item name="salary_min">
              <Input type="number" placeholder="15" min={0} aria-label={t('recruit.field.salary_min')} style={{ width: 120 }} />
            </Form.Item>
            <span style={LEVEL_WITH_INPUT}>-</span>
            {/* The floor is the ceiling's rule: a range that runs backwards is refused under the ceiling's box. */}
            <Form.Item
              name="salary_max"
              dependencies={['salary_min']}
              rules={[{
                validator: (_, value: string) => {
                  const lo = toNumber(String(form.getFieldValue('salary_min') ?? ''))
                  const hi = toNumber(String(value ?? ''))
                  return lo != null && hi != null && lo > hi ? Promise.reject(new Error(t('recruit.message.salaryRange'))) : Promise.resolve()
                },
              }]}
            >
              <Input type="number" placeholder="25" min={0} aria-label={t('recruit.field.salary_max')} style={{ width: 120 }} />
            </Form.Item>
            <span style={LEVEL_WITH_INPUT}>K</span>
          </Box>
          <Box sx={WIDE}>
            <Form.Item
              name="job_description"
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
                style={{ fontFamily: 'monospace', fontSize: 13 }}
              />
            </Form.Item>
          </Box>
        </Box>
      </Form>
    </Modal>
  )
}
