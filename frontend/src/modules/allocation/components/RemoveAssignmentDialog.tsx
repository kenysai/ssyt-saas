import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import dayjs from 'dayjs'
import { Alert, Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, Radio, RadioGroup, TextField, Typography } from '@mui/material'
import { useToast } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { apiErrorMessage } from '@/utils/password'
import { dateOnly } from '@/utils/date'
import { allocationApi, type ProjectAssignment } from '../api'

type Mode = 'leave' | 'withdraw'

interface Props {
  assignment: ProjectAssignment | null // open while there is one
  projectName?: string // when the assignment does not carry its project
  onClose: () => void
  onDone: () => void
}

// One way out of an assignment, two meanings, told apart by what the person picks:
//  - it ended: the person really worked on it; the leave date is recorded and past months stay;
//  - it was a mistake: it is withdrawn, counted for no month at all, and kept on record with who and why.
// What the user may not do is not shown: someone without the right to withdraw sees only "it ended".
export function RemoveAssignmentDialog({ assignment, projectName, onClose, onDone }: Props) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canLeave = useAuthStore((s) => s.hasPermission('allocation:edit'))
  const canWithdraw = useAuthStore((s) => s.hasPermission('allocation:withdraw'))
  const modes: Mode[] = [...(canLeave ? (['leave'] as const) : []), ...(canWithdraw ? (['withdraw'] as const) : [])]

  const [chosen, setChosen] = useState<Mode>('leave')
  const [leaveDate, setLeaveDate] = useState('')
  const [reason, setReason] = useState('')
  const id = assignment?.id
  useEffect(() => {
    setChosen('leave')
    setLeaveDate(dayjs().format('YYYY-MM-DD'))
    setReason('')
  }, [id])
  const mode: Mode = modes.includes(chosen) ? chosen : modes[0]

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
  const busy = leaveMutation.isPending || withdrawMutation.isPending
  const confirmDisabled = busy || (mode === 'leave' ? !leaveDate : !reason.trim())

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
              <FormControlLabel
                value="leave"
                control={<Radio />}
                label={<Box><Typography>{t('allocation.remove.modeLeave')}</Typography><Typography variant="caption" color="text.secondary">{t('allocation.remove.modeLeaveHint')}</Typography></Box>}
                sx={{ alignItems: 'flex-start', mb: 1 }}
              />
              <FormControlLabel
                value="withdraw"
                control={<Radio />}
                label={<Box><Typography>{t('allocation.remove.modeWithdraw')}</Typography><Typography variant="caption" color="text.secondary">{t('allocation.remove.modeWithdrawHint')}</Typography></Box>}
                sx={{ alignItems: 'flex-start' }}
              />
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
        <Button variant="contained" color="error" disabled={confirmDisabled} onClick={() => (mode === 'leave' ? leaveMutation.mutate() : withdrawMutation.mutate())}>
          {mode === 'leave' ? t('allocation.dialog.confirmLeave') : t('allocation.remove.confirmWithdraw')}
        </Button>
      </DialogActions>
    </Dialog>
  )
}
