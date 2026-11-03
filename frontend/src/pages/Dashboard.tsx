import { Alert, Box, Button, Card, CardContent, Chip, CircularProgress, Grid, List, ListItemButton, ListItemText, Typography, useTheme } from '@mui/material'
import {
  Business as ClientIcon,
  Devices as DevicesIcon,
  Folder as FolderIcon,
  HowToReg as OnboardIcon,
  People as PeopleIcon,
  PersonSearch as IdleIcon,
  ReceiptLong as InvoiceIcon,
  Work as WorkIcon,
} from '@mui/icons-material'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router-dom'
import { CategoryBarChart } from '@/modules/report/components/charts/CategoryBarChart'
import { StackedBarChart } from '@/modules/report/components/charts/StackedBarChart'
import { DashboardAttention, type AttentionItem } from '@/modules/report/components/DashboardAttention'
import { DashboardKpiCard } from '@/modules/report/components/DashboardKpiCard'
import { reportApi } from '@/modules/report/api'
import { assetApi } from '@/modules/asset/api'
import { dataOf } from '@/modules/recruit_report/hooks'
import { recruitReportApi } from '@/modules/recruit_report/api'
import { useAuthStore } from '@/store/authStore'

function ChartCard({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <Card sx={{ height: '100%' }}>
      <CardContent>
        <Typography variant="subtitle2" sx={{ fontWeight: 600, mb: 1.5 }}>
          {title}
        </Typography>
        {children}
      </CardContent>
    </Card>
  )
}

const POSITION_TOP = 6
const CLIENT_TOP = 5
const LEAD_CLIENTS = 2 // the two biggest clients: how much of the effort rests on them

// The largest `top` entries, and everything after them added up as one more (not when it is only one more).
function topWithOther(items: { name: string; value: number }[], top: number, otherLabel: string) {
  if (items.length <= top + 1) return items
  const rest = items.slice(top).reduce((n, d) => n + d.value, 0)
  return [...items.slice(0, top), { name: otherLabel, value: Math.round(rest * 100) / 100 }]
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

// The home page. What to act on first, then the headline figures, then the charts; each block shows only to someone
// who has the menu of the module it comes from (the figures are company-wide: the server does not scope them yet).
export function Dashboard() {
  const { t, i18n } = useTranslation()
  const theme = useTheme()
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
      <Box sx={{ display: 'flex', justifyContent: 'center', alignItems: 'center', minHeight: 400 }}>
        <CircularProgress />
      </Box>
    )
  }

  if (isError || !dashboard) {
    return (
      <Box>
        <Typography variant="h5" sx={{ mb: 3 }}>{t('nav.dashboard')}</Typography>
        <Alert severity="warning">{t('report.dashboard.loadError')}</Alert>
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
  const units = dashboard.unit_structure ?? []
  const clientData = topWithOther(
    (dashboard.client_share ?? []).map((d) => ({ name: d.name, value: d.fte })),
    CLIENT_TOP,
    t('report.chart.other_group'),
  )
  const clientTotal = (dashboard.client_share ?? []).reduce((n, d) => n + d.fte, 0)
  const clientLead = (dashboard.client_share ?? []).slice(0, LEAD_CLIENTS).reduce((n, d) => n + d.fte, 0)
  const endingProjects = showProjects ? dashboard.attention.ending_projects ?? [] : []

  const kpis = [
    showEmployees && { key: 'employees', label: t('report.dashboard.activeEmployeesLabel'), value: stats.active_employees, icon: <PeopleIcon fontSize="small" />, delta: lastChange(trendData), to: '/employees' },
    showProjects && { key: 'projects', label: t('report.dashboard.activeProjects'), value: stats.active_projects, icon: <FolderIcon fontSize="small" />, delta: lastChange(projectTrend?.data), to: '/projects' },
    showProjects && { key: 'clients', label: t('report.dashboard.clients'), value: stats.total_clients, icon: <ClientIcon fontSize="small" />, delta: undefined, to: '/projects/clients' },
    showHr && { key: 'positions', label: t('report.dashboard.openPositions'), value: stats.open_positions, icon: <WorkIcon fontSize="small" />, delta: undefined, to: '/hr/jobs' },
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
      icon: <OnboardIcon fontSize="small" color="primary" />,
      to: '/hr/onboarding',
    },
    showAllocation && {
      key: 'wb-idle',
      title: t('workbench.idleEmployees'),
      desc: t('workbench.idleEmployeesDesc'),
      badge: `${idleOrUnderCount}`,
      color: 'info' as const,
      icon: <IdleIcon fontSize="small" color="info" />,
      to: '/allocation?state=under',
    },
    showAssets && {
      key: 'wb-assets',
      title: t('workbench.inStockAssets'),
      desc: t('workbench.inStockAssetsDesc'),
      badge: `${inStockAssetsCount}`,
      color: 'success' as const,
      icon: <DevicesIcon fontSize="small" color="success" />,
      to: '/assets/list',
    },
    showTools && {
      key: 'wb-invoice',
      title: t('projectLink.invoiceSection'),
      desc: t('projectLink.importFromProject'),
      badge: '',
      color: 'secondary' as const,
      icon: <InvoiceIcon fontSize="small" color="secondary" />,
      to: '/tools/invoice',
    },
  ].filter((x): x is Exclude<typeof x, false> => x !== false)

  const hasBlocks = hasAttention || kpis.length > 0 || workbenchActions.length > 0

  return (
    <Box>
      <Box sx={{ mb: 3 }}>
        <Typography variant="h5">{t('report.dashboard.greeting', { name: user?.name ?? '' })}</Typography>
        <Typography variant="body2" color="text.secondary">{today}</Typography>
      </Box>

      {!hasBlocks && <Alert severity="info">{t('report.dashboard.nothingForYou')}</Alert>}

      {hasAttention && (
        <Box sx={{ mb: 2 }}>
          <DashboardAttention items={attention} />
        </Box>
      )}

      {kpis.length > 0 && (
        <Grid container spacing={2} sx={{ mb: 2 }}>
          {kpis.map((k) => (
            <Grid key={k.key} size={{ xs: 6, md: 12 / kpis.length }}>
              <DashboardKpiCard label={k.label} value={k.value} icon={k.icon} delta={k.delta} onOpen={() => navigate(k.to)} />
            </Grid>
          ))}
        </Grid>
      )}

      {workbenchActions.length > 0 && (
        <Card sx={{ mb: 2 }}>
          <CardContent sx={{ py: 2, '&:last-child': { pb: 2 } }}>
            <Box sx={{ display: 'flex', alignItems: 'baseline', justifyContent: 'space-between', mb: 1.5, flexWrap: 'wrap', gap: 1 }}>
              <Typography variant="subtitle2" sx={{ fontWeight: 600 }}>
                {t('workbench.title')}
              </Typography>
              <Typography variant="caption" color="text.secondary">
                {t('workbench.subtitle')}
              </Typography>
            </Box>
            <Grid container spacing={1.5}>
              {workbenchActions.map((item) => (
                <Grid key={item.key} size={{ xs: 12, sm: 6, md: Math.max(3, Math.floor(12 / workbenchActions.length)) }}>
                  <Box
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
                    <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.25, minWidth: 0 }}>
                      {item.icon}
                      <Box sx={{ minWidth: 0 }}>
                        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
                          <Typography variant="body2" sx={{ fontWeight: 600 }} noWrap>
                            {item.title}
                          </Typography>
                          {item.badge !== '' && (
                            <Chip size="small" color={item.color} label={item.badge} sx={{ height: 20, fontSize: '0.72rem' }} />
                          )}
                        </Box>
                        <Typography variant="caption" color="text.secondary" noWrap component="div">
                          {item.desc}
                        </Typography>
                      </Box>
                    </Box>
                    <Button size="small" variant="outlined" onClick={() => navigate(item.to)} sx={{ flexShrink: 0 }}>
                      {t('workbench.goHandle')}
                    </Button>
                  </Box>
                </Grid>
              ))}
            </Grid>
          </CardContent>
        </Card>
      )}

      {endingProjects.length > 0 && (
        <Card sx={{ mb: 2 }}>
          <CardContent>
            <Typography variant="subtitle2" sx={{ fontWeight: 600, mb: 1 }}>{t('report.dashboard.attention.projectsEnding')}</Typography>
            <List disablePadding>
              {endingProjects.map((p) => (
                <ListItemButton key={p.id} onClick={() => navigate('/projects')} sx={{ borderRadius: 2, px: 1 }}>
                  <ListItemText primary={p.name} />
                  <Typography variant="body2" color="text.secondary" sx={{ fontVariantNumeric: 'tabular-nums' }}>{p.estimated_end_date}</Typography>
                </ListItemButton>
              ))}
            </List>
          </CardContent>
        </Card>
      )}

      {showEmployees && (
        <Grid container spacing={2}>
          <Grid size={{ xs: 12, md: 6 }}>
            <ChartCard title={t('report.chart.unitStructure')}>
              <StackedBarChart
                categories={units.map((u) => u.name || t('report.chart.noUnit'))}
                series={[
                  { label: t('report.chart.busy'), values: units.map((u) => u.busy), color: theme.palette.primary.main },
                  { label: t('report.chart.idle'), values: units.map((u) => u.idle), color: theme.palette.warning.main },
                  { label: t('report.chart.other'), values: units.map((u) => u.other), color: theme.palette.grey[400] },
                ]}
              />
            </ChartCard>
          </Grid>
          {showProjects && (
            <Grid size={{ xs: 12, md: 6 }}>
              <ChartCard title={t('report.chart.clientShare')}>
                {clientTotal > 0 && (
                  <Typography variant="caption" color="text.secondary" component="div" sx={{ mb: 0.5 }}>
                    {t('report.chart.clientShareTop', { n: LEAD_CLIENTS, pct: Math.round((clientLead / clientTotal) * 100) })}
                  </Typography>
                )}
                <CategoryBarChart data={clientData} horizontal color={theme.palette.secondary.main} />
              </ChartCard>
            </Grid>
          )}
          <Grid size={{ xs: 12, md: 6 }}>
            <ChartCard title={t('report.chart.positionStructure')}>
              <CategoryBarChart data={positionData} horizontal />
            </ChartCard>
          </Grid>
          <Grid size={{ xs: 12, md: 6 }}>
            <ChartCard title={t('report.chart.levelStructure')}>
              <CategoryBarChart data={levelData} horizontal />
            </ChartCard>
          </Grid>
        </Grid>
      )}
    </Box>
  )
}
