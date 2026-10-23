import { Box, Chip, Paper, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import type { ExamAnswers, ExamGradeResult, ExamPaper, ExamQuestion } from '../examApi'
import { answerText, dimensionLabel, gradeOf, isAnswered, questionTypeLabel } from '../examUtils'
import { ExamQuestionText } from './ExamQuestionText'

interface ExamQuestionListProps {
  paper: ExamPaper
  answers: ExamAnswers
  grade: ExamGradeResult | null
  showAnswers: boolean // the candidate handed the exam in: an empty answer is then "not answered"
}

// Whether a choice answer is the reference one (letters in any order); undefined for a question that is not a choice.
function choiceCorrect(q: ExamQuestion, answer: unknown): boolean | undefined {
  if (q.type !== 'single_choice' && q.type !== 'multiple_choice') return undefined
  const norm = (v: unknown) => (Array.isArray(v) ? [...v].map(String).sort().join(',') : typeof v === 'string' ? v : '')
  return norm(answer) !== '' && norm(answer) === norm(q.answer)
}

// The questions of an exam one by one, for HR: the text, the options, the reference answer and the scoring points, what the
// candidate answered and, when it is graded, the score and the words about it. The candidate's answer is shown as text,
// whatever it contains.
export function ExamQuestionList({ paper, answers, grade, showAnswers }: ExamQuestionListProps) {
  const { t } = useTranslation()
  if (paper.questions.length === 0) return <Typography variant="body2" color="text.secondary">{t('recruit.exam.question.none')}</Typography>

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
      {paper.questions.map((q, i) => {
        const key = String(q.id)
        const answer = answers[key]
        const answered = isAnswered(answer)
        const g = gradeOf(grade, q.id)
        const correct = choiceCorrect(q, answer)
        const isChoice = q.type === 'single_choice' || q.type === 'multiple_choice'
        return (
          <Paper key={q.id} variant="outlined" sx={{ p: 1.5 }} data-testid="exam-detail-question">
            <Box sx={{ display: 'flex', gap: 1, alignItems: 'flex-start' }}>
              <Typography sx={{ fontWeight: 600, flexShrink: 0 }}>{i + 1}.</Typography>
              <Box sx={{ flex: 1, minWidth: 0 }}>
                <ExamQuestionText text={q.question} />
                <Typography variant="caption" color="text.secondary">
                  {t('recruit.exam.public.questionMeta', { dimension: dimensionLabel(t, q.dimension), type: questionTypeLabel(t, q.type), score: q.score })}
                </Typography>
              </Box>
            </Box>

            {isChoice && (q.options?.length ?? 0) > 0 && (
              <Box component="ul" sx={{ m: 0, mt: 0.5, pl: 5, listStyle: 'none' }}>
                {q.options!.map((opt, j) => <Typography key={j} component="li" variant="body2" color="text.secondary">{opt}</Typography>)}
              </Box>
            )}
            {isChoice && (
              <Typography variant="body2" sx={{ mt: 0.5, pl: 3 }}>
                {t('recruit.exam.question.reference')}<b>{answerText(q.answer as string | string[])}</b>
              </Typography>
            )}
            {!isChoice && (q.scoring_points?.length ?? 0) > 0 && (
              <Box sx={{ mt: 0.5, pl: 3 }}>
                <Typography variant="caption" color="text.secondary">{t('recruit.exam.question.points')}</Typography>
                <Box component="ul" sx={{ m: 0, pl: 2.5 }}>
                  {q.scoring_points!.map((p, j) => <Typography key={j} component="li" variant="body2">{p}</Typography>)}
                </Box>
              </Box>
            )}

            {showAnswers && (
              <Box sx={{ mt: 1, pl: 3 }}>
                <Typography variant="caption" color="text.secondary">{t('recruit.exam.question.candidate')}</Typography>
                {answered ? (
                  isChoice ? (
                    <Typography variant="body2" sx={{ fontWeight: 600 }} color={correct ? 'success.main' : 'error.main'}>{answerText(answer)}</Typography>
                  ) : (
                    <Box
                      component="pre"
                      data-testid="exam-answer-text"
                      sx={{ m: 0, mt: 0.25, p: 1, bgcolor: 'grey.50', border: 1, borderColor: 'divider', borderRadius: 1, whiteSpace: 'pre-wrap', overflowWrap: 'anywhere', fontFamily: q.type === 'code' ? 'monospace' : 'inherit', fontSize: q.type === 'code' ? 13 : 14 }}
                    >
                      {answerText(answer)}
                    </Box>
                  )
                ) : (
                  <Typography variant="body2" color="text.disabled">{t('recruit.exam.question.unanswered')}</Typography>
                )}
              </Box>
            )}

            {g && (
              <Box sx={{ mt: 1, pl: 3, display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 1 }}>
                <Chip size="small" color="primary" variant="outlined" label={t('recruit.exam.question.score', { got: g.got, full: g.full })} />
                {g.overridden && <Chip size="small" color="info" variant="outlined" label={t('recruit.exam.question.reviewed', { got: g.ai_got ?? 0 })} />}
                {g.needs_review && <Chip size="small" color="warning" label={t('recruit.exam.question.needsReview')} />}
                {g.comment && <Typography variant="body2" color="text.secondary" sx={{ flexBasis: '100%' }}>{g.comment}</Typography>}
                {g.review_comment && <Typography variant="body2" sx={{ flexBasis: '100%' }}>{t('recruit.exam.question.hrComment', { comment: g.review_comment })}</Typography>}
              </Box>
            )}
          </Paper>
        )
      })}
    </Box>
  )
}
