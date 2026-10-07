import { useEffect, useRef, useMemo, useState } from 'react'
import {
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  CircularProgress,
  FormControl,
  InputLabel,
  MenuItem,
  Select,
  Typography,
} from '@mui/material'
import { AutoAwesome as AutoAwesomeIcon } from '@mui/icons-material'
import type { GridColDef } from '@mui/x-data-grid'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { DataTable, PageStats } from '@/components'
import { ReportLayout } from '../components/ReportLayout'
import { renderStatus } from '../components/reportRenderers'
import { useExport } from '../components/useExport'
import { reportApi } from '../api'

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

type AIInsightState = 'idle' | 'running' | 'done' | 'error'

function AIInsightCard({ status }: { status: string }) {
  const { t } = useTranslation()
  const [state, setState] = useState<AIInsightState>('idle')
  const [text, setText] = useState('')
  const [usedAI, setUsedAI] = useState(true)
  const abortRef = useRef<AbortController | null>(null)

  useEffect(() => {
    return () => {
      abortRef.current?.abort()
    }
  }, [])

  const generate = () => {
    abortRef.current?.abort()
    const controller = new AbortController()
    abortRef.current = controller

    setState('running')
    setText('')
    setUsedAI(true)

    let receivedText = false
    reportApi
      .streamFunnelAISummary(
        { status },
        (payload) => {
          if (payload.stage === 'delta' && payload.text) {
            receivedText = true
            setText((prev) => prev + payload.text)
          } else if (payload.stage === 'done') {
            setUsedAI(payload.used_ai ?? false)
            setState('done')
          }
          // 'error' stage without text is a mid-stream notice (e.g. falling
          // back), not fatal - the generator still emits delta/done after it.
        },
        controller.signal,
      )
      .then(() => {
        // Stream closed without a 'done' event.
        setState((prev) => (prev === 'running' ? (receivedText ? 'done' : 'error') : prev))
      })
      .catch(() => {
        if (controller.signal.aborted) return
        setState((prev) => (prev === 'running' && !receivedText ? 'error' : prev))
      })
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
  const queryClient = useQueryClient()
  const [status, setStatus] = useState('')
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

  const { data: items = [], isFetching, isError } = useQuery({
    queryKey: ['reports', 'recruitment-funnel', status],
    queryFn: () => reportApi.getAllPages<RecruitmentFunnel>('/recruitment-funnel', status ? { status } : undefined),
  })

  const countColumn = (field: keyof RecruitmentFunnel, headerName: string): GridColDef<RecruitmentFunnel> => ({
    field,
    headerName,
    width: 90,
    align: 'center',
    headerAlign: 'center',
    valueGetter: (value: number) => value || 0,
  })

  const columns: GridColDef<RecruitmentFunnel>[] = useMemo(() => [
    { field: 'job_title', headerName: t('report.funnel.col.jobTitle'), flex: 1, minWidth: 160 },
    {
      field: 'department_name',
      headerName: t('report.funnel.col.department'),
      width: 140,
      valueGetter: (value: string | null) => value || '-',
    },
    {
      field: 'status',
      headerName: t('report.funnel.col.status'),
      width: 100,
      align: 'center',
      headerAlign: 'center',
      renderCell: (params) => renderStatus(params.value, t),
    },
    countColumn('headcount', t('report.funnel.col.headcount')),
    countColumn('filled_count', t('report.funnel.col.filled')),
    countColumn('candidates_new', t('report.funnel.col.new')),
    countColumn('candidates_screening', t('report.funnel.col.screening')),
    countColumn('candidates_interview', t('report.funnel.col.interview')),
    countColumn('candidates_offered', t('report.funnel.col.offered')),
    countColumn('candidates_hired', t('report.funnel.col.hired')),
    countColumn('candidates_rejected', t('report.funnel.col.rejected')),
    {
      field: 'conversion_rate',
      headerName: t('report.funnel.col.conversionRate'),
      width: 110,
      align: 'center',
      headerAlign: 'center',
      renderCell: (params) => (
        <Chip
          label={`${params.value.toFixed(1)}%`}
          size="small"
          color={params.value > 30 ? 'success' : params.value > 10 ? 'warning' : 'default'}
        />
      ),
    },
  ], [t])

  const avgConversion = items.reduce((sum, j) => sum + j.conversion_rate, 0) / Math.max(items.length, 1)

  return (
    <ReportLayout
      filters={
        <FormControl size="small" sx={{ minWidth: 150 }}>
          <InputLabel>{t('report.funnel.col.status')}</InputLabel>
          <Select value={status} label={t('report.funnel.col.status')} onChange={(e) => setStatus(e.target.value)}>
            {statusOptions.map((opt) => (
              <MenuItem key={opt.value} value={opt.value}>
                {opt.label}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
      }
      onRefresh={() => queryClient.invalidateQueries({ queryKey: ['reports', 'recruitment-funnel'] })}
      onExport={() => exportReport('recruitment_funnel', format, status ? { status } : {}, true)}
      exportLoading={exportLoading}
      exportFormat={format}
      onFormatChange={setFormat}
      error={isError ? t('report.funnel.fetchFailed') : null}
      summary={
        <>
          <AIInsightCard status={status} />
          <PageStats
            items={[
              { label: t('report.funnel.stat.totalJobs'), value: items.length },
              { label: t('report.funnel.stat.totalHeadcount'), value: items.reduce((sum, j) => sum + j.headcount, 0) },
              { label: t('report.funnel.stat.totalHired'), value: items.reduce((sum, j) => sum + j.filled_count, 0) },
              { label: t('report.funnel.stat.avgConversion'), value: `${avgConversion.toFixed(1)}%` },
            ]}
          />
        </>
      }
    >
      <DataTable rows={items} columns={columns} getRowId={(row) => row.job_id} loading={isFetching} initialState={{ pagination: { paginationModel: { pageSize: 20 } } }} />
    </ReportLayout>
  )
}
