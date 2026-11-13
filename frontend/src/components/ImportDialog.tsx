import { useState, type ReactNode } from 'react'
import { Alert, Button, Checkbox, Flex, Modal, Table, Typography } from 'antd'
import { DownloadOutlined, UploadOutlined } from '@ant-design/icons'
import { useTranslation } from 'react-i18next'
import { downloadSampleFile, type SampleColumn } from '@/utils/importFile'
import { importRowErrorMessage } from '@/utils/apiError'

export interface ImportResultRowBase {
  action: 'created' | 'updated' | 'skipped' | 'error'
  error?: string
  error_code?: string
  error_details?: Record<string, unknown> | null
}

export interface ImportResultBase<RR extends ImportResultRowBase> {
  total: number
  created: number
  updated: number
  skipped: number
  errors: number
  rows: RR[]
}

export interface ImportPreviewColumn<T> {
  header: string
  width?: number
  render: (row: T, index: number) => ReactNode
}

export interface ImportResultColumn<RR> {
  header: string
  render: (row: RR) => ReactNode
}

interface ImportDialogProps<T, RR extends ImportResultRowBase> {
  open: boolean
  onClose: () => void
  title: string
  hint: string
  fileName: string
  onSelectFile: (file: File) => void
  rows: T[]
  previewColumns: ImportPreviewColumn<T>[]
  overwrite: boolean
  onOverwriteChange: (v: boolean) => void
  overwriteLabel: string
  result: ImportResultBase<RR> | null
  resultColumns: ImportResultColumn<RR>[]
  loading: boolean
  onSubmit: () => void
  sampleFileName: string
  sampleColumns: SampleColumn[]
  sampleExampleRow?: string[]
  // Optional: per-row warnings. Rows with a non-empty result get a warning background;
  // when any row has warnings, warningHint is shown as a top alert.
  rowWarning?: (row: T, index: number) => string[]
  warningHint?: string
  // Optional: paginate the preview table (for large imports). Omit to show all rows.
  pageSize?: number
}

// A row tinted for a warning: the theme has no "warning surface" token, so this is the warning
// colour at low opacity.
const WARNING_ROW = { background: 'rgba(250, 173, 20, 0.12)' }

// Shared batch-import dialog: file picker -> editable preview table -> submit -> per-row result table.
// Used by the "数据字典" entities (departments/positions/tech-stacks/asset-categories/clients) and projects.
export function ImportDialog<T, RR extends ImportResultRowBase>({
  open,
  onClose,
  title,
  hint,
  fileName,
  onSelectFile,
  rows,
  previewColumns,
  overwrite,
  onOverwriteChange,
  overwriteLabel,
  result,
  resultColumns,
  loading,
  onSubmit,
  sampleFileName,
  sampleColumns,
  sampleExampleRow,
  rowWarning,
  warningHint,
  pageSize,
}: ImportDialogProps<T, RR>) {
  const { t } = useTranslation()
  const inputId = 'import-dialog-file-input'
  const [page, setPage] = useState(0)

  const paginated = pageSize ? rows.slice(page * pageSize, (page + 1) * pageSize) : rows
  const pageOffset = pageSize ? page * pageSize : 0
  const hasWarnings = rowWarning ? rows.some((r, i) => rowWarning(r, i).length > 0) : false

  const actionColor = (action: RR['action']) =>
    action === 'created' ? '#389e0d' : action === 'updated' ? '#0958d9' : action === 'error' ? '#cf1322' : '#71717a'

  return (
    <Modal
      open={open}
      onCancel={onClose}
      title={title}
      width={880}
      footer={[
        <Button key="close" onClick={onClose}>
          {t('common.action.close')}
        </Button>,
        !result && (
          <Button key="submit" type="primary" onClick={onSubmit} disabled={loading || rows.length === 0}>
            {loading ? t('importDialog.importing') : t('importDialog.submitButton', { count: rows.length })}
          </Button>
        ),
      ]}
    >
      <Flex vertical gap={16} style={{ paddingTop: 8 }}>
        <Typography.Text type="secondary">{hint}</Typography.Text>

        <Flex align="center" gap={16} wrap>
          <input
            id={inputId}
            type="file"
            accept=".csv,.xlsx,.xls"
            style={{ display: 'none' }}
            onChange={(e) => {
              const f = e.target.files?.[0]
              if (f) onSelectFile(f)
              e.target.value = ''
            }}
          />
          <label htmlFor={inputId}>
            <Button icon={<UploadOutlined aria-hidden />}>{t('importDialog.selectFile')}</Button>
          </label>
          <Button
            type="text"
            icon={<DownloadOutlined aria-hidden />}
            onClick={() => downloadSampleFile(sampleFileName, sampleColumns, sampleExampleRow)}
          >
            {t('importDialog.downloadSample')}
          </Button>
          {fileName && (
            <Typography.Text>{t('importDialog.fileSelected', { name: fileName, count: rows.length })}</Typography.Text>
          )}
        </Flex>

        {rows.length > 0 && !result && hasWarnings && warningHint && <Alert type="warning" showIcon title={warningHint} />}

        {rows.length > 0 && !result && (
          <Table
            size="small"
            rowKey={(record) => String(record.key)}
            dataSource={paginated.map((row, idx) => ({ row, key: String(pageOffset + idx), index: pageOffset + idx }))}
            onRow={(record) => ({
              style: rowWarning && rowWarning(record.row, record.index).length ? WARNING_ROW : undefined,
            })}
            pagination={pageSize && rows.length > pageSize ? {
              current: page + 1,
              pageSize,
              total: rows.length,
              showSizeChanger: false,
              onChange: (next) => setPage(next - 1),
            } : false}
            columns={[
              { key: '__index', width: 48, title: '#', render: (_v, record) => record.index + 1 },
              ...previewColumns.map((col, colIdx) => ({
                key: `preview-${colIdx}`,
                title: col.header,
                width: col.width,
                render: (_v: unknown, record: { row: T; index: number }) => col.render(record.row, record.index),
              })),
            ]}
          />
        )}

        {rows.length > 0 && !result && (
          <Checkbox checked={overwrite} onChange={(e) => onOverwriteChange(e.target.checked)}>
            {overwriteLabel}
          </Checkbox>
        )}

        {result && (
          <Alert
            type={result.errors > 0 ? 'warning' : 'success'}
            showIcon
            title={t('importDialog.resultSummary', {
              created: result.created,
              updated: result.updated,
              skipped: result.skipped,
              errors: result.errors,
            })}
          />
        )}

        {result && result.rows.length > 0 && (
          <Table
            size="small"
            rowKey="key"
            dataSource={result.rows.map((row, idx) => ({ row, key: String(idx) }))}
            pagination={false}
            columns={[
              ...resultColumns.map((col, colIdx) => ({
                key: `result-${colIdx}`,
                title: col.header,
                render: (_v: unknown, record: { row: RR }) => col.render(record.row),
              })),
              {
                key: '__action',
                title: t('importDialog.resultColumn'),
                render: (_v: unknown, record: { row: RR }) => (
                  <span style={{ color: actionColor(record.row.action) }}>
                    {record.row.action === 'created' ? t('importDialog.rowAction.created')
                      : record.row.action === 'updated' ? t('importDialog.rowAction.updated')
                      : record.row.action === 'skipped' ? t('importDialog.rowAction.skipped')
                      : importRowErrorMessage(record.row, t('importDialog.rowAction.error'))}
                  </span>
                ),
              },
            ]}
          />
        )}
      </Flex>
    </Modal>
  )
}
