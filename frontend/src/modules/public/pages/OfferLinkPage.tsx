import { useEffect, useState } from 'react'
import { useParams } from 'react-router-dom'
import {
  Box,
  Typography,
  TextField,
  Button,
  Chip,
  Divider,
  CircularProgress,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
} from '@mui/material'
import { useTranslation } from 'react-i18next'
import { offerLinkApi, type OfferLinkDetail } from '../api'
import { isAxiosError } from 'axios'
import { apiErrorMessage } from '@/utils/password'

type PageState = 'loading' | 'phone' | 'detail' | 'done' | 'error'

interface ErrorState {
  status?: number
  message: string
}

export function OfferLinkPage() {
  const { t } = useTranslation()
  const { token } = useParams<{ token: string }>()

  const [state, setState] = useState<PageState>('loading')
  const [maskedPhone, setMaskedPhone] = useState('')
  const [phone4, setPhone4] = useState('')
  const [phoneError, setPhoneError] = useState('')
  const [verifying, setVerifying] = useState(false)
  const [detail, setDetail] = useState<OfferLinkDetail | null>(null)
  const [readOnly, setReadOnly] = useState(false)
  const [error, setError] = useState<ErrorState | null>(null)

  const [acceptOpen, setAcceptOpen] = useState(false)
  const [signatureData, setSignatureData] = useState('')
  const [declineOpen, setDeclineOpen] = useState(false)
  const [declineReason, setDeclineReason] = useState('')
  const [declineNote, setDeclineNote] = useState('')
  const [doneMessage, setDoneMessage] = useState('')

  useEffect(() => {
    if (!token) return
    offerLinkApi
      .getMeta(token)
      .then((res) => {
        if (res.success && res.data) {
          setMaskedPhone(res.data.masked_phone)
          setState('phone')
        } else {
          setError({ message: res.error?.message || t('public.offer.loadFailed') })
          setState('error')
        }
      })
      .catch((err: unknown) => {
        setError({
          status: isAxiosError(err) ? err.response?.status : undefined,
          message: apiErrorMessage(err, t('public.offer.loadFailed')),
        })
        setState('error')
      })
  }, [token])

  const handleVerify = async () => {
    if (!token || phone4.length !== 4) return
    setVerifying(true)
    setPhoneError('')
    try {
      const verifyRes = await offerLinkApi.verify(token, phone4)
      if (!verifyRes.success) {
        setPhoneError(verifyRes.error?.message || t('public.offer.verifyFailed'))
        return
      }
      setReadOnly(!!verifyRes.data?.readonly)
      const detailRes = await offerLinkApi.getDetail(token, phone4)
      if (detailRes.success && detailRes.data) {
        setDetail(detailRes.data)
        setState('detail')
      } else {
        setPhoneError(detailRes.error?.message || t('public.offer.verifyFailed'))
      }
    } catch (err: unknown) {
      setPhoneError(apiErrorMessage(err, t('public.offer.verifyFailed')))
    } finally {
      setVerifying(false)
    }
  }

  const handleAccept = async () => {
    if (!token || !signatureData.trim()) return
    const res = await offerLinkApi.accept(token, { phone4, signature_data: signatureData.trim() })
    if (res.success) {
      setAcceptOpen(false)
      setDoneMessage(t('public.offer.acceptedMessage'))
      setState('done')
    } else {
      setPhoneError(res.error?.message || t('public.offer.acceptFailed'))
    }
  }

  const handleDecline = async () => {
    if (!token) return
    const res = await offerLinkApi.decline(token, { phone4, reason: declineReason || undefined, note: declineNote || undefined })
    if (res.success) {
      setDeclineOpen(false)
      setDoneMessage(t('public.offer.declinedMessage'))
      setState('done')
    } else {
      setPhoneError(res.error?.message || t('public.offer.declineFailed'))
    }
  }

  if (state === 'loading') {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', p: 4 }}>
        <CircularProgress />
      </Box>
    )
  }

  if (state === 'error') {
    let message = error?.message || t('public.offer.loadFailed')
    if (error?.status === 404) message = t('public.offer.notFound')
    if (error?.status === 410) message = t('public.offer.expired')
    if (error?.status === 409) message = t('public.offer.notActive')
    return (
      <Box sx={{ textAlign: 'center', p: 2 }}>
        <Typography variant="h6" color="error">{message}</Typography>
      </Box>
    )
  }

  if (state === 'done') {
    return (
      <Box sx={{ textAlign: 'center', p: 2 }}>
        <Typography variant="h6">{doneMessage}</Typography>
      </Box>
    )
  }

  if (state === 'phone') {
    return (
      <Box>
        <Typography variant="h6" sx={{ mb: 1 }}>{t('public.offer.title')}</Typography>
        <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
          {t('public.offer.verifyHint', { phone: maskedPhone })}
        </Typography>
        <TextField
          label={t('public.offer.phone4Label')}
          value={phone4}
          onChange={(e) => setPhone4(e.target.value.replace(/\D/g, '').slice(0, 4))}
          fullWidth
          error={!!phoneError}
          helperText={phoneError}
          sx={{ mb: 2 }}
        />
        <Button variant="contained" fullWidth disabled={phone4.length !== 4 || verifying} onClick={handleVerify}>
          {verifying ? t('public.offer.verifying') : t('public.offer.verify')}
        </Button>
      </Box>
    )
  }

  // state === 'detail'
  return (
    <Box>
      <Typography variant="h6" sx={{ mb: 1 }}>{t('public.offer.title')}</Typography>
      {detail && (
        <>
          <Typography variant="body1" sx={{ mb: 0.5 }}>
            {t('public.offer.greeting', { name: detail.candidate_name })}
          </Typography>
          <Chip size="small" label={detail.status} sx={{ mb: 2 }} />
          <Divider sx={{ mb: 2 }} />
          <Box sx={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 1.5, mb: 2 }}>
            <Field label={t('public.offer.position')} value={detail.position} />
            <Field label={t('public.offer.salary')} value={`${detail.salary} ${detail.currency} / ${detail.salary_frequency}`} />
            {detail.bonus != null && <Field label={t('public.offer.bonus')} value={String(detail.bonus)} />}
            {detail.start_date && <Field label={t('public.offer.startDate')} value={detail.start_date.slice(0, 10)} />}
            {detail.probation_months != null && <Field label={t('public.offer.probationMonths')} value={String(detail.probation_months)} />}
            {detail.work_location && <Field label={t('public.offer.workLocation')} value={detail.work_location} />}
          </Box>
          {detail.benefits && (
            <Box sx={{ mb: 2 }}>
              <Typography variant="caption" color="text.secondary">{t('public.offer.benefits')}</Typography>
              <Typography variant="body2">{detail.benefits}</Typography>
            </Box>
          )}

          {phoneError && (
            <Typography variant="body2" color="error" sx={{ mb: 1 }}>{phoneError}</Typography>
          )}

          {!readOnly && detail.status === 'sent' && (
            <Box sx={{ display: 'flex', gap: 1, mt: 2 }}>
              <Button variant="contained" color="success" fullWidth onClick={() => setAcceptOpen(true)}>
                {t('public.offer.accept')}
              </Button>
              <Button variant="outlined" color="error" fullWidth onClick={() => setDeclineOpen(true)}>
                {t('public.offer.decline')}
              </Button>
            </Box>
          )}
          {(readOnly || detail.status !== 'sent') && (
            <Typography variant="body2" color="text.secondary" sx={{ mt: 2 }}>
              {t('public.offer.alreadyDecided')}
            </Typography>
          )}
        </>
      )}

      <Dialog open={acceptOpen} onClose={() => setAcceptOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('public.offer.acceptTitle')}</DialogTitle>
        <DialogContent>
          <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>{t('public.offer.acceptHint')}</Typography>
          <TextField
            label={t('public.offer.signatureLabel')}
            fullWidth
            value={signatureData}
            onChange={(e) => setSignatureData(e.target.value)}
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setAcceptOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" color="success" disabled={!signatureData.trim()} onClick={handleAccept}>
            {t('public.offer.confirmAccept')}
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog open={declineOpen} onClose={() => setDeclineOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('public.offer.declineTitle')}</DialogTitle>
        <DialogContent>
          <TextField
            label={t('public.offer.declineReasonLabel')}
            fullWidth
            sx={{ mb: 2, mt: 1 }}
            value={declineReason}
            onChange={(e) => setDeclineReason(e.target.value)}
          />
          <TextField
            label={t('public.offer.declineNoteLabel')}
            fullWidth
            multiline
            rows={2}
            value={declineNote}
            onChange={(e) => setDeclineNote(e.target.value)}
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDeclineOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" color="error" onClick={handleDecline}>
            {t('public.offer.confirmDecline')}
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}

function Field({ label, value }: { label: string; value: string }) {
  return (
    <Box>
      <Typography variant="caption" color="text.secondary" sx={{ display: 'block' }}>{label}</Typography>
      <Typography variant="body2">{value}</Typography>
    </Box>
  )
}
