import { useState, useEffect, useCallback } from 'react'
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
} from '@mui/material'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon, Security as SecurityIcon } from '@mui/icons-material'
import { GridColDef } from '@mui/x-data-grid'
import { userApi, type Role, type Permission, type MenuDef } from '../api'
import { missingNeeds } from '../menuNeeds'
import { useToast, DataTable } from '@/components'
import { apiErrorMessage, envelopeErrorMessage } from '@/utils/apiError'

export function RoleManagement() {
  const [roles, setRoles] = useState<Role[]>([])
  const [allPermissions, setAllPermissions] = useState<Permission[]>([])
  const [menus, setMenus] = useState<MenuDef[]>([])
  const [editPermCodes, setEditPermCodes] = useState<string[]>([]) // what the role being edited may do, to warn about its menus
  const [createOpen, setCreateOpen] = useState(false)
  const [editOpen, setEditOpen] = useState(false)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [permOpen, setPermOpen] = useState(false)
  const [roleToEdit, setRoleToEdit] = useState<Role | null>(null)
  const [roleToDelete, setRoleToDelete] = useState<Role | null>(null)
  const [roleForPerms, setRoleForPerms] = useState<Role | null>(null)
  const [selectedPermCodes, setSelectedPermCodes] = useState<string[]>([])
  const [newForm, setNewForm] = useState({ code: '', name: '', description: '', menu_codes: [] as string[], data_scope: 'all', recruit_data_scope: 'all' })
  const [editForm, setEditForm] = useState({ id: 0, name: '', description: '', menu_codes: [] as string[], data_scope: 'all', recruit_data_scope: 'all' })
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

  const handleCreate = async () => {
    if (!newForm.code || !newForm.name) { toast.error(t('role.toast.codeAndNameRequired')); return }
    try {
      const res = await userApi.createRole(newForm)
      if (res.success) {
        const missing = missingNeeds(menus, newForm.menu_codes, [])
        if (res.data?.id && missing.length > 0) {
          const autoPerms = Array.from(new Set(missing.map((m) => m.anyOf[0]).filter(Boolean)))
          if (autoPerms.length > 0) {
            await userApi.setRolePermissions(res.data.id, autoPerms).catch(() => undefined)
          }
        }
        toast.success(t('role.toast.createSuccess'))
        setCreateOpen(false)
        setNewForm({ code: '', name: '', description: '', menu_codes: [], data_scope: 'all', recruit_data_scope: 'all' })
        loadRoles()
      } else { toast.error(envelopeErrorMessage(res, t('role.toast.createFailed'))) }
    } catch (e) { toast.error(apiErrorMessage(e, t('role.toast.createError'))) }
  }

  const handleOpenEdit = async (role: Role) => {
    setEditPermCodes([])
    userApi.getRolePermissions(role.id).then((res) => { if (res.success && res.data) setEditPermCodes(res.data.permission_codes) }).catch(() => undefined)
    setEditForm({ id: role.id, name: role.name, description: role.description || '', menu_codes: role.menu_codes || [], data_scope: role.data_scope || 'all', recruit_data_scope: role.recruit_data_scope || 'all' })
    setRoleToEdit(role)
    setEditOpen(true)
  }

  const handleEdit = async () => {
    if (!editForm.name) { toast.error(t('role.toast.nameRequired')); return }
    try {
      const res = await userApi.updateRole(editForm.id, { name: editForm.name, description: editForm.description, menu_codes: editForm.menu_codes, data_scope: editForm.data_scope, recruit_data_scope: editForm.recruit_data_scope })
      if (res.success) {
        const missing = missingNeeds(menus, editForm.menu_codes, editPermCodes)
        if (missing.length > 0) {
          const nextPerms = Array.from(new Set([...editPermCodes, ...missing.map((m) => m.anyOf[0]).filter(Boolean)]))
          await userApi.setRolePermissions(editForm.id, nextPerms).catch(() => undefined)
        }
        toast.success(t('role.toast.updateSuccess'))
        setEditOpen(false)
        loadRoles()
      } else { toast.error(envelopeErrorMessage(res, t('role.toast.updateFailed'))) }
    } catch (e) { toast.error(apiErrorMessage(e, t('role.toast.updateError'))) }
  }

  const handleOpenPerms = async (role: Role) => {
    setRoleForPerms(role)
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
      else { toast.error(envelopeErrorMessage(res, t('role.toast.saveFailed'))) }
    } catch (e) { toast.error(apiErrorMessage(e, t('role.toast.permSaveError'))) }
  }

  const togglePerm = (code: string) => {
    setSelectedPermCodes(prev => prev.includes(code) ? prev.filter(c => c !== code) : [...prev, code])
  }

  const toggleMenuCode = (code: string, codes: string[], setter: (c: string[]) => void) => {
    setter(codes.includes(code) ? codes.filter(c => c !== code) : [...codes, code])
  }

  // Permissions say what a role may read and do, grouped by what they are about. Menus are set on the role itself.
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

  // The sidebar's name for a menu, translated; the server's own name when there is none.
  const MENU_NAV_KEYS: Record<string, string> = {
    'menu:dashboard': 'nav.dashboard', 'menu:departments': 'nav.departments', 'menu:employees': 'nav.employees',
    'menu:projects': 'nav.projects', 'menu:allocation': 'nav.allocation', 'menu:hr': 'nav.hr', 'menu:assets': 'nav.assets',
    'menu:reports': 'nav.reports', 'menu:tools': 'nav.tools', 'menu:system-settings': 'nav.systemSettings',
  }
  const menuLabel = (m: MenuDef) => (MENU_NAV_KEYS[m.code] ? t(MENU_NAV_KEYS[m.code], { defaultValue: m.name }) : m.name)

  // A menu shown without the permission its page reads with opens to a 403: say so while the role is being set up.
  const NeedsWarning = ({ menuCodes, permCodes }: { menuCodes: string[], permCodes: string[] }) => {
    const missing = missingNeeds(menus, menuCodes, permCodes)
    if (missing.length === 0) return null
    return (
      <Alert severity="warning" sx={{ mt: 1 }}>
        {missing.map((m) => (
          <Box key={`${m.menu.code}-${m.anyOf.join()}`}>
            {t('role.warning.menuNeeds', { menu: menuLabel(m.menu), permissions: m.anyOf.map(permName).join(' / ') })}
          </Box>
        ))}
      </Alert>
    )
  }

  const MenuSelector = ({ codes, onChange }: { codes: string[], onChange: (c: string[]) => void }) => (
    <FormGroup row>
      {menus.map(m => (
        <FormControlLabel key={m.code} sx={{ width: '48%' }}
          control={<Checkbox size="small" checked={codes.includes(m.code)} onChange={() => toggleMenuCode(m.code, codes, onChange)} />}
          label={menuLabel(m)}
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
        <FormControlLabel value="own" control={<Radio size="small" />} label={t('role.dataScope.own')} />
      </RadioGroup>
      {value === 'department' && <Alert severity="warning" sx={{ mt: 1 }}>{t('role.dataScope.departmentLimits')}</Alert>}
      {value === 'own' && <Alert severity="info" sx={{ mt: 1 }}>{t('role.dataScope.ownLimits')}</Alert>}
    </FormControl>
  )

  // Whose candidates the recruitment pages show; independent of the data scope above.
  const RecruitScopeSelector = ({ value, onChange }: { value: string, onChange: (v: string) => void }) => (
    <FormControl>
      <FormLabel>{t('role.field.recruitDataScope')}</FormLabel>
      <RadioGroup row value={value} onChange={e => onChange(e.target.value)}>
        <FormControlLabel value="all" control={<Radio size="small" />} label={t('role.recruitDataScope.all')} />
        <FormControlLabel value="department" control={<Radio size="small" />} label={t('role.recruitDataScope.department')} />
        <FormControlLabel value="own" control={<Radio size="small" />} label={t('role.recruitDataScope.own')} />
      </RadioGroup>
    </FormControl>
  )

  const columns: GridColDef[] = [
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
        const color = scope === 'department' ? 'warning' : scope === 'own' ? 'info' : 'default'
        return (
          <Tooltip title={title}>
            <Chip label={label} size="small" color={color} sx={{ height: 24 }} />
          </Tooltip>
        )
      },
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
      width: 108,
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
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, flex: 1, minHeight: 0, height: '100%' }}>
      <Box sx={{ display: 'flex', justifyContent: 'flex-end', flexShrink: 0 }}>
        <Button variant="contained" startIcon={<AddIcon />} onClick={() => setCreateOpen(true)}>
          {t('role.action.create')}
        </Button>
      </Box>
      <Box sx={{ flex: 1, minHeight: 360, display: 'flex', flexDirection: 'column' }}>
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
            <RecruitScopeSelector value={newForm.recruit_data_scope} onChange={(v) => setNewForm({ ...newForm, recruit_data_scope: v })} />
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
            <NeedsWarning menuCodes={editForm.menu_codes} permCodes={editPermCodes} />
            <Divider />
            <DataScopeSelector value={editForm.data_scope} onChange={(v) => setEditForm({ ...editForm, data_scope: v })} />
            <RecruitScopeSelector value={editForm.recruit_data_scope} onChange={(v) => setEditForm({ ...editForm, recruit_data_scope: v })} />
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
          <Box sx={{ p: 2 }}>
            <NeedsWarning menuCodes={roleForPerms?.menu_codes ?? []} permCodes={selectedPermCodes} />
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, mt: 1 }}>
                {Object.entries(permGroups).map(([resource, perms]) => (
                  <Box key={resource}>
                    <Typography variant="caption" color="text.secondary" sx={{ fontWeight: 600, display: 'block', mb: 0.5 }}>
                      {t(`role.resource.${resource}`, resource)}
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
