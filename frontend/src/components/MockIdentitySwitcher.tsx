import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useQuery } from '@tanstack/react-query'
import { Box, Menu, MenuItem, Tooltip, Typography } from '@mui/material'
import { SwitchAccount as SwitchAccountIcon, Check as CheckIcon } from '@mui/icons-material'
import { authApi } from '@/api/client'
import { useAuthStore } from '@/store/authStore'

const MOCK_TOKEN = 'mock-dev-token'

// The role a mock token acts as: the bare token is the administrator.
function roleOfToken(token: string): string {
  return token.startsWith(`${MOCK_TOKEN}:`) ? token.slice(MOCK_TOKEN.length + 1) || 'admin' : 'admin'
}

// Development only: while signed in with the mock login, switch between roles to see the
// system as each of them does. The server turns "mock-dev-token:<role>" into a real user holding
// just that role, so what shows here is the role's real permissions and menus. Renders nothing
// for a real sign-in or when the server has no mock login.
export function MockIdentitySwitcher({ rail }: { rail: boolean }) {
  const { t } = useTranslation()
  const token = useAuthStore((s) => s.token)
  const isMock = !!token?.startsWith(MOCK_TOKEN)
  const { data } = useQuery({
    queryKey: ['auth', 'mock-roles'],
    queryFn: authApi.mockRoles,
    enabled: isMock,
    retry: false,
    staleTime: Infinity,
  })
  const [anchor, setAnchor] = useState<HTMLElement | null>(null)

  const roles = data?.success ? data.data : []
  if (!isMock || roles.length === 0) return null

  const currentCode = roleOfToken(token!)
  const current = roles.find((r) => r.code === currentCode)

  const choose = async (code: string, name: string) => {
    setAnchor(null)
    if (code === currentCode) return
    const { login, setMenus, setPermissions, loadUserMenus } = useAuthStore.getState()
    login(code === 'admin' ? MOCK_TOKEN : `${MOCK_TOKEN}:${code}`, 'mock-refresh-token', {
      user_id: code === 'admin' ? 'dev_user' : `mock_${code}`,
      name: code === 'admin' ? 'Developer' : `Mock · ${name}`,
      roles: [code],
    })
    // Menus and permissions belong to the previous role: drop them and load the new ones before
    // the reload, so the page opens with the right menu instead of flashing the old one.
    setMenus([])
    setPermissions([])
    await loadUserMenus()
    // Ensure menu:dashboard is always present on fallback so '/' never locks the user out
    if (useAuthStore.getState().menus.length === 0 && code !== 'admin') {
      setMenus(['menu:dashboard'])
    }
    window.location.assign('/')
  }

  return (
    <>
      <Tooltip title={`${t('nav.mockIdentityHint')}`} placement="right" arrow>
        <Box
          component="button"
          type="button"
          aria-label={t('nav.mockIdentity')}
          onClick={(e: React.MouseEvent<HTMLElement>) => setAnchor(e.currentTarget)}
          sx={{
            display: 'flex', alignItems: 'center', gap: 1, width: '100%', border: 0, cursor: 'pointer',
            bgcolor: 'rgba(245,158,11,0.12)', color: '#fbbf24', borderRadius: '6px', px: 1.25, py: 0.75, textAlign: 'left',
            '&:hover': { bgcolor: 'rgba(245,158,11,0.2)' },
          }}
        >
          <SwitchAccountIcon sx={{ fontSize: '1.0625rem', flexShrink: 0 }} />
          {!rail && (
            <Typography noWrap sx={{ fontSize: '0.75rem', color: 'inherit' }}>
              {t('nav.mockIdentity')}: {current?.name ?? currentCode}
            </Typography>
          )}
        </Box>
      </Tooltip>
      <Menu anchorEl={anchor} open={!!anchor} onClose={() => setAnchor(null)} anchorOrigin={{ vertical: 'top', horizontal: 'right' }} transformOrigin={{ vertical: 'bottom', horizontal: 'left' }}>
        {roles.map((r) => (
          <MenuItem key={r.code} selected={r.code === currentCode} onClick={() => choose(r.code, r.name)}>
            <Box sx={{ width: 24, display: 'flex' }}>{r.code === currentCode && <CheckIcon fontSize="small" />}</Box>
            {r.name}
          </MenuItem>
        ))}
      </Menu>
    </>
  )
}
