import { useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'
import { reportApi } from '../api'

// Asks the backend to build the file, then downloads it as a blob
// (both via apiClient, so Authorization + 401 refresh are handled there).
// Returns false when the backend did not return a file path.
async function exportAndDownload(
  reportType: string,
  format: 'xlsx' | 'csv',
  filters: Record<string, unknown>,
  includeCharts: boolean,
): Promise<boolean> {
  const result = await reportApi.exportReport({
    report_type: reportType,
    format,
    filters,
    include_charts: includeCharts,
  })
  if (!result.file_path) return false

  const blob = await reportApi.download(result.file_path)
  const url = window.URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = result.file_name || `report.${format}`
  document.body.appendChild(a)
  a.click()
  window.URL.revokeObjectURL(url)
  document.body.removeChild(a)
  return true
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
      if (await exportAndDownload(reportType, format, filters, includeCharts)) {
        toast.success(t('report.toast.exportSuccess'))
        return true
      }
      toast.error(t('report.error.downloadFailed'))
      return false
    } catch (err) {
      toast.error(apiErrorMessage(err, t('report.error.exportFailed')))
      return false
    } finally {
      setExportLoading(false)
    }
  }, [toast, t])

  return { exportReport, exportLoading }
}
