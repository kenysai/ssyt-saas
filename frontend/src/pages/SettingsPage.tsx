import { Card, CardContent, Box, TextField, Button, Switch, FormControlLabel, Select, MenuItem, InputLabel, FormControl, Divider, Typography, Grid, IconButton, Dialog, DialogTitle, DialogContent, DialogActions, Chip, Paper, List, ListItemButton, ListItemText } from '@mui/material'
import { useState } from 'react'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon, DragIndicator as DragIndicatorIcon } from '@mui/icons-material'
import { DepartmentSettings } from '@/modules/organization/pages/DepartmentSettings'
import { ClientListPage } from '@/modules/project/pages/ClientListPage'
import { RoleManagement } from '@/modules/user/components/RoleManagement'
import { positionConfigApi, type PositionConfig, type ReorderItem } from '@/modules/position_config/api'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useToast, ConfirmDialog } from '@/components'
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
import { assetApi, AssetCategory } from '@/modules/asset/api'

type NavItem = { key: string; label: string; adminOnly?: boolean }
type NavGroup = { header: string; items: NavItem[] }

const NAV_GROUPS: NavGroup[] = [
  {
    header: '系统设置',
    items: [
      { key: 'general', label: '通用设置' },
      { key: 'roles', label: '角色管理' },
      { key: 'security', label: '安全设置' },
    ],
  },
  {
    header: '环境配置',
    items: [
      { key: 'wecom', label: '企微集成' },
      { key: 'notifications', label: '通知设置' },
      { key: 'data', label: '数据管理', adminOnly: true },
    ],
  },
  {
    header: '数据字典',
    items: [
      { key: 'departments', label: '组织架构' },
      { key: 'positions', label: '岗位管理' },
      { key: 'clients', label: '客户管理' },
      { key: 'asset-categories', label: '资产分类' },
    ],
  },
]

export function SettingsPage() {
  const [activeItem, setActiveItem] = useState('general')
  const { user } = useAuthStore()
  const isAdmin = user?.roles?.includes('admin') ?? false

  const renderContent = () => {
    switch (activeItem) {
      case 'general': return <GeneralSettings />
      case 'roles': return <RoleManagement />
      case 'security': return <SecuritySettings />
      case 'wecom': return <WeComSettings />
      case 'notifications': return <NotificationSettings />
      case 'data': return isAdmin ? <DataManagement /> : null
      case 'departments': return <DepartmentSettings />
      case 'positions': return <PositionConfigSettings />
      case 'clients': return <ClientListPage />
      case 'asset-categories': return <AssetCategorySettings />
      default: return null
    }
  }

  return (
    <Card>
      <CardContent>
        <Typography variant="h5" sx={{ mb: 2 }}>
          系统设置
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
          <Box sx={{ flex: 1 }}>
            {renderContent()}
          </Box>
        </Box>
      </CardContent>
    </Card>
  )
}

function GeneralSettings() {
  return (
    <Box sx={{ maxWidth: 600 }}>
      <Grid container spacing={3}>
        <Grid size={{ xs: 12 }}>
          <TextField fullWidth label="公司名称" placeholder="请输入公司名称" />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <FormControl fullWidth>
            <InputLabel>默认语言</InputLabel>
            <Select defaultValue="zh" label="默认语言">
              <MenuItem value="en">English</MenuItem>
              <MenuItem value="zh">中文</MenuItem>
            </Select>
          </FormControl>
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <FormControl fullWidth>
            <InputLabel>日期格式</InputLabel>
            <Select defaultValue="YYYY-MM-DD" label="日期格式">
              <MenuItem value="YYYY-MM-DD">YYYY-MM-DD</MenuItem>
              <MenuItem value="DD/MM/YYYY">DD/MM/YYYY</MenuItem>
              <MenuItem value="MM/DD/YYYY">MM/DD/YYYY</MenuItem>
            </Select>
          </FormControl>
        </Grid>
        <Grid size={{ xs: 12 }}>
          <Button variant="contained">保存设置</Button>
        </Grid>
      </Grid>
      <Box sx={{ mt: 3, pt: 2, borderTop: '1px solid', borderColor: 'divider' }}>
        <Typography variant="body2" color="text.secondary">系统版本</Typography>
        <Typography variant="body1" sx={{ mt: 0.5, fontFamily: 'monospace' }}>v0.1.0</Typography>
      </Box>
    </Box>
  )
}

function WeComSettings() {
  return (
    <Box sx={{ maxWidth: 600 }}>
      <Typography variant="h6" sx={{ mb: 2 }}>
        企微配置
      </Typography>
      <Grid container spacing={3}>
        <Grid size={{ xs: 12 }}>
          <TextField fullWidth label="企业ID" placeholder="请输入企微企业ID" />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <TextField fullWidth label="应用ID" placeholder="请输入企微应用ID" />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <TextField fullWidth label="Secret" type="password" placeholder="请输入企微Secret" />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <TextField fullWidth label="Token（回调用）" placeholder="请输入回调Token" />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <TextField fullWidth label="Encoding AES Key" type="password" placeholder="请输入Encoding AES Key" />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <Button variant="contained">保存企微配置</Button>
        </Grid>
      </Grid>

      <Divider sx={{ my: 4 }} />

      <Typography variant="h6" sx={{ mb: 2 }}>
        企微功能
      </Typography>
      <Grid container spacing={2}>
        <Grid size={{ xs: 12 }}>
          <FormControlLabel control={<Switch defaultChecked />} label="启用企微登录" />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <FormControlLabel control={<Switch defaultChecked />} label="启用组织架构同步" />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <FormControlLabel control={<Switch defaultChecked />} label="启用审批集成" />
        </Grid>
      </Grid>
    </Box>
  )
}

function NotificationSettings() {
  return (
    <Box sx={{ maxWidth: 600 }}>
      <Typography variant="h6" sx={{ mb: 2 }}>
        邮件通知
      </Typography>
      <Grid container spacing={3}>
        <Grid size={{ xs: 12 }}>
          <FormControlLabel control={<Switch />} label="启用邮件通知" />
        </Grid>
        <Grid size={{ xs: 12, sm: 8 }}>
          <TextField fullWidth label="SMTP服务器" placeholder="smtp.example.com" />
        </Grid>
        <Grid size={{ xs: 12, sm: 4 }}>
          <TextField fullWidth label="SMTP端口" type="number" placeholder="587" />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <TextField fullWidth label="SMTP用户名" placeholder="请输入SMTP用户名" />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <TextField fullWidth label="SMTP密码" type="password" placeholder="请输入SMTP密码" />
        </Grid>
      </Grid>

      <Divider sx={{ my: 4 }} />

      <Typography variant="h6" sx={{ mb: 2 }}>
        企微通知
      </Typography>
      <Grid container spacing={3}>
        <Grid size={{ xs: 12 }}>
          <FormControlLabel control={<Switch defaultChecked />} label="启用企微通知" />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <FormControl fullWidth>
            <InputLabel>通知类型</InputLabel>
            <Select multiple defaultValue={['project_update', 'allocation_change']} label="通知类型">
              <MenuItem value="project_update">项目更新</MenuItem>
              <MenuItem value="allocation_change">分配变更</MenuItem>
              <MenuItem value="approval_request">审批请求</MenuItem>
              <MenuItem value="hr_update">人事更新</MenuItem>
            </Select>
          </FormControl>
        </Grid>
        <Grid size={{ xs: 12 }}>
          <Button variant="contained">保存通知设置</Button>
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

  const { data: configData } = useQuery({
    queryKey: ['position-configs'],
    queryFn: () => positionConfigApi.list(),
  })

  const createMutation = useMutation({
    mutationFn: (data: { name: string; category: string; sort_order: number }) =>
      positionConfigApi.create(data),
    onSuccess: () => {
      toast.success('岗位创建成功')
      queryClient.invalidateQueries({ queryKey: ['position-configs'] })
      setDialogOpen(false)
      resetForm()
    },
    onError: () => toast.error('岗位创建失败'),
  })

  const updateMutation = useMutation({
    mutationFn: (data: { id: number; data: { name?: string; category?: string; is_active?: boolean } }) =>
      positionConfigApi.update(data.id, data.data),
    onSuccess: () => {
      toast.success('岗位更新成功')
      queryClient.invalidateQueries({ queryKey: ['position-configs'] })
      setDialogOpen(false)
      setEditingConfig(null)
      resetForm()
    },
    onError: () => toast.error('岗位更新失败'),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => positionConfigApi.delete(id),
    onSuccess: () => {
      toast.success('岗位删除成功')
      queryClient.invalidateQueries({ queryKey: ['position-configs'] })
      setDeleteConfirm(null)
    },
    onError: () => toast.error('岗位删除失败'),
  })

  const reorderMutation = useMutation({
    mutationFn: (items: ReorderItem[]) => positionConfigApi.reorder(items),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['position-configs'] })
    },
    onError: () => toast.error('排序更新失败'),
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
      toast.error('请填写岗位名称')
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
    tech: '技术',
    management: '管理',
    operation: '运营',
    general: '通用',
  }

  const configIds = configs.map((c) => String(c.id))

  return (
    <Box>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
        <Typography variant="h6">岗位配置</Typography>
        <Button variant="contained" startIcon={<AddIcon />} onClick={() => handleOpenDialog()}>
          添加岗位
        </Button>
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
        <DialogTitle>{editingConfig ? '编辑岗位' : '添加岗位'}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12 }}>
                <TextField label="岗位名称" required value={formData.name}
                  onChange={(e) => setFormData({ ...formData, name: e.target.value })} fullWidth />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <FormControl fullWidth>
                  <InputLabel>分类</InputLabel>
                  <Select value={formData.category} label="分类"
                    onChange={(e) => setFormData({ ...formData, category: e.target.value })}>
                    <MenuItem value="tech">技术</MenuItem>
                    <MenuItem value="management">管理</MenuItem>
                    <MenuItem value="operation">运营</MenuItem>
                    <MenuItem value="general">通用</MenuItem>
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12 }}>
                <FormControlLabel
                  control={<Switch checked={formData.is_active} onChange={(e) => setFormData({ ...formData, is_active: e.target.checked })} />}
                  label="启用"
                />
              </Grid>
            </Grid>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>取消</Button>
          <Button variant="contained" onClick={handleSubmit} disabled={createMutation.isPending || updateMutation.isPending}>
            {editingConfig ? '更新' : '创建'}
          </Button>
        </DialogActions>
      </Dialog>
      <ConfirmDialog open={!!deleteConfirm} title="删除岗位" message={`确定要删除岗位 "${deleteConfirm?.name}" 吗？`}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)} confirmColor="error" confirmText="删除" loading={deleteMutation.isPending} />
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
        <Chip size="small" label={config.is_active ? '启用' : '禁用'} color={config.is_active ? 'success' : 'default'} />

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
  return (
    <Box sx={{ maxWidth: 600 }}>
      <Typography variant="h6" sx={{ mb: 2 }}>
        认证设置
      </Typography>
      <Grid container spacing={3}>
        <Grid size={{ xs: 12, sm: 6 }}>
          <TextField fullWidth label="会话超时（分钟）" type="number" placeholder="60" />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <FormControlLabel control={<Switch />} label="启用双因素认证" />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <FormControlLabel control={<Switch defaultChecked />} label="允许模拟登录（仅开发环境）" />
        </Grid>
      </Grid>

      <Divider sx={{ my: 4 }} />

      <Typography variant="h6" sx={{ mb: 2 }}>
        密码策略
      </Typography>
      <Grid container spacing={3}>
        <Grid size={{ xs: 12, sm: 6 }}>
          <TextField fullWidth label="最小密码长度" type="number" placeholder="8" />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <FormControlLabel control={<Switch />} label="要求特殊字符" />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <TextField fullWidth label="密码过期天数" type="number" placeholder="90" />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <Button variant="contained">保存安全设置</Button>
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
      setExportError(err?.response?.data?.error?.message ?? err?.message ?? '导出失败')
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
        setImportError(err?.response?.data?.message ?? err?.message ?? '导入失败')
      } finally {
        setImporting(false)
      }
    }
    reader.readAsText(file)
  }

  return (
    <Box sx={{ maxWidth: 600 }}>
      <Typography variant="h6" sx={{ mb: 2 }}>数据导出</Typography>
      <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
        导出所有业务数据为 JSON 文件，可用于备份或迁移至其他环境。
      </Typography>
      <Button variant="contained" onClick={handleExport} disabled={exporting}>
        {exporting ? '导出中...' : '导出数据'}
      </Button>
      {exportError && (
        <Typography variant="body2" color="error" sx={{ mt: 1 }}>{exportError}</Typography>
      )}

      <Divider sx={{ my: 4 }} />

      <Typography variant="h6" sx={{ mb: 2 }}>数据导入</Typography>
      <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
        从 JSON 文件导入数据。启用「覆盖」将清空现有数据后再导入。
      </Typography>
      <FormControlLabel
        control={<Switch checked={overwrite} onChange={(e) => setOverwrite(e.target.checked)} color="warning" />}
        label="覆盖现有数据（危险）"
        sx={{ mb: 2, display: 'block' }}
      />
      <Button variant="outlined" component="label" disabled={importing}>
        {importing ? '导入中...' : '选择 JSON 文件'}
        <input type="file" accept=".json" hidden onChange={handleImport} />
      </Button>

      {importResult && (
        <Box sx={{ mt: 2 }}>
          <Typography variant="body2" color="success.main" sx={{ mb: 1 }}>导入成功：</Typography>
          {Object.entries(importResult).map(([table, count]) => (
            <Typography key={table} variant="body2">{table}: {count} 条</Typography>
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
    onSuccess: () => { toast.success('分类已创建'); invalidate(); setDialogOpen(false) },
    onError: () => toast.error('创建失败'),
  })

  const updateMutation = useMutation({
    mutationFn: ({ id, n }: { id: number; n: string }) => assetApi.updateCategory(id, n),
    onSuccess: () => { toast.success('分类已更新'); invalidate(); setDialogOpen(false) },
    onError: () => toast.error('更新失败'),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => assetApi.deleteCategory(id),
    onSuccess: () => { toast.success('分类已删除'); invalidate(); setDeleteConfirm(null) },
    onError: () => toast.error('删除失败'),
  })

  const openCreate = () => { setEditing(null); setName(''); setDialogOpen(true) }
  const openEdit = (c: AssetCategory) => { setEditing(c); setName(c.name); setDialogOpen(true) }

  const handleSave = () => {
    if (!name.trim()) { toast.error('请填写分类名称'); return }
    if (editing) { updateMutation.mutate({ id: editing.id, n: name }) }
    else { createMutation.mutate(name) }
  }

  return (
    <Box sx={{ maxWidth: 500 }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
        <Typography variant="h6">资产用途分类</Typography>
        <Button variant="contained" size="small" startIcon={<AddIcon />} onClick={openCreate}>新增分类</Button>
      </Box>
      <Paper variant="outlined">
        {categories.length === 0 ? (
          <Typography variant="body2" color="text.secondary" sx={{ p: 2 }}>暂无分类，点击新增</Typography>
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
        <DialogTitle>{editing ? '编辑分类' : '新增分类'}</DialogTitle>
        <DialogContent>
          <TextField fullWidth required label="分类名称" value={name}
            onChange={e => setName(e.target.value)} sx={{ mt: 1 }}
            onKeyDown={e => e.key === 'Enter' && handleSave()} />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>取消</Button>
          <Button variant="contained" onClick={handleSave}
            disabled={createMutation.isPending || updateMutation.isPending}>保存</Button>
        </DialogActions>
      </Dialog>

      <ConfirmDialog open={!!deleteConfirm} title="删除分类"
        message={`确定要删除分类「${deleteConfirm?.name}」吗？已使用该分类的资产将变为无分类。`}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)} confirmColor="error" confirmText="删除"
        loading={deleteMutation.isPending} />
    </Box>
  )
}
