import { useMemo, useState } from 'react'
import {
  Box, Button, Chip, Dialog, DialogActions, DialogContent, DialogTitle, MenuItem, TextField, Typography,
} from '@mui/material'
import { Add as AddIcon } from '@mui/icons-material'
import type { GridColDef } from '@mui/x-data-grid'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { DataTable, InfoHint, useToast, DEFAULT_PAGE_SIZE } from '@/components'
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

  const columns: GridColDef<RateCard>[] = [
    { field: 'base_level', headerName: t('settlement.rateCard.column.level'), width: 120, sortable: false, valueGetter: (_, row) => levelLabel(row.base_level) },
    {
      field: 'monthly_rate',
      headerName: t('settlement.rateCard.column.rate'),
      width: 160,
      sortable: false,
      renderCell: (p) => (
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
          {p.row.monthly_rate.toLocaleString('zh-CN')}
          {current.has(p.row.id) && <Chip size="small" color="primary" variant="outlined" label={t('settlement.rateCard.column.current')} />}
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
        <Typography variant="h6" sx={{ display: 'flex', alignItems: 'center' }}>
          {t('settlement.rateCard.title')}
          <InfoHint title={t('settlement.rateCard.intro')} />
        </Typography>
        {canManage && (
          <Button variant="contained" startIcon={<AddIcon />} onClick={openDialog}>{t('settlement.rateCard.action.add')}</Button>
        )}
      </Box>
      <Box sx={{ flex: 1, minHeight: 320, display: 'flex', flexDirection: 'column' }}>
        <DataTable
          rows={cards}
          columns={columns}
          disableColumnMenu
          initialState={{ pagination: { paginationModel: { pageSize: DEFAULT_PAGE_SIZE } } }}
          localeText={{ noRowsLabel: t('settlement.rateCard.message.empty') }}
        />
      </Box>

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="xs" fullWidth>
        <DialogTitle>{t('settlement.rateCard.dialog.create')}</DialogTitle>
        <DialogContent>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pt: 1 }}>
            <TextField
              select
              fullWidth
              label={t('settlement.rateCard.field.level')}
              value={form.base_level}
              onChange={(e) => setForm({ ...form, base_level: e.target.value })}
            >
              {LEVELS.map((level) => (
                <MenuItem key={level} value={level}>{levelLabel(level)}</MenuItem>
              ))}
            </TextField>
            <TextField
              required
              fullWidth
              type="number"
              label={t('settlement.rateCard.field.rate')}
              value={form.monthly_rate}
              onChange={(e) => setForm({ ...form, monthly_rate: e.target.value })}
            />
            <TextField
              required
              fullWidth
              type="date"
              label={t('settlement.rateCard.field.validFrom')}
              value={form.valid_from}
              helperText={t('settlement.rateCard.dialog.note')}
              onChange={(e) => setForm({ ...form, valid_from: e.target.value })}
              slotProps={{ inputLabel: { shrink: true } }}
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleSave} disabled={createMutation.isPending}>{t('common.action.save')}</Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}
