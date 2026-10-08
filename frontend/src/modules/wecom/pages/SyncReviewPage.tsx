import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Box, Select, MenuItem, FormControl, InputLabel, Button, Typography, Chip, Stack, Menu, ListItemIcon,
} from '@mui/material'
import {
  Check as ApproveIcon, Close as RejectIcon, DoneAll as ApproveAllIcon, Refresh as RefreshIcon,
  CloudDownload as SyncIcon, Business as DeptIcon, People as PeopleIcon, AllInclusive as FullIcon,
  ViewList as ViewListIcon,
} from '@mui/icons-material'
import { GridColDef } from '@mui/x-data-grid'
import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast, DataTable, ListPageShell } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { wecomApi, PendingChange, PendingChangeStatus, SyncRecord } from '../api'
import { apiErrorMessage } from '@/utils/password'

const STATUS_COLORS: Record<PendingChangeStatus, 'default' | 'success' | 'error' | 'warning'> = {
  pending: 'warning',
  approved: 'success',
  rejected: 'default',
  superseded: 'default',
}

// Renders the reviewable fields of a staged change as a readable summary.
function renderSummary(change: PendingChange) {
  const proposed = change.proposed_data ?? {}
  const current = change.current_data ?? {}
  return change.diff_fields
    .filter((f) => f !== 'wecom_userid')
    .map((f) => {
      const local = current[f]
      const remote = proposed[f]
      const localStr = Array.isArray(local) ? local.join(', ') : (local ?? '—')
      const remoteStr = Array.isArray(remote) ? remote.join(', ') : (remote ?? '—')
      return { field: f, local: localStr, remote: remoteStr }
    })
}

export function SyncReviewPage() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  const navigate = useNavigate()
  const canSync = useAuthStore(s => s.hasPermission('wecom:sync'))

  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: 20 })
  const [statusFilter, setStatusFilter] = useState<'' | PendingChangeStatus>('pending')
  const [entityFilter, setEntityFilter] = useState<'' | PendingChange['entity_type']>('')
  const [syncMenuAnchor, setSyncMenuAnchor] = useState<null | HTMLElement>(null)

  const resetPage = () => setPaginationModel((p) => ({ ...p, page: 0 }))

  const { data, isLoading } = useQuery({
    queryKey: ['wecom', 'sync', 'pending', statusFilter, entityFilter, paginationModel],
    queryFn: () => wecomApi.sync.listPending({
      status: statusFilter || undefined,
      entity_type: entityFilter || undefined,
      page: paginationModel.page + 1,
      page_size: paginationModel.pageSize,
    }),
    placeholderData: keepPreviousData,
    enabled: canSync,
  })

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['wecom', 'sync', 'pending'] })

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
    queryKey: ['wecom', 'sync', 'records'],
    queryFn: () => wecomApi.sync.listRecords(10),
    enabled: canSync,
  })
  const history: SyncRecord[] = historyData?.success ? historyData.data : []

  // 同步触发：部门 / 员工 / 全量。只 stage 变更，不直接写库；结果进待审核队列。
  const triggerMutation = useMutation({
    mutationFn: (type: 'departments' | 'employees' | 'full') => {
      if (type === 'departments') return wecomApi.sync.departments()
      if (type === 'employees') return wecomApi.sync.employees()
      return wecomApi.sync.full()
    },
    onSuccess: (res) => {
      const staged = res?.success ? res.data.success_count : 0
      toast.success(t('wecom.sync.syncStarted', { count: staged }))
      setSyncMenuAnchor(null)
      queryClient.invalidateQueries({ queryKey: ['wecom', 'sync', 'pending'] })
      queryClient.invalidateQueries({ queryKey: ['wecom', 'sync', 'records'] })
    },
    onError: (err: unknown) => toast.error(apiErrorMessage(err, t('wecom.sync.syncFailed'))),
  })

  const items = data?.success ? data.data.items : []
  const total = data?.success ? data.data.total : 0

  // 无 wecom:sync 权限时提示无权访问（admin 由 hasPermission 自动放行）
  if (!canSync) {
    return (
      <Box sx={{ p: 4, textAlign: 'center' }}>
        <Typography variant="h5" color="error">{t('common.error.noAccess')}</Typography>
        <Typography variant="body1" color="text.secondary" sx={{ mt: 1 }}>{t('common.error.noAccessDetail')}</Typography>
      </Box>
    )
  }

  const columns: GridColDef[] = [
    {
      field: 'entity_type', headerName: t('wecom.sync.review.entityType'), width: 110,
      renderCell: ({ row }: { row: PendingChange }) => t(`wecom.sync.review.type.${row.entity_type}`),
    },
    { field: 'wecom_id', headerName: t('wecom.sync.review.wecomId'), width: 140 },
    {
      field: 'change_type', headerName: t('wecom.sync.review.changeType'), width: 110,
      renderCell: ({ row }: { row: PendingChange }) => (
        <Chip size="small"
          color={row.change_type === 'create' ? 'success' : row.change_type === 'remove' ? 'error' : 'warning'}
          label={t(`wecom.sync.review.change.${row.change_type}`)} />
      ),
    },
    {
      field: 'summary', headerName: t('wecom.sync.review.differences'), flex: 1, minWidth: 260,
      renderCell: ({ row }: { row: PendingChange }) => {
        if (row.change_type === 'create') {
          return <Typography variant="body2" color="text.secondary">{t('wecom.sync.review.newRecord')}</Typography>
        }
        if (row.change_type === 'remove') {
          return <Typography variant="body2" color="error">{t(`wecom.sync.review.removeNote.${row.entity_type}`)}</Typography>
        }
        const diffs = renderSummary(row)
        if (diffs.length === 0) {
          return <Typography variant="body2" color="text.secondary">{t('wecom.sync.review.noDiff')}</Typography>
        }
        return (
          <Stack spacing={0.25}>
            {diffs.map((d) => (
              <Typography key={d.field} variant="caption" component="div" noWrap>
                {`${d.field}: ${d.local} → ${d.remote}`}
              </Typography>            ))}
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

  return (
    <ListPageShell
      actions={
        <>
          <Button startIcon={<ViewListIcon />} onClick={() => navigate('/employees')}>
            {t('common.action.listView')}
          </Button>
          {canSync && (
            <>
              <Button startIcon={<RefreshIcon />} onClick={invalidate}>{t('common.action.refresh')}</Button>
              <Button variant="outlined" startIcon={<SyncIcon />}
                disabled={triggerMutation.isPending}
                onClick={(e) => setSyncMenuAnchor(e.currentTarget)}>
                {t('wecom.sync.triggerSync')}
              </Button>
              <Menu anchorEl={syncMenuAnchor} open={!!syncMenuAnchor} onClose={() => setSyncMenuAnchor(null)}>
                <MenuItem disabled={triggerMutation.isPending} onClick={() => triggerMutation.mutate('departments')}>
                  <ListItemIcon><DeptIcon fontSize="small" /></ListItemIcon>
                  {t('wecom.sync.triggerDepartments')}
                </MenuItem>
                <MenuItem disabled={triggerMutation.isPending} onClick={() => triggerMutation.mutate('employees')}>
                  <ListItemIcon><PeopleIcon fontSize="small" /></ListItemIcon>
                  {t('wecom.sync.triggerEmployees')}
                </MenuItem>
                <MenuItem disabled={triggerMutation.isPending} onClick={() => triggerMutation.mutate('full')}>
                  <ListItemIcon><FullIcon fontSize="small" /></ListItemIcon>
                  {t('wecom.sync.triggerFull')}
                </MenuItem>
              </Menu>
              <Button variant="contained" startIcon={<ApproveAllIcon />}
                disabled={!activeRecordId || approveAllMutation.isPending}
                onClick={() => activeRecordId && approveAllMutation.mutate(activeRecordId)}>
                {t('wecom.sync.review.approveAll')}
              </Button>
            </>
          )}
        </>
      }
      filters={
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 2, alignItems: 'center' }}>
          <FormControl size="small" sx={{ width: 140 }}>
            <InputLabel>{t('wecom.sync.review.entityType')}</InputLabel>
            <Select value={entityFilter} label={t('wecom.sync.review.entityType')}
              onChange={(e) => { setEntityFilter(e.target.value); resetPage() }}>
              <MenuItem value="">{t('common.option.all')}</MenuItem>
              <MenuItem value="department">{t('wecom.sync.review.type.department')}</MenuItem>
              <MenuItem value="employee">{t('wecom.sync.review.type.employee')}</MenuItem>
            </Select>
          </FormControl>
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
        </Box>
      }
    >
      <DataTable
        rows={items} columns={columns} loading={isLoading}
        rowCount={total} paginationMode="server"
        paginationModel={paginationModel} onPaginationModelChange={setPaginationModel}
      />

      {/* 同步历史 */}
      <Box sx={{ mt: 3 }}>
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
    </ListPageShell>
  )
}
