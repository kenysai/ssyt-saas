import { useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import {
  Alert, Autocomplete, Badge, Box, Button, Chip, Dialog, DialogActions, DialogContent, DialogTitle, FormControl, IconButton, InputAdornment, InputLabel, Link, MenuItem, Popover, Select, TextField, Tooltip, Typography,
} from '@mui/material'
import {
  Add as AddIcon, Delete as DeleteIcon, FilterList as FilterIcon, Refresh as RefreshIcon, Search as SearchIcon, Star as StarIcon, UploadFile as UploadIcon,
} from '@mui/icons-material'
import type { GridColDef, GridRowSelectionModel, GridSortModel } from '@mui/x-data-grid'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, DataTable, ListPageShell, SelectionBar, useToast, DEFAULT_PAGE_SIZE, HEAVY_PAGE_SIZE_OPTIONS } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { CANDIDATE_STATUSES, EXAM_RECOMMENDATIONS, OFFER_STATUSES, RESERVE_DIRECTIONS, RESERVE_REASONS, candidateApi, jobApi, teamApi, type CandidateListItem, type CandidateSort, type Job, type ProjectTeam } from '../api'
import { AIScoreHoverCard } from '../components/AIScoreHoverCard'
import { BatchImportDialog } from '../components/BatchImportDialog'
import { CandidateDetailDrawer } from '../components/CandidateDetailDrawer'
import { CandidateFormDialog } from '../components/CandidateFormDialog'
import { CandidateStatusChip } from '../components/CandidateStatusChip'
import { CreatorFilter } from '../components/CreatorFilter'
import { LoadErrorAlert } from '../components/LoadErrorAlert'
import { ResumeUploadDialog } from '../components/ResumeUploadDialog'
import { ToPoolDialog } from '../components/ToPoolDialog'
import { offerStatusLabel } from '../offerUtils'
import { directionLabel, errorMessage, formatDateTime, isBrokenResponse, listOf, pageOf, parseTags, reasonLabel, relativeTimeWithMonths, statusLabel, toApiPage } from '../utils'

// While a row of the page is being analysed the list is read again this often, so the score appears by itself.
export const LIST_POLL_MS = 4000

const EMPTY_FILTERS = { status: '', creatorIds: [] as string[], teamId: '', jobTitle: '', examRec: '', offerStatus: '' }

// The sort the grid's own sort model asks for. Without a column sorted, newest first.
function sortFromModel(model: GridSortModel): CandidateSort {
  const s = model[0]
  if (!s) return 'created_desc'
  if (s.field === 'ai_match_score') return s.sort === 'asc' ? 'score_low' : 'score_high'
  if (s.field === 'exam_score') return s.sort === 'asc' ? 'exam_low' : 'exam_high'
  return s.sort === 'asc' ? 'created_asc' : 'created_desc'
}

export function CandidateListPage() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canEdit = useAuthStore((s) => s.hasPermission('recruit:edit'))

  // The dashboard links here with ?offer_status=已发出, to list the people whose offer waits for an answer
  const [searchParams] = useSearchParams()
  const [filters, setFilters] = useState(() => ({ ...EMPTY_FILTERS, offerStatus: OFFER_STATUSES.find((s) => s === searchParams.get('offer_status')) ?? '' }))
  const [keyword, setKeyword] = useState('') // what is typed
  const [appliedKeyword, setAppliedKeyword] = useState('') // what was applied (Enter or leaving the box)
  const [filterAnchor, setFilterAnchor] = useState<HTMLElement | null>(null)
  const [sortModel, setSortModel] = useState<GridSortModel>([])
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: DEFAULT_PAGE_SIZE })
  const [drawerId, setDrawerId] = useState<number | null>(null)
  const [dialog, setDialog] = useState<'upload' | 'manual' | 'batch' | null>(null)
  const [poolTarget, setPoolTarget] = useState<CandidateListItem | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<CandidateListItem | null>(null)
  const [selection, setSelection] = useState<GridRowSelectionModel>({ type: 'include', ids: new Set() })
  const selectedIds = Array.from(selection.ids, Number)
  const clearSelection = () => setSelection({ type: 'include', ids: new Set() })
  const [batchDialog, setBatchDialog] = useState<'toPool' | 'delete' | null>(null)
  const [batchLoading, setBatchLoading] = useState(false)
  const [batchPoolForm, setBatchPoolForm] = useState({ direction: '', reason: '', tags: '', note: '' })

  const resetPage = () => {
    setPaginationModel((m) => ({ ...m, page: 0 }))
    clearSelection()
  }
  const updateFilters = (patch: Partial<typeof filters>) => {
    setFilters((f) => ({ ...f, ...patch }))
    resetPage()
  }
  const applyKeyword = () => {
    if (keyword.trim() === appliedKeyword) return
    setAppliedKeyword(keyword.trim())
    resetPage()
  }

  const params = {
    status: filters.status,
    keyword: appliedKeyword,
    creator_ids: filters.creatorIds.join(','),
    project_team_id: filters.teamId ? Number(filters.teamId) : undefined,
    job_title: filters.jobTitle,
    exam_rec: filters.examRec || undefined,
    offer_status: OFFER_STATUSES.find((s) => s === filters.offerStatus),
    sort: sortFromModel(sortModel),
  }
  const { data, isLoading, isError } = useQuery({
    queryKey: ['candidates', params, paginationModel],
    queryFn: () => candidateApi.list({ ...params, page: toApiPage(paginationModel.page), page_size: paginationModel.pageSize }),
    placeholderData: keepPreviousData,
    refetchInterval: (q) => (pageOf<CandidateListItem>(q.state.data).items.some((r) => r.analysis_status === 'analyzing') ? LIST_POLL_MS : false),
  })
  const { items: rows, total } = pageOf<CandidateListItem>(data)
  const loadFailed = isError || isBrokenResponse(data, 'page')

  const { data: teamsRes } = useQuery({ queryKey: ['project-teams'], queryFn: teamApi.list })
  const { data: jobsRes } = useQuery({ queryKey: ['jobs', 'all'], queryFn: () => jobApi.list() })
  const teams = listOf<ProjectTeam>(teamsRes)
  // The vacancy titles to pick from, each with how many candidates stand under every vacancy of that title.
  const titleOptions = useMemo(() => {
    const counts = new Map<string, number>()
    for (const j of listOf<Job>(jobsRes)) counts.set(j.title, (counts.get(j.title) ?? 0) + j.candidate_count)
    return [...counts.entries()].map(([title, count]) => ({ title, count }))
  }, [jobsRes])

  const retry = () => { for (const key of ['candidates', 'jobs', 'project-teams']) queryClient.invalidateQueries({ queryKey: [key] }) }

  const handleBatchToPool = async () => {
    setBatchLoading(true)
    try {
      const payload = {
        direction: batchPoolForm.direction,
        reason: batchPoolForm.reason,
        tags: parseTags(batchPoolForm.tags),
        note: batchPoolForm.note.trim(),
      }
      const results = await Promise.allSettled(selectedIds.map((id) => candidateApi.toPool(id, payload)))
      const done = results.filter((r) => r.status === 'fulfilled').length
      const failed = selectedIds.length - done
      for (const key of ['candidates', 'jobs', 'project-teams', 'candidate-timeline']) queryClient.invalidateQueries({ queryKey: [key] })
      setBatchDialog(null)
      clearSelection()
      if (failed > 0) {
        toast.warning(t('recruit.batch.partial', { done, total: selectedIds.length, failed }))
      } else {
        toast.success(t('recruit.batch.toPoolSuccess', { count: done }))
      }
    } finally {
      setBatchLoading(false)
    }
  }

  const handleBatchDelete = async () => {
    setBatchLoading(true)
    try {
      const results = await Promise.allSettled(selectedIds.map((id) => candidateApi.remove(id)))
      const done = results.filter((r) => r.status === 'fulfilled').length
      const failed = selectedIds.length - done
      for (const key of ['candidates', 'jobs', 'project-teams']) queryClient.invalidateQueries({ queryKey: [key] })
      setBatchDialog(null)
      clearSelection()
      if (failed > 0) {
        toast.warning(t('recruit.batch.partial', { done, total: selectedIds.length, failed }))
      } else {
        toast.success(t('recruit.batch.deleteSuccess', { count: done }))
      }
    } finally {
      setBatchLoading(false)
    }
  }

  const activeFilterCount = (filters.creatorIds.length ? 1 : 0) + (filters.teamId ? 1 : 0) + (filters.jobTitle ? 1 : 0) + (filters.examRec ? 1 : 0) + (filters.offerStatus ? 1 : 0)

  const remove = useMutation({
    mutationFn: (id: number) => candidateApi.remove(id),
    onSuccess: () => {
      for (const key of ['candidates', 'jobs', 'project-teams']) queryClient.invalidateQueries({ queryKey: [key] })
      setDeleteTarget(null)
      toast.success(t('recruit.toast.deleteSuccess'))
    },
    onError: (err) => {
      setDeleteTarget(null)
      toast.error(errorMessage(t, err, t('recruit.toast.deleteFailed')))
    },
  })

  const reanalyze = useMutation({
    mutationFn: (id: number) => candidateApi.reanalyze(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['candidates'] }),
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.intake.eval.reanalyzeFailed'))),
  })

  const columns: GridColDef<CandidateListItem>[] = [
    {
      field: 'name',
      headerName: t('recruit.column.candidate'),
      width: 155,
      sortable: false,
      renderCell: ({ row }) => (
        <Box sx={{ minWidth: 0, lineHeight: 1.4 }}>
          <Link component="button" type="button" underline="hover" onClick={() => setDrawerId(row.id)} sx={{ fontWeight: 600, textAlign: 'left' }}>
            {row.name}
          </Link>
          <Typography variant="caption" color="text.secondary" component="div">{row.phone}</Typography>
        </Box>
      ),
    },
    {
      field: 'job_title',
      headerName: t('recruit.column.jobAndTeam'),
      flex: 1,
      minWidth: 180,
      sortable: false,
      renderCell: ({ row }) =>
        row.job_title ? (
          <Box sx={{ minWidth: 0, lineHeight: 1.4 }}>
            <Typography variant="body2" noWrap>{row.job_title}</Typography>
            <Typography variant="caption" color="text.secondary" noWrap component="div">{row.project_team_name}</Typography>
          </Box>
        ) : (
          <Typography variant="body2" color="text.secondary">{t('recruit.label.noJob')}</Typography>
        ),
    },
    { field: 'base_city', headerName: t('recruit.column.base'), width: 90, sortable: false },
    { field: 'expected_salary', headerName: t('recruit.column.expectedSalary'), width: 110, sortable: false },
    {
      field: 'current_status',
      headerName: t('recruit.column.status'),
      width: 110,
      sortable: false,
      renderCell: ({ row }) => <CandidateStatusChip candidate={row} />,
    },
    {
      field: 'interview_count',
      headerName: t('recruit.column.interviewRounds'),
      width: 88,
      sortable: false,
      renderCell: ({ value }) => (value ? t('recruit.label.rounds', { count: value }) : '-'),
    },
    {
      field: 'ai_match_score',
      headerName: t('recruit.column.aiScore'),
      width: 110,
      renderCell: ({ row }) => (
        <AIScoreHoverCard candidate={row} onRetry={canEdit ? () => reanalyze.mutate(row.id) : undefined} retrying={reanalyze.isPending && reanalyze.variables === row.id} />
      ),
    },
    {
      field: 'exam_score',
      headerName: t('recruit.exam.column'),
      width: 120,
      renderCell: ({ row }) => {
        if (row.exam_score == null) return '-'
        const rec = row.exam_recommendation
        return (
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
            <Typography variant="body2">{row.exam_score}</Typography>
            {rec && <Chip size="small" variant="outlined" color={rec === '推荐进面' ? 'success' : rec === '谨慎' ? 'warning' : 'error'} label={t(`recruit.exam.recommendation.${rec}`, rec)} />}
          </Box>
        )
      },
    },
    {
      field: 'created_at',
      headerName: t('recruit.column.createdAt'),
      width: 148,
      renderCell: ({ row }) => (
        <Box sx={{ lineHeight: 1.4 }}>
          <Typography variant="body2">{formatDateTime(row.created_at)}</Typography>
          <Typography variant="caption" color="text.secondary">{relativeTimeWithMonths(t, row.created_at)}</Typography>
        </Box>
      ),
    },
    ...(canEdit ? [{
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 80,
      sortable: false,
      renderCell: ({ row }: { row: CandidateListItem }) => (
        <Box>
          <Tooltip title={t('recruit.action.toPool')}>
            <IconButton size="small" color="warning" aria-label={`${t('recruit.action.toPool')} ${row.name}`} onClick={() => setPoolTarget(row)}>
              <StarIcon fontSize="small" />
            </IconButton>
          </Tooltip>
          <Tooltip title={t('common.action.delete')}>
            <IconButton size="small" color="error" aria-label={`${t('common.action.delete')} ${row.name}`} onClick={() => setDeleteTarget(row)}>
              <DeleteIcon fontSize="small" />
            </IconButton>
          </Tooltip>
        </Box>
      ),
    } satisfies GridColDef<CandidateListItem>] : []),
  ]

  return (
    <ListPageShell
      actions={
        <>
          <Tooltip title={t('common.action.refresh')}>
            <IconButton size="small" onClick={() => queryClient.invalidateQueries({ queryKey: ['candidates'] })} aria-label={t('common.action.refresh')}>
              <RefreshIcon fontSize="small" />
            </IconButton>
          </Tooltip>
          {canEdit && (
            <Button variant="outlined" startIcon={<UploadIcon />} onClick={() => setDialog('batch')}>
              {t('recruit.action.batchImport')}
            </Button>
          )}
          {canEdit && (
            <Button variant="contained" startIcon={<AddIcon />} onClick={() => setDialog('upload')}>
              {t('recruit.action.createCandidate')}
            </Button>
          )}
        </>
      }
      filters={
        <>
          <FormControl size="small" sx={{ width: 120 }}>
            <InputLabel>{t('recruit.filter.status')}</InputLabel>
            <Select value={filters.status} label={t('recruit.filter.status')} onChange={(e) => updateFilters({ status: e.target.value })}>
              <MenuItem value="">{t('recruit.filter.allStatuses')}</MenuItem>
              {CANDIDATE_STATUSES.map((s) => <MenuItem key={s} value={s}>{statusLabel(t, s)}</MenuItem>)}
            </Select>
          </FormControl>
          <TextField
            size="small"
            placeholder={t('recruit.filter.searchKeyword')}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onBlur={applyKeyword}
            onKeyDown={(e) => e.key === 'Enter' && applyKeyword()}
            sx={{ width: 200 }}
            slotProps={{ input: { startAdornment: <InputAdornment position="start"><SearchIcon /></InputAdornment> } }}
          />
          <Badge color="primary" variant="dot" invisible={activeFilterCount === 0}>
            <Button variant="outlined" startIcon={<FilterIcon />} onClick={(e) => setFilterAnchor(e.currentTarget)}>
              {t('recruit.action.filter')}
            </Button>
          </Badge>
          <Popover
            open={!!filterAnchor}
            anchorEl={filterAnchor}
            onClose={() => setFilterAnchor(null)}
            anchorOrigin={{ vertical: 'bottom', horizontal: 'left' }}
          >
            <Box sx={{ p: 2, width: 320, display: 'flex', flexDirection: 'column', gap: 2 }}>
              <CreatorFilter value={filters.creatorIds} onChange={(ids) => updateFilters({ creatorIds: ids })} />
              <FormControl size="small" fullWidth>
                <InputLabel>{t('recruit.filter.team')}</InputLabel>
                <Select value={filters.teamId} label={t('recruit.filter.team')} onChange={(e) => updateFilters({ teamId: e.target.value })}>
                  <MenuItem value="">{t('recruit.filter.allTeams')}</MenuItem>
                  {teams.map((tm) => <MenuItem key={tm.id} value={String(tm.id)}>{tm.name}</MenuItem>)}
                </Select>
              </FormControl>
              <FormControl size="small" fullWidth>
                <InputLabel>{t('recruit.filter.offerStatus')}</InputLabel>
                <Select value={filters.offerStatus} label={t('recruit.filter.offerStatus')} onChange={(e) => updateFilters({ offerStatus: e.target.value })}>
                  <MenuItem value="">{t('common.option.all')}</MenuItem>
                  {OFFER_STATUSES.map((s) => <MenuItem key={s} value={s}>{offerStatusLabel(t, s)}</MenuItem>)}
                </Select>
              </FormControl>
              <FormControl size="small" fullWidth>
                <InputLabel>{t('recruit.exam.filter')}</InputLabel>
                <Select value={filters.examRec} label={t('recruit.exam.filter')} onChange={(e) => updateFilters({ examRec: e.target.value })}>
                  <MenuItem value="">{t('recruit.exam.filterAll')}</MenuItem>
                  {EXAM_RECOMMENDATIONS.map((r) => <MenuItem key={r} value={r}>{t(`recruit.exam.recommendation.${r}`)}</MenuItem>)}
                  <MenuItem value="none">{t('recruit.exam.filterNone')}</MenuItem>
                </Select>
              </FormControl>
              <Autocomplete
                freeSolo
                size="small"
                options={titleOptions}
                getOptionLabel={(o) => (typeof o === 'string' ? o : o.title)}
                renderOption={(props, o) => <li {...props} key={o.title}>{t('recruit.label.titleWithCount', { title: o.title, count: o.count })}</li>}
                inputValue={filters.jobTitle}
                onInputChange={(_, v) => updateFilters({ jobTitle: v })}
                renderInput={(p) => <TextField {...p} label={t('recruit.filter.jobTitle')} />}
              />
              <Link component="button" type="button" underline="hover" sx={{ alignSelf: 'flex-start' }}
                onClick={() => updateFilters({ creatorIds: [], teamId: '', jobTitle: '', examRec: '', offerStatus: '' })}>
                {t('recruit.action.clearFilters')}
              </Link>
            </Box>
          </Popover>
        </>
      }
      selectionBar={
        canEdit ? (
          <SelectionBar count={selectedIds.length} onClear={clearSelection}>
            <Button
              size="small"
              variant="contained"
              color="warning"
              startIcon={<StarIcon />}
              disabled={batchLoading}
              onClick={() => { setBatchPoolForm({ direction: '', reason: '', tags: '', note: '' }); setBatchDialog('toPool') }}
            >
              {t('recruit.action.batchToPool')}
            </Button>
            <Button
              size="small"
              variant="outlined"
              color="error"
              startIcon={<DeleteIcon />}
              disabled={batchLoading}
              onClick={() => setBatchDialog('delete')}
            >
              {t('recruit.action.batchDelete')}
            </Button>
          </SelectionBar>
        ) : undefined
      }
    >
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', gap: 1 }}>
        {loadFailed && <LoadErrorAlert onRetry={retry} />}
        <Box sx={{ flex: 1, minHeight: 280 }}>
          <DataTable
            rows={rows}
            columns={columns}
            checkboxSelection={canEdit}
            rowSelectionModel={selection}
            onRowSelectionModelChange={setSelection}
            onRowClick={({ row }) => setDrawerId(row.id)}
            loading={isLoading}
            rowCount={total}
            paginationMode="server"
            paginationModel={paginationModel}
            onPaginationModelChange={setPaginationModel}
            sortingMode="server"
            sortModel={sortModel}
            onSortModelChange={(m) => { setSortModel(m); resetPage() }}
            pageSizeOptions={HEAVY_PAGE_SIZE_OPTIONS}
            rowHeight={60}
            localeText={{ noRowsLabel: t('recruit.message.noCandidates') }}
          />
        </Box>
      </Box>

      <CandidateDetailDrawer candidateId={drawerId} onClose={() => setDrawerId(null)} />
      {dialog === 'upload' && (
        <ResumeUploadDialog
          onClose={() => setDialog(null)}
          onManual={() => setDialog('manual')}
          onOpenCandidate={(id) => { setDialog(null); setDrawerId(id) }}
        />
      )}
      {dialog === 'manual' && <CandidateFormDialog onClose={() => setDialog(null)} onSaved={(c) => setDrawerId(c.id)} />}
      {dialog === 'batch' && <BatchImportDialog onClose={() => setDialog(null)} onOpenCandidate={(id) => { setDialog(null); setDrawerId(id) }} />}
      {poolTarget && <ToPoolDialog candidate={poolTarget} onClose={() => setPoolTarget(null)} />}
      <ConfirmDialog
        open={!!deleteTarget}
        title={t('recruit.dialog.deleteCandidate')}
        message={t('recruit.dialog.deleteCandidateConfirm', { name: deleteTarget?.name ?? '' })}
        confirmText={t('common.action.delete')}
        confirmColor="error"
        loading={remove.isPending}
        onConfirm={() => deleteTarget && remove.mutate(deleteTarget.id)}
        onCancel={() => setDeleteTarget(null)}
      />
      <Dialog open={batchDialog === 'toPool'} onClose={batchLoading ? undefined : () => setBatchDialog(null)} maxWidth="xs" fullWidth>
        <DialogTitle>{t('recruit.batch.toPoolTitle', { count: selectedIds.length })}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <Alert severity="info">{t('recruit.batch.toPoolHint', { count: selectedIds.length })}</Alert>
            <Box sx={{ display: 'flex', gap: 2 }}>
              <TextField select fullWidth label={t('recruit.field.direction')} value={batchPoolForm.direction} onChange={(e) => setBatchPoolForm((f) => ({ ...f, direction: e.target.value }))}>
                <MenuItem value="">{t('recruit.label.directionAny')}</MenuItem>
                {RESERVE_DIRECTIONS.map((d) => <MenuItem key={d} value={d}>{directionLabel(t, d)}</MenuItem>)}
              </TextField>
              <TextField select fullWidth label={t('recruit.field.reserveReason')} value={batchPoolForm.reason} onChange={(e) => setBatchPoolForm((f) => ({ ...f, reason: e.target.value }))}>
                <MenuItem value="">{t('recruit.label.reasonUnset')}</MenuItem>
                {RESERVE_REASONS.map((r) => <MenuItem key={r} value={r}>{reasonLabel(t, r)}</MenuItem>)}
              </TextField>
            </Box>
            <TextField label={t('recruit.field.tags')} placeholder={t('recruit.placeholder.tags')} fullWidth value={batchPoolForm.tags} onChange={(e) => setBatchPoolForm((f) => ({ ...f, tags: e.target.value }))} />
            <TextField label={t('recruit.field.poolNote')} multiline minRows={2} fullWidth value={batchPoolForm.note} onChange={(e) => setBatchPoolForm((f) => ({ ...f, note: e.target.value }))} />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setBatchDialog(null)} disabled={batchLoading}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleBatchToPool} disabled={batchLoading}>{t('recruit.action.toPool')}</Button>
        </DialogActions>
      </Dialog>
      <ConfirmDialog
        open={batchDialog === 'delete'}
        title={t('recruit.batch.deleteTitle')}
        message={t('recruit.batch.deleteConfirm', { count: selectedIds.length })}
        confirmText={t('common.action.delete')}
        confirmColor="error"
        loading={batchLoading}
        onConfirm={handleBatchDelete}
        onCancel={() => setBatchDialog(null)}
      />
    </ListPageShell>
  )
}
