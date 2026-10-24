import { Box, Card, CardContent, List, ListItemButton, ListItemIcon, ListItemText, Typography } from '@mui/material'
import {
  CheckCircleOutlined as OkIcon,
  ChevronRight as ChevronRightIcon,
  ErrorOutlined as UrgentIcon,
  InfoOutlined as InfoIcon,
  WarningAmber as WarningIcon,
} from '@mui/icons-material'
import { useTranslation } from 'react-i18next'

export interface AttentionItem {
  key: string
  label: string
  count: number
  // urgent: already late or wrong; warning: about to be; info: waiting for someone to act.
  severity: 'urgent' | 'warning' | 'info'
  onOpen: () => void
}

const ICONS = { urgent: UrgentIcon, warning: WarningIcon, info: InfoIcon }
const COLORS = { urgent: 'error.main', warning: 'warning.main', info: 'info.main' }

// What needs somebody's action today. Only items with something to do are listed (the severity is in the icon, not in
// the colour alone, and the label says what it is); with none, it says so.
export function DashboardAttention({ items }: { items: AttentionItem[] }) {
  const { t } = useTranslation()
  const open = items.filter((i) => i.count > 0)
  return (
    <Card>
      <CardContent>
        <Typography variant="subtitle2" sx={{ fontWeight: 600, mb: 1 }}>{t('report.dashboard.attention.title')}</Typography>
        {open.length === 0 ? (
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, color: 'text.secondary', py: 1 }}>
            <OkIcon sx={{ fontSize: '1.25rem', color: 'success.main' }} />
            <Typography variant="body2">{t('report.dashboard.attention.none')}</Typography>
          </Box>
        ) : (
          <List disablePadding>
            {open.map((item) => {
              const Icon = ICONS[item.severity]
              return (
                <ListItemButton key={item.key} onClick={item.onOpen} sx={{ borderRadius: 2, px: 1 }}>
                  <ListItemIcon sx={{ minWidth: 32, color: COLORS[item.severity] }}><Icon fontSize="small" /></ListItemIcon>
                  <ListItemText primary={item.label} />
                  <Typography variant="body2" sx={{ fontWeight: 600, mr: 0.5 }}>{item.count}</Typography>
                  <ChevronRightIcon fontSize="small" sx={{ color: 'text.disabled' }} />
                </ListItemButton>
              )
            })}
          </List>
        )}
      </CardContent>
    </Card>
  )
}
