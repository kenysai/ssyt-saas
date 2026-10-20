import { useEffect, useState } from 'react'
import { Alert, Box, Button, CircularProgress, TextField, Typography } from '@mui/material'
import { useNavigate, useParams } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/store/authStore'
import { activationApi } from '@/modules/user/api'
import { prepareCreationOptions, serializeCredential } from '@/utils/webauthn'
import { apiErrorBody, errorBodyMessage, type ApiErrorBody } from '@/utils/apiError'

type Phase = 'checking' | 'invalid' | 'ready' | 'registering' | 'unsupported'

// Answers after which trying again cannot help: the link is unusable, or links are switched off.
const FINAL_CODES = new Set(['AUTH_INVITATION_INVALID', 'AUTH_INVITATIONS_UNAVAILABLE'])

// The page behind a one-time activation link. Its owner has no password and no session,
// so the page does a single thing: register a Passkey on this device, then sign in.
export function ActivatePage() {
  const { token = '' } = useParams()
  const { t } = useTranslation()
  const navigate = useNavigate()
  const login = useAuthStore((s) => s.login)

  const [phase, setPhase] = useState<Phase>('checking')
  const [who, setWho] = useState<{ name: string; username?: string } | null>(null)
  const [deviceName, setDeviceName] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [invalidReason, setInvalidReason] = useState<ApiErrorBody | null>(null) // null: the link is invalid or expired

  // A final answer ends the page on its reason (an invalid link keeps the page's own wording, which says what to do);
  // any other leaves the form up with the reason, so the user can try again.
  const showFailure = (body: ApiErrorBody | undefined, fallback: string) => {
    if (body?.code && FINAL_CODES.has(body.code)) {
      setInvalidReason(body.code === 'AUTH_INVITATION_INVALID' ? null : body)
      setPhase('invalid')
      return
    }
    setError(errorBodyMessage(body, fallback))
    setPhase('ready')
  }

  useEffect(() => {
    if (!window.PublicKeyCredential) {
      setPhase('unsupported')
      return
    }
    let cancelled = false
    activationApi.preview(token)
      .then((res) => {
        if (cancelled) return
        if (res?.success) {
          setWho(res.data)
          setPhase('ready')
        } else {
          setPhase('invalid')
        }
      })
      // The server gives one answer (AUTH_INVITATION_INVALID) for every unusable link; any other failure (too many
      // requests, a server error) says nothing about the link, so it is shown by its own reason.
      .catch((err) => {
        if (cancelled) return
        const body = apiErrorBody(err)
        setInvalidReason(body?.code && !FINAL_CODES.has(body.code) ? body : null)
        setPhase('invalid')
      })
    return () => { cancelled = true }
  }, [token])

  const activate = async () => {
    setError(null)
    setPhase('registering')
    try {
      const begin = await activationApi.begin(token)
      if (!begin.success) {
        showFailure(begin.error, t('activate.failed'))
        return
      }
      const options = prepareCreationOptions(begin.data as Record<string, unknown>)
      const cred = await navigator.credentials.create(options) as PublicKeyCredential | null
      if (!cred) throw new Error('cancelled')
      const done = await activationApi.finish(token, serializeCredential(cred), deviceName.trim() || t('activate.defaultDeviceName'))
      if (!done.success) {
        showFailure(done.error, t('activate.failed'))
        return
      }
      login(done.data.access_token, done.data.refresh_token, done.data.user)
      navigate('/settings', { replace: true })
    } catch (err) {
      // A cancelled prompt leaves the link usable, so offer a retry; a refusal by the server says why.
      const name = (err as { name?: string })?.name
      if (name === 'NotAllowedError' || (err as Error)?.message === 'cancelled') {
        setError(t('activate.cancelled'))
        setPhase('ready')
        return
      }
      showFailure(apiErrorBody(err), t('activate.failed'))
    }
  }

  return (
    <Box sx={{ maxWidth: 440, mx: 'auto', mt: 8, px: 2 }}>
      <Typography variant="h5" sx={{ mb: 1 }}>{t('activate.title')}</Typography>

      {phase === 'checking' && <CircularProgress size={24} />}

      {phase === 'invalid' && <Alert severity="error">{invalidReason ? errorBodyMessage(invalidReason, t('activate.invalid')) : t('activate.invalid')}</Alert>}

      {phase === 'unsupported' && <Alert severity="warning">{t('activate.unsupported')}</Alert>}

      {(phase === 'ready' || phase === 'registering') && who && (
        <>
          <Typography color="text.secondary" sx={{ mb: 3 }}>
            {t('activate.intro', { name: who.name })}
          </Typography>
          {who.username && (
            <Typography variant="body2" sx={{ mb: 2 }}>
              {t('activate.account')}: <strong>{who.username}</strong>
            </Typography>
          )}
          <TextField
            fullWidth
            size="small"
            label={t('activate.deviceName')}
            placeholder={t('activate.deviceNamePlaceholder')}
            value={deviceName}
            onChange={(e) => setDeviceName(e.target.value)}
            disabled={phase === 'registering'}
            sx={{ mb: 2 }}
          />
          {error && <Alert severity="error" sx={{ mb: 2 }}>{error}</Alert>}
          <Button variant="contained" fullWidth onClick={activate} disabled={phase === 'registering'}>
            {phase === 'registering' ? t('activate.registering') : t('activate.submit')}
          </Button>
          <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mt: 2 }}>
            {t('activate.hint')}
          </Typography>
        </>
      )}
    </Box>
  )
}
