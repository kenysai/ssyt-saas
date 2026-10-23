import { useEffect, useMemo, useRef, useState } from 'react'
import {
  Alert, Box, Button, Chip, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle, IconButton, LinearProgress, List, ListItem, ListItemButton,
  ListItemText, MenuItem, Paper, TextField, ToggleButton, ToggleButtonGroup, Typography,
} from '@mui/material'
import { Close as CloseIcon, DeleteOutlined as RemoveIcon, UploadFile as UploadIcon } from '@mui/icons-material'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { RESERVE_DIRECTIONS, RESERVE_REASONS, batchApi, jobApi, type BatchLog, type Job } from '../api'
import { batchLogText } from '../analysis'
import {
  ADVISED_BATCH_FILES, MAX_BATCH_BYTES, MAX_BATCH_FILES, MAX_FILE_BYTES, RESUME_ACCEPT, directionLabel, errorMessage, formatDateTime, formatFileSize, hasErrorCode, isResumeFile,
  listOf, reasonLabel,
} from '../utils'

interface BatchImportDialogProps {
  onClose: () => void
  onOpenCandidate?: (id: number) => void
  // Which way the dialog opens on: the hiring pipeline (the default) or the talent pool.
  defaultScope?: 'pipeline' | 'pool'
}

export const BATCH_POLL_MS = 800

const LOG_COLOR: Record<BatchLog['level'], string> = {
  // the log is on a dark ground: every colour is one that reads on it
  info: 'grey.300', success: 'success.light', skip: 'warning.light', warn: 'warning.light', error: 'error.light',
}

const fileKey = (f: File) => `${f.name}\u0000${f.size}`

// Imports many resumes into one vacancy (or into the talent pool) at once. The files go up in one request and are processed
// in the background by the server one after another; this dialog polls the progress, shows the log as it grows and,
// when the batch is done, the five best-scored people of it. While the batch runs the dialog cannot be closed by Esc or
// a click outside.
export function BatchImportDialog({ onClose, onOpenCandidate, defaultScope = 'pipeline' }: BatchImportDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [scope, setScope] = useState<'pipeline' | 'pool'>(defaultScope)
  const [jobId, setJobId] = useState('')
  const [reserveReason, setReserveReason] = useState('')
  const [reserveDirection, setReserveDirection] = useState('')
  const [files, setFiles] = useState<File[]>([])
  const [dragOver, setDragOver] = useState(false)
  const [taskId, setTaskId] = useState<string | null>(null)
  const input = useRef<HTMLInputElement>(null)
  const logEnd = useRef<HTMLDivElement>(null)

  const { data: jobsRes } = useQuery({ queryKey: ['jobs', 'open'], queryFn: () => jobApi.list({ status: '招聘中' }) })
  const jobs = listOf<Job>(jobsRes)
  // The first vacancy that is hiring is the default, as in rims.
  useEffect(() => {
    if (!jobId && jobs.length > 0) setJobId(String(jobs[0].id))
  }, [jobs, jobId])

  const progressQuery = useQuery({
    queryKey: ['resume-batch', taskId],
    queryFn: () => batchApi.progress(taskId!),
    enabled: !!taskId,
    // A poll that fails now and then is not the end of the batch; a task the server does not know (expired) is.
    refetchInterval: (q) => (q.state.data?.data?.status === 'done' || hasErrorCode(q.state.error, 'RECRUIT_BATCH_TASK_NOT_FOUND') ? false : BATCH_POLL_MS),
    retry: false,
  })
  const progress = progressQuery.data?.success === true ? progressQuery.data.data : undefined
  const lost = hasErrorCode(progressQuery.error, 'RECRUIT_BATCH_TASK_NOT_FOUND')
  const phase: 'select' | 'running' | 'done' = !taskId ? 'select' : progress?.status === 'done' ? 'done' : 'running'
  const running = phase === 'running' && !lost

  const finished = progress?.status === 'done'
  useEffect(() => {
    if (finished) for (const key of ['candidates', 'jobs', 'project-teams']) queryClient.invalidateQueries({ queryKey: [key] })
  }, [finished, queryClient])

  const logCount = progress?.logs.length ?? 0
  useEffect(() => {
    logEnd.current?.scrollIntoView?.({ block: 'end' })
  }, [logCount])

  const start = useMutation({
    mutationFn: () => {
      const form = new FormData()
      if (scope === 'pool') {
        form.append('to_pool', 'true')
        if (reserveReason) form.append('reserve_reason', reserveReason)
        if (reserveDirection) form.append('reserve_direction', reserveDirection)
      } else {
        form.append('job_id', jobId)
      }
      for (const f of files) form.append('files', f)
      return batchApi.upload(form)
    },
    onSuccess: (res) => setTaskId(res.data.task_id),
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.intake.batch.startFailed'))),
  })

  const totalSize = useMemo(() => files.reduce((s, f) => s + f.size, 0), [files])

  const addFiles = (incoming: File[]) => {
    const resumes = incoming.filter((f) => isResumeFile(f.name))
    if (resumes.length < incoming.length) toast.warning(t('recruit.intake.batch.skippedTypes', { count: incoming.length - resumes.length }))
    setFiles((prev) => {
      // by name and size: the same file picked twice is one
      const map = new Map(prev.map((f) => [fileKey(f), f]))
      for (const f of resumes) map.set(fileKey(f), f)
      return [...map.values()]
    })
  }

  const tooMany = files.length > MAX_BATCH_FILES
  const tooBig = totalSize > MAX_BATCH_BYTES
  const canStart = files.length > 0 && !tooMany && !tooBig && (scope === 'pool' || !!jobId) && !start.isPending
  const percent = progress && progress.total > 0 ? Math.round((progress.done / progress.total) * 100) : 0

  const again = () => { setFiles([]); setTaskId(null) }

  return (
    <Dialog open onClose={running || start.isPending ? undefined : onClose} maxWidth="md" fullWidth>
      <DialogTitle sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
        {t('recruit.intake.batch.title')}
        <IconButton size="small" aria-label={t('common.action.close')} disabled={running || start.isPending} onClick={onClose}><CloseIcon /></IconButton>
      </DialogTitle>
      <DialogContent>
        {phase === 'select' && (
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <Box>
              <Typography variant="caption" color="text.secondary">{t('recruit.intake.batch.scopeLabel')}</Typography>
              <Box>
                <ToggleButtonGroup exclusive size="small" value={scope} onChange={(_, v: 'pipeline' | 'pool' | null) => v && setScope(v)} aria-label={t('recruit.intake.batch.scopeLabel')}>
                  <ToggleButton value="pipeline">{t('recruit.intake.upload.scopePipeline')}</ToggleButton>
                  <ToggleButton value="pool">{t('recruit.intake.upload.scopePool')}</ToggleButton>
                </ToggleButtonGroup>
              </Box>
            </Box>
            {scope === 'pipeline' ? (
              <TextField select required label={t('recruit.intake.batch.targetJob')} value={jobId} onChange={(e) => setJobId(e.target.value)} helperText={t('recruit.intake.batch.targetJobHint')}>
                {jobs.length === 0 && <MenuItem disabled value="">{t('recruit.message.noOpenJob')}</MenuItem>}
                {jobs.map((j) => <MenuItem key={j.id} value={String(j.id)}>{`${j.project_team_name} - ${j.title}`}</MenuItem>)}
              </TextField>
            ) : (
              <>
                <Alert severity="warning">{t('recruit.intake.upload.poolHint')}</Alert>
                <Box sx={{ display: 'flex', gap: 2 }}>
                  <TextField select fullWidth label={t('recruit.field.direction')} value={reserveDirection} onChange={(e) => setReserveDirection(e.target.value)}>
                    <MenuItem value="">{t('recruit.label.directionAny')}</MenuItem>
                    {RESERVE_DIRECTIONS.map((d) => <MenuItem key={d} value={d}>{directionLabel(t, d)}</MenuItem>)}
                  </TextField>
                  <TextField select fullWidth label={t('recruit.field.reserveReason')} value={reserveReason} onChange={(e) => setReserveReason(e.target.value)}>
                    <MenuItem value="">{t('recruit.label.reasonUnset')}</MenuItem>
                    {RESERVE_REASONS.map((r) => <MenuItem key={r} value={r}>{reasonLabel(t, r)}</MenuItem>)}
                  </TextField>
                </Box>
              </>
            )}

            <Paper
              variant="outlined"
              onDragOver={(e) => { e.preventDefault(); setDragOver(true) }}
              onDragLeave={() => setDragOver(false)}
              onDrop={(e) => { e.preventDefault(); setDragOver(false); addFiles(Array.from(e.dataTransfer.files)) }}
              onClick={() => input.current?.click()}
              sx={{ p: 4, textAlign: 'center', cursor: 'pointer', borderStyle: 'dashed', borderColor: dragOver ? 'primary.main' : undefined, bgcolor: dragOver ? 'action.hover' : undefined }}
            >
              <UploadIcon color="primary" sx={{ fontSize: 36 }} />
              <Typography sx={{ fontWeight: 600 }}>{t('recruit.intake.batch.drop')}</Typography>
              <Typography variant="caption" color="text.secondary">{t('recruit.intake.batch.dropHint', { advised: ADVISED_BATCH_FILES, max_mb: MAX_FILE_BYTES >> 20 })}</Typography>
              <input
                ref={input}
                type="file"
                multiple
                hidden
                accept={RESUME_ACCEPT}
                aria-label={t('recruit.intake.batch.fileInput')}
                onClick={(e) => e.stopPropagation()}
                onChange={(e) => { addFiles(Array.from(e.target.files ?? [])); e.target.value = '' }}
              />
            </Paper>

            {files.length > 0 && (
              <>
                <Typography variant="body2">{t('recruit.intake.batch.selected', { count: files.length, size: formatFileSize(totalSize) })}</Typography>
                {files.length > ADVISED_BATCH_FILES && !tooMany && <Alert severity="info">{t('recruit.intake.batch.advised', { count: ADVISED_BATCH_FILES })}</Alert>}
                {tooMany && <Alert severity="error">{t('recruit.message.batchTooManyFiles', { max: MAX_BATCH_FILES })}</Alert>}
                {tooBig && <Alert severity="error">{t('recruit.message.fileTooLarge', { max_mb: MAX_BATCH_BYTES >> 20 })}</Alert>}
                <List dense sx={{ maxHeight: 224, overflow: 'auto', border: 1, borderColor: 'divider', borderRadius: 1, py: 0 }}>
                  {files.map((f) => (
                    <ListItem key={fileKey(f)} disableGutters sx={{ px: 1.5 }} secondaryAction={
                      <IconButton edge="end" size="small" aria-label={`${t('recruit.intake.batch.remove')} ${f.name}`} onClick={() => setFiles((p) => p.filter((x) => x !== f))}><RemoveIcon fontSize="small" /></IconButton>
                    }>
                      <ListItemText primary={f.name} secondary={formatFileSize(f.size)} slotProps={{ primary: { noWrap: true } }} />
                    </ListItem>
                  ))}
                </List>
              </>
            )}
            <Typography variant="caption" color="text.secondary">{t('recruit.intake.batch.dedupHint')}</Typography>
          </Box>
        )}

        {phase !== 'select' && (
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            {progressQuery.isError && !lost && <Alert severity="warning">{t('recruit.intake.batch.pollFailed')}</Alert>}
            {lost && <Alert severity="error">{errorMessage(t, progressQuery.error, t('recruit.message.batchTaskNotFound'))}</Alert>}
            {progress && (
              <>
                <Typography variant="body2" color="text.secondary">
                  {phase === 'done'
                    ? t('recruit.intake.batch.doneSummary', { total: progress.total, operator: progress.operator })
                    : t('recruit.intake.batch.runningSummary', { operator: progress.operator })}
                </Typography>
                <Paper variant="outlined" sx={{ p: 2 }}>
                  <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 1 }}>
                    <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                      {phase === 'running' && <CircularProgress size={14} aria-hidden />}
                      <Typography variant="body2" sx={{ fontWeight: 600 }}>{t(phase === 'done' ? 'recruit.intake.batch.finished' : 'recruit.intake.batch.pipelineRunning')}</Typography>
                    </Box>
                    <Typography variant="h6">{percent}%</Typography>
                  </Box>
                  <LinearProgress variant="determinate" value={percent} aria-label={t('recruit.intake.progress.bar')} />
                  <Box sx={{ display: 'flex', justifyContent: 'space-between', mt: 1 }}>
                    <Typography variant="caption">{t('recruit.intake.batch.doneOf', { done: progress.done, total: progress.total })}</Typography>
                    {phase === 'running' && progress.current_file && <Typography variant="caption" noWrap sx={{ ml: 2, maxWidth: '60%' }}>{t('recruit.intake.batch.current', { file: progress.current_file })}</Typography>}
                  </Box>
                  <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 1, mt: 1.5, textAlign: 'center' }}>
                    {([['success', progress.success_count, 'success.main'], ['dup', progress.dup_count, 'warning.main'], ['fail', progress.fail_count, 'error.main']] as const).map(([k, n, color]) => (
                      <Box key={k} sx={{ bgcolor: 'action.hover', borderRadius: 1, py: 1 }}>
                        <Typography variant="h5" sx={{ color }} data-testid={`batch-${k}`}>{n}</Typography>
                        <Typography variant="caption" color="text.secondary">{t(`recruit.intake.batch.stat.${k}`)}</Typography>
                      </Box>
                    ))}
                  </Box>
                </Paper>

                <Box>
                  <Box sx={{ display: 'flex', justifyContent: 'space-between' }}>
                    <Typography variant="caption" color="text.secondary">{t('recruit.intake.batch.logTitle')}</Typography>
                    <Typography variant="caption" color="text.secondary">{t('recruit.intake.batch.logRecent')}</Typography>
                  </Box>
                  <Box role="log" aria-label={t('recruit.intake.batch.logTitle')} sx={{ mt: 0.5, p: 1.5, height: phase === 'running' ? 260 : 160, overflow: 'auto', bgcolor: 'grey.900', borderRadius: 1, fontFamily: 'monospace', fontSize: 12, lineHeight: 1.7 }}>
                    {progress.logs.map((l, i) => (
                      <Box key={i} sx={{ color: LOG_COLOR[l.level] ?? 'grey.400' }} data-level={l.level}>
                        <Box component="span" sx={{ color: 'grey.500', mr: 1 }}>{formatDateTime(l.at).slice(11)}</Box>{batchLogText(t, l)}
                      </Box>
                    ))}
                    <div ref={logEnd} />
                  </Box>
                </Box>

                {phase === 'done' && (
                  <Box>
                    <Typography variant="subtitle2" sx={{ mb: 1 }}>{t('recruit.intake.batch.topTitle')}</Typography>
                    {progress.top_candidates.length === 0 ? (
                      <Typography variant="body2" color="text.secondary" align="center">{t('recruit.intake.batch.topEmpty')}</Typography>
                    ) : (
                      <List disablePadding sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
                        {progress.top_candidates.map((c, i) => (
                          <Paper key={c.candidate_id} variant="outlined">
                            <ListItemButton onClick={() => onOpenCandidate?.(c.candidate_id)} aria-label={t('recruit.intake.batch.openCandidate', { name: c.name })}>
                              <Chip size="small" label={i + 1} color={i === 0 ? 'warning' : 'default'} sx={{ mr: 1.5 }} />
                              <ListItemText
                                primary={<Box sx={{ display: 'flex', gap: 1, alignItems: 'center' }}>{c.name}<Chip size="small" variant="outlined" label={t('recruit.intake.batch.score', { score: c.score })} /></Box>}
                                secondary={
                                  <>
                                    {[c.job_title ?? t('recruit.label.pool'), c.phone].join(' · ')}
                                    {c.advantages.length > 0 && <Box component="span" sx={{ display: 'flex', gap: 0.5, flexWrap: 'wrap', mt: 0.5 }}>{c.advantages.map((a, k) => <Chip key={k} size="small" label={a} />)}</Box>}
                                  </>
                                }
                                slotProps={{ secondary: { component: 'div' } }}
                              />
                            </ListItemButton>
                          </Paper>
                        ))}
                      </List>
                    )}
                  </Box>
                )}
              </>
            )}
            {!progress && !progressQuery.isError && <Box sx={{ display: 'flex', justifyContent: 'center', p: 4 }}><CircularProgress /></Box>}
          </Box>
        )}
      </DialogContent>
      <DialogActions>
        {phase === 'select' && (
          <>
            <Button onClick={onClose} disabled={start.isPending}>{t('common.action.cancel')}</Button>
            <Button variant="contained" disabled={!canStart} onClick={() => start.mutate()}>
              {t(scope === 'pool' ? 'recruit.intake.batch.startPool' : 'recruit.intake.batch.start')}
            </Button>
          </>
        )}
        {phase !== 'select' && (phase === 'done' || lost) && (
          <>
            <Button onClick={again}>{t('recruit.intake.batch.again')}</Button>
            <Button variant="contained" onClick={onClose}>{t('recruit.intake.upload.done')}</Button>
          </>
        )}
      </DialogActions>
    </Dialog>
  )
}
