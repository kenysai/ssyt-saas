import { useEffect, useState } from 'react'
import { AutoComplete, Button, Form, Input, Modal, Switch } from 'antd'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Box, Text } from '@/ui'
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

const EMPTY = { name: '', hide_dept: false }

// Create a department or edit the name, leader and visibility of one.
export function DepartmentFormDialog({ open, editing, parentId, onClose }: DepartmentFormDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  // The fields live in the form: it holds the values, marks the name when it is empty, and hands over only a filled
  // form.
  const [form] = Form.useForm<typeof EMPTY>()
  // The leader box is free text: what is typed narrows the list, what is picked is the leader. Until it is typed in it
  // shows the leader the department has, named as soon as the employee list arrives.
  const [typedLeader, setTypedLeader] = useState<string | null>(null)

  useEffect(() => {
    if (!open) return
    form.resetFields()
    form.setFieldsValue(editing ? { name: editing.name, hide_dept: editing.hide_dept || false } : EMPTY)
    setTypedLeader(null)
  }, [open, editing, form])

  const { data: employeeData } = useQuery({
    queryKey: ['employees', 'options', 'for-leader'],
    queryFn: () => employeeApi.options({ limit: 5000 }),
    enabled: open,
  })
  const employees: EmployeeOption[] = employeeData?.success ? employeeData.data : []
  const leaderLabel = (emp: EmployeeOption) => (emp.employee_no ? `${emp.name} (${emp.employee_no})` : emp.name)
  const leader = employees.find((emp) => String(emp.id) === (editing?.leader_id ? String(editing.leader_id) : ''))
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

  const handleSubmit = ({ name, hide_dept }: typeof EMPTY) => {
    // Untouched, the leader box stands for the leader the department already has; typed in, it is the answer, and a
    // name nobody in the list matches means nobody.
    const picked = employees.find((emp) => leaderLabel(emp) === leaderText)
    const leader = typedLeader === null ? (editing?.leader_id || undefined) : picked?.id
    if (editing) {
      updateMutation.mutate({ id: editing.id, data: { name, leader_id: leader ?? 0, hide_dept } })
    } else {
      createMutation.mutate({ name, parent_id: parentId, leader_id: leader, hide_dept })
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
        <Button key="ok" type="primary" onClick={() => form.submit()} disabled={createMutation.isPending || updateMutation.isPending}>
          {editing ? t('common.action.update') : t('common.action.create')}
        </Button>,
      ]}
    >
      <Form form={form} layout="vertical" onFinish={handleSubmit}>
        <Form.Item name="name" label={t('deptSettings.field.name')} rules={[{ required: true, message: t('deptSettings.toast.nameRequired') }]}>
          <Input />
        </Form.Item>
        <Form.Item label={t('deptSettings.field.leader')}>
          <AutoComplete
            aria-label={t('deptSettings.field.leader')}
            value={leaderText}
            placeholder={t('deptSettings.field.leaderPlaceholder')}
            options={employees.map((emp) => ({ value: leaderLabel(emp), label: leaderLabel(emp) }))}
            showSearch={{ filterOption: (input, option) => String(option?.label ?? '').includes(input) }}
            notFoundContent={t('common.label.none')}
            allowClear
            onChange={(text) => setTypedLeader(String(text ?? ''))}
            onSelect={(text) => setTypedLeader(String(text ?? ''))}
            onClear={() => setTypedLeader('')}
          />
        </Form.Item>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
          <Form.Item name="hide_dept" valuePropName="checked" noStyle>
            <Switch aria-label={t('deptSettings.field.hideDept')} />
          </Form.Item>
          <Text variant="body2">{t('deptSettings.field.hideDept')}</Text>
        </Box>
      </Form>
    </Modal>
  )
}
