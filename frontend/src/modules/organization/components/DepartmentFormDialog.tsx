import { useEffect, useState } from 'react'
import {
  Autocomplete,
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControlLabel,
  Switch,
  TextField,
} from '@mui/material'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { departmentApi, type CreateDepartmentRequest, type Department, type UpdateDepartmentRequest } from '../api'
import { employeeApi, type EmployeeOption } from '@/modules/employee/api'
import { useToast } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'

interface DepartmentFormDialogProps {
  open: boolean
  // The department being edited; null to create one.
  editing: Department | null
  // Where a new department goes (undefined: the top level).
  parentId?: number
  onClose: () => void
}

const EMPTY = { name: '', leader_id: '', hide_dept: false }

// Create a department or edit the name, leader and visibility of one.
export function DepartmentFormDialog({ open, editing, parentId, onClose }: DepartmentFormDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [form, setForm] = useState(EMPTY)

  useEffect(() => {
    if (!open) return
    setForm(editing ? { name: editing.name, leader_id: editing.leader_id ? String(editing.leader_id) : '', hide_dept: editing.hide_dept || false } : EMPTY)
  }, [open, editing])

  const { data: employeeData } = useQuery({
    queryKey: ['employees', 'options', 'for-leader'],
    queryFn: () => employeeApi.options({ limit: 5000 }),
    enabled: open,
  })
  const employees: EmployeeOption[] = employeeData?.success ? employeeData.data : []
  const selectedLeader = employees.find((emp) => String(emp.id) === form.leader_id) ?? null

  const createMutation = useMutation({
    mutationFn: (data: CreateDepartmentRequest) => departmentApi.create(data),
    onSuccess: () => {
      toast.success(t('deptSettings.toast.createSuccess'))
      queryClient.invalidateQueries({ queryKey: ['departments'] })
      onClose()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('deptSettings.toast.createFailed'))),
  })

  const updateMutation = useMutation({
    mutationFn: (data: { id: number; data: UpdateDepartmentRequest }) => departmentApi.update(data.id, data.data),
    onSuccess: () => {
      toast.success(t('deptSettings.toast.updateSuccess'))
      queryClient.invalidateQueries({ queryKey: ['departments'] })
      onClose()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('deptSettings.toast.updateFailed'))),
  })

  const handleSubmit = () => {
    if (!form.name) {
      toast.error(t('deptSettings.toast.nameRequired'))
      return
    }
    const leader = form.leader_id ? Number(form.leader_id) : undefined
    if (editing) {
      updateMutation.mutate({ id: editing.id, data: { name: form.name, leader_id: leader ?? 0, hide_dept: form.hide_dept } })
    } else {
      createMutation.mutate({ name: form.name, parent_id: parentId, leader_id: leader, hide_dept: form.hide_dept })
    }
  }

  return (
    <Dialog open={open} onClose={onClose} maxWidth="sm" fullWidth>
      <DialogTitle>{editing ? t('deptSettings.dialog.edit') : t('deptSettings.dialog.add')}</DialogTitle>
      <DialogContent>
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <TextField
            label={t('deptSettings.field.name')}
            required
            value={form.name}
            onChange={(e) => setForm({ ...form, name: e.target.value })}
            fullWidth
          />
          <Autocomplete
            options={employees}
            value={selectedLeader}
            onChange={(_, v) => setForm({ ...form, leader_id: v ? String(v.id) : '' })}
            getOptionLabel={(emp) => (emp.employee_no ? `${emp.name} (${emp.employee_no})` : emp.name)}
            isOptionEqualToValue={(a, b) => a.id === b.id}
            noOptionsText={t('common.label.none')}
            renderInput={(params) => (
              <TextField
                {...params}
                label={t('deptSettings.field.leader')}
                placeholder={t('deptSettings.field.leaderPlaceholder')}
                fullWidth
              />
            )}
          />
          <FormControlLabel
            control={<Switch checked={form.hide_dept} onChange={(e) => setForm({ ...form, hide_dept: e.target.checked })} />}
            label={t('deptSettings.field.hideDept')}
          />
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>{t('common.action.cancel')}</Button>
        <Button variant="contained" onClick={handleSubmit} disabled={createMutation.isPending || updateMutation.isPending}>
          {editing ? t('common.action.update') : t('common.action.create')}
        </Button>
      </DialogActions>
    </Dialog>
  )
}
