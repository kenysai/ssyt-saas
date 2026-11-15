import { Button, Form, Input, Modal, Select } from 'antd'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast, clientLabel } from '@/components'
import { projectApi, type ProjectOption } from '@/modules/project/api'
import { teamApi, type ProjectTeam } from '../api'
import { errorMessage, listOf } from '../utils'

interface TeamFormDialogProps {
  team?: ProjectTeam // absent: a new team
  onClose: () => void
}

interface TeamFormValues {
  name: string
  description: string
  project_id: number | null
}

const projectLabel = (p: ProjectOption) => (p.client_name ? `${p.name}（${clientLabel(p.client_short_name, p.client_name)}）` : p.name)

// A recruitment project team: a name, a description and, optionally, the system project it stands for.
export function TeamFormDialog({ team, onClose }: TeamFormDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [form] = Form.useForm<TeamFormValues>()

  const { data } = useQuery({ queryKey: ['projects', 'options'], queryFn: () => projectApi.options({ limit: 500 }) })
  const options = listOf<ProjectOption>(data)
  // A linked project the options do not list (finished, or beyond the limit) is still shown by its name.
  const projectId = Form.useWatch('project_id', form)
  const linked = options.find((p) => p.id === projectId)
    ?? (projectId && team?.project_name ? ({ id: projectId, name: team.project_name } as ProjectOption) : null)
  const projectOptions = options.map((p) => ({ value: p.id, label: projectLabel(p) }))
  if (linked && !options.some((p) => p.id === linked.id)) projectOptions.push({ value: linked.id, label: projectLabel(linked) })

  const mutation = useMutation({
    mutationFn: (values: TeamFormValues) => {
      const body = { name: values.name.trim(), description: values.description, project_id: values.project_id }
      return team ? teamApi.update(team.id, body) : teamApi.create(body)
    },
    onSuccess: () => {
      for (const key of ['project-teams', 'jobs']) queryClient.invalidateQueries({ queryKey: [key] })
      toast.success(t(team ? 'recruit.toast.teamUpdated' : 'recruit.toast.teamCreated'))
      onClose()
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.toast.saveFailed'))),
  })

  return (
    <Modal
      open
      title={t(team ? 'recruit.dialog.editTeam' : 'recruit.dialog.createTeam')}
      width={360}
      onCancel={onClose}
      footer={[
        <Button key="cancel" onClick={onClose} disabled={mutation.isPending}>{t('common.action.cancel')}</Button>,
        <Button key="ok" type="primary" onClick={() => form.submit()} disabled={mutation.isPending}>{t('common.action.save')}</Button>,
      ]}
    >
      <Form
        form={form}
        layout="vertical"
        onFinish={(values) => mutation.mutate(values)}
        initialValues={{ name: team?.name ?? '', description: team?.description ?? '', project_id: team?.project_id ?? null }}
      >
        <Form.Item name="name" label={t('recruit.field.teamName')} rules={[{ required: true, message: t('recruit.message.teamNameRequired') }]}>
          <Input placeholder={t('recruit.placeholder.teamName')} />
        </Form.Item>
        <Form.Item name="description" label={t('recruit.field.description')}>
          <Input.TextArea autoSize={{ minRows: 3 }} placeholder={t('recruit.placeholder.teamDescription')} />
        </Form.Item>
        <Form.Item name="project_id" label={t('recruit.field.project_id')} extra={t('recruit.message.teamProjectHint')}>
          <Select options={projectOptions} optionFilterProp="label" showSearch allowClear />
        </Form.Item>
      </Form>
    </Modal>
  )
}
