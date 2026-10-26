import axios from 'axios'
import type { ApiResponse } from './types'

export const apiBaseURL = import.meta.env.VITE_API_BASE_URL ?? ''

// The refresh in flight, shared by everyone who meets an expired token while it runs.
let refreshing: Promise<string | null> | null = null

/**
 * Exchanges the stored refresh token for a new access token and persists it.
 * Returns the new access token, or null when there is no refresh token or the
 * server rejected the refresh. On a failed refresh request the session is
 * cleared, the user is redirected to /login and the error is rethrown.
 * Shared by the axios interceptor and the fetch-based SSE helpers.
 *
 * A page that fires several requests as the token expires gets several 401s at once: they all wait for
 * one refresh instead of each asking the server for its own.
 */
export function refreshAccessToken(): Promise<string | null> {
  refreshing ??= requestNewAccessToken().finally(() => {
    refreshing = null
  })
  return refreshing
}

async function requestNewAccessToken(): Promise<string | null> {
  const currentAccessToken = localStorage.getItem('access_token')
  const refreshToken = localStorage.getItem('refresh_token')
  // Mock tokens do not expire and cannot be refreshed via /api/auth/refresh
  if (currentAccessToken?.startsWith('mock-dev-token') || refreshToken === 'mock-refresh-token') {
    return null
  }
  if (!refreshToken) return null

  try {
    const response = await axios.post<ApiResponse<{
      access_token: string
      refresh_token?: string
      user?: { user_id: string; name: string; avatar?: string }
    }>>(`${apiBaseURL}/api/auth/refresh`, {
      refresh_token: refreshToken,
    })

    if (!response.data.success) return null

    const { access_token, refresh_token, user } = response.data.data
    localStorage.setItem('access_token', access_token)
    if (refresh_token) {
      localStorage.setItem('refresh_token', refresh_token)
    }
    if (user) {
      localStorage.setItem('user', JSON.stringify(user))
    }
    return access_token
  } catch (refreshError) {
    // Refresh failed, clear tokens and redirect to login
    localStorage.removeItem('access_token')
    localStorage.removeItem('refresh_token')
    localStorage.removeItem('user')
    window.location.href = '/login'
    throw refreshError
  }
}

export const apiClient = axios.create({
  baseURL: apiBaseURL,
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

      // The request left with a token that another request has replaced since: send it again with the current
      // one, there is nothing to refresh.
      const current = localStorage.getItem('access_token')
      if (current && originalRequest.headers?.Authorization !== `Bearer ${current}`) {
        originalRequest.headers.Authorization = `Bearer ${current}`
        return apiClient(originalRequest)
      }

      const accessToken = await refreshAccessToken()
      if (accessToken) {
        // Retry original request
        originalRequest.headers.Authorization = `Bearer ${accessToken}`
        return apiClient(originalRequest)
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

  // Which sign-in methods the server allows (public; used before anyone is signed in).
  loginOptions: async (): Promise<ApiResponse<{ mock_login: boolean }>> => {
    return apiClient.get('/api/auth/login-options') as Promise<ApiResponse<{ mock_login: boolean }>>
  },

  // Roles the development mock login can act as (public; the server answers 404 unless mock login is on).
  mockRoles: async (): Promise<ApiResponse<{ code: string; name: string }[]>> => {
    return apiClient.get('/api/auth/mock-roles') as Promise<ApiResponse<{ code: string; name: string }[]>>
  },

  getWeComQRUrl: async (redirectUri: string): Promise<ApiResponse<{ url: string }>> => {
    return apiClient.get(`/api/auth/wecom/qr-url?redirect_uri=${encodeURIComponent(redirectUri)}`) as Promise<ApiResponse<{ url: string }>>
  },
  getWeComOAuthUrl: async (redirectUri: string, state: string): Promise<ApiResponse<{ url: string }>> => {
    return apiClient.get(`/api/auth/wecom/oauth-url?redirect_uri=${encodeURIComponent(redirectUri)}&state=${encodeURIComponent(state)}`) as Promise<ApiResponse<{ url: string }>>
  },
}