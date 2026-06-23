import { useEffect, useState } from 'react'
import { Button, Typography, Divider, Box, CircularProgress, TextField } from '@mui/material'
import { useAuthStore } from '@/store/authStore'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { authApi, apiClient } from '@/api/client'
import { useToast } from '@/components/ToastProvider'

export function Login() {
  const { login } = useAuthStore()
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const toast = useToast()
  const [loading, setLoading] = useState(false)
  const [wecomLoading, setWecomLoading] = useState(false)

  // Local login form
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')

  // Handle WeCom OAuth callback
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
        toast.success('登录成功')
        navigate('/')
      } else {
        toast.error(response.error?.message || '登录失败')
      }
    } catch (err: unknown) {
      const errorMessage = err instanceof Error ? err.message : '登录失败'
      toast.error(errorMessage)
    } finally {
      setWecomLoading(false)
    }
  }

  // Local login with username/password
  const handleLocalLogin = async () => {
    if (!username || !password) {
      toast.error('请输入用户名和密码')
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
        toast.success('登录成功')
        navigate('/')
      } else {
        toast.error(response.error?.message || '登录失败')
      }
    } catch (err: unknown) {
      const errorMessage = err instanceof Error ? err.message : '登录失败'
      toast.error(errorMessage)
    } finally {
      setLoading(false)
    }
  }

  // Development mock login (bypass WeCom for testing)
  const handleMockLogin = async () => {
    setLoading(true)
    try {
      const mockUser = {
        user_id: 'dev_user',
        name: 'Developer',
        roles: ['admin'],
      }
      login('mock-dev-token', 'mock-refresh-token', mockUser)
      toast.success('模拟登录成功 (仅开发环境)')
      navigate('/')
    } catch {
      toast.error('模拟登录失败')
    } finally {
      setLoading(false)
    }
  }

  // WeCom QR login URL generation
  const handleWeComQRLogin = async () => {
    setWecomLoading(true)
    try {
      const response = await authApi.getWeComQRUrl()
      if (response.success && response.data.url) {
        toast.info('企业微信登录需要配置企业微信')
      }
    } catch {
      toast.error('获取企业微信登录链接失败')
    } finally {
      setWecomLoading(false)
    }
  }

  return (
    <Box sx={{ textAlign: 'center' }}>
      <Typography variant="h5" sx={{ mb: 1, fontWeight: 'bold' }}>
        DGT SaaS
      </Typography>
      <Typography variant="body2" color="text.secondary" sx={{ mb: 3 }}>
        企业管理平台
      </Typography>

      {wecomLoading || loading ? (
        <Box sx={{ py: 5 }}>
          <CircularProgress />
          <Typography variant="body2" sx={{ mt: 2 }} color="text.secondary">
            登录中...
          </Typography>
        </Box>
      ) : (
        <>
          {/* Local Login Form */}
          <Box sx={{ mb: 3 }}>
            <TextField
              label="用户名"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              fullWidth
              sx={{ mb: 2 }}
              onKeyDown={(e) => e.key === 'Enter' && handleLocalLogin()}
            />
            <TextField
              label="密码"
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
            登录
          </Button>

          <Divider sx={{ my: 2 }}>
            <Typography variant="caption" color="text.secondary">
              其他方式
            </Typography>
          </Divider>

          {/* WeCom Login Button */}
          <Button
            variant="outlined"
            size="large"
            fullWidth
            onClick={handleWeComQRLogin}
            sx={{ mb: 2 }}
          >
            企业微信登录
          </Button>

          {/* Mock Login for Development */}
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
