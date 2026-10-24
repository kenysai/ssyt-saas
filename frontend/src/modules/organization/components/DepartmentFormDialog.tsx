import { useEffect, useState } from 'react'
import {
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  FormControlLabel,
  InputLabel,
  MenuItem,
  Select,
  Switch,
  TextField,
} from '@mui/material'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { departmentApi, type CreateDepartmentRequest, type Department } from '../api'
import { employeeApi } from '@/modules/employee/api'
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
    queryKey: ['employees', 'for-leader'],
    queryFn: () => employeeApi.list({ status: 'active', page_size: 1000 }),
    enabled: open,
  })
  const employees = employeeData?.success ? employeeData.data.items : []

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
    mutationFn: (data: { id: number; data: Partial<Department> }) => departmentApi.update(data.id, data.data),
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
      updateMutation.mutate({ id: editing.id, data: { name: form.name, leader_id: leader, hide_dept: form.hide_dept } })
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
          <FormControl fullWidth>
            <InputLabel>{t('deptSettings.field.leader')}</InputLabel>
            <Select value={form.leader_id} label={t('deptSettings.field.leader')} onChange={(e) => setForm({ ...form, leader_id: e.target.value })}>
              <MenuItem value="">{t('common.label.none')}</MenuItem>
              {employees.map((emp) => (
                <MenuItem key={emp.id} value={String(emp.id)}>
                  {emp.name} ({emp.employee_no})
                </MenuItem>
              ))}
            </Select>
          </FormControl>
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
