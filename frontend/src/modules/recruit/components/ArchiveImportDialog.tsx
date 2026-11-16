import { useRef, useState } from 'react'
import { Alert, Button, Form, Modal, Select, Table } from 'antd'
import { ICON_DISPLAY, UploadIcon } from '@/ui/icons'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast, InfoHint } from '@/components'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'
import { ARCHIVE_MAX_BYTES, archiveApi, type ArchiveImportResult } from '../api'
import { DEFAULT_RETENTION, RETENTION_OPTIONS, archiveFileTooBig, isArchiveFile, retentionDays, type RetentionKey } from '../archiveUtils'
import { errorMessage } from '../utils'
import { ArchivePublicFields } from './ArchivePublicFields'

interface ArchiveImportDialogProps {
  onClose: () => void
}

interface ArchiveImportValues {
  retention: RetentionKey
}

// Imports a sheet of old resume records (.xlsx or .csv) into the library, then lets the importer choose which of its
// columns the recruiters see on a duplicate hit. The batch is stored at once with no column opened, so closing the
// dialog at the result leaves the safe default.
export function ArchiveImportDialog({ onClose }: ArchiveImportDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [file, setFile] = useState<File | null>(null)
  // How long the batch is kept lives in the form, together with the import it goes with.
  const [form] = Form.useForm<ArchiveImportValues>()
  const [result, setResult] = useState<ArchiveImportResult | null>(null)
  const [pub, setPub] = useState<string[]>([])
  const fileInputRef = useRef<HTMLInputElement>(null)

  const refresh = () => queryClient.invalidateQueries({ queryKey: ['resume-archive'] })

  const importing = useMutation({
    mutationFn: (retention: RetentionKey) => archiveApi.import(file!, retentionDays(retention)),
    onSuccess: (res) => {
      setResult(res.data)
      refresh()
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.archiveLib.import.failed'))),
  })

  const saving = useMutation({
    mutationFn: () => archiveApi.updateBatch(result!.batch_id, { public_fields: pub }),
    onSuccess: () => {
      refresh()
      toast.success(t('recruit.archiveLib.public.saved'))
      onClose()
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.archiveLib.public.saveFailed'))),
  })

  const pick = (f: File | null) => {
    if (!f) return
    if (!isArchiveFile(f.name)) return toast.error(t('recruit.message.archiveFileType'))
    if (archiveFileTooBig(f)) return toast.error(t('recruit.message.fileTooLarge', { max_mb: ARCHIVE_MAX_BYTES >> 20 }))
    setFile(f)
  }

  const busy = importing.isPending || saving.isPending

  return (
    <Modal
      open
      title={
        <>
          {t(result ? 'recruit.archiveLib.import.resultTitle' : 'recruit.archiveLib.import.title')}
          <InfoHint title={t('recruit.archiveLib.import.hint', { max_mb: ARCHIVE_MAX_BYTES >> 20 })} />
        </>
      }
      width={800}
      closable={!busy}
      onCancel={busy ? undefined : onClose}
      footer={!result ? [
        <Button key="cancel" onClick={onClose} disabled={busy}>{t('common.action.cancel')}</Button>,
        <Button key="ok" type="primary" disabled={!file || busy} onClick={() => form.submit()}>
          {t(importing.isPending ? 'recruit.archiveLib.import.working' : 'recruit.archiveLib.import.start')}
        </Button>,
      ] : [
        <Button key="later" onClick={onClose} disabled={busy}>{t('recruit.archiveLib.public.later')}</Button>,
        <Button key="save" type="primary" disabled={busy || pub.length === 0} onClick={() => saving.mutate()}>{t('recruit.archiveLib.public.save')}</Button>,
      ]}
    >
      {!result ? (
        <Form form={form} layout="vertical" initialValues={{ retention: DEFAULT_RETENTION }} onFinish={(values) => importing.mutate(values.retention)}>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <Box
              sx={{
                p: 2,
                display: 'flex',
                alignItems: 'center',
                gap: 2,
                border: '1px dashed',
                borderColor: 'divider',
                borderRadius: '12px',
              }}
            >
              <UploadIcon aria-hidden style={{ fontSize: ICON_DISPLAY.tile, color: palette.primary.main }} />
              <Box sx={{ flex: 1, minWidth: 0 }}>
                <Text variant="body2" sx={{ fontWeight: 600 }} noWrap>{file ? file.name : t('recruit.archiveLib.import.chooseFile')}</Text>
                <Text variant="caption" color="text.secondary">{t('recruit.archiveLib.import.fileHint')}</Text>
              </Box>
              {file && <Button size="small" danger disabled={busy} onClick={() => setFile(null)}>{t('recruit.intake.upload.clearFile')}</Button>}
              <Button size="small" disabled={busy} onClick={() => fileInputRef.current?.click()}>
                {t('recruit.intake.upload.pick')}
              </Button>
              <input
                ref={fileInputRef}
                type="file"
                hidden
                accept=".xlsx,.csv"
                aria-label={t('recruit.archiveLib.import.fileInput')}
                onChange={(e) => { const f = e.target.files?.[0] ?? null; e.target.value = ''; pick(f) }}
              />
            </Box>
            <Form.Item name="retention" label={t('recruit.archiveLib.retention.label')} extra={t('recruit.archiveLib.retention.hint')}>
              <Select
                disabled={busy}
                options={RETENTION_OPTIONS.map((o) => ({ value: o.key, label: t(`recruit.archiveLib.retention.option.${o.key}`) }))}
              />
            </Form.Item>
          </Box>
        </Form>
      ) : (
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Alert
            type="success"
            showIcon
            title={<Text variant="body2" sx={{ fontWeight: 600 }}>{t('recruit.archiveLib.import.done', { imported: result.imported, skipped: result.skipped_no_phone })}</Text>}
            description={
              <>
                {result.truncated_cells > 0 && <Text variant="body2" sx={{ display: 'block' }}>{t('recruit.archiveLib.import.truncated', { count: result.truncated_cells })}</Text>}
                {result.purged_batches > 0 && <Text variant="body2" sx={{ display: 'block' }}>{t('recruit.archiveLib.import.purged', { count: result.purged_batches })}</Text>}
              </>
            }
          />
          <Table
            size="small"
            pagination={false}
            rowKey="sheet"
            dataSource={result.sheets}
            columns={[
              { title: t('recruit.archiveLib.import.sheet'), dataIndex: 'sheet' },
              { title: t('recruit.archiveLib.import.imported'), dataIndex: 'imported', width: 100, align: 'right' },
              { title: t('recruit.archiveLib.import.skipped'), dataIndex: 'skipped_no_phone', width: 100, align: 'right' },
              {
                title: t('recruit.archiveLib.import.note'),
                dataIndex: 'note',
                render: (note?: string) => (note ? t(`recruit.archiveLib.import.sheetNote.${note}`, { defaultValue: note }) : ''),
              },
            ]}
          />
          <Alert type="warning" title={t('recruit.archiveLib.import.publicIntro')} />
          <ArchivePublicFields headers={result.headers} value={pub} onChange={setPub} disabled={saving.isPending} />
        </Box>
      )}
    </Modal>
  )
}
