import { useState } from 'react'
import { Alert, Box, Button, Chip, Dialog, DialogActions, DialogContent, DialogTitle, IconButton, InputAdornment, TextField, Tooltip, Typography } from '@mui/material'
import { CleaningServices as PurgeIcon, Refresh as RefreshIcon, Search as SearchIcon, UploadFile as UploadIcon, Visibility as VisibilityIcon } from '@mui/icons-material'
import type { GridColDef } from '@mui/x-data-grid'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, DataTable, ListPageShell, PageStats, useToast } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { archiveApi, type ArchiveBatch, type ArchiveItem } from '../api'
import { toArchiveRecord } from '../archiveUtils'
import { ArchiveBatchEditDialog } from '../components/ArchiveBatchEditDialog'
import { ArchiveBatchList } from '../components/ArchiveBatchList'
import { ArchiveHitCards } from '../components/ArchiveHitCards'
import { ArchiveImportDialog } from '../components/ArchiveImportDialog'
import { LoadErrorAlert } from '../components/LoadErrorAlert'
import { errorMessage, formatDateTime, isBrokenResponse, pageOf, toApiPage } from '../utils'

// The whole of one record, in a dialog: the browse list shows the columns every recruiter may know, this one all of them.
function ArchiveRecordDialog({ item, onClose }: { item: ArchiveItem; onClose: () => void }) {
  const { t } = useTranslation()
  return (
    <Dialog open onClose={onClose} maxWidth="sm" fullWidth>
      <DialogTitle>{t('recruit.archiveLib.record.title', { name: item.name || '—' })}</DialogTitle>
      <DialogContent>
        <Typography variant="caption" color="text.secondary" component="div" sx={{ mb: 1 }}>
          {[item.phone_raw, item.source_sheet, formatDateTime(item.created_at)].filter(Boolean).join(' · ')}
        </Typography>
        <ArchiveHitCards records={[toArchiveRecord(item)]} wrap />
      </DialogContent>
      <DialogActions><Button onClick={onClose}>{t('common.action.close')}</Button></DialogActions>
    </Dialog>
  )
}

// The historical resume library: the sheets of old interview records that new resumes are checked against by phone
// number. Who may read it all is a permission of its own (recruit:archive-view); the page without it shows nothing.
function ResumeArchiveContent() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canManage = useAuthStore((s) => s.hasPermission('recruit:archive'))

  const [query, setQuery] = useState('') // what is typed
  const [appliedQuery, setAppliedQuery] = useState('')
  const [batchId, setBatchId] = useState('')
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: 50 })
  const [importing, setImporting] = useState(false)
  const [editing, setEditing] = useState<ArchiveBatch | null>(null)
  const [deleting, setDeleting] = useState<ArchiveBatch | null>(null)
  const [purging, setPurging] = useState(false)
  const [viewing, setViewing] = useState<ArchiveItem | null>(null)

  const resetPage = () => setPaginationModel((m) => ({ ...m, page: 0 }))
  const applyQuery = () => {
    if (query.trim() === appliedQuery) return
    setAppliedQuery(query.trim())
    resetPage()
  }

  const params = { q: appliedQuery, batch_id: batchId }
  const { data, isLoading, isError } = useQuery({
    queryKey: ['resume-archive', 'list', params, paginationModel],
    queryFn: () => archiveApi.list({ ...params, page: toApiPage(paginationModel.page), page_size: paginationModel.pageSize }),
    placeholderData: keepPreviousData,
  })
  const { items, total } = pageOf<ArchiveItem>(data)
  const listFailed = isError || isBrokenResponse(data, 'page')

  const { data: statsRes, isError: statsError } = useQuery({ queryKey: ['resume-archive', 'stats'], queryFn: archiveApi.stats })
  const stats = statsRes?.success === true && statsRes.data && Array.isArray(statsRes.data.batches) ? statsRes.data : undefined
  const statsFailed = statsError || (statsRes !== undefined && !stats)
  const batches = stats?.batches ?? []
  const expiredCount = batches.filter((b) => b.expired).length
  const batchOf = (id: string) => batches.find((b) => b.batch_id === id)
  const activeBatch = batchOf(batchId)

  const refresh = () => queryClient.invalidateQueries({ queryKey: ['resume-archive'] })

  const remove = useMutation({
    mutationFn: (id: string) => archiveApi.deleteBatch(id),
    onSuccess: (res) => {
      if (res.data.batch_id === batchId) setBatchId('')
      refresh()
      setDeleting(null)
      toast.success(t('recruit.archiveLib.batch.deleted', { count: res.data.deleted }))
    },
    onError: (err) => {
      setDeleting(null)
      toast.error(errorMessage(t, err, t('recruit.archiveLib.batch.deleteFailed')))
    },
  })

  const purge = useMutation({
    mutationFn: () => archiveApi.purgeExpired(),
    onSuccess: (res) => {
      refresh()
      setPurging(false)
      toast.success(t('recruit.archiveLib.purge.done', { batches: res.data.deleted_batches, rows: res.data.deleted_rows }))
    },
    onError: (err) => {
      setPurging(false)
      toast.error(errorMessage(t, err, t('recruit.archiveLib.purge.failed')))
    },
  })

  const columns: GridColDef<ArchiveItem>[] = [
    { field: 'name', headerName: t('recruit.archiveLib.column.name'), width: 140, sortable: false, valueGetter: (v: string | null) => v || '—' },
    { field: 'phone_raw', headerName: t('recruit.archiveLib.column.phone'), width: 150, sortable: false, valueGetter: (v: string | null) => v || '—' },
    { field: 'source_sheet', headerName: t('recruit.archiveLib.column.sheet'), width: 160, sortable: false, valueGetter: (v: string | null) => v || '—' },
    {
      field: 'batch_id',
      headerName: t('recruit.archiveLib.column.batch'),
      flex: 1,
      minWidth: 200,
      sortable: false,
      valueGetter: (v: string) => batchOf(v)?.filename || v,
    },
    { field: 'created_at', headerName: t('recruit.archiveLib.column.importedAt'), width: 160, sortable: false, valueGetter: (v: string) => formatDateTime(v) },
    {
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 90,
      sortable: false,
      renderCell: ({ row }) => (
        <Tooltip title={t('common.action.viewDetail')}>
          <IconButton size="small" aria-label={`${t('common.action.viewDetail')} ${row.name ?? row.id}`} onClick={() => setViewing(row)}><VisibilityIcon fontSize="small" /></IconButton>
        </Tooltip>
      ),
    },
  ]

  return (
    <ListPageShell
      actions={
        <>
          <Button startIcon={<RefreshIcon />} onClick={refresh}>{t('common.action.refresh')}</Button>
          {canManage && expiredCount > 0 && (
            <Button variant="outlined" startIcon={<PurgeIcon />} onClick={() => setPurging(true)}>{t('recruit.archiveLib.purge.action', { count: expiredCount })}</Button>
          )}
          {canManage && <Button variant="contained" startIcon={<UploadIcon />} onClick={() => setImporting(true)}>{t('recruit.archiveLib.import.action')}</Button>}
        </>
      }
      filters={
        <>
          <TextField
            size="small"
            placeholder={t('recruit.archiveLib.filter.search')}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onBlur={applyQuery}
            onKeyDown={(e) => e.key === 'Enter' && applyQuery()}
            sx={{ minWidth: 260 }}
            slotProps={{ input: { startAdornment: <InputAdornment position="start"><SearchIcon /></InputAdornment> } }}
          />
          {batchId && (
            <Chip label={t('recruit.archiveLib.filter.batch', { file: activeBatch?.filename || batchId })} onDelete={() => { setBatchId(''); resetPage() }} />
          )}
        </>
      }
    >
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', gap: 1.5, overflow: 'auto' }}>
        <Alert severity="info" sx={{ flexShrink: 0 }}>{t('recruit.archiveLib.note')}</Alert>
        {statsFailed && <LoadErrorAlert onRetry={refresh} />}
        <Box sx={{ flexShrink: 0 }}>
          <PageStats
            items={[
              { label: t('recruit.archiveLib.stat.total'), value: stats ? stats.total : '—' },
              { label: t('recruit.archiveLib.stat.batches'), value: stats ? batches.length : '—' },
              ...(Array.isArray(stats?.by_sheet) ? stats.by_sheet : []).map((s) => ({ label: s.source_sheet || t('recruit.archiveLib.stat.noSheet'), value: s.count })),
            ]}
          />
        </Box>
        {expiredCount > 0 && <Alert severity="warning" sx={{ flexShrink: 0 }}>{t('recruit.archiveLib.expiredNote', { count: expiredCount })}</Alert>}
        <Box sx={{ flexShrink: 0, maxHeight: 280, overflow: 'auto' }}>
          <Typography variant="subtitle2" sx={{ mb: 0.5 }}>{t('recruit.archiveLib.batch.title')}</Typography>
          <ArchiveBatchList
            batches={batches}
            canManage={canManage}
            activeBatchId={batchId}
            onBrowse={(id) => { setBatchId(id); resetPage() }}
            onEdit={setEditing}
            onDelete={setDeleting}
          />
        </Box>
        {listFailed && <LoadErrorAlert onRetry={refresh} />}
        <Box sx={{ flex: 1, minHeight: 360 }}>
          <DataTable
            rows={items}
            columns={columns}
            loading={isLoading}
            rowCount={total}
            paginationMode="server"
            paginationModel={paginationModel}
            onPaginationModelChange={setPaginationModel}
            pageSizeOptions={[50, 100, 200]}
            localeText={{ noRowsLabel: t(appliedQuery || batchId ? 'recruit.archiveLib.emptyFiltered' : 'recruit.archiveLib.empty') }}
          />
        </Box>
      </Box>

      {importing && <ArchiveImportDialog onClose={() => setImporting(false)} />}
      {editing && <ArchiveBatchEditDialog batch={editing} onClose={() => setEditing(null)} />}
      {viewing && <ArchiveRecordDialog item={viewing} onClose={() => setViewing(null)} />}
      <ConfirmDialog
        open={!!deleting}
        title={t('recruit.archiveLib.batch.deleteTitle')}
        message={t('recruit.archiveLib.batch.deleteConfirm', { file: deleting?.filename ?? '', count: deleting?.row_count ?? 0 })}
        confirmText={t('common.action.delete')}
        confirmColor="error"
        loading={remove.isPending}
        onConfirm={() => deleting && remove.mutate(deleting.batch_id)}
        onCancel={() => setDeleting(null)}
      />
      <ConfirmDialog
        open={purging}
        title={t('recruit.archiveLib.purge.title')}
        message={t('recruit.archiveLib.purge.confirm', { count: expiredCount })}
        confirmText={t('recruit.archiveLib.purge.run')}
        confirmColor="error"
        loading={purge.isPending}
        onConfirm={() => purge.mutate()}
        onCancel={() => setPurging(false)}
      />
    </ListPageShell>
  )
}

// The page, or the notice that it is not for this user: the route is open to everybody who has the HR menu, so the page
// asks for the permission itself (the menu entry is only a convenience).
export function ResumeArchivePage() {
  const { t } = useTranslation()
  const allowed = useAuthStore((s) => s.hasPermission('recruit:archive-view'))
  if (!allowed) {
    return (
      <Box sx={{ p: 4, textAlign: 'center' }}>
        <Typography variant="h5" color="error">{t('common.error.noAccess')}</Typography>
        <Typography variant="body1" color="text.secondary" sx={{ mt: 1 }}>{t('common.error.noAccessDetail')}</Typography>
      </Box>
    )
  }
  return <ResumeArchiveContent />
}
