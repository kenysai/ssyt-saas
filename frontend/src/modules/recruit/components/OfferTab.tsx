import { useEffect, useRef, useState, type ReactNode } from 'react'
import {
  Alert, Box, Button, Checkbox, Chip, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, FormHelperText, MenuItem, Paper, TextField, Typography,
} from '@mui/material'
import {
  Add as AddIcon, Block as WithdrawIcon, Check as AcceptIcon, Close as RejectIcon, ContentCopy as CopyIcon, Delete as DeleteIcon,
  Description as OfferIcon, Edit as EditIcon, EmailOutlined as EmailIcon, Link as LinkIcon, PictureAsPdf as PdfIcon, HourglassEmpty as PendingIcon,
} from '@mui/icons-material'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, InfoHint, useToast } from '@/components'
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

const STATUS_COLORS: Record<OfferStatus, 'default' | 'info' | 'success' | 'error' | 'warning'> = {
  草稿: 'default',
  已发出: 'info',
  已接受: 'success',
  已拒绝: 'error',
  已过期: 'warning',
  已撤回: 'default',
}

const FEEDBACK_MS = 3000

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
  const [reject, setReject] = useState(EMPTY_REJECT)
  const [print, setPrint] = useState<OfferLetterData | null>(null)
  const [busy, setBusy] = useState(false)
  const [linkCopied, setLinkCopied] = useState<number | null>(null)
  const [textCopied, setTextCopied] = useState<number | null>(null)
  const [emailDialog, setEmailDialog] = useState<{ to: string; subject: string; body: string } | null>(null)
  const timers = useRef<number[]>([])
  useEffect(() => () => timers.current.forEach(window.clearTimeout), [])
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

  const submitReject = (offerId: number) => run(async () => {
    try {
      data(await offerApi.reject(cid, offerId, { reason: reject.reason, note: reject.note.trim(), move_to_rejected: reject.move }))
    } catch (err) {
      fail(err, t('recruit.toast.offerActionFailed'))
      return
    }
    setRejecting(null)
    setReject(EMPTY_REJECT)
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
          <Typography variant="subtitle1" sx={{ display: 'flex', alignItems: 'center', gap: 1, fontWeight: 600 }}>
            <OfferIcon fontSize="small" color="primary" />
            {t('recruit.label.offer.title', { total: offers.length })}
          </Typography>
          {canOffer && !hasDraft && !formOpen && !inPool && !loadFailed && (
            <Button variant="contained" size="small" startIcon={<AddIcon />} onClick={startNew}>{t('recruit.action.offerCreate')}</Button>
          )}
        </Box>

        {panel.mode === 'formPreview' && (
          <Paper variant="outlined" sx={{ p: 2, display: 'flex', flexDirection: 'column', gap: 1.5, minWidth: 0 }}>
            <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
              <Typography variant="subtitle1" sx={{ fontWeight: 600 }}>{t('recruit.label.offer.previewTitle')}</Typography>
              <Button size="small" onClick={() => setPanel({ mode: 'form', offerId: null })}>{t('recruit.action.offerBackToEdit')}</Button>
            </Box>
            <LetterBox><OfferLetter data={offerLetterData(formToPreviewOffer(form, previewCompany), candidate.name, previewCompany)} /></LetterBox>
            <Button variant="contained" startIcon={<LinkIcon />} disabled={busy} onClick={create} sx={{ alignSelf: 'center' }}>{t('recruit.action.offerConfirmCreate')}</Button>
          </Paper>
        )}
        {panel.mode === 'form' && (
          <Paper variant="outlined" sx={{ p: 2, minWidth: 0 }}>
            <Typography variant="subtitle1" sx={{ fontWeight: 600, mb: 1.5 }}>
              {panel.offerId == null ? t('recruit.label.offer.formTitleNew') : t('recruit.label.offer.formTitleEdit')}
            </Typography>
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
          </Paper>
        )}
        {panel.mode === 'preview' && previewing && (
          <Paper variant="outlined" sx={{ p: 2, display: 'flex', flexDirection: 'column', gap: 1.5, minWidth: 0 }}>
            <Typography variant="subtitle1" sx={{ fontWeight: 600 }}>{t('recruit.label.offer.previewTitle')}</Typography>
            <LetterBox><OfferLetter data={letterOf(previewing)} /></LetterBox>
          </Paper>
        )}
        {inPool && <Alert severity="info">{t('recruit.message.offerPool')}</Alert>}
        {loadFailed && <LoadErrorAlert onRetry={() => queryClient.invalidateQueries({ queryKey: ['offers'] })} />}
        {!isLoading && !loadFailed && offers.length === 0 && !formOpen && (
          <Paper variant="outlined" sx={{ p: 3, textAlign: 'center' }}>
            <Typography variant="body2" color="text.secondary">{t('recruit.label.offer.empty')}</Typography>
          </Paper>
        )}

        {offers.map((o) => {
          const previewOpen = previewing?.id === o.id
          return (
            <Paper key={o.id} variant="outlined" sx={{ p: 2, display: 'flex', flexDirection: 'column', gap: 1 }} data-testid="offer-card">
              <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, flexWrap: 'wrap' }}>
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
                  <Chip size="small" color={STATUS_COLORS[o.status] ?? 'default'} variant={o.status === '已撤回' ? 'outlined' : 'filled'} label={offerStatusLabel(t, o.status)} />
                  <Typography variant="caption" color="text.secondary">
                    {[t('recruit.label.offer.created', { date: formatDate(o.created_at) }), o.created_by_name].filter(Boolean).join(' · ')}
                  </Typography>
                  {o.link_locked && o.status === '已发出' && <Chip size="small" color="warning" variant="outlined" label={t('recruit.label.offer.linkLocked')} />}
                </Box>
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75, flexWrap: 'wrap' }}>
                  {canOffer && o.status === '草稿' && (
                    <>
                      <Button size="small" startIcon={<EditIcon />} onClick={() => startEdit(o)} disabled={busy}>{t('recruit.action.offerEdit')}</Button>
                      <Button size="small" variant="contained" startIcon={<LinkIcon />} disabled={busy || inPool} onClick={() => setConfirm({ kind: 'send', offer: o })}>
                        {t('recruit.action.offerSendCopy')}
                      </Button>
                      <Button size="small" color="error" startIcon={<DeleteIcon />} disabled={busy} onClick={() => setConfirm({ kind: 'delete', offer: o })}>
                        {t('recruit.action.offerDelete')}
                      </Button>
                    </>
                  )}
                  {canOffer && o.status === '已发出' && (
                    <>
                      <Button
                        size="small"
                        variant="outlined"
                        color={linkCopied === o.id ? 'success' : 'primary'}
                        startIcon={linkCopied === o.id ? <AcceptIcon /> : <LinkIcon />}
                        disabled={busy || inPool}
                        onClick={() => run(() => copyLink(o))}
                      >
                        {linkCopied === o.id ? t('recruit.action.offerLinkCopied') : t('recruit.action.offerCopyLink')}
                      </Button>
                      <Button
                        size="small"
                        variant="outlined"
                        color="secondary"
                        startIcon={<EmailIcon />}
                        disabled={busy || inPool}
                        onClick={() => openOfferEmail(o)}
                      >
                        {t('projectLink.offerEmailBtn')}
                      </Button>
                      <Button size="small" variant="contained" color="success" startIcon={<AcceptIcon />} disabled={busy || inPool} onClick={() => setConfirm({ kind: 'accept', offer: o })}>
                        {t('recruit.action.offerMarkAccepted')}
                      </Button>
                      <Button size="small" variant="outlined" color="error" startIcon={<RejectIcon />} disabled={busy || inPool} onClick={() => { setRejecting(o.id); setReject(EMPTY_REJECT) }}>
                        {t('recruit.action.offerMarkRejected')}
                      </Button>
                      <Button size="small" color="inherit" startIcon={<WithdrawIcon />} disabled={busy} onClick={() => setConfirm({ kind: 'withdraw', offer: o })}>
                        {t('recruit.action.offerWithdraw')}
                      </Button>
                    </>
                  )}
                  <Button size="small" onClick={() => setPanel(previewOpen ? { mode: 'info' } : { mode: 'preview', offerId: o.id })}>
                    {previewOpen ? t('recruit.action.offerCollapse') : t('recruit.action.offerPreviewShow')}
                  </Button>
                  {o.status !== '草稿' && (
                    <Button size="small" variant="outlined" startIcon={<PdfIcon />} onClick={() => setPrint(letterOf(o))}>{t('recruit.action.offerDownloadPdf')}</Button>
                  )}
                  <Button size="small" variant="outlined" color={textCopied === o.id ? 'success' : 'primary'} startIcon={textCopied === o.id ? <AcceptIcon /> : <CopyIcon />} onClick={() => copyOffer(o)}>
                    {textCopied === o.id ? t('recruit.action.offerCopied') : t('recruit.action.offerCopyText')}
                  </Button>
                </Box>
              </Box>

              <Box sx={{ display: 'flex', flexWrap: 'wrap', columnGap: 2, rowGap: 0.5 }}>
                <Typography variant="body2"><Typography component="span" variant="body2" color="text.secondary">{t('recruit.label.offer.company')}</Typography>{o.company_name}</Typography>
                {o.position && <Typography variant="body2"><Typography component="span" variant="body2" color="text.secondary">{t('recruit.label.offer.position')}</Typography>{o.position}</Typography>}
                {(o.salary_value || o.salary_text) && (
                  <Typography variant="body2">
                    <Typography component="span" variant="body2" color="text.secondary">{t('recruit.label.offer.salary')}</Typography>
                    {o.salary_value ? t('recruit.label.offer.salaryAmount', { amount: o.salary_value.toLocaleString('zh-CN') }) : o.salary_text}
                  </Typography>
                )}
                {o.onboard_date && <Typography variant="body2"><Typography component="span" variant="body2" color="text.secondary">{t('recruit.label.offer.onboard')}</Typography>{o.onboard_date}</Typography>}
              </Box>

              {o.status === '已发出' && canOffer && (
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
                  <Typography variant="caption" color="info.main" sx={{ display: 'flex', alignItems: 'center', gap: 0.5, fontWeight: 500 }}>
                    <PendingIcon sx={{ fontSize: 14 }} />
                    {t('projectLink.offerConfirmTrackPending')}
                    {o.link_expires_at ? t('projectLink.offerConfirmTrackExpires', { time: formatDateTime(o.link_expires_at) }) : ''}
                  </Typography>
                  <Typography variant="caption" color="text.secondary">
                    {t('recruit.label.offer.linkRegenerates')}
                    {o.link_expires_at ? ` ${t('recruit.label.offer.linkExpires', { time: formatDateTime(o.link_expires_at) })}` : ''}
                  </Typography>
                </Box>
              )}

              {rejecting === o.id && (
                <Paper variant="outlined" sx={{ p: 1.5, borderColor: 'error.light', display: 'flex', flexDirection: 'column', gap: 1.25 }} role="group" aria-label={t('recruit.label.offer.rejectTitle')}>
                  <Typography variant="subtitle2" color="error">{t('recruit.label.offer.rejectTitle')}</Typography>
                  <TextField select size="small" label={t('recruit.label.offer.rejectReason')} value={reject.reason} onChange={(e) => setReject({ ...reject, reason: e.target.value })}>
                    <MenuItem value="">{t('recruit.label.offer.pleaseChoose')}</MenuItem>
                    {OFFER_REJECT_REASONS.map((r) => <MenuItem key={r} value={r}>{offerReasonLabel(t, r)}</MenuItem>)}
                  </TextField>
                  <TextField
                    size="small"
                    multiline
                    minRows={2}
                    label={t('recruit.label.offer.rejectNote')}
                    placeholder={t('recruit.placeholder.offerRejectNote')}
                    value={reject.note}
                    slotProps={{ htmlInput: { maxLength: 500 } }}
                    onChange={(e) => setReject({ ...reject, note: e.target.value })}
                  />
                  <Box>
                    <FormControlLabel
                      control={<Checkbox size="small" checked={reject.move} onChange={(e) => setReject({ ...reject, move: e.target.checked })} />}
                      label={t('recruit.label.offer.rejectMove')}
                    />
                    {reject.move && !reject.reason && <FormHelperText error sx={{ mt: 0, ml: 1.75 }}>{t('recruit.message.offerRejectReasonRequired')}</FormHelperText>}
                  </Box>
                  <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1 }}>
                    <Button size="small" onClick={() => setRejecting(null)}>{t('common.action.cancel')}</Button>
                    <Button size="small" variant="contained" color="error" disabled={busy || (reject.move && !reject.reason)} onClick={() => submitReject(o.id)}>
                      {t('recruit.action.offerRejectConfirm')}
                    </Button>
                  </Box>
                </Paper>
              )}

              {o.status === '已接受' && o.candidate_decided_at && (
                <Alert severity="success" sx={{ py: 0 }}>
                  <Typography variant="body2" sx={{ fontWeight: 500 }}>{t('recruit.label.offer.signedByCandidate')}</Typography>
                  <Typography variant="caption" component="div">{t('recruit.label.offer.decidedAt', { time: formatDateTime(o.candidate_decided_at) })}</Typography>
                  {o.has_signature && <Typography variant="caption" component="div">{t('recruit.label.offer.signatureKept')}</Typography>}
                </Alert>
              )}
              {o.status === '已拒绝' && (o.rejection_reason || o.rejection_note || o.candidate_note) && (
                <Alert severity="error" icon={false} sx={{ py: 0 }}>
                  {o.rejection_reason && <Typography variant="body2">{t('recruit.label.offer.rejectedReason', { reason: offerReasonLabel(t, o.rejection_reason) })}</Typography>}
                  {(o.candidate_note || o.rejection_note) && <Typography variant="caption" component="div">{o.candidate_note || o.rejection_note}</Typography>}
                  {o.candidate_decided_at && <Typography variant="caption" component="div">{t('recruit.label.offer.feedbackAt', { time: formatDateTime(o.candidate_decided_at) })}</Typography>}
                </Alert>
              )}
            </Paper>
          )
        })}
      </Box>


      {panel.mode === 'info' && (
        <Paper variant="outlined" sx={{ p: 2, minWidth: 0 }}>
          <Typography variant="subtitle2" sx={{ display: 'flex', alignItems: 'center', gap: 0.75, mb: 1 }}>
            <OfferIcon fontSize="small" color="primary" />
            {t('recruit.label.offer.guideTitle')}
          </Typography>
          <Box component="ol" sx={{ m: 0, pl: 2.5, '& li': { mb: 0.75 }, color: 'text.secondary', fontSize: 13 }}>
            {[1, 2, 3, 4].map((n) => <li key={n}>{t(`recruit.label.offer.guide${n}`)}</li>)}
          </Box>
        </Paper>
      )}

      {print && <OfferPrintDialog data={print} onClose={() => setPrint(null)} />}
      <Dialog open={emailDialog !== null} onClose={() => setEmailDialog(null)} maxWidth="md" fullWidth>
        {emailDialog && (
          <>
            <DialogTitle sx={{ display: 'flex', alignItems: 'center' }}>
              {t('projectLink.offerEmailDialogTitle')}
              <InfoHint title={t('projectLink.offerEmailDialogHint')} />
            </DialogTitle>
            <DialogContent>
              <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pt: 1 }}>
                {!emailDialog.to.trim() && (
                  <Alert severity="warning">{t('projectLink.offerEmailMissingWarn')}</Alert>
                )}
                <TextField
                  size="small"
                  fullWidth
                  label={t('projectLink.offerEmailToLabel')}
                  placeholder={t('projectLink.offerEmailToPlaceholder')}
                  value={emailDialog.to}
                  onChange={(e) => setEmailDialog({ ...emailDialog, to: e.target.value })}
                />
                <TextField
                  size="small"
                  fullWidth
                  label={t('projectLink.offerEmailSubjectLabel')}
                  value={emailDialog.subject}
                  onChange={(e) => setEmailDialog({ ...emailDialog, subject: e.target.value })}
                />
                <TextField
                  size="small"
                  fullWidth
                  multiline
                  minRows={12}
                  maxRows={18}
                  label={t('projectLink.offerEmailBodyLabel')}
                  value={emailDialog.body}
                  onChange={(e) => setEmailDialog({ ...emailDialog, body: e.target.value })}
                />
              </Box>
            </DialogContent>
            <DialogActions sx={{ px: 3, pb: 2, flexWrap: 'wrap', gap: 1 }}>
              <Button onClick={() => setEmailDialog(null)}>{t('common.action.close')}</Button>
              <Button
                variant="outlined"
                startIcon={<CopyIcon />}
                onClick={async () => {
                  if (await copyText(emailDialog.subject)) toast.success(t('projectLink.offerEmailCopied'))
                }}
              >
                {t('projectLink.offerEmailCopySubject')}
              </Button>
              <Button
                variant="outlined"
                startIcon={<CopyIcon />}
                onClick={async () => {
                  if (await copyText(emailDialog.body)) toast.success(t('projectLink.offerEmailCopied'))
                }}
              >
                {t('projectLink.offerEmailCopyBody')}
              </Button>
              <Button
                variant="contained"
                startIcon={<EmailIcon />}
                component="a"
                href={`mailto:${encodeURIComponent(emailDialog.to.trim())}?subject=${encodeURIComponent(emailDialog.subject)}&body=${encodeURIComponent(emailDialog.body)}`}
              >
                {t('projectLink.offerEmailOpenClient')}
              </Button>
            </DialogActions>
          </>
        )}
      </Dialog>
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
