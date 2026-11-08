import { useState } from 'react'
import { Alert, Button, Modal, Spin, Tag } from 'antd'
import { CloseOutlined } from '@ant-design/icons'
import type { UseQueryResult } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { formatDateTime } from '@/utils/date'
import { Box, Text } from '@/ui'
import type { InsightPeriod, InsightVersion } from '../api'
import { UnverifiedNote } from './UnverifiedNote'

interface InsightHistoryDialogProps {
  period: InsightPeriod
  start: string
  end: string
  history: Pick<UseQueryResult, 'isLoading' | 'isError' | 'refetch'>
  items: InsightVersion[]
  onClose: () => void
}

// The versions kept of one period's insight, newest first: a list, and one version's text opened from it. The
// states are loading, failed, empty, the list and the detail.
export function InsightHistoryDialog({ period, start, end, history, items, onClose }: InsightHistoryDialogProps) {
  const { t } = useTranslation()
  const [open, setOpen] = useState<number | null>(null)
  const detail = open === null ? undefined : items.find((v) => v.version === open)

  const sourceTag = (v: InsightVersion) => (
    <Tag color={v.source === 'ai' ? 'processing' : 'default'}>{v.source === 'ai' ? t('recruitReport.insight.sourceAi') : t('recruitReport.insight.sourceLocal')}</Tag>
  )

  return (
    <Modal
      open
      width={480}
      onCancel={onClose}
      // the cross sits in the title, as it did: no second one in the corner
      closable={false}
      title={
        <Box sx={{ display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', gap: 1, pr: 1 }}>
          <Box>
            {detail ? t('recruitReport.insight.historyDetail', { version: detail.version }) : t('recruitReport.insight.history')}
            <Text variant="caption" color="text.secondary" component="div">{t(`recruitReport.insight.period_${period}`)} · {start} → {end}</Text>
          </Box>
          <Button type="text" icon={<CloseOutlined aria-hidden />} onClick={onClose} aria-label={t('common.action.close')} />
        </Box>
      }
      footer={[
        detail && <Button key="back" onClick={() => setOpen(null)}>{t('recruitReport.insight.backToList')}</Button>,
        <Button key="close" onClick={onClose}>{t('common.action.close')}</Button>,
      ]}
    >
      {detail ? (
        <>
          <Box sx={{ display: 'flex', gap: 1, alignItems: 'center', flexWrap: 'wrap', mb: 1.5 }}>
            {sourceTag(detail)}
            <Text variant="caption" color="text.secondary">{formatDateTime(detail.generated_at)}</Text>
          </Box>
          <Text variant="body2" sx={{ whiteSpace: 'pre-wrap', lineHeight: 1.9 }}>{detail.summary}</Text>
          <UnverifiedNote numbers={detail.numbers_unverified ?? []} />
        </>
      ) : history.isLoading ? (
        // antd's Spin has no role of its own; the progressbar is what the callers (and the E2E settle helpers) wait on.
        <Box sx={{ display: 'flex', justifyContent: 'center', py: 6 }} role="progressbar">
          <Spin />
        </Box>
      ) : history.isError ? (
        <Alert
          type="error"
          showIcon
          title={t('recruitReport.insight.historyFailed')}
          action={<Button size="small" onClick={() => void history.refetch()}>{t('recruitReport.action.retry')}</Button>}
        />
      ) : items.length === 0 ? (
        <Text color="text.secondary" sx={{ py: 4, textAlign: 'center', display: 'block' }}>{t('recruitReport.insight.historyEmpty')}</Text>
      ) : (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
          {items.map((v) => (
            <Box
              key={v.version}
              component="button"
              type="button"
              onClick={() => setOpen(v.version)}
              aria-label={t('recruitReport.insight.version', { version: v.version })}
              sx={{ textAlign: 'left', cursor: 'pointer', border: '1px solid', borderColor: v.is_current ? 'primary.main' : 'divider', borderRadius: 2, p: 1.5, bgcolor: 'background.paper', font: 'inherit', color: 'inherit', '&:hover': { borderColor: 'primary.main' } }}
            >
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 1 }}>
                <Text variant="subtitle2">{t('recruitReport.insight.version', { version: v.version })}</Text>
                {v.is_current && <Tag color="processing">{t('recruitReport.insight.current')}</Tag>}
                {sourceTag(v)}
              </Box>
              <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr 1fr', sm: 'repeat(3, 1fr)' }, gap: 1 }}>
                <Box><Text variant="caption" color="text.secondary" component="div">{t('recruitReport.insight.model')}</Text><Text variant="caption">{v.model_name || '—'}</Text></Box>
                <Box><Text variant="caption" color="text.secondary" component="div">{t('recruitReport.insight.generatedBy')}</Text><Text variant="caption">{v.generated_by || t('recruitReport.insight.system')}</Text></Box>
                <Box><Text variant="caption" color="text.secondary" component="div">{t('recruitReport.insight.generatedAt')}</Text><Text variant="caption">{formatDateTime(v.generated_at)}</Text></Box>
              </Box>
            </Box>
          ))}
        </Box>
      )}
    </Modal>
  )
}
