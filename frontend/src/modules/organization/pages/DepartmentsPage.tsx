import { useMemo, useState } from 'react'
import { Alert, Button, Spin, Tooltip } from 'antd'
import { PlusOutlined as AddIcon, ReloadOutlined as RefreshIcon, UploadOutlined as UploadIcon } from '@ant-design/icons'
import { Box } from '@/ui'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { departmentApi, type Department } from '../api'
import { employeeApi } from '@/modules/employee/api'
import { DepartmentDeleteDialog } from '../components/DepartmentDeleteDialog'
import { DepartmentFormDialog } from '../components/DepartmentFormDialog'
import { DepartmentImportDialog } from '../components/DepartmentImportDialog'
import { DepartmentTree } from '../components/DepartmentTree'
import { DeptDetailPanel } from '../components/DeptDetailPanel'
import { findDepartment, flattenWithPath } from '../deptTree'
import { ListPageShell } from '@/components'
import { useAuthStore } from '@/store/authStore'

// Backend clamps page_size to this; a department's people are all listed on the right.
const FULL_PAGE_SIZE = 1000

// The organization: the tree of departments on the left (managed in place with the edit right), the people of the
// chosen department on the right.
export function DepartmentsPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const canEdit = useAuthStore((s) => s.hasPermission('department:edit'))
  const [selectedId, setSelectedId] = useState<number | undefined>()
  const [form, setForm] = useState<{ editing: Department | null; parentId?: number } | null>(null)
  const [deleting, setDeleting] = useState<Department | null>(null)
  const [importOpen, setImportOpen] = useState(false)

  const { data: treeData, isLoading } = useQuery({
    queryKey: ['departments', 'tree'],
    queryFn: departmentApi.tree,
  })
  const departments = useMemo(() => (treeData?.success ? treeData.data.departments : []), [treeData])

  // The tree does not carry the leader's name; the department itself does.
  const { data: detailData } = useQuery({
    queryKey: ['departments', 'detail', selectedId],
    queryFn: () => departmentApi.get(selectedId!),
    enabled: selectedId !== undefined,
  })

  const { data: deptEmployeeData, isLoading: deptEmpLoading } = useQuery({
    queryKey: ['employees', 'by-dept', selectedId],
    queryFn: () => employeeApi.list({ department_id: selectedId, employment: 'current', page_size: FULL_PAGE_SIZE }),
    enabled: selectedId !== undefined,
  })

  const selected = selectedId !== undefined ? findDepartment(departments, selectedId) : undefined
  const selectedDetail = selected ? { ...selected, ...(detailData?.success ? { leader: detailData.data.leader } : {}) } : undefined
  const selectedPath = selected ? flattenWithPath(departments).find((d) => d.id === selected.id)?.path : undefined
  const employees = deptEmployeeData?.success ? deptEmployeeData.data.items : []

  // Warn when the backend page_size cap cut the list short.
  const truncation = deptEmployeeData?.success && deptEmployeeData.data.total > deptEmployeeData.data.items.length
    ? { shown: deptEmployeeData.data.items.length, total: deptEmployeeData.data.total }
    : null

  if (isLoading) {
    return (
      <Box role="progressbar" aria-label={t('common.label.loading')} sx={{ display: 'flex', justifyContent: 'center', alignItems: 'center', minHeight: 400 }}>
        <Spin />
      </Box>
    )
  }

  return (
    <ListPageShell
      actions={
        <>
          <Tooltip title={t('common.action.refresh')}>
            <Button size="small" type="text" onClick={() => queryClient.invalidateQueries({ queryKey: ['departments'] })} aria-label={t('common.action.refresh')} icon={<RefreshIcon aria-hidden />} />
          </Tooltip>
          {canEdit && (
            <>
              <Button icon={<UploadIcon aria-hidden />} onClick={() => setImportOpen(true)}>{t('deptSettings.action.import')}</Button>
              <Button type="primary" icon={<AddIcon aria-hidden />} onClick={() => setForm({ editing: null })}>{t('deptSettings.addRoot')}</Button>
            </>
          )}
        </>
      }
    >
      <Box
        sx={{
          height: '100%',
          display: 'flex',
          flexDirection: { xs: 'column', md: 'row' },
          border: '1px solid',
          borderColor: 'divider',
          borderRadius: '12px',
          overflow: 'hidden',
        }}
      >
        <Box
          sx={{
            width: { xs: '100%', md: 320 },
            flexShrink: 0,
            maxHeight: { xs: 280, md: 'none' },
            overflow: 'auto',
            p: 1.5,
            // widths, not the shorthand: a responsive `1px solid` would reset the colour to the text colour
            borderStyle: 'solid',
            borderWidth: 0,
            borderRightWidth: { xs: 0, md: 1 },
            borderBottomWidth: { xs: 1, md: 0 },
            borderColor: 'divider',
          }}
        >
          <DepartmentTree
            departments={departments}
            selectedId={selectedId}
            canEdit={canEdit}
            onSelect={setSelectedId}
            onAdd={(parentId) => setForm({ editing: null, parentId })}
            onEdit={(dept) => setForm({ editing: dept })}
            onDelete={setDeleting}
          />
        </Box>
        <Box sx={{ flex: 1, minWidth: 0, minHeight: 0, overflow: 'auto' }}>
          {truncation && (
            <Box sx={{ m: 2, mb: 0 }}>
              <Alert type="warning" showIcon title={t('common.message.dataTruncated', { shown: truncation.shown, total: truncation.total })} />
            </Box>
          )}
          <DeptDetailPanel
            departmentId={selected?.id}
            departmentName={selected?.name}
            department={selectedDetail}
            departments={departments}
            path={selectedPath}
            employees={employees}
            isLoading={selectedId !== undefined && deptEmpLoading}
          />
        </Box>
      </Box>

      <DepartmentFormDialog open={!!form} editing={form?.editing ?? null} parentId={form?.parentId} onClose={() => setForm(null)} />
      <DepartmentDeleteDialog
        department={deleting}
        departments={departments}
        onClose={() => setDeleting(null)}
        onDeleted={(id) => setSelectedId((current) => (current === id ? undefined : current))}
      />
      <DepartmentImportDialog open={importOpen} onClose={() => setImportOpen(false)} />
    </ListPageShell>
  )
}
