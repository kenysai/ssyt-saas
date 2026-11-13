import { useState } from 'react'
import { Alert, Button, Tag, Tooltip } from 'antd'
import {
  CheckOutlined as ApproveIcon, CheckSquareOutlined as ApproveAllIcon, CloseOutlined as RejectIcon,
  CloudDownloadOutlined as SyncIcon, ReloadOutlined as RefreshIcon,
} from '@ant-design/icons'
import type { ColumnDef, RowSelection, SortModel } from '@/components/table/types'
import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast, DataTable, ListPageShell, SelectionBar, DEFAULT_PAGE_SIZE } from '@/components'
import { FilterBar } from '@/components/antd/FilterBar'
import { FilterSelect } from '@/components/antd/FilterControls'
import { useAuthStore } from '@/store/authStore'
import { Box, Text } from '@/ui'
import { wecomApi, PendingChange, PendingChangeStatus, SyncRecord } from '../api'
import { apiErrorMessage } from '@/utils/apiError'
import { sortParams } from '@/utils/tableSort'
import { listJoin } from '@/utils/list'

export type SyncEntityType = 'department' | 'employee'

const SYNC_PERMISSION: Record<SyncEntityType, string> = {
  department: 'wecom:sync-departments',
  employee: 'wecom:sync-employees',
}

const STATUS_COLORS: Record<PendingChangeStatus, string> = {
  pending: 'warning',
  approved: 'success',
  rejected: 'default',
  superseded: 'default',
}

// A change is new (green), a removal (red) or a conflict to settle (amber).
const changeColor = (type: string) => (type === 'create' ? 'success' : type === 'remove' ? 'error' : 'warning')

// A column of lines that each keep to one line (MUI's `Stack spacing`).
const LINES = { display: 'flex', flexDirection: 'column', gap: 0.25, py: 0.25, overflow: 'hidden' }

// Format a single field value in a pending change using department/employee name lookups.
function formatDiffValue(
  field: string,
  val: unknown,
  wxDeptNames: Record<string, string>,
  localDeptNames: Record<string, string>,
  t: (key: string, opts?: Record<string, unknown>) => string,
): string {
  if (val === undefined || val === null || val === '') return '—'

  const resolveDept = (raw: unknown): string => {
    const k = String(raw)
    if (k === '0' || k === '') return '—'
    const name = wxDeptNames[k] || localDeptNames[k]
    return name ? `${name} (#${k})` : `#${k}`
  }

  if (field === 'main_department_id' || field === 'wx_parent_id' || field === 'parentid' || field === 'parent_id') {
    return resolveDept(val)
  }
  if (field === 'department' || field === 'is_leader_in_dept') {
    if (Array.isArray(val)) {
      if (val.length === 0) return '—'
      if (field === 'department') {
        return listJoin(val.map(resolveDept))
      }
      return listJoin(val)
    }
    return resolveDept(val)
  }
  if (field === 'gender') {
    if (val === 'male' || val === '1' || val === 1) return t('common.gender.male', { defaultValue: '男' })
    if (val === 'female' || val === '2' || val === 2) return t('common.gender.female', { defaultValue: '女' })
    return String(val)
  }
  if (Array.isArray(val)) {
    return val.length ? listJoin(val) : '—'
  }
  return String(val)
}

// Renders the reviewable fields of a staged change as a readable summary.
function renderSummary(
  change: PendingChange,
  wxDeptNames: Record<string, string>,
  localDeptNames: Record<string, string>,
  t: (key: string, opts?: Record<string, unknown>) => string,
) {
  const proposed = change.proposed_data ?? {}
  const current = change.current_data ?? {}
  return change.diff_fields
    .filter((f) => f !== 'wecom_userid')
    .map((f) => {
      const label = t(`wecom.sync.review.field.${f}`, { defaultValue: f })
      const localStr = formatDiffValue(f, current[f], wxDeptNames, localDeptNames, t)
      const remoteStr = formatDiffValue(f, proposed[f], wxDeptNames, localDeptNames, t)
      return { field: f, label, local: localStr, remote: remoteStr }
    })
}

// Renders a human-readable summary for a newly staged ('create') record.
function renderCreateSummary(
  change: PendingChange,
  wxDeptNames: Record<string, string>,
  localDeptNames: Record<string, string>,
  t: (key: string, opts?: Record<string, unknown>) => string,
): string {
  const p = change.proposed_data ?? {}
  if (change.entity_type === 'department') {
    const parts: string[] = []
    const parentId = p.parentid ?? p.wx_parent_id
    if (parentId !== undefined && parentId !== null && String(parentId) !== '0') {
      const parentName = wxDeptNames[String(parentId)] || localDeptNames[String(parentId)]
      parts.push(`${t('wecom.sync.review.field.wx_parent_id', { defaultValue: '上级部门' })}: ${parentName ? `${parentName} (#${parentId})` : `#${parentId}`}`)
    }
    const leaders = Array.isArray(p.department_leader) ? p.department_leader : []
    if (leaders.length > 0) {
      parts.push(`${t('wecom.sync.review.field.department_leader', { defaultValue: '部门负责人' })}: ${listJoin(leaders)}`)
    }
    return parts.length > 0
      ? `${t('wecom.sync.review.newRecord')}（${parts.join(' · ')}）`
      : t('wecom.sync.review.newRecord')
  }
  const parts: string[] = []
  const mainDept = p.main_department ?? p.main_department_id
  if (mainDept) {
    const deptName = wxDeptNames[String(mainDept)] || localDeptNames[String(mainDept)]
    parts.push(`${t('wecom.sync.review.field.main_department_id', { defaultValue: '主部门' })}: ${deptName ? `${deptName} (#${mainDept})` : `#${mainDept}`}`)
  } else if (Array.isArray(p.department) && p.department.length > 0) {
    const d0 = String(p.department[0])
    const deptName = wxDeptNames[d0] || localDeptNames[d0]
    parts.push(`${t('wecom.sync.review.field.department', { defaultValue: '所属部门' })}: ${deptName ? `${deptName} (#${d0})` : `#${d0}`}`)
  }
  if (p.position) {
    parts.push(`${t('wecom.sync.review.field.position', { defaultValue: '岗位' })}: ${String(p.position)}`)
  }
  return parts.length > 0
    ? `${t('wecom.sync.review.newRecord')}（${parts.join(' · ')}）`
    : t('wecom.sync.review.newRecord')
}

// Reviews and triggers the WeCom sync of ONE kind of record. Departments and employees are
// separate pages with separate permissions (wecom:sync-departments / wecom:sync-employees):
// a department sync can remove departments from the whole organization.
export function SyncPanel({ entityType, embedded = false }: { entityType: SyncEntityType; embedded?: boolean }) {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  const canSync = useAuthStore(s => s.hasPermission(SYNC_PERMISSION[entityType]))

  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: DEFAULT_PAGE_SIZE })
  const [sortModel, setSortModel] = useState<SortModel>([])
  const [statusFilter, setStatusFilter] = useState<'' | PendingChangeStatus>('pending')
  const [selection, setSelection] = useState<RowSelection>({ type: 'include', ids: new Set() })
  const selectedIds = Array.from(selection.ids, Number)
  const clearSelection = () => setSelection({ type: 'include', ids: new Set() })
  const [batchLoading, setBatchLoading] = useState(false)

  const resetPage = () => {
    setPaginationModel((p) => ({ ...p, page: 0 }))
    clearSelection()
  }

  const { data, isLoading } = useQuery({
    queryKey: ['wecom', 'sync', 'pending', entityType, statusFilter, paginationModel, sortModel],
    queryFn: () => wecomApi.sync.listPending({
      status: statusFilter || undefined,
      entity_type: entityType,
      ...sortParams(sortModel),
      page: paginationModel.page + 1,
      page_size: paginationModel.pageSize,
    }),
    placeholderData: keepPreviousData,
    enabled: canSync,
  })

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['wecom', 'sync'] })

  const handleBatchReview = async (action: 'approve' | 'reject') => {
    setBatchLoading(true)
    try {
      const results = await Promise.allSettled(
        selectedIds.map((id) =>
          action === 'approve' ? wecomApi.sync.approvePending(id) : wecomApi.sync.rejectPending(id),
        ),
      )
      const done = results.filter((r) => r.status === 'fulfilled' && r.value.success).length
      const failed = selectedIds.length - done
      invalidate()
      clearSelection()
      if (failed > 0) {
        toast.warning(t('wecom.sync.review.batchPartial', { done, total: selectedIds.length, failed }))
      } else {
        toast.success(
          t(action === 'approve' ? 'wecom.sync.review.batchApproveSuccess' : 'wecom.sync.review.batchRejectSuccess', {
            count: done,
          }),
        )
      }
    } finally {
      setBatchLoading(false)
    }
  }

  const approveMutation = useMutation({
    mutationFn: (id: number) => wecomApi.sync.approvePending(id),
    onSuccess: (_d, id) => {
      toast.success(t('wecom.sync.review.approved'))
      invalidate()
      void id
    },
    onError: (err: unknown) => toast.error(apiErrorMessage(err, t('common.toast.actionFailed'))),
  })

  const rejectMutation = useMutation({
    mutationFn: (id: number) => wecomApi.sync.rejectPending(id),
    onSuccess: () => {
      toast.success(t('wecom.sync.review.rejected'))
      invalidate()
    },
    onError: (err: unknown) => toast.error(apiErrorMessage(err, t('common.toast.actionFailed'))),
  })

  const approveAllMutation = useMutation({
    mutationFn: (syncRecordId: number) => wecomApi.sync.approveAllNew(syncRecordId),
    onSuccess: (res) => {
      const applied = res?.success ? res.data.applied : 0
      toast.success(t('wecom.sync.review.appliedAll', { count: applied }))
      invalidate()
    },
    onError: (err: unknown) => toast.error(apiErrorMessage(err, t('common.toast.actionFailed'))),
  })

  // Bulk "approve all new" targets the sync run that produced the current queue.
  const activeRecordId = data?.success ? data.data.items[0]?.sync_record_id : undefined

  // Recent sync runs (history + refresh trigger context)
  const { data: historyData } = useQuery({
    queryKey: ['wecom', 'sync', 'records', entityType],
    queryFn: () => wecomApi.sync.listRecords(10),
    enabled: canSync,
  })
  const history: SyncRecord[] = (historyData?.success ? historyData.data : []).filter((r) => r.sync_type === entityType)

  // Triggering only stages changes for review; nothing is written until someone approves.
  const triggerMutation = useMutation({
    mutationFn: () => (entityType === 'department' ? wecomApi.sync.departments() : wecomApi.sync.employees()),
    onSuccess: (res) => {
      const staged = res?.success ? res.data.success_count : 0
      toast.success(t('wecom.sync.syncStarted', { count: staged }))
      invalidate()
    },
    onError: (err: unknown) => toast.error(apiErrorMessage(err, t('wecom.sync.syncFailed'))),
  })

  // Employees get their departments from the departments already linked to WeCom. With
  // none linked they would arrive without any, so say so before the first employee sync.
  const { data: statusData } = useQuery({
    queryKey: ['wecom', 'sync', 'status'],
    queryFn: () => wecomApi.sync.status(),
    enabled: canSync && entityType === 'employee',
  })
  const departmentsNotLinked = entityType === 'employee' && statusData?.success && statusData.data.linked_departments === 0

  const items = data?.success ? data.data.items : []
  const total = data?.success ? data.data.total : 0
  const wxDeptNames = data?.success ? (data.data.department_names ?? {}) : {}
  const localDeptNames = data?.success ? (data.data.local_department_names ?? {}) : {}
  const localEmpNames = data?.success ? (data.data.local_employee_names ?? {}) : {}

  // Without the permission for this kind there is nothing to show (admin passes automatically).
  if (!canSync) {
    return (
      <Box sx={{ p: 4, textAlign: 'center' }}>
        <Text variant="h5" color="error.main">{t('common.error.noAccess')}</Text>
        <Text variant="body1" color="text.secondary" sx={{ mt: 1, display: 'block' }}>{t('common.error.noAccessDetail')}</Text>
      </Box>
    )
  }

  const statusOptions = [
    { value: '', label: t('common.option.all') },
    { value: 'pending', label: t('wecom.sync.review.status.pending') },
    { value: 'approved', label: t('wecom.sync.review.status.approved') },
    { value: 'rejected', label: t('wecom.sync.review.status.rejected') },
    { value: 'superseded', label: t('wecom.sync.review.status.superseded') },
  ]

  const columns: ColumnDef[] = [
    { field: 'wecom_id', headerName: t('wecom.sync.review.wecomId'), width: 130 },
    {
      field: 'entity_name',
      headerName: entityType === 'department'
        ? t('wecom.sync.review.departmentName', { defaultValue: '部门名称 / 路径' })
        : t('wecom.sync.review.employeeName', { defaultValue: '员工姓名' }),
      width: entityType === 'department' ? 240 : 180,
      sortable: false,
      renderCell: ({ row }: { row: PendingChange }) => {
        const p = row.proposed_data ?? {}
        const c = row.current_data ?? {}
        if (row.entity_type === 'department') {
          const name = String(p.name || c.name || wxDeptNames[row.wecom_id] || (row.local_entity_id ? localDeptNames[String(row.local_entity_id)] : '') || '—')
          const fullPath = wxDeptNames[row.wecom_id] || (row.local_entity_id ? localDeptNames[String(row.local_entity_id)] : '')
          return (
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0, py: 0.5, overflow: 'hidden' }}>
              <Text variant="body2" sx={{ fontWeight: 500 }} noWrap title={name}>{name}</Text>
              {fullPath && fullPath !== name && (
                <Text variant="caption" color="text.secondary" noWrap title={fullPath}>{fullPath}</Text>
              )}
            </Box>
          )
        }
        const empName = String(
          p.name || c.name || (row.local_entity_id ? localEmpNames[String(row.local_entity_id)] : '') || row.wecom_id,
        )
        const alias = String(p.alias || c.alias || '')
        return (
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0, py: 0.5, overflow: 'hidden' }}>
            <Text variant="body2" sx={{ fontWeight: 500 }} noWrap title={empName}>
              {alias && !empName.includes(alias) ? `${empName} (${alias})` : empName}
            </Text>
            {row.local_entity_id && localEmpNames[String(row.local_entity_id)] && (
              <Text variant="caption" color="text.secondary" noWrap>
                {localEmpNames[String(row.local_entity_id)]}
              </Text>
            )}
          </Box>
        )
      },
    },
    {
      field: 'change_type', headerName: t('wecom.sync.review.changeType'), width: 110,
      renderCell: ({ row }: { row: PendingChange }) => (
        <Tag color={changeColor(row.change_type)}>{t(`wecom.sync.review.change.${row.change_type}`)}</Tag>
      ),
    },
    {
      field: 'summary', headerName: t('wecom.sync.review.differences'), flex: 1, minWidth: 300, sortable: false,
      renderCell: ({ row }: { row: PendingChange }) => {
        if (row.change_type === 'create') {
          const text = renderCreateSummary(row, wxDeptNames, localDeptNames, t)
          return <Text variant="body2" color="text.secondary" noWrap title={text}>{text}</Text>
        }
        if (row.change_type === 'remove') {
          return <Text variant="body2" color="error.main">{t(`wecom.sync.review.removeNote.${row.entity_type}`)}</Text>
        }
        const diffs = renderSummary(row, wxDeptNames, localDeptNames, t)
        if (diffs.length === 0) {
          return <Text variant="body2" color="text.secondary">{t('wecom.sync.review.noDiff')}</Text>
        }
        return (
          <Box sx={LINES}>
            {diffs.map((d) => {
              const line = `${d.label}: ${d.local} → ${d.remote}`
              return (
                <Text key={d.field} variant="caption" component="div" noWrap title={line}>
                  <Box component="span" sx={{ fontWeight: 600, color: 'text.primary' }}>{d.label}: </Box>
                  <Box component="span" sx={{ color: 'text.secondary' }}>{d.local}</Box>
                  <Box component="span" sx={{ mx: 0.5, color: 'warning.main', fontWeight: 600 }}>→</Box>
                  <Box component="span" sx={{ color: 'primary.main', fontWeight: 500 }}>{d.remote}</Box>
                </Text>
              )
            })}
          </Box>
        )
      },
    },
    {
      field: 'status', headerName: t('common.label.status'), width: 110,
      renderCell: ({ row }: { row: PendingChange }) => (
        <Tag color={STATUS_COLORS[row.status]}>{t(`wecom.sync.review.status.${row.status}`)}</Tag>
      ),
    },
    {
      field: 'actions', headerName: t('common.label.actions'), width: 120, sortable: false,
      renderCell: ({ row }: { row: PendingChange }) => (
        row.status !== 'pending' ? (
          <Text variant="caption" color="text.secondary">{t('wecom.sync.review.reviewed')}</Text>
        ) : (
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
            <Button size="small" color="green" variant="solid"
              icon={<ApproveIcon aria-hidden />}
              disabled={approveMutation.isPending}
              onClick={() => approveMutation.mutate(row.id)}>
              {t('wecom.sync.review.approve')}
            </Button>
            <Button size="small" danger
              icon={<RejectIcon aria-hidden />}
              disabled={rejectMutation.isPending}
              onClick={() => rejectMutation.mutate(row.id)}>
              {t('wecom.sync.review.reject')}
            </Button>
          </Box>
        )
      ),
    },
  ]

  const actions = (
    <>
      <Tooltip title={t('common.action.refresh')}>
        <Button size="small" type="text" onClick={invalidate} aria-label={t('common.action.refresh')} icon={<RefreshIcon aria-hidden />} />
      </Tooltip>
      <Button icon={<SyncIcon aria-hidden />}
        disabled={triggerMutation.isPending}
        onClick={() => triggerMutation.mutate()}>
        {t(entityType === 'department' ? 'wecom.sync.triggerDepartments' : 'wecom.sync.triggerEmployees')}
      </Button>
      <Button type="primary" icon={<ApproveAllIcon aria-hidden />}
        disabled={!activeRecordId || approveAllMutation.isPending}
        onClick={() => activeRecordId && approveAllMutation.mutate(activeRecordId)}>
        {t('wecom.sync.review.approveAll')}
      </Button>
    </>
  )

  const filters = (
    // The filter row keeps one control height; the name is on the control, as on the month range.
    <FilterSelect
      label={t('common.label.status')}
      value={statusFilter}
      onChange={(value: '' | PendingChangeStatus) => { setStatusFilter(value); resetPage() }}
      options={statusOptions}
      style={{ width: 130 }}
    />
  )

  const selectionBar = (
    <SelectionBar count={selectedIds.length} onClear={clearSelection}>
      <Button
        size="small"
        color="green"
        variant="solid"
        icon={<ApproveIcon aria-hidden />}
        disabled={batchLoading}
        onClick={() => handleBatchReview('approve')}
      >
        {t('wecom.sync.review.batchApprove')}
      </Button>
      <Button
        size="small"
        color="danger"
        variant="outlined"
        icon={<RejectIcon aria-hidden />}
        disabled={batchLoading}
        onClick={() => handleBatchReview('reject')}
      >
        {t('wecom.sync.review.batchReject')}
      </Button>
    </SelectionBar>
  )

  const body = (
    <>
      {departmentsNotLinked && (
        <Alert type="warning" showIcon title={t('wecom.sync.departmentsFirst')} style={{ marginBottom: 16, flexShrink: 0 }} />
      )}
      <Box sx={embedded ? { flex: 1, minHeight: 320, display: 'flex', flexDirection: 'column' } : { height: '100%' }}>
        <DataTable
          rows={items} columns={columns} loading={isLoading}
          checkboxSelection
          isRowSelectable={(params) => params.row.status === 'pending'}
          rowSelectionModel={selection}
          onRowSelectionModelChange={setSelection}
          rowCount={total} paginationMode="server"
          paginationModel={paginationModel} onPaginationModelChange={setPaginationModel}
          sortingMode="server"
          sortModel={sortModel}
          onSortModelChange={(model) => { setSortModel(model); setPaginationModel(m => ({ ...m, page: 0 })) }}
        />
      </Box>

      {/* 同步历史 */}
      <Box sx={{ mt: 2, flexShrink: 0 }}>
        <Text variant="subtitle1" sx={{ mb: 1, display: 'block' }}>{t('wecom.sync.history')}</Text>
        {history.length === 0 ? (
          <Text variant="body2" color="text.secondary">{t('wecom.sync.noHistory')}</Text>
        ) : (
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
            {history.map((r) => (
              <Text key={r.id} variant="caption" component="div" color="text.secondary">
                {`#${r.id} ${r.sync_type} · ${r.status} · ${r.success_count}/${r.total_count} · ${new Date(r.started_at).toLocaleString()}${r.error_message ? ` · ${r.error_message}` : ''}`}
              </Text>
            ))}
          </Box>
        )}
      </Box>
    </>
  )

  // Embedded in Settings the host provides the page frame; on its own it is a full page.
  if (embedded) {
    return (
      <Box sx={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, height: '100%' }}>
        <FilterBar filters={filters} actions={actions} />
        <Box sx={{ mb: selectedIds.length > 0 ? 1 : 0, flexShrink: 0 }}>{selectionBar}</Box>
        {body}
      </Box>
    )
  }
  return (
    <ListPageShell actions={actions} filters={filters} selectionBar={selectionBar}>
      {body}
    </ListPageShell>
  )
}

/** The employees sync page (a sub-view of employee management). */
export function SyncReviewPage() {
  return <SyncPanel entityType="employee" />
}
