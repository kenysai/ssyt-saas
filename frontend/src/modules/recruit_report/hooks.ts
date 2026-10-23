import { useCallback, useEffect, useRef, useState } from 'react'
import { useQuery, useQueryClient, type QueryKey } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { apiErrorBody, apiErrorMessage } from '@/utils/apiError'
import type { ApiResponse } from '@/api/types'
import { recruitReportApi, streamInsight, type ExportFormat, type ExportType, type InsightHistory, type InsightLang, type InsightPeriod } from './api'
import { applyInsightEvent, idleInsight, interrupted, refused, restrictedInsight, startInsight, type InsightState } from './insight'
import { todayBeijing } from './utils'

// Every query of the recruitment reports starts with this key, so one invalidation refreshes them all.
export const REPORT_KEY = ['reports', 'recruitment'] as const

// What a call answered with: the data when it is an object, else nothing. A failed call (thrown) is the query's
// own error; an envelope that says it failed, or whose data is not what was promised, is a failed load too.
export function dataOf<T>(res: ApiResponse<T> | undefined): T | undefined {
  return res?.success === true && res.data && typeof res.data === 'object' ? res.data : undefined
}

export const loadFailed = (isError: boolean, res: ApiResponse<unknown> | undefined) => isError || (res !== undefined && dataOf(res) === undefined)

// The refresh button of a report: ask the server to compute again (fresh=1) instead of reading its cache. The flag is
// held while the invalidated queries read it, so every block of a tab is refreshed, and then dropped: the next
// change of a filter reads the cache again.
export function useFreshRefresh(key: QueryKey) {
  const queryClient = useQueryClient()
  const fresh = useRef(false)
  const refresh = useCallback(() => {
    fresh.current = true
    void queryClient.invalidateQueries({ queryKey: key }).finally(() => { fresh.current = false })
  }, [queryClient, key])
  return { isFresh: () => fresh.current, refresh }
}

// Downloads the file of a tab: the format chosen, the file saved under the name the browser is given.
export function useRecruitExport() {
  const { t } = useTranslation()
  const toast = useToast()
  const [format, setFormat] = useState<ExportFormat>('xlsx')
  const [exporting, setExporting] = useState(false)

  const run = useCallback(
    async (type: ExportType, params: object = {}) => {
      setExporting(true)
      try {
        const blob = await recruitReportApi.export(type, format, params)
        const url = window.URL.createObjectURL(blob)
        const a = document.createElement('a')
        a.href = url
        a.download = `recruit-${type}-${todayBeijing().replace(/-/g, '')}.${format}`
        document.body.appendChild(a)
        a.click()
        document.body.removeChild(a)
        window.URL.revokeObjectURL(url)
        toast.success(t('recruitReport.toast.exported'))
      } catch (err) {
        toast.error(apiErrorMessage(err, t('recruitReport.toast.exportFailed')))
      } finally {
        setExporting(false)
      }
    },
    [format, t, toast],
  )
  return { format, setFormat, exporting, run }
}

const INSIGHT_SCOPE = 'REPORT_RECRUIT_INSIGHT_SCOPE'

// The AI insight of a weekly or monthly report: what the banner shows of the run, and the versions kept for the
// period. Changing the period (or leaving) stops a run that is in progress. The history call doubles as the question
// "may this account have an insight at all": the server refuses it (403) to everybody whose recruitment scope is not
// "all", and then the banner says so instead of offering a button that cannot work.
export function useInsight(period: InsightPeriod, start: string, end: string) {
  const { t, i18n } = useTranslation()
  const lang: InsightLang = i18n.language?.startsWith('zh') ? 'zh' : 'en' // the insight is written in the language of the screen
  const queryClient = useQueryClient()
  const [state, setState] = useState<InsightState>(idleInsight)
  const abort = useRef<AbortController | null>(null)
  const historyKey = [...REPORT_KEY, 'insight-history', period, start, end, lang]

  const history = useQuery({
    queryKey: historyKey,
    queryFn: () => recruitReportApi.insightHistory({ period, start, end, lang }),
    retry: false,
  })
  const restricted = state.phase === 'restricted' || apiErrorBody(history.error)?.code === INSIGHT_SCOPE
  const historyData: InsightHistory | undefined = dataOf(history.data)

  useEffect(() => {
    setState(idleInsight)
    return () => abort.current?.abort()
  }, [period, start, end, lang])

  const run = useCallback(
    async (force: boolean) => {
      abort.current?.abort()
      const controller = new AbortController()
      abort.current = controller
      let local = startInsight(force)
      setState(local)
      try {
        await streamInsight({ period, start, end, force, lang }, (ev) => {
          local = applyInsightEvent(local, ev)
          setState(local)
        }, controller.signal)
        local = interrupted(local, t('recruitReport.insight.interrupted'))
      } catch (err) {
        if (controller.signal.aborted) return
        if (apiErrorBody(err)?.code === INSIGHT_SCOPE) {
          setState(restrictedInsight)
          return
        }
        local = refused(local, apiErrorMessage(err, t('recruitReport.insight.failed')))
      }
      if (controller.signal.aborted) return
      setState(local)
      if (local.phase === 'done') void queryClient.invalidateQueries({ queryKey: historyKey })
    },
    // historyKey is rebuilt every render from the values below
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [period, start, end, lang, t, queryClient],
  )

  return { state, run, restricted, history, historyData }
}
