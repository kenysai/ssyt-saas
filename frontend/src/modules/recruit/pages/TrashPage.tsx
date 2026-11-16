import { useState } from 'react'
import { Alert, Button, Checkbox, Modal, Tag, Tooltip } from 'antd'
import {
  DeleteOutlined as DeleteIcon, ReloadOutlined as RefreshIcon, UndoOutlined as RestoreIcon,
  HistoryOutlined as BatchRestoreIcon, WarningOutlined as WarningIcon,
} from '@ant-design/icons'
import type { ColumnDef, RowSelection, SortModel } from '@/components/table/types'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, DataTable, ListPageShell, SelectionBar, useToast, DEFAULT_PAGE_SIZE } from '@/components'
import { FilterInput } from '@/components/antd/FilterControls'
import { Box, Text } from '@/ui'
import { useAuthStore } from '@/store/authStore'
import { candidateApi, type BatchFailure, type CandidateListItem } from '../api'
import { CandidateStatusChip } from '../components/CandidateStatusChip'
import { LoadErrorAlert } from '../components/LoadErrorAlert'
import { errorMessage, formatDateTime, hasErrorCode, isBrokenResponse, pageOf, relativeTime, scoreTone, toApiPage, type ScoreTone } from '../utils'
import { sortParams } from '@/utils/tableSort'
import { listJoin } from '@/utils/list'

// the AI score's tone as an antd tag colour
const TONE_COLORS: Record<ScoreTone, string> = { success: 'success', info: 'blue', warning: 'warning', error: 'error' }

interface Conflict {
  title: string
  lines: string[]
}

type Confirm =
  | { kind: 'restore'; row: CandidateListItem }
  | { kind: 'restoreBatch' }
  | { kind: 'purge'; row: CandidateListItem }
  | { kind: 'purgeBatch' }
  | { kind: 'empty' }

// The recycle bin: soft-deleted candidates, with search, batch restore and (with the purge permission) permanent
// delete. A candidate whose phone number a live candidate now holds cannot be restored: that is told in a dialog.
export function TrashPage() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canEdit = useAuthStore((s) => s.hasPermission('recruit:edit'))
  const canPurge = useAuthStore((s) => s.hasPermission('recruit:purge'))

  const [keyword, setKeyword] = useState('')
  const [dupOnly, setDupOnly] = useState(false)
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: DEFAULT_PAGE_SIZE })
  const [sortModel, setSortModel] = useState<SortModel>([])
  const [selection, setSelection] = useState<RowSelection>({ type: 'include', ids: new Set() })
  const [confirm, setConfirm] = useState<Confirm | null>(null)
  const [conflict, setConflict] = useState<Conflict | null>(null)

  const { data, isLoading, isError } = useQuery({
    queryKey: ['candidates', 'trash', keyword, dupOnly, paginationModel, sortModel],
    queryFn: () => candidateApi.trash({
      keyword: keyword.trim(), dup_only: dupOnly, ...sortParams(sortModel),
      page: toApiPage(paginationModel.page), page_size: paginationModel.pageSize,
    }),
    placeholderData: keepPreviousData,
  })
  const { items: rows, total } = pageOf<CandidateListItem>(data)
  const loadFailed = isError || isBrokenResponse(data, 'page')
  const selectedIds = [...selection.ids].map(Number)

  const refresh = () => {
    for (const key of ['candidates', 'jobs', 'project-teams']) queryClient.invalidateQueries({ queryKey: [key] })
    setSelection({ type: 'include', ids: new Set() })
  }
  const failureLines = (failures: BatchFailure[]) =>
    failures.map((f) => `「${f.name || t('recruit.label.candidate')}」：${f.reason || t('recruit.toast.restoreFailed')}`)

  const restore = useMutation({
    mutationFn: (id: number) => candidateApi.restore(id),
    onSuccess: () => {
      setConfirm(null)
      refresh()
      toast.success(t('recruit.toast.restoreSuccess'))
    },
    onError: (err) => {
      setConfirm(null)
      if (hasErrorCode(err, 'RECRUIT_PHONE_TAKEN')) {
        setConflict({ title: t('recruit.dialog.restoreConflict'), lines: [errorMessage(t, err, t('recruit.toast.restoreFailed'))] })
      } else {
        toast.error(errorMessage(t, err, t('recruit.toast.restoreFailed')))
      }
    },
  })

  const restoreBatch = useMutation({
    mutationFn: (ids: number[]) => candidateApi.restoreBatch(ids),
    onSuccess: ({ data: r }) => {
      setConfirm(null)
      refresh()
      if (r.failed > 0 && r.failures.length > 0) {
        toast.warning(t('recruit.toast.restoreBatchPartial', { restored: r.restored, failed: r.failed }))
        setConflict({ title: t('recruit.dialog.restoreConflict'), lines: failureLines(r.failures) })
      } else {
        toast.success(t('recruit.toast.restoreBatchSuccess', { count: r.restored }))
      }
    },
    onError: (err) => {
      setConfirm(null)
      toast.error(errorMessage(t, err, t('recruit.toast.restoreBatchFailed')))
    },
  })

  const purge = useMutation({
    mutationFn: (id: number) => candidateApi.purge(id),
    onSuccess: () => {
      setConfirm(null)
      refresh()
      toast.success(t('recruit.toast.purgeSuccess'))
    },
    onError: (err) => {
      setConfirm(null)
      toast.error(errorMessage(t, err, t('recruit.toast.purgeFailed')))
    },
  })

  const purgeMany = useMutation({
    mutationFn: (ids: number[] | null) => (ids ? candidateApi.purgeBatch(ids) : candidateApi.emptyTrash()),
    onSuccess: ({ data: r }, ids) => {
      setConfirm(null)
      refresh()
      if (r.failed_count > 0) {
        toast.warning(t(ids ? 'recruit.toast.purgeBatchPartial' : 'recruit.toast.emptyPartial', { done: r.deleted_count, total: r.requested_count, failed: r.failed_count }))
      } else {
        toast.success(t('recruit.toast.purgeBatchSuccess', { count: r.deleted_count }))
      }
    },
    onError: (err) => {
      setConfirm(null)
      toast.error(errorMessage(t, err, t('recruit.toast.purgeFailed')))
    },
  })

  const busy = restore.isPending || restoreBatch.isPending || purge.isPending || purgeMany.isPending

  const columns: ColumnDef<CandidateListItem>[] = [
    {
      field: 'name',
      headerName: t('recruit.column.candidate'),
      width: 200,
      renderCell: ({ row }) => (
        <Box sx={{ lineHeight: 1.4 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
            <Text variant="body2" sx={{ fontWeight: 600 }}>{row.name}</Text>
            {row.has_active_duplicate && (
              <Tooltip title={t('recruit.message.activeDuplicateHint')}>
                <Tag variant="outlined" color="warning" icon={<WarningIcon aria-hidden />}>{t('recruit.label.activeDuplicate')}</Tag>
              </Tooltip>
            )}
          </Box>
          <Text variant="caption" color="text.secondary">{row.phone}</Text>
        </Box>
      ),
    },
    { field: 'current_status', headerName: t('recruit.column.status'), width: 110, sortable: false, renderCell: ({ row }) => <CandidateStatusChip candidate={row} /> },
    {
      field: 'ai_match_score',
      headerName: t('recruit.column.aiScore'),
      width: 90,
      renderCell: ({ row }) =>
        row.analysis_status === 'done' ? <Tag variant="outlined" color={TONE_COLORS[scoreTone(row.ai_match_score)]}>{row.ai_match_score}</Tag> : '-',
    },
    {
      field: 'job_title',
      headerName: t('recruit.column.job'),
      flex: 1,
      minWidth: 160,
      sortable: false,
      valueGetter: (_, row) => row.job_title || t('recruit.label.noJob'),
    },
    { field: 'base_city', headerName: t('recruit.column.base'), width: 96, sortable: false, renderCell: ({ row }) => row.district_name || row.base_city },
    {
      field: 'deleted_at',
      headerName: t('recruit.column.deletedAt'),
      width: 150,
      renderCell: ({ row }) => (
        <Box sx={{ lineHeight: 1.4 }}>
          <Text variant="body2">{formatDateTime(row.deleted_at)}</Text>
          <Text variant="caption" color="text.secondary">{relativeTime(t, row.deleted_at)}</Text>
        </Box>
      ),
    },
    {
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 80,
      sortable: false,
      renderCell: ({ row }) => (
        <Box>
          {canEdit && (
            <Tooltip title={t('recruit.action.restore')}>
              <Button
                type="text"
                size="small"
                icon={<RestoreIcon aria-hidden />}
                aria-label={`${t('recruit.action.restore')} ${row.name}`}
                disabled={busy}
                onClick={() => setConfirm({ kind: 'restore', row })}
              />
            </Tooltip>
          )}
          {canPurge && (
            <Tooltip title={t('recruit.action.purge')}>
              <Button
                type="text"
                size="small"
                danger
                icon={<DeleteIcon aria-hidden />}
                aria-label={`${t('recruit.action.purge')} ${row.name}`}
                disabled={busy}
                onClick={() => setConfirm({ kind: 'purge', row })}
              />
            </Tooltip>
          )}
        </Box>
      ),
    },
  ]

  const selectedNames = listJoin(rows.filter((r) => selection.ids.has(r.id)).slice(0, 5).map((r) => r.name))
  const confirmProps = (() => {
    switch (confirm?.kind) {
      case 'restore':
        return { title: t('recruit.dialog.restore'), message: t('recruit.dialog.restoreConfirm', { name: confirm.row.name }), text: t('recruit.action.restore'), danger: false,
          run: () => restore.mutate(confirm.row.id), loading: restore.isPending }
      case 'restoreBatch':
        return { title: t('recruit.dialog.restoreBatch'), message: t('recruit.dialog.restoreBatchConfirm', { count: selectedIds.length }), text: t('recruit.action.restoreBatch'), danger: false,
          run: () => restoreBatch.mutate(selectedIds), loading: restoreBatch.isPending }
      case 'purge':
        return { title: t('recruit.dialog.purge'), message: t('recruit.dialog.purgeConfirm', { name: confirm.row.name }), text: t('recruit.action.purge'), danger: true,
          run: () => purge.mutate(confirm.row.id), loading: purge.isPending }
      case 'purgeBatch':
        return { title: t('recruit.dialog.purgeBatch'), message: t('recruit.dialog.purgeBatchConfirm', { count: selectedIds.length, names: selectedNames }), text: t('recruit.action.purge'), danger: true,
          run: () => purgeMany.mutate(selectedIds), loading: purgeMany.isPending }
      case 'empty':
        return { title: t('recruit.dialog.emptyTrash'), message: t('recruit.dialog.emptyTrashConfirm'), text: t('recruit.action.emptyTrash'), danger: true,
          run: () => purgeMany.mutate(null), loading: purgeMany.isPending }
      default:
        return null
    }
  })()

  return (
    <ListPageShell
      actions={
        <>
          <Tooltip title={t('common.action.refresh')}>
            <Button type="text" size="small" onClick={refresh} icon={<RefreshIcon aria-hidden />} aria-label={t('common.action.refresh')} />
          </Tooltip>
          {canPurge && (
            <Button danger disabled={busy || total === 0} onClick={() => setConfirm({ kind: 'empty' })}>
              {t('recruit.action.emptyTrash')}
            </Button>
          )}
        </>
      }
      selectionBar={
        canEdit || canPurge ? (
          <SelectionBar count={selectedIds.length} onClear={() => setSelection({ type: 'include', ids: new Set() })}>
            {canEdit && (
              <Button size="small" type="primary" icon={<BatchRestoreIcon aria-hidden />} disabled={busy} onClick={() => setConfirm({ kind: 'restoreBatch' })}>
                {t('recruit.action.restoreBatch')}
              </Button>
            )}
            {canPurge && (
              <Button size="small" danger icon={<DeleteIcon aria-hidden />} disabled={busy} onClick={() => setConfirm({ kind: 'purgeBatch' })}>
                {t('recruit.action.purgeBatch')}
              </Button>
            )}
          </SelectionBar>
        ) : undefined
      }
      filters={
        <>
          <Text variant="body2" color="text.secondary">{t('recruit.label.trashTotal', { count: total })}</Text>
          <FilterInput
            label={t('recruit.filter.searchTrash')}
            value={keyword}
            onChange={(e) => {
              setKeyword(e.target.value)
              setPaginationModel((m) => ({ ...m, page: 0 }))
              setSelection({ type: 'include', ids: new Set() })
            }}
            style={{ width: 200 }}
          />
          <Checkbox
            checked={dupOnly}
            onChange={(e) => {
              setDupOnly(e.target.checked)
              setPaginationModel((m) => ({ ...m, page: 0 }))
              setSelection({ type: 'include', ids: new Set() })
            }}
          >
            <Text variant="body2">{t('recruit.filter.dupOnly')}</Text>
          </Checkbox>
        </>
      }
    >
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', gap: 1 }}>
        {loadFailed && <LoadErrorAlert onRetry={refresh} />}
        <Alert type="warning" style={{ flexShrink: 0 }} title={t(canPurge ? 'recruit.message.trashHintAdmin' : 'recruit.message.trashHint')} />
        <Box sx={{ flex: 1, minHeight: 280 }}>
          <DataTable
            rows={rows}
            columns={columns}
            loading={isLoading}
            rowCount={total}
            paginationMode="server"
            paginationModel={paginationModel}
            onPaginationModelChange={setPaginationModel}
            sortingMode="server"
            sortModel={sortModel}
            onSortModelChange={(model) => { setSortModel(model); setPaginationModel(m => ({ ...m, page: 0 })) }}
            checkboxSelection={canEdit || canPurge}
            rowSelectionModel={selection}
            onRowSelectionModelChange={setSelection}
            rowHeight={56}
            localeText={{ noRowsLabel: t(total === 0 && !keyword && !dupOnly ? 'recruit.message.trashEmpty' : 'recruit.message.trashNoMatch') }}
          />
        </Box>
      </Box>

      {confirmProps && (
        <ConfirmDialog
          open
          title={confirmProps.title}
          message={confirmProps.message}
          confirmText={confirmProps.text}
          confirmColor={confirmProps.danger ? 'error' : 'primary'}
          loading={confirmProps.loading}
          onConfirm={confirmProps.run}
          onCancel={() => setConfirm(null)}
        />
      )}
      <Modal
        open={!!conflict}
        title={conflict?.title}
        width={640}
        onCancel={() => setConflict(null)}
        footer={[<Button key="ok" onClick={() => setConflict(null)}>{t('recruit.action.gotIt')}</Button>]}
      >
        <Text variant="body2">{t('recruit.message.restoreConflictIntro')}</Text>
        <Box component="ul" sx={{ m: 0, mt: 1, pl: 2.5 }}>
          {conflict?.lines.map((line) => <Box component="li" key={line} sx={{ py: 0.5 }}><Text variant="body2">{line}</Text></Box>)}
        </Box>
      </Modal>
    </ListPageShell>
  )
}
