import { Box, Card, CardContent, CircularProgress, Grid, Typography, Chip } from '@mui/material'
import { Work as WorkIcon, People as PeopleIcon } from '@mui/icons-material'
import { useQuery } from '@tanstack/react-query'
import { jobApi, candidateApi } from '../api'

const jobStatusText: Record<string, string> = {
  open: '招募中',
  in_progress: '进行中',
  closed: '已关闭',
  on_hold: '暂停',
}

const jobStatusColor: Record<string, 'default' | 'primary' | 'success' | 'warning' | 'error'> = {
  open: 'primary',
  in_progress: 'warning',
  closed: 'default',
  on_hold: 'error',
}

const candidateStatusText: Record<string, string> = {
  new: '新简历',
  screening: '初筛',
  interviewing: '面试中',
  offer: '已发 Offer',
  hired: '已入职',
  rejected: '已淘汰',
  withdrawn: '已放弃',
}

const candidateStatusColor: Record<string, 'default' | 'primary' | 'success' | 'warning' | 'error' | 'info'> = {
  new: 'default',
  screening: 'info',
  interviewing: 'warning',
  offer: 'primary',
  hired: 'success',
  rejected: 'error',
  withdrawn: 'default',
}

export function HRSummaryPage() {
  const { data: jobData, isLoading: jobLoading } = useQuery({
    queryKey: ['hr-summary-jobs'],
    queryFn: () => jobApi.list({ page_size: 200 }),
  })

  const { data: candidateData, isLoading: candidateLoading } = useQuery({
    queryKey: ['hr-summary-candidates'],
    queryFn: () => candidateApi.list({ page_size: 200 }),
  })

  const jobs = jobData?.success ? jobData.data.items : []
  const candidates = candidateData?.success ? candidateData.data.items : []

  const jobsByStatus: Record<string, number> = {}
  for (const job of jobs) {
    jobsByStatus[job.status] = (jobsByStatus[job.status] || 0) + 1
  }

  const candidatesByStatus: Record<string, number> = {}
  for (const c of candidates) {
    candidatesByStatus[c.status] = (candidatesByStatus[c.status] || 0) + 1
  }

  const isLoading = jobLoading || candidateLoading

  if (isLoading) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', alignItems: 'center', minHeight: 300 }}>
        <CircularProgress />
      </Box>
    )
  }

  return (
    <Box>
      <Grid container spacing={2} sx={{ mb: 3 }}>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <Card>
            <CardContent>
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 1 }}>
                <WorkIcon sx={{ color: 'primary.main', fontSize: '1.25rem' }} />
                <Typography variant="h5" sx={{ fontWeight: 600 }}>{jobs.length}</Typography>
              </Box>
              <Typography variant="body2" color="text.secondary">职位总数</Typography>
            </CardContent>
          </Card>
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <Card>
            <CardContent>
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 1 }}>
                <WorkIcon sx={{ color: 'success.main', fontSize: '1.25rem' }} />
                <Typography variant="h5" sx={{ fontWeight: 600 }}>{jobsByStatus['open'] || 0}</Typography>
              </Box>
              <Typography variant="body2" color="text.secondary">招募中职位</Typography>
            </CardContent>
          </Card>
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <Card>
            <CardContent>
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 1 }}>
                <PeopleIcon sx={{ color: 'primary.main', fontSize: '1.25rem' }} />
                <Typography variant="h5" sx={{ fontWeight: 600 }}>{candidates.length}</Typography>
              </Box>
              <Typography variant="body2" color="text.secondary">候选人总数</Typography>
            </CardContent>
          </Card>
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <Card>
            <CardContent>
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 1 }}>
                <PeopleIcon sx={{ color: 'warning.main', fontSize: '1.25rem' }} />
                <Typography variant="h5" sx={{ fontWeight: 600 }}>
                  {(candidatesByStatus['interviewing'] || 0) + (candidatesByStatus['screening'] || 0)}
                </Typography>
              </Box>
              <Typography variant="body2" color="text.secondary">进行中候选人</Typography>
            </CardContent>
          </Card>
        </Grid>
      </Grid>

      <Grid container spacing={2}>
        <Grid size={{ xs: 12, md: 6 }}>
          <Card>
            <CardContent>
              <Typography variant="subtitle1" sx={{ fontWeight: 600, mb: 2 }}>职位状态分布</Typography>
              <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
                {Object.entries(jobStatusText).map(([status, label]) => (
                  <Box key={status} sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                    <Chip label={label} size="small" color={jobStatusColor[status]} sx={{ minWidth: 72 }} />
                    <Typography variant="body2" sx={{ fontWeight: 500 }}>
                      {jobsByStatus[status] || 0}
                    </Typography>
                  </Box>
                ))}
              </Box>
            </CardContent>
          </Card>
        </Grid>
        <Grid size={{ xs: 12, md: 6 }}>
          <Card>
            <CardContent>
              <Typography variant="subtitle1" sx={{ fontWeight: 600, mb: 2 }}>候选人流程分布</Typography>
              <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
                {Object.entries(candidateStatusText).map(([status, label]) => (
                  <Box key={status} sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                    <Chip label={label} size="small" color={candidateStatusColor[status]} sx={{ minWidth: 72 }} />
                    <Typography variant="body2" sx={{ fontWeight: 500 }}>
                      {candidatesByStatus[status] || 0}
                    </Typography>
                  </Box>
                ))}
              </Box>
            </CardContent>
          </Card>
        </Grid>
      </Grid>
    </Box>
  )
}
