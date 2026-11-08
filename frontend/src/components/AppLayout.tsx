import { useState, useEffect, useLayoutEffect, useRef, Suspense } from 'react'
import { Outlet, useNavigate, useLocation } from 'react-router-dom'
import { Avatar, Breadcrumb, Drawer, Tooltip } from 'antd'
import {
  ApartmentOutlined,
  BankOutlined,
  BarChartOutlined,
  ContactsOutlined,
  DashboardOutlined,
  FolderOutlined,
  InboxOutlined,
  LeftOutlined,
  MenuOutlined,
  RightOutlined,
  SettingOutlined,
  SolutionOutlined,
  ToolOutlined,
  ControlOutlined,
  TeamOutlined,
} from '@ant-design/icons'
import { useTranslation } from 'react-i18next'
import { Box } from '@/ui'
import { useAuthStore } from '@/store/authStore'
import { useShallow } from 'zustand/react/shallow'
import { ErrorBoundary } from './ErrorBoundary'
import { PageFallback } from './PageFallback'
import { MockIdentitySwitcher } from './MockIdentitySwitcher'
import { SidebarFlyout } from './SidebarFlyout'
import logo from '@/assets/logo.png'
import logoIcon from '@/assets/logo-icon.png'
import { tools } from '@/modules/tools/registry'

const SIDEBAR_BG = '#0F172A'
const SIDEBAR_WIDTH = 220
const SIDEBAR_COLLAPSED_WIDTH = 56
// Inner width of an icon-rail item: the rail minus the List's 6px padding on each side.
const RAIL_ITEM_WIDTH = SIDEBAR_COLLAPSED_WIDTH - 12
// The theme's sharp easing and leave-screen duration (the sidebar slide): kept as literals, as the
// only motion the antd theme does not carry over.
const SLIDE = '225ms cubic-bezier(0.4, 0, 0.2, 1)'
// Below this width the sidebar becomes a drawer (the md breakpoint of the old grid).
const NARROW = '(max-width: 899.95px)'

// exact: the entry is highlighted only on its own path, because other entries live below it
// (an overview at /hr must not stay selected on /hr/jobs).
// permission: the entry is listed only for who holds that permission (the menu code of the parent decides the rest).
type ChildItem = { key: string; labelKey: string; exact?: boolean; permission?: string }
type MenuItemDef = {
  key: string
  icon: React.ReactNode
  labelKey: string
  menuCode: string
  children?: ChildItem[]
  // Where the entry itself leads (clicks and the breadcrumb). An entry with `to` is a heading over its children:
  // it is open while the page is one of them, and its key is only an id, not a path to match.
  to?: string
}

// The menu is grouped by what people do, not by the module that implements it. A group is
// only a heading: every item keeps its own menu code (what roles are granted) and its own
// route, so regrouping never changes who can see what or where a bookmark leads. A group is
// shown only when at least one of its items is visible to the user.
type MenuGroupDef = { key: string; labelKey?: string; items: MenuItemDef[] }

const childMatches = (child: ChildItem, pathname: string) => (child.exact ? pathname === child.key : pathname.startsWith(child.key))

const menuGroups: MenuGroupDef[] = [
  {
    key: 'overview',
    items: [{ key: '/', icon: <DashboardOutlined aria-hidden />, labelKey: 'nav.dashboard', menuCode: 'menu:dashboard' }],
  },
  {
    key: 'org',
    labelKey: 'nav.groupOrg',
    items: [
      { key: '/employees', icon: <TeamOutlined aria-hidden />, labelKey: 'nav.employees', menuCode: 'menu:employees' },
      { key: '/departments', icon: <BankOutlined aria-hidden />, labelKey: 'nav.departments', menuCode: 'menu:departments' },
    ],
  },
  {
    key: 'work',
    labelKey: 'nav.groupWork',
    items: [
      {
        key: '/projects',
        icon: <FolderOutlined aria-hidden />,
        labelKey: 'nav.projects',
        menuCode: 'menu:projects',
        children: [
          { key: '/projects', labelKey: 'nav.projectsList', exact: true },
          { key: '/projects/clients', labelKey: 'nav.projectsClients' },
        ],
      },
      {
        key: '/allocation',
        icon: <ApartmentOutlined aria-hidden />,
        labelKey: 'nav.allocation',
        menuCode: 'menu:allocation',
        children: [
          { key: '/allocation', labelKey: 'nav.allocationOverview', exact: true },
          { key: '/allocation/changes', labelKey: 'nav.allocationChanges' },
        ],
      },
    ],
  },
  {
    // Human resources. Recruitment ends when someone becomes an employee, so it is its own
    // function and not part of the organization data; other HR capabilities (onboarding,
    // probation, offboarding, ...) are expected to be added here.
    key: 'hr',
    labelKey: 'nav.groupHr',
    items: [
      {
        key: 'hr-recruit',
        icon: <SolutionOutlined aria-hidden />,
        labelKey: 'nav.hr',
        menuCode: 'menu:hr',
        to: '/hr/candidates',
        children: [
          { key: '/hr/overview', labelKey: 'nav.hrOverview', permission: 'recruit:report' },
          { key: '/hr/candidates', labelKey: 'nav.hrCandidates' },
          { key: '/hr/kanban', labelKey: 'nav.hrKanban' },
          { key: '/hr/calendar', labelKey: 'nav.hrCalendar' },
          { key: '/hr/onboarding', labelKey: 'nav.hrOnboarding' },
        ],
      },
      {
        key: 'hr-talent',
        icon: <ContactsOutlined aria-hidden />,
        labelKey: 'nav.hrTalent',
        menuCode: 'menu:hr',
        to: '/hr/pool',
        children: [
          { key: '/hr/pool', labelKey: 'nav.hrPool' },
          { key: '/hr/archive', labelKey: 'nav.hrArchive', permission: 'recruit:archive-view' },
        ],
      },
      {
        key: 'hr-config',
        icon: <ControlOutlined aria-hidden />,
        labelKey: 'nav.hrConfig',
        menuCode: 'menu:hr',
        to: '/hr/jobs',
        children: [
          { key: '/hr/jobs', labelKey: 'nav.hrJobs' },
          { key: '/hr/teams', labelKey: 'nav.hrTeams' },
          { key: '/hr/trash', labelKey: 'nav.hrTrash' },
          { key: '/hr/settings', labelKey: 'nav.hrSettings', permission: 'recruit:settings' },
        ],
      },
    ],
  },
  {
    // Administration functions. The asset module was built for the administration role and
    // has nothing to do with projects; later admin work (supplies, procurement, ...) belongs here.
    key: 'admin',
    labelKey: 'nav.groupAdmin',
    items: [
      {
        key: '/assets',
        icon: <InboxOutlined aria-hidden />,
        labelKey: 'nav.assets',
        menuCode: 'menu:assets',
        children: [
          { key: '/assets/list', labelKey: 'nav.assetsList' },
          { key: '/assets/report', labelKey: 'nav.assetsReport' },
        ],
      },
    ],
  },
  {
    key: 'insight',
    labelKey: 'nav.groupInsight',
    items: [
      {
        key: '/reports',
        icon: <BarChartOutlined aria-hidden />,
        labelKey: 'nav.reports',
        menuCode: 'menu:reports',
        children: [
          { key: '/reports/employee-allocation', labelKey: 'nav.reportsEmployeeAllocation' },
          { key: '/reports/bench-overload', labelKey: 'nav.reportsBenchOverload' },
          { key: '/reports/client-manmonth', labelKey: 'nav.reportsClientManmonth' },
          { key: '/reports/project-summary', labelKey: 'nav.reportsProjectSummary' },
          { key: '/reports/project-churn', labelKey: 'nav.reportsProjectChurn' },
          { key: '/reports/certification-coverage', labelKey: 'nav.reportsCertificationCoverage' },
          { key: '/reports/department-summary', labelKey: 'nav.reportsDepartmentSummary' },
          { key: '/reports/headcount-structure', labelKey: 'nav.reportsHeadcountStructure' },
          { key: '/reports/monthly-trend', labelKey: 'nav.reportsMonthlyTrend' },
          { key: '/reports/settlement', labelKey: 'nav.reportsSettlement', permission: 'settlement:view' },
        ],
      },
    ],
  },
  {
    key: 'tools',
    labelKey: 'nav.groupTools',
    items: [{ key: '/tools', icon: <ToolOutlined aria-hidden />, labelKey: 'nav.tools', menuCode: 'menu:tools' }],
  },
  {
    key: 'system',
    labelKey: 'nav.groupSystem',
    items: [{ key: '/system-settings', icon: <SettingOutlined aria-hidden />, labelKey: 'nav.systemSettings', menuCode: 'menu:system-settings' }],
  },
]

// Flat list, for breadcrumbs and lookups that do not care about grouping.
const menuDefs: MenuItemDef[] = menuGroups.flatMap((g) => g.items)

// The sidebar is a drawer on a phone and a fixed column above it.
function useIsNarrow() {
  const [narrow, setNarrow] = useState(() => window.matchMedia(NARROW).matches)
  useEffect(() => {
    const query = window.matchMedia(NARROW)
    const onChange = () => setNarrow(query.matches)
    query.addEventListener('change', onChange)
    return () => query.removeEventListener('change', onChange)
  }, [])
  return narrow
}

export function AppLayout() {
  const navigate = useNavigate()
  const location = useLocation()
  const isMobile = useIsNarrow()
  const { logout, user, menus, permissions, loadUserMenus, hasMenu } = useAuthStore(
    useShallow((s) => ({ logout: s.logout, user: s.user, menus: s.menus, permissions: s.permissions, loadUserMenus: s.loadUserMenus, hasMenu: s.hasMenu })),
  )
  // hasPermission itself is a stable function: read the list so the menu follows the user's permissions.
  const canSee = (child: ChildItem) => !child.permission || !!user?.roles?.includes('admin') || permissions.includes(child.permission)
  const { t } = useTranslation()

  useEffect(() => {
    if (user && menus.length === 0) {
      loadUserMenus()
    }
  }, [user, menus.length, loadUserMenus])

  // Visible items per group; a group with none is dropped, so nobody sees an empty heading.
  const visibleGroups = menuGroups
    .map((g) => ({ ...g, items: g.items.filter((item) => hasMenu(item.menuCode)) }))
    .filter((g) => g.items.length > 0)

  const [mobileOpen, setMobileOpen] = useState(false)
  const [collapsed, setCollapsed] = useState(false)

  const currentDrawerWidth = collapsed ? SIDEBAR_COLLAPSED_WIDTH : SIDEBAR_WIDTH
  // The mobile drawer is always shown expanded; the icon-rail state is desktop only.
  const rail = collapsed && !isMobile

  // The sub-menu of the entry under the pointer, while the sidebar is the icon rail.
  const [flyout, setFlyout] = useState<{ key: string; el: HTMLElement } | null>(null)
  const flyoutTimer = useRef<ReturnType<typeof setTimeout>>()
  const openFlyout = (key: string, el: HTMLElement) => {
    clearTimeout(flyoutTimer.current)
    setFlyout({ key, el })
  }
  const keepFlyout = () => clearTimeout(flyoutTimer.current)
  useEffect(() => {
    if (!flyout) return
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') setFlyout(null) }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [flyout])
  const flyoutItem = flyout ? menuGroups.flatMap((g) => g.items).find((item) => item.key === flyout.key) : undefined
  const closeFlyout = () => { clearTimeout(flyoutTimer.current); setFlyout(null) }
  // A short grace period lets the pointer cross the gap between the entry and the panel.
  const closeFlyoutSoon = () => {
    clearTimeout(flyoutTimer.current)
    flyoutTimer.current = setTimeout(() => setFlyout(null), 150)
  }

  // Collapse/expand changes layout exactly once (nav/main/header jump to their new
  // offsets instantly); the visible motion is a transform slide on main/header
  // (FLIP) plus the sidebar's clip-path, so no layout property animates per frame.
  const mainRef = useRef<HTMLElement>(null)
  const headerRef = useRef<HTMLElement>(null)
  const prevDrawerWidthRef = useRef(currentDrawerWidth)
  useLayoutEffect(() => {
    const delta = prevDrawerWidthRef.current - currentDrawerWidth
    prevDrawerWidthRef.current = currentDrawerWidth
    if (isMobile || delta === 0 || window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
    const keyframes = [{ transform: `translateX(${delta}px)` }, { transform: 'none' }]
    const timing = { easing: 'cubic-bezier(0.4, 0, 0.2, 1)', duration: 225 }
    mainRef.current?.animate(keyframes, timing)
    headerRef.current?.animate(keyframes, timing)
  }, [currentDrawerWidth, isMobile])

  const getBreadcrumbs = (pathname: string) => {
    // A tool's page sits under the toolbox, whose menu entry has no sub-menu to name it.
    const tool = tools.find((td) => pathname === td.path || pathname.startsWith(`${td.path}/`))
    if (tool) {
      return [
        { label: t('nav.home'), href: '/' },
        { label: t('nav.tools'), href: '/tools' },
        { label: t(tool.titleKey) },
      ]
    }
    for (const item of menuDefs) {
      // An overview child shares its parent's path, which is a prefix of every sibling's, so
      // it must match exactly or it would claim /hr/jobs for itself.
      for (const child of item.children ?? []) {
        if (childMatches(child, pathname)) {
          return [
            { label: t('nav.home'), href: '/' },
            { label: t(item.labelKey), href: item.to ?? item.key },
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

  // The marker of the page the user is on: an attribute, not a style class, so both the styling
  // and the tests read the same thing.
  const selectedSx = {
    bgcolor: 'rgba(79,70,229,0.25)',
    color: '#fff',
    '&::before': {
      content: '""',
      position: 'absolute',
      left: 0,
      top: '20%',
      bottom: '20%',
      width: '3px',
      borderRadius: '0 2px 2px 0',
      bgcolor: '#4F46E5',
    },
    '&:hover': { bgcolor: 'rgba(79,70,229,0.3)' },
  }

  const groupHeadingSx = {
    display: 'block', px: 1.5, mb: 0.5,
    color: 'rgba(255,255,255,0.35)', fontSize: '0.625rem', lineHeight: 1.6, letterSpacing: '0.08em',
  }

  const drawerContent = (
    <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column' }}>
      {/* Logo area. Expanded: the full logo and a collapse button. Rail: the logo mark, which turns into the expand button while the pointer is on it. */}
      <Box
        sx={{
          px: 2,
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          position: 'relative',
          minHeight: 40,
          flexShrink: 0,
          // Keyboard focus shows the button too; a click leaves focus on it, which must not (so :focus-visible, not :focus-within).
          '&:hover .rail-mark, &:has(.rail-toggle:focus-visible) .rail-mark': { opacity: 0 },
          '&:hover .rail-toggle, .rail-toggle:focus-visible': { opacity: 1 },
        }}
      >
        <Box
          component="img"
          src={logo}
          alt="盛世云图"
          sx={{
            height: 26,
            width: 'auto',
            flexShrink: 0,
            opacity: rail ? 0 : 1,
            pointerEvents: rail ? 'none' : 'auto',
            transition: `opacity ${SLIDE}`,
          }}
        />
        {rail && (
          <Box
            className="rail-mark"
            component="img"
            src={logoIcon}
            alt=""
            sx={{
              position: 'absolute',
              left: (SIDEBAR_COLLAPSED_WIDTH - 28) / 2,
              height: 26,
              width: 28,
              objectFit: 'contain',
              pointerEvents: 'none',
              transition: `opacity ${SLIDE}`,
            }}
          />
        )}
        {!isMobile && (
          <Box
            component="button"
            type="button"
            className="rail-toggle"
            aria-label={rail ? t('nav.expandSidebar') : t('nav.collapseSidebar')}
            onClick={() => setCollapsed(!collapsed)}
            sx={{
              display: 'flex', alignItems: 'center', justifyContent: 'center', border: 0, cursor: 'pointer',
              borderRadius: '4px', color: 'rgba(255,255,255,0.4)', bgcolor: 'transparent', p: 0.5,
              // In the icon rail the toggle sits over the logo mark, centred in the 56px strip, and shows on hover.
              ...(rail ? { position: 'absolute', left: (SIDEBAR_COLLAPSED_WIDTH - 28) / 2, width: 28, height: 28, opacity: 0, transition: `opacity ${SLIDE}` } : {}),
              '&:hover': { color: 'rgba(255,255,255,0.9)', bgcolor: 'rgba(255,255,255,0.08)' },
            }}
          >
            {rail ? <RightOutlined aria-hidden style={{ fontSize: 18 }} /> : <LeftOutlined aria-hidden style={{ fontSize: 16 }} />}
          </Box>
        )}
      </Box>

      <Box sx={{ borderTop: '1px solid rgba(255,255,255,0.08)' }} />

      {/* Menu */}
      <Box component="ul" sx={{ flex: 1, listStyle: 'none', m: 0, pt: 1, px: 0.75, overflowY: 'auto', overflowX: 'hidden' }}>
        {visibleGroups.map((group, groupIndex) => (
          <Box component="li" key={group.key}>
            {group.labelKey && !rail && (
              <Box component="span" sx={{ ...groupHeadingSx, mt: groupIndex === 0 ? 0 : 1.5 }}>
                {t(group.labelKey)}
              </Box>
            )}
            {group.items.map((item) => {
              const label = t(item.labelKey)
              const isParentActive = item.to
                ? item.children!.some((child) => childMatches(child, location.pathname))
                : item.key !== '/'
                  ? location.pathname.startsWith(item.key)
                  : location.pathname === '/'
              const isExactSelected = location.pathname === item.key

              const button = (
                <Box
                  key={item.key}
                  component="button"
                  type="button"
                  // A parent with children is only tinted: its selected entry is the child. (An overview
                  // child shares the parent's own path, so highlighting both would mark two items.)
                  aria-current={!item.children && isExactSelected ? 'page' : undefined}
                  onMouseEnter={rail && item.children ? (e: React.MouseEvent<HTMLElement>) => openFlyout(item.key, e.currentTarget) : undefined}
                  onMouseLeave={rail && item.children ? closeFlyoutSoon : undefined}
                  onFocus={rail && item.children ? (e: React.FocusEvent<HTMLElement>) => openFlyout(item.key, e.currentTarget) : undefined}
                  onClick={() => {
                    closeFlyout()
                    // Projects and assets have no page of their own: open their first entry.
                    navigate(item.to ?? (item.key === '/projects' || item.key === '/assets' ? item.children![0].key : item.key))
                    if (isMobile) setMobileOpen(false)
                  }}
                  sx={{
                    display: 'flex', alignItems: 'center', width: '100%', border: 0, cursor: 'pointer', textAlign: 'left',
                    borderRadius: '6px',
                    mb: 0.25,
                    color: isParentActive ? '#fff' : 'rgba(255,255,255,0.55)',
                    bgcolor: 'transparent',
                    py: 0.875,
                    px: 0,
                    // The rail is a clip of the full-width sidebar: keep the highlight a 44px
                    // square (6px inset each side) instead of letting the clip cut it flush.
                    ...(rail ? { width: RAIL_ITEM_WIDTH } : {}),
                    position: 'relative',
                    fontSize: '0.8125rem',
                    '&[aria-current="page"]': selectedSx,
                    '&:hover': { bgcolor: 'rgba(255,255,255,0.06)', color: 'rgba(255,255,255,0.85)' },
                    ...(isParentActive && item.children ? { bgcolor: 'rgba(79,70,229,0.15)', '&:hover': { bgcolor: 'rgba(79,70,229,0.2)' } } : {}),
                  }}
                >
                  <Box
                    component="span"
                    sx={{
                      color: 'inherit',
                      // Same width and centring in both states, so icons never move.
                      display: 'inline-flex', alignItems: 'center', justifyContent: 'center',
                      minWidth: RAIL_ITEM_WIDTH,
                      width: RAIL_ITEM_WIDTH,
                      fontSize: '1.0625rem',
                    }}
                  >
                    {item.icon}
                  </Box>
                  <Box
                    component="span"
                    sx={{
                      ml: 0.5,
                      opacity: rail ? 0 : 1,
                      transition: `opacity ${SLIDE}`,
                      fontWeight: isParentActive ? 500 : 400,
                      whiteSpace: 'nowrap',
                    }}
                  >
                    {label}
                  </Box>
                </Box>
              )

              return (
                <Box key={item.key}>
                  {rail && !item.children ? (
                    <Tooltip title={label} placement="right">
                      {button}
                    </Tooltip>
                  ) : (
                    button
                  )}

                  {/* Sub-menu items */}
                  {item.children && !rail && isParentActive && (
                    <Box component="ul" sx={{ listStyle: 'none', m: 0, p: 0, pl: 1.5 }}>
                      {item.children.filter(canSee).map((child) => {
                        const childLabel = t(child.labelKey)
                        const isChildSelected = childMatches(child, location.pathname)
                        return (
                          <Box component="li" key={child.key}>
                            <Box
                              component="button"
                              type="button"
                              aria-current={isChildSelected ? 'page' : undefined}
                              onClick={() => {
                                navigate(child.key)
                                if (isMobile) setMobileOpen(false)
                              }}
                              sx={{
                                display: 'block', width: '100%', border: 0, cursor: 'pointer', textAlign: 'left',
                                borderRadius: '6px',
                                mb: 0.25,
                                py: 0.625,
                                px: 1.25,
                                bgcolor: 'transparent',
                                fontSize: '0.75rem',
                                color: isChildSelected ? '#fff' : 'rgba(255,255,255,0.5)',
                                position: 'relative',
                                fontWeight: isChildSelected ? 500 : 400,
                                '&[aria-current="page"]': {
                                  bgcolor: 'rgba(79,70,229,0.3)',
                                  color: '#fff',
                                  '&::before': {
                                    content: '""',
                                    position: 'absolute',
                                    left: 0,
                                    top: '20%',
                                    bottom: '20%',
                                    width: '2px',
                                    borderRadius: '0 2px 2px 0',
                                    bgcolor: '#4F46E5',
                                  },
                                  '&:hover': { bgcolor: 'rgba(79,70,229,0.35)' },
                                },
                                '&:hover': { bgcolor: 'rgba(255,255,255,0.06)', color: 'rgba(255,255,255,0.85)' },
                              }}
                            >
                              {childLabel}
                            </Box>
                          </Box>
                        )
                      })}
                    </Box>
                  )}
                </Box>
              )
            })}
          </Box>
        ))}
      </Box>

      <Box sx={{ borderTop: '1px solid rgba(255,255,255,0.08)' }} />

      {/* Development only: switch the mock login between roles (renders nothing otherwise) */}
      <Box sx={{ px: 0.75, pt: 1 }}>
        <MockIdentitySwitcher rail={rail} />
      </Box>

      {/* User area */}
      <Box sx={{ px: 0.75, py: 1, display: 'flex', alignItems: 'center', gap: 0.5 }}>
        <Tooltip title={rail ? (user?.name || 'User') : t('nav.logout')} placement="top">
          <Box
            component="button"
            type="button"
            onClick={handleLogout}
            sx={{
              display: 'flex',
              alignItems: 'center',
              gap: 1,
              border: 0,
              textAlign: 'left',
              flex: rail ? 'none' : 1,
              width: rail ? RAIL_ITEM_WIDTH : undefined,
              minWidth: 0,
              cursor: 'pointer',
              borderRadius: '6px',
              bgcolor: 'transparent',
              px: 1.25,
              py: 0.875,
              '&:hover': { bgcolor: 'rgba(255,255,255,0.06)' },
            }}
          >
            <Avatar
              src={user?.avatar}
              alt={user?.name || 'User'}
              size={24}
              style={{ backgroundColor: '#4F46E5', fontSize: 10, flexShrink: 0 }}
            >
              {user?.name?.[0] || 'U'}
            </Avatar>
            <Box
              sx={{
                flex: 1,
                minWidth: 0,
                opacity: rail ? 0 : 1,
                overflow: 'hidden',
                transition: `opacity ${SLIDE}`,
              }}
            >
              <Box
                component="span"
                sx={{
                  display: 'block',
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
              </Box>
              <Box
                component="span"
                sx={{
                  display: 'block',
                  color: 'rgba(255,255,255,0.4)',
                  fontSize: '0.6875rem',
                  overflow: 'hidden',
                  textOverflow: 'ellipsis',
                  whiteSpace: 'nowrap',
                  lineHeight: 1.2,
                }}
              >
                {user?.roles?.join(', ') || 'User'}
              </Box>
            </Box>
          </Box>
        </Tooltip>
        {!rail && (
          <Tooltip title={t('nav.settings')} placement="top">
            <Box
              component="button"
              type="button"
              aria-label={t('nav.settings')}
              onClick={() => { navigate('/settings'); if (isMobile) setMobileOpen(false) }}
              sx={{
                display: 'flex', alignItems: 'center', justifyContent: 'center', border: 0, cursor: 'pointer',
                borderRadius: '4px', bgcolor: 'transparent', p: 0.5,
                color: 'rgba(255,255,255,0.45)',
                flexShrink: 0,
                '&:hover': { color: '#fff', bgcolor: 'rgba(255,255,255,0.08)' },
              }}
            >
              <SettingOutlined aria-hidden style={{ fontSize: 17 }} />
            </Box>
          </Tooltip>
        )}
      </Box>
    </Box>
  )

  return (
    // Same navy as the sidebar/header/main so nothing lighter shows through while
    // main/header slide; overflow-x: clip hides the part that briefly sits past the viewport.
    <Box sx={{ display: 'flex', minHeight: '100vh', bgcolor: SIDEBAR_BG, overflowX: 'clip' }}>
      {/* Sub-menu of a collapsed entry, beside it (once: the drawer content exists twice, desktop and mobile) */}
      {rail && flyoutItem?.children && (
        <SidebarFlyout
          anchorEl={flyout?.el ?? null}
          title={t(flyoutItem.labelKey)}
          items={flyoutItem.children.filter(canSee).map((child) => ({ key: child.key, label: t(child.labelKey), selected: childMatches(child, location.pathname) }))}
          background={SIDEBAR_BG}
          onSelect={(key) => { closeFlyout(); navigate(key) }}
          onEnter={keepFlyout}
          onLeave={closeFlyoutSoon}
        />
      )}
      <Box
        ref={headerRef}
        component="header"
        sx={{
          position: 'fixed',
          top: 0,
          left: { xs: 0, md: currentDrawerWidth },
          width: { xs: '100%', md: `calc(100% - ${currentDrawerWidth}px)` },
          height: 40,
          zIndex: 1000,
          display: 'flex',
          alignItems: 'center',
          bgcolor: SIDEBAR_BG,
          px: { xs: 2, md: 2.5 },
        }}
      >
        <Box
          component="button"
          type="button"
          aria-label={t('nav.openMenu')}
          onClick={() => setMobileOpen(!mobileOpen)}
          sx={{
            display: { xs: 'flex', md: 'none' }, alignItems: 'center', justifyContent: 'center', border: 0, cursor: 'pointer',
            mr: 1.5, p: 0.5, borderRadius: '4px', bgcolor: 'transparent',
            color: 'rgba(255,255,255,0.4)',
            '&:hover': { color: 'rgba(255,255,255,0.9)', bgcolor: 'rgba(255,255,255,0.08)' },
          }}
        >
          <MenuOutlined aria-hidden style={{ fontSize: 16 }} />
        </Box>

        <Breadcrumb
          style={{ flex: 1, minWidth: 0 }}
          separator={<RightOutlined aria-hidden style={{ fontSize: 12, color: 'rgba(255,255,255,0.3)' }} />}
          items={breadcrumbs.map((crumb, i) => ({
            key: i,
            title: crumb.href ? (
              <Box
                component="a"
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
              </Box>
            ) : (
              <Box component="span" sx={{ fontSize: '0.8125rem', fontWeight: 500, color: '#fff', whiteSpace: 'nowrap' }}>
                {crumb.label}
              </Box>
            ),
          }))}
        />
      </Box>

      <Box component="nav" sx={{ width: { md: currentDrawerWidth }, flexShrink: { md: 0 }, transition: `width ${SLIDE}` }}>
        <Drawer
          open={mobileOpen}
          onClose={() => setMobileOpen(false)}
          placement="left"
          width={SIDEBAR_WIDTH}
          closable={false}
          styles={{ body: { padding: 0, background: SIDEBAR_BG }, header: { display: 'none' } }}
        >
          {drawerContent}
        </Drawer>
        <Box
          sx={{
            display: { xs: 'none', md: 'block' },
            position: 'fixed',
            top: 0,
            bottom: 0,
            left: 0,
            zIndex: 1000,
            boxSizing: 'border-box',
            // Always full width; the icon rail is this panel clipped to its left 56px,
            // and clip-path only repaints, so the collapse never triggers layout.
            width: SIDEBAR_WIDTH,
            bgcolor: SIDEBAR_BG,
            clipPath: `inset(0 ${rail ? SIDEBAR_WIDTH - SIDEBAR_COLLAPSED_WIDTH : 0}px 0 0)`,
            transition: `clip-path ${SLIDE}`,
            overflowX: 'hidden',
          }}
        >
          {drawerContent}
        </Box>
      </Box>

      <Box
        ref={mainRef}
        component="main"
        sx={{
          flexGrow: 1,
          p: 2,
          width: { md: `calc(100% - ${currentDrawerWidth}px)` },
          mt: '40px',
          bgcolor: SIDEBAR_BG,
          height: 'calc(100vh - 40px)',
        }}
      >
        <Box
          sx={{
            height: '100%',
            // The only place that sets the page padding: pages and ListPageShell add none of their own.
            p: { xs: 1.5, sm: 2 },
            bgcolor: '#fff',
            borderRadius: '16px',
            boxShadow: '0 1px 2px 0 rgba(16,24,40,0.04), 0 4px 12px -2px rgba(16,24,40,0.05)',
            overflow: 'auto',
          }}
        >
          <ErrorBoundary resetKey={location.pathname}>
            <Suspense fallback={<PageFallback />}>
              <Outlet />
            </Suspense>
          </ErrorBoundary>
        </Box>
      </Box>
    </Box>
  )
}
