import { useState } from 'react'
import {
  Box, Button, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle, MenuItem, Paper, TextField, ToggleButton, ToggleButtonGroup, Typography,
} from '@mui/material'
import { AutoFixHigh as ParseIcon, Link as LinkIcon, Schedule as ClockIcon } from '@mui/icons-material'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { ADVANCE_OPTIONS, interviewApi, type AdvanceTo, type Interview, type InterviewResult, type InterviewerOption } from '../api'
import {
  applyParsedInvitation, buildInterviewRequest, firstUrl, interviewToValues, isHttpUrl, newInterviewValues, resultLabel, validateInterviewValues,
  type InterviewFormMode, type InterviewFormValues,
} from '../interviewUtils'
import { errorMessage, listOf } from '../utils'

const RECORD_RESULTS: InterviewResult[] = ['通过', '未通过', '爽约', '待定']
const RESULT_COLORS: Record<string, 'success' | 'error' | 'warning' | 'primary'> = { 通过: 'success', 未通过: 'error', 爽约: 'warning', 待定: 'warning' }
const PARSED_KEYS = { link: 'parsedLink', platform: 'parsedPlatform', time: 'parsedTime' } as const
const ADVANCE_KEYS: Record<AdvanceTo, string> = { next_round: 'advanceNextRound', pending_offer: 'advancePendingOffer', keep: 'advanceKeep' }

interface InterviewFormDialogProps {
  candidateId: number
  // 'schedule' puts a new interview in the diary, 'edit' changes one that is still waiting, 'result' records its outcome.
  mode: InterviewFormMode
  interview?: Interview // the one being edited or recorded; absent when scheduling
  nextRound: number // the round a new interview starts at
  onClose: () => void
}

// Scheduling, editing and recording an interview. Scheduling leaves the result at "to interview" and moves the
// candidate to "interviewing"; recording a pass also asks where the candidate goes next.
export function InterviewFormDialog({ candidateId, mode, interview, nextRound, onClose }: InterviewFormDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [values, setValues] = useState<InterviewFormValues>(() => (interview ? interviewToValues(interview, mode) : newInterviewValues(nextRound)))
  const [parsing, setParsing] = useState(false)
  const [parseHint, setParseHint] = useState('')
  const set = (patch: Partial<InterviewFormValues>) => setValues((v) => ({ ...v, ...patch }))

  // The system accounts that can be named as the interviewer's own; without any, the control is not shown at all.
  const { data: optionsRes } = useQuery({ queryKey: ['interviewer-options'], queryFn: interviewApi.interviewerOptions })
  const options = listOf<InterviewerOption>(optionsRes)
  const linked = values.interviewer_user_id
  // The account the interview already has stays selectable, even if it was deactivated since.
  const accounts = linked && !options.some((o) => o.id === linked) ? [...options, { id: linked, name: interview?.interviewer_user_name || linked }] : options

  const save = useMutation({
    mutationFn: () => {
      const body = buildInterviewRequest(mode, values)
      return interview ? interviewApi.update(candidateId, interview.id, body) : interviewApi.create(candidateId, body)
    },
    onSuccess: () => {
      // the status moves with an interview, and the timeline and the lists show it
      for (const key of ['interviews', 'candidates', 'candidate-timeline']) queryClient.invalidateQueries({ queryKey: [key] })
      toast.success(t('recruit.toast.interviewSaved'))
      onClose()
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.toast.saveFailed'))),
  })

  const submit = () => {
    const problem = validateInterviewValues(values)
    if (problem) return toast.error(t(`recruit.message.${problem}`))
    save.mutate()
  }

  const parse = async () => {
    const text = (values.meeting_text || values.meeting_link).trim()
    if (!text) return toast.error(t('recruit.message.meetingTextRequired'))
    setParsing(true)
    setParseHint('')
    try {
      const res = await interviewApi.parseLink(text)
      if (!res.success || !res.data) throw new Error('not a result')
      const { values: next, filled } = applyParsedInvitation(values, res.data)
      setValues(next)
      if (filled.length === 0) setParseHint(t('recruit.message.parseNothing'))
      else {
        const found = filled.map((f) => t(`recruit.label.${PARSED_KEYS[f]}`)).join(' / ')
        const hint = res.data.raw_time_hint ? t('recruit.label.parsedHint', { text: res.data.raw_time_hint }) : ''
        const noTime = res.data.scrape_error ? ` ${t('recruit.message.meetingTimeNotFound')}` : ''
        setParseHint(`${t('recruit.label.parsedFound', { found })}${hint}${noTime}`)
      }
    } catch (err) {
      setParseHint(errorMessage(t, err, t('recruit.message.parseFailed')))
    } finally {
      setParsing(false)
    }
  }

  const round = Math.max(1, Math.trunc(Number(values.round_number)) || nextRound)
  const title = mode === 'schedule' ? t('recruit.dialog.interviewSchedule', { n: round }) : t(mode === 'edit' ? 'recruit.dialog.interviewEdit' : 'recruit.dialog.interviewResult')
  // the server moves the candidate only when the result changes, so a recorded pass has no next step to choose
  const advance = values.result === '通过' && values.result !== interview?.result

  return (
    <Dialog open onClose={save.isPending ? undefined : onClose} maxWidth="sm" fullWidth>
      <DialogTitle>{title}</DialogTitle>
      <DialogContent>
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 2 }}>
            <TextField
              label={t('recruit.field.round_number')}
              type="number"
              value={values.round_number}
              onChange={(e) => set({ round_number: e.target.value })}
              slotProps={{ htmlInput: { min: 1 } }}
              sx={{ width: 120, flexShrink: 0 }}
            />
            <Typography variant="caption" color="text.secondary">{t('recruit.label.roundHint')}</Typography>
          </Box>

          <Paper variant="outlined" sx={{ p: 1.5, bgcolor: 'action.hover', display: 'flex', flexDirection: 'column', gap: 1 }}>
            <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
              <Typography variant="caption" sx={{ fontWeight: 600, display: 'flex', alignItems: 'center', gap: 0.5 }}>
                <LinkIcon sx={{ fontSize: 14 }} /> {t('recruit.label.meetingInvite')}
              </Typography>
              <Button size="small" startIcon={parsing ? <CircularProgress size={14} /> : <ParseIcon />} disabled={parsing} onClick={parse}>
                {t('recruit.action.parseInvite')}
              </Button>
            </Box>
            <TextField
              multiline
              minRows={3}
              size="small"
              fullWidth
              value={values.meeting_text}
              placeholder={t('recruit.placeholder.meetingInvite')}
              onChange={(e) => set({ meeting_text: e.target.value, meeting_link: values.meeting_link || firstUrl(e.target.value) })}
              slotProps={{ htmlInput: { 'aria-label': t('recruit.label.meetingInvite') } }}
            />
            {(values.meeting_link || values.meeting_platform) && (
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap', typography: 'caption', color: 'text.secondary' }}>
                {values.meeting_platform && <Typography component="b" variant="caption" color="info.main">{values.meeting_platform}</Typography>}
                {values.meeting_link && (isHttpUrl(values.meeting_link)
                  ? <a href={values.meeting_link} target="_blank" rel="noopener noreferrer">{values.meeting_link}</a>
                  : <span>{values.meeting_link}</span>)}
                <Button size="small" color="inherit" onClick={() => set({ meeting_link: '', meeting_platform: '' })}>{t('recruit.action.clearLink')}</Button>
              </Box>
            )}
            {parseHint && <Typography variant="caption" color="success.main" role="status">{parseHint}</Typography>}
          </Paper>

          <TextField
            label={t('recruit.field.appointment_time')}
            type="datetime-local"
            value={values.appointment_time}
            onChange={(e) => set({ appointment_time: e.target.value })}
            slotProps={{ inputLabel: { shrink: true } }}
          />

          <Box>
            <TextField
              label={t('recruit.field.interviewer_name')}
              fullWidth
              required
              value={values.interviewer_name}
              placeholder={t('recruit.placeholder.interviewerName')}
              onChange={(e) => set({ interviewer_name: e.target.value })}
            />
            {accounts.length > 0 && (
              <TextField
                select
                size="small"
                fullWidth
                sx={{ mt: 1.5 }}
                label={t('recruit.field.interviewer_user_id')}
                value={values.interviewer_user_id ?? ''}
                onChange={(e) => set({ interviewer_user_id: e.target.value || null })}
                helperText={t('recruit.label.accountHint')}
              >
                <MenuItem value="">{t('recruit.label.noAccount')}</MenuItem>
                {accounts.map((a) => <MenuItem key={a.id} value={a.id}>{t('recruit.label.linkedAccount', { name: a.name })}</MenuItem>)}
              </TextField>
            )}
          </Box>

          {mode !== 'result' ? (
            <Paper variant="outlined" sx={{ p: 1.5, borderStyle: 'dashed', bgcolor: 'action.hover' }}>
              <Typography variant="caption" sx={{ fontWeight: 600, display: 'flex', alignItems: 'center', gap: 0.5 }}>
                <ClockIcon sx={{ fontSize: 14 }} /> {t('recruit.label.scheduleMode')}
              </Typography>
              <Typography variant="caption" color="text.secondary" component="div" sx={{ mt: 0.5 }}>{t('recruit.label.scheduleModeHint')}</Typography>
            </Paper>
          ) : (
            <>
              <Box>
                <Typography variant="body2" sx={{ mb: 1 }}>{t('recruit.field.result')}</Typography>
                <ToggleButtonGroup
                  exclusive
                  fullWidth
                  size="small"
                  value={values.result}
                  aria-label={t('recruit.field.result')}
                  onChange={(_, v: InterviewResult | null) => v && set({ result: v })}
                >
                  {RECORD_RESULTS.map((r) => <ToggleButton key={r} value={r} color={RESULT_COLORS[r]}>{resultLabel(t, r)}</ToggleButton>)}
                </ToggleButtonGroup>
                {values.result === '待定' && <Typography variant="caption" color="warning.main" component="div" sx={{ mt: 1 }}>{t('recruit.label.holdHint')}</Typography>}
              </Box>

              {advance && (
                <Box>
                  <Typography variant="body2" sx={{ mb: 1 }}>{t('recruit.field.advance_to')}</Typography>
                  <ToggleButtonGroup
                    exclusive
                    fullWidth
                    size="small"
                    value={values.advance_to}
                    aria-label={t('recruit.field.advance_to')}
                    onChange={(_, v: AdvanceTo | null) => set({ advance_to: v ?? '' })}
                    sx={{ '& .MuiToggleButton-root': { flexDirection: 'column', alignItems: 'flex-start', textTransform: 'none', textAlign: 'left' } }}
                  >
                    {ADVANCE_OPTIONS.map((a) => (
                      <ToggleButton key={a} value={a} color="primary">
                        <b>{t(`recruit.label.${ADVANCE_KEYS[a]}`)}</b>
                        <Typography variant="caption" sx={{ opacity: 0.7 }}>{t(`recruit.label.${ADVANCE_KEYS[a]}Hint`)}</Typography>
                      </ToggleButton>
                    ))}
                  </ToggleButtonGroup>
                  <Typography variant="caption" color="text.secondary" component="div" sx={{ mt: 0.5 }}>{t('recruit.label.advanceHint')}</Typography>
                </Box>
              )}

              {values.result === '爽约' && <Typography variant="caption" color="warning.main" component="div">{t('recruit.label.noShowHint')}</Typography>}

              <TextField
                label={t('recruit.label.feedbackField')}
                multiline
                minRows={5}
                fullWidth
                value={values.technical_feedback}
                placeholder={t(values.result === '爽约' ? 'recruit.placeholder.noShowNote' : 'recruit.placeholder.technicalFeedback')}
                onChange={(e) => set({ technical_feedback: e.target.value })}
                helperText={t('recruit.label.stabilityElsewhere')}
              />
            </>
          )}
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={save.isPending}>{t('common.action.cancel')}</Button>
        <Button variant="contained" onClick={submit} disabled={save.isPending}>{t('common.action.save')}</Button>
      </DialogActions>
    </Dialog>
  )
}
