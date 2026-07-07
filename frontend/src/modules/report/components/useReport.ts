import { useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'

const REPORT_API = '/api'

interface UseReportOptions<T> {
  endpoint: string
  initialData?: T
}

interface UseReportReturn<T> {
  data: T | null
  loading: boolean
  error: string | null
  fetchData: (params?: Record<string, any>) => Promise<T | null>
  exportReport: (reportType: string, format: 'xlsx' | 'csv', filters: Record<string, any>, includeCharts?: boolean) => Promise<boolean>
}

export function useReport<T>(options: UseReportOptions<T>): UseReportReturn<T> {
  const { endpoint, initialData } = options
  const [data, setData] = useState<T | null>(initialData ?? null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const toast = useToast()
  const { t } = useTranslation()

  const fetchData = useCallback(async (params?: Record<string, any>): Promise<T | null> => {
    setLoading(true)
    setError(null)
    try {
      const url = new URL(`${REPORT_API}${endpoint}`, window.location.origin)
      if (params) {
        Object.entries(params).forEach(([key, value]) => {
          if (value !== undefined && value !== null && value !== '') {
            url.searchParams.append(key, String(value))
          }
        })
      }
      const response = await fetch(url.toString())
      if (!response.ok) {
        throw new Error(`${t('report.error.requestFailed')}: ${response.status}`)
      }
      const result = await response.json()
      setData(result)
      return result
    } catch (err) {
      const message = err instanceof Error ? err.message : t('report.error.requestFailed')
      setError(message)
      toast.error(message)
      return null
    } finally {
      setLoading(false)
    }
  }, [endpoint, toast, t])

  const exportReport = useCallback(async (
    reportType: string,
    format: 'xlsx' | 'csv',
    filters: Record<string, any>,
    includeCharts: boolean = false
  ): Promise<boolean> => {
    try {
      const response = await fetch(`${REPORT_API}/reports/export`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          report_type: reportType,
          format,
          filters,
          include_charts: includeCharts,
        }),
      })

      if (!response.ok) {
        throw new Error(t('report.error.exportFailed'))
      }

      const result = await response.json()
      if (result.file_path) {
        const downloadUrl = `${REPORT_API}${result.file_path}`
        const fileResponse = await fetch(downloadUrl)
        if (fileResponse.ok) {
          const blob = await fileResponse.blob()
          const url = window.URL.createObjectURL(blob)
          const a = document.createElement('a')
          a.href = url
          a.download = result.file_name || `report.${format}`
          document.body.appendChild(a)
          a.click()
          window.URL.revokeObjectURL(url)
          document.body.removeChild(a)
          toast.success(t('report.toast.exportSuccess'))
          return true
        }
      }
      throw new Error(t('report.error.downloadFailed'))
    } catch (err) {
      const message = err instanceof Error ? err.message : t('report.error.exportFailed')
      toast.error(message)
      return false
    }
  }, [toast, t])

  return { data, loading, error, fetchData, exportReport }
}

export function useExport() {
  const [exportLoading, setExportLoading] = useState(false)
  const toast = useToast()
  const { t } = useTranslation()

  const exportReport = useCallback(async (
    reportType: string,
    format: 'xlsx' | 'csv',
    filters: Record<string, any>,
    includeCharts: boolean = false
  ): Promise<boolean> => {
    setExportLoading(true)
    try {
      const response = await fetch(`${REPORT_API}/reports/export`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          report_type: reportType,
          format,
          filters,
          include_charts: includeCharts,
        }),
      })

      if (!response.ok) {
        throw new Error(t('report.error.exportFailed'))
      }

      const result = await response.json()
      if (result.file_path) {
        const downloadUrl = `${REPORT_API}${result.file_path}`
        const fileResponse = await fetch(downloadUrl)
        if (fileResponse.ok) {
          const blob = await fileResponse.blob()
          const url = window.URL.createObjectURL(blob)
          const a = document.createElement('a')
          a.href = url
          a.download = result.file_name || `report.${format}`
          document.body.appendChild(a)
          a.click()
          window.URL.revokeObjectURL(url)
          document.body.removeChild(a)
          toast.success(t('report.toast.exportSuccess'))
          return true
        }
      }
      throw new Error(t('report.error.downloadFailed'))
    } catch (err) {
      const message = err instanceof Error ? err.message : t('report.error.exportFailed')
      toast.error(message)
      return false
    } finally {
      setExportLoading(false)
    }
  }, [toast, t])

  return { exportReport, exportLoading }
}
