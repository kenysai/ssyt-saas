import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button, Checkbox, Form, Input, Modal, Tag, Tooltip } from 'antd'
import { DeleteOutlined, EditOutlined, PlusOutlined } from '@ant-design/icons'
import type { ColumnDef } from '@/components/table/types'
import { ConfirmDialog, DataTable, useToast } from '@/components'
import { Box, Text, type Sx } from '@/ui'
import { apiErrorMessage } from '@/utils/apiError'
import { invoiceApi, type InvoiceSeller, type InvoiceSellerInput } from '../api'

const emptySeller: InvoiceSellerInput = {
  name: '', address: '', phone: '', fax: '', vat_number: '', bank_name: '', bank_address: '', bank_account: '',
  account_name: '', swift_code: '', invoice_suffix: 'SH', is_default: false,
}

// The form's two columns: one field on a narrow screen, two from `sm` up, and a `wide` field across both.
const FORM: Sx = { display: 'grid', gridTemplateColumns: { xs: 'minmax(0, 1fr)', sm: 'repeat(2, minmax(0, 1fr))' }, gap: 2, pt: 1 }
const WIDE: Sx = { gridColumn: { sm: '1 / -1' } }
// The rows are spaced by the grid itself, so an item brings no margin of its own.
const NO_ITEM_MARGIN = { marginBottom: 0 }

export function SellerManager() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [editing, setEditing] = useState<InvoiceSeller | null>(null)
  const [dialogOpen, setDialogOpen] = useState(false)
  // The dialog's fields live in the form: it holds the values and hands over only a filled one.
  const [form] = Form.useForm<InvoiceSellerInput>()
  // The name the save button waits for: the form's own value, told one task late, so the empty start answers first.
  const nameValue = Form.useWatch('name', form) ?? ''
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
    form.setFieldsValue(emptySeller)
    setDialogOpen(true)
  }
  const openEdit = useCallback((s: InvoiceSeller) => {
    setEditing(s)
    form.setFieldsValue({ ...s })
    setDialogOpen(true)
  }, [form])
  const field = (key: keyof InvoiceSellerInput, label: string, extra: { multiline?: boolean; required?: boolean; max?: number; sm?: number } = {}) => (
    <Box sx={extra.sm === 12 ? WIDE : undefined}>
      <Form.Item name={key} label={label} required={extra.required} style={NO_ITEM_MARGIN}>
        {extra.multiline ? (
          <Input.TextArea autoSize={{ minRows: 2 }} maxLength={extra.max} />
        ) : (
          <Input maxLength={extra.max} />
        )}
      </Form.Item>
    </Box>
  )

  const columns: ColumnDef<InvoiceSeller>[] = useMemo(() => [
    { field: 'name', headerName: t('invoice.column.sellerName'), flex: 1, minWidth: 240 },
    { field: 'invoice_suffix', headerName: t('invoice.column.suffix'), width: 90 },
    { field: 'bank_account', headerName: t('invoice.column.bankAccount'), width: 180 },
    {
      field: 'is_default', headerName: t('invoice.column.default'), width: 84,
      renderCell: (params) => (params.row.is_default
        ? <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}><Tag color="processing">{t('invoice.column.default')}</Tag></Box>
        : null),
    },
    {
      field: 'actions', headerName: t('invoice.column.actions'), width: 80, sortable: false,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Button type="text" size="small" title={t('invoice.action.editSeller')} aria-label={t('invoice.action.editSeller')} onClick={() => openEdit(params.row)} icon={<EditOutlined aria-hidden />} />
          <Tooltip title={params.row.is_default ? t('invoice.message.defaultSellerHint') : t('invoice.action.deleteSeller')}>
            <span>
              <Button type="text" size="small" danger disabled={params.row.is_default} aria-label={t('invoice.action.deleteSeller')} onClick={() => setDeleting(params.row)} icon={<DeleteOutlined aria-hidden />} />
            </span>
          </Tooltip>
        </Box>
      ),
    },
  ], [t, openEdit])

  return (
    <Box>
      <Box sx={{ display: 'flex', justifyContent: 'flex-end', mb: 2 }}>
        <Button type="primary" icon={<PlusOutlined aria-hidden />} onClick={openCreate}>{t('invoice.action.newSeller')}</Button>
      </Box>
      <Box sx={{ height: 420 }}>
        <DataTable rows={sellers} columns={columns} loading={isFetching} hideFooter />
      </Box>

      <Modal
        open={dialogOpen}
        title={editing ? t('invoice.dialog.sellerEdit') : t('invoice.dialog.sellerCreate')}
        width={640}
        onCancel={() => setDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" disabled={!nameValue.trim() || saveMutation.isPending} onClick={() => form.submit()}>
            {t('common.action.save')}
          </Button>,
        ]}
      >
        <Form form={form} layout="vertical" onFinish={(values) => saveMutation.mutate(values)} initialValues={emptySeller}>
          <Box sx={FORM}>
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
            <Box sx={WIDE}>
              <Form.Item name="is_default" valuePropName="checked" style={NO_ITEM_MARGIN}>
                <Checkbox disabled={!!editing?.is_default}>
                  <Text variant="body2">{t('invoice.field.isDefault')}</Text>
                </Checkbox>
              </Form.Item>
            </Box>
          </Box>
        </Form>
      </Modal>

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
