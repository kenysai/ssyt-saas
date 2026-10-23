import { useEffect, useState, type ReactNode } from 'react'
import { Alert, Box, Button, CircularProgress, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle, Paper, Typography } from '@mui/material'
import {
  CheckCircleOutlined as DoneIcon, ErrorOutlined as WarnIcon, Fullscreen as FullscreenIcon, GppMaybeOutlined as ShieldIcon, ScheduleOutlined as ClockIcon, Send as SendIcon,
} from '@mui/icons-material'
import { useParams } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { PublicLayout } from '@/layouts/PublicLayout'
import { ExamQuestionInput } from '../../components/ExamQuestionInput'
import { URGENT_SECONDS, answeredCount, difficultyLabel, formatClock } from '../../examUtils'
import { useExamSession } from '../../useExamSession'

function Notice({ icon, title, children }: { icon: ReactNode; title: string; children?: ReactNode }) {
  return (
    <Box sx={{ textAlign: 'center', py: 6 }} role="status">
      {icon}
      <Typography variant="h6" component="h2" sx={{ mt: 1, fontWeight: 600 }}>{title}</Typography>
      {children}
    </Box>
  )
}

const hhmm = (ms: number) => {
  const d = new Date(ms)
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}

// The page behind the exam link a candidate opens: no login, no menu. It says what the exam is (without showing a single
// question: opening a link starts nothing), and on "start" the server starts the clock and hands out the questions. The
// answers are saved as they are written and are handed in with the exam; the deadline is the server's. The link is the
// only authorisation, so the page tells the browser not to send the address on to anyone and not to index it.
export function ExamPage() {
  const { token = '' } = useParams()
  const { t } = useTranslation()
  const s = useExamSession(token)
  const [confirming, setConfirming] = useState(false)

  useEffect(() => {
    const metas = [['referrer', 'no-referrer'], ['robots', 'noindex']].map(([name, content]) => {
      const m = document.createElement('meta')
      m.name = name
      m.content = content
      document.head.appendChild(m)
      return m
    })
    return () => metas.forEach((m) => m.remove())
  }, [])

  const wrap = (children: ReactNode) => <PublicLayout width={768}><Paper variant="outlined" sx={{ p: { xs: 2, sm: 3 }, borderRadius: 3 }}>{children}</Paper></PublicLayout>

  switch (s.phase) {
    case 'loading':
      return wrap(<Box sx={{ textAlign: 'center', py: 6, color: 'text.secondary' }} role="status"><CircularProgress size={24} sx={{ mb: 1 }} /><Typography>{t('common.message.loading')}</Typography></Box>)
    case 'invalid':
      return wrap(<Notice icon={<WarnIcon color="error" sx={{ fontSize: 44 }} />} title={t('recruit.exam.public.invalidTitle')}><Typography color="text.secondary">{t('recruit.exam.public.invalidText')}</Typography></Notice>)
    case 'expired':
      return wrap(<Notice icon={<ClockIcon color="warning" sx={{ fontSize: 44 }} />} title={t('recruit.exam.public.expiredTitle')}><Typography color="text.secondary">{t('recruit.exam.public.expiredText')}</Typography></Notice>)
    case 'submitted':
      return wrap(<Notice icon={<DoneIcon color="success" sx={{ fontSize: 44 }} />} title={t('recruit.exam.public.submittedTitle')}><Typography color="text.secondary">{t('recruit.exam.public.submittedText')}</Typography></Notice>)
    case 'timeUp':
      return wrap(<Notice icon={<ClockIcon color="warning" sx={{ fontSize: 44 }} />} title={t('recruit.exam.public.timeUpTitle')}><Typography color="text.secondary">{t('recruit.exam.public.timeUpText')}</Typography></Notice>)
    case 'loadFailed':
      return wrap(
        <Notice icon={<WarnIcon color="error" sx={{ fontSize: 44 }} />} title={t('recruit.exam.public.loadFailedTitle')}>
          <Typography color="text.secondary" sx={{ mb: 2 }}>{t('recruit.exam.public.loadFailedText')}</Typography>
          <Button variant="outlined" onClick={() => void s.load()}>{t('recruit.action.retry')}</Button>
        </Notice>,
      )
    case 'intro': {
      const m = s.meta
      const resuming = m?.state === 'in_progress'
      return wrap(
        <Box sx={{ textAlign: 'center', py: 2 }}>
          <Typography variant="h5" component="h1" sx={{ fontWeight: 600, mb: 0.5 }}>{t('recruit.exam.public.greeting', { name: m?.candidate_name ?? '' })}</Typography>
          {m?.job_title && <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>{t('recruit.exam.public.appliedFor', { job: m.job_title })}</Typography>}
          <Box sx={{ bgcolor: 'grey.50', border: 1, borderColor: 'divider', borderRadius: 2, p: 2, textAlign: 'left', maxWidth: 440, mx: 'auto', display: 'flex', flexDirection: 'column', gap: 1 }}>
            <Typography variant="body2">
              {t('recruit.exam.public.summary', { count: m?.question_count ?? 0, score: m?.total_score ?? 0, difficulty: difficultyLabel(t, m?.difficulty ?? '') })}
            </Typography>
            <Typography variant="body2">
              {(m?.time_limit_seconds ?? 0) > 0 ? t('recruit.exam.public.limited', { minutes: Math.round((m?.time_limit_seconds ?? 0) / 60) }) : t('recruit.exam.public.unlimited')}
            </Typography>
            <Box sx={{ display: 'flex', gap: 1, alignItems: 'flex-start', color: 'warning.dark' }}>
              <ShieldIcon fontSize="small" sx={{ mt: 0.25 }} />
              <Typography variant="body2">{t('recruit.exam.public.integrityNotice')}</Typography>
            </Box>
            <Typography variant="body2" color="text.secondary">{t('recruit.exam.public.privacyNotice')}</Typography>
          </Box>
          {resuming && <Alert severity="info" sx={{ mt: 2, maxWidth: 440, mx: 'auto', textAlign: 'left' }}>{t('recruit.exam.public.resumeNote')}</Alert>}
          {s.startError && <Alert severity="error" sx={{ mt: 2, maxWidth: 440, mx: 'auto', textAlign: 'left' }}>{s.startError}</Alert>}
          <Button
            size="large"
            variant="contained"
            sx={{ mt: 3 }}
            disabled={s.starting}
            onClick={() => void s.start()}
            startIcon={s.starting ? <CircularProgress size={18} color="inherit" /> : <FullscreenIcon />}
          >
            {resuming ? t('recruit.exam.public.resume') : t('recruit.exam.public.start')}
          </Button>
        </Box>,
      )
    }
    case 'running': {
      const unanswered = s.questions.length - answeredCount(s.questions, s.answers)
      return (
        <PublicLayout width={768}>
          <Box
            sx={{ position: 'sticky', top: 0, zIndex: 10, bgcolor: 'background.paper', border: 1, borderColor: 'divider', borderRadius: 2, px: 2, py: 1, mb: 2, display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1 }}
          >
            <Typography variant="body2" color="text.secondary" sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
              <ShieldIcon sx={{ fontSize: 16 }} />
              {t('recruit.exam.public.stats', { switches: s.stats.switchCount, pastes: s.stats.pasteCount })}
            </Typography>
            <Typography variant="caption" color={s.saveState === 'failed' ? 'error' : 'text.secondary'} role="status" data-testid="exam-save-state">
              {s.saveState === 'saving' && t('recruit.exam.public.saving')}
              {s.saveState === 'saved' && s.savedAt != null && t('recruit.exam.public.saved', { time: hhmm(s.savedAt) })}
              {s.saveState === 'failed' && t('recruit.exam.public.saveFailed')}
            </Typography>
            {s.timed && s.remaining != null && (
              <Typography
                component="div"
                aria-label={t('recruit.exam.public.timeLeft')}
                data-testid="exam-countdown"
                sx={{ display: 'flex', alignItems: 'center', gap: 0.5, fontWeight: 600, fontVariantNumeric: 'tabular-nums', color: s.remaining <= URGENT_SECONDS ? 'error.main' : 'text.primary' }}
              >
                <ClockIcon sx={{ fontSize: 18 }} />
                {formatClock(s.remaining)}
              </Typography>
            )}
          </Box>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
            {s.questions.map((q, i) => (
              <ExamQuestionInput
                key={q.id}
                index={i}
                question={q}
                value={s.answers[String(q.id)]}
                onChange={(v) => s.setAnswer(q.id, v)}
                onPaste={(len) => s.recordPaste(q.id, len)}
              />
            ))}
          </Box>
          {s.submitError && <Alert severity="error" sx={{ mt: 2 }}>{s.submitError}</Alert>}
          <Button
            fullWidth
            size="large"
            variant="contained"
            sx={{ mt: 3 }}
            disabled={s.submitting}
            onClick={() => setConfirming(true)}
            startIcon={s.submitting ? <CircularProgress size={18} color="inherit" /> : <SendIcon />}
          >
            {s.submitting ? t('recruit.exam.public.submitting') : t('recruit.exam.public.submit')}
          </Button>
          {/* the browser's own confirm is held back in full screen: a dialog of the page */}
          <Dialog open={confirming} onClose={() => setConfirming(false)} maxWidth="xs" fullWidth>
            <DialogTitle>{t('recruit.exam.public.confirmTitle')}</DialogTitle>
            <DialogContent>
              <DialogContentText>{t('recruit.exam.public.confirmText')}</DialogContentText>
              {unanswered > 0 && <Alert severity="warning" sx={{ mt: 1.5 }}>{t('recruit.exam.public.unanswered', { count: unanswered })}</Alert>}
            </DialogContent>
            <DialogActions>
              <Button onClick={() => setConfirming(false)}>{t('recruit.exam.public.continueAnswering')}</Button>
              <Button variant="contained" disabled={s.submitting} onClick={() => { setConfirming(false); void s.submit(false) }}>{t('recruit.exam.public.confirmSubmit')}</Button>
            </DialogActions>
          </Dialog>
        </PublicLayout>
      )
    }
  }
}
