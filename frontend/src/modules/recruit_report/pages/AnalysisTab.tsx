import { useState } from 'react'
import { Alert, Button } from 'antd'
import { useTranslation } from 'react-i18next'
import { Box } from '@/ui'
import { ReportLayout } from '@/modules/report/components/ReportLayout'
import { InfoHint } from '@/components'
import { DateField } from '../components/DateField'
import { REPORT_KEY, useFreshRefresh, useRecruitExport } from '../hooks'
import { presetOf, presetRange, RANGE_PRESETS, rangeProblem, todayBeijing, type RangePreset } from '../utils'
import { InterviewsBlock } from './analysis/InterviewsBlock'
import { JobsBlock } from './analysis/JobsBlock'
import { OffersBlock } from './analysis/OffersBlock'
import { SourcesBlock } from './analysis/SourcesBlock'
import { TimeToHireBlock } from './analysis/TimeToHireBlock'

// The analysis tab: what the original report does not have (how long hiring takes, interviews by round and
// interviewer, offers and their reasons, the sources, the jobs that need a look). Every block takes the window above it,
// fails, loads and exports on its own. It can be left out of the page without touching the other tabs.
export function AnalysisTab() {
  const { t } = useTranslation()
  const today = todayBeijing()
  const [from, setFrom] = useState(presetRange('last30', today).from)
  const [to, setTo] = useState(today)
  const problem = rangeProblem(from, to)
  const range = { date_from: from, date_to: to }
  const { isFresh, refresh } = useFreshRefresh([...REPORT_KEY])
  const exp = useRecruitExport()
  const preset = presetOf(from, to, today)
  const choose = (p: RangePreset | null) => {
    if (!p) return
    const r = presetRange(p, today)
    setFrom(r.from)
    setTo(r.to)
  }
  const block = { range, isFresh, onExport: exp.run, exporting: exp.exporting, onRetry: refresh }

  return (
    <ReportLayout
      filters={
        <>
          <InfoHint title={t('recruitReport.analysis.note')} />
          <DateField label={t('recruitReport.filter.dateFrom')} value={from} onChange={setFrom} error={problem !== null} />
          <DateField label={t('recruitReport.filter.dateTo')} value={to} onChange={setTo} error={problem !== null} />
          <Box role="group" aria-label={t('recruitReport.filter.preset')} sx={{ display: 'flex', gap: 0.5 }}>
            {RANGE_PRESETS.map((p) => (
              <Button
                key={p}
                size="small"
                type={preset === p ? 'primary' : 'default'}
                aria-pressed={preset === p}
                style={{ paddingInline: 12 }}
                onClick={() => choose(p)}
              >
                {t(`recruitReport.filter.preset_${p}`)}
              </Button>
            ))}
          </Box>
        </>
      }
      onRefresh={refresh}
      exportFormat={exp.format}
      onFormatChange={exp.setFormat}
    >
      {problem ? (
        <Alert type="error" title={t(`recruitReport.message.range_${problem}`)} />
      ) : (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pb: 1 }}>
          <TimeToHireBlock {...block} />
          <InterviewsBlock {...block} />
          <OffersBlock {...block} />
          <SourcesBlock {...block} />
          <JobsBlock {...block} />
        </Box>
      )}
    </ReportLayout>
  )
}
