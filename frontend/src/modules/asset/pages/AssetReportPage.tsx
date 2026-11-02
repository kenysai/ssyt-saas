import { useState } from 'react'
import {
  Box, Card, CardContent, Typography, Grid, TextField, Table,
  TableHead, TableBody, TableRow, TableCell, TableContainer, Paper,
  Chip, CircularProgress, Stack, ToggleButtonGroup, ToggleButton,
} from '@mui/material'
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

function StatCard({ label, value, color }: { label: string; value: number; color: string }) {
  return (
    <Card>
      <CardContent>
        <Typography variant="h3" sx={{ color, fontWeight: 700 }}>{value}</Typography>
        <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>{label}</Typography>
      </CardContent>
    </Card>
  )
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

  return (
    <Box sx={{ maxWidth: 1200 }}>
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
        <>
          {/* Status summary cards */}
          <Typography variant="h6" sx={{ mb: 2 }}>{t('assetReport.statusOverview')}</Typography>
          {statsLoading ? (
            <CircularProgress size={24} />
          ) : stats ? (
            <Grid container spacing={2} sx={{ mb: 4 }}>
              <Grid size={{ xs: 6, sm: 3 }}>
                <StatCard label={t('assetReport.status.in_stock')} value={stats.in_stock} color="success.main" />
              </Grid>
              <Grid size={{ xs: 6, sm: 3 }}>
                <StatCard label={t('assetReport.status.assigned')} value={stats.assigned} color="info.main" />
              </Grid>
              <Grid size={{ xs: 6, sm: 3 }}>
                <StatCard label={t('assetReport.status.under_repair')} value={stats.under_repair} color="warning.main" />
              </Grid>
              <Grid size={{ xs: 6, sm: 3 }}>
                <StatCard label={t('assetReport.status.retired')} value={stats.retired} color="text.secondary" />
              </Grid>
              <Grid size={{ xs: 6, sm: 3 }}>
                <StatCard label={t('assetReport.status.pending_retire')} value={stats.pending_retire} color="error.main" />
              </Grid>
            </Grid>
          ) : null}

          <Grid container spacing={3}>
            {/* By type */}
            <Grid size={{ xs: 12, md: 5 }}>
              <Typography variant="h6" sx={{ mb: 1.5 }}>{t('assetReport.byType')}</Typography>
              <TableContainer component={Paper} variant="outlined">
                <Table size="small">
                  <TableHead>
                    <TableRow>
                      <TableCell>{t('assetReport.col.deviceType')}</TableCell>
                      <TableCell align="right">{t('assetReport.col.count')}</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {stats?.by_type?.length ? stats.by_type.map(tc => (
                      <TableRow key={tc.asset_type}>
                        <TableCell>{ASSET_TYPE_LABELS[tc.asset_type]}</TableCell>
                        <TableCell align="right">{tc.count}</TableCell>
                      </TableRow>
                    )) : (
                      <TableRow>
                        <TableCell colSpan={2} align="center">
                          <Typography variant="body2" color="text.secondary">{t('assetReport.noData')}</Typography>
                        </TableCell>
                      </TableRow>
                    )}
                  </TableBody>
                </Table>
              </TableContainer>
            </Grid>

            {/* By employee */}
            <Grid size={{ xs: 12, md: 7 }}>
              <Typography variant="h6" sx={{ mb: 1.5 }}>{t('assetReport.byEmployee')}</Typography>
              <TableContainer component={Paper} variant="outlined" sx={{ maxHeight: 420, overflow: 'auto' }}>
                <Table size="small" stickyHeader>
                  <TableHead>
                    <TableRow>
                      <TableCell>{t('assetReport.col.employee')}</TableCell>
                      <TableCell>{t('assetReport.col.heldDevices')}</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {stats?.by_employee?.length ? stats.by_employee.map(ea => (
                      <TableRow key={ea.employee_id}>
                        <TableCell sx={{ whiteSpace: 'nowrap' }}>{ea.employee_name}</TableCell>
                        <TableCell>
                          <Stack direction="row" spacing={0.5} sx={{ flexWrap: 'wrap', gap: 0.5 }}>
                            {ea.assets.map((name, i) => (
                              <Chip key={i} size="small" label={name} variant="outlined" />
                            ))}
                          </Stack>
                        </TableCell>
                      </TableRow>
                    )) : (
                      <TableRow>
                        <TableCell colSpan={2} align="center">
                          <Typography variant="body2" color="text.secondary">{t('assetReport.noAssigned')}</Typography>
                        </TableCell>
                      </TableRow>
                    )}
                  </TableBody>
                </Table>
              </TableContainer>
            </Grid>
          </Grid>
        </>
      ) : (
        <>
          <Typography variant="h6" sx={{ mb: 2 }}>{t('assetReport.snapshot')}</Typography>
          {snapshotDate && (
            snapshotLoading ? (
              <CircularProgress size={24} />
            ) : (
              <TableContainer component={Paper} variant="outlined">
                <Table size="small">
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
                    {snapshot.length ? snapshot.map(s => (
                      <TableRow key={s.id}>
                        <TableCell>{s.name}</TableCell>
                        <TableCell>{s.serial_number ?? '-'}</TableCell>
                        <TableCell>{ASSET_TYPE_LABELS[s.asset_type]}</TableCell>
                        <TableCell>{[s.brand, s.model].filter(Boolean).join(' ') || '-'}</TableCell>
                        <TableCell>
                          <Chip size="small" label={ASSET_STATUS_LABELS[s.status]} color={STATUS_COLORS[s.status]} />
                        </TableCell>
                        <TableCell>{s.assignee_name ?? '-'}</TableCell>
                      </TableRow>
                    )) : (
                      <TableRow>
                        <TableCell colSpan={6} align="center">
                          <Typography variant="body2" color="text.secondary">{t('assetReport.noSnapshotData')}</Typography>
                        </TableCell>
                      </TableRow>
                    )}
                  </TableBody>
                </Table>
              </TableContainer>
            )
          )}
        </>
      )}
    </Box>
  )
}
