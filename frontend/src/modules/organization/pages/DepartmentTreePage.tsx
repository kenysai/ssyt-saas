import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Box, Grid, Card, CardContent, Typography, CircularProgress, Paper, Divider, Alert } from '@mui/material'
import { Business as BusinessIcon, People as PeopleIcon } from '@mui/icons-material'
import { useQuery } from '@tanstack/react-query'
import { departmentApi } from '../api'
import { employeeApi } from '@/modules/employee/api'
import { DeptListPanel } from '../components/DeptListPanel'
import { DeptDetailPanel } from '../components/DeptDetailPanel'

// Backend clamps page_size to this; per-department counts need every employee.
const FULL_PAGE_SIZE = 1000

function StatCard({ title, value, icon }: { title: string; value: number; icon: React.ReactNode }) {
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
      </CardContent>
    </Card>
  )
}

export function DepartmentTreePage() {
  const [selectedDeptId, setSelectedDeptId] = useState<number | undefined>()
  const { t } = useTranslation()

  // 获取部门树形结构
  const { data: treeData, isLoading: treeLoading } = useQuery({
    queryKey: ['departments', 'tree'],
    queryFn: departmentApi.tree,
  })

  // 获取所有员工（用于统计部门人数）
  const { data: allEmployeeData, isLoading: allEmpLoading } = useQuery({
    queryKey: ['employees', 'for-dept-stats'],
    queryFn: () => employeeApi.list({ page_size: FULL_PAGE_SIZE }),
  })

  // 获取选中部门的员工
  const { data: deptEmployeeData, isLoading: deptEmpLoading } = useQuery({
    queryKey: ['employees', 'by-dept', selectedDeptId],
    queryFn: () => employeeApi.list({ department_id: selectedDeptId, page_size: FULL_PAGE_SIZE }),
    enabled: selectedDeptId !== undefined,
  })

  // 部门员工数量统计
  const deptEmployeeCounts = useMemo(() => {
    const employees = allEmployeeData?.success ? allEmployeeData.data.items : []
    const counts: Record<number, number> = {}
    employees.forEach((emp) => {
      emp.departments?.forEach((ed) => {
        counts[ed.department_id] = (counts[ed.department_id] || 0) + 1
      })
    })
    return counts
  }, [allEmployeeData])

  // 部门树形结构
  const departments = useMemo(() => {
    return treeData?.success ? treeData.data.departments : []
  }, [treeData])

  // 选中部门名称（递归查找）
  const selectedDeptName = useMemo(() => {
    const findDeptName = (depts: typeof departments, id: number): string | undefined => {
      for (const dept of depts) {
        if (dept.id === id) return dept.name
        if (dept.children) {
          const found = findDeptName(dept.children, id)
          if (found) return found
        }
      }
    }
    return selectedDeptId ? findDeptName(departments, selectedDeptId) : undefined
  }, [departments, selectedDeptId])

  // 选中部门的员工列表
  const selectedDeptEmployees = useMemo(() => {
    return deptEmployeeData?.success ? deptEmployeeData.data.items : []
  }, [deptEmployeeData])

  // 统计数据
  const totalEmployees = allEmployeeData?.success ? allEmployeeData.data.total : 0

  // Warn when the backend page_size cap cut a full-dataset query short.
  const truncation = [allEmployeeData, deptEmployeeData]
    .map(d => (d?.success ? { shown: d.data.items.length, total: d.data.total } : null))
    .find(c => c && c.total > c.shown)

  const isLoading = treeLoading || allEmpLoading

  if (isLoading) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', alignItems: 'center', minHeight: 400 }}>
        <CircularProgress />
      </Box>
    )
  }

  return (
    <Box sx={{ p: 2 }}>
      {truncation && (
        <Alert severity="warning" sx={{ mb: 2 }}>
          {t('common.message.dataTruncated', { shown: truncation.shown, total: truncation.total })}
        </Alert>
      )}
      <Grid container spacing={3} sx={{ mb: 3 }}>
        <Grid size={{ xs: 12, sm: 6 }}>
          <StatCard title={t('org.stats.buCount')} value={departments.length} icon={<BusinessIcon />} />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <StatCard title={t('org.stats.totalEmployees')} value={totalEmployees} icon={<PeopleIcon />} />
        </Grid>
      </Grid>
      <Paper sx={{ minHeight: 500, display: 'flex', flexDirection: { xs: 'column', md: 'row' } }}>
        <Box sx={{ width: { xs: '100%', md: 280 }, flexShrink: 0 }}>
          <DeptListPanel
            departments={departments}
            deptEmployeeCounts={deptEmployeeCounts}
            selectedDeptId={selectedDeptId}
            onSelect={setSelectedDeptId}
            isLoading={treeLoading}
          />
        </Box>
        <Divider orientation="vertical" flexItem sx={{ display: { xs: 'none', md: 'block' } }} />
        <Divider sx={{ display: { xs: 'block', md: 'none' } }} />
        <Box sx={{ flex: 1, minWidth: 0 }}>
          <DeptDetailPanel
            departmentId={selectedDeptId}
            departmentName={selectedDeptName}
            employees={selectedDeptEmployees}
            isLoading={selectedDeptId !== undefined && deptEmpLoading}
          />
        </Box>
      </Paper>
    </Box>
  )
}
