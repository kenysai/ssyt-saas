import { useState } from 'react'
import { Alert, Button, Form, Input, Modal, Spin, Tooltip } from 'antd'
import {
  CheckCircleOutlined as DoneIcon, ClockCircleOutlined as ClockIcon, CopyOutlined as CopyIcon, ExclamationCircleOutlined as WarnIcon,
  SendOutlined as SendIcon, SyncOutlined as RecycleIcon, WechatOutlined as WecomIcon,
} from '@ant-design/icons'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { employeeApi } from '@/modules/employee/api'
import { wecomApi } from '@/modules/wecom/api'
import { apiErrorMessage } from '@/utils/apiError'
import { Box, Field, Loading, Text } from '@/ui'
import palette from '@/theme/palette'
import { interviewApi, type FeedbackToken, type Interview } from '../api'
import { buildFeedbackCopyText, feedbackLinkState, pickBlessing } from '../interviewUtils'
import { errorMessage, formatDateTime } from '../utils'

interface FeedbackLinkSectionProps {
  candidateId: number
  candidateName: string
  jobTitle: string | null
  interview: Interview
  canEdit: boolean
}

interface WecomPushValues {
  wecom_user_ids: string
}

// The recipients as they were typed: a comma (either kind), a bar or a space stands between them.
const wecomTokens = (raw: string) => raw.split(/[,，|\s]+/).map((s) => s.trim()).filter(Boolean)

// The interviewer's feedback link of one interview: make it, copy the message that carries it, make a new one (the
// old one stops working), or see that the answer came. The address is never shown: only the message to paste.
export function FeedbackLinkSection({ candidateId, candidateName, jobTitle, interview, canEdit }: FeedbackLinkSectionProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [copied, setCopied] = useState(false)
  const [manual, setManual] = useState<string | null>(null) // the message, when the browser would not copy it
  const [wecomDialogOpen, setWecomDialogOpen] = useState(false)
  // The recipients live in the form of the push dialog: it holds them, refuses an empty list under the box and hands
  // over only what was typed.
  const [wecomForm] = Form.useForm<WecomPushValues>()
  const wecomUserIds = Form.useWatch('wecom_user_ids', wecomForm) ?? ''
  const [wecomTargetName, setWecomTargetName] = useState('')
  const [wecomMatching, setWecomMatching] = useState(false)
  const [wecomMatchState, setWecomMatchState] = useState<'idle' | 'matched' | 'unmatched'>('idle')
  const [wecomSending, setWecomSending] = useState(false)
  const state = feedbackLinkState(interview)

  const matchWecomByName = async (rawName: string, isAutoInit = false) => {
    const targetName = rawName.trim()
    if (isAutoInit) setWecomTargetName(targetName || interview.interviewer_name)
    if (!targetName) {
      if (isAutoInit) wecomForm.setFieldValue('wecom_user_ids', '')
      setWecomMatchState('unmatched')
      return
    }
    if (isAutoInit) {
      setWecomMatching(true)
      setWecomMatchState('idle')
    }
    try {
      const res = await employeeApi.list({ name: targetName, employment: 'current', page: 1, page_size: 20 })
      const exactAll = (res.data?.items ?? []).filter((emp) => emp.name.trim() === targetName)
      const exactWithWecom = exactAll.filter((emp) => Boolean(emp.wecom_userid?.trim()))
      if (exactWithWecom.length === 1 && exactWithWecom[0].wecom_userid) {
        setWecomTargetName(targetName)
        wecomForm.setFieldValue('wecom_user_ids', exactWithWecom[0].wecom_userid.trim())
        setWecomMatchState('matched')
      } else if (isAutoInit) {
        wecomForm.setFieldValue('wecom_user_ids', '')
        setWecomMatchState('unmatched')
      } else if (exactAll.length > 0) {
        setWecomTargetName(targetName)
        setWecomMatchState('unmatched')
      }
    } catch {
      if (isAutoInit) {
        wecomForm.setFieldValue('wecom_user_ids', '')
        setWecomMatchState('unmatched')
      }
    } finally {
      if (isAutoInit) setWecomMatching(false)
    }
  }

  const handleOpenWecomDialog = async () => {
    setWecomDialogOpen(true)
    await matchWecomByName(interview.interviewer_name, true)
  }

  const resolveTokensToUserIds = async (tokens: string[]): Promise<string[]> => {
    const resolved: string[] = []
    for (const token of tokens) {
      try {
        const res = await employeeApi.list({ name: token, employment: 'current', page: 1, page_size: 20 })
        const exactWithWecom = (res.data?.items ?? []).filter(
          (emp) => emp.name.trim() === token && Boolean(emp.wecom_userid?.trim()),
        )
        if (exactWithWecom.length === 1 && exactWithWecom[0].wecom_userid) {
          resolved.push(exactWithWecom[0].wecom_userid.trim())
          continue
        }
      } catch {
        // fallback to raw token
      }
      resolved.push(token)
    }
    return resolved
  }

  const handlePushWecom = async (raw: string) => {
    // The rule of the box has already answered: there is at least one recipient to resolve.
    const rawTokens = wecomTokens(raw)
    setWecomSending(true)
    try {
      const ids = await resolveTokensToUserIds(rawTokens)
      wecomForm.setFieldValue('wecom_user_ids', ids.join(' | '))
      const tokenRes = await interviewApi.feedbackToken(candidateId, interview.id, false)
      await queryClient.invalidateQueries({ queryKey: ['interviews'] })
      const linkUrl = tokenRes.success && tokenRes.data ? window.location.origin + tokenRes.data.link : ''
      const content = buildFeedbackCopyText({
        interviewerName: interview.interviewer_name,
        candidateName,
        jobTitle,
        link: linkUrl,
        blessing: pickBlessing(),
      })
      await wecomApi.notifications.send({
        notification_type: 'markdown',
        to_userids: ids,
        content,
      })
      toast.success(t('projectLink.wecomSendSuccess'))
      setWecomDialogOpen(false)
    } catch (e: unknown) {
      toast.error(apiErrorMessage(e, t('common.toast.actionFailed')))
    } finally {
      setWecomSending(false)
    }
  }

  // Puts the message to the interviewer on the clipboard. A browser that does not allow it gets the text in a box to
  // copy by hand.
  const copyMessage = async (token: FeedbackToken) => {
    const text = buildFeedbackCopyText({
      interviewerName: interview.interviewer_name,
      candidateName,
      jobTitle,
      link: window.location.origin + token.link,
      blessing: pickBlessing(),
    })
    try {
      await navigator.clipboard.writeText(text)
      setManual(null)
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch {
      setManual(text)
    }
  }

  const issue = useMutation({
    mutationFn: (rotate: boolean) => interviewApi.feedbackToken(candidateId, interview.id, rotate),
    onSuccess: async (res) => {
      // a new link changes what the interview shows (waiting, not expired): refresh the list
      await queryClient.invalidateQueries({ queryKey: ['interviews'] })
      if (res.success && res.data) await copyMessage(res.data)
    },
    onError: (err, rotate) => {
      const prefix = t(state === 'waiting' && !rotate ? 'recruit.toast.feedbackCopyFailed' : 'recruit.toast.feedbackLinkFailed')
      toast.error(`${prefix}${errorMessage(t, err, '')}`)
    },
  })

  const busy = issue.isPending
  const spinner = <Spin size="small" />

  return (
    <Box sx={{ mt: 1.5, pt: 1, borderTop: '1px solid', borderColor: 'divider' }}>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5, flexWrap: 'wrap' }}>
        {state === 'none' && canEdit && (
          <Button size="small" icon={busy ? spinner : <SendIcon aria-hidden />} disabled={busy} onClick={() => issue.mutate(false)}>
            {t('recruit.action.generateFeedbackLink')}
          </Button>
        )}
        {state === 'waiting' && (
          <>
            <Text variant="caption" color="warning.main" sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
              <ClockIcon aria-hidden style={{ fontSize: 14 }} /> {t('recruit.label.feedbackWaiting')}
            </Text>
            {canEdit && (
              <>
                <Button
                  size="small"
                  icon={busy ? spinner : copied ? <DoneIcon aria-hidden style={{ color: palette.success.main }} /> : <CopyIcon aria-hidden />}
                  disabled={busy}
                  onClick={() => issue.mutate(false)}
                >
                  {t(copied ? 'recruit.action.copied' : 'recruit.action.copyLink')}
                </Button>
                <Button size="small" color="purple" variant="solid" icon={<WecomIcon aria-hidden />} disabled={busy} onClick={() => void handleOpenWecomDialog()}>
                  {t('projectLink.wecomPush')}
                </Button>
                <Tooltip title={t('recruit.label.feedbackRotateHint')}>
                  <span>
                    <Button size="small" icon={<RecycleIcon aria-hidden />} disabled={busy} onClick={() => issue.mutate(true)}>
                      {t('recruit.action.regenerate')}
                    </Button>
                  </span>
                </Tooltip>
              </>
            )}
          </>
        )}
        {state === 'submitted' && (
          <Text variant="caption" color="success.main" sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
            <DoneIcon aria-hidden style={{ fontSize: 14 }} /> {t('recruit.label.feedbackSubmitted')}
            {interview.feedback_submitted_at && (
              <Text component="span" variant="caption" color="text.secondary">({formatDateTime(interview.feedback_submitted_at)})</Text>
            )}
          </Text>
        )}
        {state === 'expired' && (
          <>
            <Text variant="caption" color="text.secondary" sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
              <WarnIcon aria-hidden style={{ fontSize: 14 }} /> {t('recruit.label.feedbackExpired')}
            </Text>
            {canEdit && (
              <Button size="small" icon={busy ? spinner : <RecycleIcon aria-hidden />} disabled={busy} onClick={() => issue.mutate(true)}>
                {t('recruit.action.regenerate')}
              </Button>
            )}
          </>
        )}
      </Box>
      {manual !== null && (
        <Field label={t('recruit.toast.copyFailed')} sx={{ mt: 1 }}>
          <Input.TextArea
            value={manual}
            readOnly
            autoSize={{ minRows: 2 }}
            onFocus={(e) => e.target.select()}
          />
        </Field>
      )}
      <Modal
        open={wecomDialogOpen}
        title={t('projectLink.wecomPushTitle')}
        width={360}
        onCancel={() => setWecomDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setWecomDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" disabled={wecomSending || wecomMatching} onClick={() => wecomForm.submit()}>
            {t('projectLink.wecomSendBtn')}
          </Button>,
        ]}
      >
        <Form form={wecomForm} layout="vertical" onFinish={(values) => void handlePushWecom(values.wecom_user_ids)}>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
            {wecomMatching && (
              <Loading size="small" sx={{ justifyContent: 'flex-start' }} />
            )}
            {!wecomMatching && wecomMatchState === 'matched' && (
              <Alert
                type="success"
                showIcon
                style={{ paddingTop: 4, paddingBottom: 4 }}
                title={t('projectLink.wecomMatchedInfo', { name: wecomTargetName || interview.interviewer_name, userid: wecomUserIds })}
              />
            )}
            {!wecomMatching && wecomMatchState === 'unmatched' && (
              <Alert
                type="warning"
                showIcon
                style={{ paddingTop: 4, paddingBottom: 4 }}
                title={t('projectLink.wecomNoMatchWarn', { name: wecomTargetName || interview.interviewer_name })}
              />
            )}
            <Form.Item
              name="wecom_user_ids"
              label={t('projectLink.wecomUserIdLabel')}
              rules={[{
                validator: (_, value: string) =>
                  (wecomTokens(String(value ?? '')).length > 0 ? Promise.resolve() : Promise.reject(new Error(t('projectLink.wecomUserIdRequired')))),
              }]}
            >
              <Input
                placeholder={t('projectLink.wecomUserIdPlaceholder')}
                onBlur={() => {
                  const trimmed = wecomUserIds.trim()
                  if (trimmed && !/[,，|\s]/.test(trimmed)) {
                    void matchWecomByName(trimmed, false)
                  }
                }}
              />
            </Form.Item>
          </Box>
        </Form>
      </Modal>
    </Box>
  )
}
