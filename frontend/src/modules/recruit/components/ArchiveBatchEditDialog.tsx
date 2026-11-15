import { Alert, Button, Form, Modal, Select } from 'antd'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { Box, Text } from '@/ui'
import { archiveApi, type ArchiveBatch, type ArchiveBatchEdit } from '../api'
import { RETENTION_OPTIONS, retentionDays, retentionText, sameColumns, type RetentionKey } from '../archiveUtils'
import { errorMessage } from '../utils'
import { ArchivePublicFields } from './ArchivePublicFields'
import { useFormValues } from '@/hooks/useFormValues'

interface ArchiveBatchEditDialogProps {
  batch: ArchiveBatch
  onClose: () => void
}

interface ArchiveBatchValues {
  public_fields: string[]
  retention: RetentionKey | 'keep'
}

// The columns of a batch as a form control: the wrapper is what makes the value and the change optional, the way the
// form hands them to the control it holds (the component itself asks for both).
function PublicFields({ headers, disabled, value, onChange }: { headers: string[]; disabled: boolean; value?: string[]; onChange?: (fields: string[]) => void }) {
  return <ArchivePublicFields headers={headers} disabled={disabled} value={value ?? []} onChange={onChange ?? (() => undefined)} />
}

// Changes what the recruiters see of a batch on a duplicate hit, and how long the batch is kept. Only what was changed
// is sent; a new retention counts from now.
export function ArchiveBatchEditDialog({ batch, onClose }: ArchiveBatchEditDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  // The columns and the retention live in the form; the form starts at what the batch holds now.
  const [form] = Form.useForm<ArchiveBatchValues>()
  const initialValues: ArchiveBatchValues = { public_fields: batch.public_fields, retention: 'keep' }
  const values = useFormValues(form, initialValues)

  const changeOf = (v: ArchiveBatchValues): ArchiveBatchEdit => {
    const change: ArchiveBatchEdit = {}
    if (!sameColumns(v.public_fields, batch.public_fields)) change.public_fields = v.public_fields
    if (v.retention !== 'keep') change.retention_days = v.retention === 'forever' ? null : retentionDays(v.retention)
    return change
  }
  const changed = !batch.expired && Object.keys(changeOf(values)).length > 0

  const mutation = useMutation({
    mutationFn: (v: ArchiveBatchValues) => archiveApi.updateBatch(batch.batch_id, changeOf(v)),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['resume-archive'] })
      toast.success(t('recruit.archiveLib.batch.saved'))
      onClose()
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.archiveLib.batch.saveFailed'))),
  })

  return (
    <Modal
      open
      title={t('recruit.archiveLib.batch.editTitle', { file: batch.filename })}
      width={640}
      onCancel={mutation.isPending ? undefined : onClose}
      footer={[
        <Button key="cancel" onClick={onClose} disabled={mutation.isPending}>{t('common.action.cancel')}</Button>,
        <Button key="ok" type="primary" disabled={!changed || mutation.isPending} onClick={() => form.submit()}>{t('common.action.save')}</Button>,
      ]}
    >
      <Form form={form} layout="vertical" onFinish={(v) => mutation.mutate(v)} initialValues={initialValues}>
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Form.Item name="public_fields" noStyle>
            <PublicFields headers={batch.headers} disabled={mutation.isPending || batch.expired} />
          </Form.Item>
          <Box>
            <Form.Item name="retention" label={t('recruit.archiveLib.retention.label')}>
              <Select
                disabled={mutation.isPending}
                options={[
                  { value: 'keep', label: t('recruit.archiveLib.retention.keep', { current: retentionText(t, batch) }) },
                  ...RETENTION_OPTIONS.map((o) => ({ value: o.key, label: t(`recruit.archiveLib.retention.option.${o.key}`) })),
                ]}
              />
            </Form.Item>
            <Text variant="caption" color="text.secondary">{t('recruit.archiveLib.retention.fromNow')}</Text>
          </Box>
          {batch.expired && <Alert type="warning" showIcon title={t('recruit.archiveLib.batch.expiredNote')} />}
        </Box>
      </Form>
    </Modal>
  )
}
