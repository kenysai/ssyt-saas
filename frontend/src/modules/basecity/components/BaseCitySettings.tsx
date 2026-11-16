import { useState } from 'react'
import { Button, Form, Input, Modal, Switch, Tag } from 'antd'
import { ArrowDownOutlined, ArrowUpOutlined, DeleteOutlined, EditOutlined, PlusOutlined } from '@ant-design/icons'
import type { ColumnDef } from '@/components/table/types'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { CityField, ConfirmDialog, DataTable, EMPTY_CITY, InfoHint, useToast, DEFAULT_PAGE_SIZE, type CityValue } from '@/components'
import { Box, Text } from '@/ui'
import { useAuthStore } from '@/store/authStore'
import { apiErrorMessage } from '@/utils/apiError'
import { baseCityApi, type BaseCity, type CreateBaseCityRequest, type UpdateBaseCityRequest } from '../api'

// The dialog holds the city it offers and the switch. The city is a row of the 省-市 dictionary picked by code, not a
// name typed here: a create sends nothing but that code, and an edit shows the name the dictionary gave the row.
const EMPTY_FORM = { city: { ...EMPTY_CITY }, is_active: true }

export function BaseCitySettings() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  const canEdit = useAuthStore((s) => s.hasPermission('config:edit'))
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editing, setEditing] = useState<BaseCity | null>(null)
  // The dialog's values live in the form: it holds them, marks an unpicked city, and hands over only a filled form.
  const [form] = Form.useForm<typeof EMPTY_FORM>()
  const [deleteConfirm, setDeleteConfirm] = useState<BaseCity | null>(null)

  const { data } = useQuery({ queryKey: ['base-cities'], queryFn: baseCityApi.list })
  const cities = data?.success ? data.data : []

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['base-cities'] })

  const createMutation = useMutation({
    mutationFn: (body: CreateBaseCityRequest) => baseCityApi.create(body),
    onSuccess: () => {
      toast.success(t('baseCity.toast.createSuccess'))
      invalidate()
      setDialogOpen(false)
    },
    // A city the list already offers comes back under its own code, and its wording is that code's (errors.<CODE>).
    onError: (e) => toast.error(apiErrorMessage(e, t('baseCity.toast.createError'))),
  })

  // An edit owns the switch only; sort_order moves through the arrows, and the name through the dictionary.
  const updateMutation = useMutation({
    mutationFn: ({ id, is_active }: { id: number } & UpdateBaseCityRequest) => baseCityApi.update(id, { is_active }),
    onSuccess: () => {
      toast.success(t('baseCity.toast.updateSuccess'))
      invalidate()
      setDialogOpen(false)
    },
    onError: (e) => toast.error(apiErrorMessage(e, t('baseCity.toast.updateError'))),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => baseCityApi.delete(id),
    onSuccess: () => {
      toast.success(t('baseCity.toast.deleteSuccess'))
      invalidate()
      setDeleteConfirm(null)
    },
    onError: (e) => {
      toast.error(apiErrorMessage(e, t('baseCity.toast.deleteError')))
      setDeleteConfirm(null)
    },
  })

  const reorderMutation = useMutation({
    mutationFn: (ids: number[]) => baseCityApi.reorder(ids),
    onSuccess: invalidate,
    onError: (e) => {
      toast.error(apiErrorMessage(e, t('baseCity.toast.reorderError')))
      invalidate()
    },
  })

  // The server's list is the order; a move hands the whole list back with two neighbours swapped. A row the dictionary
  // does not hold travels along in it (the server refuses a list that leaves a live row out) although it has no
  // buttons of its own.
  const move = (index: number, delta: -1 | 1) => {
    const ids = cities.map((c) => c.id)
    const target = index + delta
    if (target < 0 || target >= ids.length) return
    ;[ids[index], ids[target]] = [ids[target], ids[index]]
    reorderMutation.mutate(ids)
  }

  const openDialog = (c: BaseCity | null) => {
    setEditing(c)
    // What is left of the dialog's own values: an empty pick, and the switch the row is being edited for.
    form.setFieldsValue({ ...EMPTY_FORM, city: { ...EMPTY_CITY }, is_active: c ? c.is_active : true })
    setDialogOpen(true)
  }

  const cityValue = Form.useWatch('city', form) ?? EMPTY_CITY

  const handleSave = ({ city, is_active }: typeof EMPTY_FORM) => {
    if (editing) updateMutation.mutate({ id: editing.id, is_active })
    // Nothing but a city of the dictionary can be added, and the rule on the field has already refused an empty pick.
    else if (city.code) createMutation.mutate({ district_code: city.code, is_active })
  }

  const columns: ColumnDef<BaseCity>[] = [
    { field: 'order', headerName: t('baseCity.column.order'), width: 80, sortable: false, valueGetter: (_, row) => cities.findIndex((c) => c.id === row.id) + 1 },
    {
      field: 'name',
      headerName: t('baseCity.column.name'),
      flex: 1,
      minWidth: 140,
      sortable: false,
      renderCell: (p) => (
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
          <Text variant="body2">{p.row.name}</Text>
          {/* a row with no code to point at: a city the dictionary does not hold, which only the delete button serves */}
          {!p.row.district_code && <Tag variant="outlined" color="warning">{t('baseCity.label.notInDictionary')}</Tag>}
        </Box>
      ),
    },
    {
      field: 'is_active',
      headerName: t('baseCity.column.status'),
      width: 100,
      sortable: false,
      renderCell: (p) => (
        <Tag color={p.row.is_active ? 'success' : 'default'}>{p.row.is_active ? t('baseCity.status.active') : t('baseCity.status.inactive')}</Tag>
      ),
    },
    { field: 'employee_count', headerName: t('baseCity.column.count'), width: 90, sortable: false },
  ]
  if (canEdit) {
    columns.push({
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 136,
      sortable: false,
      renderCell: (p) => {
        const index = cities.findIndex((c) => c.id === p.row.id)
        // A city of the dictionary is moved and edited here; one the dictionary does not hold is only deleted.
        const inDictionary = !!p.row.district_code
        return (
          <>
            {inDictionary && <Button type="text" size="small" aria-label={t('baseCity.action.moveUp')} disabled={index <= 0 || reorderMutation.isPending} onClick={() => move(index, -1)} icon={<ArrowUpOutlined aria-hidden />} />}
            {inDictionary && <Button type="text" size="small" aria-label={t('baseCity.action.moveDown')} disabled={index >= cities.length - 1 || reorderMutation.isPending} onClick={() => move(index, 1)} icon={<ArrowDownOutlined aria-hidden />} />}
            {inDictionary && <Button type="text" size="small" aria-label={t('baseCity.action.edit')} onClick={() => openDialog(p.row)} icon={<EditOutlined aria-hidden />} />}
            <Button type="text" size="small" danger aria-label={t('baseCity.action.delete')} onClick={() => setDeleteConfirm(p.row)} icon={<DeleteOutlined aria-hidden />} />
          </>
        )
      },
    })
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, height: '100%' }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2, flexShrink: 0 }}>
        <Text variant="h6" sx={{ display: 'flex', alignItems: 'center' }}>
          {t('baseCity.title')}
          <InfoHint title={t('baseCity.intro')} />
        </Text>
        {canEdit && (
          <Button type="primary" icon={<PlusOutlined aria-hidden />} onClick={() => openDialog(null)}>{t('baseCity.action.add')}</Button>
        )}
      </Box>
      <Box sx={{ flex: 1, minHeight: 320, display: 'flex', flexDirection: 'column' }}>
        {/* paginated: the grid shows at most 100 rows at a time and the list is meant to keep growing */}
        <DataTable
          rows={cities}
          columns={columns}
          initialState={{ pagination: { paginationModel: { pageSize: DEFAULT_PAGE_SIZE } } }}
          localeText={{ noRowsLabel: t('baseCity.message.empty') }}
        />
      </Box>

      <Modal
        open={dialogOpen}
        title={editing ? t('baseCity.dialog.edit') : t('baseCity.dialog.create')}
        width={360}
        onCancel={() => setDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" onClick={() => form.submit()} disabled={createMutation.isPending || updateMutation.isPending}>{t('common.action.save')}</Button>,
        ]}
      >
        <Form
          form={form}
          layout="vertical"
          onFinish={handleSave}
          // The dialog's own top padding, kept from the box that held the fields.
          style={{ paddingTop: 8 }}
        >
          {editing ? (
            // The city belongs to the dictionary: its name is read here and changed there, so the edit offers none.
            <Form.Item label={t('baseCity.field.name')}>
              <Input value={editing.name} disabled aria-label={t('baseCity.field.name')} />
            </Form.Item>
          ) : (
            // Only a city of the dictionary can be added: it is the code that is stored, and a typed name has none.
            <Form.Item
              name="city"
              label={t('baseCity.field.name')}
              required
              rules={[{ validator: (_rule, value: CityValue) => (value?.code ? Promise.resolve() : Promise.reject(new Error(t('baseCity.toast.cityRequired')))) }]}
            >
              <CityField
                label={t('baseCity.field.name')}
                value={cityValue}
                onChange={(city) => form.setFieldValue('city', city)}
                // A city outside the dictionary cannot be kept here: such a row has no code to point at.
                allowOther={false}
              />
            </Form.Item>
          )}
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            <Form.Item name="is_active" valuePropName="checked" noStyle>
              <Switch aria-label={t('baseCity.field.active')} />
            </Form.Item>
            <Text variant="body2">{t('baseCity.field.active')}</Text>
          </Box>
        </Form>
      </Modal>

      <ConfirmDialog
        open={!!deleteConfirm}
        title={t('baseCity.dialog.delete')}
        message={t('baseCity.dialog.confirmDelete', { name: deleteConfirm?.name })}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText={t('common.action.delete')}
        loading={deleteMutation.isPending}
      />
    </Box>
  )
}
