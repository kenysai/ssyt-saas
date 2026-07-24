import { useState, useEffect } from 'react'
import {
  Box,
  Button,
  Card,
  CardContent,
  Typography,
  Chip,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  TextField,
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  CircularProgress,
  Grid,
  IconButton,
} from '@mui/material'
import { AutoAwesome as AutoAwesomeIcon, Link as LinkIcon, Delete as DeleteIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import { examApi, type WrittenExam, type ExamDifficulty, type GradeResult } from '@/modules/exam/api'
import type { Candidate } from '../api'
import { useToast, ConfirmDialog } from '@/components'

interface CandidateExamSectionProps {
  candidate: Candidate
}

type StreamState = 'idle' | 'running' | 'done' | 'error'

const examStatusText: Record<string, string> = {
  draft: '待发送',
  sent: '已发送',
  submitted: '待评分',
  graded: '已评分',
  expired: '已过期',
  void: '已作废',
}

const examStatusColor: Record<string, 'default' | 'primary' | 'success' | 'error' | 'warning'> = {
  draft: 'default',
  sent: 'primary',
  submitted: 'warning',
  graded: 'success',
  expired: 'default',
  void: 'error',
}

const difficultyText: Record<string, string> = {
  junior: '初级',
  intermediate: '中级',
  senior: '高级',
}

const emptyGenerateForm = {
  difficulty: 'intermediate' as ExamDifficulty,
  single_choice: '',
  multiple_choice: '',
  short_answer: '',
  code: '',
  time_limit_minutes: '',
}

// Written-exam management, scoped to the candidate directly (the backend's
// GenerateExam/GradeExam are keyed by candidate_id/exam_id, not
// application_id - it internally resolves the most-recent Application's job
// for JD context, same simplification as the interview/offer sections).
export function CandidateExamSection({ candidate }: CandidateExamSectionProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const [exams, setExams] = useState<WrittenExam[]>([])
  const [loading, setLoading] = useState(false)

  const [generateOpen, setGenerateOpen] = useState(false)
  const [generateForm, setGenerateForm] = useState(emptyGenerateForm)
  const [generateState, setGenerateState] = useState<StreamState>('idle')
  const [generateText, setGenerateText] = useState('')

  const [gradingExamId, setGradingExamId] = useState<number | null>(null)
  const [gradeState, setGradeState] = useState<StreamState>('idle')
  const [gradeText, setGradeText] = useState('')

  const [linkResult, setLinkResult] = useState<{ link: string; expires_at: string } | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<WrittenExam | null>(null)
  const [resultTarget, setResultTarget] = useState<WrittenExam | null>(null)

  const loadExams = async () => {
    setLoading(true)
    try {
      const res = await examApi.list(candidate.id)
      if (res.success && res.data) setExams(res.data)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    loadExams()
  }, [candidate.id])

  const handleGenerate = async () => {
    setGenerateOpen(false)
    setGenerateState('running')
    setGenerateText('')
    try {
      await examApi.generate(
        candidate.id,
        {
          difficulty: generateForm.difficulty,
          single_choice: generateForm.single_choice ? Number(generateForm.single_choice) : undefined,
          multiple_choice: generateForm.multiple_choice ? Number(generateForm.multiple_choice) : undefined,
          short_answer: generateForm.short_answer ? Number(generateForm.short_answer) : undefined,
          code: generateForm.code ? Number(generateForm.code) : undefined,
          time_limit_minutes: generateForm.time_limit_minutes ? Number(generateForm.time_limit_minutes) : undefined,
        },
        (event) => {
          if (event.stage === 'delta' && event.text) {
            setGenerateText((prev) => prev + event.text)
          } else if (event.stage === 'saved') {
            setGenerateState('done')
            loadExams()
          } else if (event.stage === 'error') {
            setGenerateState('error')
            toast.error(event.msg || t('hr.candidate.exam.generateFailed'))
          }
        }
      )
    } catch {
      setGenerateState('error')
      toast.error(t('hr.candidate.exam.generateFailed'))
    }
  }

  const handleSend = async (exam: WrittenExam) => {
    const res = await examApi.send(exam.id)
    if (res.success && res.data) {
      const url = `${window.location.origin}/public/exam/${res.data.token}`
      setLinkResult({ link: url, expires_at: res.data.expires_at })
      try {
        await navigator.clipboard.writeText(url)
        toast.success(t('hr.candidate.exam.linkCopied'))
      } catch {
        // clipboard unavailable - link is still shown in dialog
      }
      loadExams()
    } else {
      toast.error(res.error?.message || t('hr.candidate.exam.sendFailed'))
    }
  }

  const handleGrade = async (exam: WrittenExam) => {
    setGradingExamId(exam.id)
    setGradeState('running')
    setGradeText('')
    try {
      await examApi.grade(exam.id, (event) => {
        if (event.stage === 'delta' && event.text) {
          setGradeText((prev) => prev + event.text)
        } else if (event.stage === 'saved') {
          setGradeState('done')
          loadExams()
        } else if (event.stage === 'error') {
          setGradeState('error')
          toast.error(event.msg || t('hr.candidate.exam.gradeFailed'))
        }
      })
    } catch {
      setGradeState('error')
      toast.error(t('hr.candidate.exam.gradeFailed'))
    }
  }

  const handleDelete = async () => {
    if (!deleteTarget) return
    const res = await examApi.delete(deleteTarget.id)
    if (res.success) {
      toast.success(t('hr.candidate.exam.deleteSuccess'))
      setDeleteTarget(null)
      loadExams()
    } else {
      toast.error(res.error?.message || t('hr.candidate.exam.deleteFailed'))
    }
  }

  const resultData: GradeResult | null = resultTarget?.grade_result ? JSON.parse(resultTarget.grade_result) : null

  return (
    <Card variant="outlined" sx={{ mb: 2 }}>
      <CardContent>
        <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 1 }}>
          <Typography variant="subtitle2">{t('hr.candidate.exam.title')}</Typography>
          <Button
            size="small"
            startIcon={generateState === 'running' ? <CircularProgress size={14} /> : <AutoAwesomeIcon />}
            disabled={generateState === 'running'}
            onClick={() => setGenerateOpen(true)}
          >
            {t('hr.candidate.exam.generate')}
          </Button>
        </Box>

        {(generateState === 'running' || generateState === 'error') && (
          <Box sx={{ mb: 1.5, p: 1.5, border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>
            <Typography variant="body2" color="text.secondary" sx={{ whiteSpace: 'pre-wrap' }}>
              {generateText || (generateState === 'running' ? t('hr.candidate.exam.generating') : '')}
            </Typography>
            {generateState === 'error' && !generateText && (
              <Typography variant="body2" color="error">{t('hr.candidate.exam.generateFailed')}</Typography>
            )}
          </Box>
        )}

        {!loading && exams.length === 0 && (
          <Typography variant="body2" color="text.secondary">{t('hr.candidate.exam.none')}</Typography>
        )}

        {exams.map((exam) => (
          <Box key={exam.id} sx={{ mb: 1.5, p: 1.5, border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>
            <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <Typography variant="body2">
                <strong>{difficultyText[exam.difficulty] || exam.difficulty}</strong>
                {exam.total_score != null ? ` · ${exam.total_score} ${t('hr.candidate.exam.points')}` : ''}
                {exam.ai_recommendation ? ` · ${exam.ai_recommendation}` : ''}
              </Typography>
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
                <Chip size="small" label={examStatusText[exam.status] || exam.status} color={examStatusColor[exam.status] || 'default'} />
                <IconButton size="small" onClick={() => setDeleteTarget(exam)}>
                  <DeleteIcon fontSize="small" />
                </IconButton>
              </Box>
            </Box>

            <Box sx={{ display: 'flex', gap: 1, mt: 1, flexWrap: 'wrap' }}>
              {exam.status === 'draft' && (
                <Button size="small" variant="outlined" onClick={() => handleSend(exam)}>
                  {t('hr.candidate.exam.send')}
                </Button>
              )}
              {exam.status === 'sent' && (
                <Button size="small" startIcon={<LinkIcon fontSize="small" />} onClick={() => handleSend(exam)}>
                  {t('hr.candidate.exam.generateLink')}
                </Button>
              )}
              {(exam.status === 'submitted' || exam.status === 'graded') && (
                <Button
                  size="small"
                  variant="outlined"
                  startIcon={gradingExamId === exam.id && gradeState === 'running' ? <CircularProgress size={14} /> : <AutoAwesomeIcon />}
                  disabled={gradingExamId === exam.id && gradeState === 'running'}
                  onClick={() => handleGrade(exam)}
                >
                  {exam.status === 'graded' ? t('hr.candidate.exam.regrade') : t('hr.candidate.exam.grade')}
                </Button>
              )}
              {exam.status === 'graded' && (
                <Button size="small" onClick={() => setResultTarget(exam)}>
                  {t('hr.candidate.exam.viewResult')}
                </Button>
              )}
            </Box>

            {gradingExamId === exam.id && (gradeState === 'running' || gradeState === 'error') && (
              <Box sx={{ mt: 1 }}>
                <Typography variant="body2" color="text.secondary" sx={{ whiteSpace: 'pre-wrap' }}>
                  {gradeText || (gradeState === 'running' ? t('hr.candidate.exam.grading') : '')}
                </Typography>
                {gradeState === 'error' && !gradeText && (
                  <Typography variant="body2" color="error">{t('hr.candidate.exam.gradeFailed')}</Typography>
                )}
              </Box>
            )}
          </Box>
        ))}
      </CardContent>

      {/* Generate Dialog */}
      <Dialog open={generateOpen} onClose={() => setGenerateOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('hr.candidate.exam.generateTitle')}</DialogTitle>
        <DialogContent>
          <Grid container spacing={2} sx={{ pt: 1 }}>
            <Grid size={{ xs: 12 }}>
              <FormControl fullWidth>
                <InputLabel>{t('hr.candidate.exam.difficulty')}</InputLabel>
                <Select
                  value={generateForm.difficulty}
                  label={t('hr.candidate.exam.difficulty')}
                  onChange={(e) => setGenerateForm({ ...generateForm, difficulty: e.target.value as ExamDifficulty })}
                >
                  <MenuItem value="junior">{difficultyText.junior}</MenuItem>
                  <MenuItem value="intermediate">{difficultyText.intermediate}</MenuItem>
                  <MenuItem value="senior">{difficultyText.senior}</MenuItem>
                </Select>
              </FormControl>
            </Grid>
            <Grid size={{ xs: 6 }}>
              <TextField label={t('hr.candidate.exam.singleChoice')} type="number" fullWidth value={generateForm.single_choice} onChange={(e) => setGenerateForm({ ...generateForm, single_choice: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 6 }}>
              <TextField label={t('hr.candidate.exam.multipleChoice')} type="number" fullWidth value={generateForm.multiple_choice} onChange={(e) => setGenerateForm({ ...generateForm, multiple_choice: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 6 }}>
              <TextField label={t('hr.candidate.exam.shortAnswer')} type="number" fullWidth value={generateForm.short_answer} onChange={(e) => setGenerateForm({ ...generateForm, short_answer: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 6 }}>
              <TextField label={t('hr.candidate.exam.code')} type="number" fullWidth value={generateForm.code} onChange={(e) => setGenerateForm({ ...generateForm, code: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12 }}>
              <TextField label={t('hr.candidate.exam.timeLimitMinutes')} type="number" fullWidth value={generateForm.time_limit_minutes} onChange={(e) => setGenerateForm({ ...generateForm, time_limit_minutes: e.target.value })} helperText={t('hr.candidate.exam.timeLimitHelper')} />
            </Grid>
          </Grid>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setGenerateOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleGenerate}>{t('hr.candidate.exam.generate')}</Button>
        </DialogActions>
      </Dialog>

      {/* Link Dialog */}
      <Dialog open={!!linkResult} onClose={() => setLinkResult(null)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('hr.candidate.exam.linkTitle')}</DialogTitle>
        <DialogContent>
          <Typography variant="body2" sx={{ wordBreak: 'break-all', mb: 1 }}>{linkResult?.link}</Typography>
          {linkResult?.expires_at && (
            <Typography variant="caption" color="text.secondary">
              {t('hr.candidate.exam.linkExpiresAt', { date: new Date(linkResult.expires_at).toLocaleString() })}
            </Typography>
          )}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setLinkResult(null)}>{t('common.action.close')}</Button>
        </DialogActions>
      </Dialog>

      {/* Grade Result Dialog */}
      <Dialog open={!!resultTarget} onClose={() => setResultTarget(null)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('hr.candidate.exam.resultTitle')}</DialogTitle>
        <DialogContent>
          {resultData && (
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
              <Typography variant="body2"><strong>{t('hr.candidate.exam.totalScore')}</strong>: {resultData.total_score} · {resultData.recommendation}</Typography>
              <Typography variant="body2">{resultData.overall_comment}</Typography>
              <Box>
                <Typography variant="caption" color="text.secondary">{t('hr.candidate.exam.dimensionScores')}</Typography>
                <Box sx={{ display: 'flex', gap: 1, flexWrap: 'wrap', mt: 0.5 }}>
                  {Object.entries(resultData.dimension_scores).map(([dim, score]) => (
                    <Chip key={dim} size="small" label={`${dim}: ${score.got}/${score.full}`} />
                  ))}
                </Box>
              </Box>
              <Box>
                <Typography variant="caption" color="text.secondary">{t('hr.candidate.exam.strengths')}</Typography>
                <Box sx={{ display: 'flex', gap: 0.5, flexWrap: 'wrap', mt: 0.5 }}>
                  {resultData.strengths.map((s, i) => <Chip key={i} size="small" color="success" label={s} />)}
                </Box>
              </Box>
              <Box>
                <Typography variant="caption" color="text.secondary">{t('hr.candidate.exam.weaknesses')}</Typography>
                <Box sx={{ display: 'flex', gap: 0.5, flexWrap: 'wrap', mt: 0.5 }}>
                  {resultData.weaknesses.map((s, i) => <Chip key={i} size="small" color="warning" label={s} />)}
                </Box>
              </Box>
              <Box>
                <Typography variant="caption" color="text.secondary">{t('hr.candidate.exam.perQuestion')}</Typography>
                {resultData.per_question.map((q) => (
                  <Typography key={q.id} variant="body2" sx={{ mt: 0.5 }}>
                    #{q.id} {q.got}/{q.full} - {q.comment}
                  </Typography>
                ))}
              </Box>
              <Box>
                <Typography variant="caption" color="text.secondary">{t('hr.candidate.exam.interviewFollowups')}</Typography>
                {resultData.interview_followups.map((f, i) => (
                  <Typography key={i} variant="body2" sx={{ mt: 0.5 }}>· {f}</Typography>
                ))}
              </Box>
            </Box>
          )}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setResultTarget(null)}>{t('common.action.close')}</Button>
        </DialogActions>
      </Dialog>

      <ConfirmDialog
        open={!!deleteTarget}
        title={t('hr.candidate.exam.deleteTitle')}
        message={t('hr.candidate.exam.deleteConfirm')}
        onConfirm={handleDelete}
        onCancel={() => setDeleteTarget(null)}
        confirmColor="error"
      />
    </Card>
  )
}
