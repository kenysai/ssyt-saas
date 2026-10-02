import { useState, useEffect, Suspense } from 'react'
import { Outlet, useNavigate, useLocation } from 'react-router-dom'
import {
  Box,
  Collapse,
  Drawer,
  AppBar,
  Toolbar,
  Typography,
  IconButton,
  Avatar,
  List,
  ListItemButton,
  ListItemIcon,
  ListItemText,
  Divider,
  useMediaQuery,
  useTheme,
  Tooltip,
  Breadcrumbs,
  Link,
} from '@mui/material'
import {
  Dashboard as DashboardIcon,
  People as PeopleIcon,
  Business as BusinessIcon,
  Folder as FolderIcon,
  AccountTree as AccountTreeIcon,
  Work as WorkIcon,
  Settings as SettingsIcon,
  Menu as MenuIcon,
  Assessment as AssessmentIcon,
  ChevronLeft as ChevronLeftIcon,
  ChevronRight as ChevronRightIcon,
  NavigateNext as NavigateNextIcon,
  Inventory as InventoryIcon,
} from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/store/authStore'
import { useShallow } from 'zustand/react/shallow'
import { PageFallback } from './PageFallback'

const SIDEBAR_BG = '#0F172A'
const SIDEBAR_WIDTH = 220
const SIDEBAR_COLLAPSED_WIDTH = 56

type ChildItem = { key: string; labelKey: string }
type MenuItemDef = {
  key: string
  icon: React.ReactNode
  labelKey: string
  menuCode: string
  children?: ChildItem[]
}

const menuDefs: MenuItemDef[] = [
  { key: '/', icon: <DashboardIcon />, labelKey: 'nav.dashboard', menuCode: 'menu:dashboard' },
  { key: '/departments', icon: <BusinessIcon />, labelKey: 'nav.departments', menuCode: 'menu:departments' },
  { key: '/employees', icon: <PeopleIcon />, labelKey: 'nav.employees', menuCode: 'menu:employees' },
  { key: '/projects', icon: <FolderIcon />, labelKey: 'nav.projects', menuCode: 'menu:projects' },
  { key: '/allocation', icon: <AccountTreeIcon />, labelKey: 'nav.allocation', menuCode: 'menu:allocation' },
  {
    key: '/hr',
    icon: <WorkIcon />,
    labelKey: 'nav.hr',
    menuCode: 'menu:hr',
    children: [
      { key: '/hr/jobs', labelKey: 'nav.hrJobs' },
      { key: '/hr/candidates', labelKey: 'nav.hrCandidates' },
    ],
  },
  {
    key: '/assets',
    icon: <InventoryIcon />,
    labelKey: 'nav.assets',
    menuCode: 'menu:assets',
    children: [
      { key: '/assets/list', labelKey: 'nav.assetsList' },
      { key: '/assets/report', labelKey: 'nav.assetsReport' },
    ],
  },
  {
    key: '/reports',
    icon: <AssessmentIcon />,
    labelKey: 'nav.reports',
    menuCode: 'menu:reports',
    children: [
      { key: '/reports/employee-allocation', labelKey: 'nav.reportsEmployeeAllocation' },
      { key: '/reports/project-summary', labelKey: 'nav.reportsProjectSummary' },
      { key: '/reports/department-summary', labelKey: 'nav.reportsDepartmentSummary' },
      { key: '/reports/recruitment-funnel', labelKey: 'nav.reportsRecruitmentFunnel' },
      { key: '/reports/monthly-trend', labelKey: 'nav.reportsMonthlyTrend' },
    ],
  },
  { key: '/system-settings', icon: <SettingsIcon />, labelKey: 'nav.systemSettings', menuCode: 'menu:system-settings' },
]

export function AppLayout() {
  const navigate = useNavigate()
  const location = useLocation()
  const theme = useTheme()
  const isMobile = useMediaQuery(theme.breakpoints.down('md'))
  const { logout, user, menus, loadUserMenus, hasMenu } = useAuthStore(
    useShallow((s) => ({ logout: s.logout, user: s.user, menus: s.menus, loadUserMenus: s.loadUserMenus, hasMenu: s.hasMenu })),
  )
  const { t } = useTranslation()

  useEffect(() => {
    if (user && menus.length === 0) {
      loadUserMenus()
    }
  }, [user, menus.length, loadUserMenus])

  const menuItems = menuDefs.filter((item) => hasMenu(item.menuCode))

  const [mobileOpen, setMobileOpen] = useState(false)
  const [collapsed, setCollapsed] = useState(false)

  const currentDrawerWidth = collapsed ? SIDEBAR_COLLAPSED_WIDTH : SIDEBAR_WIDTH

  const getBreadcrumbs = (pathname: string) => {
    for (const item of menuDefs) {
      for (const child of item.children ?? []) {
        if (pathname.startsWith(child.key)) {
          return [
            { label: t('nav.home'), href: '/' },
            { label: t(item.labelKey), href: item.key },
            { label: t(child.labelKey) },
          ]
        }
      }
      if (item.key !== '/' && pathname.startsWith(item.key)) {
        return [{ label: t('nav.home'), href: '/' }, { label: t(item.labelKey) }]
      }
      if (item.key === pathname) {
        return [{ label: t('nav.home'), href: '/' }, { label: t(item.labelKey) }]
      }
    }
    // Personal settings is reachable from the sidebar user-area icon (not in the nav menu)
    if (pathname.startsWith('/settings')) {
      return [{ label: t('nav.home'), href: '/' }, { label: t('nav.settings') }]
    }
    return [{ label: t('nav.home') }]
  }

  const breadcrumbs = getBreadcrumbs(location.pathname)

  const handleLogout = () => {
    logout()
    navigate('/login')
  }

  const itemSelectedSx = {
    bgcolor: 'rgba(79,70,229,0.25)',
    '&::before': {
      content: '""',
      position: 'absolute',
      left: 0,
      top: '20%',
      bottom: '20%',
      width: '3px',
      borderRadius: '0 2px 2px 0',
      bgcolor: 'primary.main',
    },
    '&:hover': { bgcolor: 'rgba(79,70,229,0.3)' },
  }

  const drawerContent = (
    <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column' }}>
      {/* Logo area */}
      <Box
        sx={{
          px: collapsed ? 1 : 2,
          display: 'flex',
          alignItems: 'center',
          justifyContent: collapsed ? 'center' : 'space-between',
          minHeight: 40,
          flexShrink: 0,
        }}
      >
        <Box
          sx={{
            display: 'flex',
            alignItems: 'center',
            gap: 1,
            opacity: collapsed ? 0 : 1,
            maxWidth: collapsed ? 0 : 160,
            overflow: 'hidden',
            transition: theme.transitions.create(['opacity', 'max-width'], {
              easing: theme.transitions.easing.sharp,
              duration: theme.transitions.duration.leavingScreen,
            }),
          }}
        >
          <Box
            sx={{
              width: 22,
              height: 22,
              flexShrink: 0,
              borderRadius: '6px',
              bgcolor: 'primary.main',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
            }}
          >
            <Typography sx={{ color: '#fff', fontSize: '0.625rem', fontWeight: 700, lineHeight: 1 }}>D</Typography>
          </Box>
          <Typography sx={{ color: '#fff', fontWeight: 600, fontSize: '0.875rem', letterSpacing: '-0.01em', whiteSpace: 'nowrap' }}>
            DGT SaaS
          </Typography>
        </Box>
        {!isMobile && (
          <IconButton
            onClick={() => setCollapsed(!collapsed)}
            size="small"
            sx={{
              color: 'rgba(255,255,255,0.4)',
              p: 0.5,
              '&:hover': { color: 'rgba(255,255,255,0.9)', bgcolor: 'rgba(255,255,255,0.08)' },
            }}
          >
            {collapsed ? <ChevronRightIcon sx={{ fontSize: '1rem' }} /> : <ChevronLeftIcon sx={{ fontSize: '1rem' }} />}
          </IconButton>
        )}
      </Box>

      <Divider sx={{ borderColor: 'rgba(255,255,255,0.08)' }} />

      {/* Menu */}
      <List sx={{ flex: 1, pt: 1, px: 0.75, overflowY: 'auto', overflowX: 'hidden' }}>
        {menuItems.map((item) => {
          const label = t(item.labelKey)
          const isParentActive =
            item.key !== '/'
              ? location.pathname.startsWith(item.key)
              : location.pathname === '/'
          const isExactSelected = location.pathname === item.key

          return (
            <Box key={item.key}>
              <Tooltip title={collapsed ? label : ''} placement="right" arrow>
                <ListItemButton
                  selected={isExactSelected || (isParentActive && !item.children)}
                  onClick={() => {
                    navigate(item.key)
                    if (isMobile) setMobileOpen(false)
                  }}
                  sx={{
                    borderRadius: '6px',
                    mb: 0.25,
                    color: isParentActive ? '#fff' : 'rgba(255,255,255,0.55)',
                    py: 0.875,
                    px: collapsed ? 1 : 1.25,
                    justifyContent: collapsed ? 'center' : 'flex-start',
                    position: 'relative',
                    '&.Mui-selected': itemSelectedSx,
                    '&:hover': { bgcolor: 'rgba(255,255,255,0.06)', color: 'rgba(255,255,255,0.85)' },
                    ...(isParentActive && item.children ? { bgcolor: 'rgba(79,70,229,0.15)', '&:hover': { bgcolor: 'rgba(79,70,229,0.2)' } } : {}),
                  }}
                >
                  <ListItemIcon
                    sx={{
                      color: 'inherit',
                      minWidth: collapsed ? 0 : 30,
                      mr: collapsed ? 0 : 1.25,
                      transition: theme.transitions.create(['min-width', 'margin-right'], {
                        easing: theme.transitions.easing.sharp,
                        duration: theme.transitions.duration.leavingScreen,
                      }),
                      '& .MuiSvgIcon-root': { fontSize: '1.0625rem' },
                    }}
                  >
                    {item.icon}
                  </ListItemIcon>
                  <ListItemText
                    primary={label}
                    sx={{
                      opacity: collapsed ? 0 : 1,
                      maxWidth: collapsed ? 0 : 160,
                      overflow: 'hidden',
                      transition: theme.transitions.create(['opacity', 'max-width'], {
                        easing: theme.transitions.easing.sharp,
                        duration: theme.transitions.duration.leavingScreen,
                      }),
                      '& .MuiListItemText-primary': { fontSize: '0.8125rem', fontWeight: isParentActive ? 500 : 400, whiteSpace: 'nowrap' },
                    }}
                  />
                </ListItemButton>
              </Tooltip>

              {/* Sub-menu items */}
              {item.children && !collapsed && (
                <Collapse in={isParentActive} timeout="auto" unmountOnExit>
                  <List disablePadding sx={{ pl: 1.5 }}>
                    {item.children.map((child) => {
                      const childLabel = t(child.labelKey)
                      const isChildSelected = location.pathname.startsWith(child.key)
                      return (
                        <ListItemButton
                          key={child.key}
                          selected={isChildSelected}
                          onClick={() => {
                            navigate(child.key)
                            if (isMobile) setMobileOpen(false)
                          }}
                          sx={{
                            borderRadius: '6px',
                            mb: 0.25,
                            py: 0.625,
                            px: 1.25,
                            color: isChildSelected ? '#fff' : 'rgba(255,255,255,0.5)',
                            position: 'relative',
                            '&.Mui-selected': {
                              bgcolor: 'rgba(79,70,229,0.3)',
                              '&::before': {
                                content: '""',
                                position: 'absolute',
                                left: 0,
                                top: '20%',
                                bottom: '20%',
                                width: '2px',
                                borderRadius: '0 2px 2px 0',
                                bgcolor: 'primary.main',
                              },
                              '&:hover': { bgcolor: 'rgba(79,70,229,0.35)' },
                            },
                            '&:hover': { bgcolor: 'rgba(255,255,255,0.06)', color: 'rgba(255,255,255,0.85)' },
                          }}
                        >
                          <ListItemText
                            primary={childLabel}
                            sx={{ '& .MuiListItemText-primary': { fontSize: '0.75rem', fontWeight: isChildSelected ? 500 : 400 } }}
                          />
                        </ListItemButton>
                      )
                    })}
                  </List>
                </Collapse>
              )}
            </Box>
          )
        })}
      </List>

      <Divider sx={{ borderColor: 'rgba(255,255,255,0.08)' }} />

      {/* User area */}
      <Box sx={{ px: 0.75, py: 1, display: 'flex', alignItems: 'center', gap: 0.5 }}>
        <Tooltip title={collapsed ? (user?.name || 'User') : t('nav.logout')} placement="top" arrow>
          <Box
            sx={{
              display: 'flex',
              alignItems: 'center',
              gap: 1,
              flex: 1,
              minWidth: 0,
              cursor: 'pointer',
              borderRadius: '6px',
              px: collapsed ? 1 : 1.25,
              py: 0.875,
              '&:hover': { bgcolor: 'rgba(255,255,255,0.06)' },
            }}
            onClick={handleLogout}
          >
            <Avatar
              src={user?.avatar}
              alt={user?.name || 'User'}
              sx={{ width: 24, height: 24, bgcolor: 'primary.main', fontSize: '0.625rem', flexShrink: 0 }}
            >
              {user?.name?.[0] || 'U'}
            </Avatar>
            <Box
              sx={{
                flex: 1,
                minWidth: 0,
                opacity: collapsed ? 0 : 1,
                maxWidth: collapsed ? 0 : 140,
                overflow: 'hidden',
                transition: theme.transitions.create(['opacity', 'max-width'], {
                  easing: theme.transitions.easing.sharp,
                  duration: theme.transitions.duration.leavingScreen,
                }),
              }}
            >
              <Typography
                sx={{
                  color: '#fff',
                  fontWeight: 500,
                  fontSize: '0.75rem',
                  overflow: 'hidden',
                  textOverflow: 'ellipsis',
                  whiteSpace: 'nowrap',
                  lineHeight: 1.3,
                }}
              >
                {user?.name || 'User'}
              </Typography>
              <Typography
                sx={{
                  color: 'rgba(255,255,255,0.4)',
                  fontSize: '0.6875rem',
                  overflow: 'hidden',
                  textOverflow: 'ellipsis',
                  whiteSpace: 'nowrap',
                  lineHeight: 1.2,
                }}
              >
                {user?.roles?.join(', ') || 'User'}
              </Typography>
            </Box>
          </Box>
        </Tooltip>
        {!collapsed && (
          <Tooltip title={t('nav.settings')} placement="top" arrow>
            <IconButton
              size="small"
              onClick={() => { navigate('/settings'); if (isMobile) setMobileOpen(false) }}
              sx={{
                color: 'rgba(255,255,255,0.45)',
                flexShrink: 0,
                '&:hover': { color: '#fff', bgcolor: 'rgba(255,255,255,0.08)' },
              }}
            >
              <SettingsIcon sx={{ fontSize: '1.0625rem' }} />
            </IconButton>
          </Tooltip>
        )}
      </Box>
    </Box>
  )

  return (
    <Box sx={{ display: 'flex', minHeight: '100vh' }}>
      <AppBar
        position="fixed"
        elevation={0}
        sx={{
          width: { md: `calc(100% - ${currentDrawerWidth}px)` },
          ml: { md: `${currentDrawerWidth}px` },
          bgcolor: SIDEBAR_BG,
          transition: theme.transitions.create(['width', 'margin'], {
            easing: theme.transitions.easing.sharp,
            duration: theme.transitions.duration.leavingScreen,
          }),
        }}
      >
        <Toolbar variant="dense" sx={{ minHeight: 40, px: { xs: 2, md: 2.5 } }}>
          <IconButton
            edge="start"
            onClick={() => setMobileOpen(!mobileOpen)}
            sx={{
              mr: 1.5,
              display: { md: 'none' },
              color: 'rgba(255,255,255,0.4)',
              '&:hover': { color: 'rgba(255,255,255,0.9)', bgcolor: 'rgba(255,255,255,0.08)' },
            }}
            size="small"
          >
            <MenuIcon fontSize="small" />
          </IconButton>

          <Breadcrumbs
            separator={<NavigateNextIcon sx={{ fontSize: '0.875rem', color: 'rgba(255,255,255,0.3)' }} />}
            sx={{ flex: 1, minWidth: 0 }}
          >
            {breadcrumbs.map((crumb, i) =>
              crumb.href ? (
                <Link
                  key={i}
                  underline="hover"
                  onClick={() => navigate(crumb.href!)}
                  sx={{
                    cursor: 'pointer',
                    fontSize: '0.8125rem',
                    whiteSpace: 'nowrap',
                    color: 'rgba(255,255,255,0.55)',
                    '&:hover': { color: 'rgba(255,255,255,0.85)' },
                  }}
                >
                  {crumb.label}
                </Link>
              ) : (
                <Typography key={i} sx={{ fontSize: '0.8125rem', fontWeight: 500, color: '#fff', whiteSpace: 'nowrap' }}>
                  {crumb.label}
                </Typography>
              )
            )}
          </Breadcrumbs>
        </Toolbar>
      </AppBar>

      <Box
        component="nav"
        sx={{
          width: { md: currentDrawerWidth },
          flexShrink: { md: 0 },
          transition: theme.transitions.create('width', {
            easing: theme.transitions.easing.sharp,
            duration: theme.transitions.duration.leavingScreen,
          }),
        }}
      >
        <Drawer
          variant="temporary"
          open={mobileOpen}
          onClose={() => setMobileOpen(false)}
          ModalProps={{ keepMounted: true }}
          sx={{
            display: { xs: 'block', md: 'none' },
            '& .MuiDrawer-paper': { boxSizing: 'border-box', width: SIDEBAR_WIDTH, bgcolor: SIDEBAR_BG },
          }}
        >
          {drawerContent}
        </Drawer>
        <Drawer
          variant="permanent"
          sx={{
            display: { xs: 'none', md: 'block' },
            '& .MuiDrawer-paper': {
              boxSizing: 'border-box',
              width: currentDrawerWidth,
              bgcolor: SIDEBAR_BG,
              border: 'none',
              transition: theme.transitions.create('width', {
                easing: theme.transitions.easing.sharp,
                duration: theme.transitions.duration.leavingScreen,
              }),
              overflowX: 'hidden',
            },
          }}
          open
        >
          {drawerContent}
        </Drawer>
      </Box>

      <Box
        component="main"
        sx={{
          flexGrow: 1,
          p: 2,
          width: { md: `calc(100% - ${currentDrawerWidth}px)` },
          mt: '40px',
          bgcolor: SIDEBAR_BG,
          height: 'calc(100vh - 40px)',
          transition: theme.transitions.create(['width', 'margin'], {
            easing: theme.transitions.easing.sharp,
            duration: theme.transitions.duration.leavingScreen,
          }),
        }}
      >
        <Box
          sx={{
            height: '100%',
            bgcolor: 'background.paper',
            borderRadius: '16px',
            boxShadow: '0 1px 2px 0 rgba(16,24,40,0.04), 0 4px 12px -2px rgba(16,24,40,0.05)',
            overflow: 'auto',
          }}
        >
          <Suspense fallback={<PageFallback />}>
            <Outlet />
          </Suspense>
        </Box>
      </Box>
    </Box>
  )
}
