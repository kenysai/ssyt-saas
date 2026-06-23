import { useState } from 'react'
import { Box, Typography, Card, CardContent, Chip, Grid, IconButton, Button, Dialog, DialogTitle, DialogContent, DialogActions, TextField, FormControl, InputLabel, Select, MenuItem, Skeleton, Divider, Tabs, Tab } from '@mui/material'
import { Add as AddIcon, Delete as DeleteIcon } from '@mui/icons-material'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { certificationApi, clientCertificationApi, type ProjectAssignment, type EmployeeClientCertification, type EmployeeProjectCertification } from '@/modules/employee/api'
import { projectApi } from '@/modules/project/api'
import { useToast } from '@/components'

interface EmployeeProjectInfoProps {
  employeeId: number
  employeeName: string
}

export function EmployeeProjectInfo({ employeeId, employeeName }: EmployeeProjectInfoProps) {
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

  // 获取员工的项目分配
  const { data: assignmentsData, isLoading: assignmentsLoading } = useQuery({
    queryKey: ['assignments', 'employee', employeeId],
    queryFn: () => certificationApi.list({ employee_id: employeeId }),
    enabled: employeeId > 0,
  })

  // 获取员工的所有认证（客户认证 + 项目认证）
  const { data: allCertsData, isLoading: certsLoading } = useQuery({
    queryKey: ['certifications', 'all', employeeId],
    queryFn: () => certificationApi.getAllByEmployee(employeeId),
    enabled: employeeId > 0,
  })

  // 获取所有项目（用于选择客户）
  const { data: projectsData } = useQuery({
    queryKey: ['projects'],
    queryFn: () => projectApi.list({ page_size: 100 }),
  })

  // 创建项目认证记录
  const createCertMutation = useMutation({
    mutationFn: (data: { employee_id: number; project_id: number; level: string; certified_at: string; notes?: string }) =>
      certificationApi.create(data),
    onSuccess: () => {
      toast.success('项目认证创建成功')
      queryClient.invalidateQueries({ queryKey: ['certifications', 'all', employeeId] })
      setCertDialogOpen(false)
      setCertForm({ level: '', certified_at: '', notes: '' })
    },
    onError: () => toast.error('项目认证创建失败'),
  })

  // 创建客户认证记录
  const createClientCertMutation = useMutation({
    mutationFn: (data: { employee_id: number; client_id: number; level: string; certified_at: string; notes?: string }) =>
      clientCertificationApi.create(data),
    onSuccess: () => {
      toast.success('客户认证创建成功')
      queryClient.invalidateQueries({ queryKey: ['certifications', 'all', employeeId] })
      setClientCertDialogOpen(false)
      setCertForm({ level: '', certified_at: '', notes: '' })
    },
    onError: () => toast.error('客户认证创建失败'),
  })

  // 删除项目认证记录
  const deleteCertMutation = useMutation({
    mutationFn: (id: number) => certificationApi.delete(id),
    onSuccess: () => {
      toast.success('项目认证删除成功')
      queryClient.invalidateQueries({ queryKey: ['certifications', 'all', employeeId] })
    },
    onError: () => toast.error('项目认证删除失败'),
  })

  // 删除客户认证记录
  const deleteClientCertMutation = useMutation({
    mutationFn: (id: number) => clientCertificationApi.delete(id),
    onSuccess: () => {
      toast.success('客户认证删除成功')
      queryClient.invalidateQueries({ queryKey: ['certifications', 'all', employeeId] })
    },
    onError: () => toast.error('客户认证删除失败'),
  })

  const assignments = assignmentsData?.success ? assignmentsData.data : []
  const clientCerts = allCertsData?.success ? allCertsData.data.client_certifications : []
  const projectCerts = allCertsData?.success ? allCertsData.data.project_certifications : []

  // 按客户分组客户认证
  const clientCertsByClient = allCertsData?.success ? allCertsData.data.client_certifications_by_client || {} : {}
  // 按项目分组项目认证
  const projectCertsByProject = allCertsData?.success ? allCertsData.data.project_certifications_by_project || {} : {}

  // 提取所有客户（从项目中）
  const clients = (() => {
    const clientMap = new Map<number, { id: number; name: string }>()
    const projects = projectsData?.success ? projectsData.data.items : []
    projects.forEach(p => {
      if (p.client) {
        clientMap.set(p.client.id, p.client)
      }
    })
    return Array.from(clientMap.values())
  })()

  const isLoading = assignmentsLoading || certsLoading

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
      {/* 标签页切换 */}
      <Tabs value={tabValue} onChange={(_, newValue) => setTabValue(newValue)} sx={{ mb: 2 }}>
        <Tab label={`客户认证 (${clientCerts.length})`} />
        <Tab label={`项目认证 (${projectCerts.length})`} />
      </Tabs>

      {/* 客户认证 */}
      {tabValue === 0 && (
        <Box>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 1 }}>
            <Typography variant="subtitle2" color="text.secondary">
              客户认证覆盖该客户所有项目
            </Typography>
            <Button
              size="small"
              variant="outlined"
              startIcon={<AddIcon />}
              onClick={() => setClientCertDialogOpen(true)}
            >
              添加客户认证
            </Button>
          </Box>

          {clientCerts.length === 0 ? (
            <Typography color="text.secondary" sx={{ mt: 1 }}>
              暂无客户认证
            </Typography>
          ) : (
            <Grid container spacing={1}>
              {Object.entries(clientCertsByClient).map(([clientId, certs]) => (
                <Grid size={{ xs: 12 }} key={clientId}>
                  <Card variant="outlined">
                    <CardContent sx={{ py: 1.5, '&:last-child': { pb: 1.5 } }}>
                      <Typography variant="subtitle1" sx={{ mb: 1 }}>
                        {(certs[0] as EmployeeClientCertification)?.client?.name || `客户 ${clientId}`}
                      </Typography>
                      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
                        {(certs as EmployeeClientCertification[]).map((cert) => (
                          <Box key={cert.id} sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                            <Chip size="small" label={cert.level} color="primary" />
                            <Typography variant="caption">
                              {new Date(cert.certified_at).toLocaleDateString()}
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

      {/* 项目认证 */}
      {tabValue === 1 && (
        <Box>
          <Typography variant="subtitle2" color="text.secondary" sx={{ mb: 1 }}>
            项目特定认证（额外要求）
          </Typography>

          {projectCerts.length === 0 ? (
            <Typography color="text.secondary" sx={{ mt: 1 }}>
              暂无项目认证
            </Typography>
          ) : (
            <Grid container spacing={1}>
              {Object.entries(projectCertsByProject).map(([projectId, certs]) => (
                <Grid size={{ xs: 12 }} key={projectId}>
                  <Card variant="outlined">
                    <CardContent sx={{ py: 1.5, '&:last-child': { pb: 1.5 } }}>
                      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                        <Typography variant="subtitle1">
                          {(certs[0] as EmployeeProjectCertification)?.project?.name || `项目 ${projectId}`}
                        </Typography>
                        <Button
                          size="small"
                          variant="text"
                          onClick={() => {
                            setSelectedProjectId(Number(projectId))
                            setCertDialogOpen(true)
                          }}
                        >
                          添加认证
                        </Button>
                      </Box>
                      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5, mt: 1 }}>
                        {(certs as EmployeeProjectCertification[]).map((cert) => (
                          <Box key={cert.id} sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                            <Chip size="small" label={cert.level} color="secondary" />
                            <Typography variant="caption">
                              {new Date(cert.certified_at).toLocaleDateString()}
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

      {/* 添加项目认证对话框 */}
      <Dialog open={certDialogOpen} onClose={() => setCertDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>添加项目认证 - {employeeName}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="认证等级"
                  required
                  value={certForm.level}
                  onChange={(e) => setCertForm({ ...certForm, level: e.target.value })}
                  fullWidth
                  placeholder="如: L1, L2, L3"
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="认证日期"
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
                  label="备注"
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
          <Button onClick={() => setCertDialogOpen(false)}>取消</Button>
          <Button
            variant="contained"
            onClick={() => {
              if (!certForm.level || !certForm.certified_at) {
                toast.error('请填写认证等级和日期')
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
            创建
          </Button>
        </DialogActions>
      </Dialog>

      {/* 添加客户认证对话框 */}
      <Dialog open={clientCertDialogOpen} onClose={() => setClientCertDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>添加客户认证 - {employeeName}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12 }}>
                <FormControl fullWidth required>
                  <InputLabel>客户</InputLabel>
                  <Select
                    value={selectedClientId}
                    label="客户"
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
                  label="认证等级"
                  required
                  value={certForm.level}
                  onChange={(e) => setCertForm({ ...certForm, level: e.target.value })}
                  fullWidth
                  placeholder="如: L1, L2, L3"
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="认证日期"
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
                  label="备注"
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
          <Button onClick={() => setClientCertDialogOpen(false)}>取消</Button>
          <Button
            variant="contained"
            onClick={() => {
              if (!selectedClientId || !certForm.level || !certForm.certified_at) {
                toast.error('请选择客户并填写认证等级和日期')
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
            创建
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}
