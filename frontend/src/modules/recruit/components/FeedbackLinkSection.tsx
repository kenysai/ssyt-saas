import { useState } from 'react'
import { Box, Button, CircularProgress, TextField, Tooltip, Typography } from '@mui/material'
import {
  CheckCircleOutlined as DoneIcon, ContentCopy as CopyIcon, ErrorOutlined as WarnIcon, Autorenew as RecycleIcon, Schedule as ClockIcon, Send as SendIcon,
} from '@mui/icons-material'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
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
  const state = feedbackLinkState(interview)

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
    </Box>
  )
}
