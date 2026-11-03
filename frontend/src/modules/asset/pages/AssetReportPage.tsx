import { useMemo, useState } from 'react'
import {
  Box, Card, Typography, TextField, Table, TableHead, TableBody, TableRow, TableCell,
  TableContainer, Chip, CircularProgress, Stack, ToggleButtonGroup, ToggleButton,
  Tooltip, InputAdornment, Avatar,
} from '@mui/material'
import { Search as SearchIcon } from '@mui/icons-material'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { PageToolbar, CONTROL_HEIGHT } from '../../../components/PageToolbar'
import { assetApi, AssetStatus, ASSET_TYPE_LABELS, ASSET_STATUS_LABELS } from '../api'

const STATUS_COLORS: Record<AssetStatus, 'default' | 'success' | 'warning' | 'error' | 'info'> = {
  in_stock: 'success',
  assigned: 'info',
  under_repair: 'warning',
  pending_retire: 'error',
  retired: 'default',
}

const STATUS_ORDER: AssetStatus[] = ['in_stock', 'assigned', 'under_repair', 'pending_retire', 'retired']
const STATUS_PALETTE: Record<AssetStatus, string> = {
  in_stock: 'success.main',
  assigned: 'info.main',
  under_repair: 'warning.main',
  pending_retire: 'error.main',
  retired: 'text.disabled',
}

// Held devices past this many collapse into a "+N" chip whose tooltip lists them all.
const TYPE_PALETTE = ['primary.main', 'info.main', 'success.main', 'warning.main', 'secondary.main', 'error.main', 'text.disabled']

const MAX_CHIPS = 3

function StatCard({ label, value, color }: { label: string; value: number; color: string }) {
  return (
    <Card variant="outlined" sx={{ p: 2, position: 'relative', overflow: 'hidden', minWidth: 0 }}>
      <Box sx={{ position: 'absolute', left: 0, top: 0, bottom: 0, width: 4, bgcolor: color }} />
      <Typography variant="body2" color="text.secondary" noWrap>{label}</Typography>
      <Typography sx={{ fontSize: 28, fontWeight: 700, lineHeight: 1.3, fontVariantNumeric: 'tabular-nums' }}>
        {value}
      </Typography>
    </Card>
  )
}

function Section({ title, extra, children }: { title: string; extra?: React.ReactNode; children: React.ReactNode }) {
  return (
    <Card variant="outlined" sx={{ minWidth: 0, minHeight: 0, height: '100%', display: 'flex', flexDirection: 'column' }}>
      <Stack direction="row" sx={{ px: 2, py: 1.5, alignItems: 'center', justifyContent: 'space-between', gap: 2, flexShrink: 0, borderBottom: 1, borderColor: 'divider' }}>
        <Typography variant="subtitle1" sx={{ fontWeight: 600 }}>{title}</Typography>
        {extra}
      </Stack>
      <Box sx={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>{children}</Box>
    </Card>
  )
}

function Empty({ text }: { text: string }) {
  return <Typography variant="body2" color="text.secondary" sx={{ py: 5, textAlign: 'center' }}>{text}</Typography>
}

function getTodayDateString() {
  return new Date().toISOString().slice(0, 10)
}

export function AssetReportPage() {
  const { t } = useTranslation()
  const [viewMode, setViewMode] = useState<'overview' | 'snapshot'>('overview')
  const [snapshotDate, setSnapshotDate] = useState(getTodayDateString)

  const { data: statsData, isLoading: statsLoading } = useQuery({
    queryKey: ['assets', 'stats'],
    queryFn: () => assetApi.stats(),
  })

  const { data: snapshotData, isLoading: snapshotLoading } = useQuery({
    queryKey: ['assets', 'snapshot', snapshotDate],
    queryFn: () => assetApi.snapshot(snapshotDate),
    enabled: viewMode === 'snapshot' && !!snapshotDate,
  })

  const stats = statsData?.success ? statsData.data : null
  const snapshot = snapshotData?.success ? snapshotData.data : []
  const [empQuery, setEmpQuery] = useState('')
  const total = stats ? STATUS_ORDER.reduce((n, st) => n + stats[st], 0) : 0
  const typeTotal = stats?.by_type?.reduce((n, tc) => n + tc.count, 0) ?? 0
  const employees = useMemo(() => {
    const q = empQuery.trim().toLowerCase()
    const all = stats?.by_employee ?? []
    return q ? all.filter(e => e.employee_name.toLowerCase().includes(q)) : all
  }, [stats, empQuery])

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%', minHeight: 0 }}>
      <PageToolbar
        filters={
          <>
            <ToggleButtonGroup
              size="small"
              exclusive
              value={viewMode}
              onChange={(_, v) => { if (v) setViewMode(v) }}
              sx={{ '& .MuiToggleButton-root': { height: CONTROL_HEIGHT, px: 2 } }}
            >
              <ToggleButton value="overview">{t('assetReport.viewOverview')}</ToggleButton>
              <ToggleButton value="snapshot">{t('assetReport.viewSnapshot')}</ToggleButton>
            </ToggleButtonGroup>
            {viewMode === 'snapshot' && (
              <TextField
                label={t('assetReport.selectDate')}
                type="date"
                value={snapshotDate}
                onChange={e => setSnapshotDate(e.target.value)}
                slotProps={{ inputLabel: { shrink: true } }}
                size="small"
                sx={{ width: 200 }}
              />
            )}
          </>
        }
      />

      {viewMode === 'overview' ? (
        <Box sx={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column', gap: 2 }}>
          {statsLoading ? (
            <CircularProgress size={24} />
          ) : stats ? (
            <Box sx={{ display: 'grid', flexShrink: 0, gap: 2, gridTemplateColumns: { xs: 'repeat(2, 1fr)', md: 'repeat(6, 1fr)' } }}>
              <StatCard label={t('assetReport.total')} value={total} color="primary.main" />
              {STATUS_ORDER.map(st => (
                <StatCard key={st} label={t(`assetReport.status.${st}`)} value={stats[st]} color={STATUS_PALETTE[st]} />
              ))}
            </Box>
          ) : null}

          <Box sx={{ flex: 1, minHeight: 0, display: 'grid', gap: 2, gridTemplateRows: 'auto minmax(0, 1fr)', gridTemplateColumns: 'minmax(0, 1fr)' }}>
            <Section title={t('assetReport.byType')}>
              {stats?.by_type?.length ? (
                <Box sx={{ p: 2 }}>
                  <Box sx={{ display: 'flex', height: 10, borderRadius: 5, overflow: 'hidden', bgcolor: 'action.hover' }}>
                    {stats.by_type.map((tc, i) => (
                      <Tooltip key={tc.asset_type} title={`${ASSET_TYPE_LABELS[tc.asset_type]} ${tc.count}`}>
                        <Box sx={{ flexGrow: tc.count, bgcolor: TYPE_PALETTE[i % TYPE_PALETTE.length] }} />
                      </Tooltip>
                    ))}
                  </Box>
                  <Box sx={{ display: 'flex', flexWrap: 'wrap', columnGap: 3, rowGap: 1, mt: 1.5 }}>
                    {stats.by_type.map((tc, i) => {
                      const pct = typeTotal ? Math.round((tc.count / typeTotal) * 100) : 0
                      return (
                        <Stack key={tc.asset_type} direction="row" spacing={1} sx={{ alignItems: 'center' }}>
                          <Box sx={{ width: 8, height: 8, borderRadius: '50%', flexShrink: 0, bgcolor: TYPE_PALETTE[i % TYPE_PALETTE.length] }} />
                          <Typography variant="body2" color="text.secondary">{ASSET_TYPE_LABELS[tc.asset_type]}</Typography>
                          <Typography variant="body2" sx={{ fontWeight: 600, fontVariantNumeric: 'tabular-nums' }}>{tc.count}</Typography>
                          <Typography variant="caption" color="text.secondary" sx={{ fontVariantNumeric: 'tabular-nums' }}>{pct}%</Typography>
                        </Stack>
                      )
                    })}
                  </Box>
                </Box>
              ) : <Empty text={t('assetReport.noData')} />}
            </Section>

            <Section
              title={`${t('assetReport.byEmployee')}${stats?.by_employee?.length ? ` · ${stats.by_employee.length}` : ''}`}
              extra={
                <TextField
                  size="small"
                  placeholder={t('assetReport.searchEmployee')}
                  value={empQuery}
                  onChange={e => setEmpQuery(e.target.value)}
                  sx={{ width: 220 }}
                  slotProps={{ input: { startAdornment: <InputAdornment position="start"><SearchIcon fontSize="small" /></InputAdornment> } }}
                />
              }
            >
              {employees.length ? (
                <TableContainer sx={{ flex: 1, minHeight: 0 }}>
                  <Table size="small" stickyHeader>
                    <TableHead>
                      <TableRow>
                        <TableCell>{t('assetReport.col.employee')}</TableCell>
                        <TableCell align="right" sx={{ width: 72 }}>{t('assetReport.col.count')}</TableCell>
                        <TableCell>{t('assetReport.col.heldDevices')}</TableCell>
                      </TableRow>
                    </TableHead>
                    <TableBody>
                      {employees.map(ea => (
                        <TableRow key={ea.employee_id} hover>
                          <TableCell sx={{ whiteSpace: 'nowrap' }}>
                            <Stack direction="row" spacing={1} sx={{ alignItems: 'center' }}>
                              <Avatar sx={{ width: 24, height: 24, fontSize: 12 }}>{ea.employee_name.slice(0, 1)}</Avatar>
                              <span>{ea.employee_name}</span>
                            </Stack>
                          </TableCell>
                          <TableCell align="right" sx={{ fontVariantNumeric: 'tabular-nums', fontWeight: 600 }}>{ea.assets.length}</TableCell>
                          <TableCell>
                            <Stack direction="row" sx={{ gap: 0.5, flexWrap: 'nowrap', minWidth: 0 }}>
                              {ea.assets.slice(0, MAX_CHIPS).map((name, i) => (
                                <Chip key={i} size="small" label={name} variant="outlined" sx={{ maxWidth: 150 }} />
                              ))}
                              {ea.assets.length > MAX_CHIPS && (
                                <Tooltip title={ea.assets.join('、')}>
                                  <Chip size="small" label={t('assetReport.more', { count: ea.assets.length - MAX_CHIPS })} />
                                </Tooltip>
                              )}
                            </Stack>
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </TableContainer>
              ) : <Empty text={empQuery ? t('assetReport.noMatch') : t('assetReport.noAssigned')} />}
            </Section>
          </Box>
        </Box>
      ) : (
        <Section
          title={t('assetReport.snapshot')}
          extra={snapshotDate && !snapshotLoading ? (
            <Typography variant="body2" color="text.secondary">{t('assetReport.snapshotCount', { count: snapshot.length })}</Typography>
          ) : undefined}
        >
          {snapshotLoading ? (
            <Box sx={{ p: 3 }}><CircularProgress size={24} /></Box>
          ) : snapshot.length ? (
            <TableContainer sx={{ flex: 1, minHeight: 0 }}>
              <Table size="small" stickyHeader>
                <TableHead>
                  <TableRow>
                    <TableCell>{t('assetReport.col.deviceName')}</TableCell>
                    <TableCell>{t('assetReport.col.serialNumber')}</TableCell>
                    <TableCell>{t('assetReport.col.type')}</TableCell>
                    <TableCell>{t('assetReport.col.brandModel')}</TableCell>
                    <TableCell>{t('assetReport.col.status')}</TableCell>
                    <TableCell>{t('assetReport.col.assignee')}</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {snapshot.map(s => (
                    <TableRow key={s.id} hover>
                      <TableCell>{s.name}</TableCell>
                      <TableCell sx={{ fontFamily: 'monospace' }}>{s.serial_number ?? '-'}</TableCell>
                      <TableCell>{ASSET_TYPE_LABELS[s.asset_type]}</TableCell>
                      <TableCell>{[s.brand, s.model].filter(Boolean).join(' ') || '-'}</TableCell>
                      <TableCell>
                        <Chip size="small" label={ASSET_STATUS_LABELS[s.status]} color={STATUS_COLORS[s.status]} />
                      </TableCell>
                      <TableCell>{s.assignee_name ?? '-'}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </TableContainer>
          ) : <Empty text={t('assetReport.noSnapshotData')} />}
        </Section>
      )}
    </Box>
  )
}
