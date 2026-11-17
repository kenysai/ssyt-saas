import { useEffect, useState } from 'react'
import { Alert, Button, Tag, Tooltip } from 'antd'
import { AddIcon, DeleteIcon, EditIcon, FindIcon, RefreshIcon } from '@/ui/icons'
import type { ColumnDef } from '@/components/table/types'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router-dom'
import { ConfirmDialog, CityName, DataTable, ListPageShell, useToast } from '@/components'
import { FilterSelect } from '@/components/antd/FilterControls'
import { useAuthStore } from '@/store/authStore'
import { Box, Text } from '@/ui'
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

  const teamOptions = [
    { value: '', label: t('recruit.filter.allTeams') },
    ...teams.map((tm) => ({ value: String(tm.id), label: tm.name })),
  ]
  const statusOptions = [
    { value: '', label: t('recruit.filter.allStatuses') },
    ...JOB_STATUSES.map((s) => ({ value: s, label: jobStatusLabel(t, s) })),
  ]

  const columns: ColumnDef<Job>[] = [
    {
      field: 'title',
      headerName: t('recruit.column.jobTitle'),
      flex: 1,
      minWidth: 200,
      renderCell: ({ row }) => (
        <Box sx={{ minWidth: 0, lineHeight: 1.4 }}>
          <Text variant="body2" noWrap sx={{ fontWeight: 600 }}>{row.title}</Text>
          <Text variant="caption" color="text.secondary" noWrap component="div">{row.department}</Text>
        </Box>
      ),
    },
    { field: 'project_team_name', headerName: t('recruit.column.team'), width: 150 },
    {
      field: 'base_location',
      headerName: t('recruit.column.base'),
      width: 110,
      // A district is shown by the name the server composes (浙江 / 无锡) in the language of the screen; a city typed
      // by hand by what was typed.
      renderCell: ({ row }) => <CityName name={row.district_name} nameEn={row.district_name_en} text={row.base_location} />,
    },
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
      renderCell: ({ row }) => <Tag color={row.status === '招聘中' ? 'success' : 'default'}>{jobStatusLabel(t, row.status)}</Tag>,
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
              <Button type="text" size="small" icon={<FindIcon aria-hidden />} aria-label={`${t('recruit.pool.find.action')} ${row.title}`} onClick={() => setFinding(row)} />
            </Tooltip>
          )}
          {canManage && (
            <>
              <Tooltip title={t('common.action.edit')}>
                <Button type="text" size="small" icon={<EditIcon aria-hidden />} aria-label={`${t('common.action.edit')} ${row.title}`} onClick={() => setEditing(row)} />
              </Tooltip>
              <Tooltip title={t('common.action.delete')}>
                <Button type="text" size="small" danger icon={<DeleteIcon aria-hidden />} aria-label={`${t('common.action.delete')} ${row.title}`} onClick={() => setDeleting(row)} />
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
            <Button size="small" type="text" onClick={() => queryClient.invalidateQueries({ queryKey: ['jobs'] })} aria-label={t('common.action.refresh')} icon={<RefreshIcon aria-hidden />} />
          </Tooltip>
          {canManage && <Button type="primary" icon={<AddIcon aria-hidden />} onClick={startNew}>{t('recruit.action.createJob')}</Button>}
        </>
      }
      filters={
        <>
          {/* The filter row keeps one control height; the name is on the control, as on the month range. */}
          <FilterSelect
            label={t('recruit.filter.team')}
            value={filter.teamId}
            onChange={(teamId: string) => setFilter((f) => ({ ...f, teamId }))}
            options={teamOptions}
            style={{ width: 150 }}
          />
          <FilterSelect
            label={t('recruit.filter.status')}
            value={filter.status}
            onChange={(status: string) => setFilter((f) => ({ ...f, status }))}
            options={statusOptions}
            style={{ width: 120 }}
          />
          <Text variant="body2" color="text.secondary">{t('recruit.label.jobTotal', { count: jobs.length })}</Text>
        </>
      }
    >
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', gap: 1 }}>
        {loadFailed && <LoadErrorAlert onRetry={() => queryClient.invalidateQueries({ queryKey: ['jobs'] })} />}
        {noTeams && <Alert type="warning" showIcon title={t('recruit.message.noTeams')} style={{ flexShrink: 0 }} />}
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
