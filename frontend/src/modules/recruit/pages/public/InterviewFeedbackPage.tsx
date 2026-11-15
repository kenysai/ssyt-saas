import { useEffect, useState, type ReactNode } from 'react'
import { Alert, Button, Form, Input } from 'antd'
import { SendOutlined as SendIcon } from '@ant-design/icons'
import { useMutation, useQuery } from '@tanstack/react-query'
import { useParams } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { NoticeScreen } from '@/components/NoticeScreen'
import { PublicLayout } from '@/layouts/PublicLayout'
import { Box, Loading, Text } from '@/ui'
import { feedbackPublicApi, type FeedbackRecommendation, type FeedbackSubmittedView, type FeedbackView, type SubmitFeedbackRequest } from '../../api'
import { FeedbackBackground } from '../../components/FeedbackBackground'
import { StarRatingInput } from '../../components/StarRatingInput'
import { FEEDBACK_MAX_LENGTH, FEEDBACK_MIN_LENGTH, commentLength, feedbackFailure, resultLabel } from '../../interviewUtils'
import { errorMessage, formatDateTime } from '../../utils'

const RECOMMENDATIONS: FeedbackRecommendation[] = ['通过', '未通过', '待定']

interface FeedbackValues {
  technical: number | null
  communication: number | null
  learning: number | null
  comment: string
}

const EMPTY_FEEDBACK: FeedbackValues = { technical: null, communication: null, learning: null, comment: '' }

// The stars as a form control: the wrapper is what makes the value and the change optional, the way the form hands
// them to the control it holds (the component itself asks for both).
function Rating({ label, value, onChange }: { label: string; value?: number | null; onChange?: (value: number | null) => void }) {
  return <StarRatingInput label={label} value={value ?? null} onChange={onChange ?? (() => undefined)} />
}

// The page behind the interviewer's feedback link: no login, no menu. It shows the candidate's background and takes
// the interviewer's ratings and comment. The link is the only authorisation, so the page tells the browser not to
// send the address on to anyone (the referrer) and not to index it.
export function InterviewFeedbackPage() {
  const { token = '' } = useParams()
  const { t } = useTranslation()
  const toast = useToast()
  // The ratings and the comment live in the form: it holds them, marks the comment when it is too short, and hands
  // over only a filled form. The recommendation is the page's own state: a row of buttons takes no value handed to
  // it, so it is read as it is at submit.
  const [form] = Form.useForm<FeedbackValues>()
  const comment = Form.useWatch('comment', form) ?? ''
  const [recommendation, setRecommendation] = useState<FeedbackRecommendation | ''>('')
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
    mutationFn: (values: FeedbackValues) => {
      const req: SubmitFeedbackRequest = {
        technical_rating: values.technical,
        communication_rating: values.communication,
        learning_rating: values.learning,
        overall_recommendation: recommendation,
        technical_feedback: values.comment.trim(),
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

  const send = (values: FeedbackValues) => {
    if (!submit.isPending) submit.mutate(values)
  }

  const submitText = t(submit.isPending ? 'recruit.action.submitting' : 'recruit.action.submitFeedback')

  let content: ReactNode
  const failure = error ? feedbackFailure(error) : null
  const state = outcome ?? failure // what a failed read learnt is the same kind of answer as what a failed submit learnt
  if (isLoading) {
    content = (
      <Box sx={{ textAlign: 'center', py: 8 }}>
        <Loading size="small" />
      </Box>
    )
  } else if (state === 'expired') {
    content = <NoticeScreen status="warning" title={t('recruit.label.feedbackExpiredTitle')} text={t('recruit.message.feedbackExpiredDetail')} />
  } else if (state === 'invalid') {
    content = <NoticeScreen status="error" title={t('recruit.label.feedbackInvalidTitle')} text={t('recruit.message.feedbackInvalidDetail')} />
  } else if (state === 'submitted' || submittedView) {
    content = (
      <NoticeScreen
        status="success"
        title={t('recruit.label.feedbackSubmittedTitle')}
        text={(
          <>
            <Text color="text.secondary">{t('recruit.message.feedbackSubmittedDetail')}</Text>
            {submittedView?.submitted_at && (
              <Text variant="caption" color="text.secondary" component="div" sx={{ mt: 1 }}>
                {t('recruit.label.feedbackSubmittedAt', { time: formatDateTime(submittedView.submitted_at) })}
              </Text>
            )}
          </>
        )}
      />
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
        <Form form={form} layout="vertical" onFinish={send} initialValues={EMPTY_FEEDBACK} style={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
          <Box>
            <Text variant="subtitle1" sx={{ fontWeight: 600, mb: 1 }}>{t('recruit.label.ratingsTitle')}</Text>
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
              <Form.Item name="technical" noStyle><Rating label={t('recruit.label.ratingTech')} /></Form.Item>
              <Form.Item name="communication" noStyle><Rating label={t('recruit.label.ratingComm')} /></Form.Item>
              <Form.Item name="learning" noStyle><Rating label={t('recruit.label.ratingLearning')} /></Form.Item>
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
          <Form.Item
            name="comment"
            label={t('recruit.label.commentTitle')}
            // The mark says the comment is asked for; the rule below is the length the server checks too, blanks
            // around it not counted.
            required
            // the counter sits at the right-hand end of the field, under the box
            extra={<Box sx={{ textAlign: 'right' }}>{t('recruit.label.commentCount', { count: comment.length, max: FEEDBACK_MAX_LENGTH })}</Box>}
            style={{ marginBottom: 0 }}
            rules={[{
              validator: (_, value: string) => (commentLength(value ?? '') < FEEDBACK_MIN_LENGTH
                ? Promise.reject(new Error(t('recruit.message.feedbackTooShort')))
                : Promise.resolve()),
            }]}
          >
            <Input.TextArea
              autoSize={{ minRows: 6 }}
              maxLength={FEEDBACK_MAX_LENGTH}
              placeholder={t('recruit.placeholder.feedbackComment')}
            />
          </Form.Item>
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
        </Form>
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
