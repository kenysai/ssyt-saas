import { useState, useEffect, useRef } from 'react'
import {
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  Grid,
  Typography,
  Box,
  Chip,
  Card,
  CardContent,
  Button,
  CircularProgress,
} from '@mui/material'
import { AutoAwesome as AutoAwesomeIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import { ReportLayout } from '../components/ReportLayout'
import { ReportTable, renderStatus } from '../components/ReportTable'
import { useExport } from '../components/useReport'

const REPORT_API = '/api'

interface RecruitmentFunnel {
  job_id: number
  job_title: string
  department_name: string | null
  status: string
  headcount: number
  filled_count: number
  candidates_new: number
  candidates_screening: number
  candidates_interview: number
  candidates_offered: number
  candidates_hired: number
  candidates_rejected: number
  conversion_rate: number
}

interface ReportResponse {
  items: RecruitmentFunnel[]
  total: number
  page: number
  page_size: number
  total_pages: number
}

type AIInsightState = 'idle' | 'running' | 'done' | 'error'

function AIInsightCard({ status }: { status: string }) {
  const { t } = useTranslation()
  const [state, setState] = useState<AIInsightState>('idle')
  const [text, setText] = useState('')
  const [usedAI, setUsedAI] = useState(true)
  const eventSourceRef = useRef<EventSource | null>(null)

  useEffect(() => {
    return () => {
      eventSourceRef.current?.close()
    }
  }, [])

  const generate = () => {
    eventSourceRef.current?.close()

    setState('running')
    setText('')
    setUsedAI(true)

    const url = new URL(`${REPORT_API}/reports/recruitment-funnel/ai-summary-stream`, window.location.origin)
    if (status) url.searchParams.set('status', status)

    const es = new EventSource(url.toString())
    eventSourceRef.current = es

    es.onmessage = (event) => {
      const payload = JSON.parse(event.data) as { stage: string; text?: string; used_ai?: boolean }
      if (payload.stage === 'delta' && payload.text) {
        setText((prev) => prev + payload.text)
      } else if (payload.stage === 'done') {
        setUsedAI(payload.used_ai ?? false)
        setState('done')
        es.close()
      } else if (payload.stage === 'error' && !payload.text) {
        // 'error' stage without text is a mid-stream notice (e.g. falling
        // back), not fatal - the generator still emits delta/done after it.
      }
    }

    es.onerror = () => {
      setState((prev) => (prev === 'running' && text === '' ? 'error' : prev))
      es.close()
    }
  }

  return (
    <Card sx={{ mb: 2 }}>
      <CardContent>
        <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: text ? 1 : 0 }}>
          <Typography variant="subtitle2" sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
            <AutoAwesomeIcon fontSize="small" color="primary" />
            {t('report.funnel.aiInsight.title')}
          </Typography>
          <Button
            size="small"
            startIcon={state === 'running' ? <CircularProgress size={14} /> : <AutoAwesomeIcon />}
            onClick={generate}
            disabled={state === 'running'}
          >
            {state === 'idle' ? t('report.funnel.aiInsight.button') : t('report.funnel.aiInsight.regenerate')}
          </Button>
        </Box>
        {text && (
          <Typography variant="body2" color="text.secondary" sx={{ whiteSpace: 'pre-wrap' }}>
            {text}
            {!usedAI && ` ${t('report.funnel.aiInsight.fallbackNotice')}`}
          </Typography>
        )}
        {state === 'error' && !text && (
          <Typography variant="body2" color="error">
            {t('report.funnel.aiInsight.fetchFailed')}
          </Typography>
        )}
      </CardContent>
    </Card>
  )
}

export function RecruitmentFunnelReport() {
  const { t } = useTranslation()
  const [status, setStatus] = useState('')
  const [data, setData] = useState<ReportResponse | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [format, setFormat] = useState<'xlsx' | 'csv'>('xlsx')
  const { exportReport, exportLoading } = useExport()

  const statusOptions = [
    { value: '', label: t('report.funnel.statusOption.all') },
    { value: 'draft', label: t('report.funnel.statusOption.draft') },
    { value: 'open', label: t('report.funnel.statusOption.open') },
    { value: 'closed', label: t('report.funnel.statusOption.closed') },
    { value: 'on_hold', label: t('report.funnel.statusOption.on_hold') },
    { value: 'filled', label: t('report.funnel.statusOption.filled') },
  ]

  const fetchData = async () => {
    setLoading(true)
    setError(null)
    try {
      const url = new URL(`${REPORT_API}/reports/recruitment-funnel`, window.location.origin)
      if (status) url.searchParams.append('status', status)
      const response = await fetch(url.toString())
      if (!response.ok) throw new Error(t('report.funnel.fetchFailed'))
      const result = await response.json()
      setData(result)
    } catch (err) {
      setError(err instanceof Error ? err.message : t('report.funnel.fetchFailed'))
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    fetchData()
  }, [status])

  const handleExport = () => {
    const filters: Record<string, unknown> = {}
    if (status) filters.status = status
    exportReport('recruitment_funnel', format, filters, true)
  }

  const columns = [
    { key: 'job_title', label: t('report.funnel.col.jobTitle'), width: 150 },
    { key: 'department_name', label: t('report.funnel.col.department'), width: 100 },
    {
      key: 'status',
      label: t('report.funnel.col.status'),
      width: 80,
      align: 'center' as const,
      render: (value: string) => renderStatus(value, t),
    },
    {
      key: 'headcount',
      label: t('report.funnel.col.headcount'),
      width: 80,
      align: 'center' as const,
    },
    {
      key: 'filled_count',
      label: t('report.funnel.col.filled'),
      width: 70,
      align: 'center' as const,
    },
    {
      key: 'candidates_new',
      label: t('report.funnel.col.new'),
      width: 80,
      align: 'center' as const,
      render: (value: number) => value || 0,
    },
    {
      key: 'candidates_screening',
      label: t('report.funnel.col.screening'),
      width: 70,
      align: 'center' as const,
      render: (value: number) => value || 0,
    },
    {
      key: 'candidates_interview',
      label: t('report.funnel.col.interview'),
      width: 70,
      align: 'center' as const,
      render: (value: number) => value || 0,
    },
    {
      key: 'candidates_offered',
      label: t('report.funnel.col.offered'),
      width: 80,
      align: 'center' as const,
      render: (value: number) => value || 0,
    },
    {
      key: 'candidates_hired',
      label: t('report.funnel.col.hired'),
      width: 70,
      align: 'center' as const,
      render: (value: number) => value || 0,
    },
    {
      key: 'candidates_rejected',
      label: t('report.funnel.col.rejected'),
      width: 70,
      align: 'center' as const,
      render: (value: number) => value || 0,
    },
    {
      key: 'conversion_rate',
      label: t('report.funnel.col.conversionRate'),
      width: 80,
      align: 'center' as const,
      render: (value: number) => (
        <Chip
          label={`${value.toFixed(1)}%`}
          size="small"
          color={value > 30 ? 'success' : value > 10 ? 'warning' : 'default'}
        />
      ),
    },
  ]

  const filters = (
    <Grid container spacing={2} sx={{ alignItems: 'center' }}>
      <Grid size={{ xs: 12, sm: 4 }}>
        <FormControl fullWidth>
          <InputLabel>{t('report.funnel.col.status')}</InputLabel>
          <Select value={status} label={t('report.funnel.col.status')} onChange={(e) => setStatus(e.target.value)}>
            {statusOptions.map((opt) => (
              <MenuItem key={opt.value} value={opt.value}>
                {opt.label}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
      </Grid>
    </Grid>
  )

  const stats = data ? (
    <Box sx={{ mb: 2, display: 'flex', gap: 3 }}>
      <Typography variant="body2" color="text.secondary">
        {t('report.funnel.stat.totalJobs')}: <strong>{data.total}</strong>
      </Typography>
      <Typography variant="body2" color="text.secondary">
        {t('report.funnel.stat.totalHeadcount')}: <strong>{data.items.reduce((sum, j) => sum + j.headcount, 0)}</strong>
      </Typography>
      <Typography variant="body2" color="text.secondary">
        {t('report.funnel.stat.totalHired')}: <strong>{data.items.reduce((sum, j) => sum + j.filled_count, 0)}</strong>
      </Typography>
      <Typography variant="body2" color="text.secondary">
        {t('report.funnel.stat.avgConversion')}:{' '}
        <strong>
          {(
            data.items.reduce((sum, j) => sum + j.conversion_rate, 0) / Math.max(data.items.length, 1)
          ).toFixed(1)}
          %
        </strong>
      </Typography>
    </Box>
  ) : null

  return (
    <ReportLayout
      title={t('report.funnel.title')}
      filters={filters}
      onRefresh={fetchData}
      onExport={handleExport}
      exportLoading={exportLoading}
      exportFormat={format}
      onFormatChange={setFormat}
      loading={loading}
      error={error}
    >
      <AIInsightCard status={status} />
      {stats}
      <ReportTable columns={columns} data={data?.items || []} />
    </ReportLayout>
  )
}
