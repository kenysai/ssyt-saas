import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button, Form, Input, Modal, Select, Tag, Tooltip } from 'antd'
import { DeleteOutlined as DeleteOutlineIcon, PaperClipOutlined as AttachFileIcon } from '@ant-design/icons'
import { ConfirmDialog, useToast } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'
import { Box, Loading, Text } from '@/ui'
import {
  DISCIPLINE_CATEGORIES, MAX_ATTACHMENTS, MAX_ATTACHMENT_BYTES, employeeApi,
  type DisciplineKind, type EmployeeDisciplineRecord,
} from '../api'

interface Props {
  employeeId: number
  canEdit: boolean // employee:edit-discipline
}

interface DisciplineFormValues {
  kind: DisciplineKind
  category: string
  amount: string
  occurred_on: string
  reason: string
}

const KINDS: DisciplineKind[] = ['reward', 'penalty']
const ACCEPT = '.pdf,.png,.jpg,.jpeg,.docx'
const ALLOWED = /\.(pdf|png|jpe?g|docx)$/i
const today = () => new Date().toISOString().substring(0, 10)
const emptyForm = (): DisciplineFormValues => ({ kind: 'penalty', category: 'warning', amount: '', occurred_on: today(), reason: '' })
// The box holding the dialog's fields already spaces them out; antd's own item margin would be added to it.
const NO_ITEM_MARGIN = { marginBottom: 0 }

/** The rewards and penalties of an employee, newest first, with the files attached to each. */
export function EmployeeDisciplineSection({ employeeId, canEdit }: Props) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const queryKey = ['employees', employeeId, 'discipline-records']
  const fileInput = useRef<HTMLInputElement>(null)

  const { data, isError } = useQuery({ queryKey, queryFn: () => employeeApi.listDisciplineRecords(employeeId) })
  const records: EmployeeDisciplineRecord[] = data?.success ? data.data : []

  const [dialogOpen, setDialogOpen] = useState(false)
  // The dialog's values live in the form; saving is guarded by the record being complete, which the button says.
  const [form] = Form.useForm<DisciplineFormValues>()
  const kind = Form.useWatch('kind', form) ?? 'penalty'
  const amount = Form.useWatch('amount', form) ?? ''
  const occurredOn = Form.useWatch('occurred_on', form) ?? ''
  const reasonText = Form.useWatch('reason', form) ?? ''
  const [files, setFiles] = useState<File[]>([])
  const [deleting, setDeleting] = useState<EmployeeDisciplineRecord | null>(null)
  const [openId, setOpenId] = useState<number | null>(null) // the record whose files are shown

  const refresh = () => queryClient.invalidateQueries({ queryKey })

  const createMutation = useMutation({
    mutationFn: async (values: DisciplineFormValues) => {
      const res = await employeeApi.createDisciplineRecord(employeeId, {
        kind: values.kind,
        category: values.category,
        amount: values.amount === '' ? undefined : Number(values.amount),
        occurred_on: values.occurred_on,
        reason: values.reason,
      })
      if (!res.success) return res
      // the record exists now: a file that fails does not undo it, it is reported and can be uploaded again
      let failed = false
      for (const f of files) {
        try { await employeeApi.uploadDisciplineAttachment(employeeId, res.data.id, f) } catch { failed = true }
      }
      if (failed) toast.error(t('employee.toast.attachmentError'))
      return res
    },
    onSuccess: () => {
      toast.success(t('employee.toast.disciplineSaveSuccess'))
      refresh()
      setDialogOpen(false)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('employee.toast.disciplineSaveError'))),
  })

  const deleteMutation = useMutation({
    mutationFn: (recordId: number) => employeeApi.deleteDisciplineRecord(employeeId, recordId),
    onSuccess: () => {
      toast.success(t('employee.toast.disciplineDeleteSuccess'))
      refresh()
      setDeleting(null)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('employee.toast.disciplineDeleteError'))),
  })

  const openAdd = () => {
    form.setFieldsValue(emptyForm())
    setFiles([])
    setDialogOpen(true)
  }

  const pickFiles = (picked: FileList | null) => {
    const next = [...files]
    for (const f of Array.from(picked ?? [])) {
      if (!ALLOWED.test(f.name)) toast.error(t('employee.discipline.fileType', { name: f.name }))
      else if (f.size > MAX_ATTACHMENT_BYTES) toast.error(t('employee.discipline.fileTooLarge', { name: f.name }))
      else if (next.length >= MAX_ATTACHMENTS) { toast.error(t('employee.discipline.tooMany')); break }
      else next.push(f)
    }
    setFiles(next)
    if (fileInput.current) fileInput.current.value = ''
  }

  const valid = !!occurredOn && reasonText.trim() !== '' && (amount === '' || Number(amount) >= 0)

  if (isError) return <Text variant="body2" color="error.main">{t('employee.discipline.loadError')}</Text>
  if (!data) return <Loading size="small" />

  return (
    <Box>
      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1 }}>
        <Text variant="body2" color="text.secondary">{records.length === 0 ? t('employee.discipline.none') : ''}</Text>
        {canEdit && <Button size="small" onClick={openAdd}>{t('employee.discipline.add')}</Button>}
      </Box>

      {records.length > 0 && (
        <Box component="ul" sx={{ listStyle: 'none', m: 0, p: 0, borderTop: '1px solid', borderColor: 'divider' }}>
          {records.map(r => (
            <Box component="li" key={r.id} sx={{ py: 1, borderBottom: '1px solid', borderColor: 'divider' }}>
              <Box sx={{ display: 'flex', alignItems: 'flex-start', gap: 1 }}>
                <Box sx={{ flex: 1, minWidth: 0 }}>
                  <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, flexWrap: 'wrap' }}>
                    <Tag color={r.kind === 'reward' ? 'success' : 'error'}>{t(`employee.discipline.kind.${r.kind}`)}</Tag>
                    <Text variant="body2" sx={{ fontWeight: 600 }}>{t(`employee.discipline.category.${r.category}`)}</Text>
                    {r.amount != null && <Text variant="body2">{r.amount.toLocaleString()}</Text>}
                  </Box>
                  <Text variant="body2" sx={{ mt: 0.25, whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{r.reason}</Text>
                  <Text variant="caption" color="text.secondary">
                    {r.occurred_on.substring(0, 10)}{r.created_by ? ` · ${r.created_by}` : ''}
                  </Text>
                  {(r.attachment_count > 0 || canEdit) && (
                    <Box>
                      <Button size="small" icon={<AttachFileIcon aria-hidden />} style={{ marginLeft: -6 }}
                        onClick={() => setOpenId(openId === r.id ? null : r.id)}>
                        {t('employee.discipline.attachmentCount', { count: r.attachment_count })}
                      </Button>
                    </Box>
                  )}
                </Box>
                {canEdit && (
                  <Tooltip title={t('common.action.delete')}>
                    <Button type="text" size="small" aria-label={t('common.action.delete')} icon={<DeleteOutlineIcon aria-hidden />}
                      onClick={() => setDeleting(r)} />
                  </Tooltip>
                )}
              </Box>
              {openId === r.id && <RecordFiles employeeId={employeeId} record={r} canEdit={canEdit} onChanged={refresh} />}
            </Box>
          ))}
        </Box>
      )}

      <Modal
        open={dialogOpen}
        title={t('employee.discipline.add')}
        width={480}
        onCancel={() => setDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" onClick={() => form.submit()} disabled={!valid || createMutation.isPending}>
            {t('employee.hr.save')}
          </Button>,
        ]}
      >
        <Form form={form} layout="vertical" onFinish={(values) => createMutation.mutate(values)} initialValues={emptyForm()}>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pt: 1 }}>
            <Form.Item name="kind" label={t('employee.discipline.kindLabel')} style={NO_ITEM_MARGIN}>
              <Select
                // the categories offered follow the kind: a reward cannot be a warning
                onChange={(next: DisciplineKind) => form.setFieldValue('category', DISCIPLINE_CATEGORIES[next][0])}
                options={KINDS.map(k => ({ value: k, label: t(`employee.discipline.kind.${k}`) }))}
              />
            </Form.Item>
            <Form.Item name="category" label={t('employee.discipline.categoryLabel')} style={NO_ITEM_MARGIN}>
              <Select
                options={DISCIPLINE_CATEGORIES[kind].map(c => ({ value: c, label: t(`employee.discipline.category.${c}`) }))}
              />
            </Form.Item>
            <Form.Item name="amount" label={t('employee.discipline.amount')} style={NO_ITEM_MARGIN}>
              <Input type="number" min={0} />
            </Form.Item>
            <Form.Item
              name="occurred_on"
              label={t('employee.discipline.occurredOn')}
              required
              style={NO_ITEM_MARGIN}
            >
              <Input type="date" max={today()} />
            </Form.Item>
            <Form.Item
              name="reason"
              label={t('employee.discipline.reason')}
              required
              style={NO_ITEM_MARGIN}
            >
              <Input.TextArea autoSize={{ minRows: 3 }} maxLength={2000} />
            </Form.Item>
            <Box>
              <Button size="small" icon={<AttachFileIcon aria-hidden />} onClick={() => fileInput.current?.click()} disabled={files.length >= MAX_ATTACHMENTS}>
                {t('employee.discipline.upload')}
              </Button>
              <input ref={fileInput} type="file" hidden multiple accept={ACCEPT} data-testid="discipline-file-input" onChange={e => pickFiles(e.target.files)} />
              <Text variant="caption" color="text.secondary" sx={{ display: 'block' }}>{t('employee.discipline.uploadHint')}</Text>
              {files.map((f, i) => (
                <Box key={`${f.name}-${i}`} sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
                  <Text variant="body2" sx={{ flex: 1, minWidth: 0, overflowWrap: 'anywhere' }}>{f.name}</Text>
                  <Button type="text" size="small" aria-label={t('employee.discipline.deleteAttachment')} icon={<DeleteOutlineIcon aria-hidden />}
                    onClick={() => setFiles(files.filter((_, j) => j !== i))} />
                </Box>
              ))}
            </Box>
          </Box>
        </Form>
      </Modal>

      <ConfirmDialog
        open={!!deleting}
        title={t('employee.discipline.deleteTitle')}
        message={t('employee.discipline.deleteConfirm', { date: deleting?.occurred_on.substring(0, 10) ?? '' })}
        onConfirm={() => deleting && deleteMutation.mutate(deleting.id)}
        onCancel={() => setDeleting(null)}
        confirmColor="error"
        confirmText={t('common.action.delete')}
        loading={deleteMutation.isPending}
      />
    </Box>
  )
}

/** The files of one record: download, and (with edit rights) upload more or delete. */
function RecordFiles({ employeeId, record, canEdit, onChanged }: { employeeId: number; record: EmployeeDisciplineRecord; canEdit: boolean; onChanged: () => void }) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const input = useRef<HTMLInputElement>(null)
  const queryKey = ['employees', employeeId, 'discipline-records', record.id, 'attachments']
  const { data } = useQuery({ queryKey, queryFn: () => employeeApi.listDisciplineAttachments(employeeId, record.id) })
  const list = data?.success ? data.data : []
  const changed = () => { queryClient.invalidateQueries({ queryKey }); onChanged() }
  const fail = (e: unknown) => toast.error(apiErrorMessage(e, t('employee.toast.attachmentError')))

  const upload = useMutation({
    mutationFn: (f: File) => employeeApi.uploadDisciplineAttachment(employeeId, record.id, f),
    onSuccess: changed,
    onError: fail,
  })
  const remove = useMutation({
    mutationFn: (id: number) => employeeApi.deleteDisciplineAttachment(employeeId, record.id, id),
    onSuccess: changed,
    onError: fail,
  })
  const download = async (id: number, name: string) => {
    try {
      const blob = await employeeApi.downloadDisciplineAttachment(employeeId, record.id, id)
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = name
      a.click()
      URL.revokeObjectURL(url)
    } catch (e) {
      fail(e)
    }
  }
  const pick = (picked: FileList | null) => {
    const f = picked?.[0]
    if (input.current) input.current.value = ''
    if (!f) return
    if (!ALLOWED.test(f.name)) toast.error(t('employee.discipline.fileType', { name: f.name }))
    else if (f.size > MAX_ATTACHMENT_BYTES) toast.error(t('employee.discipline.fileTooLarge', { name: f.name }))
    else upload.mutate(f)
  }

  return (
    <Box sx={{ mt: 0.5, pl: 1, borderLeft: '2px solid', borderColor: 'divider' }}>
      {list.map(a => (
        <Box key={a.id} sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
          <Button type="link" size="small" style={{ height: 'auto', padding: 0, textAlign: 'left', overflowWrap: 'anywhere' }}
            aria-label={`${t('employee.discipline.download')} ${a.file_name}`} onClick={() => download(a.id, a.file_name)}>
            {a.file_name}
          </Button>
          {canEdit && (
            <Button type="text" size="small" aria-label={`${t('employee.discipline.deleteAttachment')} ${a.file_name}`}
              icon={<DeleteOutlineIcon aria-hidden />} onClick={() => remove.mutate(a.id)} />
          )}
        </Box>
      ))}
      {canEdit && list.length < MAX_ATTACHMENTS && (
        <>
          <Button size="small" icon={<AttachFileIcon aria-hidden />} disabled={upload.isPending} onClick={() => input.current?.click()}>
            {t('employee.discipline.upload')}
          </Button>
          <input ref={input} type="file" hidden accept={ACCEPT} onChange={e => pick(e.target.files)} />
        </>
      )}
    </Box>
  )
}
