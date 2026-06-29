import { useState, useCallback } from 'react'
import {
  Box, Card, CardContent, TextField, Select, MenuItem, FormControl, InputLabel,
  Button, Dialog, DialogTitle, DialogContent, DialogActions, Grid,
  Drawer, Typography, Chip, IconButton, Divider, Stack,
  Autocomplete,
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
} from '@mui/icons-material'
import { DataGrid, GridColDef } from '@mui/x-data-grid'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useToast, ConfirmDialog } from '@/components'
import { usePageActions } from '@/hooks/usePageActions'
import {
  assetApi, Asset, AssetType, AssetStatus, LifecycleEvent,
  ASSET_TYPE_LABELS, ASSET_STATUS_LABELS, EVENT_TYPE_LABELS,
} from '../api'
import { employeeApi } from '@/modules/employee/api'

const STATUS_COLORS: Record<AssetStatus, 'default' | 'success' | 'warning' | 'error' | 'info'> = {
  in_stock: 'success',
  assigned: 'info',
  under_repair: 'warning',
  retired: 'default',
}

const ASSET_TYPES: AssetType[] = ['laptop', 'desktop', 'monitor', 'phone', 'tablet', 'peripheral', 'server', 'other']
const ASSET_STATUSES: AssetStatus[] = ['in_stock', 'assigned', 'under_repair', 'retired']

function ActionDialog({
  open, title, onClose, onConfirm, loading, children,
}: {
  open: boolean; title: string; onClose: () => void; onConfirm: (note: string) => void; loading: boolean; children?: React.ReactNode
}) {
  const [note, setNote] = useState('')
  const handleConfirm = () => { onConfirm(note); setNote('') }
  const handleClose = () => { setNote(''); onClose() }
  return (
    <Dialog open={open} onClose={handleClose} maxWidth="sm" fullWidth>
      <DialogTitle>{title}</DialogTitle>
      <DialogContent>
        {children}
        <TextField fullWidth label="说明（可选）" multiline rows={2} value={note}
          onChange={e => setNote(e.target.value)} sx={{ mt: 2 }} />
      </DialogContent>
      <DialogActions>
        <Button onClick={handleClose}>取消</Button>
        <Button variant="contained" onClick={handleConfirm} disabled={loading}>确认</Button>
      </DialogActions>
    </Dialog>
  )
}

export function AssetListPage() {
  const toast = useToast()
  const queryClient = useQueryClient()

  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: 20 })
  const [keyword, setKeyword] = useState('')
  const [assetTypeFilter, setAssetTypeFilter] = useState('')
  const [statusFilter, setStatusFilter] = useState('')

  const [editOpen, setEditOpen] = useState(false)
  const [editingAsset, setEditingAsset] = useState<Asset | null>(null)
  const [deleteConfirm, setDeleteConfirm] = useState<Asset | null>(null)
  const [eventsAsset, setEventsAsset] = useState<Asset | null>(null)
  const [actionDialog, setActionDialog] = useState<{ type: string; asset: Asset } | null>(null)
  const [assignEmployee, setAssignEmployee] = useState<{ id: number; name: string; position?: string; dept?: string } | null>(null)
  const [empSearchInput, setEmpSearchInput] = useState('')
  const [empSearchKeyword, setEmpSearchKeyword] = useState('')

  const debouncedSetKeyword = useCallback(
    (() => {
      let t: ReturnType<typeof setTimeout>
      return (v: string) => { clearTimeout(t); t = setTimeout(() => setEmpSearchKeyword(v), 300) }
    })(), []
  )

  const [form, setForm] = useState({
    name: '', serial_number: '', asset_type: 'laptop' as AssetType,
    brand: '', model: '', purchase_date: '', purchase_price: '',
    warranty_expiry: '', notes: '', inbound_note: '',
  })

  const { data, isLoading } = useQuery({
    queryKey: ['assets', keyword, assetTypeFilter, statusFilter, paginationModel],
    queryFn: () => assetApi.list({
      keyword, asset_type: assetTypeFilter, status: statusFilter,
      page: paginationModel.page + 1, page_size: paginationModel.pageSize,
    }),
  })

  const { data: eventsData } = useQuery({
    queryKey: ['asset-events', eventsAsset?.id],
    queryFn: () => assetApi.listEvents(eventsAsset!.id),
    enabled: !!eventsAsset,
  })

  const { data: empSearchData } = useQuery({
    queryKey: ['employee-search', empSearchKeyword],
    queryFn: () => employeeApi.list({ name: empSearchKeyword, page: 1, page_size: 10 }),
    enabled: empSearchKeyword.length > 0,
  })

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['assets'] })

  const createMutation = useMutation({
    mutationFn: (d: typeof form) => assetApi.create({
      ...d,
      asset_type: d.asset_type,
      purchase_price: d.purchase_price ? Number(d.purchase_price) : null,
    }),
    onSuccess: () => { toast.success('设备创建成功'); invalidate(); setEditOpen(false) },
    onError: () => toast.error('创建失败'),
  })

  const updateMutation = useMutation({
    mutationFn: (d: typeof form) => assetApi.update(editingAsset!.id, {
      ...d,
      asset_type: d.asset_type,
      purchase_price: d.purchase_price ? Number(d.purchase_price) : null,
    }),
    onSuccess: () => { toast.success('更新成功'); invalidate(); setEditOpen(false) },
    onError: () => toast.error('更新失败'),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => assetApi.delete(id),
    onSuccess: () => { toast.success('删除成功'); invalidate(); setDeleteConfirm(null) },
    onError: () => toast.error('删除失败'),
  })

  const actionMutation = useMutation({
    mutationFn: ({ type, asset, note, empId }: { type: string; asset: Asset; note: string; empId?: number }) => {
      switch (type) {
        case 'assign': return assetApi.assign(asset.id, empId!, note)
        case 'unassign': return assetApi.unassign(asset.id, note)
        case 'repair_start': return assetApi.repairStart(asset.id, note)
        case 'repair_end': return assetApi.repairEnd(asset.id, note)
        case 'outbound': return assetApi.outbound(asset.id, note)
        default: throw new Error('unknown action')
      }
    },
    onSuccess: () => {
      toast.success('操作成功')
      invalidate()
      queryClient.invalidateQueries({ queryKey: ['asset-events', actionDialog?.asset.id] })
      setActionDialog(null)
      setAssignEmployee(null)
      setEmpSearchInput('')
      setEmpSearchKeyword('')
    },
    onError: (err: any) => toast.error(err?.error?.message ?? '操作失败'),
  })

  const openCreate = () => {
    setEditingAsset(null)
    setForm({ name: '', serial_number: '', asset_type: 'laptop', brand: '', model: '',
      purchase_date: '', purchase_price: '', warranty_expiry: '', notes: '', inbound_note: '' })
    setEditOpen(true)
  }

  const openEdit = (a: Asset) => {
    setEditingAsset(a)
    setForm({
      name: a.name, serial_number: a.serial_number ?? '', asset_type: a.asset_type,
      brand: a.brand ?? '', model: a.model ?? '',
      purchase_date: a.purchase_date ?? '', purchase_price: a.purchase_price?.toString() ?? '',
      warranty_expiry: a.warranty_expiry ?? '', notes: a.notes ?? '', inbound_note: '',
    })
    setEditOpen(true)
  }

  const handleSubmit = () => {
    if (!form.name) { toast.error('请填写设备名称'); return }
    if (editingAsset) { updateMutation.mutate(form) } else { createMutation.mutate(form) }
  }

  const handleAction = (note: string) => {
    if (!actionDialog) return
    const empId = actionDialog.type === 'assign' ? assignEmployee?.id : undefined
    if (actionDialog.type === 'assign' && !empId) { toast.error('请选择员工'); return }
    actionMutation.mutate({ type: actionDialog.type, asset: actionDialog.asset, note, empId })
  }

  const updateSearch = (fn: () => void) => { setPaginationModel(p => ({ ...p, page: 0 })); fn() }

  usePageActions(
    <Button variant="contained" startIcon={<AddIcon />} onClick={openCreate}>新增设备</Button>
  )

  const assets = data?.success ? data.data.items : []
  const total = data?.success ? data.data.total : 0
  const events: LifecycleEvent[] = eventsData?.success ? eventsData.data : []

  const columns: GridColDef[] = [
    { field: 'name', headerName: '设备名称', flex: 1, minWidth: 140 },
    { field: 'serial_number', headerName: '序列号', width: 140, valueGetter: (_: unknown, row: Asset) => row.serial_number ?? '-' },
    { field: 'asset_type', headerName: '类型', width: 100, valueGetter: (_: unknown, row: Asset) => ASSET_TYPE_LABELS[row.asset_type] },
    { field: 'brand_model', headerName: '品牌/型号', width: 150, valueGetter: (_: unknown, row: Asset) => [row.brand, row.model].filter(Boolean).join(' ') || '-' },
    {
      field: 'status', headerName: '状态', width: 110,
      renderCell: ({ row }: { row: Asset }) => (
        <Chip size="small" label={ASSET_STATUS_LABELS[row.status]} color={STATUS_COLORS[row.status]} />
      ),
    },
    { field: 'assignee_name', headerName: '持有人', width: 110, valueGetter: (_: unknown, row: Asset) => row.assignee_name ?? '-' },
    {
      field: 'warranty_expiry', headerName: '保修到期', width: 110,
      valueGetter: (_: unknown, row: Asset) => row.warranty_expiry ?? '-',
    },
    {
      field: 'actions', headerName: '操作', width: 220, sortable: false,
      renderCell: ({ row }: { row: Asset }) => (
        <Stack direction="row" spacing={0.5}>
          <IconButton size="small" title="编辑" onClick={() => openEdit(row)}><EditIcon fontSize="small" /></IconButton>
          <IconButton size="small" title="生命周期" onClick={() => setEventsAsset(row)}><HistoryIcon fontSize="small" /></IconButton>
          {row.status === 'in_stock' && <IconButton size="small" title="分配" onClick={() => setActionDialog({ type: 'assign', asset: row })}><AssignIcon fontSize="small" /></IconButton>}
          {row.status === 'assigned' && <IconButton size="small" title="取消分配" onClick={() => setActionDialog({ type: 'unassign', asset: row })}><UnassignIcon fontSize="small" /></IconButton>}
          {(row.status === 'in_stock' || row.status === 'assigned') && <IconButton size="small" title="送修" onClick={() => setActionDialog({ type: 'repair_start', asset: row })}><RepairIcon fontSize="small" /></IconButton>}
          {row.status === 'under_repair' && <IconButton size="small" title="修复" onClick={() => setActionDialog({ type: 'repair_end', asset: row })}><RepairEndIcon fontSize="small" /></IconButton>}
          {row.status === 'in_stock' && <IconButton size="small" title="出库" color="error" onClick={() => setActionDialog({ type: 'outbound', asset: row })}><OutboundIcon fontSize="small" /></IconButton>}
          <IconButton size="small" color="error" title="删除" onClick={() => setDeleteConfirm(row)}><DeleteIcon fontSize="small" /></IconButton>
        </Stack>
      ),
    },
  ]

  const actionTitles: Record<string, string> = {
    assign: '分配设备', unassign: '取消分配', repair_start: '送修',
    repair_end: '修复完成', outbound: '出库',
  }

  return (
    <Box sx={{ height: 'calc(100vh - 80px)', display: 'flex', flexDirection: 'column' }}>
      <Card sx={{ flexShrink: 0, mb: 1 }}>
        <CardContent sx={{ py: 1.5, '&:last-child': { pb: 1.5 } }}>
          <Stack direction="row" spacing={2} sx={{ flexWrap: 'wrap' }}>
            <TextField size="small" label="关键词" value={keyword}
              onChange={e => updateSearch(() => setKeyword(e.target.value))} sx={{ width: 200 }} />
            <FormControl size="small" sx={{ width: 140 }}>
              <InputLabel>设备类型</InputLabel>
              <Select value={assetTypeFilter} label="设备类型"
                onChange={e => updateSearch(() => setAssetTypeFilter(e.target.value))}>
                <MenuItem value="">全部</MenuItem>
                {ASSET_TYPES.map(t => <MenuItem key={t} value={t}>{ASSET_TYPE_LABELS[t]}</MenuItem>)}
              </Select>
            </FormControl>
            <FormControl size="small" sx={{ width: 130 }}>
              <InputLabel>状态</InputLabel>
              <Select value={statusFilter} label="状态"
                onChange={e => updateSearch(() => setStatusFilter(e.target.value))}>
                <MenuItem value="">全部</MenuItem>
                {ASSET_STATUSES.map(s => <MenuItem key={s} value={s}>{ASSET_STATUS_LABELS[s]}</MenuItem>)}
              </Select>
            </FormControl>
          </Stack>
        </CardContent>
      </Card>

      <Box sx={{ flex: 1, minHeight: 0 }}>
        <DataGrid
          rows={assets} columns={columns} loading={isLoading}
          rowCount={total} paginationMode="server"
          paginationModel={paginationModel} onPaginationModelChange={setPaginationModel}
          pageSizeOptions={[20, 50, 100]} disableRowSelectionOnClick
          sx={{ height: '100%', '& .MuiDataGrid-cell': { display: 'flex', alignItems: 'center' } }}
        />
      </Box>

      {/* Create / Edit Dialog */}
      <Dialog open={editOpen} onClose={() => setEditOpen(false)} maxWidth="md" fullWidth>
        <DialogTitle>{editingAsset ? '编辑设备' : '新增设备'}</DialogTitle>
        <DialogContent>
          <Grid container spacing={2} sx={{ pt: 1 }}>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField fullWidth required label="设备名称" value={form.name}
                onChange={e => setForm({ ...form, name: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <FormControl fullWidth required>
                <InputLabel>设备类型</InputLabel>
                <Select value={form.asset_type} label="设备类型"
                  onChange={e => setForm({ ...form, asset_type: e.target.value as AssetType })}>
                  {ASSET_TYPES.map(t => <MenuItem key={t} value={t}>{ASSET_TYPE_LABELS[t]}</MenuItem>)}
                </Select>
              </FormControl>
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField fullWidth label="序列号" value={form.serial_number}
                onChange={e => setForm({ ...form, serial_number: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField fullWidth label="品牌" value={form.brand}
                onChange={e => setForm({ ...form, brand: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField fullWidth label="型号" value={form.model}
                onChange={e => setForm({ ...form, model: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField fullWidth label="购入日期" type="date" value={form.purchase_date}
                onChange={e => setForm({ ...form, purchase_date: e.target.value })}
                slotProps={{ inputLabel: { shrink: true } }} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField fullWidth label="购入价格" type="number" value={form.purchase_price}
                onChange={e => setForm({ ...form, purchase_price: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField fullWidth label="保修到期日" type="date" value={form.warranty_expiry}
                onChange={e => setForm({ ...form, warranty_expiry: e.target.value })}
                slotProps={{ inputLabel: { shrink: true } }} />
            </Grid>
            <Grid size={{ xs: 12 }}>
              <TextField fullWidth multiline rows={2} label="备注" value={form.notes}
                onChange={e => setForm({ ...form, notes: e.target.value })} />
            </Grid>
            {!editingAsset && (
              <Grid size={{ xs: 12 }}>
                <TextField fullWidth label="入库说明" value={form.inbound_note}
                  onChange={e => setForm({ ...form, inbound_note: e.target.value })} />
              </Grid>
            )}
          </Grid>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setEditOpen(false)}>取消</Button>
          <Button variant="contained" onClick={handleSubmit}
            disabled={createMutation.isPending || updateMutation.isPending}>
            {editingAsset ? '更新' : '创建'}
          </Button>
        </DialogActions>
      </Dialog>

      {/* Action Dialog */}
      <ActionDialog
        open={!!actionDialog}
        title={actionDialog ? actionTitles[actionDialog.type] : ''}
        onClose={() => { setActionDialog(null); setAssignEmployee(null); setEmpSearchInput(''); setEmpSearchKeyword('') }}
        onConfirm={handleAction}
        loading={actionMutation.isPending}
      >
        {actionDialog?.type === 'assign' && (
          <Autocomplete
            sx={{ mt: 1 }}
            options={empSearchData?.success ? empSearchData.data.items : []}
            getOptionLabel={o => {
              const dept = o.departments?.find((d: { is_primary: boolean }) => d.is_primary)?.department?.name ?? o.departments?.[0]?.department?.name
              return `${o.name}${o.position ? ` - ${o.position}` : ''}${dept ? ` - ${dept}` : ''}`
            }}
            filterOptions={x => x}
            inputValue={empSearchInput}
            value={assignEmployee as any ?? null}
            onInputChange={(_, v, reason) => {
              setEmpSearchInput(v)
              debouncedSetKeyword(v)
              if (reason === 'input') setAssignEmployee(null)
            }}
            onChange={(_, v) => {
              if (!v) { setAssignEmployee(null); return }
              const dept = v.departments?.find((d: any) => d.is_primary)?.department?.name ?? v.departments?.[0]?.department?.name
              setAssignEmployee({ id: v.id, name: v.name, position: v.position, dept })
              setEmpSearchInput(`${v.name}${v.position ? ` - ${v.position}` : ''}${dept ? ` - ${dept}` : ''}`)
            }}
            isOptionEqualToValue={(o, v) => o.id === v.id}
            renderInput={params => (
              <TextField {...params} required label="搜索员工" placeholder="输入姓名搜索" />
            )}
          />
        )}
      </ActionDialog>

      <ConfirmDialog open={!!deleteConfirm} title="删除设备"
        message={`确定要删除设备 "${deleteConfirm?.name}" 吗？`}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)} confirmColor="error" confirmText="删除"
        loading={deleteMutation.isPending} />

      {/* Lifecycle Events Drawer */}
      <Drawer anchor="right" open={!!eventsAsset} onClose={() => setEventsAsset(null)}
        slotProps={{ paper: { sx: { width: 400, p: 3 } } }}>
        <Typography variant="h6" sx={{ mb: 1 }}>{eventsAsset?.name}</Typography>
        <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>生命周期记录</Typography>
        <Divider sx={{ mb: 2 }} />
        {events.length === 0 ? (
          <Typography color="text.secondary" variant="body2">暂无记录</Typography>
        ) : events.map(ev => (
          <Box key={ev.id} sx={{ mb: 2, pb: 2, borderBottom: '1px solid', borderColor: 'divider' }}>
            <Stack direction="row" sx={{ justifyContent: 'space-between', alignItems: 'center' }}>
              <Chip size="small" label={EVENT_TYPE_LABELS[ev.event_type]} />
              <Typography variant="caption" color="text.secondary">
                {new Date(ev.occurred_at).toLocaleString('zh-CN')}
              </Typography>
            </Stack>
            {ev.employee_name && (
              <Typography variant="body2" sx={{ mt: 0.5 }}>员工：{ev.employee_name}</Typography>
            )}
            {ev.note && <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>{ev.note}</Typography>}
            {ev.created_by && <Typography variant="caption" color="text.secondary">操作人：{ev.created_by}</Typography>}
          </Box>
        ))}
      </Drawer>
    </Box>
  )
}
