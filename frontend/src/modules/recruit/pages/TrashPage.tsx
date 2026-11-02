import { useState } from 'react'
import {
  Alert, Box, Button, Checkbox, Chip, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, IconButton, InputAdornment, List, ListItem, ListItemText,
  TextField, Tooltip, Typography,
} from '@mui/material'
import {
  DeleteForever as PurgeIcon, Refresh as RefreshIcon, Restore as RestoreIcon, RestoreFromTrash as BatchRestoreIcon, Search as SearchIcon, WarningAmber as WarningIcon,
} from '@mui/icons-material'
import type { GridColDef, GridRowSelectionModel, GridSortModel } from '@mui/x-data-grid'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, DataTable, ListPageShell, SelectionBar, useToast, DEFAULT_PAGE_SIZE, HEAVY_PAGE_SIZE_OPTIONS } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { candidateApi, type BatchFailure, type CandidateListItem } from '../api'
import { CandidateStatusChip } from '../components/CandidateStatusChip'
import { LoadErrorAlert } from '../components/LoadErrorAlert'
import { errorMessage, formatDateTime, hasErrorCode, isBrokenResponse, pageOf, relativeTime, scoreTone, toApiPage } from '../utils'
import { sortParams } from '@/utils/tableSort'

interface Conflict {
  title: string
  lines: string[]
}

type Confirm =
  | { kind: 'restore'; row: CandidateListItem }
  | { kind: 'restoreBatch' }
  | { kind: 'purge'; row: CandidateListItem }
  | { kind: 'purgeBatch' }
  | { kind: 'empty' }

// The recycle bin: soft-deleted candidates, with search, batch restore and (with the purge permission) permanent
// delete. A candidate whose phone number a live candidate now holds cannot be restored: that is told in a dialog.
export function TrashPage() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canEdit = useAuthStore((s) => s.hasPermission('recruit:edit'))
  const canPurge = useAuthStore((s) => s.hasPermission('recruit:purge'))

  const [keyword, setKeyword] = useState('')
  const [dupOnly, setDupOnly] = useState(false)
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: DEFAULT_PAGE_SIZE })
  const [sortModel, setSortModel] = useState<GridSortModel>([])
  const [selection, setSelection] = useState<GridRowSelectionModel>({ type: 'include', ids: new Set() })
  const [confirm, setConfirm] = useState<Confirm | null>(null)
  const [conflict, setConflict] = useState<Conflict | null>(null)

  const { data, isLoading, isError } = useQuery({
    queryKey: ['candidates', 'trash', keyword, dupOnly, paginationModel, sortModel],
    queryFn: () => candidateApi.trash({
      keyword: keyword.trim(), dup_only: dupOnly, ...sortParams(sortModel),
      page: toApiPage(paginationModel.page), page_size: paginationModel.pageSize,
    }),
    placeholderData: keepPreviousData,
  })
  const { items: rows, total } = pageOf<CandidateListItem>(data)
  const loadFailed = isError || isBrokenResponse(data, 'page')
  const selectedIds = [...selection.ids].map(Number)

  const refresh = () => {
    for (const key of ['candidates', 'jobs', 'project-teams']) queryClient.invalidateQueries({ queryKey: [key] })
    setSelection({ type: 'include', ids: new Set() })
  }
  const failureLines = (failures: BatchFailure[]) =>
    failures.map((f) => `「${f.name || t('recruit.label.candidate')}」：${f.reason || t('recruit.toast.restoreFailed')}`)

  const restore = useMutation({
    mutationFn: (id: number) => candidateApi.restore(id),
    onSuccess: () => {
      setConfirm(null)
      refresh()
      toast.success(t('recruit.toast.restoreSuccess'))
    },
    onError: (err) => {
      setConfirm(null)
      if (hasErrorCode(err, 'RECRUIT_PHONE_TAKEN')) {
        setConflict({ title: t('recruit.dialog.restoreConflict'), lines: [errorMessage(t, err, t('recruit.toast.restoreFailed'))] })
      } else {
        toast.error(errorMessage(t, err, t('recruit.toast.restoreFailed')))
      }
    },
  })

  const restoreBatch = useMutation({
    mutationFn: (ids: number[]) => candidateApi.restoreBatch(ids),
    onSuccess: ({ data: r }) => {
      setConfirm(null)
      refresh()
      if (r.failed > 0 && r.failures.length > 0) {
        toast.warning(t('recruit.toast.restoreBatchPartial', { restored: r.restored, failed: r.failed }))
        setConflict({ title: t('recruit.dialog.restoreConflict'), lines: failureLines(r.failures) })
      } else {
        toast.success(t('recruit.toast.restoreBatchSuccess', { count: r.restored }))
      }
    },
    onError: (err) => {
      setConfirm(null)
      toast.error(errorMessage(t, err, t('recruit.toast.restoreBatchFailed')))
    },
  })

  const purge = useMutation({
    mutationFn: (id: number) => candidateApi.purge(id),
    onSuccess: () => {
      setConfirm(null)
      refresh()
      toast.success(t('recruit.toast.purgeSuccess'))
    },
    onError: (err) => {
      setConfirm(null)
      toast.error(errorMessage(t, err, t('recruit.toast.purgeFailed')))
    },
  })

  const purgeMany = useMutation({
    mutationFn: (ids: number[] | null) => (ids ? candidateApi.purgeBatch(ids) : candidateApi.emptyTrash()),
    onSuccess: ({ data: r }, ids) => {
      setConfirm(null)
      refresh()
      if (r.failed_count > 0) {
        toast.warning(t(ids ? 'recruit.toast.purgeBatchPartial' : 'recruit.toast.emptyPartial', { done: r.deleted_count, total: r.requested_count, failed: r.failed_count }))
      } else {
        toast.success(t('recruit.toast.purgeBatchSuccess', { count: r.deleted_count }))
      }
    },
    onError: (err) => {
      setConfirm(null)
      toast.error(errorMessage(t, err, t('recruit.toast.purgeFailed')))
    },
  })

  const busy = restore.isPending || restoreBatch.isPending || purge.isPending || purgeMany.isPending

  const columns: GridColDef<CandidateListItem>[] = [
    {
      field: 'name',
      headerName: t('recruit.column.candidate'),
      width: 200,
      renderCell: ({ row }) => (
        <Box sx={{ lineHeight: 1.4 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
            <Typography variant="body2" sx={{ fontWeight: 600 }}>{row.name}</Typography>
            {row.has_active_duplicate && (
              <Tooltip title={t('recruit.message.activeDuplicateHint')}>
                <Chip size="small" color="warning" variant="outlined" icon={<WarningIcon />} label={t('recruit.label.activeDuplicate')} />
              </Tooltip>
            )}
          </Box>
          <Typography variant="caption" color="text.secondary">{row.phone}</Typography>
        </Box>
      ),
    },
    { field: 'current_status', headerName: t('recruit.column.status'), width: 110, sortable: false, renderCell: ({ row }) => <CandidateStatusChip candidate={row} /> },
    {
      field: 'ai_match_score',
      headerName: t('recruit.column.aiScore'),
      width: 90,
      renderCell: ({ row }) =>
        row.analysis_status === 'done' ? <Chip size="small" variant="outlined" color={scoreTone(row.ai_match_score)} label={row.ai_match_score} /> : '-',
    },
    {
      field: 'job_title',
      headerName: t('recruit.column.job'),
      flex: 1,
      minWidth: 160,
      sortable: false,
      valueGetter: (_, row) => row.job_title || t('recruit.label.noJob'),
    },
    { field: 'base_city', headerName: t('recruit.column.base'), width: 96, sortable: false },
    {
      field: 'deleted_at',
      headerName: t('recruit.column.deletedAt'),
      width: 150,
      renderCell: ({ row }) => (
        <Box sx={{ lineHeight: 1.4 }}>
          <Typography variant="body2">{formatDateTime(row.deleted_at)}</Typography>
          <Typography variant="caption" color="text.secondary">{relativeTime(t, row.deleted_at)}</Typography>
        </Box>
      ),
    },
    {
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 80,
      sortable: false,
      renderCell: ({ row }) => (
        <Box>
          {canEdit && (
            <Tooltip title={t('recruit.action.restore')}>
              <IconButton size="small" color="success" aria-label={`${t('recruit.action.restore')} ${row.name}`} disabled={busy} onClick={() => setConfirm({ kind: 'restore', row })}>
                <RestoreIcon fontSize="small" />
              </IconButton>
            </Tooltip>
          )}
          {canPurge && (
            <Tooltip title={t('recruit.action.purge')}>
              <IconButton size="small" color="error" aria-label={`${t('recruit.action.purge')} ${row.name}`} disabled={busy} onClick={() => setConfirm({ kind: 'purge', row })}>
                <PurgeIcon fontSize="small" />
              </IconButton>
            </Tooltip>
          )}
        </Box>
      ),
    },
  ]

  const selectedNames = rows.filter((r) => selection.ids.has(r.id)).slice(0, 5).map((r) => r.name).join('、')
  const confirmProps = (() => {
    switch (confirm?.kind) {
      case 'restore':
        return { title: t('recruit.dialog.restore'), message: t('recruit.dialog.restoreConfirm', { name: confirm.row.name }), text: t('recruit.action.restore'), danger: false,
          run: () => restore.mutate(confirm.row.id), loading: restore.isPending }
      case 'restoreBatch':
        return { title: t('recruit.dialog.restoreBatch'), message: t('recruit.dialog.restoreBatchConfirm', { count: selectedIds.length }), text: t('recruit.action.restoreBatch'), danger: false,
          run: () => restoreBatch.mutate(selectedIds), loading: restoreBatch.isPending }
      case 'purge':
        return { title: t('recruit.dialog.purge'), message: t('recruit.dialog.purgeConfirm', { name: confirm.row.name }), text: t('recruit.action.purge'), danger: true,
          run: () => purge.mutate(confirm.row.id), loading: purge.isPending }
      case 'purgeBatch':
        return { title: t('recruit.dialog.purgeBatch'), message: t('recruit.dialog.purgeBatchConfirm', { count: selectedIds.length, names: selectedNames }), text: t('recruit.action.purge'), danger: true,
          run: () => purgeMany.mutate(selectedIds), loading: purgeMany.isPending }
      case 'empty':
        return { title: t('recruit.dialog.emptyTrash'), message: t('recruit.dialog.emptyTrashConfirm'), text: t('recruit.action.emptyTrash'), danger: true,
          run: () => purgeMany.mutate(null), loading: purgeMany.isPending }
      default:
        return null
    }
  })()

  return (
    <ListPageShell
      actions={
        <>
          <Tooltip title={t('common.action.refresh')}>
            <IconButton size="small" onClick={refresh} aria-label={t('common.action.refresh')}>
              <RefreshIcon fontSize="small" />
            </IconButton>
          </Tooltip>
          {canPurge && (
            <Button variant="outlined" color="error" disabled={busy || total === 0} onClick={() => setConfirm({ kind: 'empty' })}>
              {t('recruit.action.emptyTrash')}
            </Button>
          )}
        </>
      }
      selectionBar={
        canEdit || canPurge ? (
          <SelectionBar count={selectedIds.length} onClear={() => setSelection({ type: 'include', ids: new Set() })}>
            {canEdit && (
              <Button size="small" variant="contained" startIcon={<BatchRestoreIcon />} disabled={busy} onClick={() => setConfirm({ kind: 'restoreBatch' })}>
                {t('recruit.action.restoreBatch')}
              </Button>
            )}
            {canPurge && (
              <Button size="small" variant="outlined" color="error" startIcon={<PurgeIcon />} disabled={busy} onClick={() => setConfirm({ kind: 'purgeBatch' })}>
                {t('recruit.action.purgeBatch')}
              </Button>
            )}
          </SelectionBar>
        ) : undefined
      }
      filters={
        <>
          <Typography variant="body2" color="text.secondary">{t('recruit.label.trashTotal', { count: total })}</Typography>
          <TextField
            size="small"
            placeholder={t('recruit.filter.searchTrash')}
            value={keyword}
            onChange={(e) => {
              setKeyword(e.target.value)
              setPaginationModel((m) => ({ ...m, page: 0 }))
              setSelection({ type: 'include', ids: new Set() })
            }}
            sx={{ width: 200 }}
            slotProps={{ input: { startAdornment: <InputAdornment position="start"><SearchIcon /></InputAdornment> } }}
          />
          <FormControlLabel
            control={
              <Checkbox
                size="small"
                checked={dupOnly}
                onChange={(e) => {
                  setDupOnly(e.target.checked)
                  setPaginationModel((m) => ({ ...m, page: 0 }))
                  setSelection({ type: 'include', ids: new Set() })
                }}
              />
            }
            label={<Typography variant="body2">{t('recruit.filter.dupOnly')}</Typography>}
          />
        </>
      }
    >
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', gap: 1 }}>
        {loadFailed && <LoadErrorAlert onRetry={refresh} />}
        <Alert severity="warning" sx={{ flexShrink: 0 }}>{t(canPurge ? 'recruit.message.trashHintAdmin' : 'recruit.message.trashHint')}</Alert>
        <Box sx={{ flex: 1, minHeight: 280 }}>
          <DataTable
            rows={rows}
            columns={columns}
            loading={isLoading}
            rowCount={total}
            paginationMode="server"
            paginationModel={paginationModel}
            onPaginationModelChange={setPaginationModel}
            sortingMode="server"
            sortModel={sortModel}
            onSortModelChange={(model) => { setSortModel(model); setPaginationModel(m => ({ ...m, page: 0 })) }}
            pageSizeOptions={HEAVY_PAGE_SIZE_OPTIONS}
            checkboxSelection={canEdit || canPurge}
            rowSelectionModel={selection}
            onRowSelectionModelChange={setSelection}
            rowHeight={60}
            localeText={{ noRowsLabel: t(total === 0 && !keyword && !dupOnly ? 'recruit.message.trashEmpty' : 'recruit.message.trashNoMatch') }}
          />
        </Box>
      </Box>

      {confirmProps && (
        <ConfirmDialog
          open
          title={confirmProps.title}
          message={confirmProps.message}
          confirmText={confirmProps.text}
          confirmColor={confirmProps.danger ? 'error' : 'primary'}
          loading={confirmProps.loading}
          onConfirm={confirmProps.run}
          onCancel={() => setConfirm(null)}
        />
      )}
      <Dialog open={!!conflict} onClose={() => setConflict(null)} maxWidth="sm" fullWidth>
        <DialogTitle>{conflict?.title}</DialogTitle>
        <DialogContent>
          <Typography variant="body2">{t('recruit.message.restoreConflictIntro')}</Typography>
          <List dense>
            {conflict?.lines.map((line) => <ListItem key={line}><ListItemText primary={line} /></ListItem>)}
          </List>
        </DialogContent>
        <DialogActions><Button onClick={() => setConflict(null)}>{t('recruit.action.gotIt')}</Button></DialogActions>
      </Dialog>
    </ListPageShell>
  )
}
