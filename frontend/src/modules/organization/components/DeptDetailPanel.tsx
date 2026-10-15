import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Box, Typography, Card, CardContent, Table, TableBody, TableCell, TableHead, TableRow, Skeleton, Chip, IconButton, Drawer, Accordion, AccordionSummary, AccordionDetails } from '@mui/material'
import { Visibility as VisibilityIcon, ExpandMore as ExpandMoreIcon } from '@mui/icons-material'
import { useQuery } from '@tanstack/react-query'
import type { Employee, AuditLog, EmployeeProjectCertification, EmployeeClientCertification } from '@/modules/employee/api'
import { BASE_LEVEL_LABELS, type BaseLevel, certificationApi, employeeApi } from '@/modules/employee/api'
import { EmployeeProjectInfo } from '@/modules/employee/components/EmployeeProjectInfo'
import { StatusChip, WeComStatusChip } from '@/components'
import { formatDate } from '@/utils/date'

interface DeptDetailPanelProps {
  departmentId?: number
  departmentName?: string
  employees: Employee[]
  isLoading?: boolean
}

export function DeptDetailPanel({ departmentId, departmentName, employees, isLoading }: DeptDetailPanelProps) {
  const [selectedEmp, setSelectedEmp] = useState<Employee | null>(null)
  const [drawerOpen, setDrawerOpen] = useState(false)
  const { t } = useTranslation()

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
    queryKey: ['employees', selectedEmp?.id, 'audit-logs'],
    queryFn: () => employeeApi.getAuditLogs(selectedEmp!.id, 20),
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
          source: cert.client?.name || t('org.deptDetail.cert.clientFallback', { id: cert.client_id }),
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
          source: cert.project?.name || t('org.deptDetail.cert.projectFallback', { id: cert.project_id }),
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
      const pos = emp.position || t('common.value.unset')
      stats[pos] = (stats[pos] || 0) + 1
    })
    return Object.entries(stats)
      .sort((a, b) => b[1] - a[1]) // 按人数降序
      .map(([position, count]) => ({ position, count }))
  })()

  if (isLoading) {
    return (
      <Box sx={{ p: 2, height: '100%' }}>
        <Skeleton variant="text" width="40%" />
        <Skeleton variant="rectangular" height={100} sx={{ mb: 2 }} />
        <Skeleton variant="rectangular" height={200} />
      </Box>
    )
  }

  if (!departmentName) {
    return (
      <Box sx={{ p: 2, height: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
        <Typography color="text.secondary">{t('org.deptDetail.placeholder')}</Typography>
      </Box>
    )
  }

  return (
    <Box sx={{ p: 2, height: '100%', display: 'flex', flexDirection: 'column' }}>
      <Box sx={{ mb: 2, display: 'flex', alignItems: 'center', gap: 2 }}>
        <Typography variant="h6">
          {t('org.deptDetail.title', { name: departmentName })}
        </Typography>
        {departmentId && (
          <Chip label={`ID: ${departmentId}`} size="small" variant="outlined" />
        )}
      </Box>

      {/* 岗位统计 */}
      <Box sx={{ mb: 2, display: 'flex', flexWrap: 'wrap', gap: 1 }}>
        {positionStats.map(({ position, count }) => (
          <Box key={position} sx={{
            display: 'flex', alignItems: 'center', justifyContent: 'space-between',
            width: 160, px: 1.5, py: 0.75,
            border: '1px solid', borderColor: 'divider', borderRadius: 2,
            bgcolor: 'background.paper',
          }}>
            <Typography variant="caption" noWrap sx={{ flex: 1, mr: 1 }} title={position}>{position}</Typography>
            <Typography variant="caption" color="text.secondary" sx={{ flexShrink: 0, fontWeight: 500 }}>{t('org.deptDetail.personCount', { count })}</Typography>
          </Box>
        ))}
      </Box>

      {/* 人员名单 */}
      <Box sx={{ flex: 1, overflow: 'auto' }}>
        <Typography variant="subtitle2" color="text.secondary" sx={{ mb: 1 }}>
          {t('org.deptDetail.memberList', { count: employees.length })}
        </Typography>
        <Table size="small" sx={{ tableLayout: 'fixed' }}>
          <TableHead>
            <TableRow>
              <TableCell sx={{ width: 90 }}>{t('common.label.name')}</TableCell>
              <TableCell sx={{ width: 80 }}>{t('employee.field.employeeNo')}</TableCell>
              <TableCell sx={{ width: 130 }}>{t('employee.field.displayTitle')}</TableCell>
              <TableCell sx={{ width: 90 }}>{t('employee.field.baseCity')}</TableCell>
              <TableCell sx={{ width: 120 }}>{t('employee.field.workplace')}</TableCell>
              <TableCell>{t('org.deptDetail.col.certification')}</TableCell>
              <TableCell sx={{ width: 80 }}>{t('common.label.status')}</TableCell>
              <TableCell sx={{ width: 56 }}>{t('common.label.actions')}</TableCell>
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
                <TableCell>{emp.base_city || '-'}</TableCell>
                <TableCell>{emp.workplace?.display_name || '-'}</TableCell>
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
                          title={cert.sourceType === 'client'
                            ? t('org.deptDetail.cert.clientTooltip', { date: formatDate(cert.certifiedAt) })
                            : t('org.deptDetail.cert.projectTooltip', { date: formatDate(cert.certifiedAt) })}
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
                {t('employee.drawer.title')}
              </Typography>
              <Card variant="outlined" sx={{ mb: 2 }}>
                <CardContent>
                  {selectedEmp.avatar && (
                    <Box sx={{ textAlign: 'center', mb: 2 }}>
                      <img src={selectedEmp.avatar} alt="" style={{ width: 80, height: 80, borderRadius: '50%' }} />
                    </Box>
                  )}
                  <Typography><strong>{t('common.label.name')}:</strong> {selectedEmp.name}</Typography>
                  {selectedEmp.english_name && <Typography><strong>{t('employee.field.englishName')}:</strong> {selectedEmp.english_name}</Typography>}
                  <Typography><strong>{t('employee.field.employeeNo')}:</strong> {selectedEmp.employee_no}</Typography>
                  <Typography><strong>{t('common.label.status')}:</strong> <StatusChip status={selectedEmp.status} /></Typography>
                  <Typography><strong>{t('employee.field.position')}:</strong> {selectedEmp.position || '-'}</Typography>
                  <Typography><strong>{t('employee.field.baseLevel')}:</strong> {BASE_LEVEL_LABELS[selectedEmp.base_level as BaseLevel] || selectedEmp.base_level}</Typography>
                  <Typography><strong>{t('employee.field.baseCity')}:</strong> {selectedEmp.base_city || '-'}</Typography>
                  <Typography><strong>{t('employee.field.workplace')}:</strong> {selectedEmp.workplace?.display_name || '-'}</Typography>
                  <Typography><strong>{t('employee.field.email')}:</strong> {selectedEmp.email || '-'}</Typography>
                  <Typography><strong>{t('employee.field.phone')}:</strong> {selectedEmp.phone || '-'}</Typography>
                  <Typography><strong>{t('employee.field.primaryDept')}:</strong> {selectedEmp.departments?.map((d) => d.department?.name).join(', ') || '-'}</Typography>
                  {selectedEmp.wecom_userid && <Typography><strong>WeCom ID:</strong> {selectedEmp.wecom_userid}</Typography>}
                  {selectedEmp.wecom_status && (
                    <Typography><strong>{t('org.wecomStatus')}:</strong> <WeComStatusChip status={selectedEmp.wecom_status} /></Typography>
                  )}
                </CardContent>
              </Card>

              {/* 项目分配信息 */}
              <EmployeeProjectInfo employeeId={selectedEmp.id} employeeName={selectedEmp.name} />

              {/* 审计历史 - 折叠显示 */}
              <Accordion defaultExpanded={false} sx={{ mt: 2 }}>
                <AccordionSummary expandIcon={<ExpandMoreIcon />}>
                  <Typography variant="subtitle1">
                    {t('employee.audit.title', { count: auditData?.success ? auditData.data.items.length : 0 })}
                  </Typography>
                </AccordionSummary>
                <AccordionDetails>
                  {auditData?.success ? (
                    auditData.data.items.length > 0 ? (
                      auditData.data.items.map((log: AuditLog) => (
                        <Box key={log.id} sx={{ mb: 1, borderBottom: '1px solid #eee', pb: 1 }}>
                          <Typography variant="body2"><strong>{log.action}</strong> - {log.field_name || 'N/A'}</Typography>
                          {log.old_value && <Typography variant="caption" sx={{ display: 'block' }}>{t('employee.audit.oldValue')}{log.old_value}</Typography>}
                          {log.new_value && <Typography variant="caption" sx={{ display: 'block' }}>{t('employee.audit.newValue')}{log.new_value}</Typography>}
                          <Typography variant="caption" color="text.secondary">
                            {new Date(log.changed_at).toLocaleString()} by {log.changed_by}
                          </Typography>
                        </Box>
                      ))
                    ) : (
                      <Typography variant="body2" color="text.secondary">{t('common.message.noRecords')}</Typography>
                    )
                  ) : (
                    <Typography variant="body2" color="text.secondary">{t('common.message.loading')}</Typography>
                  )}
                </AccordionDetails>
              </Accordion>
            </>
          )}
        </Box>
      </Drawer>
    </Box>
  )
}