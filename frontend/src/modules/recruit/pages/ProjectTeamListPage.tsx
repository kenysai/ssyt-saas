import { useState } from 'react'
import { Button, Tooltip } from 'antd'
import { PlusOutlined as AddIcon, DeleteOutlined as DeleteIcon, EditOutlined as EditIcon, ReloadOutlined as RefreshIcon } from '@ant-design/icons'
import type { ColumnDef } from '@/components/table/types'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ConfirmDialog, DataTable, ListPageShell, useToast } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { Box, Text } from '@/ui'
import { teamApi, type ProjectTeam } from '../api'
import { LoadErrorAlert } from '../components/LoadErrorAlert'
import { StabilityTemplateDialog } from '../components/StabilityTemplateDialog'
import { TeamFormDialog } from '../components/TeamFormDialog'
import { errorMessage, formatDate, isBrokenResponse, listOf } from '../utils'

// The settings of a team open a dialog: a link-looking button, so that it is still found as a button by its name.
const CELL_LINK = { fontSize: 13, height: 'auto', padding: 0, textAlign: 'left' } as const

export function ProjectTeamListPage() {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canManage = useAuthStore((s) => s.hasPermission('recruit:manage-jobs'))
  const [editing, setEditing] = useState<ProjectTeam | 'new' | null>(null)
  const [templateOf, setTemplateOf] = useState<ProjectTeam | null>(null)
  const [deleting, setDeleting] = useState<ProjectTeam | null>(null)

  const { data, isLoading, isError } = useQuery({ queryKey: ['project-teams'], queryFn: teamApi.list })
  const teams = listOf<ProjectTeam>(data)
  const loadFailed = isError || isBrokenResponse(data, 'list')

  const remove = useMutation({
    mutationFn: (id: number) => teamApi.remove(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['project-teams'] })
      setDeleting(null)
      toast.success(t('recruit.toast.teamDeleted'))
    },
    onError: (err) => {
      setDeleting(null)
      toast.error(errorMessage(t, err, t('recruit.toast.deleteFailed')))
    },
  })

  const columns: ColumnDef<ProjectTeam>[] = [
    {
      field: 'name',
      headerName: t('recruit.column.teamName'),
      width: 200,
      renderCell: ({ row }) => (
        <Box sx={{ lineHeight: 1.4 }}>
          <Text variant="body2" sx={{ fontWeight: 600 }}>{row.name}</Text>
          <Text variant="caption" color="text.secondary">{t('recruit.label.createdOn', { date: formatDate(row.created_at) })}</Text>
        </Box>
      ),
    },
    {
      field: 'description',
      headerName: t('recruit.column.description'),
      flex: 1,
      minWidth: 200,
      renderCell: ({ row }) =>
        row.description ? <Text variant="body2" noWrap>{row.description}</Text> : <Text variant="body2" color="text.secondary">{t('recruit.label.noDescription')}</Text>,
    },
    { field: 'project_name', headerName: t('recruit.column.linkedProject'), width: 170, valueGetter: (_, row) => row.project_name ?? '-' },
    {
      field: 'open_job_count',
      headerName: t('recruit.column.openJobs'),
      width: 110,
      valueGetter: (_, row) => `${row.open_job_count}/${row.job_count}`,
    },
    { field: 'candidate_count', headerName: t('recruit.column.candidateCount'), width: 90 },
    {
      field: 'stability_template',
      headerName: t('recruit.column.stabilityTemplate'),
      width: 150,
      sortable: false,
      renderCell: ({ row }) => {
        const n = (row.stability_template ?? []).length
        const label = n > 0 ? t('recruit.label.questionCount', { count: n }) : t('recruit.label.notConfigured')
        return canManage ? (
          <Button type="link" style={CELL_LINK} onClick={() => setTemplateOf(row)}
            aria-label={`${t('recruit.dialog.stabilityTemplate')} ${row.name}`}>{label}</Button>
        ) : (
          <Text variant="body2" color="text.secondary">{label}</Text>
        )
      },
    },
    {
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 80,
      sortable: false,
      renderCell: ({ row }) =>
        canManage ? (
          <Box>
            <Tooltip title={t('common.action.edit')}>
              <Button type="text" size="small" aria-label={`${t('common.action.edit')} ${row.name}`} icon={<EditIcon aria-hidden />} onClick={() => setEditing(row)} />
            </Tooltip>
            <Tooltip title={t('common.action.delete')}>
              <Button type="text" size="small" danger aria-label={`${t('common.action.delete')} ${row.name}`} icon={<DeleteIcon aria-hidden />} onClick={() => setDeleting(row)} />
            </Tooltip>
          </Box>
        ) : null,
    },
  ]

  return (
    <ListPageShell
      actions={
        <>
          <Tooltip title={t('common.action.refresh')}>
            <Button type="text" size="small" onClick={() => queryClient.invalidateQueries({ queryKey: ['project-teams'] })} aria-label={t('common.action.refresh')} icon={<RefreshIcon aria-hidden />} />
          </Tooltip>
          {canManage && <Button type="primary" icon={<AddIcon aria-hidden />} onClick={() => setEditing('new')}>{t('recruit.action.createTeam')}</Button>}
        </>
      }
      filters={<Text variant="body2" color="text.secondary">{t('recruit.label.teamTotal', { count: teams.length })}</Text>}
    >
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', gap: 1 }}>
        {loadFailed && <LoadErrorAlert onRetry={() => queryClient.invalidateQueries({ queryKey: ['project-teams'] })} />}
        <Box sx={{ flex: 1, minHeight: 280 }}>
          <DataTable rows={teams} columns={columns} loading={isLoading} localeText={{ noRowsLabel: t('recruit.message.noTeamsYet') }} />
        </Box>
      </Box>
      {editing && <TeamFormDialog team={editing === 'new' ? undefined : editing} onClose={() => setEditing(null)} />}
      {templateOf && <StabilityTemplateDialog team={templateOf} onClose={() => setTemplateOf(null)} />}
      <ConfirmDialog
        open={!!deleting}
        title={t('recruit.dialog.deleteTeam')}
        message={t('recruit.dialog.deleteTeamConfirm', { name: deleting?.name ?? '' })}
        confirmText={t('common.action.delete')}
        confirmColor="error"
        loading={remove.isPending}
        onConfirm={() => deleting && remove.mutate(deleting.id)}
        onCancel={() => setDeleting(null)}
      />
    </ListPageShell>
  )
}
