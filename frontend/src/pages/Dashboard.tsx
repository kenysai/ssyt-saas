import {
  FileTextOutlined as InvoiceIcon,
  FolderOutlined as FolderIcon,
  LaptopOutlined as DevicesIcon,
  ShopOutlined as ClientIcon,
  SolutionOutlined as WorkIcon,
  TeamOutlined as PeopleIcon,
  UserAddOutlined as OnboardIcon,
  UserSwitchOutlined as IdleIcon,
} from '@ant-design/icons'
import { Alert, Button, Spin, Tag } from 'antd'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router-dom'
import { CategoryBarChart } from '@/modules/report/components/charts/CategoryBarChart'
import { DonutChart } from '@/modules/report/components/charts/DonutChart'
import { StackedBarChart } from '@/modules/report/components/charts/StackedBarChart'
import { CHART_HEIGHT } from '@/modules/report/components/charts/chartHeight'
import { DashboardAttention, type AttentionItem } from '@/modules/report/components/DashboardAttention'
import { DashboardKpiCard } from '@/modules/report/components/DashboardKpiCard'
import { reportApi } from '@/modules/report/api'
import { clientLabel } from '@/components'
import { assetApi } from '@/modules/asset/api'
import { dataOf } from '@/modules/recruit_report/hooks'
import { recruitReportApi } from '@/modules/recruit_report/api'
import { useAuthStore } from '@/store/authStore'
import palette from '@/theme/palette'
import { Box, Text, mergeSx } from '@/ui'

// The outlined panel the theme gave MUI's cards, with the padding its card content had.
// minWidth 0 because these cards are grid items: the width a chart drew at is otherwise the narrowest the card can
// be, so a narrower window left the bar charts their old width and only the rings shrank with their cards.
const CARD = { border: '1px solid', borderColor: 'divider', borderRadius: '12px', bgcolor: 'background.paper', p: 2, minWidth: 0 } as const
// One row of "ending soon", as MUI's list item button was: the whole row is the button, with the same hover tint.
const ENDING_ROW = {
  width: '100%',
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'space-between',
  gap: 1,
  px: 1,
  py: 1,
  border: 'none',
  borderRadius: 2,
  bgcolor: 'transparent',
  color: 'inherit',
  font: 'inherit',
  textAlign: 'left',
  cursor: 'pointer',
  '&:hover': { bgcolor: 'rgba(0, 0, 0, 0.04)' },
} as const
// MUI's chip colours in antd's names: primary is the blue tag, secondary the purple one, info the processing one.
const WORKBENCH_TAG_COLOR = { primary: 'blue', secondary: 'purple', info: 'processing', success: 'success' } as const

// A chart of its own, in the same panel as the rest of the page. Every chart of the band is given the same height
// (CHART_HEIGHT), so the four cards end together; a card that took the height of its own chart instead came out
// shorter than the card beside it.
// `hint` is a remark about the whole chart, written on the title line so that every chart below starts at the same
// height: a caption of its own above the chart pushed that one chart down and left the cards ragged.
function ChartCard({ title, hint, children }: { title: string; hint?: React.ReactNode; children: React.ReactNode }) {
  return (
    <Box sx={CARD}>
      <Box sx={{ display: 'flex', alignItems: 'baseline', justifyContent: 'space-between', gap: 1, mb: 1.5 }}>
        <Text variant="subtitle2" sx={{ fontWeight: 600 }}>
          {title}
        </Text>
        {hint != null && (
          <Text variant="caption" color="text.secondary">
            {hint}
          </Text>
        )}
      </Box>
      {children}
    </Box>
  )
}

const POSITION_TOP = 6
const CLIENT_TOP = 5
const UNIT_TOP = 8
const LEAD_CLIENTS = 2 // the two biggest clients: how much of the effort rests on them

// The largest `top` entries, and everything after them added up as one more (not when it is only one more).
function topWithOther(items: { name: string; value: number }[], top: number, otherLabel: string) {
  if (items.length <= top + 1) return items
  const rest = items.slice(top).reduce((n, d) => n + d.value, 0)
  return [...items.slice(0, top), { name: otherLabel, value: Math.round(rest * 100) / 100 }]
}

// The same, for the 事业部 chart: the smaller units go into one bar, each series added up on its own.
function topUnitsWithOther(items: { name: string; busy: number; idle: number; other: number }[], top: number, otherLabel: string) {
  if (items.length <= top + 1) return items
  const rest = items.slice(top).reduce(
    (acc, u) => ({ name: otherLabel, busy: acc.busy + u.busy, idle: acc.idle + u.idle, other: acc.other + u.other }),
    { name: otherLabel, busy: 0, idle: 0, other: 0 },
  )
  return [...items.slice(0, top), rest]
}

const monthOf = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`
const monthsAgo = (n: number) => {
  const d = new Date()
  d.setDate(1) // 31 March minus one month must not land on 3 March
  d.setMonth(d.getMonth() - n)
  return monthOf(d)
}

// Change over the last two points of a monthly series; undefined while there are fewer than two.
const lastChange = (data?: { value: number }[]) => (data && data.length >= 2 ? data[data.length - 1].value - data[data.length - 2].value : undefined)

// Two figures to a row on a narrow screen, one row of them all on a wide one.
const kpiColumns = (count: number) => ({ xs: 'repeat(2, minmax(0, 1fr))', md: `repeat(${count}, minmax(0, 1fr))` })

// The cards of the workbench: one to a row on a narrow screen, two on a medium one, then the share each took in the
// twelve-column grid MUI laid them out on (a quarter each when there are four, a third each when there are three).
const workbenchColumns = (count: number) => {
  const span = Math.max(3, Math.floor(12 / count))
  return { xs: '1fr', sm: 'repeat(2, minmax(0, 1fr))', md: `repeat(${Math.floor(12 / span)}, minmax(0, 1fr))` }
}

// The home page. What to act on first, then the headline figures, then the charts; each block shows only to someone
// who has the menu of the module it comes from (the figures are company-wide: the server does not scope them yet).
export function Dashboard() {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const user = useAuthStore((s) => s.user)
  const hasMenu = useAuthStore((s) => s.hasMenu)
  const hasPermission = useAuthStore((s) => s.hasPermission)

  const { data: dashboard, isLoading, isError } = useQuery({
    queryKey: ['reports', 'dashboard'],
    queryFn: reportApi.dashboard,
  })
  // Limited to some departments: what belongs to no department (projects, assets, recruitment) is not there.
  const scoped = dashboard?.scoped ?? false
  const loaded = dashboard !== undefined

  const showEmployees = hasMenu('menu:employees')
  const showProjects = hasMenu('menu:projects') && !scoped
  const showAllocation = hasMenu('menu:allocation')
  const showAssets = hasMenu('menu:assets') && !scoped
  const showHr = hasMenu('menu:hr') && !scoped
  const showTools = hasMenu('menu:tools')
  const showRecruitFigures = showHr && hasPermission('recruit:report')

  const { data: assetStatsRes } = useQuery({
    queryKey: ['assets', 'stats', 'dashboard'],
    queryFn: () => assetApi.stats(),
    enabled: loaded && showAssets,
  })
  const inStockAssetsCount = assetStatsRes?.success ? assetStatsRes.data.in_stock : 0

  const { data: employeeTrend } = useQuery({
    queryKey: ['reports', 'monthly-trend', 'active_employees'],
    queryFn: () => reportApi.monthlyTrend({ metric: 'active_employees', start_month: monthsAgo(5), end_month: monthOf(new Date()) }),
    enabled: loaded && showEmployees,
  })
  const { data: projectTrend } = useQuery({
    queryKey: ['reports', 'monthly-trend', 'active_projects'],
    queryFn: () => reportApi.monthlyTrend({ metric: 'active_projects', start_month: monthsAgo(1), end_month: monthOf(new Date()) }),
    enabled: loaded && showProjects,
  })
  const { data: recruitRes } = useQuery({
    queryKey: ['reports', 'recruit', 'overview', 'dashboard'],
    queryFn: () => recruitReportApi.overview({ date_from: '', date_to: '' }),
    enabled: loaded && showRecruitFigures,
  })

  if (isLoading) {
    return (
      <Box role="progressbar" aria-label={t('common.label.loading')} sx={{ display: 'flex', justifyContent: 'center', alignItems: 'center', minHeight: 400 }}>
        <Spin />
      </Box>
    )
  }

  if (isError || !dashboard) {
    return (
      <Box>
        <Text variant="h5" sx={{ mb: 3 }}>{t('nav.dashboard')}</Text>
        <Alert type="warning" showIcon title={t('report.dashboard.loadError')} />
      </Box>
    )
  }

  const stats = dashboard.stats
  const recruit = dataOf(recruitRes)?.kpi
  const trendData = employeeTrend?.data ?? []

  // The pages that list them take the filter from the address, so each row opens just the people or things it counts.
  const attention: AttentionItem[] = [
    { key: 'over', label: t('report.dashboard.attention.allocationOver'), count: showAllocation ? stats.allocation_over : 0, severity: 'urgent', onOpen: () => navigate('/allocation?state=over') },
    { key: 'assetsOverdue', label: t('report.dashboard.attention.assetsOverdue'), count: showAssets ? dashboard.attention.assets_borrow_overdue : 0, severity: 'urgent', onOpen: () => navigate('/assets/list') },
    { key: 'onboardingOverdue', label: t('report.dashboard.attention.onboardingOverdue'), count: recruit?.onboarding.overdue ?? 0, severity: 'urgent', onOpen: () => navigate('/hr/onboarding?risk=overdue') },
    { key: 'idle', label: t('report.dashboard.attention.allocationIdle'), count: showAllocation ? stats.allocation_idle : 0, severity: 'warning', onOpen: () => navigate('/allocation?state=idle') },
    { key: 'onboardingSoon', label: t('report.dashboard.attention.onboardingSoon'), count: recruit?.onboarding.within7 ?? 0, severity: 'warning', onOpen: () => navigate('/hr/onboarding?risk=within7') },
    { key: 'missingEnd', label: t('report.dashboard.attention.projectsMissingEnd'), count: showProjects ? dashboard.attention.projects_missing_end_date : 0, severity: 'info', onOpen: () => navigate('/projects') },
    { key: 'under', label: t('report.dashboard.attention.allocationUnder'), count: showAllocation ? stats.allocation_under : 0, severity: 'info', onOpen: () => navigate('/allocation?state=under') },
    { key: 'offers', label: t('report.dashboard.attention.offers'), count: recruit?.offers_awaiting_decision ?? 0, severity: 'info', onOpen: () => navigate('/hr/candidates?offer_status=已发出') },
    { key: 'interviews', label: t('report.dashboard.attention.interviews'), count: recruit?.pending_interview_slots ?? 0, severity: 'info', onOpen: () => navigate('/hr/calendar') },
  ]
  const hasAttention = showAllocation || showProjects || showAssets || showRecruitFigures

  const notFilled = t('report.chart.notFilled')
  const positionData = topWithOther(
    (dashboard.position_structure ?? []).map((d) => ({ name: d.label || notFilled, value: d.count })),
    POSITION_TOP,
    t('report.chart.other_group'),
  )
  const levelData = (dashboard.level_structure ?? []).map((d) => ({
    name: d.label ? t(`employee.baseLevel.${d.label}`, { defaultValue: d.label }) : notFilled,
    value: d.count,
  }))
  const units = topUnitsWithOther(
    (dashboard.unit_structure ?? []).map((u) => ({ name: u.name || t('report.chart.noUnit'), busy: u.busy, idle: u.idle, other: u.other })),
    UNIT_TOP,
    t('report.chart.other_group'),
  )
  const clientData = topWithOther(
    (dashboard.client_share ?? []).map((d) => ({ name: clientLabel(d.short_name, d.name), value: d.fte })),
    CLIENT_TOP,
    t('report.chart.other_group'),
  )
  const clientTotal = (dashboard.client_share ?? []).reduce((n, d) => n + d.fte, 0)
  const clientLead = (dashboard.client_share ?? []).slice(0, LEAD_CLIENTS).reduce((n, d) => n + d.fte, 0)
  const endingProjects = showProjects ? dashboard.attention.ending_projects ?? [] : []

  const kpis = [
    showEmployees && { key: 'employees', label: t('report.dashboard.activeEmployeesLabel'), value: stats.active_employees, icon: <PeopleIcon aria-hidden style={{ fontSize: 20 }} />, delta: lastChange(trendData), to: '/employees' },
    showProjects && { key: 'projects', label: t('report.dashboard.activeProjects'), value: stats.active_projects, icon: <FolderIcon aria-hidden style={{ fontSize: 20 }} />, delta: lastChange(projectTrend?.data), to: '/projects' },
    showProjects && { key: 'clients', label: t('report.dashboard.clients'), value: stats.total_clients, icon: <ClientIcon aria-hidden style={{ fontSize: 20 }} />, delta: undefined, to: '/projects/clients' },
    showHr && { key: 'positions', label: t('report.dashboard.openPositions'), value: stats.open_positions, icon: <WorkIcon aria-hidden style={{ fontSize: 20 }} />, delta: undefined, to: '/hr/jobs' },
  ].filter((k): k is Exclude<typeof k, false> => k !== false)

  const today = new Date().toLocaleDateString(i18n.language, { year: 'numeric', month: 'long', day: 'numeric', weekday: 'long' })
  const pendingOnboardCount = (dashboard.recruitment_pipeline ?? []).find((d) => d.status === '待入职')?.count ?? 0
  const idleOrUnderCount = (stats.allocation_idle ?? 0) + (stats.allocation_under ?? 0)
  const workbenchActions = [
    showHr && {
      key: 'wb-onboard',
      title: t('workbench.pendingOnboard'),
      desc: t('workbench.pendingOnboardDesc'),
      badge: `${pendingOnboardCount}`,
      color: 'primary' as const,
      icon: <OnboardIcon aria-hidden style={{ fontSize: 20, color: palette.primary.main }} />,
      to: '/hr/onboarding',
    },
    showAllocation && {
      key: 'wb-idle',
      title: t('workbench.idleEmployees'),
      desc: t('workbench.idleEmployeesDesc'),
      badge: `${idleOrUnderCount}`,
      color: 'info' as const,
      icon: <IdleIcon aria-hidden style={{ fontSize: 20, color: palette.info.main }} />,
      to: '/allocation?state=under',
    },
    showAssets && {
      key: 'wb-assets',
      title: t('workbench.inStockAssets'),
      desc: t('workbench.inStockAssetsDesc'),
      badge: `${inStockAssetsCount}`,
      color: 'success' as const,
      icon: <DevicesIcon aria-hidden style={{ fontSize: 20, color: palette.success.main }} />,
      to: '/assets/list',
    },
    showTools && {
      key: 'wb-invoice',
      title: t('projectLink.invoiceSection'),
      desc: t('projectLink.importFromProject'),
      badge: '',
      color: 'secondary' as const,
      icon: <InvoiceIcon aria-hidden style={{ fontSize: 20, color: palette.secondary.main }} />,
      to: '/tools/invoice',
    },
  ].filter((x): x is Exclude<typeof x, false> => x !== false)

  const hasBlocks = hasAttention || kpis.length > 0 || workbenchActions.length > 0

  return (
    <Box>
      <Box sx={{ mb: 3 }}>
        <Text variant="h2" component="h1" sx={{ mb: 0.5, display: 'block' }}>
          {t('report.dashboard.greeting', { name: user?.name ?? '' })}
        </Text>
        <Text variant="body2" color="text.secondary">{today}</Text>
      </Box>

      {!hasBlocks && <Alert type="info" showIcon title={t('report.dashboard.nothingForYou')} />}

      {hasAttention && (
        <Box sx={{ mb: 2 }}>
          <DashboardAttention items={attention} />
        </Box>
      )}

      {kpis.length > 0 && (
        <Box sx={{ display: 'grid', gridTemplateColumns: kpiColumns(kpis.length), gap: 2, mb: 2 }}>
          {kpis.map((k) => (
            <DashboardKpiCard key={k.key} label={k.label} value={k.value} icon={k.icon} delta={k.delta} onOpen={() => navigate(k.to)} />
          ))}
        </Box>
      )}

      {workbenchActions.length > 0 && (
        <Box sx={mergeSx(CARD, { mb: 2 })}>
          <Box sx={{ display: 'flex', alignItems: 'baseline', justifyContent: 'space-between', mb: 1.5, flexWrap: 'wrap', gap: 1 }}>
            <Text variant="subtitle2" sx={{ fontWeight: 600 }}>
              {t('workbench.title')}
            </Text>
            <Text variant="caption" color="text.secondary">
              {t('workbench.subtitle')}
            </Text>
          </Box>
          <Box sx={{ display: 'grid', gridTemplateColumns: workbenchColumns(workbenchActions.length), gap: 1.5 }}>
            {workbenchActions.map((item) => (
              <Box
                key={item.key}
                sx={{
                  p: 1.5,
                  borderRadius: 1.5,
                  border: '1px solid',
                  borderColor: 'divider',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  gap: 1.5,
                  bgcolor: 'grey.50',
                }}
              >
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5, minWidth: 0 }}>
                  {item.icon}
                  <Box sx={{ minWidth: 0 }}>
                    <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
                      <Text variant="body2" sx={{ fontWeight: 600 }} noWrap>
                        {item.title}
                      </Text>
                      {item.badge !== '' && (
                        <Tag color={WORKBENCH_TAG_COLOR[item.color]} style={{ height: 20, fontSize: '0.72rem', lineHeight: '18px', marginInlineEnd: 0 }}>
                          {item.badge}
                        </Tag>
                      )}
                    </Box>
                    <Text variant="caption" color="text.secondary" noWrap component="div">
                      {item.desc}
                    </Text>
                  </Box>
                </Box>
                <Button size="small" onClick={() => navigate(item.to)} style={{ flexShrink: 0 }}>
                  {t('workbench.goHandle')}
                </Button>
              </Box>
            ))}
          </Box>
        </Box>
      )}

      {endingProjects.length > 0 && (
        <Box data-testid="dashboard-expiring" sx={mergeSx(CARD, { mb: 2 })}>
          <Text variant="subtitle2" sx={{ fontWeight: 600, mb: 1 }}>{t('report.dashboard.attention.projectsEnding')}</Text>
          <Box sx={{ display: 'flex', flexDirection: 'column' }}>
            {endingProjects.map((p) => (
              <Box key={p.id} component="button" type="button" onClick={() => navigate('/projects')} sx={ENDING_ROW}>
                <Text variant="body1">{p.name}</Text>
                <Text variant="body2" color="text.secondary" sx={{ fontVariantNumeric: 'tabular-nums' }}>{p.estimated_end_date}</Text>
              </Box>
            ))}
          </Box>
        </Box>
      )}

      {showEmployees && (
        <Box
          data-testid="structure-grid"
          sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', lg: 'minmax(0, 1fr) minmax(0, 1fr)' }, alignItems: 'start', gap: 2 }}
        >
          {/* two charts to a row once there is room for one beside the other: at 900px a column is barely 300px
              wide, which leaves a ring no room for the names beside it and squeezes the labels of a bar chart */}
          {/* the four charts take one height, so their cards end together and the two rings, which are as tall as
              their card has room for, come out the same size */}
          <ChartCard title={t('report.chart.unitStructure')}>
            <StackedBarChart
              categories={units.map((u) => u.name)}
              series={[
                { label: t('report.chart.busy'), values: units.map((u) => u.busy), color: palette.primary.main },
                { label: t('report.chart.idle'), values: units.map((u) => u.idle), color: palette.warning.main },
                { label: t('report.chart.other'), values: units.map((u) => u.other), color: palette.grey[400] },
              ]}
            />
          </ChartCard>
          {showProjects && (
            <ChartCard
              title={t('report.chart.clientShare')}
              hint={clientTotal > 0 ? t('report.chart.clientShareTop', { n: LEAD_CLIENTS, pct: Math.round((clientLead / clientTotal) * 100) }) : undefined}
            >
              {/* the ring is as tall as the stacked chart beside it, so the two cards of the row end together */}
              <DonutChart
                data={clientData}
                height={CHART_HEIGHT}
                valueLabel={(v) => v.toFixed(1)}
                centerCaption={t('report.chart.totalFte')}
              />
            </ChartCard>
          )}
          <ChartCard title={t('report.chart.positionStructure')}>
            <CategoryBarChart data={positionData} height={CHART_HEIGHT} horizontal valueLabel={(v) => String(v)} />
          </ChartCard>
          <ChartCard title={t('report.chart.levelStructure')}>
            <DonutChart data={levelData} height={CHART_HEIGHT} valueLabel={(v) => String(v)} centerCaption={t('report.chart.totalPeople')} />
          </ChartCard>
        </Box>
      )}
    </Box>
  )
}
