import { useEffect, useMemo, useRef, useState } from 'react'
import { Alert, Button, Form, Modal, Progress, Select, Spin, Tag } from 'antd'
import { CloseOutlined as CloseIcon, DeleteOutlined as RemoveIcon, UploadOutlined as UploadIcon } from '@ant-design/icons'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { Box, Loading, Text } from '@/ui'
import palette from '@/theme/palette'
import { RESERVE_DIRECTIONS, RESERVE_REASONS, batchApi, jobApi, type BatchLog, type Job } from '../api'
import { batchLogText } from '../analysis'
import {
  ADVISED_BATCH_FILES, MAX_BATCH_BYTES, MAX_BATCH_FILES, MAX_FILE_BYTES, RESUME_ACCEPT, directionLabel, errorMessage, formatDateTime, formatFileSize, hasErrorCode, isResumeFile,
  listOf, reasonLabel,
} from '../utils'

interface BatchImportDialogProps {
  onClose: () => void
  onOpenCandidate?: (id: number) => void
  // Which way the dialog opens on: the hiring pipeline (the default) or the talent pool.
  defaultScope?: 'pipeline' | 'pool'
}

export const BATCH_POLL_MS = 800

interface BatchFormValues {
  job_id: string
  reserve_direction: string
  reserve_reason: string
}

const LOG_COLOR: Record<BatchLog['level'], string> = {
  // the log is on a dark ground: every colour is one that reads on it
  info: 'grey.300', success: 'success.light', skip: 'warning.light', warn: 'warning.light', error: 'error.light',
}

// A block with a hairline border: the progress panel and the file being scored.
const CARD = { p: 2, border: '1px solid', borderColor: 'divider', borderRadius: 1, bgcolor: 'background.paper' }
// The mutually exclusive choices are a row of buttons, the chosen one marked by `aria-pressed`.
const CHOICES = { display: 'flex', gap: 1 }

const fileKey = (f: File) => `${f.name}\u0000${f.size}`

// Imports many resumes into one vacancy (or into the talent pool) at once. The files go up in one request and are processed
// in the background by the server one after another; this dialog polls the progress, shows the log as it grows and,
// when the batch is done, the five best-scored people of it. While the batch runs the dialog cannot be closed by Esc or
// a click outside.
export function BatchImportDialog({ onClose, onOpenCandidate, defaultScope = 'pipeline' }: BatchImportDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  // The vacancy (or the pool words) live in the form: it holds them and hands over what was picked.
  const [form] = Form.useForm<BatchFormValues>()
  const jobId = Form.useWatch('job_id', form) ?? ''
  const [scope, setScope] = useState<'pipeline' | 'pool'>(defaultScope)
  const [files, setFiles] = useState<File[]>([])
  const [dragOver, setDragOver] = useState(false)
  const [taskId, setTaskId] = useState<string | null>(null)
  const input = useRef<HTMLInputElement>(null)
  const logEnd = useRef<HTMLDivElement>(null)

  const { data: jobsRes } = useQuery({ queryKey: ['jobs', 'open'], queryFn: () => jobApi.list({ status: '招聘中' }) })
  const jobs = listOf<Job>(jobsRes)
  // The first vacancy that is hiring is the default, as in rims.
  useEffect(() => {
    if (!jobId && jobs.length > 0) form.setFieldValue('job_id', String(jobs[0].id))
  }, [jobs, jobId, form])

  const progressQuery = useQuery({
    queryKey: ['resume-batch', taskId],
    queryFn: () => batchApi.progress(taskId!),
    enabled: !!taskId,
    // A poll that fails now and then is not the end of the batch; a task the server does not know (expired) is.
    refetchInterval: (q) => (q.state.data?.data?.status === 'done' || hasErrorCode(q.state.error, 'RECRUIT_BATCH_TASK_NOT_FOUND') ? false : BATCH_POLL_MS),
    retry: false,
  })
  const progress = progressQuery.data?.success === true ? progressQuery.data.data : undefined
  const lost = hasErrorCode(progressQuery.error, 'RECRUIT_BATCH_TASK_NOT_FOUND')
  const phase: 'select' | 'running' | 'done' = !taskId ? 'select' : progress?.status === 'done' ? 'done' : 'running'
  const running = phase === 'running' && !lost

  const finished = progress?.status === 'done'
  useEffect(() => {
    if (finished) for (const key of ['candidates', 'jobs', 'project-teams']) queryClient.invalidateQueries({ queryKey: [key] })
  }, [finished, queryClient])

  const logCount = progress?.logs.length ?? 0
  useEffect(() => {
    logEnd.current?.scrollIntoView?.({ block: 'end' })
  }, [logCount])

  const start = useMutation({
    mutationFn: (values: BatchFormValues) => {
      const body = new FormData()
      if (scope === 'pool') {
        body.append('to_pool', 'true')
        if (values.reserve_reason) body.append('reserve_reason', values.reserve_reason)
        if (values.reserve_direction) body.append('reserve_direction', values.reserve_direction)
      } else {
        body.append('job_id', values.job_id)
      }
      for (const f of files) body.append('files', f)
      return batchApi.upload(body)
    },
    onSuccess: (res) => setTaskId(res.data.task_id),
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.intake.batch.startFailed'))),
  })

  const totalSize = useMemo(() => files.reduce((s, f) => s + f.size, 0), [files])

  const addFiles = (incoming: File[]) => {
    const resumes = incoming.filter((f) => isResumeFile(f.name))
    if (resumes.length < incoming.length) toast.warning(t('recruit.intake.batch.skippedTypes', { count: incoming.length - resumes.length }))
    setFiles((prev) => {
      // by name and size: the same file picked twice is one
      const map = new Map(prev.map((f) => [fileKey(f), f]))
      for (const f of resumes) map.set(fileKey(f), f)
      return [...map.values()]
    })
  }

  const tooMany = files.length > MAX_BATCH_FILES
  const tooBig = totalSize > MAX_BATCH_BYTES
  const canStart = files.length > 0 && !tooMany && !tooBig && (scope === 'pool' || !!jobId) && !start.isPending
  const percent = progress && progress.total > 0 ? Math.round((progress.done / progress.total) * 100) : 0

  const again = () => { setFiles([]); setTaskId(null) }

  const jobOptions = [
    ...(jobs.length === 0 ? [{ value: '', label: t('recruit.message.noOpenJob'), disabled: true }] : []),
    ...jobs.map((j) => ({ value: String(j.id), label: `${j.project_team_name} - ${j.title}` })),
  ]

  return (
    <Modal
      open
      closable={false}
      width={640}
      onCancel={running || start.isPending ? undefined : onClose}
      title={
        <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1 }}>
          {t('recruit.intake.batch.title')}
          <Button
            type="text"
            size="small"
            aria-label={t('common.action.close')}
            icon={<CloseIcon aria-hidden />}
            disabled={running || start.isPending}
            onClick={onClose}
          />
        </Box>
      }
      footer={
        phase === 'select' ? [
          <Button key="cancel" onClick={onClose} disabled={start.isPending}>{t('common.action.cancel')}</Button>,
          <Button key="start" type="primary" disabled={!canStart} onClick={() => form.submit()}>
            {t(scope === 'pool' ? 'recruit.intake.batch.startPool' : 'recruit.intake.batch.start')}
          </Button>,
        ] : (phase === 'done' || lost) ? [
          <Button key="again" onClick={again}>{t('recruit.intake.batch.again')}</Button>,
          <Button key="done" type="primary" onClick={onClose}>{t('recruit.intake.upload.done')}</Button>,
        ] : null
      }
    >
      {phase === 'select' && (
        <Form
          form={form}
          layout="vertical"
          initialValues={{ job_id: '', reserve_direction: '', reserve_reason: '' }}
          onFinish={(values) => start.mutate(values)}
        >
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
            <Box>
              <Text variant="caption" color="text.secondary">{t('recruit.intake.batch.scopeLabel')}</Text>
              <Box role="group" aria-label={t('recruit.intake.batch.scopeLabel')} sx={CHOICES}>
                <Button
                  size="small"
                  aria-pressed={scope === 'pipeline'}
                  type={scope === 'pipeline' ? 'primary' : 'default'}
                  onClick={() => setScope('pipeline')}
                >
                  {t('recruit.intake.upload.scopePipeline')}
                </Button>
                <Button
                  size="small"
                  aria-pressed={scope === 'pool'}
                  type={scope === 'pool' ? 'primary' : 'default'}
                  onClick={() => setScope('pool')}
                >
                  {t('recruit.intake.upload.scopePool')}
                </Button>
              </Box>
            </Box>
            {scope === 'pipeline' ? (
              <Form.Item name="job_id" label={t('recruit.intake.batch.targetJob')} extra={t('recruit.intake.batch.targetJobHint')} required>
                <Select options={jobOptions} />
              </Form.Item>
            ) : (
              <>
                <Alert type="warning" title={t('recruit.intake.upload.poolHint')} />
                <Box sx={{ display: 'flex', gap: 2 }}>
                  <Box sx={{ flex: 1 }}>
                    <Form.Item name="reserve_direction" label={t('recruit.field.direction')}>
                      <Select
                        options={[
                          { value: '', label: t('recruit.label.directionAny') },
                          ...RESERVE_DIRECTIONS.map((d) => ({ value: d, label: directionLabel(t, d) })),
                        ]}
                      />
                    </Form.Item>
                  </Box>
                  <Box sx={{ flex: 1 }}>
                    <Form.Item name="reserve_reason" label={t('recruit.field.reserveReason')}>
                      <Select
                        options={[
                          { value: '', label: t('recruit.label.reasonUnset') },
                          ...RESERVE_REASONS.map((r) => ({ value: r, label: reasonLabel(t, r) })),
                        ]}
                      />
                    </Form.Item>
                  </Box>
                </Box>
              </>
            )}

            <Box
              onDragOver={(e) => { e.preventDefault(); setDragOver(true) }}
              onDragLeave={() => setDragOver(false)}
              onDrop={(e) => { e.preventDefault(); setDragOver(false); addFiles(Array.from(e.dataTransfer.files)) }}
              onClick={() => input.current?.click()}
              sx={{
                p: 4, textAlign: 'center', cursor: 'pointer', border: '1px dashed',
                borderColor: dragOver ? 'primary.main' : 'divider',
                borderRadius: 1,
                bgcolor: dragOver ? 'action.hover' : 'background.paper',
              }}
            >
              <UploadIcon aria-hidden style={{ fontSize: 36, color: palette.primary.main }} />
              <Text sx={{ fontWeight: 600, display: 'block' }}>{t('recruit.intake.batch.drop')}</Text>
              <Text variant="caption" color="text.secondary">{t('recruit.intake.batch.dropHint', { advised: ADVISED_BATCH_FILES, max_mb: MAX_FILE_BYTES >> 20 })}</Text>
              <input
                ref={input}
                type="file"
                multiple
                hidden
                accept={RESUME_ACCEPT}
                aria-label={t('recruit.intake.batch.fileInput')}
                onClick={(e) => e.stopPropagation()}
                onChange={(e) => { addFiles(Array.from(e.target.files ?? [])); e.target.value = '' }}
              />
            </Box>

            {files.length > 0 && (
              <>
                <Text variant="body2">{t('recruit.intake.batch.selected', { count: files.length, size: formatFileSize(totalSize) })}</Text>
                {files.length > ADVISED_BATCH_FILES && !tooMany && <Alert type="info" title={t('recruit.intake.batch.advised', { count: ADVISED_BATCH_FILES })} />}
                {tooMany && <Alert type="error" title={t('recruit.message.batchTooManyFiles', { max: MAX_BATCH_FILES })} />}
                {tooBig && <Alert type="error" title={t('recruit.message.fileTooLarge', { max_mb: MAX_BATCH_BYTES >> 20 })} />}
                <Box sx={{ maxHeight: 224, overflow: 'auto', border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>
                  {files.map((f) => (
                    <Box
                      key={fileKey(f)}
                      sx={{ display: 'flex', alignItems: 'center', gap: 1, px: 1.5, py: 0.5, borderBottom: 1, borderColor: 'divider', '&:last-of-type': { borderBottom: 'none' } }}
                    >
                      <Box sx={{ flex: 1, minWidth: 0 }}>
                        <Text variant="body2" noWrap>{f.name}</Text>
                        <Text variant="caption" color="text.secondary" component="div">{formatFileSize(f.size)}</Text>
                      </Box>
                      <Button
                        type="text"
                        size="small"
                        aria-label={`${t('recruit.intake.batch.remove')} ${f.name}`}
                        icon={<RemoveIcon aria-hidden />}
                        onClick={() => setFiles((p) => p.filter((x) => x !== f))}
                      />
                    </Box>
                  ))}
                </Box>
              </>
            )}
            <Text variant="caption" color="text.secondary">{t('recruit.intake.batch.dedupHint')}</Text>
          </Box>
        </Form>
      )}

      {phase !== 'select' && (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
          {progressQuery.isError && !lost && <Alert type="warning" title={t('recruit.intake.batch.pollFailed')} />}
          {lost && <Alert type="error" title={errorMessage(t, progressQuery.error, t('recruit.message.batchTaskNotFound'))} />}
          {progress && (
            <>
              <Text variant="body2" color="text.secondary">
                {phase === 'done'
                  ? t('recruit.intake.batch.doneSummary', { total: progress.total, operator: progress.operator })
                  : t('recruit.intake.batch.runningSummary', { operator: progress.operator })}
              </Text>
              <Box sx={CARD}>
                <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 1 }}>
                  <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                    {phase === 'running' && <Spin size="small" aria-hidden />}
                    <Text variant="body2" sx={{ fontWeight: 600 }}>{t(phase === 'done' ? 'recruit.intake.batch.finished' : 'recruit.intake.batch.pipelineRunning')}</Text>
                  </Box>
                  <Text variant="h6">{percent}%</Text>
                </Box>
                <Progress percent={percent} size="small" showInfo={false} aria-label={t('recruit.intake.progress.bar')} />
                <Box sx={{ display: 'flex', justifyContent: 'space-between', mt: 1 }}>
                  <Text variant="caption">{t('recruit.intake.batch.doneOf', { done: progress.done, total: progress.total })}</Text>
                  {phase === 'running' && progress.current_file && <Text variant="caption" noWrap sx={{ ml: 2, maxWidth: '60%' }}>{t('recruit.intake.batch.current', { file: progress.current_file })}</Text>}
                </Box>
                <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 1, mt: 1.5, textAlign: 'center' }}>
                  {([['success', progress.success_count, 'success.main'], ['dup', progress.dup_count, 'warning.main'], ['fail', progress.fail_count, 'error.main']] as const).map(([k, n, color]) => (
                    <Box key={k} sx={{ bgcolor: 'action.hover', borderRadius: 1, py: 1 }}>
                      <Text variant="h5" sx={{ color }} data-testid={`batch-${k}`}>{n}</Text>
                      <Text variant="caption" color="text.secondary">{t(`recruit.intake.batch.stat.${k}`)}</Text>
                    </Box>
                  ))}
                </Box>
              </Box>

              <Box>
                <Box sx={{ display: 'flex', justifyContent: 'space-between' }}>
                  <Text variant="caption" color="text.secondary">{t('recruit.intake.batch.logTitle')}</Text>
                  <Text variant="caption" color="text.secondary">{t('recruit.intake.batch.logRecent')}</Text>
                </Box>
                <Box role="log" aria-label={t('recruit.intake.batch.logTitle')} sx={{ mt: 0.5, p: 1.5, height: phase === 'running' ? 260 : 160, overflow: 'auto', bgcolor: 'grey.900', borderRadius: 1, fontFamily: 'monospace', fontSize: 12, lineHeight: 1.7 }}>
                  {progress.logs.map((l, i) => (
                    <Box key={i} sx={{ color: LOG_COLOR[l.level] ?? 'grey.400' }} data-level={l.level}>
                      <Box component="span" sx={{ color: 'grey.500', mr: 1 }}>{formatDateTime(l.at).slice(11)}</Box>{batchLogText(t, l)}
                    </Box>
                  ))}
                  <div ref={logEnd} />
                </Box>
              </Box>

              {phase === 'done' && (
                <Box>
                  <Text variant="subtitle2" sx={{ mb: 1, display: 'block' }}>{t('recruit.intake.batch.topTitle')}</Text>
                  {progress.top_candidates.length === 0 ? (
                    <Text variant="body2" color="text.secondary" align="center" sx={{ display: 'block' }}>{t('recruit.intake.batch.topEmpty')}</Text>
                  ) : (
                    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
                      {progress.top_candidates.map((c, i) => (
                        <Box key={c.candidate_id} sx={{ ...CARD, p: 0 }}>
                          <Button
                            type="text"
                            block
                            aria-label={t('recruit.intake.batch.openCandidate', { name: c.name })}
                            onClick={() => onOpenCandidate?.(c.candidate_id)}
                            style={{ height: 'auto', padding: 8 }}
                          >
                            <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5, width: '100%', minWidth: 0 }}>
                              <Tag color={i === 0 ? 'warning' : 'default'} style={{ marginInlineEnd: 0 }}>{i + 1}</Tag>
                              <Box sx={{ flex: 1, minWidth: 0 }}>
                                <Box sx={{ display: 'flex', gap: 1, alignItems: 'center' }}>
                                  {c.name}
                                  <Tag>{t('recruit.intake.batch.score', { score: c.score })}</Tag>
                                </Box>
                                <Text variant="caption" color="text.secondary" component="div">
                                  {[c.job_title ?? t('recruit.label.pool'), c.phone].join(' · ')}
                                </Text>
                                {c.advantages.length > 0 && (
                                  <Box sx={{ display: 'flex', gap: 0.5, flexWrap: 'wrap', mt: 0.5 }}>
                                    {c.advantages.map((a, k) => <Tag key={k}>{a}</Tag>)}
                                  </Box>
                                )}
                              </Box>
                            </Box>
                          </Button>
                        </Box>
                      ))}
                    </Box>
                  )}
                </Box>
              )}
            </>
          )}
          {!progress && !progressQuery.isError && <Loading sx={{ p: 4 }} />}
        </Box>
      )}
    </Modal>
  )
}
