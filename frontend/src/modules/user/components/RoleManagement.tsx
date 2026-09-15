import { useState, useEffect, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Box,
  Button,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  IconButton,
  TextField,
  Tooltip,
  Alert,
  FormControl,
  FormLabel,
  RadioGroup,
  FormControlLabel,
  Radio,
  Checkbox,
  FormGroup,
  Divider,
  Typography,
  Tab,
  Tabs,
} from '@mui/material'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon, Security as SecurityIcon } from '@mui/icons-material'
import { GridColDef } from '@mui/x-data-grid'
import { userApi, type Role, type Permission } from '../api'
import { useToast, DataTable } from '@/components'

// Fallback (Chinese) labels for menu permissions, used when no matching
// navigation translation exists for the menu code.
const DEFAULT_MENU_LABELS: Record<string, string> = {
  'menu:dashboard': '仪表盘',
  'menu:departments': '部门管理',
  'menu:employees': '员工管理',
  'menu:projects': '项目管理',
  'menu:allocation': '人员分配',
  'menu:hr': '招聘管理',
  'menu:assets': '资产管理',
  'menu:reports': '报表中心',
  'menu:settings': '系统设置',
  'menu:users': '用户管理',
}

const RESOURCE_LABELS: Record<string, string> = {
  menu: '菜单', user: '用户', wecom: '企业微信',
  employee: '员工', project: '项目', allocation: '分配', hr: '招聘', asset: '资产',
}

export function RoleManagement() {
  const [roles, setRoles] = useState<Role[]>([])
  const [allPermissions, setAllPermissions] = useState<Permission[]>([])
  const [createOpen, setCreateOpen] = useState(false)
  const [editOpen, setEditOpen] = useState(false)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [permOpen, setPermOpen] = useState(false)
  const [roleToEdit, setRoleToEdit] = useState<Role | null>(null)
  const [roleToDelete, setRoleToDelete] = useState<Role | null>(null)
  const [roleForPerms, setRoleForPerms] = useState<Role | null>(null)
  const [permTab, setPermTab] = useState(0)
  const [selectedPermCodes, setSelectedPermCodes] = useState<string[]>([])
  const [newForm, setNewForm] = useState({ code: '', name: '', description: '', menu_codes: [] as string[], data_scope: 'all' })
  const [editForm, setEditForm] = useState({ id: 0, name: '', description: '', menu_codes: [] as string[], data_scope: 'all' })
  const toast = useToast()
  const { t } = useTranslation()

  const loadRoles = async () => {
    try {
      const res = await userApi.listRoles()
      if (res.success && res.data) setRoles(res.data.items)
    } catch {
      toast.error(t('role.toast.loadFailed'))
    }
  }

  const loadPermissions = async () => {
    try {
      const res = await userApi.listPermissions()
      if (res.success && res.data) setAllPermissions(res.data.items)
    } catch { /* silent */ }
  }

  useEffect(() => { loadRoles(); loadPermissions() }, [])

  const handleCreate = async () => {
    if (!newForm.code || !newForm.name) { toast.error(t('role.toast.codeAndNameRequired')); return }
    try {
      const res = await userApi.createRole(newForm)
      if (res.success) {
        toast.success(t('role.toast.createSuccess'))
        setCreateOpen(false)
        setNewForm({ code: '', name: '', description: '', menu_codes: [], data_scope: 'all' })
        loadRoles()
      } else { toast.error(res.error?.message || t('role.toast.createFailed')) }
    } catch { toast.error(t('role.toast.createError')) }
  }

  const handleOpenEdit = (role: Role) => {
    setEditForm({ id: role.id, name: role.name, description: role.description || '', menu_codes: role.menu_codes || [], data_scope: role.data_scope || 'all' })
    setRoleToEdit(role)
    setEditOpen(true)
  }

  const handleEdit = async () => {
    if (!editForm.name) { toast.error(t('role.toast.nameRequired')); return }
    try {
      const res = await userApi.updateRole(editForm.id, { name: editForm.name, description: editForm.description, menu_codes: editForm.menu_codes, data_scope: editForm.data_scope })
      if (res.success) {
        toast.success(t('role.toast.updateSuccess'))
        setEditOpen(false)
        loadRoles()
      } else { toast.error(res.error?.message || t('role.toast.updateFailed')) }
    } catch { toast.error(t('role.toast.updateError')) }
  }

  const handleOpenPerms = async (role: Role) => {
    setRoleForPerms(role)
    setPermTab(0)
    try {
      const res = await userApi.getRolePermissions(role.id)
      setSelectedPermCodes(res.success && res.data ? res.data.permission_codes : [])
    } catch { setSelectedPermCodes([]) }
    setPermOpen(true)
  }

  const handleSavePerms = async () => {
    if (!roleForPerms) return
    try {
      const res = await userApi.setRolePermissions(roleForPerms.id, selectedPermCodes)
      if (res.success) { toast.success(t('role.toast.permSaveSuccess')); setPermOpen(false) }
      else { toast.error(res.error?.message || t('role.toast.saveFailed')) }
    } catch { toast.error(t('role.toast.permSaveError')) }
  }

  const togglePerm = (code: string) => {
    setSelectedPermCodes(prev => prev.includes(code) ? prev.filter(c => c !== code) : [...prev, code])
  }

  const toggleMenuCode = (code: string, codes: string[], setter: (c: string[]) => void) => {
    setter(codes.includes(code) ? codes.filter(c => c !== code) : [...codes, code])
  }

  const nonMenuPerms = allPermissions.filter(p => p.resource !== 'menu')
  const permGroups: Record<string, Permission[]> = {}
  for (const p of nonMenuPerms) {
    if (!permGroups[p.resource]) permGroups[p.resource] = []
    permGroups[p.resource].push(p)
  }

  // Menu checkboxes are derived from the permissions service (menu:* perms),
  // so adding a menu only requires a backend seed — no frontend change.
  const menuPermissions = useMemo(
    () => allPermissions.filter(p => p.resource === 'menu').sort((a, b) => a.code.localeCompare(b.code)),
    [allPermissions]
  )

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
      } else { toast.error(res.error?.message || t('role.toast.deleteFailed')) }
    } catch { toast.error(t('role.toast.deleteError')) }
  }

  const menuLabel = (code: string) => {
    const navKey = `nav.${code.split(':')[1]}`
    const translated = t(navKey, { defaultValue: '' })
    return translated || t(`user.menu.${code.split(':')[1]}`, { defaultValue: DEFAULT_MENU_LABELS[code] || code })
  }

  const MenuSelector = ({ codes, onChange }: { codes: string[], onChange: (c: string[]) => void }) => (
    <FormGroup row>
      {menuPermissions.map(p => (
        <FormControlLabel key={p.code} sx={{ width: '48%' }}
          control={<Checkbox size="small" checked={codes.includes(p.code)} onChange={() => toggleMenuCode(p.code, codes, onChange)} />}
          label={menuLabel(p.code)}
        />
      ))}
    </FormGroup>
  )

  const DataScopeSelector = ({ value, onChange }: { value: string, onChange: (v: string) => void }) => (
    <FormControl>
      <FormLabel>{t('role.field.dataScope')}</FormLabel>
      <RadioGroup row value={value} onChange={e => onChange(e.target.value)}>
        <FormControlLabel value="all" control={<Radio size="small" />} label={t('role.dataScope.all')} />
        <FormControlLabel value="department" control={<Radio size="small" />} label={t('role.dataScope.department')} />
      </RadioGroup>
    </FormControl>
  )

  const columns: GridColDef[] = [
    { field: 'code', headerName: t('role.field.code'), width: 140 },
    { field: 'name', headerName: t('role.field.name'), width: 140 },
    { field: 'description', headerName: t('role.field.description'), flex: 1 },
    {
      field: 'data_scope',
      headerName: t('role.field.dataScope'),
      width: 120,
      renderCell: (params) => (
        <Tooltip title={params.value === 'department' ? t('role.dataScope.department') : t('role.dataScope.all')}>
          <Chip label={params.value === 'department' ? t('role.dataScope.departmentShort') : t('role.dataScope.allShort')} size="small"
            color={params.value === 'department' ? 'warning' : 'default'} sx={{ height: 24 }} />
        </Tooltip>
      ),
    },
    {
      field: 'is_system',
      headerName: t('role.field.isSystem'),
      width: 90,
      renderCell: (params) => (
        <Chip label={params.value ? t('common.bool.yes') : t('common.bool.no')} size="small" color={params.value ? 'primary' : 'default'} />
      ),
    },
    {
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 130,
      sortable: false,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Tooltip title={t('common.action.edit')}>
            <IconButton size="small" onClick={() => handleOpenEdit(params.row)}>
              <EditIcon fontSize="small" />
            </IconButton>
          </Tooltip>
          <Tooltip title={t('role.action.permissions')}>
            <IconButton size="small" onClick={() => handleOpenPerms(params.row)}>
              <SecurityIcon fontSize="small" />
            </IconButton>
          </Tooltip>
          {!params.row.is_system && (
            <Tooltip title={t('common.action.delete')}>
              <IconButton size="small" color="error" onClick={() => handleOpenDelete(params.row)}>
                <DeleteIcon fontSize="small" />
              </IconButton>
            </Tooltip>
          )}
        </Box>
      ),
    },
  ]

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
      <Box sx={{ display: 'flex', justifyContent: 'flex-end' }}>
        <Button variant="contained" startIcon={<AddIcon />} onClick={() => setCreateOpen(true)}>
          {t('role.action.create')}
        </Button>
      </Box>
      <Box sx={{ height: 500 }}>
        <DataTable
          rows={roles} columns={columns} getRowId={(row) => row.id}
          initialState={{ pagination: { paginationModel: { pageSize: 20 } } }}
          pageSizeOptions={[10, 20, 50]}
        />
      </Box>

      {/* Create */}
      <Dialog open={createOpen} onClose={() => setCreateOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('role.dialog.createTitle')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField label={`${t('role.field.code')} *`} value={newForm.code} onChange={(e) => setNewForm({ ...newForm, code: e.target.value })} fullWidth helperText={t('role.field.codeHelper')} />
            <TextField label={`${t('role.field.name')} *`} value={newForm.name} onChange={(e) => setNewForm({ ...newForm, name: e.target.value })} fullWidth />
            <TextField label={t('role.field.description')} value={newForm.description} onChange={(e) => setNewForm({ ...newForm, description: e.target.value })} fullWidth multiline rows={2} />
            <Divider />
            <FormLabel>{t('role.field.accessibleMenus')}</FormLabel>
            <MenuSelector codes={newForm.menu_codes} onChange={(c) => setNewForm({ ...newForm, menu_codes: c })} />
            <Divider />
            <DataScopeSelector value={newForm.data_scope} onChange={(v) => setNewForm({ ...newForm, data_scope: v })} />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setCreateOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleCreate}>{t('common.action.create')}</Button>
        </DialogActions>
      </Dialog>

      {/* Edit */}
      <Dialog open={editOpen} onClose={() => setEditOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('role.dialog.editTitle')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField label={t('role.field.code')} value={roleToEdit?.code} fullWidth disabled helperText={t('role.field.codeLockedHelper')} />
            <TextField label={`${t('role.field.name')} *`} value={editForm.name} onChange={(e) => setEditForm({ ...editForm, name: e.target.value })} fullWidth />
            <TextField label={t('role.field.description')} value={editForm.description} onChange={(e) => setEditForm({ ...editForm, description: e.target.value })} fullWidth multiline rows={2} />
            <Divider />
            <FormLabel>{t('role.field.accessibleMenus')}</FormLabel>
            <MenuSelector codes={editForm.menu_codes} onChange={(c) => setEditForm({ ...editForm, menu_codes: c })} />
            <Divider />
            <DataScopeSelector value={editForm.data_scope} onChange={(v) => setEditForm({ ...editForm, data_scope: v })} />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setEditOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleEdit}>{t('common.action.save')}</Button>
        </DialogActions>
      </Dialog>

      {/* Permissions */}
      <Dialog open={permOpen} onClose={() => setPermOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('role.dialog.permissionsTitle', { name: roleForPerms?.name })}</DialogTitle>
        <DialogContent sx={{ p: 0 }}>
          <Tabs value={permTab} onChange={(_, v) => setPermTab(v)} sx={{ borderBottom: 1, borderColor: 'divider', px: 2 }}>
            <Tab label={t('role.perm.tab.menu')} />
            <Tab label={t('role.perm.tab.actions')} />
          </Tabs>
          <Box sx={{ p: 2 }}>
            {permTab === 0 && (
              <FormGroup row>
                {allPermissions.filter(p => p.resource === 'menu').map(p => (
                  <FormControlLabel key={p.code} sx={{ width: '48%' }}
                    control={<Checkbox size="small" checked={selectedPermCodes.includes(p.code)} onChange={() => togglePerm(p.code)} />}
                    label={p.name}
                  />
                ))}
              </FormGroup>
            )}
            {permTab === 1 && (
              <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
                {Object.entries(permGroups).map(([resource, perms]) => (
                  <Box key={resource}>
                    <Typography variant="caption" color="text.secondary" sx={{ fontWeight: 600, display: 'block', mb: 0.5 }}>
                      {t(`role.resource.${resource}`, RESOURCE_LABELS[resource] || resource)}
                    </Typography>
                    <FormGroup row>
                      {perms.map(p => (
                        <FormControlLabel key={p.code} sx={{ width: '48%' }}
                          control={<Checkbox size="small" checked={selectedPermCodes.includes(p.code)} onChange={() => togglePerm(p.code)} />}
                          label={p.name}
                        />
                      ))}
                    </FormGroup>
                  </Box>
                ))}
                {Object.keys(permGroups).length === 0 && (
                  <Typography variant="body2" color="text.secondary">{t('role.perm.noActionPerms')}</Typography>
                )}
              </Box>
            )}
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setPermOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleSavePerms}>{t('common.action.save')}</Button>
        </DialogActions>
      </Dialog>

      {/* Delete */}
      <Dialog open={deleteOpen} onClose={() => setDeleteOpen(false)} maxWidth="xs">
        <DialogTitle>{t('common.dialog.confirmDelete')}</DialogTitle>
        <DialogContent>
          <Alert severity="warning">{t('role.dialog.deleteConfirm', { name: roleToDelete?.name })}</Alert>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDeleteOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" color="error" onClick={handleDelete}>{t('common.action.delete')}</Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}
