import { useEffect, useState } from 'react'
import { Button, Typography, Divider, Box, CircularProgress, TextField } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/store/authStore'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { authApi, apiClient } from '@/api/client'
import { useToast } from '@/components/ToastProvider'

export function Login() {
  const { login } = useAuthStore()
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const toast = useToast()
  const { t } = useTranslation()
  const [loading, setLoading] = useState(false)
  const [wecomLoading, setWecomLoading] = useState(false)

  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')

  useEffect(() => {
    const code = searchParams.get('code')
    if (code) {
      handleWeComLogin(code, 'oauth')
    }
  }, [searchParams])

  const handleWeComLogin = async (code: string, type: 'qr' | 'oauth') => {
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
      const errorMessage = err instanceof Error ? err.message : t('login.failed')
      toast.error(errorMessage)
    } finally {
      setWecomLoading(false)
    }
  }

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
      const response = await authApi.getWeComQRUrl()
      if (response.success && response.data.url) {
        toast.info(t('login.wecomConfigRequired'))
      }
    } catch {
      toast.error(t('login.wecomUrlFailed'))
    } finally {
      setWecomLoading(false)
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

      {wecomLoading || loading ? (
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

          {import.meta.env.DEV && (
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
