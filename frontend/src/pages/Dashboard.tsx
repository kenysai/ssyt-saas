import { Card, CardContent, Typography, Box, Grid, CircularProgress, Alert } from '@mui/material'
import {
  People as PeopleIcon,
  Folder as FolderIcon,
  Work as WorkIcon,
  Warning as WarningIcon,
} from '@mui/icons-material'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { TrendLineChart } from '@/modules/report/components/charts/TrendLineChart'
import { StatusPieChart } from '@/modules/report/components/charts/StatusPieChart'
import { CategoryBarChart } from '@/modules/report/components/charts/CategoryBarChart'

const REPORT_API = '/api'

interface DashboardStats {
  total_employees: number
  active_employees: number
  total_projects: number
  active_projects: number
  total_clients: number
  open_positions: number
  pending_approvals: number
  allocation_issues: number
}

interface DashboardData {
  stats: DashboardStats
  allocation_summary: { name: string; employee_count: number; avg_allocation: number }[]
  project_status_distribution: { status: string; count: number }[]
  recruitment_pipeline: { status: string; count: number }[]
}

interface TrendResponse {
  data: { month: string; value: number }[]
}

function StatCard({
  label,
  value,
  subLabel,
  color,
  icon,
}: {
  label: string
  value: number
  subLabel?: string
  color: string
  icon: React.ReactNode
}) {
  return (
    <Card>
      <CardContent>
        <Box sx={{ display: 'flex', alignItems: 'flex-start', gap: 1.5 }}>
          <Box
            sx={{
              width: 40,
              height: 40,
              borderRadius: '10px',
              bgcolor: `${color}20`,
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              flexShrink: 0,
              color,
            }}
          >
            {icon}
          </Box>
          <Box sx={{ flex: 1, minWidth: 0 }}>
            <Typography variant="h5" sx={{ fontWeight: 700, lineHeight: 1 }}>
              {value}
            </Typography>
            <Typography variant="body2" color="text.secondary" sx={{ mt: 0.25 }}>
              {label}
            </Typography>
            {subLabel && (
              <Typography variant="caption" sx={{ color, fontWeight: 500, mt: 0.5, display: 'block' }}>
                {subLabel}
              </Typography>
            )}
          </Box>
        </Box>
      </CardContent>
    </Card>
  )
}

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

export function Dashboard() {
  const { t } = useTranslation()

  const currentMonth = () => {
    const now = new Date()
    return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
  }
  const monthsAgo = (n: number) => {
    const d = new Date()
    d.setMonth(d.getMonth() - n)
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`
  }

  const { data: dashboard, isLoading, isError } = useQuery<DashboardData>({
    queryKey: ['report-dashboard'],
    queryFn: async () => {
      const r = await fetch(`${REPORT_API}/reports/dashboard`)
      if (!r.ok) throw new Error('dashboard fetch failed')
      return r.json()
    },
  })

  const { data: trend } = useQuery<TrendResponse>({
    queryKey: ['report-trend', 'active_employees'],
    queryFn: async () => {
      const url = new URL(`${REPORT_API}/reports/monthly-trend`, window.location.origin)
      url.searchParams.append('metric', 'active_employees')
      url.searchParams.append('start_month', monthsAgo(5))
      url.searchParams.append('end_month', currentMonth())
      const r = await fetch(url.toString())
      if (!r.ok) throw new Error('trend fetch failed')
      return r.json()
    },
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
        <Typography variant="h5" sx={{ mb: 3 }}>Dashboard</Typography>
        <Alert severity="warning">{t('report.dashboard.serviceAlert', { url: REPORT_API })}</Alert>
      </Box>
    )
  }

  const stats = dashboard.stats

  const projectStatusData = (dashboard.project_status_distribution ?? []).map((d) => ({
    label: t(`project.status.${d.status === 'on_hold' ? 'onHold' : d.status}`, { defaultValue: d.status }),
    value: d.count,
  }))

  const pipelineData = (dashboard.recruitment_pipeline ?? []).map((d) => ({
    name: t(`hr.candidate.status.${d.status}`, { defaultValue: d.status }),
    value: d.count,
  }))

  const deptData = (dashboard.allocation_summary ?? []).map((d) => ({
    name: d.name,
    value: d.employee_count,
  }))

  const trendData = trend?.data ?? []

  return (
    <Box sx={{ p: 2 }}>
      <Typography variant="h5" sx={{ mb: 3 }}>
        {t('report.dashboard.overview')}
      </Typography>

      {/* KPI row */}
      <Grid container spacing={2} sx={{ mb: 2 }}>
        <Grid size={{ xs: 6, sm: 3 }}>
          <StatCard
            label={t('report.dashboard.totalEmployees')}
            value={stats.total_employees}
            subLabel={t('report.dashboard.activeEmployees', { count: stats.active_employees })}
            color="#4F46E5"
            icon={<PeopleIcon fontSize="small" />}
          />
        </Grid>
        <Grid size={{ xs: 6, sm: 3 }}>
          <StatCard
            label={t('report.dashboard.activeProjects')}
            value={stats.active_projects}
            subLabel={t('report.dashboard.activeProjectsCount', { count: stats.total_projects })}
            color="#10B981"
            icon={<FolderIcon fontSize="small" />}
          />
        </Grid>
        <Grid size={{ xs: 6, sm: 3 }}>
          <StatCard
            label={t('report.dashboard.openPositions')}
            value={stats.open_positions}
            color="#F59E0B"
            icon={<WorkIcon fontSize="small" />}
          />
        </Grid>
        <Grid size={{ xs: 6, sm: 3 }}>
          <StatCard
            label={t('report.dashboard.allocationIssues')}
            value={stats.allocation_issues}
            color="#EF4444"
            icon={<WarningIcon fontSize="small" />}
          />
        </Grid>
      </Grid>

      {/* Trend + project status */}
      <Grid container spacing={2} sx={{ mb: 2 }}>
        <Grid size={{ xs: 12, md: 7 }}>
          <ChartCard title={t('report.chart.employeeTrend')}>
            <TrendLineChart data={trendData} />
          </ChartCard>
        </Grid>
        <Grid size={{ xs: 12, md: 5 }}>
          <ChartCard title={t('report.chart.projectStatus')}>
            <StatusPieChart data={projectStatusData} />
          </ChartCard>
        </Grid>
      </Grid>

      {/* Department + recruitment funnel */}
      <Grid container spacing={2}>
        <Grid size={{ xs: 12, md: 6 }}>
          <ChartCard title={t('report.chart.deptHeadcount')}>
            <CategoryBarChart data={deptData} />
          </ChartCard>
        </Grid>
        <Grid size={{ xs: 12, md: 6 }}>
          <ChartCard title={t('report.chart.recruitmentPipeline')}>
            <CategoryBarChart data={pipelineData} horizontal color="#7C3AED" />
          </ChartCard>
        </Grid>
      </Grid>
    </Box>
  )
}
