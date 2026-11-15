import { Alert, Button, Form, Modal, Select } from 'antd'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { departmentApi, type Department } from '../api'
import { flattenWithPath } from '../deptTree'
import { useToast } from '@/components'
import { Box, Loading, Text } from '@/ui'
import { apiErrorMessage } from '@/utils/apiError'

interface DepartmentDeleteDialogProps {
  // The department to delete; null while the dialog is closed.
  department: Department | null
  // The whole tree: where the people of the department can go.
  departments: Department[]
  onClose: () => void
  onDeleted: (id: number) => void
}

// What the dialog asks when the department still has people in it: where they go.
interface DeleteValues {
  move_to: number | null
}

// Deleting a department: one with sub-departments is refused; one with people (or WeCom mappings) in it needs a
// department to hand them to.
export function DepartmentDeleteDialog({ department, departments, onClose, onDeleted }: DepartmentDeleteDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [form] = Form.useForm<DeleteValues>()
  // Where the people of a deleted department go; the dialog asks for it only when the department still has any.
  const moveTo = Form.useWatch('move_to', form) ?? null

  // What is still in the department being deleted decides what the dialog asks.
  const { data: usageData, isLoading: usageLoading } = useQuery({
    queryKey: ['departments', 'usage', department?.id],
    queryFn: () => departmentApi.usage(department!.id),
    enabled: !!department,
    gcTime: 0,
  })
  const usage = usageData?.success ? usageData.data : null
  const inUse = !!usage && (usage.member_count > 0 || usage.mapping_count > 0)
  // Projects are not handed over with the people: while the department is their BU, it cannot go at all.
  const hasProjects = !!usage && usage.project_count > 0

  const close = () => {
    form.resetFields()
    onClose()
  }

  const deleteMutation = useMutation({
    mutationFn: ({ id, to }: { id: number; to?: number }) => departmentApi.delete(id, to),
    onSuccess: (_, { id }) => {
      toast.success(t('deptSettings.toast.deleteSuccess'))
      queryClient.invalidateQueries({ queryKey: ['departments'] })
      queryClient.invalidateQueries({ queryKey: ['employees'] })
      onDeleted(id)
      close()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('deptSettings.toast.deleteFailed'))),
  })

  // The one thing the dialog asks for lives in the form; a department without people in it needs nothing answered.
  const submit = ({ move_to }: DeleteValues) => {
    if (department) deleteMutation.mutate({ id: department.id, to: move_to ?? undefined })
  }

  return (
    <Modal
      open={!!department}
      title={t('deptSettings.delete.title')}
      width={640}
      onCancel={close}
      destroyOnHidden
      footer={[
        <Button key="cancel" onClick={close}>{t('common.action.cancel')}</Button>,
        <Button
          key="ok"
          type="primary"
          danger
          disabled={!usage || hasProjects || usage.child_count > 0 || deleteMutation.isPending || (inUse && !moveTo)}
          onClick={() => form.submit()}
        >
          {inUse && !hasProjects ? t('deptSettings.delete.confirmMove') : t('common.action.delete')}
        </Button>,
      ]}
    >
      <Form form={form} layout="vertical" onFinish={submit} initialValues={{ move_to: null }}>
        {usageLoading || !usage ? (
          <Loading size="small" sx={{ py: 2 }} />
        ) : hasProjects ? (
          <Alert type="warning" showIcon title={t('deptSettings.delete.hasProjects', { name: department?.name, count: usage.project_count })} />
        ) : usage.child_count > 0 ? (
          <Alert type="warning" showIcon title={t('deptSettings.delete.hasChildren', { name: department?.name })} />
        ) : inUse ? (
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <Alert
              type="info"
              showIcon
              title={t('deptSettings.delete.inUse', { name: department?.name, members: usage.member_count, mappings: usage.mapping_count })}
            />
            <Form.Item name="move_to" label={t('deptSettings.delete.moveTo')} required style={{ marginBottom: 0 }}>
              <Select
                showSearch
                autoFocus
                optionFilterProp="label"
                options={flattenWithPath(departments)
                  .filter((d) => d.id !== department?.id)
                  .map((d) => ({ value: d.id, label: d.path }))}
              />
            </Form.Item>
          </Box>
        ) : (
          <Text>{t('deptSettings.delete.confirm', { name: department?.name })}</Text>
        )}
      </Form>
    </Modal>
  )
}
