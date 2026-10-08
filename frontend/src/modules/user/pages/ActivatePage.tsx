import { useEffect, useState } from 'react'
import { Alert, Box, Button, CircularProgress, TextField, Typography } from '@mui/material'
import { useNavigate, useParams } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/store/authStore'
import { activationApi } from '@/modules/user/api'
import { prepareCreationOptions, serializeCredential } from '@/utils/webauthn'

type Phase = 'checking' | 'invalid' | 'ready' | 'registering' | 'unsupported'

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
      // The server gives one answer for every unusable link; so does the page.
      .catch(() => { if (!cancelled) setPhase('invalid') })
    return () => { cancelled = true }
  }, [token])

  const activate = async () => {
    setError(null)
    setPhase('registering')
    try {
      const begin = await activationApi.begin(token)
      if (!begin.success) throw new Error('begin')
      const options = prepareCreationOptions(begin.data as Record<string, unknown>)
      const cred = await navigator.credentials.create(options) as PublicKeyCredential | null
      if (!cred) throw new Error('cancelled')
      const done = await activationApi.finish(token, serializeCredential(cred), deviceName.trim() || t('activate.defaultDeviceName'))
      if (!done.success) throw new Error('finish')
      login(done.data.access_token, done.data.refresh_token, done.data.user)
      navigate('/settings', { replace: true })
    } catch (err) {
      // A cancelled prompt or a refused device leaves the link usable, so offer a retry.
      const name = (err as { name?: string })?.name
      setError(name === 'NotAllowedError' || (err as Error)?.message === 'cancelled'
        ? t('activate.cancelled')
        : t('activate.failed'))
      setPhase('ready')
    }
  }

  return (
    <Box sx={{ maxWidth: 440, mx: 'auto', mt: 8, px: 2 }}>
      <Typography variant="h5" sx={{ mb: 1 }}>{t('activate.title')}</Typography>

      {phase === 'checking' && <CircularProgress size={24} />}

      {phase === 'invalid' && <Alert severity="error">{t('activate.invalid')}</Alert>}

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
