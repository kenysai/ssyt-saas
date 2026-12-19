import { useState, useEffect, useLayoutEffect, useRef, Suspense } from 'react'
import { Outlet, useNavigate, useLocation } from 'react-router-dom'
import { Avatar, Breadcrumb, Drawer, Tooltip } from 'antd'
import { ChevronRightIcon, ICON_SIZE, MenuOutlined, PrevIcon, SettingsSuggestIcon } from '@/ui/icons'
import { useTranslation } from 'react-i18next'
import { Box } from '@/ui'
import { useAuthStore } from '@/store/authStore'
import { useShallow } from 'zustand/react/shallow'
import { ErrorBoundary } from './ErrorBoundary'
import { PageFallback } from './PageFallback'
import { MockIdentitySwitcher } from './MockIdentitySwitcher'
import { SidebarFlyout } from './SidebarFlyout'
// The sidebar is a light surface, so it carries the colour wordmark; the white one is for the dark bar.
import logo from '@/assets/logo-color.png'
import logoIcon from '@/assets/logo-icon-color.png'
import { childMatches, menuGroups, resolveNav, type ChildItem } from './nav'
import { listJoin } from '@/utils/list'

const SIDEBAR_BG = '#EBEDF1'
const SIDEBAR_WIDTH = 220
const SIDEBAR_COLLAPSED_WIDTH = 56
// Inner width of an icon-rail item: the rail minus the List's 6px padding on each side.
const RAIL_ITEM_WIDTH = SIDEBAR_COLLAPSED_WIDTH - 12
// The theme's sharp easing and leave-screen duration (the sidebar slide): kept as literals, as the
// only motion the antd theme does not carry over.
const SLIDE = '225ms cubic-bezier(0.4, 0, 0.2, 1)'
// Below this width the sidebar becomes a drawer (the md breakpoint of the old grid).
const NARROW = '(max-width: 899.95px)'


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
    // Already open for this entry: keep the object, so a mouseover on one of the entry's children
    // does not re-render the panel with a position it then has to measure again.
    setFlyout((current) => (current?.key === key ? current : { key, el }))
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

  const { crumbs: breadcrumbs } = resolveNav(location.pathname, t)

  const handleLogout = () => {
    logout()
    navigate('/login')
  }

  // The marker of the page the user is on: an attribute, not a style class, so both the styling
  // and the tests read the same thing.
  const selectedSx = {
    bgcolor: 'rgba(79,70,229,0.10)',
    color: '#18181B',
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
    color: 'rgba(24,24,27,0.55)', fontSize: '0.6875rem', lineHeight: 1.6, letterSpacing: '0.08em',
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
            height: 22,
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
              left: (SIDEBAR_COLLAPSED_WIDTH - 27) / 2,
              height: 26,
              width: 27,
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
            aria-label={t(collapsed ? 'nav.expandSidebar' : 'nav.collapseSidebar')}
            onClick={() => setCollapsed(!collapsed)}
            sx={{
              display: 'flex', alignItems: 'center', justifyContent: 'center', border: 0, cursor: 'pointer',
              borderRadius: '4px', color: 'rgba(24,24,27,0.55)', bgcolor: 'transparent', p: 0.5,
              // In the icon rail the toggle sits over the logo mark, centred in the 56px strip, and shows on hover.
              ...(rail ? { position: 'absolute', left: (SIDEBAR_COLLAPSED_WIDTH - 28) / 2, width: 28, height: 28, opacity: 0, transition: `opacity ${SLIDE}` } : {}),
              '&:hover': { color: 'rgba(24,24,27,0.9)', bgcolor: 'rgba(24,24,27,0.06)' },
            }}
          >
            {rail ? <ChevronRightIcon aria-hidden style={{ fontSize: ICON_SIZE.xl }} /> : <PrevIcon aria-hidden style={{ fontSize: ICON_SIZE.lg }} />}
          </Box>
        )}
      </Box>

      <Box sx={{ borderTop: '1px solid rgba(24,24,27,0.06)' }} />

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
                  // The enter event is not always delivered: when the entry is reached from a panel that
                  // was removed under the pointer, the browser reports the removed node as the one we came
                  // from and React drops the enter. The bubbling over event has no such gap.
                  onMouseOver={rail && item.children ? (e: React.MouseEvent<HTMLElement>) => openFlyout(item.key, e.currentTarget) : undefined}
                  onMouseLeave={rail && item.children ? closeFlyoutSoon : undefined}
                  onFocus={rail && item.children ? (e: React.FocusEvent<HTMLElement>) => openFlyout(item.key, e.currentTarget) : undefined}
                  onClick={() => {
                    closeFlyout()
                    // Projects and assets have no page of their own: open their first entry.
                    // An entry with children goes to the first of them unless it names a page itself; a flat entry (projects,
                    // assets) is its own page, and reading children[0] blindly stopped those clicks from navigating at all.
                    navigate(item.to ?? item.children?.[0]?.key ?? item.key)
                    if (isMobile) setMobileOpen(false)
                  }}
                  sx={{
                    display: 'flex', alignItems: 'center', width: '100%', border: 0, cursor: 'pointer', textAlign: 'left',
                    borderRadius: '6px',
                    mb: 0.25,
                    color: isParentActive ? '#18181B' : 'rgba(24,24,27,0.55)',
                    bgcolor: 'transparent',
                    py: 1,
                    px: 0,
                    // The rail is a clip of the full-width sidebar: keep the highlight a 44px
                    // square (6px inset each side) instead of letting the clip cut it flush.
                    ...(rail ? { width: RAIL_ITEM_WIDTH } : {}),
                    position: 'relative',
                    fontSize: '0.8125rem',
                    '&[aria-current="page"]': selectedSx,
                    '&:hover': { bgcolor: 'rgba(24,24,27,0.06)', color: 'rgba(24,24,27,0.9)' },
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
                                color: isChildSelected ? '#18181B' : 'rgba(24,24,27,0.55)',
                                position: 'relative',
                                fontWeight: isChildSelected ? 500 : 400,
                                '&[aria-current="page"]': {
                                  bgcolor: 'rgba(79,70,229,0.3)',
                                  color: '#18181B',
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
                                '&:hover': { bgcolor: 'rgba(24,24,27,0.06)', color: 'rgba(24,24,27,0.9)' },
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

      <Box sx={{ borderTop: '1px solid rgba(24,24,27,0.06)' }} />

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
              py: 1,
              '&:hover': { bgcolor: 'rgba(24,24,27,0.06)' },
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
                  color: '#18181B',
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
                  color: 'rgba(24,24,27,0.55)',
                  fontSize: '0.6875rem',
                  overflow: 'hidden',
                  textOverflow: 'ellipsis',
                  whiteSpace: 'nowrap',
                  lineHeight: 1.2,
                }}
              >
                {listJoin(user?.roles ?? []) || 'User'}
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
                color: 'rgba(24,24,27,0.55)',
                flexShrink: 0,
                '&:hover': { color: '#18181B', bgcolor: 'rgba(24,24,27,0.06)' },
              }}
            >
              <SettingsSuggestIcon aria-hidden style={{ fontSize: ICON_SIZE.lg }} />
            </Box>
          </Tooltip>
        )}
      </Box>
    </Box>
  )

  return (
    // Same grey as the header/main so nothing different shows through while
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
            color: 'rgba(24,24,27,0.55)',
            '&:hover': { color: 'rgba(24,24,27,0.9)', bgcolor: 'rgba(24,24,27,0.06)' },
          }}
        >
          <MenuOutlined aria-hidden style={{ fontSize: ICON_SIZE.lg }} />
        </Box>

        <Breadcrumb
          style={{ flex: 1, minWidth: 0 }}
          separator={<ChevronRightIcon aria-hidden style={{ fontSize: ICON_SIZE.sm }} />}
          items={breadcrumbs.map((crumb, i) => ({
            key: i,
            title: crumb.href ? (
              <Box
                component="a"
                onClick={() => navigate(crumb.href!)}
                sx={{ cursor: 'pointer', fontSize: '0.8125rem', whiteSpace: 'nowrap' }}
              >
                {crumb.label}
              </Box>
            ) : (
              <Box component="span" sx={{ fontSize: '0.8125rem', fontWeight: 500, whiteSpace: 'nowrap' }}>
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
          size={SIDEBAR_WIDTH}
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
            // A hairline plus a two-layer shadow: the line holds the card's edge against a grey page of almost the same
            // value, and the shadow gives it the lift the sidebar no longer does. The line is a 0-blur ring of the
            // shadow, not a border: a border would take 1px of the box and push every page 17px from the edge
            // instead of the 16px the padding says (see e2e/layout-padding.spec.ts).
            boxShadow: '0 0 0 1px rgba(24,24,27,0.06), 0 1px 3px 0 rgba(16,24,40,0.08), 0 8px 24px -4px rgba(16,24,40,0.18)',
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
