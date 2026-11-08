import { useState } from 'react'
import { Alert, Button, Input, Modal, Select } from 'antd'
import { useTranslation } from 'react-i18next'
import { Box, Field, Text } from '@/ui'
import { EXAM_RECOMMENDATIONS, type ExamQuestion, type ExamView, type ReviewExamRequest } from '../examApi'
import { dimensionLabel, gradeOf, isChoiceCorrect, isChoiceQuestion, questionTypeLabel, readGrade, recommendationLabel } from '../examUtils'
import { errorMessage } from '../utils'
import { ExamQuestionText } from './ExamQuestionText'

interface ExamReviewDialogProps {
  exam: ExamView
  onClose: () => void
  // Saves the review and resolves with the exam as the server recomputed it; rejects when the server refused.
  onSave: (req: ReviewExamRequest) => Promise<ExamView>
}

interface Row {
  got: string // what is in the score box; '' = no score
  comment: string
  touched: boolean // the user changed it
  revoke: boolean // the user took HR's override of this question away
}

const parseGot = (text: string, full: number): number | null => (/^\d{1,3}$/.test(text.trim()) && Number(text) <= full ? Number(text) : null)

// One question's box: the outlined card the question, its score and its comment sit in.
const QUESTION_CARD = { p: 1.5, border: 1, borderColor: 'divider', borderRadius: '4px' }
const QUESTION_ROW = { display: 'flex', flexWrap: 'wrap', gap: 1.5, mt: 1, alignItems: 'flex-start' }

// The score a question has now, to start the box with: HR's own if there is one, else what the grader gave, else (a
// choice question of an exam not graded yet) what the code makes of the answer, else nothing.
function startingScore(exam: ExamView, q: ExamQuestion): string {
  const own = exam.review?.questions?.[String(q.id)]
  if (own) return String(own.got)
  const g = gradeOf(readGrade(exam), q.id)
  if (g) return String(g.got)
  if (isChoiceQuestion(q)) return isChoiceCorrect(q, exam.answers?.[String(q.id)]) ? String(q.score) : '0'
  return ''
}

// HR's review of an exam: a score (and a comment) for any question, and, if HR disagrees with it, the recommendation. What
// the grader said stays on record; the total, the dimensions and the system's suggestion are worked out again by the server
// and shown when it is saved. An exam that has not been graded becomes graded (by hand) when every short answer and code
// question has a score: this is also the way out when the AI cannot be used.
export function ExamReviewDialog({ exam, onClose, onSave }: ExamReviewDialogProps) {
  const { t } = useTranslation()
  const questions = exam.questions?.questions ?? []
  const [rows, setRows] = useState<Record<number, Row>>(() =>
    Object.fromEntries(questions.map((q) => [q.id, { got: startingScore(exam, q), comment: exam.review?.questions?.[String(q.id)]?.comment ?? '', touched: false, revoke: false }])),
  )
  const startRec = exam.review?.recommendation ?? ''
  const [rec, setRec] = useState(startRec)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [saved, setSaved] = useState<ExamView | null>(null)

  const invalid = questions.filter((q) => rows[q.id]?.touched && rows[q.id].got.trim() !== '' && parseGot(rows[q.id].got, q.score) === null).map((q) => q.id)
  const changed = questions.some((q) => rows[q.id]?.touched || rows[q.id]?.revoke) || rec !== startRec
  const wasGraded = exam.status === 'graded'
  const set = (id: number, patch: Partial<Row>) => setRows((r) => ({ ...r, [id]: { ...r[id], ...patch, touched: patch.revoke ? false : true } }))

  const save = async () => {
    const body: ReviewExamRequest['questions'] = {}
    for (const q of questions) {
      const r = rows[q.id]
      const had = !!exam.review?.questions?.[String(q.id)]
      if (r.revoke) {
        body[String(q.id)] = null
      } else if (r.touched) {
        const got = parseGot(r.got, q.score)
        if (got !== null) body[String(q.id)] = { got, ...(r.comment.trim() ? { comment: r.comment.trim() } : {}) }
        else if (had && r.got.trim() === '') body[String(q.id)] = null
      }
    }
    setSaving(true)
    setError('')
    try {
      const view = await onSave({ questions: body, ...(rec !== startRec ? { recommendation: rec } : {}) })
      setSaved(view)
    } catch (err) {
      setError(errorMessage(t, err, t('recruit.exam.review.saveFailed')))
    } finally {
      setSaving(false)
    }
  }

  const savedGrade = saved ? readGrade(saved) : null
  const recOptions = [
    { value: '', label: t('recruit.exam.review.keepSystem') },
    ...EXAM_RECOMMENDATIONS.map((v) => ({ value: v, label: recommendationLabel(t, v) })),
  ]

  return (
    <Modal
      open
      title={t('recruit.exam.review.title')}
      width={640}
      // the only way out is the cancel (or close) button of the footer, as it was: no second cross in the corner
      closable={false}
      onCancel={saving ? undefined : onClose}
      footer={saved ? [
        <Button key="close" type="primary" onClick={onClose}>{t('common.action.close')}</Button>,
      ] : [
        <Button key="cancel" onClick={onClose} disabled={saving}>{t('common.action.cancel')}</Button>,
        <Button key="ok" type="primary" onClick={() => void save()} disabled={saving || !changed || invalid.length > 0}>{t('common.action.save')}</Button>,
      ]}
    >
      <Text variant="body2" color="text.secondary" sx={{ mb: 1.5, display: 'block' }}>
        {wasGraded ? t('recruit.exam.review.hintGraded') : t('recruit.exam.review.hintSubmitted')}
      </Text>
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
        {questions.map((q, i) => {
          const r = rows[q.id]
          const overridden = !!exam.review?.questions?.[String(q.id)] && !r.revoke
          const bad = invalid.includes(q.id)
          const g = gradeOf(readGrade(exam), q.id)
          return (
            <Box key={q.id} sx={QUESTION_CARD} data-testid="review-question">
              <Box sx={{ display: 'flex', gap: 1 }}>
                <Text sx={{ fontWeight: 600 }}>{i + 1}.</Text>
                <Box sx={{ flex: 1, minWidth: 0 }}>
                  <ExamQuestionText text={q.question} />
                  <Text variant="caption" color="text.secondary">
                    {t('recruit.exam.public.questionMeta', { dimension: dimensionLabel(t, q.dimension), type: questionTypeLabel(t, q.type), score: q.score })}
                    {isChoiceQuestion(q) ? ` · ${t('recruit.exam.review.byCode')}` : ''}
                    {g && g.ai_got != null && !isChoiceQuestion(q) ? ` · ${t('recruit.exam.review.graderGave', { got: g.ai_got })}` : ''}
                  </Text>
                </Box>
              </Box>
              <Box sx={QUESTION_ROW}>
                <Field
                  label={t('recruit.exam.review.score', { full: q.score })}
                  error={bad}
                  helperText={bad ? t('recruit.exam.review.scoreRange', { full: q.score }) : ' '}
                  sx={{ width: 140 }}
                >
                  <Input
                    value={r.got}
                    inputMode="numeric"
                    aria-label={t('recruit.exam.review.scoreAria', { n: i + 1 })}
                    onChange={(e) => set(q.id, { got: e.target.value, revoke: false })}
                    disabled={saving || !!saved}
                  />
                </Field>
                <Field label={t('recruit.exam.review.comment')} sx={{ flex: 1, minWidth: 200 }}>
                  <Input
                    value={r.comment}
                    maxLength={2000}
                    aria-label={t('recruit.exam.review.commentAria', { n: i + 1 })}
                    onChange={(e) => set(q.id, { comment: e.target.value, revoke: false })}
                    disabled={saving || !!saved}
                  />
                </Field>
                {overridden && (
                  <Button size="small" disabled={saving || !!saved} onClick={() => set(q.id, { revoke: true, got: g ? String(g.ai_got ?? '') : '', comment: '' })}>{t('recruit.exam.review.revoke')}</Button>
                )}
                {r.revoke && <Text variant="caption" color="text.secondary" sx={{ pt: 1 }}>{t('recruit.exam.review.willRevoke')}</Text>}
              </Box>
            </Box>
          )
        })}
      </Box>

      <Box sx={{ mt: 2, display: 'flex', alignItems: 'center', gap: 1.5, flexWrap: 'wrap' }}>
        <Field label={t('recruit.exam.review.recommendation')} sx={{ minWidth: 220 }}>
          <Select value={rec} onChange={(v: string) => setRec(v)} options={recOptions} disabled={saving || !!saved} />
        </Field>
        <Text variant="caption" color="text.secondary">{t('recruit.exam.review.recommendationNote')}</Text>
      </Box>

      {error && <Alert type="error" showIcon title={error} style={{ marginTop: 16 }} />}
      {saved && (
        <Alert
          type="success"
          showIcon
          data-testid="review-saved"
          style={{ marginTop: 16 }}
          title={savedGrade
            ? t('recruit.exam.review.savedGraded', { score: savedGrade.total_score, recommendation: recommendationLabel(t, savedGrade.recommendation) })
            : t('recruit.exam.review.savedPartial')}
        />
      )}
    </Modal>
  )
}
