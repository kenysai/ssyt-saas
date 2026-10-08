import { useCallback, useEffect, useRef, useState } from 'react'
import { Button, Typography, Divider, Box, CircularProgress, TextField } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/store/authStore'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { authApi, apiClient } from '@/api/client'
import { useToast } from '@/components/useToast'
import { passkeyApi } from '@/modules/user/api'
import { prepareRequestOptions, serializeAssertion } from '@/utils/webauthn'
import { isInWeComClient } from '@/utils/wecom'

export function Login() {
  const login = useAuthStore((s) => s.login)
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const toast = useToast()
  const { t } = useTranslation()
  const [loading, setLoading] = useState(false)
  const [wecomLoading, setWecomLoading] = useState(false)
  // The server decides whether mock login exists; a failed lookup means "no".
  const [mockLoginEnabled, setMockLoginEnabled] = useState(false)
  useEffect(() => {
    authApi.loginOptions()
      .then((res) => setMockLoginEnabled(Boolean(res?.success && res.data.mock_login)))
      .catch(() => setMockLoginEnabled(false))
  }, [])
  const [passkeyLoading, setPasskeyLoading] = useState(false)

  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')

  const handleWeComLogin = useCallback(async (code: string, type: 'qr' | 'oauth') => {
    setWecomLoading(true)
    try {
      const response = await authApi.login(code, type)
      if (response.success) {
        login(response.data.access_token, response.data.refresh_token, response.data.user)
        toast.success(t('login.success'))
        navigate('/')
      } else {
        toast.error(response.error?.message || t('login.failed'))
      }
    } catch (err: unknown) {
      const serverMessage = (err as { response?: { data?: { error?: { message?: string } } } })?.response?.data?.error?.message
      const errorMessage = serverMessage || (err instanceof Error ? err.message : t('login.failed'))
      toast.error(errorMessage)
    } finally {
      setWecomLoading(false)
    }
  }, [login, navigate, t, toast])

  // OAuth codes are single-use: remember the last one handled so re-running
  // this effect (dependency identity changes, StrictMode) never exchanges it twice.
  const handledCodeRef = useRef<string | null>(null)
  useEffect(() => {
    const code = searchParams.get('code')
    if (code && handledCodeRef.current !== code) {
      handledCodeRef.current = code
      const state = searchParams.get('state')
      handleWeComLogin(code, state === 'login_oauth' ? 'oauth' : 'qr')
    }
  }, [searchParams, handleWeComLogin])

  const handleLocalLogin = async () => {
    if (!username || !password) {
      toast.error(t('login.fillCredentials'))
      return
    }
    setLoading(true)
    try {
      const response = await apiClient.post('/api/auth/login/local', { username, password }) as {
        success: boolean
        data?: {
          access_token: string
          refresh_token: string
          user: { user_id: string; name: string; roles?: string[] }
        }
        error?: { message?: string }
      }
      if (response.success && response.data) {
        login(response.data.access_token, response.data.refresh_token, response.data.user)
        toast.success(t('login.success'))
        navigate('/')
      } else {
        toast.error(response.error?.message || t('login.failed'))
      }
    } catch (err: unknown) {
      const errorMessage = err instanceof Error ? err.message : t('login.failed')
      toast.error(errorMessage)
    } finally {
      setLoading(false)
    }
  }

  const handleMockLogin = async () => {
    setLoading(true)
    try {
      const mockUser = {
        user_id: 'dev_user',
        name: 'Developer',
        roles: ['admin'],
      }
      login('mock-dev-token', 'mock-refresh-token', mockUser)
      toast.success(t('login.mockSuccess'))
      navigate('/')
    } catch {
      toast.error(t('login.mockFailed'))
    } finally {
      setLoading(false)
    }
  }

  const handleWeComQRLogin = async () => {
    setWecomLoading(true)
    try {
      const redirectUri = `${window.location.origin}/login`
      const response = isInWeComClient()
        ? await authApi.getWeComOAuthUrl(redirectUri, 'login_oauth')
        : await authApi.getWeComQRUrl(redirectUri)
      if (response.success && response.data.url) {
        window.location.href = response.data.url
      } else {
        toast.error(t('login.wecomUrlFailed'))
      }
    } catch {
      toast.error(t('login.wecomUrlFailed'))
    } finally {
      setWecomLoading(false)
    }
  }

  const handlePasskeyLogin = async () => {
    if (!window.PublicKeyCredential) {
      toast.error(t('settings.passkey.notSupported'))
      return
    }
    setPasskeyLoading(true)
    try {
      const beginResp = await passkeyApi.loginBegin()
      if (!beginResp.success) {
        toast.error(t('login.failed'))
        return
      }
      const { options, challenge } = beginResp.data
      const assertion = await navigator.credentials.get(
        prepareRequestOptions(options as Record<string, unknown>)
      )
      if (!assertion) {
        toast.error(t('login.failed'))
        return
      }
      const finishResp = await passkeyApi.loginFinish(challenge, serializeAssertion(assertion as PublicKeyCredential))
      if (finishResp.success && finishResp.data) {
        const { access_token, refresh_token, user } = finishResp.data
        login(access_token, refresh_token, user as { user_id: string; name: string; roles?: string[] })
        toast.success(t('login.success'))
        navigate('/')
      } else {
        toast.error(t('login.failed'))
      }
    } catch (err: unknown) {
      const errorMessage = err instanceof Error ? err.message : t('login.failed')
      toast.error(errorMessage)
    } finally {
      setPasskeyLoading(false)
    }
  }

  return (
    <Box sx={{ textAlign: 'center' }}>
      <Typography variant="h5" sx={{ mb: 1, fontWeight: 'bold' }}>
        {t('login.title')}
      </Typography>
      <Typography variant="body2" color="text.secondary" sx={{ mb: 3 }}>
        {t('login.subtitle')}
      </Typography>

      {wecomLoading || loading || passkeyLoading ? (
        <Box sx={{ py: 5 }}>
          <CircularProgress />
          <Typography variant="body2" sx={{ mt: 2 }} color="text.secondary">
            {t('login.loading')}
          </Typography>
        </Box>
      ) : (
        <>
          <Box sx={{ mb: 3 }}>
            <TextField
              label={t('login.username')}
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              fullWidth
              sx={{ mb: 2 }}
              onKeyDown={(e) => e.key === 'Enter' && handleLocalLogin()}
            />
            <TextField
              label={t('login.password')}
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              fullWidth
              onKeyDown={(e) => e.key === 'Enter' && handleLocalLogin()}
            />
          </Box>

          <Button
            variant="contained"
            size="large"
            fullWidth
            onClick={handleLocalLogin}
            sx={{ mb: 2 }}
          >
            {t('login.submit')}
          </Button>

          <Divider sx={{ my: 2 }}>
            <Typography variant="caption" color="text.secondary">
              {t('login.otherMethods')}
            </Typography>
          </Divider>

          <Button
            variant="outlined"
            size="large"
            fullWidth
            onClick={handleWeComQRLogin}
            sx={{ mb: 2 }}
          >
            {t('login.wecom')}
          </Button>

          <Button
            variant="outlined"
            size="large"
            fullWidth
            onClick={handlePasskeyLogin}
            sx={{ mb: 2 }}
          >
            {t('login.passkey')}
          </Button>

          {mockLoginEnabled && (
            <>
              <Divider sx={{ my: 2 }}>
                <Typography variant="caption" color="text.secondary">
                  Development
                </Typography>
              </Divider>
              <Button variant="outlined" size="large" fullWidth onClick={handleMockLogin}>
                Mock Login (Dev Only)
              </Button>
            </>
          )}
        </>
      )}
    </Box>
  )
}
