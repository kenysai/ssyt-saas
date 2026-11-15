import { useEffect } from 'react'
import { Avatar, Button, Form, Input, Modal, Tag, Typography } from 'antd'
import {
  ExportOutlined as OpenIcon, LinkOutlined as LinkIcon, ThunderboltOutlined as SparkleIcon,
} from '@ant-design/icons'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { Box, Text, sxClass } from '@/ui'
import palette from '@/theme/palette'
import { ADVANCE_OPTIONS, candidateApi, interviewApi, type AdvanceTo, type CalendarItem, type InterviewResult } from '../api'
import { asNumber, asRecord, buildQuickEditRequest, isHttpUrl, quickEditDefaults, resultLabel, textList, type QuickEditState } from '../interviewUtils'
import { errorMessage, formatDateTime } from '../utils'
import { CandidateStatusChip } from './CandidateStatusChip'
import { useFormValues } from '@/hooks/useFormValues'

const QUICK_RESULTS: InterviewResult[] = ['通过', '未通过', '爽约']
const ADVANCE_KEYS: Record<AdvanceTo, string> = { next_round: 'quickAdvanceNextRound', pending_offer: 'quickAdvancePendingOffer', keep: 'quickAdvanceKeep' }

const HEADER = { px: 3, py: 2, display: 'flex', alignItems: 'flex-start', gap: 1.5, borderBottom: 1, borderColor: 'divider' }
const COLUMNS = { p: 0, display: 'flex', flexDirection: { xs: 'column', md: 'row' } }
const LEFT = { flex: 1, minWidth: 0, p: 3, display: 'flex', flexDirection: 'column', gap: 2, borderRight: { md: 1 }, borderRightColor: { md: 'divider' } }
const RIGHT = { width: { md: 340 }, flexShrink: 0, p: 3, display: 'flex', flexDirection: 'column', gap: 2 }
const CARD = { p: 1.5, border: 1, borderColor: 'divider', borderRadius: '4px' }
const SCORES = { display: 'grid', gridTemplateColumns: 'repeat(4, 1fr)', gap: 1 }
const SCORE_CELL = { bgcolor: 'grey.50', borderRadius: 1, py: 0.5, textAlign: 'center' }
// A column of fields spaces its rows with its own gap, so a form item in one adds no margin of its own.
const NO_ITEM_MARGIN = { marginBottom: 0 }
// The name of the dialog is not drawn in a header of its own: the candidate's card below is the header, so the name
// antd's title carries is kept out of sight (it is still what names the dialog).
const NAME_ONLY = { position: 'absolute', width: 1, height: 1, overflow: 'hidden', clip: 'rect(0 0 0 0)' }
// One row of buttons where MUI's exclusive ToggleButtonGroup was: the chosen one is the primary one.
const TOGGLE_ROW = { display: 'flex', gap: 1, width: '100%' }
const TOGGLE_COLUMN = { display: 'flex', flexDirection: 'column', gap: 1, width: '100%' }
const ADVANCE_BUTTON = {
  height: 'auto', display: 'flex', flexDirection: 'column', alignItems: 'flex-start', textTransform: 'none', textAlign: 'left', padding: '4px 8px',
} as const

interface QuickInterviewEditDialogProps {
  event: CalendarItem
  onClose: () => void
  onSaved: () => void
  onOpenFullDetail: () => void
}

// The comment, the candidate's stability notes and the result of the interview: the form keeps them, and the two rows
// of buttons write the result and the next step into it.
interface QuickEditValues extends QuickEditState {
  feedback: string
  stability: string
}

// The quick entry from the calendar: the comment and the result of one interview (and the candidate's stability
// notes) without leaving the calendar. A waiting interview starts at "pass, next round", the usual outcome.
export function QuickInterviewEditDialog({ event, onClose, onSaved, onOpenFullDetail }: QuickInterviewEditDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const waiting = event.result === '待面试'
  const [form] = Form.useForm<QuickEditValues>()
  const initialValues: QuickEditValues = { ...quickEditDefaults(event.result), feedback: event.technical_feedback || '', stability: '' }
  const values = useFormValues(form, initialValues)

  const { data } = useQuery({ queryKey: ['candidates', 'detail', event.candidate_id], queryFn: () => candidateApi.get(event.candidate_id) })
  const candidate = data?.success === true && data.data && typeof data.data === 'object' ? data.data : undefined
  const savedStability = candidate?.stability_assessment || ''

  // The candidate's own notes come with the record, after the dialog is open: the box takes them until it is typed in.
  useEffect(() => {
    if (!candidate || form.isFieldTouched('stability')) return
    form.setFieldValue('stability', savedStability)
  }, [candidate, savedStability, form])

  // The AI evaluation as the resume parsing stored it (it may be missing or of another shape).
  const ai = asRecord((candidate as { ai_parsed_info?: unknown } | undefined)?.ai_parsed_info)
  const dims = asRecord(ai.dimensions)
  const suggestions = textList(ai.interview_suggestions)
  const scores: [string, number | null][] = [
    [t('recruit.label.aiOverall'), event.candidate_ai_score],
    [t('recruit.label.aiTech'), asNumber(dims.tech_match)],
    [t('recruit.label.aiBackground'), asNumber(dims.background_match)],
    [t('recruit.label.aiStable'), asNumber(dims.stability_match)],
  ]

  const save = useMutation({
    mutationFn: async (v: QuickEditValues) => {
      await interviewApi.update(event.candidate_id, event.id, buildQuickEditRequest({ result: v.result, advance: v.advance }, v.feedback))
      if (v.stability !== savedStability) await candidateApi.update(event.candidate_id, { stability_assessment: v.stability })
    },
    onSuccess: () => {
      toast.success(t('recruit.toast.interviewSaved'))
      onSaved()
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.toast.saveFailed'))),
    // the interview may be saved even when the stability notes were not: show what the server has now
    onSettled: () => {
      for (const key of ['interviews', 'candidates', 'candidate-timeline']) queryClient.invalidateQueries({ queryKey: [key] })
    },
  })

  const job = [event.project_team_name, event.job_title].filter(Boolean).join('-')

  return (
    <Modal
      open
      title={<span className={sxClass(NAME_ONLY)}>{t('recruit.dialog.quickEdit', { name: event.candidate_name })}</span>}
      width={640}
      styles={{ header: { display: 'none' }, body: { padding: 0 }, footer: { padding: '8px 24px', backgroundColor: palette.grey[50] } }}
      onCancel={save.isPending ? undefined : onClose}
      footer={[
        <Button key="detail" size="small" onClick={onOpenFullDetail}>{t('recruit.action.fullDetail')}</Button>,
        <Box key="spacer" sx={{ flex: 1 }} />,
        <Button key="cancel" onClick={onClose} disabled={save.isPending}>{t('common.action.cancel')}</Button>,
        <Button key="ok" type="primary" loading={save.isPending} onClick={() => form.submit()}>
          {t(waiting ? 'recruit.action.recordResult' : 'common.action.save')}
        </Button>,
      ]}
    >
      <Form form={form} layout="vertical" onFinish={(v) => save.mutate(v)} initialValues={initialValues}>
        {/* the result and the next step are choices, not boxes: the picks below write them into the form */}
        <Form.Item name="result" noStyle><Input type="hidden" /></Form.Item>
        <Form.Item name="advance" noStyle><Input type="hidden" /></Form.Item>
        <Box sx={HEADER}>
          <Avatar size={40} style={{ backgroundColor: palette.primary.main, color: palette.primary.contrastText, flexShrink: 0 }}>
            {event.candidate_name.slice(0, 1)}
          </Avatar>
          <Box sx={{ minWidth: 0, flex: 1 }}>
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
              <Text variant="subtitle1" sx={{ fontWeight: 600 }}>{event.candidate_name}</Text>
              <CandidateStatusChip candidate={{ current_status: event.candidate_current_status, rejection_reason: null, rejection_note: null, rejected_by_name: null, rejected_at: null }} />
              <Tag color="warning" icon={<SparkleIcon aria-hidden />}>{event.candidate_ai_score}</Tag>
              <Text variant="caption" color="text.secondary">{t('recruit.label.roundN', { n: event.round_number })}</Text>
              {isHttpUrl(event.meeting_link) && (
                <Typography.Link href={event.meeting_link!} target="_blank" rel="noopener noreferrer" style={{ display: 'inline-flex', alignItems: 'center', gap: 4, fontSize: 12 }}>
                  <LinkIcon aria-hidden /> {event.meeting_platform || t('recruit.label.meetingLink')} <OpenIcon aria-hidden />
                </Typography.Link>
              )}
            </Box>
            <Text variant="caption" color="text.secondary" sx={{ display: 'flex', flexWrap: 'wrap', columnGap: 2, mt: 0.5 }}>
              <span>{event.candidate_phone}</span>
              <span>{job || '-'}</span>
              {candidate?.expected_salary && <span>{t('recruit.label.expectedSalary', { salary: candidate.expected_salary })}</span>}
              <span>{t('recruit.label.interviewerIs', { name: event.interviewer_name })}</span>
              <span>{formatDateTime(event.appointment_time)}</span>
            </Text>
          </Box>
        </Box>

        <Box sx={COLUMNS}>
          <Box sx={LEFT}>
            <Form.Item name="feedback" label={t('recruit.label.technicalFeedback')} style={NO_ITEM_MARGIN}>
              <Input.TextArea
                autoSize={{ minRows: 6 }}
                placeholder={t('recruit.placeholder.technicalFeedback')}
              />
            </Form.Item>
            <Form.Item name="stability" label={t('recruit.label.stabilityFollows')} style={NO_ITEM_MARGIN}>
              <Input.TextArea
                autoSize={{ minRows: 5 }}
                disabled={!candidate}
                placeholder={t('recruit.placeholder.stabilityQuick')}
              />
            </Form.Item>
          </Box>

          <Box sx={RIGHT}>
            <Box sx={CARD} role="region" aria-label={t('recruit.label.aiAssessment')}>
              <Text variant="subtitle2" sx={{ display: 'flex', alignItems: 'center', gap: 0.75, mb: 1 }}>
                <SparkleIcon aria-hidden style={{ color: palette.primary.main }} /> {t('recruit.label.aiAssessment')}
              </Text>
              <Box sx={SCORES}>
                {scores.map(([label, value]) => (
                  <Box key={label} sx={SCORE_CELL}>
                    <Text variant="caption" color="text.secondary" component="div">{label}</Text>
                    <Text variant="body2" sx={{ fontWeight: 600 }}>{value ?? '-'}</Text>
                  </Box>
                ))}
              </Box>
              {suggestions.length > 0 && (
                <Box component="details" sx={{ mt: 1 }}>
                  <Box component="summary" sx={{ cursor: 'pointer', fontSize: 12, lineHeight: 1.4, color: 'primary.main', fontWeight: 600 }}>{t('recruit.label.aiInterviewSuggestions')}</Box>
                  {suggestions.map((s, i) => <Text key={i} variant="caption" component="div" sx={{ whiteSpace: 'pre-wrap', mt: 0.5 }}>{s}</Text>)}
                </Box>
              )}
            </Box>

            <Text variant="caption" color={waiting ? 'text.secondary' : 'warning.dark'} sx={{ bgcolor: waiting ? 'grey.50' : 'warning.light', borderRadius: 1, px: 1.25, py: 0.75 }}>
              {waiting ? t('recruit.label.quickPendingNote') : t('recruit.label.quickRecordedNote', { result: resultLabel(t, event.result) })}
            </Text>

            <Box>
              <Text variant="body2" sx={{ mb: 1 }}>{t('recruit.field.result')}</Text>
              <Box sx={TOGGLE_ROW} role="group" aria-label={t('recruit.field.result')}>
                {QUICK_RESULTS.map((r) => (
                  <Button
                    key={r}
                    size="small"
                    style={{ flex: 1 }}
                    aria-pressed={values.result === r}
                    type={values.result === r ? 'primary' : 'default'}
                    danger={values.result === r && r === '未通过'}
                    onClick={() => form.setFieldsValue({ result: r, advance: r === '通过' ? values.advance : '' })}
                  >
                    {resultLabel(t, r)}
                  </Button>
                ))}
              </Box>
            </Box>

            {/* the server moves the candidate only when the result changes, so a recorded pass has nothing to choose */}
            {values.result === '通过' && values.result !== event.result && (
              <Box>
                <Text variant="body2" sx={{ mb: 1 }}>{t('recruit.field.advance_to')}</Text>
                <Box sx={TOGGLE_COLUMN} role="group" aria-label={t('recruit.field.advance_to')}>
                  {ADVANCE_OPTIONS.map((a) => (
                    <Button
                      key={a}
                      size="small"
                      block
                      style={ADVANCE_BUTTON}
                      aria-pressed={values.advance === a}
                      type={values.advance === a ? 'primary' : 'default'}
                      onClick={() => form.setFieldsValue({ advance: values.advance === a ? '' : a })}
                    >
                      <b>{t(`recruit.label.${ADVANCE_KEYS[a]}`)}</b>
                      <Text variant="caption" sx={{ opacity: 0.7 }}>{t(`recruit.label.${ADVANCE_KEYS[a]}Hint`)}</Text>
                    </Button>
                  ))}
                </Box>
              </Box>
            )}
          </Box>
        </Box>
      </Form>
    </Modal>
  )
}
