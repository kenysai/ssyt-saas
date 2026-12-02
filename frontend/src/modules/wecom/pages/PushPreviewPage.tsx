import { useMemo, useState } from 'react'
import type { Key } from 'react'
import { Alert, Button, Tag, Tooltip } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, DEFAULT_PAGE_SIZE, ListPageShell, SelectionBar, useToast } from '@/components'
import { AntDataTable } from '@/components/antd/AntDataTable'
import { FilterInput, FilterSelect } from '@/components/antd/FilterControls'
import { NoAccessPage } from '@/components/NoAccessPage'
import { useAuthStore } from '@/store/authStore'
import { Box, Text } from '@/ui'
import { RefreshIcon, SendIcon } from '@/ui/icons'
import { apiErrorMessage } from '@/utils/apiError'
import { wecomApi, type OutboundAction, type OutboundApplyResult, type OutboundItem } from '../api'

// The page sends its selection in batches so that one request does not outlast the gateway; the API itself has no
// size limit (WeCom has none either, and every employee is written by its own call).
const APPLY_BATCH = 50

const ACTION_COLORS: Record<OutboundAction, string> = { create: 'success', update: 'processing', archive: 'warning' }

const LINES = { display: 'flex', flexDirection: 'column', gap: 0.25, py: 0.25 }

// Stable empty values: `preview?.x ?? []` builds a new array each render, which would make the filtered list below
// change on every render and defeat its memo.
const NO_ITEMS: OutboundItem[] = []
const NO_PROBLEMS: string[] = []

// Pushes the local employees into the WeCom address book: a preview of every difference (create / update / archive),
// a selection a human confirms, and the per-employee outcome of the write. Nothing is written before the confirm.
export function PushPreviewPage() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canPush = useAuthStore((s) => s.hasPermission('wecom:sync-employees'))

  const [page, setPage] = useState(0)
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE)
  const [filter, setFilter] = useState<'' | OutboundAction | 'problems'>('')
  const [search, setSearch] = useState('')
  const [selected, setSelected] = useState<Key[]>([])
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [applying, setApplying] = useState(false)
  const [result, setResult] = useState<OutboundApplyResult | null>(null)

  const { data, isLoading, isFetching, refetch, error } = useQuery({
    queryKey: ['wecom', 'sync', 'outbound', 'preview'],
    queryFn: () => wecomApi.sync.previewOutbound(),
    enabled: canPush,
  })

  const preview = data?.success ? data.data : undefined
  const items = preview?.items ?? NO_ITEMS
  const departmentNames = preview?.department_names ?? {}
  const summary = preview?.summary
  const problems = preview?.problems ?? NO_PROBLEMS

  const visible = useMemo(() => {
    let list = items
    if (filter === 'problems') list = list.filter((item) => (item.problems ?? []).length > 0)
    else if (filter) list = list.filter((item) => item.action === filter)
    const q = search.trim().toLowerCase()
    if (q) {
      list = list.filter((item) =>
        [item.name, item.employee_no, item.wecom_userid].some((v) => v.toLowerCase().includes(q)))
    }
    return list
  }, [items, filter, search])

  // Only a row the server would actually write can be selected: an archive has no destination yet, and a row with a
  // problem (an unmapped department, a duplicate userid) is refused before WeCom is called.
  const canApply = (item: OutboundItem) => item.action !== 'archive' && (item.problems ?? []).length === 0

  const resetPage = () => setPage(0)

  const refresh = () => {
    setSelected([])
    void refetch()
  }

  const applySelected = async () => {
    const ids = selected.map(Number)
    if (ids.length === 0) return
    setApplying(true)
    const merged: OutboundApplyResult = { applied: 0, failed: 0, refused: 0, skipped: 0, results: [] }
    try {
      for (let i = 0; i < ids.length; i += APPLY_BATCH) {
        const res = await wecomApi.sync.applyOutbound(ids.slice(i, i + APPLY_BATCH))
        if (!res.success) throw new Error('apply failed')
        const chunk = res.data
        merged.applied += chunk.applied
        merged.failed += chunk.failed
        merged.refused += chunk.refused
        merged.skipped += chunk.skipped
        merged.results.push(...chunk.results)
        setResult({ ...merged, results: [...merged.results] })
      }
      const notWritten = merged.failed + merged.refused
      if (notWritten === 0) {
        toast.success(t('wecom.push.toast.applied', { count: merged.applied }))
      } else {
        toast.warning(t('wecom.push.toast.partial', { applied: merged.applied, failed: notWritten }))
      }
    } catch (err) {
      toast.error(apiErrorMessage(err, t('common.toast.actionFailed')))
    } finally {
      setApplying(false)
      setConfirmOpen(false)
      setSelected([])
      void queryClient.invalidateQueries({ queryKey: ['wecom', 'sync', 'outbound'] })
    }
  }

  if (!canPush) {
    return <NoAccessPage />
  }

  const departmentsOf = (item: OutboundItem) =>
    (item.wx_department_ids ?? [])
      .map((id) => {
        const name = departmentNames[String(id)]
        return name ? `${name} (#${id})` : `#${id}`
      })
      .join('、')

  const columns: ColumnsType<OutboundItem> = [
    { title: t('wecom.push.column.employeeNo'), dataIndex: 'employee_no', width: 130 },
    {
      title: t('wecom.push.column.name'),
      dataIndex: 'name',
      width: 180,
      render: (_, row) => (
        <Box sx={LINES}>
          <Text variant="body2" sx={{ fontWeight: 500 }} noWrap title={row.name}>{row.name || '—'}</Text>
          <Text variant="caption" color="text.secondary" noWrap>{row.wecom_userid || '—'}</Text>
        </Box>
      ),
    },
    {
      title: t('wecom.push.column.action'),
      dataIndex: 'action',
      width: 100,
      render: (action: OutboundAction) => (
        <Tag color={ACTION_COLORS[action]}>{t(`wecom.push.action.${action}`)}</Tag>
      ),
    },
    {
      title: t('wecom.push.column.departments'),
      key: 'departments',
      width: 200,
      render: (_, row) => {
        const text = departmentsOf(row)
        return <Text variant="body2" color="text.secondary" noWrap title={text}>{text || '—'}</Text>
      },
    },
    {
      title: t('wecom.push.column.changes'),
      key: 'changes',
      width: 340,
      render: (_, row) => {
        const changes = row.changes ?? []
        if (changes.length === 0) {
          return <Text variant="body2" color="text.secondary">{row.action === 'create' ? '—' : t('wecom.push.noChanges')}</Text>
        }
        return (
          <Box sx={LINES}>
            {changes.map((c) => (
              <Text key={c.field} variant="caption" component="div" noWrap
                title={`${t(`wecom.push.field.${c.field}`, { defaultValue: c.field })}: ${c.from || '—'} → ${c.to}`}>
                <Box component="span" sx={{ fontWeight: 600 }}>{t(`wecom.push.field.${c.field}`, { defaultValue: c.field })}: </Box>
                <Box component="span" sx={{ color: 'text.secondary' }}>{c.from || '—'}</Box>
                <Box component="span" sx={{ mx: 0.5, color: 'warning.main', fontWeight: 600 }}>→</Box>
                <Box component="span" sx={{ color: 'primary.main', fontWeight: 500 }}>{c.to}</Box>
              </Text>
            ))}
          </Box>
        )
      },
    },
    {
      title: t('wecom.push.column.problems'),
      key: 'problems',
      width: 280,
      render: (_, row) => {
        const list = row.problems ?? []
        if (list.length === 0) return <Text variant="body2" color="text.secondary">—</Text>
        return (
          <Box sx={LINES}>
            {list.map((p) => (
              <Text key={p} variant="caption" component="div" color="warning.main">{p}</Text>
            ))}
          </Box>
        )
      },
    },
  ]

  const stats = summary
    ? ([
        ['localEmployees', summary.local_employees],
        ['wecomMembers', summary.wecom_members],
        ['create', summary.create],
        ['update', summary.update],
        ['archive', summary.archive],
        ['unchanged', summary.unchanged],
        ['wecomOnly', summary.wecom_only],
        ['withProblems', summary.with_problems],
      ] as const)
    : []

  const actions = (
    <Tooltip title={t('common.action.refresh')}>
      <Button
        type="text"
        size="small"
        aria-label={t('common.action.refresh')}
        icon={<RefreshIcon aria-hidden />}
        loading={isFetching}
        onClick={refresh}
      />
    </Tooltip>
  )

  const filters = (
    <>
      <FilterInput
        label={t('wecom.push.search')}
        value={search}
        allowClear
        onChange={(event) => { setSearch(event.target.value); resetPage() }}
        style={{ width: 220 }}
      />
      <FilterSelect
        label={t('wecom.push.column.action')}
        value={filter}
        onChange={(value: '' | OutboundAction | 'problems') => { setFilter(value); resetPage() }}
        options={[
          { value: '', label: t('common.option.all') },
          { value: 'create', label: t('wecom.push.action.create') },
          { value: 'update', label: t('wecom.push.action.update') },
          { value: 'archive', label: t('wecom.push.action.archive') },
          { value: 'problems', label: t('wecom.push.filter.problems') },
        ]}
        style={{ width: 150 }}
      />
    </>
  )

  const selectionBar = (
    <SelectionBar count={selected.length} onClear={() => setSelected([])}>
      <Button
        type="primary"
        size="small"
        icon={<SendIcon aria-hidden />}
        disabled={applying}
        onClick={() => setConfirmOpen(true)}
      >
        {t('wecom.push.apply')}
      </Button>
    </SelectionBar>
  )

  return (
    <ListPageShell filters={filters} actions={actions} selectionBar={selectionBar}>
      <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%', gap: 1, minHeight: 0 }}>
        {stats.length > 0 && (
          <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 2, flexShrink: 0 }}>
            {stats.map(([key, value]) => (
              <Box key={key} sx={{ display: 'flex', alignItems: 'baseline', gap: 0.5 }}>
                <Text variant="caption" color="text.secondary">{t(`wecom.push.summary.${key}`)}</Text>
                <Text variant="subtitle2">{value}</Text>
              </Box>
            ))}
          </Box>
        )}

        {error != null && (
          <Alert
            type="error"
            showIcon
            style={{ flexShrink: 0 }}
            title={apiErrorMessage(error, t('wecom.push.loadFailed'))}
          />
        )}

        {problems.length > 0 && (
          <Alert type="warning" showIcon style={{ flexShrink: 0 }} title={problems.join('；')} />
        )}

        {result && (
          <Alert
            type={result.failed + result.refused > 0 ? 'warning' : 'success'}
            showIcon
            style={{ flexShrink: 0 }}
            title={t('wecom.push.result.summary', {
              applied: result.applied,
              failed: result.failed,
              refused: result.refused,
              skipped: result.skipped,
            })}
            description={
              result.results.filter((r) => r.status !== 'applied').length === 0
                ? undefined
                : (
                  <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.25, maxHeight: 120, overflowY: 'auto' }}>
                    {result.results.filter((r) => r.status !== 'applied').map((r) => (
                      <Text key={r.employee_id} variant="caption" component="div">
                        {`${r.employee_no || r.employee_id}（${t(`wecom.push.result.${r.status}`)}）：${r.message}`}
                      </Text>
                    ))}
                  </Box>
                )
            }
          />
        )}

        <Box sx={{ flex: 1, minHeight: 0 }}>
          <AntDataTable
            rows={items.length === 0 ? [] : visible.slice(page * pageSize, page * pageSize + pageSize)}
            columns={columns}
            rowKey="employee_id"
            total={visible.length}
            page={page}
            pageSize={pageSize}
            onPageChange={(nextPage, nextSize) => { setPage(nextPage); setPageSize(nextSize) }}
            selectedKeys={selected}
            onSelectionChange={setSelected}
            isRowSelectable={canApply}
            loading={isLoading}
            wrapCells
            emptyText={isLoading ? undefined : t('wecom.push.empty')}
          />
        </Box>
      </Box>

      <ConfirmDialog
        open={confirmOpen}
        title={t('wecom.push.confirm.title')}
        message={t('wecom.push.confirm.message', { count: selected.length })}
        confirmText={t('wecom.push.apply')}
        loading={applying}
        onConfirm={() => void applySelected()}
        onCancel={() => setConfirmOpen(false)}
      />
    </ListPageShell>
  )
}
