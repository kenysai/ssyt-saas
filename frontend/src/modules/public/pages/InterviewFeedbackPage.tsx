import { useEffect, useState } from 'react'
import { useParams } from 'react-router-dom'
import {
  Box,
  Typography,
  Rating,
  TextField,
  Button,
  MenuItem,
  Divider,
  CircularProgress,
} from '@mui/material'
import { useTranslation } from 'react-i18next'
import { interviewFeedbackApi, type InterviewFeedbackView } from '../api'
import { isAxiosError } from 'axios'
import { apiErrorMessage } from '@/utils/password'

type PageState = 'loading' | 'form' | 'submitted' | 'error'

interface ErrorState {
  status?: number
  message: string
}

const RECOMMENDATIONS = ['通过', '未通过', '待定']

export function InterviewFeedbackPage() {
  const { t } = useTranslation()
  const { token } = useParams<{ token: string }>()

  const [state, setState] = useState<PageState>('loading')
  const [view, setView] = useState<InterviewFeedbackView | null>(null)
  const [error, setError] = useState<ErrorState | null>(null)

  const [technicalRating, setTechnicalRating] = useState<number | null>(null)
  const [communicationRating, setCommunicationRating] = useState<number | null>(null)
  const [learningRating, setLearningRating] = useState<number | null>(null)
  const [recommendation, setRecommendation] = useState('')
  const [technicalFeedback, setTechnicalFeedback] = useState('')
  const [submitError, setSubmitError] = useState('')
  const [submitting, setSubmitting] = useState(false)

  useEffect(() => {
    if (!token) return
    interviewFeedbackApi
      .getView(token)
      .then((res) => {
        if (res.success && res.data) {
          setView(res.data)
          setState(res.data.already_submitted ? 'submitted' : 'form')
        } else {
          setError({ message: res.error?.message || t('public.feedback.loadFailed') })
          setState('error')
        }
      })
      .catch((err: unknown) => {
        setError({
          status: isAxiosError(err) ? err.response?.status : undefined,
          message: apiErrorMessage(err, t('public.feedback.loadFailed')),
        })
        setState('error')
      })
  }, [token])

  const handleSubmit = async () => {
    if (!token || !technicalFeedback.trim() || !recommendation) return
    setSubmitting(true)
    setSubmitError('')
    try {
      const res = await interviewFeedbackApi.submit(token, {
        technical_rating: technicalRating ?? undefined,
        communication_rating: communicationRating ?? undefined,
        learning_rating: learningRating ?? undefined,
        overall_recommendation: recommendation,
        technical_feedback: technicalFeedback.trim(),
      })
      if (res.success) {
        setState('submitted')
      } else {
        setSubmitError(res.error?.message || t('public.feedback.submitFailed'))
      }
    } catch (err: unknown) {
      setSubmitError(apiErrorMessage(err, t('public.feedback.submitFailed')))
    } finally {
      setSubmitting(false)
    }
  }

  if (state === 'loading') {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', p: 4 }}>
        <CircularProgress />
      </Box>
    )
  }

  if (state === 'error') {
    let message = error?.message || t('public.feedback.loadFailed')
    if (error?.status === 404) message = t('public.feedback.notFound')
    if (error?.status === 410) message = t('public.feedback.expired')
    return (
      <Box sx={{ textAlign: 'center', p: 2 }}>
        <Typography variant="h6" color="error">{message}</Typography>
      </Box>
    )
  }

  if (state === 'submitted') {
    return (
      <Box sx={{ textAlign: 'center', p: 2 }}>
        <Typography variant="h6">{t('public.feedback.submittedTitle')}</Typography>
        {view?.submitted_at && (
          <Typography variant="body2" color="text.secondary" sx={{ mt: 1 }}>
            {t('public.feedback.submittedAt', { date: new Date(view.submitted_at).toLocaleString() })}
          </Typography>
        )}
      </Box>
    )
  }

  return (
    <Box>
      <Typography variant="h6" sx={{ mb: 1 }}>{t('public.feedback.title')}</Typography>
      {view && (
        <>
          <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
            {t('public.feedback.context', {
              name: view.candidate_name,
              job: view.job_title || '-',
              round: view.round,
            })}
          </Typography>
          <Divider sx={{ mb: 2 }} />

          <Box sx={{ mb: 2 }}>
            <Typography variant="body2" sx={{ mb: 0.5 }}>{t('public.feedback.technicalRating')}</Typography>
            <Rating value={technicalRating} onChange={(_, v) => setTechnicalRating(v)} />
          </Box>
          <Box sx={{ mb: 2 }}>
            <Typography variant="body2" sx={{ mb: 0.5 }}>{t('public.feedback.communicationRating')}</Typography>
            <Rating value={communicationRating} onChange={(_, v) => setCommunicationRating(v)} />
          </Box>
          <Box sx={{ mb: 2 }}>
            <Typography variant="body2" sx={{ mb: 0.5 }}>{t('public.feedback.learningRating')}</Typography>
            <Rating value={learningRating} onChange={(_, v) => setLearningRating(v)} />
          </Box>

          <TextField
            select
            label={t('public.feedback.recommendationLabel')}
            fullWidth
            required
            value={recommendation}
            onChange={(e) => setRecommendation(e.target.value)}
            sx={{ mb: 2 }}
          >
            {RECOMMENDATIONS.map((r) => (
              <MenuItem key={r} value={r}>{r}</MenuItem>
            ))}
          </TextField>

          <TextField
            label={t('public.feedback.technicalFeedbackLabel')}
            fullWidth
            required
            multiline
            rows={4}
            value={technicalFeedback}
            onChange={(e) => setTechnicalFeedback(e.target.value)}
            sx={{ mb: 2 }}
          />

          {submitError && (
            <Typography variant="body2" color="error" sx={{ mb: 1 }}>{submitError}</Typography>
          )}

          <Button
            variant="contained"
            fullWidth
            disabled={!technicalFeedback.trim() || !recommendation || submitting}
            onClick={handleSubmit}
          >
            {submitting ? t('public.feedback.submitting') : t('public.feedback.submit')}
          </Button>
        </>
      )}
    </Box>
  )
}
