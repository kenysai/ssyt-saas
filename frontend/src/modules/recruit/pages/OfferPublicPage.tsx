import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { useParams } from 'react-router-dom'
import { Alert, Button, Input } from 'antd'
import {
  CheckCircleOutlined as DoneIcon, ClockCircleOutlined as ExpiredIcon, CloseCircleOutlined as ErrorIcon, EditOutlined as SignIcon,
  InfoCircleOutlined as InfoIcon, LockOutlined as LockedIcon, PrinterOutlined as PrintIcon,
} from '@ant-design/icons'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import type { TFunction } from 'i18next'
import { useToast } from '@/components'
import { Box, Field, Text, type SxObject } from '@/ui'
import palette from '@/theme/palette'
import { OFFER_DECLINE_REASONS, offerLinkApi, type OfferLetterData, type OfferLinkMeta } from '../api'
import { OfferLetter } from '../components/OfferLetter'
import { SignaturePad } from '../components/SignaturePad'
import { offerReasonLabel } from '../offerUtils'
import { apiErrorBody, errorMessage, formatDateTime } from '../utils'

// What the candidate sees of an offer link: no menu, no login. They prove who they are with the middle four digits of
// their phone number, read the letter, and sign to accept or say why they decline. The digits live in this
// component's state only: never in the address, never stored.

type Screen = 'verify' | 'offer' | 'decline' | 'doneAccept' | 'doneDecline'
type Stop = { kind: 'invalid' | 'expired' | 'locked' | 'notice'; message?: string }

const PHONE4 = /^\d{4}$/
const isWeChat = () => /MicroMessenger/i.test(navigator.userAgent)

// A response that is not a success is a failure, whatever the status said.
function data<T>(res: { success?: boolean; data?: T } | undefined): T {
  if (res?.success === true && res.data !== undefined) return res.data
  throw Object.assign(new Error('unexpected response'), { response: { data: res } })
}

// On paper the letter alone: the page's own surroundings (the heading, the hint below, the buttons) are left off it,
// the white of the page is the paper's, and the card loses its frame so a long letter is not boxed in.
const NO_PRINT: SxObject = { '@media print': { display: 'none' } }
const PRINT_PAGE: SxObject = { '@media print': { backgroundColor: '#fff' } }
const PRINT_CARD: SxObject = { '@media print': { boxShadow: 'none', border: 'none', margin: 0, borderRadius: 0 } }

// The line above a letter that can no longer be answered: who closed it, and how. An offer HR closed for the
// candidate carries no time of theirs, so it is not worded as the candidate's own doing.
function readonlyNote(t: TFunction, letter: OfferLetterData): string {
  const at = letter.candidate_decided_at
  if (letter.status === '已接受') {
    return at ? t('recruit.label.offerLink.signedAt', { time: formatDateTime(at) }) : t('recruit.label.offerLink.acceptedNoTime')
  }
  return at ? t('recruit.label.offerLink.declinedArchive') : t('recruit.label.offerLink.closedArchive')
}

function Shell({ company, wide, children }: { company: string; wide?: boolean; children: ReactNode }) {
  const { t } = useTranslation()
  return (
    <Box sx={{ minHeight: '100vh', bgcolor: 'grey.100', py: { xs: 3, sm: 5 }, px: 2, ...PRINT_PAGE }}>
      <Box sx={{ maxWidth: wide ? 672 : 448, mx: 'auto' }}>
        <Box sx={{ textAlign: 'center', mb: 3, ...NO_PRINT }}>
          <Text variant="h5" component="h1" sx={{ fontWeight: 700 }}>{company || t('recruit.label.offerLink.title')}</Text>
          <Text variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>{t('recruit.label.offerLink.subtitle')}</Text>
        </Box>
        {children}
        <Text variant="caption" color="text.secondary" component="p" sx={{ textAlign: 'center', mt: 2, ...NO_PRINT }}>
          {t('recruit.label.offerLink.keepSafe')}
        </Text>
      </Box>
    </Box>
  )
}

function Card({ children }: { children: ReactNode }) {
  return <Box sx={{ p: 3, borderRadius: 2, border: '1px solid', borderColor: 'divider' }}>{children}</Box>
}

function Notice({ icon, title, text, extra }: { icon: ReactNode; title: string; text?: string; extra?: ReactNode }) {
  return (
    <Box sx={{ textAlign: 'center', py: 4 }} role="status">
      <Box sx={{ fontSize: 44, lineHeight: 1, mb: 1.5, color: 'text.secondary' }}>{icon}</Box>
      <Text variant="h6" component="h2" sx={{ fontWeight: 600, mb: 1 }}>{title}</Text>
      {text && <Text variant="body2" color="text.secondary">{text}</Text>}
      {extra}
    </Box>
  )
}

export function OfferPublicPage() {
  const { t } = useTranslation()
  const toast = useToast()
  const { token = '' } = useParams()

  const [screen, setScreen] = useState<Screen>('verify')
  const [stop, setStop] = useState<Stop | null>(null)
  const [phone4, setPhone4] = useState('')
  const [verifyError, setVerifyError] = useState('')
  const [letter, setLetter] = useState<OfferLetterData | null>(null)
  const [readonly, setReadonly] = useState(false)
  const [busy, setBusy] = useState(false)
  const [signing, setSigning] = useState(false)
  const [reason, setReason] = useState('')
  const [note, setNote] = useState('')
  const input = useRef<HTMLInputElement | null>(null)

  // The address carries the token: do not send it on to other sites, do not let a search engine index it.
  useEffect(() => {
    const metas = [['referrer', 'no-referrer'], ['robots', 'noindex']].map(([name, content]) => {
      const m = document.createElement('meta')
      m.name = name
      m.content = content
      document.head.appendChild(m)
      return m
    })
    return () => metas.forEach((m) => m.remove())
  }, [])

  const { data: metaRes, error: metaError } = useQuery({
    queryKey: ['offer-link', token, 'meta'],
    queryFn: () => offerLinkApi.meta(token),
    retry: false,
    staleTime: Infinity,
  })
  const meta: OfferLinkMeta | undefined = metaRes?.success === true ? metaRes.data : undefined
  const company = letter?.company_name || meta?.company_name || ''

  // A link that is dead (unknown, expired, taken back, locked) ends the page in a message saying so; any other
  // failure is told where it happened and the candidate can try again.
  const stopFor = useCallback((err: unknown): Stop | null => {
    switch (apiErrorBody(err)?.code) {
      case 'RECRUIT_OFFER_LINK_INVALID': return { kind: 'invalid' }
      case 'RECRUIT_OFFER_LINK_EXPIRED': return { kind: 'expired' }
      case 'RECRUIT_OFFER_LINK_LOCKED': return { kind: 'locked' }
      case 'RECRUIT_OFFER_LINK_WITHDRAWN':
      case 'RECRUIT_OFFER_LINK_UNAVAILABLE':
      case 'RECRUIT_OFFER_LINK_NOT_ACCEPTABLE':
      case 'RECRUIT_OFFER_LINK_NOT_DECLINABLE':
        return { kind: 'notice', message: errorMessage(t, err, '') }
      default: return null
    }
  }, [t])

  useEffect(() => {
    if (metaError) setStop(stopFor(metaError))
  }, [metaError, stopFor])

  // The last wrong try is the one that locks the link: nothing more can be done, so say so at once.
  const failVerify = (err: unknown) => {
    const body = apiErrorBody(err)
    const dead = stopFor(err)
    if (dead) return setStop(dead)
    if (body?.code === 'RECRUIT_OFFER_PHONE_MISMATCH' && (body.details as { remaining?: number } | null | undefined)?.remaining === 0) {
      return setStop({ kind: 'locked' })
    }
    setVerifyError(errorMessage(t, err, t('recruit.label.offerLink.verifyFailed'), 'offer'))
  }

  const verify = async () => {
    if (!PHONE4.test(phone4)) return setVerifyError(t('recruit.message.offerPhone4Invalid'))
    setBusy(true)
    setVerifyError('')
    try {
      const verified = data(await offerLinkApi.verify(token, phone4))
      const detail = data(await offerLinkApi.detail(token, phone4))
      setLetter(detail)
      setReadonly(verified.readonly)
      setScreen('offer')
    } catch (err) {
      failVerify(err)
    } finally {
      setBusy(false)
    }
  }

  // After the letter is open a refusal is told as a message on the page (a dead link ends it).
  const failAction = (err: unknown) => {
    const dead = stopFor(err)
    if (dead) setStop(dead)
    else toast.error(errorMessage(t, err, t('recruit.label.offerLink.submitFailed'), 'offer'))
  }

  const accept = async (signature: string) => {
    setBusy(true)
    try {
      data(await offerLinkApi.accept(token, phone4, signature))
      setLetter((l) => (l ? { ...l, status: '已接受', candidate_decided_at: new Date().toISOString(), signature_data: signature } : l))
      setReadonly(true)
      setSigning(false)
      setScreen('doneAccept')
    } catch (err) {
      failAction(err)
    } finally {
      setBusy(false)
    }
  }

  const decline = async () => {
    setBusy(true)
    try {
      data(await offerLinkApi.decline(token, phone4, reason, note.trim()))
      setLetter((l) => (l ? { ...l, status: '已拒绝', candidate_decided_at: new Date().toISOString() } : l))
      setReadonly(true)
      setScreen('doneDecline')
    } catch (err) {
      failAction(err)
    } finally {
      setBusy(false)
    }
  }

  const print = () => {
    if (isWeChat()) return toast.info(t('recruit.label.offerLink.wechatNoPrint'))
    window.print()
  }

  // ---- a link that cannot be used
  if (stop) {
    const hr = meta?.company_hr_phone
    return (
      <Shell company={company}>
        <Card>
          {stop.kind === 'invalid' && <Notice icon={<ErrorIcon aria-hidden style={{ fontSize: 'inherit' }} />} title={t('recruit.label.offerLink.invalidTitle')} text={t('recruit.label.offerLink.invalidText')} />}
          {stop.kind === 'expired' && <Notice icon={<ExpiredIcon aria-hidden style={{ fontSize: 'inherit' }} />} title={t('recruit.label.offerLink.expiredTitle')} text={t('recruit.label.offerLink.expiredText')} />}
          {stop.kind === 'locked' && (
            <Notice
              icon={<LockedIcon aria-hidden style={{ fontSize: 'inherit' }} />}
              title={t('recruit.label.offerLink.lockedTitle')}
              text={t('recruit.message.offerLinkLocked')}
              extra={hr ? <Text variant="body2" sx={{ mt: 1.5 }}>{t('recruit.label.offerLink.hrPhone', { phone: hr })}</Text> : undefined}
            />
          )}
          {stop.kind === 'notice' && <Notice icon={<InfoIcon aria-hidden style={{ fontSize: 'inherit' }} />} title={t('recruit.label.offerLink.noticeTitle')} text={stop.message} />}
        </Card>
      </Shell>
    )
  }

  // ---- the phone digits
  if (screen === 'verify') {
    const masked = meta?.masked_phone ?? ''
    const prefix = masked.length === 11 ? masked.slice(0, 3) : '***'
    const suffix = masked.length === 11 ? masked.slice(7) : '****'
    const verifyText = busy ? t('recruit.label.offerLink.verifying') : t('recruit.action.offerLinkView')
    return (
      <Shell company={company}>
        <Card>
          <Box sx={{ textAlign: 'center', mb: 3 }}>
            <Text variant="h6" component="h2" sx={{ fontWeight: 700 }}>{t('recruit.label.offerLink.verifyTitle')}</Text>
            <Text variant="body2" color="text.secondary">{t('recruit.label.offerLink.verifyHint')}</Text>
          </Box>
          <Box sx={{ bgcolor: 'grey.50', borderRadius: 2, px: 1.5, py: 2, mb: 2 }}>
            <Text variant="caption" color="text.secondary" component="p" sx={{ textAlign: 'center', mb: 1.5 }}>{t('recruit.label.offerLink.yourPhone')}</Text>
            <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'center', gap: 0.75, fontFamily: 'monospace', cursor: 'text' }} onClick={() => input.current?.focus()}>
              <Text component="span" sx={{ fontSize: 20, fontWeight: 600 }}>{prefix}</Text>
              <Box sx={{ display: 'flex', gap: 0.75, position: 'relative' }}>
                {[0, 1, 2, 3].map((i) => (
                  <Box
                    key={i}
                    aria-hidden
                    sx={{
                      width: 40, height: 48, borderRadius: 1.5, border: '2px solid', display: 'flex', alignItems: 'center', justifyContent: 'center', fontSize: 20, fontWeight: 700,
                      borderColor: verifyError ? 'error.main' : i < phone4.length ? 'primary.main' : i === phone4.length ? 'primary.light' : 'divider',
                      bgcolor: 'background.paper',
                    }}
                  >
                    {phone4[i]}
                  </Box>
                ))}
                <input
                  ref={input}
                  autoFocus
                  type="tel"
                  inputMode="numeric"
                  autoComplete="off"
                  maxLength={4}
                  aria-label={t('recruit.label.offerLink.digitsLabel')}
                  value={phone4}
                  disabled={busy}
                  onChange={(e) => { setPhone4(e.target.value.replace(/\D/g, '').slice(0, 4)); setVerifyError('') }}
                  onKeyDown={(e) => e.key === 'Enter' && verify()}
                  style={{ position: 'absolute', inset: 0, width: '100%', height: '100%', opacity: 0, cursor: 'pointer' }}
                />
              </Box>
              <Text component="span" sx={{ fontSize: 20, fontWeight: 600 }}>{suffix}</Text>
            </Box>
            {verifyError && <Text color="error.main" variant="body2" role="alert" sx={{ textAlign: 'center', mt: 1.5 }}>{verifyError}</Text>}
          </Box>
          <Button
            block
            size="large"
            type="primary"
            aria-label={verifyText}
            loading={busy}
            disabled={busy || phone4.length !== 4}
            onClick={verify}
          >
            {verifyText}
          </Button>
        </Card>
      </Shell>
    )
  }

  // ---- the decline form
  if (screen === 'decline') {
    return (
      <Shell company={company}>
        <Card>
          <Box sx={{ textAlign: 'center', mb: 3 }}>
            <Text variant="h6" component="h2" sx={{ fontWeight: 600 }}>{t('recruit.label.offerLink.declineTitle')}</Text>
            <Text variant="body2" color="text.secondary">{t('recruit.label.offerLink.declineHint')}</Text>
          </Box>
          <Text variant="subtitle2" sx={{ mb: 1 }}>{t('recruit.label.offerLink.declineReason')} <Box component="span" sx={{ color: 'error.main' }}>*</Box></Text>
          <Box role="group" aria-label={t('recruit.label.offerLink.declineReason')} sx={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 1 }}>
            {OFFER_DECLINE_REASONS.map((r) => (
              <Button
                key={r}
                type={reason === r ? 'primary' : 'default'}
                danger={reason === r}
                aria-pressed={reason === r}
                onClick={() => setReason(r)}
              >
                {offerReasonLabel(t, r)}
              </Button>
            ))}
          </Box>
          <Field label={t('recruit.label.offerLink.declineNote')} sx={{ mt: 2.5 }}>
            <Input.TextArea
              autoSize={{ minRows: 3 }}
              maxLength={500}
              placeholder={t('recruit.placeholder.offerDeclineNote')}
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
          </Field>
          <Button block size="large" type="primary" danger style={{ marginTop: 20 }} disabled={busy || !reason} onClick={decline}>
            {busy ? t('recruit.label.offerLink.submitting') : t('recruit.action.offerLinkDecline')}
          </Button>
          <Button block type="text" style={{ marginTop: 8 }} onClick={() => setScreen('offer')}>{t('recruit.action.offerLinkBack')}</Button>
        </Card>
      </Shell>
    )
  }

  // ---- done
  if (screen === 'doneAccept' || screen === 'doneDecline') {
    const accepted = screen === 'doneAccept'
    return (
      <Shell company={company}>
        <Card>
          <Box sx={{ textAlign: 'center', py: 2 }}>
            <DoneIcon aria-hidden style={{ fontSize: 64, color: accepted ? palette.success.main : palette.text.disabled, marginBottom: 12 }} />
            <Text variant="h6" component="h2" sx={{ fontWeight: 700, mb: 1 }}>
              {accepted ? t('recruit.label.offerLink.doneAcceptTitle') : t('recruit.label.offerLink.doneDeclineTitle')}
            </Text>
            <Text color="text.secondary" sx={{ mb: 1 }}>
              {accepted ? t('recruit.label.offerLink.doneAcceptThanks', { company: company || t('recruit.label.offerLink.us') }) : t('recruit.label.offerLink.doneDeclineThanks')}
            </Text>
            <Text variant="body2" color="text.secondary">
              {accepted ? t('recruit.label.offerLink.doneAcceptNext') : t('recruit.label.offerLink.doneDeclineNext')}
            </Text>
            {accepted && letter?.onboard_date && (
              <Box sx={{ mt: 2 }}>
                <Alert type="success" showIcon={false} title={t('recruit.label.offerLink.onboardDate', { date: letter.onboard_date })} />
              </Box>
            )}
          </Box>
          <Button block icon={<PrintIcon aria-hidden />} onClick={() => setScreen('offer')}>{t('recruit.action.offerLinkReread')}</Button>
        </Card>
      </Shell>
    )
  }

  // ---- the letter (also what is left to read once it was accepted or declined)
  if (!letter) return null
  return (
    <Shell company={company} wide>
      {readonly && (
        <Box sx={{ mb: 2, ...NO_PRINT }}>
          <Alert type={letter.status === '已接受' ? 'success' : 'info'} title={readonlyNote(t, letter)} />
        </Box>
      )}
      <Box sx={{ p: { xs: 2.5, sm: 4 }, borderRadius: 2, border: '1px solid', borderColor: 'divider', ...PRINT_CARD }}>
        <OfferLetter data={letter} />
      </Box>
      <Box sx={{ mt: 2, display: 'flex', flexDirection: 'column', gap: 1.5, ...NO_PRINT }}>
        {!readonly && (
          <>
            <Button
              block
              size="large"
              icon={<SignIcon aria-hidden />}
              style={{ backgroundColor: palette.success.main, borderColor: palette.success.main, color: palette.success.contrastText }}
              onClick={() => setSigning(true)}
              disabled={busy}
            >
              {t('recruit.action.offerLinkSign')}
            </Button>
            <Button block type="text" onClick={() => setScreen('decline')} disabled={busy}>{t('recruit.action.offerLinkDeclineStart')}</Button>
          </>
        )}
        <Button block icon={<PrintIcon aria-hidden />} onClick={print}>{t('recruit.action.offerLinkPrint')}</Button>
      </Box>
      {signing && <SignaturePad busy={busy} onSave={accept} onCancel={() => setSigning(false)} />}
    </Shell>
  )
}
