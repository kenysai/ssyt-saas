import { Box, Chip, IconButton, Tooltip, Typography } from '@mui/material'
import type { HTMLAttributes } from 'react'
import { Delete as DeleteIcon, Edit as EditIcon, ManageSearch as BrowseIcon } from '@mui/icons-material'
import { Table } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { useTranslation } from 'react-i18next'
import { Text } from '@/ui'
import type { ArchiveBatch } from '../api'
import { retentionText } from '../archiveUtils'
import { formatDateTime } from '../utils'

interface ArchiveBatchListProps {
  batches: ArchiveBatch[]
  canManage: boolean // recruit:archive: change the columns shown to recruiters and the retention, delete
  activeBatchId: string
  onBrowse: (batchId: string) => void
  onEdit: (batch: ArchiveBatch) => void
  onDelete: (batch: ArchiveBatch) => void
}

// antd takes a row's extra attributes as plain props; the unit and e2e tests find a batch row by this id.
const rowAttributes = { 'data-testid': 'archive-batch' } as HTMLAttributes<HTMLElement>

// The imported files of the library, one row each: what they hold, how long they are kept and which of their columns
// the recruiters see on a duplicate hit.
export function ArchiveBatchList({ batches, canManage, activeBatchId, onBrowse, onEdit, onDelete }: ArchiveBatchListProps) {
  const { t } = useTranslation()
  if (batches.length === 0) return <Typography variant="body2" color="text.secondary">{t('recruit.archiveLib.batch.none')}</Typography>

  const columns: ColumnsType<ArchiveBatch> = [
    {
      title: t('recruit.archiveLib.batch.file'),
      dataIndex: 'filename',
      width: 260,
      onCell: () => ({ style: { maxWidth: 260 } }),
      render: (filename: string) => (
        <Text variant="body2" component="span" noWrap title={filename}>
          {filename || t('recruit.archiveLib.batch.unnamed')}
        </Text>
      ),
    },
    { title: t('recruit.archiveLib.batch.rows'), dataIndex: 'row_count', width: 80, align: 'right' },
    { title: t('recruit.archiveLib.batch.importedAt'), dataIndex: 'imported_at', width: 170, render: (importedAt: string) => formatDateTime(importedAt) },
    { title: t('recruit.archiveLib.batch.importedBy'), dataIndex: 'imported_by_name', width: 120, render: (name: string | null) => name || '—' },
    {
      title: t('recruit.archiveLib.retention.label'),
      key: 'retention',
      width: 150,
      render: (_value, batch) =>
        batch.expired ? <Chip size="small" color="error" label={retentionText(t, batch)} /> : retentionText(t, batch),
    },
    {
      title: t('recruit.archiveLib.batch.publicColumns'),
      key: 'public_fields',
      render: (_value, batch) =>
        batch.public_fields.length === 0 ? (
          <Chip size="small" variant="outlined" label={t('recruit.archiveLib.batch.nonePublic')} />
        ) : (
          <Tooltip title={batch.public_fields.join('、')}>
            <Chip size="small" color="warning" variant="outlined" label={t('recruit.archiveLib.batch.somePublic', { count: batch.public_fields.length, total: batch.headers.length })} />
          </Tooltip>
        ),
    },
    {
      title: t('common.label.actions'),
      key: 'actions',
      align: 'right',
      render: (_value, batch) => (
        <Box sx={{ whiteSpace: 'nowrap' }}>
          <Tooltip title={t('recruit.archiveLib.batch.browse')}>
            <span>
              <IconButton size="small" disabled={batch.expired} aria-label={`${t('recruit.archiveLib.batch.browse')} ${batch.filename}`} onClick={() => onBrowse(batch.batch_id)}><BrowseIcon fontSize="small" /></IconButton>
            </span>
          </Tooltip>
          {canManage && (
            <>
              <Tooltip title={t('recruit.archiveLib.batch.edit')}>
                <IconButton size="small" aria-label={`${t('recruit.archiveLib.batch.edit')} ${batch.filename}`} onClick={() => onEdit(batch)}><EditIcon fontSize="small" /></IconButton>
              </Tooltip>
              <Tooltip title={t('common.action.delete')}>
                <IconButton size="small" color="error" aria-label={`${t('common.action.delete')} ${batch.filename}`} onClick={() => onDelete(batch)}><DeleteIcon fontSize="small" /></IconButton>
              </Tooltip>
            </>
          )}
        </Box>
      ),
    },
  ]

  return (
    <Table
      size="small"
      pagination={false}
      rowKey="batch_id"
      dataSource={batches}
      columns={columns}
      rowClassName={(batch) => (batch.batch_id === activeBatchId ? 'ant-table-row-selected' : '')}
      onRow={() => rowAttributes}
    />
  )
}
