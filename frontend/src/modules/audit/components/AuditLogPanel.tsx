import { useState } from 'react'
import { Alert, Badge, Button, Input, Popover, Select, Tag, Tooltip } from 'antd'
import { DownloadOutlined as DownloadIcon, FilterOutlined as FilterIcon, ReloadOutlined as RefreshIcon } from '@ant-design/icons'
import type { ColumnDef } from '@/components/table/types'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import dayjs from 'dayjs'
import { useTranslation } from 'react-i18next'
import { DataTable, InfoHint, PageStats, useToast, DEFAULT_PAGE_SIZE, PAGE_SIZE_OPTIONS } from '@/components'
import { FilterBar } from '@/components/antd/FilterBar'
import { FilterInput, FilterSelect } from '@/components/antd/FilterControls'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { httpStatus } from '@/utils/httpStatus'
import { apiErrorMessage } from '@/utils/apiError'
import { Box, Field, Text } from '@/ui'
import { AUDIT_CATEGORIES, AUDIT_OUTCOMES, auditApi, type AuditEvent } from '../api'
import { useAuditLabels } from '../labels'
import {
  AUDIT_ACTIONS, AUDIT_RESOURCES, EMPTY_FILTERS, RANGE_PRESETS, buildFilter, formatAuditTime, keyPart, outcomeColor, toLocalInput,
  type AuditFilterState, type RangePreset,
} from '../utils'
import { AuditEventDrawer } from './AuditEventDrawer'

const PAGE_SIZES = PAGE_SIZE_OPTIONS
const EXPORT_MAX_ROWS = 50000 // the server cuts a CSV here and says so in a header
// The lines above the table keep their height whatever the list does inside it.
const ALERT_SPACING = { marginBottom: 16, flexShrink: 0 } as const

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
  const [moreOpen, setMoreOpen] = useState(false)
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

  const columns: ColumnDef<AuditEvent>[] = [
    { field: 'occurred_at', headerName: t('audit.column.time'), width: 148, sortable: false, valueGetter: (_, row) => formatAuditTime(row.occurred_at) },
    {
      field: 'user', headerName: t('audit.column.user'), width: 120, sortable: false,
      renderCell: (p) => p.row.user_name ?? p.row.user_id ?? <Text component="span" variant="body2" color="text.secondary">{t('audit.anonymous')}</Text>,
    },
    {
      field: 'action', headerName: t('audit.column.action'), width: 145, sortable: false,
      renderCell: (p) => (
        <>
          {labels.action(p.row.action)}
          {p.row.repeat_count > 1 && (
            <Tag
              variant="outlined"
              style={{ marginInlineStart: 6 }}
              title={t('audit.repeat', { count: p.row.repeat_count })}
            >
              {`×${p.row.repeat_count}`}
            </Tag>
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
      renderCell: (p) => <Tag color={outcomeColor(p.row.outcome)}>{labels.outcome(p.row.outcome)}</Tag>,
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
      <Text variant="h6" sx={{ mb: 1, flexShrink: 0, display: 'flex', alignItems: 'center' }}>
        {t('audit.title')}
        <InfoHint title={t('audit.intro')} />
      </Text>
      {status && !status.enabled && <Alert type="warning" showIcon style={ALERT_SPACING} title={t('audit.status.disabled')} />}
      {status && status.enabled && !status.log_reads && <Alert type="info" showIcon style={ALERT_SPACING} title={t('audit.status.readsOff')} />}

      <FilterBar
        filters={
          <>
            {/* Each name sits inside its own control, so the strip needs no line above it; the Field keeps its width. */}
            <Field sx={{ width: 120 }}>
              <FilterSelect
                label={t('audit.filter.range')}
                value={filters.range}
                onChange={(next: RangePreset) => changeRange(next)}
                options={RANGE_PRESETS.map((r) => ({ value: r, label: t(`audit.range.${r}`) }))}
              />
            </Field>
            <Field sx={{ width: 150 }}>
              <FilterInput
                label={t('audit.filter.user')}
                value={filters.user}
                onChange={(e) => change({ user: e.target.value })}
              />
            </Field>
            <Field sx={{ width: 120 }}>
              <FilterSelect
                label={t('audit.filter.category')}
                value={filters.category}
                onChange={(next: AuditFilterState['category']) => change({ category: next })}
                options={[
                  { value: '', label: t('common.option.all') },
                  ...AUDIT_CATEGORIES.map((c) => ({ value: c, label: labels.category(c) })),
                ]}
              />
            </Field>
            <Field sx={{ width: 170 }}>
              <FilterInput
                label={t('audit.filter.keyword')}
                value={filters.q}
                onChange={(e) => change({ q: e.target.value })}
              />
            </Field>
            <Badge count={moreFilterCount} color="blue" size="small">
              <Popover
                open={moreOpen}
                onOpenChange={setMoreOpen}
                trigger="click"
                placement="bottomLeft"
                content={
                  <Box sx={{ width: 320, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
                    {filters.range === 'custom' && (
                      <>
                        <Field label={t('audit.filter.from')}>
                          <Input type="datetime-local" value={filters.from} onChange={(e) => change({ from: e.target.value })} />
                        </Field>
                        <Field label={t('audit.filter.to')}>
                          <Input type="datetime-local" value={filters.to} onChange={(e) => change({ to: e.target.value })} />
                        </Field>
                      </>
                    )}
                    <Field label={t('audit.filter.action')}>
                      <Select
                        value={filters.action}
                        onChange={(next: string) => change({ action: next })}
                        options={[
                          { value: '', label: t('common.option.all') },
                          ...AUDIT_ACTIONS.map((a) => ({ value: a, label: labels.action(a) })),
                        ]}
                      />
                    </Field>
                    <Field label={t('audit.filter.resource')}>
                      <Select
                        value={filters.resource}
                        onChange={(next: string) => change({ resource: next })}
                        options={[
                          { value: '', label: t('common.option.all') },
                          ...AUDIT_RESOURCES.map((r) => ({ value: r, label: t(`audit.resource.${keyPart(r)}`) })),
                        ]}
                      />
                    </Field>
                    <Field label={t('audit.filter.outcome')}>
                      <Select
                        value={filters.outcome}
                        onChange={(next: AuditFilterState['outcome']) => change({ outcome: next })}
                        options={[
                          { value: '', label: t('common.option.all') },
                          ...AUDIT_OUTCOMES.map((o) => ({ value: o, label: labels.outcome(o) })),
                        ]}
                      />
                    </Field>
                    <Field label={t('audit.filter.ip')}>
                      <Input value={filters.ip} onChange={(e) => change({ ip: e.target.value })} />
                    </Field>
                    {moreFilterCount > 0 && (
                      <Button
                        size="small"
                        onClick={() => change({ action: '', resource: '', outcome: '', ip: '', ...(filters.range === 'custom' ? { range: '7d', from: '', to: '' } : {}) })}
                      >
                        {t('common.filter.clearMore')}
                      </Button>
                    )}
                  </Box>
                }
              >
                <Button
                  type={moreFilterCount > 0 ? 'primary' : 'default'}
                  size="small"
                  icon={<FilterIcon aria-hidden />}
                  aria-expanded={moreOpen}
                >
                  {t('common.filter.more')}
                </Button>
              </Popover>
            </Badge>
          </>
        }
        actions={
          <>
            <Tooltip title={t('common.action.refresh')}>
              {/* a disabled button swallows the pointer, so the tooltip hangs on the box around it */}
              <span>
                <Button
                  type="text"
                  size="small"
                  onClick={refresh}
                  disabled={isFetching}
                  aria-label={t('common.action.refresh')}
                  icon={<RefreshIcon />}
                />
              </span>
            </Tooltip>
            <Button icon={<DownloadIcon aria-hidden />} onClick={() => exportMutation.mutate()} disabled={!!problem || exportMutation.isPending}>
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
              ...(status.counters.dropped_read > 0 ? [{ label: t('audit.status.dropped'), value: status.counters.dropped_read, color: 'warning' as const }] : []),
              ...(status.counters.failed_batches > 0 ? [{ label: t('audit.status.failed'), value: status.counters.failed_batches, color: 'error' as const }] : []),
            ]}
          />
        </Box>
      )}

      {problem && <Alert type="warning" showIcon style={{ marginBottom: 16 }} title={t(`audit.error.${problem}`)} />}
      {!problem && loadError && (
        <Alert
          type="error"
          showIcon
          style={{ marginBottom: 16 }}
          title={loadError}
          action={<Button size="small" onClick={() => refetch()}>{t('common.action.reload')}</Button>}
        />
      )}

      {!problem && (
        <>
          <Box sx={{ flex: 1, minHeight: 320, display: 'flex', flexDirection: 'column' }}>
            <DataTable
              rows={items}
              columns={columns}
              loading={isLoading}
              hideFooter
              onRowClick={(p) => setSelected(p.row)}
              localeText={{ noRowsLabel: loadError ? '' : t('audit.empty') }}
            />
          </Box>
          <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'flex-end', gap: 2, mt: 1, flexShrink: 0 }}>
            <Text variant="body2" color="text.secondary">
              {t('audit.pageInfo', { page: cursors.length + 1, count: items.length })}
            </Text>
            <Field label={t('audit.pageSize')} sx={{ width: 110 }}>
              <Select
                value={pageSize}
                onChange={(next: number) => { setPageSize(next); setCursors([]) }}
                options={PAGE_SIZES.map((n) => ({ value: n, label: n }))}
              />
            </Field>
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
