import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AutoComplete, Button, Input, Modal, Spin } from 'antd'
import { InfoHint, useToast } from '@/components'
import { Box, Field } from '@/ui'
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

// The server counts characters, not UTF-16 units (an emoji is one).
const charCount = (s: string) => Array.from(s).length

const employeeLabel = (e: EmployeeOption) => `${e.name} (${e.employee_no})`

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
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('allocation.toast.remarkFailed'))),
  })

  return (
    <Modal
      open
      width={640}
      onCancel={onClose}
      footer={[
        <Button key="cancel" onClick={onClose}>{t('common.action.cancel')}</Button>,
        <Button
          key="save"
          type="primary"
          disabled={!employeeId || !trimmed || tooLong || mutation.isPending}
          onClick={() => mutation.mutate()}
        >
          {t('common.action.save')}
        </Button>,
      ]}
    >
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, fontSize: 16, fontWeight: 600, mb: 2 }}>
        {t('allocation.dialog.addRemark')}
        <InfoHint title={t('allocation.dialog.remarkHint')} />
      </Box>
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
        {presetEmployee ? (
          <Field label={t('allocation.dialog.remarkEmployee')}>
            <Input
              disabled
              value={`${presetEmployee.name}${presetEmployee.employee_no ? ` (${presetEmployee.employee_no})` : ''}`}
            />
          </Field>
        ) : (
          <Field label={t('allocation.dialog.remarkEmployee')} required>
            <AutoComplete
              autoFocus
              value={employee ? employeeLabel(employee) : employeeInput}
              options={employees.map((e) => ({ value: employeeLabel(e), label: employeeLabel(e) }))}
              // the server does the searching: do not filter its answer again
              filterOption={false}
              onSearch={(text) => { setEmployeeInput(text); setEmployee(null) }}
              onChange={(text: string) => setEmployee(employees.find((e) => employeeLabel(e) === text) ?? null)}
              notFoundContent={employeesLoading ? <Spin size="small" /> : null}
              placeholder={t('allocation.placeholder.searchEmployee')}
            />
          </Field>
        )}
        {presetProject ? (
          <Field label={t('allocation.dialog.remarkProject')}>
            <Input disabled value={presetProject.name} />
          </Field>
        ) : (
          <Field label={t('allocation.dialog.remarkProject')}>
            <AutoComplete
              value={project ? project.name : undefined}
              options={projects.map((p) => ({ value: p.name, label: p.name }))}
              onChange={(name: string) => setProject(projects.find((p) => p.name === name) ?? null)}
              filterOption={(input, option) => String(option?.value ?? '').toLowerCase().includes(input.toLowerCase())}
            />
          </Field>
        )}
        <Field
          label={t('allocation.dialog.remarkText')}
          required
          error={tooLong}
          helperText={t('allocation.dialog.remarkCount', { count: length, max: CHANGE_REMARK_MAX })}
        >
          <Input.TextArea
            autoFocus={!!presetEmployee}
            autoSize={{ minRows: 3, maxRows: 8 }}
            value={remark}
            onChange={(e) => setRemark(e.target.value)}
          />
        </Field>
      </Box>
    </Modal>
  )
}
