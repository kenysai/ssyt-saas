import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import {
  Alert, Box, Button, Chip, Dialog, DialogActions, DialogContent, DialogTitle, FormControl, IconButton, InputAdornment, InputLabel, Link, MenuItem,
  Select, TextField, ToggleButton, ToggleButtonGroup, Tooltip, Typography,
} from '@mui/material'
import { Close as CloseIcon, Refresh as RefreshIcon, Search as SearchIcon } from '@mui/icons-material'
import type { GridColDef, GridSortModel } from '@mui/x-data-grid'
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { DataTable, InfoHint, ListPageShell, PageStats, DEFAULT_PAGE_SIZE, HEAVY_PAGE_SIZE_OPTIONS } from '@/components'
import { formatDate } from '@/utils/date'
import { onboardingApi, type OnboardingItem, type OnboardingOverview, type OnboardingRisk, type OnboardingSort } from '../api'
import { LoadErrorAlert } from '../components/LoadErrorAlert'
import { dayText, offerStatusLabel, ONBOARDING_PRESETS, ONBOARDING_RISKS, presetDateTo, RISK_COLORS } from '../offerUtils'
import { formatDateTime, isBrokenResponse, toApiPage } from '../utils'

// The three columns the list can be sorted by, and the server's sort for each direction.
const SORTS: Record<string, [OnboardingSort, OnboardingSort]> = {
  onboard_date: ['date_asc', 'date_desc'],
  offer_sent_date: ['offer_sent_asc', 'offer_sent_desc'],
  updated_at: ['updated_asc', 'updated_desc'],
}

const sortFromModel = (model: GridSortModel): OnboardingSort => {
  const s = model[0]
  const pair = s ? SORTS[s.field] : undefined
  return pair ? pair[s.sort === 'desc' ? 1 : 0] : 'date_asc'
}

const DEFAULT_SORT: GridSortModel = [{ field: 'onboard_date', sort: 'asc' }]

// The overview of everyone waiting to start: who, with which offer, on which day, and how close that day is.
// It shows the candidates the user may see; the figures above the table ignore the filters.
export function OnboardingOverviewPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  const [keyword, setKeyword] = useState('') // what is typed
  const [appliedKeyword, setAppliedKeyword] = useState('') // what was applied (Enter or leaving the box)
  const [preset, setPreset] = useState<number | null>(null)
  // The dashboard links here with ?risk=overdue or ?risk=within7
  const [searchParams] = useSearchParams()
  const [risk, setRisk] = useState<OnboardingRisk | 'all'>(() => {
    const fromUrl = searchParams.get('risk')
    return ONBOARDING_RISKS.find((r) => r === fromUrl) ?? 'all'
  })
  const [sortModel, setSortModel] = useState<GridSortModel>(DEFAULT_SORT)
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: DEFAULT_PAGE_SIZE })
  const [open, setOpen] = useState<OnboardingItem | null>(null)

  const resetPage = () => setPaginationModel((m) => ({ ...m, page: 0 }))
  const applyKeyword = () => {
    if (keyword.trim() === appliedKeyword) return
    setAppliedKeyword(keyword.trim())
    resetPage()
  }
  const choosePreset = (days: number | null) => {
    setPreset(days)
    resetPage()
  }
  const clear = () => {
    setKeyword('')
    setAppliedKeyword('')
    setPreset(null)
    setRisk('all')
    setSortModel(DEFAULT_SORT)
    setPaginationModel({ page: 0, pageSize: paginationModel.pageSize })
  }

  const params = {
    keyword: appliedKeyword,
    risk,
    sort: sortFromModel(sortModel),
    date_to: preset ? presetDateTo(preset) : undefined,
  }
  const { data, isLoading, isError } = useQuery({
    queryKey: ['onboarding-overview', params, paginationModel],
    queryFn: () => onboardingApi.list({ ...params, page: toApiPage(paginationModel.page), page_size: paginationModel.pageSize }),
    placeholderData: keepPreviousData,
  })
  const loadFailed = isError || isBrokenResponse(data, 'page')
  const overview: OnboardingOverview | undefined = !loadFailed && data?.success === true ? data.data : undefined
  const rows = overview?.items ?? []
  const num = (n: number | undefined) => (typeof n === 'number' ? n : 0)

  const columns: GridColDef<OnboardingItem>[] = [
    {
      field: 'name',
      headerName: t('recruit.column.onboarding.name'),
      width: 150,
      sortable: false,
      renderCell: ({ row }) => (
        <Link component="button" type="button" underline="hover" onClick={() => setOpen(row)} sx={{ fontWeight: 600, textAlign: 'left' }}>{row.name}</Link>
      ),
    },
    { field: 'job_title', headerName: t('recruit.column.onboarding.job'), flex: 1, minWidth: 150, sortable: false, valueGetter: (_, row) => row.job_title || '—' },
    { field: 'project_team_name', headerName: t('recruit.column.onboarding.team'), flex: 1, minWidth: 130, sortable: false, valueGetter: (_, row) => row.project_team_name || '—' },
    {
      field: 'offer_status',
      headerName: t('recruit.column.onboarding.offerStatus'),
      width: 110,
      sortable: false,
      renderCell: ({ row }) => (row.offer_status ? <Chip size="small" color="success" variant="outlined" label={offerStatusLabel(t, row.offer_status)} /> : '—'),
    },
    {
      field: 'onboard_date',
      headerName: t('recruit.column.onboarding.onboardDate'),
      width: 135,
      renderCell: ({ row }) => (
        <Box sx={{ lineHeight: 1.4 }}>
          <Typography variant="body2" sx={{ fontWeight: 500 }} color={row.risk === 'later' ? 'text.primary' : `${RISK_COLORS[row.risk] ?? 'text'}.main`}>
            {formatDate(row.onboard_date, t('recruit.label.onboarding.toConfirm'))}
          </Typography>
          <Typography variant="caption" color="text.secondary">{dayText(t, row)}</Typography>
        </Box>
      ),
    },
    {
      field: 'risk',
      headerName: t('recruit.column.onboarding.risk'),
      width: 110,
      sortable: false,
      renderCell: ({ row }) => <Chip size="small" variant="outlined" color={RISK_COLORS[row.risk] ?? 'default'} label={t(`recruit.label.onboarding.risk_${row.risk}`, { defaultValue: row.risk })} />,
    },
    {
      field: 'offer_sent_date',
      headerName: t('recruit.column.onboarding.offerSentDate'),
      width: 110,
      valueGetter: (_, row) => formatDate(row.offer_sent_date, t('recruit.label.onboarding.toConfirm')),
    },
    { field: 'owner_name', headerName: t('recruit.column.onboarding.owner'), width: 110, sortable: false, valueGetter: (_, row) => row.owner_name || '—' },
    { field: 'updated_at', headerName: t('recruit.column.onboarding.updatedAt'), width: 148, valueGetter: (_, row) => formatDateTime(row.updated_at) || '—' },
  ]

  const details = open && [
    [t('recruit.column.onboarding.job'), open.job_title || '—'],
    [t('recruit.column.onboarding.team'), open.project_team_name || '—'],
    [t('recruit.column.onboarding.offerStatus'), open.offer_status ? offerStatusLabel(t, open.offer_status) : '—'],
    [t('recruit.column.onboarding.onboardDate'), formatDate(open.onboard_date, t('recruit.label.onboarding.toConfirm'))],
    [t('recruit.column.onboarding.risk'), t(`recruit.label.onboarding.risk_${open.risk}`, { defaultValue: open.risk })],
    [t('recruit.label.onboarding.daysLabel'), dayText(t, open)],
    [t('recruit.column.onboarding.offerSentDate'), formatDate(open.offer_sent_date, t('recruit.label.onboarding.toConfirm'))],
    [t('recruit.column.onboarding.owner'), open.owner_name || '—'],
    [t('recruit.column.onboarding.updatedAt'), formatDateTime(open.updated_at) || '—'],
  ]

  return (
    <ListPageShell
      actions={
        <Tooltip title={t('common.action.refresh')}>
          <IconButton size="small" onClick={() => queryClient.invalidateQueries({ queryKey: ['onboarding-overview'] })} aria-label={t('common.action.refresh')}>
            <RefreshIcon fontSize="small" />
          </IconButton>
        </Tooltip>
      }
      filters={
        <>
          <InfoHint title={t('recruit.message.onboardingScope')} />
          <TextField
            size="small"
            placeholder={t('recruit.filter.onboardingKeyword')}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onBlur={applyKeyword}
            onKeyDown={(e) => e.key === 'Enter' && applyKeyword()}
            sx={{ width: 200 }}
            slotProps={{ input: { startAdornment: <InputAdornment position="start"><SearchIcon /></InputAdornment> } }}
          />
          <ToggleButtonGroup
            size="small"
            exclusive
            value={preset}
            onChange={(_, v: number | null) => choosePreset(v)}
            aria-label={t('recruit.filter.onboardingDate')}
          >
            {ONBOARDING_PRESETS.map((days) => (
              <ToggleButton key={days} value={days} sx={{ px: 1.5 }}>{t(`recruit.filter.onboardingPreset${days}`)}</ToggleButton>
            ))}
          </ToggleButtonGroup>
          <FormControl size="small" sx={{ width: 120 }}>
            <InputLabel id="onboarding-risk-label">{t('recruit.filter.onboardingRisk')}</InputLabel>
            <Select labelId="onboarding-risk-label" value={risk} label={t('recruit.filter.onboardingRisk')} onChange={(e) => { setRisk(e.target.value as OnboardingRisk | 'all'); resetPage() }}>
              <MenuItem value="all">{t('recruit.filter.onboardingRiskAll')}</MenuItem>
              {ONBOARDING_RISKS.map((r) => <MenuItem key={r} value={r}>{t(`recruit.label.onboarding.riskFilter_${r}`)}</MenuItem>)}
            </Select>
          </FormControl>
          <Button variant="outlined" onClick={clear}>{t('recruit.action.clearFilters')}</Button>
        </>
      }
    >
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', gap: 1 }}>
        {loadFailed && <LoadErrorAlert onRetry={() => queryClient.invalidateQueries({ queryKey: ['onboarding-overview'] })} />}
        <Box sx={{ flexShrink: 0 }}>
          <PageStats
            items={[
              { label: t('recruit.label.onboarding.statTotal'), value: num(overview?.total_count) },
              { label: t('recruit.label.onboarding.statOverdue'), value: num(overview?.overdue_count), color: 'error.main' },
              { label: t('recruit.label.onboarding.statWithin7'), value: num(overview?.within7_count), color: 'warning.main' },
              { label: t('recruit.label.onboarding.statPending'), value: num(overview?.pending_date_count), color: 'secondary.main' },
            ]}
          />
        </Box>
        {preset && (
          <Alert severity="warning" sx={{ flexShrink: 0 }}>
            {t('recruit.message.onboardingPresetHides', { pending: num(overview?.pending_date_count) })}{' '}
            <Link component="button" type="button" underline="always" onClick={() => choosePreset(null)} sx={{ verticalAlign: 'baseline' }}>
              {t('recruit.action.onboardingClearDates')}
            </Link>{' '}
            {t('recruit.message.onboardingPresetHidesTail')}
          </Alert>
        )}
        <Box sx={{ flex: 1, minHeight: 280 }}>
          <DataTable
            rows={rows}
            columns={columns}
            getRowId={(r) => r.candidate_id}
            onRowClick={({ row }) => setOpen(row)}
            loading={isLoading}
            rowCount={num(overview?.total)}
            paginationMode="server"
            paginationModel={paginationModel}
            onPaginationModelChange={setPaginationModel}
            sortingMode="server"
            sortModel={sortModel}
            onSortModelChange={(m) => { setSortModel(m); resetPage() }}
            pageSizeOptions={HEAVY_PAGE_SIZE_OPTIONS}
            rowHeight={60}
            localeText={{ noRowsLabel: t('recruit.message.onboardingEmpty') }}
          />
        </Box>
      </Box>

      <Dialog open={open !== null} onClose={() => setOpen(null)} maxWidth="sm" fullWidth>
        {open && details && (
          <>
            <DialogTitle sx={{ display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', pr: 1 }}>
              <Box>
                {t('recruit.dialog.onboardingTitle', { name: open.name })}
                <Typography variant="caption" color="text.secondary" component="div">{t('recruit.dialog.onboardingSubtitle')}</Typography>
              </Box>
              <IconButton onClick={() => setOpen(null)} aria-label={t('common.action.close')}><CloseIcon /></IconButton>
            </DialogTitle>
            <DialogContent>
              <Alert severity="warning" icon={false} sx={{ mb: 2 }}>{t('recruit.message.onboardingLock')}</Alert>
              <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, gap: 1.5 }}>
                {details.map(([label, value]) => (
                  <Box key={label} sx={{ border: 1, borderColor: 'divider', borderRadius: 2, p: 1.5, bgcolor: 'action.hover' }}>
                    <Typography variant="caption" color="text.secondary" component="div">{label}</Typography>
                    <Typography variant="body2" sx={{ fontWeight: 500, mt: 0.5 }}>{value}</Typography>
                  </Box>
                ))}
              </Box>
            </DialogContent>
            <DialogActions><Button onClick={() => setOpen(null)}>{t('common.action.close')}</Button></DialogActions>
          </>
        )}
      </Dialog>
    </ListPageShell>
  )
}
