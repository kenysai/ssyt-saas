import { useState, useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Card,
  Box,
  Button,
  TextField,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  Chip,
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  Menu,
  ListItemIcon,
  ListItemText,
  IconButton,
  Tooltip,
  Alert,
  Typography,
} from '@mui/material'
import {
  Add as AddIcon,
  Refresh as RefreshIcon,
  Edit as EditIcon,
  Delete as DeleteIcon,
  AdminPanelSettings as RoleIcon,
  Visibility as ViewIcon,
  MoreVert as MoreVertIcon,
  Block as BlockIcon,
  CheckCircle as EnableIcon,
} from '@mui/icons-material'
import { GridColDef } from '@mui/x-data-grid'
import { userApi, type User, type Role } from '../api'
import { useToast, PageToolbar, DataTable } from '@/components'
import { usePageActions } from '@/hooks/usePageActions'

export function UserListPage({ embedded = false }: { embedded?: boolean }) {
  const [users, setUsers] = useState<User[]>([])
  const [roles, setRoles] = useState<Role[]>([])
  const [loading, setLoading] = useState(false)
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(0)
  const [pageSize, setPageSize] = useState(20)
  const [search, setSearch] = useState('')
  const [statusFilter, setStatusFilter] = useState('')

  // Dialogs
  const [roleDialogOpen, setRoleDialogOpen] = useState(false)
  const [selectedUser, setSelectedUser] = useState<User | null>(null)
  const [selectedRoleIds, setSelectedRoleIds] = useState<number[]>([])

  // Create user dialog
  const [createDialogOpen, setCreateDialogOpen] = useState(false)
  const [newUserForm, setNewUserForm] = useState({ username: '', password: '', name: '' })

  // Edit user dialog
  const [editDialogOpen, setEditDialogOpen] = useState(false)
  const [editUserForm, setEditUserForm] = useState({ id: '', name: '', password: '' })

  // Delete user dialog
  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false)
  const [userToDelete, setUserToDelete] = useState<User | null>(null)

  // User detail dialog
  const [detailDialogOpen, setDetailDialogOpen] = useState(false)
  const [userDetail, setUserDetail] = useState<User | null>(null)
  const [detailLoading, setDetailLoading] = useState(false)

  const [rowMenuAnchor, setRowMenuAnchor] = useState<null | HTMLElement>(null)
  const [rowMenuUser, setRowMenuUser] = useState<User | null>(null)

  const toast = useToast()
  const { t } = useTranslation()

  const loadUsers = async () => {
    setLoading(true)
    try {
      const res = await userApi.listUsers({
        status: statusFilter || undefined,
        search: search || undefined,
        page: page + 1,
        page_size: pageSize,
      })
      if (res.success && res.data) {
        setUsers(res.data.items)
        setTotal(res.data.total)
      }
    } catch {
      toast.error(t('user.toast.loadFailed'))
    } finally {
      setLoading(false)
    }
  }

  const loadRoles = async () => {
    try {
      const res = await userApi.listRoles()
      if (res.success && res.data) setRoles(res.data.items)
    } catch {
      console.error('Failed to load roles')
    }
  }

  useEffect(() => {
    loadUsers()
    loadRoles()
  }, [page, pageSize, statusFilter])

  const handleSearch = () => { setPage(0); loadUsers() }

  const handleOpenRoleDialog = (user: User) => {
    setSelectedUser(user)
    setSelectedRoleIds(user.roles?.map(r => r.id) || [])
    setRoleDialogOpen(true)
  }

  const handleSaveRoles = async () => {
    if (!selectedUser) return
    try {
      const res = await userApi.setUserRoles(selectedUser.id, selectedRoleIds)
      if (res.success) {
        toast.success(t('user.toast.roleSetSuccess'))
        setRoleDialogOpen(false)
        loadUsers()
      } else { toast.error(res.error?.message || t('user.toast.setFailed')) }
    } catch { toast.error(t('user.toast.setRoleError')) }
  }

  const handleUpdateStatus = async (userId: string, status: string) => {
    try {
      const res = await userApi.updateUser(userId, { status })
      if (res.success) { toast.success(t('user.toast.statusUpdateSuccess')); loadUsers() }
      else { toast.error(res.error?.message || t('user.toast.updateFailed')) }
    } catch { toast.error(t('user.toast.updateStatusError')) }
  }

  const handleCreateUser = async () => {
    if (!newUserForm.username || !newUserForm.password || !newUserForm.name) {
      toast.error(t('common.toast.fillRequired')); return
    }
    if (newUserForm.password.length < 6) { toast.error(t('user.toast.passwordTooShort')); return }
    try {
      const res = await userApi.createUser(newUserForm)
      if (res.success) {
        toast.success(t('user.toast.createSuccess'))
        setCreateDialogOpen(false)
        setNewUserForm({ username: '', password: '', name: '' })
        loadUsers()
      } else { toast.error(res.error?.message || t('user.toast.createFailed')) }
    } catch { toast.error(t('user.toast.createError')) }
  }

  const handleOpenEditDialog = (user: User) => {
    setEditUserForm({ id: user.id, name: user.name, password: '' })
    setEditDialogOpen(true)
  }

  const handleEditUser = async () => {
    if (!editUserForm.name) { toast.error(t('user.toast.nameRequired')); return }
    if (editUserForm.password && editUserForm.password.length < 6) { toast.error(t('user.toast.passwordTooShort')); return }
    try {
      const res = await userApi.updateUser(editUserForm.id, {
        name: editUserForm.name,
        password: editUserForm.password || undefined,
      })
      if (res.success) {
        toast.success(t('user.toast.updateSuccess'))
        setEditDialogOpen(false)
        loadUsers()
      } else { toast.error(res.error?.message || t('user.toast.updateFailed')) }
    } catch { toast.error(t('user.toast.updateError')) }
  }

  const handleOpenDeleteDialog = (user: User) => { setUserToDelete(user); setDeleteDialogOpen(true) }

  const handleDeleteUser = async () => {
    if (!userToDelete) return
    try {
      const res = await userApi.deleteUser(userToDelete.id)
      if (res.success) {
        toast.success(t('user.toast.deleteSuccess'))
        setDeleteDialogOpen(false)
        setUserToDelete(null)
        loadUsers()
      } else { toast.error(res.error?.message || t('user.toast.deleteFailed')) }
    } catch { toast.error(t('user.toast.deleteError')) }
  }

  const handleOpenDetailDialog = async (user: User) => {
    setDetailLoading(true)
    setDetailDialogOpen(true)
    try {
      const res = await userApi.getUser(user.id)
      if (res.success && res.data) { setUserDetail(res.data) }
      else { toast.error(res.error?.message || t('user.toast.detailFailed')); setDetailDialogOpen(false) }
    } catch { toast.error(t('user.toast.detailFailed')); setDetailDialogOpen(false) }
    finally { setDetailLoading(false) }
  }

  const columns: GridColDef[] = [
    { field: 'id', headerName: t('user.field.id'), width: 150 },
    { field: 'username', headerName: t('user.field.username'), width: 120 },
    { field: 'name', headerName: t('common.label.name'), width: 120 },
    {
      field: 'auth_type', headerName: t('user.field.authType'), width: 100,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Chip label={params.value === 'local' ? t('user.authType.local') : t('user.authType.wecom')} size="small" color={params.value === 'local' ? 'primary' : 'secondary'} />
        </Box>
      ),
    },
    {
      field: 'roles', headerName: t('user.field.roles'), flex: 1.5, minWidth: 160,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', height: '100%', gap: 0.5, py: 0.5 }}>
          {params.value?.map((r: Role) => <Chip key={r.id} label={r.name} size="small" color="primary" variant="outlined" />)}
          {(!params.value || params.value.length === 0) && <Chip label={t('user.role.unassigned')} size="small" color="default" />}
        </Box>
      ),
    },
    {
      field: 'status', headerName: t('common.label.status'), width: 100,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Chip
            label={params.value === 'active' ? t('user.status.active') : params.value === 'inactive' ? t('user.status.inactive') : t('user.status.suspended')}
            color={params.value === 'active' ? 'success' : 'error'} size="small"
          />
        </Box>
      ),
    },
    { field: 'employee', headerName: t('user.field.linkedEmployee'), flex: 1, minWidth: 120, valueGetter: (_, row) => row.employee?.name || '-' },
    {
      field: 'last_login_at', headerName: t('user.field.lastLogin'), width: 160,
      valueGetter: (_, row) => row.last_login_at ? new Date(row.last_login_at).toLocaleString() : '-',
    },
    {
      field: 'actions', headerName: t('common.label.actions'), width: 120, sortable: false,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Tooltip title={t('common.action.viewDetail')}>
            <IconButton size="small" onClick={() => handleOpenDetailDialog(params.row)}><ViewIcon fontSize="small" /></IconButton>
          </Tooltip>
          <Tooltip title={t('common.action.edit')}>
            <IconButton size="small" onClick={() => handleOpenEditDialog(params.row)}><EditIcon fontSize="small" /></IconButton>
          </Tooltip>
          <IconButton size="small" onClick={(e) => { setRowMenuAnchor(e.currentTarget); setRowMenuUser(params.row) }}>
            <MoreVertIcon fontSize="small" />
          </IconButton>
        </Box>
      ),
    },
  ]

  usePageActions(
    !embedded ? (
      <>
        <Button startIcon={<RefreshIcon />} onClick={loadUsers} disabled={loading}>{t('common.action.refresh')}</Button>
        <Button variant="contained" startIcon={<AddIcon />} onClick={() => setCreateDialogOpen(true)}>{t('user.action.create')}</Button>
      </>
    ) : null
  )

  const toolbar = embedded ? (
    <PageToolbar
      filters={
        <>
          <TextField
            size="small" placeholder={t('user.filter.search')} value={search}
            onChange={(e) => setSearch(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && handleSearch()}
          />
          <FormControl size="small" sx={{ minWidth: 120 }}>
            <InputLabel>{t('common.label.status')}</InputLabel>
            <Select value={statusFilter} label={t('common.label.status')} onChange={(e) => setStatusFilter(e.target.value)}>
              <MenuItem value="">{t('common.option.all')}</MenuItem>
              <MenuItem value="active">{t('user.status.active')}</MenuItem>
              <MenuItem value="inactive">{t('user.status.inactive')}</MenuItem>
              <MenuItem value="suspended">{t('user.status.suspended')}</MenuItem>
            </Select>
          </FormControl>
        </>
      }
      actions={
        <>
          <Button startIcon={<RefreshIcon />} onClick={loadUsers} disabled={loading}>{t('common.action.refresh')}</Button>
          <Button variant="contained" startIcon={<AddIcon />} onClick={() => setCreateDialogOpen(true)}>{t('user.action.create')}</Button>
        </>
      }
    />
  ) : null

  return (
    <Box sx={embedded ? {} : { display: 'flex', flexDirection: 'column', height: '100%' }}>
      {embedded ? toolbar : null}
      <Card sx={embedded ? { border: 'none', boxShadow: 'none' } : { flex: 1, display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
        {!embedded && (
          <Box sx={{ px: 2, pt: 2, pb: 1, display: 'flex', gap: 2, flexShrink: 0 }}>
            <TextField
              size="small" placeholder={t('user.filter.search')} value={search}
              onChange={(e) => setSearch(e.target.value)}
              onKeyDown={(e) => e.key === 'Enter' && handleSearch()}
            />
            <FormControl size="small" sx={{ minWidth: 120 }}>
              <InputLabel>{t('common.label.status')}</InputLabel>
              <Select value={statusFilter} label={t('common.label.status')} onChange={(e) => setStatusFilter(e.target.value)}>
                <MenuItem value="">{t('common.option.all')}</MenuItem>
                <MenuItem value="active">{t('user.status.active')}</MenuItem>
                <MenuItem value="inactive">{t('user.status.inactive')}</MenuItem>
                <MenuItem value="suspended">{t('user.status.suspended')}</MenuItem>
              </Select>
            </FormControl>
          </Box>
        )}
        <Box sx={embedded ? { height: 480 } : { flex: 1, px: 2, pb: 2, minHeight: 0 }}>
          <DataTable
            rows={users}
            columns={columns}
            getRowId={(row) => row.id}
            rowCount={total}
            paginationMode="server"
            paginationModel={{ page, pageSize }}
            onPaginationModelChange={({ page: p, pageSize: ps }) => { setPage(p); setPageSize(ps) }}
            pageSizeOptions={[10, 20, 50]}
            loading={loading}
          />
        </Box>
      </Card>

      <Dialog open={createDialogOpen} onClose={() => setCreateDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('user.dialog.createTitle')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField label={`${t('user.field.username')} *`} value={newUserForm.username} onChange={(e) => setNewUserForm({ ...newUserForm, username: e.target.value })} fullWidth helperText={t('user.field.usernameHelper')} />
            <TextField label={`${t('common.label.name')} *`} value={newUserForm.name} onChange={(e) => setNewUserForm({ ...newUserForm, name: e.target.value })} fullWidth />
            <TextField label={`${t('user.field.password')} *`} type="password" value={newUserForm.password} onChange={(e) => setNewUserForm({ ...newUserForm, password: e.target.value })} fullWidth helperText={t('user.field.passwordHelper')} />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setCreateDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleCreateUser}>{t('common.action.create')}</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={roleDialogOpen} onClose={() => setRoleDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('user.dialog.setRoleTitle', { name: selectedUser?.name })}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2 }}>
            <FormControl fullWidth>
              <InputLabel>{t('user.field.selectRole')}</InputLabel>
              <Select
                multiple value={selectedRoleIds} label={t('user.field.selectRole')}
                onChange={(e) => setSelectedRoleIds(e.target.value as number[])}
                renderValue={(selected) => (
                  <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                    {selected.map((id) => { const role = roles.find((r) => r.id === id); return role ? <Chip key={id} label={role.name} size="small" /> : null })}
                  </Box>
                )}
              >
                {roles.map((role) => (
                  <MenuItem key={role.id} value={role.id}>
                    <Box>
                      <Typography>{role.name}</Typography>
                      <Typography variant="caption" color="text.secondary">{role.description}</Typography>
                    </Box>
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setRoleDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleSaveRoles}>{t('common.action.save')}</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={editDialogOpen} onClose={() => setEditDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('user.dialog.editTitle')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField label={t('user.field.id')} value={editUserForm.id} fullWidth disabled />
            <TextField label={`${t('common.label.name')} *`} value={editUserForm.name} onChange={(e) => setEditUserForm({ ...editUserForm, name: e.target.value })} fullWidth />
            <TextField label={t('user.field.newPassword')} type="password" value={editUserForm.password} onChange={(e) => setEditUserForm({ ...editUserForm, password: e.target.value })} fullWidth helperText={t('user.field.newPasswordHelper')} />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setEditDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleEditUser}>{t('common.action.save')}</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={deleteDialogOpen} onClose={() => setDeleteDialogOpen(false)} maxWidth="xs">
        <DialogTitle>{t('common.dialog.confirmDelete')}</DialogTitle>
        <DialogContent>
          <Alert severity="warning">{t('user.dialog.deleteConfirm', { name: userToDelete?.name })}</Alert>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDeleteDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" color="error" onClick={handleDeleteUser}>{t('common.action.delete')}</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={detailDialogOpen} onClose={() => setDetailDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('user.dialog.detailTitle')}</DialogTitle>
        <DialogContent>
          {detailLoading ? (
            <Box sx={{ display: 'flex', justifyContent: 'center', p: 3 }}><Typography>{t('common.message.loading')}</Typography></Box>
          ) : userDetail ? (
            <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
              {[
                [t('user.field.id'), userDetail.id],
                [t('user.field.username'), userDetail.username || '-'],
                [t('common.label.name'), userDetail.name],
                [t('user.field.linkedEmployee'), userDetail.employee?.name || '-'],
                [t('user.field.lastLogin'), userDetail.last_login_at ? new Date(userDetail.last_login_at).toLocaleString() : '-'],
                [t('common.field.createdAt'), new Date(userDetail.created_at).toLocaleString()],
              ].map(([label, value]) => (
                <Box key={label as string} sx={{ display: 'flex', gap: 2 }}>
                  <Typography sx={{ width: 100, flexShrink: 0 }} color="text.secondary">{label}:</Typography>
                  <Typography>{value as string}</Typography>
                </Box>
              ))}
              <Box sx={{ display: 'flex', gap: 2 }}>
                <Typography sx={{ width: 100, flexShrink: 0 }} color="text.secondary">{t('user.field.authType')}:</Typography>
                <Chip label={userDetail.auth_type === 'local' ? t('user.authType.local') : t('user.authType.wecom')} size="small" color={userDetail.auth_type === 'local' ? 'primary' : 'secondary'} />
              </Box>
              <Box sx={{ display: 'flex', gap: 2 }}>
                <Typography sx={{ width: 100, flexShrink: 0 }} color="text.secondary">{t('common.label.status')}:</Typography>
                <Chip label={userDetail.status === 'active' ? t('user.status.active') : userDetail.status === 'inactive' ? t('user.status.inactive') : t('user.status.suspended')} color={userDetail.status === 'active' ? 'success' : 'error'} size="small" />
              </Box>
              <Box sx={{ display: 'flex', gap: 2 }}>
                <Typography sx={{ width: 100, flexShrink: 0 }} color="text.secondary">{t('user.field.roles')}:</Typography>
                <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                  {userDetail.roles?.map((r) => <Chip key={r.id} label={r.name} size="small" color="primary" variant="outlined" />)}
                  {(!userDetail.roles || userDetail.roles.length === 0) && <Typography color="text.secondary">{t('user.role.unassigned')}</Typography>}
                </Box>
              </Box>
            </Box>
          ) : null}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDetailDialogOpen(false)}>{t('common.action.close')}</Button>
        </DialogActions>
      </Dialog>

      <Menu anchorEl={rowMenuAnchor} open={Boolean(rowMenuAnchor)} onClose={() => { setRowMenuAnchor(null); setRowMenuUser(null) }}>
        <MenuItem onClick={() => { if (rowMenuUser) handleOpenRoleDialog(rowMenuUser); setRowMenuAnchor(null) }}>
          <ListItemIcon><RoleIcon fontSize="small" /></ListItemIcon>
          <ListItemText>{t('user.action.setRole')}</ListItemText>
        </MenuItem>
        {rowMenuUser?.status === 'active' ? (
          <MenuItem onClick={() => { if (rowMenuUser) handleUpdateStatus(rowMenuUser.id, 'inactive'); setRowMenuAnchor(null) }}>
            <ListItemIcon><BlockIcon fontSize="small" color="warning" /></ListItemIcon>
            <ListItemText>{t('user.action.disable')}</ListItemText>
          </MenuItem>
        ) : (
          <MenuItem onClick={() => { if (rowMenuUser) handleUpdateStatus(rowMenuUser.id, 'active'); setRowMenuAnchor(null) }}>
            <ListItemIcon><EnableIcon fontSize="small" color="success" /></ListItemIcon>
            <ListItemText>{t('user.action.enable')}</ListItemText>
          </MenuItem>
        )}
        <MenuItem onClick={() => { if (rowMenuUser) handleOpenDeleteDialog(rowMenuUser); setRowMenuAnchor(null) }} sx={{ color: 'error.main' }}>
          <ListItemIcon><DeleteIcon fontSize="small" color="error" /></ListItemIcon>
          <ListItemText>{t('common.action.delete')}</ListItemText>
        </MenuItem>
      </Menu>
    </Box>
  )
}
