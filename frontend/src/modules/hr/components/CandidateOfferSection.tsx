import { useCallback, useEffect, useState } from 'react'
import {
  Box,
  Button,
  Card,
  CardContent,
  Typography,
  Chip,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  TextField,
  Grid,
} from '@mui/material'
import { Add as AddIcon, Link as LinkIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import { applicationApi, offerApi, type Candidate, type Offer, type CreateOfferRequest } from '../api'
import { useToast, ConfirmDialog } from '@/components'

interface CandidateOfferSectionProps {
  candidate: Candidate
}

const offerStatusColor: Record<string, 'default' | 'primary' | 'success' | 'error' | 'warning'> = {
  draft: 'default',
  pending_approval: 'warning',
  approved: 'primary',
  approval_rejected: 'error',
  sent: 'primary',
  accepted: 'success',
  declined: 'error',
  expired: 'default',
  withdrawn: 'default',
}

const emptyForm = {
  position_title: '',
  salary: '',
  currency: 'CNY',
  salary_frequency: 'monthly',
  bonus: '',
  start_date: '',
  probation_months: '',
  work_location: '',
  benefits: '',
  notes: '',
  expires_at: '',
}

// Offer management, scoped to the candidate's most recent Application
// (same simplification as CandidateInterviewSection - no multi-Application
// switcher UI).
export function CandidateOfferSection({ candidate }: CandidateOfferSectionProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const [applicationId, setApplicationId] = useState<number | null>(null)
  const [offers, setOffers] = useState<Offer[]>([])
  const [loading, setLoading] = useState(false)

  const [createOpen, setCreateOpen] = useState(false)
  const [form, setForm] = useState(emptyForm)

  const [withdrawTarget, setWithdrawTarget] = useState<Offer | null>(null)
  const [linkResult, setLinkResult] = useState<{ link: string; expires_at: string } | null>(null)

  const loadOffers = useCallback(async (appId: number) => {
    setLoading(true)
    try {
      const res = await applicationApi.listOffers(appId)
      if (res.success && res.data) setOffers(res.data)
    } finally {
      setLoading(false)
    }
  }, [])

  // Only the most recent Application's id matters here; depending on it
  // (rather than the whole applications array) avoids refetching on every
  // candidate object refresh.
  const latestApplicationId = candidate.applications?.[0]?.id
  useEffect(() => {
    if (latestApplicationId) {
      setApplicationId(latestApplicationId)
      loadOffers(latestApplicationId)
    } else {
      setApplicationId(null)
      setOffers([])
    }
  }, [latestApplicationId, loadOffers])

  const handleCreate = async () => {
    if (!applicationId) return
    if (!form.position_title || !form.salary) {
      toast.error(t('hr.candidate.offer.requiredFields'))
      return
    }
    const data: Omit<CreateOfferRequest, 'application_id'> = {
      position_title: form.position_title,
      salary: Number(form.salary),
      currency: form.currency,
      salary_frequency: form.salary_frequency,
      bonus: form.bonus ? Number(form.bonus) : undefined,
      start_date: form.start_date || undefined,
      probation_months: form.probation_months ? Number(form.probation_months) : undefined,
      work_location: form.work_location || undefined,
      benefits: form.benefits || undefined,
      notes: form.notes || undefined,
      expires_at: form.expires_at || undefined,
    }
    const res = await applicationApi.createOffer(applicationId, data)
    if (res.success) {
      toast.success(t('hr.candidate.offer.createSuccess'))
      setCreateOpen(false)
      setForm(emptyForm)
      loadOffers(applicationId)
    } else {
      toast.error(res.error?.message || t('hr.candidate.offer.createFailed'))
    }
  }

  const handleSend = async (offer: Offer) => {
    const res = await offerApi.send(offer.id)
    if (res.success) {
      toast.success(t('hr.candidate.offer.sendSuccess'))
      applicationId && loadOffers(applicationId)
    } else {
      toast.error(res.error?.message || t('hr.candidate.offer.sendFailed'))
    }
  }

  const handleAccept = async (offer: Offer) => {
    const res = await offerApi.accept(offer.id)
    if (res.success) {
      toast.success(t('hr.candidate.offer.acceptSuccess'))
      applicationId && loadOffers(applicationId)
    } else {
      toast.error(res.error?.message || t('hr.candidate.offer.acceptFailed'))
    }
  }

  const handleReject = async (offer: Offer) => {
    const res = await offerApi.reject(offer.id)
    if (res.success) {
      toast.success(t('hr.candidate.offer.rejectSuccess'))
      applicationId && loadOffers(applicationId)
    } else {
      toast.error(res.error?.message || t('hr.candidate.offer.rejectFailed'))
    }
  }

  const handleWithdraw = async () => {
    if (!withdrawTarget) return
    const res = await offerApi.withdraw(withdrawTarget.id)
    if (res.success) {
      toast.success(t('hr.candidate.offer.withdrawSuccess'))
      setWithdrawTarget(null)
      applicationId && loadOffers(applicationId)
    } else {
      toast.error(res.error?.message || t('hr.candidate.offer.withdrawFailed'))
    }
  }

  const handleGenerateLink = async (offer: Offer) => {
    const res = await offerApi.generateLink(offer.id)
    if (res.success && res.data) {
      const url = `${window.location.origin}/public/offer/${res.data.token}`
      setLinkResult({ link: url, expires_at: res.data.expires_at })
      try {
        await navigator.clipboard.writeText(url)
        toast.success(t('hr.candidate.offer.linkCopied'))
      } catch {
        // clipboard unavailable - link is still shown in dialog
      }
    } else {
      toast.error(res.error?.message || t('hr.candidate.offer.linkFailed'))
    }
  }

  return (
    <Card variant="outlined" sx={{ mb: 2 }}>
      <CardContent>
        <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 1 }}>
          <Typography variant="subtitle2">{t('hr.candidate.offer.title')}</Typography>
          <Button size="small" startIcon={<AddIcon />} disabled={!applicationId} onClick={() => setCreateOpen(true)}>
            {t('hr.candidate.offer.create')}
          </Button>
        </Box>

        {!applicationId && (
          <Typography variant="body2" color="text.secondary">{t('hr.candidate.offer.noApplication')}</Typography>
        )}

        {applicationId && !loading && offers.length === 0 && (
          <Typography variant="body2" color="text.secondary">{t('hr.candidate.offer.none')}</Typography>
        )}

        {offers.map((offer) => (
          <Box key={offer.id} sx={{ mb: 1.5, p: 1.5, border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>
            <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <Typography variant="body2"><strong>{offer.position_title}</strong></Typography>
              <Chip size="small" label={t(`hr.candidate.offer.status.${offer.status}`, offer.status)} color={offerStatusColor[offer.status] || 'default'} />
            </Box>
            <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mt: 0.5 }}>
              {offer.salary} {offer.currency} · {offer.salary_frequency}
              {offer.start_date ? ` · ${t('hr.candidate.offer.startDate')}${offer.start_date.slice(0, 10)}` : ''}
            </Typography>

            <Box sx={{ display: 'flex', gap: 1, mt: 1, flexWrap: 'wrap' }}>
              {offer.status === 'draft' && (
                <Button size="small" variant="outlined" onClick={() => handleSend(offer)}>
                  {t('hr.candidate.offer.send')}
                </Button>
              )}
              {offer.status === 'sent' && (
                <>
                  <Button size="small" startIcon={<LinkIcon fontSize="small" />} onClick={() => handleGenerateLink(offer)}>
                    {t('hr.candidate.offer.generateLink')}
                  </Button>
                  <Button size="small" variant="outlined" color="success" onClick={() => handleAccept(offer)}>
                    {t('hr.candidate.offer.accept')}
                  </Button>
                  <Button size="small" variant="outlined" color="error" onClick={() => handleReject(offer)}>
                    {t('hr.candidate.offer.reject')}
                  </Button>
                </>
              )}
              {['draft', 'sent'].includes(offer.status) && (
                <Button size="small" variant="outlined" color="warning" onClick={() => setWithdrawTarget(offer)}>
                  {t('hr.candidate.offer.withdraw')}
                </Button>
              )}
            </Box>
          </Box>
        ))}
      </CardContent>

      {/* Create Dialog */}
      <Dialog open={createOpen} onClose={() => { setCreateOpen(false); setForm(emptyForm) }} maxWidth="md" fullWidth>
        <DialogTitle>{t('hr.candidate.offer.createTitle')}</DialogTitle>
        <DialogContent>
          <Grid container spacing={2} sx={{ pt: 1 }}>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField label={t('hr.candidate.offer.positionTitle')} required fullWidth value={form.position_title} onChange={(e) => setForm({ ...form, position_title: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField label={t('hr.candidate.offer.salary')} type="number" required fullWidth value={form.salary} onChange={(e) => setForm({ ...form, salary: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField label={t('hr.candidate.offer.currency')} fullWidth value={form.currency} onChange={(e) => setForm({ ...form, currency: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField label={t('hr.candidate.offer.salaryFrequency')} fullWidth value={form.salary_frequency} onChange={(e) => setForm({ ...form, salary_frequency: e.target.value })} helperText={t('hr.candidate.offer.salaryFrequencyHelper')} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField label={t('hr.candidate.offer.bonus')} type="number" fullWidth value={form.bonus} onChange={(e) => setForm({ ...form, bonus: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField label={t('hr.candidate.offer.startDate')} type="date" fullWidth slotProps={{ inputLabel: { shrink: true } }} value={form.start_date} onChange={(e) => setForm({ ...form, start_date: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField label={t('hr.candidate.offer.probationMonths')} type="number" fullWidth value={form.probation_months} onChange={(e) => setForm({ ...form, probation_months: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField label={t('hr.candidate.offer.workLocation')} fullWidth value={form.work_location} onChange={(e) => setForm({ ...form, work_location: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12 }}>
              <TextField label={t('hr.candidate.offer.benefits')} multiline rows={2} fullWidth value={form.benefits} onChange={(e) => setForm({ ...form, benefits: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12 }}>
              <TextField label={t('hr.candidate.offer.notes')} multiline rows={2} fullWidth value={form.notes} onChange={(e) => setForm({ ...form, notes: e.target.value })} />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField label={t('hr.candidate.offer.expiresAt')} type="date" fullWidth slotProps={{ inputLabel: { shrink: true } }} value={form.expires_at} onChange={(e) => setForm({ ...form, expires_at: e.target.value })} />
            </Grid>
          </Grid>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => { setCreateOpen(false); setForm(emptyForm) }}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleCreate}>{t('common.action.create')}</Button>
        </DialogActions>
      </Dialog>

      <ConfirmDialog
        open={!!withdrawTarget}
        title={t('hr.candidate.offer.withdrawTitle')}
        message={t('hr.candidate.offer.withdrawConfirm')}
        onConfirm={handleWithdraw}
        onCancel={() => setWithdrawTarget(null)}
        confirmColor="warning"
      />

      <Dialog open={!!linkResult} onClose={() => setLinkResult(null)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('hr.candidate.offer.linkTitle')}</DialogTitle>
        <DialogContent>
          <Typography variant="body2" sx={{ wordBreak: 'break-all', mb: 1 }}>{linkResult?.link}</Typography>
          {linkResult?.expires_at && (
            <Typography variant="caption" color="text.secondary">
              {t('hr.candidate.offer.linkExpiresAt', { date: new Date(linkResult.expires_at).toLocaleString() })}
            </Typography>
          )}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setLinkResult(null)}>{t('common.action.close')}</Button>
        </DialogActions>
      </Dialog>
    </Card>
  )
}
