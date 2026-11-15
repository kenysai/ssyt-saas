import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import dayjs from 'dayjs'
import { Alert, AutoComplete, Button, Form, Input, Modal, Radio } from 'antd'
import { useToast } from '@/components'
import { Box, Text } from '@/ui'
import { useAuthStore } from '@/store/authStore'
import { apiErrorMessage } from '@/utils/apiError'
import { dateOnly, formatDate } from '@/utils/date'
import { projectApi, type ProjectOption } from '@/modules/project/api'
import { allocationApi, type ProjectAssignment } from '../api'
import { invalidateAssignmentQueries } from '../mutations'

type Mode = 'leave' | 'transfer' | 'withdraw'

interface RemoveValues {
  leave_date: string // the day it ends ("it ended") or the day the new project takes over (a move)
  reason: string
  transfer_target: string // what the picker shows; one of the listed projects is what it can mean
  transfer_pct: string
  transfer_role: string
}

// The fields of the three ways out are spaced by the box that holds them, not by antd's own item margin.
const NO_ITEM_MARGIN = { marginBottom: 0 }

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
  // The date, the reason and the share to move live in the form; the mode above decides which of them are asked for.
  const [form] = Form.useForm<RemoveValues>()
  const leaveDate = Form.useWatch('leave_date', form) ?? ''
  const reason = Form.useWatch('reason', form) ?? ''
  const transferTarget = Form.useWatch('transfer_target', form) ?? ''
  const transferPct = Form.useWatch('transfer_pct', form) ?? ''
  const id = assignment?.id
  const ownPct = assignment?.allocation_pct
  useEffect(() => {
    setChosen('leave')
    form.setFieldsValue({
      leave_date: dayjs().format('YYYY-MM-DD'),
      reason: '',
      transfer_target: '',
      transfer_pct: ownPct === undefined ? '' : String(ownPct),
      transfer_role: '',
    })
  }, [id, ownPct, form])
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
  // one of the listed projects is what can be moved to; anything else typed is not a choice
  const target: ProjectOption | null = targets.find((p) => p.name === transferTarget) ?? null

  const refresh = () => invalidateAssignmentQueries(queryClient)
  const leaveMutation = useMutation({
    mutationFn: (values: RemoveValues) => allocationApi.leaveProject(assignment!.id, { leave_date: values.leave_date, reason: values.reason.trim() || undefined }),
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
    mutationFn: (values: RemoveValues) => {
      const pct = Number(values.transfer_pct)
      return allocationApi.transferAssignment(assignment!.id, {
        target_project_id: target!.id,
        effective_date: values.leave_date,
        allocation_pct: pct === assignment!.allocation_pct ? undefined : pct,
        role: values.transfer_role.trim() || undefined,
      })
    },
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
    mutationFn: (values: RemoveValues) => allocationApi.withdrawAssignment(assignment!.id, values.reason.trim()),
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
  // one way out of the three, sent with what the fields of that way hold
  const handleConfirm = (values: RemoveValues) => {
    // The button is there only while the chosen way is complete; a form can also be sent by Enter, which the browser
    // allows while the boxes are empty.
    if (confirmDisabled) return
    if (mode === 'leave') leaveMutation.mutate(values)
    else if (mode === 'transfer') transferMutation.mutate(values)
    else withdrawMutation.mutate(values)
  }

  return (
    <Modal
      open
      title={t('allocation.remove.title')}
      width={480}
      onCancel={onClose}
      footer={[
        <Button key="cancel" onClick={onClose}>{t('common.action.cancel')}</Button>,
        <Button
          key="ok"
          type="primary"
          danger={mode !== 'transfer'}
          disabled={confirmDisabled}
          onClick={() => form.submit()}
        >
          {mode === 'leave' ? t('allocation.dialog.confirmLeave') : mode === 'transfer' ? t('allocation.remove.confirmTransfer') : t('allocation.remove.confirmWithdraw')}
        </Button>,
      ]}
    >
      <Form
        form={form}
        layout="vertical"
        onFinish={handleConfirm}
        initialValues={{
          leave_date: dayjs().format('YYYY-MM-DD'),
          reason: '',
          transfer_target: '',
          transfer_pct: ownPct === undefined ? '' : String(ownPct),
          transfer_role: '',
        }}
      >
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
        <Alert
          type="info"
          showIcon
          title={
            <>
              {t('allocation.dialog.employee', { name: assignment.employee?.name })}<br />
              {t('allocation.dialog.project')}：<strong>{projectName ?? assignment.project?.name}</strong><br />
              {t('allocation.dialog.currentAllocation', { pct: assignment.allocation_pct })}
            </>
          }
        />

        {modes.length > 1 && (
          <Radio.Group value={mode} onChange={(e) => setChosen(e.target.value as Mode)} style={{ display: 'flex', flexDirection: 'column' }}>
            {canLeave && (
              <Radio value="leave" style={{ alignItems: 'flex-start', marginBottom: 8 }}>
                <Box>
                  <Text>{t('allocation.remove.modeLeave')}</Text>
                  <Text variant="caption" color="text.secondary">{t('allocation.remove.modeLeaveHint')}</Text>
                </Box>
              </Radio>
            )}
            {canLeave && (
              <Radio value="transfer" style={{ alignItems: 'flex-start', marginBottom: 8 }}>
                <Box>
                  <Text>{t('allocation.remove.modeTransfer')}</Text>
                  <Text variant="caption" color="text.secondary">{t('allocation.remove.modeTransferHint')}</Text>
                </Box>
              </Radio>
            )}
            {canWithdraw && (
              <Radio value="withdraw" style={{ alignItems: 'flex-start' }}>
                <Box>
                  <Text>{t('allocation.remove.modeWithdraw')}</Text>
                  <Text variant="caption" color="text.secondary">{t('allocation.remove.modeWithdrawHint')}</Text>
                </Box>
              </Radio>
            )}
          </Radio.Group>
        )}

        {mode === 'leave' ? (
          <>
            <Form.Item
              name="leave_date"
              label={t('allocation.dialog.leaveDate')}
              required
              style={NO_ITEM_MARGIN}
              extra={canWithdraw && leaveDate && leaveDate === joinDay ? t('allocation.remove.sameDayHint') : undefined}
            >
              <Input type="date" min={joinDay || undefined} />
            </Form.Item>
            <Form.Item name="reason" label={t('allocation.dialog.leaveReason')} style={NO_ITEM_MARGIN}>
              <Input.TextArea autoSize={{ minRows: 2, maxRows: 2 }} />
            </Form.Item>
          </>
        ) : mode === 'transfer' ? (
          <>
            <Form.Item name="transfer_target" label={t('allocation.remove.transferTarget')} required style={NO_ITEM_MARGIN}>
              <AutoComplete
                options={targets.map((p) => ({ value: p.name }))}
                notFoundContent={t('allocation.remove.noTargets')}
                autoFocus
              />
            </Form.Item>
            <Form.Item
              name="leave_date"
              label={t('allocation.remove.transferDate')}
              required
              style={NO_ITEM_MARGIN}
              extra={leaveDate ? t('allocation.remove.transferLastDay', { day: dayjs(leaveDate).subtract(1, 'day').format('YYYY-MM-DD') }) : undefined}
            >
              <Input type="date" min={nextDay} />
            </Form.Item>
            <Form.Item
              name="transfer_pct"
              label={t('allocation.remove.transferPct')}
              required
              validateStatus={transferPct !== '' && !pctOk ? 'error' : undefined}
              style={NO_ITEM_MARGIN}
              extra={pctOk && keepPct > 0 ? t('allocation.remove.transferKeepHint', { keep: keepPct }) : t('allocation.remove.transferPctHint', { max: assignment.allocation_pct })}
            >
              <Input type="number" min={1} max={assignment.allocation_pct} step={1} />
            </Form.Item>
            <Form.Item name="transfer_role" label={t('allocation.remove.transferRole')} style={NO_ITEM_MARGIN}>
              <Input placeholder={assignment.role} />
            </Form.Item>
          </>
        ) : (
          <>
            <Alert type="warning" showIcon title={t('allocation.remove.withdrawNote')} />
            <Form.Item name="reason" label={t('allocation.remove.withdrawReason')} required style={NO_ITEM_MARGIN}>
              <Input.TextArea autoSize={{ minRows: 2, maxRows: 2 }} maxLength={500} autoFocus />
            </Form.Item>
          </>
        )}
        </Box>
      </Form>
    </Modal>
  )
}
