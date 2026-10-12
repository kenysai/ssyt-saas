import { useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Box, Card, Tab, Tabs } from '@mui/material'
import { useToast } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { invoiceApi, type Invoice, type InvoiceDetail } from '../api'
import { InvoiceForm } from '../components/InvoiceForm'
import { InvoiceHistory } from '../components/InvoiceHistory'
import { PartyManager } from '../components/PartyManager'
import { SellerManager } from '../components/SellerManager'

type TabKey = 'generate' | 'history' | 'parties' | 'sellers'

export function InvoiceToolPage() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canCreate = useAuthStore((s) => s.hasPermission('invoice:create'))
  const canManageSellers = useAuthStore((s) => s.hasPermission('invoice:manage-sellers'))

  // Everyone who can open the tool can read the history; the other two tabs follow their permission.
  const tabs: TabKey[] = [
    ...(canCreate ? (['generate'] as const) : []),
    'history',
    ...(canCreate ? (['parties'] as const) : []),
    ...(canManageSellers ? (['sellers'] as const) : []),
  ]
  // Until the user picks a tab, the first one the permissions allow is shown, so the page opens on
  // "issue" for someone who can issue even if their permissions finish loading after the first render.
  const [selected, setSelected] = useState<TabKey | null>(null)
  const current = selected && tabs.includes(selected) ? selected : tabs[0]

  // A copy: the issued invoice is read whole (the list has only the summary) and the issue tab is opened
  // filled in from it. The key remounts the form so each copy starts from its own invoice.
  const [copy, setCopy] = useState<{ key: number; invoice: InvoiceDetail } | null>(null)
  const startCopy = async (inv: Invoice) => {
    try {
      const res = await queryClient.fetchQuery({ queryKey: ['invoices', 'detail', inv.id], queryFn: () => invoiceApi.get(inv.id), staleTime: 0 })
      if (!res.success) throw new Error('no data')
      setCopy((c) => ({ key: (c?.key ?? 0) + 1, invoice: res.data }))
      setSelected('generate')
    } catch {
      toast.error(t('invoice.toast.copyFailed'))
    }
  }

  return (
    <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column' }}>
      <Card sx={{ flex: 1, display: 'flex', flexDirection: 'column', overflow: 'hidden', border: 'none', boxShadow: 'none' }}>
        <Tabs value={current} onChange={(_, v: TabKey) => setSelected(v)} sx={{ flexShrink: 0, px: 2, borderBottom: 1, borderColor: 'divider' }}>
          {tabs.map((key) => <Tab key={key} value={key} label={t(`invoice.tab.${key}`)} />)}
        </Tabs>
        <Box sx={{ flex: 1, minHeight: 0, overflow: 'auto', p: current === 'history' ? 0 : 2 }}>
          {current === 'generate' && <InvoiceForm key={copy?.key ?? 0} copyFrom={copy?.invoice} />}
          {current === 'history' && <InvoiceHistory onCopy={canCreate ? startCopy : undefined} />}
          {current === 'parties' && <PartyManager />}
          {current === 'sellers' && <SellerManager />}
        </Box>
      </Card>
    </Box>
  )
}
