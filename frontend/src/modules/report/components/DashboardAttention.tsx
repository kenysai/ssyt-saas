import { CheckCircleOutlined as OkIcon } from '@ant-design/icons'
import { useTranslation } from 'react-i18next'
import { Box, Text } from '@/ui'

export interface AttentionItem {
  key: string
  // The whole sentence, for the tooltip and for whoever cannot see the pill: "Employees over 100% allocated".
  label: string
  count: number
  // urgent: already late or wrong; warning: about to be; info: waiting for someone to act.
  severity: 'urgent' | 'warning' | 'info'
  onOpen: () => void
}

const TONES = { urgent: 'error', warning: 'warning', info: 'info' } as const
// What is already wrong is read first, then what is about to be, then what waits for somebody to act.
const ORDER = { urgent: 0, warning: 1, info: 2 }

// The outlined panel the theme gave MUI's cards, with the padding its content had.
const CARD = { border: '1px solid', borderColor: 'divider', borderRadius: '12px', bgcolor: 'background.paper', p: 2 } as const
// One pill to a kind: the count is the whole of it, and the pill opens the page that lists them. A pill the reader
// has to widen their eye to read would be worse than the list it replaced, so the wording is the short kind ("空闲")
// and the full sentence stays in the tooltip.
const CHIP = {
  display: 'inline-flex',
  alignItems: 'center',
  gap: 0.75,
  px: 1.25,
  py: 0.5,
  border: 'none',
  borderRadius: 999,
  font: 'inherit',
  cursor: 'pointer',
  '&:hover': { filter: 'brightness(0.96)' },
} as const

// What needs somebody's action, as counts rather than as a list: one pill to a kind, worst first, each opening the
// page that handles it. Nothing here is spelled out — a to-do list is hard to take in, and the page behind a pill
// says it better — so the box never grows past the number of kinds, only the number in it changes.
export function DashboardAttention({ items }: { items: AttentionItem[] }) {
  const { t } = useTranslation()
  const open = items.filter((i) => i.count > 0).sort((a, b) => ORDER[a.severity] - ORDER[b.severity])
  return (
    <Box sx={CARD} data-testid="dashboard-attention">
      <Text variant="subtitle2" component="div" sx={{ fontWeight: 600, mb: 1 }}>
        {t('report.dashboard.attention.title')}
      </Text>
      {open.length === 0 ? (
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, color: 'text.secondary', py: 1 }}>
          <Box sx={{ display: 'flex', color: 'success.main' }}><OkIcon aria-hidden style={{ fontSize: 20 }} /></Box>
          <Text variant="body2">{t('report.dashboard.attention.none')}</Text>
        </Box>
      ) : (
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1 }}>
          {open.map((item) => (
            <Box
              key={item.key}
              component="button"
              type="button"
              onClick={item.onOpen}
              title={item.label}
              aria-label={`${item.label} ${item.count}`}
              sx={[CHIP, { bgcolor: `${TONES[item.severity]}.light`, color: `${TONES[item.severity]}.dark` }]}
            >
              <Text variant="body2" component="span" sx={{ fontSize: 13, fontWeight: 500 }}>
                {t(`report.dashboard.attention.chip.${item.key}`)}
              </Text>
              <Text variant="body2" component="span" sx={{ fontSize: 13, fontWeight: 700, fontVariantNumeric: 'tabular-nums' }}>
                {item.count}
              </Text>
            </Box>
          ))}
        </Box>
      )}
    </Box>
  )
}
