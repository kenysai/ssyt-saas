import type { ReactNode } from 'react'
import { useInRouterContext, useLocation } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { Box, Text } from '@/ui'
import { resolveNav } from './nav'

// The page's own title, at the top of the content panel. The app had none: every page opened with its
// filter row at body size, so the page and its own table read as one level and the eye had no anchor.
// The name comes from the same trail as the breadcrumb, so a page cannot be titled one way in the
// sidebar and another way at the top; a page whose header is already a sentence passes `label`.
export function PageTitle({ label, extra }: { label?: string; extra?: ReactNode }) {
  // A shell can be rendered on its own (tests, an embedded list); without a router there is no route to name.
  const inRouter = useInRouterContext()
  if (label != null) return <TitleRow text={label} extra={extra} />
  if (!inRouter) return null
  return <RoutedTitle extra={extra} />
}

function RoutedTitle({ extra }: { extra?: ReactNode }) {
  const { t } = useTranslation()
  const { pathname } = useLocation()
  return <TitleRow text={resolveNav(pathname, t).title} extra={extra} />
}

function TitleRow({ text, extra }: { text: string; extra?: ReactNode }) {
  if (!text) return null
  return (
    <Box sx={{ display: 'flex', alignItems: 'baseline', justifyContent: 'space-between', gap: 2, flexShrink: 0, mb: 2 }}>
      <Text
        variant="h2"
        component="h1"
        sx={{ minWidth: 0, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}
      >
        {text}
      </Text>
      {extra && <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexShrink: 0 }}>{extra}</Box>}
    </Box>
  )
}
