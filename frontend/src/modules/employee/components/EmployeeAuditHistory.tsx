import { Box, Text } from '@/ui'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { employeeApi, type AuditLog } from '../api'

// The list of the latest changes made to one employee record.
export function EmployeeAuditHistory({ employeeId }: { employeeId: number }) {
  const { t } = useTranslation()
  const { data } = useQuery({
    queryKey: ['employees', employeeId, 'audit-logs'],
    queryFn: () => employeeApi.getAuditLogs(employeeId, 20),
  })
  const items = data?.success ? data.data.items : null

  return (
    <Box>
      {items != null && items.length > 0 && (
        <Text variant="caption" color="text.secondary" sx={{ display: 'block', mb: 0.5 }}>{t('employee.audit.title', { count: items.length })}</Text>
      )}
      {items == null ? (
        <Text variant="body2" color="text.secondary">{t('common.message.loading')}</Text>
      ) : items.length === 0 ? (
        <Text variant="body2" color="text.secondary">{t('common.message.noRecords')}</Text>
      ) : (
        items.map((log: AuditLog) => (
          <Box key={log.id} sx={{ py: 1, borderBottom: '1px solid', borderColor: 'divider', '&:last-child': { borderBottom: 0 } }}>
            <Text variant="body2"><strong>{log.action}</strong> - {log.field_name || 'N/A'}</Text>
            {log.old_value && <Text variant="caption" sx={{ display: 'block' }}>{t('employee.audit.oldValue')}{log.old_value}</Text>}
            {log.new_value && <Text variant="caption" sx={{ display: 'block' }}>{t('employee.audit.newValue')}{log.new_value}</Text>}
            <Text variant="caption" color="text.secondary">
              {new Date(log.changed_at).toLocaleString()} by {log.changed_by}
            </Text>
          </Box>
        ))
      )}
    </Box>
  )
}
