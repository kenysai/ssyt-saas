import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Box,
  Typography,
  Avatar,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  Skeleton,
  Chip,
  IconButton,
  Tooltip,
  Button,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  FormControl,
  InputLabel,
  Select,
  MenuItem,
} from '@mui/material'
import { DriveFileMoveOutlined as AdjustDeptIcon } from '@mui/icons-material'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { Employee, EmployeeProjectCertification, EmployeeClientCertification } from '@/modules/employee/api'
import { departmentApi, type Department } from '../api'
import { BASE_LEVEL_LABELS, type BaseLevel, certificationApi, employeeApi } from '@/modules/employee/api'
import { EmployeeProjectInfo } from '@/modules/employee/components/EmployeeProjectInfo'
import { EmployeeAuditHistory } from '@/modules/employee/components/EmployeeAuditHistory'
import { useToast, StatusChip, WeComStatusChip, DetailDrawer, DetailSection, DetailField, DepartmentCascader } from '@/components'
import { flattenWithPath } from '../deptTree'
import { useAuthStore } from '@/store/authStore'
import { apiErrorMessage } from '@/utils/apiError'
import { formatDate } from '@/utils/date'

interface DeptDetailPanelProps {
  departmentId?: number
  departmentName?: string
  // The department itself and its path in the tree ("A / B"), for the header; the people are `employees`.
  department?: Department
  departments?: Department[]
  path?: string
  employees: Employee[]
  isLoading?: boolean
}

export function DeptDetailPanel({ departmentId, departmentName, department, departments, path, employees, isLoading }: DeptDetailPanelProps) {
  const [selectedEmp, setSelectedEmp] = useState<Employee | null>(null)
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [adjustingEmp, setAdjustingEmp] = useState<Employee | null>(null)
  const [deptIds, setDeptIds] = useState<number[]>([])
  const [primaryDeptId, setPrimaryDeptId] = useState<string>('')
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canEditEmployee = useAuthStore((s) => s.hasPermission('employee:edit'))

  const { data: treeData } = useQuery({
    queryKey: ['departments', 'tree'],
    queryFn: departmentApi.tree,
    enabled: !departments && (!!adjustingEmp || drawerOpen),
  })
  const deptTree = useMemo(
    () => departments ?? (treeData?.success ? treeData.data.departments : []),
    [departments, treeData],
  )
  const deptPathMap = useMemo(() => {
    const map: Record<number, string> = {}
    for (const d of flattenWithPath(deptTree)) {
      map[d.id] = d.path
    }
    return map
  }, [deptTree])

  const openAdjustDept = (emp: Employee) => {
    const currentIds = emp.departments?.map((d) => d.department_id) ?? (departmentId ? [departmentId] : [])
    const primary = emp.departments?.find((d) => d.is_primary)?.department_id ?? currentIds[0]
    setAdjustingEmp(emp)
    setDeptIds(currentIds)
    setPrimaryDeptId(primary ? String(primary) : '')
  }

  const handleDeptIdsChange = (ids: number[]) => {
    setDeptIds(ids)
    if (!ids.includes(Number(primaryDeptId))) {
      setPrimaryDeptId(ids[0] ? String(ids[0]) : '')
    }
  }

  const adjustDeptMutation = useMutation({
    mutationFn: ({ id, department_ids, primary_dept_id }: { id: number; department_ids: number[]; primary_dept_id?: number }) =>
      employeeApi.update(id, { department_ids, primary_dept_id }),
    onSuccess: (res) => {
      toast.success(t('org.deptDetail.adjustDeptSuccess'))
      if (res.success && res.data && selectedEmp?.id === res.data.id) {
        setSelectedEmp(res.data)
      }
      queryClient.invalidateQueries({ queryKey: ['employees'] })
      queryClient.invalidateQueries({ queryKey: ['departments'] })
      setAdjustingEmp(null)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('org.deptDetail.adjustDeptError'))),
  })

  const handleAdjustDeptSubmit = () => {
    if (!adjustingEmp) return
    const primary = deptIds.includes(Number(primaryDeptId)) ? Number(primaryDeptId) : deptIds[0]
    adjustDeptMutation.mutate({
      id: adjustingEmp.id,
      department_ids: deptIds,
      primary_dept_id: primary,
    })
  }

  // 获取部门内所有员工的认证信息（批量查询，使用聚合API）
  const employeeIds = employees.map(emp => emp.id)

  // 批量查询每个员工的所有认证（客户认证 + 项目认证）
  const certQueries = useQuery({
    queryKey: ['certifications', 'all-batch', employeeIds],
    queryFn: async () => {
      // 一次请求取回部门内所有员工的认证（客户认证 + 项目认证）
      const result = await certificationApi.getByEmployees(employeeIds)
      return {
        success: true,
        data: {
          clientCerts: result.success && result.data ? result.data.client_certifications : [],
          projectCerts: result.success && result.data ? result.data.project_certifications : [],
        },
      }
    },
    enabled: employees.length > 0,
  })

  const allCertsData = certQueries.data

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
      <Box sx={{ mb: 2 }}>
        {path && path.includes(' / ') && (
          <Typography variant="caption" color="text.secondary" sx={{ display: 'block' }}>{path}</Typography>
        )}
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
          <Typography variant="h6" sx={{ mr: 1 }}>
            {t('org.deptDetail.title', { name: departmentName })}
          </Typography>
          {departmentId && (
            <Chip label={`ID: ${departmentId}`} size="small" variant="outlined" />
          )}
          {department?.leader && (
            <Chip label={`${t('deptSettings.field.leader')}: ${department.leader.name}`} size="small" variant="outlined" />
          )}
          {department?.wecom_id && (
            <Chip label={`WX:${department.wecom_id}`} size="small" color="primary" variant="outlined" />
          )}
          {department?.hide_dept && (
            <Chip label={t('deptSettings.hidden')} size="small" variant="outlined" />
          )}
        </Box>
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
              {canEditEmployee && <TableCell sx={{ width: 56 }}>{t('common.label.actions')}</TableCell>}
            </TableRow>
          </TableHead>
          <TableBody>
            {employees.map((emp) => (
              <TableRow
                key={emp.id}
                hover
                sx={{ cursor: 'pointer' }}
                onClick={(e) => {
                  const selection = typeof window !== 'undefined' ? window.getSelection?.() : null
                  if (selection && selection.toString().trim().length > 0) return
                  const target = e.target as HTMLElement | null
                  if (target?.closest('button, a, input, [role="button"], [data-field="actions"]')) return
                  handleViewDetails(emp)
                }}
              >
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
                <TableCell>{emp.workplace?.name || '-'}</TableCell>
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
                {canEditEmployee && (
                  <TableCell data-field="actions">
                    <Tooltip title={t('org.deptDetail.adjustDept')}>
                      <IconButton
                        size="small"
                        aria-label={t('org.deptDetail.adjustDept')}
                        onClick={() => openAdjustDept(emp)}
                      >
                        <AdjustDeptIcon fontSize="small" />
                      </IconButton>
                    </Tooltip>
                  </TableCell>
                )}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </Box>

      {/* 调整部门归属弹窗 */}
      <Dialog open={!!adjustingEmp} onClose={() => setAdjustingEmp(null)} maxWidth="sm" fullWidth>
        <DialogTitle>
          {t('org.deptDetail.adjustDeptTitle', { name: adjustingEmp?.name ?? '' })}
        </DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <DepartmentCascader
              fullWidth
              departments={deptTree}
              label={t('common.label.department')}
              value={deptIds}
              onChange={handleDeptIdsChange}
            />
            <FormControl fullWidth disabled={deptIds.length === 0}>
              <InputLabel>{t('employee.field.primaryDept')}</InputLabel>
              <Select
                value={deptIds.includes(Number(primaryDeptId)) ? primaryDeptId : ''}
                label={t('employee.field.primaryDept')}
                onChange={(e) => setPrimaryDeptId(e.target.value)}
              >
                {deptIds.map((id) => (
                  <MenuItem key={id} value={String(id)}>
                    {deptPathMap[id] ?? id}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setAdjustingEmp(null)}>{t('common.action.cancel')}</Button>
          <Button
            variant="contained"
            disabled={adjustDeptMutation.isPending}
            onClick={handleAdjustDeptSubmit}
          >
            {t('common.action.save')}
          </Button>
        </DialogActions>
      </Dialog>

      {/* 员工详情 Drawer */}
      <DetailDrawer open={drawerOpen} onClose={() => setDrawerOpen(false)} title={t('employee.drawer.title')}>
        {selectedEmp && (
          <>
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 2, mb: 3 }}>
              <Avatar src={selectedEmp.avatar || undefined} sx={{ width: 56, height: 56, fontSize: '1.25rem' }}>
                {selectedEmp.name.slice(0, 1)}
              </Avatar>
              <Box sx={{ minWidth: 0, flex: 1 }}>
                <Typography variant="h5" noWrap>
                  {selectedEmp.name}
                  {selectedEmp.english_name && (
                    <Typography component="span" variant="body2" color="text.secondary" sx={{ ml: 1 }}>{selectedEmp.english_name}</Typography>
                  )}
                </Typography>
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mt: 0.5 }}>
                  <StatusChip status={selectedEmp.status} />
                  <Typography variant="body2" color="text.secondary">{selectedEmp.employee_no}</Typography>
                </Box>
              </Box>
              {canEditEmployee && (
                <Button
                  size="small"
                  variant="outlined"
                  startIcon={<AdjustDeptIcon fontSize="small" />}
                  onClick={() => openAdjustDept(selectedEmp)}
                >
                  {t('org.deptDetail.adjustDept')}
                </Button>
              )}
            </Box>

            <DetailSection title={t('employee.drawer.basic')}>
              <DetailField label={t('employee.field.primaryDept')}>
                {selectedEmp.departments?.map((d) => deptPathMap[d.department_id] || d.department?.name).filter(Boolean).join(', ')}
              </DetailField>
              <DetailField label={t('employee.field.workplace')}>{selectedEmp.workplace?.name}</DetailField>
              <DetailField label={t('employee.field.baseCity')}>{selectedEmp.base_city}</DetailField>
              <DetailField label={t('employee.field.position')}>{selectedEmp.position}</DetailField>
              <DetailField label={t('employee.field.baseLevel')}>{BASE_LEVEL_LABELS[selectedEmp.base_level as BaseLevel] || selectedEmp.base_level}</DetailField>
            </DetailSection>

            <DetailSection title={t('employee.drawer.contact')}>
              <DetailField label={t('employee.field.email')}>{selectedEmp.email}</DetailField>
              <DetailField label={t('employee.field.phone')}>{selectedEmp.phone}</DetailField>
              {selectedEmp.wecom_userid && <DetailField label="WeCom ID">{selectedEmp.wecom_userid}</DetailField>}
              {selectedEmp.wecom_status && (
                <DetailField label={t('org.wecomStatus')}><WeComStatusChip status={selectedEmp.wecom_status} /></DetailField>
              )}
            </DetailSection>

            {/* 项目分配信息 */}
            <EmployeeProjectInfo employeeId={selectedEmp.id} employeeName={selectedEmp.name} />

            {/* 审计历史 - 折叠显示 */}
            <Box sx={{ mt: 3 }}><EmployeeAuditHistory employeeId={selectedEmp.id} /></Box>
          </>
        )}
      </DetailDrawer>
    </Box>
  )
}