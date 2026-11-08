import { useMemo, useState } from 'react'
import { Button, Input, Modal, Select, Tag } from 'antd'
import { PlusOutlined as AddIcon } from '@ant-design/icons'
import type { ColumnDef } from '@/components/table/types'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { DataTable, InfoHint, useToast, DEFAULT_PAGE_SIZE } from '@/components'
import { Box, Field, Text } from '@/ui'
import { useAuthStore } from '@/store/authStore'
import { apiErrorMessage } from '@/utils/apiError'
import { formatDate, formatDateTime } from '@/utils/date'
import { settlementApi, type RateCard } from '../api'

// The six levels, in the order of the employee form.
const LEVELS = ['intern', 'junior', 'mid', 'senior', 'staff', 'expert']

const today = () => new Date().toISOString().slice(0, 10)

export function RateCardSettings() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  const canManage = useAuthStore((s) => s.hasPermission('settlement:manage'))
  const [dialogOpen, setDialogOpen] = useState(false)
  const [form, setForm] = useState({ base_level: 'mid', monthly_rate: '', valid_from: today() })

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
    setForm({ base_level: 'mid', monthly_rate: '', valid_from: today() })
    setDialogOpen(true)
  }

  const handleSave = () => {
    const rate = Number(form.monthly_rate)
    if (!form.monthly_rate.trim() || !Number.isFinite(rate) || rate <= 0) {
      toast.error(t('settlement.rateCard.toast.rateRequired'))
      return
    }
    if (!form.valid_from) {
      toast.error(t('settlement.rateCard.toast.dateRequired'))
      return
    }
    createMutation.mutate({ base_level: form.base_level, monthly_rate: rate, valid_from: form.valid_from })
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
          <Button key="ok" type="primary" onClick={handleSave} disabled={createMutation.isPending}>{t('common.action.save')}</Button>,
        ]}
      >
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pt: 1 }}>
          <Field label={t('settlement.rateCard.field.level')}>
            <Select
              value={form.base_level}
              onChange={(level: string) => setForm({ ...form, base_level: level })}
              options={LEVELS.map((level) => ({ value: level, label: levelLabel(level) }))}
            />
          </Field>
          <Field label={t('settlement.rateCard.field.rate')} required>
            <Input type="number" value={form.monthly_rate} onChange={(e) => setForm({ ...form, monthly_rate: e.target.value })} />
          </Field>
          <Field label={t('settlement.rateCard.field.validFrom')} required helperText={t('settlement.rateCard.dialog.note')}>
            <Input type="date" value={form.valid_from} onChange={(e) => setForm({ ...form, valid_from: e.target.value })} />
          </Field>
        </Box>
      </Modal>
    </Box>
  )
}
