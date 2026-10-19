import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Autocomplete, Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, TextField } from '@mui/material'
import { useToast } from '@/components'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { employeeApi, type EmployeeOption } from '@/modules/employee/api'
import { projectApi, type ProjectOption } from '@/modules/project/api'
import { apiErrorMessage } from '@/utils/apiError'
import { allocationApi, CHANGE_REMARK_MAX } from '../api'

export interface RemarkPreset {
  employee?: { id: number; name: string; employee_no?: string | null }
  project?: { id: number; name: string } | null
  assignmentId?: number | null
}

interface Props {
  open: boolean
  preset?: RemarkPreset // what a row of the history already says; those fields are then fixed
  onClose: () => void
}

// What the server did not find, by the code of its 404.
const NOT_FOUND_KEYS: Record<string, string> = {
  ALLOCATION_CHANGE_EMPLOYEE_NOT_FOUND: 'allocation.toast.remarkEmployeeNotFound',
  ALLOCATION_CHANGE_PROJECT_NOT_FOUND: 'allocation.toast.remarkProjectNotFound',
  ALLOCATION_CHANGE_ASSIGNMENT_NOT_FOUND: 'allocation.toast.remarkAssignmentNotFound',
}

// The server counts characters, not UTF-16 units (an emoji is one).
const charCount = (s: string) => Array.from(s).length

// Adds a remark to a person's history, optionally tied to one of their projects. A remark is only ever appended: once saved
// it cannot be edited or deleted, which the dialog says before the user writes it.
export function ChangeRemarkDialog({ open, preset, onClose }: Props) {
  if (!open) return null
  return <RemarkForm preset={preset} onClose={onClose} />
}

function RemarkForm({ preset, onClose }: Omit<Props, 'open'>) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const presetEmployee = preset?.employee
  const presetProject = preset?.project

  const [employee, setEmployee] = useState<EmployeeOption | null>(null)
  const [employeeInput, setEmployeeInput] = useState('')
  const [project, setProject] = useState<ProjectOption | null>(null)
  const [remark, setRemark] = useState('')
  const debouncedInput = useDebouncedValue(employeeInput.trim())

  const { data: employeeData, isFetching: employeesLoading } = useQuery({
    queryKey: ['employees', 'options', 'remark', debouncedInput],
    queryFn: () => employeeApi.options({ name: debouncedInput || undefined, limit: 20 }),
    enabled: !presetEmployee,
  })
  const { data: projectData } = useQuery({
    queryKey: ['projects', 'options', 'remark'],
    queryFn: () => projectApi.options({ limit: 5000 }),
    enabled: !presetProject,
  })
  const employees = employeeData?.success ? employeeData.data : []
  const projects = projectData?.success ? projectData.data : []

  const employeeId = presetEmployee?.id ?? employee?.id
  const projectId = presetProject?.id ?? project?.id
  const trimmed = remark.trim()
  const length = charCount(trimmed)
  const tooLong = length > CHANGE_REMARK_MAX

  const mutation = useMutation({
    mutationFn: () =>
      allocationApi.addChangeRemark({
        employee_id: employeeId!,
        project_id: projectId,
        assignment_id: preset?.assignmentId ?? undefined,
        remark: trimmed,
      }),
    onSuccess: () => {
      toast.success(t('allocation.toast.remarkAdded'))
      queryClient.invalidateQueries({ queryKey: ['allocations', 'changes'] })
      onClose()
    },
    onError: (e: unknown) => {
      const code = (e as { response?: { data?: { error?: { code?: string } } } })?.response?.data?.error?.code
      const notFound = code ? NOT_FOUND_KEYS[code] : undefined
      toast.error(notFound ? t(notFound) : apiErrorMessage(e, t('allocation.toast.remarkFailed')))
    },
  })

  return (
    <Dialog open onClose={onClose} maxWidth="sm" fullWidth>
      <DialogTitle>{t('allocation.dialog.addRemark')}</DialogTitle>
      <DialogContent>
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Alert severity="info">{t('allocation.dialog.remarkHint')}</Alert>
          {presetEmployee ? (
            <TextField
              label={t('allocation.dialog.remarkEmployee')}
              value={`${presetEmployee.name}${presetEmployee.employee_no ? ` (${presetEmployee.employee_no})` : ''}`}
              disabled
              fullWidth
            />
          ) : (
            <Autocomplete
              options={employees}
              value={employee}
              onChange={(_, v) => setEmployee(v)}
              inputValue={employeeInput}
              onInputChange={(_, v) => setEmployeeInput(v)}
              getOptionLabel={(e) => `${e.name} (${e.employee_no})`}
              isOptionEqualToValue={(a, b) => a.id === b.id}
              // the server does the searching: do not filter its answer again
              filterOptions={(o) => o}
              loading={employeesLoading}
              renderInput={(params) => (
                <TextField {...params} required autoFocus label={t('allocation.dialog.remarkEmployee')} placeholder={t('allocation.placeholder.searchEmployee')} />
              )}
            />
          )}
          {presetProject ? (
            <TextField label={t('allocation.dialog.remarkProject')} value={presetProject.name} disabled fullWidth />
          ) : (
            <Autocomplete
              options={projects}
              value={project}
              onChange={(_, v) => setProject(v)}
              getOptionLabel={(p) => p.name}
              isOptionEqualToValue={(a, b) => a.id === b.id}
              renderInput={(params) => <TextField {...params} label={t('allocation.dialog.remarkProject')} />}
            />
          )}
          <TextField
            label={t('allocation.dialog.remarkText')}
            required
            multiline
            rows={3}
            fullWidth
            autoFocus={!!presetEmployee}
            value={remark}
            onChange={(e) => setRemark(e.target.value)}
            error={tooLong}
            helperText={t('allocation.dialog.remarkCount', { count: length, max: CHANGE_REMARK_MAX })}
          />
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>{t('common.action.cancel')}</Button>
        <Button variant="contained" disabled={!employeeId || !trimmed || tooLong || mutation.isPending} onClick={() => mutation.mutate()}>
          {t('common.action.save')}
        </Button>
      </DialogActions>
    </Dialog>
  )
}
