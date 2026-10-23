import { useState } from 'react'
import {
  Alert, Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, MenuItem, Paper, TextField, Typography,
} from '@mui/material'
import { useTranslation } from 'react-i18next'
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

  return (
    <Dialog open onClose={saving ? undefined : onClose} maxWidth="md" fullWidth scroll="paper">
      <DialogTitle>{t('recruit.exam.review.title')}</DialogTitle>
      <DialogContent dividers>
        <Typography variant="body2" color="text.secondary" sx={{ mb: 1.5 }}>
          {wasGraded ? t('recruit.exam.review.hintGraded') : t('recruit.exam.review.hintSubmitted')}
        </Typography>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
          {questions.map((q, i) => {
            const r = rows[q.id]
            const overridden = !!exam.review?.questions?.[String(q.id)] && !r.revoke
            const bad = invalid.includes(q.id)
            const g = gradeOf(readGrade(exam), q.id)
            return (
              <Paper key={q.id} variant="outlined" sx={{ p: 1.5 }} data-testid="review-question">
                <Box sx={{ display: 'flex', gap: 1 }}>
                  <Typography sx={{ fontWeight: 600 }}>{i + 1}.</Typography>
                  <Box sx={{ flex: 1, minWidth: 0 }}>
                    <ExamQuestionText text={q.question} />
                    <Typography variant="caption" color="text.secondary">
                      {t('recruit.exam.public.questionMeta', { dimension: dimensionLabel(t, q.dimension), type: questionTypeLabel(t, q.type), score: q.score })}
                      {isChoiceQuestion(q) ? ` · ${t('recruit.exam.review.byCode')}` : ''}
                      {g && g.ai_got != null && !isChoiceQuestion(q) ? ` · ${t('recruit.exam.review.graderGave', { got: g.ai_got })}` : ''}
                    </Typography>
                  </Box>
                </Box>
                <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1.5, mt: 1, alignItems: 'flex-start' }}>
                  <TextField
                    size="small"
                    label={t('recruit.exam.review.score', { full: q.score })}
                    value={r.got}
                    onChange={(e) => set(q.id, { got: e.target.value, revoke: false })}
                    error={bad}
                    helperText={bad ? t('recruit.exam.review.scoreRange', { full: q.score }) : ' '}
                    disabled={saving || !!saved}
                    slotProps={{ htmlInput: { inputMode: 'numeric', 'aria-label': t('recruit.exam.review.scoreAria', { n: i + 1 }) } }}
                    sx={{ width: 140 }}
                  />
                  <TextField
                    size="small"
                    label={t('recruit.exam.review.comment')}
                    value={r.comment}
                    onChange={(e) => set(q.id, { comment: e.target.value, revoke: false })}
                    disabled={saving || !!saved}
                    slotProps={{ htmlInput: { maxLength: 2000, 'aria-label': t('recruit.exam.review.commentAria', { n: i + 1 }) } }}
                    sx={{ flex: 1, minWidth: 200 }}
                  />
                  {overridden && (
                    <Button size="small" disabled={saving || !!saved} onClick={() => set(q.id, { revoke: true, got: g ? String(g.ai_got ?? '') : '', comment: '' })}>{t('recruit.exam.review.revoke')}</Button>
                  )}
                  {r.revoke && <Typography variant="caption" color="text.secondary" sx={{ pt: 1 }}>{t('recruit.exam.review.willRevoke')}</Typography>}
                </Box>
              </Paper>
            )
          })}
        </Box>

        <Box sx={{ mt: 2, display: 'flex', alignItems: 'center', gap: 1.5, flexWrap: 'wrap' }}>
          <TextField
            select
            size="small"
            label={t('recruit.exam.review.recommendation')}
            value={rec}
            onChange={(e) => setRec(e.target.value)}
            disabled={saving || !!saved}
            sx={{ minWidth: 220 }}
          >
            <MenuItem value="">{t('recruit.exam.review.keepSystem')}</MenuItem>
            {EXAM_RECOMMENDATIONS.map((v) => <MenuItem key={v} value={v}>{recommendationLabel(t, v)}</MenuItem>)}
          </TextField>
          <Typography variant="caption" color="text.secondary">{t('recruit.exam.review.recommendationNote')}</Typography>
        </Box>

        {error && <Alert severity="error" sx={{ mt: 2 }}>{error}</Alert>}
        {saved && (
          <Alert severity="success" sx={{ mt: 2 }} data-testid="review-saved">
            {savedGrade
              ? t('recruit.exam.review.savedGraded', { score: savedGrade.total_score, recommendation: recommendationLabel(t, savedGrade.recommendation) })
              : t('recruit.exam.review.savedPartial')}
          </Alert>
        )}
      </DialogContent>
      <DialogActions>
        {saved ? (
          <Button variant="contained" onClick={onClose}>{t('common.action.close')}</Button>
        ) : (
          <>
            <Button onClick={onClose} disabled={saving}>{t('common.action.cancel')}</Button>
            <Button variant="contained" onClick={() => void save()} disabled={saving || !changed || invalid.length > 0}>{t('common.action.save')}</Button>
          </>
        )}
      </DialogActions>
    </Dialog>
  )
}
