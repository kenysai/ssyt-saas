import { useMemo, useState } from 'react'
import { Button, Form, Input, Modal, Select, Tag } from 'antd'
import { PlusOutlined as AddIcon } from '@ant-design/icons'
import type { ColumnDef } from '@/components/table/types'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { DataTable, InfoHint, useToast, DEFAULT_PAGE_SIZE } from '@/components'
import { Box, Text } from '@/ui'
import { useAuthStore } from '@/store/authStore'
import { apiErrorMessage } from '@/utils/apiError'
import { formatDate, formatDateTime } from '@/utils/date'
import { settlementApi, type RateCard } from '../api'

// The six levels, in the order of the employee form.
const LEVELS = ['intern', 'junior', 'mid', 'senior', 'staff', 'expert']

// A new price as the dialog asks for it: the level, the amount and the day it starts on.
interface RateFormValues {
  base_level: string
  monthly_rate: string
  valid_from: string
}

// The fields are spaced by the dialog's own gap, so a form item brings no margin of its own.
const NO_ITEM_MARGIN = { marginBottom: 0 }

const today = () => new Date().toISOString().slice(0, 10)

const emptyRate = (): RateFormValues => ({ base_level: 'mid', monthly_rate: '', valid_from: today() })

export function RateCardSettings() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  const canManage = useAuthStore((s) => s.hasPermission('settlement:manage'))
  const [dialogOpen, setDialogOpen] = useState(false)
  // The price lives in the form: it holds the level, the amount and the date, and marks what is missing.
  const [rateForm] = Form.useForm<RateFormValues>()

  const { data } = useQuery({ queryKey: ['settlement-rates'], queryFn: settlementApi.listRates })
  const cards = useMemo(() => (data?.success ? data.data : []), [data])

  // The API answers level ascending and the newest date of each level first, so the first row of a level is the
  // price in effect now - the one the next closing run will use.
  const current = useMemo(() => {
    const seen = new Set<string>()
    const ids = new Set<number>()
    for (const c of cards) {
      if (seen.has(c.base_level)) continue
      seen.add(c.base_level)
      ids.add(c.id)
    }
    return ids
  }, [cards])

  const createMutation = useMutation({
    mutationFn: (body: { base_level: string; monthly_rate: number; valid_from: string }) => settlementApi.createRate(body),
    onSuccess: () => {
      toast.success(t('settlement.rateCard.toast.createSuccess'))
      queryClient.invalidateQueries({ queryKey: ['settlement-rates'] })
      setDialogOpen(false)
    },
    // 409 (a backdated or duplicated date) says why in the message, so it is shown as is.
    onError: (e) => toast.error(apiErrorMessage(e, t('settlement.rateCard.toast.createError'))),
  })

  const openDialog = () => {
    rateForm.resetFields()
    rateForm.setFieldsValue(emptyRate())
    setDialogOpen(true)
  }

  const handleSave = ({ base_level, monthly_rate, valid_from }: RateFormValues) => {
    createMutation.mutate({ base_level, monthly_rate: Number(monthly_rate), valid_from })
  }

  const levelLabel = (level: string) => t(`employee.baseLevel.${level}`, { defaultValue: level })

  const columns: ColumnDef<RateCard>[] = [
    { field: 'base_level', headerName: t('settlement.rateCard.column.level'), width: 120, sortable: false, valueGetter: (_, row) => levelLabel(row.base_level) },
    {
      field: 'monthly_rate',
      headerName: t('settlement.rateCard.column.rate'),
      width: 160,
      sortable: false,
      renderCell: (p) => (
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
          {p.row.monthly_rate.toLocaleString('zh-CN')}
          {current.has(p.row.id) && <Tag variant="outlined" color="blue">{t('settlement.rateCard.column.current')}</Tag>}
        </Box>
      ),
    },
    { field: 'valid_from', headerName: t('settlement.rateCard.column.validFrom'), width: 130, sortable: false, valueGetter: (_, row) => formatDate(row.valid_from) },
    { field: 'created_by_name', headerName: t('settlement.rateCard.column.createdBy'), flex: 1, minWidth: 120, sortable: false, valueGetter: (_, row) => row.created_by_name || '-' },
    { field: 'created_at', headerName: t('settlement.rateCard.column.createdAt'), width: 180, sortable: false, valueGetter: (_, row) => formatDateTime(row.created_at) },
  ]

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, height: '100%' }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2, flexShrink: 0 }}>
        <Text variant="h6" sx={{ display: 'flex', alignItems: 'center' }}>
          {t('settlement.rateCard.title')}
          <InfoHint title={t('settlement.rateCard.intro')} />
        </Text>
        {canManage && (
          <Button type="primary" icon={<AddIcon aria-hidden />} onClick={openDialog}>{t('settlement.rateCard.action.add')}</Button>
        )}
      </Box>
      <Box sx={{ flex: 1, minHeight: 320, display: 'flex', flexDirection: 'column' }}>
        <DataTable
          rows={cards}
          columns={columns}
          initialState={{ pagination: { paginationModel: { pageSize: DEFAULT_PAGE_SIZE } } }}
          localeText={{ noRowsLabel: t('settlement.rateCard.message.empty') }}
        />
      </Box>

      <Modal
        open={dialogOpen}
        title={t('settlement.rateCard.dialog.create')}
        width={360}
        onCancel={() => setDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" onClick={() => rateForm.submit()} disabled={createMutation.isPending}>{t('common.action.save')}</Button>,
        ]}
      >
        <Form form={rateForm} layout="vertical" onFinish={handleSave} initialValues={emptyRate()}>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pt: 1 }}>
            <Form.Item name="base_level" label={t('settlement.rateCard.field.level')} style={NO_ITEM_MARGIN}>
              <Select options={LEVELS.map((level) => ({ value: level, label: levelLabel(level) }))} />
            </Form.Item>
            <Form.Item
              name="monthly_rate"
              label={t('settlement.rateCard.field.rate')}
              style={NO_ITEM_MARGIN}
              rules={[
                // An empty box is the required rule's business; whitespace counts as empty.
                { required: true, whitespace: true, message: t('settlement.rateCard.toast.rateRequired') },
                {
                  // What is typed has to be a number greater than zero, which is what the server prices with.
                  validator: (_, value: string) => {
                    const typed = String(value ?? '').trim()
                    if (typed === '') return Promise.resolve()
                    const rate = Number(typed)
                    return Number.isFinite(rate) && rate > 0
                      ? Promise.resolve()
                      : Promise.reject(new Error(t('settlement.rateCard.toast.rateRequired')))
                  },
                },
              ]}
            >
              <Input type="number" />
            </Form.Item>
            <Form.Item
              name="valid_from"
              label={t('settlement.rateCard.field.validFrom')}
              extra={t('settlement.rateCard.dialog.note')}
              style={NO_ITEM_MARGIN}
              rules={[{ required: true, message: t('settlement.rateCard.toast.dateRequired') }]}
            >
              <Input type="date" />
            </Form.Item>
          </Box>
        </Form>
      </Modal>
    </Box>
  )
}
