import { Alert, Box, TextField, Button, Switch, Checkbox, Radio, RadioGroup, Tabs, Tab, FormControlLabel, Select, MenuItem, InputLabel, FormControl, Typography, Grid, IconButton, Dialog, DialogTitle, DialogContent, DialogActions, Chip, Paper, List, ListItemButton, ListItemText, Tooltip, Table, TableBody, TableCell, TableHead, TableRow } from '@mui/material'
import { useState, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon, DragIndicator as DragIndicatorIcon, Upload as UploadIcon, Download as DownloadIcon, SettingsSuggest as SettingsSuggestIcon, Storage as StorageIcon, CheckCircleOutlined as CheckCircleOutlineIcon } from '@mui/icons-material'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { authApi } from '@/api/client'
import { meApi, passkeyApi } from '@/modules/user/api'
import { isInWeComClient } from '@/utils/wecom'
import { prepareCreationOptions, serializeCredential } from '@/utils/webauthn'
import { SyncPanel } from '@/modules/wecom/pages/SyncReviewPage'
import { DepartmentMapPage } from '@/modules/wecom/pages/DepartmentMapPage'
import { CompanySettings } from '@/modules/company/components/CompanySettings'
import { WorkplaceSettings } from '@/modules/workplace/components/WorkplaceSettings'
import { BaseCitySettings } from '@/modules/basecity/components/BaseCitySettings'
import { RateCardSettings } from '@/modules/settlement/components/RateCardSettings'
import { AuditLogPanel } from '@/modules/audit/components/AuditLogPanel'
import { RoleManagement } from '@/modules/user/components/RoleManagement'
import { UserListPage } from '@/modules/user/pages/UserListPage'
import { positionConfigApi, type PositionConfig, type ReorderItem, type ImportPositionRow, type ImportPositionResult, type ImportPositionResultRow } from '@/modules/position_config/api'
import { useToast, ConfirmDialog, ImportDialog, InfoHint } from '@/components'
import { parseTableFile, cleanText } from '@/utils/importFile'
import {
  DndContext,
  closestCenter,
  KeyboardSensor,
  PointerSensor,
  useSensor,
  useSensors,
  DragEndEvent,
} from '@dnd-kit/core'
import {
  arrayMove,
  SortableContext,
  sortableKeyboardCoordinates,
  verticalListSortingStrategy,
  useSortable,
} from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'

import { useAuthStore } from '@/store/authStore'
import { apiClient } from '@/api/client'
import type { ApiResponse } from '@/api/types'
import { apiErrorMessage } from '@/utils/apiError'
import { assetApi, AssetCategory, type ImportAssetCategoryRow, type ImportAssetCategoryResult, type ImportAssetCategoryResultRow } from '@/modules/asset/api'
import { techStackConfigApi, type TechStackConfig, type ImportTechStackRow, type ImportTechStackResult, type ImportTechStackResultRow } from '@/modules/tech_stack_config/api'

type NavItem = { key: string; label: string; adminOnly?: boolean; permission?: string }
type NavGroup = { header: string; items: NavItem[] }

export function PersonalSettingsPage() {
  const [activeItem, setActiveItem] = useState('general')
  const { t } = useTranslation()

  // Grouped by purpose: how the app looks for me, and how I prove who I am.
  const NAV_GROUPS: NavGroup[] = [
    {
      header: t('settings.nav.preferencesGroup'),
      items: [
        { key: 'general', label: t('settings.general.title') },
      ],
    },
    {
      header: t('settings.nav.accountSecurityGroup'),
      items: [
        { key: 'passkey', label: t('settings.passkey.title') },
        { key: 'wecom-bind', label: t('settings.wecomBind.title') },
      ],
    },
  ]

  const renderContent = () => {
    switch (activeItem) {
      case 'general': return <GeneralSettings />
      case 'passkey': return <PasskeySettings />
      case 'wecom-bind': return <WeComBindSettings />
      default: return null
    }
  }

  return (
    <Box sx={{ height: '100%' }}>
      <Box>
        <Typography variant="h5" sx={{ mb: 2 }}>
          {t('nav.settings')}
        </Typography>
        <Box sx={{ display: 'flex', gap: 3 }}>
          <Box sx={{ width: 200, flexShrink: 0 }}>
            <List dense disablePadding>
              {NAV_GROUPS.map((group) => (
                <Box key={group.header}>
                  <Typography
                    variant="overline"
                    color="text.secondary"
                    sx={{ px: 1.5, mt: 2, mb: 0.5, display: 'block', fontSize: '0.7rem' }}
                  >
                    {group.header}
                  </Typography>
                  {group.items.map((item) => (
                    <ListItemButton
                      key={item.key}
                      selected={activeItem === item.key}
                      onClick={() => setActiveItem(item.key)}
                      sx={{ borderRadius: 1, py: 0.75, px: 1.5, position: 'relative' }}
                    >
                      <ListItemText
                        primary={item.label}
                        slotProps={{ primary: { sx: { fontSize: '0.8125rem' } } }}
                      />
                    </ListItemButton>
                  ))}
                </Box>
              ))}
            </List>
          </Box>
          <Box sx={{ flex: 1, minWidth: 0 }}>{renderContent()}</Box>
        </Box>
        <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mt: 4 }}>
          {t('settings.version.title')} <Box component="span" sx={{ fontFamily: 'monospace' }}>v0.1.0</Box>
        </Typography>
      </Box>
    </Box>
  )
}

export function SystemSettingsPage() {
  const [activeItem, setActiveItem] = useState('users')
  const user = useAuthStore((s) => s.user)
  const { t } = useTranslation()
  const isAdmin = user?.roles?.includes('admin') ?? false
  // Called inside the selector so the entries re-evaluate once permissions have loaded.
  const hasPermission = useAuthStore((s) => s.hasPermission)
  const visible = (item: NavItem) =>
    (!item.adminOnly || isAdmin) && (!item.permission || hasPermission(item.permission))

  // Grouped by what you are managing: who can sign in, the organization's reference
  // data, the WeCom link, and system-wide tools.
  const NAV_GROUPS: NavGroup[] = [
    {
      header: t('settings.nav.usersGroup'),
      items: [
        { key: 'users', label: t('settings.nav.userList'), adminOnly: true },
        { key: 'roles', label: t('settings.nav.roleList'), adminOnly: true },
      ],
    },
    {
      header: t('settings.nav.orgDataGroup'),
      items: [
        { key: 'companies', label: t('settings.nav.company') },
        { key: 'workplaces', label: t('settings.nav.workplace') },
        { key: 'base-cities', label: t('settings.nav.baseCity') },
        { key: 'positions', label: t('settings.nav.position') },
        { key: 'asset-categories', label: t('settings.nav.assetCategory') },
        { key: 'tech-stacks', label: t('settings.nav.techStack') },
        // Settlement prices: finance keeps them, and the finance role has this page only for them.
        { key: 'rate-cards', label: t('settings.nav.rateCard'), permission: 'settlement:manage' },
      ],
    },
    {
      // Departments are synced here, not from the employee list: a department sync can
      // remove departments from the whole organization, so it has its own permission.
      header: t('settings.nav.wecomGroup'),
      items: [
        { key: 'wecom-sync', label: t('settings.nav.wecomSync'), permission: 'wecom:sync-departments' },
        { key: 'wecom-dept-map', label: t('settings.nav.deptMap'), permission: 'wecom:sync-departments' },
      ],
    },
    {
      header: t('settings.nav.systemGroup'),
      items: [
        { key: 'data', label: t('settings.nav.data'), adminOnly: true },
        { key: 'audit', label: t('settings.nav.audit'), permission: 'audit:view' },
      ],
    },
  ]

  const renderContent = () => {
    switch (activeItem) {
      case 'users': return <UserListPage embedded />
      case 'roles': return <RoleManagement />
      case 'wecom-sync': return <SyncPanel entityType="department" embedded />
      case 'wecom-dept-map': return <DepartmentMapPage />
      case 'data': return isAdmin ? <DataManagement /> : null
      case 'audit': return hasPermission('audit:view') ? <AuditLogPanel /> : null
      case 'companies': return <CompanySettings />
      case 'workplaces': return <WorkplaceSettings />
      case 'base-cities': return <BaseCitySettings />
      case 'positions': return <PositionConfigSettings />
      case 'asset-categories': return <AssetCategorySettings />
      case 'tech-stacks': return <TechStackSettings />
      case 'rate-cards': return <RateCardSettings />
      default: return null
    }
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, height: '100%' }}>
      <Typography variant="h5" sx={{ mb: 2, flexShrink: 0 }}>
        {t('nav.systemSettings')}
      </Typography>
      <Box sx={{ display: 'flex', flexDirection: { xs: 'column', md: 'row' }, gap: 3, flex: 1, minHeight: 0 }}>
        {/* Left nav (above the content on a phone) */}
        <Box sx={{ width: { xs: '100%', md: 200 }, flexShrink: 0, maxHeight: { xs: 260, md: 'none' }, overflow: { xs: 'auto', md: 'auto' } }}>
          <List dense disablePadding>
            {NAV_GROUPS.filter((group) => group.items.some(visible)).map((group) => (
              <Box key={group.header}>
                <Typography
                  variant="overline"
                  color="text.secondary"
                  sx={{ px: 1.5, mt: 2, mb: 0.5, display: 'block', fontSize: '0.7rem' }}
                >
                  {group.header}
                </Typography>
                {group.items
                  .filter((item) => visible(item))
                  .map((item) => (
                    <ListItemButton
                      key={item.key}
                      selected={activeItem === item.key}
                      onClick={() => setActiveItem(item.key)}
                      sx={{ borderRadius: 1, py: 0.75, px: 1.5 }}
                    >
                      <ListItemText
                        primary={item.label}
                        slotProps={{ primary: { sx: { fontSize: '0.8125rem' } } }}
                      />
                    </ListItemButton>
                  ))}
              </Box>
            ))}
          </List>
        </Box>

        {/* Right content */}
        <Box sx={{ flex: 1, minWidth: 0, minHeight: 0, display: 'flex', flexDirection: 'column' }}>
          {renderContent()}
        </Box>
      </Box>
    </Box>
  )
}

function GeneralSettings() {
  const { t, i18n } = useTranslation()
  return (
    <Box sx={{ maxWidth: 600 }}>
      <Grid container spacing={3}>
        <Grid size={{ xs: 12, sm: 6 }}>
          <FormControl fullWidth>
            <InputLabel>{t('settings.general.language')}</InputLabel>
            <Select
              value={i18n.language}
              label={t('settings.general.language')}
              onChange={(e) => i18n.changeLanguage(e.target.value)}
            >
              <MenuItem value="zh">{t('settings.general.languageZh')}</MenuItem>
              <MenuItem value="en">{t('settings.general.languageEn')}</MenuItem>
            </Select>
          </FormControl>
        </Grid>
      </Grid>
    </Box>
  )
}

function PositionConfigSettings() {
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editingConfig, setEditingConfig] = useState<PositionConfig | null>(null)
  const [deleteConfirm, setDeleteConfirm] = useState<PositionConfig | null>(null)
  const [formData, setFormData] = useState({
    name: '',
    category: 'general',
    is_active: true,
  })
  const toast = useToast()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  const canEdit = useAuthStore((s) => s.hasPermission('config:edit'))

  const { data: configData } = useQuery({
    queryKey: ['position-configs'],
    queryFn: () => positionConfigApi.list(),
  })

  const createMutation = useMutation({
    mutationFn: (data: { name: string; category: string; sort_order: number }) =>
      positionConfigApi.create(data),
    onSuccess: () => {
      toast.success(t('settings.position.createSuccess'))
      queryClient.invalidateQueries({ queryKey: ['position-configs'] })
      setDialogOpen(false)
      resetForm()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('settings.position.createFailed'))),
  })

  const updateMutation = useMutation({
    mutationFn: (data: { id: number; data: { name?: string; category?: string; is_active?: boolean } }) =>
      positionConfigApi.update(data.id, data.data),
    onSuccess: () => {
      toast.success(t('settings.position.updateSuccess'))
      queryClient.invalidateQueries({ queryKey: ['position-configs'] })
      setDialogOpen(false)
      setEditingConfig(null)
      resetForm()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('settings.position.updateFailed'))),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => positionConfigApi.delete(id),
    onSuccess: () => {
      toast.success(t('settings.position.deleteSuccess'))
      queryClient.invalidateQueries({ queryKey: ['position-configs'] })
      setDeleteConfirm(null)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('settings.position.deleteFailed2'))),
  })

  const reorderMutation = useMutation({
    mutationFn: (items: ReorderItem[]) => positionConfigApi.reorder(items),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['position-configs'] })
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('settings.position.reorderFailed'))),
  })

  const configs = configData?.success ? (configData.data.items || configData.data) : []

  const resetForm = () => {
    setFormData({ name: '', category: 'general', is_active: true })
  }

  const handleOpenDialog = (config?: PositionConfig) => {
    if (config) {
      setEditingConfig(config)
      setFormData({
        name: config.name,
        category: config.category,
        is_active: config.is_active,
      })
    } else {
      setEditingConfig(null)
      resetForm()
    }
    setDialogOpen(true)
  }

  const handleSubmit = () => {
    if (!formData.name) {
      toast.error(t('settings.position.nameRequired'))
      return
    }
    if (editingConfig) {
      updateMutation.mutate({ id: editingConfig.id, data: formData })
    } else {
      createMutation.mutate({
        name: formData.name,
        category: formData.category,
        sort_order: configs.length, // 新岗位排在最后
      })
    }
  }

  const sensors = useSensors(
    useSensor(PointerSensor),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    })
  )

  const handleDragEnd = (event: DragEndEvent) => {
    const { active, over } = event

    if (over && active.id !== over.id) {
      const activeId = Number(active.id)
      const overId = Number(over.id)

      const activeIndex = configs.findIndex((c) => c.id === activeId)
      const overIndex = configs.findIndex((c) => c.id === overId)

      if (activeIndex === -1 || overIndex === -1) return

      const newOrder = arrayMove(configs, activeIndex, overIndex)

      const reorderItems: ReorderItem[] = newOrder.map((config, index) => ({
        id: config.id,
        sort_order: index,
      }))

      reorderMutation.mutate(reorderItems)
    }
  }

  const categoryLabels: Record<string, string> = {
    tech: t('settings.position.categoryTech'),
    management: t('settings.position.categoryManagement'),
    operation: t('settings.position.categoryOperation'),
    general: t('settings.position.categoryGeneral'),
  }

  const configIds = configs.map((c) => String(c.id))

  // Batch import
  const [importOpen, setImportOpen] = useState(false)
  const [importRows, setImportRows] = useState<ImportPositionRow[]>([])
  const [importFileName, setImportFileName] = useState('')
  const [importResult, setImportResult] = useState<ImportPositionResult | null>(null)
  const [importLoading, setImportLoading] = useState(false)
  const [importOverwrite, setImportOverwrite] = useState(false)

  const openImport = () => {
    setImportRows([]); setImportFileName(''); setImportResult(null); setImportOverwrite(false); setImportOpen(true)
  }

  const handleImportFile = async (file: File) => {
    setImportFileName(file.name)
    setImportResult(null)
    try {
      const { headers, rows: rawRows } = await parseTableFile(file)
      const nameIdx = headers.indexOf('name')
      const categoryIdx = headers.indexOf('category')
      const sortIdx = headers.indexOf('sort_order')
      if (!headers.length || !rawRows.length) { toast.error(t('importDialog.toast.emptyFile')); return }
      const rows: ImportPositionRow[] = rawRows
        .map((r) => {
          const row: ImportPositionRow = { name: cleanText(r[nameIdx] || '') }
          if (categoryIdx >= 0 && r[categoryIdx]) row.category = cleanText(r[categoryIdx])
          if (sortIdx >= 0 && r[sortIdx]) row.sort_order = Number(cleanText(r[sortIdx])) || undefined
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
      const res = await positionConfigApi.import(importRows, importOverwrite)
      if (res.success && res.data) {
        setImportResult(res.data)
        queryClient.invalidateQueries({ queryKey: ['position-configs'] })
      } else {
        toast.error(t('importDialog.toast.failed'))
      }
    } catch (e) {
      toast.error(apiErrorMessage(e, t('importDialog.toast.requestFailed')))
    } finally {
      setImportLoading(false)
    }
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, height: '100%' }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2, flexShrink: 0 }}>
        <Typography variant="h6">{t('settings.position.configTitle')}</Typography>
        {canEdit && (
          <Box sx={{ display: 'flex', gap: 1 }}>
            <Button variant="outlined" startIcon={<UploadIcon />} onClick={openImport}>{t('common.action.import')}</Button>
            <Button variant="contained" startIcon={<AddIcon />} onClick={() => handleOpenDialog()}>
              {t('settings.position.dialogCreate')}
            </Button>
          </Box>
        )}
      </Box>

      <Paper variant="outlined" sx={{ p: 2, flex: 1, minHeight: 240, overflow: 'auto' }}>
        <DndContext
          sensors={sensors}
          collisionDetection={closestCenter}
          onDragEnd={handleDragEnd}
        >
          <SortableContext items={configIds} strategy={verticalListSortingStrategy}>
            {configs.map((config) => (
              <SortablePositionItem
                key={config.id}
                config={config}
                categoryLabels={categoryLabels}
                canEdit={canEdit}
                onEdit={handleOpenDialog}
                onDelete={setDeleteConfirm}
              />
            ))}
          </SortableContext>
        </DndContext>
      </Paper>

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{editingConfig ? t('settings.position.dialogEdit') : t('settings.position.dialogCreate')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12 }}>
                <TextField label={t('settings.position.positionName')} required value={formData.name}
                  onChange={(e) => setFormData({ ...formData, name: e.target.value })} fullWidth />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <FormControl fullWidth>
                  <InputLabel>{t('settings.position.category')}</InputLabel>
                  <Select value={formData.category} label={t('settings.position.category')}
                    onChange={(e) => setFormData({ ...formData, category: e.target.value })}>
                    <MenuItem value="tech">{t('settings.position.categoryTech')}</MenuItem>
                    <MenuItem value="management">{t('settings.position.categoryManagement')}</MenuItem>
                    <MenuItem value="operation">{t('settings.position.categoryOperation')}</MenuItem>
                    <MenuItem value="general">{t('settings.position.categoryGeneral')}</MenuItem>
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12 }}>
                <FormControlLabel
                  control={<Switch checked={formData.is_active} onChange={(e) => setFormData({ ...formData, is_active: e.target.checked })} />}
                  label={t('settings.position.enable')}
                />
              </Grid>
            </Grid>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleSubmit} disabled={createMutation.isPending || updateMutation.isPending}>
            {editingConfig ? t('common.action.update') : t('common.action.create')}
          </Button>
        </DialogActions>
      </Dialog>
      <ConfirmDialog open={!!deleteConfirm} title={t('settings.position.deletePosition')} message={t('settings.position.confirmDelete', { name: deleteConfirm?.name })}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)} confirmColor="error" confirmText={t('common.action.delete')} loading={deleteMutation.isPending} />

      <ImportDialog<ImportPositionRow, ImportPositionResultRow>
        open={importOpen}
        onClose={() => setImportOpen(false)}
        title={t('settings.position.importTitle')}
        hint={t('settings.position.importHint')}
        fileName={importFileName}
        onSelectFile={handleImportFile}
        rows={importRows}
        previewColumns={[
          { header: t('settings.position.positionName'), render: (row) => row.name },
          { header: t('settings.position.category'), render: (row) => row.category ? (categoryLabels[row.category] ?? row.category) : categoryLabels.general },
        ]}
        overwrite={importOverwrite}
        onOverwriteChange={setImportOverwrite}
        overwriteLabel={t('importDialog.overwrite')}
        result={importResult}
        resultColumns={[{ header: t('settings.position.positionName'), render: (r) => r.name }]}
        loading={importLoading}
        onSubmit={handleImportSubmit}
        sampleFileName="position_configs_sample.xlsx"
        sampleColumns={[
          { key: 'name', zh: '名称', en: 'Name' },
          { key: 'category', zh: '分类', en: 'Category' },
          { key: 'sort_order', zh: '排序', en: 'Order' },
        ]}
        sampleExampleRow={['前端工程师', 'tech', '1']}
      />
    </Box>
  )
}

// SortablePositionItem 组件
interface SortablePositionItemProps {
  config: PositionConfig
  categoryLabels: Record<string, string>
  canEdit: boolean
  onEdit: (config: PositionConfig) => void
  onDelete: (config: PositionConfig) => void
}

function SortablePositionItem({ config, categoryLabels, canEdit, onEdit, onDelete }: SortablePositionItemProps) {
  const { t } = useTranslation()
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: String(config.id), disabled: !canEdit })

  const style = {
    transform: CSS.Transform.toString(transform),
    transition,
    opacity: isDragging ? 0.5 : 1,
    marginBottom: 4,
  }

  return (
    <Box ref={setNodeRef} style={style}>
      <Box
        sx={{
          display: 'flex',
          alignItems: 'center',
          gap: 1,
          py: 1,
          px: 1,
          bgcolor: 'background.paper',
          borderRadius: 1,
          border: '1px solid',
          borderColor: 'divider',
        }}
      >
        {/* 拖拽手柄 */}
        {canEdit && (
          <IconButton
            {...attributes}
            {...listeners}
            size="small"
            sx={{ cursor: 'grab' }}
          >
            <DragIndicatorIcon fontSize="small" />
          </IconButton>
        )}

        {/* 岗位信息 */}
        <Typography sx={{ fontWeight: 500 }}>{config.name}</Typography>
        <Chip size="small" label={categoryLabels[config.category] || config.category} />
        <Chip size="small" label={config.is_active ? t('common.action.enable') : t('common.action.disable')} color={config.is_active ? 'success' : 'default'} />

        {/* 操作按钮 */}
        {canEdit && (
          <Box sx={{ ml: 'auto', display: 'flex', gap: 0.5 }}>
            <IconButton size="small" onClick={() => onEdit(config)}>
              <EditIcon fontSize="small" />
            </IconButton>
            <IconButton size="small" color="error" onClick={() => onDelete(config)}>
              <DeleteIcon fontSize="small" />
            </IconButton>
          </Box>
        )}
      </Box>
    </Box>
  )
}
type AdminDomainCategory = 'system_config' | 'app_data'
type AdminImportMode = 'skip' | 'upsert' | 'truncate'

interface AdminDomainOverview {
  code: string
  category: AdminDomainCategory
  tables: string[]
  depends_on: string[]
  table_rows: Record<string, number>
  total_rows: number
}

const FALLBACK_DOMAINS: AdminDomainOverview[] = [
  {
    code: 'org_dict',
    category: 'system_config',
    tables: ['companies', 'workplaces', 'base_cities', 'position_configs', 'tech_stack_configs', 'asset_categories', 'invoice_sellers', 'recruit_settings'],
    depends_on: [],
    table_rows: {},
    total_rows: 0,
  },
  {
    code: 'rbac_config',
    category: 'system_config',
    tables: ['permissions', 'roles', 'role_permissions'],
    depends_on: [],
    table_rows: {},
    total_rows: 0,
  },
  {
    code: 'org_hr',
    category: 'app_data',
    tables: ['departments', 'employees', 'employee_departments', 'employee_hr_profiles', 'employee_salary_records', 'employee_discipline_records'],
    depends_on: ['org_dict'],
    table_rows: {},
    total_rows: 0,
  },
  {
    code: 'project_delivery',
    category: 'app_data',
    tables: ['clients', 'projects', 'project_assignments', 'project_attachments', 'project_status_logs', 'employee_client_certifications', 'employee_project_certifications', 'allocation_adjustments', 'monthly_allocation_snapshots'],
    depends_on: ['org_hr'],
    table_rows: {},
    total_rows: 0,
  },
  {
    code: 'recruitment',
    category: 'app_data',
    tables: ['recruit_project_teams', 'job_vacancies', 'candidates', 'interviews', 'written_exams', 'offers', 'candidate_timeline_events'],
    depends_on: ['org_dict', 'org_hr', 'project_delivery'],
    table_rows: {},
    total_rows: 0,
  },
  {
    code: 'finance_invoice',
    category: 'app_data',
    tables: ['invoice_parties', 'invoices'],
    depends_on: ['org_dict'],
    table_rows: {},
    total_rows: 0,
  },
  {
    code: 'fixed_assets',
    category: 'app_data',
    tables: ['assets', 'asset_lifecycle_events'],
    depends_on: ['org_dict', 'org_hr'],
    table_rows: {},
    total_rows: 0,
  },
]

function DataManagement() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  const [activeCategory, setActiveCategory] = useState<AdminDomainCategory>('system_config')
  const [selectedDomains, setSelectedDomains] = useState<string[]>(['org_dict', 'rbac_config'])
  const [importMode, setImportMode] = useState<AdminImportMode>('upsert')
  const [filterBySelected, setFilterBySelected] = useState(false)

  const [importing, setImporting] = useState(false)
  const [exporting, setExporting] = useState(false)
  const [pendingFile, setPendingFile] = useState<{ name: string; data: Record<string, unknown[]> } | null>(null)
  const [importResult, setImportResult] = useState<{ imported: Record<string, number>; mode: string } | null>(null)
  const [importError, setImportError] = useState<string | null>(null)
  const [exportError, setExportError] = useState<string | null>(null)

  const { data: overviewRes } = useQuery({
    queryKey: ['admin', 'data-overview'],
    queryFn: () => apiClient.get('/api/admin/overview') as Promise<ApiResponse<{ domains: AdminDomainOverview[] }>>,
  })

  const allDomains = useMemo(
    () => (overviewRes?.success && overviewRes.data?.domains?.length ? overviewRes.data.domains : FALLBACK_DOMAINS),
    [overviewRes],
  )

  const currentTabDomains = useMemo(
    () => allDomains.filter((d) => d.category === activeCategory),
    [allDomains, activeCategory],
  )

  const domainMap = useMemo(() => {
    const map = new Map<string, AdminDomainOverview>()
    for (const d of allDomains) map.set(d.code, d)
    return map
  }, [allDomains])

  const handleCategoryChange = (_: React.SyntheticEvent, next: AdminDomainCategory) => {
    setActiveCategory(next)
    const defaultCodes = allDomains.filter((d) => d.category === next).map((d) => d.code)
    setSelectedDomains(defaultCodes)
    // System config defaults to 'upsert' for sync; App data defaults to 'skip' for safety
    setImportMode(next === 'system_config' ? 'upsert' : 'skip')
  }

  const toggleDomain = (code: string) => {
    setSelectedDomains((prev) =>
      prev.includes(code) ? prev.filter((c) => c !== code) : [...prev, code],
    )
  }

  const allInTabSelected = currentTabDomains.length > 0 && currentTabDomains.every((d) => selectedDomains.includes(d.code))

  const handleToggleAllInTab = () => {
    const tabCodes = currentTabDomains.map((d) => d.code)
    if (allInTabSelected) {
      setSelectedDomains((prev) => prev.filter((c) => !tabCodes.includes(c)))
    } else {
      setSelectedDomains((prev) => Array.from(new Set([...prev, ...tabCodes])))
    }
  }

  // Missing upstream dependencies among selected domains
  const missingDependencies = useMemo(() => {
    const missing = new Set<string>()
    for (const code of selectedDomains) {
      const spec = domainMap.get(code)
      if (!spec) continue
      for (const dep of spec.depends_on) {
        if (!selectedDomains.includes(dep)) {
          missing.add(dep)
        }
      }
    }
    return Array.from(missing)
  }, [selectedDomains, domainMap])

  const handleIncludeDependencies = () => {
    setSelectedDomains((prev) => Array.from(new Set([...prev, ...missingDependencies])))
  }

  const selectionStats = useMemo(() => {
    let tables = 0
    let rows = 0
    for (const code of selectedDomains) {
      const d = domainMap.get(code)
      if (d) {
        tables += d.tables.length
        rows += d.total_rows
      }
    }
    return { domains: selectedDomains.length, tables, rows }
  }, [selectedDomains, domainMap])

  const handleExport = async (exportAll = false) => {
    setExporting(true)
    setExportError(null)
    try {
      const params = !exportAll && selectedDomains.length > 0
        ? `?domains=${encodeURIComponent(selectedDomains.join(','))}`
        : ''
      const res = await apiClient.get(`/api/admin/export${params}`)
      const blob = new Blob([JSON.stringify(res, null, 2)], { type: 'application/json' })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      const dateSuffix = new Date().toISOString().slice(0, 10)
      const scopeName = exportAll
        ? 'full'
        : selectedDomains.length === 1
          ? selectedDomains[0]
          : activeCategory
      a.download = `dgt_${scopeName}_${dateSuffix}.json`
      a.click()
      URL.revokeObjectURL(url)
    } catch (err: unknown) {
      setExportError(apiErrorMessage(err, t('settings.data.exportFailed')))
    } finally {
      setExporting(false)
    }
  }

  const handleFileSelect = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return
    e.target.value = ''

    const reader = new FileReader()
    reader.onload = async (ev) => {
      setImportResult(null)
      setImportError(null)
      try {
        const parsed = JSON.parse(ev.target?.result as string)
        const rawData = (parsed.data ?? parsed) as Record<string, unknown[]>
        if (!rawData || typeof rawData !== 'object' || Array.isArray(rawData)) {
          setImportError(t('settings.data.importFailed'))
          return
        }
        setPendingFile({ name: file.name, data: rawData })
      } catch (err: unknown) {
        setImportError(apiErrorMessage(err, t('settings.data.importFailed')))
      }
    }
    reader.readAsText(file)
  }

  const executeImport = async (dataToSubmit: Record<string, unknown[]>, mode: AdminImportMode, domainsFilter?: string[]) => {
    setImporting(true)
    setImportError(null)
    setImportResult(null)
    try {
      const res = await apiClient.post('/api/admin/import', {
        data: dataToSubmit,
        mode,
        overwrite: mode === 'truncate',
        domains: domainsFilter && domainsFilter.length > 0 ? domainsFilter : undefined,
      }) as ApiResponse<{ imported?: Record<string, number>; mode?: string }>
      setImportResult({
        imported: res?.data?.imported ?? {},
        mode: res?.data?.mode ?? mode,
      })
      setPendingFile(null)
      queryClient.invalidateQueries({ queryKey: ['admin', 'data-overview'] })
    } catch (err: unknown) {
      setImportError(apiErrorMessage(err, t('settings.data.importFailed')))
    } finally {
      setImporting(false)
    }
  }

  // Analyze uploaded file against domains
  const fileAnalysis = useMemo(() => {
    if (!pendingFile) return null
    const tableCounts: { table: string; count: number; domainCode?: string }[] = []
    for (const [table, rows] of Object.entries(pendingFile.data)) {
      if (!Array.isArray(rows) || rows.length === 0) continue
      const owner = allDomains.find((d) => d.tables.includes(table))
      tableCounts.push({ table, count: rows.length, domainCode: owner?.code })
    }
    return tableCounts
  }, [pendingFile, allDomains])

  return (
    <Box sx={{ maxWidth: 960, pb: 4 }}>
      <Box sx={{ mb: 2.5 }}>
        <Typography variant="h6" sx={{ fontWeight: 600, mb: 0.5 }}>
          {t('settings.data.title')}
        </Typography>
        <Typography variant="body2" color="text.secondary">
          {t('settings.data.subtitle')}
        </Typography>
      </Box>

      {/* Top category switcher: System Config vs Application Business Data */}
      <Paper variant="outlined" sx={{ mb: 3, borderRadius: 2, overflow: 'hidden' }}>
        <Tabs
          value={activeCategory}
          onChange={handleCategoryChange}
          sx={{
            px: 2,
            pt: 1,
            borderBottom: 1,
            borderColor: 'divider',
            bgcolor: 'action.hover',
          }}
        >
          <Tab
            value="system_config"
            icon={<SettingsSuggestIcon fontSize="small" />}
            iconPosition="start"
            label={t('settings.data.tabSystemConfig')}
            sx={{ minHeight: 44, fontWeight: 600 }}
          />
          <Tab
            value="app_data"
            icon={<StorageIcon fontSize="small" />}
            iconPosition="start"
            label={t('settings.data.tabAppData')}
            sx={{ minHeight: 44, fontWeight: 600 }}
          />
        </Tabs>

        <Box sx={{ p: 2.5 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 1, mb: 2 }}>
            <Typography variant="body2" color="text.secondary" sx={{ flex: 1, minWidth: 260 }}>
              {activeCategory === 'system_config'
                ? t('settings.data.systemConfigDesc')
                : t('settings.data.appDataDesc')}
            </Typography>
            <Button size="small" variant="text" onClick={handleToggleAllInTab}>
              {allInTabSelected ? t('settings.data.deselectAll') : t('settings.data.selectAll')}
            </Button>
          </Box>

          <Grid container spacing={1.5}>
            {currentTabDomains.map((domain) => {
              const checked = selectedDomains.includes(domain.code)
              return (
                <Grid size={{ xs: 12, md: 6 }} key={domain.code}>
                  <Paper
                    variant="outlined"
                    onClick={() => toggleDomain(domain.code)}
                    sx={{
                      p: 1.75,
                      cursor: 'pointer',
                      borderRadius: 1.5,
                      height: '100%',
                      display: 'flex',
                      flexDirection: 'column',
                      justifyContent: 'space-between',
                      borderColor: checked ? 'primary.main' : 'divider',
                      bgcolor: checked ? 'action.selected' : 'background.paper',
                      transition: 'border-color 0.15s, background-color 0.15s',
                      '&:hover': { borderColor: 'primary.main' },
                    }}
                  >
                    <Box>
                      <Box sx={{ display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', gap: 1 }}>
                        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
                          <Checkbox
                            size="small"
                            checked={checked}
                            onChange={() => toggleDomain(domain.code)}
                            onClick={(ev) => ev.stopPropagation()}
                            sx={{ p: 0.25 }}
                          />
                          <Typography variant="subtitle2" sx={{ fontWeight: 600 }}>
                            {t(`settings.data.domains.${domain.code}.title`, { defaultValue: domain.code })}
                          </Typography>
                        </Box>
                        <Box sx={{ display: 'flex', gap: 0.5, flexShrink: 0 }}>
                          <Chip
                            size="small"
                            label={t('settings.data.tablesCount', { count: domain.tables.length })}
                            variant="outlined"
                            sx={{ height: 20, fontSize: '0.7rem' }}
                          />
                          <Chip
                            size="small"
                            color={domain.total_rows > 0 ? 'primary' : 'default'}
                            label={t('settings.data.rowsCount', { count: domain.total_rows })}
                            sx={{ height: 20, fontSize: '0.7rem' }}
                          />
                        </Box>
                      </Box>

                      <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mt: 0.75, pl: 3.25 }}>
                        {t(`settings.data.domains.${domain.code}.desc`, { defaultValue: domain.tables.join(', ') })}
                      </Typography>
                    </Box>

                    <Box sx={{ mt: 1.25, pl: 3.25, display: 'flex', flexWrap: 'wrap', gap: 0.5, alignItems: 'center' }}>
                      {domain.tables.map((tbl) => (
                        <Chip
                          key={tbl}
                          size="small"
                          label={domain.table_rows?.[tbl] !== undefined ? `${tbl} (${domain.table_rows[tbl]})` : tbl}
                          sx={{ height: 18, fontSize: '0.675rem', fontFamily: 'monospace', bgcolor: 'action.hover' }}
                        />
                      ))}
                    </Box>

                    {domain.depends_on.length > 0 && (
                      <Box sx={{ mt: 1, pl: 3.25, display: 'flex', alignItems: 'center', flexWrap: 'wrap', gap: 0.5 }}>
                        <Typography variant="caption" color="text.secondary" sx={{ fontSize: '0.7rem' }}>
                          {t('settings.data.dependsOnLabel')}
                        </Typography>
                        {domain.depends_on.map((dep) => (
                          <Chip
                            key={dep}
                            size="small"
                            label={t(`settings.data.domains.${dep}.title`, { defaultValue: dep })}
                            color={selectedDomains.includes(dep) ? 'success' : 'warning'}
                            variant="outlined"
                            sx={{ height: 18, fontSize: '0.675rem' }}
                          />
                        ))}
                      </Box>
                    )}
                  </Paper>
                </Grid>
              )
            })}
          </Grid>

          {missingDependencies.length > 0 && (
            <Alert
              severity="info"
              sx={{ mt: 2, py: 0.5 }}
              action={
                <Button color="inherit" size="small" onClick={handleIncludeDependencies}>
                  {t('settings.data.autoSelectDeps')}
                </Button>
              }
            >
              <Typography variant="caption">
                {t('settings.data.dependsOnLabel')}
                {missingDependencies.map((d) => t(`settings.data.domains.${d}.title`, { defaultValue: d })).join('、')}
              </Typography>
            </Alert>
          )}
        </Box>
      </Paper>

      {/* Export & Import panels side-by-side */}
      <Grid container spacing={2.5}>
        {/* Export Card */}
        <Grid size={{ xs: 12, md: 5 }}>
          <Paper variant="outlined" sx={{ p: 2.5, borderRadius: 2, height: '100%', display: 'flex', flexDirection: 'column', justifyContent: 'space-between' }}>
            <Box>
              <Typography variant="subtitle1" sx={{ fontWeight: 600, mb: 1 }}>
                {t('settings.data.exportTitle')}
              </Typography>
              <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
                {t('settings.data.exportDesc')}
              </Typography>
              <Paper variant="outlined" sx={{ p: 1.5, mb: 2, bgcolor: 'action.hover', borderRadius: 1.5 }}>
                <Typography variant="caption" color="text.secondary" sx={{ display: 'block' }}>
                  {t('settings.data.selectedSummary', selectionStats)}
                </Typography>
              </Paper>
            </Box>

            <Box>
              <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1 }}>
                <Button
                  variant="contained"
                  startIcon={<DownloadIcon />}
                  onClick={() => handleExport(false)}
                  disabled={exporting || selectedDomains.length === 0}
                >
                  {exporting ? t('settings.data.exportingBtn') : t('settings.data.exportBtn')}
                </Button>
                <Button
                  variant="outlined"
                  onClick={() => handleExport(true)}
                  disabled={exporting}
                >
                  {t('settings.data.exportAllBtn')}
                </Button>
              </Box>
              {exportError && (
                <Typography variant="body2" color="error" sx={{ mt: 1.5 }}>
                  {exportError}
                </Typography>
              )}
            </Box>
          </Paper>
        </Grid>

        {/* Import Card */}
        <Grid size={{ xs: 12, md: 7 }}>
          <Paper variant="outlined" sx={{ p: 2.5, borderRadius: 2, height: '100%' }}>
            <Typography variant="subtitle1" sx={{ fontWeight: 600, mb: 1 }}>
              {t('settings.data.importTitle')}
            </Typography>
            <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
              {t('settings.data.importDesc')}
            </Typography>

            <Typography variant="caption" color="text.secondary" sx={{ fontWeight: 600, display: 'block', mb: 1 }}>
              {t('settings.data.modeLabel')}
            </Typography>
            <RadioGroup
              value={importMode}
              onChange={(e) => setImportMode(e.target.value as AdminImportMode)}
              sx={{ mb: 2, gap: 1 }}
            >
              {(
                [
                  { value: 'skip', title: t('settings.data.modeSkip'), desc: t('settings.data.modeSkipDesc'), color: 'default' },
                  { value: 'upsert', title: t('settings.data.modeUpsert'), desc: t('settings.data.modeUpsertDesc'), color: 'primary' },
                  { value: 'truncate', title: t('settings.data.modeTruncate'), desc: t('settings.data.modeTruncateDesc'), color: 'error' },
                ] as const
              ).map((opt) => (
                <Paper
                  key={opt.value}
                  variant="outlined"
                  onClick={() => setImportMode(opt.value)}
                  sx={{
                    p: 1.25,
                    cursor: 'pointer',
                    borderRadius: 1.5,
                    borderColor: importMode === opt.value
                      ? opt.value === 'truncate' ? 'error.main' : 'primary.main'
                      : 'divider',
                  }}
                >
                  <FormControlLabel
                    value={opt.value}
                    control={<Radio size="small" color={opt.value === 'truncate' ? 'error' : 'primary'} sx={{ py: 0.25 }} />}
                    label={
                      <Box>
                        <Typography variant="body2" sx={{ fontWeight: 600 }} color={opt.value === 'truncate' ? 'error.main' : 'text.primary'}>
                          {opt.title}
                        </Typography>
                        <Typography variant="caption" color="text.secondary" sx={{ display: 'block' }}>
                          {opt.desc}
                        </Typography>
                      </Box>
                    }
                    sx={{ m: 0, alignItems: 'flex-start', width: '100%' }}
                  />
                </Paper>
              ))}
            </RadioGroup>

            <FormControlLabel
              control={
                <Switch
                  size="small"
                  checked={filterBySelected}
                  onChange={(e) => setFilterBySelected(e.target.checked)}
                />
              }
              label={<Typography variant="caption">{t('settings.data.fileFilterBySelected')}</Typography>}
              sx={{ mb: 2, display: 'flex' }}
            />

            {!pendingFile ? (
              <Button variant="outlined" component="label" startIcon={<UploadIcon />} disabled={importing}>
                {importing ? t('settings.data.importingBtn') : t('settings.data.importBtn')}
                <input type="file" accept=".json" hidden onChange={handleFileSelect} />
              </Button>
            ) : (
              <Paper variant="outlined" sx={{ p: 1.75, borderRadius: 1.5, bgcolor: 'action.hover' }}>
                <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: 1 }}>
                  <Typography variant="subtitle2" sx={{ fontWeight: 600 }}>
                    {t('settings.data.filePreviewTitle')} — <Box component="span" sx={{ fontFamily: 'monospace' }}>{pendingFile.name}</Box>
                  </Typography>
                </Box>
                <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.75, mb: 1.5 }}>
                  {fileAnalysis?.map((item) => {
                    const included = !filterBySelected || (item.domainCode ? selectedDomains.includes(item.domainCode) : false)
                    return (
                      <Chip
                        key={item.table}
                        size="small"
                        color={included ? 'primary' : 'default'}
                        variant={included ? 'filled' : 'outlined'}
                        label={`${item.table}: ${item.count}`}
                        sx={{ fontFamily: 'monospace', fontSize: '0.72rem', opacity: included ? 1 : 0.45 }}
                      />
                    )
                  })}
                </Box>
                <Box sx={{ display: 'flex', gap: 1 }}>
                  <Button
                    variant="contained"
                    size="small"
                    color={importMode === 'truncate' ? 'error' : 'primary'}
                    disabled={importing}
                    onClick={() =>
                      executeImport(
                        pendingFile.data,
                        importMode,
                        filterBySelected ? selectedDomains : undefined,
                      )
                    }
                  >
                    {importing ? t('settings.data.importingBtn') : t('settings.data.executeImportBtn')}
                  </Button>
                  <Button
                    variant="text"
                    size="small"
                    disabled={importing}
                    onClick={() => setPendingFile(null)}
                  >
                    {t('settings.data.clearFileBtn')}
                  </Button>
                </Box>
              </Paper>
            )}

            {importResult && (
              <Alert icon={<CheckCircleOutlineIcon fontSize="inherit" />} severity="success" sx={{ mt: 2 }}>
                <Typography variant="body2" sx={{ fontWeight: 600, mb: 0.5 }}>
                  {t('settings.data.importSuccess', { mode: importResult.mode })}
                </Typography>
                {Object.keys(importResult.imported).length === 0 ? (
                  <Typography variant="caption" color="text.secondary">
                    {t('settings.data.importNoMatch')}
                  </Typography>
                ) : (
                  <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.75, mt: 0.5 }}>
                    {Object.entries(importResult.imported).map(([table, count]) => (
                      <Chip
                        key={table}
                        size="small"
                        color="success"
                        variant="outlined"
                        label={`${table}: ${t('settings.data.importRowCount', { count })}`}
                        sx={{ fontFamily: 'monospace', fontSize: '0.72rem' }}
                      />
                    ))}
                  </Box>
                )}
              </Alert>
            )}

            {importError && (
              <Alert severity="error" sx={{ mt: 2 }}>
                {importError}
              </Alert>
            )}
          </Paper>
        </Grid>
      </Grid>
    </Box>
  )
}

function AssetCategorySettings() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  const canEdit = useAuthStore((s) => s.hasPermission('asset:edit'))
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editing, setEditing] = useState<AssetCategory | null>(null)
  const [name, setName] = useState('')
  const [deleteConfirm, setDeleteConfirm] = useState<AssetCategory | null>(null)

  const { data } = useQuery({
    queryKey: ['assets', 'categories'],
    queryFn: () => assetApi.listCategories(),
  })
  const categories = data?.success ? data.data : []

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['assets', 'categories'] })

  const createMutation = useMutation({
    mutationFn: (n: string) => assetApi.createCategory(n),
    onSuccess: () => { toast.success(t('settings.assetCategory.createSuccess')); invalidate(); setDialogOpen(false) },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('settings.assetCategory.createFailed'))),
  })

  const updateMutation = useMutation({
    mutationFn: ({ id, n }: { id: number; n: string }) => assetApi.updateCategory(id, n),
    onSuccess: () => { toast.success(t('settings.assetCategory.updateSuccess')); invalidate(); setDialogOpen(false) },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('settings.assetCategory.updateFailed'))),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => assetApi.deleteCategory(id),
    onSuccess: () => { toast.success(t('settings.assetCategory.deleteSuccess')); invalidate(); setDeleteConfirm(null) },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('settings.assetCategory.deleteFailed2'))),
  })

  const openCreate = () => { setEditing(null); setName(''); setDialogOpen(true) }
  const openEdit = (c: AssetCategory) => { setEditing(c); setName(c.name); setDialogOpen(true) }

  const handleSave = () => {
    if (!name.trim()) { toast.error(t('settings.assetCategory.nameRequired')); return }
    if (editing) { updateMutation.mutate({ id: editing.id, n: name }) }
    else { createMutation.mutate(name) }
  }

  // Batch import
  const [importOpen, setImportOpen] = useState(false)
  const [importRows, setImportRows] = useState<ImportAssetCategoryRow[]>([])
  const [importFileName, setImportFileName] = useState('')
  const [importResult, setImportResult] = useState<ImportAssetCategoryResult | null>(null)
  const [importLoading, setImportLoading] = useState(false)
  const [importOverwrite, setImportOverwrite] = useState(false)

  const openImport = () => {
    setImportRows([]); setImportFileName(''); setImportResult(null); setImportOverwrite(false); setImportOpen(true)
  }

  const handleImportFile = async (file: File) => {
    setImportFileName(file.name)
    setImportResult(null)
    try {
      const { headers, rows: rawRows } = await parseTableFile(file)
      if (!headers.length || !rawRows.length) { toast.error(t('importDialog.toast.emptyFile')); return }
      const rows: ImportAssetCategoryRow[] = rawRows
        .map((r) => ({ name: cleanText(r[headers.indexOf('name')] || '') }))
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
      const res = await assetApi.importCategories(importRows, importOverwrite)
      if (res.success && res.data) {
        setImportResult(res.data)
        invalidate()
      } else {
        toast.error(t('importDialog.toast.failed'))
      }
    } catch (e) {
      toast.error(apiErrorMessage(e, t('importDialog.toast.requestFailed')))
    } finally {
      setImportLoading(false)
    }
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, height: '100%' }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2, flexShrink: 0 }}>
        <Typography variant="h6">{t('settings.assetCategory.configTitle')}</Typography>
        {canEdit && (
          <Box sx={{ display: 'flex', gap: 1 }}>
            <Button variant="outlined" startIcon={<UploadIcon />} onClick={openImport}>{t('common.action.import')}</Button>
            <Button variant="contained" startIcon={<AddIcon />} onClick={openCreate}>{t('settings.assetCategory.addBtn')}</Button>
          </Box>
        )}
      </Box>
      <Paper variant="outlined" sx={{ flex: 1, minHeight: 240, overflow: 'auto' }}>
        {categories.length === 0 ? (
          <Typography variant="body2" color="text.secondary" sx={{ p: 2 }}>{t('settings.assetCategory.empty')}</Typography>
        ) : categories.map((c, i) => (
          <Box key={c.id} sx={{ display: 'flex', alignItems: 'center', px: 2, py: 1.25,
            borderBottom: i < categories.length - 1 ? '1px solid' : 'none', borderColor: 'divider' }}>
            <Typography sx={{ flex: 1 }}>{c.name}</Typography>
            {canEdit && (
              <>
                <IconButton size="small" onClick={() => openEdit(c)}><EditIcon fontSize="small" /></IconButton>
                <IconButton size="small" color="error" onClick={() => setDeleteConfirm(c)}><DeleteIcon fontSize="small" /></IconButton>
              </>
            )}
          </Box>
        ))}
      </Paper>

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="xs" fullWidth>
        <DialogTitle>{editing ? t('settings.assetCategory.dialogEdit') : t('settings.assetCategory.dialogCreate')}</DialogTitle>
        <DialogContent>
          <TextField fullWidth required label={t('settings.assetCategory.categoryLabel')} value={name}
            onChange={e => setName(e.target.value)} sx={{ mt: 1 }}
            onKeyDown={e => e.key === 'Enter' && handleSave()} />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleSave}
            disabled={createMutation.isPending || updateMutation.isPending}>{t('common.action.save')}</Button>
        </DialogActions>
      </Dialog>

      <ConfirmDialog open={!!deleteConfirm} title={t('settings.assetCategory.deleteCategory')}
        message={t('settings.assetCategory.confirmDeleteFull', { name: deleteConfirm?.name })}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)} confirmColor="error" confirmText={t('common.action.delete')}
        loading={deleteMutation.isPending} />

      <ImportDialog<ImportAssetCategoryRow, ImportAssetCategoryResultRow>
        open={importOpen}
        onClose={() => setImportOpen(false)}
        title={t('settings.assetCategory.importTitle')}
        hint={t('settings.assetCategory.importHint')}
        fileName={importFileName}
        onSelectFile={handleImportFile}
        rows={importRows}
        previewColumns={[{ header: t('settings.assetCategory.categoryLabel'), render: (row) => row.name }]}
        overwrite={importOverwrite}
        onOverwriteChange={setImportOverwrite}
        overwriteLabel={t('importDialog.overwrite')}
        result={importResult}
        resultColumns={[{ header: t('settings.assetCategory.categoryLabel'), render: (r) => r.name }]}
        loading={importLoading}
        onSubmit={handleImportSubmit}
        sampleFileName="asset_categories_sample.xlsx"
        sampleColumns={[{ key: 'name', zh: '名称', en: 'Name' }]}
        sampleExampleRow={['笔记本电脑']}
      />
    </Box>
  )
}

function TechStackSettings() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  const canEdit = useAuthStore((s) => s.hasPermission('config:edit'))
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editing, setEditing] = useState<TechStackConfig | null>(null)
  const [name, setName] = useState('')
  const [deleteConfirm, setDeleteConfirm] = useState<TechStackConfig | null>(null)

  const { data } = useQuery({
    queryKey: ['tech-stack-configs'],
    queryFn: () => techStackConfigApi.list(),
  })
  const items = data?.success ? data.data.items : []
  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['tech-stack-configs'] })

  const createMutation = useMutation({
    mutationFn: (n: string) => techStackConfigApi.create(n, items.length),
    onSuccess: () => { toast.success(t('settings.techStack.createSuccess')); invalidate(); setDialogOpen(false) },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('settings.techStack.createFailed'))),
  })
  const updateMutation = useMutation({
    mutationFn: ({ id, n }: { id: number; n: string }) => techStackConfigApi.update(id, { name: n }),
    onSuccess: () => { toast.success(t('settings.techStack.updateSuccess')); invalidate(); setDialogOpen(false) },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('settings.techStack.updateFailed'))),
  })
  const deleteMutation = useMutation({
    mutationFn: (id: number) => techStackConfigApi.delete(id),
    onSuccess: () => { toast.success(t('settings.techStack.deleteSuccess')); invalidate(); setDeleteConfirm(null) },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('settings.techStack.deleteFailed'))),
  })
  const toggleMutation = useMutation({
    mutationFn: ({ id, is_active }: { id: number; is_active: boolean }) => techStackConfigApi.update(id, { is_active }),
    onSuccess: () => invalidate(),
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('settings.techStack.updateFailed'))),
  })

  const openCreate = () => { setEditing(null); setName(''); setDialogOpen(true) }
  const openEdit = (ts: TechStackConfig) => { setEditing(ts); setName(ts.name); setDialogOpen(true) }
  const handleSave = () => {
    if (!name.trim()) { toast.error(t('settings.techStack.nameRequired')); return }
    if (editing) { updateMutation.mutate({ id: editing.id, n: name }) }
    else { createMutation.mutate(name) }
  }

  // Batch import
  const [importOpen, setImportOpen] = useState(false)
  const [importRows, setImportRows] = useState<ImportTechStackRow[]>([])
  const [importFileName, setImportFileName] = useState('')
  const [importResult, setImportResult] = useState<ImportTechStackResult | null>(null)
  const [importLoading, setImportLoading] = useState(false)
  const [importOverwrite, setImportOverwrite] = useState(false)

  const openImport = () => {
    setImportRows([]); setImportFileName(''); setImportResult(null); setImportOverwrite(false); setImportOpen(true)
  }

  const handleImportFile = async (file: File) => {
    setImportFileName(file.name)
    setImportResult(null)
    try {
      const { headers, rows: rawRows } = await parseTableFile(file)
      const nameIdx = headers.indexOf('name')
      const sortIdx = headers.indexOf('sort_order')
      if (!headers.length || !rawRows.length) { toast.error(t('importDialog.toast.emptyFile')); return }
      const rows: ImportTechStackRow[] = rawRows
        .map((r) => {
          const row: ImportTechStackRow = { name: cleanText(r[nameIdx] || '') }
          if (sortIdx >= 0 && r[sortIdx]) row.sort_order = Number(cleanText(r[sortIdx])) || undefined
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
      const res = await techStackConfigApi.import(importRows, importOverwrite)
      if (res.success && res.data) {
        setImportResult(res.data)
        invalidate()
      } else {
        toast.error(t('importDialog.toast.failed'))
      }
    } catch (e) {
      toast.error(apiErrorMessage(e, t('importDialog.toast.requestFailed')))
    } finally {
      setImportLoading(false)
    }
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, height: '100%' }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2, flexShrink: 0 }}>
        <Typography variant="h6">{t('settings.techStack.configTitle')}</Typography>
        {canEdit && (
          <Box sx={{ display: 'flex', gap: 1 }}>
            <Button variant="outlined" startIcon={<UploadIcon />} onClick={openImport}>{t('common.action.import')}</Button>
            <Button variant="contained" startIcon={<AddIcon />} onClick={openCreate}>{t('settings.techStack.addBtn')}</Button>
          </Box>
        )}
      </Box>
      <Paper variant="outlined" sx={{ flex: 1, minHeight: 240, overflow: 'auto' }}>
        {items.length === 0 ? (
          <Typography variant="body2" color="text.secondary" sx={{ p: 2 }}>{t('settings.techStack.empty')}</Typography>
        ) : items.map((ts, i) => (
          <Box key={ts.id} sx={{ display: 'flex', alignItems: 'center', px: 2, py: 1.25,
            borderBottom: i < items.length - 1 ? '1px solid' : 'none', borderColor: 'divider',
            opacity: ts.is_active ? 1 : 0.5 }}>
            <Typography sx={{ flex: 1 }}>{ts.name}</Typography>
            <Chip size="small" label={ts.is_active ? t('common.action.enable') : t('common.action.disable')} color={ts.is_active ? 'success' : 'default'}
              onClick={canEdit ? () => toggleMutation.mutate({ id: ts.id, is_active: !ts.is_active }) : undefined}
              sx={{ cursor: canEdit ? 'pointer' : 'default', mr: 1 }} />
            {canEdit && (
              <>
                <IconButton size="small" onClick={() => openEdit(ts)}><EditIcon fontSize="small" /></IconButton>
                <IconButton size="small" color="error" onClick={() => setDeleteConfirm(ts)}><DeleteIcon fontSize="small" /></IconButton>
              </>
            )}
          </Box>
        ))}
      </Paper>

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="xs" fullWidth>
        <DialogTitle>{editing ? t('settings.techStack.dialogEdit') : t('settings.techStack.dialogCreate')}</DialogTitle>
        <DialogContent>
          <TextField fullWidth required label={t('settings.techStack.nameLabel')} value={name}
            onChange={e => setName(e.target.value)} sx={{ mt: 1 }}
            onKeyDown={e => e.key === 'Enter' && handleSave()} />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleSave}
            disabled={createMutation.isPending || updateMutation.isPending}>{t('common.action.save')}</Button>
        </DialogActions>
      </Dialog>

      <ConfirmDialog open={!!deleteConfirm} title={t('settings.techStack.dialogEdit')}
        message={t('settings.techStack.confirmDelete', { name: deleteConfirm?.name })}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)} confirmColor="error" confirmText={t('common.action.delete')}
        loading={deleteMutation.isPending} />

      <ImportDialog<ImportTechStackRow, ImportTechStackResultRow>
        open={importOpen}
        onClose={() => setImportOpen(false)}
        title={t('settings.techStack.importTitle')}
        hint={t('settings.techStack.importHint')}
        fileName={importFileName}
        onSelectFile={handleImportFile}
        rows={importRows}
        previewColumns={[{ header: t('settings.techStack.nameLabel'), render: (row) => row.name }]}
        overwrite={importOverwrite}
        onOverwriteChange={setImportOverwrite}
        overwriteLabel={t('importDialog.overwrite')}
        result={importResult}
        resultColumns={[{ header: t('settings.techStack.nameLabel'), render: (r) => r.name }]}
        loading={importLoading}
        onSubmit={handleImportSubmit}
        sampleFileName="tech_stacks_sample.xlsx"
        sampleColumns={[
          { key: 'name', zh: '名称', en: 'Name' },
          { key: 'sort_order', zh: '排序', en: 'Order' },
        ]}
        sampleExampleRow={['React', '1']}
      />
    </Box>
  )
}

function WeComBindSettings() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()

  const { data: profileData, isLoading } = useQuery({
    queryKey: ['me', 'profile'],
    queryFn: () => meApi.getProfile(),
  })

  const profile = profileData?.data
  const isBound = !!profile?.wecom_user_id

  const unbindMutation = useMutation({
    mutationFn: () => meApi.unbindWecom(),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['me', 'profile'] })
      toast.success(t('settings.wecomBind.unbindSuccess'))
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('settings.wecomBind.unbindFailed'))),
  })

  const handleBind = async () => {
    try {
      const redirectUri = `${window.location.origin}/wecom-bind-callback`
      const resp = isInWeComClient()
        ? await authApi.getWeComOAuthUrl(redirectUri, 'bind')
        : await authApi.getWeComQRUrl(redirectUri)
      if (resp.success && resp.data.url) {
        window.location.href = resp.data.url
      } else {
        toast.error(t('settings.wecomBind.notConfigured'))
      }
    } catch {
      toast.error(t('settings.wecomBind.notConfigured'))
    }
  }

  return (
    <Box>
      <Typography variant="h6" sx={{ mb: 3 }}>
        {t('settings.wecomBind.title')}
      </Typography>

      {isLoading ? (
        <Typography color="text.secondary">{t('common.message.loading')}</Typography>
      ) : isBound ? (
        <Paper variant="outlined" sx={{ p: 3 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
            <Box>
              <Typography variant="body2" color="text.secondary" sx={{ mb: 0.5 }}>
                {t('settings.wecomBind.boundAs')}
              </Typography>
              <Chip label={profile?.wecom_user_id} color="success" size="small" />
            </Box>
            <Button
              variant="outlined"
              color="error"
              size="small"
              onClick={() => unbindMutation.mutate()}
              disabled={unbindMutation.isPending}
            >
              {t('settings.wecomBind.unbind')}
            </Button>
          </Box>
          <Typography variant="body2" color="text.secondary" sx={{ mt: 2 }}>
            {t('settings.wecomBind.boundHint')}
          </Typography>
        </Paper>
      ) : (
        <Paper variant="outlined" sx={{ p: 3 }}>
          <Typography variant="body2" sx={{ mb: 2 }}>
            {t('settings.wecomBind.unboundHint')}
          </Typography>
          <Button variant="contained" onClick={handleBind}>
            {t('settings.wecomBind.bind')}
          </Button>
        </Paper>
      )}
    </Box>
  )
}

function PasskeySettings() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [nameDialogOpen, setNameDialogOpen] = useState(false)
  const [passkeyName, setPasskeyName] = useState('')
  const [deleteConfirm, setDeleteConfirm] = useState<number | null>(null)

  const { data, isLoading } = useQuery({
    queryKey: ['passkeys'],
    queryFn: () => passkeyApi.list(),
  })
  const passkeys = data?.success ? data.data : []

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['passkeys'] })

  const addMutation = useMutation({
    mutationFn: async (name: string) => {
      const beginRes = await passkeyApi.registerBegin()
      if (!beginRes.success) throw new Error('Failed to begin registration')

      const options = prepareCreationOptions(beginRes.data as Record<string, unknown>)
      const cred = await navigator.credentials.create(options) as PublicKeyCredential | null
      if (!cred) throw new Error('Registration cancelled')

      const serialized = serializeCredential(cred)
      return passkeyApi.registerFinish(serialized, name)
    },
    onSuccess: () => { toast.success(t('settings.passkey.addSuccess')); invalidate(); setNameDialogOpen(false) },
    onError: (err: unknown) => toast.error(apiErrorMessage(err, t('settings.passkey.addFailed'))),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => passkeyApi.delete(id),
    onSuccess: () => { toast.success(t('settings.passkey.deleteSuccess')); invalidate(); setDeleteConfirm(null) },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('settings.passkey.deleteFailed'))),
  })

  const handleAdd = () => { setPasskeyName(''); setNameDialogOpen(true) }
  const handleConfirmAdd = () => {
    if (addMutation.isPending) return
    addMutation.mutate(passkeyName || 'My Passkey')
  }

  return (
    <Box sx={{ maxWidth: 600 }}>
      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: 2 }}>
        <Typography variant="h6" sx={{ display: 'flex', alignItems: 'center' }}>
          {t('settings.passkey.title')}
          {!isLoading && passkeys.length === 1 && <InfoHint title={t('settings.passkey.addSecondDevice')} />}
        </Typography>
        <Button variant="contained" startIcon={<AddIcon />} onClick={handleAdd} disabled={!window.PublicKeyCredential}>
          {t('settings.passkey.add')}
        </Button>
      </Box>
      {!window.PublicKeyCredential && (
        <Typography variant="body2" color="warning.main" sx={{ mb: 2 }}>
          {t('settings.passkey.notSupported')}
        </Typography>
      )}
      {/* With a single Passkey, losing that device locks the account out. */}
      {isLoading ? (
        <Typography variant="body2" color="text.secondary">{t('common.message.loading')}</Typography>
      ) : passkeys.length === 0 ? (
        <Typography variant="body2" color="text.secondary">{t('settings.passkey.empty')}</Typography>
      ) : (
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>{t('settings.passkey.name')}</TableCell>
              <TableCell>{t('settings.passkey.addedAt')}</TableCell>
              <TableCell>{t('settings.passkey.lastUsed')}</TableCell>
              <TableCell align="right">{t('common.label.actions')}</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {passkeys.map((pk) => (
              <TableRow key={pk.id}>
                <TableCell>{pk.name}</TableCell>
                <TableCell>{new Date(pk.created_at).toLocaleDateString()}</TableCell>
                <TableCell>{pk.last_used_at ? new Date(pk.last_used_at).toLocaleDateString() : '—'}</TableCell>
                <TableCell align="right">
                  <Tooltip title={t('common.action.delete')}>
                    <IconButton size="small" color="error" onClick={() => setDeleteConfirm(pk.id)}>
                      <DeleteIcon fontSize="small" />
                    </IconButton>
                  </Tooltip>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}

      {/* Name dialog for new passkey */}
      <Dialog open={nameDialogOpen} onClose={() => setNameDialogOpen(false)} maxWidth="xs" fullWidth>
        <DialogTitle>{t('settings.passkey.nameDialogTitle')}</DialogTitle>
        <DialogContent>
          <TextField
            autoFocus fullWidth
            label={t('settings.passkey.namePlaceholder')}
            value={passkeyName}
            onChange={(e) => setPasskeyName(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter') handleConfirmAdd() }}
            sx={{ mt: 1 }}
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setNameDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleConfirmAdd} disabled={addMutation.isPending}>
            {addMutation.isPending ? t('common.action.saving') : t('settings.passkey.register')}
          </Button>
        </DialogActions>
      </Dialog>

      <ConfirmDialog
        open={deleteConfirm !== null}
        title={t('settings.passkey.deleteTitle')}
        message={t('settings.passkey.deleteConfirm')}        onConfirm={() => deleteConfirm !== null && deleteMutation.mutate(deleteConfirm)}
        onCancel={() => setDeleteConfirm(null)}
      />
    </Box>
  )
}
