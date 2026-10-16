import { useTranslation } from 'react-i18next'
import { keyPart } from './utils'

// Readable wording for what the server records. A value without a wording (a route added after the wording was
// written) shows as it is, which is still readable: "repair_start", "wecom/sync/pending".
export function useAuditLabels() {
  const { t, i18n } = useTranslation()
  const known = (key: string) => (i18n.exists(key) ? t(key) : undefined)

  return {
    category: (c: string) => known(`audit.category.${c}`) ?? c,
    outcome: (o: string) => known(`audit.outcome.${o}`) ?? o,
    action: (a: string) => known(`audit.action.${keyPart(a)}`) ?? a,
    // "candidates/trash" has its own wording; otherwise the first segment's wording followed by the rest as is.
    resource: (r: string) => {
      if (!r) return '-'
      const whole = known(`audit.resource.${keyPart(r)}`)
      if (whole) return whole
      const [head, ...rest] = r.split('/')
      const h = known(`audit.resource.${keyPart(head)}`)
      return h ? (rest.length ? `${h} / ${rest.join('/')}` : h) : r
    },
  }
}
