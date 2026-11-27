import { useEffect, useState } from 'react'
import { Button, Checkbox, Form, Input, Modal } from 'antd'
import { useTranslation } from 'react-i18next'
import { Box, Text } from '@/ui'
import { REJECTION_REASONS, REJECTION_REASON_OTHER } from '../api'
import { reasonLabel } from '../utils'

interface RejectDialogProps {
  busy?: boolean
  // The talent pool refuses a candidate who is waiting to start or has joined, so the box is left out there.
  hideToPool?: boolean
  onClose: () => void
  onConfirm: (reason: string, note: string, alsoToPool: boolean) => void
}

interface RejectValues {
  note: string
  toPool: boolean
}

// The eight reasons laid out two to a row; one of them is always the chosen one.
const REASONS = { display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 1 }
// A column of fields spaces its rows with its own gap, so a form item in one adds no margin of its own.
const NO_ITEM_MARGIN = { marginBottom: 0 }

// Marking a candidate rejected needs one of the eight reasons; "other" also needs a note. It can also put the
// candidate into the talent pool at the same time.
export function RejectDialog({ busy, hideToPool, onClose, onConfirm }: RejectDialogProps) {
  const { t } = useTranslation()
  // The reasons are a row of buttons, the note and the pool box are form fields.
  const [form] = Form.useForm<RejectValues>()
  const [reason, setReason] = useState('')
  const noteRequired = reason === REJECTION_REASON_OTHER
  const note = Form.useWatch('note', form) ?? ''
  const noteMissing = noteRequired && !note.trim()
  const canSubmit = !!reason && !noteMissing

  // "Other" is what makes the note required: the message under it follows the reason at once (antd would only look
  // at the note itself when the note changes).
  useEffect(() => {
    form.validateFields(['note']).catch(() => undefined)
  }, [reason, form])

  return (
    <Modal
      open
      title={t('recruit.dialog.reject')}
      width={360}
      onCancel={busy ? undefined : onClose}
      footer={[
        <Button key="cancel" onClick={onClose} disabled={busy}>{t('common.action.cancel')}</Button>,
        <Button key="ok" danger type="primary" disabled={!canSubmit || busy} onClick={() => form.submit()}>
          {t('recruit.action.confirmReject')}
        </Button>,
      ]}
    >
      <Form form={form} layout="vertical" onFinish={(values) => onConfirm(reason, values.note.trim(), values.toPool)} initialValues={{ note: '', toPool: false }}>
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
          <Form.Item
            name="note"
            label={t('recruit.field.rejectNote')}
            style={NO_ITEM_MARGIN}
            rules={noteRequired ? [{ required: true, whitespace: true, message: t('recruit.warning.rejectNoteRequired') }] : []}
          >
            <Input.TextArea
              autoSize={{ minRows: 2, maxRows: 6 }}
              placeholder={t(noteRequired ? 'recruit.placeholder.rejectNoteRequired' : 'recruit.placeholder.rejectNote')}
            />
          </Form.Item>
          {!hideToPool && (
            <Form.Item name="toPool" valuePropName="checked" noStyle>
              <Checkbox>
                <Text variant="body2">{t('recruit.label.alsoToPool')}</Text>
              </Checkbox>
            </Form.Item>
          )}
        </Box>
      </Form>
    </Modal>
  )
}
