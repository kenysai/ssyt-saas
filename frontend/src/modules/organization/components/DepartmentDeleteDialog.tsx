import { useState } from 'react'
import { Alert, Button, Modal, Select, Spin } from 'antd'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { departmentApi, type Department } from '../api'
import { flattenWithPath } from '../deptTree'
import { useToast } from '@/components'
import { Box, Field, Text } from '@/ui'
import { apiErrorMessage } from '@/utils/apiError'

interface DepartmentDeleteDialogProps {
  // The department to delete; null while the dialog is closed.
  department: Department | null
  // The whole tree: where the people of the department can go.
  departments: Department[]
  onClose: () => void
  onDeleted: (id: number) => void
}

// Deleting a department: one with sub-departments is refused; one with people (or WeCom mappings) in it needs a
// department to hand them to.
export function DepartmentDeleteDialog({ department, departments, onClose, onDeleted }: DepartmentDeleteDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [moveTo, setMoveTo] = useState<{ id: number; path: string } | null>(null) // where the people of a deleted department go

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
    setMoveTo(null)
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
          onClick={() => department && deleteMutation.mutate({ id: department.id, to: moveTo?.id })}
        >
          {inUse && !hasProjects ? t('deptSettings.delete.confirmMove') : t('common.action.delete')}
        </Button>,
      ]}
    >
      {usageLoading || !usage ? (
        <Box sx={{ display: 'flex', justifyContent: 'center', py: 2 }}><Spin /></Box>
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
          <Field label={t('deptSettings.delete.moveTo')} required>
            <Select
              showSearch
              autoFocus
              optionFilterProp="label"
              value={moveTo?.id ?? null}
              onChange={(id: number | null) => {
                const picked = flattenWithPath(departments).find((d) => d.id === id)
                setMoveTo(picked ? { id: picked.id, path: picked.path } : null)
              }}
              options={flattenWithPath(departments)
                .filter((d) => d.id !== department?.id)
                .map((d) => ({ value: d.id, label: d.path }))}
            />
          </Field>
        </Box>
      ) : (
        <Text>{t('deptSettings.delete.confirm', { name: department?.name })}</Text>
      )}
    </Modal>
  )
}
