import axios from 'axios'
import type { ApiResponse } from './types'

const baseURL = import.meta.env.VITE_API_BASE_URL ?? ''

export const apiClient = axios.create({
  baseURL,
  timeout: 10000,
  headers: {
    'Content-Type': 'application/json',
  },
})

// Request interceptor
apiClient.interceptors.request.use(
  (config) => {
    const token = localStorage.getItem('access_token')
    if (token) {
      config.headers.Authorization = `Bearer ${token}`
    }
    return config
  },
  (error) => Promise.reject(error)
)

// Response interceptor
apiClient.interceptors.response.use(
  (response) => {
    // Handle 204 No Content as success
    if (response.status === 204) {
      return { success: true, data: null }
    }
    return response.data
  },
  async (error) => {
    const originalRequest = error.config

    // If 401 and we have a refresh token, try to refresh
    if (error.response?.status === 401 && !originalRequest._retry) {
      originalRequest._retry = true

      const refreshToken = localStorage.getItem('refresh_token')
      if (refreshToken) {
        try {
          const response = await axios.post<ApiResponse<{
            access_token: string
            refresh_token?: string
            user?: { user_id: string; name: string; avatar?: string }
          }>>(`${baseURL}/api/auth/refresh`, {
            refresh_token: refreshToken,
          })

          if (response.data.success) {
            const { access_token, refresh_token, user } = response.data.data
            localStorage.setItem('access_token', access_token)
            if (refresh_token) {
              localStorage.setItem('refresh_token', refresh_token)
            }
            if (user) {
              localStorage.setItem('user', JSON.stringify(user))
            }

            // Retry original request
            originalRequest.headers.Authorization = `Bearer ${access_token}`
            return apiClient(originalRequest)
          }
        } catch (refreshError) {
          // Refresh failed, clear tokens and redirect to login
          localStorage.removeItem('access_token')
          localStorage.removeItem('refresh_token')
          localStorage.removeItem('user')
          window.location.href = '/login'
          return Promise.reject(refreshError)
        }
      }
    }

    return Promise.reject(error)
  }
)

// Auth API
export const authApi = {
  login: async (code: string, type: 'qr' | 'oauth' = 'qr'): Promise<ApiResponse<{
    access_token: string
    refresh_token: string
    user: { user_id: string; name: string; avatar?: string }
  }>> => {
    return apiClient.post('/api/auth/login', { code, type }) as Promise<ApiResponse<{
      access_token: string
      refresh_token: string
      user: { user_id: string; name: string; avatar?: string }
    }>>
  },

  logout: async (): Promise<ApiResponse<null>> => {
    return apiClient.post('/api/auth/logout') as Promise<ApiResponse<null>>
  },

  me: async (): Promise<ApiResponse<{ user_id: string; employee_id?: number; name: string; roles?: string[] }>> => {
    return apiClient.get('/api/auth/me') as Promise<ApiResponse<{ user_id: string; employee_id?: number; name: string; roles?: string[] }>>
  },

  refresh: async (refreshToken: string): Promise<ApiResponse<{
    access_token: string
    refresh_token?: string
    user?: { user_id: string; name: string; avatar?: string }
  }>> => {
    return apiClient.post('/api/auth/refresh', { refresh_token: refreshToken }) as Promise<ApiResponse<{
      access_token: string
      refresh_token?: string
      user?: { user_id: string; name: string; avatar?: string }
    }>>
  },

  getWeComQRUrl: async (): Promise<ApiResponse<{ url: string }>> => {
    const redirectUri = encodeURIComponent(`${window.location.origin}/wecom-callback`)
    return apiClient.get(`/api/auth/wecom/qr-url?redirect_uri=${redirectUri}`) as Promise<ApiResponse<{ url: string }>>
  },
  getWeComOAuthUrl: async (redirectUri: string): Promise<ApiResponse<{ url: string }>> => {
    return apiClient.get(`/api/auth/wecom/oauth-url?redirect_uri=${encodeURIComponent(redirectUri)}&state=bind`) as Promise<ApiResponse<{ url: string }>>
  },
}