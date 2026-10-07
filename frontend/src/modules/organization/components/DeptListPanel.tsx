import { Box, Typography, Skeleton, IconButton } from '@mui/material'
import { ExpandMore as ExpandMoreIcon, ChevronRight as ChevronRightIcon } from '@mui/icons-material'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { HOVER_TRANSITION_MS } from '@/theme/motion'
import type { Department } from '../api'

interface DeptListPanelProps {
  departments: Department[]
  deptEmployeeCounts: Record<number, number>
  selectedDeptId?: number
  onSelect: (deptId: number) => void
  isLoading?: boolean
}

export function DeptListPanel({
  departments,
  deptEmployeeCounts,
  selectedDeptId,
  onSelect,
  isLoading,
}: DeptListPanelProps) {
  const [expandedIds, setExpandedIds] = useState<Set<number>>(new Set())
  const { t } = useTranslation()

  const totalCount = Object.values(deptEmployeeCounts).reduce((sum, count) => sum + count, 0)

  const getRecursiveCount = (dept: Department): number => {
    const own = deptEmployeeCounts[dept.id] || 0
    const childSum = dept.children ? dept.children.reduce((s, c) => s + getRecursiveCount(c), 0) : 0
    return own + childSum
  }

  const toggleExpand = (deptId: number) => {
    setExpandedIds((prev) => {
      const next = new Set(prev)
      if (next.has(deptId)) {
        next.delete(deptId)
      } else {
        next.add(deptId)
      }
      return next
    })
  }

  // 递归渲染树节点
  const renderTreeNode = (dept: Department, depth: number = 0) => {
    const isSelected = dept.id === selectedDeptId
    const count = getRecursiveCount(dept)
    const hasChildren = dept.children && dept.children.length > 0
    const isExpanded = expandedIds.has(dept.id)

    return (
      <Box key={dept.id}>
        <Box
          onClick={() => onSelect(dept.id)}
          sx={{
            display: 'flex',
            alignItems: 'center',
            gap: 0.5,
            py: 0.5,
            pl: depth === 0 ? 1 : depth * 5 + 1,
            pr: 1,
            cursor: 'pointer',
            bgcolor: isSelected ? 'primary.light' : 'transparent',
            borderRadius: 0.5,
            transition: `background-color ${HOVER_TRANSITION_MS}ms`,
            '&:hover': {
              bgcolor: isSelected ? 'primary.light' : 'action.hover',
            },
          }}
        >
          {/* 展开/折叠图标 */}
          <Box sx={{ width: 16, height: 16, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
            {hasChildren && (
              <IconButton
                size="small"
                onClick={(e) => {
                  e.stopPropagation()
                  toggleExpand(dept.id)
                }}
                sx={{ p: 0 }}
              >
                {isExpanded ? (
                  <ExpandMoreIcon sx={{ fontSize: 16 }} />
                ) : (
                  <ChevronRightIcon sx={{ fontSize: 16 }} />
                )}
              </IconButton>
            )}
          </Box>

          {/* 部门名称 */}
          <Typography
            sx={{
              fontWeight: isSelected ? 600 : (depth === 0 ? 500 : 400),
              fontSize: '0.85rem',
              flex: 1,
            }}
          >
            {dept.name}
          </Typography>

          {/* 人数 */}
          <Typography variant="caption" color="text.secondary" sx={{ minWidth: 24, textAlign: 'right' }}>
            {count}
          </Typography>
        </Box>

        {/* 子节点 */}
        {hasChildren && isExpanded && (
          <Box>
            {dept.children!.map((child) => renderTreeNode(child, depth + 1))}
          </Box>
        )}
      </Box>
    )
  }

  if (isLoading) {
    return (
      <Box sx={{ p: 2, height: '100%' }}>
        <Skeleton variant="text" width="60%" />
        <Skeleton variant="rectangular" height={200} />
      </Box>
    )
  }

  return (
    <Box sx={{ p: 2, height: '100%', display: 'flex', flexDirection: 'column' }}>
      <Typography variant="h6" sx={{ mb: 2 }}>
        {t('org.deptList.title')}
      </Typography>

      <Box sx={{ flex: 1, overflow: 'auto' }}>
        {departments.map((dept) => renderTreeNode(dept))}
      </Box>

      <Box sx={{ mt: 2, pt: 2, borderTop: 1, borderColor: 'divider' }}>
        <Typography variant="body2" color="text.secondary">
          {t('org.deptList.total', { count: totalCount })}
        </Typography>
      </Box>
    </Box>
  )
}
