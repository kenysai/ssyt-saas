import { useState } from 'react'
import {
  Alert, Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, IconButton, Link, MenuItem, Paper, TextField, ToggleButton, ToggleButtonGroup, Typography,
} from '@mui/material'
import { Close as CloseIcon, UploadFile as UploadIcon } from '@mui/icons-material'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, InfoHint, useToast } from '@/components'
import {
  RESERVE_DIRECTIONS, RESERVE_REASONS, SOURCES, candidateApi, jobApi, type ArchiveRecord, type IntakeEvent, type Job, type TrashDuplicate,
} from '../api'
import { useIntakeStream } from '../useIntakeStream'
import { MAX_FILE_BYTES, RESUME_ACCEPT, directionLabel, errorMessage, formatDateTime, isResumeFile, listOf, reasonLabel, sourceLabel } from '../utils'
import { ArchiveHitCards } from './ArchiveHitCards'
import { StreamProgress } from './StreamProgress'

interface ResumeUploadDialogProps {
  onClose: () => void
  // The manual form (M1): a link inside this dialog.
  onManual?: () => void
  onOpenCandidate?: (id: number) => void
  // Which way the dialog opens on: the hiring pipeline (the default) or the talent pool.
  defaultScope?: 'pipeline' | 'pool'
}

// The note a talent-pool candidate is activated with when the duplicate check finds them (stored on the timeline).
const POOL_HIT_NOTE = '查重命中储备人才库，直接激活'

// A resume whose person is already in the recycle bin: keep the new record, or switch to the old one (whose
// interviews and history come back). The new one is moved to the bin first: restoring checks that the phone number is
// free of any candidate that is in.
function TrashDuplicateNotice({ saved, old, onResolved }: { saved: IntakeEvent; old: TrashDuplicate; onResolved: () => void }) {
  const { t } = useTranslation()
  const toast = useToast()
  const [asking, setAsking] = useState(false)
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<'kept' | 'switched' | null>(null)

  const switchToOld = async () => {
    setBusy(true)
    try {
      await candidateApi.remove(saved.candidate_id!)
      await candidateApi.restore(old.id)
      setResult('switched')
      onResolved()
    } catch (err) {
      toast.error(errorMessage(t, err, t('recruit.intake.trash.switchFailed')))
    } finally {
      setBusy(false)
      setAsking(false)
    }
  }

  if (result) {
    return <Alert severity={result === 'switched' ? 'success' : 'info'}>{t(result === 'switched' ? 'recruit.intake.trash.switched' : 'recruit.intake.trash.kept', { id: old.id, name: old.name })}</Alert>
  }
  return (
    <Alert
      severity="warning"
      action={
        <Box sx={{ display: 'flex', gap: 1 }}>
          <Button size="small" color="inherit" disabled={busy} onClick={() => setResult('kept')}>{t('recruit.intake.trash.keepNew')}</Button>
          <Button size="small" color="inherit" variant="outlined" disabled={busy} onClick={() => setAsking(true)}>{t('recruit.intake.trash.useOld')}</Button>
        </Box>
      }
    >
      <Typography variant="body2" sx={{ fontWeight: 600 }}>{t('recruit.intake.trash.title')}</Typography>
      <Typography variant="body2">
        {t('recruit.intake.trash.detail', { id: old.id, name: old.name, status: old.current_status || '-', time: formatDateTime(old.deleted_at) })}
      </Typography>
      <Typography variant="caption">{t('recruit.intake.trash.advice')}</Typography>
      <ConfirmDialog
        open={asking}
        title={t('recruit.intake.trash.confirmTitle')}
        message={t('recruit.intake.trash.confirmMessage', { newName: saved.name ?? '', oldName: old.name, status: old.current_status || '-' })}
        confirmText={t('recruit.intake.trash.useOld')}
        confirmColor="warning"
        loading={busy}
        onConfirm={switchToOld}
        onCancel={() => setAsking(false)}
      />
    </Alert>
  )
}

// The phone number belongs to somebody in the talent pool: instead of an error, the chance to take them back.
function PoolDedupHit({ dedup, jobId, onOpen, onActivated }: { dedup: IntakeEvent; jobId: number | null; onOpen?: (id: number) => void; onActivated: () => void }) {
  const { t } = useTranslation()
  const toast = useToast()
  const [busy, setBusy] = useState(false)
  const [activated, setActivated] = useState(false)
  const id = dedup.existing_candidate_id!

  const activate = async () => {
    if (!jobId) return
    setBusy(true)
    try {
      await candidateApi.recommend(id, { job_id: jobId, note: POOL_HIT_NOTE })
      setActivated(true)
      onActivated()
    } catch (err) {
      toast.error(errorMessage(t, err, t('recruit.toast.activateFailed')))
    } finally {
      setBusy(false)
    }
  }

  if (activated) return <Alert severity="success">{t('recruit.intake.dedup.activated', { name: dedup.existing_name ?? '' })}</Alert>
  return (
    <Alert
      severity="warning"
      action={
        <Box sx={{ display: 'flex', gap: 1 }}>
          <Button size="small" color="inherit" onClick={() => onOpen?.(id)}>{t('recruit.intake.dedup.viewPool')}</Button>
          {jobId && <Button size="small" color="inherit" variant="outlined" disabled={busy} onClick={activate}>{t('recruit.intake.dedup.activate')}</Button>}
        </Box>
      }
    >
      {t('recruit.intake.dedup.inPool', { name: dedup.existing_name ?? '' })}
      {dedup.existing_reserved_at && ` (${t('recruit.intake.dedup.reservedOn', { date: formatDateTime(dedup.existing_reserved_at).slice(0, 10) })}${dedup.existing_reserve_reason ? t('recruit.intake.dedup.reservedReason', { reason: reasonLabel(t, dedup.existing_reserve_reason) }) : ''})`}
    </Alert>
  )
}

// Enters a candidate from a resume file: the file, the vacancy (or the talent pool) and the source go up, the stream
// shows the AI cleaning the text, the person is stored, and the analysis goes on in the background. The ways it can
// end other than a stored person (a duplicate phone number, a hit in the old resume archive, a text too short) are told
// here with what the user can do about each.
export function ResumeUploadDialog({ onClose, onManual, onOpenCandidate, defaultScope = 'pipeline' }: ResumeUploadDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const { state, run, reset: resetStream } = useIntakeStream()
  const [phase, setPhase] = useState<'form' | 'running' | 'done'>('form')
  const [file, setFile] = useState<File | null>(null)
  const [scope, setScope] = useState<'pipeline' | 'pool'>(defaultScope)
  const [jobId, setJobId] = useState('')
  const [source, setSource] = useState<string>('BOSS直聘')
  const [reserveReason, setReserveReason] = useState('')
  const [reserveDirection, setReserveDirection] = useState('')
  const [saved, setSaved] = useState<IntakeEvent | null>(null)
  const [dedup, setDedup] = useState<IntakeEvent | null>(null)
  const [archive, setArchive] = useState<IntakeEvent | null>(null)

  const { data: jobsRes } = useQuery({ queryKey: ['jobs', 'open'], queryFn: () => jobApi.list({ status: '招聘中' }) })
  const jobs = listOf<Job>(jobsRes)

  const refresh = () => { for (const key of ['candidates', 'jobs', 'project-teams', 'candidate-timeline']) queryClient.invalidateQueries({ queryKey: [key] }) }

  const submit = async (force: boolean) => {
    if (!file) return toast.error(t('recruit.intake.message.fileRequired'))
    if (file.size > MAX_FILE_BYTES) return toast.error(t('recruit.message.fileTooLarge', { max_mb: MAX_FILE_BYTES >> 20 }))
    if (scope === 'pipeline' && !jobId) return toast.error(t('recruit.intake.message.jobRequired'))
    const form = new FormData()
    form.append('file', file)
    if (scope === 'pool') {
      form.append('to_pool', 'true')
      if (reserveReason) form.append('reserve_reason', reserveReason)
      if (reserveDirection) form.append('reserve_direction', reserveDirection)
    } else {
      form.append('job_id', jobId)
    }
    if (source) form.append('source', source)
    if (force) form.append('force_archive', 'true')

    setPhase('running')
    setArchive(null) // a re-submit (storing it anyway) clears the last round's hit
    setDedup(null)
    setSaved(null)
    await run((onEvent, signal) => candidateApi.uploadStream(form, onEvent, signal), (e) => {
      if (e.stage === 'saved') setSaved(e)
      else if (e.stage === 'dedup_error') setDedup(e)
      else if (e.stage === 'archive_hit') setArchive(e)
    })
    setPhase('done')
    refresh()
  }

  const next = () => {
    resetStream()
    setFile(null)
    setSaved(null); setDedup(null); setArchive(null)
    setPhase('form')
  }
  const back = () => {
    resetStream()
    setSaved(null); setDedup(null); setArchive(null)
    setPhase('form')
  }

  const running = phase === 'running'
  const title =
    phase === 'form' ? t('recruit.intake.upload.title')
    : running ? t('recruit.intake.upload.running')
    : saved ? t(saved.scope === 'pool' ? 'recruit.intake.upload.savedPool' : saved.analysis_status === 'analyzing' ? 'recruit.intake.upload.savedAnalyzing' : 'recruit.intake.upload.savedScored', { name: saved.name ?? '', score: saved.total_score ?? 0 })
    : t('recruit.intake.upload.finished')

  return (
    <Dialog open onClose={running ? undefined : onClose} maxWidth="md" fullWidth>
      <DialogTitle sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
        <Box sx={{ display: 'flex', alignItems: 'center' }}>
          {title}
          <InfoHint title={t('recruit.intake.upload.hint')} />
        </Box>
        <IconButton size="small" aria-label={t('common.action.close')} disabled={running} onClick={onClose}><CloseIcon /></IconButton>
      </DialogTitle>
      <DialogContent>
        {phase === 'form' ? (
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <Paper variant="outlined" sx={{ p: 2, display: 'flex', alignItems: 'center', gap: 2, borderStyle: 'dashed' }}>
              <UploadIcon color="primary" />
              <Box sx={{ flex: 1, minWidth: 0 }}>
                <Typography variant="body2" sx={{ fontWeight: 600 }} noWrap>{file ? file.name : t('recruit.intake.upload.chooseFile')}</Typography>
                <Typography variant="caption" color="text.secondary">{t('recruit.intake.upload.fileHint', { max_mb: MAX_FILE_BYTES >> 20 })}</Typography>
              </Box>
              {file && <Button size="small" color="error" onClick={() => setFile(null)}>{t('recruit.intake.upload.clearFile')}</Button>}
              <Button component="label" variant="outlined" size="small">
                {t('recruit.intake.upload.pick')}
                <input
                  type="file"
                  hidden
                  accept={RESUME_ACCEPT}
                  aria-label={t('recruit.intake.upload.fileInput')}
                  onChange={(e) => {
                    const f = e.target.files?.[0] ?? null
                    e.target.value = ''
                    if (f && !isResumeFile(f.name)) return toast.error(t('recruit.intake.message.fileTypeHint'))
                    setFile(f)
                  }}
                />
              </Button>
            </Paper>
            <Box>
              <Typography variant="caption" color="text.secondary">{t('recruit.intake.upload.scopeLabel')}</Typography>
              <Box>
                <ToggleButtonGroup exclusive size="small" value={scope} onChange={(_, v: 'pipeline' | 'pool' | null) => v && setScope(v)} aria-label={t('recruit.intake.upload.scopeLabel')}>
                  <ToggleButton value="pipeline">{t('recruit.intake.upload.scopePipeline')}</ToggleButton>
                  <ToggleButton value="pool">{t('recruit.intake.upload.scopePool')}</ToggleButton>
                </ToggleButtonGroup>
              </Box>
            </Box>
            {scope === 'pipeline' ? (
              <Box sx={{ display: 'flex', gap: 2 }}>
                <TextField select fullWidth required label={t('recruit.intake.upload.targetJob')} value={jobId} onChange={(e) => setJobId(e.target.value)}>
                  {jobs.length === 0 && <MenuItem disabled value="">{t('recruit.message.noOpenJob')}</MenuItem>}
                  {jobs.map((j) => <MenuItem key={j.id} value={String(j.id)}>{`${j.project_team_name} - ${j.title}`}</MenuItem>)}
                </TextField>
                <TextField select fullWidth label={t('recruit.field.source')} value={source} onChange={(e) => setSource(e.target.value)}>
                  {SOURCES.map((s) => <MenuItem key={s} value={s}>{sourceLabel(t, s)}</MenuItem>)}
                </TextField>
              </Box>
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
                  <TextField select fullWidth label={t('recruit.field.source')} value={source} onChange={(e) => setSource(e.target.value)}>
                    {SOURCES.map((s) => <MenuItem key={s} value={s}>{sourceLabel(t, s)}</MenuItem>)}
                  </TextField>
                </Box>
              </>
            )}
            {onManual && (
              <Typography variant="body2" color="text.secondary">
                {t('recruit.intake.upload.manualPrefix')}{' '}
                <Link component="button" type="button" underline="hover" onClick={onManual}>{t('recruit.intake.upload.manualLink')}</Link>
              </Typography>
            )}
          </Box>
        ) : (
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <StreamProgress kind="upload" state={state} expectedChars={3500} />

            {saved && (
              <Alert severity="success">
                <Typography variant="body2" sx={{ fontWeight: 600 }}>{t('recruit.intake.upload.savedCard', { id: saved.candidate_id ?? '', name: saved.name ?? '' })}</Typography>
                <Typography variant="body2">{t('recruit.intake.upload.phoneLine', { phone: saved.phone ?? '' })}</Typography>
                <Typography variant="body2">
                  {saved.scope === 'pool' ? t('recruit.intake.upload.poolNote') : saved.analysis_status === 'analyzing' ? t('recruit.intake.upload.analyzingNote') : t('recruit.intake.upload.scoreLine', { score: saved.total_score ?? 0 })}
                </Typography>
              </Alert>
            )}
            {saved?.trash_duplicate && <TrashDuplicateNotice saved={saved} old={saved.trash_duplicate} onResolved={refresh} />}

            {dedup && (dedup.existing_scope === 'pool' && dedup.existing_candidate_id ? (
              <PoolDedupHit dedup={dedup} jobId={scope === 'pipeline' && jobId ? Number(jobId) : null} onOpen={onOpenCandidate} onActivated={refresh} />
            ) : (
              <Alert severity="warning">
                <Typography variant="body2" sx={{ fontWeight: 600 }}>{t('recruit.intake.dedup.exists')}</Typography>
                {dedup.existing_name
                  ? <Typography variant="body2">{t('recruit.intake.dedup.existing', { id: dedup.existing_candidate_id ?? '', name: dedup.existing_name })}</Typography>
                  : <Typography variant="body2">{t('recruit.message.phoneTakenGeneric')}</Typography>}
                {(dedup.archive_records ?? []).length > 0 && (
                  <Box sx={{ mt: 1 }}>
                    <Typography variant="body2" sx={{ fontWeight: 600, mb: 1 }}>{t('recruit.intake.dedup.archiveCount', { count: (dedup.archive_records ?? []).length })}</Typography>
                    <ArchiveHitCards records={(dedup.archive_records ?? []) as ArchiveRecord[]} />
                  </Box>
                )}
              </Alert>
            ))}

            {archive && (
              <Alert severity="warning" icon={false}>
                <Typography variant="body2" sx={{ fontWeight: 600 }}>{t('recruit.intake.archive.title', { count: archive.records?.length ?? 0 })}</Typography>
                <Typography variant="caption" component="div" sx={{ mb: 1 }}>{t('recruit.intake.archive.hint')}</Typography>
                <ArchiveHitCards records={archive.records ?? []} />
                <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1, mt: 1 }}>
                  <Button size="small" onClick={next}>{t('recruit.intake.archive.giveUp')}</Button>
                  <Button size="small" variant="contained" onClick={() => submit(true)}>{t('recruit.intake.archive.storeAnyway')}</Button>
                </Box>
              </Alert>
            )}
          </Box>
        )}
      </DialogContent>
      <DialogActions>
        {phase === 'form' && (
          <>
            <Button onClick={onClose}>{t('common.action.cancel')}</Button>
            <Button variant="contained" onClick={() => submit(false)} disabled={!file || (scope === 'pipeline' && !jobId)}>
              {t(scope === 'pool' ? 'recruit.intake.upload.submitPool' : 'recruit.intake.upload.submit')}
            </Button>
          </>
        )}
        {running && <Button disabled>{t('recruit.intake.upload.working')}</Button>}
        {phase === 'done' && (
          <>
            {!saved && !archive && <Button onClick={back}>{t('recruit.intake.upload.back')}</Button>}
            <Button onClick={next}>{t('recruit.intake.upload.next')}</Button>
            <Button variant="contained" onClick={onClose}>{t('recruit.intake.upload.done')}</Button>
          </>
        )}
      </DialogActions>
    </Dialog>
  )
}
