import { useEffect, useState, type ReactNode } from 'react'
import { Box, Button, Chip, Paper, TextField, Typography } from '@mui/material'
import {
  AutoAwesome as GradeIcon, ContentCopy as CopyIcon, DeleteOutlined as DeleteIcon, ExpandLess as CollapseIcon, ExpandMore as ExpandIcon, FactCheck as ReviewIcon, Link as LinkIcon,
} from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import type { ExamView } from '../examApi'
import { difficultyLabel, examDisplayState, examStateLabel, formatClock, recommendationLabel, readGrade, recommendationTone, remainingSeconds } from '../examUtils'
import { formatDateTime } from '../utils'

interface ExamCardProps {
  exam: ExamView
  canEdit: boolean
  busy: boolean // another call of this tab is on its way: the buttons wait
  grading: boolean // this exam is being graded right now
  expanded: boolean
  onSend: () => void
  onGrade: () => void
  onReview: () => void
  onToggle: () => void
  onDelete: () => void
  // the link that was just made (shown once: the server keeps only a hash) and whether it reached the clipboard
  link?: { url: string; copied: boolean } | null
  children?: ReactNode // the detail, shown when expanded
}

const STATE_COLORS: Record<string, 'default' | 'info' | 'success' | 'warning' | 'error' | 'primary'> = {
  draft: 'default', sent: 'info', in_progress: 'primary', expired: 'warning', submitted: 'warning', graded: 'success',
}

// The time left of a candidate who is answering, by this browser's clock (the list is read again when it is opened, and the
// real deadline is the server's: this is only a hint for the person looking).
function Remaining({ deadline }: { deadline: string }) {
  const { t } = useTranslation()
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(id)
  }, [])
  const left = remainingSeconds(deadline, 0, now)
  return <span data-testid="exam-remaining">{left === null ? '' : t('recruit.exam.card.answeringLeft', { time: formatClock(left) })}</span>
}

// One written exam of a candidate: its state, what can be done to it now (make the link, grade, review, look, withdraw), the
// score and the system's suggestion once graded. The detail goes in as children and is shown when the card is opened.
export function ExamCard({ exam, canEdit, busy, grading, expanded, onSend, onGrade, onReview, onToggle, onDelete, link, children }: ExamCardProps) {
  const { t } = useTranslation()
  const state = examDisplayState(exam)
  const paper = exam.questions
  const count = paper?.questions?.length ?? 0
  const submitted = state === 'submitted' || state === 'graded'
  const hasLinkState = state === 'draft' || state === 'sent' || state === 'in_progress' || state === 'expired'
  const rec = exam.ai_recommendation
  const bySystem = readGrade(exam)?.recommendation_by !== 'hr'

  return (
    <Paper variant="outlined" sx={{ p: 2 }} data-testid="exam-card" data-state={state}>
      <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 1 }}>
        <Chip size="small" color={STATE_COLORS[state] ?? 'default'} label={examStateLabel(t, state)} data-testid="exam-state" />
        <Typography variant="body2" sx={{ fontWeight: 600 }}>
          {t('recruit.exam.card.summary', { difficulty: difficultyLabel(t, exam.difficulty), count, score: paper?.total_score ?? 0 })}
        </Typography>
        {exam.time_limit_seconds > 0 && <Typography variant="caption" color="text.secondary">{t('recruit.exam.card.limit', { minutes: Math.round(exam.time_limit_seconds / 60) })}</Typography>}
        <Box sx={{ flex: 1 }} />
        {state === 'graded' && exam.total_score != null && (
          <Typography variant="body2" sx={{ fontWeight: 700 }} data-testid="exam-total">{t('recruit.exam.card.total', { score: exam.total_score })}</Typography>
        )}
        {state === 'graded' && rec && (
          <Chip size="small" color={recommendationTone(rec)} variant="outlined" label={recommendationLabel(t, rec)} data-testid="exam-recommendation" />
        )}
        {state === 'graded' && rec && (
          <Typography variant="caption" color="text.secondary">{t(bySystem ? 'recruit.exam.card.bySystem' : 'recruit.exam.card.byHr')}</Typography>
        )}
      </Box>

      <Typography variant="caption" color="text.secondary" component="div" sx={{ mt: 0.5 }}>
        {t('recruit.exam.card.created', { time: formatDateTime(exam.created_at) })}
        {exam.created_by_name ? ` · ${exam.created_by_name}` : ''}
        {exam.job_title ? ` · ${exam.job_title}` : ''}
      </Typography>

      <Box sx={{ mt: 0.5, minHeight: 20 }} data-testid="exam-status-line">
        {state === 'sent' && exam.token_expiry && <Typography variant="body2" color="text.secondary">{t('recruit.exam.card.linkUntil', { time: formatDateTime(exam.token_expiry) })}</Typography>}
        {state === 'expired' && <Typography variant="body2" color="warning.main">{t('recruit.exam.card.linkExpired')}</Typography>}
        {state === 'in_progress' && (
          <Typography variant="body2" color="primary.main">
            {exam.time_limit_seconds > 0 && exam.deadline_at ? <Remaining deadline={exam.deadline_at} /> : t('recruit.exam.card.answeringUnlimited')}
          </Typography>
        )}
        {state === 'submitted' && (
          <Typography variant="body2" color="text.secondary">
            {exam.objective_score != null && exam.objective_full != null
              ? t('recruit.exam.card.objectiveOnly', { got: exam.objective_score, full: exam.objective_full })
              : t('recruit.exam.card.awaitingGrade')}
          </Typography>
        )}
        {submitted && exam.submitted_at && <Typography variant="caption" color="text.secondary">{t('recruit.exam.card.submittedAt', { time: formatDateTime(exam.submitted_at) })}</Typography>}
      </Box>

      {link && (
        <Box sx={{ mt: 1, p: 1.5, border: 1, borderColor: 'success.light', bgcolor: 'success.50', borderRadius: 1 }} data-testid="exam-link-box">
          <Typography variant="body2" sx={{ fontWeight: 600 }}>{link.copied ? t('recruit.exam.card.linkCopied') : t('recruit.exam.card.linkMade')}</Typography>
          <TextField
            fullWidth
            size="small"
            value={link.url}
            onFocus={(e) => e.target.select()}
            slotProps={{ htmlInput: { readOnly: true, 'aria-label': t('recruit.exam.card.linkLabel'), style: { fontFamily: 'monospace', fontSize: 12 } } }}
            sx={{ my: 0.5 }}
          />
          <Typography variant="caption" color="text.secondary">{t('recruit.exam.card.linkOnce')}</Typography>
        </Box>
      )}

      <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 1, mt: 1.5 }}>
        {canEdit && hasLinkState && (
          <Button size="small" variant="contained" startIcon={state === 'draft' ? <LinkIcon /> : <CopyIcon />} disabled={busy} onClick={onSend}>
            {state === 'draft' ? t('recruit.exam.action.makeLink') : t('recruit.exam.action.copyLink')}
          </Button>
        )}
        {canEdit && state !== 'draft' && hasLinkState && <Typography variant="caption" color="text.secondary">{t('recruit.exam.card.newLinkNote')}</Typography>}
        {canEdit && submitted && (
          <Button size="small" variant="contained" startIcon={<GradeIcon />} disabled={busy || grading} onClick={onGrade}>
            {grading ? t('recruit.exam.action.grading') : state === 'graded' ? t('recruit.exam.action.regrade') : t('recruit.exam.action.grade')}
          </Button>
        )}
        {canEdit && submitted && (
          <Button size="small" variant="outlined" startIcon={<ReviewIcon />} disabled={busy} onClick={onReview}>{t('recruit.exam.action.review')}</Button>
        )}
        <Button size="small" startIcon={expanded ? <CollapseIcon /> : <ExpandIcon />} aria-expanded={expanded} onClick={onToggle}>
          {expanded ? t('recruit.exam.action.collapse') : t('recruit.exam.action.detail')}
        </Button>
        <Box sx={{ flex: 1 }} />
        {canEdit && (
          <Button size="small" color="error" startIcon={<DeleteIcon />} disabled={busy || grading} onClick={onDelete}>{t('recruit.exam.action.void')}</Button>
        )}
      </Box>

      {expanded && <Box sx={{ mt: 2 }}>{children}</Box>}
    </Paper>
  )
}
