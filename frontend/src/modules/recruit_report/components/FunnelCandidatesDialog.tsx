import { useState } from 'react'
import { Button, Modal } from 'antd'
import { CloseIcon } from '@/ui/icons'
import type { ColumnDef } from '@/components/table/types'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { DataTable, cityLabel } from '@/components'
import { Box, Text } from '@/ui'
import { statusLabel } from '@/modules/recruit/utils'
import { LoadErrorAlert } from '@/modules/recruit/components/LoadErrorAlert'
import { recruitReportApi, type FunnelCandidate, type FunnelStageCode, type RangeParams } from '../api'
import { dataOf, loadFailed, REPORT_KEY } from '../hooks'

interface FunnelCandidatesDialogProps {
  stage: FunnelStageCode
  loss: boolean
  range: RangeParams
  // Opens the person's record (the page closes this dialog first); without it the names are plain text.
  onOpenCandidate?: (id: number) => void
  onClose: () => void
}

const PAGE_SIZE = 20

// The people behind a figure of the funnel: who got to a level, or who was lost on the way to it, from the same
// batch (the dates) the funnel counts. The list is paged: the server never sends more than a page.
export function FunnelCandidatesDialog({ stage, loss, range, onOpenCandidate, onClose }: FunnelCandidatesDialogProps) {
  const { t } = useTranslation()
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: PAGE_SIZE })
  const { data: res, isLoading, isError, refetch } = useQuery({
    queryKey: [...REPORT_KEY, 'funnel-candidates', stage, loss, range, paginationModel],
    queryFn: () => recruitReportApi.funnelCandidates({ stage, loss, ...range, page: paginationModel.page + 1, page_size: paginationModel.pageSize }),
    placeholderData: keepPreviousData,
  })
  const page = dataOf(res)
  const failed = loadFailed(isError, res)

  const columns: ColumnDef<FunnelCandidate>[] = [
    {
      field: 'name',
      headerName: t('recruitReport.column.name'),
      width: 150,
      sortable: false,
      renderCell: ({ row }) =>
        onOpenCandidate ? (
          <Button type="link" onClick={() => onOpenCandidate(row.candidate_id)} style={{ fontWeight: 600, padding: 0, height: 'auto', textAlign: 'left' }}>{row.name}</Button>
        ) : (
          row.name
        ),
    },
    { field: 'phone', headerName: t('recruitReport.column.phone'), width: 140, sortable: false },
    { field: 'current_status', headerName: t('recruitReport.column.status'), width: 110, sortable: false, valueGetter: (_, row) => statusLabel(t, row.current_status) },
    { field: 'job_title', headerName: t('recruitReport.column.job'), flex: 1, minWidth: 160, sortable: false, valueGetter: (_, row) => row.job_title || '—' },
    { field: 'base_city', headerName: t('recruitReport.column.baseCity'), width: 110, sortable: false, valueGetter: (_, row) => cityLabel(row.district_name, row.district_name_en, row.base_city) || '—' },
  ]

  return (
    <Modal
      open
      width={640}
      onCancel={onClose}
      // the cross sits in the title, as it did: no second one in the corner
      closable={false}
      title={
        <Box sx={{ display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', gap: 1, pr: 1 }}>
          <Box>
            {loss ? t('recruitReport.dialog.lostTitle', { label: t(`recruitReport.funnel.lossLabel_${stage}`) }) : t('recruitReport.dialog.reachedTitle', { stage: t(`recruitReport.stage.${stage}`) })}
            <Text variant="caption" color="text.secondary" component="div">{t('recruitReport.dialog.listHint', { total: page?.total ?? 0 })}</Text>
          </Box>
          <Button type="text" icon={<CloseIcon aria-hidden />} onClick={onClose} aria-label={t('common.action.close')} />
        </Box>
      }
      footer={[<Button key="close" onClick={onClose}>{t('common.action.close')}</Button>]}
    >
      {failed && <Box sx={{ mb: 1 }}><LoadErrorAlert onRetry={() => void refetch()} /></Box>}
      <Box sx={{ height: 440 }}>
        <DataTable
          rows={failed ? [] : page?.items ?? []}
          columns={columns}
          getRowId={(r) => r.candidate_id}
          loading={isLoading}
          rowCount={page?.total ?? 0}
          paginationMode="server"
          paginationModel={paginationModel}
          onPaginationModelChange={setPaginationModel}
          localeText={{ noRowsLabel: t('recruitReport.empty.table') }}
        />
      </Box>
    </Modal>
  )
}
