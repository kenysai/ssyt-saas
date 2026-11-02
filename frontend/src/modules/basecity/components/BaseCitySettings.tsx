import { useState } from 'react'
import { Box, Button, Chip, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, IconButton, Switch, TextField, Typography } from '@mui/material'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon, ArrowUpward as UpIcon, ArrowDownward as DownIcon } from '@mui/icons-material'
import type { GridColDef } from '@mui/x-data-grid'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, DataTable, InfoHint, useToast, DEFAULT_PAGE_SIZE } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { httpStatus } from '@/utils/httpStatus'
import { apiErrorMessage } from '@/utils/apiError'
import { baseCityApi, type BaseCity, type SaveBaseCityRequest } from '../api'

const EMPTY_FORM = { name: '', is_active: true }

export function BaseCitySettings() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  const canEdit = useAuthStore((s) => s.hasPermission('config:edit'))
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editing, setEditing] = useState<BaseCity | null>(null)
  const [form, setForm] = useState(EMPTY_FORM)
  const [deleteConfirm, setDeleteConfirm] = useState<BaseCity | null>(null)

  const { data } = useQuery({ queryKey: ['base-cities'], queryFn: baseCityApi.list })
  const cities = data?.success ? data.data : []

  // The employee form and filter offer this list too (under ['employees']), so they must refetch it.
  const invalidate = () => {
    queryClient.invalidateQueries({ queryKey: ['base-cities'] })
    queryClient.invalidateQueries({ queryKey: ['employees'] })
  }

  const saveMutation = useMutation({
    mutationFn: (body: SaveBaseCityRequest) => (editing ? baseCityApi.update(editing.id, body) : baseCityApi.create(body)),
    onSuccess: () => {
      toast.success(editing ? t('baseCity.toast.updateSuccess') : t('baseCity.toast.createSuccess'))
      invalidate()
      setDialogOpen(false)
    },
    onError: (e) => {
      if (httpStatus(e) === 409) toast.error(t('baseCity.toast.duplicate'))
      else toast.error(apiErrorMessage(e, editing ? t('baseCity.toast.updateError') : t('baseCity.toast.createError')))
    },
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => baseCityApi.delete(id),
    onSuccess: () => {
      toast.success(t('baseCity.toast.deleteSuccess'))
      invalidate()
      setDeleteConfirm(null)
    },
    onError: (e) => {
      toast.error(apiErrorMessage(e, t('baseCity.toast.deleteError')))
      setDeleteConfirm(null)
    },
  })

  const reorderMutation = useMutation({
    mutationFn: (ids: number[]) => baseCityApi.reorder(ids),
    onSuccess: invalidate,
    onError: (e) => {
      toast.error(apiErrorMessage(e, t('baseCity.toast.reorderError')))
      invalidate()
    },
  })

  const move = (index: number, delta: -1 | 1) => {
    const ids = cities.map((c) => c.id)
    const target = index + delta
    if (target < 0 || target >= ids.length) return
    ;[ids[index], ids[target]] = [ids[target], ids[index]]
    reorderMutation.mutate(ids)
  }

  const openDialog = (c: BaseCity | null) => {
    setEditing(c)
    setForm(c ? { name: c.name, is_active: c.is_active } : EMPTY_FORM)
    setDialogOpen(true)
  }

  const handleSave = () => {
    if (!form.name.trim()) { toast.error(t('baseCity.toast.nameRequired')); return }
    saveMutation.mutate({ name: form.name.trim(), is_active: form.is_active })
  }

  const columns: GridColDef<BaseCity>[] = [
    { field: 'order', headerName: t('baseCity.column.order'), width: 80, sortable: false, valueGetter: (_, row) => cities.findIndex((c) => c.id === row.id) + 1 },
    { field: 'name', headerName: t('baseCity.column.name'), flex: 1, minWidth: 140, sortable: false },
    {
      field: 'is_active',
      headerName: t('baseCity.column.status'),
      width: 100,
      sortable: false,
      renderCell: (p) => (
        <Chip size="small" color={p.row.is_active ? 'success' : 'default'} label={p.row.is_active ? t('baseCity.status.active') : t('baseCity.status.inactive')} />
      ),
    },
    { field: 'employee_count', headerName: t('baseCity.column.count'), width: 90, sortable: false },
  ]
  if (canEdit) {
    columns.push({
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 136,
      sortable: false,
      renderCell: (p) => {
        const index = cities.findIndex((c) => c.id === p.row.id)
        return (
          <>
            <IconButton size="small" aria-label={t('baseCity.action.moveUp')} disabled={index <= 0 || reorderMutation.isPending} onClick={() => move(index, -1)}><UpIcon fontSize="small" /></IconButton>
            <IconButton size="small" aria-label={t('baseCity.action.moveDown')} disabled={index >= cities.length - 1 || reorderMutation.isPending} onClick={() => move(index, 1)}><DownIcon fontSize="small" /></IconButton>
            <IconButton size="small" aria-label={t('baseCity.action.edit')} onClick={() => openDialog(p.row)}><EditIcon fontSize="small" /></IconButton>
            <IconButton size="small" color="error" aria-label={t('baseCity.action.delete')} onClick={() => setDeleteConfirm(p.row)}><DeleteIcon fontSize="small" /></IconButton>
          </>
        )
      },
    })
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, height: '100%' }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2, flexShrink: 0 }}>
        <Typography variant="h6" sx={{ display: 'flex', alignItems: 'center' }}>
          {t('baseCity.title')}
          <InfoHint title={t('baseCity.intro')} />
        </Typography>
        {canEdit && (
          <Button variant="contained" startIcon={<AddIcon />} onClick={() => openDialog(null)}>{t('baseCity.action.add')}</Button>
        )}
      </Box>
      <Box sx={{ flex: 1, minHeight: 320, display: 'flex', flexDirection: 'column' }}>
        {/* paginated: the grid shows at most 100 rows at a time and the list is meant to keep growing */}
        <DataTable
          rows={cities}
          columns={columns}
          disableColumnMenu
          initialState={{ pagination: { paginationModel: { pageSize: DEFAULT_PAGE_SIZE } } }}
          localeText={{ noRowsLabel: t('baseCity.message.empty') }}
        />
      </Box>

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="xs" fullWidth>
        <DialogTitle>{editing ? t('baseCity.dialog.edit') : t('baseCity.dialog.create')}</DialogTitle>
        <DialogContent>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pt: 1 }}>
            <TextField
              required
              fullWidth
              label={t('baseCity.field.name')}
              value={form.name}
              helperText={editing ? t('baseCity.dialog.renameNote') : undefined}
              slotProps={{ htmlInput: { maxLength: 50 } }}
              onChange={(e) => setForm({ ...form, name: e.target.value })}
            />
            <FormControlLabel
              control={<Switch checked={form.is_active} onChange={(e) => setForm({ ...form, is_active: e.target.checked })} />}
              label={t('baseCity.field.active')}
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
        title={t('baseCity.dialog.delete')}
        message={t('baseCity.dialog.confirmDelete', { name: deleteConfirm?.name })}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText={t('common.action.delete')}
        loading={deleteMutation.isPending}
      />
    </Box>
  )
}
