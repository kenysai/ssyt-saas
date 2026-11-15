import { useState } from 'react'
import { AutoComplete, Button, Form, Input, Modal, Spin, Typography } from 'antd'
import { ClockCircleOutlined as ClockIcon, LinkOutlined as LinkIcon, ThunderboltOutlined as ParseIcon } from '@ant-design/icons'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { employeeApi, type EmployeeOption } from '@/modules/employee/api'
import { Box, Text } from '@/ui'
import { ADVANCE_OPTIONS, interviewApi, type AdvanceTo, type Interview, type InterviewResult } from '../api'
import {
  applyParsedInvitation, buildInterviewRequest, dateTimeInputToIso, firstUrl, interviewToValues, isHttpUrl, newInterviewValues, resultLabel,
  type InterviewFormMode, type InterviewFormValues,
} from '../interviewUtils'
import { errorMessage, listOf } from '../utils'
import { useFormValues } from '@/hooks/useFormValues'

const RECORD_RESULTS: InterviewResult[] = ['通过', '未通过', '爽约', '待定']
const RESULT_COLORS: Record<string, 'success' | 'error' | 'warning' | 'primary'> = { 通过: 'success', 未通过: 'error', 爽约: 'warning', 待定: 'warning' }
const PARSED_KEYS = { link: 'parsedLink', platform: 'parsedPlatform', time: 'parsedTime' } as const
const ADVANCE_KEYS: Record<AdvanceTo, string> = { next_round: 'advanceNextRound', pending_offer: 'advancePendingOffer', keep: 'advanceKeep' }

// The pale block a part of the form sits in — the meeting invitation and the mode note.
const PANEL = { p: 1.5, border: '1px solid', borderColor: 'divider', borderRadius: 1, bgcolor: 'action.hover' }
// The mutually exclusive choices are a row of buttons, the chosen one marked by `aria-pressed`.
const CHOICES = { display: 'flex', gap: 1 }
// A column of fields spaces its rows with its own gap, so a form item in one adds no margin of its own.
const NO_ITEM_MARGIN = { marginBottom: 0 }

const employeeLabel = (e: EmployeeOption) => (e.employee_no ? `${e.name} (${e.employee_no})` : e.name)

interface InterviewFormDialogProps {
  candidateId: number
  // 'schedule' puts a new interview in the diary, 'edit' changes one that is still waiting, 'result' records its outcome.
  mode: InterviewFormMode
  interview?: Interview // the one being edited or recorded; absent when scheduling
  nextRound: number // the round a new interview starts at
  onClose: () => void
}

// Scheduling, editing and recording an interview. Scheduling leaves the result at "to interview" and moves the
// candidate to "interviewing"; recording a pass also asks where the candidate goes next.
export function InterviewFormDialog({ candidateId, mode, interview, nextRound, onClose }: InterviewFormDialogProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  // Every value of the form lives in the form: the round, the time, the interviewer and the feedback in items of
  // their own, the meeting link the parser reads out of the pasted invitation and the two rows of buttons (the
  // result and the next step) in items that draw nothing. What the form holds is read back for the parts drawn
  // beside the fields — the next step, the parsed link, the suggestion list of the interviewer — which antd hands
  // over one task after the change.
  const [form] = Form.useForm<InterviewFormValues>()
  const initialValues = interview ? interviewToValues(interview, mode) : newInterviewValues(nextRound)
  const values = useFormValues(form, initialValues)
  // The round stands in the title of the dialog, which is drawn above the form: it is kept here as well, so that the
  // title is in step with the box as it is typed.
  const [typedRound, setTypedRound] = useState(initialValues.round_number)
  const [parsing, setParsing] = useState(false)
  const [parseHint, setParseHint] = useState('')

  // Active employees to pick the interviewer from; an existing interviewer who has left or was entered before stays selectable.
  const { data: employeesRes } = useQuery({ queryKey: ['employees', 'options', 'interviewer'], queryFn: () => employeeApi.options({ status: 'active', limit: 5000 }) })
  const employees = listOf<EmployeeOption>(employeesRes)
  const interviewerName = values.interviewer_name.trim()
  const interviewerOptions: EmployeeOption[] =
    interviewerName && !employees.some((e) => e.name === interviewerName)
      ? [...employees, { id: -1, name: interviewerName, employee_no: '', position: '', status: '', department_ids: [], department_name: '' }]
      : employees
  // The box shows the employee as "name (number)" while the form keeps the name alone: a label is turned back into a
  // name on the way in, and a name back into a label on the way out.
  const nameOfLabel = (label: string) => interviewerOptions.find((e) => employeeLabel(e) === label)?.name ?? label
  const labelOfName = (name: string) => {
    const e = interviewerOptions.find((x) => x.name === String(name ?? '').trim())
    return e ? employeeLabel(e) : (name ?? '')
  }

  const save = useMutation({
    mutationFn: (v: InterviewFormValues) => {
      const body = buildInterviewRequest(mode, v)
      return interview ? interviewApi.update(candidateId, interview.id, body) : interviewApi.create(candidateId, body)
    },
    onSuccess: () => {
      // the status moves with an interview, and the timeline and the lists show it
      for (const key of ['interviews', 'candidates', 'candidate-timeline']) queryClient.invalidateQueries({ queryKey: [key] })
      toast.success(t('recruit.toast.interviewSaved'))
      onClose()
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.toast.saveFailed'))),
  })

  const parse = async () => {
    const text = ((form.getFieldValue('meeting_text') as string) || (form.getFieldValue('meeting_link') as string) || '').trim()
    if (!text) return toast.error(t('recruit.message.meetingTextRequired'))
    setParsing(true)
    setParseHint('')
    try {
      const res = await interviewApi.parseLink(text)
      if (!res.success || !res.data) throw new Error('not a result')
      const { values: next, filled } = applyParsedInvitation(form.getFieldsValue(), res.data)
      form.setFieldsValue(next)
      if (filled.length === 0) setParseHint(t('recruit.message.parseNothing'))
      else {
        const found = filled.map((f) => t(`recruit.label.${PARSED_KEYS[f]}`)).join(' / ')
        const hint = res.data.raw_time_hint ? t('recruit.label.parsedHint', { text: res.data.raw_time_hint }) : ''
        const noTime = res.data.scrape_error ? ` ${t('recruit.message.meetingTimeNotFound')}` : ''
        setParseHint(`${t('recruit.label.parsedFound', { found })}${hint}${noTime}`)
      }
    } catch (err) {
      setParseHint(errorMessage(t, err, t('recruit.message.parseFailed')))
    } finally {
      setParsing(false)
    }
  }

  const round = Math.max(1, Math.trunc(Number(typedRound)) || nextRound)
  const title = mode === 'schedule' ? t('recruit.dialog.interviewSchedule', { n: round }) : t(mode === 'edit' ? 'recruit.dialog.interviewEdit' : 'recruit.dialog.interviewResult')
  // the server moves the candidate only when the result changes, so a recorded pass has no next step to choose
  const advance = values.result === '通过' && values.result !== interview?.result

  return (
    <Modal
      open
      title={title}
      width={480}
      onCancel={save.isPending ? undefined : onClose}
      footer={[
        <Button key="cancel" onClick={onClose} disabled={save.isPending}>{t('common.action.cancel')}</Button>,
        <Button key="save" type="primary" onClick={() => form.submit()} disabled={save.isPending}>{t('common.action.save')}</Button>,
      ]}
    >
      <Form form={form} layout="vertical" onFinish={(v) => save.mutate(v)} initialValues={initialValues}>
        {/* the result and the next step are choices, not boxes: the buttons write them into the form */}
        <Form.Item name="result" noStyle><Input type="hidden" /></Form.Item>
        <Form.Item name="advance_to" noStyle><Input type="hidden" /></Form.Item>
        <Form.Item name="meeting_link" noStyle><Input type="hidden" /></Form.Item>
        <Form.Item name="meeting_platform" noStyle><Input type="hidden" /></Form.Item>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 2 }}>
            <Form.Item name="round_number" label={t('recruit.field.round_number')} style={{ width: 120, flexShrink: 0, ...NO_ITEM_MARGIN }}>
              <Input type="number" min={1} onChange={(e) => setTypedRound(e.target.value)} />
            </Form.Item>
            <Text variant="caption" color="text.secondary">{t('recruit.label.roundHint')}</Text>
          </Box>

          <Box sx={{ ...PANEL, display: 'flex', flexDirection: 'column', gap: 1 }}>
            <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
              <Text variant="caption" sx={{ fontWeight: 600, display: 'flex', alignItems: 'center', gap: 0.5 }}>
                <LinkIcon style={{ fontSize: 14 }} aria-hidden /> {t('recruit.label.meetingInvite')}
              </Text>
              <Button
                size="small"
                icon={parsing ? <Spin size="small" aria-hidden /> : <ParseIcon aria-hidden />}
                disabled={parsing}
                onClick={parse}
              >
                {t('recruit.action.parseInvite')}
              </Button>
            </Box>
            <Form.Item name="meeting_text" noStyle>
              <Input.TextArea
                autoSize={{ minRows: 3 }}
                aria-label={t('recruit.label.meetingInvite')}
                placeholder={t('recruit.placeholder.meetingInvite')}
                onChange={(e) => form.setFieldValue('meeting_link', form.getFieldValue('meeting_link') || firstUrl(e.target.value))}
              />
            </Form.Item>
            {/* the line below the box is drawn from the values the form holds, so it keeps up with what is pasted */}
            <Form.Item noStyle shouldUpdate>
              {() => {
                const link = String(form.getFieldValue('meeting_link') ?? '')
                const platform = String(form.getFieldValue('meeting_platform') ?? '')
                if (!link && !platform) return null
                return (
                  <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap', fontSize: 12, lineHeight: 1.4, color: 'text.secondary' }}>
                    {platform && <Text component="b" variant="caption" color="info.main">{platform}</Text>}
                    {link && (isHttpUrl(link)
                      ? <Typography.Link href={link} target="_blank" rel="noopener noreferrer">{link}</Typography.Link>
                      : <span>{link}</span>)}
                    <Button size="small" type="text" onClick={() => form.setFieldsValue({ meeting_link: '', meeting_platform: '' })}>{t('recruit.action.clearLink')}</Button>
                  </Box>
                )
              }}
            </Form.Item>
            {parseHint && <Text variant="caption" color="success.main" role="status">{parseHint}</Text>}
          </Box>

          <Form.Item
            name="appointment_time"
            label={t('recruit.field.appointment_time')}
            style={NO_ITEM_MARGIN}
            rules={[{
              validator: (_, value: string) => (dateTimeInputToIso(value)
                ? Promise.resolve()
                : Promise.reject(new Error(t('recruit.message.appointmentRequired')))),
            }]}
          >
            <Input type="datetime-local" />
          </Form.Item>

          <Form.Item
            name="interviewer_name"
            label={t('recruit.field.interviewer_name')}
            style={NO_ITEM_MARGIN}
            rules={[{ required: true, message: t('recruit.message.interviewerRequired') }]}
            normalize={(label: string) => nameOfLabel(label)}
            getValueProps={(name: string) => ({ value: labelOfName(name) })}
          >
            <AutoComplete
              options={interviewerOptions.map((e) => ({ value: employeeLabel(e) }))}
              filterOption={(input, option) => String(option?.value ?? '').toLowerCase().includes(input.toLowerCase())}
              placeholder={t('recruit.placeholder.interviewerName')}
            />
          </Form.Item>

          {mode !== 'result' ? (
            <Box sx={{ ...PANEL, borderStyle: 'dashed' }}>
              <Text variant="caption" sx={{ fontWeight: 600, display: 'flex', alignItems: 'center', gap: 0.5 }}>
                <ClockIcon style={{ fontSize: 14 }} aria-hidden /> {t('recruit.label.scheduleMode')}
              </Text>
              <Text variant="caption" color="text.secondary" component="div" sx={{ mt: 0.5 }}>{t('recruit.label.scheduleModeHint')}</Text>
            </Box>
          ) : (
            <>
              <Box>
                <Text variant="body2" sx={{ mb: 1, display: 'block' }}>{t('recruit.field.result')}</Text>
                <Box role="group" aria-label={t('recruit.field.result')} sx={CHOICES}>
                  {RECORD_RESULTS.map((r) => (
                    <Button
                      key={r}
                      size="small"
                      aria-pressed={values.result === r}
                      type={values.result === r ? 'primary' : 'default'}
                      danger={values.result === r && RESULT_COLORS[r] === 'error'}
                      style={{ flex: 1 }}
                      onClick={() => form.setFieldsValue({ result: r })}
                    >
                      {resultLabel(t, r)}
                    </Button>
                  ))}
                </Box>
                {values.result === '待定' && <Text variant="caption" color="warning.main" component="div" sx={{ mt: 1 }}>{t('recruit.label.holdHint')}</Text>}
              </Box>

              {advance && (
                <Box>
                  <Text variant="body2" sx={{ mb: 1, display: 'block' }}>{t('recruit.field.advance_to')}</Text>
                  <Box role="group" aria-label={t('recruit.field.advance_to')} sx={CHOICES}>
                    {ADVANCE_OPTIONS.map((a) => (
                      <Button
                        key={a}
                        aria-pressed={values.advance_to === a}
                        type={values.advance_to === a ? 'primary' : 'default'}
                        style={{ flex: 1, height: 'auto', padding: '6px 12px', justifyContent: 'flex-start' }}
                        onClick={() => form.setFieldsValue({ advance_to: values.advance_to === a ? '' : a })}
                      >
                        <span style={{ display: 'flex', flexDirection: 'column', alignItems: 'flex-start', textAlign: 'left' }}>
                          <b>{t(`recruit.label.${ADVANCE_KEYS[a]}`)}</b>
                          <Text variant="caption" sx={{ opacity: 0.7 }}>{t(`recruit.label.${ADVANCE_KEYS[a]}Hint`)}</Text>
                        </span>
                      </Button>
                    ))}
                  </Box>
                  <Text variant="caption" color="text.secondary" component="div" sx={{ mt: 0.5 }}>{t('recruit.label.advanceHint')}</Text>
                </Box>
              )}

              {values.result === '爽约' && <Text variant="caption" color="warning.main" component="div">{t('recruit.label.noShowHint')}</Text>}

              <Form.Item
                name="technical_feedback"
                label={t('recruit.label.feedbackField')}
                extra={t('recruit.label.stabilityElsewhere')}
                style={NO_ITEM_MARGIN}
              >
                <Input.TextArea
                  autoSize={{ minRows: 5 }}
                  placeholder={t(values.result === '爽约' ? 'recruit.placeholder.noShowNote' : 'recruit.placeholder.technicalFeedback')}
                />
              </Form.Item>
            </>
          )}
        </Box>
      </Form>
    </Modal>
  )
}
