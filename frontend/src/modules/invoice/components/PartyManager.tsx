import { useCallback, useMemo, useState } from 'react'
import { AutoComplete, Button, Form, Input, Modal, Spin } from 'antd'
import { AddIcon, DeleteIcon, EditIcon } from '@/ui/icons'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ColumnDef } from '@/components/table/types'
import { ConfirmDialog, DataTable, useToast } from '@/components'
import { Box } from '@/ui'
import { useAuthStore } from '@/store/authStore'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { clientApi } from '@/modules/project/api'
import { formatDateTime } from '@/utils/date'
import { apiErrorMessage } from '@/utils/apiError'
import { invoiceApi, type SavedParty, type SavedPartyInput } from '../api'
import { listJoin } from '@/utils/list'

interface PartyFormValues {
  name: string
  address: string
  note: string
  // What the client box shows; the client it names is worked out when the entry is saved.
  client_text: string
}

const emptyPartyForm: PartyFormValues = { name: '', address: '', note: '', client_text: '' }

// The dialog's fields are one column, two apart (MUI's `Grid container spacing={2}` with full-width items).
const FIELDS = { display: 'grid', gridTemplateColumns: '1fr', gap: 2, pt: 1 }
// The rows are spaced by the grid itself, so an item brings no margin of its own.
const NO_ITEM_MARGIN = { marginBottom: 0 }

export function PartyManager() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  // Whoever can issue invoices can add and change entries; deleting is for finance and administrators.
  const canDelete = useAuthStore((s) => s.hasPermission('invoice:manage-parties'))
  const [editing, setEditing] = useState<SavedParty | null>(null)
  const [dialogOpen, setDialogOpen] = useState(false)
  // The dialog's fields live in the form: it holds the values and hands over only a filled one.
  const [form] = Form.useForm<PartyFormValues>()
  // The name the save button waits for: the form's own value, told one task late, so the empty start answers first.
  const nameValue = Form.useWatch('name', form) ?? ''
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
    if (editing?.client_id && !options.some((o) => o.id === editing.client_id)) {
      options.push({ id: editing.client_id, name: editing.client_name ?? '' })
    }
    return options
  }, [clientsData, editing])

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
    form.setFieldsValue(emptyPartyForm)
    setClientKeyword('')
    setDialogOpen(true)
  }
  const openEdit = useCallback((p: SavedParty) => {
    setEditing(p)
    form.setFieldsValue({ name: p.name, address: p.address, note: p.note, client_text: p.client_name ?? '' })
    setClientKeyword('')
    setDialogOpen(true)
  }, [form])

  // The box is free text: what is typed is the search, what is picked here is the client the entry is invoiced for.
  const handleSave = ({ name, address, note, client_text }: PartyFormValues) => {
    const picked = clientOptions.find((o) => o.name === client_text)
    saveMutation.mutate({ name, address, note, client_id: picked?.id ?? null })
  }

  const columns: ColumnDef<SavedParty>[] = useMemo(() => [
    // The client the entity is invoiced for (a client can have several entities); filled in by the projects.
    // The full legal name on purpose: a 抬头 is what the invoice is issued to, so it is the name that goes on the
    // document, not the short name the rest of the app shows (`clientLabel`). See frontend.md › 客户名的显示.
    { field: 'client_name', headerName: t('invoice.column.client'), width: 160 },
    { field: 'name', headerName: t('invoice.column.partyName'), flex: 1, minWidth: 200 },
    { field: 'address', headerName: t('invoice.column.partyAddress'), flex: 1.4, minWidth: 260, valueGetter: (_, row) => row.address.replace(/\n/g, ' · ') },
    { field: 'note', headerName: t('invoice.column.partyNote'), width: 160 },
    {
      field: 'used_by_project_names', headerName: t('invoice.column.project'), width: 200,
      valueGetter: (_, row) => listJoin(row.used_by_project_names),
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
          <Button type="text" size="small" title={t('invoice.action.editParty')} aria-label={t('invoice.action.editParty')} icon={<EditIcon aria-hidden />} onClick={() => openEdit(params.row)} />
          {/* A project or an issued invoice that points at this entity still needs it: deleting is refused by the backend. */}
          {canDelete && (
            <Button type="text" size="small" danger disabled={params.row.in_use}
              title={params.row.in_use ? t('invoice.message.partyInUse') : t('invoice.action.deleteParty')}
              aria-label={t('invoice.action.deleteParty')} icon={<DeleteIcon aria-hidden />} onClick={() => setDeleting(params.row)} />
          )}
        </Box>
      ),
    },
  ], [t, canDelete, openEdit])

  return (
    <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column' }}>
      <Box sx={{ display: 'flex', justifyContent: 'flex-end', mb: 2, flexShrink: 0 }}>
        <Button type="primary" icon={<AddIcon aria-hidden />} onClick={openCreate}>{t('invoice.action.newParty')}</Button>
      </Box>
      <Box sx={{ flex: 1, minHeight: 320 }}>
        <DataTable rows={parties} columns={columns} loading={isFetching} hideFooter localeText={{ noRowsLabel: t('invoice.message.noParties') }} />
      </Box>

      <Modal
        open={dialogOpen}
        title={editing ? t('invoice.dialog.partyEdit') : t('invoice.dialog.partyCreate')}
        width={480}
        onCancel={() => setDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" disabled={!nameValue.trim() || saveMutation.isPending} onClick={() => form.submit()}>
            {t('common.action.save')}
          </Button>,
        ]}
      >
        <Form form={form} layout="vertical" onFinish={handleSave} initialValues={emptyPartyForm}>
          <Box sx={FIELDS}>
            <Form.Item name="name" label={t('invoice.field.name')} required style={NO_ITEM_MARGIN}>
              <Input maxLength={255} />
            </Form.Item>
            <Form.Item name="address" label={t('invoice.field.address')} style={NO_ITEM_MARGIN}>
              <Input.TextArea autoSize={{ minRows: 3 }} placeholder={t('invoice.placeholder.billAddress')} />
            </Form.Item>
            <Form.Item
              name="client_text"
              label={t('invoice.field.client')}
              extra={t('invoice.message.clientHint')}
              style={NO_ITEM_MARGIN}
            >
              <AutoComplete
                options={clientOptions.map((o) => ({ value: o.name, label: o.name }))}
                // The list comes from the server as the name is typed, so nothing is filtered here.
                showSearch={{ filterOption: false, onSearch: (text) => setClientKeyword(text) }}
                notFoundContent={clientsFetching ? <Spin size="small" /> : t('invoice.message.noClient')}
                allowClear
              />
            </Form.Item>
            <Form.Item name="note" label={t('invoice.field.partyNote')} style={NO_ITEM_MARGIN}>
              <Input maxLength={255} placeholder={t('invoice.placeholder.partyNote')} />
            </Form.Item>
          </Box>
        </Form>
      </Modal>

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
