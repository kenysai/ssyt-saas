import { useState } from 'react'
import { Button, Checkbox, Input, Modal } from 'antd'
import { useTranslation } from 'react-i18next'
import { Box, Field, Text } from '@/ui'
import { REJECTION_REASONS, REJECTION_REASON_OTHER } from '../api'
import { reasonLabel } from '../utils'

interface RejectDialogProps {
  busy?: boolean
  onClose: () => void
  onConfirm: (reason: string, note: string, alsoToPool: boolean) => void
}

// The eight reasons laid out two to a row; one of them is always the chosen one.
const REASONS = { display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 1 }

// Marking a candidate rejected needs one of the eight reasons; "other" also needs a note. It can also put the
// candidate into the talent pool at the same time.
export function RejectDialog({ busy, onClose, onConfirm }: RejectDialogProps) {
  const { t } = useTranslation()
  const [reason, setReason] = useState('')
  const [note, setNote] = useState('')
  const [toPool, setToPool] = useState(false)
  const noteRequired = reason === REJECTION_REASON_OTHER
  const noteMissing = noteRequired && !note.trim()
  const canSubmit = !!reason && !noteMissing

  return (
    <Modal
      open
      title={t('recruit.dialog.reject')}
      width={360}
      onCancel={busy ? undefined : onClose}
      footer={[
        <Button key="cancel" onClick={onClose} disabled={busy}>{t('common.action.cancel')}</Button>,
        <Button key="ok" danger type="primary" disabled={!canSubmit || busy} onClick={() => onConfirm(reason, note.trim(), toPool)}>
          {t('recruit.action.confirmReject')}
        </Button>,
      ]}
    >
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
        <Box>
          <Text variant="body2" sx={{ mb: 1, display: 'block' }}>
            {t('recruit.field.rejectReason')} <span aria-hidden>*</span>
          </Text>
          <Box sx={REASONS} role="group" aria-label={t('recruit.field.rejectReason')}>
            {REJECTION_REASONS.map((r) => (
              <Button
                key={r}
                size="small"
                aria-pressed={reason === r}
                type={reason === r ? 'primary' : 'default'}
                danger={reason === r}
                style={{ justifyContent: 'flex-start' }}
                onClick={() => setReason(r)}
              >
                {reasonLabel(t, r)}
              </Button>
            ))}
          </Box>
        </Box>
        <Field
          label={t('recruit.field.rejectNote')}
          required={noteRequired}
          error={noteMissing}
          helperText={noteMissing ? t('recruit.warning.rejectNoteRequired') : undefined}
        >
          <Input.TextArea
            autoSize={{ minRows: 2, maxRows: 6 }}
            value={note}
            placeholder={t(noteRequired ? 'recruit.placeholder.rejectNoteRequired' : 'recruit.placeholder.rejectNote')}
            onChange={(e) => setNote(e.target.value)}
          />
        </Field>
        <Checkbox checked={toPool} onChange={(e) => setToPool(e.target.checked)}>
          <Text variant="body2">{t('recruit.label.alsoToPool')}</Text>
        </Checkbox>
      </Box>
    </Modal>
  )
}
