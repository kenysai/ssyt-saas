import { useState, useEffect } from 'react'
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
  Menu,
  MenuItem,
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
  Logout as LogoutIcon,
  Assessment as AssessmentIcon,
  ChevronLeft as ChevronLeftIcon,
  ChevronRight as ChevronRightIcon,
  AdminPanelSettings as AdminIcon,
  NavigateNext as NavigateNextIcon,
  Inventory as InventoryIcon,
} from '@mui/icons-material'
import { useAuthStore } from '@/store/authStore'
import { usePageActionsStore } from '@/store/pageActionsStore'

const SIDEBAR_BG = '#0F172A'
const SIDEBAR_WIDTH = 220
const SIDEBAR_COLLAPSED_WIDTH = 56

type ChildItem = { key: string; label: string }
type MenuItem = {
  key: string
  icon: React.ReactNode
  label: string
  menuCode: string
  children?: ChildItem[]
}

const allMenuItems: MenuItem[] = [
  { key: '/', icon: <DashboardIcon />, label: '仪表盘', menuCode: 'menu:dashboard' },
  { key: '/departments', icon: <BusinessIcon />, label: '部门管理', menuCode: 'menu:departments' },
  { key: '/employees', icon: <PeopleIcon />, label: '员工管理', menuCode: 'menu:employees' },
  { key: '/projects', icon: <FolderIcon />, label: '项目管理', menuCode: 'menu:projects' },
  { key: '/allocation', icon: <AccountTreeIcon />, label: '人员分配', menuCode: 'menu:allocation' },
  {
    key: '/hr',
    icon: <WorkIcon />,
    label: '招聘管理',
    menuCode: 'menu:hr',
    children: [
      { key: '/hr/jobs', label: '职位管理' },
      { key: '/hr/candidates', label: '候选人管理' },
    ],
  },
  {
    key: '/assets',
    icon: <InventoryIcon />,
    label: '资产管理',
    menuCode: 'menu:assets',
    children: [
      { key: '/assets/list', label: '设备列表' },
      { key: '/assets/report', label: '资产报表' },
    ],
  },
  {
    key: '/reports',
    icon: <AssessmentIcon />,
    label: '数据报表',
    menuCode: 'menu:reports',
    children: [
      { key: '/reports/employee-allocation', label: '员工分配' },
      { key: '/reports/project-summary', label: '项目汇总' },
      { key: '/reports/department-summary', label: '部门汇总' },
      { key: '/reports/recruitment-funnel', label: '招聘漏斗' },
      { key: '/reports/monthly-trend', label: '月度趋势' },
    ],
  },
  { key: '/users', icon: <AdminIcon />, label: '用户权限', menuCode: 'menu:users' },
  { key: '/settings', icon: <SettingsIcon />, label: '系统设置', menuCode: 'menu:settings' },
]

function getBreadcrumbs(pathname: string) {
  for (const item of allMenuItems) {
    for (const child of item.children ?? []) {
      if (pathname.startsWith(child.key)) {
        return [
          { label: '首页', href: '/' },
          { label: item.label, href: item.key },
          { label: child.label },
        ]
      }
    }
    if (item.key !== '/' && pathname.startsWith(item.key)) {
      return [{ label: '首页', href: '/' }, { label: item.label }]
    }
    if (item.key === pathname) {
      return [{ label: '首页', href: '/' }, { label: item.label }]
    }
  }
  return [{ label: '首页' }]
}

function PageActionsSlot() {
  const actions = usePageActionsStore((s) => s.actions)
  if (!actions) return null
  return (
    <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, ml: 1, flexShrink: 0 }}>
      {actions}
    </Box>
  )
}

export function AppLayout() {
  const navigate = useNavigate()
  const location = useLocation()
  const theme = useTheme()
  const isMobile = useMediaQuery(theme.breakpoints.down('md'))
  const { logout, user, menus, loadUserMenus, hasMenu } = useAuthStore()

  useEffect(() => {
    if (user && menus.length === 0) {
      loadUserMenus()
    }
  }, [user])

  const menuItems = allMenuItems.filter((item) => hasMenu(item.menuCode))

  const [mobileOpen, setMobileOpen] = useState(false)
  const [collapsed, setCollapsed] = useState(false)
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null)

  const currentDrawerWidth = collapsed ? SIDEBAR_COLLAPSED_WIDTH : SIDEBAR_WIDTH
  const breadcrumbs = getBreadcrumbs(location.pathname)

  const handleLogout = () => {
    logout()
    navigate('/login')
    setAnchorEl(null)
  }

  const itemSelectedSx = {
    bgcolor: 'rgba(37,99,235,0.25)',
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
    '&:hover': { bgcolor: 'rgba(37,99,235,0.3)' },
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
          minHeight: 48,
          flexShrink: 0,
        }}
      >
        {!collapsed && (
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            <Box
              sx={{
                width: 22,
                height: 22,
                borderRadius: '6px',
                bgcolor: 'primary.main',
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
              }}
            >
              <Typography sx={{ color: '#fff', fontSize: '0.625rem', fontWeight: 700, lineHeight: 1 }}>D</Typography>
            </Box>
            <Typography sx={{ color: '#fff', fontWeight: 600, fontSize: '0.875rem', letterSpacing: '-0.01em' }}>
              DGT SaaS
            </Typography>
          </Box>
        )}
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
          const isParentActive =
            item.key !== '/'
              ? location.pathname.startsWith(item.key)
              : location.pathname === '/'
          const isExactSelected = location.pathname === item.key

          return (
            <Box key={item.key}>
              <Tooltip title={collapsed ? item.label : ''} placement="right" arrow>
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
                    ...(isParentActive && item.children ? { bgcolor: 'rgba(37,99,235,0.15)', '&:hover': { bgcolor: 'rgba(37,99,235,0.2)' } } : {}),
                  }}
                >
                  <ListItemIcon
                    sx={{
                      color: 'inherit',
                      minWidth: collapsed ? 0 : 30,
                      mr: collapsed ? 0 : 1.25,
                      '& .MuiSvgIcon-root': { fontSize: '1.0625rem' },
                    }}
                  >
                    {item.icon}
                  </ListItemIcon>
                  {!collapsed && (
                    <ListItemText
                      primary={item.label}
                      sx={{ '& .MuiListItemText-primary': { fontSize: '0.8125rem', fontWeight: isParentActive ? 500 : 400 } }}
                    />
                  )}
                </ListItemButton>
              </Tooltip>

              {/* Sub-menu items */}
              {item.children && !collapsed && (
                <Collapse in={isParentActive} timeout="auto" unmountOnExit>
                  <List disablePadding sx={{ pl: 1.5 }}>
                    {item.children.map((child) => {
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
                              bgcolor: 'rgba(37,99,235,0.3)',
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
                              '&:hover': { bgcolor: 'rgba(37,99,235,0.35)' },
                            },
                            '&:hover': { bgcolor: 'rgba(255,255,255,0.06)', color: 'rgba(255,255,255,0.85)' },
                          }}
                        >
                          <ListItemText
                            primary={child.label}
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
      <Box sx={{ px: 0.75, py: 1 }}>
        <Tooltip title={collapsed ? (user?.name || 'User') : ''} placement="right" arrow>
          <Box
            sx={{
              display: 'flex',
              alignItems: 'center',
              gap: 1,
              cursor: 'pointer',
              borderRadius: '6px',
              px: collapsed ? 1 : 1.25,
              py: 0.875,
              '&:hover': { bgcolor: 'rgba(255,255,255,0.06)' },
            }}
            onClick={(e) => setAnchorEl(e.currentTarget)}
          >
            <Avatar
              src={user?.avatar}
              alt={user?.name || 'User'}
              sx={{ width: 24, height: 24, bgcolor: 'primary.main', fontSize: '0.625rem', flexShrink: 0 }}
            >
              {user?.name?.[0] || 'U'}
            </Avatar>
            {!collapsed && (
              <Box sx={{ flex: 1, minWidth: 0 }}>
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
            )}
          </Box>
        </Tooltip>
      </Box>

      <Menu
        anchorEl={anchorEl}
        open={Boolean(anchorEl)}
        onClose={() => setAnchorEl(null)}
        anchorOrigin={{ vertical: 'top', horizontal: 'center' }}
        transformOrigin={{ vertical: 'bottom', horizontal: 'center' }}
        slotProps={{ paper: { sx: { minWidth: 150 } } }}
      >
        <MenuItem onClick={handleLogout}>
          <ListItemIcon><LogoutIcon fontSize="small" /></ListItemIcon>
          <ListItemText>退出登录</ListItemText>
        </MenuItem>
      </Menu>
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
          bgcolor: '#fff',
          borderBottom: '1px solid',
          borderColor: 'divider',
          transition: theme.transitions.create(['width', 'margin'], {
            easing: theme.transitions.easing.sharp,
            duration: theme.transitions.duration.leavingScreen,
          }),
        }}
      >
        <Toolbar variant="dense" sx={{ minHeight: 48, px: { xs: 2, md: 2.5 } }}>
          <IconButton
            edge="start"
            onClick={() => setMobileOpen(!mobileOpen)}
            sx={{ mr: 1.5, display: { md: 'none' }, color: 'text.primary' }}
            size="small"
          >
            <MenuIcon fontSize="small" />
          </IconButton>

          <Breadcrumbs
            separator={<NavigateNextIcon sx={{ fontSize: '0.875rem', color: 'text.disabled' }} />}
            sx={{ flex: 1, minWidth: 0 }}
          >
            {breadcrumbs.map((crumb, i) =>
              crumb.href ? (
                <Link
                  key={i}
                  underline="hover"
                  color="text.secondary"
                  onClick={() => navigate(crumb.href!)}
                  sx={{ cursor: 'pointer', fontSize: '0.8125rem', whiteSpace: 'nowrap' }}
                >
                  {crumb.label}
                </Link>
              ) : (
                <Typography key={i} sx={{ fontSize: '0.8125rem', fontWeight: 500, color: 'text.primary', whiteSpace: 'nowrap' }}>
                  {crumb.label}
                </Typography>
              )
            )}
          </Breadcrumbs>

          <PageActionsSlot />
        </Toolbar>
      </AppBar>

      <Box component="nav" sx={{ width: { md: currentDrawerWidth }, flexShrink: { md: 0 } }}>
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
          mt: '48px',
          bgcolor: 'background.default',
          minHeight: 'calc(100vh - 48px)',
          transition: theme.transitions.create(['width', 'margin'], {
            easing: theme.transitions.easing.sharp,
            duration: theme.transitions.duration.leavingScreen,
          }),
        }}
      >
        <Outlet />
      </Box>
    </Box>
  )
}
