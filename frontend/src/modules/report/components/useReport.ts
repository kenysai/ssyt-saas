import { useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { apiClient } from '@/api/client'

interface UseReportOptions<T> {
  endpoint: string
  initialData?: T
}

interface UseReportReturn<T> {
  data: T | null
  loading: boolean
  error: string | null
  fetchData: (params?: Record<string, unknown>) => Promise<T | null>
  exportReport: (reportType: string, format: 'xlsx' | 'csv', filters: Record<string, unknown>, includeCharts?: boolean) => Promise<boolean>
}

// reporting service returns raw JSON (not the ApiResponse wrapper), so we
// bypass the interceptor's .data unwrap via transformResponse.
async function reportGet<T>(endpoint: string, params?: Record<string, unknown>): Promise<T> {
  const res = await apiClient.get<T>(endpoint, { params, transformResponse: [(d) => d] })
  return JSON.parse(res as unknown as string) as T
}

async function downloadBlob(url: string, token?: string): Promise<Blob> {
  const headers: Record<string, string> = {}
  if (token) headers['Authorization'] = `Bearer ${token}`
  const res = await fetch(url, { headers })
  if (!res.ok) throw new Error(`download failed: ${res.status}`)
  return res.blob()
}

export function useReport<T>(options: UseReportOptions<T>): UseReportReturn<T> {
  const { endpoint, initialData } = options
  const [data, setData] = useState<T | null>(initialData ?? null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const toast = useToast()
  const { t } = useTranslation()

  const fetchData = useCallback(async (params?: Record<string, unknown>): Promise<T | null> => {
    setLoading(true)
    setError(null)
    try {
      const result = await reportGet<T>(endpoint, params)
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
    filters: Record<string, unknown>,
    includeCharts: boolean = false
  ): Promise<boolean> => {
    try {
      const result = await apiClient.post<{ file_path: string; file_name?: string }>('/reports/export', {
        report_type: reportType,
        format,
        filters,
        include_charts: includeCharts,
      }) as unknown as { file_path: string; file_name?: string }

      if (result.file_path) {
        const token = localStorage.getItem('access_token') ?? undefined
        const blob = await downloadBlob(`/api${result.file_path}`, token)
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
    filters: Record<string, unknown>,
    includeCharts: boolean = false
  ): Promise<boolean> => {
    setExportLoading(true)
    try {
      const result = await apiClient.post<{ file_path: string; file_name?: string }>('/reports/export', {
        report_type: reportType,
        format,
        filters,
        include_charts: includeCharts,
      }) as unknown as { file_path: string; file_name?: string }

      if (result.file_path) {
        const token = localStorage.getItem('access_token') ?? undefined
        const blob = await downloadBlob(`/api${result.file_path}`, token)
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
