import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Box, Button, Chip, Dialog, DialogActions, DialogContent, DialogTitle, FormControl, IconButton, InputLabel,
  Link, MenuItem, Select, TextField, Tooltip, Typography,
} from '@mui/material'
import DeleteOutlineIcon from '@mui/icons-material/DeleteOutlined'
import AttachFileIcon from '@mui/icons-material/AttachFile'
import { ConfirmDialog, useToast } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'
import {
  DISCIPLINE_CATEGORIES, MAX_ATTACHMENTS, MAX_ATTACHMENT_BYTES, employeeApi,
  type DisciplineKind, type EmployeeDisciplineRecord,
} from '../api'

interface Props {
  employeeId: number
  canEdit: boolean // employee:edit-discipline
}

const KINDS: DisciplineKind[] = ['reward', 'penalty']
const ACCEPT = '.pdf,.png,.jpg,.jpeg,.docx'
const ALLOWED = /\.(pdf|png|jpe?g|docx)$/i
const today = () => new Date().toISOString().substring(0, 10)
const emptyForm = () => ({ kind: 'penalty' as DisciplineKind, category: 'warning', amount: '', occurred_on: today(), reason: '' })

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
  const [form, setForm] = useState(emptyForm())
  const [files, setFiles] = useState<File[]>([])
  const [deleting, setDeleting] = useState<EmployeeDisciplineRecord | null>(null)
  const [openId, setOpenId] = useState<number | null>(null) // the record whose files are shown

  const refresh = () => queryClient.invalidateQueries({ queryKey })

  const createMutation = useMutation({
    mutationFn: async () => {
      const res = await employeeApi.createDisciplineRecord(employeeId, {
        kind: form.kind,
        category: form.category,
        amount: form.amount === '' ? undefined : Number(form.amount),
        occurred_on: form.occurred_on,
        reason: form.reason,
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
    setForm(emptyForm())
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

  const valid = !!form.occurred_on && form.reason.trim() !== '' && (form.amount === '' || Number(form.amount) >= 0)

  if (isError) return <Typography variant="body2" color="error">{t('employee.discipline.loadError')}</Typography>
  if (!data) return <Typography variant="body2" color="text.secondary">{t('common.message.loading')}</Typography>

  return (
    <Box>
      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1 }}>
        <Typography variant="body2" color="text.secondary">{records.length === 0 ? t('employee.discipline.none') : ''}</Typography>
        {canEdit && <Button size="small" onClick={openAdd}>{t('employee.discipline.add')}</Button>}
      </Box>

      {records.length > 0 && (
        <Box component="ul" sx={{ listStyle: 'none', m: 0, p: 0, borderTop: '1px solid', borderColor: 'divider' }}>
          {records.map(r => (
            <Box component="li" key={r.id} sx={{ py: 1, borderBottom: '1px solid', borderColor: 'divider' }}>
              <Box sx={{ display: 'flex', alignItems: 'flex-start', gap: 1 }}>
                <Box sx={{ flex: 1, minWidth: 0 }}>
                  <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, flexWrap: 'wrap' }}>
                    <Chip size="small" color={r.kind === 'reward' ? 'success' : 'error'} label={t(`employee.discipline.kind.${r.kind}`)} />
                    <Typography variant="body2" sx={{ fontWeight: 600 }}>{t(`employee.discipline.category.${r.category}`)}</Typography>
                    {r.amount != null && <Typography variant="body2">{r.amount.toLocaleString()}</Typography>}
                  </Box>
                  <Typography variant="body2" sx={{ mt: 0.25, whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{r.reason}</Typography>
                  <Typography variant="caption" color="text.secondary">
                    {r.occurred_on.substring(0, 10)}{r.created_by ? ` · ${r.created_by}` : ''}
                  </Typography>
                  {(r.attachment_count > 0 || canEdit) && (
                    <Box>
                      <Button size="small" startIcon={<AttachFileIcon fontSize="small" />} sx={{ ml: -0.75 }}
                        onClick={() => setOpenId(openId === r.id ? null : r.id)}>
                        {t('employee.discipline.attachmentCount', { count: r.attachment_count })}
                      </Button>
                    </Box>
                  )}
                </Box>
                {canEdit && (
                  <Tooltip title={t('common.action.delete')}>
                    <IconButton size="small" aria-label={t('common.action.delete')} onClick={() => setDeleting(r)}>
                      <DeleteOutlineIcon fontSize="small" />
                    </IconButton>
                  </Tooltip>
                )}
              </Box>
              {openId === r.id && <RecordFiles employeeId={employeeId} record={r} canEdit={canEdit} onChanged={refresh} />}
            </Box>
          ))}
        </Box>
      )}

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('employee.discipline.add')}</DialogTitle>
        <DialogContent>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pt: 1 }}>
            <FormControl>
              <InputLabel id="discipline-kind-label">{t('employee.discipline.kindLabel')}</InputLabel>
              <Select labelId="discipline-kind-label" value={form.kind} label={t('employee.discipline.kindLabel')}
                onChange={e => {
                  const kind = e.target.value as DisciplineKind
                  setForm({ ...form, kind, category: DISCIPLINE_CATEGORIES[kind][0] })
                }}>
                {KINDS.map(k => <MenuItem key={k} value={k}>{t(`employee.discipline.kind.${k}`)}</MenuItem>)}
              </Select>
            </FormControl>
            <FormControl>
              <InputLabel id="discipline-category-label">{t('employee.discipline.categoryLabel')}</InputLabel>
              <Select labelId="discipline-category-label" value={form.category} label={t('employee.discipline.categoryLabel')}
                onChange={e => setForm({ ...form, category: e.target.value })}>
                {DISCIPLINE_CATEGORIES[form.kind].map(c => <MenuItem key={c} value={c}>{t(`employee.discipline.category.${c}`)}</MenuItem>)}
              </Select>
            </FormControl>
            <TextField label={t('employee.discipline.amount')} type="number" value={form.amount}
              slotProps={{ htmlInput: { min: 0 } }} onChange={e => setForm({ ...form, amount: e.target.value })} />
            <TextField label={t('employee.discipline.occurredOn')} type="date" required value={form.occurred_on}
              slotProps={{ inputLabel: { shrink: true }, htmlInput: { max: today() } }}
              onChange={e => setForm({ ...form, occurred_on: e.target.value })} />
            <TextField label={t('employee.discipline.reason')} required multiline minRows={3} value={form.reason}
              slotProps={{ htmlInput: { maxLength: 2000 } }} onChange={e => setForm({ ...form, reason: e.target.value })} />
            <Box>
              <Button size="small" startIcon={<AttachFileIcon />} onClick={() => fileInput.current?.click()} disabled={files.length >= MAX_ATTACHMENTS}>
                {t('employee.discipline.upload')}
              </Button>
              <input ref={fileInput} type="file" hidden multiple accept={ACCEPT} data-testid="discipline-file-input" onChange={e => pickFiles(e.target.files)} />
              <Typography variant="caption" color="text.secondary" sx={{ display: 'block' }}>{t('employee.discipline.uploadHint')}</Typography>
              {files.map((f, i) => (
                <Box key={`${f.name}-${i}`} sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
                  <Typography variant="body2" sx={{ flex: 1, minWidth: 0, overflowWrap: 'anywhere' }}>{f.name}</Typography>
                  <IconButton size="small" aria-label={t('employee.discipline.deleteAttachment')} onClick={() => setFiles(files.filter((_, j) => j !== i))}>
                    <DeleteOutlineIcon fontSize="small" />
                  </IconButton>
                </Box>
              ))}
            </Box>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={() => createMutation.mutate()} disabled={!valid || createMutation.isPending}>
            {t('employee.hr.save')}
          </Button>
        </DialogActions>
      </Dialog>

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
          <Link component="button" type="button" variant="body2" underline="hover" sx={{ textAlign: 'left', overflowWrap: 'anywhere' }}
            aria-label={`${t('employee.discipline.download')} ${a.file_name}`} onClick={() => download(a.id, a.file_name)}>
            {a.file_name}
          </Link>
          {canEdit && (
            <IconButton size="small" aria-label={`${t('employee.discipline.deleteAttachment')} ${a.file_name}`} onClick={() => remove.mutate(a.id)}>
              <DeleteOutlineIcon fontSize="small" />
            </IconButton>
          )}
        </Box>
      ))}
      {canEdit && list.length < MAX_ATTACHMENTS && (
        <>
          <Button size="small" startIcon={<AttachFileIcon fontSize="small" />} disabled={upload.isPending} onClick={() => input.current?.click()}>
            {t('employee.discipline.upload')}
          </Button>
          <input ref={input} type="file" hidden accept={ACCEPT} onChange={e => pick(e.target.files)} />
        </>
      )}
    </Box>
  )
}
