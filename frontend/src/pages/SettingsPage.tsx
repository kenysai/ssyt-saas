import { Card, CardContent, Box, TextField, Button, Switch, FormControlLabel, Select, MenuItem, InputLabel, FormControl, Divider, Typography, Grid, IconButton, Dialog, DialogTitle, DialogContent, DialogActions, Chip, Paper, List, ListItemButton, ListItemText } from '@mui/material'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon, DragIndicator as DragIndicatorIcon, Upload as UploadIcon } from '@mui/icons-material'
import { DepartmentSettings } from '@/modules/organization/pages/DepartmentSettings'
import { ClientListPage } from '@/modules/project/pages/ClientListPage'
import { RoleManagement } from '@/modules/user/components/RoleManagement'
import { UserListPage } from '@/modules/user/pages/UserListPage'
import { positionConfigApi, type PositionConfig, type ReorderItem, type ImportPositionRow, type ImportPositionResult, type ImportPositionResultRow } from '@/modules/position_config/api'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useToast, ConfirmDialog, ImportDialog } from '@/components'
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
import { assetApi, AssetCategory, type ImportAssetCategoryRow, type ImportAssetCategoryResult, type ImportAssetCategoryResultRow } from '@/modules/asset/api'
import { techStackConfigApi, type TechStackConfig, type ImportTechStackRow, type ImportTechStackResult, type ImportTechStackResultRow } from '@/modules/tech_stack_config/api'

type NavItem = { key: string; label: string; adminOnly?: boolean }
type NavGroup = { header: string; items: NavItem[] }

export function SettingsPage() {
  const [activeItem, setActiveItem] = useState('general')
  const { user } = useAuthStore()
  const { t } = useTranslation()
  const isAdmin = user?.roles?.includes('admin') ?? false

  const NAV_GROUPS: NavGroup[] = [
    {
      header: t('settings.nav.generalGroup'),
      items: [
        { key: 'general', label: t('settings.general.title') },
        { key: 'security', label: t('settings.security.title') },
      ],
    },
    {
      header: t('settings.nav.usersGroup'),
      items: [
        { key: 'users', label: t('settings.nav.userList') },
        { key: 'roles', label: t('settings.nav.roleList') },
      ],
    },
    {
      header: t('settings.nav.wecomGroup'),
      items: [
        { key: 'wecom', label: t('settings.nav.wecom') },
        { key: 'notifications', label: t('settings.nav.notifications') },
        { key: 'data', label: t('settings.nav.data'), adminOnly: true },
      ],
    },
    {
      header: t('settings.nav.dataDict'),
      items: [
        { key: 'departments', label: t('nav.departments') },
        { key: 'positions', label: t('settings.nav.position') },
        { key: 'clients', label: t('settings.nav.clients') },
        { key: 'asset-categories', label: t('settings.nav.assetCategory') },
        { key: 'tech-stacks', label: t('settings.nav.techStack') },
      ],
    },
  ]

  const renderContent = () => {
    switch (activeItem) {
      case 'users': return <UserListPage embedded />
      case 'general': return <GeneralSettings />
      case 'roles': return <RoleManagement />
      case 'security': return <SecuritySettings />
      case 'wecom': return <WeComSettings />
      case 'notifications': return <NotificationSettings />
      case 'data': return isAdmin ? <DataManagement /> : null
      case 'departments': return <DepartmentSettings />
      case 'positions': return <PositionConfigSettings />
      case 'clients': return <ClientListPage embedded />
      case 'asset-categories': return <AssetCategorySettings />
      case 'tech-stacks': return <TechStackSettings />
      default: return null
    }
  }

  return (
    <Card>
      <CardContent>
        <Typography variant="h5" sx={{ mb: 2 }}>
          {t('settings.nav.general')}
        </Typography>
        <Box sx={{ display: 'flex', gap: 3 }}>
          {/* Left nav */}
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
                  {group.items
                    .filter((item) => !item.adminOnly || isAdmin)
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
          <Box sx={{ flex: 1, minWidth: 0 }}>
            {renderContent()}
          </Box>
        </Box>
      </CardContent>
    </Card>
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
        <Grid size={{ xs: 12, sm: 6 }}>
          <FormControl fullWidth>
            <InputLabel>{t('settings.general.dateFormat')}</InputLabel>
            <Select defaultValue="YYYY-MM-DD" label={t('settings.general.dateFormat')}>
              <MenuItem value="YYYY-MM-DD">YYYY-MM-DD</MenuItem>
              <MenuItem value="DD/MM/YYYY">DD/MM/YYYY</MenuItem>
              <MenuItem value="MM/DD/YYYY">MM/DD/YYYY</MenuItem>
            </Select>
          </FormControl>
        </Grid>
      </Grid>
      <Box sx={{ mt: 3, pt: 2, borderTop: '1px solid', borderColor: 'divider' }}>
        <Typography variant="body2" color="text.secondary">{t('settings.version.title')}</Typography>
        <Typography variant="body1" sx={{ mt: 0.5, fontFamily: 'monospace' }}>v0.1.0</Typography>
      </Box>
    </Box>
  )
}

function WeComSettings() {
  const { t } = useTranslation()
  return (
    <Box sx={{ maxWidth: 600 }}>
      <Typography variant="h6" sx={{ mb: 2 }}>
        {t('settings.wecom.configTitle')}
      </Typography>
      <Grid container spacing={3}>
        <Grid size={{ xs: 12 }}>
          <TextField fullWidth label={t('settings.wecom.corpId')} placeholder={t('settings.wecom.corpIdPlaceholder')} />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <TextField fullWidth label={t('settings.wecom.agentId')} placeholder={t('settings.wecom.agentIdPlaceholder')} />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <TextField fullWidth label="Secret" type="password" placeholder={t('settings.wecom.secretPlaceholder')} />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <TextField fullWidth label="Token" placeholder={t('settings.wecom.callbackTokenPlaceholder')} />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <TextField fullWidth label="Encoding AES Key" type="password" placeholder={t('settings.wecom.callbackKeyPlaceholder')} />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <Button variant="contained">{t('settings.wecom.save')}</Button>
        </Grid>
      </Grid>

      <Divider sx={{ my: 4 }} />

      <Typography variant="h6" sx={{ mb: 2 }}>
        {t('settings.wecom.featuresTitle')}
      </Typography>
      <Grid container spacing={2}>
        <Grid size={{ xs: 12 }}>
          <FormControlLabel control={<Switch defaultChecked />} label={t('settings.wecom.enableLogin')} />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <FormControlLabel control={<Switch defaultChecked />} label={t('settings.wecom.enableOrgSync')} />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <FormControlLabel control={<Switch defaultChecked />} label={t('settings.wecom.enableApproval')} />
        </Grid>
      </Grid>
    </Box>
  )
}

function NotificationSettings() {
  const { t } = useTranslation()
  return (
    <Box sx={{ maxWidth: 600 }}>
      <Typography variant="h6" sx={{ mb: 2 }}>
        {t('settings.notifications.emailTitle')}
      </Typography>
      <Grid container spacing={3}>
        <Grid size={{ xs: 12 }}>
          <FormControlLabel control={<Switch />} label={t('settings.notifications.enableEmail')} />
        </Grid>
        <Grid size={{ xs: 12, sm: 8 }}>
          <TextField fullWidth label={t('settings.notifications.smtpServer')} placeholder="smtp.example.com" />
        </Grid>
        <Grid size={{ xs: 12, sm: 4 }}>
          <TextField fullWidth label={t('settings.notifications.smtpPort')} type="number" placeholder="587" />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <TextField fullWidth label={t('settings.notifications.smtpUser')} placeholder={t('settings.notifications.smtpUserPlaceholder')} />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <TextField fullWidth label={t('settings.notifications.smtpPassword')} type="password" placeholder={t('settings.notifications.smtpPasswordPlaceholder')} />
        </Grid>
      </Grid>

      <Divider sx={{ my: 4 }} />

      <Typography variant="h6" sx={{ mb: 2 }}>
        {t('settings.notifications.wecomTitle')}
      </Typography>
      <Grid container spacing={3}>
        <Grid size={{ xs: 12 }}>
          <FormControlLabel control={<Switch defaultChecked />} label={t('settings.notifications.enableWecom')} />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <FormControl fullWidth>
            <InputLabel>{t('settings.notifications.notifTypes')}</InputLabel>
            <Select multiple defaultValue={['project_update', 'allocation_change']} label={t('settings.notifications.notifTypes')}>
              <MenuItem value="project_update">{t('settings.notifications.projectUpdate')}</MenuItem>
              <MenuItem value="allocation_change">{t('settings.notifications.allocationChange')}</MenuItem>
              <MenuItem value="approval_request">{t('settings.notifications.approvalRequest')}</MenuItem>
              <MenuItem value="hr_update">{t('settings.notifications.hrUpdate')}</MenuItem>
            </Select>
          </FormControl>
        </Grid>
        <Grid size={{ xs: 12 }}>
          <Button variant="contained">{t('settings.notifications.save')}</Button>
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
    onError: () => toast.error(t('settings.position.createFailed')),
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
    onError: () => toast.error(t('settings.position.updateFailed')),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => positionConfigApi.delete(id),
    onSuccess: () => {
      toast.success(t('settings.position.deleteSuccess'))
      queryClient.invalidateQueries({ queryKey: ['position-configs'] })
      setDeleteConfirm(null)
    },
    onError: () => toast.error(t('settings.position.deleteFailed2')),
  })

  const reorderMutation = useMutation({
    mutationFn: (items: ReorderItem[]) => positionConfigApi.reorder(items),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['position-configs'] })
    },
    onError: () => toast.error(t('settings.position.reorderFailed')),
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
    } catch {
      toast.error(t('importDialog.toast.requestFailed'))
    } finally {
      setImportLoading(false)
    }
  }

  return (
    <Box>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
        <Typography variant="h6">{t('settings.position.configTitle')}</Typography>
        <Box sx={{ display: 'flex', gap: 1 }}>
          <Button variant="outlined" startIcon={<UploadIcon />} onClick={openImport}>{t('common.action.import')}</Button>
          <Button variant="contained" startIcon={<AddIcon />} onClick={() => handleOpenDialog()}>
            {t('settings.position.dialogCreate')}
          </Button>
        </Box>
      </Box>

      <Paper variant="outlined" sx={{ p: 2 }}>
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
  onEdit: (config: PositionConfig) => void
  onDelete: (config: PositionConfig) => void
}

function SortablePositionItem({ config, categoryLabels, onEdit, onDelete }: SortablePositionItemProps) {
  const { t } = useTranslation()
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: String(config.id) })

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
        <IconButton
          {...attributes}
          {...listeners}
          size="small"
          sx={{ cursor: 'grab' }}
        >
          <DragIndicatorIcon fontSize="small" />
        </IconButton>

        {/* 岗位信息 */}
        <Typography sx={{ fontWeight: 500 }}>{config.name}</Typography>
        <Chip size="small" label={categoryLabels[config.category] || config.category} />
        <Chip size="small" label={config.is_active ? t('common.action.enable') : t('common.action.disable')} color={config.is_active ? 'success' : 'default'} />

        {/* 操作按钮 */}
        <Box sx={{ ml: 'auto', display: 'flex', gap: 0.5 }}>
          <IconButton size="small" onClick={() => onEdit(config)}>
            <EditIcon fontSize="small" />
          </IconButton>
          <IconButton size="small" color="error" onClick={() => onDelete(config)}>
            <DeleteIcon fontSize="small" />
          </IconButton>
        </Box>
      </Box>
    </Box>
  )
}
function SecuritySettings() {
  const { t } = useTranslation()
  return (
    <Box sx={{ maxWidth: 600 }}>
      <Typography variant="h6" sx={{ mb: 2 }}>
        {t('settings.security.authTitle')}
      </Typography>
      <Grid container spacing={3}>
        <Grid size={{ xs: 12, sm: 6 }}>
          <TextField fullWidth label={t('settings.security.sessionTimeout')} type="number" placeholder="60" />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <FormControlLabel control={<Switch />} label={t('settings.security.enable2fa')} />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <FormControlLabel control={<Switch defaultChecked />} label={t('settings.security.allowMockLogin')} />
        </Grid>
      </Grid>

      <Divider sx={{ my: 4 }} />

      <Typography variant="h6" sx={{ mb: 2 }}>
        {t('settings.security.policyTitle')}
      </Typography>
      <Grid container spacing={3}>
        <Grid size={{ xs: 12, sm: 6 }}>
          <TextField fullWidth label={t('settings.security.minLength')} type="number" placeholder="8" />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <FormControlLabel control={<Switch />} label={t('settings.security.requireSpecialChar')} />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <TextField fullWidth label={t('settings.security.expiryDays')} type="number" placeholder="90" />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <Button variant="contained">{t('settings.security.saveBtn')}</Button>
        </Grid>
      </Grid>
    </Box>
  )
}

function DataManagement() {
  const [importing, setImporting] = useState(false)
  const [exporting, setExporting] = useState(false)
  const [overwrite, setOverwrite] = useState(false)
  const [importResult, setImportResult] = useState<Record<string, number> | null>(null)
  const [importError, setImportError] = useState<string | null>(null)
  const [exportError, setExportError] = useState<string | null>(null)
  const { t } = useTranslation()

  const handleExport = async () => {
    setExporting(true)
    setExportError(null)
    try {
      const res = await apiClient.get('/api/admin/export')
      const blob = new Blob([JSON.stringify(res, null, 2)], { type: 'application/json' })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = 'dgt_export.json'
      a.click()
      URL.revokeObjectURL(url)
    } catch (err: any) {
      setExportError(err?.response?.data?.error?.message ?? err?.message ?? t('settings.data.exportFailed'))
    } finally {
      setExporting(false)
    }
  }

  const handleImport = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return
    e.target.value = ''

    const reader = new FileReader()
    reader.onload = async (ev) => {
      setImportResult(null)
      setImportError(null)
      setImporting(true)
      try {
        const parsed = JSON.parse(ev.target?.result as string)
        const data = parsed.data ?? parsed
        const res = await apiClient.post('/api/admin/import', { data, overwrite })
        setImportResult((res as any)?.data?.imported ?? {})
      } catch (err: any) {
        setImportError(err?.response?.data?.message ?? err?.message ?? t('settings.data.importFailed'))
      } finally {
        setImporting(false)
      }
    }
    reader.readAsText(file)
  }

  return (
    <Box sx={{ maxWidth: 600 }}>
      <Typography variant="h6" sx={{ mb: 2 }}>{t('settings.data.exportTitle')}</Typography>
      <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
        {t('settings.data.exportDesc')}
      </Typography>
      <Button variant="contained" onClick={handleExport} disabled={exporting}>
        {exporting ? t('settings.data.exportingBtn') : t('settings.data.exportBtn')}
      </Button>
      {exportError && (
        <Typography variant="body2" color="error" sx={{ mt: 1 }}>{exportError}</Typography>
      )}

      <Divider sx={{ my: 4 }} />

      <Typography variant="h6" sx={{ mb: 2 }}>{t('settings.data.importTitle')}</Typography>
      <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
        {t('settings.data.importDesc')}
      </Typography>
      <FormControlLabel
        control={<Switch checked={overwrite} onChange={(e) => setOverwrite(e.target.checked)} color="warning" />}
        label={t('settings.data.overwriteLabel')}
        sx={{ mb: 2, display: 'block' }}
      />
      <Button variant="outlined" component="label" disabled={importing}>
        {importing ? t('settings.data.importingBtn') : t('settings.data.importBtn')}
        <input type="file" accept=".json" hidden onChange={handleImport} />
      </Button>

      {importResult && (
        <Box sx={{ mt: 2 }}>
          <Typography variant="body2" color="success.main" sx={{ mb: 1 }}>{t('settings.data.importSuccess')}</Typography>
          {Object.entries(importResult).map(([table, count]) => (
            <Typography key={table} variant="body2">{table}: {count} {t('settings.data.importRowCount', { count }).replace(/^\d+ /, '')}</Typography>
          ))}
        </Box>
      )}
      {importError && (
        <Typography variant="body2" color="error" sx={{ mt: 2 }}>{importError}</Typography>
      )}
    </Box>
  )
}

function AssetCategorySettings() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editing, setEditing] = useState<AssetCategory | null>(null)
  const [name, setName] = useState('')
  const [deleteConfirm, setDeleteConfirm] = useState<AssetCategory | null>(null)

  const { data } = useQuery({
    queryKey: ['asset-categories'],
    queryFn: () => assetApi.listCategories(),
  })
  const categories = data?.success ? data.data : []

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['asset-categories'] })

  const createMutation = useMutation({
    mutationFn: (n: string) => assetApi.createCategory(n),
    onSuccess: () => { toast.success(t('settings.assetCategory.createSuccess')); invalidate(); setDialogOpen(false) },
    onError: () => toast.error(t('settings.assetCategory.createFailed')),
  })

  const updateMutation = useMutation({
    mutationFn: ({ id, n }: { id: number; n: string }) => assetApi.updateCategory(id, n),
    onSuccess: () => { toast.success(t('settings.assetCategory.updateSuccess')); invalidate(); setDialogOpen(false) },
    onError: () => toast.error(t('settings.assetCategory.updateFailed')),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => assetApi.deleteCategory(id),
    onSuccess: () => { toast.success(t('settings.assetCategory.deleteSuccess')); invalidate(); setDeleteConfirm(null) },
    onError: () => toast.error(t('settings.assetCategory.deleteFailed2')),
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
    } catch {
      toast.error(t('importDialog.toast.requestFailed'))
    } finally {
      setImportLoading(false)
    }
  }

  return (
    <Box>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
        <Typography variant="h6">{t('settings.assetCategory.configTitle')}</Typography>
        <Box sx={{ display: 'flex', gap: 1 }}>
          <Button variant="outlined" startIcon={<UploadIcon />} onClick={openImport}>{t('common.action.import')}</Button>
          <Button variant="contained" startIcon={<AddIcon />} onClick={openCreate}>{t('settings.assetCategory.addBtn')}</Button>
        </Box>
      </Box>
      <Paper variant="outlined">
        {categories.length === 0 ? (
          <Typography variant="body2" color="text.secondary" sx={{ p: 2 }}>{t('settings.assetCategory.empty')}</Typography>
        ) : categories.map((c, i) => (
          <Box key={c.id} sx={{ display: 'flex', alignItems: 'center', px: 2, py: 1.25,
            borderBottom: i < categories.length - 1 ? '1px solid' : 'none', borderColor: 'divider' }}>
            <Typography sx={{ flex: 1 }}>{c.name}</Typography>
            <IconButton size="small" onClick={() => openEdit(c)}><EditIcon fontSize="small" /></IconButton>
            <IconButton size="small" color="error" onClick={() => setDeleteConfirm(c)}><DeleteIcon fontSize="small" /></IconButton>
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
    onError: () => toast.error(t('settings.techStack.createFailed')),
  })
  const updateMutation = useMutation({
    mutationFn: ({ id, n }: { id: number; n: string }) => techStackConfigApi.update(id, { name: n }),
    onSuccess: () => { toast.success(t('settings.techStack.updateSuccess')); invalidate(); setDialogOpen(false) },
    onError: () => toast.error(t('settings.techStack.updateFailed')),
  })
  const deleteMutation = useMutation({
    mutationFn: (id: number) => techStackConfigApi.delete(id),
    onSuccess: () => { toast.success(t('settings.techStack.deleteSuccess')); invalidate(); setDeleteConfirm(null) },
    onError: () => toast.error(t('settings.techStack.deleteFailed')),
  })
  const toggleMutation = useMutation({
    mutationFn: ({ id, is_active }: { id: number; is_active: boolean }) => techStackConfigApi.update(id, { is_active }),
    onSuccess: () => invalidate(),
    onError: () => toast.error(t('settings.techStack.updateFailed')),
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
    } catch {
      toast.error(t('importDialog.toast.requestFailed'))
    } finally {
      setImportLoading(false)
    }
  }

  return (
    <Box>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
        <Typography variant="h6">{t('settings.techStack.configTitle')}</Typography>
        <Box sx={{ display: 'flex', gap: 1 }}>
          <Button variant="outlined" startIcon={<UploadIcon />} onClick={openImport}>{t('common.action.import')}</Button>
          <Button variant="contained" startIcon={<AddIcon />} onClick={openCreate}>{t('settings.techStack.addBtn')}</Button>
        </Box>
      </Box>
      <Paper variant="outlined">
        {items.length === 0 ? (
          <Typography variant="body2" color="text.secondary" sx={{ p: 2 }}>{t('settings.techStack.empty')}</Typography>
        ) : items.map((ts, i) => (
          <Box key={ts.id} sx={{ display: 'flex', alignItems: 'center', px: 2, py: 1.25,
            borderBottom: i < items.length - 1 ? '1px solid' : 'none', borderColor: 'divider',
            opacity: ts.is_active ? 1 : 0.5 }}>
            <Typography sx={{ flex: 1 }}>{ts.name}</Typography>
            <Chip size="small" label={ts.is_active ? t('common.action.enable') : t('common.action.disable')} color={ts.is_active ? 'success' : 'default'}
              onClick={() => toggleMutation.mutate({ id: ts.id, is_active: !ts.is_active })}
              sx={{ cursor: 'pointer', mr: 1 }} />
            <IconButton size="small" onClick={() => openEdit(ts)}><EditIcon fontSize="small" /></IconButton>
            <IconButton size="small" color="error" onClick={() => setDeleteConfirm(ts)}><DeleteIcon fontSize="small" /></IconButton>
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
