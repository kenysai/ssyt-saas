import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { Alert, Button, Input, Modal, Select, Tag, Tooltip } from 'antd'
import { ReloadOutlined as RefreshIcon, SearchOutlined as SearchIcon } from '@ant-design/icons'
import type { ColumnDef, SortModel } from '@/components/table/types'
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { DataTable, InfoHint, ListPageShell, PageStats, DEFAULT_PAGE_SIZE } from '@/components'
import { Box, Field, Text } from '@/ui'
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

const sortFromModel = (model: SortModel): OnboardingSort => {
  const s = model[0]
  const pair = s ? SORTS[s.field] : undefined
  return pair ? pair[s.sort === 'desc' ? 1 : 0] : 'date_asc'
}

const DEFAULT_SORT: SortModel = [{ field: 'onboard_date', sort: 'asc' }]

// The risk tone as a tag colour: `secondary` has no antd name of its own, it is the purple of the palette.
const RISK_TAG_COLORS: Record<string, string> = { error: 'error', warning: 'warning', secondary: 'purple', success: 'success' }

// The quick date presets are one exclusive choice: the chosen one is drawn as the primary button.
const PRESETS = { display: 'flex', gap: 0.5 }
// A sentence that carries a way out of it: the link-looking button sits in the sentence, at its own size.
const INLINE_LINK = { fontSize: 13, height: 'auto', padding: 0, verticalAlign: 'baseline' } as const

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
  const [sortModel, setSortModel] = useState<SortModel>(DEFAULT_SORT)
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

  const columns: ColumnDef<OnboardingItem>[] = [
    {
      field: 'name',
      headerName: t('recruit.column.onboarding.name'),
      width: 150,
      sortable: false,
      renderCell: ({ row }) => (
        <Button type="link" onClick={() => setOpen(row)} style={{ ...INLINE_LINK, fontWeight: 600, textAlign: 'left' }}>{row.name}</Button>
      ),
    },
    { field: 'job_title', headerName: t('recruit.column.onboarding.job'), flex: 1, minWidth: 150, sortable: false, valueGetter: (_, row) => row.job_title || '—' },
    { field: 'project_team_name', headerName: t('recruit.column.onboarding.team'), flex: 1, minWidth: 130, sortable: false, valueGetter: (_, row) => row.project_team_name || '—' },
    {
      field: 'offer_status',
      headerName: t('recruit.column.onboarding.offerStatus'),
      width: 110,
      sortable: false,
      renderCell: ({ row }) => (row.offer_status ? <Tag color="success">{offerStatusLabel(t, row.offer_status)}</Tag> : '—'),
    },
    {
      field: 'onboard_date',
      headerName: t('recruit.column.onboarding.onboardDate'),
      width: 135,
      renderCell: ({ row }) => (
        <Box sx={{ lineHeight: 1.4 }}>
          <Text variant="body2" sx={{ fontWeight: 500 }} color={row.risk === 'later' ? 'text.primary' : `${RISK_COLORS[row.risk] ?? 'text'}.main`}>
            {formatDate(row.onboard_date, t('recruit.label.onboarding.toConfirm'))}
          </Text>
          <Text variant="caption" color="text.secondary">{dayText(t, row)}</Text>
        </Box>
      ),
    },
    {
      field: 'risk',
      headerName: t('recruit.column.onboarding.risk'),
      width: 110,
      sortable: false,
      renderCell: ({ row }) => <Tag color={RISK_TAG_COLORS[RISK_COLORS[row.risk] ?? 'default'] ?? 'default'}>{t(`recruit.label.onboarding.risk_${row.risk}`, { defaultValue: row.risk })}</Tag>,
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

  const riskOptions = [
    { value: 'all', label: t('recruit.filter.onboardingRiskAll') },
    ...ONBOARDING_RISKS.map((r) => ({ value: r, label: t(`recruit.label.onboarding.riskFilter_${r}`) })),
  ]

  return (
    <ListPageShell
      actions={
        <Tooltip title={t('common.action.refresh')}>
          <Button
            type="text"
            size="small"
            icon={<RefreshIcon aria-hidden />}
            aria-label={t('common.action.refresh')}
            onClick={() => queryClient.invalidateQueries({ queryKey: ['onboarding-overview'] })}
          />
        </Tooltip>
      }
      filters={
        <>
          <InfoHint title={t('recruit.message.onboardingScope')} />
          <Input
            size="small"
            placeholder={t('recruit.filter.onboardingKeyword')}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onBlur={applyKeyword}
            onKeyDown={(e) => e.key === 'Enter' && applyKeyword()}
            style={{ width: 200 }}
            prefix={<SearchIcon aria-hidden />}
          />
          <Box role="group" aria-label={t('recruit.filter.onboardingDate')} sx={PRESETS}>
            {ONBOARDING_PRESETS.map((days) => (
              <Button
                key={days}
                size="small"
                aria-pressed={preset === days}
                type={preset === days ? 'primary' : 'default'}
                onClick={() => choosePreset(preset === days ? null : days)}
              >
                {t(`recruit.filter.onboardingPreset${days}`)}
              </Button>
            ))}
          </Box>
          <Field label={t('recruit.filter.onboardingRisk')} sx={{ width: 120 }}>
            <Select
              value={risk}
              onChange={(v: OnboardingRisk | 'all') => { setRisk(v); resetPage() }}
              options={riskOptions}
            />
          </Field>
          <Button onClick={clear}>{t('recruit.action.clearFilters')}</Button>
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
          <Alert
            type="warning"
            showIcon
            style={{ flexShrink: 0 }}
            title={
              <>
                {t('recruit.message.onboardingPresetHides', { pending: num(overview?.pending_date_count) })}{' '}
                <Button type="link" style={INLINE_LINK} onClick={() => choosePreset(null)}>{t('recruit.action.onboardingClearDates')}</Button>{' '}
                {t('recruit.message.onboardingPresetHidesTail')}
              </>
            }
          />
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
            rowHeight={56}
            localeText={{ noRowsLabel: t('recruit.message.onboardingEmpty') }}
          />
        </Box>
      </Box>

      {open && details && (
        <Modal
          open
          width={480}
          onCancel={() => setOpen(null)}
          title={
            <Box>
              {t('recruit.dialog.onboardingTitle', { name: open.name })}
              <Text variant="caption" color="text.secondary" component="div">{t('recruit.dialog.onboardingSubtitle')}</Text>
            </Box>
          }
          footer={[<Button key="close" onClick={() => setOpen(null)}>{t('common.action.close')}</Button>]}
        >
          <Alert type="warning" showIcon style={{ marginBottom: 16 }} title={t('recruit.message.onboardingLock')} />
          <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, gap: 1.5 }}>
            {details.map(([label, value]) => (
              <Box key={label} sx={{ border: 1, borderColor: 'divider', borderRadius: 2, p: 1.5, bgcolor: 'action.hover' }}>
                <Text variant="caption" color="text.secondary" component="div">{label}</Text>
                <Text variant="body2" sx={{ fontWeight: 500, mt: 0.5 }}>{value}</Text>
              </Box>
            ))}
          </Box>
        </Modal>
      )}
    </ListPageShell>
  )
}
