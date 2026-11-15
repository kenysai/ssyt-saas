import { useState, useCallback, useMemo } from 'react'
import { AutoComplete, Button, Dropdown, Form, Input, Modal, Radio, Select, Tag, Tooltip, type FormInstance, type MenuProps } from 'antd'
import {
  PlusOutlined as AddIcon,
  EditOutlined as EditIcon,
  DeleteOutlined as DeleteIcon,
  UserAddOutlined as AssignIcon,
  UserDeleteOutlined as UnassignIcon,
  ToolOutlined as RepairIcon,
  CheckCircleOutlined as RepairEndIcon,
  LogoutOutlined as OutboundIcon,
  ReloadOutlined as RefreshIcon,
  MoreOutlined as MoreVertIcon,
  UploadOutlined as UploadIcon,
  DownloadOutlined as DownloadIcon,
} from '@ant-design/icons'
import type { ColumnDef, RowSelection, SortModel } from '@/components/table/types'
import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast, ConfirmDialog, DataTable, ListPageShell, DetailDrawer, DetailSection, SelectionBar, ImportDialog, DEFAULT_PAGE_SIZE } from '@/components'
import { FilterInput, FilterSelect } from '@/components/antd/FilterControls'
import { Box, Text, type Sx } from '@/ui'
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

// MUI's `info` has no tag colour of that name in antd; `processing` is the same state there.
const STATUS_COLORS: Record<AssetStatus, 'default' | 'success' | 'warning' | 'error' | 'processing'> = {
  in_stock: 'success',
  assigned: 'processing',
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

// The form is four fields to a row from `md` up and two from `sm`; a section title or a text area spans the row.
const FORM_GRID: Sx = {
  display: 'grid',
  gridTemplateColumns: { xs: '1fr', sm: 'repeat(2, minmax(0, 1fr))', md: 'repeat(4, minmax(0, 1fr))' },
  gap: 1.5,
  pt: 1,
}
const WIDE: Sx = { gridColumn: '1 / -1' }
const WIDE_MD: Sx = { gridColumn: { xs: '1 / -1', md: 'span 3' } }
// The rows are spaced by the grid itself, so an item brings no margin of its own.
const NO_ITEM_MARGIN = { marginBottom: 0 }

// The asset of the add/edit dialog: everything the server takes, as the form holds it.
interface AssetFormValues {
  asset_no: string
  name: string
  serial_number: string
  asset_type: AssetType
  category_id: string | number
  brand: string
  model: string
  purchase_date: string
  purchase_price: string
  warranty_expiry: string
  unit: string
  purchase_channel: string
  workplace_id: string | number
  notes: string
}

// What one action taken on an asset carries: the note, and the answers the action asks for.
interface ActionValues {
  note: string
  employee: string
  assign_type: AssignType
  due_date: string
  outbound_reason?: OutboundReason
}

// What every action dialog starts at: nothing said, an assignment, and no reason to send the asset out.
const EMPTY_ACTION: ActionValues = { note: '', employee: '', assign_type: 'assign', due_date: '', outbound_reason: undefined }

// What the employee picker calls an employee: name, position and department.
function employeeLabel(opt: EmployeeOption): string {
  return `${opt.name}${opt.position ? ` - ${opt.position}` : ''}${opt.department_name ? ` - ${opt.department_name}` : ''}`
}

// One dialog for every action taken on an asset: the note that goes with it is the form's own value, and the boxes an
// action asks for (who to assign to, why it goes out) are handed to it as children.
function ActionDialog({
  form, open, title, onClose, onConfirm, loading, children,
}: {
  form: FormInstance<ActionValues>
  open: boolean; title: string; onClose: () => void; onConfirm: (values: ActionValues) => void; loading: boolean; children?: React.ReactNode
}) {
  const { t } = useTranslation()
  return (
    <Modal
      open={open}
      title={title}
      width={480}
      onCancel={onClose}
      footer={[
        <Button key="cancel" onClick={onClose}>{t('common.action.cancel')}</Button>,
        <Button key="ok" type="primary" onClick={() => form.submit()} disabled={loading}>{t('common.action.confirm')}</Button>,
      ]}
    >
      <Form form={form} layout="vertical" onFinish={onConfirm} initialValues={EMPTY_ACTION}>
        {children}
        <Form.Item name="note" label={t('common.placeholder.fill')} style={{ marginTop: 16 }}>
          <Input.TextArea autoSize={{ minRows: 2, maxRows: 2 }} />
        </Form.Item>
      </Form>
    </Modal>
  )
}

function FormSection({ title }: { title: string }) {
  return (
    <Box sx={WIDE}>
      <Text variant="subtitle2" color="text.secondary">{title}</Text>
    </Box>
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
  const [sortModel, setSortModel] = useState<SortModel>([])
  const [keyword, setKeyword] = useState('')
  const debouncedKeyword = useDebouncedValue(keyword)
  const [assetTypeFilter, setAssetTypeFilter] = useState('')
  const [statusFilter, setStatusFilter] = useState('')

  const [editOpen, setEditOpen] = useState(false)
  const [editingAsset, setEditingAsset] = useState<Asset | null>(null)
  const [deleteConfirm, setDeleteConfirm] = useState<Asset | null>(null)
  const [eventsAsset, setEventsAsset] = useState<Asset | null>(null)
  const [actionDialog, setActionDialog] = useState<{ type: string; asset: Asset } | null>(null)
  const [rowMenuOpen, setRowMenuOpen] = useState(false)
  const [rowMenuAsset, setRowMenuAsset] = useState<Asset | null>(null)
  const [selection, setSelection] = useState<RowSelection>({ type: 'include', ids: new Set() })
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
  const [empSearchKeyword, setEmpSearchKeyword] = useState('')
  // The add/edit dialog holds its own values: the form marks the name when it is empty and hands over only a filled
  // asset. The two action dialogs hold theirs separately, so an assignment can be prepared without losing the other's.
  const [assetForm] = Form.useForm<AssetFormValues>()
  const [actionForm] = Form.useForm<ActionValues>()
  const [batchForm] = Form.useForm<ActionValues>()
  // Whether the boxes of a borrowed asset are drawn: the form's own answer, told one task late, so `assign` answers first.
  const actionAssignType = Form.useWatch('assign_type', actionForm) ?? 'assign'
  const batchAssignType = Form.useWatch('assign_type', batchForm) ?? 'assign'

  const debouncedSetKeyword = useMemo(() => {
    let t: ReturnType<typeof setTimeout>
    return (v: string) => { clearTimeout(t); t = setTimeout(() => setEmpSearchKeyword(v), 300) }
  }, [])

  // A new asset starts as a laptop, counted in the unit the list reads them in by default.
  const emptyAssetForm = (): AssetFormValues => ({
    asset_no: '', name: '', serial_number: '', asset_type: 'laptop', category_id: '',
    brand: '', model: '', purchase_date: '', purchase_price: '', warranty_expiry: '',
    notes: '', unit: t('asset.field.unitDefault'), purchase_channel: '', workplace_id: '',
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
    mutationFn: (d: AssetFormValues) => assetApi.create({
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
    mutationFn: (d: AssetFormValues) => assetApi.update(editingAsset!.id, {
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

  // Every dialog goes back to what it started at: nothing said, and an assignment to nobody.
  const resetActionState = () => {
    setEmpSearchKeyword('')
    actionForm.resetFields()
    batchForm.resetFields()
  }

  // The employee the picker's text names: what is typed narrows the list the server answers with, and what is picked
  // is that person, found again by the label the box shows.
  const employeeOf = (label: string) => employees.find((o) => employeeLabel(o) === label)

  const actionMutation = useMutation({
    mutationFn: ({ type, asset, values }: { type: string; asset: Asset; values: ActionValues }) => {
      switch (type) {
        case 'assign':
          return assetApi.assign(asset.id, employeeOf(values.employee)!.id, values.note, values.assign_type, values.due_date || undefined)
        case 'unassign': return assetApi.unassign(asset.id, values.note)
        case 'repair_start': return assetApi.repairStart(asset.id, values.note)
        case 'repair_end': return assetApi.repairEnd(asset.id, values.note)
        case 'outbound': return assetApi.outbound(asset.id, values.note, values.outbound_reason || undefined)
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
    assetForm.setFieldsValue(emptyAssetForm())
    setEditOpen(true)
  }

  const openEdit = useCallback((a: Asset) => {
    setEditingAsset(a)
    assetForm.setFieldsValue({
      asset_no: a.asset_no ?? '', name: a.name, serial_number: a.serial_number ?? '',
      asset_type: a.asset_type, category_id: a.category_id ?? '',
      brand: a.brand ?? '', model: a.model ?? '',
      purchase_date: a.purchase_date ?? '', purchase_price: a.purchase_price?.toString() ?? '',
      warranty_expiry: a.warranty_expiry ?? '', notes: a.notes ?? '',
      unit: a.unit ?? t('asset.field.unitDefault'), purchase_channel: a.purchase_channel ?? '',
      workplace_id: a.workplace_id ?? '',
    })
    setEditOpen(true)
  }, [t, assetForm])

  // The form has already refused an asset without a name, so this only sends it.
  const handleSubmit = (values: AssetFormValues) => {
    if (editingAsset) { updateMutation.mutate(values) } else { createMutation.mutate(values) }
  }

  const handleAction = (values: ActionValues) => {
    if (!actionDialog) return
    actionMutation.mutate({ type: actionDialog.type, asset: actionDialog.asset, values })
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

  // An assignment nobody was picked for is refused by the form itself, under the picker.
  const handleBatchAction = async (values: ActionValues) => {
    if (!batchAction) return
    setBatchLoading(true)
    try {
      const results = await Promise.allSettled(
        selectedIds.map((id) =>
          batchAction === 'assign'
            ? assetApi.assign(id, employeeOf(values.employee)!.id, values.note, values.assign_type, values.due_date || undefined)
            : assetApi.unassign(id, values.note),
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

  // The employees the picker offers: the server's answer to what is typed, labelled the one way. What is typed is
  // the search; the form holds it, so the box keeps showing what was typed while the list follows behind.
  const employees: EmployeeOption[] = empSearchData?.success ? empSearchData.data : []
  const employeeChoices = employees.map((o) => ({ value: employeeLabel(o), label: employeeLabel(o) }))
  const changeEmployeeText = (text: string) => debouncedSetKeyword(text)

  // The ⋮ menu of a row: what can be done to that asset.
  const rowMenuItems: NonNullable<MenuProps['items']> = [
    ...(canEdit && rowMenuAsset?.status === 'in_stock'
      ? [{ key: 'assign', icon: <AssignIcon aria-hidden />, label: t('asset.action.assign') }]
      : []),
    ...(canEdit && rowMenuAsset?.status === 'assigned'
      ? [{ key: 'unassign', icon: <UnassignIcon aria-hidden />, label: t('asset.action.unassign') }]
      : []),
    ...(canEdit && (rowMenuAsset?.status === 'in_stock' || rowMenuAsset?.status === 'assigned')
      ? [{ key: 'repair_start', icon: <RepairIcon aria-hidden />, label: t('asset.action.repairStart') }]
      : []),
    ...(canEdit && rowMenuAsset?.status === 'under_repair'
      ? [{ key: 'repair_end', icon: <RepairEndIcon aria-hidden />, label: t('asset.action.repairEnd') }]
      : []),
    ...(canEdit && rowMenuAsset?.status === 'in_stock'
      ? [{ key: 'outbound', danger: true, icon: <OutboundIcon aria-hidden />, label: t('asset.action.outbound') }]
      : []),
    ...(canDelete && rowMenuAsset
      ? [{ key: 'delete', danger: true, icon: <DeleteIcon aria-hidden />, label: t('common.action.delete') }]
      : []),
  ]

  const handleRowMenuClick = ({ key }: { key: string }) => {
    const asset = rowMenuAsset
    setRowMenuOpen(false)
    setRowMenuAsset(null)
    if (!asset) return
    if (key === 'delete') { setDeleteConfirm(asset); return }
    setActionDialog({ type: key, asset })
  }

  const columns: ColumnDef[] = useMemo(() => [
    { field: 'asset_no', headerName: t('asset.field.assetNo'), width: 125, valueGetter: (_: unknown, row: Asset) => row.asset_no ?? '-' },
    { field: 'name', headerName: t('asset.field.name'), flex: 1.3, minWidth: 150 },
    { field: 'category_name', headerName: t('asset.field.category'), width: 110, sortable: false, valueGetter: (_: unknown, row: Asset) => row.category_name ?? '-' },
    { field: 'asset_type', headerName: t('asset.field.type'), width: 96, valueGetter: (_: unknown, row: Asset) => t(`asset.type.${row.asset_type}`, { defaultValue: row.asset_type }) },
    { field: 'brand_model', headerName: t('asset.field.brandModel'), flex: 1, minWidth: 130, sortable: false, valueGetter: (_: unknown, row: Asset) => [row.brand, row.model].filter(Boolean).join(' ') || '-' },
    {
      field: 'status', headerName: t('common.label.status'), width: 96,
      renderCell: ({ row }: { row: Asset }) => (
        <Tag color={STATUS_COLORS[row.status]}>{t(`asset.status.${row.status}`, { defaultValue: row.status })}</Tag>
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
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
            {canEdit && (
              <Button
                type="text"
                size="small"
                title={t('common.action.edit')}
                aria-label={t('common.action.edit')}
                icon={<EditIcon aria-hidden />}
                onClick={() => openEdit(row)}
              />
            )}
            {hasMoreActions && (
              <Dropdown
                trigger={['click']}
                open={rowMenuOpen}
                onOpenChange={(open) => { setRowMenuOpen(open); if (!open) setRowMenuAsset(null) }}
                menu={{ items: rowMenuItems, onClick: handleRowMenuClick }}
              >
                <Button
                  type="text"
                  size="small"
                  icon={<MoreVertIcon aria-hidden />}
                  aria-label={`${t('common.label.actions')} ${row.name}`}
                  aria-haspopup="menu"
                  aria-expanded={rowMenuOpen || undefined}
                  onClick={() => setRowMenuAsset(row)}
                />
              </Dropdown>
            )}
          </Box>
        )
      },
    } satisfies ColumnDef<Asset>] : []),
    // the row menu follows the row it was opened from, so the columns are rebuilt when it moves
    // eslint-disable-next-line react-hooks/exhaustive-deps
  ], [t, canEdit, canDelete, openEdit, rowMenuOpen, rowMenuAsset])

  const actionTitles: Record<string, string> = {
    assign: t('asset.action.assign'),
    unassign: t('asset.action.unassign'),
    repair_start: t('asset.action.repairStart'),
    repair_end: t('asset.action.repairEnd'),
    outbound: t('asset.action.outbound'),
  }

  // The employee picker of both assign dialogs: one person, searched on the server. Its fields take their form from
  // the dialog they are drawn in, so the same picker serves the single action and the one taken over a selection.
  const employeePicker = (assignType: AssignType) => (
    <>
      <Form.Item
        name="employee"
        label={t('asset.assign.searchEmployee')}
        rules={[{ required: true, message: t('asset.toast.selectEmployee') }]}
      >
        <AutoComplete
          options={employeeChoices}
          // the list is already the server's answer to what was typed; filtering it again would hide it
          filterOption={false}
          placeholder={t('asset.assign.searchPlaceholder')}
          allowClear
          onChange={(text: string | undefined) => changeEmployeeText(text ?? '')}
        />
      </Form.Item>
      <Form.Item name="assign_type">
        <Radio.Group>
          <Radio value="assign">{t('asset.assignType.assign')}</Radio>
          <Radio value="borrow">{t('asset.assignType.borrow')}</Radio>
        </Radio.Group>
      </Form.Item>
      {assignType === 'borrow' && (
        <Form.Item name="due_date" label={t('asset.assign.dueDate')}>
          <Input type="date" />
        </Form.Item>
      )}
    </>
  )

  return (
    <ListPageShell
      actions={
        <>
          <Tooltip title={t('common.action.refresh')}>
            <Button
              type="text"
              size="small"
              icon={<RefreshIcon aria-hidden />}
              aria-label={t('common.action.refresh')}
              onClick={() => queryClient.invalidateQueries({ queryKey: ['assets'] })}
            />
          </Tooltip>
          <Button icon={<DownloadIcon aria-hidden />} onClick={handleExport} disabled={exporting}>{t('common.action.export')}</Button>
          {canCreate && <Button icon={<UploadIcon aria-hidden />} onClick={openImport}>{t('common.action.import')}</Button>}
          {canCreate && <Button type="primary" icon={<AddIcon aria-hidden />} onClick={openCreate}>{t('asset.action.add')}</Button>}
        </>
      }
      filters={
        <>
          {/* Each name sits inside its own control, so the filter row needs no line above it; the width is the control's own. */}
          <FilterInput style={{ width: 280 }}
            label={t('asset.searchLabel')}
            value={keyword}
            onChange={e => updateSearch(() => setKeyword(e.target.value))}
          />
          <FilterSelect style={{ width: 140 }}
            label={t('asset.field.type')}
            value={assetTypeFilter}
            onChange={(next: string) => updateSearch(() => setAssetTypeFilter(next))}
            options={[
              { value: '', label: t('common.option.all') },
              ...ASSET_TYPES.map(type => ({ value: type, label: t(`asset.type.${type}`, { defaultValue: type }) })),
            ]}
          />
          <FilterSelect style={{ width: 130 }}
            label={t('common.label.status')}
            value={statusFilter}
            onChange={(next: string) => updateSearch(() => setStatusFilter(next))}
            options={[
              { value: '', label: t('common.option.all') },
              ...ASSET_STATUSES.map(s => ({ value: s, label: t(`asset.status.${s}`, { defaultValue: s }) })),
            ]}
          />
        </>
      }
      selectionBar={
        canEdit ? (
          <SelectionBar count={selectedIds.length} onClear={clearSelection}>
            <Button
              size="small"
              type="primary"
              icon={<AssignIcon aria-hidden />}
              disabled={!canBatchAssign || batchLoading}
              onClick={() => { resetActionState(); setBatchAction('assign') }}
            >
              {t('asset.action.batchAssign')}
            </Button>
            <Button
              size="small"
              icon={<UnassignIcon aria-hidden />}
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
      />

      {/* Create / Edit Dialog */}
      <Modal
        open={editOpen}
        width={800}
        title={editingAsset ? t('asset.action.edit') : t('asset.action.add')}
        onCancel={() => setEditOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setEditOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button
            key="ok"
            type="primary"
            onClick={() => assetForm.submit()}
            disabled={createMutation.isPending || updateMutation.isPending}
          >
            {editingAsset ? t('common.action.update') : t('common.action.create')}
          </Button>,
        ]}
      >
        <Form form={assetForm} layout="vertical" onFinish={handleSubmit} initialValues={emptyAssetForm()}>
          <Box sx={FORM_GRID}>
            <FormSection title={t('asset.form.basic')} />
            <Form.Item
              name="name"
              label={t('asset.field.name')}
              rules={[{ required: true, message: t('asset.toast.nameRequired') }]}
              style={NO_ITEM_MARGIN}
            >
              <Input />
            </Form.Item>
            <Form.Item name="asset_no" label={t('asset.field.assetNo')} style={NO_ITEM_MARGIN}>
              <Input />
            </Form.Item>
            <Form.Item name="asset_type" label={t('asset.field.type')} required style={NO_ITEM_MARGIN}>
              <Select
                options={ASSET_TYPES.map(type => ({ value: type, label: t(`asset.type.${type}`, { defaultValue: type }) }))}
              />
            </Form.Item>
            <Form.Item name="category_id" label={t('asset.field.category')} style={NO_ITEM_MARGIN}>
              <Select
                options={[
                  { value: '', label: t('common.option.none') },
                  ...categories.map(c => ({ value: c.id, label: c.name })),
                ]}
              />
            </Form.Item>

            <FormSection title={t('asset.form.hardware')} />
            <Form.Item name="serial_number" label={t('asset.field.serialNumber')} style={NO_ITEM_MARGIN}>
              <Input />
            </Form.Item>
            <Form.Item name="brand" label={t('asset.field.brand')} style={NO_ITEM_MARGIN}>
              <Input />
            </Form.Item>
            <Form.Item name="model" label={t('asset.field.model')} style={NO_ITEM_MARGIN}>
              <Input />
            </Form.Item>
            <Form.Item name="unit" label={t('asset.field.unit')} style={NO_ITEM_MARGIN}>
              <Input />
            </Form.Item>

            <FormSection title={t('asset.form.purchase')} />
            <Form.Item name="purchase_channel" label={t('asset.field.purchaseChannel')} style={NO_ITEM_MARGIN}>
              <Input />
            </Form.Item>
            <Form.Item name="purchase_price" label={t('asset.field.purchasePrice')} style={NO_ITEM_MARGIN}>
              <Input type="number" />
            </Form.Item>
            <Form.Item name="purchase_date" label={t('asset.field.purchaseDate')} style={NO_ITEM_MARGIN}>
              <Input type="date" />
            </Form.Item>
            <Form.Item name="warranty_expiry" label={t('asset.field.warrantyExpiryFull')} style={NO_ITEM_MARGIN}>
              <Input type="date" />
            </Form.Item>

            <FormSection title={t('asset.form.other')} />
            <Form.Item name="workplace_id" label={t('asset.field.workplace')} style={NO_ITEM_MARGIN}>
              <Select
                options={[
                  { value: '', label: t('common.option.none') },
                  ...workplaces.map(w => ({ value: w.id, label: w.name })),
                ]}
              />
            </Form.Item>
            <Box sx={WIDE_MD}>
              <Form.Item name="notes" label={t('asset.field.notes')} style={NO_ITEM_MARGIN}>
                <Input.TextArea autoSize={{ minRows: 2, maxRows: 2 }} />
              </Form.Item>
            </Box>
          </Box>
        </Form>
      </Modal>

      {/* Action Dialog */}
      <ActionDialog
        form={actionForm}
        open={!!actionDialog}
        title={actionDialog ? actionTitles[actionDialog.type] : ''}
        onClose={() => { setActionDialog(null); resetActionState() }}
        onConfirm={handleAction}
        loading={actionMutation.isPending}
      >
        {actionDialog?.type === 'assign' && (
          <Box sx={{ mt: 1 }}>
            {employeePicker(actionAssignType)}
          </Box>
        )}
        {actionDialog?.type === 'outbound' && (
          <Form.Item name="outbound_reason" label={t('asset.outbound.reason')} required style={{ marginTop: 8 }}>
            <Select
              options={OUTBOUND_REASONS.map(r => ({ value: r, label: t(`asset.outboundReason.${r}`, { defaultValue: r }) }))}
            />
          </Form.Item>
        )}
      </ActionDialog>

      {/* Batch Action Dialog */}
      <ActionDialog
        form={batchForm}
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
            {employeePicker(batchAssignType)}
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
            <Text color="text.secondary" variant="body2">{t('common.empty.noRecords')}</Text>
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
                  <Text variant="caption" color="text.secondary">
                    {new Date(ev.occurred_at).toLocaleString('zh-CN')}
                  </Text>
                  <Box sx={{ display: 'flex', alignItems: 'center', flexWrap: 'wrap', gap: 0.5, mt: 0.25 }}>
                    <Tag>{t(`asset.event.${ev.event_type}`, { defaultValue: EVENT_TYPE_LABELS[ev.event_type] })}</Tag>
                    {ev.assign_type && (
                      <Tag variant="outlined">
                        {t(`asset.assignType.${ev.assign_type}`, { defaultValue: ev.assign_type })}
                      </Tag>
                    )}
                    {ev.outbound_reason && (
                      <Tag variant="outlined">
                        {t(`asset.outboundReason.${ev.outbound_reason}`, { defaultValue: ev.outbound_reason })}
                      </Tag>
                    )}
                  </Box>
                  {ev.employee_name && (
                    <Text variant="body2" sx={{ mt: 0.75 }}>{t('asset.lifecycle.employee')}：{ev.employee_name}</Text>
                  )}
                  {ev.borrow_due_date && (
                    <Text variant="body2" sx={{ mt: 0.5 }}>{t('asset.lifecycle.returnDate')}：{ev.borrow_due_date}</Text>
                  )}
                  {ev.note && <Text variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>{ev.note}</Text>}
                  {ev.created_by && <Text variant="caption" color="text.secondary" sx={{ display: 'block', mt: 0.5 }}>{t('asset.lifecycle.operator')}：{ev.created_by}</Text>}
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
