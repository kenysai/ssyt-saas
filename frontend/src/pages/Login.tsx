import { useCallback, useEffect, useRef, useState } from 'react'
import { Button, Divider, Spin } from 'antd'
import { Box, Text } from '@/ui'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/store/authStore'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { authApi } from '@/api/client'
import { useToast } from '@/components/useToast'
import { passkeyApi } from '@/modules/user/api'
import { prepareRequestOptions, serializeAssertion } from '@/utils/webauthn'
import { isInWeComClient } from '@/utils/wecom'
import { apiErrorMessage, envelopeErrorMessage } from '@/utils/apiError'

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

  const handleWeComLogin = useCallback(async (code: string, type: 'qr' | 'oauth') => {
    setWecomLoading(true)
    try {
      const response = await authApi.login(code, type)
      if (response.success) {
        login(response.data.access_token, response.data.refresh_token, response.data.user)
        toast.success(t('login.success'))
        navigate('/')
      } else {
        toast.error(envelopeErrorMessage(response, t('login.failed')))
      }
    } catch (err: unknown) {
      toast.error(apiErrorMessage(err, t('login.failed')))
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

  const handleMockLogin = async () => {
    setLoading(true)
    try {
      const mockUser = {
        user_id: 'dev_user',
        name: 'Developer',
        roles: ['admin'],
      }
      const { setMenus, setPermissions, loadUserMenus } = useAuthStore.getState()
      login('mock-dev-token', 'mock-refresh-token', mockUser)
      setMenus([])
      setPermissions([])
      await loadUserMenus()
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
      toast.error(apiErrorMessage(err, t('login.failed')))
    } finally {
      setPasskeyLoading(false)
    }
  }

  return (
    <Box sx={{ textAlign: 'center' }}>
      {wecomLoading || loading || passkeyLoading ? (
        <Box sx={{ py: 5 }}>
          <Spin />
          <Text variant="body2" sx={{ mt: 2 }} color="text.secondary">
            {t('login.loading')}
          </Text>
        </Box>
      ) : (
        <>
          {/* Neither needs a user name: a Passkey names its account itself, and WeCom knows who scanned */}
          <Button type="primary" size="large" block onClick={handlePasskeyLogin} style={{ marginBottom: 16 }}>
            {t('login.passkey')}
          </Button>

          <Button size="large" block onClick={handleWeComQRLogin} style={{ marginBottom: 16 }}>
            {t('login.wecom')}
          </Button>

          {mockLoginEnabled && (
            <>
              <Divider style={{ margin: '16px 0' }}>
                <Text variant="caption" color="text.secondary">
                  Development
                </Text>
              </Divider>
              <Button size="large" block onClick={handleMockLogin}>
                Mock Login (Dev Only)
              </Button>
            </>
          )}
        </>
      )}
    </Box>
  )
}
