import { Accordion, AccordionDetails, AccordionSummary, Box, Typography } from '@mui/material'
import { ExpandMore as ExpandMoreIcon } from '@mui/icons-material'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { employeeApi, type AuditLog } from '../api'

// Collapsed list of the latest changes made to one employee record.
export function EmployeeAuditHistory({ employeeId }: { employeeId: number }) {
  const { t } = useTranslation()
  const { data } = useQuery({
    queryKey: ['employees', employeeId, 'audit-logs'],
    queryFn: () => employeeApi.getAuditLogs(employeeId, 20),
  })
  const items = data?.success ? data.data.items : null

  return (
    <Accordion defaultExpanded={false} variant="outlined" disableGutters sx={{ '&:before': { display: 'none' } }}>
      <AccordionSummary expandIcon={<ExpandMoreIcon />}>
        <Typography variant="subtitle2">{t('employee.audit.title', { count: items?.length ?? 0 })}</Typography>
      </AccordionSummary>
      <AccordionDetails>
        {items == null ? (
          <Typography variant="body2" color="text.secondary">{t('common.message.loading')}</Typography>
        ) : items.length === 0 ? (
          <Typography variant="body2" color="text.secondary">{t('common.message.noRecords')}</Typography>
        ) : (
          items.map((log: AuditLog) => (
            <Box key={log.id} sx={{ py: 1, borderBottom: '1px solid', borderColor: 'divider', '&:last-child': { borderBottom: 0 } }}>
              <Typography variant="body2"><strong>{log.action}</strong> - {log.field_name || 'N/A'}</Typography>
              {log.old_value && <Typography variant="caption" sx={{ display: 'block' }}>{t('employee.audit.oldValue')}{log.old_value}</Typography>}
              {log.new_value && <Typography variant="caption" sx={{ display: 'block' }}>{t('employee.audit.newValue')}{log.new_value}</Typography>}
              <Typography variant="caption" color="text.secondary">
                {new Date(log.changed_at).toLocaleString()} by {log.changed_by}
              </Typography>
            </Box>
          ))
        )}
      </AccordionDetails>
    </Accordion>
  )
}
