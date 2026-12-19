import { useState } from 'react'
import { Alert, Button, Modal } from 'antd'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Box, Text } from '@/ui'
import { useToast } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'
import { dateOnly } from '@/utils/date'
import { allocationApi, type RebalanceRequest } from '../api'
import { ShareEditor } from './ShareEditor'
import { sharesValid, type ShareRow } from './shares'

interface Props {
  // The person whose time is being shared out: one balance across every project they are on.
  employeeId: number
  employeeName: string
  onClose: () => void
  onDone?: () => void
}

// Splitting one person's time across their projects, so the parts add up to 100%. It reads the assignments itself, so
// wherever someone is rebalanced — the scheduling workspace or a single project — the same rule applies to the same data.
export function RebalanceDialog({ employeeId, employeeName, onClose, onDone }: Props) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  // Editable shares keyed to the set they were derived from, so a reload resets them to what the server says.
  const [edited, setEdited] = useState<{ key: string; values: number[] } | null>(null)

  const { data, isFetching } = useQuery({
    queryKey: ['allocations', 'assignments', { employee_id: employeeId, rebalance: true }],
    queryFn: () => allocationApi.listAssignments({ employee_id: employeeId, page_size: 200 }),
  })

  const today = dateOnly(new Date().toISOString())
  // All current assignments that are not already scheduled to end: an ending stint is not rebalanced.
  const targets = (data?.success ? data.data.items : [])
    .filter((a) => !a.planned_leave || dateOnly(a.planned_leave) > today)
    .sort((a, b) => (a.project?.name ?? '').localeCompare(b.project?.name ?? '', 'zh-Hans'))
  const key = targets.map((a) => a.id).join(',')
  const values = edited && edited.key === key ? edited.values : targets.map((a) => a.allocation_pct)
  const rows: ShareRow[] = targets.map((a, i) => ({
    key: a.id,
    label: `${a.project?.name ?? `#${a.project_id}`}${a.project?.code ? ` (${a.project.code})` : ''}`,
    pct: values[i],
  }))
  const change = (rowKey: number, pct: number) => {
    setEdited({ key, values: rows.map((r) => (r.key === rowKey ? pct : r.pct)) })
  }

  const mutation = useMutation({
    mutationFn: (request: RebalanceRequest) => allocationApi.rebalance(request),
    onSuccess: () => {
      toast.success(t('allocation.toast.rebalanceSuccess'))
      queryClient.invalidateQueries({ queryKey: ['allocations'] })
      onDone?.()
      onClose()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('allocation.toast.rebalanceFailed'))),
  })

  const save = () => {
    if (!sharesValid(rows)) return
    mutation.mutate({ employee_id: employeeId, shares: rows.map((r) => ({ assignment_id: r.key, allocation_pct: r.pct })) })
  }

  return (
    <Modal
      open
      title={t('allocation.dialog.rebalance')}
      width={640}
      onCancel={onClose}
      footer={[
        <Button key="cancel" onClick={onClose}>{t('common.action.cancel')}</Button>,
        <Button key="ok" type="primary" onClick={save} disabled={isFetching || mutation.isPending || !sharesValid(rows)}>
          {t('common.action.save')}
        </Button>,
      ]}
    >
      <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
        <Alert type="info" showIcon title={t('allocation.dialog.employee', { name: employeeName })} />
        {rows.length === 0 ? (
          <Text variant="body2" color="text.secondary">{t('allocation.drawer.noProjects')}</Text>
        ) : (
          <ShareEditor rows={rows} onChange={change} />
        )}
      </Box>
    </Modal>
  )
}
