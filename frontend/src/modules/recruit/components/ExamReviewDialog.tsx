import { useState } from 'react'
import { Alert, Button, Form, Input, Modal, Select } from 'antd'
import { useTranslation } from 'react-i18next'
import { Box, Text } from '@/ui'
import { EXAM_RECOMMENDATIONS, type ExamQuestion, type ExamView, type ReviewExamRequest } from '../examApi'
import { dimensionLabel, gradeOf, isChoiceCorrect, isChoiceQuestion, questionTypeLabel, readGrade, recommendationLabel } from '../examUtils'
import { errorMessage } from '../utils'
import { ExamQuestionText } from './ExamQuestionText'
import { useFormValues } from '@/hooks/useFormValues'

interface ExamReviewDialogProps {
  exam: ExamView
  onClose: () => void
  // Saves the review and resolves with the exam as the server recomputed it; rejects when the server refused.
  onSave: (req: ReviewExamRequest) => Promise<ExamView>
}

// What the form holds: a score and a comment per question, and the recommendation. Whether a row was touched and
// whether HR's own score of it was taken away are not values — they are what the save works out of.
interface ReviewFormValues {
  rows: Record<string, { got: string; comment: string }>
  rec: string
}

const parseGot = (text: string, full: number): number | null => (/^\d{1,3}$/.test(text.trim()) && Number(text) <= full ? Number(text) : null)

// One question's box: the outlined card the question, its score and its comment sit in.
const QUESTION_CARD = { p: 1.5, border: 1, borderColor: 'divider', borderRadius: '4px' }
const QUESTION_ROW = { display: 'flex', flexWrap: 'wrap', gap: 1.5, mt: 1, alignItems: 'flex-start' }
// The boxes of one row are spaced by the row's own gap, not by the form's item margin.
const IN_ROW = { marginBottom: 0 }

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
  // The scores, the comments and the recommendation live in the form; the rows that were touched and the ones whose
  // override was taken away are kept beside it, since neither is a value.
  const [form] = Form.useForm<ReviewFormValues>()
  const startRec = exam.review?.recommendation ?? ''
  const initialValues: ReviewFormValues = {
    rows: Object.fromEntries(questions.map((q) => [q.id, {
      got: startingScore(exam, q),
      comment: exam.review?.questions?.[String(q.id)]?.comment ?? '',
    }])),
    rec: startRec,
  }
  const values = useFormValues(form, initialValues)
  const [touched, setTouched] = useState<Set<number>>(new Set())
  const [revoked, setRevoked] = useState<Set<number>>(new Set())
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [saved, setSaved] = useState<ExamView | null>(null)

  // A score box takes a whole number within the question's own score, or nothing at all.
  const scoreProblem = (text: string, full: number): string =>
    (text.trim() !== '' && parseGot(text, full) === null ? t('recruit.exam.review.scoreRange', { full }) : '')
  const gotOf = (id: number) => values.rows[String(id)]?.got ?? ''

  const invalid = questions.filter((q) => touched.has(q.id) && scoreProblem(gotOf(q.id), q.score) !== '').map((q) => q.id)
  const changed = touched.size > 0 || revoked.size > 0 || values.rec !== startRec
  const wasGraded = exam.status === 'graded'

  const touch = (id: number) => setTouched((r) => new Set(r).add(id))
  const untouch = (id: number) => setTouched((r) => { const next = new Set(r); next.delete(id); return next })
  const unrevoke = (id: number) => setRevoked((r) => { const next = new Set(r); next.delete(id); return next })

  const save = async (v: ReviewFormValues) => {
    const body: ReviewExamRequest['questions'] = {}
    for (const q of questions) {
      const had = !!exam.review?.questions?.[String(q.id)]
      const got = v.rows[String(q.id)]?.got ?? ''
      const comment = v.rows[String(q.id)]?.comment ?? ''
      if (revoked.has(q.id)) {
        body[String(q.id)] = null
      } else if (touched.has(q.id)) {
        const score = parseGot(got, q.score)
        if (score !== null) body[String(q.id)] = { got: score, ...(comment.trim() ? { comment: comment.trim() } : {}) }
        else if (had && got.trim() === '') body[String(q.id)] = null
      }
    }
    setSaving(true)
    setError('')
    try {
      const view = await onSave({ questions: body, ...(v.rec !== startRec ? { recommendation: v.rec } : {}) })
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
        <Button key="ok" type="primary" onClick={() => form.submit()} disabled={saving || !changed || invalid.length > 0}>{t('common.action.save')}</Button>,
      ]}
    >
      <Form form={form} layout="vertical" onFinish={(v) => void save(v)} initialValues={initialValues}>
        <Text variant="body2" color="text.secondary" sx={{ mb: 1.5, display: 'block' }}>
          {wasGraded ? t('recruit.exam.review.hintGraded') : t('recruit.exam.review.hintSubmitted')}
        </Text>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
          {questions.map((q, i) => {
            const overridden = !!exam.review?.questions?.[String(q.id)] && !revoked.has(q.id)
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
                  <Form.Item
                    name={['rows', q.id, 'got']}
                    label={t('recruit.exam.review.score', { full: q.score })}
                    style={{ width: 140, ...IN_ROW }}
                    rules={[{
                      validator: (_, value: string) => {
                        const problem = scoreProblem(String(value ?? ''), q.score)
                        return problem ? Promise.reject(new Error(problem)) : Promise.resolve()
                      },
                    }]}
                  >
                    <Input
                      inputMode="numeric"
                      aria-label={t('recruit.exam.review.scoreAria', { n: i + 1 })}
                      onChange={() => { touch(q.id); unrevoke(q.id) }}
                      disabled={saving || !!saved}
                    />
                  </Form.Item>
                  <Form.Item
                    name={['rows', q.id, 'comment']}
                    label={t('recruit.exam.review.comment')}
                    style={{ flex: 1, minWidth: 200, ...IN_ROW }}
                  >
                    <Input
                      maxLength={2000}
                      aria-label={t('recruit.exam.review.commentAria', { n: i + 1 })}
                      onChange={() => { touch(q.id); unrevoke(q.id) }}
                      disabled={saving || !!saved}
                    />
                  </Form.Item>
                  {overridden && (
                    <Button
                      size="small"
                      disabled={saving || !!saved}
                      onClick={() => {
                        // HR's own score of this question goes back to the grader's, and the row counts as changed
                        form.setFieldsValue({ rows: { [q.id]: { got: g ? String(g.ai_got ?? '') : '', comment: '' } } })
                        setRevoked((r) => new Set(r).add(q.id))
                        untouch(q.id)
                      }}
                    >
                      {t('recruit.exam.review.revoke')}
                    </Button>
                  )}
                  {revoked.has(q.id) && <Text variant="caption" color="text.secondary" sx={{ pt: 1 }}>{t('recruit.exam.review.willRevoke')}</Text>}
                </Box>
              </Box>
            )
          })}
        </Box>

        <Box sx={{ mt: 2, display: 'flex', alignItems: 'center', gap: 1.5, flexWrap: 'wrap' }}>
          <Form.Item name="rec" label={t('recruit.exam.review.recommendation')} style={{ minWidth: 220, ...IN_ROW }}>
            <Select options={recOptions} disabled={saving || !!saved} />
          </Form.Item>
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
      </Form>
    </Modal>
  )
}
