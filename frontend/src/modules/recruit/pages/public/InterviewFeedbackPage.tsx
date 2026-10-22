import { useEffect, useState, type ReactNode } from 'react'
import { Alert, Box, Button, CircularProgress, Paper, TextField, ToggleButton, ToggleButtonGroup, Typography } from '@mui/material'
import {
  CheckCircleOutlined as DoneIcon, ErrorOutlined as WarnIcon, Send as SendIcon,
} from '@mui/icons-material'
import { useMutation, useQuery } from '@tanstack/react-query'
import { useParams } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { PublicLayout } from '@/layouts/PublicLayout'
import { feedbackPublicApi, type FeedbackRecommendation, type FeedbackSubmittedView, type FeedbackView, type SubmitFeedbackRequest } from '../../api'
import { FeedbackBackground } from '../../components/FeedbackBackground'
import { StarRatingInput } from '../../components/StarRatingInput'
import { FEEDBACK_MAX_LENGTH, FEEDBACK_MIN_LENGTH, commentLength, feedbackFailure, resultLabel } from '../../interviewUtils'
import { errorMessage, formatDateTime } from '../../utils'

const RECOMMENDATIONS: FeedbackRecommendation[] = ['通过', '未通过', '待定']

// What the page shows in place of the form: a link that is expired, invalid, or was answered already.
function Notice({ icon, title, children }: { icon: ReactNode; title: string; children?: ReactNode }) {
  return (
    <Box sx={{ textAlign: 'center', py: 6 }}>
      {icon}
      <Typography variant="h6" sx={{ mt: 1 }}>{title}</Typography>
      {children}
    </Box>
  )
}

// The page behind the interviewer's feedback link: no login, no menu. It shows the candidate's background and takes
// the interviewer's ratings and comment. The link is the only authorisation, so the page tells the browser not to
// send the address on to anyone (the referrer) and not to index it.
export function InterviewFeedbackPage() {
  const { token = '' } = useParams()
  const { t } = useTranslation()
  const toast = useToast()
  const [rating, setRating] = useState<{ technical: number | null; communication: number | null; learning: number | null }>({ technical: null, communication: null, learning: null })
  const [recommendation, setRecommendation] = useState<FeedbackRecommendation | ''>('')
  const [comment, setComment] = useState('')
  // What the submit learnt about the link; the page shows it in place of the form.
  const [outcome, setOutcome] = useState<'submitted' | 'expired' | 'invalid' | null>(null)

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

  const { data, error, isLoading, refetch } = useQuery({
    queryKey: ['interview-feedback', token],
    queryFn: () => feedbackPublicApi.get(token),
    retry: false,
    refetchOnWindowFocus: false,
  })
  const body = data?.success === true && data.data && typeof data.data === 'object' ? data.data : undefined
  const submittedView = body && 'already_submitted' in body && body.already_submitted === true ? (body as FeedbackSubmittedView) : undefined
  const view = body && !submittedView && typeof (body as FeedbackView).candidate_name === 'string' ? (body as FeedbackView) : undefined

  const submit = useMutation({
    mutationFn: () => {
      const req: SubmitFeedbackRequest = {
        technical_rating: rating.technical,
        communication_rating: rating.communication,
        learning_rating: rating.learning,
        overall_recommendation: recommendation,
        technical_feedback: comment.trim(),
      }
      return feedbackPublicApi.submit(token, req)
    },
    onSuccess: () => setOutcome('submitted'),
    onError: (err) => {
      const f = feedbackFailure(err)
      if (f === 'other') toast.error(errorMessage(t, err, t('recruit.message.feedbackSubmitFailed')))
      else setOutcome(f)
    },
  })

  const send = () => {
    if (commentLength(comment) < FEEDBACK_MIN_LENGTH) return toast.error(t('recruit.message.feedbackTooShort'))
    if (!submit.isPending) submit.mutate()
  }

  let content: ReactNode
  const failure = error ? feedbackFailure(error) : null
  const state = outcome ?? failure // what a failed read learnt is the same kind of answer as what a failed submit learnt
  if (isLoading) {
    content = (
      <Box sx={{ textAlign: 'center', py: 8 }}>
        <CircularProgress size={28} />
        <Typography color="text.secondary" sx={{ mt: 1 }}>{t('common.message.loading')}</Typography>
      </Box>
    )
  } else if (state === 'expired') {
    content = (
      <Notice icon={<WarnIcon color="warning" sx={{ fontSize: 44 }} />} title={t('recruit.label.feedbackExpiredTitle')}>
        <Typography color="text.secondary">{t('recruit.message.feedbackExpiredDetail')}</Typography>
      </Notice>
    )
  } else if (state === 'invalid') {
    content = (
      <Notice icon={<WarnIcon color="error" sx={{ fontSize: 44 }} />} title={t('recruit.label.feedbackInvalidTitle')}>
        <Typography color="text.secondary">{t('recruit.message.feedbackInvalidDetail')}</Typography>
      </Notice>
    )
  } else if (state === 'submitted' || submittedView) {
    content = (
      <Notice icon={<DoneIcon color="success" sx={{ fontSize: 48 }} />} title={t('recruit.label.feedbackSubmittedTitle')}>
        <Typography color="text.secondary">{t('recruit.message.feedbackSubmittedDetail')}</Typography>
        {submittedView?.submitted_at && (
          <Typography variant="caption" color="text.secondary" component="div" sx={{ mt: 1 }}>
            {t('recruit.label.feedbackSubmittedAt', { time: formatDateTime(submittedView.submitted_at) })}
          </Typography>
        )}
      </Notice>
    )
  } else if (!view) {
    // a failure that says nothing about the link (too many requests, a server error), or an answer that is not a page
    content = (
      <Alert severity="error" action={<Button color="inherit" size="small" onClick={() => refetch()}>{t('recruit.action.retry')}</Button>}>
        {error ? errorMessage(t, error, t('recruit.message.feedbackLoadFailed')) : t('recruit.message.feedbackLoadFailed')}
      </Alert>
    )
  } else {
    content = (
      <>
        <FeedbackBackground view={view} />
        <Box component="form" noValidate onSubmit={(e) => { e.preventDefault(); send() }} sx={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
          <Box>
            <Typography variant="subtitle1" sx={{ fontWeight: 600, mb: 1 }}>{t('recruit.label.ratingsTitle')}</Typography>
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
              <StarRatingInput label={t('recruit.label.ratingTech')} value={rating.technical} onChange={(v) => setRating((r) => ({ ...r, technical: v }))} />
              <StarRatingInput label={t('recruit.label.ratingComm')} value={rating.communication} onChange={(v) => setRating((r) => ({ ...r, communication: v }))} />
              <StarRatingInput label={t('recruit.label.ratingLearning')} value={rating.learning} onChange={(v) => setRating((r) => ({ ...r, learning: v }))} />
            </Box>
          </Box>
          <Box>
            <Typography variant="subtitle1" sx={{ fontWeight: 600, mb: 1 }}>{t('recruit.field.overall_recommendation')}</Typography>
            <ToggleButtonGroup
              exclusive
              size="small"
              value={recommendation}
              onChange={(_, v: FeedbackRecommendation | null) => setRecommendation(v ?? '')}
              aria-label={t('recruit.field.overall_recommendation')}
            >
              {RECOMMENDATIONS.map((r) => (
                <ToggleButton key={r} value={r} color={r === '通过' ? 'success' : r === '未通过' ? 'error' : 'warning'} sx={{ px: 2 }}>
                  {resultLabel(t, r)}
                </ToggleButton>
              ))}
            </ToggleButtonGroup>
          </Box>
          <TextField
            label={t('recruit.label.commentTitle')}
            required
            multiline
            minRows={6}
            fullWidth
            value={comment}
            onChange={(e) => setComment(e.target.value)}
            placeholder={t('recruit.placeholder.feedbackComment')}
            helperText={t('recruit.label.commentCount', { count: comment.length, max: FEEDBACK_MAX_LENGTH })}
            slotProps={{ htmlInput: { maxLength: FEEDBACK_MAX_LENGTH }, formHelperText: { sx: { textAlign: 'right' } } }}
          />
          <Button type="submit" variant="contained" size="large" fullWidth disabled={submit.isPending} startIcon={submit.isPending ? <CircularProgress size={18} color="inherit" /> : <SendIcon />}>
            {t(submit.isPending ? 'recruit.action.submitting' : 'recruit.action.submitFeedback')}
          </Button>
        </Box>
      </>
    )
  }

  return (
    <PublicLayout>
      <Box sx={{ textAlign: 'center', mb: 3 }}>
        <Typography variant="h5" component="h1" sx={{ fontWeight: 700 }}>{t('recruit.label.feedbackTitle')}</Typography>
        <Typography variant="body2" color="text.secondary">{t('recruit.label.feedbackSubtitle')}</Typography>
      </Box>
      <Paper variant="outlined" sx={{ p: { xs: 2, sm: 3 } }}>{content}</Paper>
    </PublicLayout>
  )
}
