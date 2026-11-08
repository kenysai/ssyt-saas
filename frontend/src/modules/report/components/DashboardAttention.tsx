import {
  CheckCircleOutlined as OkIcon,
  ExclamationCircleOutlined as UrgentIcon,
  InfoCircleOutlined as InfoIcon,
  RightOutlined as ChevronRightIcon,
  WarningOutlined as WarningIcon,
} from '@ant-design/icons'
import { useTranslation } from 'react-i18next'
import { Box, Text } from '@/ui'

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

// The outlined panel the theme gave MUI's cards, with the padding its content had.
const CARD = { border: '1px solid', borderColor: 'divider', borderRadius: '12px', bgcolor: 'background.paper', p: 2 } as const
// One line to act on: the whole row is the button, as MUI's list item button was, with the same hover tint.
const ROW = {
  width: '100%',
  display: 'flex',
  alignItems: 'center',
  gap: 1,
  px: 1,
  py: 1,
  border: 'none',
  borderRadius: 2,
  bgcolor: 'transparent',
  color: 'inherit',
  font: 'inherit',
  textAlign: 'left',
  cursor: 'pointer',
  '&:hover': { bgcolor: 'rgba(0, 0, 0, 0.04)' },
} as const
const ICON_BOX = { display: 'flex', minWidth: 32 } as const

// What needs somebody's action today. Only items with something to do are listed (the severity is in the icon, not in
// the colour alone, and the label says what it is); with none, it says so.
export function DashboardAttention({ items }: { items: AttentionItem[] }) {
  const { t } = useTranslation()
  const open = items.filter((i) => i.count > 0)
  return (
    <Box sx={CARD} data-testid="dashboard-attention">
      <Text variant="subtitle2" sx={{ fontWeight: 600, mb: 1 }}>{t('report.dashboard.attention.title')}</Text>
      {open.length === 0 ? (
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, color: 'text.secondary', py: 1 }}>
          <Box sx={{ display: 'flex', color: 'success.main' }}><OkIcon aria-hidden style={{ fontSize: 20 }} /></Box>
          <Text variant="body2">{t('report.dashboard.attention.none')}</Text>
        </Box>
      ) : (
        <Box sx={{ display: 'flex', flexDirection: 'column' }}>
          {open.map((item) => {
            const Icon = ICONS[item.severity]
            return (
              <Box key={item.key} component="button" type="button" onClick={item.onOpen} sx={ROW}>
                <Box sx={[ICON_BOX, { color: COLORS[item.severity] }]}><Icon aria-hidden style={{ fontSize: 20 }} /></Box>
                <Text variant="body2" sx={{ flex: 1, minWidth: 0 }}>{item.label}</Text>
                <Text variant="body2" sx={{ fontWeight: 600, mr: 0.5 }}>{item.count}</Text>
                <Box sx={{ display: 'flex', color: 'text.disabled' }}><ChevronRightIcon aria-hidden style={{ fontSize: 20 }} /></Box>
              </Box>
            )
          })}
        </Box>
      )}
    </Box>
  )
}
