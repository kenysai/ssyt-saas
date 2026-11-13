import { useState } from 'react'
import { Button, Divider, Input, Modal, Switch, Tag } from 'antd'
import {
  PlusOutlined as AddIcon,
  EditOutlined as EditIcon,
  DeleteOutlined as DeleteIcon,
  StarOutlined as StarIcon,
  StopOutlined as BlockIcon,
  CheckCircleOutlined as EnableIcon,
} from '@ant-design/icons'
import type { ColumnDef } from '@/components/table/types'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, DataTable, useToast } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { apiErrorBody, apiErrorMessage } from '@/utils/apiError'
import { Box, Field, Text } from '@/ui'
import { companyApi, type Company, type CreateCompanyRequest } from '../api'

const EMPTY_FORM = {
  name: '', prefix: '', width: '5', next: '1', wecom: false, own: false,
  // the company as the issuer of offers: empty = left out of the letter
  displayName: '', hrPhone: '', payrollBank: '', internshipClause: '', validDays: '', documents: '',
}
const MIN_VALID_DAYS = 1
const MAX_VALID_DAYS = 90

// One field to a row; the employee-number width and the next number stand side by side.
const FORM_FIELDS = { display: 'flex', flexDirection: 'column', gap: 2, pt: 1 }
const FORM_ROW = { display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 2 }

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
          name: c.name, prefix: c.employee_no_prefix, width: String(c.employee_no_width), next: String(c.employee_no_next), wecom: c.is_wecom_synced, own: c.is_own,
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
      is_own: form.own,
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
      renderCell: (p) => (
        <Tag color={p.row.is_wecom_synced ? 'success' : 'default'}>{p.row.is_wecom_synced ? t('company.status.yes') : t('company.status.no')}</Tag>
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
          <Button key="ok" type="primary" onClick={handleSave} disabled={saveMutation.isPending}>{t('common.action.save')}</Button>,
        ]}
      >
        <Box sx={FORM_FIELDS}>
          <Field label={t('company.field.name')} required>
            <Input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
          </Field>
          <Field label={t('company.field.prefix')}>
            <Input value={form.prefix} onChange={(e) => setForm({ ...form, prefix: e.target.value })} />
          </Field>
          <Box sx={FORM_ROW}>
            <Field label={t('company.field.width')}>
              <Input type="number" min={1} max={12} value={form.width} onChange={(e) => setForm({ ...form, width: e.target.value })} />
            </Field>
            <Field label={t('company.field.next')}>
              <Input type="number" min={0} value={form.next} onChange={(e) => setForm({ ...form, next: e.target.value })} />
            </Field>
          </Box>
          <Text variant="body2" color="text.secondary">{t('company.message.previewNext', { no: preview })}</Text>
          <Box>
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
              <Switch aria-label={t('company.field.wecom')} checked={form.wecom} onChange={(checked) => setForm({ ...form, wecom: checked })} />
              <Text variant="body2">{t('company.field.wecom')}</Text>
            </Box>
            <Text variant="caption" color="text.secondary" component="div">{t('company.field.wecomHint')}</Text>
          </Box>
          <Box>
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
              <Switch aria-label={t('company.field.own')} checked={form.own} onChange={(checked) => setForm({ ...form, own: checked })} />
              <Text variant="body2">{t('company.field.own')}</Text>
            </Box>
            <Text variant="caption" color="text.secondary" component="div">{t('company.field.ownHint')}</Text>
          </Box>
          <Divider style={{ margin: 0 }} />
          <Box>
            <Text variant="subtitle2">{t('company.dialog.offerGroup')}</Text>
            <Text variant="caption" color="text.secondary" component="div">{t('company.message.offerGroupHint')}</Text>
          </Box>
          <Field label={t('company.field.displayName')} helperText={t('company.field.displayNameHint')}>
            <Input
              placeholder={form.name}
              maxLength={128}
              value={form.displayName}
              onChange={(e) => setForm({ ...form, displayName: e.target.value })}
            />
          </Field>
          <Field label={t('company.field.hrPhone')} helperText={t('company.field.hrPhoneHint')}>
            <Input
              maxLength={32}
              value={form.hrPhone}
              onChange={(e) => setForm({ ...form, hrPhone: e.target.value })}
            />
          </Field>
          <Field label={t('company.field.offerPayrollBank')} helperText={t('company.field.offerPayrollBankHint')}>
            <Input
              maxLength={64}
              value={form.payrollBank}
              onChange={(e) => setForm({ ...form, payrollBank: e.target.value })}
            />
          </Field>
          <Field label={t('company.field.offerInternshipClause')} helperText={t('company.field.offerInternshipClauseHint')}>
            <Input.TextArea
              autoSize={{ minRows: 2 }}
              maxLength={500}
              value={form.internshipClause}
              onChange={(e) => setForm({ ...form, internshipClause: e.target.value })}
            />
          </Field>
          <Field label={t('company.field.offerValidDays')} helperText={t('company.field.offerValidDaysHint')}>
            <Input
              type="number"
              min={MIN_VALID_DAYS}
              max={MAX_VALID_DAYS}
              value={form.validDays}
              onChange={(e) => setForm({ ...form, validDays: e.target.value })}
            />
          </Field>
          <Field label={t('company.field.offerDocuments')} helperText={t('company.field.offerDocumentsHint')}>
            <Input.TextArea
              autoSize={{ minRows: 3 }}
              maxLength={2000}
              value={form.documents}
              onChange={(e) => setForm({ ...form, documents: e.target.value })}
            />
          </Field>
        </Box>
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
