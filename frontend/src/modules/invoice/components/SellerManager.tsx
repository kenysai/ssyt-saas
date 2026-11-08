import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Box, Button, Checkbox, Chip, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, Grid, IconButton, TextField, Tooltip,
} from '@mui/material'
import { Add as AddIcon, Delete as DeleteIcon, Edit as EditIcon } from '@mui/icons-material'
import type { ColumnDef } from '@/components/table/types'
import { ConfirmDialog, DataTable, useToast } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'
import { invoiceApi, type InvoiceSeller, type InvoiceSellerInput } from '../api'

const emptySeller: InvoiceSellerInput = {
  name: '', address: '', phone: '', fax: '', vat_number: '', bank_name: '', bank_address: '', bank_account: '',
  account_name: '', swift_code: '', invoice_suffix: 'SH', is_default: false,
}

export function SellerManager() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [editing, setEditing] = useState<InvoiceSeller | null>(null)
  const [dialogOpen, setDialogOpen] = useState(false)
  const [form, setForm] = useState<InvoiceSellerInput>(emptySeller)
  const [deleting, setDeleting] = useState<InvoiceSeller | null>(null)

  const { data, isFetching } = useQuery({ queryKey: ['invoices', 'sellers'], queryFn: invoiceApi.listSellers })
  const sellers = data?.success ? data.data : []

  const refresh = () => queryClient.invalidateQueries({ queryKey: ['invoices', 'sellers'] })

  const saveMutation = useMutation({
    mutationFn: (input: InvoiceSellerInput) => (editing ? invoiceApi.updateSeller(editing.id, input) : invoiceApi.createSeller(input)),
    onSuccess: () => {
      toast.success(t('invoice.toast.sellerSaved'))
      refresh()
      setDialogOpen(false)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('invoice.toast.sellerSaveFailed'))),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => invoiceApi.deleteSeller(id),
    onSuccess: () => {
      toast.success(t('invoice.toast.sellerDeleted'))
      refresh()
      setDeleting(null)
    },
    onError: (e: unknown) => {
      toast.error(apiErrorMessage(e, t('invoice.toast.sellerDeleteFailed')))
      setDeleting(null)
    },
  })

  const openCreate = () => {
    setEditing(null)
    setForm(emptySeller)
    setDialogOpen(true)
  }
  const openEdit = (s: InvoiceSeller) => {
    setEditing(s)
    setForm({ ...s })
    setDialogOpen(true)
  }
  const field = (key: keyof InvoiceSellerInput, label: string, extra: { multiline?: boolean; required?: boolean; max?: number; sm?: number } = {}) => (
    <Grid size={{ xs: 12, sm: extra.sm ?? 6 }}>
      <TextField
        label={label} fullWidth required={extra.required} multiline={extra.multiline} minRows={extra.multiline ? 2 : undefined}
        value={form[key] as string} onChange={(e) => setForm({ ...form, [key]: e.target.value })}
        slotProps={{ htmlInput: { maxLength: extra.max } }}
      />
    </Grid>
  )

  const columns: ColumnDef<InvoiceSeller>[] = useMemo(() => [
    { field: 'name', headerName: t('invoice.column.sellerName'), flex: 1, minWidth: 240 },
    { field: 'invoice_suffix', headerName: t('invoice.column.suffix'), width: 90 },
    { field: 'bank_account', headerName: t('invoice.column.bankAccount'), width: 180 },
    {
      field: 'is_default', headerName: t('invoice.column.default'), width: 84,
      renderCell: (params) => (params.row.is_default
        ? <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}><Chip size="small" color="primary" label={t('invoice.column.default')} /></Box>
        : null),
    },
    {
      field: 'actions', headerName: t('invoice.column.actions'), width: 80, sortable: false,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <IconButton size="small" title={t('invoice.action.editSeller')} aria-label={t('invoice.action.editSeller')} onClick={() => openEdit(params.row)}>
            <EditIcon fontSize="small" />
          </IconButton>
          <Tooltip title={params.row.is_default ? t('invoice.message.defaultSellerHint') : t('invoice.action.deleteSeller')}>
            <span>
              <IconButton size="small" color="error" disabled={params.row.is_default} aria-label={t('invoice.action.deleteSeller')} onClick={() => setDeleting(params.row)}>
                <DeleteIcon fontSize="small" />
              </IconButton>
            </span>
          </Tooltip>
        </Box>
      ),
    },
  ], [t])

  return (
    <Box>
      <Box sx={{ display: 'flex', justifyContent: 'flex-end', mb: 2 }}>
        <Button variant="contained" startIcon={<AddIcon />} onClick={openCreate}>{t('invoice.action.newSeller')}</Button>
      </Box>
      <Box sx={{ height: 420 }}>
        <DataTable rows={sellers} columns={columns} loading={isFetching} hideFooter />
      </Box>

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="md" fullWidth>
        <DialogTitle>{editing ? t('invoice.dialog.sellerEdit') : t('invoice.dialog.sellerCreate')}</DialogTitle>
        <DialogContent>
          <Grid container spacing={2} sx={{ pt: 1 }}>
            {field('name', t('invoice.field.sellerName'), { required: true, max: 255, sm: 12 })}
            {field('address', t('invoice.field.sellerAddress'), { multiline: true, max: 1000, sm: 12 })}
            {field('phone', t('invoice.field.phone'), { max: 100 })}
            {field('fax', t('invoice.field.fax'), { max: 100 })}
            {field('vat_number', t('invoice.field.vatNumber'), { max: 100 })}
            {field('invoice_suffix', t('invoice.field.suffix'), { max: 10 })}
            {field('bank_name', t('invoice.field.bankName'), { max: 255 })}
            {field('swift_code', t('invoice.field.swiftCode'), { max: 50 })}
            {field('bank_address', t('invoice.field.bankAddress'), { multiline: true, max: 1000, sm: 12 })}
            {field('bank_account', t('invoice.field.bankAccount'), { max: 100 })}
            {field('account_name', t('invoice.field.accountName'), { max: 255 })}
            <Grid size={{ xs: 12 }}>
              <FormControlLabel
                control={<Checkbox checked={form.is_default} disabled={!!editing?.is_default} onChange={(e) => setForm({ ...form, is_default: e.target.checked })} />}
                label={t('invoice.field.isDefault')}
              />
            </Grid>
          </Grid>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" disabled={!form.name.trim() || saveMutation.isPending} onClick={() => saveMutation.mutate(form)}>
            {t('common.action.save')}
          </Button>
        </DialogActions>
      </Dialog>

      <ConfirmDialog
        open={!!deleting}
        title={t('invoice.dialog.sellerDeleteTitle')}
        message={t('invoice.dialog.sellerDeleteMessage', { name: deleting?.name })}
        confirmColor="error"
        loading={deleteMutation.isPending}
        onConfirm={() => deleting && deleteMutation.mutate(deleting.id)}
        onCancel={() => setDeleting(null)}
      />
    </Box>
  )
}
