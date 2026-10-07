import { useState } from 'react'
import { Box, Button, Chip, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, FormHelperText, IconButton, Switch, TextField, Typography } from '@mui/material'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon } from '@mui/icons-material'
import type { GridColDef } from '@mui/x-data-grid'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, DataTable, useToast } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { apiErrorMessage } from '@/utils/password'
import { companyApi, type Company, type CreateCompanyRequest } from '../api'

const EMPTY_FORM = { name: '', prefix: '', width: '5', next: '1', wecom: false }

export function CompanySettings() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  const canEdit = useAuthStore((s) => s.hasPermission('config:edit'))
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editing, setEditing] = useState<Company | null>(null)
  const [form, setForm] = useState(EMPTY_FORM)
  const [deleteConfirm, setDeleteConfirm] = useState<Company | null>(null)

  const { data } = useQuery({ queryKey: ['companies'], queryFn: companyApi.list })
  const companies = data?.success ? data.data : []

  const invalidate = () => {
    queryClient.invalidateQueries({ queryKey: ['companies'] })
    queryClient.invalidateQueries({ queryKey: ['employees'] })
  }

  const saveMutation = useMutation({
    mutationFn: (body: CreateCompanyRequest) => (editing ? companyApi.update(editing.id, body) : companyApi.create(body)),
    onSuccess: () => {
      toast.success(editing ? t('company.toast.updateSuccess') : t('company.toast.createSuccess'))
      invalidate()
      setDialogOpen(false)
    },
    onError: (e) => toast.error(apiErrorMessage(e, editing ? t('company.toast.updateError') : t('company.toast.createError'))),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => companyApi.delete(id),
    onSuccess: () => {
      toast.success(t('company.toast.deleteSuccess'))
      invalidate()
      setDeleteConfirm(null)
    },
    onError: (e) => {
      toast.error(apiErrorMessage(e, t('company.toast.deleteError')))
      setDeleteConfirm(null)
    },
  })

  const openDialog = (c: Company | null) => {
    setEditing(c)
    setForm(c
      ? { name: c.name, prefix: c.employee_no_prefix, width: String(c.employee_no_width), next: String(c.employee_no_next), wecom: c.is_wecom_synced }
      : EMPTY_FORM)
    setDialogOpen(true)
  }

  const handleSave = () => {
    if (!form.name.trim()) { toast.error(t('company.toast.nameRequired')); return }
    saveMutation.mutate({
      name: form.name.trim(),
      employee_no_prefix: form.prefix.trim(),
      employee_no_width: Number(form.width),
      employee_no_next: Number(form.next),
      is_wecom_synced: form.wecom,
    })
  }

  const width = Math.max(0, Math.min(12, Math.floor(Number(form.width)) || 0))
  const preview = form.prefix + String(Math.max(0, Math.floor(Number(form.next)) || 0)).padStart(width, '0')

  const columns: GridColDef<Company>[] = [
    { field: 'name', headerName: t('company.column.name'), flex: 1, minWidth: 140 },
    { field: 'employee_no_prefix', headerName: t('company.column.prefix'), width: 110 },
    { field: 'employee_no_width', headerName: t('company.column.width'), width: 100 },
    { field: 'employee_no_next', headerName: t('company.column.next'), width: 110 },
    {
      field: 'is_wecom_synced',
      headerName: t('company.column.wecom'),
      width: 130,
      renderCell: (p) => (
        <Chip size="small" color={p.row.is_wecom_synced ? 'success' : 'default'} label={p.row.is_wecom_synced ? t('company.status.yes') : t('company.status.no')} />
      ),
    },
    { field: 'employee_count', headerName: t('company.column.count'), width: 100 },
  ]
  if (canEdit) {
    columns.push({
      field: 'actions',
      headerName: '',
      width: 100,
      sortable: false,
      renderCell: (p) => (
        <>
          <IconButton size="small" aria-label={t('company.action.edit')} onClick={() => openDialog(p.row)}><EditIcon fontSize="small" /></IconButton>
          <IconButton size="small" color="error" aria-label={t('company.action.delete')} onClick={() => setDeleteConfirm(p.row)}><DeleteIcon fontSize="small" /></IconButton>
        </>
      ),
    })
  }

  return (
    <Box>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
        <Typography variant="h6">{t('company.title')}</Typography>
        {canEdit && (
          <Button variant="contained" startIcon={<AddIcon />} onClick={() => openDialog(null)}>{t('company.action.add')}</Button>
        )}
      </Box>
      <Box sx={{ height: 500 }}>
        <DataTable rows={companies} columns={columns} hideFooter localeText={{ noRowsLabel: t('company.message.empty') }} />
      </Box>

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="xs" fullWidth>
        <DialogTitle>{editing ? t('company.dialog.edit') : t('company.dialog.create')}</DialogTitle>
        <DialogContent>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pt: 1 }}>
            <TextField required fullWidth label={t('company.field.name')} value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
            <TextField fullWidth label={t('company.field.prefix')} value={form.prefix} onChange={(e) => setForm({ ...form, prefix: e.target.value })} />
            <Box sx={{ display: 'flex', gap: 2 }}>
              <TextField fullWidth type="number" label={t('company.field.width')} value={form.width} slotProps={{ htmlInput: { min: 1, max: 12 } }} onChange={(e) => setForm({ ...form, width: e.target.value })} />
              <TextField fullWidth type="number" label={t('company.field.next')} value={form.next} slotProps={{ htmlInput: { min: 0 } }} onChange={(e) => setForm({ ...form, next: e.target.value })} />
            </Box>
            <Typography variant="body2" color="text.secondary">{t('company.message.previewNext', { no: preview })}</Typography>
            <Box>
              <FormControlLabel
                control={<Switch checked={form.wecom} onChange={(e) => setForm({ ...form, wecom: e.target.checked })} />}
                label={t('company.field.wecom')}
              />
              <FormHelperText sx={{ mt: 0, ml: 0 }}>{t('company.field.wecomHint')}</FormHelperText>
            </Box>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleSave} disabled={saveMutation.isPending}>{t('common.action.save')}</Button>
        </DialogActions>
      </Dialog>

      <ConfirmDialog
        open={!!deleteConfirm}
        title={t('company.dialog.delete')}
        message={t('company.dialog.confirmDelete', { name: deleteConfirm?.name })}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText={t('common.action.delete')}
        loading={deleteMutation.isPending}
      />
    </Box>
  )
}
