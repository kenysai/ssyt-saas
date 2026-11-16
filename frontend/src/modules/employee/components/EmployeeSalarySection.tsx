import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button, Form, Input, Modal, Select, Tag, Tooltip } from 'antd'
import { DeleteOutlined as DeleteOutlineIcon } from '@ant-design/icons'
import { ConfirmDialog, useToast } from '@/components'
import { Box, Loading, Text } from '@/ui'
import { apiErrorMessage } from '@/utils/apiError'
import { employeeApi, type EmployeeSalaryRecord } from '../api'

interface Props {
  employeeId: number
  canEdit: boolean // employee:edit-salary
}

interface SalaryFormValues {
  salary: string
  salary_frequency: string
  effective_date: string
  reason: string
}

const FREQUENCIES = ['monthly', 'annual', 'hourly'] as const
const today = () => new Date().toISOString().substring(0, 10)
const emptyForm = (): SalaryFormValues => ({ salary: '', salary_frequency: 'monthly', effective_date: today(), reason: '' })

/** The pay of an employee: what is in force today, and the records it came from. */
export function EmployeeSalarySection({ employeeId, canEdit }: Props) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const queryKey = ['employees', employeeId, 'salary-records']

  const { data, isError } = useQuery({ queryKey, queryFn: () => employeeApi.listSalaryRecords(employeeId) })
  const records: EmployeeSalaryRecord[] = data?.success ? data.data : []
  const current = records.find(r => r.status === 'current')
  const hasOnboarding = records.some(r => r.kind === 'onboarding')

  const [dialogOpen, setDialogOpen] = useState(false)
  // The dialog's values live in the form; saving is guarded by an amount and a date, which the button says.
  const [form] = Form.useForm<SalaryFormValues>()
  const salary = Form.useWatch('salary', form) ?? ''
  const effectiveDate = Form.useWatch('effective_date', form) ?? ''
  const [deleting, setDeleting] = useState<EmployeeSalaryRecord | null>(null)

  const freqLabel = (f: string) => t(`employee.hr.frequency${f.charAt(0).toUpperCase()}${f.slice(1)}`)
  const amount = (r: EmployeeSalaryRecord) => `${r.salary.toLocaleString()} ${freqLabel(r.salary_frequency)}`

  const createMutation = useMutation({
    mutationFn: (values: SalaryFormValues) => employeeApi.createSalaryRecord(employeeId, {
      salary: Number(values.salary),
      salary_frequency: values.salary_frequency,
      effective_date: values.effective_date,
      reason: values.reason || undefined,
    }),
    onSuccess: () => {
      toast.success(t('employee.toast.salarySaveSuccess'))
      queryClient.invalidateQueries({ queryKey })
      setDialogOpen(false)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('employee.toast.salarySaveError'))),
  })

  const deleteMutation = useMutation({
    mutationFn: (recordId: number) => employeeApi.deleteSalaryRecord(employeeId, recordId),
    onSuccess: () => {
      toast.success(t('employee.toast.salaryDeleteSuccess'))
      queryClient.invalidateQueries({ queryKey })
      setDeleting(null)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('employee.toast.salaryDeleteError'))),
  })

  const openAdd = () => {
    form.setFieldsValue(emptyForm())
    setDialogOpen(true)
  }
  const valid = Number(salary) > 0 && !!effectiveDate

  if (isError) return <Text variant="body2" color="error">{t('employee.hr.loadError')}</Text>
  if (!data) return <Loading size="small" />

  return (
    <Box>
      <Box sx={{ display: 'flex', alignItems: 'baseline', justifyContent: 'space-between', gap: 1 }}>
        <Box>
          <Text variant="caption" color="text.secondary">{t('employee.hr.currentSalary')}</Text>
          <Text variant="h6" sx={{ lineHeight: 1.3 }}>{current ? amount(current) : t('employee.hr.none')}</Text>
          {current && <Text variant="caption" color="text.secondary">{t('employee.hr.sinceDate', { date: current.effective_date.substring(0, 10) })}</Text>}
        </Box>
        {canEdit && (
          <Button size="small" onClick={openAdd}>
            {hasOnboarding ? t('employee.hr.addAdjustment') : t('employee.hr.addOnboarding')}
          </Button>
        )}
      </Box>

      {records.length > 0 && (
        <Box component="ul" sx={{ listStyle: 'none', m: 0, mt: 1.5, p: 0, borderTop: '1px solid', borderColor: 'divider' }}>
          {records.map(r => (
            <Box component="li" key={r.id} sx={{ display: 'flex', alignItems: 'center', gap: 1, py: 1, borderBottom: '1px solid', borderColor: 'divider' }}>
              <Box sx={{ flex: 1, minWidth: 0 }}>
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, flexWrap: 'wrap' }}>
                  <Text variant="body2" sx={{ fontWeight: 600 }}>{amount(r)}</Text>
                  <Tag>{t(`employee.hr.kind.${r.kind}`)}</Tag>
                  {r.status === 'pending' && <Tag color="warning">{t('employee.hr.pending')}</Tag>}
                  {r.status === 'current' && <Tag color="success">{t('employee.hr.current')}</Tag>}
                </Box>
                <Text variant="caption" color="text.secondary">
                  {r.effective_date.substring(0, 10)}{r.reason ? ` · ${r.reason}` : ''}{r.created_by ? ` · ${r.created_by}` : ''}
                </Text>
              </Box>
              {canEdit && (
                <Tooltip title={t('common.action.delete')}>
                  <Button
                    type="text"
                    size="small"
                    aria-label={t('common.action.delete')}
                    icon={<DeleteOutlineIcon aria-hidden />}
                    onClick={() => setDeleting(r)}
                  />
                </Tooltip>
              )}
            </Box>
          ))}
        </Box>
      )}

      <Modal
        open={dialogOpen}
        title={hasOnboarding ? t('employee.hr.addAdjustment') : t('employee.hr.addOnboarding')}
        width={640}
        onCancel={() => setDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="submit" type="primary" onClick={() => form.submit()} disabled={!valid || createMutation.isPending}>
            {t('employee.hr.save')}
          </Button>,
        ]}
      >
        <Form form={form} layout="vertical" onFinish={(values) => createMutation.mutate(values)} initialValues={emptyForm()}>
          <Form.Item name="salary" label={t('employee.field.salary')} required>
            <Input type="number" placeholder={t('employee.hr.salaryPlaceholder')} />
          </Form.Item>
          <Form.Item name="salary_frequency" label={t('employee.field.salaryFrequency')}>
            <Select options={FREQUENCIES.map(f => ({ value: f, label: freqLabel(f) }))} />
          </Form.Item>
          <Form.Item name="effective_date" label={t('employee.field.effectiveDate')} required>
            <Input type="date" />
          </Form.Item>
          <Form.Item name="reason" label={t('employee.hr.reason')}>
            <Input.TextArea autoSize={{ minRows: 2, maxRows: 6 }} maxLength={500} />
          </Form.Item>
        </Form>
      </Modal>

      <ConfirmDialog
        open={!!deleting}
        title={t('employee.hr.deleteTitle')}
        message={t('employee.hr.deleteConfirm', { date: deleting?.effective_date.substring(0, 10) ?? '' })}
        onConfirm={() => deleting && deleteMutation.mutate(deleting.id)}
        onCancel={() => setDeleting(null)}
        confirmColor="error"
        confirmText={t('common.action.delete')}
        loading={deleteMutation.isPending}
      />
    </Box>
  )
}
