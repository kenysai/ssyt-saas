import {
  ApartmentOutlined,
  BankOutlined,
  BarChartOutlined,
  ContactsOutlined,
  ControlOutlined,
  DashboardOutlined,
  FolderIcon,
  HistoryIcon,
  InboxOutlined,
  PeopleIcon,
  RecruitIcon,
  SettingsSuggestIcon,
  ToolOutlined,
} from '@/ui/icons'
import { tools, type ToolDef } from '@/modules/tools/registry'

// What the rail, the breadcrumb and the page title all read. One definition, so a route cannot be
// named one way in the sidebar and another way at the top of its own page.
// exact: the entry is highlighted only on its own path, because other entries live below it
// (an overview at /hr must not stay selected on /hr/jobs).
// permission: the entry is listed only for who holds that permission (the menu code of the parent decides the rest).
export type ChildItem = { key: string; labelKey: string; exact?: boolean; permission?: string }
export type MenuItemDef = {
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
export type MenuGroupDef = { key: string; labelKey?: string; items: MenuItemDef[] }

export const childMatches = (child: ChildItem, pathname: string) => (child.exact ? pathname === child.key : pathname.startsWith(child.key))

export const menuGroups: MenuGroupDef[] = [
  {
    key: 'overview',
    items: [{ key: '/', icon: <DashboardOutlined aria-hidden />, labelKey: 'nav.dashboard', menuCode: 'menu:dashboard' }],
  },
  {
    key: 'org',
    labelKey: 'nav.groupOrg',
    items: [
      { key: '/employees', icon: <PeopleIcon aria-hidden />, labelKey: 'nav.employees', menuCode: 'menu:employees' },
      { key: '/departments', icon: <BankOutlined aria-hidden />, labelKey: 'nav.departments', menuCode: 'menu:departments' },
    ],
  },
  {
    key: 'work',
    labelKey: 'nav.groupWork',
    items: [
      // A project and the people on it are one piece of work: the group lists both, side by side, so staffing a
      // project does not live in a second module's menu. Each entry keeps its own menu code, so who sees what is
      // unchanged.
      { key: '/projects', icon: <FolderIcon aria-hidden />, labelKey: 'nav.projects', menuCode: 'menu:projects' },
      { key: '/projects/clients', icon: <ContactsOutlined aria-hidden />, labelKey: 'nav.projectsClients', menuCode: 'menu:projects' },
      { key: '/allocation', icon: <ApartmentOutlined aria-hidden />, labelKey: 'nav.allocation', menuCode: 'menu:allocation' },
      { key: '/allocation/changes', icon: <HistoryIcon aria-hidden />, labelKey: 'nav.allocationChanges', menuCode: 'menu:allocation' },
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
        icon: <RecruitIcon aria-hidden />,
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
    items: [{ key: '/system-settings', icon: <SettingsSuggestIcon aria-hidden />, labelKey: 'nav.systemSettings', menuCode: 'menu:system-settings' }],
  },
]

// Flat list, for breadcrumbs and lookups that do not care about grouping.
export const menuDefs: MenuItemDef[] = menuGroups.flatMap((g) => g.items)

// A route that is not on the rail still names its page (these are opened from another page).
const OFF_MENU_TITLES: Record<string, string> = {
  '/users': 'nav.users',
}

type Translate = (key: string) => string
export type NavCrumb = { label: string; href?: string }

// What the current path is: a toolbox page, a menu entry's child, a whole menu entry, a page that is
// not on the rail, or nothing the navigation knows about.
function matchNav(pathname: string): { tool?: ToolDef; item?: MenuItemDef; child?: ChildItem; offMenu?: string } {
  const tool = tools.find((td) => pathname === td.path || pathname.startsWith(`${td.path}/`))
  if (tool) return { tool }
  for (const item of menuDefs) {
    // An overview child shares its parent's path, which is a prefix of every sibling's, so
    // it must match exactly or it would claim /hr/jobs for itself.
    for (const child of item.children ?? []) {
      if (childMatches(child, pathname)) return { item, child }
    }
  }
  // The most specific entry wins: /allocation/changes is the change history, not the scheduling page whose path
  // is a prefix of it, and /projects/clients is the client list, not the project list.
  for (const item of menuDefs) {
    if (item.key === pathname) return { item }
  }
  let best: MenuItemDef | undefined
  for (const item of menuDefs) {
    if (!item.key.startsWith('/') || item.key === '/') continue
    if (pathname.startsWith(`${item.key}/`) && (!best || item.key.length > best.key.length)) best = item
  }
  if (best) return { item: best }
  // A project's own page is reached from the list, not from the menu.
  if (/^\/projects\/\d+$/.test(pathname)) return { offMenu: 'nav.projectDetail' }
  // Personal settings is reachable from the sidebar user-area icon (not in the nav menu)
  if (pathname.startsWith('/settings')) return { offMenu: 'nav.settings' }
  const offMenu = OFF_MENU_TITLES[pathname]
  return offMenu ? { offMenu } : {}
}

// The breadcrumb (parent links first) and the page's own title, from the same match: the title is the
// last stop of the trail, except on an overview page, which is named after the module it belongs to.
export function resolveNav(pathname: string, t: Translate): { crumbs: NavCrumb[]; title: string } {
  const home: NavCrumb = { label: t('nav.home'), href: '/' }
  const { tool, item, child, offMenu } = matchNav(pathname)
  if (tool) {
    const label = t(tool.titleKey)
    return { crumbs: [home, { label: t('nav.tools'), href: '/tools' }, { label }], title: label }
  }
  if (item && child) {
    const parentLabel = t(item.labelKey)
    const childLabel = t(child.labelKey)
    // An overview child sits on its parent's own path: the page is the module, so name it as such.
    const title = child.key === item.key ? parentLabel : childLabel
    return { crumbs: [home, { label: parentLabel, href: item.to ?? item.key }, { label: childLabel }], title }
  }
  if (item) {
    const label = t(item.labelKey)
    return { crumbs: [home, { label }], title: label }
  }
  if (offMenu) {
    const label = t(offMenu)
    return { crumbs: [home, { label }], title: label }
  }
  return { crumbs: [home], title: '' }
}
