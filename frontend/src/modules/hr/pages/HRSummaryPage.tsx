import { Box, Card, CardContent, CircularProgress, Grid, Typography, Chip } from '@mui/material'
import { Work as WorkIcon, People as PeopleIcon } from '@mui/icons-material'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { jobApi, candidateApi } from '../api'

export function HRSummaryPage() {
  const { t } = useTranslation()

  const { data: jobData, isLoading: jobLoading } = useQuery({
    queryKey: ['jobs', 'summary'],
    queryFn: () => jobApi.list({ page_size: 200 }),
  })

  const { data: candidateData, isLoading: candidateLoading } = useQuery({
    queryKey: ['candidates', 'summary'],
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

  const jobStatusText: Record<string, string> = {
    open: t('hr.summary.jobStatus.open'),
    in_progress: t('hr.summary.jobStatus.in_progress'),
    closed: t('hr.summary.jobStatus.closed'),
    on_hold: t('hr.summary.jobStatus.on_hold'),
  }

  const jobStatusColor: Record<string, 'default' | 'primary' | 'success' | 'warning' | 'error'> = {
    open: 'primary',
    in_progress: 'warning',
    closed: 'default',
    on_hold: 'error',
  }

  const candidateStatusText: Record<string, string> = {
    new: t('hr.summary.candidateStatus.new'),
    screening: t('hr.summary.candidateStatus.screening'),
    interviewing: t('hr.summary.candidateStatus.interviewing'),
    offer: t('hr.summary.candidateStatus.offer'),
    hired: t('hr.summary.candidateStatus.hired'),
    rejected: t('hr.summary.candidateStatus.rejected'),
    withdrawn: t('hr.summary.candidateStatus.withdrawn'),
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

  const isLoading = jobLoading || candidateLoading

  if (isLoading) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', alignItems: 'center', minHeight: 300 }}>
        <CircularProgress />
      </Box>
    )
  }

  return (
    <Box sx={{ p: 2 }}>
      <Grid container spacing={2} sx={{ mb: 3 }}>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <Card>
            <CardContent>
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 1 }}>
                <WorkIcon sx={{ color: 'primary.main', fontSize: '1.25rem' }} />
                <Typography variant="h5" sx={{ fontWeight: 600 }}>{jobs.length}</Typography>
              </Box>
              <Typography variant="body2" color="text.secondary">{t('hr.summary.totalJobs')}</Typography>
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
              <Typography variant="body2" color="text.secondary">{t('hr.summary.openJobs')}</Typography>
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
              <Typography variant="body2" color="text.secondary">{t('hr.summary.totalCandidates')}</Typography>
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
              <Typography variant="body2" color="text.secondary">{t('hr.summary.inProgressCandidates')}</Typography>
            </CardContent>
          </Card>
        </Grid>
      </Grid>

      <Grid container spacing={2}>
        <Grid size={{ xs: 12, md: 6 }}>
          <Card>
            <CardContent>
              <Typography variant="subtitle1" sx={{ fontWeight: 600, mb: 2 }}>{t('hr.summary.jobStatusDist')}</Typography>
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
              <Typography variant="subtitle1" sx={{ fontWeight: 600, mb: 2 }}>{t('hr.summary.candidatePipelineDist')}</Typography>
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
