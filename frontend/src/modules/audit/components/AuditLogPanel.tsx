import { useState } from 'react'
import { Alert, Badge, Box, Button, Chip, IconButton, MenuItem, Popover, TextField, Tooltip, Typography } from '@mui/material'
import { Download as DownloadIcon, FilterList as FilterIcon, Refresh as RefreshIcon } from '@mui/icons-material'
import type { GridColDef } from '@mui/x-data-grid'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import dayjs from 'dayjs'
import { useTranslation } from 'react-i18next'
import { DataTable, InfoHint, PageStats, PageToolbar, useToast, DEFAULT_PAGE_SIZE, PAGE_SIZE_OPTIONS } from '@/components'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { httpStatus } from '@/utils/httpStatus'
import { apiErrorMessage } from '@/utils/apiError'
import { AUDIT_CATEGORIES, AUDIT_OUTCOMES, auditApi, type AuditEvent } from '../api'
import { useAuditLabels } from '../labels'
import {
  AUDIT_ACTIONS, AUDIT_RESOURCES, EMPTY_FILTERS, RANGE_PRESETS, buildFilter, formatAuditTime, keyPart, outcomeColor, toLocalInput,
  type AuditFilterState, type RangePreset,
} from '../utils'
import { AuditEventDrawer } from './AuditEventDrawer'

const PAGE_SIZES = PAGE_SIZE_OPTIONS
const EXPORT_MAX_ROWS = 50000 // the server cuts a CSV here and says so in a header

// 系统设置 → 审计日志: who did what and when. Read-only. Pages are keyset pages (previous / next, no total); the
// cursors of the pages passed are kept so that "previous" is the cursor it was reached with.
export function AuditLogPanel() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const labels = useAuditLabels()

  const [filters, setFilters] = useState<AuditFilterState>(EMPTY_FILTERS)
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE)
  const [cursors, setCursors] = useState<string[]>([]) // cursors[i] opens page i + 2; none for page 1
  const [selected, setSelected] = useState<AuditEvent | null>(null)
  const [filterAnchor, setFilterAnchor] = useState<HTMLElement | null>(null)
  const moreFilterCount = [
    filters.range === 'custom' ? (filters.from || filters.to) : '',
    filters.action,
    filters.resource,
    filters.outcome,
    filters.ip.trim(),
  ].filter(Boolean).length

  // Typing in a text filter waits for a pause; choosing from a list is applied after the same short delay.
  const applied = useDebouncedValue(filters)
  const problem = buildFilter(applied, new Date()).problem
  const cursor = cursors.length > 0 ? cursors[cursors.length - 1] : undefined

  const { data, isLoading, isFetching, error, refetch } = useQuery({
    queryKey: ['audit-events', applied, cursor, pageSize],
    queryFn: async () => {
      // "now" is taken when the request is made, so refreshing a relative range moves it forward
      const built = buildFilter(applied, new Date())
      const res = await auditApi.list({ ...built.filter, cursor, page_size: pageSize })
      if (!res.success) throw new Error('audit list failed')
      return res.data
    },
    enabled: !problem,
    placeholderData: keepPreviousData,
  })
  const items = data?.items ?? []

  const statusQuery = useQuery({
    queryKey: ['audit-events', 'status'],
    queryFn: async () => {
      const res = await auditApi.status()
      return res.success ? res.data : null
    },
    retry: false,
  })
  const status = statusQuery.data ?? null

  const change = (patch: Partial<AuditFilterState>) => {
    setFilters((f) => ({ ...f, ...patch }))
    setCursors([])
  }
  const changeRange = (range: RangePreset) => {
    // switching to a custom range starts from the last 7 days, so the two fields are never empty and wrong
    if (range === 'custom' && !filters.from) {
      const now = new Date()
      change({ range, from: toLocalInput(new Date(now.getTime() - 7 * 24 * 3600 * 1000)), to: toLocalInput(now) })
    } else {
      change({ range })
    }
  }

  const refresh = () => {
    queryClient.invalidateQueries({ queryKey: ['audit-events'] })
  }

  const exportMutation = useMutation({
    mutationFn: async () => {
      const built = buildFilter(applied, new Date())
      if (!built.filter) throw new Error('invalid filter')
      return auditApi.exportCsv(built.filter)
    },
    onSuccess: ({ blob, truncated }) => {
      const url = window.URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `audit-events-${dayjs().format('YYYYMMDD-HHmm')}.csv`
      document.body.appendChild(a)
      a.click()
      window.URL.revokeObjectURL(url)
      document.body.removeChild(a)
      if (truncated) toast.warning(t('audit.toast.exportTruncated', { max: EXPORT_MAX_ROWS }))
      else toast.success(t('audit.toast.exportSuccess'))
      // an export is itself an event: it shows up in the list on the next refresh
      queryClient.invalidateQueries({ queryKey: ['audit-events'] })
    },
    onError: () => toast.error(t('audit.toast.exportError')),
  })

  const columns: GridColDef<AuditEvent>[] = [
    { field: 'occurred_at', headerName: t('audit.column.time'), width: 148, sortable: false, valueGetter: (_, row) => formatAuditTime(row.occurred_at) },
    {
      field: 'user', headerName: t('audit.column.user'), width: 120, sortable: false,
      renderCell: (p) => p.row.user_name ?? p.row.user_id ?? <Typography component="span" variant="body2" color="text.secondary">{t('audit.anonymous')}</Typography>,
    },
    {
      field: 'action', headerName: t('audit.column.action'), width: 145, sortable: false,
      renderCell: (p) => (
        <>
          {labels.action(p.row.action)}
          {p.row.repeat_count > 1 && (
            <Chip size="small" variant="outlined" sx={{ ml: 0.75 }} label={`×${p.row.repeat_count}`} title={t('audit.repeat', { count: p.row.repeat_count })} />
          )}
        </>
      ),
    },
    {
      field: 'resource', headerName: t('audit.column.resource'), flex: 1, minWidth: 160, sortable: false,
      valueGetter: (_, row) => labels.resource(row.resource) + (row.resource_id ? ` #${row.resource_id}` : ''),
    },
    {
      field: 'outcome', headerName: t('audit.column.outcome'), width: 92, sortable: false,
      renderCell: (p) => <Chip size="small" color={outcomeColor(p.row.outcome)} label={labels.outcome(p.row.outcome)} />,
    },
    { field: 'ip', headerName: t('audit.column.ip'), width: 110, sortable: false, valueGetter: (_, row) => row.ip ?? '-' },
    { field: 'duration_ms', headerName: t('audit.column.duration'), width: 80, sortable: false, valueGetter: (_, row) => `${row.duration_ms} ms` },
  ]

  const loadError = error
    ? httpStatus(error) === 400
      ? t('audit.error.badFilter', { message: apiErrorMessage(error, '') })
      : t('audit.error.load')
    : null

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, height: '100%' }}>
      <Typography variant="h6" sx={{ mb: 1, flexShrink: 0, display: 'flex', alignItems: 'center' }}>
        {t('audit.title')}
        <InfoHint title={t('audit.intro')} />
      </Typography>
      {status && !status.enabled && <Alert severity="warning" sx={{ mb: 2, flexShrink: 0 }}>{t('audit.status.disabled')}</Alert>}
      {status && status.enabled && !status.log_reads && <Alert severity="info" sx={{ mb: 2, flexShrink: 0 }}>{t('audit.status.readsOff')}</Alert>}

      <PageToolbar
        filters={
          <>
            <TextField
              select
              size="small"
              label={t('audit.filter.range')}
              value={filters.range}
              onChange={(e) => {
                const next = e.target.value as RangePreset
                changeRange(next)
              }}
              sx={{ width: 120 }}
            >
              {RANGE_PRESETS.map((r) => <MenuItem key={r} value={r}>{t(`audit.range.${r}`)}</MenuItem>)}
            </TextField>
            <TextField size="small" label={t('audit.filter.user')} value={filters.user} onChange={(e) => change({ user: e.target.value })} sx={{ width: 150 }} />
            <TextField select size="small" label={t('audit.filter.category')} value={filters.category} onChange={(e) => change({ category: e.target.value as AuditFilterState['category'] })} sx={{ width: 120 }}>
              <MenuItem value="">{t('common.option.all')}</MenuItem>
              {AUDIT_CATEGORIES.map((c) => <MenuItem key={c} value={c}>{labels.category(c)}</MenuItem>)}
            </TextField>
            <TextField size="small" label={t('audit.filter.keyword')} value={filters.q} onChange={(e) => change({ q: e.target.value })} sx={{ width: 170 }} />
            <Badge badgeContent={moreFilterCount} color="primary">
              <Button
                variant={moreFilterCount > 0 ? 'contained' : 'outlined'}
                size="small"
                startIcon={<FilterIcon />}
                onClick={(e) => setFilterAnchor(e.currentTarget)}
              >
                {t('common.filter.more')}
              </Button>
            </Badge>
            <Popover
              open={!!filterAnchor}
              anchorEl={filterAnchor}
              onClose={() => setFilterAnchor(null)}
              anchorOrigin={{ vertical: 'bottom', horizontal: 'left' }}
            >
              <Box sx={{ p: 2, width: 320, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
                {filters.range === 'custom' && (
                  <>
                    <TextField
                      size="small" type="datetime-local" fullWidth label={t('audit.filter.from')} value={filters.from}
                      slotProps={{ inputLabel: { shrink: true } }} onChange={(e) => change({ from: e.target.value })}
                    />
                    <TextField
                      size="small" type="datetime-local" fullWidth label={t('audit.filter.to')} value={filters.to}
                      slotProps={{ inputLabel: { shrink: true } }} onChange={(e) => change({ to: e.target.value })}
                    />
                  </>
                )}
                <TextField select size="small" fullWidth label={t('audit.filter.action')} value={filters.action} onChange={(e) => change({ action: e.target.value })}>
                  <MenuItem value="">{t('common.option.all')}</MenuItem>
                  {AUDIT_ACTIONS.map((a) => <MenuItem key={a} value={a}>{labels.action(a)}</MenuItem>)}
                </TextField>
                <TextField select size="small" fullWidth label={t('audit.filter.resource')} value={filters.resource} onChange={(e) => change({ resource: e.target.value })}>
                  <MenuItem value="">{t('common.option.all')}</MenuItem>
                  {AUDIT_RESOURCES.map((r) => <MenuItem key={r} value={r}>{t(`audit.resource.${keyPart(r)}`)}</MenuItem>)}
                </TextField>
                <TextField select size="small" fullWidth label={t('audit.filter.outcome')} value={filters.outcome} onChange={(e) => change({ outcome: e.target.value as AuditFilterState['outcome'] })}>
                  <MenuItem value="">{t('common.option.all')}</MenuItem>
                  {AUDIT_OUTCOMES.map((o) => <MenuItem key={o} value={o}>{labels.outcome(o)}</MenuItem>)}
                </TextField>
                <TextField size="small" fullWidth label={t('audit.filter.ip')} value={filters.ip} onChange={(e) => change({ ip: e.target.value })} />
                {moreFilterCount > 0 && (
                  <Button
                    size="small"
                    onClick={() => change({ action: '', resource: '', outcome: '', ip: '', ...(filters.range === 'custom' ? { range: '7d', from: '', to: '' } : {}) })}
                  >
                    {t('common.filter.clearMore')}
                  </Button>
                )}
              </Box>
            </Popover>
          </>
        }
        actions={
          <>
            <Tooltip title={t('common.action.refresh')}>
              <span>
                <IconButton size="small" onClick={refresh} disabled={isFetching} aria-label={t('common.action.refresh')}>
                  <RefreshIcon fontSize="small" />
                </IconButton>
              </span>
            </Tooltip>
            <Button variant="outlined" startIcon={<DownloadIcon />} onClick={() => exportMutation.mutate()} disabled={!!problem || exportMutation.isPending}>
              {t('audit.button.export')}
            </Button>
          </>
        }
      />

      {status && (
        <Box sx={{ mb: 1.5 }}>
          <PageStats
            items={[
              { label: t('audit.status.retention'), value: t('audit.status.retentionDays', { count: status.retention_days }) },
              { label: t('audit.status.oldest'), value: formatAuditTime(status.oldest_event_at) },
              ...(status.counters.dropped_read > 0 ? [{ label: t('audit.status.dropped'), value: status.counters.dropped_read, color: 'warning.main' }] : []),
              ...(status.counters.failed_batches > 0 ? [{ label: t('audit.status.failed'), value: status.counters.failed_batches, color: 'error.main' }] : []),
            ]}
          />
        </Box>
      )}

      {problem && <Alert severity="warning" sx={{ mb: 2 }}>{t(`audit.error.${problem}`)}</Alert>}
      {!problem && loadError && (
        <Alert severity="error" sx={{ mb: 2 }} action={<Button color="inherit" size="small" onClick={() => refetch()}>{t('common.action.reload')}</Button>}>
          {loadError}
        </Alert>
      )}

      {!problem && (
        <>
          <Box sx={{ flex: 1, minHeight: 320, display: 'flex', flexDirection: 'column' }}>
            <DataTable
              rows={items}
              columns={columns}
              loading={isLoading}
              hideFooter
              disableColumnMenu
              onRowClick={(p) => setSelected(p.row)}
              localeText={{ noRowsLabel: loadError ? '' : t('audit.empty') }}
              sx={{ '& .MuiDataGrid-row': { cursor: 'pointer' } }}
            />
          </Box>
          <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'flex-end', gap: 2, mt: 1, flexShrink: 0 }}>
            <Typography variant="body2" color="text.secondary">
              {t('audit.pageInfo', { page: cursors.length + 1, count: items.length })}
            </Typography>
            <TextField
              select size="small" label={t('audit.pageSize')} value={pageSize} sx={{ width: 110 }}
              onChange={(e) => { setPageSize(Number(e.target.value)); setCursors([]) }}
            >
              {PAGE_SIZES.map((n) => <MenuItem key={n} value={n}>{n}</MenuItem>)}
            </TextField>
            <Button disabled={cursors.length === 0 || isFetching} onClick={() => setCursors((c) => c.slice(0, -1))}>{t('audit.button.prev')}</Button>
            <Button
              disabled={!data?.has_more || !data.next_cursor || isFetching}
              onClick={() => data?.next_cursor && setCursors((c) => [...c, data.next_cursor!])}
            >
              {t('audit.button.next')}
            </Button>
          </Box>
        </>
      )}

      <AuditEventDrawer event={selected} onClose={() => setSelected(null)} />
    </Box>
  )
}
