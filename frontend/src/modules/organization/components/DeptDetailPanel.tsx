import { useState } from 'react'
import { Box, Typography, Card, CardContent, Grid, Table, TableBody, TableCell, TableHead, TableRow, Paper, Skeleton, Chip, IconButton, Drawer, Accordion, AccordionSummary, AccordionDetails } from '@mui/material'
import { Visibility as VisibilityIcon, ExpandMore as ExpandMoreIcon } from '@mui/icons-material'
import { useQuery } from '@tanstack/react-query'
import type { Employee, AuditLog, EmployeeProjectCertification, EmployeeClientCertification } from '@/modules/employee/api'
import { BASE_LEVEL_LABELS, type BaseLevel, certificationApi } from '@/modules/employee/api'
import { EmployeeProjectInfo } from '@/modules/employee/components/EmployeeProjectInfo'
import { StatusChip, WeComStatusChip } from '@/components'

interface DeptDetailPanelProps {
  departmentId?: number
  departmentName?: string
  employees: Employee[]
  isLoading?: boolean
}

export function DeptDetailPanel({ departmentId, departmentName, employees, isLoading }: DeptDetailPanelProps) {
  const [selectedEmp, setSelectedEmp] = useState<Employee | null>(null)
  const [drawerOpen, setDrawerOpen] = useState(false)

  // 获取部门内所有员工的认证信息（批量查询，使用聚合API）
  const employeeIds = employees.map(emp => emp.id)

  // 批量查询每个员工的所有认证（客户认证 + 项目认证）
  const certQueries = useQuery({
    queryKey: ['certifications', 'all-batch', employeeIds],
    queryFn: async () => {
      // 批量获取所有员工的所有认证信息
      const promises = employeeIds.map(id =>
        certificationApi.getAllByEmployee(id)
      )
      const results = await Promise.all(promises)

      // 合并所有认证数据
      const allClientCerts: EmployeeClientCertification[] = []
      const allProjectCerts: EmployeeProjectCertification[] = []

      results.forEach((result) => {
        if (result.success && result.data) {
          allClientCerts.push(...result.data.client_certifications)
          allProjectCerts.push(...result.data.project_certifications)
        }
      })

      return {
        success: true,
        data: {
          clientCerts: allClientCerts,
          projectCerts: allProjectCerts,
        },
      }
    },
    enabled: employees.length > 0,
  })

  const allCertsData = certQueries.data

  // 获取选中员工的审计日志
  const { data: auditData } = useQuery({
    queryKey: ['audit-logs', selectedEmp?.id],
    queryFn: () => fetch(`/api/employees/${selectedEmp!.id}/audit-logs?limit=20`).then(r => r.json()),
    enabled: !!selectedEmp,
  })

  // 按员工分组认证，优先显示客户认证
  const certsByEmployee = (() => {
    const clientCerts = allCertsData?.success ? allCertsData.data.clientCerts : []
    const projectCerts = allCertsData?.success ? allCertsData.data.projectCerts : []
    const map: Record<number, { level: string; source: string; sourceType: 'client' | 'project'; certifiedAt: string }[]> = {}

    // 先按员工分组客户认证
    const clientByEmployee: Record<number, EmployeeClientCertification[]> = {}
    clientCerts.forEach((cert) => {
      if (!clientByEmployee[cert.employee_id]) clientByEmployee[cert.employee_id] = []
      clientByEmployee[cert.employee_id].push(cert)
    })

    // 对每个员工的客户认证按客户分组，取每个客户的最新认证
    Object.entries(clientByEmployee).forEach(([empId, empCerts]) => {
      const byClient: Record<number, EmployeeClientCertification> = {}

      empCerts.forEach((cert) => {
        const existing = byClient[cert.client_id]
        if (!existing || new Date(cert.certified_at) > new Date(existing.certified_at)) {
          byClient[cert.client_id] = cert
        }
      })

      // 转换为数组并按认证时间降序排列
      map[Number(empId)] = Object.values(byClient)
        .map((cert) => ({
          level: cert.level,
          source: cert.client?.name || `客户${cert.client_id}`,
          sourceType: 'client' as const,
          certifiedAt: cert.certified_at,
        }))
        .sort((a, b) => new Date(b.certifiedAt).getTime() - new Date(a.certifiedAt).getTime())
    })

    // 再按员工分组项目认证
    const projectByEmployee: Record<number, EmployeeProjectCertification[]> = {}
    projectCerts.forEach((cert) => {
      if (!projectByEmployee[cert.employee_id]) projectByEmployee[cert.employee_id] = []
      projectByEmployee[cert.employee_id].push(cert)
    })

    // 对每个员工的项目认证按项目分组，取每个项目的最新认证
    Object.entries(projectByEmployee).forEach(([empId, empCerts]) => {
      const byProject: Record<number, EmployeeProjectCertification> = {}

      empCerts.forEach((cert) => {
        const existing = byProject[cert.project_id]
        if (!existing || new Date(cert.certified_at) > new Date(existing.certified_at)) {
          byProject[cert.project_id] = cert
        }
      })

      // 添加项目认证到结果中
      const projectCertsList = Object.values(byProject)
        .map((cert) => ({
          level: cert.level,
          source: cert.project?.name || `项目${cert.project_id}`,
          sourceType: 'project' as const,
          certifiedAt: cert.certified_at,
        }))
        .sort((a, b) => new Date(b.certifiedAt).getTime() - new Date(a.certifiedAt).getTime())

      if (!map[Number(empId)]) {
        map[Number(empId)] = []
      }
      map[Number(empId)].push(...projectCertsList)
    })

    return map
  })()

  const handleViewDetails = (emp: Employee) => {
    setSelectedEmp(emp)
    setDrawerOpen(true)
  }
  // 职位统计
  const positionStats = (() => {
    const stats: Record<string, number> = {}
    employees.forEach((emp) => {
      const pos = emp.position || '未设置'
      stats[pos] = (stats[pos] || 0) + 1
    })
    return Object.entries(stats)
      .sort((a, b) => b[1] - a[1]) // 按人数降序
      .map(([position, count]) => ({ position, count }))
  })()

  if (isLoading) {
    return (
      <Paper sx={{ p: 2, height: '100%' }}>
        <Skeleton variant="text" width="40%" />
        <Skeleton variant="rectangular" height={100} sx={{ mb: 2 }} />
        <Skeleton variant="rectangular" height={200} />
      </Paper>
    )
  }

  if (!departmentName) {
    return (
      <Paper sx={{ p: 2, height: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
        <Typography color="text.secondary">请选择左侧部门查看详情</Typography>
      </Paper>
    )
  }

  return (
    <Paper sx={{ p: 2, height: '100%', display: 'flex', flexDirection: 'column' }}>
      <Box sx={{ mb: 2, display: 'flex', alignItems: 'center', gap: 2 }}>
        <Typography variant="h6">
          {departmentName} - 部门详情
        </Typography>
        {departmentId && (
          <Chip label={`ID: ${departmentId}`} size="small" variant="outlined" />
        )}
      </Box>

      {/* 岗位统计 */}
      <Box sx={{ mb: 3 }}>
        <Typography variant="subtitle2" color="text.secondary" sx={{ mb: 1 }}>
          岗位统计 ({positionStats.length} 种岗位)
        </Typography>
        <Grid container spacing={1}>
          {positionStats.map(({ position, count }) => (
            <Grid size={{ xs: 6, sm: 4, md: 3 }} key={position}>
              <Card variant="outlined">
                <CardContent sx={{ py: 1.5, '&:last-child': { pb: 1.5 } }}>
                  <Typography variant="body2" noWrap>
                    {position}
                  </Typography>
                  <Typography variant="h6" color="primary">
                    {count} 人
                  </Typography>
                </CardContent>
              </Card>
            </Grid>
          ))}
        </Grid>
      </Box>

      {/* 人员名单 */}
      <Box sx={{ flex: 1, overflow: 'auto' }}>
        <Typography variant="subtitle2" color="text.secondary" sx={{ mb: 1 }}>
          人员名单 ({employees.length} 人)
        </Typography>
        <Table size="small" sx={{ tableLayout: 'fixed' }}>
          <TableHead>
            <TableRow>
              <TableCell sx={{ width: 90 }}>姓名</TableCell>
              <TableCell sx={{ width: 80 }}>工号</TableCell>
              <TableCell sx={{ width: 130 }}>岗位等级</TableCell>
              <TableCell>认证</TableCell>
              <TableCell sx={{ width: 80 }}>状态</TableCell>
              <TableCell sx={{ width: 56 }}>操作</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {employees.map((emp) => (
              <TableRow key={emp.id}>
                <TableCell>{emp.name}</TableCell>
                <TableCell>{emp.employee_no}</TableCell>
                <TableCell>{(() => {
                    const levelLabel = BASE_LEVEL_LABELS[emp.base_level as BaseLevel] || emp.base_level
                    const position = emp.position || ''
                    if (!position) return levelLabel
                    if (position.startsWith(levelLabel)) return position
                    return `${levelLabel}${position}`
                  })()}</TableCell>
                <TableCell>
                  {certsByEmployee[emp.id] && certsByEmployee[emp.id].length > 0 ? (
                    <Box sx={{ display: 'flex', gap: 0.5, flexWrap: 'wrap' }}>
                      {certsByEmployee[emp.id].map((cert, idx) => (
                        <Chip
                          key={idx}
                          size="small"
                          label={`${cert.source}: ${cert.level}`}
                          color={cert.sourceType === 'client' ? 'primary' : 'secondary'}
                          variant="outlined"
                          title={`${cert.sourceType === 'client' ? '客户认证' : '项目认证'} - 认证时间: ${new Date(cert.certifiedAt).toLocaleDateString()}`}
                        />
                      ))}
                    </Box>
                  ) : (
                    <Typography variant="body2" color="text.secondary">-</Typography>
                  )}
                </TableCell>
                <TableCell>
                  <StatusChip status={emp.status} />
                </TableCell>
                <TableCell>
                  <IconButton size="small" onClick={() => handleViewDetails(emp)}>
                    <VisibilityIcon fontSize="small" />
                  </IconButton>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </Box>

      {/* 员工详情 Drawer */}
      <Drawer open={drawerOpen} onClose={() => setDrawerOpen(false)} anchor="right">
        <Box sx={{ width: 400, p: 2 }}>
          {selectedEmp && (
            <>
              <Typography variant="h6" sx={{ mb: 2 }}>
                员工详情
              </Typography>
              <Card variant="outlined" sx={{ mb: 2 }}>
                <CardContent>
                  {selectedEmp.avatar && (
                    <Box sx={{ textAlign: 'center', mb: 2 }}>
                      <img src={selectedEmp.avatar} alt="" style={{ width: 80, height: 80, borderRadius: '50%' }} />
                    </Box>
                  )}
                  <Typography><strong>姓名:</strong> {selectedEmp.name}</Typography>
                  {selectedEmp.english_name && <Typography><strong>英文名:</strong> {selectedEmp.english_name}</Typography>}
                  {selectedEmp.alias && <Typography><strong>别名:</strong> {selectedEmp.alias}</Typography>}
                  <Typography><strong>工号:</strong> {selectedEmp.employee_no}</Typography>
                  <Typography><strong>状态:</strong> <StatusChip status={selectedEmp.status} /></Typography>
                  <Typography><strong>职位:</strong> {selectedEmp.position || '-'}</Typography>
                  <Typography><strong>等级:</strong> {BASE_LEVEL_LABELS[selectedEmp.base_level as BaseLevel] || selectedEmp.base_level}</Typography>
                  <Typography><strong>邮箱:</strong> {selectedEmp.email || '-'}</Typography>
                  <Typography><strong>手机:</strong> {selectedEmp.phone || '-'}</Typography>
                  {selectedEmp.telephone && <Typography><strong>座机:</strong> {selectedEmp.telephone}</Typography>}
                  <Typography><strong>部门:</strong> {selectedEmp.departments?.map((d) => d.department?.name).join(', ') || '-'}</Typography>
                  {selectedEmp.wecom_userid && <Typography><strong>WeCom ID:</strong> {selectedEmp.wecom_userid}</Typography>}
                  {selectedEmp.wecom_status && (
                    <Typography><strong>WeCom 状态:</strong> <WeComStatusChip status={selectedEmp.wecom_status} /></Typography>
                  )}
                </CardContent>
              </Card>

              {/* 项目分配信息 */}
              <EmployeeProjectInfo employeeId={selectedEmp.id} employeeName={selectedEmp.name} />

              {/* 审计历史 - 折叠显示 */}
              <Accordion defaultExpanded={false} sx={{ mt: 2 }}>
                <AccordionSummary expandIcon={<ExpandMoreIcon />}>
                  <Typography variant="subtitle1">
                    审计历史 ({auditData?.success ? auditData.data.items.length : 0}条记录)
                  </Typography>
                </AccordionSummary>
                <AccordionDetails>
                  {auditData?.success ? (
                    auditData.data.items.length > 0 ? (
                      auditData.data.items.map((log: AuditLog) => (
                        <Box key={log.id} sx={{ mb: 1, borderBottom: '1px solid #eee', pb: 1 }}>
                          <Typography variant="body2"><strong>{log.action}</strong> - {log.field_name || 'N/A'}</Typography>
                          {log.old_value && <Typography variant="caption" sx={{ display: 'block' }}>旧值: {log.old_value}</Typography>}
                          {log.new_value && <Typography variant="caption" sx={{ display: 'block' }}>新值: {log.new_value}</Typography>}
                          <Typography variant="caption" color="text.secondary">
                            {new Date(log.changed_at).toLocaleString()} by {log.changed_by}
                          </Typography>
                        </Box>
                      ))
                    ) : (
                      <Typography variant="body2" color="text.secondary">无记录</Typography>
                    )
                  ) : (
                    <Typography variant="body2" color="text.secondary">加载中...</Typography>
                  )}
                </AccordionDetails>
              </Accordion>
            </>
          )}
        </Box>
      </Drawer>
    </Paper>
  )
}