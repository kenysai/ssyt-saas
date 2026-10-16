import type { ReactNode } from 'react'
import { Alert, Box, Button, Chip, CircularProgress, Divider, Drawer, IconButton, Tooltip, Typography } from '@mui/material'
import { Close as CloseIcon, ContentCopy as CopyIcon } from '@mui/icons-material'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { auditApi, type AuditEvent } from '../api'
import { useAuditLabels } from '../labels'
import { formatAuditTime, outcomeColor } from '../utils'

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <Box sx={{ display: 'flex', gap: 2, py: 0.75 }}>
      <Typography variant="body2" color="text.secondary" sx={{ width: 96, flexShrink: 0 }}>{label}</Typography>
      <Box sx={{ flex: 1, minWidth: 0, wordBreak: 'break-all' }}>
        {typeof children === 'string' ? <Typography variant="body2">{children}</Typography> : children}
      </Box>
    </Box>
  )
}

// One event in full. The columns of the row are known at once; the rest (who, with what roles, from which
// browser, the details) is read from the event itself.
export function AuditEventDrawer({ event, onClose }: { event: AuditEvent | null; onClose: () => void }) {
  const { t } = useTranslation()
  const toast = useToast()
  const labels = useAuditLabels()
  const none = t('audit.drawer.none')

  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: ['audit-events', 'detail', event?.id],
    queryFn: () => auditApi.get(event!.id, event!.occurred_at),
    enabled: event != null,
  })
  const full = data?.success ? data.data : undefined
  const e = full ?? event

  const copyRequestId = async () => {
    if (!e?.request_id) return
    try {
      await navigator.clipboard.writeText(e.request_id)
      toast.success(t('audit.drawer.copied'))
    } catch {
      // no clipboard (an insecure origin): the id is still on screen to select
    }
  }

  return (
    <Drawer anchor="right" open={event != null} onClose={onClose} slotProps={{ paper: { sx: { width: { xs: '100%', sm: 520 } } } }}>
      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', px: 2.5, py: 1.5 }}>
        <Typography variant="h6">{t('audit.drawer.title')}</Typography>
        <IconButton aria-label={t('common.action.close')} onClick={onClose}><CloseIcon /></IconButton>
      </Box>
      <Divider />
      {e && (
        <Box sx={{ px: 2.5, py: 1.5, overflow: 'auto' }}>
          <Field label={t('audit.drawer.time')}>{formatAuditTime(e.occurred_at)}</Field>
          <Field label={t('audit.column.category')}>{labels.category(e.category)}</Field>
          <Field label={t('audit.column.action')}>
            <Typography variant="body2">
              {labels.action(e.action)} <Typography component="span" variant="caption" color="text.secondary">({e.action})</Typography>
            </Typography>
          </Field>
          <Field label={t('audit.column.outcome')}>
            <Chip size="small" color={outcomeColor(e.outcome)} label={labels.outcome(e.outcome)} />
          </Field>
          <Field label={t('audit.drawer.status')}>{e.status ? String(e.status) : none}</Field>
          <Field label={t('audit.column.user')}>{e.user_name ?? (e.user_id ? e.user_id : t('audit.anonymous'))}</Field>
          {e.user_id && <Field label={t('audit.drawer.userId')}>{e.user_id}</Field>}
          <Field label={t('audit.column.ip')}>{e.ip ?? none}</Field>
          <Field label={t('audit.drawer.request')}>{`${e.method} ${e.route}`}</Field>
          <Field label={t('audit.drawer.path')}>{e.path || none}</Field>
          <Field label={t('audit.drawer.query')}>{e.query || none}</Field>
          <Field label={t('audit.column.resource')}>{labels.resource(e.resource)}</Field>
          <Field label={t('audit.drawer.resourceId')}>{e.resource_id ?? none}</Field>
          <Field label={t('audit.column.duration')}>{`${e.duration_ms} ms`}</Field>
          {e.repeat_count > 1 && <Field label={t('audit.drawer.summary')}>{t('audit.repeat', { count: e.repeat_count })}</Field>}
          {e.summary && <Field label={t('audit.drawer.summary')}>{e.summary}</Field>}
          <Field label={t('audit.drawer.requestId')}>
            {e.request_id ? (
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
                <Typography variant="body2" sx={{ fontFamily: 'monospace' }}>{e.request_id}</Typography>
                <Tooltip title={t('common.action.copy')}>
                  <IconButton size="small" aria-label={t('common.action.copy')} onClick={copyRequestId}><CopyIcon fontSize="inherit" /></IconButton>
                </Tooltip>
              </Box>
            ) : none}
          </Field>

          <Divider sx={{ my: 1.5 }} />
          {isLoading && <Box sx={{ display: 'flex', justifyContent: 'center', py: 2 }}><CircularProgress size={24} /></Box>}
          {isError && (
            <Alert severity="error" action={<Button color="inherit" size="small" onClick={() => refetch()}>{t('common.action.reload')}</Button>}>
              {t('audit.drawer.loadFailed')}
            </Alert>
          )}
          {full && (
            <>
              {full.employee_id != null && <Field label={t('audit.drawer.employeeId')}>{String(full.employee_id)}</Field>}
              {full.roles && full.roles.length > 0 && <Field label={t('audit.drawer.roles')}>{full.roles.join(', ')}</Field>}
              {full.data_scope && <Field label={t('audit.drawer.dataScope')}>{full.data_scope}</Field>}
              {full.user_agent && <Field label={t('audit.drawer.userAgent')}>{full.user_agent}</Field>}
              <Typography variant="subtitle2" sx={{ mt: 1.5, mb: 0.5 }}>{t('audit.drawer.details')}</Typography>
              {full.details && Object.keys(full.details).length > 0 ? (
                <Box
                  component="pre"
                  aria-label={t('audit.drawer.details')}
                  sx={{ m: 0, p: 1.5, bgcolor: 'action.hover', borderRadius: 1, fontSize: '0.8125rem', whiteSpace: 'pre-wrap', wordBreak: 'break-all', maxHeight: 320, overflow: 'auto' }}
                >
                  {JSON.stringify(full.details, null, 2)}
                </Box>
              ) : (
                <Typography variant="body2" color="text.secondary">{t('audit.drawer.noDetails')}</Typography>
              )}
            </>
          )}
        </Box>
      )}
    </Drawer>
  )
}
