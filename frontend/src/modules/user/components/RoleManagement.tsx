import { useState, useEffect, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { Alert, Button, Checkbox, Divider, Form, Input, Modal, Radio, Tag, Tooltip } from 'antd'
import { PlusOutlined as AddIcon, EditOutlined as EditIcon, DeleteOutlined as DeleteIcon } from '@ant-design/icons'
import type { ColumnDef } from '@/components/table/types'
import { userApi, type Role, type Permission, type MenuDef } from '../api'
import { missingNeeds } from '../menuNeeds'
import { InfoHint, useToast, DataTable, DEFAULT_PAGE_SIZE } from '@/components'
import { apiErrorMessage, envelopeErrorMessage } from '@/utils/apiError'
import { Box, Field, sxClass, Text } from '@/ui'

// Mapping from menu code to the permission resource(s) managed under that menu module.
const MENU_RESOURCES: Record<string, string[]> = {
  'menu:dashboard': ['dashboard'],
  'menu:departments': ['department'],
  'menu:employees': ['employee'],
  'menu:projects': ['project'],
  'menu:allocation': ['allocation'],
  'menu:hr': ['recruit'],
  'menu:assets': ['asset'],
  'menu:reports': ['report'],
  'menu:tools': ['invoice'],
  'menu:system-settings': ['config', 'audit', 'wecom', 'user'],
}

// An outlined block of the editor: what MUI's `Paper variant="outlined"` drew.
const PANEL = { p: 2, border: '1px solid', borderColor: 'divider', borderRadius: '12px', bgcolor: 'background.paper' }
// The fill of a menu that is granted, which the palette has no name for (MUI's `action.hover`).
const TINTED = 'rgba(0, 0, 0, 0.04)'
// The caption above a row of radios: MUI's `FormLabel`, which belongs to no single control.
const GROUP_LABEL = { fontSize: '0.8125rem', fontWeight: 600, display: 'flex', alignItems: 'center', mb: 0.5 }
// The three fields of the basic info block: three to a row from `sm` up, one below it.
const GRID = { display: 'grid', gridTemplateColumns: { xs: '1fr', sm: 'repeat(3, 1fr)' }, gap: 2 }
// The rows are spaced by the grid itself, so a form item brings no margin of its own.
const NO_ITEM_MARGIN = { marginBottom: 0 }

// The basic info of a role: the code and the name are what the role is, so both are required.
interface RoleFormValues {
  code: string
  name: string
  description: string
}

const EMPTY_ROLE: RoleFormValues = { code: '', name: '', description: '' }

// The line between a menu and the permissions under it: gone on a narrow screen, where the two stack.
const ROW_DIVIDER = { alignSelf: 'stretch', height: 'auto', margin: 0, display: { xs: 'none', sm: 'block' } }
const ALERT_SPACING = { marginBottom: 12 }

export function RoleManagement() {
  const [roles, setRoles] = useState<Role[]>([])
  const [allPermissions, setAllPermissions] = useState<Permission[]>([])
  const [menus, setMenus] = useState<MenuDef[]>([])
  const [editPermCodes, setEditPermCodes] = useState<string[]>([])
  const [newPermCodes, setNewPermCodes] = useState<string[]>([])
  const [createOpen, setCreateOpen] = useState(false)
  const [editOpen, setEditOpen] = useState(false)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [roleToEdit, setRoleToEdit] = useState<Role | null>(null)
  const [roleToDelete, setRoleToDelete] = useState<Role | null>(null)
  // The code, the name and the description live in the forms: they hold the values, mark what is missing and hand over
  // only a filled basic info. The scopes and the menu rights stay in state: they are drawn by their own controls.
  const [createRoleForm] = Form.useForm<RoleFormValues>()
  const [editRoleForm] = Form.useForm<RoleFormValues>()
  const [newForm, setNewForm] = useState({ menu_codes: [] as string[], data_scope: 'all', recruit_data_scope: 'all', project_data_scope: 'own' })
  const [editForm, setEditForm] = useState({ id: 0, menu_codes: [] as string[], data_scope: 'all', recruit_data_scope: 'all', project_data_scope: 'own' })
  const toast = useToast()
  const { t } = useTranslation()

  const loadRoles = useCallback(async () => {
    try {
      const res = await userApi.listRoles()
      if (res.success && res.data) setRoles(res.data.items)
    } catch {
      toast.error(t('role.toast.loadFailed'))
    }
  }, [toast, t])

  const loadPermissions = useCallback(async () => {
    try {
      const res = await userApi.listPermissions()
      if (res.success && res.data) setAllPermissions(res.data.items)
    } catch { /* silent */ }
  }, [])

  const loadMenus = useCallback(async () => {
    try {
      const res = await userApi.listMenus()
      if (res.success && res.data) setMenus(res.data)
    } catch { /* silent */ }
  }, [])

  useEffect(() => { loadRoles(); loadPermissions(); loadMenus() }, [loadRoles, loadPermissions, loadMenus])

  const handleCreate = async (values: RoleFormValues) => {
    try {
      const res = await userApi.createRole({
        code: values.code,
        name: values.name,
        description: values.description,
        ...newForm,
      })
      if (res.success) {
        const missing = missingNeeds(menus, newForm.menu_codes, newPermCodes)
        const finalPerms = Array.from(new Set([...newPermCodes, ...missing.map((m) => m.anyOf[0]).filter(Boolean)]))
        if (res.data?.id && finalPerms.length > 0) {
          await userApi.setRolePermissions(res.data.id, finalPerms).catch(() => undefined)
        }
        toast.success(t('role.toast.createSuccess'))
        setCreateOpen(false)
        createRoleForm.resetFields()
        setNewForm({ menu_codes: [], data_scope: 'all', recruit_data_scope: 'all', project_data_scope: 'own' })
        setNewPermCodes([])
        loadRoles()
      } else { toast.error(envelopeErrorMessage(res, t('role.toast.createFailed'))) }
    } catch (e) { toast.error(apiErrorMessage(e, t('role.toast.createError'))) }
  }

  const handleOpenEdit = async (role: Role) => {
    setEditPermCodes([])
    userApi.getRolePermissions(role.id).then((res) => { if (res.success && res.data) setEditPermCodes(res.data.permission_codes) }).catch(() => undefined)
    setEditForm({ id: role.id, menu_codes: role.menu_codes || [], data_scope: role.data_scope || 'all', recruit_data_scope: role.recruit_data_scope || 'all', project_data_scope: role.project_data_scope || 'own' })
    // The dialog always starts at the role it edits: what was typed for another one, and what it said was missing, both go.
    editRoleForm.resetFields()
    editRoleForm.setFieldsValue({ name: role.name, description: role.description || '' })
    setRoleToEdit(role)
    setEditOpen(true)
  }

  const handleEdit = async (values: RoleFormValues) => {
    try {
      const res = await userApi.updateRole(editForm.id, { name: values.name, description: values.description, menu_codes: editForm.menu_codes, data_scope: editForm.data_scope, recruit_data_scope: editForm.recruit_data_scope, project_data_scope: editForm.project_data_scope })
      if (res.success) {
        const missing = missingNeeds(menus, editForm.menu_codes, editPermCodes)
        const nextPerms = Array.from(new Set([...editPermCodes, ...missing.map((m) => m.anyOf[0]).filter(Boolean)]))
        await userApi.setRolePermissions(editForm.id, nextPerms).catch(() => undefined)
        toast.success(t('role.toast.updateSuccess'))
        setEditOpen(false)
        loadRoles()
      } else { toast.error(envelopeErrorMessage(res, t('role.toast.updateFailed'))) }
    } catch (e) { toast.error(apiErrorMessage(e, t('role.toast.updateError'))) }
  }

  // Permissions grouped by resource.
  const permGroups: Record<string, Permission[]> = {}
  for (const p of allPermissions) {
    if (!permGroups[p.resource]) permGroups[p.resource] = []
    permGroups[p.resource].push(p)
  }
  const permName = (code: string) => allPermissions.find(p => p.code === code)?.name ?? code

  const handleOpenDelete = (role: Role) => { setRoleToDelete(role); setDeleteOpen(true) }

  const handleDelete = async () => {
    if (!roleToDelete) return
    try {
      const res = await userApi.deleteRole(roleToDelete.id)
      if (res.success) {
        toast.success(t('role.toast.deleteSuccess'))
        setDeleteOpen(false)
        setRoleToDelete(null)
        loadRoles()
      } else { toast.error(envelopeErrorMessage(res, t('role.toast.deleteFailed'))) }
    } catch (e) { toast.error(apiErrorMessage(e, t('role.toast.deleteError'))) }
  }

  const MENU_NAV_KEYS: Record<string, string> = {
    'menu:dashboard': 'nav.dashboard', 'menu:departments': 'nav.departments', 'menu:employees': 'nav.employees',
    'menu:projects': 'nav.projects', 'menu:allocation': 'nav.allocation', 'menu:hr': 'nav.hr', 'menu:assets': 'nav.assets',
    'menu:reports': 'nav.reports', 'menu:tools': 'nav.tools', 'menu:system-settings': 'nav.systemSettings',
  }
  const menuLabel = (m: MenuDef) => (MENU_NAV_KEYS[m.code] ? t(MENU_NAV_KEYS[m.code], { defaultValue: m.name }) : m.name)

  const NeedsWarning = ({ menuCodes, permCodes }: { menuCodes: string[], permCodes: string[] }) => {
    const missing = missingNeeds(menus, menuCodes, permCodes)
    if (missing.length === 0) return null
    return (
      <Alert
        type="warning"
        showIcon
        style={ALERT_SPACING}
        title={missing.map((m) => (
          <Box key={`${m.menu.code}-${m.anyOf.join()}`}>
            {t('role.warning.menuNeeds', { menu: menuLabel(m.menu), permissions: m.anyOf.map(permName).join(' / ') })}
          </Box>
        ))}
      />
    )
  }

  const DataScopeSelector = ({ value, onChange }: { value: string, onChange: (v: string) => void }) => (
    <Box>
      <Text sx={GROUP_LABEL}>
        {t('role.field.dataScope')}
        {value === 'own' && <InfoHint title={t('role.dataScope.ownLimits')} />}
      </Text>
      <Radio.Group value={value} onChange={e => onChange(e.target.value)}>
        <Radio value="all">{t('role.dataScope.all')}</Radio>
        <Radio value="department">{t('role.dataScope.department')}</Radio>
        <Radio value="own">{t('role.dataScope.own')}</Radio>
      </Radio.Group>
      {value === 'department' && <Alert type="warning" showIcon style={{ marginTop: 4 }} title={t('role.dataScope.departmentLimits')} />}
    </Box>
  )

  const RecruitScopeSelector = ({ value, onChange }: { value: string, onChange: (v: string) => void }) => (
    <Box>
      <Text sx={GROUP_LABEL}>{t('role.field.recruitDataScope')}</Text>
      <Radio.Group value={value} onChange={e => onChange(e.target.value)}>
        <Radio value="all">{t('role.recruitDataScope.all')}</Radio>
        <Radio value="department">{t('role.recruitDataScope.department')}</Radio>
        <Radio value="own">{t('role.recruitDataScope.own')}</Radio>
      </Radio.Group>
    </Box>
  )

  const ProjectScopeSelector = ({ value, onChange }: { value: string, onChange: (v: string) => void }) => (
    <Box>
      <Text sx={GROUP_LABEL}>
        {t('role.field.projectDataScope')}
        <InfoHint title={t('role.projectDataScope.fieldHint')} />
      </Text>
      <Radio.Group value={value} onChange={e => onChange(e.target.value)}>
        <Radio value="bu">{t('role.projectDataScope.bu')}</Radio>
        <Radio value="own">{t('role.projectDataScope.own')}</Radio>
      </Radio.Group>
      {value === 'bu' && <Alert type="info" showIcon style={{ marginTop: 4 }} title={t('role.projectDataScope.buHint')} />}
    </Box>
  )

  // Unified Menu + Action Permissions matrix grouped by module.
  const UnifiedMenuAndPermissions = ({
    menuCodes,
    onMenuChange,
    permCodes,
    onPermChange,
  }: {
    menuCodes: string[]
    onMenuChange: (codes: string[]) => void
    permCodes: string[]
    onPermChange: (codes: string[]) => void
  }) => {
    const toggleMenu = (m: MenuDef) => {
      const has = menuCodes.includes(m.code)
      const nextMenus = has ? menuCodes.filter(c => c !== m.code) : [...menuCodes, m.code]
      onMenuChange(nextMenus)
      // When checking a menu, auto-check its required base view permission if none of its needs are held
      if (!has && m.needs?.length) {
        const nextPerms = new Set(permCodes)
        for (const anyOf of m.needs) {
          if (anyOf.length > 0 && !anyOf.some(p => nextPerms.has(p))) {
            nextPerms.add(anyOf[0])
          }
        }
        onPermChange(Array.from(nextPerms))
      }
    }

    const togglePermCode = (code: string) => {
      onPermChange(permCodes.includes(code) ? permCodes.filter(c => c !== code) : [...permCodes, code])
    }

    const mappedResources = new Set(Object.values(MENU_RESOURCES).flat())
    const unmappedResources = Object.keys(permGroups).filter(r => !mappedResources.has(r))

    return (
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
        <NeedsWarning menuCodes={menuCodes} permCodes={permCodes} />
        {menus.map(m => {
          const resources = MENU_RESOURCES[m.code] ?? []
          const modulePerms = resources.flatMap(r => permGroups[r] ?? [])
          const menuChecked = menuCodes.includes(m.code)
          return (
            <Box
              key={m.code}
              sx={{
                px: 1.5,
                py: 1,
                display: 'flex',
                flexDirection: { xs: 'column', sm: 'row' },
                alignItems: { xs: 'flex-start', sm: 'center' },
                gap: 1.5,
                border: '1px solid',
                borderColor: 'divider',
                borderRadius: '12px',
                bgcolor: menuChecked ? TINTED : 'background.paper',
              }}
            >
              <Box sx={{ width: { xs: '100%', sm: 170 }, flexShrink: 0, display: 'flex', alignItems: 'center' }}>
                <Checkbox checked={menuChecked} onChange={() => toggleMenu(m)}>
                  <Text component="span" variant="body2" sx={{ fontWeight: 600 }}>{menuLabel(m)}</Text>
                </Checkbox>
              </Box>
              <Divider type="vertical" className={sxClass(ROW_DIVIDER)} />
              <Box sx={{ flex: 1, minWidth: 0 }}>
                {modulePerms.length > 0 ? (
                  <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', columnGap: 1.5, rowGap: 0.5 }}>
                    {modulePerms.map(p => (
                      <Checkbox key={p.code} checked={permCodes.includes(p.code)} onChange={() => togglePermCode(p.code)}>
                        <Text component="span" variant="body2">{p.name}</Text>
                      </Checkbox>
                    ))}
                  </Box>
                ) : (
                  <Text variant="caption" color="text.secondary">{t('role.perm.noActionPerms')}</Text>
                )}
              </Box>
            </Box>
          )
        })}
        {unmappedResources.map(resource => (
          <Box
            key={resource}
            sx={{ px: 1.5, py: 1, display: 'flex', alignItems: 'center', gap: 1.5, border: '1px solid', borderColor: 'divider', borderRadius: '12px', bgcolor: 'background.paper' }}
          >
            <Box sx={{ width: 170, flexShrink: 0 }}>
              <Text variant="body2" sx={{ fontWeight: 600 }}>{t(`role.resource.${resource}`, resource)}</Text>
            </Box>
            <Divider type="vertical" style={{ alignSelf: 'stretch', height: 'auto', margin: 0 }} />
            <Box sx={{ flex: 1, display: 'flex', flexWrap: 'wrap', alignItems: 'center', columnGap: 1.5, rowGap: 0.5 }}>
              {(permGroups[resource] ?? []).map(p => (
                <Checkbox key={p.code} checked={permCodes.includes(p.code)} onChange={() => togglePermCode(p.code)}>
                  <Text component="span" variant="body2">{p.name}</Text>
                </Checkbox>
              ))}
            </Box>
          </Box>
        ))}
      </Box>
    )
  }

  const columns: ColumnDef[] = [
    { field: 'code', headerName: t('role.field.code'), width: 140 },
    { field: 'name', headerName: t('role.field.name'), width: 140 },
    { field: 'description', headerName: t('role.field.description'), flex: 1, minWidth: 160 },
    {
      field: 'data_scope',
      headerName: t('role.field.dataScope'),
      width: 120,
      renderCell: (params) => {
        const scope = params.value as string
        const title = scope === 'department' ? t('role.dataScope.department') : scope === 'own' ? t('role.dataScope.own') : t('role.dataScope.all')
        const label = scope === 'department' ? t('role.dataScope.departmentShort') : scope === 'own' ? t('role.dataScope.ownShort') : t('role.dataScope.allShort')
        const color = scope === 'department' ? 'warning' : scope === 'own' ? 'processing' : 'default'
        return (
          <Tooltip title={title}>
            <Tag color={color}>{label}</Tag>
          </Tooltip>
        )
      },
    },
    {
      field: 'recruit_data_scope',
      headerName: t('role.field.recruitDataScope'),
      width: 120,
      renderCell: (params) => {
        const scope = (params.value as string) || 'all'
        const title = scope === 'department' ? t('role.recruitDataScope.department') : scope === 'own' ? t('role.recruitDataScope.own') : t('role.recruitDataScope.all')
        const label = scope === 'department' ? t('role.recruitDataScope.departmentShort') : scope === 'own' ? t('role.recruitDataScope.ownShort') : t('role.recruitDataScope.allShort')
        const color = scope === 'department' ? 'warning' : scope === 'own' ? 'processing' : 'default'
        return (
          <Tooltip title={title}>
            <Tag color={color}>{label}</Tag>
          </Tooltip>
        )
      },
    },
    {
      field: 'project_data_scope',
      headerName: t('role.field.projectDataScope'),
      width: 130,
      renderCell: (params) => {
        const scope = (params.value as string) || 'own'
        const title = scope === 'bu' ? t('role.projectDataScope.bu') : t('role.projectDataScope.own')
        const label = scope === 'bu' ? t('role.projectDataScope.buShort') : t('role.projectDataScope.ownShort')
        return (
          <Tooltip title={title}>
            <Tag color={scope === 'bu' ? 'warning' : 'processing'}>{label}</Tag>
          </Tooltip>
        )
      },
    },
    {
      field: 'is_system',
      headerName: t('role.field.isSystem'),
      width: 90,
      renderCell: (params) => (
        <Tag color={params.value ? 'blue' : 'default'}>{params.value ? t('common.bool.yes') : t('common.bool.no')}</Tag>
      ),
    },
    {
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 80,
      sortable: false,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Tooltip title={t('common.action.edit')}>
            <Button
              type="text"
              size="small"
              aria-label={t('common.action.edit')}
              icon={<EditIcon aria-hidden />}
              onClick={(e) => { e.stopPropagation(); handleOpenEdit(params.row) }}
            />
          </Tooltip>
          {!params.row.is_system && (
            <Tooltip title={t('common.action.delete')}>
              <Button
                type="text"
                size="small"
                danger
                aria-label={t('common.action.delete')}
                icon={<DeleteIcon aria-hidden />}
                onClick={(e) => { e.stopPropagation(); handleOpenDelete(params.row) }}
              />
            </Tooltip>
          )}
        </Box>
      ),
    },
  ]

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, flex: 1, minHeight: 0, height: '100%' }}>
      <Box sx={{ display: 'flex', justifyContent: 'flex-end', flexShrink: 0 }}>
        <Button type="primary" icon={<AddIcon aria-hidden />} onClick={() => { setNewPermCodes([]); setCreateOpen(true) }}>
          {t('role.action.create')}
        </Button>
      </Box>
      <Box sx={{ flex: 1, minHeight: 360, display: 'flex', flexDirection: 'column' }}>
        <DataTable
          rows={roles}
          columns={columns}
          getRowId={(row) => row.id}
          onRowClick={(params) => handleOpenEdit(params.row)}
          initialState={{ pagination: { paginationModel: { pageSize: DEFAULT_PAGE_SIZE } } }}
        />
      </Box>

      {/* Create Role (Unified Basic Info + Data Scope + Menus & Permissions) */}
      <Modal
        open={createOpen}
        title={t('role.dialog.createTitle')}
        width={800}
        onCancel={() => setCreateOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setCreateOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" onClick={() => createRoleForm.submit()}>{t('common.action.create')}</Button>,
        ]}
      >
        <Form form={createRoleForm} layout="vertical" onFinish={handleCreate} initialValues={EMPTY_ROLE}>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2.5 }}>
            <Box>
              <Text variant="subtitle2" sx={{ mb: 1.5, fontWeight: 600 }}>{t('role.perm.sectionBasic')}</Text>
              <Box sx={GRID}>
                <Form.Item
                  name="code"
                  label={t('role.field.code')}
                  extra={t('role.field.codeHelper')}
                  style={NO_ITEM_MARGIN}
                  rules={[{ required: true, message: t('role.toast.codeAndNameRequired') }]}
                >
                  <Input />
                </Form.Item>
                <Form.Item
                  name="name"
                  label={t('role.field.name')}
                  style={NO_ITEM_MARGIN}
                  rules={[{ required: true, message: t('role.toast.codeAndNameRequired') }]}
                >
                  <Input />
                </Form.Item>
                <Form.Item name="description" label={t('role.field.description')} style={NO_ITEM_MARGIN}>
                  <Input />
                </Form.Item>
              </Box>
            </Box>

            <Divider style={{ margin: 0 }} />

            <Box>
              <Text variant="subtitle2" sx={{ mb: 1, fontWeight: 600 }}>{t('role.perm.sectionDataScope')}</Text>
              <Box sx={{ ...PANEL, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
                <DataScopeSelector value={newForm.data_scope} onChange={(v) => setNewForm({ ...newForm, data_scope: v })} />
                <RecruitScopeSelector value={newForm.recruit_data_scope} onChange={(v) => setNewForm({ ...newForm, recruit_data_scope: v })} />
                <ProjectScopeSelector value={newForm.project_data_scope} onChange={(v) => setNewForm({ ...newForm, project_data_scope: v })} />
              </Box>
            </Box>

            <Divider style={{ margin: 0 }} />

            <Box>
              <Text variant="subtitle2" sx={{ mb: 1, fontWeight: 600 }}>{t('role.perm.sectionMenusAndPerms')}</Text>
              <UnifiedMenuAndPermissions
                menuCodes={newForm.menu_codes}
                onMenuChange={(c) => setNewForm({ ...newForm, menu_codes: c })}
                permCodes={newPermCodes}
                onPermChange={setNewPermCodes}
              />
            </Box>
          </Box>
        </Form>
      </Modal>

      {/* Edit Role (Unified Basic Info + Data Scope + Menus & Permissions) */}
      <Modal
        open={editOpen}
        title={`${t('role.dialog.editTitle')} — ${roleToEdit?.name ?? ''}`}
        width={800}
        onCancel={() => setEditOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setEditOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" onClick={() => editRoleForm.submit()}>{t('common.action.save')}</Button>,
        ]}
      >
        <Form form={editRoleForm} layout="vertical" onFinish={handleEdit} initialValues={EMPTY_ROLE}>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2.5 }}>
            <Box>
              <Text variant="subtitle2" sx={{ mb: 1.5, fontWeight: 600 }}>{t('role.perm.sectionBasic')}</Text>
              <Box sx={GRID}>
                {/* The code is what the role was created with: it is shown, never asked for again. */}
                <Field label={t('role.field.code')} helperText={t('role.field.codeLockedHelper')}>
                  <Input value={roleToEdit?.code ?? ''} disabled />
                </Field>
                <Form.Item
                  name="name"
                  label={t('role.field.name')}
                  style={NO_ITEM_MARGIN}
                  rules={[{ required: true, message: t('role.toast.nameRequired') }]}
                >
                  <Input />
                </Form.Item>
                <Form.Item name="description" label={t('role.field.description')} style={NO_ITEM_MARGIN}>
                  <Input />
                </Form.Item>
              </Box>
            </Box>

            <Divider style={{ margin: 0 }} />

            <Box>
              <Text variant="subtitle2" sx={{ mb: 1, fontWeight: 600 }}>{t('role.perm.sectionDataScope')}</Text>
              <Box sx={{ ...PANEL, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
                <DataScopeSelector value={editForm.data_scope} onChange={(v) => setEditForm({ ...editForm, data_scope: v })} />
                <RecruitScopeSelector value={editForm.recruit_data_scope} onChange={(v) => setEditForm({ ...editForm, recruit_data_scope: v })} />
                <ProjectScopeSelector value={editForm.project_data_scope} onChange={(v) => setEditForm({ ...editForm, project_data_scope: v })} />
              </Box>
            </Box>

            <Divider style={{ margin: 0 }} />

            <Box>
              <Text variant="subtitle2" sx={{ mb: 1, fontWeight: 600 }}>{t('role.perm.sectionMenusAndPerms')}</Text>
              <UnifiedMenuAndPermissions
                menuCodes={editForm.menu_codes}
                onMenuChange={(c) => setEditForm({ ...editForm, menu_codes: c })}
                permCodes={editPermCodes}
                onPermChange={setEditPermCodes}
              />
            </Box>
          </Box>
        </Form>
      </Modal>

      {/* Delete */}
      <Modal
        open={deleteOpen}
        title={t('common.dialog.confirmDelete')}
        width={360}
        onCancel={() => setDeleteOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setDeleteOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" danger onClick={handleDelete}>{t('common.action.delete')}</Button>,
        ]}
      >
        <Alert type="warning" showIcon title={t('role.dialog.deleteConfirm', { name: roleToDelete?.name })} />
      </Modal>
    </Box>
  )
}
