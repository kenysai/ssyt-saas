import { useEffect, useState, type ReactNode } from 'react'
import { Button, Input, Tag } from 'antd'
import {
  AuditOutlined as ReviewIcon, CopyOutlined as CopyIcon, DeleteOutlined as DeleteIcon, DownOutlined as ExpandIcon, ExperimentOutlined as GradeIcon,
  LinkOutlined as LinkIcon, UpOutlined as CollapseIcon,
} from '@ant-design/icons'
import { useTranslation } from 'react-i18next'
import { Box, Text } from '@/ui'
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

// antd's Tag knows the status colours by name; the two the exam adds are drawn by the presets around them.
const TAG_COLORS: Record<string, string | undefined> = {
  default: undefined, info: 'blue', primary: 'processing', warning: 'warning', error: 'error', success: 'success',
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
  const gradeText = grading ? t('recruit.exam.action.grading') : state === 'graded' ? t('recruit.exam.action.regrade') : t('recruit.exam.action.grade')

  return (
    <Box sx={{ p: 2, border: '1px solid', borderColor: 'divider', borderRadius: 1 }} data-testid="exam-card" data-state={state}>
      <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 1 }}>
        <Tag color={TAG_COLORS[STATE_COLORS[state] ?? 'default']} data-testid="exam-state">{examStateLabel(t, state)}</Tag>
        <Text variant="body2" sx={{ fontWeight: 600 }}>
          {t('recruit.exam.card.summary', { difficulty: difficultyLabel(t, exam.difficulty), count, score: paper?.total_score ?? 0 })}
        </Text>
        {exam.time_limit_seconds > 0 && <Text variant="caption" color="text.secondary">{t('recruit.exam.card.limit', { minutes: Math.round(exam.time_limit_seconds / 60) })}</Text>}
        <Box sx={{ flex: 1 }} />
        {state === 'graded' && exam.total_score != null && (
          <Text variant="body2" sx={{ fontWeight: 700 }} data-testid="exam-total">{t('recruit.exam.card.total', { score: exam.total_score })}</Text>
        )}
        {state === 'graded' && rec && (
          <Tag color={TAG_COLORS[recommendationTone(rec)]} data-testid="exam-recommendation">{recommendationLabel(t, rec)}</Tag>
        )}
        {state === 'graded' && rec && (
          <Text variant="caption" color="text.secondary">{t(bySystem ? 'recruit.exam.card.bySystem' : 'recruit.exam.card.byHr')}</Text>
        )}
      </Box>

      <Text variant="caption" color="text.secondary" component="div" sx={{ mt: 0.5 }}>
        {t('recruit.exam.card.created', { time: formatDateTime(exam.created_at) })}
        {exam.created_by_name ? ` · ${exam.created_by_name}` : ''}
        {exam.job_title ? ` · ${exam.job_title}` : ''}
      </Text>

      <Box sx={{ mt: 0.5, minHeight: 20 }} data-testid="exam-status-line">
        {state === 'sent' && exam.token_expiry && <Text variant="body2" color="text.secondary">{t('recruit.exam.card.linkUntil', { time: formatDateTime(exam.token_expiry) })}</Text>}
        {state === 'expired' && <Text variant="body2" color="warning.main">{t('recruit.exam.card.linkExpired')}</Text>}
        {state === 'in_progress' && (
          <Text variant="body2" color="primary.main">
            {exam.time_limit_seconds > 0 && exam.deadline_at ? <Remaining deadline={exam.deadline_at} /> : t('recruit.exam.card.answeringUnlimited')}
          </Text>
        )}
        {state === 'submitted' && (
          <Text variant="body2" color="text.secondary">
            {exam.objective_score != null && exam.objective_full != null
              ? t('recruit.exam.card.objectiveOnly', { got: exam.objective_score, full: exam.objective_full })
              : t('recruit.exam.card.awaitingGrade')}
          </Text>
        )}
        {submitted && exam.submitted_at && <Text variant="caption" color="text.secondary">{t('recruit.exam.card.submittedAt', { time: formatDateTime(exam.submitted_at) })}</Text>}
      </Box>

      {link && (
        <Box sx={{ mt: 1, p: 1.5, border: '1px solid', borderColor: 'success.light', bgcolor: 'success.50', borderRadius: 1 }} data-testid="exam-link-box">
          <Text variant="body2" sx={{ fontWeight: 600 }}>{link.copied ? t('recruit.exam.card.linkCopied') : t('recruit.exam.card.linkMade')}</Text>
          <Input
            readOnly
            value={link.url}
            onFocus={(e) => e.target.select()}
            aria-label={t('recruit.exam.card.linkLabel')}
            style={{ marginTop: 4, marginBottom: 4, fontFamily: 'monospace', fontSize: 12 }}
          />
          <Text variant="caption" color="text.secondary">{t('recruit.exam.card.linkOnce')}</Text>
        </Box>
      )}

      <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 1, mt: 1.5 }}>
        {canEdit && hasLinkState && (
          <Button size="small" type="primary" icon={state === 'draft' ? <LinkIcon aria-hidden /> : <CopyIcon aria-hidden />} disabled={busy} onClick={onSend}>
            {state === 'draft' ? t('recruit.exam.action.makeLink') : t('recruit.exam.action.copyLink')}
          </Button>
        )}
        {canEdit && state !== 'draft' && hasLinkState && <Text variant="caption" color="text.secondary">{t('recruit.exam.card.newLinkNote')}</Text>}
        {canEdit && submitted && (
          <Button size="small" type="primary" icon={<GradeIcon aria-hidden />} disabled={busy || grading} onClick={onGrade}>
            {gradeText}
          </Button>
        )}
        {canEdit && submitted && (
          <Button size="small" icon={<ReviewIcon aria-hidden />} disabled={busy} onClick={onReview}>{t('recruit.exam.action.review')}</Button>
        )}
        <Button size="small" type="text" icon={expanded ? <CollapseIcon aria-hidden /> : <ExpandIcon aria-hidden />} aria-expanded={expanded} onClick={onToggle}>
          {expanded ? t('recruit.exam.action.collapse') : t('recruit.exam.action.detail')}
        </Button>
        <Box sx={{ flex: 1 }} />
        {canEdit && (
          <Button size="small" type="text" danger icon={<DeleteIcon aria-hidden />} disabled={busy || grading} onClick={onDelete}>{t('recruit.exam.action.void')}</Button>
        )}
      </Box>

      {expanded && <Box sx={{ mt: 2 }}>{children}</Box>}
    </Box>
  )
}
