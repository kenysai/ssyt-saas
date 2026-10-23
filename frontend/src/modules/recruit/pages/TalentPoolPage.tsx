import { useState } from 'react'
import {
  Alert, Badge, Box, Button, Chip, FormControl, IconButton, InputAdornment, InputLabel, Link, MenuItem, Popover, Select, TextField, Tooltip, Typography,
} from '@mui/material'
import {
  Delete as DeleteIcon, FilterList as FilterIcon, Refresh as RefreshIcon, Search as SearchIcon, UploadFile as UploadIcon, UploadFileOutlined as UploadOutlinedIcon, Visibility as VisibilityIcon,
} from '@mui/icons-material'
import type { GridColDef, GridSortModel } from '@mui/x-data-grid'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, DataTable, ListPageShell, PageStats, useToast } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { RESERVE_DIRECTIONS, RESERVE_REASONS, candidateApi, poolApi, type PoolCandidate, type PoolSort } from '../api'
import { BatchImportDialog } from '../components/BatchImportDialog'
import { CandidateDetailDrawer } from '../components/CandidateDetailDrawer'
import { CreatorFilter } from '../components/CreatorFilter'
import { LoadErrorAlert } from '../components/LoadErrorAlert'
import { ResumeUploadDialog } from '../components/ResumeUploadDialog'
import { POOL_DEGREES, degreeLabel, poolAgeLabel } from '../poolUtils'
import { degreeOf } from '../poolMatch'
import { directionLabel, errorMessage, isBrokenResponse, pageOf, reasonLabel, toApiPage } from '../utils'

const EMPTY_MORE = { tag: '', degree: '', yearsMin: '', yearsMax: '' }
const MAX_TAGS_SHOWN = 4

// The oldest first when the "saved" column is sorted ascending; the newest in the pool first otherwise.
function sortFromModel(model: GridSortModel): PoolSort {
  return model[0]?.sort === 'asc' ? 'reserved_asc' : 'reserved_desc'
}

// A whole number typed in a box, or undefined when it is empty or not one.
const wholeNumber = (text: string) => (/^\d{1,2}$/.test(text.trim()) ? Number(text.trim()) : undefined)

// The talent pool: the people who were good but had no seat. What was put away (and why) is shown instead of the
// matching score and the stage, which belong to the hiring pipeline.
export function TalentPoolPage() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canEdit = useAuthStore((s) => s.hasPermission('recruit:edit'))

  const [keyword, setKeyword] = useState('') // what is typed
  const [appliedKeyword, setAppliedKeyword] = useState('') // what was applied (Enter or leaving the box)
  const [direction, setDirection] = useState('')
  const [reason, setReason] = useState('')
  const [creatorIds, setCreatorIds] = useState<string[]>([])
  const [more, setMore] = useState(EMPTY_MORE)
  const [moreAnchor, setMoreAnchor] = useState<HTMLElement | null>(null)
  const [sortModel, setSortModel] = useState<GridSortModel>([])
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: 20 })
  const [drawerId, setDrawerId] = useState<number | null>(null)
  const [dialog, setDialog] = useState<'upload' | 'batch' | null>(null)
  const [removeTarget, setRemoveTarget] = useState<PoolCandidate | null>(null)

  const resetPage = () => setPaginationModel((m) => ({ ...m, page: 0 }))
  const applyKeyword = () => {
    if (keyword.trim() === appliedKeyword) return
    setAppliedKeyword(keyword.trim())
    resetPage()
  }
  const updateMore = (patch: Partial<typeof more>) => {
    setMore((m) => ({ ...m, ...patch }))
    resetPage()
  }

  const params = {
    keyword: appliedKeyword,
    direction,
    reserve_reason: reason,
    creator_ids: creatorIds.join(','),
    tag: more.tag.trim(),
    degree: more.degree,
    years_min: wholeNumber(more.yearsMin),
    years_max: wholeNumber(more.yearsMax),
    sort: sortFromModel(sortModel),
  }
  const { data, isLoading, isError } = useQuery({
    queryKey: ['candidates', 'pool', params, paginationModel],
    queryFn: () => poolApi.list({ ...params, page: toApiPage(paginationModel.page), page_size: paginationModel.pageSize }),
    placeholderData: keepPreviousData,
  })
  const { items: rows, total } = pageOf<PoolCandidate>(data)
  const loadFailed = isError || isBrokenResponse(data, 'page')

  // the figures are a convenience: when they cannot be read the list is still there, and they show a dash
  const { data: statsRes } = useQuery({ queryKey: ['candidates', 'pool-stats'], queryFn: poolApi.stats })
  const stats = statsRes?.success === true && statsRes.data && typeof statsRes.data === 'object' ? statsRes.data : undefined
  const figure = (n: number | undefined) => (typeof n === 'number' ? n : '—')

  const moreActive = (more.tag.trim() ? 1 : 0) + (more.degree ? 1 : 0) + (more.yearsMin.trim() ? 1 : 0) + (more.yearsMax.trim() ? 1 : 0)
  const filtered = !!(appliedKeyword || direction || reason || creatorIds.length || moreActive)
  const clearMore = () => { setMore(EMPTY_MORE); resetPage() }
  const clearAll = () => {
    setKeyword(''); setAppliedKeyword(''); setDirection(''); setReason(''); setCreatorIds([]); setMore(EMPTY_MORE); resetPage()
  }

  const remove = useMutation({
    mutationFn: (id: number) => candidateApi.remove(id),
    onSuccess: () => {
      for (const key of ['candidates', 'jobs', 'project-teams']) queryClient.invalidateQueries({ queryKey: [key] })
      setRemoveTarget(null)
      toast.success(t('recruit.toast.deleteSuccess'))
    },
    onError: (err) => {
      setRemoveTarget(null)
      toast.error(errorMessage(t, err, t('recruit.toast.deleteFailed')))
    },
  })

  const columns: GridColDef<PoolCandidate>[] = [
    {
      field: 'name',
      headerName: t('recruit.column.candidate'),
      width: 170,
      sortable: false,
      renderCell: ({ row }) => (
        <Box sx={{ minWidth: 0, lineHeight: 1.4 }}>
          <Link component="button" type="button" underline="hover" onClick={() => setDrawerId(row.id)} sx={{ fontWeight: 600, textAlign: 'left' }}>
            {row.name}
          </Link>
          <Typography variant="caption" color="text.secondary" component="div" noWrap>
            {[row.phone, row.age != null && t('recruit.label.age', { count: row.age }), row.base_city].filter(Boolean).join(' · ')}
          </Typography>
        </Box>
      ),
    },
    {
      field: 'reserve_direction',
      headerName: t('recruit.pool.column.directionTags'),
      flex: 1,
      minWidth: 260,
      sortable: false,
      renderCell: ({ row }) => {
        const tags = Array.isArray(row.reserve_tags) ? row.reserve_tags : []
        return (
          <Box sx={{ minWidth: 0, lineHeight: 1.4 }}>
            <Typography variant="body2" noWrap>{row.reserve_direction ? directionLabel(t, row.reserve_direction) : '—'}</Typography>
            {tags.length > 0 && (
              <Box sx={{ display: 'flex', gap: 0.5, mt: 0.25, flexWrap: 'nowrap', overflow: 'hidden' }}>
                {tags.slice(0, MAX_TAGS_SHOWN).map((tag) => <Chip key={tag} size="small" variant="outlined" label={tag} title={tag} sx={{ maxWidth: 84 }} />)}
                {tags.length > MAX_TAGS_SHOWN && <Chip size="small" variant="outlined" label={`+${tags.length - MAX_TAGS_SHOWN}`} sx={{ flexShrink: 0 }} />}
              </Box>
            )}
          </Box>
        )
      },
    },
    {
      field: 'years_of_experience',
      headerName: t('recruit.pool.column.yearsDegree'),
      width: 100,
      sortable: false,
      renderCell: ({ row }) => (
        <Box sx={{ lineHeight: 1.4 }}>
          <Typography variant="body2">{row.years_of_experience != null ? t('recruit.label.yearsOfExperience', { count: row.years_of_experience }) : '—'}</Typography>
          <Typography variant="caption" color="text.secondary">{degreeLabel(t, degreeOf(row.education)) || '—'}</Typography>
        </Box>
      ),
    },
    { field: 'expected_salary', headerName: t('recruit.column.expectedSalary'), width: 100, sortable: false, valueGetter: (v: string) => v || '—' },
    {
      field: 'reserve_reason',
      headerName: t('recruit.pool.column.reason'),
      flex: 1,
      minWidth: 150,
      sortable: false,
      renderCell: ({ row }) => (
        <Box sx={{ minWidth: 0, lineHeight: 1.4 }}>
          <Typography variant="body2" noWrap>{row.reserve_reason ? reasonLabel(t, row.reserve_reason) : t('recruit.label.pool')}</Typography>
          {row.reserve_note && <Typography variant="caption" color="text.secondary" noWrap component="div" title={row.reserve_note}>{row.reserve_note}</Typography>}
        </Box>
      ),
    },
    {
      field: 'reserved_at',
      headerName: t('recruit.pool.column.saved'),
      width: 96,
      renderCell: ({ row }) => <Typography variant="body2">{poolAgeLabel(t, row.reserved_at) || '—'}</Typography>,
    },
    {
      field: 'created_by_name',
      headerName: t('recruit.pool.column.owner'),
      width: 90,
      sortable: false,
      valueGetter: (v: string | null) => v || '—',
    },
    {
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 100,
      sortable: false,
      renderCell: ({ row }) => (
        <Box>
          <Tooltip title={t('common.action.viewDetail')}>
            <IconButton size="small" aria-label={`${t('common.action.viewDetail')} ${row.name}`} onClick={() => setDrawerId(row.id)}>
              <VisibilityIcon fontSize="small" />
            </IconButton>
          </Tooltip>
          {canEdit && (
            <Tooltip title={t('recruit.pool.remove')}>
              <IconButton size="small" color="error" aria-label={`${t('recruit.pool.remove')} ${row.name}`} onClick={() => setRemoveTarget(row)}>
                <DeleteIcon fontSize="small" />
              </IconButton>
            </Tooltip>
          )}
        </Box>
      ),
    },
  ]

  const empty = !isLoading && !loadFailed && total === 0

  return (
    <ListPageShell
      actions={
        <>
          <Button startIcon={<RefreshIcon />} onClick={() => queryClient.invalidateQueries({ queryKey: ['candidates'] })}>
            {t('common.action.refresh')}
          </Button>
          {canEdit && (
            <Button variant="outlined" startIcon={<UploadOutlinedIcon />} onClick={() => setDialog('batch')}>
              {t('recruit.pool.action.batchUpload')}
            </Button>
          )}
          {canEdit && (
            <Button variant="contained" startIcon={<UploadIcon />} onClick={() => setDialog('upload')}>
              {t('recruit.pool.action.upload')}
            </Button>
          )}
        </>
      }
      filters={
        <>
          <TextField
            size="small"
            placeholder={t('recruit.pool.filter.keyword')}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onBlur={applyKeyword}
            onKeyDown={(e) => e.key === 'Enter' && applyKeyword()}
            sx={{ minWidth: 280 }}
            slotProps={{ input: { startAdornment: <InputAdornment position="start"><SearchIcon /></InputAdornment> } }}
          />
          <FormControl size="small" sx={{ minWidth: 130 }}>
            <InputLabel id="pool-direction-label">{t('recruit.field.direction')}</InputLabel>
            <Select labelId="pool-direction-label" value={direction} label={t('recruit.field.direction')} onChange={(e) => { setDirection(e.target.value); resetPage() }}>
              <MenuItem value="">{t('recruit.pool.filter.allDirections')}</MenuItem>
              {RESERVE_DIRECTIONS.map((d) => <MenuItem key={d} value={d}>{directionLabel(t, d)}</MenuItem>)}
            </Select>
          </FormControl>
          <FormControl size="small" sx={{ minWidth: 150 }}>
            <InputLabel id="pool-reason-label">{t('recruit.field.reserveReason')}</InputLabel>
            <Select labelId="pool-reason-label" value={reason} label={t('recruit.field.reserveReason')} onChange={(e) => { setReason(e.target.value); resetPage() }}>
              <MenuItem value="">{t('recruit.pool.filter.allReasons')}</MenuItem>
              {RESERVE_REASONS.map((r) => <MenuItem key={r} value={r}>{reasonLabel(t, r)}</MenuItem>)}
            </Select>
          </FormControl>
          <CreatorFilter value={creatorIds} onChange={(ids) => { setCreatorIds(ids); resetPage() }} />
          <Badge color="primary" variant="dot" invisible={moreActive === 0}>
            <Button variant="outlined" startIcon={<FilterIcon />} onClick={(e) => setMoreAnchor(e.currentTarget)}>
              {t('recruit.pool.filter.more')}
            </Button>
          </Badge>
          <Popover open={!!moreAnchor} anchorEl={moreAnchor} onClose={() => setMoreAnchor(null)} anchorOrigin={{ vertical: 'bottom', horizontal: 'left' }}>
            <Box sx={{ p: 2, width: 320, display: 'flex', flexDirection: 'column', gap: 2 }}>
              <TextField size="small" label={t('recruit.pool.filter.tag')} value={more.tag} onChange={(e) => updateMore({ tag: e.target.value })} />
              <FormControl size="small" fullWidth>
                <InputLabel id="pool-degree-label">{t('recruit.pool.filter.degree')}</InputLabel>
                <Select labelId="pool-degree-label" value={more.degree} label={t('recruit.pool.filter.degree')} onChange={(e) => updateMore({ degree: e.target.value })}>
                  <MenuItem value="">{t('recruit.pool.filter.anyDegree')}</MenuItem>
                  {POOL_DEGREES.map((d) => <MenuItem key={d} value={d}>{degreeLabel(t, d)}</MenuItem>)}
                </Select>
              </FormControl>
              <Box sx={{ display: 'flex', gap: 1, alignItems: 'center' }}>
                <TextField size="small" label={t('recruit.pool.filter.yearsMin')} value={more.yearsMin} onChange={(e) => updateMore({ yearsMin: e.target.value })} slotProps={{ htmlInput: { inputMode: 'numeric' } }} />
                <TextField size="small" label={t('recruit.pool.filter.yearsMax')} value={more.yearsMax} onChange={(e) => updateMore({ yearsMax: e.target.value })} slotProps={{ htmlInput: { inputMode: 'numeric' } }} />
              </Box>
              <Link component="button" type="button" underline="hover" sx={{ alignSelf: 'flex-start' }} onClick={clearMore}>
                {t('recruit.action.clearFilters')}
              </Link>
            </Box>
          </Popover>
        </>
      }
    >
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', gap: 1 }}>
        <Box sx={{ flexShrink: 0 }}>
          <PageStats
            items={[
              { label: t('recruit.pool.stat.total'), value: figure(stats?.total) },
              { label: t('recruit.pool.stat.monthNew'), value: figure(stats?.monthly_new) },
              { label: t('recruit.pool.stat.monthActivated'), value: figure(stats?.monthly_activated) },
            ]}
          />
        </Box>
        {loadFailed && <LoadErrorAlert onRetry={() => queryClient.invalidateQueries({ queryKey: ['candidates'] })} />}
        {empty ? (
          <Box sx={{ flex: 1, minHeight: 280, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
            {filtered ? (
              <Alert severity="info" action={<Button color="inherit" size="small" onClick={clearAll}>{t('recruit.action.clearFilters')}</Button>}>
                {t('recruit.pool.emptyFiltered')}
              </Alert>
            ) : (
              <Box sx={{ textAlign: 'center' }}>
                <Typography variant="body1" color="text.secondary">{t('recruit.pool.empty')}</Typography>
                {canEdit && <Button sx={{ mt: 1.5 }} variant="outlined" startIcon={<UploadIcon />} onClick={() => setDialog('upload')}>{t('recruit.pool.action.goUpload')}</Button>}
              </Box>
            )}
          </Box>
        ) : (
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
              onSortModelChange={(m) => { setSortModel(m); resetPage() }}
              rowHeight={64}
            />
          </Box>
        )}
      </Box>

      <CandidateDetailDrawer candidateId={drawerId} onClose={() => setDrawerId(null)} />
      {dialog === 'upload' && (
        <ResumeUploadDialog defaultScope="pool" onClose={() => setDialog(null)} onOpenCandidate={(id) => { setDialog(null); setDrawerId(id) }} />
      )}
      {dialog === 'batch' && (
        <BatchImportDialog defaultScope="pool" onClose={() => setDialog(null)} onOpenCandidate={(id) => { setDialog(null); setDrawerId(id) }} />
      )}
      <ConfirmDialog
        open={!!removeTarget}
        title={t('recruit.pool.removeTitle')}
        message={t('recruit.pool.removeConfirm', { name: removeTarget?.name ?? '' })}
        confirmText={t('recruit.pool.remove')}
        confirmColor="error"
        loading={remove.isPending}
        onConfirm={() => removeTarget && remove.mutate(removeTarget.id)}
        onCancel={() => setRemoveTarget(null)}
      />
    </ListPageShell>
  )
}
