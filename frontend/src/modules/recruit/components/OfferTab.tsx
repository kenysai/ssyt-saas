import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Alert, Button, Checkbox, Form, Input, Modal, Select, Tag } from 'antd'
import {
  CheckOutlined as AcceptIcon, CloseOutlined as RejectIcon, CopyOutlined as CopyIcon, DeleteOutlined as DeleteIcon,
  EditOutlined as EditIcon, FilePdfOutlined as PdfIcon, FileTextOutlined as OfferIcon, HourglassOutlined as PendingIcon,
  LinkOutlined as LinkIcon, MailOutlined as EmailIcon, PlusOutlined as AddIcon, StopOutlined as WithdrawIcon,
} from '@ant-design/icons'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, InfoHint, useToast } from '@/components'
import { Box, Text, type Sx } from '@/ui'
import palette from '@/theme/palette'
import { companyApi, type Company } from '@/modules/company/api'
import { workplaceApi, type Workplace } from '@/modules/workplace/api'
import {
  OFFER_REJECT_REASONS, offerApi, type CandidateDetail, type Offer, type OfferLetterData, type OfferStatus,
} from '../api'
import {
  buildOfferEmailTemplate, buildOfferLinkText, buildOfferText, copyText, emptyOfferForm, fixedZh, formToInput, formToPreviewOffer, offerLetterData, offerReasonLabel,
  offerStatusLabel, offerToForm, type OfferFormState,
} from '../offerUtils'
import { errorMessage, formatDate, formatDateTime, isBrokenResponse, listOf } from '../utils'
import { LoadErrorAlert } from './LoadErrorAlert'
import { OfferForm } from './OfferForm'
import { OfferLetter } from './OfferLetter'
import { OfferPrintDialog } from './OfferPrintDialog'

const STATUS_COLORS: Record<OfferStatus, string | undefined> = {
  草稿: undefined,
  已发出: 'processing',
  已接受: 'success',
  已拒绝: 'error',
  已过期: 'warning',
  已撤回: undefined,
}

const FEEDBACK_MS = 3000

// A panel of the tab: what MUI's outlined `Paper` was, drawn from the panel tokens.
const PANEL_SX: Sx = { p: 2, border: '1px solid', borderColor: 'divider', borderRadius: 1, bgcolor: 'background.paper' }
// The green a copied button turns for a moment, as MUI's `color="success"` button did.
const COPIED = { color: palette.success.main, borderColor: palette.success.main }

type Panel =
  | { mode: 'info' }
  | { mode: 'form'; offerId: number | null } // null: a new offer
  | { mode: 'formPreview' }
  | { mode: 'preview'; offerId: number }

type Confirm = { kind: 'send' | 'accept' | 'withdraw' | 'delete'; offer: Offer }

// The letter on screen: a page-wide column of its own, scrolled when it is longer than the screen.
function LetterBox({ children }: { children: ReactNode }) {
  return (
    <Box sx={{ maxHeight: 560, overflow: 'auto', border: 1, borderColor: 'divider', borderRadius: 2, p: { xs: 2, sm: 4 } }}>
      <Box sx={{ maxWidth: 720, mx: 'auto' }}>{children}</Box>
    </Box>
  )
}

const EMPTY_REJECT = { reason: '', note: '', move: false }

// A column of fields spaces its rows with its own gap, so a form item in one adds no margin of its own.
const NO_ITEM_MARGIN = { marginBottom: 0 }

interface RejectValues {
  reason: string
  note: string
  move: boolean
}

interface OfferEmailValues {
  to: string
  subject: string
  body: string
}

// What a response that is not a success means: the server's own refusal, thrown so the caller treats it like any
// failed call.
function data<T>(res: { success?: boolean; data?: T } | undefined): T {
  if (res?.success === true && res.data !== undefined) return res.data
  throw Object.assign(new Error('unexpected response'), { response: { data: res } })
}

// The Offer tab of a candidate: the candidate's offers with what can be done to each, the form to write one, the
// preview of the letter, and the link the candidate confirms it through.
export function OfferTab({ candidate, canOffer }: { candidate: CandidateDetail; canOffer: boolean }) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const cid = candidate.id

  const [panel, setPanel] = useState<Panel>({ mode: 'info' })
  const [form, setForm] = useState<OfferFormState>(() => emptyOfferForm(candidate.job_title ?? ''))
  const [confirm, setConfirm] = useState<Confirm | null>(null)
  const [rejecting, setRejecting] = useState<number | null>(null)
  // What a refusal is recorded with lives in the form of the panel: its reason, its note and whether the candidate is
  // moved along with it.
  const [rejectForm] = Form.useForm<RejectValues>()
  const rejectMove = Form.useWatch('move', rejectForm) ?? false
  const rejectReason = Form.useWatch('reason', rejectForm) ?? ''
  // The draft of the offer email lives in the form of its dialog; the buttons around it (the two copies, and the mail
  // client) read it while it is typed in.
  const [emailForm] = Form.useForm<OfferEmailValues>()
  const emailTo = Form.useWatch('to', emailForm)
  const emailSubject = Form.useWatch('subject', emailForm)
  const emailBody = Form.useWatch('body', emailForm)
  const [print, setPrint] = useState<OfferLetterData | null>(null)
  const [busy, setBusy] = useState(false)
  const [linkCopied, setLinkCopied] = useState<number | null>(null)
  const [textCopied, setTextCopied] = useState<number | null>(null)
  const [emailDialog, setEmailDialog] = useState<{ to: string; subject: string; body: string } | null>(null)
  const timers = useRef<number[]>([])
  useEffect(() => () => timers.current.forEach(window.clearTimeout), [])
  // The refusal panel is opened for one offer at a time and its form outlives it, so what was left in it is put back
  // to the empty refusal when it opens for one.
  useEffect(() => {
    if (rejecting !== null) rejectForm.resetFields()
  }, [rejecting, rejectForm])
  // The same for the offer email: its form outlives the dialog, and is filled from the offer each time it opens.
  useEffect(() => {
    if (emailDialog === null) return
    emailForm.resetFields()
    emailForm.setFieldsValue(emailDialog)
  }, [emailDialog, emailForm])
  // The draft of the email as it stands: what is typed in the form, or what the dialog was opened with before the form
  // has taken it over.
  const email = {
    to: emailTo ?? emailDialog?.to ?? '',
    subject: emailSubject ?? emailDialog?.subject ?? '',
    body: emailBody ?? emailDialog?.body ?? '',
  }
  const flash = (set: (id: number | null) => void, id: number) => {
    set(id)
    timers.current.push(window.setTimeout(() => set(null), FEEDBACK_MS))
  }

  const { data: offersRes, isError, isLoading } = useQuery({ queryKey: ['offers', cid], queryFn: () => offerApi.list(cid) })
  const offers = listOf<Offer>(offersRes)
  const loadFailed = isError || isBrokenResponse(offersRes, 'list')
  const { data: companiesRes } = useQuery({ queryKey: ['companies', 'active'], queryFn: companyApi.listActive, enabled: canOffer })
  const { data: workplacesRes } = useQuery({ queryKey: ['workplaces', 'active'], queryFn: () => workplaceApi.list({ active: true }), enabled: canOffer })
  const companies = listOf<Company>(companiesRes)
  const workplaces = listOf<Workplace>(workplacesRes)

  const hasDraft = offers.some((o) => o.status === '草稿')
  const inPool = candidate.candidate_scope === 'pool'
  const formOpen = panel.mode === 'form' || panel.mode === 'formPreview'

  const refresh = () => {
    for (const key of ['offers', 'candidates', 'jobs', 'project-teams', 'candidate-timeline', 'onboarding-overview']) {
      queryClient.invalidateQueries({ queryKey: [key] })
    }
  }
  const fail = (err: unknown, fallback: string) => toast.error(errorMessage(t, err, fallback, 'offer'))

  // Runs one thing at a time: the buttons are off while it is on its way.
  const run = async (task: () => Promise<void>) => {
    setBusy(true)
    try {
      await task()
    } finally {
      setBusy(false)
    }
  }

  // Makes a new link (the one before stops working) and puts the message with it on the clipboard.
  const copyLink = async (offer: Offer) => {
    let path: string
    try {
      path = data((await offerApi.generateLink(cid, offer.id))).link
    } catch (err) {
      fail(err, t('recruit.toast.offerLinkFailed'))
      return
    }
    const link = window.location.origin + path
    const snap = offer.company_snapshot
    const text = buildOfferLinkText(fixedZh(), candidate.name, snap?.display_name || offer.company_name, link, snap?.valid_days ?? null)
    if (await copyText(text)) {
      flash(setLinkCopied, offer.id)
      refresh()
    } else {
      toast.error(t('recruit.toast.offerCopyFailedLink', { link }))
    }
  }

  const startNew = () => {
    setForm(emptyOfferForm(candidate.job_title ?? ''))
    setPanel({ mode: 'form', offerId: null })
  }
  const startEdit = (o: Offer) => {
    setForm(offerToForm(o))
    setPanel({ mode: 'form', offerId: o.id })
  }
  const closeForm = () => setPanel({ mode: 'info' })

  // A new offer is made, sent and linked in one go; when a step fails what was done stays (a draft that can be sent
  // from the list) and the failure is told.
  const create = () => run(async () => {
    let offer: Offer
    try {
      offer = data(await offerApi.create(cid, formToInput(form)))
    } catch (err) {
      fail(err, t('recruit.toast.offerSaveFailed'))
      return
    }
    closeForm()
    refresh()
    await send(offer)
  })

  const send = async (offer: Offer) => {
    let sent: Offer
    try {
      sent = data(await offerApi.send(cid, offer.id))
    } catch (err) {
      refresh()
      const why = errorMessage(t, err, '', 'offer')
      toast.error(why ? t('recruit.toast.offerSendFailedWhy', { why }) : t('recruit.toast.offerSendFailed'))
      return
    }
    refresh()
    await copyLink(sent)
  }

  const save = () => run(async () => {
    if (panel.mode !== 'form' || panel.offerId == null) return
    try {
      data(await offerApi.update(cid, panel.offerId, formToInput(form)))
    } catch (err) {
      fail(err, t('recruit.toast.offerSaveFailed'))
      return
    }
    closeForm()
    refresh()
    toast.success(t('recruit.toast.offerSaved'))
  })

  const confirmed = (c: Confirm) => run(async () => {
    try {
      if (c.kind === 'send') {
        setConfirm(null)
        await send(c.offer)
        return
      }
      if (c.kind === 'accept') data(await offerApi.accept(cid, c.offer.id))
      else if (c.kind === 'withdraw') data(await offerApi.withdraw(cid, c.offer.id))
      else await offerApi.remove(cid, c.offer.id)
      refresh()
      toast.success(t(`recruit.toast.offer_${c.kind}`))
    } catch (err) {
      fail(err, t('recruit.toast.offerActionFailed'))
    } finally {
      setConfirm(null)
    }
  })

  const submitReject = (offerId: number, values: RejectValues) => run(async () => {
    try {
      data(await offerApi.reject(cid, offerId, { reason: values.reason, note: values.note.trim(), move_to_rejected: values.move }))
    } catch (err) {
      fail(err, t('recruit.toast.offerActionFailed'))
      return
    }
    setRejecting(null)
    refresh()
    toast.success(t('recruit.toast.offer_reject'))
  })

  const copyOffer = async (o: Offer) => {
    if (await copyText(buildOfferText(fixedZh(), o, candidate.name))) flash(setTextCopied, o.id)
    else toast.error(t('recruit.toast.offerCopyFailedText'))
  }

  const companyOf = (o: Offer) => companies.find((c) => c.id === o.company_id) ?? null
  const letterOf = (o: Offer) => offerLetterData(o, candidate.name, companyOf(o))

  const openOfferEmail = (offer: Offer) => run(async () => {
    let path: string
    try {
      path = data(await offerApi.generateLink(cid, offer.id)).link
    } catch (err) {
      fail(err, t('recruit.toast.offerLinkFailed'))
      return
    }
    refresh()
    const link = window.location.origin + path
    const tpl = buildOfferEmailTemplate(offer, candidate.name, link, companyOf(offer))
    setEmailDialog({
      to: (candidate.email ?? '').trim(),
      subject: tpl.subject,
      body: tpl.body,
    })
  })

  // The companies the form offers: the active ones, and the one a draft already has even when it was switched off
  // since (the server then says why it cannot be saved as it is).
  const formCompanies = (() => {
    if (panel.mode !== 'form' || panel.offerId == null) return companies
    const o = offers.find((x) => x.id === panel.offerId)
    if (!o || companies.some((c) => c.id === o.company_id)) return companies
    return [...companies, { id: o.company_id, name: o.company_name, display_name: o.company_name, is_default: false } as Company]
  })()

  const previewCompany = companies.find((c) => String(c.id) === form.companyId) ?? null
  const previewing = panel.mode === 'preview' ? offers.find((o) => o.id === panel.offerId) : undefined

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5, minWidth: 0 }}>
      {/* the offers */}
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5, minWidth: 0 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, flexWrap: 'wrap' }}>
          <Text variant="subtitle1" sx={{ display: 'flex', alignItems: 'center', gap: 1, fontWeight: 600 }}>
            <OfferIcon aria-hidden style={{ fontSize: 20, color: palette.primary.main }} />
            {t('recruit.label.offer.title', { total: offers.length })}
          </Text>
          {canOffer && !hasDraft && !formOpen && !inPool && !loadFailed && (
            <Button type="primary" size="small" icon={<AddIcon aria-hidden />} onClick={startNew}>{t('recruit.action.offerCreate')}</Button>
          )}
        </Box>

        {panel.mode === 'formPreview' && (
          <Box sx={{ ...PANEL_SX, display: 'flex', flexDirection: 'column', gap: 1.5, minWidth: 0 }}>
            <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
              <Text variant="subtitle1" sx={{ fontWeight: 600 }}>{t('recruit.label.offer.previewTitle')}</Text>
              <Button size="small" onClick={() => setPanel({ mode: 'form', offerId: null })}>{t('recruit.action.offerBackToEdit')}</Button>
            </Box>
            <LetterBox><OfferLetter data={offerLetterData(formToPreviewOffer(form, previewCompany), candidate.name, previewCompany)} /></LetterBox>
            <Button type="primary" icon={<LinkIcon aria-hidden />} disabled={busy} onClick={create} style={{ alignSelf: 'center' }}>{t('recruit.action.offerConfirmCreate')}</Button>
          </Box>
        )}
        {panel.mode === 'form' && (
          <Box sx={{ ...PANEL_SX, minWidth: 0 }}>
            <Text variant="subtitle1" sx={{ fontWeight: 600, mb: 1.5 }}>
              {panel.offerId == null ? t('recruit.label.offer.formTitleNew') : t('recruit.label.offer.formTitleEdit')}
            </Text>
            <OfferForm
              form={form}
              onChange={setForm}
              companies={formCompanies}
              workplaces={workplaces}
              isNew={panel.offerId == null}
              busy={busy}
              onSubmit={panel.offerId == null ? () => setPanel({ mode: 'formPreview' }) : save}
              onCancel={closeForm}
            />
          </Box>
        )}
        {panel.mode === 'preview' && previewing && (
          <Box sx={{ ...PANEL_SX, display: 'flex', flexDirection: 'column', gap: 1.5, minWidth: 0 }}>
            <Text variant="subtitle1" sx={{ fontWeight: 600 }}>{t('recruit.label.offer.previewTitle')}</Text>
            <LetterBox><OfferLetter data={letterOf(previewing)} /></LetterBox>
          </Box>
        )}
        {inPool && <Alert type="info" title={t('recruit.message.offerPool')} />}
        {loadFailed && <LoadErrorAlert onRetry={() => queryClient.invalidateQueries({ queryKey: ['offers'] })} />}
        {!isLoading && !loadFailed && offers.length === 0 && !formOpen && (
          <Box sx={{ ...PANEL_SX, p: 3, textAlign: 'center' }}>
            <Text variant="body2" color="text.secondary">{t('recruit.label.offer.empty')}</Text>
          </Box>
        )}

        {offers.map((o) => {
          const previewOpen = previewing?.id === o.id
          return (
            <Box key={o.id} data-testid="offer-card" sx={{ ...PANEL_SX, display: 'flex', flexDirection: 'column', gap: 1 }}>
              <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, flexWrap: 'wrap' }}>
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
                  <Tag color={STATUS_COLORS[o.status]} variant={o.status === '已撤回' ? 'outlined' : 'filled'}>{offerStatusLabel(t, o.status)}</Tag>
                  <Text variant="caption" color="text.secondary">
                    {[t('recruit.label.offer.created', { date: formatDate(o.created_at) }), o.created_by_name].filter(Boolean).join(' · ')}
                  </Text>
                  {o.link_locked && o.status === '已发出' && <Tag color="warning" variant="outlined">{t('recruit.label.offer.linkLocked')}</Tag>}
                </Box>
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, flexWrap: 'wrap' }}>
                  {canOffer && o.status === '草稿' && (
                    <>
                      <Button size="small" icon={<EditIcon aria-hidden />} onClick={() => startEdit(o)} disabled={busy}>{t('recruit.action.offerEdit')}</Button>
                      <Button size="small" type="primary" icon={<LinkIcon aria-hidden />} disabled={busy || inPool} onClick={() => setConfirm({ kind: 'send', offer: o })}>
                        {t('recruit.action.offerSendCopy')}
                      </Button>
                      <Button size="small" danger icon={<DeleteIcon aria-hidden />} disabled={busy} onClick={() => setConfirm({ kind: 'delete', offer: o })}>
                        {t('recruit.action.offerDelete')}
                      </Button>
                    </>
                  )}
                  {canOffer && o.status === '已发出' && (
                    <>
                      <Button
                        size="small"
                        icon={linkCopied === o.id ? <AcceptIcon aria-hidden /> : <LinkIcon aria-hidden />}
                        disabled={busy || inPool}
                        onClick={() => run(() => copyLink(o))}
                        style={linkCopied === o.id ? COPIED : undefined}
                      >
                        {linkCopied === o.id ? t('recruit.action.offerLinkCopied') : t('recruit.action.offerCopyLink')}
                      </Button>
                      <Button
                        size="small"
                        color="purple"
                        variant="outlined"
                        icon={<EmailIcon aria-hidden />}
                        disabled={busy || inPool}
                        onClick={() => openOfferEmail(o)}
                      >
                        {t('projectLink.offerEmailBtn')}
                      </Button>
                      <Button size="small" type="primary" icon={<AcceptIcon aria-hidden />} disabled={busy || inPool} onClick={() => setConfirm({ kind: 'accept', offer: o })}>
                        {t('recruit.action.offerMarkAccepted')}
                      </Button>
                      <Button size="small" danger icon={<RejectIcon aria-hidden />} disabled={busy || inPool} onClick={() => setRejecting(o.id)}>
                        {t('recruit.action.offerMarkRejected')}
                      </Button>
                      <Button size="small" icon={<WithdrawIcon aria-hidden />} disabled={busy} onClick={() => setConfirm({ kind: 'withdraw', offer: o })}>
                        {t('recruit.action.offerWithdraw')}
                      </Button>
                    </>
                  )}
                  <Button size="small" onClick={() => setPanel(previewOpen ? { mode: 'info' } : { mode: 'preview', offerId: o.id })}>
                    {previewOpen ? t('recruit.action.offerCollapse') : t('recruit.action.offerPreviewShow')}
                  </Button>
                  {o.status !== '草稿' && (
                    <Button size="small" icon={<PdfIcon aria-hidden />} onClick={() => setPrint(letterOf(o))}>{t('recruit.action.offerDownloadPdf')}</Button>
                  )}
                  <Button
                    size="small"
                    icon={textCopied === o.id ? <AcceptIcon aria-hidden /> : <CopyIcon aria-hidden />}
                    onClick={() => copyOffer(o)}
                    style={textCopied === o.id ? COPIED : undefined}
                  >
                    {textCopied === o.id ? t('recruit.action.offerCopied') : t('recruit.action.offerCopyText')}
                  </Button>
                </Box>
              </Box>

              <Box sx={{ display: 'flex', flexWrap: 'wrap', columnGap: 2, rowGap: 0.5 }}>
                <Text variant="body2"><Text component="span" variant="body2" color="text.secondary">{t('recruit.label.offer.company')}</Text>{o.company_name}</Text>
                {o.position && <Text variant="body2"><Text component="span" variant="body2" color="text.secondary">{t('recruit.label.offer.position')}</Text>{o.position}</Text>}
                {(o.salary_value || o.salary_text) && (
                  <Text variant="body2">
                    <Text component="span" variant="body2" color="text.secondary">{t('recruit.label.offer.salary')}</Text>
                    {o.salary_value ? t('recruit.label.offer.salaryAmount', { amount: o.salary_value.toLocaleString('zh-CN') }) : o.salary_text}
                  </Text>
                )}
                {o.onboard_date && <Text variant="body2"><Text component="span" variant="body2" color="text.secondary">{t('recruit.label.offer.onboard')}</Text>{o.onboard_date}</Text>}
              </Box>

              {o.status === '已发出' && canOffer && (
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
                  <Text variant="caption" color="info.main" sx={{ display: 'flex', alignItems: 'center', gap: 0.5, fontWeight: 500 }}>
                    <PendingIcon aria-hidden style={{ fontSize: 14 }} />
                    {t('projectLink.offerConfirmTrackPending')}
                    {o.link_expires_at ? t('projectLink.offerConfirmTrackExpires', { time: formatDateTime(o.link_expires_at) }) : ''}
                  </Text>
                  <Text variant="caption" color="text.secondary">
                    {t('recruit.label.offer.linkRegenerates')}
                    {o.link_expires_at ? ` ${t('recruit.label.offer.linkExpires', { time: formatDateTime(o.link_expires_at) })}` : ''}
                  </Text>
                </Box>
              )}

              {rejecting === o.id && (
                <Box sx={{ p: 1.5, border: '1px solid', borderColor: 'error.light', borderRadius: 1, bgcolor: 'background.paper', display: 'flex', flexDirection: 'column', gap: 1.5 }} role="group" aria-label={t('recruit.label.offer.rejectTitle')}>
                  <Text variant="subtitle2" color="error.main">{t('recruit.label.offer.rejectTitle')}</Text>
                  <Form form={rejectForm} layout="vertical" initialValues={EMPTY_REJECT} onFinish={(values) => submitReject(o.id, values)}>
                    {/* The tick of the candidate is the reason's rule: a refusal that moves them needs one, told under the
                        reason's own box. */}
                    <Form.Item
                      name="reason"
                      label={t('recruit.label.offer.rejectReason')}
                      dependencies={['move']}
                      rules={[{
                        validator: (_, value: string) =>
                          (rejectForm.getFieldValue('move') && !value ? Promise.reject(new Error(t('recruit.message.offerRejectReasonRequired'))) : Promise.resolve()),
                      }]}
                    >
                      <Select
                        options={[
                          { value: '', label: t('recruit.label.offer.pleaseChoose') },
                          ...OFFER_REJECT_REASONS.map((r) => ({ value: r, label: offerReasonLabel(t, r) })),
                        ]}
                      />
                    </Form.Item>
                    <Form.Item name="note" label={t('recruit.label.offer.rejectNote')}>
                      <Input.TextArea
                        autoSize={{ minRows: 2 }}
                        maxLength={500}
                        placeholder={t('recruit.placeholder.offerRejectNote')}
                      />
                    </Form.Item>
                    <Box>
                      <Form.Item name="move" valuePropName="checked" noStyle>
                        <Checkbox>{t('recruit.label.offer.rejectMove')}</Checkbox>
                      </Form.Item>
                    </Box>
                    <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1 }}>
                      <Button size="small" onClick={() => setRejecting(null)}>{t('common.action.cancel')}</Button>
                      <Button size="small" type="primary" danger disabled={busy || (rejectMove && !rejectReason)} onClick={() => rejectForm.submit()}>
                        {t('recruit.action.offerRejectConfirm')}
                      </Button>
                    </Box>
                  </Form>
                </Box>
              )}

              {o.status === '已接受' && o.candidate_decided_at && (
                <Alert
                  type="success"
                  style={{ paddingTop: 0, paddingBottom: 0 }}
                  title={<Text variant="body2" sx={{ fontWeight: 500 }}>{t('recruit.label.offer.signedByCandidate')}</Text>}
                  description={(
                    <>
                      <Text variant="caption" component="div">{t('recruit.label.offer.decidedAt', { time: formatDateTime(o.candidate_decided_at) })}</Text>
                      {o.has_signature && <Text variant="caption" component="div">{t('recruit.label.offer.signatureKept')}</Text>}
                    </>
                  )}
                />
              )}
              {o.status === '已拒绝' && (o.rejection_reason || o.rejection_note || o.candidate_note) && (
                <Alert
                  type="error"
                  showIcon={false}
                  style={{ paddingTop: 0, paddingBottom: 0 }}
                  title={o.rejection_reason ? <Text variant="body2">{t('recruit.label.offer.rejectedReason', { reason: offerReasonLabel(t, o.rejection_reason) })}</Text> : undefined}
                  description={(
                    <>
                      {(o.candidate_note || o.rejection_note) && <Text variant="caption" component="div">{o.candidate_note || o.rejection_note}</Text>}
                      {o.candidate_decided_at && <Text variant="caption" component="div">{t('recruit.label.offer.feedbackAt', { time: formatDateTime(o.candidate_decided_at) })}</Text>}
                    </>
                  )}
                />
              )}
            </Box>
          )
        })}
      </Box>


      {panel.mode === 'info' && (
        <Box sx={{ ...PANEL_SX, minWidth: 0 }}>
          <Text variant="subtitle2" sx={{ display: 'flex', alignItems: 'center', gap: 0.75, mb: 1 }}>
            <OfferIcon aria-hidden style={{ fontSize: 20, color: palette.primary.main }} />
            {t('recruit.label.offer.guideTitle')}
          </Text>
          <Box component="ol" sx={{ m: 0, pl: 2.5, '& li': { mb: 0.75 }, color: 'text.secondary', fontSize: 13 }}>
            {[1, 2, 3, 4].map((n) => <li key={n}>{t(`recruit.label.offer.guide${n}`)}</li>)}
          </Box>
        </Box>
      )}

      {print && <OfferPrintDialog data={print} onClose={() => setPrint(null)} />}
      <Modal
        open={emailDialog !== null}
        onCancel={() => setEmailDialog(null)}
        width={640}
        title={(
          <Box sx={{ display: 'flex', alignItems: 'center' }}>
            {t('projectLink.offerEmailDialogTitle')}
            <InfoHint title={t('projectLink.offerEmailDialogHint')} />
          </Box>
        )}
        footer={emailDialog && [
          <Button key="close" onClick={() => setEmailDialog(null)}>{t('common.action.close')}</Button>,
          <Button
            key="subject"
            icon={<CopyIcon aria-hidden />}
            onClick={async () => {
              if (await copyText(email.subject)) toast.success(t('projectLink.offerEmailCopied'))
            }}
          >
            {t('projectLink.offerEmailCopySubject')}
          </Button>,
          <Button
            key="body"
            icon={<CopyIcon aria-hidden />}
            onClick={async () => {
              if (await copyText(email.body)) toast.success(t('projectLink.offerEmailCopied'))
            }}
          >
            {t('projectLink.offerEmailCopyBody')}
          </Button>,
          <Button
            key="send"
            type="primary"
            icon={<EmailIcon aria-hidden />}
            href={`mailto:${encodeURIComponent(email.to.trim())}?subject=${encodeURIComponent(email.subject)}&body=${encodeURIComponent(email.body)}`}
          >
            {t('projectLink.offerEmailOpenClient')}
          </Button>,
        ]}
      >
        {emailDialog && (
          <Form form={emailForm} layout="vertical" initialValues={emailDialog}>
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pt: 1 }}>
              {!email.to.trim() && (
                <Alert type="warning" title={t('projectLink.offerEmailMissingWarn')} />
              )}
              <Form.Item name="to" label={t('projectLink.offerEmailToLabel')} style={NO_ITEM_MARGIN}>
                <Input placeholder={t('projectLink.offerEmailToPlaceholder')} />
              </Form.Item>
              <Form.Item name="subject" label={t('projectLink.offerEmailSubjectLabel')} style={NO_ITEM_MARGIN}>
                <Input />
              </Form.Item>
              <Form.Item name="body" label={t('projectLink.offerEmailBodyLabel')} style={NO_ITEM_MARGIN}>
                <Input.TextArea autoSize={{ minRows: 12, maxRows: 18 }} />
              </Form.Item>
            </Box>
          </Form>
        )}
      </Modal>
      <ConfirmDialog
        open={confirm !== null}
        title={confirm ? t(`recruit.dialog.offer.${confirm.kind}Title`) : ''}
        message={confirm ? t(`recruit.dialog.offer.${confirm.kind}Message`) : ''}
        confirmText={confirm ? t(`recruit.dialog.offer.${confirm.kind}Confirm`) : undefined}
        confirmColor={confirm?.kind === 'withdraw' || confirm?.kind === 'delete' ? 'error' : confirm?.kind === 'accept' ? 'success' : 'primary'}
        loading={busy}
        onConfirm={() => confirm && confirmed(confirm)}
        onCancel={() => setConfirm(null)}
      />
    </Box>
  )
}
