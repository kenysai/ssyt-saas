import { useState, useCallback, useMemo } from 'react'
import {
  Box, TextField, Select, MenuItem, FormControl, InputLabel,
  Button, Dialog, DialogTitle, DialogContent, DialogActions, Grid,
  Typography, Chip, IconButton, Stack, Menu, ListItemIcon, ListItemText,
  Autocomplete, RadioGroup, FormControlLabel, Radio, Tooltip,
} from '@mui/material'
import {
  Add as AddIcon,
  Edit as EditIcon,
  Delete as DeleteIcon,
  PersonAdd as AssignIcon,
  PersonRemove as UnassignIcon,
  Build as RepairIcon,
  CheckCircle as RepairEndIcon,
  ExitToApp as OutboundIcon,
  Refresh as RefreshIcon,
  MoreVert as MoreVertIcon,
  Upload as UploadIcon,
  Download as DownloadIcon,
} from '@mui/icons-material'
import { GridColDef, type GridRowSelectionModel, type GridSortModel } from '@mui/x-data-grid'
import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast, ConfirmDialog, DataTable, ListPageShell, DetailDrawer, DetailSection, SelectionBar, ImportDialog, DEFAULT_PAGE_SIZE, HEAVY_PAGE_SIZE_OPTIONS } from '@/components'
import {
  assetApi, Asset, AssetType, AssetStatus, LifecycleEvent,
  EVENT_TYPE_LABELS,
  AssignType, OutboundReason,
  type ImportAssetRow, type ImportAssetResult, type ImportAssetResultRow,
} from '../api'
import { employeeApi, type EmployeeOption } from '@/modules/employee/api'
import { workplaceApi, type Workplace } from '@/modules/workplace/api'
import { useAuthStore } from '@/store/authStore'
import { apiErrorMessage } from '@/utils/apiError'
import { parseTableFile, cleanText, exportToExcel, type SampleColumn } from '@/utils/importFile'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { sortParams } from '@/utils/tableSort'

const STATUS_COLORS: Record<AssetStatus, 'default' | 'success' | 'warning' | 'error' | 'info'> = {
  in_stock: 'success',
  assigned: 'info',
  under_repair: 'warning',
  pending_retire: 'error',
  retired: 'default',
}

const ASSET_TYPES: AssetType[] = ['laptop', 'desktop', 'monitor', 'phone', 'tablet', 'peripheral', 'server', 'other']
const ASSET_STATUSES: AssetStatus[] = ['in_stock', 'assigned', 'under_repair', 'pending_retire', 'retired']
const OUTBOUND_REASONS: OutboundReason[] = ['retired', 'sold', 'donated', 'lost', 'transferred', 'other']

const ASSET_SAMPLE_COLUMNS: SampleColumn[] = [
  { key: 'asset_no', zh: '资产编号', en: 'Asset No' },
  { key: 'name', zh: '设备名称', en: 'Device Name' },
  { key: 'serial_number', zh: '序列号', en: 'Serial Number' },
  { key: 'asset_type', zh: '设备类型', en: 'Asset Type' },
  { key: 'category_name', zh: '用途分类', en: 'Category' },
  { key: 'brand', zh: '品牌', en: 'Brand' },
  { key: 'model', zh: '型号', en: 'Model' },
  { key: 'purchase_date', zh: '购入日期', en: 'Purchase Date' },
  { key: 'purchase_price', zh: '购入价格', en: 'Purchase Price' },
  { key: 'warranty_expiry', zh: '保修到期', en: 'Warranty Expiry' },
  { key: 'unit', zh: '计量单位', en: 'Unit' },
  { key: 'department_name', zh: '所属部门', en: 'Department' },
  { key: 'manager_employee_no', zh: '管理人工号', en: 'Manager Emp No' },
  { key: 'purchase_channel', zh: '采购渠道', en: 'Purchase Channel' },
  { key: 'workplace_name', zh: '职场', en: 'Workplace' },
  { key: 'notes', zh: '备注', en: 'Notes' },
]

function ActionDialog({
  open, title, onClose, onConfirm, loading, children,
}: {
  open: boolean; title: string; onClose: () => void; onConfirm: (note: string) => void; loading: boolean; children?: React.ReactNode
}) {
  const [note, setNote] = useState('')
  const { t } = useTranslation()
  const handleConfirm = () => { onConfirm(note); setNote('') }
  const handleClose = () => { setNote(''); onClose() }
  return (
    <Dialog open={open} onClose={handleClose} maxWidth="sm" fullWidth>
      <DialogTitle>{title}</DialogTitle>
      <DialogContent>
        {children}
        <TextField fullWidth label={t('common.placeholder.fill')} multiline rows={2} value={note}
          onChange={e => setNote(e.target.value)} sx={{ mt: 2 }} />
      </DialogContent>
      <DialogActions>
        <Button onClick={handleClose}>{t('common.action.cancel')}</Button>
        <Button variant="contained" onClick={handleConfirm} disabled={loading}>{t('common.action.confirm')}</Button>
      </DialogActions>
    </Dialog>
  )
}

function FormSection({ title }: { title: string }) {
  return (
    <Grid size={12}>
      <Typography variant="subtitle2" color="text.secondary">{title}</Typography>
    </Grid>
  )
}

export function AssetListPage() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  const hasPermission = useAuthStore(s => s.hasPermission)
  const canCreate = hasPermission('asset:create')
  const canEdit = hasPermission('asset:edit')
  const canDelete = hasPermission('asset:delete')

  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: DEFAULT_PAGE_SIZE })
  const [sortModel, setSortModel] = useState<GridSortModel>([])
  const [keyword, setKeyword] = useState('')
  const debouncedKeyword = useDebouncedValue(keyword)
  const [assetTypeFilter, setAssetTypeFilter] = useState('')
  const [statusFilter, setStatusFilter] = useState('')

  const [editOpen, setEditOpen] = useState(false)
  const [editingAsset, setEditingAsset] = useState<Asset | null>(null)
  const [deleteConfirm, setDeleteConfirm] = useState<Asset | null>(null)
  const [eventsAsset, setEventsAsset] = useState<Asset | null>(null)
  const [actionDialog, setActionDialog] = useState<{ type: string; asset: Asset } | null>(null)
  const [rowMenuAnchor, setRowMenuAnchor] = useState<HTMLElement | null>(null)
  const [rowMenuAsset, setRowMenuAsset] = useState<Asset | null>(null)
  const [selection, setSelection] = useState<GridRowSelectionModel>({ type: 'include', ids: new Set() })
  const selectedIds = Array.from(selection.ids, Number)
  const clearSelection = () => setSelection({ type: 'include', ids: new Set() })
  const [batchAction, setBatchAction] = useState<'assign' | 'unassign' | null>(null)
  const [batchLoading, setBatchLoading] = useState(false)

  // Import dialog state
  const [importOpen, setImportOpen] = useState(false)
  const [importRows, setImportRows] = useState<ImportAssetRow[]>([])
  const [importFileName, setImportFileName] = useState('')
  const [importResult, setImportResult] = useState<ImportAssetResult | null>(null)
  const [importLoading, setImportLoading] = useState(false)
  const [importOverwrite, setImportOverwrite] = useState(false)
  const [exporting, setExporting] = useState(false)

  const openImport = () => {
    setImportRows([]); setImportFileName(''); setImportResult(null); setImportOverwrite(false); setImportOpen(true)
  }

  const ASSET_FIELD_MAP: Record<keyof ImportAssetRow, string> = {
    asset_no: 'asset_no', name: 'name', serial_number: 'serial_number', asset_type: 'asset_type',
    category_name: 'category_name', brand: 'brand', model: 'model', purchase_date: 'purchase_date',
    purchase_price: 'purchase_price', warranty_expiry: 'warranty_expiry', unit: 'unit',
    department_name: 'department_name', manager_employee_no: 'manager_employee_no',
    purchase_channel: 'purchase_channel', workplace_name: 'workplace_name', notes: 'notes',
  }

  const handleImportFile = async (file: File) => {
    setImportFileName(file.name)
    setImportResult(null)
    try {
      const { headers, rows: rawRows } = await parseTableFile(file)
      if (!headers.length || !rawRows.length) { toast.error(t('importDialog.toast.emptyFile')); return }
      const rows: ImportAssetRow[] = rawRows
        .map((r) => {
          const row: ImportAssetRow = { name: '' }
          for (const key of Object.keys(ASSET_FIELD_MAP) as (keyof ImportAssetRow)[]) {
            const idx = headers.indexOf(ASSET_FIELD_MAP[key])
            if (idx >= 0 && r[idx]) {
              const val = cleanText(r[idx])
              if (key === 'purchase_price') (row as unknown as Record<string, unknown>)[key] = Number(val) || undefined
              else (row as unknown as Record<string, unknown>)[key] = val
            }
          }
          return row
        })
        .filter((r) => r.name)
      if (!rows.length) { toast.error(t('importDialog.toast.noData')); return }
      setImportRows(rows)
    } catch {
      toast.error(t('importDialog.toast.parseFailed'))
    }
  }

  const handleImportSubmit = async () => {
    if (!importRows.length) return
    setImportLoading(true)
    try {
      const res = await assetApi.importAssets(importRows, importOverwrite)
      if (res.success && res.data) {
        setImportResult(res.data)
        queryClient.invalidateQueries({ queryKey: ['assets'] })
      } else {
        toast.error(t('importDialog.toast.failed'))
      }
    } catch (e) {
      toast.error(apiErrorMessage(e, t('importDialog.toast.requestFailed')))
    } finally {
      setImportLoading(false)
    }
  }

  const handleExport = async () => {
    setExporting(true)
    try {
      const res = await assetApi.list({
        keyword: debouncedKeyword || undefined,
        asset_type: assetTypeFilter || undefined,
        status: statusFilter || undefined,
        page: 1,
        page_size: 1000,
      })
      const list = res.success ? res.data.items : []
      await exportToExcel(
        `assets_${new Date().toISOString().slice(0, 10)}.xlsx`,
        [
          { header: t('asset.field.assetNo'), value: (r) => r.asset_no ?? '' },
          { header: t('asset.field.name'), value: (r) => r.name },
          { header: t('asset.field.serialNumber'), value: (r) => r.serial_number ?? '' },
          { header: t('asset.field.type'), value: (r) => t(`asset.type.${r.asset_type}`, { defaultValue: r.asset_type }) },
          { header: t('asset.field.category'), value: (r) => r.category_name ?? '' },
          { header: t('asset.field.brand'), value: (r) => r.brand ?? '' },
          { header: t('asset.field.model'), value: (r) => r.model ?? '' },
          { header: t('common.label.status'), value: (r) => t(`asset.status.${r.status}`, { defaultValue: r.status }) },
          { header: t('asset.field.assignee'), value: (r) => r.assignee_name ?? '' },
          { header: t('common.label.department'), value: (r) => r.department_name ?? '' },
          { header: t('asset.field.workplace'), value: (r) => r.workplace_name ?? '' },
          { header: t('asset.field.purchaseDate'), value: (r) => r.purchase_date ?? '' },
          { header: t('asset.field.purchasePrice'), value: (r) => r.purchase_price ?? '' },
          { header: t('asset.field.warrantyExpiry'), value: (r) => r.warranty_expiry ?? '' },
          { header: t('asset.field.purchaseChannel'), value: (r) => r.purchase_channel ?? '' },
          { header: t('asset.field.notes'), value: (r) => r.notes ?? '' },
        ],
        list,
      )
    } catch (e) {
      toast.error(apiErrorMessage(e, t('common.toast.actionFailed')))
    } finally {
      setExporting(false)
    }
  }

  // Assign dialog state
  const [assignEmployee, setAssignEmployee] = useState<EmployeeOption | null>(null)
  const [empSearchInput, setEmpSearchInput] = useState('')
  const [empSearchKeyword, setEmpSearchKeyword] = useState('')
  const [assignType, setAssignType] = useState<AssignType>('assign')
  const [borrowDueDate, setBorrowDueDate] = useState('')

  // Outbound dialog state
  const [outboundReason, setOutboundReason] = useState<OutboundReason | ''>('')

  const debouncedSetKeyword = useMemo(() => {
    let t: ReturnType<typeof setTimeout>
    return (v: string) => { clearTimeout(t); t = setTimeout(() => setEmpSearchKeyword(v), 300) }
  }, [])

  const [form, setForm] = useState({
    asset_no: '', name: '', serial_number: '', asset_type: 'laptop' as AssetType,
    category_id: '' as string | number, brand: '', model: '',
    purchase_date: '', purchase_price: '', warranty_expiry: '',
    notes: '', unit: '', purchase_channel: '', workplace_id: '' as string | number,
  })

  const { data, isLoading } = useQuery({
    queryKey: ['assets', debouncedKeyword, assetTypeFilter, statusFilter, paginationModel, sortModel],
    queryFn: () => assetApi.list({
      keyword: debouncedKeyword, asset_type: assetTypeFilter, status: statusFilter,
      ...sortParams(sortModel),
      page: paginationModel.page + 1, page_size: paginationModel.pageSize,
    }),
    placeholderData: keepPreviousData,
  })

  const { data: eventsData } = useQuery({
    queryKey: ['assets', eventsAsset?.id, 'events'],
    queryFn: () => assetApi.listEvents(eventsAsset!.id),
    enabled: !!eventsAsset,
  })

  const { data: categoriesData } = useQuery({
    queryKey: ['assets', 'categories'],
    queryFn: () => assetApi.listCategories(),
  })

  const { data: workplacesData } = useQuery({
    queryKey: ['workplaces', 'active'],
    queryFn: () => workplaceApi.list({ active: true }),
  })

  const { data: empSearchData } = useQuery({
    queryKey: ['employees', 'search', empSearchKeyword],
    queryFn: () => employeeApi.options({ name: empSearchKeyword, limit: 10 }),
    enabled: empSearchKeyword.length > 0,
  })

  const categories = categoriesData?.success ? categoriesData.data : []
  const workplaces: Workplace[] = workplacesData?.success ? workplacesData.data : []

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['assets'] })

  const createMutation = useMutation({
    mutationFn: (d: typeof form) => assetApi.create({
      ...d,
      asset_no: d.asset_no || undefined,
      asset_type: d.asset_type,
      category_id: d.category_id ? Number(d.category_id) : null,
      purchase_price: d.purchase_price ? Number(d.purchase_price) : null,
      workplace_id: d.workplace_id ? Number(d.workplace_id) : null,
    }),
    onSuccess: () => { toast.success(t('asset.toast.createSuccess')); invalidate(); setEditOpen(false) },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('asset.toast.createFailed'))),
  })

  const updateMutation = useMutation({
    mutationFn: (d: typeof form) => assetApi.update(editingAsset!.id, {
      ...d,
      asset_no: d.asset_no || undefined,
      asset_type: d.asset_type,
      category_id: d.category_id ? Number(d.category_id) : null,
      purchase_price: d.purchase_price ? Number(d.purchase_price) : null,
      workplace_id: d.workplace_id ? Number(d.workplace_id) : null,
    }),
    onSuccess: () => { toast.success(t('asset.toast.updateSuccess')); invalidate(); setEditOpen(false) },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('asset.toast.updateFailed'))),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => assetApi.delete(id),
    onSuccess: () => { toast.success(t('asset.toast.deleteSuccess')); invalidate(); setDeleteConfirm(null) },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('asset.toast.deleteFailed'))),
  })

  const resetActionState = () => {
    setAssignEmployee(null); setEmpSearchInput(''); setEmpSearchKeyword('')
    setAssignType('assign'); setBorrowDueDate(''); setOutboundReason('')
  }

  const actionMutation = useMutation({
    mutationFn: ({ type, asset, note }: { type: string; asset: Asset; note: string }) => {
      switch (type) {
        case 'assign': return assetApi.assign(asset.id, assignEmployee!.id, note, assignType, borrowDueDate || undefined)
        case 'unassign': return assetApi.unassign(asset.id, note)
        case 'repair_start': return assetApi.repairStart(asset.id, note)
        case 'repair_end': return assetApi.repairEnd(asset.id, note)
        case 'outbound': return assetApi.outbound(asset.id, note, outboundReason || undefined)
        default: throw new Error('unknown action')
      }
    },
    onSuccess: () => {
      toast.success(t('common.toast.actionSuccess'))
      invalidate()
      queryClient.invalidateQueries({ queryKey: ['assets', actionDialog?.asset.id, 'events'] })
      setActionDialog(null)
      resetActionState()
    },
    onError: (err: unknown) => toast.error(apiErrorMessage(err, t('common.toast.actionFailed'))),
  })

  const openCreate = () => {
    setEditingAsset(null)
    setForm({ asset_no: '', name: '', serial_number: '', asset_type: 'laptop', category_id: '',
      brand: '', model: '', purchase_date: '', purchase_price: '', warranty_expiry: '',
      notes: '', unit: t('asset.field.unitDefault'), purchase_channel: '', workplace_id: '' })
    setEditOpen(true)
  }

  const openEdit = useCallback((a: Asset) => {
    setEditingAsset(a)
    setForm({
      asset_no: a.asset_no ?? '', name: a.name, serial_number: a.serial_number ?? '',
      asset_type: a.asset_type, category_id: a.category_id ?? '',
      brand: a.brand ?? '', model: a.model ?? '',
      purchase_date: a.purchase_date ?? '', purchase_price: a.purchase_price?.toString() ?? '',
      warranty_expiry: a.warranty_expiry ?? '', notes: a.notes ?? '',
      unit: a.unit ?? t('asset.field.unitDefault'), purchase_channel: a.purchase_channel ?? '',
      workplace_id: a.workplace_id ?? '',
    })
    setEditOpen(true)
  }, [t])

  const handleSubmit = () => {
    if (!form.name) { toast.error(t('asset.toast.nameRequired')); return }
    if (editingAsset) { updateMutation.mutate(form) } else { createMutation.mutate(form) }
  }

  const handleAction = (note: string) => {
    if (!actionDialog) return
    if (actionDialog.type === 'assign' && !assignEmployee?.id) { toast.error(t('asset.toast.selectEmployee')); return }
    actionMutation.mutate({ type: actionDialog.type, asset: actionDialog.asset, note })
  }

  const updateSearch = (fn: () => void) => {
    setPaginationModel(p => ({ ...p, page: 0 }))
    clearSelection()
    fn()
  }

  const assets = data?.success ? data.data.items : []
  const total = data?.success ? data.data.total : 0
  const events: LifecycleEvent[] = eventsData?.success ? eventsData.data : []

  const selectedAssets = assets.filter((a) => selection.ids.has(a.id))
  const canBatchAssign = selectedAssets.length > 0 && selectedAssets.every((a) => a.status === 'in_stock')
  const canBatchUnassign = selectedAssets.length > 0 && selectedAssets.every((a) => a.status === 'assigned')

  const handleBatchAction = async (note: string) => {
    if (!batchAction) return
    if (batchAction === 'assign' && !assignEmployee?.id) {
      toast.error(t('asset.toast.selectEmployee'))
      return
    }
    setBatchLoading(true)
    try {
      const results = await Promise.allSettled(
        selectedIds.map((id) =>
          batchAction === 'assign'
            ? assetApi.assign(id, assignEmployee!.id, note, assignType, borrowDueDate || undefined)
            : assetApi.unassign(id, note),
        ),
      )
      const done = results.filter((r) => r.status === 'fulfilled' && r.value.success).length
      const failed = selectedIds.length - done
      invalidate()
      setBatchAction(null)
      resetActionState()
      clearSelection()
      if (failed > 0) {
        toast.warning(t('asset.batch.partial', { done, total: selectedIds.length, failed }))
      } else {
        toast.success(
          t(batchAction === 'assign' ? 'asset.batch.assignSuccess' : 'asset.batch.unassignSuccess', { count: done }),
        )
      }
    } finally {
      setBatchLoading(false)
    }
  }

  const columns: GridColDef[] = useMemo(() => [
    { field: 'asset_no', headerName: t('asset.field.assetNo'), width: 125, valueGetter: (_: unknown, row: Asset) => row.asset_no ?? '-' },
    { field: 'name', headerName: t('asset.field.name'), flex: 1.3, minWidth: 150 },
    { field: 'category_name', headerName: t('asset.field.category'), width: 110, sortable: false, valueGetter: (_: unknown, row: Asset) => row.category_name ?? '-' },
    { field: 'asset_type', headerName: t('asset.field.type'), width: 96, valueGetter: (_: unknown, row: Asset) => t(`asset.type.${row.asset_type}`, { defaultValue: row.asset_type }) },
    { field: 'brand_model', headerName: t('asset.field.brandModel'), flex: 1, minWidth: 130, sortable: false, valueGetter: (_: unknown, row: Asset) => [row.brand, row.model].filter(Boolean).join(' ') || '-' },
    {
      field: 'status', headerName: t('common.label.status'), width: 96,
      renderCell: ({ row }: { row: Asset }) => (
        <Chip size="small" label={t(`asset.status.${row.status}`, { defaultValue: row.status })} color={STATUS_COLORS[row.status]} />
      ),
    },
    { field: 'assignee_name', headerName: t('asset.field.assignee'), width: 100, sortable: false, valueGetter: (_: unknown, row: Asset) => row.assignee_name ?? '-' },
    { field: 'workplace_name', headerName: t('asset.field.workplace'), width: 130, valueGetter: (_: unknown, row: Asset) => row.workplace_name ?? '-' },
    { field: 'warranty_expiry', headerName: t('asset.field.warrantyExpiry'), width: 105, valueGetter: (_: unknown, row: Asset) => row.warranty_expiry ?? '-' },
    ...((canEdit || canDelete) ? [{
      field: 'actions', headerName: t('common.label.actions'), width: canEdit ? 80 : 56, sortable: false,
      renderCell: ({ row }: { row: Asset }) => {
        const hasMoreActions =
          (canEdit && (row.status === 'in_stock' || row.status === 'assigned' || row.status === 'under_repair')) ||
          canDelete
        return (
          <Stack direction="row" spacing={0.5}>
            {canEdit && <IconButton size="small" title={t('common.action.edit')} onClick={() => openEdit(row)}><EditIcon fontSize="small" /></IconButton>}
            {hasMoreActions && (
              <IconButton
                size="small"
                aria-label={`${t('common.label.actions')} ${row.name}`}
                onClick={(e) => { setRowMenuAnchor(e.currentTarget); setRowMenuAsset(row) }}
              >
                <MoreVertIcon fontSize="small" />
              </IconButton>
            )}
          </Stack>
        )
      },
    } satisfies GridColDef<Asset>] : []),
  ], [t, canEdit, canDelete, openEdit])

  const actionTitles: Record<string, string> = {
    assign: t('asset.action.assign'),
    unassign: t('asset.action.unassign'),
    repair_start: t('asset.action.repairStart'),
    repair_end: t('asset.action.repairEnd'),
    outbound: t('asset.action.outbound'),
  }

  return (
    <ListPageShell
      actions={
        <>
          <Tooltip title={t('common.action.refresh')}>
            <IconButton size="small" onClick={() => queryClient.invalidateQueries({ queryKey: ['assets'] })} aria-label={t('common.action.refresh')}>
              <RefreshIcon fontSize="small" />
            </IconButton>
          </Tooltip>
          <Button variant="outlined" startIcon={<DownloadIcon />} onClick={handleExport} disabled={exporting}>{t('common.action.export')}</Button>
          {canCreate && <Button variant="outlined" startIcon={<UploadIcon />} onClick={openImport}>{t('common.action.import')}</Button>}
          {canCreate && <Button variant="contained" startIcon={<AddIcon />} onClick={openCreate}>{t('asset.action.add')}</Button>}
        </>
      }
      filters={
        <>
          <TextField size="small" label={t('common.label.keyword')} value={keyword}
            onChange={e => updateSearch(() => setKeyword(e.target.value))} sx={{ width: 200 }} />
          <FormControl size="small" sx={{ width: 140 }}>
            <InputLabel>{t('asset.field.type')}</InputLabel>
            <Select value={assetTypeFilter} label={t('asset.field.type')}
              onChange={e => updateSearch(() => setAssetTypeFilter(e.target.value))}>
              <MenuItem value="">{t('common.option.all')}</MenuItem>
              {ASSET_TYPES.map(type => <MenuItem key={type} value={type}>{t(`asset.type.${type}`, { defaultValue: type })}</MenuItem>)}
            </Select>
          </FormControl>
          <FormControl size="small" sx={{ width: 130 }}>
            <InputLabel>{t('common.label.status')}</InputLabel>
            <Select value={statusFilter} label={t('common.label.status')}
              onChange={e => updateSearch(() => setStatusFilter(e.target.value))}>
              <MenuItem value="">{t('common.option.all')}</MenuItem>
              {ASSET_STATUSES.map(s => <MenuItem key={s} value={s}>{t(`asset.status.${s}`, { defaultValue: s })}</MenuItem>)}
            </Select>
          </FormControl>
        </>
      }
      selectionBar={
        canEdit ? (
          <SelectionBar count={selectedIds.length} onClear={clearSelection}>
            <Button
              size="small"
              variant="contained"
              startIcon={<AssignIcon />}
              disabled={!canBatchAssign || batchLoading}
              onClick={() => { resetActionState(); setBatchAction('assign') }}
            >
              {t('asset.action.batchAssign')}
            </Button>
            <Button
              size="small"
              variant="outlined"
              startIcon={<UnassignIcon />}
              disabled={!canBatchUnassign || batchLoading}
              onClick={() => { resetActionState(); setBatchAction('unassign') }}
            >
              {t('asset.action.batchUnassign')}
            </Button>
          </SelectionBar>
        ) : undefined
      }
    >
      <DataTable
        rows={assets} columns={columns} loading={isLoading}
        checkboxSelection={canEdit}
        rowSelectionModel={selection}
        onRowSelectionModelChange={setSelection}
        onRowClick={({ row }) => setEventsAsset(row)}
        rowCount={total} paginationMode="server"
        paginationModel={paginationModel} onPaginationModelChange={setPaginationModel}
        sortingMode="server"
        sortModel={sortModel}
        onSortModelChange={(model) => { setSortModel(model); setPaginationModel(m => ({ ...m, page: 0 })) }}
        pageSizeOptions={HEAVY_PAGE_SIZE_OPTIONS}
      />

      <Menu
        anchorEl={rowMenuAnchor}
        open={!!rowMenuAnchor}
        onClose={() => { setRowMenuAnchor(null); setRowMenuAsset(null) }}
      >
        {canEdit && rowMenuAsset?.status === 'in_stock' && (
          <MenuItem onClick={() => { const asset = rowMenuAsset; setRowMenuAnchor(null); setRowMenuAsset(null); setActionDialog({ type: 'assign', asset }) }}>
            <ListItemIcon><AssignIcon fontSize="small" /></ListItemIcon>
            <ListItemText>{t('asset.action.assign')}</ListItemText>
          </MenuItem>
        )}
        {canEdit && rowMenuAsset?.status === 'assigned' && (
          <MenuItem onClick={() => { const asset = rowMenuAsset; setRowMenuAnchor(null); setRowMenuAsset(null); setActionDialog({ type: 'unassign', asset }) }}>
            <ListItemIcon><UnassignIcon fontSize="small" /></ListItemIcon>
            <ListItemText>{t('asset.action.unassign')}</ListItemText>
          </MenuItem>
        )}
        {canEdit && (rowMenuAsset?.status === 'in_stock' || rowMenuAsset?.status === 'assigned') && (
          <MenuItem onClick={() => { const asset = rowMenuAsset; setRowMenuAnchor(null); setRowMenuAsset(null); setActionDialog({ type: 'repair_start', asset }) }}>
            <ListItemIcon><RepairIcon fontSize="small" /></ListItemIcon>
            <ListItemText>{t('asset.action.repairStart')}</ListItemText>
          </MenuItem>
        )}
        {canEdit && rowMenuAsset?.status === 'under_repair' && (
          <MenuItem onClick={() => { const asset = rowMenuAsset; setRowMenuAnchor(null); setRowMenuAsset(null); setActionDialog({ type: 'repair_end', asset }) }}>
            <ListItemIcon><RepairEndIcon fontSize="small" /></ListItemIcon>
            <ListItemText>{t('asset.action.repairEnd')}</ListItemText>
          </MenuItem>
        )}
        {canEdit && rowMenuAsset?.status === 'in_stock' && (
          <MenuItem sx={{ color: 'error.main' }} onClick={() => { const asset = rowMenuAsset; setRowMenuAnchor(null); setRowMenuAsset(null); setActionDialog({ type: 'outbound', asset }) }}>
            <ListItemIcon><OutboundIcon fontSize="small" color="error" /></ListItemIcon>
            <ListItemText>{t('asset.action.outbound')}</ListItemText>
          </MenuItem>
        )}
        {canDelete && rowMenuAsset && (
          <MenuItem sx={{ color: 'error.main' }} onClick={() => { const asset = rowMenuAsset; setRowMenuAnchor(null); setRowMenuAsset(null); setDeleteConfirm(asset) }}>
            <ListItemIcon><DeleteIcon fontSize="small" color="error" /></ListItemIcon>
            <ListItemText>{t('common.action.delete')}</ListItemText>
          </MenuItem>
        )}
      </Menu>

      {/* Create / Edit Dialog */}
      <Dialog open={editOpen} onClose={() => setEditOpen(false)} maxWidth="md" fullWidth>
        <DialogTitle>{editingAsset ? t('asset.action.edit') : t('asset.action.add')}</DialogTitle>
        <DialogContent sx={{ pt: 1 }}>
          <Grid container spacing={1.5}>
            <FormSection title={t('asset.form.basic')} />
            <Grid size={{ xs: 12, sm: 6, md: 3 }}>
              <TextField size="small" fullWidth required label={t('asset.field.name')} value={form.name}
                onChange={e => setForm({ ...form, name: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6, md: 3 }}>
              <TextField size="small" fullWidth label={t('asset.field.assetNo')} value={form.asset_no}
                onChange={e => setForm({ ...form, asset_no: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6, md: 3 }}>
              <FormControl size="small" fullWidth required>
                <InputLabel>{t('asset.field.type')}</InputLabel>
                <Select value={form.asset_type} label={t('asset.field.type')}
                  onChange={e => setForm({ ...form, asset_type: e.target.value as AssetType })}>
                  {ASSET_TYPES.map(type => <MenuItem key={type} value={type}>{t(`asset.type.${type}`, { defaultValue: type })}</MenuItem>)}
                </Select>
              </FormControl>
            </Grid>
            <Grid size={{ xs: 12, sm: 6, md: 3 }}>
              <FormControl size="small" fullWidth>
                <InputLabel>{t('asset.field.category')}</InputLabel>
                <Select value={form.category_id} label={t('asset.field.category')}
                  onChange={e => setForm({ ...form, category_id: e.target.value })}>
                  <MenuItem value="">{t('common.option.none')}</MenuItem>
                  {categories.map(c => <MenuItem key={c.id} value={c.id}>{c.name}</MenuItem>)}
                </Select>
              </FormControl>
            </Grid>

            <FormSection title={t('asset.form.hardware')} />
            <Grid size={{ xs: 12, sm: 6, md: 3 }}>
              <TextField size="small" fullWidth label={t('asset.field.serialNumber')} value={form.serial_number}
                onChange={e => setForm({ ...form, serial_number: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6, md: 3 }}>
              <TextField size="small" fullWidth label={t('asset.field.brand')} value={form.brand}
                onChange={e => setForm({ ...form, brand: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6, md: 3 }}>
              <TextField size="small" fullWidth label={t('asset.field.model')} value={form.model}
                onChange={e => setForm({ ...form, model: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6, md: 3 }}>
              <TextField size="small" fullWidth label={t('asset.field.unit')} value={form.unit}
                onChange={e => setForm({ ...form, unit: e.target.value })} />
            </Grid>

            <FormSection title={t('asset.form.purchase')} />
            <Grid size={{ xs: 12, sm: 6, md: 3 }}>
              <TextField size="small" fullWidth label={t('asset.field.purchaseChannel')} value={form.purchase_channel}
                onChange={e => setForm({ ...form, purchase_channel: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6, md: 3 }}>
              <TextField size="small" fullWidth label={t('asset.field.purchasePrice')} type="number" value={form.purchase_price}
                onChange={e => setForm({ ...form, purchase_price: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6, md: 3 }}>
              <TextField size="small" fullWidth label={t('asset.field.purchaseDate')} type="date" value={form.purchase_date}
                onChange={e => setForm({ ...form, purchase_date: e.target.value })}
                slotProps={{ inputLabel: { shrink: true } }} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6, md: 3 }}>
              <TextField size="small" fullWidth label={t('asset.field.warrantyExpiryFull')} type="date" value={form.warranty_expiry}
                onChange={e => setForm({ ...form, warranty_expiry: e.target.value })}
                slotProps={{ inputLabel: { shrink: true } }} />
            </Grid>

            <FormSection title={t('asset.form.other')} />
            <Grid size={{ xs: 12, sm: 6, md: 3 }}>
              <FormControl size="small" fullWidth>
                <InputLabel>{t('asset.field.workplace')}</InputLabel>
                <Select value={form.workplace_id} label={t('asset.field.workplace')}
                  onChange={e => setForm({ ...form, workplace_id: e.target.value })}>
                  <MenuItem value="">{t('common.option.none')}</MenuItem>
                  {workplaces.map(w => <MenuItem key={w.id} value={w.id}>{w.name}</MenuItem>)}
                </Select>
              </FormControl>
            </Grid>
            <Grid size={{ xs: 12, md: 9 }}>
              <TextField size="small" fullWidth multiline rows={2} label={t('asset.field.notes')} value={form.notes}
                onChange={e => setForm({ ...form, notes: e.target.value })} />
            </Grid>
          </Grid>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setEditOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleSubmit}
            disabled={createMutation.isPending || updateMutation.isPending}>
            {editingAsset ? t('common.action.update') : t('common.action.create')}
          </Button>
        </DialogActions>
      </Dialog>

      {/* Action Dialog */}
      <ActionDialog
        open={!!actionDialog}
        title={actionDialog ? actionTitles[actionDialog.type] : ''}
        onClose={() => { setActionDialog(null); resetActionState() }}
        onConfirm={handleAction}
        loading={actionMutation.isPending}
      >
        {actionDialog?.type === 'assign' && (
          <Box sx={{ mt: 1 }}>
            <Autocomplete
              options={empSearchData?.success ? empSearchData.data : []}
              getOptionLabel={o => `${o.name}${o.position ? ` - ${o.position}` : ''}${o.department_name ? ` - ${o.department_name}` : ''}`}
              filterOptions={x => x}
              inputValue={empSearchInput}
              value={assignEmployee}
              onInputChange={(_, v, reason) => {
                setEmpSearchInput(v)
                debouncedSetKeyword(v)
                if (reason === 'input') setAssignEmployee(null)
              }}
              onChange={(_, v) => {
                if (!v) { setAssignEmployee(null); return }
                setAssignEmployee(v)
                setEmpSearchInput(`${v.name}${v.position ? ` - ${v.position}` : ''}${v.department_name ? ` - ${v.department_name}` : ''}`)
              }}
              isOptionEqualToValue={(o, v) => o.id === v.id}
              renderInput={params => (
                <TextField {...params} required label={t('asset.assign.searchEmployee')} placeholder={t('asset.assign.searchPlaceholder')} />
              )}
            />
            <RadioGroup row value={assignType} onChange={(_, v) => setAssignType(v as AssignType)} sx={{ mt: 1.5 }}>
              <FormControlLabel value="assign" control={<Radio size="small" />} label={t('asset.assignType.assign')} />
              <FormControlLabel value="borrow" control={<Radio size="small" />} label={t('asset.assignType.borrow')} />
            </RadioGroup>
            {assignType === 'borrow' && (
              <TextField fullWidth label={t('asset.assign.dueDate')} type="date" value={borrowDueDate}
                onChange={e => setBorrowDueDate(e.target.value)}
                slotProps={{ inputLabel: { shrink: true } }} sx={{ mt: 1 }} />
            )}
          </Box>
        )}
        {actionDialog?.type === 'outbound' && (
          <FormControl fullWidth sx={{ mt: 1 }} required>
            <InputLabel>{t('asset.outbound.reason')}</InputLabel>
            <Select value={outboundReason} label={t('asset.outbound.reason')}
              onChange={e => setOutboundReason(e.target.value as OutboundReason)}>
              {OUTBOUND_REASONS.map(r => <MenuItem key={r} value={r}>{t(`asset.outboundReason.${r}`, { defaultValue: r })}</MenuItem>)}
            </Select>
          </FormControl>
        )}
      </ActionDialog>

      {/* Batch Action Dialog */}
      <ActionDialog
        open={!!batchAction}
        title={
          batchAction === 'assign'
            ? t('asset.batch.assignTitle', { count: selectedIds.length })
            : batchAction === 'unassign'
              ? t('asset.batch.unassignTitle', { count: selectedIds.length })
              : ''
        }
        onClose={() => { setBatchAction(null); resetActionState() }}
        onConfirm={handleBatchAction}
        loading={batchLoading}
      >
        {batchAction === 'assign' && (
          <Box sx={{ mt: 1 }}>
            <Autocomplete
              options={empSearchData?.success ? empSearchData.data : []}
              getOptionLabel={o => `${o.name}${o.position ? ` - ${o.position}` : ''}${o.department_name ? ` - ${o.department_name}` : ''}`}
              filterOptions={x => x}
              inputValue={empSearchInput}
              value={assignEmployee}
              onInputChange={(_, v, reason) => {
                setEmpSearchInput(v)
                debouncedSetKeyword(v)
                if (reason === 'input') setAssignEmployee(null)
              }}
              onChange={(_, v) => {
                if (!v) { setAssignEmployee(null); return }
                setAssignEmployee(v)
                setEmpSearchInput(`${v.name}${v.position ? ` - ${v.position}` : ''}${v.department_name ? ` - ${v.department_name}` : ''}`)
              }}
              isOptionEqualToValue={(o, v) => o.id === v.id}
              renderInput={params => (
                <TextField {...params} required label={t('asset.assign.searchEmployee')} placeholder={t('asset.assign.searchPlaceholder')} />
              )}
            />
            <RadioGroup row value={assignType} onChange={(_, v) => setAssignType(v as AssignType)} sx={{ mt: 1.5 }}>
              <FormControlLabel value="assign" control={<Radio size="small" />} label={t('asset.assignType.assign')} />
              <FormControlLabel value="borrow" control={<Radio size="small" />} label={t('asset.assignType.borrow')} />
            </RadioGroup>
            {assignType === 'borrow' && (
              <TextField fullWidth label={t('asset.assign.dueDate')} type="date" value={borrowDueDate}
                onChange={e => setBorrowDueDate(e.target.value)}
                slotProps={{ inputLabel: { shrink: true } }} sx={{ mt: 1 }} />
            )}
          </Box>
        )}
      </ActionDialog>

      <ConfirmDialog open={!!deleteConfirm} title={t('asset.action.delete')}
        message={t('asset.toast.confirmDelete', { name: deleteConfirm?.name })}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)} confirmColor="error" confirmText={t('common.action.delete')}
        loading={deleteMutation.isPending} />

      {/* Lifecycle Events Drawer */}
      <DetailDrawer open={!!eventsAsset} onClose={() => setEventsAsset(null)} title={eventsAsset?.name ?? ''} size="sm">
        <DetailSection title={t('asset.lifecycle.title')}>
          {events.length === 0 ? (
            <Typography color="text.secondary" variant="body2">{t('common.empty.noRecords')}</Typography>
          ) : (
            <Box sx={{ ml: 0.75, borderLeft: '2px solid', borderColor: 'divider' }}>
              {events.map(ev => (
                <Box
                  key={ev.id}
                  sx={{
                    position: 'relative', pl: 2.5, pb: 2.5, '&:last-child': { pb: 0 },
                    '&::before': { content: '""', position: 'absolute', left: -6, top: 5, width: 10, height: 10, borderRadius: '50%', bgcolor: 'primary.main', border: '2px solid', borderColor: 'background.paper' },
                  }}
                >
                  <Typography variant="caption" color="text.secondary">
                    {new Date(ev.occurred_at).toLocaleString('zh-CN')}
                  </Typography>
                  <Stack direction="row" spacing={0.5} sx={{ alignItems: 'center', flexWrap: 'wrap', rowGap: 0.5, mt: 0.25 }}>
                    <Chip size="small" label={t(`asset.event.${ev.event_type}`, { defaultValue: EVENT_TYPE_LABELS[ev.event_type] })} />
                    {ev.assign_type && (
                      <Chip size="small" variant="outlined"
                        label={t(`asset.assignType.${ev.assign_type}`, { defaultValue: ev.assign_type })} />
                    )}
                    {ev.outbound_reason && (
                      <Chip size="small" variant="outlined"
                        label={t(`asset.outboundReason.${ev.outbound_reason}`, { defaultValue: ev.outbound_reason })} />
                    )}
                  </Stack>
                  {ev.employee_name && (
                    <Typography variant="body2" sx={{ mt: 0.75 }}>{t('asset.lifecycle.employee')}：{ev.employee_name}</Typography>
                  )}
                  {ev.borrow_due_date && (
                    <Typography variant="body2" sx={{ mt: 0.5 }}>{t('asset.lifecycle.returnDate')}：{ev.borrow_due_date}</Typography>
                  )}
                  {ev.note && <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>{ev.note}</Typography>}
                  {ev.created_by && <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mt: 0.5 }}>{t('asset.lifecycle.operator')}：{ev.created_by}</Typography>}
                </Box>
              ))}
            </Box>
          )}
        </DetailSection>
      </DetailDrawer>

      <ImportDialog<ImportAssetRow, ImportAssetResultRow>
        open={importOpen}
        onClose={() => setImportOpen(false)}
        title={t('asset.import.title')}
        hint={t('asset.import.hint')}
        fileName={importFileName}
        onSelectFile={handleImportFile}
        rows={importRows}
        previewColumns={[
          { header: t('asset.field.assetNo'), render: (r) => r.asset_no || '-' },
          { header: t('asset.field.name'), render: (r) => r.name },
          { header: t('asset.field.type'), render: (r) => r.asset_type || 'other' },
          { header: t('asset.field.serialNumber'), render: (r) => r.serial_number || '-' },
        ]}
        overwrite={importOverwrite}
        onOverwriteChange={setImportOverwrite}
        overwriteLabel={t('asset.import.overwrite')}
        result={importResult}
        resultColumns={[
          { header: t('asset.field.assetNo'), render: (r) => r.asset_no || '-' },
          { header: t('asset.field.name'), render: (r) => r.name },
          { header: t('asset.field.serialNumber'), render: (r) => r.serial_number || '-' },
        ]}
        loading={importLoading}
        onSubmit={handleImportSubmit}
        sampleFileName="assets_sample.xlsx"
        sampleColumns={ASSET_SAMPLE_COLUMNS}
        sampleExampleRow={['AST-001', 'MacBook Pro 14', 'SN12345678', 'laptop', '', 'Apple', 'M3 Pro', '2026-01-15', '14999', '2029-01-15', '台', '', '', '官网采购', '北京-总部', '']}
      />
    </ListPageShell>
  )
}
