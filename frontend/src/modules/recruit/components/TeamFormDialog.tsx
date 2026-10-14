import { useState } from 'react'
import { Autocomplete, Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, TextField } from '@mui/material'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { projectApi, type ProjectOption } from '@/modules/project/api'
import { teamApi, type ProjectTeam } from '../api'
import { errorMessage, listOf } from '../utils'

interface TeamFormDialogProps {
  team?: ProjectTeam // absent: a new team
  onClose: () => void
}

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
  const selected = options.find((p) => p.id === projectId) ?? (projectId && team?.project_name ? ({ id: projectId, name: team.project_name } as ProjectOption) : null)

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
    <Dialog open onClose={onClose} maxWidth="xs" fullWidth>
      <DialogTitle>{t(team ? 'recruit.dialog.editTeam' : 'recruit.dialog.createTeam')}</DialogTitle>
      <DialogContent>
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <TextField
            label={t('recruit.field.teamName')}
            required
            fullWidth
            placeholder={t('recruit.placeholder.teamName')}
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          <TextField
            label={t('recruit.field.description')}
            multiline
            minRows={3}
            fullWidth
            placeholder={t('recruit.placeholder.teamDescription')}
            value={description}
            onChange={(e) => setDescription(e.target.value)}
          />
          <Autocomplete
            options={options}
            value={selected}
            getOptionLabel={(p) => (p.client_name ? `${p.name}（${p.client_name}）` : p.name)}
            isOptionEqualToValue={(a, b) => a.id === b.id}
            onChange={(_, p) => setProjectId(p?.id ?? null)}
            renderInput={(params) => <TextField {...params} label={t('recruit.field.project_id')} helperText={t('recruit.message.teamProjectHint')} />}
          />
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={mutation.isPending}>{t('common.action.cancel')}</Button>
        <Button variant="contained" onClick={submit} disabled={mutation.isPending}>{t('common.action.save')}</Button>
      </DialogActions>
    </Dialog>
  )
}
