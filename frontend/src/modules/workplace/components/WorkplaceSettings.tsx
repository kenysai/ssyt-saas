import { useState } from 'react'
import { Button, Divider, Form, Input, Modal, Select, Switch, Tag } from 'antd'
import { AddIcon, DeleteIcon, EditIcon } from '@/ui/icons'
import type { ColumnDef } from '@/components/table/types'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, DataTable, CityField, useToast, DEFAULT_PAGE_SIZE, ClientName, clientLabel, cityLabel, CITY_NONE, CITY_OTHER, EMPTY_CITY, type CityValue } from '@/components'
import { FilterInput, FilterSelect } from '@/components/antd/FilterControls'
import { Box, Text } from '@/ui'
import { companyApi } from '@/modules/company/api'
import { clientApi } from '@/modules/project/api'
import { useAuthStore } from '@/store/authStore'
import { httpStatus } from '@/utils/httpStatus'
import { apiErrorMessage } from '@/utils/apiError'
import { workplaceApi, type SaveWorkplaceRequest, type Workplace, type WorkplaceType } from '../api'

const WORKPLACE_TYPES: WorkplaceType[] = ['own', 'isv', 'onsite']
const EMPTY_FORM = { company_id: '', client_id: '', name: '', type: 'own' as WorkplaceType, city: { ...EMPTY_CITY } as CityValue, address: '', salaryStructure: '', socialInsuranceNote: '', is_active: true }

// The city of a workplace is a place in the 省-市 dictionary or nothing: a workplace keeps no hand-typed city of its
// own (its 详细地址 is the free-form column), so the picker's 其他（手填）side has nowhere to be stored and only the
// code is sent. An edit says what the city is now, which is why one the reader took away is sent as '' - clearing a
// column with an empty text is what the workplace API does with `address` too - while leaving it out keeps what is
// there (a create with no city says nothing at all).
function districtField(city: CityValue, current: string | null | undefined): { district_code?: string | null } {
  if (city.code && city.code !== CITY_NONE && city.code !== CITY_OTHER) return { district_code: city.code }
  return current ? { district_code: '' } : {}
}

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
  // The dialog's values live in the form: it holds them, marks the empty ones, and hands over only a filled form.
  const [form] = Form.useForm<typeof EMPTY_FORM>()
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
    form.setFieldsValue(w
      ? {
          company_id: w.company_id == null ? '' : String(w.company_id),
          client_id: w.client_id == null ? '' : String(w.client_id),
          name: w.name, type: w.type, city: w.district_code ? { code: w.district_code, text: '' } : { ...EMPTY_CITY }, address: w.address,
          salaryStructure: w.offer_salary_structure ?? '', socialInsuranceNote: w.offer_social_insurance_note ?? '', is_active: w.is_active,
        }
      : { ...EMPTY_FORM, company_id: companyFilter })
    setDialogOpen(true)
  }

  // The type decides the owner: an on-site workplace belongs to a client, the others to a company.
  const onsite = Form.useWatch('type', form) === 'onsite'
  // What the city picker holds: the form's own value, and the handler the picker requires.
  const cityValue = Form.useWatch('city', form) ?? EMPTY_CITY

  const handleSave = ({
    company_id, client_id, name, type, city, address, salaryStructure, socialInsuranceNote, is_active,
  }: typeof EMPTY_FORM) => {
    saveMutation.mutate({
      company_id: type === 'onsite' ? undefined : Number(company_id),
      client_id: type === 'onsite' ? Number(client_id) : undefined,
      name: name.trim(),
      type,
      ...districtField(city, editing?.district_code),
      address: address.trim(),
      offer_salary_structure: salaryStructure.trim(),
      offer_social_insurance_note: socialInsuranceNote.trim(),
      is_active,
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
    { field: 'district_name', headerName: t('workplace.column.city'), width: 120, minWidth: 100, valueGetter: (_, row) => cityLabel(row.district_name, row.district_name_en) || '-' },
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
          <Button key="ok" type="primary" onClick={() => form.submit()} disabled={saveMutation.isPending}>{t('common.action.save')}</Button>,
        ]}
      >
        <Form form={form} layout="vertical" onFinish={handleSave} style={{ paddingTop: 8 }}>
          {/* The type is always one of the three, so the mark says what it is rather than guarding an empty box. */}
          <Form.Item name="type" label={t('workplace.field.type')} required>
            <Select options={WORKPLACE_TYPES.map((type) => ({ value: type, label: t(`workplace.label.${type}`) }))} />
          </Form.Item>
          {onsite ? (
            <Form.Item
              name="client_id"
              label={t('workplace.field.client')}
              rules={[{ required: true, message: t('workplace.toast.clientRequired') }]}
            >
              <Select options={clients.map((c) => ({ value: String(c.id), label: c.name }))} />
            </Form.Item>
          ) : (
            <Form.Item
              name="company_id"
              label={t('workplace.field.company')}
              rules={[{ required: true, message: t('workplace.toast.companyRequired') }]}
            >
              <Select options={companies.map((c) => ({ value: String(c.id), label: c.name }))} />
            </Form.Item>
          )}
          <Form.Item
            name="name"
            label={t('workplace.field.name')}
            rules={[{ required: true, whitespace: true, message: t('workplace.toast.nameRequired') }]}
          >
            <Input maxLength={100} />
          </Form.Item>
          {/* 省 → 市 from the dictionary, or nothing: the 详细地址 below takes whatever has no code. */}
          <Form.Item name="city" label={t('workplace.field.city')}>
            <CityField
              label={t('workplace.field.city')}
              value={cityValue}
              onChange={(city) => form.setFieldValue('city', city)}
              // A workplace keeps no typed city: its 详细地址 is where that goes, so the other box is not offered.
              allowOther={false}
            />
          </Form.Item>
          <Form.Item name="address" label={t('workplace.field.address')}>
            <Input maxLength={255} />
          </Form.Item>
          <Divider style={{ margin: 0 }} />
          <Box>
            <Text variant="subtitle2">{t('workplace.dialog.offerGroup')}</Text>
            <Text variant="caption" color="text.secondary">{t('workplace.message.offerGroupHint')}</Text>
          </Box>
          <Form.Item name="salaryStructure" label={t('workplace.field.offerSalaryStructure')}>
            <Input.TextArea autoSize={{ minRows: 2 }} maxLength={500} />
          </Form.Item>
          <Form.Item name="socialInsuranceNote" label={t('workplace.field.offerSocialInsuranceNote')}>
            <Input.TextArea autoSize={{ minRows: 3 }} maxLength={1000} />
          </Form.Item>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            <Form.Item name="is_active" valuePropName="checked" noStyle>
              <Switch aria-label={t('workplace.field.active')} />
            </Form.Item>
            <Text variant="body2">{t('workplace.field.active')}</Text>
          </Box>
        </Form>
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
