import { useMemo, useState } from 'react'
import { Button, Input, Modal } from 'antd'
import { useTranslation } from 'react-i18next'
import { useQuery } from '@tanstack/react-query'
import { Box, Table, Td, Text, Th } from '@/ui'
import { RecruitIcon } from '@/ui/icons'
import { Tag } from 'antd'
import { useNavigate } from 'react-router-dom'
import { useAuthStore } from '@/store/authStore'
import { allocationApi } from '@/modules/allocation/api'
import { JoinProjectDialog } from '@/modules/allocation/components/JoinProjectDialog'
import { employeeApi, type Employee } from '@/modules/employee/api'
import type { ProjectOption } from '../api'

// Who has time this month. One project's staffing is planned from here: the people below 100% are shown with what
// they have free, and joining them opens the same dialog the scheduling page uses.
export function MatchEmployeesDialog({ project, onClose }: { project: ProjectOption; onClose: () => void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const canRecruit = useAuthStore((sm) => sm.hasMenu('menu:hr'))
  const canAllocate = useAuthStore((sm) => sm.hasPermission('allocation:edit'))

  const [techFilter, setTechFilter] = useState('')
  const [joining, setJoining] = useState<{ id: number; name: string } | null>(null)
  const currentMonth = useMemo(() => new Date().toISOString().slice(0, 7), [])

  const { data: monthlyAllocData } = useQuery({
    queryKey: ['allocations', 'monthly', currentMonth, 'match'],
    queryFn: () => allocationApi.getMonthlyAllocations(currentMonth),
  })
  const { data: activeEmpsListData } = useQuery({
    queryKey: ['employees', 'active-full', 'match'],
    queryFn: () => employeeApi.list({ employment: 'current', page: 1, page_size: 200 }),
  })

  const availablePool = useMemo(() => {
    const allocMap = new Map<number, number>()
    if (monthlyAllocData?.success) {
      for (const row of monthlyAllocData.data) {
        allocMap.set(row.employee_id, row.total_pct)
      }
    }
    const emps = activeEmpsListData?.success ? activeEmpsListData.data.items : []
    const q = techFilter.trim().toLowerCase()
    return emps
      .map((e: Employee) => {
        const usedPct = allocMap.get(e.id) ?? 0
        return { emp: e, usedPct, availPct: Math.max(0, 100 - usedPct) }
      })
      .filter((x) => x.availPct > 0)
      .filter((x) => {
        if (!q) return true
        const stackStr = (x.emp.tech_stack ?? []).join(' ').toLowerCase()
        const posStr = (x.emp.position ?? '').toLowerCase()
        const nameStr = x.emp.name.toLowerCase()
        return stackStr.includes(q) || posStr.includes(q) || nameStr.includes(q)
      })
      .sort((a, b) => b.availPct - a.availPct)
  }, [monthlyAllocData, activeEmpsListData, techFilter])

  return (
    <>
      <Modal
        open
        title={t('projectLink.matchDialogTitle', { name: project.name })}
        width={880}
        onCancel={onClose}
        // the dialog's own "close" is the footer button; a second one in the corner would share its name
        closable={false}
        footer={[<Button key="close" onClick={onClose}>{t('common.action.close')}</Button>]}
      >
        <Text variant="body2" color="text.secondary" sx={{ mb: 1.5, display: 'block' }}>
          {t('projectLink.matchDialogHint')}
        </Text>
        <Box sx={{ display: 'flex', gap: 1, mb: 2, alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap' }}>
          <Input
            placeholder={t('employee.field.techStack')}
            value={techFilter}
            onChange={(e) => setTechFilter(e.target.value)}
            style={{ minWidth: 260 }}
          />
          {canRecruit && (
            <Button
              icon={<RecruitIcon aria-hidden />}
              onClick={() => {
                onClose()
                navigate(`/hr/jobs?new_job=1&project_id=${project.id}&title=${encodeURIComponent(project.name)}`)
              }}
            >
              {t('projectLink.createRecruitJob')}
            </Button>
          )}
        </Box>
        {availablePool.length === 0 ? (
          <Text color="text.secondary" sx={{ py: 3, textAlign: 'center', display: 'block' }}>
            {t('projectLink.noMatchingEmployees')}
          </Text>
        ) : (
          <Table>
            <thead>
              <tr>
                <Th>{t('project.members.employee')}</Th>
                <Th>{t('employee.field.position')}</Th>
                <Th>{t('employee.field.techStack')}</Th>
                <Th align="right">{t('project.members.pct')}</Th>
                {canAllocate && <Th align="right">{t('common.label.actions')}</Th>}
              </tr>
            </thead>
            <tbody>
              {availablePool.slice(0, 30).map(({ emp, usedPct, availPct }) => (
                <tr key={emp.id}>
                  <Td>
                    <Text variant="body2" sx={{ fontWeight: 500, display: 'block' }}>{emp.name}</Text>
                    <Text variant="caption" color="text.secondary">{emp.employee_no}</Text>
                  </Td>
                  <Td>{emp.position || '-'}</Td>
                  <Td>
                    <Box sx={{ display: 'flex', gap: 0.5, flexWrap: 'wrap' }}>
                      {(emp.tech_stack ?? []).slice(0, 3).map((ts) => <Tag key={ts} variant="outlined">{ts}</Tag>)}
                    </Box>
                  </Td>
                  <Td align="right">
                    <Text variant="caption" color="text.secondary" sx={{ mr: 1 }}>{t('projectLink.currentPct', { pct: usedPct })}</Text>
                    <Tag color="success">{t('projectLink.availablePct', { pct: availPct })}</Tag>
                  </Td>
                  {canAllocate && (
                    <Td align="right">
                      <Button type="primary" size="small" onClick={() => setJoining({ id: emp.id, name: emp.name })}>
                        {t('projectLink.quickAssign')}
                      </Button>
                    </Td>
                  )}
                </tr>
              ))}
            </tbody>
          </Table>
        )}
      </Modal>

      {joining && <JoinProjectDialog employee={joining} project={project} onClose={() => setJoining(null)} onDone={() => setJoining(null)} />}
    </>
  )
}
