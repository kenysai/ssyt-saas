import { useState } from 'react'
import { Button, Divider, Input, Modal, Select, Switch, Tag } from 'antd'
import { DeleteOutlined as DeleteIcon, EditOutlined as EditIcon, PlusOutlined as AddIcon } from '@ant-design/icons'
import type { ColumnDef } from '@/components/table/types'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, DataTable, useToast, DEFAULT_PAGE_SIZE, ClientName, clientLabel } from '@/components'
import { FilterInput, FilterSelect } from '@/components/antd/FilterControls'
import { Box, Field, Text } from '@/ui'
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
        <Tag variant="outlined" color={p.row.type === 'own' ? 'blue' : 'default'}>{t(`workplace.label.${p.row.type}`)}</Tag>
      ),
    },
    { field: 'company_name', headerName: t('workplace.column.owner'), width: 220, minWidth: 180, valueGetter: (_, row) => (row.type === 'onsite' ? clientLabel(row.client_short_name, row.client_name) : row.company_name), renderCell: (p) => (p.row.type === 'onsite' ? <ClientName shortName={p.row.client_short_name} name={p.row.client_name} /> : p.row.company_name) },
    { field: 'address', headerName: t('workplace.column.address'), flex: 1.2, minWidth: 160, valueGetter: (_, row) => row.address || '-' },
    {
      field: 'is_active',
      headerName: t('workplace.column.status'),
      width: 90,
      renderCell: (p) => (
        <Tag color={p.row.is_active ? 'success' : 'default'}>{p.row.is_active ? t('workplace.status.active') : t('workplace.status.inactive')}</Tag>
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
          <Button type="text" size="small" aria-label={t('workplace.action.edit')} icon={<EditIcon aria-hidden />} onClick={() => openDialog(p.row)} />
          <Button type="text" size="small" danger aria-label={t('workplace.action.delete')} icon={<DeleteIcon aria-hidden />} onClick={() => setDeleteConfirm(p.row)} />
        </>
      ),
    })
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, height: '100%' }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2, gap: 2, flexWrap: 'wrap', flexShrink: 0 }}>
        <Text variant="h6">{t('workplace.title')}</Text>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 2 }}>
          {/* The filter row keeps one control height, so the name of a filter is on the control itself. */}
          <FilterSelect
            label={t('workplace.filter.company')}
            value={companyFilter}
            onChange={(value: string) => setCompanyFilter(value)}
            options={[
              { value: '', label: t('common.option.all') },
              ...companies.map((c) => ({ value: String(c.id), label: c.name })),
            ]}
            style={{ minWidth: 150 }}
          />
          <FilterSelect
            label={t('workplace.filter.type')}
            value={typeFilter}
            onChange={(value: WorkplaceType | '') => setTypeFilter(value)}
            options={[
              { value: '', label: t('common.option.all') },
              ...WORKPLACE_TYPES.map((type) => ({ value: type, label: t(`workplace.label.${type}`) })),
            ]}
            style={{ minWidth: 110 }}
          />
          <FilterInput
            label={t('workplace.filter.search')}
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            style={{ width: 200 }}
          />
          {canEdit && (
            <Button type="primary" icon={<AddIcon aria-hidden />} onClick={() => openDialog(null)}>{t('workplace.action.add')}</Button>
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

      <Modal
        open={dialogOpen}
        title={editing ? t('workplace.dialog.edit') : t('workplace.dialog.create')}
        width={360}
        onCancel={() => setDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" onClick={handleSave} disabled={saveMutation.isPending}>{t('common.action.save')}</Button>,
        ]}
      >
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pt: 1 }}>
          <Field label={t('workplace.field.type')} required>
            <Select
              value={form.type}
              onChange={(value: WorkplaceType) => setForm({ ...form, type: value })}
              options={WORKPLACE_TYPES.map((type) => ({ value: type, label: t(`workplace.label.${type}`) }))}
            />
          </Field>
          {onsite ? (
            <Field label={t('workplace.field.client')} required>
              <Select
                value={form.client_id}
                onChange={(value: string) => setForm({ ...form, client_id: value })}
                options={clients.map((c) => ({ value: String(c.id), label: c.name }))}
              />
            </Field>
          ) : (
            <Field label={t('workplace.field.company')} required>
              <Select
                value={form.company_id}
                onChange={(value: string) => setForm({ ...form, company_id: value })}
                options={companies.map((c) => ({ value: String(c.id), label: c.name }))}
              />
            </Field>
          )}
          <Field label={t('workplace.field.name')} required>
            <Input maxLength={100} value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
          </Field>
          <Field label={t('workplace.field.address')}>
            <Input maxLength={255} value={form.address} onChange={(e) => setForm({ ...form, address: e.target.value })} />
          </Field>
          <Divider style={{ margin: 0 }} />
          <Box>
            <Text variant="subtitle2">{t('workplace.dialog.offerGroup')}</Text>
            <Text variant="caption" color="text.secondary">{t('workplace.message.offerGroupHint')}</Text>
          </Box>
          <Field label={t('workplace.field.offerSalaryStructure')}>
            <Input.TextArea
              autoSize={{ minRows: 2 }} maxLength={500}
              value={form.salaryStructure}
              onChange={(e) => setForm({ ...form, salaryStructure: e.target.value })}
            />
          </Field>
          <Field label={t('workplace.field.offerSocialInsuranceNote')}>
            <Input.TextArea
              autoSize={{ minRows: 3 }} maxLength={1000}
              value={form.socialInsuranceNote}
              onChange={(e) => setForm({ ...form, socialInsuranceNote: e.target.value })}
            />
          </Field>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            <Switch aria-label={t('workplace.field.active')} checked={form.is_active} onChange={(checked) => setForm({ ...form, is_active: checked })} />
            <Text variant="body2">{t('workplace.field.active')}</Text>
          </Box>
        </Box>
      </Modal>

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
