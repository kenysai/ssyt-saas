import { useState, useMemo, useCallback } from 'react'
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
  Tooltip,
} from '@mui/material'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon, Search as SearchIcon, Upload as UploadIcon, Download as DownloadIcon, Refresh as RefreshIcon } from '@mui/icons-material'
import { GridColDef, type GridSortModel } from '@mui/x-data-grid'
import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import { clientApi, type Client, type CreateClientRequest, type ImportClientRow, type ImportClientResult, type ImportClientResultRow } from '../api'
import { useToast, ConfirmDialog, ImportDialog, PageToolbar, DataTable, ListPageShell, DEFAULT_PAGE_SIZE } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { parseTableFile, cleanText, exportToExcel } from '@/utils/importFile'
import { apiErrorMessage } from '@/utils/apiError'
import { sortParams } from '@/utils/tableSort'

const EMPTY_CLIENT_FORM = {
  name: '',
  short_name: '',
  industry: '',
  contact_person: '',
  contact_email: '',
  contact_phone: '',
  address: '',
  notes: '',
}

export function ClientListPage({ embedded = false }: { embedded?: boolean }) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: DEFAULT_PAGE_SIZE })
  const [sortModel, setSortModel] = useState<GridSortModel>([])
  const debouncedSearch = useDebouncedValue(search)
  const [modalOpen, setModalOpen] = useState(false)
  const [editingClient, setEditingClient] = useState<Client | null>(null)
  const [deleteConfirm, setDeleteConfirm] = useState<Client | null>(null)
  const [formData, setFormData] = useState(EMPTY_CLIENT_FORM)
  const toast = useToast()
  const queryClient = useQueryClient()
  const hasPermission = useAuthStore(s => s.hasPermission)
  const canCreate = hasPermission('project:create')
  const canEdit = hasPermission('project:edit')
  const canDelete = hasPermission('project:delete')

  const resetPage = () => setPaginationModel(m => ({ ...m, page: 0 }))

  const { data: clientsData, isFetching: loading } = useQuery({
    queryKey: ['clients', debouncedSearch, paginationModel, sortModel],
    queryFn: () => clientApi.list({
      name: debouncedSearch || undefined,
      ...sortParams(sortModel),
      page: paginationModel.page + 1,
      page_size: paginationModel.pageSize,
    }),
    placeholderData: keepPreviousData,
  })
  const clients = clientsData?.success ? clientsData.data.items : []
  const total = clientsData?.success ? clientsData.data.total : 0

  const invalidateClients = () => queryClient.invalidateQueries({ queryKey: ['clients'] })
  const [exporting, setExporting] = useState(false)

  const handleExport = async () => {
    setExporting(true)
    try {
      const res = await clientApi.list({
        name: debouncedSearch || undefined,
        page: 1,
        page_size: 1000,
      })
      const list = res.success ? res.data.items : []
      await exportToExcel(
        `clients_${new Date().toISOString().slice(0, 10)}.xlsx`,
        [
          { header: t('project.client.column.name'), value: (r) => r.name },
          { header: t('project.client.column.shortName'), value: (r) => r.short_name || '' },
          { header: t('project.client.column.industry'), value: (r) => r.industry || '' },
          { header: t('project.client.column.contact'), value: (r) => r.contact_person || '' },
          { header: t('project.client.column.email'), value: (r) => r.contact_email || '' },
          { header: t('project.client.column.phone'), value: (r) => r.contact_phone || '' },
          { header: t('project.client.column.address'), value: (r) => r.address || '' },
          { header: t('project.client.field.notes'), value: (r) => r.notes || '' },
        ],
        list,
      )
    } catch (e) {
      toast.error(apiErrorMessage(e, t('common.toast.actionFailed')))
    } finally {
      setExporting(false)
    }
  }

  const createMutation = useMutation({
    mutationFn: (data: CreateClientRequest) => clientApi.create(data),
    onSuccess: () => {
      toast.success(t('project.client.toast.createSuccess'))
      invalidateClients()
      setModalOpen(false)
      resetForm()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.client.toast.createFailed'))),
  })

  const updateMutation = useMutation({
    mutationFn: (data: { id: number; data: Partial<Client> }) => clientApi.update(data.id, data.data),
    onSuccess: () => {
      toast.success(t('project.client.toast.updateSuccess'))
      invalidateClients()
      setModalOpen(false)
      setEditingClient(null)
      resetForm()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.client.toast.updateFailed'))),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => clientApi.delete(id),
    onSuccess: () => {
      toast.success(t('project.client.toast.deleteSuccess'))
      invalidateClients()
      setDeleteConfirm(null)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.client.toast.deleteFailed'))),
  })

  const resetForm = () => setFormData(EMPTY_CLIENT_FORM)

  const handleOpenModal = useCallback((client?: Client) => {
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
      setFormData(EMPTY_CLIENT_FORM)
    }
    setModalOpen(true)
  }, [])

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
        invalidateClients()
      } else {
        toast.error(t('importDialog.toast.failed'))
      }
    } catch (e) {
      toast.error(apiErrorMessage(e, t('importDialog.toast.requestFailed')))
    } finally {
      setImportLoading(false)
    }
  }

  const columns: GridColDef[] = useMemo(() => [
    { field: 'name', headerName: t('project.client.column.name'), flex: 1.2, minWidth: 160 },
    { field: 'short_name', headerName: t('project.client.column.shortName'), width: 100 },
    { field: 'industry', headerName: t('project.client.column.industry'), width: 110 },
    { field: 'contact_person', headerName: t('project.client.column.contact'), width: 100 },
    { field: 'contact_email', headerName: t('project.client.column.email'), width: 160 },
    { field: 'contact_phone', headerName: t('project.client.column.phone'), width: 120 },
    { field: 'address', headerName: t('project.client.column.address'), flex: 1.5, minWidth: 180, valueGetter: (value) => value || '-' },
    {
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 80,
      sortable: false,
      renderCell: (params) => (
        <Box>
          {canEdit && (
            <IconButton size="small" onClick={() => handleOpenModal(params.row)}>
              <EditIcon fontSize="small" />
            </IconButton>
          )}
          {canDelete && (
            <IconButton size="small" color="error" onClick={() => setDeleteConfirm(params.row)}>
              <DeleteIcon fontSize="small" />
            </IconButton>
          )}
        </Box>
      ),
    },
  ], [t, canEdit, canDelete, handleOpenModal])

  const actions = (
    <>
      <Tooltip title={t('common.action.refresh')}>
        <IconButton size="small" onClick={invalidateClients} aria-label={t('common.action.refresh')}>
          <RefreshIcon fontSize="small" />
        </IconButton>
      </Tooltip>
      <Button variant="outlined" startIcon={<DownloadIcon />} onClick={handleExport} disabled={exporting}>{t('common.action.export')}</Button>
      {canCreate && (
        <>
          <Button variant="outlined" startIcon={<UploadIcon />} onClick={openImport}>{t('project.client.action.import')}</Button>
          <Button variant="contained" startIcon={<AddIcon />} onClick={() => handleOpenModal()}>{t('project.client.action.add')}</Button>
        </>
      )}
    </>
  )

  const filterNode = (
    <TextField
      placeholder={t('project.client.filter.search')}
      size="small"
      value={search}
      onChange={(e) => { setSearch(e.target.value); resetPage() }}
      sx={{ width: 200 }}
      slotProps={{ input: { startAdornment: <InputAdornment position="start"><SearchIcon /></InputAdornment> } }}
    />
  )

  return (
    <>
      {embedded ? (
        <Box>
          <PageToolbar
            filters={filterNode}
            actions={actions}
          />
          <Card sx={{ border: 'none', boxShadow: 'none' }}>
            <Box sx={{ height: 480 }}>
              <DataTable
                rows={clients}
                columns={columns}
                rowCount={total}
                paginationMode="server"
                paginationModel={paginationModel}
                onPaginationModelChange={setPaginationModel}
                sortingMode="server"
                sortModel={sortModel}
                onSortModelChange={(model) => { setSortModel(model); setPaginationModel(m => ({ ...m, page: 0 })) }}
                loading={loading}
              />
            </Box>
          </Card>
        </Box>
      ) : (
        <ListPageShell filters={filterNode} actions={actions}>
          <DataTable
            rows={clients}
            columns={columns}
            rowCount={total}
            paginationMode="server"
            paginationModel={paginationModel}
            onPaginationModelChange={setPaginationModel}
            sortingMode="server"
            sortModel={sortModel}
            onSortModelChange={(model) => { setSortModel(model); setPaginationModel(m => ({ ...m, page: 0 })) }}
            loading={loading}
          />
        </ListPageShell>
      )}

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
    </>
  )
}
