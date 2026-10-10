import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Box, Card, Tab, Tabs } from '@mui/material'
import { useAuthStore } from '@/store/authStore'
import { InvoiceForm } from '../components/InvoiceForm'
import { InvoiceHistory } from '../components/InvoiceHistory'
import { SellerManager } from '../components/SellerManager'

type TabKey = 'generate' | 'history' | 'sellers'

export function InvoiceToolPage() {
  const { t } = useTranslation()
  const canCreate = useAuthStore((s) => s.hasPermission('invoice:create'))
  const canManageSellers = useAuthStore((s) => s.hasPermission('invoice:manage-sellers'))

  // Everyone who can open the tool can read the history; the other two tabs follow their permission.
  const tabs: TabKey[] = [
    ...(canCreate ? (['generate'] as const) : []),
    'history',
    ...(canManageSellers ? (['sellers'] as const) : []),
  ]
  // Until the user picks a tab, the first one the permissions allow is shown, so the page opens on
  // "issue" for someone who can issue even if their permissions finish loading after the first render.
  const [selected, setSelected] = useState<TabKey | null>(null)
  const current = selected && tabs.includes(selected) ? selected : tabs[0]

  return (
    <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column' }}>
      <Card sx={{ flex: 1, display: 'flex', flexDirection: 'column', overflow: 'hidden', border: 'none', boxShadow: 'none' }}>
        <Tabs value={current} onChange={(_, v: TabKey) => setSelected(v)} sx={{ flexShrink: 0, px: 2, borderBottom: 1, borderColor: 'divider' }}>
          {tabs.map((key) => <Tab key={key} value={key} label={t(`invoice.tab.${key}`)} />)}
        </Tabs>
        <Box sx={{ flex: 1, minHeight: 0, overflow: 'auto', p: current === 'history' ? 0 : 2 }}>
          {current === 'generate' && <InvoiceForm />}
          {current === 'history' && <InvoiceHistory />}
          {current === 'sellers' && <SellerManager />}
        </Box>
      </Card>
    </Box>
  )
}
