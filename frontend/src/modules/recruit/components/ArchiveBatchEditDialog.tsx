import { useState } from 'react'
import { Alert, Button, Modal, Select } from 'antd'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { Box, Field, Text } from '@/ui'
import { archiveApi, type ArchiveBatch, type ArchiveBatchEdit } from '../api'
import { RETENTION_OPTIONS, retentionDays, retentionText, sameColumns, type RetentionKey } from '../archiveUtils'
import { errorMessage } from '../utils'
import { ArchivePublicFields } from './ArchivePublicFields'

interface ArchiveBatchEditDialogProps {
  batch: ArchiveBatch
  onClose: () => void
}

// Changes what the recruiters see of a batch on a duplicate hit, and how long the batch is kept. Only what was changed
// is sent; a new retention counts from now.
export function ArchiveBatchEditDialog({ batch, onClose }: ArchiveBatchEditDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const [pub, setPub] = useState<string[]>(batch.public_fields)
  const [retention, setRetention] = useState<RetentionKey | 'keep'>('keep')

  const change: ArchiveBatchEdit = {}
  if (!sameColumns(pub, batch.public_fields)) change.public_fields = pub
  if (retention !== 'keep') change.retention_days = retention === 'forever' ? null : retentionDays(retention)
  const changed = !batch.expired && Object.keys(change).length > 0

  const mutation = useMutation({
    mutationFn: () => archiveApi.updateBatch(batch.batch_id, change),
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
        <Button key="ok" type="primary" disabled={!changed || mutation.isPending} onClick={() => mutation.mutate()}>{t('common.action.save')}</Button>,
      ]}
    >
      <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
        <ArchivePublicFields headers={batch.headers} value={pub} onChange={setPub} disabled={mutation.isPending || batch.expired} />
        <Box>
          <Field label={t('recruit.archiveLib.retention.label')}>
            <Select
              value={retention}
              onChange={(value: RetentionKey | 'keep') => setRetention(value)}
              disabled={mutation.isPending}
              options={[
                { value: 'keep', label: t('recruit.archiveLib.retention.keep', { current: retentionText(t, batch) }) },
                ...RETENTION_OPTIONS.map((o) => ({ value: o.key, label: t(`recruit.archiveLib.retention.option.${o.key}`) })),
              ]}
            />
          </Field>
          <Text variant="caption" color="text.secondary">{t('recruit.archiveLib.retention.fromNow')}</Text>
        </Box>
        {batch.expired && <Alert type="warning" showIcon title={t('recruit.archiveLib.batch.expiredNote')} />}
      </Box>
    </Modal>
  )
}
