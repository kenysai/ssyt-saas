import { useState } from 'react'
import { Box, Button, Chip, Dialog, DialogActions, DialogContent, DialogTitle, Divider, FormControlLabel, FormHelperText, IconButton, Switch, TextField, Typography } from '@mui/material'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon, Star as StarIcon, Block as BlockIcon, CheckCircleOutlined as EnableIcon } from '@mui/icons-material'
import type { ColumnDef } from '@/components/table/types'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, DataTable, useToast } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { apiErrorBody, apiErrorMessage } from '@/utils/apiError'
import { companyApi, type Company, type CreateCompanyRequest } from '../api'

const EMPTY_FORM = {
  name: '', prefix: '', width: '5', next: '1', wecom: false,
  // the company as the issuer of offers: empty = left out of the letter
  displayName: '', hrPhone: '', payrollBank: '', internshipClause: '', validDays: '', documents: '',
}
const MIN_VALID_DAYS = 1
const MAX_VALID_DAYS = 90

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
    onError: (e) => {
      toast.error(apiErrorMessage(e, editing ? t('company.toast.updateError') : t('company.toast.createError')))
      // somebody else saved first: show what is stored now, so the next save starts from it
      if (apiErrorBody(e)?.code === 'COMPANY_VERSION_CONFLICT') invalidate()
    },
  })

  const stateMutation = useMutation({
    mutationFn: ({ id, action }: { id: number; action: 'default' | 'disable' | 'enable' }) =>
      action === 'default' ? companyApi.setDefault(id) : action === 'disable' ? companyApi.disable(id) : companyApi.enable(id),
    onSuccess: (_, { action }) => {
      toast.success(t(`company.toast.${action}Success`))
      invalidate()
    },
    onError: (e) => toast.error(apiErrorMessage(e, t('company.toast.stateError'))),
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
      ? {
          name: c.name, prefix: c.employee_no_prefix, width: String(c.employee_no_width), next: String(c.employee_no_next), wecom: c.is_wecom_synced,
          // a display name that is just the legal name is shown as "not set": that is what an empty one means
          displayName: !c.display_name || c.display_name === c.name ? '' : c.display_name,
          hrPhone: c.hr_phone ?? '', payrollBank: c.offer_payroll_bank ?? '', internshipClause: c.offer_internship_clause ?? '',
          validDays: c.offer_valid_days == null ? '' : String(c.offer_valid_days), documents: c.offer_documents ?? '',
        }
      : EMPTY_FORM)
    setDialogOpen(true)
  }

  const handleSave = () => {
    if (!form.name.trim()) { toast.error(t('company.toast.nameRequired')); return }
    const days = form.validDays.trim()
    if (days && !(Number.isInteger(Number(days)) && Number(days) >= MIN_VALID_DAYS && Number(days) <= MAX_VALID_DAYS)) {
      toast.error(t('errors.COMPANY_OFFER_VALID_DAYS_INVALID'))
      return
    }
    saveMutation.mutate({
      name: form.name.trim(),
      employee_no_prefix: form.prefix.trim(),
      employee_no_width: Number(form.width),
      employee_no_next: Number(form.next),
      is_wecom_synced: form.wecom,
      display_name: form.displayName.trim(),
      hr_phone: form.hrPhone.trim(),
      offer_payroll_bank: form.payrollBank.trim(),
      offer_internship_clause: form.internshipClause.trim(),
      offer_valid_days: days ? Number(days) : null,
      offer_documents: form.documents.trim(),
      ...(editing ? { version: editing.version } : {}),
    })
  }

  const width = Math.max(0, Math.min(12, Math.floor(Number(form.width)) || 0))
  const preview = form.prefix + String(Math.max(0, Math.floor(Number(form.next)) || 0)).padStart(width, '0')

  const columns: ColumnDef<Company>[] = [
    {
      field: 'name',
      headerName: t('company.column.name'),
      flex: 1,
      minWidth: 240,
      renderCell: (p) => (
        <Box sx={{ minWidth: 0, lineHeight: 1.4 }}>
          <Typography variant="body2" noWrap>{p.row.name}</Typography>
          {/* what the offer letter calls the company and the phone it ends with: the company as an issuer of offers */}
          <Typography variant="caption" color="text.secondary" component="div" noWrap>
            {[
              p.row.display_name && p.row.display_name !== p.row.name ? p.row.display_name : '',
              p.row.hr_phone || t('company.label.noPhone'),
            ].filter(Boolean).join(' · ')}
          </Typography>
        </Box>
      ),
    },
    { field: 'employee_no_prefix', headerName: t('company.column.prefix'), width: 100 },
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
    { field: 'employee_count', headerName: t('company.column.count'), width: 90 },
    {
      field: 'is_active',
      headerName: t('company.column.offerStatus'),
      width: 150,
      renderCell: (p) => (
        <Box sx={{ display: 'flex', gap: 0.5 }}>
          <Chip size="small" color={p.row.is_active ? 'success' : 'default'} label={p.row.is_active ? t('company.status.active') : t('company.status.inactive')} />
          {p.row.is_default && <Chip size="small" color="primary" variant="outlined" label={t('company.status.default')} />}
        </Box>
      ),
    },
    { field: 'offer_count', headerName: t('company.column.offerCount'), width: 90 },
  ]
  if (canEdit) {
    columns.push({
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 136,
      sortable: false,
      renderCell: (p) => (
        <>
          <IconButton
            size="small"
            aria-label={t('company.action.setDefault')}
            disabled={p.row.is_default || !p.row.is_active || stateMutation.isPending}
            onClick={() => stateMutation.mutate({ id: p.row.id, action: 'default' })}
          >
            <StarIcon fontSize="small" />
          </IconButton>
          {p.row.is_active ? (
            <IconButton
              size="small"
              aria-label={t('company.action.disable')}
              disabled={p.row.is_default || stateMutation.isPending}
              onClick={() => stateMutation.mutate({ id: p.row.id, action: 'disable' })}
            >
              <BlockIcon fontSize="small" />
            </IconButton>
          ) : (
            <IconButton size="small" aria-label={t('company.action.enable')} disabled={stateMutation.isPending} onClick={() => stateMutation.mutate({ id: p.row.id, action: 'enable' })}>
              <EnableIcon fontSize="small" />
            </IconButton>
          )}
          <IconButton size="small" aria-label={t('company.action.edit')} onClick={() => openDialog(p.row)}><EditIcon fontSize="small" /></IconButton>
          <IconButton size="small" color="error" aria-label={t('company.action.delete')} onClick={() => setDeleteConfirm(p.row)}><DeleteIcon fontSize="small" /></IconButton>
        </>
      ),
    })
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, height: '100%' }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2, flexShrink: 0 }}>
        <Typography variant="h6">{t('company.title')}</Typography>
        {canEdit && (
          <Button variant="contained" startIcon={<AddIcon />} onClick={() => openDialog(null)}>{t('company.action.add')}</Button>
        )}
      </Box>
      <Box sx={{ flex: 1, minHeight: 320, display: 'flex', flexDirection: 'column' }}>
        <DataTable rows={companies} columns={columns} hideFooter rowHeight={56} localeText={{ noRowsLabel: t('company.message.empty') }} />
      </Box>

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="sm" fullWidth>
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
            <Divider />
            <Box>
              <Typography variant="subtitle2">{t('company.dialog.offerGroup')}</Typography>
              <Typography variant="caption" color="text.secondary">{t('company.message.offerGroupHint')}</Typography>
            </Box>
            <TextField
              fullWidth
              label={t('company.field.displayName')}
              value={form.displayName}
              placeholder={form.name}
              helperText={t('company.field.displayNameHint')}
              slotProps={{ htmlInput: { maxLength: 128 } }}
              onChange={(e) => setForm({ ...form, displayName: e.target.value })}
            />
            <TextField
              fullWidth
              label={t('company.field.hrPhone')}
              value={form.hrPhone}
              helperText={t('company.field.hrPhoneHint')}
              slotProps={{ htmlInput: { maxLength: 32 } }}
              onChange={(e) => setForm({ ...form, hrPhone: e.target.value })}
            />
            <TextField
              fullWidth
              label={t('company.field.offerPayrollBank')}
              value={form.payrollBank}
              helperText={t('company.field.offerPayrollBankHint')}
              slotProps={{ htmlInput: { maxLength: 64 } }}
              onChange={(e) => setForm({ ...form, payrollBank: e.target.value })}
            />
            <TextField
              fullWidth
              multiline
              minRows={2}
              label={t('company.field.offerInternshipClause')}
              value={form.internshipClause}
              helperText={t('company.field.offerInternshipClauseHint')}
              slotProps={{ htmlInput: { maxLength: 500 } }}
              onChange={(e) => setForm({ ...form, internshipClause: e.target.value })}
            />
            <TextField
              fullWidth
              type="number"
              label={t('company.field.offerValidDays')}
              value={form.validDays}
              helperText={t('company.field.offerValidDaysHint')}
              slotProps={{ htmlInput: { min: MIN_VALID_DAYS, max: MAX_VALID_DAYS } }}
              onChange={(e) => setForm({ ...form, validDays: e.target.value })}
            />
            <TextField
              fullWidth
              multiline
              minRows={3}
              label={t('company.field.offerDocuments')}
              value={form.documents}
              helperText={t('company.field.offerDocumentsHint')}
              slotProps={{ htmlInput: { maxLength: 2000 } }}
              onChange={(e) => setForm({ ...form, documents: e.target.value })}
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
        title={t('company.dialog.delete')}
        message={`${t('company.dialog.confirmDelete', { name: deleteConfirm?.name })} ${t('company.message.deleteHint')}`}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText={t('common.action.delete')}
        loading={deleteMutation.isPending}
      />
    </Box>
  )
}
