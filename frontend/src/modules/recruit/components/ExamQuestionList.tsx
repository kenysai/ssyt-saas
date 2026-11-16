import { Tag } from 'antd'
import { useTranslation } from 'react-i18next'
import { Box, Text } from '@/ui'
import type { ExamAnswers, ExamGradeResult, ExamPaper } from '../examApi'
import { answerText, dimensionLabel, gradeOf, isAnswered, isChoiceCorrect, isChoiceQuestion, questionTypeLabel } from '../examUtils'
import { ExamQuestionText } from './ExamQuestionText'

interface ExamQuestionListProps {
  paper: ExamPaper
  answers: ExamAnswers
  grade: ExamGradeResult | null
  showAnswers: boolean // the candidate handed the exam in: an empty answer is then "not answered"
}

// One question of the paper as HR reads it: the outlined card the number, the text and the answers sit in.
const CARD = { p: 1.5, border: '1px solid', borderColor: 'divider', borderRadius: 1, bgcolor: 'background.paper' }
const OPTIONS = { m: 0, mt: 0.5, pl: 5, listStyle: 'none' }
const SCORING_POINTS = { m: 0, pl: 2.5 }
// The candidate's own words: the words of a code answer keep the monospace font they were typed in.
const answerBox = (code: boolean) => ({
  m: 0,
  mt: 0.25,
  p: 1,
  bgcolor: 'grey.50',
  border: 1,
  borderColor: 'divider',
  borderRadius: 1,
  whiteSpace: 'pre-wrap',
  overflowWrap: 'anywhere',
  fontFamily: code ? 'monospace' : 'inherit',
  fontSize: code ? 13 : 14,
})

// The questions of an exam one by one, for HR: the text, the options, the reference answer and the scoring points, what the
// candidate answered and, when it is graded, the score and the words about it. The candidate's answer is shown as text,
// whatever it contains.
export function ExamQuestionList({ paper, answers, grade, showAnswers }: ExamQuestionListProps) {
  const { t } = useTranslation()
  if (paper.questions.length === 0) return <Text variant="body2" color="text.secondary">{t('recruit.exam.question.none')}</Text>

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
      {paper.questions.map((q, i) => {
        const key = String(q.id)
        const answer = answers[key]
        const answered = isAnswered(answer)
        const g = gradeOf(grade, q.id)
        const correct = isChoiceCorrect(q, answer)
        const isChoice = isChoiceQuestion(q)
        return (
          <Box key={q.id} sx={CARD} data-testid="exam-detail-question">
            <Box sx={{ display: 'flex', gap: 1, alignItems: 'flex-start' }}>
              <Text sx={{ fontWeight: 600, flexShrink: 0 }}>{i + 1}.</Text>
              <Box sx={{ flex: 1, minWidth: 0 }}>
                <ExamQuestionText text={q.question} />
                <Text variant="caption" color="text.secondary">
                  {t('recruit.exam.public.questionMeta', { dimension: dimensionLabel(t, q.dimension), type: questionTypeLabel(t, q.type), score: q.score })}
                </Text>
              </Box>
            </Box>

            {isChoice && (q.options?.length ?? 0) > 0 && (
              <Box component="ul" sx={OPTIONS}>
                {q.options!.map((opt, j) => <Text key={j} component="li" variant="body2" color="text.secondary">{opt}</Text>)}
              </Box>
            )}
            {isChoice && (
              <Text variant="body2" sx={{ mt: 0.5, pl: 3 }}>
                {t('recruit.exam.question.reference')}<b>{answerText(q.answer as string | string[])}</b>
              </Text>
            )}
            {!isChoice && (q.scoring_points?.length ?? 0) > 0 && (
              <Box sx={{ mt: 0.5, pl: 3 }}>
                <Text variant="caption" color="text.secondary">{t('recruit.exam.question.points')}</Text>
                <Box component="ul" sx={SCORING_POINTS}>
                  {q.scoring_points!.map((p, j) => <Text key={j} component="li" variant="body2">{p}</Text>)}
                </Box>
              </Box>
            )}

            {showAnswers && (
              <Box sx={{ mt: 1, pl: 3 }}>
                <Text variant="caption" color="text.secondary">{t('recruit.exam.question.candidate')}</Text>
                {answered ? (
                  isChoice ? (
                    <Text variant="body2" sx={{ fontWeight: 600 }} color={correct ? 'success.main' : 'error.main'}>{answerText(answer)}</Text>
                  ) : (
                    <Box
                      component="pre"
                      data-testid="exam-answer-text"
                      sx={answerBox(q.type === 'code')}
                    >
                      {answerText(answer)}
                    </Box>
                  )
                ) : (
                  <Text variant="body2" color="text.disabled">{t('recruit.exam.question.unanswered')}</Text>
                )}
              </Box>
            )}

            {g && (
              <Box sx={{ mt: 1, pl: 3, display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 1 }}>
                <Tag color="blue">{t('recruit.exam.question.score', { got: g.got, full: g.full })}</Tag>
                {g.overridden && <Tag color="processing">{t('recruit.exam.question.reviewed', { got: g.ai_got ?? 0 })}</Tag>}
                {g.needs_review && <Tag color="warning">{t('recruit.exam.question.needsReview')}</Tag>}
                {g.comment && <Text variant="body2" color="text.secondary" sx={{ flexBasis: '100%' }}>{g.comment}</Text>}
                {g.review_comment && <Text variant="body2" sx={{ flexBasis: '100%' }}>{t('recruit.exam.question.hrComment', { comment: g.review_comment })}</Text>}
              </Box>
            )}
          </Box>
        )
      })}
    </Box>
  )
}
