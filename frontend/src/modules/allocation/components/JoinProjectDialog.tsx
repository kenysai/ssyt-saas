import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import dayjs from 'dayjs'
import { Alert, Autocomplete, Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, TextField, Typography } from '@mui/material'
import { useToast } from '@/components'
import { apiErrorMessage } from '@/utils/apiError'
import { dateOnly, formatDate } from '@/utils/date'
import { projectApi, type ProjectOption } from '@/modules/project/api'
import { allocationApi, type ProjectAssignment } from '../api'
import { ShareEditor } from './ShareEditor'
import { evenSplit, sharesValid, type ShareRow } from './shares'

interface Props {
  employee: { id: number; name: string } | null // open while there is one
  onClose: () => void
  onDone: () => void
}

// Assignments that still run on or after the join date: the new one shares the person's time with them.
function overlapping(existing: ProjectAssignment[], joinDate: string): ProjectAssignment[] {
  if (!joinDate) return []
  return existing.filter((a) => {
    const end = a.planned_leave || a.leave_date
    return !end || joinDate < dateOnly(end)
  })
}

// Puts a person on a project from a date. When they are already on other projects over those days the
// shares of all of them are set here, because the server only accepts a split that adds up to 100%.
export function JoinProjectDialog({ employee, onClose, onDone }: Props) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const employeeId = employee?.id

  const [project, setProject] = useState<ProjectOption | null>(null)
  const [role, setRole] = useState('')
  const [joinDate, setJoinDate] = useState('')
  const [shares, setShares] = useState<{ key: string; values: number[] } | null>(null)
  useEffect(() => {
    setProject(null)
    setRole('')
    setJoinDate(dayjs().format('YYYY-MM-DD'))
    setShares(null)
  }, [employeeId])

  const { data: projectData } = useQuery({
    queryKey: ['projects', 'options', 'assignable'],
    queryFn: () => projectApi.options({ limit: 500 }),
    enabled: employeeId !== undefined,
  })
  const { data: currentData } = useQuery({
    queryKey: ['allocations', 'assignments', { employee: employeeId, status: 'active' }],
    queryFn: () => allocationApi.listAssignments({ employee_id: employeeId, status: 'active', page: 1, page_size: 100 }),
    enabled: employeeId !== undefined,
  })
  const current = currentData?.success ? currentData.data.items : []
  const options = (projectData?.success ? projectData.data : []).filter(
    (p) => p.status !== 'completed' && p.status !== 'cancelled' && !current.some((a) => a.project_id === p.id),
  )

  // the new project is row 0, followed by the assignments it overlaps
  const overlap = overlapping(current, joinDate)
  const key = overlap.map((a) => a.id).join(',')
  const values = shares && shares.key === key ? shares.values : evenSplit(overlap.length + 1)
  const rows: ShareRow[] = [
    { key: 0, label: project?.name ?? t('allocation.shares.newProject'), pct: values[0] },
    ...overlap.map((a, i) => ({ key: a.id, label: a.project?.name ?? `#${a.project_id}`, pct: values[i + 1] })),
  ]

  const mutation = useMutation({
    mutationFn: () => {
      const base = { employee_id: employeeId!, project_id: project!.id, join_date: joinDate, role: role.trim() || undefined }
      return allocationApi.createAssignment(
        overlap.length === 0
          ? { ...base, allocation_pct: 100 }
          : { ...base, allocation_pct: rows[0].pct, rebalance: rows.slice(1).map((r) => ({ assignment_id: r.key, allocation_pct: r.pct })) },
      )
    },
    onSuccess: () => {
      toast.success(t('allocation.toast.joinSuccess'))
      queryClient.invalidateQueries({ queryKey: ['allocations'] })
      queryClient.invalidateQueries({ queryKey: ['employees'] })
      queryClient.invalidateQueries({ queryKey: ['projects'] })
      onDone()
    },
    onError: (e: unknown) => {
      const details = (e as { response?: { data?: { error?: { details?: Record<string, string> } } } })?.response?.data?.error?.details
      if (details?.reason === 'overlaps_ended_assignment') {
        toast.error(t('allocation.remove.overlapsEnded', { project: details.project, from: formatDate(details.join_date), to: formatDate(details.end_date) }))
      } else {
        toast.error(apiErrorMessage(e, t('allocation.toast.joinFailed')))
      }
    },
  })

  if (!employee) return null
  const sharesOk = overlap.length === 0 || sharesValid(rows)
  return (
    <Dialog open onClose={onClose} maxWidth="sm" fullWidth>
      <DialogTitle>{t('allocation.dialog.joinProject')}</DialogTitle>
      <DialogContent>
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Alert severity="info">{t('allocation.dialog.employee', { name: employee.name })}</Alert>
          <Autocomplete
            options={options}
            getOptionLabel={(p) => (p.code ? `${p.name} (${p.code})` : p.name)}
            isOptionEqualToValue={(a, b) => a.id === b.id}
            value={project}
            onChange={(_e, value) => setProject(value)}
            renderInput={(params) => <TextField {...params} label={t('allocation.dialog.project')} required />}
          />
          <TextField label={t('allocation.dialog.role')} value={role} onChange={(e) => setRole(e.target.value)} fullWidth />
          <TextField
            label={t('allocation.dialog.joinDate')}
            required
            type="date"
            value={joinDate}
            onChange={(e) => setJoinDate(e.target.value)}
            fullWidth
            slotProps={{ inputLabel: { shrink: true } }}
          />
          {overlap.length === 0 ? (
            <Typography variant="body2" color="text.secondary">{t('allocation.dialog.singleProjectHint')}</Typography>
          ) : (
            <ShareEditor rows={rows} onChange={(k, pct) => setShares({ key, values: rows.map((r) => (r.key === k ? pct : r.pct)) })} />
          )}
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>{t('common.action.cancel')}</Button>
        <Button variant="contained" onClick={() => mutation.mutate()} disabled={mutation.isPending || !project || !joinDate || !sharesOk}>
          {t('common.action.confirm')}
        </Button>
      </DialogActions>
    </Dialog>
  )
}
