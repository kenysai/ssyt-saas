import { Card, CardContent, Typography, Box, Grid, CircularProgress, Alert, alpha, useTheme } from '@mui/material'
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
import { reportApi } from '@/modules/report/api'
import { statusLabel } from '@/modules/recruit/utils'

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
  color: 'primary' | 'success' | 'warning' | 'error'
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
              bgcolor: (theme) => alpha(theme.palette[color].main, 0.1),
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              flexShrink: 0,
              color: `${color}.main`,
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
              <Typography variant="caption" sx={{ color: `${color}.main`, fontWeight: 500, mt: 0.5, display: 'block' }}>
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
  const theme = useTheme()

  const currentMonth = () => {
    const now = new Date()
    return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
  }
  const monthsAgo = (n: number) => {
    const d = new Date()
    d.setMonth(d.getMonth() - n)
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`
  }

  const { data: dashboard, isLoading, isError } = useQuery({
    queryKey: ['reports', 'dashboard'],
    queryFn: reportApi.dashboard,
  })

  const { data: trend } = useQuery({
    queryKey: ['reports', 'monthly-trend', 'active_employees'],
    queryFn: () => reportApi.monthlyTrend({
      metric: 'active_employees',
      start_month: monthsAgo(5),
      end_month: currentMonth(),
    }),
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

  const projectStatusData = (dashboard.project_status_distribution ?? []).map((d) => ({
    label: t(`project.status.${d.status === 'on_hold' ? 'onHold' : d.status}`, { defaultValue: d.status }),
    value: d.count,
  }))

  const pipelineData = (dashboard.recruitment_pipeline ?? []).map((d) => ({
    name: statusLabel(t, d.status),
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
            color="primary"
            icon={<PeopleIcon fontSize="small" />}
          />
        </Grid>
        <Grid size={{ xs: 6, sm: 3 }}>
          <StatCard
            label={t('report.dashboard.activeProjects')}
            value={stats.active_projects}
            subLabel={t('report.dashboard.activeProjectsCount', { count: stats.total_projects })}
            color="success"
            icon={<FolderIcon fontSize="small" />}
          />
        </Grid>
        <Grid size={{ xs: 6, sm: 3 }}>
          <StatCard
            label={t('report.dashboard.openPositions')}
            value={stats.open_positions}
            color="warning"
            icon={<WorkIcon fontSize="small" />}
          />
        </Grid>
        <Grid size={{ xs: 6, sm: 3 }}>
          <StatCard
            label={t('report.dashboard.allocationIssues')}
            value={stats.allocation_issues}
            color="error"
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
            <CategoryBarChart data={pipelineData} horizontal color={theme.palette.secondary.main} />
          </ChartCard>
        </Grid>
      </Grid>
    </Box>
  )
}
