import { useState } from 'react'
import { useTranslation } from 'react-i18next'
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
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon, Search as SearchIcon, Upload as UploadIcon } from '@mui/icons-material'
import { GridColDef } from '@mui/x-data-grid'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { clientApi, type Client, type CreateClientRequest, type ImportClientRow, type ImportClientResult, type ImportClientResultRow } from '../api'
import { useToast, ConfirmDialog, ImportDialog, PageToolbar, DataTable } from '@/components'
import { parseTableFile, cleanText } from '@/utils/importFile'
import { usePageActions } from '@/hooks/usePageActions'

export function ClientListPage({ embedded = false }: { embedded?: boolean }) {
  const { t } = useTranslation()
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
      toast.success(t('project.client.toast.createSuccess'))
      queryClient.invalidateQueries({ queryKey: ['clients'] })
      setModalOpen(false)
      resetForm()
    },
    onError: () => toast.error(t('project.client.toast.createFailed')),
  })

  const updateMutation = useMutation({
    mutationFn: (data: { id: number; data: Partial<Client> }) => clientApi.update(data.id, data.data),
    onSuccess: () => {
      toast.success(t('project.client.toast.updateSuccess'))
      queryClient.invalidateQueries({ queryKey: ['clients'] })
      setModalOpen(false)
      setEditingClient(null)
      resetForm()
    },
    onError: () => toast.error(t('project.client.toast.updateFailed')),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => clientApi.delete(id),
    onSuccess: () => {
      toast.success(t('project.client.toast.deleteSuccess'))
      queryClient.invalidateQueries({ queryKey: ['clients'] })
      setDeleteConfirm(null)
    },
    onError: () => toast.error(t('project.client.toast.deleteFailed')),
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
      toast.error(t('project.client.toast.nameRequired'))
      return
    }
    if (editingClient) {
      updateMutation.mutate({ id: editingClient.id, data: formData })
    } else {
      createMutation.mutate(formData)
    }
  }

  const clients = data?.success ? data.data.items : []

  // Batch import
  const [importOpen, setImportOpen] = useState(false)
  const [importRows, setImportRows] = useState<ImportClientRow[]>([])
  const [importFileName, setImportFileName] = useState('')
  const [importResult, setImportResult] = useState<ImportClientResult | null>(null)
  const [importLoading, setImportLoading] = useState(false)
  const [importOverwrite, setImportOverwrite] = useState(false)

  const openImport = () => {
    setImportRows([]); setImportFileName(''); setImportResult(null); setImportOverwrite(false); setImportOpen(true)
  }

  const CLIENT_FIELD_MAP: Record<keyof ImportClientRow, string> = {
    name: 'name', short_name: 'short_name', industry: 'industry', contact_person: 'contact_person',
    contact_email: 'contact_email', contact_phone: 'contact_phone', address: 'address', notes: 'notes',
  }

  const handleImportFile = async (file: File) => {
    setImportFileName(file.name)
    setImportResult(null)
    try {
      const { headers, rows: rawRows } = await parseTableFile(file)
      if (!headers.length || !rawRows.length) { toast.error(t('importDialog.toast.emptyFile')); return }
      const rows: ImportClientRow[] = rawRows
        .map((r) => {
          const row: ImportClientRow = { name: '' }
          for (const key of Object.keys(CLIENT_FIELD_MAP) as (keyof ImportClientRow)[]) {
            const idx = headers.indexOf(CLIENT_FIELD_MAP[key])
            if (idx >= 0 && r[idx]) (row as unknown as Record<string, string>)[key] = cleanText(r[idx])
          }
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
      const res = await clientApi.import(importRows, importOverwrite)
      if (res.success && res.data) {
        setImportResult(res.data)
        queryClient.invalidateQueries({ queryKey: ['clients'] })
      } else {
        toast.error(t('importDialog.toast.failed'))
      }
    } catch {
      toast.error(t('importDialog.toast.requestFailed'))
    } finally {
      setImportLoading(false)
    }
  }

  const columns: GridColDef[] = [
    { field: 'name', headerName: t('project.client.column.name'), width: 180 },
    { field: 'short_name', headerName: t('project.client.column.shortName'), width: 100 },
    { field: 'industry', headerName: t('project.client.column.industry'), width: 120 },
    { field: 'contact_person', headerName: t('project.client.column.contact'), width: 100 },
    { field: 'contact_email', headerName: t('project.client.column.email'), width: 180 },
    { field: 'contact_phone', headerName: t('project.client.column.phone'), width: 120 },
    { field: 'address', headerName: t('project.client.column.address'), width: 200, valueGetter: (value) => value || '-' },
    {
      field: 'actions',
      headerName: t('common.label.actions'),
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

  const actions = (
    <>
      <TextField
        placeholder={t('project.client.filter.search')}
        size="small"
        value={search}
        onChange={(e) => setSearch(e.target.value)}
        slotProps={{ input: { startAdornment: <InputAdornment position="start"><SearchIcon /></InputAdornment> } }}
      />
      <Button variant="outlined" startIcon={<UploadIcon />} onClick={openImport}>{t('project.client.action.import')}</Button>
      <Button variant="contained" startIcon={<AddIcon />} onClick={() => handleOpenModal()}>{t('project.client.action.add')}</Button>
    </>
  )

  usePageActions(!embedded ? actions : null)

  return (
    <Box sx={embedded ? {} : { display: 'flex', flexDirection: 'column', height: 'calc(100vh - 80px)' }}>

      {embedded && (
        <PageToolbar
          filters={
            <TextField
              placeholder={t('project.client.filter.search')}
              size="small"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              slotProps={{ input: { startAdornment: <InputAdornment position="start"><SearchIcon /></InputAdornment> } }}
            />
          }
          actions={
            <>
              <Button variant="outlined" startIcon={<UploadIcon />} onClick={openImport}>{t('project.client.action.import')}</Button>
              <Button variant="contained" startIcon={<AddIcon />} onClick={() => handleOpenModal()}>{t('project.client.action.add')}</Button>
            </>
          }
        />
      )}

      <Card sx={embedded ? { border: 'none', boxShadow: 'none' } : { flex: 1, display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
        <Box sx={embedded ? { height: 480 } : { flex: 1, p: 2, minHeight: 0 }}>
          <DataTable
            rows={clients}
            columns={columns}
            initialState={{ pagination: { paginationModel: { pageSize: 20 } } }}
          />
        </Box>
      </Card>

      <Dialog open={modalOpen} onClose={() => setModalOpen(false)} maxWidth="md" fullWidth>
        <DialogTitle>{editingClient ? t('project.client.dialog.edit') : t('project.client.dialog.add')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2 }}>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('project.client.field.name')}
                  required
                  value={formData.name}
                  onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('project.client.field.shortName')}
                  value={formData.short_name}
                  onChange={(e) => setFormData({ ...formData, short_name: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('project.client.field.industry')}
                  value={formData.industry}
                  onChange={(e) => setFormData({ ...formData, industry: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('project.client.field.contact')}
                  value={formData.contact_person}
                  onChange={(e) => setFormData({ ...formData, contact_person: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('project.client.field.email')}
                  type="email"
                  value={formData.contact_email}
                  onChange={(e) => setFormData({ ...formData, contact_email: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('project.client.field.phone')}
                  value={formData.contact_phone}
                  onChange={(e) => setFormData({ ...formData, contact_phone: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label={t('project.client.field.address')}
                  value={formData.address}
                  onChange={(e) => setFormData({ ...formData, address: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label={t('project.client.field.notes')}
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
          <Button onClick={() => setModalOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleSubmit} disabled={createMutation.isPending || updateMutation.isPending}>
            {editingClient ? t('project.client.dialog.update') : t('common.action.create')}
          </Button>
        </DialogActions>
      </Dialog>

      <ConfirmDialog
        open={!!deleteConfirm}
        title={t('project.client.dialog.delete')}
        message={t('project.client.dialog.confirmDelete', { name: deleteConfirm?.name })}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText={t('common.action.delete')}
        loading={deleteMutation.isPending}
      />

      <ImportDialog<ImportClientRow, ImportClientResultRow>
        open={importOpen}
        onClose={() => setImportOpen(false)}
        title={t('project.client.import.title')}
        hint={t('project.client.import.hint')}
        fileName={importFileName}
        onSelectFile={handleImportFile}
        rows={importRows}
        previewColumns={[
          { header: t('project.client.column.name'), render: (row) => row.name },
          { header: t('project.client.column.shortName'), render: (row) => row.short_name || '-' },
          { header: t('project.client.column.contact'), render: (row) => row.contact_person || '-' },
        ]}
        overwrite={importOverwrite}
        onOverwriteChange={setImportOverwrite}
        overwriteLabel={t('importDialog.overwrite')}
        result={importResult}
        resultColumns={[{ header: t('project.client.column.name'), render: (r) => r.name }]}
        loading={importLoading}
        onSubmit={handleImportSubmit}
        sampleFileName="clients_sample.xlsx"
        sampleColumns={[
          { key: 'name', zh: '名称', en: 'Name' },
          { key: 'short_name', zh: '简称', en: 'Short Name' },
          { key: 'industry', zh: '行业', en: 'Industry' },
          { key: 'contact_person', zh: '联系人', en: 'Contact Person' },
          { key: 'contact_email', zh: '邮箱', en: 'Email' },
          { key: 'contact_phone', zh: '电话', en: 'Phone' },
          { key: 'address', zh: '地址', en: 'Address' },
          { key: 'notes', zh: '备注', en: 'Notes' },
        ]}
        sampleExampleRow={['示例客户有限公司', '示例客户', '互联网', '张三', 'zhangsan@example.com', '13800000000', '北京市朝阳区', '']}
      />
    </Box>
  )
}
