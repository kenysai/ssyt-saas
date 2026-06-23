import { useState } from 'react'
import {
  Box,
  Button,
  Card,
  TextField,
  IconButton,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  InputAdornment,
  Grid,
} from '@mui/material'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon, Search as SearchIcon } from '@mui/icons-material'
import { DataGrid, GridColDef } from '@mui/x-data-grid'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { clientApi, type Client, type CreateClientRequest } from '../api'
import { useToast, ConfirmDialog } from '@/components'
import { usePageActions } from '@/hooks/usePageActions'

export function ClientListPage() {
  const [search, setSearch] = useState('')
  const [modalOpen, setModalOpen] = useState(false)
  const [editingClient, setEditingClient] = useState<Client | null>(null)
  const [deleteConfirm, setDeleteConfirm] = useState<Client | null>(null)
  const [formData, setFormData] = useState({
    name: '',
    short_name: '',
    industry: '',
    contact_person: '',
    contact_email: '',
    contact_phone: '',
    address: '',
    notes: '',
  })
  const toast = useToast()
  const queryClient = useQueryClient()


  const { data } = useQuery({
    queryKey: ['clients', search],
    queryFn: () => clientApi.list({ name: search, page_size: 100 }),
  })

  const createMutation = useMutation({
    mutationFn: (data: CreateClientRequest) => clientApi.create(data),
    onSuccess: () => {
      toast.success('客户创建成功')
      queryClient.invalidateQueries({ queryKey: ['clients'] })
      setModalOpen(false)
      resetForm()
    },
    onError: () => toast.error('客户创建失败'),
  })

  const updateMutation = useMutation({
    mutationFn: (data: { id: number; data: Partial<Client> }) => clientApi.update(data.id, data.data),
    onSuccess: () => {
      toast.success('客户更新成功')
      queryClient.invalidateQueries({ queryKey: ['clients'] })
      setModalOpen(false)
      setEditingClient(null)
      resetForm()
    },
    onError: () => toast.error('客户更新失败'),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => clientApi.delete(id),
    onSuccess: () => {
      toast.success('客户删除成功')
      queryClient.invalidateQueries({ queryKey: ['clients'] })
      setDeleteConfirm(null)
    },
    onError: () => toast.error('客户删除失败'),
  })

  const resetForm = () => {
    setFormData({
      name: '',
      short_name: '',
      industry: '',
      contact_person: '',
      contact_email: '',
      contact_phone: '',
      address: '',
      notes: '',
    })
  }

  const handleOpenModal = (client?: Client) => {
    if (client) {
      setEditingClient(client)
      setFormData({
        name: client.name || '',
        short_name: client.short_name || '',
        industry: client.industry || '',
        contact_person: client.contact_person || '',
        contact_email: client.contact_email || '',
        contact_phone: client.contact_phone || '',
        address: client.address || '',
        notes: client.notes || '',
      })
    } else {
      setEditingClient(null)
      resetForm()
    }
    setModalOpen(true)
  }

  const handleSubmit = () => {
    if (!formData.name) {
      toast.error('请输入客户名称')
      return
    }
    if (editingClient) {
      updateMutation.mutate({ id: editingClient.id, data: formData })
    } else {
      createMutation.mutate(formData)
    }
  }

  const clients = data?.success ? data.data.items : []

  const columns: GridColDef[] = [
    { field: 'name', headerName: '名称', width: 180 },
    { field: 'short_name', headerName: '简称', width: 100 },
    { field: 'industry', headerName: '行业', width: 120 },
    { field: 'contact_person', headerName: '联系人', width: 100 },
    { field: 'contact_email', headerName: '邮箱', width: 180 },
    { field: 'contact_phone', headerName: '电话', width: 120 },
    { field: 'address', headerName: '地址', width: 200, valueGetter: (value) => value || '-' },
    {
      field: 'actions',
      headerName: '操作',
      width: 80,
      sortable: false,
      renderCell: (params) => (
        <Box>
          <IconButton size="small" onClick={() => handleOpenModal(params.row)}>
            <EditIcon fontSize="small" />
          </IconButton>
          <IconButton size="small" color="error" onClick={() => setDeleteConfirm(params.row)}>
            <DeleteIcon fontSize="small" />
          </IconButton>
        </Box>
      ),
    },
  ]

  usePageActions(
    <>
      <TextField
        placeholder="搜索名称"
        size="small"
        value={search}
        onChange={(e) => setSearch(e.target.value)}
        slotProps={{ input: { startAdornment: <InputAdornment position="start"><SearchIcon /></InputAdornment> } }}
      />
      <Button variant="contained" startIcon={<AddIcon />} onClick={() => handleOpenModal()}>添加客户</Button>
    </>
  )

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: 'calc(100vh - 80px)' }}>

      <Card sx={{ flex: 1, display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
        <Box sx={{ flex: 1, p: 2, minHeight: 0 }}>
          <DataGrid
            rows={clients}
            columns={columns}
            initialState={{ pagination: { paginationModel: { pageSize: 20 } } }}
            pageSizeOptions={[20, 50, 100]}
            disableRowSelectionOnClick
            sx={{ height: '100%', '& .MuiDataGrid-cell': { display: 'flex', alignItems: 'center' } }}
          />
        </Box>
      </Card>

      {/* Add/Edit Dialog */}
      <Dialog open={modalOpen} onClose={() => setModalOpen(false)} maxWidth="md" fullWidth>
        <DialogTitle>{editingClient ? '编辑客户' : '添加客户'}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2 }}>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="名称"
                  required
                  value={formData.name}
                  onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="简称"
                  value={formData.short_name}
                  onChange={(e) => setFormData({ ...formData, short_name: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="行业"
                  value={formData.industry}
                  onChange={(e) => setFormData({ ...formData, industry: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="联系人"
                  value={formData.contact_person}
                  onChange={(e) => setFormData({ ...formData, contact_person: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="邮箱"
                  type="email"
                  value={formData.contact_email}
                  onChange={(e) => setFormData({ ...formData, contact_email: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="电话"
                  value={formData.contact_phone}
                  onChange={(e) => setFormData({ ...formData, contact_phone: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="地址"
                  value={formData.address}
                  onChange={(e) => setFormData({ ...formData, address: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="备注"
                  multiline
                  rows={2}
                  value={formData.notes}
                  onChange={(e) => setFormData({ ...formData, notes: e.target.value })}
                  fullWidth
                />
              </Grid>
            </Grid>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setModalOpen(false)}>取消</Button>
          <Button variant="contained" onClick={handleSubmit} disabled={createMutation.isPending || updateMutation.isPending}>
            {editingClient ? '更新' : '创建'}
          </Button>
        </DialogActions>
      </Dialog>

      {/* Delete Confirm Dialog */}
      <ConfirmDialog
        open={!!deleteConfirm}
        title="删除客户"
        message={`确定要删除 "${deleteConfirm?.name}" 吗？`}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText="删除"
        loading={deleteMutation.isPending}
      />
    </Box>
  )
}
