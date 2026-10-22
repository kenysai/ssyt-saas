import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { IntakeEvent } from './api'
import { applyStreamEvent, initialStream, startStream, type StreamState } from './analysis'
import { errorMessage } from './utils'

export type StreamCall = (onEvent: (e: IntakeEvent) => void, signal: AbortSignal) => Promise<void>

// Runs one of the AI streams (upload, re-upload, rescore, parse) and keeps what the user is shown of it: the stage, the
// text the model has written so far and how it ended. A stream is never left open-ended: it ends as finished (a
// terminal frame came) or as failed (an error frame, a refused request, a connection that broke or closed without a
// terminal frame). Leaving the screen aborts it: the server then stops the AI call and writes nothing.
export function useIntakeStream() {
  const { t } = useTranslation()
  const [state, setState] = useState<StreamState>(initialStream)
  const abort = useRef<AbortController | null>(null)

  useEffect(() => {
    return () => abort.current?.abort()
  }, [])

  const reset = useCallback(() => {
    abort.current?.abort()
    abort.current = null
    setState(initialStream)
  }, [])

  // Resolves with the state the stream ended in; onFrame sees every frame as it arrives.
  const run = useCallback(
    async (call: StreamCall, onFrame?: (e: IntakeEvent) => void): Promise<StreamState> => {
      abort.current?.abort()
      const controller = new AbortController()
      abort.current = controller
      let local = startStream()
      setState(local)
      try {
        await call((e) => {
          local = applyStreamEvent(local, e)
          setState(local)
          onFrame?.(e)
        }, controller.signal)
        // A stream that closed without saying how it ended was cut (a proxy, a restart): never shown as success.
        if (!local.finished) local = { ...local, stage: 'error', failed: true, errorMsg: t('recruit.intake.message.streamInterrupted'), finished: true }
      } catch (err) {
        if (controller.signal.aborted) return { ...local, busy: false }
        local = { ...local, stage: 'error', failed: true, errorMsg: errorMessage(t, err, t('recruit.intake.message.streamFailed')), finished: true }
      }
      local = { ...local, busy: false }
      if (!controller.signal.aborted) setState(local)
      return local
    },
    [t],
  )

  return { state, run, reset }
}
