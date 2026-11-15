import { useCallback, useEffect, useRef, useState } from 'react'
import { Alert, Button, Form, Input, Spin } from 'antd'
import { useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { Box, Text } from '@/ui'
import { useAuthStore } from '@/store/authStore'
import { activationApi } from '@/modules/user/api'
import { authApi } from '@/api/client'
import { prepareCreationOptions, serializeCredential } from '@/utils/webauthn'
import { isInWeComClient } from '@/utils/wecom'
import { apiErrorBody, apiErrorMessage, envelopeErrorMessage, errorBodyMessage, type ApiErrorBody } from '@/utils/apiError'

type Phase = 'checking' | 'invalid' | 'ready' | 'registering' | 'unsupported' | 'wecom'

// Not every device can hold a Passkey: Windows 7/8.1 has no WebAuthn at all, and neither a Huawei
// phone without Google services nor an old embedded browser is likely to have one. The page cannot
// create one there, so it offers the ways out instead of a retry that cannot work.

// The answer after which trying again cannot help. Only the admin endpoint that issues a link can say that links are
// switched off (AUTH_INVITATIONS_UNAVAILABLE); the public activation routes do not exist then, so it never reaches this page.
const INVALID_LINK = 'AUTH_INVITATION_INVALID'

// The page behind a one-time activation link. Its owner has no password and no session, so the page does one thing:
// turn the link into a way to sign in — a Passkey on this device, or, where the device cannot hold one, a bound WeCom
// identity.
export function ActivatePage() {
  const { token = '' } = useParams()
  const [searchParams] = useSearchParams()
  const { t } = useTranslation()
  const navigate = useNavigate()
  const login = useAuthStore((s) => s.login)

  const [phase, setPhase] = useState<Phase>('checking')
  const [who, setWho] = useState<{ name: string; username?: string } | null>(null)
  // The name of the device lives in the form: the page asks for it only when the device can hold a Passkey.
  const [activateForm] = Form.useForm<{ deviceName: string }>()
  const [error, setError] = useState<string | null>(null)
  const [invalidReason, setInvalidReason] = useState<ApiErrorBody | null>(null) // null: the link is invalid or expired

  // An invalid link ends the page on its own wording, which says what to do; any other answer leaves the form up
  // with its reason (the translated message of the code the server sent), so the user can try again.
  const showFailure = useCallback((body: ApiErrorBody | undefined, fallback: string) => {
    if (body?.code === INVALID_LINK) {
      setInvalidReason(null)
      setPhase('invalid')
      return
    }
    setError(errorBodyMessage(body, fallback))
    setPhase(window.PublicKeyCredential ? 'ready' : 'unsupported')
  }, [])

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
          // A WeCom activation is already under way: its answer decides the page, not the preview.
          setPhase((p) => (p === 'checking' ? 'ready' : p))
        } else {
          setPhase((p) => (p === 'checking' ? 'invalid' : p))
        }
      })
      // The server gives one answer (AUTH_INVITATION_INVALID) for every unusable link; any other failure (too many
      // requests, a server error) says nothing about the link, so it is shown by its own reason.
      .catch((err) => {
        if (cancelled) return
        const body = apiErrorBody(err)
        setInvalidReason(body?.code && body.code !== INVALID_LINK ? body : null)
        setPhase((p) => (p === 'checking' ? 'invalid' : p))
      })
    return () => { cancelled = true }
  }, [token])

  // WeCom hands the code back to this same page (it is the redirect URI), so the activation finishes
  // here: the code travels with the token, which is what the link holder already has.
  const finishWeCom = useCallback(async (wecomCode: string) => {
    setPhase('wecom')
    try {
      const res = await activationApi.wecom(token, wecomCode, isInWeComClient() ? 'oauth' : 'qr')
      if (res?.success) {
        login(res.data.access_token, res.data.refresh_token, res.data.user)
        navigate('/settings', { replace: true })
        return
      }
      showFailure(res?.error, t('activate.wecomFailed'))
    } catch (err) {
      showFailure(apiErrorBody(err), t('activate.wecomFailed'))
    }
  }, [token, login, navigate, t, showFailure])

  // The code is single-use: remember the last one handled so re-running this effect (StrictMode) never
  // exchanges it twice.
  const handledCode = useRef<string | null>(null)
  const code = searchParams.get('code')
  useEffect(() => {
    if (!code || handledCode.current === code) return
    handledCode.current = code
    finishWeCom(code)
  }, [code, finishWeCom])

  // Leaving the page for WeCom and coming back loses nothing: the redirect URI is this page. On a device
  // without a Passkey the QR is scanned with a phone; inside the WeCom client no scan is needed at all.
  const startWeCom = async () => {
    const previous = phase === 'unsupported' ? 'unsupported' : 'ready'
    setError(null)
    setPhase('wecom')
    try {
      const redirectUri = `${window.location.origin}/activate/${token}`
      const res = isInWeComClient()
        ? await authApi.getWeComOAuthUrl(redirectUri, 'activate_oauth')
        : await authApi.getWeComQRUrl(redirectUri)
      if (res.success && res.data.url) {
        window.location.href = res.data.url
        return
      }
      setError(envelopeErrorMessage(res, t('activate.wecomFailed')))
    } catch (err) {
      setError(apiErrorMessage(err, t('activate.wecomFailed')))
    }
    setPhase(previous)
  }

  const activate = async ({ deviceName }: { deviceName: string }) => {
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
      const done = await activationApi.finish(token, serializeCredential(cred), (deviceName ?? '').trim() || t('activate.defaultDeviceName'))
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
      // The browser answered with the options in hand: this device cannot make a Passkey at all, so offer the
      // same ways out as a browser without the API. The link is still valid either way.
      if (name === 'NotSupportedError') {
        setPhase('unsupported')
        return
      }
      // A mismatch between the page's origin and the server's Passkey domain. Nothing on the page can fix it.
      if (name === 'SecurityError') {
        setError(t('activate.originMismatch'))
        setPhase('ready')
        return
      }
      showFailure(apiErrorBody(err), t('activate.failed'))
    }
  }

  // The way in when this device cannot hold a Passkey. A link holder who is signed in with WeCom does
  // not need one, and WeCom works on any device that has a browser.
  const wecomButton = (
    <Button block style={{ marginTop: 12 }} onClick={startWeCom}>
      {t('activate.wecomActivate')}
    </Button>
  )

  return (
    <Box sx={{ maxWidth: 440, mx: 'auto', mt: 8, px: 2 }}>
      <Text variant="h5" sx={{ mb: 1 }}>{t('activate.title')}</Text>

      {error && <Alert type="error" title={error} style={{ marginBottom: 16 }} />}

      {phase === 'checking' && <Spin size="small" />}

      {phase === 'wecom' && (
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 2, py: 2 }}>
          <Spin size="small" />
          <Text variant="body2" color="text.secondary">{t('activate.wecomActivating')}</Text>
        </Box>
      )}

      {phase === 'invalid' && <Alert type="error" title={invalidReason ? errorBodyMessage(invalidReason, t('activate.invalid')) : t('activate.invalid')} />}

      {phase === 'unsupported' && (
        <>
          <Alert type="warning" title={t('activate.unsupported')} style={{ marginBottom: 16 }} />
          {wecomButton}
          <Text variant="subtitle2" sx={{ mt: 3, mb: 1 }}>{t('activate.unsupportedNext')}</Text>
          <Box component="ol" sx={{ pl: 3, my: 0, '& li': { mb: 1.5 } }}>
            <li>
              <Text variant="body2"><strong>{t('activate.device.title')}</strong></Text>
              <Text variant="body2" color="text.secondary">{t('activate.device.detail')}</Text>
            </li>
            <li>
              <Text variant="body2"><strong>{t('activate.wecom.title')}</strong></Text>
              <Text variant="body2" color="text.secondary">{t('activate.wecom.detail')}</Text>
            </li>
            <li>
              <Text variant="body2"><strong>{t('activate.admin.title')}</strong></Text>
              <Text variant="body2" color="text.secondary">{t('activate.admin.detail')}</Text>
            </li>
          </Box>
          <Text variant="caption" color="text.secondary" sx={{ display: 'block' }}>
            {t('activate.linkPortable')}
          </Text>
        </>
      )}

      {(phase === 'ready' || phase === 'registering') && who && (
        <>
          <Text color="text.secondary" sx={{ mb: 3 }}>
            {t('activate.intro', { name: who.name })}
          </Text>
          {who.username && (
            <Text variant="body2" sx={{ mb: 2 }}>
              {t('activate.account')}: <strong>{who.username}</strong>
            </Text>
          )}
          <Form form={activateForm} layout="vertical" onFinish={activate} initialValues={{ deviceName: '' }}>
            <Form.Item name="deviceName" label={t('activate.deviceName')}>
              <Input
                placeholder={t('activate.deviceNamePlaceholder')}
                disabled={phase === 'registering'}
              />
            </Form.Item>
            <Button block type="primary" onClick={() => activateForm.submit()} disabled={phase === 'registering'}>
              {phase === 'registering' ? t('activate.registering') : t('activate.submit')}
            </Button>
          </Form>
          {wecomButton}
          <Text variant="caption" color="text.secondary" sx={{ display: 'block', mt: 1.5 }}>
            {t('activate.wecomHint')}
          </Text>
          <Text variant="caption" color="text.secondary" sx={{ display: 'block', mt: 1 }}>
            {t('activate.hint')}
          </Text>
        </>
      )}
    </Box>
  )
}
