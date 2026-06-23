import { useState, useEffect } from 'react'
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
import { DataGrid, GridColDef } from '@mui/x-data-grid'
import { userApi, type User, type Role } from '../api'
import { useToast } from '@/components'
import { usePageActions } from '@/hooks/usePageActions'

export function UserListPage() {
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
      toast.error('加载用户列表失败')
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
        toast.success('角色设置成功')
        setRoleDialogOpen(false)
        loadUsers()
      } else { toast.error(res.error?.message || '设置失败') }
    } catch { toast.error('设置角色失败') }
  }

  const handleUpdateStatus = async (userId: string, status: string) => {
    try {
      const res = await userApi.updateUser(userId, { status })
      if (res.success) { toast.success('状态更新成功'); loadUsers() }
      else { toast.error(res.error?.message || '更新失败') }
    } catch { toast.error('更新状态失败') }
  }

  const handleCreateUser = async () => {
    if (!newUserForm.username || !newUserForm.password || !newUserForm.name) {
      toast.error('请填写所有必填字段'); return
    }
    if (newUserForm.password.length < 6) { toast.error('密码至少6位'); return }
    try {
      const res = await userApi.createUser(newUserForm)
      if (res.success) {
        toast.success('用户创建成功')
        setCreateDialogOpen(false)
        setNewUserForm({ username: '', password: '', name: '' })
        loadUsers()
      } else { toast.error(res.error?.message || '创建失败') }
    } catch { toast.error('创建用户失败') }
  }

  const handleOpenEditDialog = (user: User) => {
    setEditUserForm({ id: user.id, name: user.name, password: '' })
    setEditDialogOpen(true)
  }

  const handleEditUser = async () => {
    if (!editUserForm.name) { toast.error('姓名不能为空'); return }
    if (editUserForm.password && editUserForm.password.length < 6) { toast.error('密码至少6位'); return }
    try {
      const res = await userApi.updateUser(editUserForm.id, {
        name: editUserForm.name,
        password: editUserForm.password || undefined,
      })
      if (res.success) {
        toast.success('用户更新成功')
        setEditDialogOpen(false)
        loadUsers()
      } else { toast.error(res.error?.message || '更新失败') }
    } catch { toast.error('更新用户失败') }
  }

  const handleOpenDeleteDialog = (user: User) => { setUserToDelete(user); setDeleteDialogOpen(true) }

  const handleDeleteUser = async () => {
    if (!userToDelete) return
    try {
      const res = await userApi.deleteUser(userToDelete.id)
      if (res.success) {
        toast.success('用户删除成功')
        setDeleteDialogOpen(false)
        setUserToDelete(null)
        loadUsers()
      } else { toast.error(res.error?.message || '删除失败') }
    } catch { toast.error('删除用户失败') }
  }

  const handleOpenDetailDialog = async (user: User) => {
    setDetailLoading(true)
    setDetailDialogOpen(true)
    try {
      const res = await userApi.getUser(user.id)
      if (res.success && res.data) { setUserDetail(res.data) }
      else { toast.error(res.error?.message || '获取用户详情失败'); setDetailDialogOpen(false) }
    } catch { toast.error('获取用户详情失败'); setDetailDialogOpen(false) }
    finally { setDetailLoading(false) }
  }

  const columns: GridColDef[] = [
    { field: 'id', headerName: '用户ID', width: 150 },
    { field: 'username', headerName: '用户名', width: 120 },
    { field: 'name', headerName: '姓名', width: 120 },
    {
      field: 'auth_type', headerName: '认证方式', width: 100,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Chip label={params.value === 'local' ? '本地' : '企业微信'} size="small" color={params.value === 'local' ? 'primary' : 'secondary'} />
        </Box>
      ),
    },
    {
      field: 'roles', headerName: '角色', flex: 1.5, minWidth: 160,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', height: '100%', gap: 0.5, py: 0.5 }}>
          {params.value?.map((r: Role) => <Chip key={r.id} label={r.name} size="small" color="primary" variant="outlined" />)}
          {(!params.value || params.value.length === 0) && <Chip label="未分配" size="small" color="default" />}
        </Box>
      ),
    },
    {
      field: 'status', headerName: '状态', width: 100,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Chip
            label={params.value === 'active' ? '正常' : params.value === 'inactive' ? '停用' : '禁用'}
            color={params.value === 'active' ? 'success' : 'error'} size="small"
          />
        </Box>
      ),
    },
    { field: 'employee', headerName: '关联员工', flex: 1, minWidth: 120, valueGetter: (_, row) => row.employee?.name || '-' },
    {
      field: 'last_login_at', headerName: '最后登录', width: 160,
      valueGetter: (_, row) => row.last_login_at ? new Date(row.last_login_at).toLocaleString() : '-',
    },
    {
      field: 'actions', headerName: '操作', width: 120, sortable: false,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Tooltip title="查看详情">
            <IconButton size="small" onClick={() => handleOpenDetailDialog(params.row)}><ViewIcon fontSize="small" /></IconButton>
          </Tooltip>
          <Tooltip title="编辑">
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
    <>
      <TextField
        size="small" placeholder="搜索用户" value={search}
        onChange={(e) => setSearch(e.target.value)}
        onKeyDown={(e) => e.key === 'Enter' && handleSearch()}
      />
      <FormControl size="small" sx={{ minWidth: 120 }}>
        <InputLabel>状态</InputLabel>
        <Select value={statusFilter} label="状态" onChange={(e) => setStatusFilter(e.target.value)}>
          <MenuItem value="">全部</MenuItem>
          <MenuItem value="active">正常</MenuItem>
          <MenuItem value="inactive">停用</MenuItem>
          <MenuItem value="suspended">禁用</MenuItem>
        </Select>
      </FormControl>
      <Button startIcon={<RefreshIcon />} onClick={loadUsers} disabled={loading}>刷新</Button>
      <Button variant="contained" startIcon={<AddIcon />} onClick={() => setCreateDialogOpen(true)}>创建用户</Button>
    </>
  )

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: 'calc(100vh - 80px)' }}>
      <Card sx={{ flex: 1, display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
        <Box sx={{ flex: 1, px: 2, pb: 2, minHeight: 0 }}>
          <DataGrid
            rows={users}
            columns={columns}
            getRowId={(row) => row.id}
            rowCount={total}
            paginationMode="server"
            paginationModel={{ page, pageSize }}
            onPaginationModelChange={({ page: p, pageSize: ps }) => { setPage(p); setPageSize(ps) }}
            pageSizeOptions={[10, 20, 50]}
            disableRowSelectionOnClick
            loading={loading}
            sx={{ height: '100%', '& .MuiDataGrid-cell': { display: 'flex', alignItems: 'center' } }}
          />
        </Box>
      </Card>

      <Dialog open={createDialogOpen} onClose={() => setCreateDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>创建本地用户</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField label="用户名 *" value={newUserForm.username} onChange={(e) => setNewUserForm({ ...newUserForm, username: e.target.value })} fullWidth helperText="用于登录" />
            <TextField label="姓名 *" value={newUserForm.name} onChange={(e) => setNewUserForm({ ...newUserForm, name: e.target.value })} fullWidth />
            <TextField label="密码 *" type="password" value={newUserForm.password} onChange={(e) => setNewUserForm({ ...newUserForm, password: e.target.value })} fullWidth helperText="至少6位" />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setCreateDialogOpen(false)}>取消</Button>
          <Button variant="contained" onClick={handleCreateUser}>创建</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={roleDialogOpen} onClose={() => setRoleDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>设置用户角色 - {selectedUser?.name}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2 }}>
            <FormControl fullWidth>
              <InputLabel>选择角色</InputLabel>
              <Select
                multiple value={selectedRoleIds} label="选择角色"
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
          <Button onClick={() => setRoleDialogOpen(false)}>取消</Button>
          <Button variant="contained" onClick={handleSaveRoles}>保存</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={editDialogOpen} onClose={() => setEditDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>编辑用户</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField label="用户ID" value={editUserForm.id} fullWidth disabled />
            <TextField label="姓名 *" value={editUserForm.name} onChange={(e) => setEditUserForm({ ...editUserForm, name: e.target.value })} fullWidth />
            <TextField label="新密码" type="password" value={editUserForm.password} onChange={(e) => setEditUserForm({ ...editUserForm, password: e.target.value })} fullWidth helperText="留空则不修改密码，修改时至少6位" />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setEditDialogOpen(false)}>取消</Button>
          <Button variant="contained" onClick={handleEditUser}>保存</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={deleteDialogOpen} onClose={() => setDeleteDialogOpen(false)} maxWidth="xs">
        <DialogTitle>确认删除</DialogTitle>
        <DialogContent>
          <Alert severity="warning">确定要删除用户 <strong>{userToDelete?.name}</strong> 吗？此操作不可恢复。</Alert>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDeleteDialogOpen(false)}>取消</Button>
          <Button variant="contained" color="error" onClick={handleDeleteUser}>删除</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={detailDialogOpen} onClose={() => setDetailDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>用户详情</DialogTitle>
        <DialogContent>
          {detailLoading ? (
            <Box sx={{ display: 'flex', justifyContent: 'center', p: 3 }}><Typography>加载中...</Typography></Box>
          ) : userDetail ? (
            <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
              {[
                ['用户ID', userDetail.id],
                ['用户名', userDetail.username || '-'],
                ['姓名', userDetail.name],
                ['关联员工', userDetail.employee?.name || '-'],
                ['最后登录', userDetail.last_login_at ? new Date(userDetail.last_login_at).toLocaleString() : '-'],
                ['创建时间', new Date(userDetail.created_at).toLocaleString()],
              ].map(([label, value]) => (
                <Box key={label as string} sx={{ display: 'flex', gap: 2 }}>
                  <Typography sx={{ width: 100, flexShrink: 0 }} color="text.secondary">{label}:</Typography>
                  <Typography>{value as string}</Typography>
                </Box>
              ))}
              <Box sx={{ display: 'flex', gap: 2 }}>
                <Typography sx={{ width: 100, flexShrink: 0 }} color="text.secondary">认证方式:</Typography>
                <Chip label={userDetail.auth_type === 'local' ? '本地' : '企业微信'} size="small" color={userDetail.auth_type === 'local' ? 'primary' : 'secondary'} />
              </Box>
              <Box sx={{ display: 'flex', gap: 2 }}>
                <Typography sx={{ width: 100, flexShrink: 0 }} color="text.secondary">状态:</Typography>
                <Chip label={userDetail.status === 'active' ? '正常' : userDetail.status === 'inactive' ? '停用' : '禁用'} color={userDetail.status === 'active' ? 'success' : 'error'} size="small" />
              </Box>
              <Box sx={{ display: 'flex', gap: 2 }}>
                <Typography sx={{ width: 100, flexShrink: 0 }} color="text.secondary">角色:</Typography>
                <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                  {userDetail.roles?.map((r) => <Chip key={r.id} label={r.name} size="small" color="primary" variant="outlined" />)}
                  {(!userDetail.roles || userDetail.roles.length === 0) && <Typography color="text.secondary">未分配</Typography>}
                </Box>
              </Box>
            </Box>
          ) : null}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDetailDialogOpen(false)}>关闭</Button>
        </DialogActions>
      </Dialog>

      <Menu anchorEl={rowMenuAnchor} open={Boolean(rowMenuAnchor)} onClose={() => { setRowMenuAnchor(null); setRowMenuUser(null) }}>
        <MenuItem onClick={() => { if (rowMenuUser) handleOpenRoleDialog(rowMenuUser); setRowMenuAnchor(null) }}>
          <ListItemIcon><RoleIcon fontSize="small" /></ListItemIcon>
          <ListItemText>设置角色</ListItemText>
        </MenuItem>
        {rowMenuUser?.status === 'active' ? (
          <MenuItem onClick={() => { if (rowMenuUser) handleUpdateStatus(rowMenuUser.id, 'inactive'); setRowMenuAnchor(null) }}>
            <ListItemIcon><BlockIcon fontSize="small" color="warning" /></ListItemIcon>
            <ListItemText>停用</ListItemText>
          </MenuItem>
        ) : (
          <MenuItem onClick={() => { if (rowMenuUser) handleUpdateStatus(rowMenuUser.id, 'active'); setRowMenuAnchor(null) }}>
            <ListItemIcon><EnableIcon fontSize="small" color="success" /></ListItemIcon>
            <ListItemText>启用</ListItemText>
          </MenuItem>
        )}
        <MenuItem onClick={() => { if (rowMenuUser) handleOpenDeleteDialog(rowMenuUser); setRowMenuAnchor(null) }} sx={{ color: 'error.main' }}>
          <ListItemIcon><DeleteIcon fontSize="small" color="error" /></ListItemIcon>
          <ListItemText>删除</ListItemText>
        </MenuItem>
      </Menu>
    </Box>
  )
}
