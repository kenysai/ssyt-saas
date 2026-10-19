import { useState } from 'react'
import { formatDate } from '@/utils/date'
import { Box, Typography, Card, CardContent, Chip, Grid, IconButton, Button, Dialog, DialogTitle, DialogContent, DialogActions, TextField, FormControl, InputLabel, Select, MenuItem, Skeleton, Tabs, Tab } from '@mui/material'
import { Add as AddIcon, Delete as DeleteIcon } from '@mui/icons-material'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { certificationApi, clientCertificationApi, type EmployeeClientCertification, type EmployeeProjectCertification } from '@/modules/employee/api'
import { projectApi } from '@/modules/project/api'
import { useToast } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'

interface EmployeeProjectInfoProps {
  employeeId: number
  employeeName: string
}

export function EmployeeProjectInfo({ employeeId, employeeName }: EmployeeProjectInfoProps) {
  const { t } = useTranslation()
  const [tabValue, setTabValue] = useState(0)
  const [certDialogOpen, setCertDialogOpen] = useState(false)
  const [clientCertDialogOpen, setClientCertDialogOpen] = useState(false)
  const [selectedProjectId, setSelectedProjectId] = useState<number>(0)
  const [selectedClientId, setSelectedClientId] = useState<number>(0)
  const [certForm, setCertForm] = useState({
    level: '',
    certified_at: '',
    notes: '',
  })
  const toast = useToast()
  const queryClient = useQueryClient()

  const { data: allCertsData, isLoading: certsLoading } = useQuery({
    queryKey: ['certifications', 'all', employeeId],
    queryFn: () => certificationApi.getAllByEmployee(employeeId),
    enabled: employeeId > 0,
  })

  const { data: projectsData } = useQuery({
    queryKey: ['projects', 'options'],
    queryFn: () => projectApi.options({ limit: 500 }),
  })

  const createCertMutation = useMutation({
    mutationFn: (data: { employee_id: number; project_id: number; level: string; certified_at: string; notes?: string }) =>
      certificationApi.create(data),
    onSuccess: () => {
      toast.success(t('employeeCert.toast.projectCreateSuccess'))
      queryClient.invalidateQueries({ queryKey: ['certifications', 'all', employeeId] })
      setCertDialogOpen(false)
      setCertForm({ level: '', certified_at: '', notes: '' })
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('employeeCert.toast.projectCreateFailed'))),
  })

  const createClientCertMutation = useMutation({
    mutationFn: (data: { employee_id: number; client_id: number; level: string; certified_at: string; notes?: string }) =>
      clientCertificationApi.create(data),
    onSuccess: () => {
      toast.success(t('employeeCert.toast.clientCreateSuccess'))
      queryClient.invalidateQueries({ queryKey: ['certifications', 'all', employeeId] })
      setClientCertDialogOpen(false)
      setCertForm({ level: '', certified_at: '', notes: '' })
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('employeeCert.toast.clientCreateFailed'))),
  })

  const deleteCertMutation = useMutation({
    mutationFn: (id: number) => certificationApi.delete(id),
    onSuccess: () => {
      toast.success(t('employeeCert.toast.projectDeleteSuccess'))
      queryClient.invalidateQueries({ queryKey: ['certifications', 'all', employeeId] })
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('employeeCert.toast.projectDeleteFailed'))),
  })

  const deleteClientCertMutation = useMutation({
    mutationFn: (id: number) => clientCertificationApi.delete(id),
    onSuccess: () => {
      toast.success(t('employeeCert.toast.clientDeleteSuccess'))
      queryClient.invalidateQueries({ queryKey: ['certifications', 'all', employeeId] })
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('employeeCert.toast.clientDeleteFailed'))),
  })

  const clientCerts = allCertsData?.success ? allCertsData.data.client_certifications : []
  const projectCerts = allCertsData?.success ? allCertsData.data.project_certifications : []

  const clientCertsByClient = allCertsData?.success ? allCertsData.data.client_certifications_by_client || {} : {}
  const projectCertsByProject = allCertsData?.success ? allCertsData.data.project_certifications_by_project || {} : {}

  const clients = (() => {
    const clientMap = new Map<number, { id: number; name: string }>()
    const projects = projectsData?.success ? projectsData.data : []
    projects.forEach(p => {
      if (p.client_name) {
        clientMap.set(p.client_id, { id: p.client_id, name: p.client_name })
      }
    })
    return Array.from(clientMap.values())
  })()

  const isLoading = certsLoading

  if (isLoading) {
    return (
      <Box>
        <Skeleton variant="text" width="30%" />
        <Skeleton variant="rectangular" height={100} sx={{ mb: 2 }} />
        <Skeleton variant="text" width="30%" />
        <Skeleton variant="rectangular" height={100} />
      </Box>
    )
  }

  return (
    <Box>
      <Tabs value={tabValue} onChange={(_, newValue) => setTabValue(newValue)} sx={{ mb: 2 }}>
        <Tab label={t('employeeCert.tab.client', { count: clientCerts.length })} />
        <Tab label={t('employeeCert.tab.project', { count: projectCerts.length })} />
      </Tabs>

      {/* Client Certifications */}
      {tabValue === 0 && (
        <Box>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 1 }}>
            <Typography variant="subtitle2" color="text.secondary">
              {t('employeeCert.client.subtitle')}
            </Typography>
            <Button
              size="small"
              variant="outlined"
              startIcon={<AddIcon />}
              onClick={() => setClientCertDialogOpen(true)}
            >
              {t('employeeCert.client.addBtn')}
            </Button>
          </Box>

          {clientCerts.length === 0 ? (
            <Typography color="text.secondary" sx={{ mt: 1 }}>
              {t('employeeCert.client.noData')}
            </Typography>
          ) : (
            <Grid container spacing={1}>
              {Object.entries(clientCertsByClient).map(([clientId, certs]) => (
                <Grid size={{ xs: 12 }} key={clientId}>
                  <Card variant="outlined">
                    <CardContent sx={{ py: 1.5, '&:last-child': { pb: 1.5 } }}>
                      <Typography variant="subtitle1" sx={{ mb: 1 }}>
                        {(certs[0] as EmployeeClientCertification)?.client?.name || t('employeeCert.client.fallback', { id: clientId })}
                      </Typography>
                      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
                        {(certs as EmployeeClientCertification[]).map((cert) => (
                          <Box key={cert.id} sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                            <Chip size="small" label={cert.level} color="primary" />
                            <Typography variant="caption">
                              {formatDate(cert.certified_at)}
                            </Typography>
                            {cert.notes && (
                              <Typography variant="caption" color="text.secondary">
                                {cert.notes}
                              </Typography>
                            )}
                            <IconButton
                              size="small"
                              onClick={() => deleteClientCertMutation.mutate(cert.id)}
                            >
                              <DeleteIcon fontSize="small" />
                            </IconButton>
                          </Box>
                        ))}
                      </Box>
                    </CardContent>
                  </Card>
                </Grid>
              ))}
            </Grid>
          )}
        </Box>
      )}

      {/* Project Certifications */}
      {tabValue === 1 && (
        <Box>
          <Typography variant="subtitle2" color="text.secondary" sx={{ mb: 1 }}>
            {t('employeeCert.project.subtitle')}
          </Typography>

          {projectCerts.length === 0 ? (
            <Typography color="text.secondary" sx={{ mt: 1 }}>
              {t('employeeCert.project.noData')}
            </Typography>
          ) : (
            <Grid container spacing={1}>
              {Object.entries(projectCertsByProject).map(([projectId, certs]) => (
                <Grid size={{ xs: 12 }} key={projectId}>
                  <Card variant="outlined">
                    <CardContent sx={{ py: 1.5, '&:last-child': { pb: 1.5 } }}>
                      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                        <Typography variant="subtitle1">
                          {(certs[0] as EmployeeProjectCertification)?.project?.name || t('employeeCert.project.fallback', { id: projectId })}
                        </Typography>
                        <Button
                          size="small"
                          variant="text"
                          onClick={() => {
                            setSelectedProjectId(Number(projectId))
                            setCertDialogOpen(true)
                          }}
                        >
                          {t('employeeCert.project.addBtn')}
                        </Button>
                      </Box>
                      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5, mt: 1 }}>
                        {(certs as EmployeeProjectCertification[]).map((cert) => (
                          <Box key={cert.id} sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                            <Chip size="small" label={cert.level} color="secondary" />
                            <Typography variant="caption">
                              {formatDate(cert.certified_at)}
                            </Typography>
                            {cert.notes && (
                              <Typography variant="caption" color="text.secondary">
                                {cert.notes}
                              </Typography>
                            )}
                            <IconButton
                              size="small"
                              onClick={() => deleteCertMutation.mutate(cert.id)}
                            >
                              <DeleteIcon fontSize="small" />
                            </IconButton>
                          </Box>
                        ))}
                      </Box>
                    </CardContent>
                  </Card>
                </Grid>
              ))}
            </Grid>
          )}
        </Box>
      )}

      {/* Add Project Cert Dialog */}
      <Dialog open={certDialogOpen} onClose={() => setCertDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('employeeCert.dialog.addProject', { name: employeeName })}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label={t('employeeCert.field.level')}
                  required
                  value={certForm.level}
                  onChange={(e) => setCertForm({ ...certForm, level: e.target.value })}
                  fullWidth
                  placeholder={t('employeeCert.field.levelPlaceholder')}
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label={t('employeeCert.field.certDate')}
                  type="date"
                  required
                  value={certForm.certified_at}
                  onChange={(e) => setCertForm({ ...certForm, certified_at: e.target.value })}
                  fullWidth
                  slotProps={{ inputLabel: { shrink: true } }}
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label={t('employeeCert.field.notes')}
                  value={certForm.notes}
                  onChange={(e) => setCertForm({ ...certForm, notes: e.target.value })}
                  fullWidth
                  multiline
                  rows={2}
                />
              </Grid>
            </Grid>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setCertDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button
            variant="contained"
            onClick={() => {
              if (!certForm.level || !certForm.certified_at) {
                toast.error(t('employeeCert.toast.levelAndDateRequired'))
                return
              }
              createCertMutation.mutate({
                employee_id: employeeId,
                project_id: selectedProjectId,
                level: certForm.level,
                certified_at: certForm.certified_at,
                notes: certForm.notes,
              })
            }}
            disabled={createCertMutation.isPending}
          >
            {t('common.action.create')}
          </Button>
        </DialogActions>
      </Dialog>

      {/* Add Client Cert Dialog */}
      <Dialog open={clientCertDialogOpen} onClose={() => setClientCertDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('employeeCert.dialog.addClient', { name: employeeName })}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12 }}>
                <FormControl fullWidth required>
                  <InputLabel>{t('employeeCert.field.client')}</InputLabel>
                  <Select
                    value={selectedClientId}
                    label={t('employeeCert.field.client')}
                    onChange={(e) => setSelectedClientId(e.target.value as number)}
                  >
                    {clients.map((client) => (
                      <MenuItem key={client.id} value={client.id}>
                        {client.name}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label={t('employeeCert.field.level')}
                  required
                  value={certForm.level}
                  onChange={(e) => setCertForm({ ...certForm, level: e.target.value })}
                  fullWidth
                  placeholder={t('employeeCert.field.levelPlaceholder')}
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label={t('employeeCert.field.certDate')}
                  type="date"
                  required
                  value={certForm.certified_at}
                  onChange={(e) => setCertForm({ ...certForm, certified_at: e.target.value })}
                  fullWidth
                  slotProps={{ inputLabel: { shrink: true } }}
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label={t('employeeCert.field.notes')}
                  value={certForm.notes}
                  onChange={(e) => setCertForm({ ...certForm, notes: e.target.value })}
                  fullWidth
                  multiline
                  rows={2}
                />
              </Grid>
            </Grid>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setClientCertDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button
            variant="contained"
            onClick={() => {
              if (!selectedClientId || !certForm.level || !certForm.certified_at) {
                toast.error(t('employeeCert.toast.clientLevelDateRequired'))
                return
              }
              createClientCertMutation.mutate({
                employee_id: employeeId,
                client_id: selectedClientId,
                level: certForm.level,
                certified_at: certForm.certified_at,
                notes: certForm.notes,
              })
            }}
            disabled={createClientCertMutation.isPending}
          >
            {t('common.action.create')}
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}
