import { useState } from 'react'
import {
  Alert, Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, IconButton, MenuItem, Paper, Table, TableBody, TableCell, TableHead, TableRow, TextField, Typography,
} from '@mui/material'
import { Close as CloseIcon, UploadFile as UploadIcon } from '@mui/icons-material'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast, InfoHint } from '@/components'
import { ARCHIVE_MAX_BYTES, archiveApi, type ArchiveImportResult } from '../api'
import { DEFAULT_RETENTION, RETENTION_OPTIONS, archiveFileTooBig, isArchiveFile, retentionDays, type RetentionKey } from '../archiveUtils'
import { errorMessage } from '../utils'
import { ArchivePublicFields } from './ArchivePublicFields'

interface ArchiveImportDialogProps {
  onClose: () => void
}

// Imports a sheet of old resume records (.xlsx or .csv) into the library, then lets the importer choose which of its
// columns the recruiters see on a duplicate hit. The batch is stored at once with no column opened, so closing the
// dialog at the result leaves the safe default.
export function ArchiveImportDialog({ onClose }: ArchiveImportDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [file, setFile] = useState<File | null>(null)
  const [retention, setRetention] = useState<RetentionKey>(DEFAULT_RETENTION)
  const [result, setResult] = useState<ArchiveImportResult | null>(null)
  const [pub, setPub] = useState<string[]>([])

  const refresh = () => queryClient.invalidateQueries({ queryKey: ['resume-archive'] })

  const importing = useMutation({
    mutationFn: () => archiveApi.import(file!, retentionDays(retention)),
    onSuccess: (res) => {
      setResult(res.data)
      refresh()
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.archiveLib.import.failed'))),
  })

  const saving = useMutation({
    mutationFn: () => archiveApi.updateBatch(result!.batch_id, { public_fields: pub }),
    onSuccess: () => {
      refresh()
      toast.success(t('recruit.archiveLib.public.saved'))
      onClose()
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.archiveLib.public.saveFailed'))),
  })

  const pick = (f: File | null) => {
    if (!f) return
    if (!isArchiveFile(f.name)) return toast.error(t('recruit.message.archiveFileType'))
    if (archiveFileTooBig(f)) return toast.error(t('recruit.message.fileTooLarge', { max_mb: ARCHIVE_MAX_BYTES >> 20 }))
    setFile(f)
  }

  const busy = importing.isPending || saving.isPending

  return (
    <Dialog open onClose={busy ? undefined : onClose} maxWidth="md" fullWidth>
      <DialogTitle sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
        <Box sx={{ display: 'flex', alignItems: 'center' }}>
          {t(result ? 'recruit.archiveLib.import.resultTitle' : 'recruit.archiveLib.import.title')}
          <InfoHint title={t('recruit.archiveLib.import.hint', { max_mb: ARCHIVE_MAX_BYTES >> 20 })} />
        </Box>
        <IconButton size="small" aria-label={t('common.action.close')} disabled={busy} onClick={onClose}><CloseIcon /></IconButton>
      </DialogTitle>
      <DialogContent>
        {!result ? (
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <Paper variant="outlined" sx={{ p: 2, display: 'flex', alignItems: 'center', gap: 2, borderStyle: 'dashed' }}>
              <UploadIcon color="primary" />
              <Box sx={{ flex: 1, minWidth: 0 }}>
                <Typography variant="body2" sx={{ fontWeight: 600 }} noWrap>{file ? file.name : t('recruit.archiveLib.import.chooseFile')}</Typography>
                <Typography variant="caption" color="text.secondary">{t('recruit.archiveLib.import.fileHint')}</Typography>
              </Box>
              {file && <Button size="small" color="error" disabled={busy} onClick={() => setFile(null)}>{t('recruit.intake.upload.clearFile')}</Button>}
              <Button component="label" variant="outlined" size="small" disabled={busy}>
                {t('recruit.intake.upload.pick')}
                <input type="file" hidden accept=".xlsx,.csv" aria-label={t('recruit.archiveLib.import.fileInput')} onChange={(e) => { const f = e.target.files?.[0] ?? null; e.target.value = ''; pick(f) }} />
              </Button>
            </Paper>
            <TextField select label={t('recruit.archiveLib.retention.label')} value={retention} onChange={(e) => setRetention(e.target.value as RetentionKey)} helperText={t('recruit.archiveLib.retention.hint')} disabled={busy}>
              {RETENTION_OPTIONS.map((o) => <MenuItem key={o.key} value={o.key}>{t(`recruit.archiveLib.retention.option.${o.key}`)}</MenuItem>)}
            </TextField>
          </Box>
        ) : (
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <Alert severity="success">
              <Typography variant="body2" sx={{ fontWeight: 600 }}>{t('recruit.archiveLib.import.done', { imported: result.imported, skipped: result.skipped_no_phone })}</Typography>
              {result.truncated_cells > 0 && <Typography variant="body2">{t('recruit.archiveLib.import.truncated', { count: result.truncated_cells })}</Typography>}
              {result.purged_batches > 0 && <Typography variant="body2">{t('recruit.archiveLib.import.purged', { count: result.purged_batches })}</Typography>}
            </Alert>
            <Table size="small">
              <TableHead>
                <TableRow>
                  <TableCell>{t('recruit.archiveLib.import.sheet')}</TableCell>
                  <TableCell align="right">{t('recruit.archiveLib.import.imported')}</TableCell>
                  <TableCell align="right">{t('recruit.archiveLib.import.skipped')}</TableCell>
                  <TableCell>{t('recruit.archiveLib.import.note')}</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {result.sheets.map((s) => (
                  <TableRow key={s.sheet}>
                    <TableCell>{s.sheet}</TableCell>
                    <TableCell align="right">{s.imported}</TableCell>
                    <TableCell align="right">{s.skipped_no_phone}</TableCell>
                    <TableCell>{s.note ? t(`recruit.archiveLib.import.sheetNote.${s.note}`, { defaultValue: s.note }) : ''}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            <Alert severity="warning" icon={false}>{t('recruit.archiveLib.import.publicIntro')}</Alert>
            <ArchivePublicFields headers={result.headers} value={pub} onChange={setPub} disabled={saving.isPending} />
          </Box>
        )}
      </DialogContent>
      <DialogActions>
        {!result ? (
          <>
            <Button onClick={onClose} disabled={busy}>{t('common.action.cancel')}</Button>
            <Button variant="contained" disabled={!file || busy} onClick={() => importing.mutate()}>
              {t(importing.isPending ? 'recruit.archiveLib.import.working' : 'recruit.archiveLib.import.start')}
            </Button>
          </>
        ) : (
          <>
            <Button onClick={onClose} disabled={busy}>{t('recruit.archiveLib.public.later')}</Button>
            <Button variant="contained" disabled={busy || pub.length === 0} onClick={() => saving.mutate()}>{t('recruit.archiveLib.public.save')}</Button>
          </>
        )}
      </DialogActions>
    </Dialog>
  )
}
