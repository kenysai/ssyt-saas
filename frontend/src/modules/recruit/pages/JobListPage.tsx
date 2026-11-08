import { useEffect, useState } from 'react'
import { Alert, Box, Button, Chip, FormControl, IconButton, InputLabel, MenuItem, Select, Tooltip, Typography } from '@mui/material'
import { Add as AddIcon, Delete as DeleteIcon, Edit as EditIcon, PersonSearch as FindIcon, Refresh as RefreshIcon } from '@mui/icons-material'
import type { ColumnDef } from '@/components/table/types'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router-dom'
import { ConfirmDialog, DataTable, ListPageShell, useToast } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { JOB_STATUSES, jobApi, teamApi, type Job, type ProjectTeam } from '../api'
import { FindFromPoolDialog } from '../components/FindFromPoolDialog'
import { JobFormDialog } from '../components/JobFormDialog'
import { LoadErrorAlert } from '../components/LoadErrorAlert'
import { errorMessage, formatSalaryRange, isBrokenResponse, jobStatusLabel, listOf } from '../utils'

export function JobListPage() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canManage = useAuthStore((s) => s.hasPermission('recruit:manage-jobs'))
  const canEdit = useAuthStore((s) => s.hasPermission('recruit:edit'))
  const [filter, setFilter] = useState({ teamId: '', status: '' })
  const [editing, setEditing] = useState<Job | 'new' | null>(null)
  const [deleting, setDeleting] = useState<Job | null>(null)
  const [finding, setFinding] = useState<Job | null>(null)
  const [searchParams, setSearchParams] = useSearchParams()
  const [prefillJob, setPrefillJob] = useState<{ teamId?: number; title?: string } | null>(null)

  const { data, isLoading, isError } = useQuery({
    queryKey: ['jobs', filter],
    queryFn: () => jobApi.list({ project_team_id: filter.teamId ? Number(filter.teamId) : undefined, status: filter.status }),
  })
  const { data: teamsRes } = useQuery({ queryKey: ['project-teams'], queryFn: teamApi.list })
  const jobs = listOf<Job>(data)
  const teams = listOf<ProjectTeam>(teamsRes)
  const loadFailed = isError || isBrokenResponse(data, 'list')
  // "no team" is only told when the server did answer with an empty list
  const noTeams = teamsRes !== undefined && !isBrokenResponse(teamsRes, 'list') && teams.length === 0

  useEffect(() => {
    const newJobParam = searchParams.get('new_job')
    if (!newJobParam || teams.length === 0) return
    const projectIdParam = Number(searchParams.get('project_id')) || null
    const titleParam = searchParams.get('title') || ''
    const matchedTeam = projectIdParam ? teams.find((tm) => tm.project_id === projectIdParam) : undefined
    setPrefillJob({ teamId: matchedTeam?.id ?? teams[0]?.id, title: titleParam })
    setEditing('new')
    setSearchParams({}, { replace: true })
  }, [searchParams, teams, setSearchParams])

  const remove = useMutation({
    mutationFn: (id: number) => jobApi.remove(id),
    onSuccess: () => {
      for (const key of ['jobs', 'project-teams']) queryClient.invalidateQueries({ queryKey: [key] })
      setDeleting(null)
      toast.success(t('recruit.toast.jobDeleted'))
    },
    onError: (err) => {
      setDeleting(null)
      toast.error(errorMessage(t, err, t('recruit.toast.deleteFailed')))
    },
  })

  const startNew = () => {
    if (teams.length === 0) return toast.warning(t('recruit.message.noTeamsToast'))
    setEditing('new')
  }

  const columns: ColumnDef<Job>[] = [
    {
      field: 'title',
      headerName: t('recruit.column.jobTitle'),
      flex: 1,
      minWidth: 200,
      renderCell: ({ row }) => (
        <Box sx={{ minWidth: 0, lineHeight: 1.4 }}>
          <Typography variant="body2" noWrap sx={{ fontWeight: 600 }}>{row.title}</Typography>
          <Typography variant="caption" color="text.secondary" noWrap component="div">{row.department}</Typography>
        </Box>
      ),
    },
    { field: 'project_team_name', headerName: t('recruit.column.team'), width: 150 },
    { field: 'base_location', headerName: t('recruit.column.base'), width: 96 },
    { field: 'headcount', headerName: t('recruit.column.headcount'), width: 76 },
    { field: 'candidate_count', headerName: t('recruit.column.candidateCount'), width: 84 },
    { field: 'onboarded_count', headerName: t('recruit.column.onboardedCount'), width: 84 },
    {
      field: 'salary_min',
      headerName: t('recruit.column.salary'),
      width: 105,
      sortable: false,
      valueGetter: (_, row) => formatSalaryRange(row.salary_min, row.salary_max),
    },
    {
      field: 'status',
      headerName: t('recruit.column.jobStatus'),
      width: 96,
      renderCell: ({ row }) => <Chip size="small" color={row.status === '招聘中' ? 'success' : 'default'} label={jobStatusLabel(t, row.status)} />,
    },
    {
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 108,
      sortable: false,
      renderCell: ({ row }) => (
        <Box>
          {canEdit && row.status === '招聘中' && (
            <Tooltip title={t('recruit.pool.find.action')}>
              <IconButton size="small" color="primary" aria-label={`${t('recruit.pool.find.action')} ${row.title}`} onClick={() => setFinding(row)}><FindIcon fontSize="small" /></IconButton>
            </Tooltip>
          )}
          {canManage && (
            <>
              <Tooltip title={t('common.action.edit')}>
                <IconButton size="small" aria-label={`${t('common.action.edit')} ${row.title}`} onClick={() => setEditing(row)}><EditIcon fontSize="small" /></IconButton>
              </Tooltip>
              <Tooltip title={t('common.action.delete')}>
                <IconButton size="small" color="error" aria-label={`${t('common.action.delete')} ${row.title}`} onClick={() => setDeleting(row)}><DeleteIcon fontSize="small" /></IconButton>
              </Tooltip>
            </>
          )}
        </Box>
      ),
    },
  ]

  return (
    <ListPageShell
      actions={
        <>
          <Tooltip title={t('common.action.refresh')}>
            <IconButton size="small" onClick={() => queryClient.invalidateQueries({ queryKey: ['jobs'] })} aria-label={t('common.action.refresh')}>
              <RefreshIcon fontSize="small" />
            </IconButton>
          </Tooltip>
          {canManage && <Button variant="contained" startIcon={<AddIcon />} onClick={startNew}>{t('recruit.action.createJob')}</Button>}
        </>
      }
      filters={
        <>
          <FormControl size="small" sx={{ width: 150 }}>
            <InputLabel>{t('recruit.filter.team')}</InputLabel>
            <Select value={filter.teamId} label={t('recruit.filter.team')} onChange={(e) => setFilter((f) => ({ ...f, teamId: e.target.value }))}>
              <MenuItem value="">{t('recruit.filter.allTeams')}</MenuItem>
              {teams.map((tm) => <MenuItem key={tm.id} value={String(tm.id)}>{tm.name}</MenuItem>)}
            </Select>
          </FormControl>
          <FormControl size="small" sx={{ width: 120 }}>
            <InputLabel>{t('recruit.filter.status')}</InputLabel>
            <Select value={filter.status} label={t('recruit.filter.status')} onChange={(e) => setFilter((f) => ({ ...f, status: e.target.value }))}>
              <MenuItem value="">{t('recruit.filter.allStatuses')}</MenuItem>
              {JOB_STATUSES.map((s) => <MenuItem key={s} value={s}>{jobStatusLabel(t, s)}</MenuItem>)}
            </Select>
          </FormControl>
          <Typography variant="body2" color="text.secondary">{t('recruit.label.jobTotal', { count: jobs.length })}</Typography>
        </>
      }
    >
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', gap: 1 }}>
        {loadFailed && <LoadErrorAlert onRetry={() => queryClient.invalidateQueries({ queryKey: ['jobs'] })} />}
        {noTeams && <Alert severity="warning" sx={{ flexShrink: 0 }}>{t('recruit.message.noTeams')}</Alert>}
        <Box sx={{ flex: 1, minHeight: 280 }}>
          <DataTable rows={jobs} columns={columns} loading={isLoading} localeText={{ noRowsLabel: t('recruit.message.noJobs') }} />
        </Box>
      </Box>
      {finding && <FindFromPoolDialog job={finding} onClose={() => setFinding(null)} />}
      {editing && (
        <JobFormDialog
          job={editing === 'new' ? undefined : editing}
          defaultTeamId={prefillJob?.teamId ?? teams[0]?.id}
          defaultTitle={prefillJob?.title}
          onClose={() => {
            setEditing(null)
            setPrefillJob(null)
          }}
        />
      )}
      <ConfirmDialog
        open={!!deleting}
        title={t('recruit.dialog.deleteJob')}
        message={t('recruit.dialog.deleteJobConfirm', { title: deleting?.title ?? '' })}
        confirmText={t('common.action.delete')}
        confirmColor="error"
        loading={remove.isPending}
        onConfirm={() => deleting && remove.mutate(deleting.id)}
        onCancel={() => setDeleting(null)}
      />
    </ListPageShell>
  )
}
