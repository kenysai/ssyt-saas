import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  examPublicApi, type ExamAnswer, type ExamAnswers, type ExamCounters, type ExamLinkMeta, type ExamPublicQuestion, type ExamSubmitRequest,
} from './examApi'
import {
  AUTOSAVE_MS, PASTE_MIN_CHARS, answersToSend, clearBackup, clockOffset, linkFailure, readBackup, remainingSeconds, resumeState, writeBackup,
  type LinkFailure,
} from './examUtils'

// The state machine of the page a candidate opens from the exam link: loading -> intro -> running -> submitted, or one of
// the ends the server can put it in (the link is invalid, expired, or the time is up). It holds what is not the server's
// to hold: the clock (the deadline is the server's, the browser only counts down to it by the server's time), the
// autosave (every AUTOSAVE_MS when something changed, at once when the page is left or the connection is back; a save
// that fails never interrupts the candidate), the counters of what the browser saw (switching away, leaving full screen,
// pasting a long text) and the submission (the answers are in the body, so a lost autosave costs nothing).

export type ExamPhase = 'loading' | 'intro' | 'running' | 'submitted' | 'invalid' | 'expired' | 'timeUp' | 'loadFailed'
export type SaveState = 'idle' | 'saving' | 'saved' | 'failed'

export interface ExamStats {
  switchCount: number
  pasteCount: number
}

// A submission that did not get through because of the connection is tried again this often (the server allows six a
// minute per link).
export const SUBMIT_RETRY_MS = 10_000

const END_PHASES: Partial<Record<LinkFailure, ExamPhase>> = { invalid: 'invalid', expired: 'expired', submitted: 'submitted', timeUp: 'timeUp' }

interface Counters {
  switchCount: number
  switchSeconds: number
  pasteCount: number
  pastes: { q: number; len: number }[]
  fullscreenExits: number
}

function leaveFullscreen() {
  if (document.fullscreenElement) document.exitFullscreen?.().catch(() => undefined)
}

const emptyCounters = (): Counters => ({ switchCount: 0, switchSeconds: 0, pasteCount: 0, pastes: [], fullscreenExits: 0 })

export function useExamSession(token: string) {
  const { t } = useTranslation()
  const [phase, setPhaseState] = useState<ExamPhase>('loading')
  const [meta, setMeta] = useState<ExamLinkMeta | null>(null)
  const [questions, setQuestions] = useState<ExamPublicQuestion[]>([])
  const [answers, setAnswersState] = useState<ExamAnswers>({})
  const [remaining, setRemaining] = useState<number | null>(null)
  const [saveState, setSaveState] = useState<SaveState>('idle')
  const [savedAt, setSavedAt] = useState<number | null>(null)
  const [stats, setStats] = useState<ExamStats>({ switchCount: 0, pasteCount: 0 })
  const [starting, setStarting] = useState(false)
  const [startError, setStartError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [submitError, setSubmitError] = useState('')

  // What the timers and event handlers read: refs, so they never see a stale render.
  const phaseRef = useRef<ExamPhase>('loading')
  const answersRef = useRef<ExamAnswers>({})
  const seqRef = useRef(0)
  const countersRef = useRef<Counters>(emptyCounters())
  const dirtyRef = useRef(false)
  const savingRef = useRef(false)
  const queuedRef = useRef(false)
  const submittingRef = useRef(false)
  const startingRef = useRef(false)
  const offsetRef = useRef(0)
  const deadlineRef = useRef<string | null>(null)
  const timedRef = useRef(false)
  const startedLocalRef = useRef(0)
  const hiddenSinceRef = useRef<number | null>(null)
  const nextSubmitAtRef = useRef(0)

  const setPhase = useCallback((p: ExamPhase) => {
    phaseRef.current = p
    setPhaseState(p)
  }, [])

  // The exam is over for this page: the backup is no longer needed and full screen is left.
  const end = useCallback((p: ExamPhase) => {
    phaseRef.current = p
    setPhaseState(p)
    clearBackup(token)
    leaveFullscreen()
  }, [token])

  const countersBody = useCallback((): ExamCounters => {
    const c = countersRef.current
    return {
      switch_count: c.switchCount, paste_count: c.pasteCount, fullscreen_exits: c.fullscreenExits,
      integrity: { pastes: c.pastes, switch_seconds: c.switchSeconds },
    }
  }, [])

  const persist = useCallback(() => {
    if (phaseRef.current === 'running') writeBackup(token, { answers: answersRef.current, seq: seqRef.current, counters: countersBody() })
  }, [token, countersBody])

  // ---------------------------------------------------------------- loading

  const load = useCallback(async () => {
    setPhase('loading')
    try {
      const res = await examPublicApi.view(token)
      if (res.success !== true || !res.data) throw new Error('unexpected response')
      offsetRef.current = clockOffset(res.data.server_time, Date.now())
      setMeta(res.data)
      setPhase(res.data.state === 'submitted' ? 'submitted' : 'intro')
    } catch (err) {
      setPhase(END_PHASES[linkFailure(err)] ?? 'loadFailed')
    }
  }, [token, setPhase])

  useEffect(() => {
    void load()
  }, [load])

  // The connection came back while the page could not load: try again by itself.
  useEffect(() => {
    if (phase !== 'loadFailed') return
    const again = () => void load()
    window.addEventListener('online', again)
    return () => window.removeEventListener('online', again)
  }, [phase, load])

  // ---------------------------------------------------------------- starting

  const start = useCallback(async () => {
    if (startingRef.current || phaseRef.current !== 'intro') return
    startingRef.current = true
    setStarting(true)
    setStartError('')
    // Full screen needs the click that called this: ask for it first, the candidate may refuse (the exits are counted anyway).
    void document.documentElement.requestFullscreen?.().catch(() => undefined)
    try {
      const res = await examPublicApi.start(token)
      if (res.success !== true || !res.data) throw new Error('unexpected response')
      const s = res.data
      offsetRef.current = clockOffset(s.server_time, Date.now())
      deadlineRef.current = s.deadline_at
      timedRef.current = (meta?.time_limit_seconds ?? 0) > 0
      const resumed = resumeState(s, readBackup(token))
      answersRef.current = resumed.answers
      seqRef.current = resumed.seq
      countersRef.current = resumed.counters
        ? { ...emptyCounters(), switchCount: resumed.counters.switch_count, pasteCount: resumed.counters.paste_count, fullscreenExits: resumed.counters.fullscreen_exits,
            switchSeconds: resumed.counters.integrity.switch_seconds, pastes: resumed.counters.integrity.pastes }
        : emptyCounters()
      dirtyRef.current = resumed.fromBackup
      startedLocalRef.current = Date.now()
      setQuestions(s.questions)
      setAnswersState(resumed.answers)
      setStats({ switchCount: countersRef.current.switchCount, pasteCount: countersRef.current.pasteCount })
      setRemaining(timedRef.current ? remainingSeconds(s.deadline_at, offsetRef.current, Date.now()) : null)
      setSaveState('idle')
      setPhase('running')
    } catch (err) {
      leaveFullscreen()
      const f = linkFailure(err)
      const over = END_PHASES[f]
      if (over) end(over)
      else setStartError(t(f === 'rateLimited' ? 'recruit.exam.public.tryLater' : 'recruit.exam.public.startFailed'))
    } finally {
      startingRef.current = false
      setStarting(false)
    }
  }, [token, meta, t, setPhase, end])

  // ---------------------------------------------------------------- answering and saving

  const setAnswer = useCallback((id: number, value: ExamAnswer) => {
    const next = { ...answersRef.current, [String(id)]: value }
    answersRef.current = next
    dirtyRef.current = true
    setAnswersState(next)
    persist()
  }, [persist])

  const flush = useCallback(async (): Promise<void> => {
    if (phaseRef.current !== 'running' || !dirtyRef.current || submittingRef.current) return
    if (savingRef.current) {
      queuedRef.current = true
      return
    }
    savingRef.current = true
    dirtyRef.current = false // whatever changes while the request is on its way sets it again
    setSaveState('saving')
    const seq = ++seqRef.current
    persist()
    try {
      const res = await examPublicApi.save(token, { answers: answersToSend(answersRef.current), seq, ...countersBody() })
      if (res.data?.accepted) {
        setSaveState('saved')
        setSavedAt(Date.now() + offsetRef.current)
        if (res.data.deadline_at) deadlineRef.current = res.data.deadline_at
      } else {
        // a save of another page of this link is newer: take its number so that the next one counts
        dirtyRef.current = true
        setSaveState('failed')
        try {
          const again = await examPublicApi.start(token)
          if (again.data) seqRef.current = Math.max(seqRef.current, again.data.save_seq)
        } catch {
          // the next try finds out
        }
      }
    } catch (err) {
      const f = linkFailure(err)
      const over = END_PHASES[f]
      if (over) {
        end(over)
      } else {
        dirtyRef.current = true // not saved: the next autosave sends it again
        // too many requests is no failure of the candidate's: nothing is shown, the next tick tries again
        setSaveState(f === 'rateLimited' ? 'idle' : 'failed')
      }
    } finally {
      savingRef.current = false
      if (queuedRef.current) {
        queuedRef.current = false
        void flush()
      }
    }
  }, [token, countersBody, persist, end])

  const recordPaste = useCallback((questionId: number, length: number) => {
    if (length < PASTE_MIN_CHARS) return
    const c = countersRef.current
    c.pasteCount += 1
    c.pastes = [...c.pastes, { q: questionId, len: length }].slice(-200)
    dirtyRef.current = true
    setStats({ switchCount: c.switchCount, pasteCount: c.pasteCount })
    persist()
  }, [persist])

  // ---------------------------------------------------------------- submitting

  const submit = useCallback(async (auto: boolean) => {
    if (phaseRef.current !== 'running' || submittingRef.current) return
    submittingRef.current = true
    setSubmitting(true)
    setSubmitError('')
    const body = (seq: number | undefined): ExamSubmitRequest => ({
      answers: answersToSend(answersRef.current), ...(seq === undefined ? {} : { seq }), auto_submitted: auto,
      time_used_seconds: Math.max(0, Math.round((Date.now() - startedLocalRef.current) / 1000)), ...countersBody(),
    })
    try {
      try {
        await examPublicApi.submit(token, body(++seqRef.current))
      } catch (err) {
        // another page of this link saved later than this number: the candidate's own final answers go without one
        if (linkFailure(err) !== 'seq') throw err
        await examPublicApi.submit(token, body(undefined))
      }
      end('submitted')
    } catch (err) {
      const f = linkFailure(err)
      const over = END_PHASES[f]
      if (over) {
        end(over)
      } else {
        setSubmitError(t(f === 'rateLimited' ? 'recruit.exam.public.tryLater' : 'recruit.exam.public.submitFailed'))
        nextSubmitAtRef.current = Date.now() + SUBMIT_RETRY_MS
      }
    } finally {
      submittingRef.current = false
      setSubmitting(false)
    }
  }, [token, countersBody, end, t])

  // ---------------------------------------------------------------- while running

  // The countdown (by the server's clock) and, when it reaches 0, the submission, repeated while the connection is down.
  useEffect(() => {
    if (phase !== 'running') return
    const tick = () => {
      if (!timedRef.current) return
      const left = remainingSeconds(deadlineRef.current, offsetRef.current, Date.now())
      setRemaining(left)
      if (left === 0 && Date.now() >= nextSubmitAtRef.current) void submit(true)
    }
    tick()
    const id = window.setInterval(tick, 1000)
    return () => window.clearInterval(id)
  }, [phase, submit])

  // The autosave, and a save at once when the connection is back.
  useEffect(() => {
    if (phase !== 'running') return
    const id = window.setInterval(() => void flush(), AUTOSAVE_MS)
    const online = () => void flush()
    window.addEventListener('online', online)
    return () => {
      window.clearInterval(id)
      window.removeEventListener('online', online)
    }
  }, [phase, flush])

  // Switching away, leaving the tab, leaving full screen: counted as signals (the browser's own word, never evidence), and
  // what is written so far is saved at once when the page is left.
  useEffect(() => {
    if (phase !== 'running') return
    const changed = () => {
      const c = countersRef.current
      dirtyRef.current = true
      setStats({ switchCount: c.switchCount, pasteCount: c.pasteCount })
      persist()
    }
    const onVisibility = () => {
      const c = countersRef.current
      if (document.hidden) {
        hiddenSinceRef.current = Date.now()
        c.switchCount += 1
        changed()
        void flush()
      } else if (hiddenSinceRef.current !== null) {
        c.switchSeconds += Math.round((Date.now() - hiddenSinceRef.current) / 1000)
        hiddenSinceRef.current = null
        dirtyRef.current = true
      }
    }
    const onBlur = () => {
      if (document.hidden) return
      countersRef.current.switchCount += 1
      changed()
    }
    const onFullscreen = () => {
      if (document.fullscreenElement || phaseRef.current !== 'running') return
      countersRef.current.fullscreenExits += 1
      changed()
    }
    document.addEventListener('visibilitychange', onVisibility)
    window.addEventListener('blur', onBlur)
    document.addEventListener('fullscreenchange', onFullscreen)
    return () => {
      document.removeEventListener('visibilitychange', onVisibility)
      window.removeEventListener('blur', onBlur)
      document.removeEventListener('fullscreenchange', onFullscreen)
    }
  }, [phase, flush, persist])

  const timed = (meta?.time_limit_seconds ?? 0) > 0

  return {
    phase, meta, questions, answers, remaining, timed, saveState, savedAt, stats, starting, startError, submitting, submitError,
    load, start, setAnswer, recordPaste, submit,
  }
}
