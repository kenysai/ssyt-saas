import { useState } from 'react'
import { Button, Input, Modal, Select } from 'antd'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast, clientLabel } from '@/components'
import { Box, Field } from '@/ui'
import { projectApi, type ProjectOption } from '@/modules/project/api'
import { teamApi, type ProjectTeam } from '../api'
import { errorMessage, listOf } from '../utils'

interface TeamFormDialogProps {
  team?: ProjectTeam // absent: a new team
  onClose: () => void
}

const projectLabel = (p: ProjectOption) => (p.client_name ? `${p.name}（${clientLabel(p.client_short_name, p.client_name)}）` : p.name)

// A recruitment project team: a name, a description and, optionally, the system project it stands for.
export function TeamFormDialog({ team, onClose }: TeamFormDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [name, setName] = useState(team?.name ?? '')
  const [description, setDescription] = useState(team?.description ?? '')
  const [projectId, setProjectId] = useState<number | null>(team?.project_id ?? null)

  const { data } = useQuery({ queryKey: ['projects', 'options'], queryFn: () => projectApi.options({ limit: 500 }) })
  const options = listOf<ProjectOption>(data)
  // A linked project the options do not list (finished, or beyond the limit) is still shown by its name.
  const linked = options.find((p) => p.id === projectId)
    ?? (projectId && team?.project_name ? ({ id: projectId, name: team.project_name } as ProjectOption) : null)
  const projectOptions = options.map((p) => ({ value: p.id, label: projectLabel(p) }))
  if (linked && !options.some((p) => p.id === linked.id)) projectOptions.push({ value: linked.id, label: projectLabel(linked) })

  const mutation = useMutation({
    mutationFn: () => {
      const body = { name: name.trim(), description, project_id: projectId }
      return team ? teamApi.update(team.id, body) : teamApi.create(body)
    },
    onSuccess: () => {
      for (const key of ['project-teams', 'jobs']) queryClient.invalidateQueries({ queryKey: [key] })
      toast.success(t(team ? 'recruit.toast.teamUpdated' : 'recruit.toast.teamCreated'))
      onClose()
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.toast.saveFailed'))),
  })

  const submit = () => {
    if (!name.trim()) return toast.error(t('recruit.message.teamNameRequired'))
    mutation.mutate()
  }

  return (
    <Modal
      open
      title={t(team ? 'recruit.dialog.editTeam' : 'recruit.dialog.createTeam')}
      width={360}
      onCancel={onClose}
      footer={[
        <Button key="cancel" onClick={onClose} disabled={mutation.isPending}>{t('common.action.cancel')}</Button>,
        <Button key="ok" type="primary" onClick={submit} disabled={mutation.isPending}>{t('common.action.save')}</Button>,
      ]}
    >
      <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
        <Field label={t('recruit.field.teamName')} required>
          <Input placeholder={t('recruit.placeholder.teamName')} value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        <Field label={t('recruit.field.description')}>
          <Input.TextArea
            autoSize={{ minRows: 3 }}
            placeholder={t('recruit.placeholder.teamDescription')}
            value={description}
            onChange={(e) => setDescription(e.target.value)}
          />
        </Field>
        <Field label={t('recruit.field.project_id')} helperText={t('recruit.message.teamProjectHint')}>
          <Select
            value={projectId ?? undefined}
            onChange={(id?: number) => setProjectId(id ?? null)}
            options={projectOptions}
            optionFilterProp="label"
            showSearch
            allowClear
          />
        </Field>
      </Box>
    </Modal>
  )
}
