import { useState, useCallback, useMemo } from 'react'
import {
  Box, TextField, Select, MenuItem, FormControl, InputLabel,
  Button, Dialog, DialogTitle, DialogContent, DialogActions, Grid,
  Typography, Chip, IconButton, Stack,
  Autocomplete, RadioGroup, FormControlLabel, Radio,
} from '@mui/material'
import {
  Add as AddIcon,
  Edit as EditIcon,
  Delete as DeleteIcon,
  History as HistoryIcon,
  PersonAdd as AssignIcon,
  PersonRemove as UnassignIcon,
  Build as RepairIcon,
  CheckCircle as RepairEndIcon,
  ExitToApp as OutboundIcon,
  Refresh as RefreshIcon,
} from '@mui/icons-material'
import { GridColDef } from '@mui/x-data-grid'
import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast, ConfirmDialog, DataTable, ListPageShell, DetailDrawer, DetailSection } from '@/components'
import {
  assetApi, Asset, AssetType, AssetStatus, LifecycleEvent,
  EVENT_TYPE_LABELS,
  AssignType, OutboundReason,
} from '../api'
import { employeeApi, type EmployeeOption } from '@/modules/employee/api'
import { useAuthStore } from '@/store/authStore'
import { apiErrorMessage } from '@/utils/apiError'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'

const STATUS_COLORS: Record<AssetStatus, 'default' | 'success' | 'warning' | 'error' | 'info'> = {
  in_stock: 'success',
  assigned: 'info',
  under_repair: 'warning',
  retired: 'default',
}

const ASSET_TYPES: AssetType[] = ['laptop', 'desktop', 'monitor', 'phone', 'tablet', 'peripheral', 'server', 'other']
const ASSET_STATUSES: AssetStatus[] = ['in_stock', 'assigned', 'under_repair', 'retired']
const OUTBOUND_REASONS: OutboundReason[] = ['retired', 'sold', 'donated', 'lost', 'transferred', 'other']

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

export function AssetListPage() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  const hasPermission = useAuthStore(s => s.hasPermission)
  const canCreate = hasPermission('asset:create')
  const canEdit = hasPermission('asset:edit')
  const canDelete = hasPermission('asset:delete')

  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: 20 })
  const [keyword, setKeyword] = useState('')
  const debouncedKeyword = useDebouncedValue(keyword)
  const [assetTypeFilter, setAssetTypeFilter] = useState('')
  const [statusFilter, setStatusFilter] = useState('')

  const [editOpen, setEditOpen] = useState(false)
  const [editingAsset, setEditingAsset] = useState<Asset | null>(null)
  const [deleteConfirm, setDeleteConfirm] = useState<Asset | null>(null)
  const [eventsAsset, setEventsAsset] = useState<Asset | null>(null)
  const [actionDialog, setActionDialog] = useState<{ type: string; asset: Asset } | null>(null)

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
    notes: '', unit: '', purchase_channel: '', location: '', inbound_note: '',
  })

  const { data, isLoading } = useQuery({
    queryKey: ['assets', debouncedKeyword, assetTypeFilter, statusFilter, paginationModel],
    queryFn: () => assetApi.list({
      keyword: debouncedKeyword, asset_type: assetTypeFilter, status: statusFilter,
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

  const { data: empSearchData } = useQuery({
    queryKey: ['employees', 'search', empSearchKeyword],
    queryFn: () => employeeApi.options({ name: empSearchKeyword, limit: 10 }),
    enabled: empSearchKeyword.length > 0,
  })

  const categories = categoriesData?.success ? categoriesData.data : []

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['assets'] })

  const createMutation = useMutation({
    mutationFn: (d: typeof form) => assetApi.create({
      ...d,
      asset_no: d.asset_no || undefined,
      asset_type: d.asset_type,
      category_id: d.category_id ? Number(d.category_id) : null,
      purchase_price: d.purchase_price ? Number(d.purchase_price) : null,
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
      notes: '', unit: t('asset.field.unitDefault'), purchase_channel: '', location: '', inbound_note: '' })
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
      location: a.location ?? '', inbound_note: '',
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

  const updateSearch = (fn: () => void) => { setPaginationModel(p => ({ ...p, page: 0 })); fn() }

  const assets = data?.success ? data.data.items : []
  const total = data?.success ? data.data.total : 0
  const events: LifecycleEvent[] = eventsData?.success ? eventsData.data : []

  const columns: GridColDef[] = useMemo(() => [
    { field: 'asset_no', headerName: t('asset.field.assetNo'), width: 130, valueGetter: (_: unknown, row: Asset) => row.asset_no ?? '-' },
    { field: 'name', headerName: t('asset.field.name'), flex: 1, minWidth: 130 },
    { field: 'category_name', headerName: t('asset.field.category'), width: 110, valueGetter: (_: unknown, row: Asset) => row.category_name ?? '-' },
    { field: 'asset_type', headerName: t('asset.field.type'), width: 100, valueGetter: (_: unknown, row: Asset) => t(`asset.type.${row.asset_type}`, { defaultValue: row.asset_type }) },
    { field: 'brand_model', headerName: t('asset.field.brandModel'), width: 140, valueGetter: (_: unknown, row: Asset) => [row.brand, row.model].filter(Boolean).join(' ') || '-' },
    {
      field: 'status', headerName: t('common.label.status'), width: 100,
      renderCell: ({ row }: { row: Asset }) => (
        <Chip size="small" label={t(`asset.status.${row.status}`, { defaultValue: row.status })} color={STATUS_COLORS[row.status]} />
      ),
    },
    { field: 'assignee_name', headerName: t('asset.field.assignee'), width: 100, valueGetter: (_: unknown, row: Asset) => row.assignee_name ?? '-' },
    { field: 'location', headerName: t('asset.field.location'), width: 110, valueGetter: (_: unknown, row: Asset) => row.location ?? '-' },
    { field: 'warranty_expiry', headerName: t('asset.field.warrantyExpiry'), width: 105, valueGetter: (_: unknown, row: Asset) => row.warranty_expiry ?? '-' },
    {
      field: 'actions', headerName: t('common.label.actions'), width: 220, sortable: false,
      renderCell: ({ row }: { row: Asset }) => (
        <Stack direction="row" spacing={0.5}>
          {canEdit && <IconButton size="small" title={t('common.action.edit')} onClick={() => openEdit(row)}><EditIcon fontSize="small" /></IconButton>}
          <IconButton size="small" title="History" onClick={() => setEventsAsset(row)}><HistoryIcon fontSize="small" /></IconButton>
          {canEdit && row.status === 'in_stock' && <IconButton size="small" title={t('asset.action.assign')} onClick={() => setActionDialog({ type: 'assign', asset: row })}><AssignIcon fontSize="small" /></IconButton>}
          {canEdit && row.status === 'assigned' && <IconButton size="small" title={t('asset.action.unassign')} onClick={() => setActionDialog({ type: 'unassign', asset: row })}><UnassignIcon fontSize="small" /></IconButton>}
          {canEdit && (row.status === 'in_stock' || row.status === 'assigned') && <IconButton size="small" title={t('asset.action.repairStart')} onClick={() => setActionDialog({ type: 'repair_start', asset: row })}><RepairIcon fontSize="small" /></IconButton>}
          {canEdit && row.status === 'under_repair' && <IconButton size="small" title={t('asset.action.repairEnd')} onClick={() => setActionDialog({ type: 'repair_end', asset: row })}><RepairEndIcon fontSize="small" /></IconButton>}
          {canEdit && row.status === 'in_stock' && <IconButton size="small" title={t('asset.action.outbound')} color="error" onClick={() => setActionDialog({ type: 'outbound', asset: row })}><OutboundIcon fontSize="small" /></IconButton>}
          {canDelete && <IconButton size="small" color="error" title={t('common.action.delete')} onClick={() => setDeleteConfirm(row)}><DeleteIcon fontSize="small" /></IconButton>}
        </Stack>
      ),
    },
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
          <Button startIcon={<RefreshIcon />} onClick={() => queryClient.invalidateQueries({ queryKey: ['assets'] })}>{t('common.action.refresh')}</Button>
          {canCreate && <Button variant="contained" startIcon={<AddIcon />} onClick={openCreate}>{t('asset.action.add')}</Button>}
        </>
      }
      filters={
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 2, alignItems: 'center' }}>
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
        </Box>
      }
    >
      <DataTable
        rows={assets} columns={columns} loading={isLoading}
        rowCount={total} paginationMode="server"
        paginationModel={paginationModel} onPaginationModelChange={setPaginationModel}
      />

      {/* Create / Edit Dialog */}
      <Dialog open={editOpen} onClose={() => setEditOpen(false)} maxWidth="md" fullWidth>
        <DialogTitle>{editingAsset ? t('asset.action.edit') : t('asset.action.add')}</DialogTitle>
        <DialogContent>
          <Grid container spacing={2} sx={{ pt: 1 }}>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField fullWidth label={t('asset.field.assetNo')} value={form.asset_no}
                onChange={e => setForm({ ...form, asset_no: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField fullWidth required label={t('asset.field.name')} value={form.name}
                onChange={e => setForm({ ...form, name: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <FormControl fullWidth required>
                <InputLabel>{t('asset.field.type')}</InputLabel>
                <Select value={form.asset_type} label={t('asset.field.type')}
                  onChange={e => setForm({ ...form, asset_type: e.target.value as AssetType })}>
                  {ASSET_TYPES.map(type => <MenuItem key={type} value={type}>{t(`asset.type.${type}`, { defaultValue: type })}</MenuItem>)}
                </Select>
              </FormControl>
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <FormControl fullWidth>
                <InputLabel>{t('asset.field.category')}</InputLabel>
                <Select value={form.category_id} label={t('asset.field.category')}
                  onChange={e => setForm({ ...form, category_id: e.target.value })}>
                  <MenuItem value="">{t('common.option.none')}</MenuItem>
                  {categories.map(c => <MenuItem key={c.id} value={c.id}>{c.name}</MenuItem>)}
                </Select>
              </FormControl>
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField fullWidth label={t('asset.field.serialNumber')} value={form.serial_number}
                onChange={e => setForm({ ...form, serial_number: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField fullWidth label={t('asset.field.brand')} value={form.brand}
                onChange={e => setForm({ ...form, brand: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField fullWidth label={t('asset.field.model')} value={form.model}
                onChange={e => setForm({ ...form, model: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField fullWidth label={t('asset.field.unit')} value={form.unit}
                onChange={e => setForm({ ...form, unit: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField fullWidth label={t('asset.field.purchaseChannel')} value={form.purchase_channel}
                onChange={e => setForm({ ...form, purchase_channel: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField fullWidth label={t('asset.field.location')} value={form.location}
                onChange={e => setForm({ ...form, location: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField fullWidth label={t('asset.field.purchaseDate')} type="date" value={form.purchase_date}
                onChange={e => setForm({ ...form, purchase_date: e.target.value })}
                slotProps={{ inputLabel: { shrink: true } }} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField fullWidth label={t('asset.field.purchasePrice')} type="number" value={form.purchase_price}
                onChange={e => setForm({ ...form, purchase_price: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField fullWidth label={t('asset.field.warrantyExpiryFull')} type="date" value={form.warranty_expiry}
                onChange={e => setForm({ ...form, warranty_expiry: e.target.value })}
                slotProps={{ inputLabel: { shrink: true } }} />
            </Grid>
            <Grid size={{ xs: 12 }}>
              <TextField fullWidth multiline rows={2} label={t('asset.field.notes')} value={form.notes}
                onChange={e => setForm({ ...form, notes: e.target.value })} />
            </Grid>
            {!editingAsset && (
              <Grid size={{ xs: 12 }}>
                <TextField fullWidth label={t('asset.field.inboundNote')} value={form.inbound_note}
                  onChange={e => setForm({ ...form, inbound_note: e.target.value })} />
              </Grid>
            )}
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
    </ListPageShell>
  )
}
