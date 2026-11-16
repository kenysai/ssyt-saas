import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AutoComplete, Button, Form, Input, Modal, Spin } from 'antd'
import { InfoHint, useToast } from '@/components'
import { Box } from '@/ui'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { employeeApi, type EmployeeOption } from '@/modules/employee/api'
import { projectApi } from '@/modules/project/api'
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

interface RemarkValues {
  employee_text: string // what the employee box shows; the employee it names is the one being written about
  // The chosen person's id, kept beside the text: the box's own words are what the server searches by, so once
  // "name (number)" is in it the list no longer holds that person and looking them up again would lose the choice.
  employee_id?: number
  project_name: string
  remark: string
}

// The server counts characters, not UTF-16 units (an emoji is one).
const charCount = (s: string) => Array.from(s).length

// The box holding the fields already spaces them out; antd's own item margin would be added on top of it.
const NO_ITEM_MARGIN = { marginBottom: 0 }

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

  // The boxes and the remark itself live in the form; what they say is what the server is asked for.
  const [form] = Form.useForm<RemarkValues>()
  const employeeText = Form.useWatch('employee_text', form) ?? ''
  const remark = Form.useWatch('remark', form) ?? ''
  const debouncedInput = useDebouncedValue(employeeText.trim())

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

  // A name that matches nobody in the list is not a choice: it leaves the dialog with nothing to send. The id kept
  // beside the text is what the box last matched, so the choice outlives the search that found it.
  const pickedEmployeeId = Form.useWatch('employee_id', form)
  const employeeId = presetEmployee?.id ?? pickedEmployeeId
  const pickedProjectId = (name: string) => presetProject?.id ?? projects.find((p) => p.name === name)?.id
  const trimmed = remark.trim()
  const length = charCount(trimmed)
  const tooLong = length > CHANGE_REMARK_MAX

  const mutation = useMutation({
    mutationFn: (values: RemarkValues) =>
      allocationApi.addChangeRemark({
        employee_id: (presetEmployee?.id ?? values.employee_id)!,
        project_id: pickedProjectId(values.project_name),
        assignment_id: preset?.assignmentId ?? undefined,
        remark: values.remark.trim(),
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
          onClick={() => form.submit()}
        >
          {t('common.action.save')}
        </Button>,
      ]}
    >
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, fontSize: 16, fontWeight: 600, mb: 2 }}>
        {t('allocation.dialog.addRemark')}
        <InfoHint title={t('allocation.dialog.remarkHint')} />
      </Box>
      <Form
        form={form}
        layout="vertical"
        onFinish={(values) => mutation.mutate(values)}
        // The box's words are what the server searches by: keep the id of whoever they matched, the way the old state
        // did, so the choice is not lost when the search it produced comes back without them.
        onValuesChange={(changed: Partial<RemarkValues>) => {
          if (!('employee_text' in changed)) return
          const matched = employees.find((e) => employeeLabel(e) === changed.employee_text)
          if (matched?.id !== form.getFieldValue('employee_id')) form.setFieldValue('employee_id', matched?.id)
        }}
        initialValues={{
          employee_text: presetEmployee ? `${presetEmployee.name}${presetEmployee.employee_no ? ` (${presetEmployee.employee_no})` : ''}` : '',
          project_name: presetProject?.name ?? '',
          remark: '',
        }}
      >
        <Form.Item name="employee_id" noStyle><Input type="hidden" /></Form.Item>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
          {presetEmployee ? (
            <Form.Item name="employee_text" label={t('allocation.dialog.remarkEmployee')} style={NO_ITEM_MARGIN}>
              <Input disabled />
            </Form.Item>
          ) : (
            <Form.Item name="employee_text" label={t('allocation.dialog.remarkEmployee')} required style={NO_ITEM_MARGIN}>
              <AutoComplete
                autoFocus
                options={employees.map((e) => ({ value: employeeLabel(e), label: employeeLabel(e) }))}
                // the server does the searching: do not filter its answer again
                filterOption={false}
                notFoundContent={employeesLoading ? <Spin size="small" /> : null}
                placeholder={t('allocation.placeholder.searchEmployee')}
              />
            </Form.Item>
          )}
          {presetProject ? (
            <Form.Item name="project_name" label={t('allocation.dialog.remarkProject')} style={NO_ITEM_MARGIN}>
              <Input disabled />
            </Form.Item>
          ) : (
            <Form.Item name="project_name" label={t('allocation.dialog.remarkProject')} style={NO_ITEM_MARGIN}>
              <AutoComplete
                options={projects.map((p) => ({ value: p.name, label: p.name }))}
                filterOption={(input, option) => String(option?.value ?? '').toLowerCase().includes(input.toLowerCase())}
              />
            </Form.Item>
          )}
          <Form.Item
            name="remark"
            label={t('allocation.dialog.remarkText')}
            required
            style={NO_ITEM_MARGIN}
            validateStatus={tooLong ? 'error' : undefined}
            extra={t('allocation.dialog.remarkCount', { count: length, max: CHANGE_REMARK_MAX })}
          >
            <Input.TextArea
              autoFocus={!!presetEmployee}
              autoSize={{ minRows: 3, maxRows: 8 }}
            />
          </Form.Item>
        </Box>
      </Form>
    </Modal>
  )
}
