import { useEffect, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { departmentApi, type ImportDepartmentResult, type ImportDepartmentResultRow, type ImportDepartmentRow } from '../api'
import { ImportDialog, useToast } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'
import { cleanText, parseTableFile } from '@/utils/importFile'

// Batch import of departments from a spreadsheet.
export function DepartmentImportDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [rows, setRows] = useState<ImportDepartmentRow[]>([])
  const [fileName, setFileName] = useState('')
  const [result, setResult] = useState<ImportDepartmentResult | null>(null)
  const [loading, setLoading] = useState(false)
  const [overwrite, setOverwrite] = useState(false)

  // Every opening starts from an empty form.
  useEffect(() => {
    if (!open) return
    setRows([])
    setFileName('')
    setResult(null)
    setOverwrite(false)
  }, [open])

  const handleFile = async (file: File) => {
    setFileName(file.name)
    setResult(null)
    try {
      const { headers, rows: rawRows } = await parseTableFile(file)
      const nameIdx = headers.indexOf('name')
      const parentPathIdx = headers.indexOf('parent_path')
      const orderIdx = headers.indexOf('order_index')
      const hideIdx = headers.indexOf('hide_dept')
      if (!headers.length || !rawRows.length) { toast.error(t('importDialog.toast.emptyFile')); return }
      const parsed: ImportDepartmentRow[] = rawRows
        .map((r) => {
          const row: ImportDepartmentRow = {
            name: cleanText(r[nameIdx] || ''),
            parent_path: parentPathIdx >= 0 ? cleanText(r[parentPathIdx] || '') : '',
          }
          if (orderIdx >= 0 && r[orderIdx]) row.order_index = Number(cleanText(r[orderIdx])) || undefined
          if (hideIdx >= 0 && r[hideIdx]) row.hide_dept = ['1', 'true', '是', 'yes'].includes(cleanText(r[hideIdx]).toLowerCase())
          return row
        })
        .filter((r) => r.name)
      if (!parsed.length) { toast.error(t('importDialog.toast.noData')); return }
      setRows(parsed)
    } catch {
      toast.error(t('importDialog.toast.parseFailed'))
    }
  }

  const handleSubmit = async () => {
    if (!rows.length) return
    setLoading(true)
    try {
      const res = await departmentApi.import(rows, overwrite)
      if (res.success && res.data) {
        setResult(res.data)
        queryClient.invalidateQueries({ queryKey: ['departments'] })
      } else {
        toast.error(t('importDialog.toast.failed'))
      }
    } catch (e) {
      toast.error(apiErrorMessage(e, t('importDialog.toast.requestFailed')))
    } finally {
      setLoading(false)
    }
  }

  return (
    <ImportDialog<ImportDepartmentRow, ImportDepartmentResultRow>
      open={open}
      onClose={onClose}
      title={t('deptSettings.import.title')}
      hint={t('deptSettings.import.hint')}
      fileName={fileName}
      onSelectFile={handleFile}
      rows={rows}
      previewColumns={[
        { header: t('deptSettings.field.name'), render: (row) => row.name },
        { header: t('deptSettings.import.parentPath'), render: (row) => row.parent_path || '-' },
      ]}
      overwrite={overwrite}
      onOverwriteChange={setOverwrite}
      overwriteLabel={t('importDialog.overwrite')}
      result={result}
      resultColumns={[
        { header: t('deptSettings.field.name'), render: (r) => r.name },
        { header: t('deptSettings.import.parentPath'), render: (r) => r.path || '-' },
      ]}
      loading={loading}
      onSubmit={handleSubmit}
      sampleFileName="departments_sample.xlsx"
      sampleColumns={[
        { key: 'name', zh: '名称', en: 'Name' },
        { key: 'parent_path', zh: '上级部门路径', en: 'Parent Path' },
        { key: 'order_index', zh: '排序', en: 'Order' },
        { key: 'hide_dept', zh: '是否隐藏', en: 'Hidden' },
      ]}
      sampleExampleRow={['技术部', '', '1', '']}
    />
  )
}
