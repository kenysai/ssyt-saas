import { useState, type ReactNode } from 'react'
import {
  Box,
  Button,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  Typography,
  Alert,
  Table,
  TableHead,
  TableRow,
  TableCell,
  TableBody,
  TablePagination,
  FormControlLabel,
  Checkbox,
} from '@mui/material'
import { Upload as UploadIcon, Download as DownloadIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import { downloadSampleFile, type SampleColumn } from '@/utils/importFile'
import { importRowErrorMessage } from '@/utils/apiError'

export interface ImportResultRowBase {
  action: 'created' | 'updated' | 'skipped' | 'error'
  error?: string
  error_code?: string
  error_details?: Record<string, unknown> | null
}

export interface ImportResultBase<RR extends ImportResultRowBase> {
  total: number
  created: number
  updated: number
  skipped: number
  errors: number
  rows: RR[]
}

export interface ImportPreviewColumn<T> {
  header: string
  width?: number
  render: (row: T, index: number) => ReactNode
}

export interface ImportResultColumn<RR> {
  header: string
  render: (row: RR) => ReactNode
}

interface ImportDialogProps<T, RR extends ImportResultRowBase> {
  open: boolean
  onClose: () => void
  title: string
  hint: string
  fileName: string
  onSelectFile: (file: File) => void
  rows: T[]
  previewColumns: ImportPreviewColumn<T>[]
  overwrite: boolean
  onOverwriteChange: (v: boolean) => void
  overwriteLabel: string
  result: ImportResultBase<RR> | null
  resultColumns: ImportResultColumn<RR>[]
  loading: boolean
  onSubmit: () => void
  sampleFileName: string
  sampleColumns: SampleColumn[]
  sampleExampleRow?: string[]
  // Optional: per-row warnings. Rows with a non-empty result get a warning background;
  // when any row has warnings, warningHint is shown as a top alert.
  rowWarning?: (row: T, index: number) => string[]
  warningHint?: string
  // Optional: paginate the preview table (for large imports). Omit to show all rows.
  pageSize?: number
}

// Shared batch-import dialog: file picker -> editable preview table -> submit -> per-row result table.
// Used by the "数据字典" entities (departments/positions/tech-stacks/asset-categories/clients) and projects.
export function ImportDialog<T, RR extends ImportResultRowBase>({
  open,
  onClose,
  title,
  hint,
  fileName,
  onSelectFile,
  rows,
  previewColumns,
  overwrite,
  onOverwriteChange,
  overwriteLabel,
  result,
  resultColumns,
  loading,
  onSubmit,
  sampleFileName,
  sampleColumns,
  sampleExampleRow,
  rowWarning,
  warningHint,
  pageSize,
}: ImportDialogProps<T, RR>) {
  const { t } = useTranslation()
  const inputId = 'import-dialog-file-input'
  const [page, setPage] = useState(0)

  const paginated = pageSize ? rows.slice(page * pageSize, (page + 1) * pageSize) : rows
  const pageOffset = pageSize ? page * pageSize : 0
  const hasWarnings = rowWarning ? rows.some((r, i) => rowWarning(r, i).length > 0) : false

  return (
    <Dialog open={open} onClose={onClose} maxWidth="md" fullWidth>
      <DialogTitle>{title}</DialogTitle>
      <DialogContent>
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Typography variant="body2" color="text.secondary">
            {hint}
          </Typography>

          <Box sx={{ display: 'flex', alignItems: 'center', gap: 2, flexWrap: 'wrap' }}>
            <input
              id={inputId}
              type="file"
              accept=".csv,.xlsx,.xls"
              style={{ display: 'none' }}
              onChange={(e) => {
                const f = e.target.files?.[0]
                if (f) onSelectFile(f)
                e.target.value = ''
              }}
            />
            <label htmlFor={inputId}>
              <Button variant="outlined" component="span" startIcon={<UploadIcon />}>
                {t('importDialog.selectFile')}
              </Button>
            </label>
            <Button
              variant="text"
              startIcon={<DownloadIcon />}
              onClick={() => downloadSampleFile(sampleFileName, sampleColumns, sampleExampleRow)}
            >
              {t('importDialog.downloadSample')}
            </Button>
            {fileName && (
              <Typography variant="body2">
                {t('importDialog.fileSelected', { name: fileName, count: rows.length })}
              </Typography>
            )}
          </Box>

          {rows.length > 0 && !result && hasWarnings && warningHint && (
            <Alert severity="warning">{warningHint}</Alert>
          )}

          {rows.length > 0 && !result && (
            <Box>
              <Box sx={{ overflowX: 'auto' }}>
                <Table size="small" sx={{ tableLayout: 'fixed' }}>
                  <TableHead>
                    <TableRow>
                      <TableCell width={36}>#</TableCell>
                      {previewColumns.map((col) => (
                        <TableCell key={col.header} width={col.width}>{col.header}</TableCell>
                      ))}
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {paginated.map((row, idx) => {
                      const i = pageOffset + idx
                      const warns = rowWarning ? rowWarning(row, i) : []
                      return (
                        <TableRow key={i} sx={warns.length ? { bgcolor: 'warning.50' } : {}}>
                          <TableCell>{i + 1}</TableCell>
                          {previewColumns.map((col) => (
                            <TableCell key={col.header}>{col.render(row, i)}</TableCell>
                          ))}
                        </TableRow>
                      )
                    })}
                  </TableBody>
                </Table>
              </Box>
              {pageSize && rows.length > pageSize && (
                <TablePagination
                  component="div"
                  count={rows.length}
                  page={page}
                  onPageChange={(_, p) => setPage(p)}
                  rowsPerPage={pageSize}
                  rowsPerPageOptions={[pageSize]}
                />
              )}
            </Box>
          )}

          {rows.length > 0 && !result && (
            <FormControlLabel
              control={<Checkbox checked={overwrite} onChange={(e) => onOverwriteChange(e.target.checked)} />}
              label={overwriteLabel}
            />
          )}

          {result && (
            <Alert severity={result.errors > 0 ? 'warning' : 'success'}>
              {t('importDialog.resultSummary', {
                created: result.created,
                updated: result.updated,
                skipped: result.skipped,
                errors: result.errors,
              })}
            </Alert>
          )}

          {result && result.rows.length > 0 && (
            <Table size="small">
              <TableHead>
                <TableRow>
                  {resultColumns.map((col) => (
                    <TableCell key={col.header}>{col.header}</TableCell>
                  ))}
                  <TableCell>{t('importDialog.resultColumn')}</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {result.rows.map((r, i) => (
                  <TableRow key={i}>
                    {resultColumns.map((col) => (
                      <TableCell key={col.header}>{col.render(r)}</TableCell>
                    ))}
                    <TableCell sx={{
                      color: r.action === 'created' ? 'success.main' : r.action === 'updated' ? 'info.main' : r.action === 'error' ? 'error.main' : 'text.secondary',
                    }}>
                      {r.action === 'created' ? t('importDialog.rowAction.created')
                        : r.action === 'updated' ? t('importDialog.rowAction.updated')
                        : r.action === 'skipped' ? t('importDialog.rowAction.skipped')
                        : importRowErrorMessage(r, t('importDialog.rowAction.error'))}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>{t('common.action.close')}</Button>
        {!result && (
          <Button variant="contained" onClick={onSubmit} disabled={loading || rows.length === 0}>
            {loading ? t('importDialog.importing') : t('importDialog.submitButton', { count: rows.length })}
          </Button>
        )}
      </DialogActions>
    </Dialog>
  )
}
