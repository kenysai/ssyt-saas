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
  Paper,
  Grid,
} from '@mui/material'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon } from '@mui/icons-material'
import type { ColumnDef } from '@/components/table/types'
import { userApi, type Role, type Permission, type MenuDef } from '../api'
import { missingNeeds } from '../menuNeeds'
import { InfoHint, useToast, DataTable, DEFAULT_PAGE_SIZE, PAGE_SIZE_OPTIONS } from '@/components'
import { apiErrorMessage, envelopeErrorMessage } from '@/utils/apiError'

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
  const [newForm, setNewForm] = useState({ code: '', name: '', description: '', menu_codes: [] as string[], data_scope: 'all', recruit_data_scope: 'all', project_data_scope: 'own' })
  const [editForm, setEditForm] = useState({ id: 0, name: '', description: '', menu_codes: [] as string[], data_scope: 'all', recruit_data_scope: 'all', project_data_scope: 'own' })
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
        const missing = missingNeeds(menus, newForm.menu_codes, newPermCodes)
        const finalPerms = Array.from(new Set([...newPermCodes, ...missing.map((m) => m.anyOf[0]).filter(Boolean)]))
        if (res.data?.id && finalPerms.length > 0) {
          await userApi.setRolePermissions(res.data.id, finalPerms).catch(() => undefined)
        }
        toast.success(t('role.toast.createSuccess'))
        setCreateOpen(false)
        setNewForm({ code: '', name: '', description: '', menu_codes: [], data_scope: 'all', recruit_data_scope: 'all', project_data_scope: 'own' })
        setNewPermCodes([])
        loadRoles()
      } else { toast.error(envelopeErrorMessage(res, t('role.toast.createFailed'))) }
    } catch (e) { toast.error(apiErrorMessage(e, t('role.toast.createError'))) }
  }

  const handleOpenEdit = async (role: Role) => {
    setEditPermCodes([])
    userApi.getRolePermissions(role.id).then((res) => { if (res.success && res.data) setEditPermCodes(res.data.permission_codes) }).catch(() => undefined)
    setEditForm({ id: role.id, name: role.name, description: role.description || '', menu_codes: role.menu_codes || [], data_scope: role.data_scope || 'all', recruit_data_scope: role.recruit_data_scope || 'all', project_data_scope: role.project_data_scope || 'own' })
    setRoleToEdit(role)
    setEditOpen(true)
  }

  const handleEdit = async () => {
    if (!editForm.name) { toast.error(t('role.toast.nameRequired')); return }
    try {
      const res = await userApi.updateRole(editForm.id, { name: editForm.name, description: editForm.description, menu_codes: editForm.menu_codes, data_scope: editForm.data_scope, recruit_data_scope: editForm.recruit_data_scope, project_data_scope: editForm.project_data_scope })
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
      <Alert severity="warning" sx={{ mb: 1.5 }}>
        {missing.map((m) => (
          <Box key={`${m.menu.code}-${m.anyOf.join()}`}>
            {t('role.warning.menuNeeds', { menu: menuLabel(m.menu), permissions: m.anyOf.map(permName).join(' / ') })}
          </Box>
        ))}
      </Alert>
    )
  }

  const DataScopeSelector = ({ value, onChange }: { value: string, onChange: (v: string) => void }) => (
    <FormControl fullWidth>
      <FormLabel sx={{ fontSize: '0.8125rem', fontWeight: 600, display: 'flex', alignItems: 'center' }}>
        {t('role.field.dataScope')}
        {value === 'own' && <InfoHint title={t('role.dataScope.ownLimits')} />}
      </FormLabel>
      <RadioGroup row value={value} onChange={e => onChange(e.target.value)}>
        <FormControlLabel value="all" control={<Radio size="small" />} label={t('role.dataScope.all')} />
        <FormControlLabel value="department" control={<Radio size="small" />} label={t('role.dataScope.department')} />
        <FormControlLabel value="own" control={<Radio size="small" />} label={t('role.dataScope.own')} />
      </RadioGroup>
      {value === 'department' && <Alert severity="warning" sx={{ mt: 0.5, py: 0.5 }}>{t('role.dataScope.departmentLimits')}</Alert>}
    </FormControl>
  )

  const RecruitScopeSelector = ({ value, onChange }: { value: string, onChange: (v: string) => void }) => (
    <FormControl fullWidth>
      <FormLabel sx={{ fontSize: '0.8125rem', fontWeight: 600 }}>{t('role.field.recruitDataScope')}</FormLabel>
      <RadioGroup row value={value} onChange={e => onChange(e.target.value)}>
        <FormControlLabel value="all" control={<Radio size="small" />} label={t('role.recruitDataScope.all')} />
        <FormControlLabel value="department" control={<Radio size="small" />} label={t('role.recruitDataScope.department')} />
        <FormControlLabel value="own" control={<Radio size="small" />} label={t('role.recruitDataScope.own')} />
      </RadioGroup>
    </FormControl>
  )

  const ProjectScopeSelector = ({ value, onChange }: { value: string, onChange: (v: string) => void }) => (
    <FormControl fullWidth>
      <FormLabel sx={{ fontSize: '0.8125rem', fontWeight: 600, display: 'flex', alignItems: 'center' }}>
        {t('role.field.projectDataScope')}
        <InfoHint title={t('role.projectDataScope.fieldHint')} />
      </FormLabel>
      <RadioGroup row value={value} onChange={e => onChange(e.target.value)}>
        <FormControlLabel value="bu" control={<Radio size="small" />} label={t('role.projectDataScope.bu')} />
        <FormControlLabel value="own" control={<Radio size="small" />} label={t('role.projectDataScope.own')} />
      </RadioGroup>
      {value === 'bu' && <Alert severity="info" sx={{ mt: 0.5, py: 0.5 }}>{t('role.projectDataScope.buHint')}</Alert>}
    </FormControl>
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
            <Paper
              key={m.code}
              variant="outlined"
              sx={{
                px: 1.5,
                py: 1,
                display: 'flex',
                flexDirection: { xs: 'column', sm: 'row' },
                alignItems: { xs: 'flex-start', sm: 'center' },
                gap: 1.5,
                bgcolor: menuChecked ? 'action.hover' : 'background.paper',
              }}
            >
              <Box sx={{ width: { xs: '100%', sm: 170 }, flexShrink: 0, display: 'flex', alignItems: 'center' }}>
                <FormControlLabel
                  sx={{ m: 0 }}
                  control={<Checkbox size="small" checked={menuChecked} onChange={() => toggleMenu(m)} />}
                  label={<Typography variant="body2" sx={{ fontWeight: 600 }}>{menuLabel(m)}</Typography>}
                />
              </Box>
              <Divider orientation="vertical" flexItem sx={{ display: { xs: 'none', sm: 'block' } }} />
              <Box sx={{ flex: 1, minWidth: 0 }}>
                {modulePerms.length > 0 ? (
                  <FormGroup row sx={{ gap: 0.5 }}>
                    {modulePerms.map(p => (
                      <FormControlLabel
                        key={p.code}
                        sx={{ mr: 1.5, my: 0 }}
                        control={<Checkbox size="small" checked={permCodes.includes(p.code)} onChange={() => togglePermCode(p.code)} />}
                        label={<Typography variant="body2">{p.name}</Typography>}
                      />
                    ))}
                  </FormGroup>
                ) : (
                  <Typography variant="caption" color="text.secondary">{t('role.perm.noActionPerms')}</Typography>
                )}
              </Box>
            </Paper>
          )
        })}
        {unmappedResources.map(resource => (
          <Paper key={resource} variant="outlined" sx={{ px: 1.5, py: 1, display: 'flex', alignItems: 'center', gap: 1.5 }}>
            <Box sx={{ width: 170, flexShrink: 0 }}>
              <Typography variant="body2" sx={{ fontWeight: 600 }}>{t(`role.resource.${resource}`, resource)}</Typography>
            </Box>
            <Divider orientation="vertical" flexItem />
            <FormGroup row sx={{ flex: 1, gap: 0.5 }}>
              {(permGroups[resource] ?? []).map(p => (
                <FormControlLabel
                  key={p.code}
                  sx={{ mr: 1.5, my: 0 }}
                  control={<Checkbox size="small" checked={permCodes.includes(p.code)} onChange={() => togglePermCode(p.code)} />}
                  label={<Typography variant="body2">{p.name}</Typography>}
                />
              ))}
            </FormGroup>
          </Paper>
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
        const color = scope === 'department' ? 'warning' : scope === 'own' ? 'info' : 'default'
        return (
          <Tooltip title={title}>
            <Chip label={label} size="small" color={color} sx={{ height: 24 }} />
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
        const color = scope === 'department' ? 'warning' : scope === 'own' ? 'info' : 'default'
        return (
          <Tooltip title={title}>
            <Chip label={label} size="small" color={color} sx={{ height: 24 }} />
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
            <Chip label={label} size="small" color={scope === 'bu' ? 'warning' : 'info'} sx={{ height: 24 }} />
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
      width: 80,
      sortable: false,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Tooltip title={t('common.action.edit')}>
            <IconButton size="small" onClick={(e) => { e.stopPropagation(); handleOpenEdit(params.row) }}>
              <EditIcon fontSize="small" />
            </IconButton>
          </Tooltip>
          {!params.row.is_system && (
            <Tooltip title={t('common.action.delete')}>
              <IconButton size="small" color="error" onClick={(e) => { e.stopPropagation(); handleOpenDelete(params.row) }}>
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
        <Button variant="contained" startIcon={<AddIcon />} onClick={() => { setNewPermCodes([]); setCreateOpen(true) }}>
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
          pageSizeOptions={PAGE_SIZE_OPTIONS}
          sx={{ '& .MuiDataGrid-row': { cursor: 'pointer' } }}
        />
      </Box>

      {/* Create Role (Unified Basic Info + Data Scope + Menus & Permissions) */}
      <Dialog open={createOpen} onClose={() => setCreateOpen(false)} maxWidth="md" fullWidth>
        <DialogTitle>{t('role.dialog.createTitle')}</DialogTitle>
        <DialogContent dividers>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2.5 }}>
            <Box>
              <Typography variant="subtitle2" sx={{ mb: 1.5, fontWeight: 600 }}>{t('role.perm.sectionBasic')}</Typography>
              <Grid container spacing={2}>
                <Grid size={{ xs: 12, sm: 4 }}>
                  <TextField size="small" label={`${t('role.field.code')} *`} value={newForm.code} onChange={(e) => setNewForm({ ...newForm, code: e.target.value })} fullWidth helperText={t('role.field.codeHelper')} />
                </Grid>
                <Grid size={{ xs: 12, sm: 4 }}>
                  <TextField size="small" label={`${t('role.field.name')} *`} value={newForm.name} onChange={(e) => setNewForm({ ...newForm, name: e.target.value })} fullWidth />
                </Grid>
                <Grid size={{ xs: 12, sm: 4 }}>
                  <TextField size="small" label={t('role.field.description')} value={newForm.description} onChange={(e) => setNewForm({ ...newForm, description: e.target.value })} fullWidth />
                </Grid>
              </Grid>
            </Box>

            <Divider />

            <Box>
              <Typography variant="subtitle2" sx={{ mb: 1, fontWeight: 600 }}>{t('role.perm.sectionDataScope')}</Typography>
              <Paper variant="outlined" sx={{ p: 2, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
                <DataScopeSelector value={newForm.data_scope} onChange={(v) => setNewForm({ ...newForm, data_scope: v })} />
                <RecruitScopeSelector value={newForm.recruit_data_scope} onChange={(v) => setNewForm({ ...newForm, recruit_data_scope: v })} />
                <ProjectScopeSelector value={newForm.project_data_scope} onChange={(v) => setNewForm({ ...newForm, project_data_scope: v })} />
              </Paper>
            </Box>

            <Divider />

            <Box>
              <Typography variant="subtitle2" sx={{ mb: 1, fontWeight: 600 }}>{t('role.perm.sectionMenusAndPerms')}</Typography>
              <UnifiedMenuAndPermissions
                menuCodes={newForm.menu_codes}
                onMenuChange={(c) => setNewForm({ ...newForm, menu_codes: c })}
                permCodes={newPermCodes}
                onPermChange={setNewPermCodes}
              />
            </Box>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setCreateOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleCreate}>{t('common.action.create')}</Button>
        </DialogActions>
      </Dialog>

      {/* Edit Role (Unified Basic Info + Data Scope + Menus & Permissions) */}
      <Dialog open={editOpen} onClose={() => setEditOpen(false)} maxWidth="md" fullWidth>
        <DialogTitle>{t('role.dialog.editTitle')} — {roleToEdit?.name}</DialogTitle>
        <DialogContent dividers>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2.5 }}>
            <Box>
              <Typography variant="subtitle2" sx={{ mb: 1.5, fontWeight: 600 }}>{t('role.perm.sectionBasic')}</Typography>
              <Grid container spacing={2}>
                <Grid size={{ xs: 12, sm: 4 }}>
                  <TextField size="small" label={t('role.field.code')} value={roleToEdit?.code ?? ''} fullWidth disabled helperText={t('role.field.codeLockedHelper')} />
                </Grid>
                <Grid size={{ xs: 12, sm: 4 }}>
                  <TextField size="small" label={`${t('role.field.name')} *`} value={editForm.name} onChange={(e) => setEditForm({ ...editForm, name: e.target.value })} fullWidth />
                </Grid>
                <Grid size={{ xs: 12, sm: 4 }}>
                  <TextField size="small" label={t('role.field.description')} value={editForm.description} onChange={(e) => setEditForm({ ...editForm, description: e.target.value })} fullWidth />
                </Grid>
              </Grid>
            </Box>

            <Divider />

            <Box>
              <Typography variant="subtitle2" sx={{ mb: 1, fontWeight: 600 }}>{t('role.perm.sectionDataScope')}</Typography>
              <Paper variant="outlined" sx={{ p: 2, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
                <DataScopeSelector value={editForm.data_scope} onChange={(v) => setEditForm({ ...editForm, data_scope: v })} />
                <RecruitScopeSelector value={editForm.recruit_data_scope} onChange={(v) => setEditForm({ ...editForm, recruit_data_scope: v })} />
                <ProjectScopeSelector value={editForm.project_data_scope} onChange={(v) => setEditForm({ ...editForm, project_data_scope: v })} />
              </Paper>
            </Box>

            <Divider />

            <Box>
              <Typography variant="subtitle2" sx={{ mb: 1, fontWeight: 600 }}>{t('role.perm.sectionMenusAndPerms')}</Typography>
              <UnifiedMenuAndPermissions
                menuCodes={editForm.menu_codes}
                onMenuChange={(c) => setEditForm({ ...editForm, menu_codes: c })}
                permCodes={editPermCodes}
                onPermChange={setEditPermCodes}
              />
            </Box>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setEditOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleEdit}>{t('common.action.save')}</Button>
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
