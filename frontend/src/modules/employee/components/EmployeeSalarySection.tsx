import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button, Input, Modal, Select, Tag, Tooltip } from 'antd'
import { DeleteOutlined as DeleteOutlineIcon } from '@ant-design/icons'
import { ConfirmDialog, useToast } from '@/components'
import { Box, Field, Text } from '@/ui'
import { apiErrorMessage } from '@/utils/apiError'
import { employeeApi, type EmployeeSalaryRecord } from '../api'

interface Props {
  employeeId: number
  canEdit: boolean // employee:edit-salary
}

const FREQUENCIES = ['monthly', 'annual', 'hourly'] as const
const today = () => new Date().toISOString().substring(0, 10)
const emptyForm = () => ({ salary: '', salary_frequency: 'monthly', effective_date: today(), reason: '' })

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
  const [form, setForm] = useState(emptyForm())
  const [deleting, setDeleting] = useState<EmployeeSalaryRecord | null>(null)

  const freqLabel = (f: string) => t(`employee.hr.frequency${f.charAt(0).toUpperCase()}${f.slice(1)}`)
  const amount = (r: EmployeeSalaryRecord) => `${r.salary.toLocaleString()} ${freqLabel(r.salary_frequency)}`

  const createMutation = useMutation({
    mutationFn: () => employeeApi.createSalaryRecord(employeeId, {
      salary: Number(form.salary),
      salary_frequency: form.salary_frequency,
      effective_date: form.effective_date,
      reason: form.reason || undefined,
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
    setForm(emptyForm())
    setDialogOpen(true)
  }
  const valid = Number(form.salary) > 0 && !!form.effective_date

  if (isError) return <Text variant="body2" color="error">{t('employee.hr.loadError')}</Text>
  if (!data) return <Text variant="body2" color="text.secondary">{t('common.message.loading')}</Text>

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
                    icon={<DeleteOutlineIcon />}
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
          <Button key="submit" type="primary" onClick={() => createMutation.mutate()} disabled={!valid || createMutation.isPending}>
            {t('employee.hr.save')}
          </Button>,
        ]}
      >
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Field label={t('employee.field.salary')} required>
            <Input
              type="number"
              value={form.salary}
              placeholder={t('employee.hr.salaryPlaceholder')}
              onChange={e => setForm({ ...form, salary: e.target.value })}
            />
          </Field>
          <Field label={t('employee.field.salaryFrequency')}>
            <Select
              value={form.salary_frequency}
              onChange={value => setForm({ ...form, salary_frequency: value })}
              options={FREQUENCIES.map(f => ({ value: f, label: freqLabel(f) }))}
            />
          </Field>
          <Field label={t('employee.field.effectiveDate')} required>
            <Input
              type="date"
              value={form.effective_date}
              onChange={e => setForm({ ...form, effective_date: e.target.value })}
            />
          </Field>
          <Field label={t('employee.hr.reason')}>
            <Input.TextArea
              autoSize={{ minRows: 2, maxRows: 6 }}
              maxLength={500}
              value={form.reason}
              onChange={e => setForm({ ...form, reason: e.target.value })}
            />
          </Field>
        </Box>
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
