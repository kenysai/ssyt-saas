import { Alert, Button, Checkbox, Form, Input, Modal, Radio, Select, Switch, Table, Tabs, Tag, Tooltip } from 'antd'
import { useState, useMemo, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import {
  PlusOutlined as AddIcon,
  CheckCircleOutlined as CheckCircleOutlineIcon,
  DatabaseOutlined as StorageIcon,
  DeleteOutlined as DeleteIcon,
  DownloadOutlined as DownloadIcon,
  EditOutlined as EditIcon,
  HolderOutlined as DragIndicatorIcon,
  SettingOutlined as SettingsSuggestIcon,
  UploadOutlined as UploadIcon,
} from '@ant-design/icons'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { authApi } from '@/api/client'
import { meApi, passkeyApi, type PasskeyInfo } from '@/modules/user/api'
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
import { Box, Field, Loading, Text } from '@/ui'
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
import { listJoin } from '@/utils/list'

type NavItem = { key: string; label: string; adminOnly?: boolean; permission?: string }
type NavGroup = { header: string; items: NavItem[] }

// The fills MUI drew for `action.hover` and `action.selected`; the palette has no name for either.
const HOVER_FILL = 'rgba(0, 0, 0, 0.04)'
const SELECTED_FILL = 'rgba(0, 0, 0, 0.08)'
// What MUI's `Paper variant="outlined"` drew: a hairline panel on the paper colour.
const PANEL = { border: '1px solid', borderColor: 'divider', borderRadius: '12px', bgcolor: 'background.paper' }
// An entry of the left-hand nav: a full-width button, filled while it is the open one.
const NAV_ITEM = {
  display: 'block',
  width: '100%',
  border: 0,
  cursor: 'pointer',
  textAlign: 'left',
  position: 'relative',
  borderRadius: 1,
  py: 0.75,
  px: 1.5,
  bgcolor: 'transparent',
  color: 'text.primary',
  fontSize: '0.8125rem',
  // A `<button>` does not inherit the page font the way MUI's list item did.
  fontFamily: 'inherit',
  '&:hover': { bgcolor: HOVER_FILL },
  '&[aria-current="page"]': { bgcolor: SELECTED_FILL },
}
// The caption above a group of entries (MUI's overline).
const NAV_HEADING = { px: 1.5, mt: 2, mb: 0.5, display: 'block', fontSize: '0.75rem' }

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
        <Box sx={{ display: 'flex', gap: 3 }}>
          <Box sx={{ width: 200, flexShrink: 0 }}>
            {NAV_GROUPS.map((group) => (
              <Box key={group.header}>
                <Text variant="overline" color="text.secondary" sx={NAV_HEADING}>
                  {group.header}
                </Text>
                {group.items.map((item) => (
                  <Box
                    key={item.key}
                    component="button"
                    type="button"
                    aria-current={activeItem === item.key ? 'page' : undefined}
                    onClick={() => setActiveItem(item.key)}
                    sx={NAV_ITEM}
                  >
                    {item.label}
                  </Box>
                ))}
              </Box>
            ))}
          </Box>
          <Box sx={{ flex: 1, minWidth: 0 }}>{renderContent()}</Box>
        </Box>
        <Text variant="caption" color="text.secondary" sx={{ display: 'block', mt: 4 }}>
          {t('settings.version.title')} <Box component="span" sx={{ fontFamily: 'monospace' }}>v0.1.0</Box>
        </Text>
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
      <Box sx={{ display: 'flex', flexDirection: { xs: 'column', md: 'row' }, gap: 3, flex: 1, minHeight: 0 }}>
        {/* Left nav (above the content on a phone) */}
        <Box sx={{ width: { xs: '100%', md: 200 }, flexShrink: 0, maxHeight: { xs: 260, md: 'none' }, overflow: { xs: 'auto', md: 'auto' } }}>
          {NAV_GROUPS.filter((group) => group.items.some(visible)).map((group) => (
            <Box key={group.header}>
              <Text variant="overline" color="text.secondary" sx={NAV_HEADING}>
                {group.header}
              </Text>
              {group.items
                .filter((item) => visible(item))
                .map((item) => (
                  <Box
                    key={item.key}
                    component="button"
                    type="button"
                    aria-current={activeItem === item.key ? 'page' : undefined}
                    onClick={() => setActiveItem(item.key)}
                    sx={NAV_ITEM}
                  >
                    {item.label}
                  </Box>
                ))}
            </Box>
          ))}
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
      <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, gap: 3 }}>
        <Field label={t('settings.general.language')}>
          <Select
            value={i18n.language}
            onChange={(value) => i18n.changeLanguage(value)}
            options={[
              { value: 'zh', label: t('settings.general.languageZh') },
              { value: 'en', label: t('settings.general.languageEn') },
            ]}
          />
        </Field>
      </Box>
    </Box>
  )
}

// What the position dialog starts at: a name to fill in, the general category, enabled.
const EMPTY_POSITION = { name: '', category: 'general', is_active: true }

function PositionConfigSettings() {
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editingConfig, setEditingConfig] = useState<PositionConfig | null>(null)
  const [deleteConfirm, setDeleteConfirm] = useState<PositionConfig | null>(null)
  // The dialog's values live in the form: it holds them, marks the name when it is empty, and hands over only a
  // filled form.
  const [form] = Form.useForm<typeof EMPTY_POSITION>()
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
    form.resetFields()
  }

  const handleOpenDialog = (config?: PositionConfig) => {
    if (config) {
      setEditingConfig(config)
      form.setFieldsValue({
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

  const handleSubmit = ({ name, category, is_active }: typeof EMPTY_POSITION) => {
    if (editingConfig) {
      updateMutation.mutate({ id: editingConfig.id, data: { name, category, is_active } })
    } else {
      createMutation.mutate({
        name,
        category,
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
      {/* The panel's name is the sidebar item that is lit; this row is only what can be done in it. */}
      <Box sx={{ display: 'flex', justifyContent: 'flex-end', alignItems: 'center', mb: 2, flexShrink: 0 }}>
        {canEdit && (
          <Box sx={{ display: 'flex', gap: 1 }}>
            <Button icon={<UploadIcon aria-hidden />} onClick={openImport}>{t('common.action.import')}</Button>
            <Button type="primary" icon={<AddIcon aria-hidden />} onClick={() => handleOpenDialog()}>
              {t('settings.position.dialogCreate')}
            </Button>
          </Box>
        )}
      </Box>

      <Box sx={{ ...PANEL, p: 2, flex: 1, minHeight: 240, overflow: 'auto' }}>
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
      </Box>

      <Modal
        open={dialogOpen}
        title={editingConfig ? t('settings.position.dialogEdit') : t('settings.position.dialogCreate')}
        width={480}
        onCancel={() => setDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" onClick={() => form.submit()} disabled={createMutation.isPending || updateMutation.isPending}>
            {editingConfig ? t('common.action.update') : t('common.action.create')}
          </Button>,
        ]}
      >
        <Form form={form} layout="vertical" onFinish={handleSubmit} initialValues={EMPTY_POSITION} style={{ paddingTop: 8 }}>
          <Form.Item name="name" label={t('settings.position.positionName')} rules={[{ required: true, message: t('settings.position.nameRequired') }]}>
            <Input />
          </Form.Item>
          <Form.Item name="category" label={t('settings.position.category')}>
            <Select
              options={[
                { value: 'tech', label: t('settings.position.categoryTech') },
                { value: 'management', label: t('settings.position.categoryManagement') },
                { value: 'operation', label: t('settings.position.categoryOperation') },
                { value: 'general', label: t('settings.position.categoryGeneral') },
              ]}
            />
          </Form.Item>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            <Form.Item name="is_active" valuePropName="checked" noStyle>
              <Switch aria-label={t('settings.position.enable')} />
            </Form.Item>
            <Text variant="body2">{t('settings.position.enable')}</Text>
          </Box>
        </Form>
      </Modal>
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
          <Button
            {...attributes}
            {...listeners}
            type="text"
            size="small"
            style={{ cursor: 'grab', touchAction: 'none' }}
            icon={<DragIndicatorIcon aria-hidden />}
            aria-label={t('deptSettings.action.drag', { name: config.name })}
          />
        )}

        {/* 岗位信息 */}
        <Text sx={{ fontWeight: 500 }}>{config.name}</Text>
        <Tag>{categoryLabels[config.category] || config.category}</Tag>
        <Tag color={config.is_active ? 'success' : 'default'}>{config.is_active ? t('common.action.enable') : t('common.action.disable')}</Tag>

        {/* 操作按钮 */}
        {canEdit && (
          <Box sx={{ ml: 'auto', display: 'flex', gap: 0.5 }}>
            <Button type="text" size="small" aria-label={t('common.action.edit')} icon={<EditIcon aria-hidden />} onClick={() => onEdit(config)} />
            <Button type="text" size="small" danger aria-label={t('common.action.delete')} icon={<DeleteIcon aria-hidden />} onClick={() => onDelete(config)} />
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
    tables: ['clients', 'projects', 'project_assignments', 'project_attachments', 'project_status_logs', 'employee_client_certifications', 'employee_project_certifications'],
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
  // The button that opens the file picker: antd has no `component="label"`, so it clicks the input.
  const fileInput = useRef<HTMLInputElement>(null)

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

  const handleCategoryChange = (next: AdminDomainCategory) => {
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
      <Text variant="body2" color="text.secondary" sx={{ display: 'block', mb: 2.5 }}>
        {t('settings.data.subtitle')}
      </Text>

      {/* Top category switcher: System Config vs Application Business Data */}
      <Box sx={{ ...PANEL, mb: 3, overflow: 'hidden' }}>
        <Box sx={{ px: 2, pt: 1, borderBottom: '1px solid', borderColor: 'divider', bgcolor: HOVER_FILL }}>
          <Tabs
            activeKey={activeCategory}
            onChange={(key) => handleCategoryChange(key as AdminDomainCategory)}
            items={[
              {
                key: 'system_config',
                icon: <SettingsSuggestIcon aria-hidden />,
                label: <Text component="span" sx={{ fontWeight: 600 }}>{t('settings.data.tabSystemConfig')}</Text>,
              },
              {
                key: 'app_data',
                icon: <StorageIcon aria-hidden />,
                label: <Text component="span" sx={{ fontWeight: 600 }}>{t('settings.data.tabAppData')}</Text>,
              },
            ]}
          />
        </Box>

        <Box sx={{ p: 2.5 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 1, mb: 2 }}>
            <Text variant="body2" color="text.secondary" sx={{ flex: 1, minWidth: 260 }}>
              {activeCategory === 'system_config'
                ? t('settings.data.systemConfigDesc')
                : t('settings.data.appDataDesc')}
            </Text>
            <Button size="small" type="text" onClick={handleToggleAllInTab}>
              {allInTabSelected ? t('settings.data.deselectAll') : t('settings.data.selectAll')}
            </Button>
          </Box>

          <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' }, gap: 1.5 }}>
            {currentTabDomains.map((domain) => {
              const checked = selectedDomains.includes(domain.code)
              // The card is a box you can click, so the checkbox must carry the name the title beside it shows.
              const title = t(`settings.data.domains.${domain.code}.title`, { defaultValue: domain.code })
              return (
                <Box
                  key={domain.code}
                  onClick={() => toggleDomain(domain.code)}
                  sx={{
                    p: 1.75,
                    cursor: 'pointer',
                    borderRadius: 1.5,
                    height: '100%',
                    display: 'flex',
                    flexDirection: 'column',
                    justifyContent: 'space-between',
                    border: '1px solid',
                    borderColor: checked ? 'primary.main' : 'divider',
                    bgcolor: checked ? SELECTED_FILL : 'background.paper',
                    transition: 'border-color 0.15s, background-color 0.15s',
                    '&:hover': { borderColor: 'primary.main' },
                  }}
                >
                  <Box>
                    <Box sx={{ display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', gap: 1 }}>
                      <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
                        <Checkbox
                          checked={checked}
                          onChange={() => toggleDomain(domain.code)}
                          onClick={(ev) => ev.stopPropagation()}
                          aria-label={title}
                          style={{ marginInlineEnd: 0 }}
                        />
                        <Text variant="subtitle2" sx={{ fontWeight: 600 }}>
                          {title}
                        </Text>
                      </Box>
                      <Box sx={{ display: 'flex', gap: 0.5, flexShrink: 0 }}>
                        <Tag variant="outlined" style={{ height: 20, fontSize: '0.75rem' }}>
                          {t('settings.data.tablesCount', { count: domain.tables.length })}
                        </Tag>
                        <Tag color={domain.total_rows > 0 ? 'blue' : 'default'} style={{ height: 20, fontSize: '0.75rem' }}>
                          {t('settings.data.rowsCount', { count: domain.total_rows })}
                        </Tag>
                      </Box>
                    </Box>

                    <Text variant="caption" color="text.secondary" sx={{ display: 'block', mt: 0.75, pl: 3.25 }}>
                      {t(`settings.data.domains.${domain.code}.desc`, { defaultValue: domain.tables.join(', ') })}
                    </Text>
                  </Box>

                  <Box sx={{ mt: 1.25, pl: 3.25, display: 'flex', flexWrap: 'wrap', gap: 0.5, alignItems: 'center' }}>
                    {domain.tables.map((tbl) => (
                      <Tag
                        key={tbl}
                        style={{ height: 18, lineHeight: '18px', fontSize: '0.675rem', fontFamily: 'monospace', background: HOVER_FILL }}
                      >
                        {domain.table_rows?.[tbl] !== undefined ? `${tbl} (${domain.table_rows[tbl]})` : tbl}
                      </Tag>
                    ))}
                  </Box>

                  {domain.depends_on.length > 0 && (
                    <Box sx={{ mt: 1, pl: 3.25, display: 'flex', alignItems: 'center', flexWrap: 'wrap', gap: 0.5 }}>
                      <Text variant="caption" color="text.secondary" sx={{ fontSize: '0.75rem' }}>
                        {t('settings.data.dependsOnLabel')}
                      </Text>
                      {domain.depends_on.map((dep) => (
                        <Tag
                          key={dep}
                          variant="outlined"
                          color={selectedDomains.includes(dep) ? 'success' : 'warning'}
                          style={{ height: 18, lineHeight: '18px', fontSize: '0.675rem' }}
                        >
                          {t(`settings.data.domains.${dep}.title`, { defaultValue: dep })}
                        </Tag>
                      ))}
                    </Box>
                  )}
                </Box>
              )
            })}
          </Box>

          {missingDependencies.length > 0 && (
            <Alert
              type="info"
              style={{ marginTop: 16 }}
              action={
                <Button size="small" onClick={handleIncludeDependencies}>
                  {t('settings.data.autoSelectDeps')}
                </Button>
              }
              title={
                <Text variant="caption">
                  {t('settings.data.dependsOnLabel')}
                  {listJoin(missingDependencies.map((d) => t(`settings.data.domains.${d}.title`, { defaultValue: d })))}
                </Text>
              }
            />
          )}
        </Box>
      </Box>

      {/* Export & Import panels side-by-side */}
      <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: '5fr 7fr' }, gap: 2.5 }}>
        {/* Export Card */}
        <Box>
          <Box sx={{ ...PANEL, p: 2.5, height: '100%', display: 'flex', flexDirection: 'column', justifyContent: 'space-between' }}>
            <Box>
              <Text variant="subtitle1" sx={{ fontWeight: 600, mb: 1 }}>
                {t('settings.data.exportTitle')}
              </Text>
              <Text variant="body2" color="text.secondary" sx={{ mb: 2 }}>
                {t('settings.data.exportDesc')}
              </Text>
              <Box sx={{ ...PANEL, p: 1.5, mb: 2, bgcolor: HOVER_FILL, borderRadius: 1.5 }}>
                <Text variant="caption" color="text.secondary" sx={{ display: 'block' }}>
                  {t('settings.data.selectedSummary', selectionStats)}
                </Text>
              </Box>
            </Box>

            <Box>
              <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1 }}>
                <Button
                  type="primary"
                  icon={<DownloadIcon aria-hidden />}
                  onClick={() => handleExport(false)}
                  disabled={exporting || selectedDomains.length === 0}
                >
                  {exporting ? t('settings.data.exportingBtn') : t('settings.data.exportBtn')}
                </Button>
                <Button
                  onClick={() => handleExport(true)}
                  disabled={exporting}
                >
                  {t('settings.data.exportAllBtn')}
                </Button>
              </Box>
              {exportError && (
                <Text variant="body2" color="error.main" sx={{ mt: 1.5 }}>
                  {exportError}
                </Text>
              )}
            </Box>
          </Box>
        </Box>

        {/* Import Card */}
        <Box>
          <Box sx={{ ...PANEL, p: 2.5, height: '100%' }}>
            <Text variant="subtitle1" sx={{ fontWeight: 600, mb: 1 }}>
              {t('settings.data.importTitle')}
            </Text>
            <Text variant="body2" color="text.secondary" sx={{ mb: 2 }}>
              {t('settings.data.importDesc')}
            </Text>

            <Text variant="caption" color="text.secondary" sx={{ fontWeight: 600, display: 'block', mb: 1 }}>
              {t('settings.data.modeLabel')}
            </Text>
            <Radio.Group
              value={importMode}
              onChange={(e) => setImportMode(e.target.value as AdminImportMode)}
              style={{ marginBottom: 16, display: 'flex', flexDirection: 'column', gap: 8 }}
            >
              {(
                [
                  { value: 'skip', title: t('settings.data.modeSkip'), desc: t('settings.data.modeSkipDesc'), color: 'default' },
                  { value: 'upsert', title: t('settings.data.modeUpsert'), desc: t('settings.data.modeUpsertDesc'), color: 'primary' },
                  { value: 'truncate', title: t('settings.data.modeTruncate'), desc: t('settings.data.modeTruncateDesc'), color: 'error' },
                ] as const
              ).map((opt) => (
                <Box
                  key={opt.value}
                  onClick={() => setImportMode(opt.value)}
                  sx={{
                    ...PANEL,
                    p: 1.25,
                    cursor: 'pointer',
                    borderRadius: 1.5,
                    borderColor: importMode === opt.value
                      ? opt.value === 'truncate' ? 'error.main' : 'primary.main'
                      : 'divider',
                  }}
                >
                  <Radio value={opt.value} style={{ alignItems: 'flex-start', width: '100%', margin: 0 }}>
                    <Box>
                      <Text variant="body2" sx={{ fontWeight: 600 }} color={opt.value === 'truncate' ? 'error.main' : 'text.primary'}>
                        {opt.title}
                      </Text>
                      <Text variant="caption" color="text.secondary" sx={{ display: 'block' }}>
                        {opt.desc}
                      </Text>
                    </Box>
                  </Radio>
                </Box>
              ))}
            </Radio.Group>

            <Box sx={{ mb: 2, display: 'flex', alignItems: 'center', gap: 1 }}>
              <Switch
                size="small"
                checked={filterBySelected}
                onChange={(checked) => setFilterBySelected(checked)}
                aria-label={t('settings.data.fileFilterBySelected')}
              />
              <Text variant="caption">{t('settings.data.fileFilterBySelected')}</Text>
            </Box>

            {!pendingFile ? (
              <Box>
                <Button icon={<UploadIcon aria-hidden />} onClick={() => fileInput.current?.click()} disabled={importing}>
                  {importing ? t('settings.data.importingBtn') : t('settings.data.importBtn')}
                </Button>
                <input ref={fileInput} type="file" accept=".json" hidden onChange={handleFileSelect} />
              </Box>
            ) : (
              <Box sx={{ ...PANEL, p: 1.75, borderRadius: 1.5, bgcolor: HOVER_FILL }}>
                <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: 1 }}>
                  <Text variant="subtitle2" sx={{ fontWeight: 600 }}>
                    {t('settings.data.filePreviewTitle')} — <Box component="span" sx={{ fontFamily: 'monospace' }}>{pendingFile.name}</Box>
                  </Text>
                </Box>
                <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.75, mb: 1.5 }}>
                  {fileAnalysis?.map((item) => {
                    const included = !filterBySelected || (item.domainCode ? selectedDomains.includes(item.domainCode) : false)
                    return (
                      <Tag
                        key={item.table}
                        variant={included ? 'filled' : 'outlined'}
                        color={included ? 'blue' : 'default'}
                        style={{ fontFamily: 'monospace', fontSize: '0.72rem', opacity: included ? 1 : 0.45 }}
                      >
                        {`${item.table}: ${item.count}`}
                      </Tag>
                    )
                  })}
                </Box>
                <Box sx={{ display: 'flex', gap: 1 }}>
                  <Button
                    type="primary"
                    danger={importMode === 'truncate'}
                    size="small"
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
                    type="text"
                    size="small"
                    disabled={importing}
                    onClick={() => setPendingFile(null)}
                  >
                    {t('settings.data.clearFileBtn')}
                  </Button>
                </Box>
              </Box>
            )}

            {importResult && (
              <Alert type="success" style={{ marginTop: 16 }} icon={<CheckCircleOutlineIcon aria-hidden />} title={
                <Box>
                  <Text variant="body2" sx={{ fontWeight: 600, mb: 0.5 }}>
                    {t('settings.data.importSuccess', { mode: importResult.mode })}
                  </Text>
                  {Object.keys(importResult.imported).length === 0 ? (
                    <Text variant="caption" color="text.secondary">
                      {t('settings.data.importNoMatch')}
                    </Text>
                  ) : (
                    <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.75, mt: 0.5 }}>
                      {Object.entries(importResult.imported).map(([table, count]) => (
                        <Tag
                          key={table}
                          variant="outlined"
                          color="success"
                          style={{ fontFamily: 'monospace', fontSize: '0.72rem' }}
                        >
                          {`${table}: ${t('settings.data.importRowCount', { count })}`}
                        </Tag>
                      ))}
                    </Box>
                  )}
                </Box>
              } />
            )}

            {importError && (
              <Alert type="error" style={{ marginTop: 16 }} title={importError} />
            )}
          </Box>
        </Box>
      </Box>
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
  // The dialog's value lives in the form: it holds the name, marks it when it is empty of everything but blanks,
  // and hands over only a filled form.
  const [form] = Form.useForm<{ name: string }>()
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

  const openCreate = () => { setEditing(null); form.resetFields(); setDialogOpen(true) }
  const openEdit = (c: AssetCategory) => { setEditing(c); form.setFieldsValue({ name: c.name }); setDialogOpen(true) }

  const handleSave = ({ name }: { name: string }) => {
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
        <Text variant="h6">{t('settings.assetCategory.configTitle')}</Text>
        {canEdit && (
          <Box sx={{ display: 'flex', gap: 1 }}>
            <Button icon={<UploadIcon aria-hidden />} onClick={openImport}>{t('common.action.import')}</Button>
            <Button type="primary" icon={<AddIcon aria-hidden />} onClick={openCreate}>{t('settings.assetCategory.addBtn')}</Button>
          </Box>
        )}
      </Box>
      <Box sx={{ ...PANEL, flex: 1, minHeight: 240, overflow: 'auto' }}>
        {categories.length === 0 ? (
          <Text variant="body2" color="text.secondary" sx={{ p: 2 }}>{t('settings.assetCategory.empty')}</Text>
        ) : categories.map((c, i) => (
          <Box key={c.id} sx={{ display: 'flex', alignItems: 'center', px: 2, py: 1.25,
            borderBottom: i < categories.length - 1 ? '1px solid' : 'none', borderColor: 'divider' }}>
            <Text sx={{ flex: 1 }}>{c.name}</Text>
            {canEdit && (
              <>
                <Button type="text" size="small" aria-label={t('common.action.edit')} icon={<EditIcon aria-hidden />} onClick={() => openEdit(c)} />
                <Button type="text" size="small" danger aria-label={t('common.action.delete')} icon={<DeleteIcon aria-hidden />} onClick={() => setDeleteConfirm(c)} />
              </>
            )}
          </Box>
        ))}
      </Box>

      <Modal
        open={dialogOpen}
        title={editing ? t('settings.assetCategory.dialogEdit') : t('settings.assetCategory.dialogCreate')}
        width={360}
        onCancel={() => setDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" onClick={() => form.submit()} disabled={createMutation.isPending || updateMutation.isPending}>
            {t('common.action.save')}
          </Button>,
        ]}
      >
        <Form form={form} layout="vertical" onFinish={handleSave} initialValues={{ name: '' }} style={{ paddingTop: 8 }}>
          <Form.Item
            name="name"
            label={t('settings.assetCategory.categoryLabel')}
            rules={[{ required: true, whitespace: true, message: t('settings.assetCategory.nameRequired') }]}
          >
            <Input onKeyDown={(e) => e.key === 'Enter' && form.submit()} />
          </Form.Item>
        </Form>
      </Modal>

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
  // The dialog's value lives in the form: it holds the name, marks it when it is empty of everything but blanks,
  // and hands over only a filled form.
  const [form] = Form.useForm<{ name: string }>()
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

  const openCreate = () => { setEditing(null); form.resetFields(); setDialogOpen(true) }
  const openEdit = (ts: TechStackConfig) => { setEditing(ts); form.setFieldsValue({ name: ts.name }); setDialogOpen(true) }
  const handleSave = ({ name }: { name: string }) => {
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
      <Box sx={{ display: 'flex', justifyContent: 'flex-end', alignItems: 'center', mb: 2, flexShrink: 0 }}>
        {canEdit && (
          <Box sx={{ display: 'flex', gap: 1 }}>
            <Button icon={<UploadIcon aria-hidden />} onClick={openImport}>{t('common.action.import')}</Button>
            <Button type="primary" icon={<AddIcon aria-hidden />} onClick={openCreate}>{t('settings.techStack.addBtn')}</Button>
          </Box>
        )}
      </Box>
      <Box sx={{ ...PANEL, flex: 1, minHeight: 240, overflow: 'auto' }}>
        {items.length === 0 ? (
          <Text variant="body2" color="text.secondary" sx={{ p: 2 }}>{t('settings.techStack.empty')}</Text>
        ) : items.map((ts, i) => (
          <Box key={ts.id} sx={{ display: 'flex', alignItems: 'center', px: 2, py: 1.25,
            borderBottom: i < items.length - 1 ? '1px solid' : 'none', borderColor: 'divider',
            opacity: ts.is_active ? 1 : 0.5 }}>
            <Text sx={{ flex: 1 }}>{ts.name}</Text>
            <Tag color={ts.is_active ? 'success' : 'default'}
              onClick={canEdit ? () => toggleMutation.mutate({ id: ts.id, is_active: !ts.is_active }) : undefined}
              style={{ cursor: canEdit ? 'pointer' : 'default', marginInlineEnd: 8 }}>
              {ts.is_active ? t('common.action.enable') : t('common.action.disable')}
            </Tag>
            {canEdit && (
              <>
                <Button type="text" size="small" aria-label={t('common.action.edit')} icon={<EditIcon aria-hidden />} onClick={() => openEdit(ts)} />
                <Button type="text" size="small" danger aria-label={t('common.action.delete')} icon={<DeleteIcon aria-hidden />} onClick={() => setDeleteConfirm(ts)} />
              </>
            )}
          </Box>
        ))}
      </Box>

      <Modal
        open={dialogOpen}
        title={editing ? t('settings.techStack.dialogEdit') : t('settings.techStack.dialogCreate')}
        width={360}
        onCancel={() => setDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" onClick={() => form.submit()} disabled={createMutation.isPending || updateMutation.isPending}>
            {t('common.action.save')}
          </Button>,
        ]}
      >
        <Form form={form} layout="vertical" onFinish={handleSave} initialValues={{ name: '' }} style={{ paddingTop: 8 }}>
          <Form.Item
            name="name"
            label={t('settings.techStack.nameLabel')}
            rules={[{ required: true, whitespace: true, message: t('settings.techStack.nameRequired') }]}
          >
            <Input onKeyDown={(e) => e.key === 'Enter' && form.submit()} />
          </Form.Item>
        </Form>
      </Modal>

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
      <Text variant="h6" sx={{ mb: 3 }}>
        {t('settings.wecomBind.title')}
      </Text>

      {isLoading ? (
        <Loading size="small" />
      ) : isBound ? (
        <Box sx={{ ...PANEL, p: 3 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
            <Box>
              <Text variant="body2" color="text.secondary" sx={{ mb: 0.5 }}>
                {t('settings.wecomBind.boundAs')}
              </Text>
              <Tag color="success">{profile?.wecom_user_id}</Tag>
            </Box>
            <Button
              danger
              size="small"
              onClick={() => unbindMutation.mutate()}
              disabled={unbindMutation.isPending}
            >
              {t('settings.wecomBind.unbind')}
            </Button>
          </Box>
          <Text variant="body2" color="text.secondary" sx={{ mt: 2 }}>
            {t('settings.wecomBind.boundHint')}
          </Text>
        </Box>
      ) : (
        <Box sx={{ ...PANEL, p: 3 }}>
          <Text variant="body2" sx={{ mb: 2 }}>
            {t('settings.wecomBind.unboundHint')}
          </Text>
          <Button type="primary" onClick={handleBind}>
            {t('settings.wecomBind.bind')}
          </Button>
        </Box>
      )}
    </Box>
  )
}

function PasskeySettings() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [nameDialogOpen, setNameDialogOpen] = useState(false)
  // The name a Passkey is registered under lives in the dialog's form; an empty one registers the plain "My Passkey".
  const [passkeyForm] = Form.useForm<{ name: string }>()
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

  const handleAdd = () => { passkeyForm.resetFields(); setNameDialogOpen(true) }
  const handleConfirmAdd = ({ name }: { name: string }) => {
    if (addMutation.isPending) return
    addMutation.mutate(name || 'My Passkey')
  }

  return (
    <Box sx={{ maxWidth: 600 }}>
      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: 2 }}>
        <Text variant="h6" sx={{ display: 'flex', alignItems: 'center' }}>
          {t('settings.passkey.title')}
          {!isLoading && passkeys.length === 1 && <InfoHint title={t('settings.passkey.addSecondDevice')} />}
        </Text>
        <Button type="primary" icon={<AddIcon aria-hidden />} onClick={handleAdd} disabled={!window.PublicKeyCredential}>
          {t('settings.passkey.add')}
        </Button>
      </Box>
      {!window.PublicKeyCredential && (
        <Text variant="body2" color="warning.main" sx={{ mb: 2 }}>
          {t('settings.passkey.notSupported')}
        </Text>
      )}
      {/* With a single Passkey, losing that device locks the account out. */}
      {isLoading ? (
        <Loading size="small" />
      ) : passkeys.length === 0 ? (
        <Text variant="body2" color="text.secondary">{t('settings.passkey.empty')}</Text>
      ) : (
        <Table
          size="small"
          pagination={false}
          rowKey="id"
          dataSource={passkeys}
          columns={[
            { title: t('settings.passkey.name'), dataIndex: 'name' },
            {
              title: t('settings.passkey.addedAt'),
              key: 'addedAt',
              render: (_, pk: PasskeyInfo) => new Date(pk.created_at).toLocaleDateString(),
            },
            {
              title: t('settings.passkey.lastUsed'),
              key: 'lastUsed',
              render: (_, pk: PasskeyInfo) => (pk.last_used_at ? new Date(pk.last_used_at).toLocaleDateString() : '—'),
            },
            {
              title: t('common.label.actions'),
              key: 'actions',
              align: 'right' as const,
              render: (_, pk: PasskeyInfo) => (
                <Tooltip title={t('common.action.delete')}>
                  <Button type="text" size="small" danger aria-label={t('common.action.delete')} icon={<DeleteIcon aria-hidden />} onClick={() => setDeleteConfirm(pk.id)} />
                </Tooltip>
              ),
            },
          ]}
        />
      )}

      {/* Name dialog for new passkey */}
      <Modal
        open={nameDialogOpen}
        title={t('settings.passkey.nameDialogTitle')}
        width={360}
        onCancel={() => setNameDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setNameDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" onClick={() => passkeyForm.submit()} disabled={addMutation.isPending}>
            {addMutation.isPending ? t('common.action.saving') : t('settings.passkey.register')}
          </Button>,
        ]}
      >
        <Form form={passkeyForm} layout="vertical" onFinish={handleConfirmAdd} initialValues={{ name: '' }} style={{ paddingTop: 8 }}>
          <Form.Item name="name" label={t('settings.passkey.namePlaceholder')}>
            <Input
              autoFocus
              onKeyDown={(e) => { if (e.key === 'Enter') passkeyForm.submit() }}
            />
          </Form.Item>
        </Form>
      </Modal>

      <ConfirmDialog
        open={deleteConfirm !== null}
        title={t('settings.passkey.deleteTitle')}
        message={t('settings.passkey.deleteConfirm')}        onConfirm={() => deleteConfirm !== null && deleteMutation.mutate(deleteConfirm)}
        onCancel={() => setDeleteConfirm(null)}
      />
    </Box>
  )
}
