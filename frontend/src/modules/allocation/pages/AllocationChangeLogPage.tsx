import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Alert, Box, Button, Checkbox, Chip, FormControl, FormControlLabel, IconButton, InputLabel, ListItemText, MenuItem, Select, Switch, TextField, Tooltip, Typography,
} from '@mui/material'
import { Add as AddIcon, Refresh as RefreshIcon, StickyNote2 as RemarkIcon } from '@mui/icons-material'
import type { GridColDef, GridSortModel } from '@mui/x-data-grid'
import { DataTable, ListPageShell } from '@/components'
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
  const [sortModel, setSortModel] = useState<GridSortModel>([{ field: 'occurred_at', sort: 'desc' }])
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: 20 })
  const [remarkFor, setRemarkFor] = useState<RemarkPreset | null>(null)
  const [remarkOpen, setRemarkOpen] = useState(false)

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

  const columns = useMemo<GridColDef<AssignmentChangeLog>[]>(() => {
    const cols: GridColDef<AssignmentChangeLog>[] = [
      {
        field: 'occurred_at',
        headerName: t('allocation.column.time'),
        width: 150,
        renderCell: ({ row }) => (
          <Box>
            <Typography variant="body2">{formatDateTime(row.occurred_at)}</Typography>
            {row.source === 'backfill' && (
              <Tooltip title={t('allocation.label.historicalHint')}>
                <Chip size="small" variant="outlined" label={t('allocation.label.historical')} sx={{ mt: 0.25 }} />
              </Tooltip>
            )}
          </Box>
        ),
      },
      {
        field: 'employee_name',
        headerName: t('allocation.column.employee'),
        width: 120,
        sortable: false,
        renderCell: ({ row }) => (
          <Box>
            <Typography variant="body2">{row.employee_name}</Typography>
            {row.employee_no && <Typography variant="caption" color="text.secondary">{row.employee_no}</Typography>}
          </Box>
        ),
      },
      {
        field: 'project_name',
        headerName: t('allocation.column.project'),
        width: 170,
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
            <Chip size="small" label={t(`allocation.label.changeAction.${row.action}`, { defaultValue: row.action })} sx={{ mr: 1 }} />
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
          row.operator_name ? row.operator_name : <Typography variant="body2" color="text.secondary">{t('allocation.label.unknownOperator')}</Typography>,
      },
    ]
    if (canRemark) {
      cols.push({
        field: 'actions',
        headerName: '',
        width: 56,
        sortable: false,
        renderCell: ({ row }) => (
          <Tooltip title={t('allocation.action.addRemark')}>
            <IconButton
              size="small"
              onClick={() =>
                openRemark({
                  employee: { id: row.employee_id, name: row.employee_name, employee_no: row.employee_no },
                  project: row.project_id && row.project_name ? { id: row.project_id, name: row.project_name } : null,
                  assignmentId: row.assignment_id,
                })
              }
            >
              <RemarkIcon fontSize="small" />
            </IconButton>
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
          <Button startIcon={<RefreshIcon />} onClick={() => queryClient.invalidateQueries({ queryKey: ['allocations', 'changes'] })}>
            {t('common.action.refresh')}
          </Button>
          {canRemark && (
            <Button variant="contained" startIcon={<AddIcon />} onClick={() => openRemark(null)}>
              {t('allocation.action.addRemark')}
            </Button>
          )}
        </>
      }
      filters={
        <>
          <TextField size="small" label={t('allocation.filter.project')} value={project} onChange={(e) => { setProject(e.target.value); resetPage() }} />
          <TextField size="small" label={t('allocation.filter.employee')} value={employee} onChange={(e) => { setEmployee(e.target.value); resetPage() }} />
          <FormControl size="small" sx={{ minWidth: 160 }}>
            <InputLabel id="change-action-label">{t('allocation.filter.action')}</InputLabel>
            <Select
              labelId="change-action-label"
              multiple
              value={actions}
              label={t('allocation.filter.action')}
              onChange={(e) => { setActions(e.target.value as ChangeAction[]); resetPage() }}
              renderValue={(selected) => selected.map((a) => t(`allocation.label.changeAction.${a}`)).join(', ')}
            >
              {CHANGE_ACTIONS.map((a) => (
                <MenuItem key={a} value={a}>
                  <Checkbox size="small" checked={actions.includes(a)} />
                  <ListItemText primary={t(`allocation.label.changeAction.${a}`)} />
                </MenuItem>
              ))}
            </Select>
          </FormControl>
          <TextField
            size="small" type="date" label={t('allocation.filter.startDate')} value={startDate}
            onChange={(e) => { setStartDate(e.target.value); resetPage() }}
            error={rangeInvalid} slotProps={{ inputLabel: { shrink: true } }}
          />
          <TextField
            size="small" type="date" label={t('allocation.filter.endDate')} value={endDate}
            onChange={(e) => { setEndDate(e.target.value); resetPage() }}
            error={rangeInvalid} helperText={rangeInvalid ? t('allocation.filter.rangeInvalid') : undefined}
            slotProps={{ inputLabel: { shrink: true } }}
          />
          <TextField size="small" label={t('allocation.filter.operator')} value={operator} onChange={(e) => { setOperator(e.target.value); resetPage() }} />
          <FormControlLabel
            control={<Switch size="small" checked={onlyRemark} onChange={(e) => { setOnlyRemark(e.target.checked); resetPage() }} />}
            label={t('allocation.filter.onlyRemark')}
          />
        </>
      }
    >
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column' }}>
        {isError && (
          <Alert
            severity="error"
            sx={{ mb: 2, flexShrink: 0 }}
            action={<Button color="inherit" size="small" onClick={() => refetch()}>{t('allocation.action.retry')}</Button>}
          >
            {t('allocation.message.loadChangesFailed')}
          </Alert>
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
            getRowHeight={() => 'auto'}
            slots={{
              noRowsOverlay: () => (
                <Box sx={{ height: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                  <Typography color="text.secondary">{isError ? '' : t('allocation.status.noChanges')}</Typography>
                </Box>
              ),
            }}
            sx={{ '& .MuiDataGrid-cell': { py: 1, whiteSpace: 'normal', overflowWrap: 'anywhere', lineHeight: 1.5 } }}
          />
        </Box>
      </Box>
      <ChangeRemarkDialog open={remarkOpen} preset={remarkFor ?? undefined} onClose={() => setRemarkOpen(false)} />
    </ListPageShell>
  )
}
