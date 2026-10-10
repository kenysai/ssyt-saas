import type { ReactNode } from 'react'
import { ReceiptLong as InvoiceIcon } from '@mui/icons-material'

// One entry per tool. A new tool is a page, a route and a line here: the toolbox page and the
// breadcrumbs pick it up from this list.
export interface ToolDef {
  id: string
  path: string
  icon: ReactNode
  titleKey: string
  descriptionKey: string
  permission: string // who sees the tool in the toolbox
}

export const tools: ToolDef[] = [
  {
    id: 'invoice',
    path: '/tools/invoice',
    icon: <InvoiceIcon fontSize="large" />,
    titleKey: 'tools.invoice.title',
    descriptionKey: 'tools.invoice.description',
    permission: 'invoice:view',
  },
]
