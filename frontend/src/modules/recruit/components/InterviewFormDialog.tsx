import { useState } from 'react'
import { AutoComplete, Button, Input, Modal, Spin, Typography } from 'antd'
import { ClockCircleOutlined as ClockIcon, LinkOutlined as LinkIcon, ThunderboltOutlined as ParseIcon } from '@ant-design/icons'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useToast } from '@/components'
import { employeeApi, type EmployeeOption } from '@/modules/employee/api'
import { Box, Field, Text } from '@/ui'
import { ADVANCE_OPTIONS, interviewApi, type AdvanceTo, type Interview, type InterviewResult } from '../api'
import {
  applyParsedInvitation, buildInterviewRequest, firstUrl, interviewToValues, isHttpUrl, newInterviewValues, resultLabel, validateInterviewValues,
  type InterviewFormMode, type InterviewFormValues,
} from '../interviewUtils'
import { errorMessage, listOf } from '../utils'

const RECORD_RESULTS: InterviewResult[] = ['通过', '未通过', '爽约', '待定']
const RESULT_COLORS: Record<string, 'success' | 'error' | 'warning' | 'primary'> = { 通过: 'success', 未通过: 'error', 爽约: 'warning', 待定: 'warning' }
const PARSED_KEYS = { link: 'parsedLink', platform: 'parsedPlatform', time: 'parsedTime' } as const
const ADVANCE_KEYS: Record<AdvanceTo, string> = { next_round: 'advanceNextRound', pending_offer: 'advancePendingOffer', keep: 'advanceKeep' }

// The pale block a part of the form sits in — the meeting invitation and the mode note.
const PANEL = { p: 1.5, border: '1px solid', borderColor: 'divider', borderRadius: 1, bgcolor: 'action.hover' }
// The mutually exclusive choices are a row of buttons, the chosen one marked by `aria-pressed`.
const CHOICES = { display: 'flex', gap: 1 }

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
  const [values, setValues] = useState<InterviewFormValues>(() => (interview ? interviewToValues(interview, mode) : newInterviewValues(nextRound)))
  const [parsing, setParsing] = useState(false)
  const [parseHint, setParseHint] = useState('')
  const set = (patch: Partial<InterviewFormValues>) => setValues((v) => ({ ...v, ...patch }))

  // Active employees to pick the interviewer from; an existing interviewer who has left or was entered before stays selectable.
  const { data: employeesRes } = useQuery({ queryKey: ['employees', 'options', 'interviewer'], queryFn: () => employeeApi.options({ status: 'active', limit: 5000 }) })
  const employees = listOf<EmployeeOption>(employeesRes)
  const interviewerName = values.interviewer_name.trim()
  const interviewerOptions: EmployeeOption[] =
    interviewerName && !employees.some((e) => e.name === interviewerName)
      ? [...employees, { id: -1, name: interviewerName, employee_no: '', position: '', status: '', department_ids: [], department_name: '' }]
      : employees
  const selectedInterviewer = interviewerOptions.find((e) => e.name === interviewerName) ?? null

  const save = useMutation({
    mutationFn: () => {
      const body = buildInterviewRequest(mode, values)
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

  const submit = () => {
    const problem = validateInterviewValues(values)
    if (problem) return toast.error(t(`recruit.message.${problem}`))
    save.mutate()
  }

  const parse = async () => {
    const text = (values.meeting_text || values.meeting_link).trim()
    if (!text) return toast.error(t('recruit.message.meetingTextRequired'))
    setParsing(true)
    setParseHint('')
    try {
      const res = await interviewApi.parseLink(text)
      if (!res.success || !res.data) throw new Error('not a result')
      const { values: next, filled } = applyParsedInvitation(values, res.data)
      setValues(next)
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

  const round = Math.max(1, Math.trunc(Number(values.round_number)) || nextRound)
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
        <Button key="save" type="primary" onClick={submit} disabled={save.isPending}>{t('common.action.save')}</Button>,
      ]}
    >
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 2 }}>
          <Field label={t('recruit.field.round_number')} sx={{ width: 120, flexShrink: 0 }}>
            <Input type="number" min={1} value={values.round_number} onChange={(e) => set({ round_number: e.target.value })} />
          </Field>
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
          <Input.TextArea
            autoSize={{ minRows: 3 }}
            aria-label={t('recruit.label.meetingInvite')}
            value={values.meeting_text}
            placeholder={t('recruit.placeholder.meetingInvite')}
            onChange={(e) => set({ meeting_text: e.target.value, meeting_link: values.meeting_link || firstUrl(e.target.value) })}
          />
          {(values.meeting_link || values.meeting_platform) && (
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap', fontSize: 12, lineHeight: 1.4, color: 'text.secondary' }}>
              {values.meeting_platform && <Text component="b" variant="caption" color="info.main">{values.meeting_platform}</Text>}
              {values.meeting_link && (isHttpUrl(values.meeting_link)
                ? <Typography.Link href={values.meeting_link} target="_blank" rel="noopener noreferrer">{values.meeting_link}</Typography.Link>
                : <span>{values.meeting_link}</span>)}
              <Button size="small" type="text" onClick={() => set({ meeting_link: '', meeting_platform: '' })}>{t('recruit.action.clearLink')}</Button>
            </Box>
          )}
          {parseHint && <Text variant="caption" color="success.main" role="status">{parseHint}</Text>}
        </Box>

        <Field label={t('recruit.field.appointment_time')}>
          <Input
            type="datetime-local"
            value={values.appointment_time}
            onChange={(e) => set({ appointment_time: e.target.value })}
          />
        </Field>

        <Field label={t('recruit.field.interviewer_name')} required>
          <AutoComplete
            value={selectedInterviewer ? employeeLabel(selectedInterviewer) : values.interviewer_name}
            options={interviewerOptions.map((e) => ({ value: employeeLabel(e) }))}
            filterOption={(input, option) => String(option?.value ?? '').toLowerCase().includes(input.toLowerCase())}
            onChange={(text: string) => set({ interviewer_name: interviewerOptions.find((e) => employeeLabel(e) === text)?.name ?? text })}
            placeholder={t('recruit.placeholder.interviewerName')}
          />
        </Field>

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
                    onClick={() => set({ result: r })}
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
                      onClick={() => set({ advance_to: values.advance_to === a ? '' : a })}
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

            <Field label={t('recruit.label.feedbackField')} helperText={t('recruit.label.stabilityElsewhere')}>
              <Input.TextArea
                autoSize={{ minRows: 5 }}
                value={values.technical_feedback}
                placeholder={t(values.result === '爽约' ? 'recruit.placeholder.noShowNote' : 'recruit.placeholder.technicalFeedback')}
                onChange={(e) => set({ technical_feedback: e.target.value })}
              />
            </Field>
          </>
        )}
      </Box>
    </Modal>
  )
}
