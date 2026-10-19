import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import dayjs from 'dayjs'
import { Alert, Autocomplete, Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, Radio, RadioGroup, TextField, Typography } from '@mui/material'
import { useToast } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { apiErrorMessage } from '@/utils/apiError'
import { dateOnly, formatDate } from '@/utils/date'
import { projectApi, type ProjectOption } from '@/modules/project/api'
import { allocationApi, type ProjectAssignment } from '../api'

type Mode = 'leave' | 'transfer' | 'withdraw'

interface Props {
  assignment: ProjectAssignment | null // open while there is one
  projectName?: string // when the assignment does not carry its project
  onClose: () => void
  onDone: () => void
}

// One way out of an assignment, three meanings, told apart by what the person picks:
//  - it ended: the person really worked on it; the leave date is recorded and past months stay;
//  - they moved on to another project: it ends the day before and the new one starts on the date, in one step;
//  - it was a mistake: it is withdrawn, counted for no month at all, and kept on record with who and why.
// What the user may not do is not shown: someone without the right to withdraw sees no "mistake" choice.
export function RemoveAssignmentDialog({ assignment, projectName, onClose, onDone }: Props) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canLeave = useAuthStore((s) => s.hasPermission('allocation:edit'))
  const canWithdraw = useAuthStore((s) => s.hasPermission('allocation:withdraw'))
  const modes: Mode[] = [...(canLeave ? (['leave', 'transfer'] as const) : []), ...(canWithdraw ? (['withdraw'] as const) : [])]

  const [chosen, setChosen] = useState<Mode>('leave')
  const [leaveDate, setLeaveDate] = useState('')
  const [reason, setReason] = useState('')
  const [target, setTarget] = useState<ProjectOption | null>(null)
  const [transferPct, setTransferPct] = useState('')
  const [transferRole, setTransferRole] = useState('')
  const id = assignment?.id
  const ownPct = assignment?.allocation_pct
  useEffect(() => {
    setChosen('leave')
    setLeaveDate(dayjs().format('YYYY-MM-DD'))
    setReason('')
    setTarget(null)
    setTransferPct(ownPct === undefined ? '' : String(ownPct))
    setTransferRole('')
  }, [id, ownPct])
  const mode: Mode = modes.includes(chosen) ? chosen : modes[0]

  // Projects to move to: any that is not over (the one it is on is left out).
  const { data: projectData } = useQuery({
    queryKey: ['projects', 'options', 'transfer'],
    queryFn: () => projectApi.options({ limit: 5000 }),
    enabled: !!assignment && mode === 'transfer',
  })
  const targets = (projectData?.success ? projectData.data : []).filter(
    (p) => p.id !== assignment?.project_id && p.status !== 'completed' && p.status !== 'cancelled',
  )

  const refresh = () => {
    queryClient.invalidateQueries({ queryKey: ['allocations'] })
    queryClient.invalidateQueries({ queryKey: ['projects'] })
  }
  const leaveMutation = useMutation({
    mutationFn: () => allocationApi.leaveProject(assignment!.id, { leave_date: leaveDate, reason: reason.trim() || undefined }),
    onSuccess: () => {
      toast.success(t('allocation.toast.leaveSuccess'))
      refresh()
      onDone()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('allocation.toast.leaveFailed'))),
  })
  const pctNumber = Number(transferPct)
  const pctOk = Number.isInteger(pctNumber) && pctNumber >= 1 && pctNumber <= (assignment?.allocation_pct ?? 0)
  const transferMutation = useMutation({
    mutationFn: () => allocationApi.transferAssignment(assignment!.id, {
      target_project_id: target!.id,
      effective_date: leaveDate,
      allocation_pct: pctNumber === assignment!.allocation_pct ? undefined : pctNumber,
      role: transferRole.trim() || undefined,
    }),
    onSuccess: () => {
      toast.success(t('allocation.remove.transferSuccess'))
      refresh()
      onDone()
    },
    onError: (e: unknown) => {
      // The server says which earlier, ended assignment the new period clashes with; say it in the user's language.
      const details = (e as { response?: { data?: { error?: { details?: Record<string, string> } } } })?.response?.data?.error?.details
      if (details?.reason === 'overlaps_ended_assignment') {
        toast.error(t('allocation.remove.overlapsEnded', { project: details.project, from: formatDate(details.join_date), to: formatDate(details.end_date) }))
      } else {
        toast.error(apiErrorMessage(e, t('allocation.remove.transferFailed')))
      }
    },
  })
  const withdrawMutation = useMutation({
    mutationFn: () => allocationApi.withdrawAssignment(assignment!.id, reason.trim()),
    onSuccess: (res) => {
      toast.success(t('allocation.remove.withdrawSuccess'))
      if (res.success && res.data.rebalance_needed) toast.warning(t('allocation.remove.rebalanceNeeded'))
      refresh()
      onDone()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('allocation.remove.withdrawFailed'))),
  })

  if (!assignment || modes.length === 0) return null
  const joinDay = dateOnly(assignment.join_date)
  const busy = leaveMutation.isPending || withdrawMutation.isPending || transferMutation.isPending
  const confirmDisabled = busy || (mode === 'leave' ? !leaveDate : mode === 'transfer' ? !leaveDate || !target || !pctOk : !reason.trim())
  const nextDay = joinDay ? dayjs(joinDay).add(1, 'day').format('YYYY-MM-DD') : undefined // the old one must have covered a day
  const keepPct = (assignment?.allocation_pct ?? 0) - (pctOk ? pctNumber : 0)

  return (
    <Dialog open onClose={onClose} maxWidth="sm" fullWidth>
      <DialogTitle>{t('allocation.remove.title')}</DialogTitle>
      <DialogContent>
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Alert severity="info">
            {t('allocation.dialog.employee', { name: assignment.employee?.name })}<br />
            {t('allocation.dialog.project')}：<strong>{projectName ?? assignment.project?.name}</strong><br />
            {t('allocation.dialog.currentAllocation', { pct: assignment.allocation_pct })}
          </Alert>

          {modes.length > 1 && (
            <RadioGroup value={mode} onChange={(e) => setChosen(e.target.value as Mode)}>
              {canLeave && (
                <FormControlLabel
                  value="leave"
                  control={<Radio />}
                  label={<Box><Typography>{t('allocation.remove.modeLeave')}</Typography><Typography variant="caption" color="text.secondary">{t('allocation.remove.modeLeaveHint')}</Typography></Box>}
                  sx={{ alignItems: 'flex-start', mb: 1 }}
                />
              )}
              {canLeave && (
                <FormControlLabel
                  value="transfer"
                  control={<Radio />}
                  label={<Box><Typography>{t('allocation.remove.modeTransfer')}</Typography><Typography variant="caption" color="text.secondary">{t('allocation.remove.modeTransferHint')}</Typography></Box>}
                  sx={{ alignItems: 'flex-start', mb: 1 }}
                />
              )}
              {canWithdraw && (
                <FormControlLabel
                  value="withdraw"
                  control={<Radio />}
                  label={<Box><Typography>{t('allocation.remove.modeWithdraw')}</Typography><Typography variant="caption" color="text.secondary">{t('allocation.remove.modeWithdrawHint')}</Typography></Box>}
                  sx={{ alignItems: 'flex-start' }}
                />
              )}
            </RadioGroup>
          )}

          {mode === 'leave' ? (
            <>
              <TextField
                label={t('allocation.dialog.leaveDate')}
                required
                type="date"
                value={leaveDate}
                onChange={(e) => setLeaveDate(e.target.value)}
                fullWidth
                helperText={canWithdraw && leaveDate && leaveDate === joinDay ? t('allocation.remove.sameDayHint') : undefined}
                slotProps={{ inputLabel: { shrink: true }, htmlInput: { min: joinDay || undefined } }}
              />
              <TextField label={t('allocation.dialog.leaveReason')} multiline rows={2} value={reason} onChange={(e) => setReason(e.target.value)} fullWidth />
            </>
          ) : mode === 'transfer' ? (
            <>
              <Autocomplete
                options={targets}
                value={target}
                onChange={(_, v) => setTarget(v)}
                getOptionLabel={(p) => p.name}
                isOptionEqualToValue={(a, b) => a.id === b.id}
                noOptionsText={t('allocation.remove.noTargets')}
                renderInput={(params) => <TextField {...params} required label={t('allocation.remove.transferTarget')} autoFocus />}
              />
              <TextField
                label={t('allocation.remove.transferDate')}
                required
                type="date"
                value={leaveDate}
                onChange={(e) => setLeaveDate(e.target.value)}
                fullWidth
                helperText={leaveDate ? t('allocation.remove.transferLastDay', { day: dayjs(leaveDate).subtract(1, 'day').format('YYYY-MM-DD') }) : undefined}
                slotProps={{ inputLabel: { shrink: true }, htmlInput: { min: nextDay } }}
              />
              <TextField
                label={t('allocation.remove.transferPct')}
                required
                type="number"
                value={transferPct}
                onChange={(e) => setTransferPct(e.target.value)}
                fullWidth
                error={transferPct !== '' && !pctOk}
                helperText={pctOk && keepPct > 0 ? t('allocation.remove.transferKeepHint', { keep: keepPct }) : t('allocation.remove.transferPctHint', { max: assignment.allocation_pct })}
                slotProps={{ htmlInput: { min: 1, max: assignment.allocation_pct, step: 1 } }}
              />
              <TextField
                label={t('allocation.remove.transferRole')}
                value={transferRole}
                onChange={(e) => setTransferRole(e.target.value)}
                fullWidth
                placeholder={assignment.role}
              />
            </>
          ) : (
            <>
              <Alert severity="warning">{t('allocation.remove.withdrawNote')}</Alert>
              <TextField
                autoFocus required multiline rows={2} fullWidth label={t('allocation.remove.withdrawReason')}
                value={reason} onChange={(e) => setReason(e.target.value)} slotProps={{ htmlInput: { maxLength: 500 } }}
              />
            </>
          )}
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>{t('common.action.cancel')}</Button>
        <Button
          variant="contained"
          color={mode === 'transfer' ? 'primary' : 'error'}
          disabled={confirmDisabled}
          onClick={() => (mode === 'leave' ? leaveMutation.mutate() : mode === 'transfer' ? transferMutation.mutate() : withdrawMutation.mutate())}
        >
          {mode === 'leave' ? t('allocation.dialog.confirmLeave') : mode === 'transfer' ? t('allocation.remove.confirmTransfer') : t('allocation.remove.confirmWithdraw')}
        </Button>
      </DialogActions>
    </Dialog>
  )
}
