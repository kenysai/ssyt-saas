import { Box, Chip, IconButton, Table, TableBody, TableCell, TableHead, TableRow, Tooltip, Typography } from '@mui/material'
import { Delete as DeleteIcon, Edit as EditIcon, ManageSearch as BrowseIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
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

// The imported files of the library, one row each: what they hold, how long they are kept and which of their columns
// the recruiters see on a duplicate hit.
export function ArchiveBatchList({ batches, canManage, activeBatchId, onBrowse, onEdit, onDelete }: ArchiveBatchListProps) {
  const { t } = useTranslation()
  if (batches.length === 0) return <Typography variant="body2" color="text.secondary">{t('recruit.archiveLib.batch.none')}</Typography>
  return (
    <Table size="small" aria-label={t('recruit.archiveLib.batch.title')}>
      <TableHead>
        <TableRow>
          <TableCell>{t('recruit.archiveLib.batch.file')}</TableCell>
          <TableCell align="right">{t('recruit.archiveLib.batch.rows')}</TableCell>
          <TableCell>{t('recruit.archiveLib.batch.importedAt')}</TableCell>
          <TableCell>{t('recruit.archiveLib.batch.importedBy')}</TableCell>
          <TableCell>{t('recruit.archiveLib.retention.label')}</TableCell>
          <TableCell>{t('recruit.archiveLib.batch.publicColumns')}</TableCell>
          <TableCell align="right">{t('common.label.actions')}</TableCell>
        </TableRow>
      </TableHead>
      <TableBody>
        {batches.map((b) => (
          <TableRow key={b.batch_id} selected={b.batch_id === activeBatchId} data-testid="archive-batch">
            <TableCell sx={{ maxWidth: 260 }}>
              <Typography variant="body2" noWrap title={b.filename}>{b.filename || t('recruit.archiveLib.batch.unnamed')}</Typography>
            </TableCell>
            <TableCell align="right">{b.row_count}</TableCell>
            <TableCell>{formatDateTime(b.imported_at)}</TableCell>
            <TableCell>{b.imported_by_name || '—'}</TableCell>
            <TableCell>
              {b.expired ? <Chip size="small" color="error" label={retentionText(t, b)} /> : retentionText(t, b)}
            </TableCell>
            <TableCell>
              {b.public_fields.length === 0 ? (
                <Chip size="small" variant="outlined" label={t('recruit.archiveLib.batch.nonePublic')} />
              ) : (
                <Tooltip title={b.public_fields.join('、')}>
                  <Chip size="small" color="warning" variant="outlined" label={t('recruit.archiveLib.batch.somePublic', { count: b.public_fields.length, total: b.headers.length })} />
                </Tooltip>
              )}
            </TableCell>
            <TableCell align="right">
              <Box sx={{ whiteSpace: 'nowrap' }}>
                <Tooltip title={t('recruit.archiveLib.batch.browse')}>
                  <span>
                    <IconButton size="small" disabled={b.expired} aria-label={`${t('recruit.archiveLib.batch.browse')} ${b.filename}`} onClick={() => onBrowse(b.batch_id)}><BrowseIcon fontSize="small" /></IconButton>
                  </span>
                </Tooltip>
                {canManage && (
                  <>
                    <Tooltip title={t('recruit.archiveLib.batch.edit')}>
                      <IconButton size="small" aria-label={`${t('recruit.archiveLib.batch.edit')} ${b.filename}`} onClick={() => onEdit(b)}><EditIcon fontSize="small" /></IconButton>
                    </Tooltip>
                    <Tooltip title={t('common.action.delete')}>
                      <IconButton size="small" color="error" aria-label={`${t('common.action.delete')} ${b.filename}`} onClick={() => onDelete(b)}><DeleteIcon fontSize="small" /></IconButton>
                    </Tooltip>
                  </>
                )}
              </Box>
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
