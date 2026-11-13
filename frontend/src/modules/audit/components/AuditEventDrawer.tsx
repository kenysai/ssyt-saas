import { Alert, Button, Tag, Tooltip } from 'antd'
import { CopyOutlined as CopyIcon } from '@ant-design/icons'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { DetailDrawer, DetailField, DetailSection, useToast } from '@/components'
import { Box, Loading, Text } from '@/ui'
import { auditApi, type AuditEvent } from '../api'
import { useAuditLabels } from '../labels'
import { formatAuditTime, outcomeColor } from '../utils'
import { listJoin } from '@/utils/list'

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
    <DetailDrawer open={event != null} onClose={onClose} title={t('audit.drawer.title')}>
      {e && (
        <>
          <DetailSection title={t('audit.drawer.groupEvent')}>
            <DetailField label={t('audit.drawer.time')}>{formatAuditTime(e.occurred_at)}</DetailField>
            <DetailField label={t('audit.column.category')}>{labels.category(e.category)}</DetailField>
            <DetailField label={t('audit.column.action')}>
              {labels.action(e.action)} <Text component="span" variant="caption" color="text.secondary">({e.action})</Text>
            </DetailField>
            <DetailField label={t('audit.column.outcome')}>
              <Tag color={outcomeColor(e.outcome)}>{labels.outcome(e.outcome)}</Tag>
            </DetailField>
            <DetailField label={t('audit.drawer.status')}>{e.status ? String(e.status) : none}</DetailField>
            {e.repeat_count > 1 && <DetailField label={t('audit.drawer.summary')}>{t('audit.repeat', { count: e.repeat_count })}</DetailField>}
            {e.summary && <DetailField label={t('audit.drawer.summary')}>{e.summary}</DetailField>}
          </DetailSection>

          <DetailSection title={t('audit.drawer.groupUser')}>
            <DetailField label={t('audit.column.user')}>{e.user_name ?? (e.user_id ? e.user_id : t('audit.anonymous'))}</DetailField>
            {e.user_id && <DetailField label={t('audit.drawer.userId')}>{e.user_id}</DetailField>}
            <DetailField label={t('audit.column.ip')}>{e.ip ?? none}</DetailField>
            {full && (
              <>
                {full.employee_id != null && <DetailField label={t('audit.drawer.employeeId')}>{String(full.employee_id)}</DetailField>}
                {full.roles && full.roles.length > 0 && <DetailField label={t('audit.drawer.roles')}>{listJoin(full.roles)}</DetailField>}
                {full.data_scope && <DetailField label={t('audit.drawer.dataScope')}>{full.data_scope}</DetailField>}
                {full.user_agent && <DetailField label={t('audit.drawer.userAgent')}>{full.user_agent}</DetailField>}
              </>
            )}
          </DetailSection>

          <DetailSection title={t('audit.drawer.groupRequest')}>
            <DetailField label={t('audit.drawer.request')}>{`${e.method} ${e.route}`}</DetailField>
            <DetailField label={t('audit.drawer.path')}>{e.path || none}</DetailField>
            <DetailField label={t('audit.drawer.query')}>{e.query || none}</DetailField>
            <DetailField label={t('audit.column.resource')}>{labels.resource(e.resource)}</DetailField>
            <DetailField label={t('audit.drawer.resourceId')}>{e.resource_id ?? none}</DetailField>
            <DetailField label={t('audit.column.duration')}>{`${e.duration_ms} ms`}</DetailField>
            <DetailField label={t('audit.drawer.requestId')}>
              {e.request_id ? (
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
                  <Text variant="body2" sx={{ fontFamily: 'monospace' }}>{e.request_id}</Text>
                  <Tooltip title={t('common.action.copy')}>
                    <Button type="text" size="small" aria-label={t('common.action.copy')} icon={<CopyIcon aria-hidden />} onClick={copyRequestId} />
                  </Tooltip>
                </Box>
              ) : none}
            </DetailField>
          </DetailSection>

          {isLoading && <Loading size="small" sx={{ py: 2 }} />}
          {isError && (
            <Alert
              type="error"
              title={t('audit.drawer.loadFailed')}
              action={<Button size="small" onClick={() => refetch()}>{t('common.action.reload')}</Button>}
            />
          )}
          {full && (
            <DetailSection title={t('audit.drawer.details')}>
              {full.details && Object.keys(full.details).length > 0 ? (
                <Box
                  component="pre"
                  aria-label={t('audit.drawer.details')}
                  sx={{ m: 0, p: 1.5, bgcolor: 'grey.50', border: '1px solid', borderColor: 'divider', borderRadius: '12px', fontSize: '0.8125rem', whiteSpace: 'pre-wrap', wordBreak: 'break-all', maxHeight: 320, overflow: 'auto' }}
                >
                  {JSON.stringify(full.details, null, 2)}
                </Box>
              ) : (
                <Text variant="body2" color="text.secondary">{t('audit.drawer.noDetails')}</Text>
              )}
            </DetailSection>
          )}
        </>
      )}
    </DetailDrawer>
  )
}
