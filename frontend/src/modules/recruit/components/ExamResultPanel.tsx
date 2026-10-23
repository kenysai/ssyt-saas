import { Alert, Box, Button, Chip, Paper, Typography } from '@mui/material'
import { Check as AddedIcon, PlaylistAdd as AddIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import type { ExamView } from '../examApi'
import { dimensionLabel, graderLabel, interviewQuestionTexts, readGrade, recommendationLabel, recommendationTone, signalsSummary } from '../examUtils'

interface ExamResultPanelProps {
  exam: ExamView
  // the candidate's list of questions for the interview (what is in it decides "add" or "added")
  interviewList: unknown
  canEdit: boolean
  busyQuestion: string | null // the follow-up whose add/remove is on its way
  onAdd: (question: string) => void
  onRemove: (question: string) => void
}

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
      <Alert severity={sig.hasSignal ? 'warning' : 'success'} icon={false} data-testid="exam-signals" sx={{ alignItems: 'center' }}>
        <Typography variant="body2" component="div">
          <b>{t('recruit.exam.signal.title')}</b>
          {sig.hasSignal
            ? ` ${t('recruit.exam.signal.counts', { switches: sig.switchCount, pastes: sig.pasteCount, exits: sig.fullscreenExits })}`
            : ` ${t('recruit.exam.signal.none')}`}
          {sig.usedMinutes !== null && ` · ${t('recruit.exam.signal.used', { minutes: sig.usedMinutes })}`}
          {sig.autoSubmitted && !sig.serverTimeout && ` · ${t('recruit.exam.signal.autoSubmitted')}`}
          {sig.serverTimeout && ` · ${t('recruit.exam.signal.serverTimeout')}`}
          {sig.lateSeconds > 0 && ` · ${t('recruit.exam.signal.late', { seconds: sig.lateSeconds })}`}
          {sig.largePasteQuestions.length > 0 && ` · ${t('recruit.exam.signal.largePaste', { questions: sig.largePasteQuestions.join('、') })}`}
        </Typography>
        <Typography variant="caption" color="text.secondary">{t('recruit.exam.signal.note')}</Typography>
      </Alert>

      {!grade && exam.status !== 'graded' && (
        <Typography variant="body2" color="text.secondary">
          {exam.objective_score != null && exam.objective_full != null
            ? t('recruit.exam.result.objectiveOnly', { got: exam.objective_score, full: exam.objective_full })
            : t('recruit.exam.result.notGraded')}
        </Typography>
      )}

      {grade && (
        <>
          <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 1 }}>
            <Typography variant="h6" component="div" data-testid="exam-result-total">{t('recruit.exam.result.total', { score: grade.total_score })}</Typography>
            <Chip size="small" color={recommendationTone(grade.recommendation)} label={recommendationLabel(t, grade.recommendation)} />
            <Typography variant="caption" color="text.secondary">
              {grade.recommendation_by === 'hr'
                ? t('recruit.exam.result.byHr', { system: recommendationLabel(t, grade.system_recommendation) })
                : t('recruit.exam.result.bySystem')}
            </Typography>
            <Box sx={{ flex: 1 }} />
            <Typography variant="caption" color="text.secondary">{t('recruit.exam.result.gradedBy', { grader: graderLabel(t, grade.grader) })}{grade.model ? ` · ${grade.model}` : ''}</Typography>
          </Box>

          <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1 }} data-testid="exam-dimensions">
            {Object.entries(grade.dimension_scores ?? {}).map(([dim, v]) => (
              <Chip key={dim} size="small" variant="outlined" label={`${dimensionLabel(t, dim)} ${v.got}/${v.full}`} />
            ))}
          </Box>

          {grade.overall_comment && (
            <Box>
              <Typography variant="subtitle2">{t('recruit.exam.result.overall')}</Typography>
              <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{grade.overall_comment}</Typography>
            </Box>
          )}
          {grade.strengths?.length > 0 && (
            <Box>
              <Typography variant="subtitle2" color="success.main">{t('recruit.exam.result.strengths')}</Typography>
              <Box component="ul" sx={{ m: 0, pl: 2.5 }}>{grade.strengths.map((s, i) => <Typography key={i} component="li" variant="body2">{s}</Typography>)}</Box>
            </Box>
          )}
          {grade.weaknesses?.length > 0 && (
            <Box>
              <Typography variant="subtitle2" color="error.main">{t('recruit.exam.result.weaknesses')}</Typography>
              <Box component="ul" sx={{ m: 0, pl: 2.5 }}>{grade.weaknesses.map((s, i) => <Typography key={i} component="li" variant="body2">{s}</Typography>)}</Box>
            </Box>
          )}

          {grade.interview_followups?.length > 0 && (
            <Box data-testid="exam-followups">
              <Typography variant="subtitle2">{t('recruit.exam.result.followups')}</Typography>
              <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75, mt: 0.5 }}>
                {grade.interview_followups.map((q, i) => {
                  const added = listed.has(q.trim())
                  return (
                    <Paper key={i} variant="outlined" sx={{ p: 1, display: 'flex', alignItems: 'center', gap: 1 }}>
                      <Typography variant="body2" sx={{ flex: 1, minWidth: 0, overflowWrap: 'anywhere' }}>{q}</Typography>
                      {canEdit && (
                        <Button
                          size="small"
                          variant={added ? 'text' : 'outlined'}
                          color={added ? 'success' : 'primary'}
                          startIcon={added ? <AddedIcon /> : <AddIcon />}
                          disabled={busyQuestion === q}
                          onClick={() => (added ? onRemove(q) : onAdd(q))}
                          aria-label={added ? t('recruit.exam.result.removeFollowupAria', { question: q }) : t('recruit.exam.result.addFollowupAria', { question: q })}
                        >
                          {added ? t('recruit.exam.result.added') : t('recruit.exam.result.addFollowup')}
                        </Button>
                      )}
                    </Paper>
                  )
                })}
              </Box>
            </Box>
          )}

          {shadow && (
            <Alert severity="info" data-testid="exam-shadow">
              <Typography variant="subtitle2">{t('recruit.exam.shadow.title')}</Typography>
              <Typography variant="body2">{t('recruit.exam.shadow.note')}</Typography>
              {shadow.error ? (
                <Typography variant="body2">{t('recruit.exam.shadow.failed', { code: shadow.error })}</Typography>
              ) : (
                <Box component="ul" sx={{ m: 0, pl: 2.5 }}>
                  {(shadow.questions ?? []).map((q) => (
                    <Typography key={q.id} component="li" variant="body2">
                      {t('recruit.exam.shadow.question', { id: q.id, got: q.got, full: q.full, llm: q.llm_got ?? '-' })}
                      {q.needs_review ? ` · ${t('recruit.exam.question.needsReview')}` : ''}
                    </Typography>
                  ))}
                </Box>
              )}
            </Alert>
          )}
        </>
      )}
    </Box>
  )
}
