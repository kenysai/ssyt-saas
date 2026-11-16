import { useMemo, useState, type ReactNode } from 'react'
import { Alert, Button, Form, Input, Modal, Spin, Tag } from 'antd'
import { DownloadOutlined as DownloadIcon, LockOutlined as LockIcon, ReloadOutlined as RefreshIcon } from '@ant-design/icons'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router-dom'
import { ConfirmDialog, ListPageShell, PageStats, useToast } from '@/components'
import { FilterSelect } from '@/components/antd/FilterControls'
import { Box, Table, Td, Text, Th } from '@/ui'
import { useAuthStore } from '@/store/authStore'
import { apiErrorMessage } from '@/utils/apiError'
import { formatDateTime } from '@/utils/date'
import { settlementApi, type SettlementAnomaly, type SettlementLine } from '../api'
import { BUMatrix } from '../components/BUMatrix'
import { money } from '../money'

const currentMonth = () => {
  const now = new Date()
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
}

const manmonths = (n: number) => n.toFixed(3)

// A titled block of the page: the matrix, the details, the corrections, the things to fix.
function Section({ title, extra, children }: { title: string; extra?: ReactNode; children: ReactNode }) {
  return (
    <Box sx={{ p: 2, mb: 2, border: '1px solid', borderColor: 'divider', borderRadius: 1, bgcolor: 'background.paper' }}>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 1 }}>
        <Text variant="subtitle2">{title}</Text>
        {extra}
      </Box>
      {children}
    </Box>
  )
}

// The months one BU works for another: who pays whom, per person and project, and what stops a month from closing.
// A draft is priced on every read (so a corrected assignment or a new price shows up at once); a closed month is the
// lines its close wrote, and nothing on this page can change them.
export function SettlementPage() {
  const toast = useToast()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  const canManage = useAuthStore((s) => s.hasPermission('settlement:manage'))
  const [month, setMonth] = useState(currentMonth)
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [correctionMonth, setCorrectionMonth] = useState<string | null>(null)
  // The reason for the correction lives in the form: the dialog sends it and nothing else.
  const [correctionForm] = Form.useForm<{ reason: string }>()
  const correctionReason = Form.useWatch('reason', correctionForm) ?? ''
  const [format, setFormat] = useState<'xlsx' | 'csv'>('xlsx')

  const { data, isError } = useQuery({
    queryKey: ['settlement-month', month],
    queryFn: () => settlementApi.month(month),
    enabled: !!month,
  })
  const view = data?.success ? data.data : undefined
  const lines = useMemo(() => view?.lines ?? [], [view])
  const regular = useMemo(() => lines.filter((l) => l.kind === 'regular'), [lines])
  const adjustments = useMemo(() => lines.filter((l) => l.kind === 'adjustment'), [lines])
  const anomalies = useMemo(() => view?.anomalies ?? [], [view])

  const closeMutation = useMutation({
    mutationFn: () => settlementApi.closeMonth(month),
    onSuccess: () => {
      toast.success(t('settlement.month.toast.closeSuccess', { month }))
      setConfirmOpen(false)
      queryClient.invalidateQueries({ queryKey: ['settlement-month'] })
    },
    // 409 names the month that has to be closed first, or the anomaly that blocked it, so it is shown as is.
    onError: (e) => toast.error(apiErrorMessage(e, t('settlement.month.toast.closeError'))),
  })

  const correctionMutation = useMutation({
    mutationFn: (values: { reason: string }) => settlementApi.correctContext(correctionMonth!, values.reason.trim()),
    onSuccess: () => {
      toast.success(t('settlement.correction.success'))
      setCorrectionMonth(null)
      correctionForm.resetFields()
      queryClient.invalidateQueries({ queryKey: ['settlement-month'] })
    },
    onError: (e) => toast.error(apiErrorMessage(e, t('settlement.correction.error'))),
  })

  const exportMutation = useMutation({
    mutationFn: () => settlementApi.exportMonth(month, format),
    onError: (e) => toast.error(apiErrorMessage(e, t('settlement.month.toast.exportError'))),
  })

  const levelLabel = (level: string) => (level ? t(`employee.baseLevel.${level}`, { defaultValue: level }) : '-')

  // The fix of an anomaly lives in the org data: the person's assignment of the month, the project's BU, or the price
  // list (which is a tab of the settings page, so it has no address of its own).
  const fixOf = (a: SettlementAnomaly) => {
    switch (a.reason) {
      case 'no_department':
      case 'no_supply_bu':
        return { label: t('settlement.month.anomaly.fixEmployee'), to: `/employees?view=${a.employee_id}` }
      case 'project_missing':
      case 'project_without_bu':
        return { label: t('settlement.month.anomaly.fixProject'), to: '/projects' }
      default:
        return null
    }
  }

  const closed = view?.status === 'closed'
  const blocked = view?.blocked_reason

  // One row of the detail table; an adjustment leads with the month it corrects.
  const lineRow = (line: SettlementLine, adjustment: boolean) => (
    <tr key={line.id}>
      {adjustment && <Td sx={{ whiteSpace: 'nowrap' }}>{line.adjusts_month}</Td>}
      <Td sx={{ whiteSpace: 'nowrap' }}>{line.employee_name}</Td>
      <Td sx={{ whiteSpace: 'nowrap' }}>{line.employee_no || '-'}</Td>
      <Td>{line.project_name}</Td>
      <Td sx={{ whiteSpace: 'nowrap' }}>{line.supply_bu.name}</Td>
      <Td sx={{ whiteSpace: 'nowrap' }}>{line.demand_bu.name}</Td>
      <Td sx={{ whiteSpace: 'nowrap' }}>{levelLabel(line.base_level)}</Td>
      <Td align="right" sx={{ fontVariantNumeric: 'tabular-nums' }}>{manmonths(line.manmonths)}</Td>
      <Td align="right" sx={{ fontVariantNumeric: 'tabular-nums' }}>{money(line.rate)}</Td>
      <Td align="right" sx={{ fontVariantNumeric: 'tabular-nums' }}>{money(line.amount)}</Td>
    </tr>
  )

  const detailHead = (adjustment: boolean) => (
    <thead>
      <tr>
        {adjustment && <Th>{t('settlement.month.col.adjustsMonth')}</Th>}
        <Th>{t('settlement.month.col.employee')}</Th>
        <Th>{t('settlement.month.col.employeeNo')}</Th>
        <Th>{t('settlement.month.col.project')}</Th>
        <Th>{t('settlement.month.col.supplyBU')}</Th>
        <Th>{t('settlement.month.col.demandBU')}</Th>
        <Th>{t('settlement.month.col.level')}</Th>
        <Th align="right">{t('settlement.month.col.manmonths')}</Th>
        <Th align="right">{t('settlement.month.col.rate')}</Th>
        <Th align="right">{t('settlement.month.col.amount')}</Th>
      </tr>
    </thead>
  )

  return (
    <ListPageShell
      filters={
        <>
          {/* A browser draws no placeholder in a month input, so the name sits in front of the value (antd's prefix). */}
          <Input style={{ width: 160 }}
            aria-label={t('settlement.month.filter.month')}
            prefix={t('settlement.month.filter.month')}
            type="month"
            value={month}
            onChange={(e) => setMonth(e.target.value)}
          />
          {view && (
            <Tag color={closed ? 'success' : 'default'} data-testid="settlement-status">
              {t(`settlement.month.status.${view.status}`)}
            </Tag>
          )}
          {closed && view.closed_at && (
            <Text variant="body2" color="text.secondary" data-testid="settlement-closed-by">
              {t('settlement.month.closedBy', { name: view.closed_by_name || '-', time: formatDateTime(view.closed_at) })}
            </Text>
          )}
        </>
      }
      actions={
        <>
          <Button
            type="primary"
            icon={<LockIcon aria-hidden />}
            disabled={!canManage || !view?.can_close || closeMutation.isPending}
            onClick={() => setConfirmOpen(true)}
            data-testid="settlement-close"
          >
            {t('settlement.month.action.close')}
          </Button>
          {canManage && closed && (
            <Button onClick={() => { correctionForm.resetFields(); setCorrectionMonth(month) }}>
              {t('settlement.correction.title')}
            </Button>
          )}
          <FilterSelect
            label={t('report.layout.format')}
            style={{ minWidth: 100 }}
            value={format}
            onChange={(value: 'xlsx' | 'csv') => setFormat(value)}
            options={[{ value: 'xlsx', label: 'Excel' }, { value: 'csv', label: 'CSV' }]}
          />
          <Button
            icon={exportMutation.isPending ? <Spin size="small" /> : <DownloadIcon aria-hidden />}
            disabled={!view || exportMutation.isPending}
            onClick={() => exportMutation.mutate()}
            data-testid="settlement-export"
          >
            {t(exportMutation.isPending ? 'report.layout.exporting' : 'report.layout.export')}
          </Button>
          <Button
            icon={<RefreshIcon aria-hidden />}
            onClick={() => queryClient.invalidateQueries({ queryKey: ['settlement-month', month] })}
          >
            {t('common.action.refresh')}
          </Button>
        </>
      }
    >
      <Box sx={{ height: '100%', overflow: 'auto' }}>
        {isError && <Alert type="error" style={{ marginBottom: 16 }} title={t('settlement.month.message.fetchFailed')} />}
        {blocked === 'before_launch' && (
          <Alert type="info" style={{ marginBottom: 16 }} data-testid="settlement-blocked-launch"
            title={t('settlement.month.blocked.beforeLaunch')} />
        )}
        {blocked === 'order' && view?.closed_through && (
          <Alert type="warning" style={{ marginBottom: 16 }} data-testid="settlement-blocked-order"
            title={t('settlement.month.blocked.order', { month: view.closed_through })} />
        )}
        {blocked === 'anomalies' && (
          <Alert type="warning" style={{ marginBottom: 16 }} data-testid="settlement-blocked-anomalies"
            title={t(anomalies.length > 0 ? 'settlement.month.blocked.anomalies' : 'settlement.month.blocked.anomaliesHidden', {
              count: anomalies.length,
            })} />
        )}
        <Box sx={{ mb: 2 }}>
          <PageStats
            items={[
              { label: t('settlement.month.stat.total'), value: money(view?.total ?? 0), color: 'info' },
              { label: t('settlement.month.stat.lines'), value: regular.length },
              { label: t('settlement.month.stat.adjustments'), value: adjustments.length },
              {
                label: t('settlement.month.stat.anomalies'),
                value: anomalies.length,
                color: anomalies.length > 0 ? 'error' : undefined,
              },
            ]}
          />
        </Box>

        <Section
          title={t('settlement.month.matrix.title')}
          extra={<Text variant="caption" color="text.secondary">{t('settlement.month.matrix.hint')}</Text>}
        >
          <BUMatrix lines={lines} />
        </Section>

        <Section title={t('settlement.month.section.lines')}>
          {regular.length === 0 ? (
            <Text variant="body2" color="text.secondary">{t('settlement.month.message.empty')}</Text>
          ) : (
            <Box sx={{ overflowX: 'auto' }}>
              <Table>
                {detailHead(false)}
                <tbody>{regular.map((line) => lineRow(line, false))}</tbody>
              </Table>
            </Box>
          )}
        </Section>

        {adjustments.length > 0 && (
          <Section
            title={t('settlement.month.section.adjustments')}
            extra={<Text variant="caption" color="text.secondary">{t('settlement.month.section.adjustmentsHint')}</Text>}
          >
            <Box sx={{ overflowX: 'auto' }}>
              <Table>
                {detailHead(true)}
                <tbody>{adjustments.map((line) => lineRow(line, true))}</tbody>
              </Table>
            </Box>
          </Section>
        )}

        {anomalies.length > 0 && (
          <Section
            title={t('settlement.month.section.anomalies')}
            extra={<Text variant="caption" color="text.secondary">{t('settlement.month.section.anomaliesHint')}</Text>}
          >
            <Box sx={{ overflowX: 'auto' }}>
              <Table>
                <thead>
                  <tr>
                    <Th>{t('settlement.month.col.month')}</Th>
                    <Th>{t('settlement.month.col.employee')}</Th>
                    <Th>{t('settlement.month.col.project')}</Th>
                    <Th>{t('settlement.month.col.department')}</Th>
                    <Th>{t('settlement.month.col.reason')}</Th>
                    <Th align="right">{t('settlement.month.col.manmonths')}</Th>
                    <Th>{t('settlement.month.col.action')}</Th>
                  </tr>
                </thead>
                <tbody>
                  {anomalies.map((a) => {
                    const fix = fixOf(a)
                    return (
                      <tr key={`${a.month}-${a.employee_id}-${a.project_id}-${a.reason}`}>
                        <Td sx={{ whiteSpace: 'nowrap' }}>{a.month}</Td>
                        <Td sx={{ whiteSpace: 'nowrap' }}>{a.employee_name}</Td>
                        <Td>{a.project_name || '-'}</Td>
                        <Td>{a.department_name || '-'}</Td>
                        <Td>{t(`settlement.month.reason.${a.reason}`, { defaultValue: a.reason })}</Td>
                        <Td align="right" sx={{ fontVariantNumeric: 'tabular-nums' }}>{manmonths(a.manmonths)}</Td>
                        <Td sx={{ whiteSpace: 'nowrap' }}>
                          {fix ? (
                            <Button size="small" onClick={() => navigate(fix.to)}>{fix.label}</Button>
                          ) : (
                            <Text variant="caption" color="text.secondary">{t('settlement.month.anomaly.fixRate')}</Text>
                          )}
                        </Td>
                      </tr>
                    )
                  })}
                </tbody>
              </Table>
            </Box>
          </Section>
        )}

        <Modal
          open={correctionMonth !== null}
          title={`${t('settlement.correction.title')} · ${correctionMonth}`}
          width={480}
          onCancel={() => { if (!correctionMutation.isPending) setCorrectionMonth(null) }}
          footer={[
            <Button key="cancel" disabled={correctionMutation.isPending} onClick={() => setCorrectionMonth(null)}>
              {t('common.action.cancel')}
            </Button>,
            <Button key="submit" type="primary" disabled={!correctionReason.trim() || correctionMutation.isPending}
              onClick={() => correctionForm.submit()}>{t('settlement.correction.submit')}</Button>,
          ]}
        >
          <Alert type="warning" style={{ marginBottom: 16 }} title={t('settlement.correction.description')} />
          <Form form={correctionForm} layout="vertical" onFinish={(values) => correctionMutation.mutate(values)} initialValues={{ reason: '' }}>
            <Form.Item name="reason" label={t('settlement.correction.reason')} style={{ marginBottom: 0 }}>
              <Input.TextArea autoFocus autoSize={{ minRows: 2, maxRows: 6 }} maxLength={1000}
                disabled={correctionMutation.isPending} />
            </Form.Item>
          </Form>
        </Modal>
        <ConfirmDialog
          open={confirmOpen}
          title={t('settlement.month.dialog.closeTitle', { month })}
          message={t('settlement.month.dialog.closeBody')}
          confirmText={t('settlement.month.action.close')}
          loading={closeMutation.isPending}
          onConfirm={() => closeMutation.mutate()}
          onCancel={() => setConfirmOpen(false)}
        />
      </Box>
    </ListPageShell>
  )
}
