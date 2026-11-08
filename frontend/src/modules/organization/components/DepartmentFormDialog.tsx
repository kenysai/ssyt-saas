import { useEffect, useState } from 'react'
import { AutoComplete, Button, Input, Modal, Switch } from 'antd'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Box, Field, Text } from '@/ui'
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

const FIELDS = { pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }

// Create a department or edit the name, leader and visibility of one.
export function DepartmentFormDialog({ open, editing, parentId, onClose }: DepartmentFormDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [form, setForm] = useState(EMPTY)
  // The leader box is free text: what is typed narrows the list, what is picked is the leader. Until it is typed in it
  // shows the leader the department has, named as soon as the employee list arrives.
  const [typedLeader, setTypedLeader] = useState<string | null>(null)

  useEffect(() => {
    if (!open) return
    setForm(editing ? { name: editing.name, leader_id: editing.leader_id ? String(editing.leader_id) : '', hide_dept: editing.hide_dept || false } : EMPTY)
    setTypedLeader(null)
  }, [open, editing])

  const { data: employeeData } = useQuery({
    queryKey: ['employees', 'options', 'for-leader'],
    queryFn: () => employeeApi.options({ limit: 5000 }),
    enabled: open,
  })
  const employees: EmployeeOption[] = employeeData?.success ? employeeData.data : []
  const leaderLabel = (emp: EmployeeOption) => (emp.employee_no ? `${emp.name} (${emp.employee_no})` : emp.name)
  const leader = employees.find((emp) => String(emp.id) === form.leader_id)
  const leaderText = typedLeader ?? (leader ? leaderLabel(leader) : '')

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
    <Modal
      open={open}
      title={editing ? t('deptSettings.dialog.edit') : t('deptSettings.dialog.add')}
      width={480}
      onCancel={onClose}
      footer={[
        <Button key="cancel" onClick={onClose}>{t('common.action.cancel')}</Button>,
        <Button key="ok" type="primary" onClick={handleSubmit} disabled={createMutation.isPending || updateMutation.isPending}>
          {editing ? t('common.action.update') : t('common.action.create')}
        </Button>,
      ]}
    >
      <Box sx={FIELDS}>
        <Field label={t('deptSettings.field.name')} required>
          <Input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
        </Field>
        <Field label={t('deptSettings.field.leader')}>
          <AutoComplete
            value={leaderText}
            placeholder={t('deptSettings.field.leaderPlaceholder')}
            options={employees.map((emp) => ({ value: leaderLabel(emp), label: leaderLabel(emp) }))}
            showSearch={{ filterOption: (input, option) => String(option?.label ?? '').includes(input) }}
            notFoundContent={t('common.label.none')}
            allowClear
            onChange={(text) => setTypedLeader(String(text ?? ''))}
            onSelect={(text) => {
              const picked = employees.find((emp) => leaderLabel(emp) === String(text))
              setTypedLeader(String(text ?? ''))
              setForm((f) => ({ ...f, leader_id: picked ? String(picked.id) : '' }))
            }}
            onClear={() => {
              setTypedLeader('')
              setForm((f) => ({ ...f, leader_id: '' }))
            }}
          />
        </Field>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
          <Switch
            aria-label={t('deptSettings.field.hideDept')}
            checked={form.hide_dept}
            onChange={(checked) => setForm({ ...form, hide_dept: checked })}
          />
          <Text variant="body2">{t('deptSettings.field.hideDept')}</Text>
        </Box>
      </Box>
    </Modal>
  )
}
