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

const REPORT_API = 'http://localhost:8001'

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
  const [dashboard, setDashboard] = useState<DashboardData | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(false)

  useEffect(() => {
    setLoading(true)
    fetch(`${REPORT_API}/reports/dashboard`)
      .then((r) => (r.ok ? r.json() : Promise.reject()))
      .then((data) => {
        setDashboard(data)
        setError(false)
      })
      .catch(() => setError(true))
      .finally(() => setLoading(false))
  }, [])

  return (
    <Box>
      {loading && (
        <Box sx={{ display: 'flex', justifyContent: 'center', alignItems: 'center', minHeight: 200 }}>
          <CircularProgress />
        </Box>
      )}

      {!loading && error && (
        <Alert severity="warning" sx={{ mb: 2 }}>
          无法连接报表服务 ({REPORT_API})，请确保已启动 (make reporting)
        </Alert>
      )}

      {!loading && !error && dashboard && (
        <>
          <Grid container spacing={2} sx={{ mb: 3 }}>
            <Grid size={{ xs: 6, sm: 3 }}>
              <StatCard
                label="员工总数"
                value={dashboard.stats?.total_employees ?? 0}
                color="#2563EB"
                icon={<PeopleIcon fontSize="small" />}
              />
            </Grid>
            <Grid size={{ xs: 6, sm: 3 }}>
              <StatCard
                label="活跃项目"
                value={dashboard.stats?.active_projects ?? 0}
                color="#16A34A"
                icon={<FolderIcon fontSize="small" />}
              />
            </Grid>
            <Grid size={{ xs: 6, sm: 3 }}>
              <StatCard
                label="招聘职位"
                value={dashboard.stats?.open_positions ?? 0}
                color="#D97706"
                icon={<WorkIcon fontSize="small" />}
              />
            </Grid>
            <Grid size={{ xs: 6, sm: 3 }}>
              <StatCard
                label="分配异常"
                value={dashboard.stats?.allocation_issues ?? 0}
                color="#DC2626"
                icon={<WarningIcon fontSize="small" />}
              />
            </Grid>
          </Grid>

          <Divider sx={{ mb: 3 }} />

          <Alert severity="info" variant="outlined">
            报表服务运行在 {REPORT_API}，详细报表请从左侧菜单选择具体报表类型
          </Alert>
        </>
      )}
    </Box>
  )
}
