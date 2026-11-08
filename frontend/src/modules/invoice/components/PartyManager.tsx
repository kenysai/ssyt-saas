import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Autocomplete, Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, Grid, IconButton, TextField } from '@mui/material'
import { Add as AddIcon, Delete as DeleteIcon, Edit as EditIcon } from '@mui/icons-material'
import type { ColumnDef } from '@/components/table/types'
import { ConfirmDialog, DataTable, useToast } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { clientApi } from '@/modules/project/api'
import { formatDateTime } from '@/utils/date'
import { apiErrorMessage } from '@/utils/apiError'
import { invoiceApi, type SavedParty, type SavedPartyInput } from '../api'

const emptyParty: SavedPartyInput = { name: '', address: '', note: '', client_id: null }

export function PartyManager() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  // Whoever can issue invoices can add and change entries; deleting is for finance and administrators.
  const canDelete = useAuthStore((s) => s.hasPermission('invoice:manage-parties'))
  const [editing, setEditing] = useState<SavedParty | null>(null)
  const [dialogOpen, setDialogOpen] = useState(false)
  const [form, setForm] = useState<SavedPartyInput>(emptyParty)
  const [deleting, setDeleting] = useState<SavedParty | null>(null)
  const [clientKeyword, setClientKeyword] = useState('')
  const debouncedClientKeyword = useDebouncedValue(clientKeyword)

  const { data, isFetching } = useQuery({ queryKey: ['invoices', 'parties'], queryFn: invoiceApi.listParties })
  const parties = data?.success ? data.data : []

  // The clients the entry can be grouped under, searched on the server as the dialog is typed in.
  const { data: clientsData, isFetching: clientsFetching } = useQuery({
    queryKey: ['clients', 'party-dialog', debouncedClientKeyword],
    queryFn: () => clientApi.list({ name: debouncedClientKeyword || undefined, page: 1, page_size: 20 }),
    enabled: dialogOpen,
  })
  const clientOptions = useMemo(() => {
    const options = (clientsData?.success ? clientsData.data.items : []).map((c) => ({ id: c.id, name: c.name }))
    // The entry's own client stays pickable even when the search does not return it.
    if (form.client_id && !options.some((o) => o.id === form.client_id)) {
      options.push({ id: form.client_id, name: editing?.client_name ?? '' })
    }
    return options
  }, [clientsData, form.client_id, editing])

  const refresh = () => queryClient.invalidateQueries({ queryKey: ['invoices', 'parties'] })

  const saveMutation = useMutation({
    mutationFn: (input: SavedPartyInput) => (editing ? invoiceApi.updateParty(editing.id, input) : invoiceApi.createParty(input)),
    onSuccess: () => {
      toast.success(t('invoice.toast.partySaved'))
      refresh()
      setDialogOpen(false)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('invoice.toast.partySaveFailed'))),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => invoiceApi.deleteParty(id),
    onSuccess: () => {
      toast.success(t('invoice.toast.partyDeleted'))
      refresh()
      setDeleting(null)
    },
    onError: (e: unknown) => {
      toast.error(apiErrorMessage(e, t('invoice.toast.partyDeleteFailed')))
      setDeleting(null)
    },
  })

  const openCreate = () => {
    setEditing(null)
    setForm(emptyParty)
    setClientKeyword('')
    setDialogOpen(true)
  }
  const openEdit = (p: SavedParty) => {
    setEditing(p)
    setForm({ name: p.name, address: p.address, note: p.note, client_id: p.client_id })
    setClientKeyword('')
    setDialogOpen(true)
  }

  const columns: ColumnDef<SavedParty>[] = useMemo(() => [
    // The client the entity is invoiced for (a client can have several entities); filled in by the projects.
    { field: 'client_name', headerName: t('invoice.column.client'), width: 160 },
    { field: 'name', headerName: t('invoice.column.partyName'), flex: 1, minWidth: 200 },
    { field: 'address', headerName: t('invoice.column.partyAddress'), flex: 1.4, minWidth: 260, valueGetter: (_, row) => row.address.replace(/\n/g, ' · ') },
    { field: 'note', headerName: t('invoice.column.partyNote'), width: 160 },
    {
      field: 'used_by_project_names', headerName: t('invoice.column.project'), width: 200,
      valueGetter: (_, row) => row.used_by_project_names.join('、'),
    },
    { field: 'use_count', headerName: t('invoice.column.useCount'), width: 110, type: 'number' },
    {
      field: 'last_used_at', headerName: t('invoice.column.lastUsed'), width: 160,
      valueGetter: (_, row) => (row.last_used_at ? formatDateTime(row.last_used_at) : ''),
    },
    {
      field: 'actions', headerName: t('invoice.column.actions'), width: 80, sortable: false,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <IconButton size="small" title={t('invoice.action.editParty')} aria-label={t('invoice.action.editParty')} onClick={() => openEdit(params.row)}>
            <EditIcon fontSize="small" />
          </IconButton>
          {/* A project or an issued invoice that points at this entity still needs it: deleting is refused by the backend. */}
          {canDelete && (
            <IconButton size="small" color="error" disabled={params.row.in_use}
              title={params.row.in_use ? t('invoice.message.partyInUse') : t('invoice.action.deleteParty')}
              aria-label={t('invoice.action.deleteParty')} onClick={() => setDeleting(params.row)}>
              <DeleteIcon fontSize="small" />
            </IconButton>
          )}
        </Box>
      ),
    },
  ], [t, canDelete])

  return (
    <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column' }}>
      <Box sx={{ display: 'flex', justifyContent: 'flex-end', mb: 2, flexShrink: 0 }}>
        <Button variant="contained" startIcon={<AddIcon />} onClick={openCreate}>{t('invoice.action.newParty')}</Button>
      </Box>
      <Box sx={{ flex: 1, minHeight: 320 }}>
        <DataTable rows={parties} columns={columns} loading={isFetching} hideFooter localeText={{ noRowsLabel: t('invoice.message.noParties') }} />
      </Box>

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{editing ? t('invoice.dialog.partyEdit') : t('invoice.dialog.partyCreate')}</DialogTitle>
        <DialogContent>
          <Grid container spacing={2} sx={{ pt: 1 }}>
            <Grid size={{ xs: 12 }}>
              <TextField label={t('invoice.field.name')} required fullWidth value={form.name} slotProps={{ htmlInput: { maxLength: 255 } }}
                onChange={(e) => setForm({ ...form, name: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12 }}>
              <TextField label={t('invoice.field.address')} fullWidth multiline minRows={3} value={form.address} placeholder={t('invoice.placeholder.billAddress')}
                onChange={(e) => setForm({ ...form, address: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12 }}>
              <Autocomplete
                options={clientOptions}
                value={clientOptions.find((o) => o.id === form.client_id) ?? null}
                getOptionLabel={(o) => o.name}
                isOptionEqualToValue={(a, b) => a.id === b.id}
                filterOptions={(x) => x}
                loading={clientsFetching}
                noOptionsText={t('invoice.message.noClient')}
                onInputChange={(_, v, reason) => { if (reason === 'input') setClientKeyword(v) }}
                onChange={(_, v) => setForm({ ...form, client_id: v?.id ?? null })}
                renderInput={(params) => (
                  <TextField {...params} label={t('invoice.field.client')} helperText={t('invoice.message.clientHint')} />
                )}
              />
            </Grid>
            <Grid size={{ xs: 12 }}>
              <TextField label={t('invoice.field.partyNote')} fullWidth value={form.note} placeholder={t('invoice.placeholder.partyNote')}
                slotProps={{ htmlInput: { maxLength: 255 } }} onChange={(e) => setForm({ ...form, note: e.target.value })} />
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
        title={t('invoice.dialog.partyDeleteTitle')}
        message={t('invoice.dialog.partyDeleteMessage', { name: deleting?.name })}
        confirmColor="error"
        loading={deleteMutation.isPending}
        onConfirm={() => deleting && deleteMutation.mutate(deleting.id)}
        onCancel={() => setDeleting(null)}
      />
    </Box>
  )
}
