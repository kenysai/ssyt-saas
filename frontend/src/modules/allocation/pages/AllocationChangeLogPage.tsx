import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Badge, Button, Input, Popover, Switch, Tag, Tooltip } from 'antd'
import { FilterOutlined as FilterIcon, PlusOutlined as AddIcon, ReloadOutlined as RefreshIcon, FileTextOutlined as RemarkIcon } from '@ant-design/icons'
import type { ColumnDef, SortModel } from '@/components/table/types'
import { DataTable, ListPageShell, DEFAULT_PAGE_SIZE } from '@/components'
import { FilterInput, FilterSelect } from '@/components/antd/FilterControls'
import { Box, Field, Text } from '@/ui'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { useAuthStore } from '@/store/authStore'
import { formatDateTime } from '@/utils/date'
import { allocationApi, CHANGE_ACTIONS, type AssignmentChangeLog, type ChangeAction } from '../api'
import { ChangeRemarkDialog, type RemarkPreset } from '../components/ChangeRemarkDialog'
import { ChangeSummary } from '../components/ChangeSummary'

// Who changed whose assignment, when and to what: every join, leave, transfer, withdrawal, share change, edit and adjustment,
// plus remarks people add by hand. It is read-only history; a mistake is corrected by a new change, never by editing a row.
export function AllocationChangeLogPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const canRemark = useAuthStore((s) => s.hasPermission('allocation:edit'))

  const [project, setProject] = useState('')
  const [employee, setEmployee] = useState('')
  const [operator, setOperator] = useState('')
  const [actions, setActions] = useState<ChangeAction[]>([])
  const [startDate, setStartDate] = useState('')
  const [endDate, setEndDate] = useState('')
  const [onlyRemark, setOnlyRemark] = useState(false)
  const [sortModel, setSortModel] = useState<SortModel>([{ field: 'occurred_at', sort: 'desc' }])
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: DEFAULT_PAGE_SIZE })
  const [remarkFor, setRemarkFor] = useState<RemarkPreset | null>(null)
  const [remarkOpen, setRemarkOpen] = useState(false)
  const [filtersOpen, setFiltersOpen] = useState(false)
  const moreFilterCount = [startDate, endDate, operator.trim(), onlyRemark].filter(Boolean).length

  const debouncedProject = useDebouncedValue(project.trim())
  const debouncedEmployee = useDebouncedValue(employee.trim())
  const debouncedOperator = useDebouncedValue(operator.trim())
  // the server answers 400 for a reversed range, so do not ask
  const rangeInvalid = !!startDate && !!endDate && startDate > endDate
  const order = sortModel[0]?.sort ?? 'desc'

  const filter = {
    project: debouncedProject,
    employee: debouncedEmployee,
    operator: debouncedOperator,
    action: actions,
    start_date: startDate,
    end_date: endDate,
    has_remark: onlyRemark,
    order,
  }
  const { data, isFetching, isError, refetch } = useQuery({
    queryKey: ['allocations', 'changes', filter, paginationModel],
    queryFn: () => allocationApi.listChanges({ ...filter, page: paginationModel.page + 1, page_size: paginationModel.pageSize }),
    placeholderData: keepPreviousData,
    enabled: !rangeInvalid,
  })
  const page = data?.success ? data.data : undefined
  const rows = isError || rangeInvalid ? [] : (page?.items ?? [])
  const total = isError || rangeInvalid ? 0 : (page?.total ?? 0)

  const resetPage = () => setPaginationModel((m) => ({ ...m, page: 0 }))
  const openRemark = (preset: RemarkPreset | null) => {
    setRemarkFor(preset)
    setRemarkOpen(true)
  }

  const columns = useMemo<ColumnDef<AssignmentChangeLog>[]>(() => {
    const cols: ColumnDef<AssignmentChangeLog>[] = [
      {
        field: 'occurred_at',
        headerName: t('allocation.column.time'),
        width: 148,
        renderCell: ({ row }) => (
          <Box>
            <Text variant="body2">{formatDateTime(row.occurred_at)}</Text>
            {row.source === 'backfill' && (
              <Tooltip title={t('allocation.label.historicalHint')}>
                <Tag style={{ marginTop: 2 }}>{t('allocation.label.historical')}</Tag>
              </Tooltip>
            )}
          </Box>
        ),
      },
      {
        field: 'employee_name',
        headerName: t('allocation.column.employee'),
        width: 135,
        sortable: false,
        renderCell: ({ row }) => (
          <Box>
            <Text variant="body2">{row.employee_name}</Text>
            {row.employee_no && <Text variant="caption" color="text.secondary">{row.employee_no}</Text>}
          </Box>
        ),
      },
      {
        field: 'project_name',
        headerName: t('allocation.column.project'),
        flex: 1,
        minWidth: 150,
        sortable: false,
        valueGetter: (_, row) =>
          row.action === 'transfer' && row.to_project_name ? `${row.project_name ?? ''} → ${row.to_project_name}` : (row.project_name ?? '-'),
      },
      {
        field: 'change',
        headerName: t('allocation.column.change'),
        flex: 2,
        minWidth: 280,
        sortable: false,
        renderCell: ({ row }) => (
          <Box>
            <Tag style={{ marginRight: 4 }}>{t(`allocation.label.changeAction.${row.action}`, { defaultValue: row.action })}</Tag>
            <ChangeSummary row={row} />
          </Box>
        ),
      },
      { field: 'remark', headerName: t('allocation.column.remark'), flex: 1, minWidth: 140, sortable: false, valueGetter: (_, row) => row.remark ?? '' },
      {
        field: 'operator_name',
        headerName: t('allocation.column.operator'),
        width: 110,
        sortable: false,
        renderCell: ({ row }) =>
          row.operator_name ? row.operator_name : <Text variant="body2" color="text.secondary">{t('allocation.label.unknownOperator')}</Text>,
      },
    ]
    if (canRemark) {
      cols.push({
        field: 'actions',
        headerName: t('common.label.actions'),
        width: 56,
        sortable: false,
        renderCell: ({ row }) => (
          <Tooltip title={t('allocation.action.addRemark')}>
            <Button
              type="text"
              size="small"
              aria-label={t('allocation.action.addRemark')}
              icon={<RemarkIcon />}
              onClick={() =>
                openRemark({
                  employee: { id: row.employee_id, name: row.employee_name, employee_no: row.employee_no },
                  project: row.project_id && row.project_name ? { id: row.project_id, name: row.project_name } : null,
                  assignmentId: row.assignment_id,
                })
              }
            />
          </Tooltip>
        ),
      })
    }
    return cols
  }, [t, canRemark])

  return (
    <ListPageShell
      actions={
        <>
          <Tooltip title={t('common.action.refresh')}>
            <Button
              type="text"
              size="small"
              icon={<RefreshIcon />}
              onClick={() => queryClient.invalidateQueries({ queryKey: ['allocations', 'changes'] })}
              aria-label={t('common.action.refresh')}
            />
          </Tooltip>
          {canRemark && (
            <Button type="primary" icon={<AddIcon aria-hidden />} onClick={() => openRemark(null)}>
              {t('allocation.action.addRemark')}
            </Button>
          )}
        </>
      }
      filters={
        <>
          {/* Each name sits inside its own control, so the strip needs no line above it; the Field stays for its width. */}
          <Field sx={{ width: 150 }}>
            <FilterInput
              label={t('allocation.filter.project')}
              value={project}
              onChange={(e) => { setProject(e.target.value); resetPage() }}
            />
          </Field>
          <Field sx={{ width: 150 }}>
            <FilterInput
              label={t('allocation.filter.employee')}
              value={employee}
              onChange={(e) => { setEmployee(e.target.value); resetPage() }}
            />
          </Field>
          <Field sx={{ width: 140 }}>
            <FilterSelect
              label={t('allocation.filter.action')}
              mode="multiple"
              value={actions}
              onChange={(value: ChangeAction[]) => { setActions(value); resetPage() }}
              options={CHANGE_ACTIONS.map((a) => ({ value: a, label: t(`allocation.label.changeAction.${a}`) }))}
            />
          </Field>
          <Badge count={moreFilterCount} size="small">
            <Popover
              open={filtersOpen}
              onOpenChange={setFiltersOpen}
              trigger="click"
              placement="bottomLeft"
              content={
                <Box sx={{ width: 320, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
                  <Box sx={{ display: 'flex', gap: 1 }}>
                    <Box sx={{ flex: 1 }}>
                      <Field label={t('allocation.filter.startDate')} error={rangeInvalid}>
                        <Input type="date" value={startDate} onChange={(e) => { setStartDate(e.target.value); resetPage() }} />
                      </Field>
                    </Box>
                    <Box sx={{ flex: 1 }}>
                      <Field
                        label={t('allocation.filter.endDate')}
                        error={rangeInvalid}
                        helperText={rangeInvalid ? t('allocation.filter.rangeInvalid') : undefined}
                      >
                        <Input type="date" value={endDate} onChange={(e) => { setEndDate(e.target.value); resetPage() }} />
                      </Field>
                    </Box>
                  </Box>
                  <Field label={t('allocation.filter.operator')}>
                    <Input value={operator} onChange={(e) => { setOperator(e.target.value); resetPage() }} />
                  </Field>
                  <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                    <Switch size="small" aria-label={t('allocation.filter.onlyRemark')} checked={onlyRemark}
                      onChange={(checked) => { setOnlyRemark(checked); resetPage() }} />
                    <Text>{t('allocation.filter.onlyRemark')}</Text>
                  </Box>
                  {moreFilterCount > 0 && (
                    <Button
                      size="small"
                      onClick={() => { setStartDate(''); setEndDate(''); setOperator(''); setOnlyRemark(false); resetPage() }}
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
                aria-expanded={filtersOpen}
              >
                {t('common.filter.more')}
              </Button>
            </Popover>
          </Badge>
        </>
      }
    >
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column' }}>
        {isError && (
          <Alert
            type="error"
            style={{ marginBottom: 16, flexShrink: 0 }}
            action={<Button size="small" onClick={() => refetch()}>{t('allocation.action.retry')}</Button>}
            title={t('allocation.message.loadChangesFailed')}
          />
        )}
        <Box sx={{ flex: 1, minHeight: 280 }}>
          <DataTable
            rows={rows}
            columns={columns}
            rowCount={total}
            loading={isFetching}
            paginationMode="server"
            paginationModel={paginationModel}
            onPaginationModelChange={setPaginationModel}
            sortingMode="server"
            sortModel={sortModel}
            onSortModelChange={(m) => { setSortModel(m); resetPage() }}
            wrapCells
            slots={{
              noRowsOverlay: () => (
                <Box sx={{ height: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                  <Text color="text.secondary">{isError ? '' : t('allocation.status.noChanges')}</Text>
                </Box>
              ),
            }}
          />
        </Box>
      </Box>
      <ChangeRemarkDialog open={remarkOpen} preset={remarkFor ?? undefined} onClose={() => setRemarkOpen(false)} />
    </ListPageShell>
  )
}
