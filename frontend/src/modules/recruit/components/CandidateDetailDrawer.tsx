import { useEffect, useState } from 'react'
import { Alert, Box, Button, Chip, CircularProgress, Drawer, IconButton, Tab, Tabs, Tooltip, Typography } from '@mui/material'
import {
  Badge as BadgeIcon, Close as CloseIcon, Download as DownloadIcon, Edit as EditIcon, LinkOff as LinkOffIcon, PersonAddAlt1 as PersonAddIcon, Refresh as RefreshIcon, Star as StarIcon, Autorenew as RecycleIcon, UploadFile as UploadIcon, AutoFixHigh as ReanalyzeIcon,
} from '@mui/icons-material'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router-dom'
import { ConfirmDialog, useToast } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { CANDIDATE_STATUSES, candidateApi, candidateEmployeeApi, type CandidateStatus } from '../api'
import { readMandatory, stageLabel, streamErrorText } from '../analysis'
import { useIntakeStream } from '../useIntakeStream'
import { RESUME_ACCEPT, directionLabel, errorMessage, formatSalaryRange, isResumeFile, reasonLabel, sourceLabel, statusLabel } from '../utils'
import { AIEvaluationPanel } from './AIEvaluationPanel'
import { AnalysisStateChip } from './AnalysisStateChip'
import { CandidateFormDialog } from './CandidateFormDialog'
import { CandidateStatusChip } from './CandidateStatusChip'
import { CandidateTimeline } from './CandidateTimeline'
import { ExamTab } from './ExamTab'
import { InterviewPanel } from './InterviewPanel'
import { OfferTab } from './OfferTab'
import { PoolEditDialog } from './PoolEditDialog'
import { RecommendDialog } from './RecommendDialog'
import { MandatoryBadge } from './MandatoryBadge'
import { RejectDialog } from './RejectDialog'
import { ResumeDetailPanel } from './ResumeDetailPanel'
import { StabilityPanel } from './StabilityPanel'
import { ToPoolDialog } from './ToPoolDialog'

type TabKey = 'interviews' | 'stability' | 'ai' | 'resume' | 'exam' | 'offer'

interface CandidateDetailDrawerProps {
  candidateId: number | null
  onClose: () => void
  initialTab?: TabKey // the tab the record opens on; the interviews, as in rims
}

// A candidate whose analysis is running is read again this often until it ends.
export const ANALYSIS_POLL_MS = 4000

// Moving into or out of these asks first: onboarding starts a process, and leaving "rejected" drops the rejection.
function confirmKind(from: CandidateStatus, to: CandidateStatus): 'toOnboarded' | 'fromOnboarded' | 'fromRejected' | null {
  if (to === '已入职') return 'toOnboarded'
  if (from === '已入职') return 'fromOnboarded'
  if (from === '淘汰') return 'fromRejected'
  return null
}

// A candidate's whole record: who they are, their stage (with quick moves), the stability assessment, the resume
// and the follow-up timeline.
export function CandidateDetailDrawer({ candidateId, onClose, initialTab = 'interviews' }: CandidateDetailDrawerProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canEdit = useAuthStore((s) => s.hasPermission('recruit:edit'))
  const [tab, setTab] = useState<TabKey>(initialTab)
  // Another candidate (or the same one opened again) starts on the tab it was asked to open on.
  useEffect(() => setTab(initialTab), [candidateId, initialTab])
  const canOffer = useAuthStore((s) => s.hasPermission('recruit:offer'))
  const [dialog, setDialog] = useState<'edit' | 'toPool' | 'recommend' | 'reject' | 'poolEdit' | null>(null)
  const [pending, setPending] = useState<CandidateStatus | null>(null)
  const [unlinking, setUnlinking] = useState(false)
  const canCreateEmployee = useAuthStore((s) => s.hasPermission('employee:create'))
  const navigate = useNavigate()

  const { data, isLoading, isFetching } = useQuery({
    queryKey: ['candidates', 'detail', candidateId],
    queryFn: () => candidateApi.get(candidateId!),
    enabled: candidateId != null,
    refetchInterval: (q) => (q.state.data?.data?.analysis_status === 'analyzing' ? ANALYSIS_POLL_MS : false),
  })
  const c = data?.success === true && data.data && typeof data.data === 'object' ? data.data : undefined
  const { state: reupload, run: runReupload, reset: resetReupload } = useIntakeStream()

  const refreshAll = () => {
    for (const key of ['candidates', 'jobs', 'project-teams', 'candidate-timeline', 'interviews']) queryClient.invalidateQueries({ queryKey: [key] })
  }

  const changeStatus = useMutation({
    mutationFn: async (input: { status: CandidateStatus; reason?: string; note?: string; alsoToPool?: boolean }) => {
      await candidateApi.changeStatus(candidateId!, { status: input.status, reason: input.reason, note: input.note })
      if (input.alsoToPool) {
        try {
          await candidateApi.toPool(candidateId!, { reason: '暂无合适岗位', direction: '', tags: [], note: input.note ?? '' })
        } catch (err) {
          toast.error(`${t('recruit.toast.rejectedButPoolFailed')}${errorMessage(t, err, '')}`)
        }
      }
    },
    onSuccess: (_, input) => {
      setDialog(null)
      setPending(null)
      refreshAll()
      toast.success(t('recruit.toast.statusSuccess', { status: statusLabel(t, input.status) }))
    },
    onError: (err) => {
      setPending(null)
      toast.error(errorMessage(t, err, t('recruit.toast.statusFailed')))
    },
  })

  const reanalyze = useMutation({
    mutationFn: () => candidateApi.reanalyze(candidateId!),
    onSuccess: () => refreshAll(),
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.intake.eval.reanalyzeFailed'))),
  })

  const download = useMutation({
    mutationFn: () => candidateApi.downloadResume(candidateId!, c?.resume_file_name ?? null),
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.intake.resume.downloadFailed'))),
  })

  // The employee record made from this candidate (only a 待入职 or 已入职 candidate can have one).
  const hasEmployeeStage = c?.current_status === '待入职' || c?.current_status === '已入职'
  const { data: linkData } = useQuery({
    queryKey: ['candidates', 'employee-link', candidateId],
    queryFn: () => candidateEmployeeApi.link(candidateId!),
    enabled: candidateId != null && hasEmployeeStage,
  })
  const link = linkData?.success === true ? linkData.data : undefined
  const unlink = useMutation({
    mutationFn: () => candidateEmployeeApi.unlink(candidateId!),
    onSuccess: () => {
      toast.success(t('recruit.toast.employeeUnlinked'))
      setUnlinking(false)
      refreshAll()
    },
    onError: (err) => toast.error(errorMessage(t, err, t('recruit.toast.employeeUnlinkFailed'))),
  })

  const pickReupload = async (file: File | null) => {
    if (!file) return
    if (!isResumeFile(file.name)) return toast.error(t('recruit.intake.message.fileTypeHint'))
    const end = await runReupload((onEvent, signal) => candidateApi.reuploadStream(candidateId!, file, onEvent, signal))
    if (!end.failed) refreshAll()
  }

  const requestStatus = (to: CandidateStatus) => {
    if (!c || to === c.current_status) return
    if (to === '淘汰') return setDialog('reject')
    if (confirmKind(c.current_status, to)) return setPending(to)
    changeStatus.mutate({ status: to })
  }

  const kind = c && pending ? confirmKind(c.current_status, pending) : null
  const inPool = c?.candidate_scope === 'pool'
  const poolBlocked = c?.current_status === '待入职' || c?.current_status === '已入职'
  const salary = c ? formatSalaryRange(c.job_salary_min, c.job_salary_max) : ''

  return (
    <Drawer anchor="right" open={candidateId != null} onClose={onClose} slotProps={{ paper: { sx: { width: 'min(1180px, 96vw)' } } }}>
      {isLoading || !c ? (
        <Box sx={{ p: 4, display: 'flex', justifyContent: 'center' }}><CircularProgress /></Box>
      ) : (
        <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%', minHeight: 0 }} role="dialog" aria-label={t('recruit.drawer.title', { name: c.name })}>
          <Box sx={{ px: 3, py: 2, display: 'flex', flexDirection: 'column', gap: 1.5, flexShrink: 0, bgcolor: 'grey.50', borderBottom: '1px solid', borderColor: 'divider' }}>
            <Box sx={{ display: 'flex', alignItems: 'flex-start', gap: 2 }}>
              <Box sx={{ flex: 1, minWidth: 0 }}>
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
                  <Typography variant="h5">{c.name}</Typography>
                  <CandidateStatusChip candidate={c} />
                  {inPool && <Chip size="small" color="warning" variant="outlined" label={t('recruit.label.pool')} />}
                  {c.project_team_name && <Chip size="small" color="secondary" variant="outlined" label={c.project_team_name} />}
                  {c.job_title && <Chip size="small" variant="outlined" label={c.job_title} />}
                  <AnalysisStateChip
                    status={c.analysis_status}
                    score={c.ai_match_score}
                    startedAt={c.analysis_started_at}
                    error={c.analysis_error}
                    onRetry={canEdit ? () => reanalyze.mutate() : undefined}
                    retrying={reanalyze.isPending}
                  />
                  <MandatoryBadge mandatory={readMandatory(c.ai_mandatory_check)} />
                </Box>
                <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
                  {[
                    c.phone,
                    c.base_city,
                    c.years_of_experience != null && t('recruit.label.yearsOfExperience', { count: c.years_of_experience }),
                    c.age != null && t('recruit.label.age', { count: c.age }),
                    c.expected_salary && t('recruit.label.expectedSalary', { salary: c.expected_salary }),
                    salary && t('recruit.label.jobSalary', { salary }),
                    c.email,
                    c.source && sourceLabel(t, c.source),
                  ].filter(Boolean).join(' · ')}
                </Typography>
                {c.current_status === '淘汰' && c.rejection_reason && (
                  <Typography variant="body2" color="error" sx={{ mt: 0.5 }}>
                    {t('recruit.label.rejectionReason', { reason: reasonLabel(t, c.rejection_reason) })}
                    {c.rejection_note ? ` · ${c.rejection_note}` : ''}
                    {c.rejected_by_name ? ` (${c.rejected_by_name})` : ''}
                  </Typography>
                )}
                {inPool && (
                  <Typography variant="body2" color="warning.main" sx={{ mt: 0.5 }}>
                    {[
                      c.reserve_reason && reasonLabel(t, c.reserve_reason),
                      c.reserve_direction && directionLabel(t, c.reserve_direction),
                      c.reserved_by_name && t('recruit.label.reservedBy', { name: c.reserved_by_name }),
                    ].filter(Boolean).join(' · ')}
                  </Typography>
                )}
                {inPool && Array.isArray(c.reserve_tags) && c.reserve_tags.length > 0 && (
                  <Box sx={{ display: 'flex', gap: 0.5, flexWrap: 'wrap', mt: 0.5 }}>
                    {c.reserve_tags.map((tag) => <Chip key={tag} size="small" variant="outlined" label={tag} />)}
                  </Box>
                )}
                {inPool && c.reserve_note && (
                  <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5, whiteSpace: 'pre-wrap' }}>{t('recruit.pool.noteLine', { note: c.reserve_note })}</Typography>
                )}
              </Box>
            <IconButton size="small" onClick={onClose} aria-label={t('common.action.close')}><CloseIcon /></IconButton>
            </Box>
            <Box sx={{ display: 'flex', gap: 1, flexWrap: 'wrap', alignItems: 'center' }}>
              {link?.linked && (
                <Chip
                  size="small"
                  color="success"
                  icon={<BadgeIcon />}
                  label={link.employee ? t('recruit.label.employeeRecord', { no: link.employee.employee_no }) : t('recruit.label.employeeRecordUnknown')}
                  onClick={link.employee ? () => navigate(`/employees?view=${link.employee!.id}`) : undefined}
                  onDelete={canEdit ? () => setUnlinking(true) : undefined}
                  deleteIcon={<LinkOffIcon aria-label={t('recruit.action.unlinkEmployee')} />}
                />
              )}
              {canEdit && canCreateEmployee && link?.eligible && (
                <Button size="small" variant="outlined" startIcon={<PersonAddIcon />} onClick={() => navigate(`/employees?from_candidate=${candidateId}`)}>
                  {t('recruit.action.createEmployee')}
                </Button>
              )}
              {canEdit && !inPool && (
                // someone waiting to join or already joined cannot go to the pool (the server refuses as well)
                <Tooltip title={poolBlocked ? t('recruit.message.poolStatusBlocked') : ''}>
                  <span>
                    <Button size="small" variant="outlined" startIcon={<StarIcon />} disabled={poolBlocked} onClick={() => setDialog('toPool')}>{t('recruit.action.toPool')}</Button>
                  </span>
                </Tooltip>
              )}
              {canEdit && (c.current_status === '淘汰' || inPool) && (
                <Button size="small" variant="outlined" color="warning" startIcon={<RecycleIcon />} onClick={() => setDialog('recommend')}>
                  {t(inPool ? 'recruit.action.activate' : 'recruit.action.recommend')}
                </Button>
              )}
              {canEdit && (
                <Button size="small" startIcon={<EditIcon />} onClick={() => setDialog('edit')}>{t('recruit.action.editInfo')}</Button>
              )}
              {canEdit && inPool && (
                <Button size="small" variant="outlined" startIcon={<EditIcon />} onClick={() => setDialog('poolEdit')}>{t('recruit.pool.edit.action')}</Button>
              )}
              {canEdit && c.analysis_status === 'done' && (
                <Button size="small" startIcon={<ReanalyzeIcon />} disabled={reanalyze.isPending} onClick={() => reanalyze.mutate()}>{t('recruit.intake.eval.reanalyze')}</Button>
              )}
              {canEdit && (
                <Button component="label" size="small" startIcon={<UploadIcon />} disabled={reupload.busy}>
                  {t('recruit.intake.resume.reupload')}
                  <input type="file" hidden accept={RESUME_ACCEPT} aria-label={t('recruit.intake.resume.reuploadInput')} onChange={(e) => { const f = e.target.files?.[0] ?? null; e.target.value = ''; void pickReupload(f) }} />
                </Button>
              )}
              {c.has_resume_file && (
                <Button size="small" startIcon={<DownloadIcon />} disabled={download.isPending} onClick={() => download.mutate()}>{t('recruit.intake.resume.download')}</Button>
              )}
              <Button size="small" startIcon={<RefreshIcon />} disabled={isFetching} onClick={refreshAll}>{t('common.action.refresh')}</Button>
            </Box>
          </Box>
          {reupload.stage && (
            <Alert
              sx={{ mx: 3, mt: 1.5, flexShrink: 0 }}
              severity={reupload.failed ? 'error' : reupload.finished ? 'success' : 'info'}
              icon={reupload.busy ? <CircularProgress size={16} /> : undefined}
              action={!reupload.busy && <Button color="inherit" size="small" onClick={resetReupload}>{t('common.action.close')}</Button>}
            >
              {reupload.failed ? streamErrorText(t, reupload) : stageLabel(t, 'reupload', reupload)}
            </Alert>
          )}

          <Box sx={{ flex: 1, minHeight: 0, display: 'flex' }}>
            <Box sx={{ flex: 1, minWidth: 0, overflow: 'auto', p: 3, display: 'flex', flexDirection: 'column', gap: 2 }}>
              {canEdit && (
                <Box sx={{ px: 1.5, py: 1.25, border: '1px solid', borderColor: 'divider', borderRadius: '12px' }}>
                  <Typography variant="caption" color="text.secondary">{t('recruit.label.quickMove')}</Typography>
                  <Box sx={{ display: 'flex', gap: 1, flexWrap: 'wrap', mt: 0.5 }}>
                    {CANDIDATE_STATUSES.map((s) => (
                      <Chip
                        key={s}
                        label={statusLabel(t, s)}
                        clickable={s !== c.current_status}
                        disabled={s === c.current_status || changeStatus.isPending}
                        color={s === c.current_status ? 'primary' : s === '淘汰' ? 'error' : 'default'}
                        variant={s === c.current_status ? 'filled' : 'outlined'}
                        onClick={() => requestStatus(s)}
                      />
                    ))}
                  </Box>
                </Box>
              )}

              <Tabs value={tab} onChange={(_, v: TabKey) => setTab(v)} sx={{ borderBottom: '1px solid', borderColor: 'divider' }}>
                <Tab value="interviews" label={t('recruit.drawer.interviews')} />
                <Tab value="stability" label={t('recruit.drawer.stability')} />
                <Tab value="ai" label={t('recruit.drawer.ai')} />
                <Tab value="resume" label={t('recruit.drawer.resume')} />
                <Tab value="exam" label={t('recruit.drawer.exam')} />
                <Tab value="offer" label={t('recruit.drawer.offer')} />
              </Tabs>
              {tab === 'interviews' && <InterviewPanel candidate={c} canEdit={canEdit} />}
              {tab === 'stability' && <StabilityPanel candidate={c} canEdit={canEdit} />}
              {tab === 'ai' && <AIEvaluationPanel candidate={c} canEdit={canEdit} onChanged={refreshAll} />}
              {tab === 'resume' && <ResumeDetailPanel candidate={c} canEdit={canEdit} onChanged={refreshAll} />}
              {tab === 'exam' && <ExamTab candidate={c} canEdit={canEdit} />}
              {tab === 'offer' && <OfferTab candidate={c} canOffer={canOffer} />}
            </Box>
            <Box sx={{ width: 360, flexShrink: 0, display: { xs: 'none', lg: 'block' }, minHeight: 0, bgcolor: 'grey.50', borderLeft: '1px solid', borderColor: 'divider' }}>
              <CandidateTimeline candidateId={c.id} canEdit={canEdit} />
            </Box>
          </Box>

          {dialog === 'edit' && <CandidateFormDialog candidate={c} onClose={() => setDialog(null)} />}
          {dialog === 'toPool' && <ToPoolDialog candidate={c} onClose={() => setDialog(null)} />}
          {dialog === 'recommend' && <RecommendDialog candidate={c} onClose={() => setDialog(null)} />}
          {dialog === 'poolEdit' && <PoolEditDialog candidate={c} onClose={() => setDialog(null)} />}
          {dialog === 'reject' && (
            <RejectDialog
              busy={changeStatus.isPending}
              onClose={() => setDialog(null)}
              onConfirm={(reason, note, alsoToPool) => changeStatus.mutate({ status: '淘汰', reason, note, alsoToPool })}
            />
          )}
          <ConfirmDialog
            open={unlinking}
            title={t('recruit.dialog.unlinkEmployee')}
            message={t('recruit.dialog.unlinkEmployeeConfirm')}
            confirmText={t('recruit.action.unlinkEmployee')}
            confirmColor="error"
            loading={unlink.isPending}
            onConfirm={() => unlink.mutate()}
            onCancel={() => setUnlinking(false)}
          />
          <ConfirmDialog
            open={!!pending && !!kind}
            title={kind ? t(`recruit.dialog.confirmMove.${kind}.title`, { status: pending ? statusLabel(t, pending) : '' }) : ''}
            message={kind ? t(`recruit.dialog.confirmMove.${kind}.message`, { name: c.name, from: statusLabel(t, c.current_status), status: pending ? statusLabel(t, pending) : '' }) : ''}
            confirmText={t('recruit.action.confirmChange')}
            confirmColor="error"
            loading={changeStatus.isPending}
            onConfirm={() => pending && changeStatus.mutate({ status: pending })}
            onCancel={() => setPending(null)}
          />
        </Box>
      )}
    </Drawer>
  )
}
