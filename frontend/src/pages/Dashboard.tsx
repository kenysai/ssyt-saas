import { Card, CardContent, Typography, Box, Grid, LinearProgress, CircularProgress } from '@mui/material'
import { People as PeopleIcon, Folder as FolderIcon, Business as BusinessIcon, Work as WorkIcon } from '@mui/icons-material'
import { useQuery } from '@tanstack/react-query'
import { employeeApi } from '@/modules/employee/api'
import { projectApi } from '@/modules/project/api'
import { departmentApi } from '@/modules/organization/api'
import { jobApi } from '@/modules/hr/api'

interface StatCardProps {
  title: string
  value: number
  icon: React.ReactNode
  subtitle?: string
  progress?: number
  progressColor?: 'primary' | 'secondary' | 'error' | 'warning' | 'info' | 'success'
}

function StatCard({ title, value, icon, subtitle, progress, progressColor = 'primary' }: StatCardProps) {
  return (
    <Card>
      <CardContent>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 1 }}>
          <Box sx={{ color: 'primary.main' }}>{icon}</Box>
          <Typography variant="h6">{value}</Typography>
        </Box>
        <Typography variant="body2" color="text.secondary">
          {title}
        </Typography>
        {progress !== undefined && (
          <Box sx={{ mt: 1 }}>
            <LinearProgress
              variant="determinate"
              value={progress}
              color={progressColor}
              sx={{ mb: 0.5 }}
            />
            <Typography variant="caption" color="text.secondary">
              {subtitle}
            </Typography>
          </Box>
        )}
      </CardContent>
    </Card>
  )
}

export function Dashboard() {
  const { data: employeeData, isLoading: empLoading } = useQuery({
    queryKey: ['dashboard-employees'],
    queryFn: () => employeeApi.list({ page_size: 1 }),
  })

  const { data: projectData, isLoading: projLoading } = useQuery({
    queryKey: ['dashboard-projects'],
    queryFn: () => projectApi.list({ page_size: 1 }),
  })

  const { data: deptData, isLoading: deptLoading } = useQuery({
    queryKey: ['dashboard-departments'],
    queryFn: () => departmentApi.list({ page_size: 1 }),
  })

  const { data: jobData, isLoading: jobLoading } = useQuery({
    queryKey: ['dashboard-jobs'],
    queryFn: () => jobApi.list({ status: 'open', page_size: 1 }),
  })

  const { data: activeProjectData } = useQuery({
    queryKey: ['dashboard-active-projects'],
    queryFn: () => projectApi.list({ status: 'active', page_size: 1 }),
  })

  const { data: activeEmployeeData } = useQuery({
    queryKey: ['dashboard-active-employees'],
    queryFn: () => employeeApi.list({ status: 'active', page_size: 1 }),
  })

  const totalEmployees = employeeData?.success ? employeeData.data.total : 0
  const activeEmployees = activeEmployeeData?.success ? activeEmployeeData.data.total : 0
  const totalProjects = projectData?.success ? projectData.data.total : 0
  const activeProjects = activeProjectData?.success ? activeProjectData.data.total : 0
  const totalDepts = deptData?.success ? deptData.data.total : 0
  const openJobs = jobData?.success ? jobData.data.total : 0

  const isLoading = empLoading || projLoading || deptLoading || jobLoading

  if (isLoading) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', alignItems: 'center', minHeight: 400 }}>
        <CircularProgress />
      </Box>
    )
  }

  return (
    <Box>
      <Typography variant="h5" sx={{ mb: 3 }}>
        Dashboard
      </Typography>

      <Grid container spacing={3}>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <StatCard
            title="员工总数"
            value={totalEmployees}
            icon={<PeopleIcon />}
            progress={totalEmployees > 0 ? Math.round((activeEmployees / totalEmployees) * 100) : 0}
            subtitle={`${activeEmployees} 在职`}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <StatCard
            title="项目总数"
            value={totalProjects}
            icon={<FolderIcon />}
            progress={totalProjects > 0 ? Math.round((activeProjects / totalProjects) * 100) : 0}
            progressColor="success"
            subtitle={`${activeProjects} 进行中`}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <StatCard title="部门数量" value={totalDepts} icon={<BusinessIcon />} />
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <StatCard title="开放职位" value={openJobs} icon={<WorkIcon />} />
        </Grid>
      </Grid>

      <Card sx={{ mt: 3 }}>
        <CardContent>
          <Typography variant="h6" sx={{ mb: 2 }}>
            快速概览
          </Typography>
          <Grid container spacing={3}>
            <Grid size={{ xs: 12, md: 6 }}>
              <Card variant="outlined">
                <CardContent>
                  <Typography variant="subtitle2" color="text.secondary" gutterBottom>
                    员工状态
                  </Typography>
                  <Typography variant="h4">
                    {totalEmployees > 0 ? Math.round((activeEmployees / totalEmployees) * 100) : 0}%
                  </Typography>
                  <Typography variant="body2" color="text.secondary">
                    在职率
                  </Typography>
                </CardContent>
              </Card>
            </Grid>
            <Grid size={{ xs: 12, md: 6 }}>
              <Card variant="outlined">
                <CardContent>
                  <Typography variant="subtitle2" color="text.secondary" gutterBottom>
                    项目状态
                  </Typography>
                  <Typography variant="h4">
                    {totalProjects > 0 ? Math.round((activeProjects / totalProjects) * 100) : 0}%
                  </Typography>
                  <Typography variant="body2" color="text.secondary">
                    活跃率
                  </Typography>
                </CardContent>
              </Card>
            </Grid>
          </Grid>
        </CardContent>
      </Card>
    </Box>
  )
}
