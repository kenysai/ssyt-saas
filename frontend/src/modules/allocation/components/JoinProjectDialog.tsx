import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import dayjs from 'dayjs'
import { Alert, AutoComplete, Button, Form, Input, Modal } from 'antd'
import { useToast } from '@/components'
import { Box, Text } from '@/ui'
import { dateOnly } from '@/utils/date'
import { projectApi, type ProjectOption } from '@/modules/project/api'
import { allocationApi, type ProjectAssignment } from '../api'
import { invalidateAssignmentQueries, joinErrorMessage } from '../mutations'
import { ShareEditor } from './ShareEditor'
import { evenSplit, sharesValid, type ShareRow } from './shares'

interface Props {
  employee: { id: number; name: string } | null // open while there is one
  project?: ProjectOption // when given, the dialog joins this project and the choice is fixed
  onClose: () => void
  onDone: () => void
}

interface JoinValues {
  project_text: string // what the picker shows; the project it names is the one being joined
  role: string
  join_date: string
}

// The box holding the fields already spaces them out; antd's own item margin would be added on top of it.
const NO_ITEM_MARGIN = { marginBottom: 0 }

// what a project is called in the picker: its name, and its code when it has one
const projectLabel = (p: ProjectOption) => (p.code ? `${p.name} (${p.code})` : p.name)

// Assignments that still run on or after the join date: the new one shares the person's time with them.
function overlapping(existing: ProjectAssignment[], joinDate: string): ProjectAssignment[] {
  if (!joinDate) return []
  return existing.filter((a) => {
    const end = a.planned_leave || a.leave_date
    return !end || joinDate < dateOnly(end)
  })
}

// Puts a person on a project from a date. When they are already on other projects over those days the
// shares of all of them are set here, because the server only accepts a split that adds up to 100%.
export function JoinProjectDialog({ employee, project: fixedProject, onClose, onDone }: Props) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const employeeId = employee?.id

  // The project picked, the role and the join date live in the form; only the shares of the split stay here.
  const [form] = Form.useForm<JoinValues>()
  const [shares, setShares] = useState<{ key: string; values: number[] } | null>(null)
  const projectText = Form.useWatch('project_text', form) ?? ''
  const joinDate = Form.useWatch('join_date', form) ?? ''

  useEffect(() => {
    form.setFieldsValue({
      project_text: fixedProject ? projectLabel(fixedProject) : '',
      role: '',
      join_date: dayjs().format('YYYY-MM-DD'),
    })
    setShares(null)
  }, [employeeId, fixedProject, form])

  const { data: projectData } = useQuery({
    queryKey: ['projects', 'options', 'assignable'],
    queryFn: () => projectApi.options({ limit: 500 }),
    enabled: employeeId !== undefined && !fixedProject,
  })
  const { data: currentData } = useQuery({
    queryKey: ['allocations', 'assignments', { employee: employeeId, status: 'active' }],
    queryFn: () => allocationApi.listAssignments({ employee_id: employeeId, status: 'active', page: 1, page_size: 100 }),
    enabled: employeeId !== undefined,
  })
  const current = currentData?.success ? currentData.data.items : []
  const options = fixedProject ? [fixedProject] : (projectData?.success ? projectData.data : []).filter(
    (p) => p.status !== 'completed' && p.status !== 'cancelled' && !current.some((a) => a.project_id === p.id),
  )
  // one of the listed projects is what can be joined; anything typed else is not a choice
  const project = fixedProject ?? options.find((p) => projectLabel(p) === projectText) ?? null

  // the new project is row 0, followed by the assignments it overlaps
  const overlap = overlapping(current, joinDate)
  const key = overlap.map((a) => a.id).join(',')
  const values = shares && shares.key === key ? shares.values : evenSplit(overlap.length + 1)
  const rows: ShareRow[] = [
    { key: 0, label: project?.name ?? t('allocation.shares.newProject'), pct: values[0] },
    ...overlap.map((a, i) => ({ key: a.id, label: a.project?.name ?? `#${a.project_id}`, pct: values[i + 1] })),
  ]

  const mutation = useMutation({
    mutationFn: (join: JoinValues) => {
      const joining = fixedProject ?? options.find((p) => projectLabel(p) === join.project_text)
      const base = { employee_id: employeeId!, project_id: joining!.id, join_date: join.join_date, role: join.role.trim() || undefined }
      return allocationApi.createAssignment(
        overlap.length === 0
          ? { ...base, allocation_pct: 100 }
          : { ...base, allocation_pct: rows[0].pct, rebalance: rows.slice(1).map((r) => ({ assignment_id: r.key, allocation_pct: r.pct })) },
      )
    },
    onSuccess: () => {
      toast.success(t('allocation.toast.joinSuccess'))
      invalidateAssignmentQueries(queryClient)
      onDone()
    },
    onError: (e: unknown) => toast.error(joinErrorMessage(e, t)),
  })

  if (!employee) return null
  const sharesOk = overlap.length === 0 || sharesValid(rows)
  return (
    <Modal
      open
      title={t('allocation.dialog.joinProject')}
      width={480}
      onCancel={onClose}
      footer={[
        <Button key="cancel" onClick={onClose}>{t('common.action.cancel')}</Button>,
        <Button key="ok" type="primary" onClick={() => form.submit()} disabled={mutation.isPending || !project || !joinDate || !sharesOk}>
          {t('common.action.confirm')}
        </Button>,
      ]}
    >
      <Form
        form={form}
        layout="vertical"
        onFinish={(join) => mutation.mutate(join)}
        initialValues={{
          project_text: fixedProject ? projectLabel(fixedProject) : '',
          role: '',
          join_date: dayjs().format('YYYY-MM-DD'),
        }}
      >
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Alert type="info" showIcon title={t('allocation.dialog.employee', { name: employee.name })} />
          <Form.Item name="project_text" label={t('allocation.dialog.project')} required style={NO_ITEM_MARGIN}>
            <AutoComplete
              options={options.map((p) => ({ value: projectLabel(p) }))}
              filterOption={(input, option) => String(option?.value ?? '').toLowerCase().includes(input.toLowerCase())}
              // a chosen project can be taken back, as the autocomplete of the MUI days allowed
              allowClear
              disabled={!!fixedProject}
            />
          </Form.Item>
          <Form.Item name="role" label={t('allocation.dialog.role')} style={NO_ITEM_MARGIN}>
            <Input />
          </Form.Item>
          <Form.Item name="join_date" label={t('allocation.dialog.joinDate')} required style={NO_ITEM_MARGIN}>
            <Input type="date" />
          </Form.Item>
          {overlap.length === 0 ? (
            <Text variant="body2" color="text.secondary">{t('allocation.dialog.singleProjectHint')}</Text>
          ) : (
            <ShareEditor rows={rows} onChange={(k, pct) => setShares({ key, values: rows.map((r) => (r.key === k ? pct : r.pct)) })} />
          )}
        </Box>
      </Form>
    </Modal>
  )
}
