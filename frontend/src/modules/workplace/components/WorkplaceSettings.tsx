import { useState } from 'react'
import { Box, Button, Chip, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, IconButton, InputAdornment, MenuItem, Switch, TextField, Typography } from '@mui/material'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon, Search as SearchIcon } from '@mui/icons-material'
import type { GridColDef } from '@mui/x-data-grid'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, DataTable, useToast } from '@/components'
import { companyApi } from '@/modules/company/api'
import { useAuthStore } from '@/store/authStore'
import { httpStatus } from '@/utils/httpStatus'
import { apiErrorMessage } from '@/utils/password'
import { workplaceApi, type SaveWorkplaceRequest, type Workplace } from '../api'

const EMPTY_FORM = { company_id: '', name: '', alias: '', address: '', sort_order: '0', is_active: true }

export function WorkplaceSettings() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  const canEdit = useAuthStore((s) => s.hasPermission('config:edit'))
  const [companyFilter, setCompanyFilter] = useState('')
  const [search, setSearch] = useState('')
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editing, setEditing] = useState<Workplace | null>(null)
  const [form, setForm] = useState(EMPTY_FORM)
  const [deleteConfirm, setDeleteConfirm] = useState<Workplace | null>(null)

  const { data: companyData } = useQuery({ queryKey: ['companies'], queryFn: companyApi.list })
  const companies = companyData?.success ? companyData.data : []

  const { data } = useQuery({
    queryKey: ['workplaces', companyFilter, search],
    queryFn: () => workplaceApi.list({ company_id: companyFilter ? Number(companyFilter) : undefined, q: search.trim() || undefined }),
  })
  const workplaces = data?.success ? data.data : []

  const invalidate = () => {
    queryClient.invalidateQueries({ queryKey: ['workplaces'] })
    queryClient.invalidateQueries({ queryKey: ['employees'] })
  }

  const saveMutation = useMutation({
    mutationFn: (body: SaveWorkplaceRequest) => (editing ? workplaceApi.update(editing.id, body) : workplaceApi.create(body)),
    onSuccess: () => {
      toast.success(editing ? t('workplace.toast.updateSuccess') : t('workplace.toast.createSuccess'))
      invalidate()
      setDialogOpen(false)
    },
    onError: (e) => {
      if (httpStatus(e) === 409) toast.error(t('workplace.toast.duplicate'))
      else toast.error(apiErrorMessage(e, editing ? t('workplace.toast.updateError') : t('workplace.toast.createError')))
    },
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => workplaceApi.delete(id),
    onSuccess: () => {
      toast.success(t('workplace.toast.deleteSuccess'))
      invalidate()
      setDeleteConfirm(null)
    },
    onError: (e) => {
      toast.error(httpStatus(e) === 409 ? t('workplace.toast.inUse') : apiErrorMessage(e, t('workplace.toast.deleteError')))
      setDeleteConfirm(null)
    },
  })

  const openDialog = (w: Workplace | null) => {
    setEditing(w)
    setForm(w
      ? { company_id: String(w.company_id), name: w.name, alias: w.alias, address: w.address, sort_order: String(w.sort_order), is_active: w.is_active }
      : { ...EMPTY_FORM, company_id: companyFilter })
    setDialogOpen(true)
  }

  const handleSave = () => {
    if (!form.company_id) { toast.error(t('workplace.toast.companyRequired')); return }
    if (!form.name.trim()) { toast.error(t('workplace.toast.nameRequired')); return }
    saveMutation.mutate({
      company_id: Number(form.company_id),
      name: form.name.trim(),
      alias: form.alias.trim(),
      address: form.address.trim(),
      sort_order: Math.floor(Number(form.sort_order)) || 0,
      is_active: form.is_active,
    })
  }

  const columns: GridColDef<Workplace>[] = [
    { field: 'name', headerName: t('workplace.column.name'), flex: 1, minWidth: 140 },
    { field: 'alias', headerName: t('workplace.column.alias'), width: 140, valueGetter: (_, row) => row.alias || '-' },
    { field: 'company_name', headerName: t('workplace.column.company'), width: 150 },
    { field: 'address', headerName: t('workplace.column.address'), flex: 1.2, minWidth: 160, valueGetter: (_, row) => row.address || '-' },
    { field: 'sort_order', headerName: t('workplace.column.sortOrder'), width: 80 },
    {
      field: 'is_active',
      headerName: t('workplace.column.status'),
      width: 90,
      renderCell: (p) => (
        <Chip size="small" color={p.row.is_active ? 'success' : 'default'} label={p.row.is_active ? t('workplace.status.active') : t('workplace.status.inactive')} />
      ),
    },
    { field: 'employee_count', headerName: t('workplace.column.count'), width: 90 },
  ]
  if (canEdit) {
    columns.push({
      field: 'actions',
      headerName: '',
      width: 100,
      sortable: false,
      renderCell: (p) => (
        <>
          <IconButton size="small" aria-label={t('workplace.action.edit')} onClick={() => openDialog(p.row)}><EditIcon fontSize="small" /></IconButton>
          <IconButton size="small" color="error" aria-label={t('workplace.action.delete')} onClick={() => setDeleteConfirm(p.row)}><DeleteIcon fontSize="small" /></IconButton>
        </>
      ),
    })
  }

  return (
    <Box>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2, gap: 2, flexWrap: 'wrap' }}>
        <Typography variant="h6">{t('workplace.title')}</Typography>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 2 }}>
          <TextField
            select
            size="small"
            label={t('workplace.filter.company')}
            value={companyFilter}
            onChange={(e) => setCompanyFilter(e.target.value)}
            sx={{ minWidth: 150 }}
          >
            <MenuItem value="">{t('common.option.all')}</MenuItem>
            {companies.map((c) => <MenuItem key={c.id} value={String(c.id)}>{c.name}</MenuItem>)}
          </TextField>
          <TextField
            size="small"
            placeholder={t('workplace.filter.search')}
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            slotProps={{ input: { startAdornment: <InputAdornment position="start"><SearchIcon /></InputAdornment> } }}
          />
          {canEdit && (
            <Button variant="contained" startIcon={<AddIcon />} onClick={() => openDialog(null)}>{t('workplace.action.add')}</Button>
          )}
        </Box>
      </Box>
      <Box sx={{ height: 500 }}>
        {/* paginated: the grid shows at most 100 rows at a time */}
        <DataTable
          rows={workplaces}
          columns={columns}
          initialState={{ pagination: { paginationModel: { pageSize: 50 } } }}
          localeText={{ noRowsLabel: t('workplace.message.empty') }}
        />
      </Box>

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="xs" fullWidth>
        <DialogTitle>{editing ? t('workplace.dialog.edit') : t('workplace.dialog.create')}</DialogTitle>
        <DialogContent>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pt: 1 }}>
            <TextField
              select
              required
              fullWidth
              label={t('workplace.field.company')}
              value={form.company_id}
              disabled={!!editing}
              helperText={editing ? t('workplace.field.companyLocked') : undefined}
              onChange={(e) => setForm({ ...form, company_id: e.target.value })}
            >
              {companies.map((c) => <MenuItem key={c.id} value={String(c.id)}>{c.name}</MenuItem>)}
            </TextField>
            <TextField required fullWidth label={t('workplace.field.name')} value={form.name} slotProps={{ htmlInput: { maxLength: 100 } }} onChange={(e) => setForm({ ...form, name: e.target.value })} />
            <TextField fullWidth label={t('workplace.field.alias')} value={form.alias} helperText={t('workplace.field.aliasHint')} slotProps={{ htmlInput: { maxLength: 100 } }} onChange={(e) => setForm({ ...form, alias: e.target.value })} />
            <TextField fullWidth label={t('workplace.field.address')} value={form.address} slotProps={{ htmlInput: { maxLength: 255 } }} onChange={(e) => setForm({ ...form, address: e.target.value })} />
            <TextField fullWidth type="number" label={t('workplace.field.sortOrder')} value={form.sort_order} onChange={(e) => setForm({ ...form, sort_order: e.target.value })} />
            <FormControlLabel
              control={<Switch checked={form.is_active} onChange={(e) => setForm({ ...form, is_active: e.target.checked })} />}
              label={t('workplace.field.active')}
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleSave} disabled={saveMutation.isPending}>{t('common.action.save')}</Button>
        </DialogActions>
      </Dialog>

      <ConfirmDialog
        open={!!deleteConfirm}
        title={t('workplace.dialog.delete')}
        message={`${t('workplace.dialog.confirmDelete', { name: deleteConfirm?.display_name })} ${t('workplace.message.deleteHint')}`}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText={t('common.action.delete')}
        loading={deleteMutation.isPending}
      />
    </Box>
  )
}
