import { useEffect, useRef, useState } from 'react'
import {
  Box,
  Button,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  Typography,
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  LinearProgress,
  Table,
  TableHead,
  TableRow,
  TableCell,
  TableBody,
  Chip,
  Alert,
} from '@mui/material'
import { UploadFile as UploadFileIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import { candidateApi, type BatchImportTask, type Job } from '../api'
import { useToast } from '@/components'

interface BatchUploadDialogProps {
  open: boolean
  onClose: () => void
  jobs: Job[]
  onDone: () => void
}

// Batch resume upload dialog: pick a job + multiple files, kick off
// candidateApi.batchUpload, then poll candidateApi.getBatchProgress every 2s
// until the task reaches done/error. Distinct from the shared ImportDialog
// component (which models a client-parsed CSV preview + one-shot submit) -
// this is a server-side async task with polled progress, a different shape.
export function BatchUploadDialog({ open, onClose, jobs, onDone }: BatchUploadDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const [jobId, setJobId] = useState('')
  const [files, setFiles] = useState<File[]>([])
  const [submitting, setSubmitting] = useState(false)
  const [task, setTask] = useState<BatchImportTask | null>(null)
  const fileInputRef = useRef<HTMLInputElement>(null)
  const pollRef = useRef<ReturnType<typeof setInterval> | null>(null)

  const stopPolling = () => {
    if (pollRef.current) {
      clearInterval(pollRef.current)
      pollRef.current = null
    }
  }

  useEffect(() => stopPolling, [])

  const reset = () => {
    stopPolling()
    setJobId('')
    setFiles([])
    setTask(null)
    setSubmitting(false)
    if (fileInputRef.current) fileInputRef.current.value = ''
  }

  const handleClose = () => {
    if (task && task.status !== 'done' && task.status !== 'error') {
      onDone()
    }
    reset()
    onClose()
  }

  const handleSubmit = async () => {
    if (!jobId) {
      toast.error(t('hr.candidate.batchUpload.jobRequired'))
      return
    }
    if (files.length === 0) {
      toast.error(t('hr.candidate.batchUpload.filesRequired'))
      return
    }
    setSubmitting(true)
    try {
      const res = await candidateApi.batchUpload(Number(jobId), files)
      if (res.success && res.data) {
        const taskId = res.data.task_id
        pollRef.current = setInterval(async () => {
          const progress = await candidateApi.getBatchProgress(taskId)
          if (progress.success && progress.data) {
            setTask(progress.data)
            if (progress.data.status === 'done' || progress.data.status === 'error') {
              stopPolling()
              onDone()
            }
          }
        }, 2000)
      } else {
        toast.error(res.error?.message || t('hr.candidate.batchUpload.startFailed'))
      }
    } catch {
      toast.error(t('hr.candidate.batchUpload.startFailed'))
    } finally {
      setSubmitting(false)
    }
  }

  const running = task && task.status !== 'done' && task.status !== 'error'

  return (
    <Dialog open={open} onClose={handleClose} maxWidth="sm" fullWidth>
      <DialogTitle>{t('hr.candidate.batchUpload.title')}</DialogTitle>
      <DialogContent>
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Typography variant="body2" color="text.secondary">
            {t('hr.candidate.batchUpload.hint')}
          </Typography>

          <FormControl size="small" fullWidth disabled={!!task}>
            <InputLabel>{t('hr.candidate.batchUpload.targetJob')}</InputLabel>
            <Select value={jobId} label={t('hr.candidate.batchUpload.targetJob')} onChange={(e) => setJobId(e.target.value)}>
              {jobs.map((job) => (
                <MenuItem key={job.id} value={job.id}>{job.title}</MenuItem>
              ))}
            </Select>
          </FormControl>

          <Box>
            <input
              type="file"
              multiple
              accept=".pdf,.doc,.docx"
              ref={fileInputRef}
              style={{ display: 'none' }}
              onChange={(e) => setFiles(Array.from(e.target.files || []))}
              disabled={!!task}
            />
            <Button
              variant="outlined"
              startIcon={<UploadFileIcon />}
              onClick={() => fileInputRef.current?.click()}
              disabled={!!task}
            >
              {t('hr.candidate.batchUpload.selectFiles')}
            </Button>
            {files.length > 0 && (
              <Typography variant="body2" sx={{ mt: 1 }}>
                {t('hr.candidate.batchUpload.filesSelected', { count: files.length })}
              </Typography>
            )}
          </Box>

          {task && (
            <Box>
              <Box sx={{ display: 'flex', justifyContent: 'space-between', mb: 0.5 }}>
                <Typography variant="body2">{t('hr.candidate.batchUpload.progress', { done: task.done, total: task.total })}</Typography>
                <Typography variant="body2" color="text.secondary">{task.current_file}</Typography>
              </Box>
              <LinearProgress
                variant="determinate"
                value={task.total > 0 ? (task.done / task.total) * 100 : 0}
                color={task.status === 'error' ? 'error' : 'primary'}
              />
              {task.logs?.length > 0 && (
                <Box sx={{ mt: 1, maxHeight: 120, overflowY: 'auto', bgcolor: 'action.hover', borderRadius: 1, p: 1 }}>
                  {task.logs.map((log, i) => (
                    <Typography key={i} variant="caption" component="div" color="text.secondary">{log}</Typography>
                  ))}
                </Box>
              )}
            </Box>
          )}

          {task && (task.status === 'done' || task.status === 'error') && (
            <>
              <Alert severity={task.status === 'error' ? 'warning' : 'success'}>
                {t('hr.candidate.batchUpload.resultSummary', {
                  success: task.success_count,
                  dup: task.dup_count,
                  fail: task.fail_count,
                })}
              </Alert>
              {task.results?.length > 0 && (
                <Table size="small">
                  <TableHead>
                    <TableRow>
                      <TableCell>{t('hr.candidate.batchUpload.col.name')}</TableCell>
                      <TableCell>{t('hr.candidate.batchUpload.col.score')}</TableCell>
                      <TableCell>{t('hr.candidate.batchUpload.col.advantages')}</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {task.results.map((r, i) => (
                      <TableRow key={i}>
                        <TableCell>{r.name}</TableCell>
                        <TableCell>{r.score}</TableCell>
                        <TableCell>
                          <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                            {r.advantages?.map((adv, j) => (
                              <Chip key={j} label={adv} size="small" />
                            ))}
                          </Box>
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              )}
            </>
          )}
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={handleClose}>{t('common.action.close')}</Button>
        {!task && (
          <Button variant="contained" onClick={handleSubmit} disabled={submitting || !!running}>
            {submitting ? t('hr.candidate.batchUpload.submitting') : t('hr.candidate.batchUpload.submit')}
          </Button>
        )}
      </DialogActions>
    </Dialog>
  )
}
