import { useState, useEffect } from 'react'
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
} from '@mui/material'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon } from '@mui/icons-material'
import { DataGrid, GridColDef } from '@mui/x-data-grid'
import { userApi, type Role } from '../api'
import { useToast } from '@/components'

export function RoleManagement() {
  const [roles, setRoles] = useState<Role[]>([])
  const [createOpen, setCreateOpen] = useState(false)
  const [editOpen, setEditOpen] = useState(false)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [roleToEdit, setRoleToEdit] = useState<Role | null>(null)
  const [roleToDelete, setRoleToDelete] = useState<Role | null>(null)
  const [newForm, setNewForm] = useState({ code: '', name: '', description: '', menu_codes: [] as string[] })
  const [editForm, setEditForm] = useState({ id: 0, name: '', description: '', menu_codes: [] as string[] })
  const toast = useToast()

  const loadRoles = async () => {
    try {
      const res = await userApi.listRoles()
      if (res.success && res.data) setRoles(res.data.items)
    } catch {
      toast.error('加载角色列表失败')
    }
  }

  useEffect(() => { loadRoles() }, [])

  const handleCreate = async () => {
    if (!newForm.code || !newForm.name) { toast.error('角色代码和名称不能为空'); return }
    try {
      const res = await userApi.createRole({ code: newForm.code, name: newForm.name, description: newForm.description, menu_codes: newForm.menu_codes })
      if (res.success) {
        toast.success('角色创建成功')
        setCreateOpen(false)
        setNewForm({ code: '', name: '', description: '', menu_codes: [] })
        loadRoles()
      } else { toast.error(res.error?.message || '创建失败') }
    } catch { toast.error('创建角色失败') }
  }

  const handleOpenEdit = (role: Role) => {
    setEditForm({ id: role.id, name: role.name, description: role.description || '', menu_codes: role.menu_codes || [] })
    setRoleToEdit(role)
    setEditOpen(true)
  }

  const handleEdit = async () => {
    if (!editForm.name) { toast.error('角色名称不能为空'); return }
    try {
      const res = await userApi.updateRole(editForm.id, { name: editForm.name, description: editForm.description, menu_codes: editForm.menu_codes })
      if (res.success) {
        toast.success('角色更新成功')
        setEditOpen(false)
        loadRoles()
      } else { toast.error(res.error?.message || '更新失败') }
    } catch { toast.error('更新角色失败') }
  }

  const handleOpenDelete = (role: Role) => { setRoleToDelete(role); setDeleteOpen(true) }

  const handleDelete = async () => {
    if (!roleToDelete) return
    if (roleToDelete.is_system) { toast.error('系统角色不能删除'); return }
    try {
      const res = await userApi.deleteRole(roleToDelete.id)
      if (res.success) {
        toast.success('角色删除成功')
        setDeleteOpen(false)
        setRoleToDelete(null)
        loadRoles()
      } else { toast.error(res.error?.message || '删除失败') }
    } catch { toast.error('删除角色失败') }
  }

  const columns: GridColDef[] = [
    { field: 'code', headerName: '角色代码', width: 140 },
    { field: 'name', headerName: '角色名称', width: 140 },
    { field: 'description', headerName: '描述', flex: 1 },
    {
      field: 'is_system',
      headerName: '系统角色',
      width: 100,
      renderCell: (params) => (
        <Chip label={params.value ? '是' : '否'} size="small" color={params.value ? 'primary' : 'default'} />
      ),
    },
    {
      field: 'actions',
      headerName: '操作',
      width: 100,
      sortable: false,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Tooltip title="编辑">
            <IconButton size="small" onClick={() => handleOpenEdit(params.row)}>
              <EditIcon fontSize="small" />
            </IconButton>
          </Tooltip>
          {!params.row.is_system && (
            <Tooltip title="删除">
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
      <Box>
        <Button variant="contained" startIcon={<AddIcon />} onClick={() => setCreateOpen(true)}>
          创建角色
        </Button>
      </Box>
      <Box sx={{ height: 'calc(100vh - 320px)', minHeight: 300 }}>
        <DataGrid
          rows={roles}
          columns={columns}
          getRowId={(row) => row.id}
          initialState={{ pagination: { paginationModel: { pageSize: 20 } } }}
          pageSizeOptions={[10, 20, 50]}
          disableRowSelectionOnClick
          sx={{ height: '100%', '& .MuiDataGrid-cell': { display: 'flex', alignItems: 'center' } }}
        />
      </Box>

      <Dialog open={createOpen} onClose={() => setCreateOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>创建角色</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField label="角色代码 *" value={newForm.code} onChange={(e) => setNewForm({ ...newForm, code: e.target.value })} fullWidth helperText="唯一标识，如：manager、hr" />
            <TextField label="角色名称 *" value={newForm.name} onChange={(e) => setNewForm({ ...newForm, name: e.target.value })} fullWidth />
            <TextField label="描述" value={newForm.description} onChange={(e) => setNewForm({ ...newForm, description: e.target.value })} fullWidth multiline rows={2} />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setCreateOpen(false)}>取消</Button>
          <Button variant="contained" onClick={handleCreate}>创建</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={editOpen} onClose={() => setEditOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>编辑角色</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField label="角色代码" value={roleToEdit?.code} fullWidth disabled />
            <TextField label="角色名称 *" value={editForm.name} onChange={(e) => setEditForm({ ...editForm, name: e.target.value })} fullWidth />
            <TextField label="描述" value={editForm.description} onChange={(e) => setEditForm({ ...editForm, description: e.target.value })} fullWidth multiline rows={2} />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setEditOpen(false)}>取消</Button>
          <Button variant="contained" onClick={handleEdit}>保存</Button>
        </DialogActions>
      </Dialog>

      <Dialog open={deleteOpen} onClose={() => setDeleteOpen(false)} maxWidth="xs">
        <DialogTitle>确认删除</DialogTitle>
        <DialogContent>
          <Alert severity="warning">确定要删除角色 <strong>{roleToDelete?.name}</strong> 吗？此操作不可恢复。</Alert>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDeleteOpen(false)}>取消</Button>
          <Button variant="contained" color="error" onClick={handleDelete}>删除</Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}
