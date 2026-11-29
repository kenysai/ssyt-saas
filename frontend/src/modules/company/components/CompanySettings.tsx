import { useState } from 'react'
import { Button, Divider, Form, Input, Modal, Switch, Tag } from 'antd'
import { AddIcon, BlockIcon, DeleteIcon, EditIcon, EnableIcon, StarIcon } from '@/ui/icons'
import type { ColumnDef } from '@/components/table/types'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, DataTable, useToast } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { apiErrorBody, apiErrorMessage } from '@/utils/apiError'
import { Box, Text } from '@/ui'
import { companyApi, type Company, type CreateCompanyRequest } from '../api'

const EMPTY_FORM = {
  name: '', prefix: '', width: '5', next: '1', wecom: false, own: false,
  // the company as the issuer of offers: empty = left out of the letter
  displayName: '', hrPhone: '', payrollBank: '', internshipClause: '', validDays: '', documents: '',
}
const MIN_VALID_DAYS = 1
const MAX_VALID_DAYS = 90

// One field to a row; the employee-number width and the next number stand side by side.
const FORM_ROW = { display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 2 }

export function CompanySettings() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  const canEdit = useAuthStore((s) => s.hasPermission('config:edit'))
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editing, setEditing] = useState<Company | null>(null)
  // The dialog's values live in the form: it holds them, marks the name when it is empty, and refuses a number of
  // days outside the range before anything is sent.
  const [form] = Form.useForm<typeof EMPTY_FORM>()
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

  // The company list's own switch: one click marks the company WeCom mirrors (and unmarks the previous one).
  const wecomMutation = useMutation({
    mutationFn: ({ id, synced }: { id: number; synced: boolean }) => companyApi.setWeComSynced(id, synced),
    onSuccess: (_, { synced }) => {
      toast.success(t(synced ? 'company.toast.wecomOn' : 'company.toast.wecomOff'))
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
    form.setFieldsValue(c
      ? {
          name: c.name, prefix: c.employee_no_prefix, width: String(c.employee_no_width), next: String(c.employee_no_next), wecom: c.is_wecom_synced, own: c.is_own,
          // a display name that is just the legal name is shown as "not set": that is what an empty one means
          displayName: !c.display_name || c.display_name === c.name ? '' : c.display_name,
          hrPhone: c.hr_phone ?? '', payrollBank: c.offer_payroll_bank ?? '', internshipClause: c.offer_internship_clause ?? '',
          validDays: c.offer_valid_days == null ? '' : String(c.offer_valid_days), documents: c.offer_documents ?? '',
        }
      : EMPTY_FORM)
    setDialogOpen(true)
  }

  const handleSave = (values: typeof EMPTY_FORM) => {
    const days = values.validDays.trim()
    saveMutation.mutate({
      name: values.name.trim(),
      employee_no_prefix: values.prefix.trim(),
      employee_no_width: Number(values.width),
      employee_no_next: Number(values.next),
      is_wecom_synced: values.wecom,
      is_own: values.own,
      display_name: values.displayName.trim(),
      hr_phone: values.hrPhone.trim(),
      offer_payroll_bank: values.payrollBank.trim(),
      offer_internship_clause: values.internshipClause.trim(),
      offer_valid_days: days ? Number(days) : null,
      offer_documents: values.documents.trim(),
      ...(editing ? { version: editing.version } : {}),
    })
  }

  // The employee number the next hire would get, built from the fields as they stand right now.
  const widthField = Form.useWatch('width', form)
  const nextField = Form.useWatch('next', form)
  const nameField = Form.useWatch('name', form)
  const width = Math.max(0, Math.min(12, Math.floor(Number(widthField)) || 0))
  const preview = Form.useWatch('prefix', form) + String(Math.max(0, Math.floor(Number(nextField)) || 0)).padStart(width, '0')

  const columns: ColumnDef<Company>[] = [
    {
      field: 'name',
      headerName: t('company.column.name'),
      flex: 1,
      minWidth: 240,
      renderCell: (p) => (
        <Box sx={{ minWidth: 0, lineHeight: 1.4 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5, minWidth: 0 }}>
            <Text variant="body2" noWrap>{p.row.name}</Text>
            {p.row.is_own && <Tag color="gold" variant="outlined">{t('company.status.own')}</Tag>}
          </Box>
          {/* what the offer letter calls the company and the phone it ends with: the company as an issuer of offers */}
          <Text variant="caption" color="text.secondary" component="div" noWrap>
            {[
              p.row.display_name && p.row.display_name !== p.row.name ? p.row.display_name : '',
              p.row.hr_phone || t('company.label.noPhone'),
            ].filter(Boolean).join(' · ')}
          </Text>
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
      // A switch rather than a yes/no tag: marking the company WeCom mirrors is a one-click decision, and only one
      // company can carry it (the server clears the previous one).
      renderCell: (p) => (
        <Switch
          size="small"
          checked={p.row.is_wecom_synced}
          disabled={!canEdit || wecomMutation.isPending}
          aria-label={t('company.column.wecom')}
          onChange={(checked) => wecomMutation.mutate({ id: p.row.id, synced: checked })}
        />
      ),
    },
    { field: 'employee_count', headerName: t('company.column.count'), width: 90 },
    {
      field: 'is_active',
      headerName: t('company.column.offerStatus'),
      width: 150,
      renderCell: (p) => (
        <Box sx={{ display: 'flex', gap: 0.5 }}>
          <Tag color={p.row.is_active ? 'success' : 'default'}>{p.row.is_active ? t('company.status.active') : t('company.status.inactive')}</Tag>
          {p.row.is_default && <Tag color="blue" variant="outlined">{t('company.status.default')}</Tag>}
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
          <Button
            type="text"
            size="small"
            aria-label={t('company.action.setDefault')}
            disabled={p.row.is_default || !p.row.is_active || stateMutation.isPending}
            icon={<StarIcon aria-hidden />}
            onClick={() => stateMutation.mutate({ id: p.row.id, action: 'default' })}
          />
          {p.row.is_active ? (
            <Button
              type="text"
              size="small"
              aria-label={t('company.action.disable')}
              disabled={p.row.is_default || stateMutation.isPending}
              icon={<BlockIcon aria-hidden />}
              onClick={() => stateMutation.mutate({ id: p.row.id, action: 'disable' })}
            />
          ) : (
            <Button
              type="text"
              size="small"
              aria-label={t('company.action.enable')}
              disabled={stateMutation.isPending}
              icon={<EnableIcon aria-hidden />}
              onClick={() => stateMutation.mutate({ id: p.row.id, action: 'enable' })}
            />
          )}
          <Button
            type="text"
            size="small"
            aria-label={t('company.action.edit')}
            icon={<EditIcon aria-hidden />}
            onClick={() => openDialog(p.row)}
          />
          <Button
            type="text"
            size="small"
            danger
            aria-label={t('company.action.delete')}
            icon={<DeleteIcon aria-hidden />}
            onClick={() => setDeleteConfirm(p.row)}
          />
        </>
      ),
    })
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, height: '100%' }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2, flexShrink: 0 }}>
        <Text variant="h6">{t('company.title')}</Text>
        {canEdit && (
          <Button type="primary" icon={<AddIcon aria-hidden />} onClick={() => openDialog(null)}>{t('company.action.add')}</Button>
        )}
      </Box>
      <Box sx={{ flex: 1, minHeight: 320, display: 'flex', flexDirection: 'column' }}>
        <DataTable rows={companies} columns={columns} hideFooter rowHeight={56} localeText={{ noRowsLabel: t('company.message.empty') }} />
      </Box>

      <Modal
        open={dialogOpen}
        title={editing ? t('company.dialog.edit') : t('company.dialog.create')}
        width={480}
        onCancel={() => setDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" onClick={() => form.submit()} disabled={saveMutation.isPending}>{t('common.action.save')}</Button>,
        ]}
      >
        <Form form={form} layout="vertical" onFinish={handleSave} style={{ paddingTop: 8 }}>
          <Form.Item
            name="name"
            label={t('company.field.name')}
            // A name of spaces is no name: the check at submit refused it, and so does the rule.
            rules={[{ required: true, whitespace: true, message: t('company.toast.nameRequired') }]}
          >
            <Input />
          </Form.Item>
          <Form.Item name="prefix" label={t('company.field.prefix')}>
            <Input />
          </Form.Item>
          <Box sx={FORM_ROW}>
            <Form.Item name="width" label={t('company.field.width')}>
              <Input type="number" min={1} max={12} />
            </Form.Item>
            <Form.Item name="next" label={t('company.field.next')}>
              <Input type="number" min={0} />
            </Form.Item>
          </Box>
          <Text variant="body2" color="text.secondary">{t('company.message.previewNext', { no: preview })}</Text>
          <Box>
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
              <Form.Item name="wecom" valuePropName="checked" noStyle>
                <Switch aria-label={t('company.field.wecom')} />
              </Form.Item>
              <Text variant="body2">{t('company.field.wecom')}</Text>
            </Box>
            <Text variant="caption" color="text.secondary" component="div">{t('company.field.wecomHint')}</Text>
          </Box>
          <Box>
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
              <Form.Item name="own" valuePropName="checked" noStyle>
                <Switch aria-label={t('company.field.own')} />
              </Form.Item>
              <Text variant="body2">{t('company.field.own')}</Text>
            </Box>
            <Text variant="caption" color="text.secondary" component="div">{t('company.field.ownHint')}</Text>
          </Box>
          <Divider style={{ margin: 0 }} />
          <Box>
            <Text variant="subtitle2">{t('company.dialog.offerGroup')}</Text>
            <Text variant="caption" color="text.secondary" component="div">{t('company.message.offerGroupHint')}</Text>
          </Box>
          <Form.Item name="displayName" label={t('company.field.displayName')} extra={t('company.field.displayNameHint')}>
            <Input placeholder={nameField} maxLength={128} />
          </Form.Item>
          <Form.Item name="hrPhone" label={t('company.field.hrPhone')} extra={t('company.field.hrPhoneHint')}>
            <Input maxLength={32} />
          </Form.Item>
          <Form.Item name="payrollBank" label={t('company.field.offerPayrollBank')} extra={t('company.field.offerPayrollBankHint')}>
            <Input maxLength={64} />
          </Form.Item>
          <Form.Item name="internshipClause" label={t('company.field.offerInternshipClause')} extra={t('company.field.offerInternshipClauseHint')}>
            <Input.TextArea autoSize={{ minRows: 2 }} maxLength={500} />
          </Form.Item>
          <Form.Item
            name="validDays"
            label={t('company.field.offerValidDays')}
            extra={t('company.field.offerValidDaysHint')}
            // Empty means "no limit"; anything typed in has to be a whole number of days within the range.
            rules={[{
              validator: (_, value: string) => {
                const days = String(value ?? '').trim()
                if (!days) return Promise.resolve()
                const inRange = Number.isInteger(Number(days)) && Number(days) >= MIN_VALID_DAYS && Number(days) <= MAX_VALID_DAYS
                return inRange ? Promise.resolve() : Promise.reject(new Error(t('errors.COMPANY_OFFER_VALID_DAYS_INVALID')))
              },
            }]}
          >
            <Input type="number" min={MIN_VALID_DAYS} max={MAX_VALID_DAYS} />
          </Form.Item>
          <Form.Item name="documents" label={t('company.field.offerDocuments')} extra={t('company.field.offerDocumentsHint')}>
            <Input.TextArea autoSize={{ minRows: 3 }} maxLength={2000} />
          </Form.Item>
        </Form>
      </Modal>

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
