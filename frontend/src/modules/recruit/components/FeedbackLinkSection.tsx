import { useState } from 'react'
import { Alert, Box, Button, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle, TextField, Tooltip, Typography } from '@mui/material'
import {
  CheckCircleOutlined as DoneIcon, ContentCopy as CopyIcon, ErrorOutlined as WarnIcon, Autorenew as RecycleIcon, Schedule as ClockIcon, Send as SendIcon, ChatBubbleOutlineOutlined as WecomIcon,
} from '@mui/icons-material'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { employeeApi } from '@/modules/employee/api'
import { wecomApi } from '@/modules/wecom/api'
import { apiErrorMessage } from '@/utils/apiError'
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

// The interviewer's feedback link of one interview: make it, copy the message that carries it, make a new one (the
// old one stops working), or see that the answer came. The address is never shown: only the message to paste.
export function FeedbackLinkSection({ candidateId, candidateName, jobTitle, interview, canEdit }: FeedbackLinkSectionProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [copied, setCopied] = useState(false)
  const [manual, setManual] = useState<string | null>(null) // the message, when the browser would not copy it
  const [wecomDialogOpen, setWecomDialogOpen] = useState(false)
  const [wecomUserIds, setWecomUserIds] = useState('')
  const [wecomTargetName, setWecomTargetName] = useState('')
  const [wecomMatching, setWecomMatching] = useState(false)
  const [wecomMatchState, setWecomMatchState] = useState<'idle' | 'matched' | 'unmatched'>('idle')
  const [wecomSending, setWecomSending] = useState(false)
  const state = feedbackLinkState(interview)

  const matchWecomByName = async (rawName: string, isAutoInit = false) => {
    const targetName = rawName.trim()
    if (isAutoInit) setWecomTargetName(targetName || interview.interviewer_name)
    if (!targetName) {
      if (isAutoInit) setWecomUserIds('')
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
        setWecomUserIds(exactWithWecom[0].wecom_userid.trim())
        setWecomMatchState('matched')
      } else if (isAutoInit) {
        setWecomUserIds('')
        setWecomMatchState('unmatched')
      } else if (exactAll.length > 0) {
        setWecomTargetName(targetName)
        setWecomMatchState('unmatched')
      }
    } catch {
      if (isAutoInit) {
        setWecomUserIds('')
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

  const handlePushWecom = async () => {
    const rawTokens = wecomUserIds
      .split(/[,，|\s]+/)
      .map((s) => s.trim())
      .filter(Boolean)
    if (rawTokens.length === 0) {
      toast.error(t('projectLink.wecomUserIdRequired'))
      return
    }
    setWecomSending(true)
    try {
      const ids = await resolveTokensToUserIds(rawTokens)
      setWecomUserIds(ids.join(' | '))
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
  const spinner = <CircularProgress size={14} color="inherit" />

  return (
    <Box sx={{ mt: 1.5, pt: 1, borderTop: 1, borderColor: 'divider' }}>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5, flexWrap: 'wrap' }}>
        {state === 'none' && canEdit && (
          <Button size="small" startIcon={busy ? spinner : <SendIcon />} disabled={busy} onClick={() => issue.mutate(false)}>
            {t('recruit.action.generateFeedbackLink')}
          </Button>
        )}
        {state === 'waiting' && (
          <>
            <Typography variant="caption" color="warning.main" sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
              <ClockIcon sx={{ fontSize: 14 }} /> {t('recruit.label.feedbackWaiting')}
            </Typography>
            {canEdit && (
              <>
                <Button size="small" startIcon={busy ? spinner : copied ? <DoneIcon color="success" /> : <CopyIcon />} disabled={busy} onClick={() => issue.mutate(false)}>
                  {t(copied ? 'recruit.action.copied' : 'recruit.action.copyLink')}
                </Button>
                <Button size="small" color="secondary" startIcon={<WecomIcon />} disabled={busy} onClick={() => void handleOpenWecomDialog()}>
                  {t('projectLink.wecomPush')}
                </Button>
                <Tooltip title={t('recruit.label.feedbackRotateHint')}>
                  <span>
                    <Button size="small" color="inherit" startIcon={<RecycleIcon />} disabled={busy} onClick={() => issue.mutate(true)}>
                      {t('recruit.action.regenerate')}
                    </Button>
                  </span>
                </Tooltip>
              </>
            )}
          </>
        )}
        {state === 'submitted' && (
          <Typography variant="caption" color="success.main" sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
            <DoneIcon sx={{ fontSize: 14 }} /> {t('recruit.label.feedbackSubmitted')}
            {interview.feedback_submitted_at && (
              <Typography component="span" variant="caption" color="text.secondary">({formatDateTime(interview.feedback_submitted_at)})</Typography>
            )}
          </Typography>
        )}
        {state === 'expired' && (
          <>
            <Typography variant="caption" color="text.secondary" sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
              <WarnIcon sx={{ fontSize: 14 }} /> {t('recruit.label.feedbackExpired')}
            </Typography>
            {canEdit && (
              <Button size="small" startIcon={busy ? spinner : <RecycleIcon />} disabled={busy} onClick={() => issue.mutate(true)}>
                {t('recruit.action.regenerate')}
              </Button>
            )}
          </>
        )}
      </Box>
      {manual !== null && (
        <TextField
          fullWidth
          multiline
          size="small"
          sx={{ mt: 1 }}
          value={manual}
          label={t('recruit.toast.copyFailed')}
          slotProps={{ htmlInput: { readOnly: true, onFocus: (e: React.FocusEvent<HTMLTextAreaElement>) => e.target.select() } }}
        />
      )}
      <Dialog open={wecomDialogOpen} onClose={() => setWecomDialogOpen(false)} maxWidth="xs" fullWidth>
        <DialogTitle>{t('projectLink.wecomPushTitle')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
            {wecomMatching && (
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                <CircularProgress size={16} />
                <Typography variant="caption" color="text.secondary">{t('common.message.loading')}</Typography>
              </Box>
            )}
            {!wecomMatching && wecomMatchState === 'matched' && (
              <Alert severity="success" sx={{ py: 0.5 }}>
                {t('projectLink.wecomMatchedInfo', { name: wecomTargetName || interview.interviewer_name, userid: wecomUserIds })}
              </Alert>
            )}
            {!wecomMatching && wecomMatchState === 'unmatched' && (
              <Alert severity="warning" sx={{ py: 0.5 }}>
                {t('projectLink.wecomNoMatchWarn', { name: wecomTargetName || interview.interviewer_name })}
              </Alert>
            )}
            <TextField
              fullWidth
              size="small"
              label={t('projectLink.wecomUserIdLabel')}
              placeholder={t('projectLink.wecomUserIdPlaceholder')}
              value={wecomUserIds}
              onChange={(e) => setWecomUserIds(e.target.value)}
              onBlur={() => {
                const trimmed = wecomUserIds.trim()
                if (trimmed && !/[,，|\s]/.test(trimmed)) {
                  void matchWecomByName(trimmed, false)
                }
              }}
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setWecomDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" disabled={wecomSending || wecomMatching} onClick={handlePushWecom}>
            {t('projectLink.wecomSendBtn')}
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}
