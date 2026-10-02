import { useEffect, useRef, useState } from 'react'
import { useParams } from 'react-router-dom'
import {
  Box,
  Typography,
  TextField,
  Button,
  RadioGroup,
  Radio,
  FormControlLabel,
  Checkbox,
  Divider,
  CircularProgress,
  Chip,
} from '@mui/material'
import { useTranslation } from 'react-i18next'
import { examPublicApi, type PublicExamView } from '../api'
import type { PublicQuestion } from '@/modules/exam/api'
import { isAxiosError } from 'axios'
import { apiErrorMessage } from '@/utils/password'

type PageState = 'loading' | 'exam' | 'submitted' | 'error'

interface ErrorState {
  status?: number
  message: string
}

function formatTime(seconds: number): string {
  const m = Math.floor(seconds / 60)
  const s = seconds % 60
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`
}

export function ExamPage() {
  const { t } = useTranslation()
  const { token } = useParams<{ token: string }>()

  const [state, setState] = useState<PageState>('loading')
  const [view, setView] = useState<PublicExamView | null>(null)
  const [error, setError] = useState<ErrorState | null>(null)

  const [answers, setAnswers] = useState<Record<string, string | string[]>>({})
  const [remainingSeconds, setRemainingSeconds] = useState(0)
  const [submitError, setSubmitError] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const switchCountRef = useRef(0)
  const pasteCountRef = useRef(0)
  const fullscreenExitsRef = useRef(0)
  const startedAtRef = useRef(0)
  const submittedRef = useRef(false)

  const handleSubmitRef = useRef<(autoSubmitted: boolean) => void>(() => {})

  useEffect(() => {
    if (!token) return
    examPublicApi
      .get(token)
      .then((res) => {
        if (res.success && res.data) {
          setView(res.data)
          if (res.data.already_submitted) {
            setState('submitted')
          } else {
            setRemainingSeconds(res.data.time_limit_seconds)
            startedAtRef.current = Date.now()
            setState('exam')
          }
        } else {
          setError({ message: res.error?.message || t('public.exam.loadFailed') })
          setState('error')
        }
      })
      .catch((err: unknown) => {
        setError({
          status: isAxiosError(err) ? err.response?.status : undefined,
          message: apiErrorMessage(err, t('public.exam.loadFailed')),
        })
        setState('error')
      })
  }, [token])

  // Countdown + auto-submit on timeout
  useEffect(() => {
    if (state !== 'exam') return
    const interval = setInterval(() => {
      setRemainingSeconds((prev) => {
        if (prev <= 1) {
          clearInterval(interval)
          handleSubmitRef.current(true)
          return 0
        }
        return prev - 1
      })
    }, 1000)
    return () => clearInterval(interval)
  }, [state])

  // Anti-cheat signal listeners
  useEffect(() => {
    if (state !== 'exam') return

    const onVisibilityChange = () => {
      if (document.hidden) switchCountRef.current += 1
    }
    const onPaste = () => {
      pasteCountRef.current += 1
    }
    const onFullscreenChange = () => {
      if (!document.fullscreenElement) fullscreenExitsRef.current += 1
    }

    document.addEventListener('visibilitychange', onVisibilityChange)
    document.addEventListener('paste', onPaste)
    document.addEventListener('fullscreenchange', onFullscreenChange)
    return () => {
      document.removeEventListener('visibilitychange', onVisibilityChange)
      document.removeEventListener('paste', onPaste)
      document.removeEventListener('fullscreenchange', onFullscreenChange)
    }
  }, [state])

  const handleSubmit = async (autoSubmitted: boolean) => {
    if (!token || submittedRef.current) return
    submittedRef.current = true
    setSubmitting(true)
    setSubmitError('')
    const timeUsedSeconds = Math.round((Date.now() - startedAtRef.current) / 1000)
    try {
      const res = await examPublicApi.submit(token, {
        answers,
        time_used_seconds: timeUsedSeconds,
        auto_submitted: autoSubmitted,
        switch_count: switchCountRef.current,
        paste_count: pasteCountRef.current,
        fullscreen_exits: fullscreenExitsRef.current,
      })
      if (res.success) {
        setState('submitted')
      } else {
        submittedRef.current = false
        setSubmitError(res.error?.message || t('public.exam.submitFailed'))
      }
    } catch (err: unknown) {
      submittedRef.current = false
      setSubmitError(apiErrorMessage(err, t('public.exam.submitFailed')))
    } finally {
      setSubmitting(false)
    }
  }
  handleSubmitRef.current = handleSubmit

  const setAnswer = (id: number, value: string | string[]) => {
    setAnswers((prev) => ({ ...prev, [String(id)]: value }))
  }

  const toggleMultiple = (id: number, option: string) => {
    setAnswers((prev) => {
      const current = Array.isArray(prev[String(id)]) ? (prev[String(id)] as string[]) : []
      const next = current.includes(option) ? current.filter((o) => o !== option) : [...current, option]
      return { ...prev, [String(id)]: next }
    })
  }

  if (state === 'loading') {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', p: 4 }}>
        <CircularProgress />
      </Box>
    )
  }

  if (state === 'error') {
    let message = error?.message || t('public.exam.loadFailed')
    if (error?.status === 404) message = t('public.exam.notFound')
    if (error?.status === 410) message = t('public.exam.expired')
    return (
      <Box sx={{ textAlign: 'center', p: 2 }}>
        <Typography variant="h6" color="error">{message}</Typography>
      </Box>
    )
  }

  if (state === 'submitted') {
    return (
      <Box sx={{ textAlign: 'center', p: 2 }}>
        <Typography variant="h6">{t('public.exam.submittedTitle')}</Typography>
      </Box>
    )
  }

  const questions: PublicQuestion[] = view?.questions?.questions || []

  return (
    <Box>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 1 }}>
        <Typography variant="h6">{t('public.exam.title')}</Typography>
        <Chip color={remainingSeconds < 60 ? 'error' : 'default'} label={formatTime(remainingSeconds)} />
      </Box>
      {view && (
        <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
          {t('public.exam.context', { name: view.candidate_name, job: view.job_title || '-' })}
        </Typography>
      )}
      <Divider sx={{ mb: 2 }} />

      {questions.map((q, idx) => (
        <Box key={q.id} sx={{ mb: 3 }}>
          <Typography variant="body1" sx={{ mb: 1 }}>
            {idx + 1}. {q.question} <Typography component="span" variant="caption" color="text.secondary">({q.score}{t('public.exam.pointsSuffix')})</Typography>
          </Typography>

          {q.type === 'single_choice' && (
            <RadioGroup value={answers[String(q.id)] || ''} onChange={(e) => setAnswer(q.id, e.target.value)}>
              {q.options?.map((opt) => (
                <FormControlLabel key={opt} value={opt} control={<Radio />} label={opt} />
              ))}
            </RadioGroup>
          )}

          {q.type === 'multiple_choice' && (
            <Box>
              {q.options?.map((opt) => (
                <FormControlLabel
                  key={opt}
                  control={
                    <Checkbox
                      checked={Array.isArray(answers[String(q.id)]) && (answers[String(q.id)] as string[]).includes(opt)}
                      onChange={() => toggleMultiple(q.id, opt)}
                    />
                  }
                  label={opt}
                />
              ))}
            </Box>
          )}

          {(q.type === 'short_answer' || q.type === 'code') && (
            <TextField
              fullWidth
              multiline
              rows={q.type === 'code' ? 8 : 4}
              value={answers[String(q.id)] || ''}
              onChange={(e) => setAnswer(q.id, e.target.value)}
              sx={q.type === 'code' ? { fontFamily: 'monospace' } : undefined}
            />
          )}
        </Box>
      ))}

      {submitError && (
        <Typography variant="body2" color="error" sx={{ mb: 1 }}>{submitError}</Typography>
      )}

      <Button variant="contained" fullWidth disabled={submitting} onClick={() => handleSubmit(false)}>
        {submitting ? t('public.exam.submitting') : t('public.exam.submit')}
      </Button>
    </Box>
  )
}
