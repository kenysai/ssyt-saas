import { useState } from 'react'
import { Box, Button, Chip, Dialog, DialogActions, DialogContent, DialogTitle, Divider, FormControlLabel, IconButton, InputAdornment, MenuItem, Switch, TextField, Typography } from '@mui/material'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon, Search as SearchIcon } from '@mui/icons-material'
import type { ColumnDef } from '@/components/table/types'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, DataTable, useToast, DEFAULT_PAGE_SIZE } from '@/components'
import { companyApi } from '@/modules/company/api'
import { clientApi } from '@/modules/project/api'
import { useAuthStore } from '@/store/authStore'
import { httpStatus } from '@/utils/httpStatus'
import { apiErrorMessage } from '@/utils/apiError'
import { workplaceApi, type SaveWorkplaceRequest, type Workplace, type WorkplaceType } from '../api'

const WORKPLACE_TYPES: WorkplaceType[] = ['own', 'isv', 'onsite']
const EMPTY_FORM = { company_id: '', client_id: '', name: '', type: 'own' as WorkplaceType, address: '', salaryStructure: '', socialInsuranceNote: '', is_active: true }

export function WorkplaceSettings() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  const canEdit = useAuthStore((s) => s.hasPermission('config:edit'))
  const [companyFilter, setCompanyFilter] = useState('')
  const [search, setSearch] = useState('')
  const [typeFilter, setTypeFilter] = useState<WorkplaceType | ''>('')
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editing, setEditing] = useState<Workplace | null>(null)
  const [form, setForm] = useState(EMPTY_FORM)
  const [deleteConfirm, setDeleteConfirm] = useState<Workplace | null>(null)

  const { data: companyData } = useQuery({ queryKey: ['companies'], queryFn: companyApi.list })
  const companies = companyData?.success ? companyData.data : []

  // The clients an on-site workplace can belong to
  const { data: clientData } = useQuery({ queryKey: ['clients', 'options'], queryFn: () => clientApi.list({ page_size: 1000 }) })
  const clients = clientData?.success ? clientData.data.items : []

  const { data } = useQuery({
    queryKey: ['workplaces', companyFilter, search],
    queryFn: () => workplaceApi.list({ company_id: companyFilter ? Number(companyFilter) : undefined, q: search.trim() || undefined }),
  })
  // in the server's order (我司 first, then by name in pinyin); the type is narrowed here, the list is complete
  const workplaces = (data?.success ? data.data : []).filter((w) => !typeFilter || w.type === typeFilter)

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
      ? {
          company_id: w.company_id == null ? '' : String(w.company_id),
          client_id: w.client_id == null ? '' : String(w.client_id),
          name: w.name, type: w.type, address: w.address,
          salaryStructure: w.offer_salary_structure ?? '', socialInsuranceNote: w.offer_social_insurance_note ?? '', is_active: w.is_active,
        }
      : { ...EMPTY_FORM, company_id: companyFilter })
    setDialogOpen(true)
  }

  // The type decides the owner: an on-site workplace belongs to a client, the others to a company.
  const onsite = form.type === 'onsite'

  const handleSave = () => {
    if (onsite ? !form.client_id : !form.company_id) {
      toast.error(onsite ? t('workplace.toast.clientRequired') : t('workplace.toast.companyRequired'))
      return
    }
    if (!form.name.trim()) { toast.error(t('workplace.toast.nameRequired')); return }
    saveMutation.mutate({
      company_id: onsite ? undefined : Number(form.company_id),
      client_id: onsite ? Number(form.client_id) : undefined,
      name: form.name.trim(),
      type: form.type,
      address: form.address.trim(),
      offer_salary_structure: form.salaryStructure.trim(),
      offer_social_insurance_note: form.socialInsuranceNote.trim(),
      is_active: form.is_active,
    })
  }

  const columns: ColumnDef<Workplace>[] = [
    { field: 'name', headerName: t('workplace.column.name'), flex: 1, minWidth: 140 },
    {
      field: 'type',
      headerName: t('workplace.column.type'),
      width: 90,
      renderCell: (p) => (
        <Chip size="small" variant="outlined" color={p.row.type === 'own' ? 'primary' : 'default'} label={t(`workplace.label.${p.row.type}`)} />
      ),
    },
    { field: 'company_name', headerName: t('workplace.column.owner'), width: 220, minWidth: 180, valueGetter: (_, row) => (row.type === 'onsite' ? row.client_name : row.company_name) },
    { field: 'address', headerName: t('workplace.column.address'), flex: 1.2, minWidth: 160, valueGetter: (_, row) => row.address || '-' },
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
      headerName: t('common.label.actions'),
      width: 80,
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
    <Box sx={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, height: '100%' }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2, gap: 2, flexWrap: 'wrap', flexShrink: 0 }}>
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
            select
            size="small"
            label={t('workplace.filter.type')}
            value={typeFilter}
            onChange={(e) => setTypeFilter(e.target.value as WorkplaceType | '')}
            sx={{ minWidth: 110 }}
          >
            <MenuItem value="">{t('common.option.all')}</MenuItem>
            {WORKPLACE_TYPES.map((type) => <MenuItem key={type} value={type}>{t(`workplace.label.${type}`)}</MenuItem>)}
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
      <Box sx={{ flex: 1, minHeight: 320, display: 'flex', flexDirection: 'column' }}>
        {/* paginated: the grid shows at most 100 rows at a time */}
        <DataTable
          rows={workplaces}
          columns={columns}
          initialState={{ pagination: { paginationModel: { pageSize: DEFAULT_PAGE_SIZE } } }}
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
              label={t('workplace.field.type')}
              value={form.type}
              onChange={(e) => setForm({ ...form, type: e.target.value as WorkplaceType })}
            >
              {WORKPLACE_TYPES.map((type) => <MenuItem key={type} value={type}>{t(`workplace.label.${type}`)}</MenuItem>)}
            </TextField>
            {onsite ? (
              <TextField
                select
                required
                fullWidth
                label={t('workplace.field.client')}
                value={form.client_id}
                onChange={(e) => setForm({ ...form, client_id: e.target.value })}
              >
                {clients.map((c) => <MenuItem key={c.id} value={String(c.id)}>{c.name}</MenuItem>)}
              </TextField>
            ) : (
              <TextField
                select
                required
                fullWidth
                label={t('workplace.field.company')}
                value={form.company_id}
                onChange={(e) => setForm({ ...form, company_id: e.target.value })}
              >
                {companies.map((c) => <MenuItem key={c.id} value={String(c.id)}>{c.name}</MenuItem>)}
              </TextField>
            )}
            <TextField required fullWidth label={t('workplace.field.name')} value={form.name} slotProps={{ htmlInput: { maxLength: 100 } }} onChange={(e) => setForm({ ...form, name: e.target.value })} />
            <TextField fullWidth label={t('workplace.field.address')} value={form.address} slotProps={{ htmlInput: { maxLength: 255 } }} onChange={(e) => setForm({ ...form, address: e.target.value })} />
            <Divider />
            <Box>
              <Typography variant="subtitle2">{t('workplace.dialog.offerGroup')}</Typography>
              <Typography variant="caption" color="text.secondary">{t('workplace.message.offerGroupHint')}</Typography>
            </Box>
            <TextField
              fullWidth
              multiline
              minRows={2}
              label={t('workplace.field.offerSalaryStructure')}
              value={form.salaryStructure}
              slotProps={{ htmlInput: { maxLength: 500 } }}
              onChange={(e) => setForm({ ...form, salaryStructure: e.target.value })}
            />
            <TextField
              fullWidth
              multiline
              minRows={3}
              label={t('workplace.field.offerSocialInsuranceNote')}
              value={form.socialInsuranceNote}
              slotProps={{ htmlInput: { maxLength: 1000 } }}
              onChange={(e) => setForm({ ...form, socialInsuranceNote: e.target.value })}
            />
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
        message={`${t('workplace.dialog.confirmDelete', { name: deleteConfirm?.name })} ${t('workplace.message.deleteHint')}`}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText={t('common.action.delete')}
        loading={deleteMutation.isPending}
      />
    </Box>
  )
}
