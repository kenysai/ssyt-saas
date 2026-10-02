import { useState, useEffect } from 'react'
import {
  Box,
  Card,
  CardContent,
  CircularProgress,
  Grid,
  Typography,
  Alert,
  Divider,
} from '@mui/material'
import {
  People as PeopleIcon,
  Folder as FolderIcon,
  Work as WorkIcon,
  Warning as WarningIcon,
} from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import { reportApi } from '../api'

// Shown in the service-unavailable hint; requests go through reportApi.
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
}

function StatCard({
  label,
  value,
  color,
  icon,
}: {
  label: string
  value: number
  color: string
  icon: React.ReactNode
}) {
  return (
    <Card>
      <CardContent>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5 }}>
          <Box
            sx={{
              width: 40,
              height: 40,
              borderRadius: '10px',
              bgcolor: `${color}18`,
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              flexShrink: 0,
              color,
            }}
          >
            {icon}
          </Box>
          <Box>
            <Typography variant="h5" sx={{ fontWeight: 700, lineHeight: 1 }}>
              {value}
            </Typography>
            <Typography variant="body2" color="text.secondary" sx={{ mt: 0.25 }}>
              {label}
            </Typography>
          </Box>
        </Box>
      </CardContent>
    </Card>
  )
}

export function ReportDashboardPage() {
  const { t } = useTranslation()
  const [dashboard, setDashboard] = useState<DashboardData | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(false)

  useEffect(() => {
    setLoading(true)
    reportApi
      .get<DashboardData>('/dashboard')
      .then((data) => {
        setDashboard(data)
        setError(false)
      })
      .catch(() => setError(true))
      .finally(() => setLoading(false))
  }, [])

  return (
    <Box sx={{ p: 2 }}>
      {loading && (
        <Box sx={{ display: 'flex', justifyContent: 'center', alignItems: 'center', minHeight: 200 }}>
          <CircularProgress />
        </Box>
      )}

      {!loading && error && (
        <Alert severity="warning" sx={{ mb: 2 }}>
          {t('report.dashboard.serviceAlert', { url: REPORT_API })}
        </Alert>
      )}

      {!loading && !error && dashboard && (
        <>
          <Grid container spacing={2} sx={{ mb: 3 }}>
            <Grid size={{ xs: 6, sm: 3 }}>
              <StatCard
                label={t('report.dashboard.totalEmployees')}
                value={dashboard.stats?.total_employees ?? 0}
                color="#2563EB"
                icon={<PeopleIcon fontSize="small" />}
              />
            </Grid>
            <Grid size={{ xs: 6, sm: 3 }}>
              <StatCard
                label={t('report.dashboard.activeProjects')}
                value={dashboard.stats?.active_projects ?? 0}
                color="#16A34A"
                icon={<FolderIcon fontSize="small" />}
              />
            </Grid>
            <Grid size={{ xs: 6, sm: 3 }}>
              <StatCard
                label={t('report.dashboard.openPositions')}
                value={dashboard.stats?.open_positions ?? 0}
                color="#D97706"
                icon={<WorkIcon fontSize="small" />}
              />
            </Grid>
            <Grid size={{ xs: 6, sm: 3 }}>
              <StatCard
                label={t('report.dashboard.allocationIssues')}
                value={dashboard.stats?.allocation_issues ?? 0}
                color="#DC2626"
                icon={<WarningIcon fontSize="small" />}
              />
            </Grid>
          </Grid>

          <Divider sx={{ mb: 3 }} />

          <Alert severity="info" variant="outlined">
            {t('report.dashboard.serviceInfo', { url: REPORT_API })}
          </Alert>
        </>
      )}
    </Box>
  )
}
