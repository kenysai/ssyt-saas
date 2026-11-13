import { useMemo, useState } from 'react'
import { Avatar, Button, Input, Spin, Tag, Tooltip } from 'antd'
import { SearchOutlined } from '@ant-design/icons'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { FilterBar } from '../../../components/antd/FilterBar'
import { Box, Field, Table, Td, Text, Th } from '@/ui'
import { assetApi, AssetStatus, ASSET_TYPE_LABELS, ASSET_STATUS_LABELS } from '../api'
import palette from '@/theme/palette'

// MUI's `info` grey-blue is antd's `processing` tag.
const STATUS_COLORS: Record<AssetStatus, 'default' | 'success' | 'warning' | 'error' | 'processing'> = {
  in_stock: 'success',
  assigned: 'processing',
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

// A bordered panel: the outlined card these sections were drawn as.
const CARD = { border: '1px solid', borderColor: 'divider', borderRadius: '12px', backgroundColor: palette.background.paper }

function StatCard({ label, value, color }: { label: string; value: number; color: string }) {
  return (
    <Box sx={{ ...CARD, p: 2, position: 'relative', overflow: 'hidden', minWidth: 0 }}>
      <Box sx={{ position: 'absolute', left: 0, top: 0, bottom: 0, width: 4, bgcolor: color }} />
      <Text variant="body2" color="text.secondary" noWrap>{label}</Text>
      <Text sx={{ fontSize: 28, fontWeight: 700, lineHeight: 1.3, fontVariantNumeric: 'tabular-nums' }}>
        {value}
      </Text>
    </Box>
  )
}

function Section({ title, extra, children }: { title: string; extra?: React.ReactNode; children: React.ReactNode }) {
  return (
    <Box sx={{ ...CARD, minWidth: 0, minHeight: 0, height: '100%', display: 'flex', flexDirection: 'column' }}>
      <Box sx={{ display: 'flex', px: 2, py: 1.5, alignItems: 'center', justifyContent: 'space-between', gap: 2, flexShrink: 0, borderBottom: '1px solid', borderColor: 'divider' }}>
        <Text variant="subtitle1" sx={{ fontWeight: 600 }}>{title}</Text>
        {extra}
      </Box>
      <Box sx={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>{children}</Box>
    </Box>
  )
}

function Empty({ text }: { text: string }) {
  return <Text variant="body2" color="text.secondary" sx={{ py: 5, textAlign: 'center' }}>{text}</Text>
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

  // The two views are one of a pair, so each is a button of its own: the chosen one is the primary one.
  const VIEWS = [
    { key: 'overview', label: t('assetReport.viewOverview') },
    { key: 'snapshot', label: t('assetReport.viewSnapshot') },
  ] as const

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%', minHeight: 0 }}>
      <FilterBar
        filters={
          <>
            <Box role="group" sx={{ display: 'flex', gap: 1, alignItems: 'center' }}>
              {VIEWS.map(v => (
                <Button
                  key={v.key}
                  size="small"
                  type={viewMode === v.key ? 'primary' : 'default'}
                  aria-pressed={viewMode === v.key}
                  onClick={() => setViewMode(v.key)}
                >
                  {v.label}
                </Button>
              ))}
            </Box>
            {viewMode === 'snapshot' && (
              <Field>
                {/* A browser draws no placeholder in a date input, so the name sits in front of the value (antd's prefix). */}
                <Input
                  aria-label={t('assetReport.selectDate')}
                  prefix={t('assetReport.selectDate')}
                  type="date"
                  size="small"
                  style={{ width: 200 }}
                  value={snapshotDate}
                  onChange={e => setSnapshotDate(e.target.value)}
                />
              </Field>
            )}
          </>
        }
      />

      {viewMode === 'overview' ? (
        <Box sx={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column', gap: 2 }}>
          {statsLoading ? (
            <Spin />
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
                  <Box sx={{ display: 'flex', height: 10, borderRadius: '999px', overflow: 'hidden', bgcolor: 'grey.100' }}>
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
                        <Box key={tc.asset_type} sx={{ display: 'flex', gap: 1, alignItems: 'center' }}>
                          <Box sx={{ width: 8, height: 8, borderRadius: '50%', flexShrink: 0, bgcolor: TYPE_PALETTE[i % TYPE_PALETTE.length] }} />
                          <Text variant="body2" color="text.secondary">{ASSET_TYPE_LABELS[tc.asset_type]}</Text>
                          <Text variant="body2" sx={{ fontWeight: 600, fontVariantNumeric: 'tabular-nums' }}>{tc.count}</Text>
                          <Text variant="caption" color="text.secondary" sx={{ fontVariantNumeric: 'tabular-nums' }}>{pct}%</Text>
                        </Box>
                      )
                    })}
                  </Box>
                </Box>
              ) : <Empty text={t('assetReport.noData')} />}
            </Section>

            <Section
              title={`${t('assetReport.byEmployee')}${stats?.by_employee?.length ? ` · ${stats.by_employee.length}` : ''}`}
              extra={
                <Input
                  size="small"
                  placeholder={t('assetReport.searchEmployee')}
                  value={empQuery}
                  onChange={e => setEmpQuery(e.target.value)}
                  style={{ width: 220 }}
                  prefix={<SearchOutlined aria-hidden style={{ fontSize: 12 }} />}
                />
              }
            >
              {employees.length ? (
                <Box sx={{ flex: 1, minHeight: 0, overflow: 'auto' }}>
                  <Table>
                    <thead>
                      <tr>
                        <Th>{t('assetReport.col.employee')}</Th>
                        <Th align="right" sx={{ width: 72 }}>{t('assetReport.col.count')}</Th>
                        <Th>{t('assetReport.col.heldDevices')}</Th>
                      </tr>
                    </thead>
                    <tbody>
                      {employees.map(ea => (
                        <tr key={ea.employee_id}>
                          <Td sx={{ whiteSpace: 'nowrap' }}>
                            <Box sx={{ display: 'flex', gap: 1, alignItems: 'center' }}>
                              <Avatar size={24} style={{ fontSize: 12 }}>{ea.employee_name.slice(0, 1)}</Avatar>
                              <span>{ea.employee_name}</span>
                            </Box>
                          </Td>
                          <Td align="right" sx={{ fontVariantNumeric: 'tabular-nums', fontWeight: 600 }}>{ea.assets.length}</Td>
                          <Td>
                            <Box sx={{ display: 'flex', gap: 0.5, flexWrap: 'nowrap', minWidth: 0 }}>
                              {ea.assets.slice(0, MAX_CHIPS).map((name, i) => (
                                <Tag key={i} variant="outlined" style={{ maxWidth: 150 }}>{name}</Tag>
                              ))}
                              {ea.assets.length > MAX_CHIPS && (
                                <Tooltip title={ea.assets.join('、')}>
                                  <Tag>{t('assetReport.more', { count: ea.assets.length - MAX_CHIPS })}</Tag>
                                </Tooltip>
                              )}
                            </Box>
                          </Td>
                        </tr>
                      ))}
                    </tbody>
                  </Table>
                </Box>
              ) : <Empty text={empQuery ? t('assetReport.noMatch') : t('assetReport.noAssigned')} />}
            </Section>
          </Box>
        </Box>
      ) : (
        <Section
          title={t('assetReport.snapshot')}
          extra={snapshotDate && !snapshotLoading ? (
            <Text variant="body2" color="text.secondary">{t('assetReport.snapshotCount', { count: snapshot.length })}</Text>
          ) : undefined}
        >
          {snapshotLoading ? (
            <Box sx={{ p: 3 }}><Spin /></Box>
          ) : snapshot.length ? (
            <Box sx={{ flex: 1, minHeight: 0, overflow: 'auto' }}>
              <Table>
                <thead>
                  <tr>
                    <Th>{t('assetReport.col.deviceName')}</Th>
                    <Th>{t('assetReport.col.serialNumber')}</Th>
                    <Th>{t('assetReport.col.type')}</Th>
                    <Th>{t('assetReport.col.brandModel')}</Th>
                    <Th>{t('assetReport.col.status')}</Th>
                    <Th>{t('assetReport.col.assignee')}</Th>
                  </tr>
                </thead>
                <tbody>
                  {snapshot.map(s => (
                    <tr key={s.id}>
                      <Td>{s.name}</Td>
                      <Td sx={{ fontFamily: 'monospace' }}>{s.serial_number ?? '-'}</Td>
                      <Td>{ASSET_TYPE_LABELS[s.asset_type]}</Td>
                      <Td>{[s.brand, s.model].filter(Boolean).join(' ') || '-'}</Td>
                      <Td>
                        <Tag color={STATUS_COLORS[s.status]}>{ASSET_STATUS_LABELS[s.status]}</Tag>
                      </Td>
                      <Td>{s.assignee_name ?? '-'}</Td>
                    </tr>
                  ))}
                </tbody>
              </Table>
            </Box>
          ) : <Empty text={t('assetReport.noSnapshotData')} />}
        </Section>
      )}
    </Box>
  )
}
