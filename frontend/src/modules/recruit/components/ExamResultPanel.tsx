import { Alert, Button, Tag } from 'antd'
import { CheckOutlined as AddedIcon, PlusOutlined as AddIcon } from '@ant-design/icons'
import { useTranslation } from 'react-i18next'
import { Box, Text } from '@/ui'
import type { ExamView } from '../examApi'
import { dimensionLabel, graderLabel, interviewQuestionTexts, readGrade, recommendationLabel, recommendationTone, signalsSummary } from '../examUtils'
import { listJoin } from '@/utils/list'

interface ExamResultPanelProps {
  exam: ExamView
  // the candidate's list of questions for the interview (what is in it decides "add" or "added")
  interviewList: unknown
  canEdit: boolean
  busyQuestion: string | null // the follow-up whose add/remove is on its way
  onAdd: (question: string) => void
  onRemove: (question: string) => void
}

// One follow-up question of the graded paper: the outlined row its text and its button sit in.
const FOLLOWUP = { p: 1, border: '1px solid', borderColor: 'divider', borderRadius: 1, bgcolor: 'background.paper', display: 'flex', alignItems: 'center', gap: 1 }
const LIST = { m: 0, pl: 2.5 }

// What HR reads about a handed-in exam: the signals the browser and the server saw (worded as signals, never as a
// verdict), and, once it is graded, the score by dimension, the words about it, the system's suggestion and the follow-up
// questions that can be put on the interview list with one click.
export function ExamResultPanel({ exam, interviewList, canEdit, busyQuestion, onAdd, onRemove }: ExamResultPanelProps) {
  const { t } = useTranslation()
  const sig = signalsSummary(exam)
  const grade = readGrade(exam)
  const listed = new Set(interviewQuestionTexts(interviewList))
  const shadow = grade?.shadow

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }} data-testid="exam-result">
      <Alert
        type={sig.hasSignal ? 'warning' : 'success'}
        data-testid="exam-signals"
        style={{ alignItems: 'center' }}
        title={
          <Text variant="body2" component="div">
            <b>{t('recruit.exam.signal.title')}</b>
            {sig.hasSignal
              ? ` ${t('recruit.exam.signal.counts', { switches: sig.switchCount, pastes: sig.pasteCount, exits: sig.fullscreenExits })}`
              : ` ${t('recruit.exam.signal.none')}`}
            {sig.usedMinutes !== null && ` · ${t('recruit.exam.signal.used', { minutes: sig.usedMinutes })}`}
            {sig.autoSubmitted && !sig.serverTimeout && ` · ${t('recruit.exam.signal.autoSubmitted')}`}
            {sig.serverTimeout && ` · ${t('recruit.exam.signal.serverTimeout')}`}
            {sig.lateSeconds > 0 && ` · ${t('recruit.exam.signal.late', { seconds: sig.lateSeconds })}`}
            {sig.largePasteQuestions.length > 0 && ` · ${t('recruit.exam.signal.largePaste', { questions: listJoin(sig.largePasteQuestions) })}`}
          </Text>
        }
        description={<Text variant="caption" color="text.secondary">{t('recruit.exam.signal.note')}</Text>}
      />

      {!grade && exam.status !== 'graded' && (
        <Text variant="body2" color="text.secondary">
          {exam.objective_score != null && exam.objective_full != null
            ? t('recruit.exam.result.objectiveOnly', { got: exam.objective_score, full: exam.objective_full })
            : t('recruit.exam.result.notGraded')}
        </Text>
      )}

      {grade && (
        <>
          <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 1 }}>
            <Text variant="h6" component="div" data-testid="exam-result-total">{t('recruit.exam.result.total', { score: grade.total_score })}</Text>
            <Tag color={recommendationTone(grade.recommendation)}>{recommendationLabel(t, grade.recommendation)}</Tag>
            <Text variant="caption" color="text.secondary">
              {grade.recommendation_by === 'hr'
                ? t('recruit.exam.result.byHr', { system: recommendationLabel(t, grade.system_recommendation) })
                : t('recruit.exam.result.bySystem')}
            </Text>
            <Box sx={{ flex: 1 }} />
            <Text variant="caption" color="text.secondary">{t('recruit.exam.result.gradedBy', { grader: graderLabel(t, grade.grader) })}{grade.model ? ` · ${grade.model}` : ''}</Text>
          </Box>

          <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1 }} data-testid="exam-dimensions">
            {Object.entries(grade.dimension_scores ?? {}).map(([dim, v]) => (
              <Tag key={dim}>{`${dimensionLabel(t, dim)} ${v.got}/${v.full}`}</Tag>
            ))}
          </Box>

          {grade.overall_comment && (
            <Box>
              <Text variant="subtitle2">{t('recruit.exam.result.overall')}</Text>
              <Text variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{grade.overall_comment}</Text>
            </Box>
          )}
          {grade.strengths?.length > 0 && (
            <Box>
              <Text variant="subtitle2" color="success.main">{t('recruit.exam.result.strengths')}</Text>
              <Box component="ul" sx={LIST}>{grade.strengths.map((s, i) => <Text key={i} component="li" variant="body2">{s}</Text>)}</Box>
            </Box>
          )}
          {grade.weaknesses?.length > 0 && (
            <Box>
              <Text variant="subtitle2" color="error.main">{t('recruit.exam.result.weaknesses')}</Text>
              <Box component="ul" sx={LIST}>{grade.weaknesses.map((s, i) => <Text key={i} component="li" variant="body2">{s}</Text>)}</Box>
            </Box>
          )}

          {grade.interview_followups?.length > 0 && (
            <Box data-testid="exam-followups">
              <Text variant="subtitle2">{t('recruit.exam.result.followups')}</Text>
              <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75, mt: 0.5 }}>
                {grade.interview_followups.map((q, i) => {
                  const added = listed.has(q.trim())
                  return (
                    <Box key={i} sx={FOLLOWUP}>
                      <Text variant="body2" sx={{ flex: 1, minWidth: 0, overflowWrap: 'anywhere' }}>{q}</Text>
                      {canEdit && (
                        <Button
                          size="small"
                          type={added ? 'text' : 'default'}
                          icon={added ? <AddedIcon aria-hidden /> : <AddIcon aria-hidden />}
                          disabled={busyQuestion === q}
                          onClick={() => (added ? onRemove(q) : onAdd(q))}
                          aria-label={added ? t('recruit.exam.result.removeFollowupAria', { question: q }) : t('recruit.exam.result.addFollowupAria', { question: q })}
                        >
                          {added ? t('recruit.exam.result.added') : t('recruit.exam.result.addFollowup')}
                        </Button>
                      )}
                    </Box>
                  )
                })}
              </Box>
            </Box>
          )}

          {shadow && (
            <Alert
              type="info"
              showIcon
              data-testid="exam-shadow"
              title={<Text variant="subtitle2">{t('recruit.exam.shadow.title')}</Text>}
              description={
                <>
                  <Text variant="body2" sx={{ display: 'block' }}>{t('recruit.exam.shadow.note')}</Text>
                  {shadow.error ? (
                    <Text variant="body2" sx={{ display: 'block' }}>{t('recruit.exam.shadow.failed', { code: shadow.error })}</Text>
                  ) : (
                    <Box component="ul" sx={LIST}>
                      {(shadow.questions ?? []).map((q) => (
                        <Text key={q.id} component="li" variant="body2">
                          {t('recruit.exam.shadow.question', { id: q.id, got: q.got, full: q.full, llm: q.llm_got ?? '-' })}
                          {q.needs_review ? ` · ${t('recruit.exam.question.needsReview')}` : ''}
                        </Text>
                      ))}
                    </Box>
                  )}
                </>
              }
            />
          )}
        </>
      )}
    </Box>
  )
}
