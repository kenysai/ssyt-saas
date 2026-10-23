import { useEffect, useState } from 'react'
import { Alert, Box, Typography } from '@mui/material'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, useToast } from '@/components'
import type { CandidateDetail } from '../api'
import { examApi, type ExamView, type GenerateExamRequest, type ReviewExamRequest } from '../examApi'
import { interviewQuestionIndex, readGrade } from '../examUtils'
import { useIntakeStream } from '../useIntakeStream'
import { errorMessage, hasErrorCode, isBrokenResponse, listOf } from '../utils'
import { copyText } from '../offerUtils'
import { ExamCard } from './ExamCard'
import { ExamGenerateForm } from './ExamGenerateForm'
import { ExamQuestionList } from './ExamQuestionList'
import { ExamResultPanel } from './ExamResultPanel'
import { ExamReviewDialog } from './ExamReviewDialog'
import { ExamStreamProgress } from './ExamStreamProgress'
import { LoadErrorAlert } from './LoadErrorAlert'

// A sent or answering exam is read again this often, so that a submission shows up without the page being reloaded.
export const EXAM_POLL_MS = 15_000
// What the questions that come from an exam are marked as in the candidate's interview list (stored words are Chinese).
export const EXAM_QUESTION_SOURCE = '笔试'
// The shortest resume text a paper can be made from (the server's own rule: spaces do not count).
const MIN_RESUME_CHARS = 40

type CandidateWithQuestions = CandidateDetail & { interview_question_bank?: unknown }

// What a response that is not a success means: thrown, so that the caller treats it like any failed call.
function data<T>(res: { success?: boolean; data?: T } | undefined): T {
  if (res?.success === true && res.data !== undefined) return res.data
  throw Object.assign(new Error('unexpected response'), { response: { data: res } })
}

// The written-exam tab of a candidate: the form that has a paper made (the AI writes it from the resume and the vacancy),
// and the candidate's exams with what can be done to each - make the link the candidate answers by, grade, review by hand,
// look at the result, withdraw. Nothing here changes the candidate's stage: an exam is a document, the decision is HR's.
export function ExamTab({ candidate, canEdit }: { candidate: CandidateWithQuestions; canEdit: boolean }) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const cid = candidate.id

  const { state: genState, run: runGenerate, reset: resetGenerate } = useIntakeStream()
  const { state: gradeState, run: runGrade, reset: resetGrade } = useIntakeStream()
  const [gradingId, setGradingId] = useState<number | null>(null)
  const [expanded, setExpanded] = useState<Set<number>>(new Set())
  const [link, setLink] = useState<{ examId: number; url: string; copied: boolean } | null>(null)
  const [busy, setBusy] = useState(false)
  const [voiding, setVoiding] = useState<ExamView | null>(null)
  const [forcing, setForcing] = useState<ExamView | null>(null)
  const [reviewing, setReviewing] = useState<ExamView | null>(null)
  const [busyQuestion, setBusyQuestion] = useState<string | null>(null)
  // the interview list as the server last gave it: it moves on when a question is added here, before the record is read again
  const [list, setList] = useState<unknown>(candidate.interview_question_bank)
  useEffect(() => setList(candidate.interview_question_bank), [candidate.interview_question_bank])

  const { data: res, isError, isLoading } = useQuery({
    queryKey: ['exams', cid],
    queryFn: () => examApi.list(cid),
    refetchInterval: (q) => (listOf<ExamView>(q.state.data).some((e) => e.display_state === 'sent' || e.display_state === 'in_progress') ? EXAM_POLL_MS : false),
  })
  const exams = listOf<ExamView>(res)
  const loadFailed = isError || isBrokenResponse(res, 'list')

  const refresh = () => {
    for (const key of ['exams', 'candidates', 'candidate-timeline']) queryClient.invalidateQueries({ queryKey: [key] })
  }
  const streaming = genState.busy || gradeState.busy

  const generate = async (req: GenerateExamRequest) => {
    resetGrade()
    const end = await runGenerate((onEvent, signal) => examApi.generateStream(cid, req, onEvent, signal))
    refresh()
    if (!end.failed) {
      resetGenerate()
      toast.success(t('recruit.exam.toast.generated'))
    }
  }

  const grade = async (exam: ExamView) => {
    resetGenerate()
    setGradingId(exam.id)
    const end = await runGrade((onEvent, signal) => examApi.gradeStream(cid, exam.id, onEvent, signal))
    setGradingId(null)
    refresh()
    if (!end.failed) {
      resetGrade()
      toast.success(t('recruit.exam.toast.graded'))
    }
  }

  // Makes a new link (the one before stops working), puts it on the clipboard and shows it: the server keeps only a hash.
  const send = async (exam: ExamView, force = false) => {
    setBusy(true)
    try {
      const made = data(await examApi.send(cid, exam.id, force))
      const url = window.location.origin + made.link
      setLink({ examId: exam.id, url, copied: await copyText(url) })
      refresh()
    } catch (err) {
      if (!force && hasErrorCode(err, 'RECRUIT_EXAM_IN_PROGRESS')) setForcing(exam)
      else toast.error(errorMessage(t, err, t('recruit.exam.toast.sendFailed')))
    } finally {
      setBusy(false)
    }
  }

  const remove = async (exam: ExamView) => {
    setBusy(true)
    try {
      const res = await examApi.remove(cid, exam.id)
      if (res?.success !== true) throw Object.assign(new Error('unexpected response'), { response: { data: res } })
      if (link?.examId === exam.id) setLink(null)
      toast.success(t('recruit.exam.toast.voided'))
    } catch (err) {
      toast.error(errorMessage(t, err, t('recruit.exam.toast.voidFailed')))
    } finally {
      setBusy(false)
      setVoiding(null)
      refresh()
    }
  }

  const review = async (exam: ExamView, req: ReviewExamRequest): Promise<ExamView> => {
    const view = data(await examApi.review(cid, exam.id, req))
    refresh()
    return view
  }

  const addQuestion = async (question: string) => {
    setBusyQuestion(question)
    try {
      setList(data(await examApi.addInterviewQuestion(cid, question, EXAM_QUESTION_SOURCE)).interview_question_bank)
      queryClient.invalidateQueries({ queryKey: ['candidates'] })
      toast.success(t('recruit.exam.toast.questionAdded'))
    } catch (err) {
      toast.error(errorMessage(t, err, t('recruit.exam.toast.questionFailed')))
    } finally {
      setBusyQuestion(null)
    }
  }

  const removeQuestion = async (question: string) => {
    const index = interviewQuestionIndex(list, question)
    if (index < 0) {
      queryClient.invalidateQueries({ queryKey: ['candidates'] })
      return
    }
    setBusyQuestion(question)
    try {
      setList(data(await examApi.removeInterviewQuestion(cid, index, question)).interview_question_bank)
      queryClient.invalidateQueries({ queryKey: ['candidates'] })
    } catch (err) {
      toast.error(errorMessage(t, err, t('recruit.exam.toast.questionFailed')))
      if (hasErrorCode(err, 'RECRUIT_INTERVIEW_QUESTION_CHANGED')) queryClient.invalidateQueries({ queryKey: ['candidates'] })
    } finally {
      setBusyQuestion(null)
    }
  }

  const toggle = (id: number) => setExpanded((s) => {
    const next = new Set(s)
    if (!next.delete(id)) next.add(id)
    return next
  })

  const shortResume = (candidate.resume_text ?? '').replace(/\s/g, '').length < MIN_RESUME_CHARS

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
      {canEdit && <ExamGenerateForm busy={genState.busy} disabled={gradeState.busy} onGenerate={(req) => void generate(req)} />}
      {canEdit && shortResume && candidate.resume_text !== undefined && <Alert severity="warning">{t('recruit.exam.tab.shortResume')}</Alert>}
      <ExamStreamProgress kind="generate" state={genState} />
      <ExamStreamProgress kind="grade" state={gradeState} />

      <Typography variant="subtitle2" sx={{ mt: 0.5 }}>{t('recruit.exam.tab.title', { count: exams.length })}</Typography>
      {loadFailed && <LoadErrorAlert onRetry={() => queryClient.invalidateQueries({ queryKey: ['exams', cid] })} />}
      {isLoading && <Typography color="text.secondary">{t('common.message.loading')}</Typography>}
      {!isLoading && !loadFailed && exams.length === 0 && <Typography variant="body2" color="text.secondary">{t('recruit.exam.tab.empty')}</Typography>}
      {exams.map((exam) => {
        const submitted = exam.display_state === 'submitted' || exam.display_state === 'graded'
        return (
          <ExamCard
            key={exam.id}
            exam={exam}
            canEdit={canEdit}
            busy={busy || streaming}
            grading={gradingId === exam.id}
            expanded={expanded.has(exam.id)}
            link={link?.examId === exam.id ? link : null}
            onSend={() => void send(exam)}
            onGrade={() => void grade(exam)}
            onReview={() => setReviewing(exam)}
            onToggle={() => toggle(exam.id)}
            onDelete={() => setVoiding(exam)}
          >
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
              {submitted && (
                <ExamResultPanel exam={exam} interviewList={list} canEdit={canEdit} busyQuestion={busyQuestion} onAdd={(q) => void addQuestion(q)} onRemove={(q) => void removeQuestion(q)} />
              )}
              <ExamQuestionList paper={exam.questions} answers={exam.answers ?? {}} grade={readGrade(exam)} showAnswers={submitted} />
            </Box>
          </ExamCard>
        )
      })}

      {reviewing && <ExamReviewDialog exam={reviewing} onClose={() => setReviewing(null)} onSave={(req) => review(reviewing, req)} />}
      <ConfirmDialog
        open={!!voiding}
        title={t('recruit.exam.dialog.voidTitle')}
        message={t('recruit.exam.dialog.voidMessage')}
        confirmText={t('recruit.exam.action.void')}
        confirmColor="error"
        loading={busy}
        onConfirm={() => voiding && void remove(voiding)}
        onCancel={() => setVoiding(null)}
      />
      <ConfirmDialog
        open={!!forcing}
        title={t('recruit.exam.dialog.forceTitle')}
        message={t('recruit.exam.dialog.forceMessage')}
        confirmText={t('recruit.exam.dialog.forceConfirm')}
        confirmColor="error"
        onConfirm={() => { const e = forcing; setForcing(null); if (e) void send(e, true) }}
        onCancel={() => setForcing(null)}
      />
    </Box>
  )
}
