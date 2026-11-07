import { useMemo, useState, type ReactNode } from 'react'
import {
  Dialog, DialogTitle, DialogContent, DialogActions, Alert, Box, Button, Chip, CircularProgress, FormControl, InputLabel, MenuItem, Paper, Select, Table, TableBody,
  TableCell, TableHead, TableRow, TextField, Typography,
} from '@mui/material'
import { Download as DownloadIcon, Lock as LockIcon, Refresh as RefreshIcon } from '@mui/icons-material'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router-dom'
import { ConfirmDialog, ListPageShell, PageStats, useToast } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { apiErrorMessage } from '@/utils/apiError'
import { formatDateTime } from '@/utils/date'
import { settlementApi, type SettlementAnomaly, type SettlementLine } from '../api'
import { BUMatrix, money } from '../components/BUMatrix'

const currentMonth = () => {
  const now = new Date()
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
}

const manmonths = (n: number) => n.toFixed(3)

// A titled block of the page: the matrix, the details, the corrections, the things to fix.
function Section({ title, extra, children }: { title: string; extra?: ReactNode; children: ReactNode }) {
  return (
    <Paper variant="outlined" sx={{ p: 2, mb: 2 }}>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 1 }}>
        <Typography variant="subtitle2">{title}</Typography>
        {extra}
      </Box>
      {children}
    </Paper>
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
  const [correctionReason, setCorrectionReason] = useState('')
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
    mutationFn: () => settlementApi.correctContext(correctionMonth!, correctionReason.trim()),
    onSuccess: () => {
      toast.success(t('settlement.correction.success'))
      setCorrectionMonth(null)
      setCorrectionReason('')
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
    <TableRow key={line.id}>
      {adjustment && <TableCell sx={{ whiteSpace: 'nowrap' }}>{line.adjusts_month}</TableCell>}
      <TableCell sx={{ whiteSpace: 'nowrap' }}>{line.employee_name}</TableCell>
      <TableCell sx={{ whiteSpace: 'nowrap' }}>{line.employee_no || '-'}</TableCell>
      <TableCell>{line.project_name}</TableCell>
      <TableCell sx={{ whiteSpace: 'nowrap' }}>{line.supply_bu.name}</TableCell>
      <TableCell sx={{ whiteSpace: 'nowrap' }}>{line.demand_bu.name}</TableCell>
      <TableCell sx={{ whiteSpace: 'nowrap' }}>{levelLabel(line.base_level)}</TableCell>
      <TableCell align="right" sx={{ fontVariantNumeric: 'tabular-nums' }}>{manmonths(line.manmonths)}</TableCell>
      <TableCell align="right" sx={{ fontVariantNumeric: 'tabular-nums' }}>{money(line.rate)}</TableCell>
      <TableCell align="right" sx={{ fontVariantNumeric: 'tabular-nums' }}>{money(line.amount)}</TableCell>
    </TableRow>
  )

  const detailHead = (adjustment: boolean) => (
    <TableHead>
      <TableRow>
        {adjustment && <TableCell>{t('settlement.month.col.adjustsMonth')}</TableCell>}
        <TableCell>{t('settlement.month.col.employee')}</TableCell>
        <TableCell>{t('settlement.month.col.employeeNo')}</TableCell>
        <TableCell>{t('settlement.month.col.project')}</TableCell>
        <TableCell>{t('settlement.month.col.supplyBU')}</TableCell>
        <TableCell>{t('settlement.month.col.demandBU')}</TableCell>
        <TableCell>{t('settlement.month.col.level')}</TableCell>
        <TableCell align="right">{t('settlement.month.col.manmonths')}</TableCell>
        <TableCell align="right">{t('settlement.month.col.rate')}</TableCell>
        <TableCell align="right">{t('settlement.month.col.amount')}</TableCell>
      </TableRow>
    </TableHead>
  )

  return (
    <ListPageShell
      filters={
        <>
          <TextField
            label={t('settlement.month.filter.month')}
            type="month"
            size="small"
            value={month}
            onChange={(e) => setMonth(e.target.value)}
            slotProps={{ inputLabel: { shrink: true } }}
            sx={{ width: 160 }}
          />
          {view && (
            <Chip
              size="small"
              label={t(`settlement.month.status.${view.status}`)}
              color={closed ? 'success' : 'default'}
              data-testid="settlement-status"
            />
          )}
          {closed && view.closed_at && (
            <Typography variant="body2" color="text.secondary" data-testid="settlement-closed-by">
              {t('settlement.month.closedBy', { name: view.closed_by_name || '-', time: formatDateTime(view.closed_at) })}
            </Typography>
          )}
        </>
      }
      actions={
        <>
          <Button
            variant="contained"
            startIcon={<LockIcon />}
            disabled={!canManage || !view?.can_close || closeMutation.isPending}
            onClick={() => setConfirmOpen(true)}
            data-testid="settlement-close"
          >
            {t('settlement.month.action.close')}
          </Button>
          {canManage && closed && (
            <Button variant="outlined" onClick={() => { setCorrectionReason(''); setCorrectionMonth(month) }}>
              {t('settlement.correction.title')}
            </Button>
          )}
          <FormControl size="small" sx={{ minWidth: 100 }}>
            <InputLabel>{t('report.layout.format')}</InputLabel>
            <Select
              value={format}
              label={t('report.layout.format')}
              onChange={(e) => setFormat(e.target.value as 'xlsx' | 'csv')}
            >
              <MenuItem value="xlsx">Excel</MenuItem>
              <MenuItem value="csv">CSV</MenuItem>
            </Select>
          </FormControl>
          <Button
            variant="outlined"
            startIcon={exportMutation.isPending ? <CircularProgress size={16} /> : <DownloadIcon />}
            disabled={!view || exportMutation.isPending}
            onClick={() => exportMutation.mutate()}
            data-testid="settlement-export"
          >
            {t(exportMutation.isPending ? 'report.layout.exporting' : 'report.layout.export')}
          </Button>
          <Button
            variant="outlined"
            startIcon={<RefreshIcon />}
            onClick={() => queryClient.invalidateQueries({ queryKey: ['settlement-month', month] })}
          >
            {t('common.action.refresh')}
          </Button>
        </>
      }
    >
      <Box sx={{ height: '100%', overflow: 'auto' }}>
        {isError && <Alert severity="error" sx={{ mb: 2 }}>{t('settlement.month.message.fetchFailed')}</Alert>}
        {blocked === 'before_launch' && (
          <Alert severity="info" sx={{ mb: 2 }} data-testid="settlement-blocked-launch">
            {t('settlement.month.blocked.beforeLaunch')}
          </Alert>
        )}
        {blocked === 'order' && view?.closed_through && (
          <Alert severity="warning" sx={{ mb: 2 }} data-testid="settlement-blocked-order">
            {t('settlement.month.blocked.order', { month: view.closed_through })}
          </Alert>
        )}
        {blocked === 'anomalies' && (
          <Alert severity="warning" sx={{ mb: 2 }} data-testid="settlement-blocked-anomalies">
            {t(anomalies.length > 0 ? 'settlement.month.blocked.anomalies' : 'settlement.month.blocked.anomaliesHidden', {
              count: anomalies.length,
            })}
          </Alert>
        )}
        <Box sx={{ mb: 2 }}>
          <PageStats
            items={[
              { label: t('settlement.month.stat.total'), value: money(view?.total ?? 0), color: '#1e88e5' },
              { label: t('settlement.month.stat.lines'), value: regular.length },
              { label: t('settlement.month.stat.adjustments'), value: adjustments.length },
              {
                label: t('settlement.month.stat.anomalies'),
                value: anomalies.length,
                color: anomalies.length > 0 ? '#e53935' : undefined,
              },
            ]}
          />
        </Box>

        <Section
          title={t('settlement.month.matrix.title')}
          extra={<Typography variant="caption" color="text.secondary">{t('settlement.month.matrix.hint')}</Typography>}
        >
          <BUMatrix lines={lines} />
        </Section>

        <Section title={t('settlement.month.section.lines')}>
          {regular.length === 0 ? (
            <Typography variant="body2" color="text.secondary">{t('settlement.month.message.empty')}</Typography>
          ) : (
            <Box sx={{ overflowX: 'auto' }}>
              <Table size="small">
                {detailHead(false)}
                <TableBody>{regular.map((line) => lineRow(line, false))}</TableBody>
              </Table>
            </Box>
          )}
        </Section>

        {adjustments.length > 0 && (
          <Section
            title={t('settlement.month.section.adjustments')}
            extra={<Typography variant="caption" color="text.secondary">{t('settlement.month.section.adjustmentsHint')}</Typography>}
          >
            <Box sx={{ overflowX: 'auto' }}>
              <Table size="small">
                {detailHead(true)}
                <TableBody>{adjustments.map((line) => lineRow(line, true))}</TableBody>
              </Table>
            </Box>
          </Section>
        )}

        {anomalies.length > 0 && (
          <Section
            title={t('settlement.month.section.anomalies')}
            extra={<Typography variant="caption" color="text.secondary">{t('settlement.month.section.anomaliesHint')}</Typography>}
          >
            <Box sx={{ overflowX: 'auto' }}>
              <Table size="small">
                <TableHead>
                  <TableRow>
                    <TableCell>{t('settlement.month.col.month')}</TableCell>
                    <TableCell>{t('settlement.month.col.employee')}</TableCell>
                    <TableCell>{t('settlement.month.col.project')}</TableCell>
                    <TableCell>{t('settlement.month.col.department')}</TableCell>
                    <TableCell>{t('settlement.month.col.reason')}</TableCell>
                    <TableCell align="right">{t('settlement.month.col.manmonths')}</TableCell>
                    <TableCell>{t('settlement.month.col.action')}</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {anomalies.map((a) => {
                    const fix = fixOf(a)
                    return (
                      <TableRow key={`${a.month}-${a.employee_id}-${a.project_id}-${a.reason}`}>
                        <TableCell sx={{ whiteSpace: 'nowrap' }}>{a.month}</TableCell>
                        <TableCell sx={{ whiteSpace: 'nowrap' }}>{a.employee_name}</TableCell>
                        <TableCell>{a.project_name || '-'}</TableCell>
                        <TableCell>{a.department_name || '-'}</TableCell>
                        <TableCell>{t(`settlement.month.reason.${a.reason}`, { defaultValue: a.reason })}</TableCell>
                        <TableCell align="right" sx={{ fontVariantNumeric: 'tabular-nums' }}>{manmonths(a.manmonths)}</TableCell>
                        <TableCell sx={{ whiteSpace: 'nowrap' }}>
                          {fix ? (
                            <Button size="small" onClick={() => navigate(fix.to)}>{fix.label}</Button>
                          ) : (
                            <Typography variant="caption" color="text.secondary">{t('settlement.month.anomaly.fixRate')}</Typography>
                          )}
                        </TableCell>
                      </TableRow>
                    )
                  })}
                </TableBody>
              </Table>
            </Box>
          </Section>
        )}

        <Dialog open={correctionMonth !== null} onClose={() => { if (!correctionMutation.isPending) setCorrectionMonth(null) }}>
          <DialogTitle>{t('settlement.correction.title')} · {correctionMonth}</DialogTitle>
          <DialogContent>
            <Alert severity="warning" sx={{ mb: 2 }}>{t('settlement.correction.description')}</Alert>
            <TextField autoFocus fullWidth multiline minRows={2} label={t('settlement.correction.reason')}
              value={correctionReason} onChange={(e) => setCorrectionReason(e.target.value)}
              slotProps={{ htmlInput: { maxLength: 1000 } }} disabled={correctionMutation.isPending} />
          </DialogContent>
          <DialogActions>
            <Button disabled={correctionMutation.isPending} onClick={() => setCorrectionMonth(null)}>{t('common.action.cancel')}</Button>
            <Button variant="contained" disabled={!correctionReason.trim() || correctionMutation.isPending}
              onClick={() => correctionMutation.mutate()}>{t('settlement.correction.submit')}</Button>
          </DialogActions>
        </Dialog>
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
