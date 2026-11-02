import { useState } from 'react'
import {
  Alert, Box, Select, MenuItem, FormControl, InputLabel, Button, Typography, Chip, Stack, IconButton, Tooltip,
} from '@mui/material'
import {
  Check as ApproveIcon, Close as RejectIcon, DoneAll as ApproveAllIcon, Refresh as RefreshIcon,
  CloudDownload as SyncIcon,
} from '@mui/icons-material'
import { GridColDef, type GridRowSelectionModel, type GridSortModel } from '@mui/x-data-grid'
import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast, DataTable, ListPageShell, PageToolbar, SelectionBar, DEFAULT_PAGE_SIZE } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { wecomApi, PendingChange, PendingChangeStatus, SyncRecord } from '../api'
import { apiErrorMessage } from '@/utils/apiError'
import { sortParams } from '@/utils/tableSort'

export type SyncEntityType = 'department' | 'employee'

const SYNC_PERMISSION: Record<SyncEntityType, string> = {
  department: 'wecom:sync-departments',
  employee: 'wecom:sync-employees',
}

const STATUS_COLORS: Record<PendingChangeStatus, 'default' | 'success' | 'error' | 'warning'> = {
  pending: 'warning',
  approved: 'success',
  rejected: 'default',
  superseded: 'default',
}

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
        return val.map(resolveDept).join('、')
      }
      return val.join(', ')
    }
    return resolveDept(val)
  }
  if (field === 'gender') {
    if (val === 'male' || val === '1' || val === 1) return t('common.gender.male', { defaultValue: '男' })
    if (val === 'female' || val === '2' || val === 2) return t('common.gender.female', { defaultValue: '女' })
    return String(val)
  }
  if (Array.isArray(val)) {
    return val.length ? val.join(', ') : '—'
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
      parts.push(`${t('wecom.sync.review.field.department_leader', { defaultValue: '部门负责人' })}: ${leaders.join(', ')}`)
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
  const [sortModel, setSortModel] = useState<GridSortModel>([])
  const [statusFilter, setStatusFilter] = useState<'' | PendingChangeStatus>('pending')
  const [selection, setSelection] = useState<GridRowSelectionModel>({ type: 'include', ids: new Set() })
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
        <Typography variant="h5" color="error">{t('common.error.noAccess')}</Typography>
        <Typography variant="body1" color="text.secondary" sx={{ mt: 1 }}>{t('common.error.noAccessDetail')}</Typography>
      </Box>
    )
  }

  const columns: GridColDef[] = [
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
            <Stack spacing={0} sx={{ py: 0.5, overflow: 'hidden' }}>
              <Typography variant="body2" sx={{ fontWeight: 500 }} noWrap title={name}>{name}</Typography>
              {fullPath && fullPath !== name && (
                <Typography variant="caption" color="text.secondary" noWrap title={fullPath}>{fullPath}</Typography>
              )}
            </Stack>
          )
        }
        const empName = String(
          p.name || c.name || (row.local_entity_id ? localEmpNames[String(row.local_entity_id)] : '') || row.wecom_id,
        )
        const alias = String(p.alias || c.alias || '')
        return (
          <Stack spacing={0} sx={{ py: 0.5, overflow: 'hidden' }}>
            <Typography variant="body2" sx={{ fontWeight: 500 }} noWrap title={empName}>
              {alias && !empName.includes(alias) ? `${empName} (${alias})` : empName}
            </Typography>
            {row.local_entity_id && localEmpNames[String(row.local_entity_id)] && (
              <Typography variant="caption" color="text.secondary" noWrap>
                {localEmpNames[String(row.local_entity_id)]}
              </Typography>
            )}
          </Stack>
        )
      },
    },
    {
      field: 'change_type', headerName: t('wecom.sync.review.changeType'), width: 110,
      renderCell: ({ row }: { row: PendingChange }) => (
        <Chip size="small"
          color={row.change_type === 'create' ? 'success' : row.change_type === 'remove' ? 'error' : 'warning'}
          label={t(`wecom.sync.review.change.${row.change_type}`)} />
      ),
    },
    {
      field: 'summary', headerName: t('wecom.sync.review.differences'), flex: 1, minWidth: 300, sortable: false,
      renderCell: ({ row }: { row: PendingChange }) => {
        if (row.change_type === 'create') {
          const text = renderCreateSummary(row, wxDeptNames, localDeptNames, t)
          return <Typography variant="body2" color="text.secondary" noWrap title={text}>{text}</Typography>
        }
        if (row.change_type === 'remove') {
          return <Typography variant="body2" color="error">{t(`wecom.sync.review.removeNote.${row.entity_type}`)}</Typography>
        }
        const diffs = renderSummary(row, wxDeptNames, localDeptNames, t)
        if (diffs.length === 0) {
          return <Typography variant="body2" color="text.secondary">{t('wecom.sync.review.noDiff')}</Typography>
        }
        return (
          <Stack spacing={0.25} sx={{ py: 0.25, overflow: 'hidden' }}>
            {diffs.map((d) => {
              const line = `${d.label}: ${d.local} → ${d.remote}`
              return (
                <Typography key={d.field} variant="caption" component="div" noWrap title={line}>
                  <Box component="span" sx={{ fontWeight: 600, color: 'text.primary' }}>{d.label}: </Box>
                  <Box component="span" sx={{ color: 'text.secondary' }}>{d.local}</Box>
                  <Box component="span" sx={{ mx: 0.5, color: 'warning.main', fontWeight: 600 }}>→</Box>
                  <Box component="span" sx={{ color: 'primary.main', fontWeight: 500 }}>{d.remote}</Box>
                </Typography>
              )
            })}
          </Stack>
        )
      },
    },
    {
      field: 'status', headerName: t('common.label.status'), width: 110,
      renderCell: ({ row }: { row: PendingChange }) => (
        <Chip size="small" color={STATUS_COLORS[row.status]}
          label={t(`wecom.sync.review.status.${row.status}`)} />
      ),
    },
    {
      field: 'actions', headerName: t('common.label.actions'), width: 120, sortable: false,
      renderCell: ({ row }: { row: PendingChange }) => (
        row.status !== 'pending' ? (
          <Typography variant="caption" color="text.secondary">{t('wecom.sync.review.reviewed')}</Typography>
        ) : (
          <Stack direction="row" spacing={0.5}>
            <Button size="small" color="success"
              startIcon={<ApproveIcon />}
              disabled={approveMutation.isPending}
              onClick={() => approveMutation.mutate(row.id)}>
              {t('wecom.sync.review.approve')}
            </Button>
            <Button size="small" color="error"
              startIcon={<RejectIcon />}
              disabled={rejectMutation.isPending}
              onClick={() => rejectMutation.mutate(row.id)}>
              {t('wecom.sync.review.reject')}
            </Button>
          </Stack>
        )
      ),
    },
  ]

  const actions = (
    <>
      <Tooltip title={t('common.action.refresh')}>
        <IconButton size="small" onClick={invalidate} aria-label={t('common.action.refresh')}>
          <RefreshIcon fontSize="small" />
        </IconButton>
      </Tooltip>
      <Button variant="outlined" startIcon={<SyncIcon />}
        disabled={triggerMutation.isPending}
        onClick={() => triggerMutation.mutate()}>
        {t(entityType === 'department' ? 'wecom.sync.triggerDepartments' : 'wecom.sync.triggerEmployees')}
      </Button>
      <Button variant="contained" startIcon={<ApproveAllIcon />}
        disabled={!activeRecordId || approveAllMutation.isPending}
        onClick={() => activeRecordId && approveAllMutation.mutate(activeRecordId)}>
        {t('wecom.sync.review.approveAll')}
      </Button>
    </>
  )

  const filters = (
    <FormControl size="small" sx={{ width: 130 }}>
      <InputLabel>{t('common.label.status')}</InputLabel>
      <Select value={statusFilter} label={t('common.label.status')}
        onChange={(e) => { setStatusFilter(e.target.value); resetPage() }}>
        <MenuItem value="">{t('common.option.all')}</MenuItem>
        <MenuItem value="pending">{t('wecom.sync.review.status.pending')}</MenuItem>
        <MenuItem value="approved">{t('wecom.sync.review.status.approved')}</MenuItem>
        <MenuItem value="rejected">{t('wecom.sync.review.status.rejected')}</MenuItem>
        <MenuItem value="superseded">{t('wecom.sync.review.status.superseded')}</MenuItem>
      </Select>
    </FormControl>
  )

  const selectionBar = (
    <SelectionBar count={selectedIds.length} onClear={clearSelection}>
      <Button
        size="small"
        variant="contained"
        color="success"
        startIcon={<ApproveIcon />}
        disabled={batchLoading}
        onClick={() => handleBatchReview('approve')}
      >
        {t('wecom.sync.review.batchApprove')}
      </Button>
      <Button
        size="small"
        variant="outlined"
        color="error"
        startIcon={<RejectIcon />}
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
        <Alert severity="warning" sx={{ mb: 2, flexShrink: 0 }}>{t('wecom.sync.departmentsFirst')}</Alert>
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
        <Typography variant="subtitle1" sx={{ mb: 1 }}>{t('wecom.sync.history')}</Typography>
        {history.length === 0 ? (
          <Typography variant="body2" color="text.secondary">{t('wecom.sync.noHistory')}</Typography>
        ) : (
          <Stack spacing={0.5}>
            {history.map((r) => (
              <Typography key={r.id} variant="caption" component="div" color="text.secondary">
                {`#${r.id} ${r.sync_type} · ${r.status} · ${r.success_count}/${r.total_count} · ${new Date(r.started_at).toLocaleString()}${r.error_message ? ` · ${r.error_message}` : ''}`}
              </Typography>
            ))}
          </Stack>
        )}
      </Box>
    </>
  )

  // Embedded in Settings the host provides the page frame; on its own it is a full page.
  if (embedded) {
    return (
      <Box sx={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, height: '100%' }}>
        <PageToolbar filters={filters} actions={actions} />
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
