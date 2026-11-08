import { useEffect, useState, type ReactNode } from 'react'
import { Alert, Button, Input, Spin } from 'antd'
import {
  CheckCircleOutlined as DoneIcon, CloseCircleOutlined as WarnIcon, SendOutlined as SendIcon,
} from '@ant-design/icons'
import { useMutation, useQuery } from '@tanstack/react-query'
import { useParams } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { PublicLayout } from '@/layouts/PublicLayout'
import { Box, Field, Text } from '@/ui'
import palette from '@/theme/palette'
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
      <Text variant="h6" sx={{ mt: 1 }}>{title}</Text>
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

  const submitText = t(submit.isPending ? 'recruit.action.submitting' : 'recruit.action.submitFeedback')

  let content: ReactNode
  const failure = error ? feedbackFailure(error) : null
  const state = outcome ?? failure // what a failed read learnt is the same kind of answer as what a failed submit learnt
  if (isLoading) {
    content = (
      <Box sx={{ textAlign: 'center', py: 8 }}>
        <Spin size="small" />
        <Text color="text.secondary" sx={{ mt: 1 }}>{t('common.message.loading')}</Text>
      </Box>
    )
  } else if (state === 'expired') {
    content = (
      <Notice icon={<WarnIcon aria-hidden style={{ fontSize: 44, color: palette.warning.main }} />} title={t('recruit.label.feedbackExpiredTitle')}>
        <Text color="text.secondary">{t('recruit.message.feedbackExpiredDetail')}</Text>
      </Notice>
    )
  } else if (state === 'invalid') {
    content = (
      <Notice icon={<WarnIcon aria-hidden style={{ fontSize: 44, color: palette.error.main }} />} title={t('recruit.label.feedbackInvalidTitle')}>
        <Text color="text.secondary">{t('recruit.message.feedbackInvalidDetail')}</Text>
      </Notice>
    )
  } else if (state === 'submitted' || submittedView) {
    content = (
      <Notice icon={<DoneIcon aria-hidden style={{ fontSize: 48, color: palette.success.main }} />} title={t('recruit.label.feedbackSubmittedTitle')}>
        <Text color="text.secondary">{t('recruit.message.feedbackSubmittedDetail')}</Text>
        {submittedView?.submitted_at && (
          <Text variant="caption" color="text.secondary" component="div" sx={{ mt: 1 }}>
            {t('recruit.label.feedbackSubmittedAt', { time: formatDateTime(submittedView.submitted_at) })}
          </Text>
        )}
      </Notice>
    )
  } else if (!view) {
    // a failure that says nothing about the link (too many requests, a server error), or an answer that is not a page
    content = (
      <Alert
        type="error"
        title={error ? errorMessage(t, error, t('recruit.message.feedbackLoadFailed')) : t('recruit.message.feedbackLoadFailed')}
        action={<Button size="small" onClick={() => refetch()}>{t('recruit.action.retry')}</Button>}
      />
    )
  } else {
    content = (
      <>
        <FeedbackBackground view={view} />
        <Box component="form" onSubmit={(e) => { e.preventDefault(); send() }} sx={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
          <Box>
            <Text variant="subtitle1" sx={{ fontWeight: 600, mb: 1 }}>{t('recruit.label.ratingsTitle')}</Text>
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
              <StarRatingInput label={t('recruit.label.ratingTech')} value={rating.technical} onChange={(v) => setRating((r) => ({ ...r, technical: v }))} />
              <StarRatingInput label={t('recruit.label.ratingComm')} value={rating.communication} onChange={(v) => setRating((r) => ({ ...r, communication: v }))} />
              <StarRatingInput label={t('recruit.label.ratingLearning')} value={rating.learning} onChange={(v) => setRating((r) => ({ ...r, learning: v }))} />
            </Box>
          </Box>
          <Box>
            <Text variant="subtitle1" sx={{ fontWeight: 600, mb: 1 }}>{t('recruit.field.overall_recommendation')}</Text>
            <Box role="group" aria-label={t('recruit.field.overall_recommendation')} sx={{ display: 'flex', gap: 0.5 }}>
              {RECOMMENDATIONS.map((r) => (
                <Button
                  key={r}
                  size="small"
                  type={recommendation === r ? 'primary' : 'default'}
                  danger={recommendation === r && r === '未通过'}
                  aria-pressed={recommendation === r}
                  style={{ paddingInline: 16 }}
                  onClick={() => setRecommendation(recommendation === r ? '' : r)}
                >
                  {resultLabel(t, r)}
                </Button>
              ))}
            </Box>
          </Box>
          <Field
            label={t('recruit.label.commentTitle')}
            required
            helperText={t('recruit.label.commentCount', { count: comment.length, max: FEEDBACK_MAX_LENGTH })}
            // the counter sits at the right-hand end of the field, under the box
            sx={{ '& > div:last-child': { textAlign: 'right' } }}
          >
            <Input.TextArea
              autoSize={{ minRows: 6 }}
              maxLength={FEEDBACK_MAX_LENGTH}
              value={comment}
              onChange={(e) => setComment(e.target.value)}
              placeholder={t('recruit.placeholder.feedbackComment')}
            />
          </Field>
          <Button
            htmlType="submit"
            type="primary"
            size="large"
            block
            icon={<SendIcon aria-hidden />}
            aria-label={submitText}
            disabled={submit.isPending}
            loading={submit.isPending}
          >
            {submitText}
          </Button>
        </Box>
      </>
    )
  }

  return (
    <PublicLayout>
      <Box sx={{ textAlign: 'center', mb: 3 }}>
        <Text variant="h5" component="h1" sx={{ fontWeight: 700 }}>{t('recruit.label.feedbackTitle')}</Text>
        <Text variant="body2" color="text.secondary">{t('recruit.label.feedbackSubtitle')}</Text>
      </Box>
      <Box sx={{ p: { xs: 2, sm: 3 }, border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>{content}</Box>
    </PublicLayout>
  )
}
