import { useState } from 'react'
import { Box, Tab, Tabs, Typography } from '@mui/material'
import { useSearchParams } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { useAuthStore } from '@/store/authStore'
import { CandidateDetailDrawer } from '@/modules/recruit/components/CandidateDetailDrawer'
import type { FunnelStageCode, RangeParams } from '../api'
import { FunnelCandidatesDialog } from '../components/FunnelCandidatesDialog'
import { AnalysisTab } from './AnalysisTab'
import { DailyTab } from './DailyTab'
import { HrPerformanceTab } from './HrPerformanceTab'
import { MonthlyTab } from './MonthlyTab'
import { OverviewTab } from './OverviewTab'
import { WeeklyTab } from './WeeklyTab'
import { visibleTabs, type ReportTab } from './tabs'

interface OpenFunnel {
  stage: FunnelStageCode
  loss: boolean
  range: RangeParams
}

// The recruitment dashboard and reports, one tab each (the tab is in the address, ?tab=weekly, so a link opens it).
// Everything on it is limited to the candidates the user may see.
export function RecruitReportPage() {
  const { t } = useTranslation()
  const canReport = useAuthStore((s) => s.hasPermission('recruit:report'))
  const canHr = useAuthStore((s) => s.hasPermission('recruit:report-hr'))
  const canView = useAuthStore((s) => s.hasPermission('recruit:view'))
  const [params, setParams] = useSearchParams()
  const [funnel, setFunnel] = useState<OpenFunnel | null>(null)
  const [drawerId, setDrawerId] = useState<number | null>(null)

  if (!canReport) {
    return (
      <Box sx={{ p: 4, textAlign: 'center' }}>
        <Typography variant="h5" color="error">{t('common.error.noAccess')}</Typography>
        <Typography variant="body1" color="text.secondary" sx={{ mt: 1 }}>{t('common.error.noAccessDetail')}</Typography>
      </Box>
    )
  }

  const tabs = visibleTabs(canHr, canView)
  const asked = params.get('tab') as ReportTab | null
  const tab: ReportTab = asked && tabs.includes(asked) ? asked : 'overview'
  // The names and the lists behind the funnel show candidates' contact details: they open only for who may view candidates.
  const open = canView ? { onOpenCandidate: setDrawerId, onOpenFunnel: (stage: FunnelStageCode, loss: boolean, range: RangeParams) => setFunnel({ stage, loss, range }) } : {}

  return (
    <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column' }}>
      <Tabs
        value={tab}
        onChange={(_, v: ReportTab) => setParams({ tab: v }, { replace: true })}
        sx={{ flexShrink: 0, borderBottom: 1, borderColor: 'divider', mb: 1 }}
        aria-label={t('recruitReport.tab.label')}
      >
        {tabs.map((k) => <Tab key={k} value={k} label={t(`recruitReport.tab.${k}`)} />)}
      </Tabs>
      <Box sx={{ flex: 1, minHeight: 0 }}>
        {tab === 'overview' && <OverviewTab {...open} />}
        {tab === 'team' && canHr && <HrPerformanceTab />}
        {tab === 'daily' && <DailyTab {...open} />}
        {tab === 'weekly' && <WeeklyTab {...open} />}
        {tab === 'monthly' && <MonthlyTab />}
        {tab === 'analysis' && <AnalysisTab />}
      </Box>
      {funnel && (
        <FunnelCandidatesDialog
          stage={funnel.stage}
          loss={funnel.loss}
          range={funnel.range}
          onOpenCandidate={(id) => { setFunnel(null); setDrawerId(id) }}
          onClose={() => setFunnel(null)}
        />
      )}
      <CandidateDetailDrawer candidateId={drawerId} onClose={() => setDrawerId(null)} />
    </Box>
  )
}
