import { useEffect, useState, type ReactNode } from 'react'
import { Alert, Button, Modal, Spin } from 'antd'
import {
  CheckCircleOutlined, ClockCircleOutlined, ExclamationCircleOutlined, FullscreenOutlined, SafetyCertificateOutlined, SendOutlined,
} from '@ant-design/icons'
import { useParams } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { PublicLayout } from '@/layouts/PublicLayout'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'
import { ExamQuestionInput } from '../../components/ExamQuestionInput'
import { URGENT_SECONDS, answeredCount, difficultyLabel, formatClock } from '../../examUtils'
import { useExamSession } from '../../useExamSession'

// The outlined sheet the whole page sits on.
const SHEET = { p: { xs: 2, sm: 3 }, borderRadius: 3, border: '1px solid', borderColor: 'divider', bgcolor: 'background.paper' } as const

function Notice({ icon, title, children }: { icon: ReactNode; title: string; children?: ReactNode }) {
  return (
    <Box sx={{ textAlign: 'center', py: 6 }} role="status">
      {icon}
      <Text variant="h6" component="h2" sx={{ mt: 1, fontWeight: 600 }}>{title}</Text>
      {children}
    </Box>
  )
}

const hhmm = (ms: number) => {
  const d = new Date(ms)
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}

const BIG_ICON = { fontSize: 44 }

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

  const wrap = (children: ReactNode) => <PublicLayout width={768}><Box sx={SHEET}>{children}</Box></PublicLayout>

  switch (s.phase) {
    case 'loading':
      return wrap(
        <Box sx={{ textAlign: 'center', py: 6, color: 'text.secondary' }} role="status">
          <Box sx={{ mb: 1 }}><Spin /></Box>
          <Text>{t('common.message.loading')}</Text>
        </Box>,
      )
    case 'invalid':
      return wrap(<Notice icon={<ExclamationCircleOutlined aria-hidden style={{ ...BIG_ICON, color: palette.error.main }} />} title={t('recruit.exam.public.invalidTitle')}><Text color="text.secondary">{t('recruit.exam.public.invalidText')}</Text></Notice>)
    case 'expired':
      return wrap(<Notice icon={<ClockCircleOutlined aria-hidden style={{ ...BIG_ICON, color: palette.warning.main }} />} title={t('recruit.exam.public.expiredTitle')}><Text color="text.secondary">{t('recruit.exam.public.expiredText')}</Text></Notice>)
    case 'submitted':
      return wrap(<Notice icon={<CheckCircleOutlined aria-hidden style={{ ...BIG_ICON, color: palette.success.main }} />} title={t('recruit.exam.public.submittedTitle')}><Text color="text.secondary">{t('recruit.exam.public.submittedText')}</Text></Notice>)
    case 'timeUp':
      return wrap(<Notice icon={<ClockCircleOutlined aria-hidden style={{ ...BIG_ICON, color: palette.warning.main }} />} title={t('recruit.exam.public.timeUpTitle')}><Text color="text.secondary">{t('recruit.exam.public.timeUpText')}</Text></Notice>)
    case 'loadFailed':
      return wrap(
        <Notice icon={<ExclamationCircleOutlined aria-hidden style={{ ...BIG_ICON, color: palette.error.main }} />} title={t('recruit.exam.public.loadFailedTitle')}>
          <Text color="text.secondary" sx={{ mb: 2, display: 'block' }}>{t('recruit.exam.public.loadFailedText')}</Text>
          <Button onClick={() => void s.load()}>{t('recruit.action.retry')}</Button>
        </Notice>,
      )
    case 'intro': {
      const m = s.meta
      const resuming = m?.state === 'in_progress'
      return wrap(
        <Box sx={{ textAlign: 'center', py: 2 }}>
          <Text variant="h5" component="h1" sx={{ fontWeight: 600, mb: 0.5 }}>{t('recruit.exam.public.greeting', { name: m?.candidate_name ?? '' })}</Text>
          {m?.job_title && <Text variant="body2" color="text.secondary" sx={{ mb: 2 }}>{t('recruit.exam.public.appliedFor', { job: m.job_title })}</Text>}
          <Box sx={{ bgcolor: 'grey.50', border: '1px solid', borderColor: 'divider', borderRadius: 2, p: 2, textAlign: 'left', maxWidth: 440, mx: 'auto', display: 'flex', flexDirection: 'column', gap: 1 }}>
            <Text variant="body2">
              {t('recruit.exam.public.summary', { count: m?.question_count ?? 0, score: m?.total_score ?? 0, difficulty: difficultyLabel(t, m?.difficulty ?? '') })}
            </Text>
            <Text variant="body2">
              {(m?.time_limit_seconds ?? 0) > 0 ? t('recruit.exam.public.limited', { minutes: Math.round((m?.time_limit_seconds ?? 0) / 60) }) : t('recruit.exam.public.unlimited')}
            </Text>
            <Box sx={{ display: 'flex', gap: 1, alignItems: 'flex-start', color: 'warning.dark' }}>
              <SafetyCertificateOutlined aria-hidden style={{ marginTop: 2, fontSize: 20 }} />
              <Text variant="body2">{t('recruit.exam.public.integrityNotice')}</Text>
            </Box>
            <Text variant="body2" color="text.secondary">{t('recruit.exam.public.privacyNotice')}</Text>
          </Box>
          {resuming && <Box sx={{ mt: 2, maxWidth: 440, mx: 'auto', textAlign: 'left' }}><Alert type="info" showIcon title={t('recruit.exam.public.resumeNote')} /></Box>}
          {s.startError && <Box sx={{ mt: 2, maxWidth: 440, mx: 'auto', textAlign: 'left' }}><Alert type="error" showIcon title={s.startError} /></Box>}
          <Box sx={{ mt: 3 }}>
            <Button
              size="large"
              type="primary"
              disabled={s.starting}
              onClick={() => void s.start()}
              icon={s.starting ? <Spin size="small" /> : <FullscreenOutlined aria-hidden />}
            >
              {resuming ? t('recruit.exam.public.resume') : t('recruit.exam.public.start')}
            </Button>
          </Box>
        </Box>,
      )
    }
    case 'running': {
      const unanswered = s.questions.length - answeredCount(s.questions, s.answers)
      return (
        <PublicLayout width={768}>
          <Box
            sx={{ position: 'sticky', top: 0, zIndex: 10, bgcolor: 'background.paper', border: '1px solid', borderColor: 'divider', borderRadius: 2, px: 2, py: 1, mb: 2, display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1 }}
          >
            <Text variant="body2" color="text.secondary" sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
              <SafetyCertificateOutlined aria-hidden style={{ fontSize: 16 }} />
              {t('recruit.exam.public.stats', { switches: s.stats.switchCount, pastes: s.stats.pasteCount })}
            </Text>
            <Text variant="caption" color={s.saveState === 'failed' ? 'error.main' : 'text.secondary'} role="status" data-testid="exam-save-state">
              {s.saveState === 'saving' && t('recruit.exam.public.saving')}
              {s.saveState === 'saved' && s.savedAt != null && t('recruit.exam.public.saved', { time: hhmm(s.savedAt) })}
              {s.saveState === 'failed' && t('recruit.exam.public.saveFailed')}
            </Text>
            {s.timed && s.remaining != null && (
              <Box
                aria-label={t('recruit.exam.public.timeLeft')}
                data-testid="exam-countdown"
                sx={{ display: 'flex', alignItems: 'center', gap: 0.5, fontWeight: 600, fontVariantNumeric: 'tabular-nums', color: s.remaining <= URGENT_SECONDS ? 'error.main' : 'text.primary' }}
              >
                <ClockCircleOutlined aria-hidden style={{ fontSize: 18 }} />
                {formatClock(s.remaining)}
              </Box>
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
          {s.submitError && <Box sx={{ mt: 2 }}><Alert type="error" showIcon title={s.submitError} /></Box>}
          <Box sx={{ mt: 3 }}>
            <Button
              block
              size="large"
              type="primary"
              disabled={s.submitting}
              onClick={() => setConfirming(true)}
              icon={s.submitting ? <Spin size="small" /> : <SendOutlined aria-hidden />}
            >
              {s.submitting ? t('recruit.exam.public.submitting') : t('recruit.exam.public.submit')}
            </Button>
          </Box>
          {/* the browser's own confirm is held back in full screen: a dialog of the page */}
          <Modal
            open={confirming}
            title={t('recruit.exam.public.confirmTitle')}
            width={360}
            onCancel={() => setConfirming(false)}
            footer={[
              <Button key="continue" onClick={() => setConfirming(false)}>{t('recruit.exam.public.continueAnswering')}</Button>,
              <Button key="submit" type="primary" disabled={s.submitting} onClick={() => { setConfirming(false); void s.submit(false) }}>{t('recruit.exam.public.confirmSubmit')}</Button>,
            ]}
          >
            <Text variant="body2">{t('recruit.exam.public.confirmText')}</Text>
            {unanswered > 0 && <Box sx={{ mt: 1.5 }}><Alert type="warning" showIcon title={t('recruit.exam.public.unanswered', { count: unanswered })} /></Box>}
          </Modal>
        </PublicLayout>
      )
    }
  }
}
