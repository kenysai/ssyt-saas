import { useCallback, useEffect, useState } from 'react'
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
  Autocomplete,
  Rating,
} from '@mui/material'
import { Add as AddIcon, Link as LinkIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import { applicationApi, interviewApi, type Candidate, type Interview } from '../api'
import { employeeApi, type EmployeeOption } from '@/modules/employee/api'
import { useToast, ConfirmDialog } from '@/components'
import { localDateTimeToISO } from '@/utils/date'

interface CandidateInterviewSectionProps {
  candidate: Candidate
}

const interviewStatusColor: Record<string, 'default' | 'primary' | 'success' | 'error' | 'warning'> = {
  scheduled: 'primary',
  completed: 'success',
  cancelled: 'default',
  no_show: 'error',
}

// Interview management, scoped to the candidate's most recent Application
// (mirrors backend's getMostRecentApplicationJobID simplification - no
// multi-Application switcher UI).
export function CandidateInterviewSection({ candidate }: CandidateInterviewSectionProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const [applicationId, setApplicationId] = useState<number | null>(null)
  const [interviews, setInterviews] = useState<Interview[]>([])
  const [loading, setLoading] = useState(false)

  const [scheduleOpen, setScheduleOpen] = useState(false)
  const [scheduleForm, setScheduleForm] = useState({ type: '', round: 1, scheduled_at: '', duration: '', location: '' })
  const [interviewerOptions, setInterviewerOptions] = useState<EmployeeOption[]>([])
  const [selectedInterviewers, setSelectedInterviewers] = useState<EmployeeOption[]>([])
  const [empSearch, setEmpSearch] = useState('')

  const [cancelTarget, setCancelTarget] = useState<Interview | null>(null)

  const [feedbackTarget, setFeedbackTarget] = useState<{ interview: Interview; interviewerId: number } | null>(null)
  const [feedbackForm, setFeedbackForm] = useState({ feedback: '', rating: 3 })

  const loadInterviews = useCallback(async (appId: number) => {
    setLoading(true)
    try {
      const res = await applicationApi.listInterviews(appId)
      if (res.success && res.data) {
        setInterviews(res.data)
      }
    } finally {
      setLoading(false)
    }
  }, [])

  // Only the most recent Application's id matters here; depending on it
  // (rather than the whole applications array) avoids refetching on every
  // candidate object refresh.
  const latestApplicationId = candidate.applications?.[0]?.id
  useEffect(() => {
    if (latestApplicationId) {
      setApplicationId(latestApplicationId)
      loadInterviews(latestApplicationId)
    } else {
      setApplicationId(null)
      setInterviews([])
    }
  }, [latestApplicationId, loadInterviews])

  useEffect(() => {
    const timer = setTimeout(async () => {
      const res = await employeeApi.options({ name: empSearch || undefined, limit: 20 })
      if (res.success && res.data) setInterviewerOptions(res.data)
    }, 300)
    return () => clearTimeout(timer)
  }, [empSearch])

  const resetScheduleForm = () => {
    setScheduleForm({ type: '', round: 1, scheduled_at: '', duration: '', location: '' })
    setSelectedInterviewers([])
    setEmpSearch('')
  }

  const handleSchedule = async () => {
    if (!applicationId) return
    if (!scheduleForm.type) {
      toast.error(t('hr.candidate.interview.typeRequired'))
      return
    }
    try {
      const res = await applicationApi.createInterview(applicationId, {
        type: scheduleForm.type,
        round: scheduleForm.round,
        scheduled_at: localDateTimeToISO(scheduleForm.scheduled_at),
        duration: scheduleForm.duration ? Number(scheduleForm.duration) : undefined,
        location: scheduleForm.location || undefined,
        interviewer_ids: selectedInterviewers.map((e) => e.id),
      })
      if (res.success) {
        toast.success(t('hr.candidate.interview.scheduleSuccess'))
        setScheduleOpen(false)
        resetScheduleForm()
        loadInterviews(applicationId)
      } else {
        toast.error(res.error?.message || t('hr.candidate.interview.scheduleFailed'))
      }
    } catch {
      toast.error(t('hr.candidate.interview.scheduleFailed'))
    }
  }

  const handleComplete = async (interview: Interview) => {
    const res = await interviewApi.complete(interview.id)
    if (res.success) {
      toast.success(t('hr.candidate.interview.completeSuccess'))
      applicationId && loadInterviews(applicationId)
    } else {
      toast.error(res.error?.message || t('hr.candidate.interview.completeFailed'))
    }
  }

  const handleCancel = async () => {
    if (!cancelTarget) return
    const res = await interviewApi.cancel(cancelTarget.id)
    if (res.success) {
      toast.success(t('hr.candidate.interview.cancelSuccess'))
      setCancelTarget(null)
      applicationId && loadInterviews(applicationId)
    } else {
      toast.error(res.error?.message || t('hr.candidate.interview.cancelFailed'))
    }
  }

  const openFeedback = (interview: Interview, interviewerId: number) => {
    const interviewer = interview.interviewers?.find((iv) => iv.id === interviewerId)
    setFeedbackForm({ feedback: interviewer?.feedback || '', rating: interviewer?.rating || 3 })
    setFeedbackTarget({ interview, interviewerId })
  }

  const handleSubmitFeedback = async () => {
    if (!feedbackTarget) return
    const res = await interviewApi.updateFeedback(feedbackTarget.interview.id, feedbackTarget.interviewerId, feedbackForm)
    if (res.success) {
      toast.success(t('hr.candidate.interview.feedbackSuccess'))
      setFeedbackTarget(null)
      applicationId && loadInterviews(applicationId)
    } else {
      toast.error(res.error?.message || t('hr.candidate.interview.feedbackFailed'))
    }
  }

  const handleGenerateLink = async (interview: Interview, interviewerId: number) => {
    const res = await interviewApi.generateFeedbackToken(interview.id, interviewerId)
    if (res.success && res.data) {
      const url = `${window.location.origin}/public/interview-feedback/${res.data.token}`
      try {
        await navigator.clipboard.writeText(url)
        toast.success(t('hr.candidate.interview.linkCopied'))
      } catch {
        toast.success(url)
      }
    } else {
      toast.error(res.error?.message || t('hr.candidate.interview.linkFailed'))
    }
  }

  return (
    <Card variant="outlined" sx={{ mb: 2 }}>
      <CardContent>
        <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 1 }}>
          <Typography variant="subtitle2">{t('hr.candidate.interview.title')}</Typography>
          <Button
            size="small"
            startIcon={<AddIcon />}
            disabled={!applicationId}
            onClick={() => setScheduleOpen(true)}
          >
            {t('hr.candidate.interview.schedule')}
          </Button>
        </Box>

        {!applicationId && (
          <Typography variant="body2" color="text.secondary">{t('hr.candidate.interview.noApplication')}</Typography>
        )}

        {applicationId && !loading && interviews.length === 0 && (
          <Typography variant="body2" color="text.secondary">{t('hr.candidate.interview.none')}</Typography>
        )}

        {interviews.map((interview) => (
          <Box key={interview.id} sx={{ mb: 1.5, p: 1.5, border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>
            <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <Typography variant="body2">
                <strong>{t('hr.candidate.interview.round', { round: interview.round })}</strong>
                {' · '}
                {t(`hr.candidate.interview.label.${interview.type}`, interview.type)}
              </Typography>
              <Chip
                size="small"
                label={t(`hr.candidate.interview.status.${interview.status}`, interview.status)}
                color={interviewStatusColor[interview.status] || 'default'}
              />
            </Box>
            <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mt: 0.5 }}>
              {interview.scheduled_at ? new Date(interview.scheduled_at).toLocaleString() : t('hr.candidate.interview.noTime')}
              {interview.location ? ` · ${interview.location}` : ''}
            </Typography>

            {interview.interviewers?.map((iv) => (
              <Box key={iv.id} sx={{ display: 'flex', alignItems: 'center', gap: 1, mt: 1 }}>
                <Typography variant="caption">{t('hr.candidate.interview.interviewerId', { id: iv.employee_id })}</Typography>
                {iv.rating != null && <Rating size="small" value={iv.rating} readOnly max={5} />}
                <Button size="small" onClick={() => openFeedback(interview, iv.id)}>
                  {t('hr.candidate.interview.enterFeedback')}
                </Button>
                <Button size="small" startIcon={<LinkIcon fontSize="small" />} onClick={() => handleGenerateLink(interview, iv.id)}>
                  {t('hr.candidate.interview.generateLink')}
                </Button>
              </Box>
            ))}

            {interview.status === 'scheduled' && (
              <Box sx={{ display: 'flex', gap: 1, mt: 1 }}>
                <Button size="small" variant="outlined" onClick={() => handleComplete(interview)}>
                  {t('hr.candidate.interview.complete')}
                </Button>
                <Button size="small" variant="outlined" color="error" onClick={() => setCancelTarget(interview)}>
                  {t('hr.candidate.interview.cancel')}
                </Button>
              </Box>
            )}
          </Box>
        ))}
      </CardContent>

      {/* Schedule Dialog */}
      <Dialog open={scheduleOpen} onClose={() => { setScheduleOpen(false); resetScheduleForm() }} maxWidth="sm" fullWidth>
        <DialogTitle>{t('hr.candidate.interview.scheduleTitle')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <FormControl fullWidth required>
              <InputLabel>{t('hr.candidate.interview.type')}</InputLabel>
              <Select
                value={scheduleForm.type}
                label={t('hr.candidate.interview.type')}
                onChange={(e) => setScheduleForm({ ...scheduleForm, type: e.target.value })}
              >
                {(['hr', 'internal', 'project_1', 'project_2', 'project_3'] as const).map((value) => (
                  <MenuItem key={value} value={value}>{t(`hr.candidate.interview.label.${value}`)}</MenuItem>
                ))}
              </Select>
            </FormControl>
            <TextField
              label={t('hr.candidate.interview.round')}
              type="number"
              value={scheduleForm.round}
              onChange={(e) => setScheduleForm({ ...scheduleForm, round: Number(e.target.value) })}
              fullWidth
            />
            <TextField
              label={t('hr.candidate.interview.scheduledAt')}
              type="datetime-local"
              value={scheduleForm.scheduled_at}
              onChange={(e) => setScheduleForm({ ...scheduleForm, scheduled_at: e.target.value })}
              fullWidth
              slotProps={{ inputLabel: { shrink: true } }}
            />
            <TextField
              label={t('hr.candidate.interview.duration')}
              type="number"
              value={scheduleForm.duration}
              onChange={(e) => setScheduleForm({ ...scheduleForm, duration: e.target.value })}
              fullWidth
            />
            <TextField
              label={t('hr.candidate.interview.location')}
              value={scheduleForm.location}
              onChange={(e) => setScheduleForm({ ...scheduleForm, location: e.target.value })}
              fullWidth
            />
            <Autocomplete
              multiple
              options={interviewerOptions}
              getOptionLabel={(o) => o.name}
              value={selectedInterviewers}
              inputValue={empSearch}
              onInputChange={(_, v) => setEmpSearch(v)}
              onChange={(_, v) => setSelectedInterviewers(v)}
              renderInput={(params) => <TextField {...params} label={t('hr.candidate.interview.interviewers')} />}
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => { setScheduleOpen(false); resetScheduleForm() }}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleSchedule}>{t('common.action.create')}</Button>
        </DialogActions>
      </Dialog>

      {/* Feedback Dialog */}
      <Dialog open={!!feedbackTarget} onClose={() => setFeedbackTarget(null)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('hr.candidate.interview.feedbackTitle')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <Box>
              <Typography variant="body2" sx={{ mb: 0.5 }}>{t('hr.candidate.interview.rating')}</Typography>
              <Rating
                value={feedbackForm.rating}
                onChange={(_, v) => setFeedbackForm({ ...feedbackForm, rating: v || 0 })}
              />
            </Box>
            <TextField
              label={t('hr.candidate.interview.feedbackText')}
              multiline
              rows={4}
              value={feedbackForm.feedback}
              onChange={(e) => setFeedbackForm({ ...feedbackForm, feedback: e.target.value })}
              fullWidth
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setFeedbackTarget(null)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleSubmitFeedback}>{t('common.action.save')}</Button>
        </DialogActions>
      </Dialog>

      <ConfirmDialog
        open={!!cancelTarget}
        title={t('hr.candidate.interview.cancelTitle')}
        message={t('hr.candidate.interview.cancelConfirm')}
        onConfirm={handleCancel}
        onCancel={() => setCancelTarget(null)}
        confirmColor="error"
      />
    </Card>
  )
}
