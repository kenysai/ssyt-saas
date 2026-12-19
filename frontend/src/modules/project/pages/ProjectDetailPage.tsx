import { useMemo, useState } from 'react'
import { useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { Tabs, Timeline } from 'antd'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { DataTable, ListPageShell, ClientName } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { useQueryClient } from '@tanstack/react-query'
import { JoinProjectDialog } from '@/modules/allocation/components/JoinProjectDialog'
import { AssignmentProfileDialog } from '@/modules/allocation/components/AssignmentProfileDialog'
import { RemoveAssignmentDialog } from '@/modules/allocation/components/RemoveAssignmentDialog'
import { RebalanceDialog } from '@/modules/allocation/components/RebalanceDialog'
import { MatchEmployeesDialog } from '../components/MatchEmployeesDialog'
import { LinkInvoicesDialog } from '../components/LinkInvoicesDialog'
import type { ColumnDef } from '@/components/table/types'
import { PrevIcon } from '@/ui/icons'
import { Box, Text } from '@/ui'
import { EditIcon, LeaveIcon, AddIcon, SwapIcon } from '@/ui/icons'
import { Button, Checkbox, Input, Tag } from 'antd'
import { allocationApi, type ProjectAssignment } from '@/modules/allocation/api'
import { invoiceApi } from '@/modules/invoice/api'
import { PROJECT_STATUS_COLORS, tagColor, useProjectStatusText } from '../status'
import { formatDateTime } from '@/utils/date'
import { projectApi, type Project, type ProjectOption } from '../api'
import { MEMBER_GROUP_LABEL, groupMembers, positionSummaryOf } from '../members'

const PROJECT_STATUS_COLOR: Record<string, string> = {
  active: 'success', pending: 'warning', onHold: 'default', completed: 'default', cancelled: 'error',
}

// The project on its own page: what it is, and — on the team tab — who is on it. Deep-linkable, which the drawer
// this replaces never was, and wide enough for the team to grow into.
export function ProjectDetailPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const id = Number(useParams().id)
  // The list's member count links straight to the team tab, so the tab travels in the URL.
  const [params, setParams] = useSearchParams()
  const wanted = params.get('tab')
  const tab = wanted === 'team' || wanted === 'invoices' || wanted === 'history' ? wanted : 'overview'
  const setTab = (next: string) => setParams(next === 'overview' ? {} : { tab: next }, { replace: true })

  const canInvoice = useAuthStore((sm) => sm.hasMenu('menu:tools'))
  const statusText = useProjectStatusText()

  const { data, isLoading } = useQuery({
    queryKey: ['projects', id],
    queryFn: () => projectApi.get(id),
    enabled: Number.isFinite(id) && id > 0,
  })
  const project: Project | null = data?.success ? data.data : null

  if (!project) {
    return (
      <ListPageShell>
        <Box sx={{ p: 2 }}>
          <Text variant="body2" color="text.secondary">
            {isLoading ? t('common.label.loading') : t('project.detail.notFound')}
          </Text>
        </Box>
      </ListPageShell>
    )
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%' }}>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 1, flexShrink: 0 }}>
        <Button type="text" size="small" icon={<PrevIcon aria-hidden />} onClick={() => navigate('/projects')} aria-label={t('common.action.back')} />
        <Text variant="h6" sx={{ fontWeight: 600 }}>{project.name}</Text>
        {project.code && <Text variant="body2" color="text.secondary">{project.code}</Text>}
        <Tag color={PROJECT_STATUS_COLOR[project.status] ?? 'default'}>{t(`project.status.${project.status}`)}</Tag>
      </Box>

      <Tabs
        activeKey={tab}
        onChange={setTab}
        destroyInactiveTabPane
        items={[
          { key: 'overview', label: t('project.detail.tabOverview'), children: <Overview project={project} /> },
          { key: 'team', label: t('project.detail.tabTeam'), children: <Team project={project} /> },
          ...(canInvoice ? [{ key: 'invoices', label: t('project.detail.tabInvoices'), children: <Invoices project={project} /> }] : []),
          { key: 'history', label: t('project.detail.statusHistory'), children: <StatusHistory project={project} statusText={statusText} /> },
        ]}
        style={{ flex: 1, minHeight: 0 }}
      />
    </Box>
  )
}

// The join dialog picks from the project options, so the page hands it the option it already is.
function asOption(project: Project): ProjectOption {
  return {
    id: project.id, name: project.name, code: project.code, status: project.status,
    client_id: project.client_id, client_name: project.client?.name ?? '', client_short_name: project.client?.short_name,
  }
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <Box>
      <Text variant="caption" color="text.secondary" component="div">{label}</Text>
      <Box sx={{ mt: 0.25 }}>{children}</Box>
    </Box>
  )
}

function Overview({ project }: { project: Project }) {
  const { t } = useTranslation()
  const [matching, setMatching] = useState(false)
  return (
    <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(220px, 1fr))', gap: 2 }}>
      <Field label={t('project.detail.client')}>
        {project.client ? <ClientName name={project.client.name} shortName={project.client.short_name} /> : '—'}
      </Field>
      <Field label={t('project.detail.owner')}>{project.owner?.name ?? '—'}</Field>
      <Field label={t('project.detail.projectManager')}>{project.project_manager?.name ?? '—'}</Field>
      <Field label={t('project.detail.startDate')}>{project.start_date ?? '—'}</Field>
      <Field label={t('project.detail.endDate')}>{project.end_date ?? project.estimated_end_date ?? '—'}</Field>
      <Field label={t('project.detail.contractAmount')}>
        {project.contract_amount != null ? `${project.contract_amount} ${t('project.detail.amountUnit')}` : '—'}
      </Field>
      <Field label={t('project.detail.status')}>{t(`project.status.${project.status}`)}</Field>
      <Field label={t('project.detail.code')}>{project.code ?? '—'}</Field>
      <Box sx={{ gridColumn: '1 / -1', display: 'flex', gap: 1, flexWrap: 'wrap' }}>
        <Button onClick={() => setMatching(true)}>{t('projectLink.matchInternal')}</Button>
      </Box>
      {matching && <MatchEmployeesDialog project={asOption(project)} onClose={() => setMatching(false)} />}
      {project.description && (
        <Box sx={{ gridColumn: '1 / -1' }}>
          <Field label={t('project.field.description')}>{project.description}</Field>
        </Box>
      )}
    </Box>
  )
}

// What this project has been invoiced for, the party its invoices are made out to, and the way to issue one.
function Invoices({ project }: { project: Project }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [linking, setLinking] = useState(false)
  const canEdit = useAuthStore((sm) => sm.hasPermission('project:edit'))
  const canCreateInvoice = useAuthStore((sm) => sm.hasPermission('invoice:create'))
  const { data } = useQuery({
    queryKey: ['invoices', 'by-project', project.id],
    queryFn: () => invoiceApi.list({ project_id: project.id, page: 1, page_size: 10 }),
  })
  const invoices = data?.success ? data.data.items : []

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
      <Field label={t('project.detail.invoiceParty')}>
        {project.invoice_party ? (
          <Text>{project.invoice_party.name}</Text>
        ) : (
          // The legal name is what a 抬头 must carry: it is deliberately not the client's short name.
          <Text color="warning.main">{t('projectLink.noInvoiceParty')}</Text>
        )}
      </Field>
      <Box sx={{ display: 'flex', gap: 1, flexWrap: 'wrap' }}>
        <Button type="primary" onClick={() => navigate(`/tools/invoice?project_id=${project.id}`)}>{t('projectLink.createInvoice')}</Button>
        {(canEdit || canCreateInvoice) && (
          <Button onClick={() => setLinking(true)}>{t('projectLink.linkInvoices')}</Button>
        )}
      </Box>
      {linking && <LinkInvoicesDialog project={project} onClose={() => setLinking(false)} />}
      {invoices.length === 0 ? (
        <Text variant="body2" color="text.secondary">{t('projectLink.noProjectInvoices')}</Text>
      ) : (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
          {invoices.map((inv) => (
            <Box key={inv.id} sx={{ p: 1, border: '1px solid', borderColor: 'divider', borderRadius: 1, display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1 }}>
              <Box sx={{ minWidth: 0 }}>
                <Text variant="body2" sx={{ fontWeight: 600 }} noWrap>{inv.invoice_no}</Text>
                <Text variant="caption" color="text.secondary" sx={{ display: 'block' }}>{inv.invoice_date} · {inv.bill_to_name}</Text>
              </Box>
              <Tag>{`${inv.currency} ${inv.total}`}</Tag>
            </Box>
          ))}
        </Box>
      )}
    </Box>
  )
}

// How the project's status got where it is: every change, who made it and why.
function StatusHistory({ project, statusText }: { project: Project; statusText: Record<string, string> }) {
  const { t } = useTranslation()
  const { data } = useQuery({
    queryKey: ['projects', project.id, 'statusLogs'],
    queryFn: () => projectApi.getStatusLogs(project.id),
  })
  const logs = data?.success ? data.data : []

  if (logs.length === 0) {
    return <Text variant="body2" color="text.secondary">{t('project.detail.noStatusHistory')}</Text>
  }
  return (
    <Timeline
      items={logs.map((log, index) => ({
        key: log.id,
        color: index === 0 ? 'blue' : 'gray',
        content: (
          <>
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5, flexWrap: 'wrap' }}>
              <Tag>{log.old_status ? (statusText[log.old_status] ?? log.old_status) : t('project.detail.initialStatus')}</Tag>
              →
              <Tag color={tagColor(PROJECT_STATUS_COLORS[log.new_status])}>{statusText[log.new_status] ?? log.new_status}</Tag>
            </Box>
            {log.reason && <Text variant="caption" color="text.secondary" sx={{ display: 'block' }}>{t('project.detail.reason', { reason: log.reason })}</Text>}
            <Text variant="caption" color="text.secondary" sx={{ display: 'block' }}>
              {formatDateTime(log.changed_at)}{log.changed_by && ` by ${log.changed_by}`}
            </Text>
          </>
        ),
      }))}
    />
  )
}

function Team({ project }: { project: Project }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [showLeft, setShowLeft] = useState(false)
  const [search, setSearch] = useState('')
  const [joining, setJoining] = useState(false)
  const [adjusting, setAdjusting] = useState<ProjectAssignment | null>(null)
  const [removing, setRemoving] = useState<ProjectAssignment | null>(null)
  // Splitting this person's time across every project they are on is the one place a project cannot see on its own.
  const [rebalancing, setRebalancing] = useState<ProjectAssignment | null>(null)

  // Whoever runs the project manages its people, exactly as the API decides it: the module's edit permission, or
  // being the project's owner or manager. The buttons only follow that rule; the server still has the last word.
  const hasAllocationEdit = useAuthStore((sm) => sm.hasPermission('allocation:edit'))
  const me = useAuthStore((sm) => sm.user?.employee_id)
  const canEdit = hasAllocationEdit || (!!me && (me === project.owner_id || me === project.project_manager_id))
  const done = () => queryClient.invalidateQueries({ queryKey: ['allocations', 'assignments'] })

  const { data: membersData, isFetching } = useQuery({
    queryKey: ['allocations', 'assignments', { project_id: project.id, exclude_status: 'left' }],
    queryFn: () => allocationApi.listAssignments({ project_id: project.id, exclude_status: 'left', page_size: 200 }),
  })
  const { data: leftData } = useQuery({
    queryKey: ['allocations', 'assignments', { project_id: project.id, status: 'left' }],
    queryFn: () => allocationApi.listAssignments({ project_id: project.id, status: 'left', page_size: 200 }),
    enabled: showLeft,
  })

  const members = useMemo(() => [
    ...(membersData?.success ? membersData.data.items : []),
    ...(showLeft && leftData?.success ? leftData.data.items : []),
  ], [membersData, leftData, showLeft])

  const query = search.trim().toLowerCase()
  const visible = query
    ? members.filter((m) => [m.employee?.name, m.employee?.employee_no, m.external_employee_no]
      .some((v) => v?.toLowerCase().includes(query)))
    : members
  const groups = groupMembers(visible)
  const active = visible.filter((m) => m.status === 'active')
  const summary = positionSummaryOf(active, t('project.members.noPosition'))

  const columns: ColumnDef[] = [
    {
      field: 'name', headerName: t('project.members.employee'), flex: 1, minWidth: 160,
      valueGetter: (_, row) => row.employee?.name ?? '',
      renderCell: ({ row }) => (
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
          <Text>{row.employee?.name ?? '—'}</Text>
          {row.employee?.employee_no && <Text variant="caption" color="text.secondary">{row.employee.employee_no}</Text>}
          {row.external_employee_no && (
            <Text variant="caption" color="text.secondary">{t('project.members.externalEmployeeNo')}: {row.external_employee_no}</Text>
          )}
        </Box>
      ),
    },
        { field: 'position', headerName: t('employee.field.position'), width: 140, valueGetter: (_, row) => row.employee?.position ?? '—' },
    {
      field: 'role', headerName: t('project.members.role'), width: 200,
      // what the person does there, and the client-side details that go with the posting (the drawer's row carried both)
      valueGetter: (_, row) => [row.role, row.project_level, row.business_domain, row.client_contact].filter(Boolean).join(' · ') || '—',
      renderCell: ({ row }) => (
        <Box>
          <Text variant="body2">{[row.role, row.project_level].filter(Boolean).join(' / ') || '—'}</Text>
          {(row.business_domain || row.client_contact) && (
            <Text variant="caption" color="text.secondary" component="div">
              {[row.business_domain, row.client_contact].filter(Boolean).join(' · ')}
            </Text>
          )}
          {/* the newest tracking note, in one line: the drawer's row carried it too */}
          {row.latest_tracking_note && (
            <Text variant="caption" color="text.secondary" component="div">
              {row.latest_tracking_note}
              {(row.tracking_note_count ?? 0) > 1 ? ` (+${(row.tracking_note_count ?? 1) - 1})` : ''}
            </Text>
          )}
          {/* the certifications a client asks for travel with the posting, at the level held */}
          {[...(row.project_certifications ?? []), ...(row.client_certifications ?? [])].map((c) => (
            <Tag key={c.id} color="purple" variant="outlined" style={{ marginTop: 4 }}>
              {[c.name, c.level].filter(Boolean).join(' ') || String(c.id)}
            </Tag>
          ))}
        </Box>
      ),
    },
    {
      field: 'is_tl', headerName: 'TL', width: 70,
      valueGetter: (_, row) => (row.is_tl ? 'TL' : ''),
      renderCell: ({ row }) => (row.is_tl ? <Tag color="blue">TL</Tag> : null),
    },
    { field: 'allocation_pct', headerName: t('project.members.pct'), width: 90, valueGetter: (_, row) => `${row.allocation_pct}%` },
    {
      field: 'dates', headerName: t('project.members.joinDate'), width: 200,
      valueGetter: (_, row) => [row.join_date, row.leave_date ?? row.planned_leave].filter(Boolean).join(' ~ '),
    },
    {
      field: 'status', headerName: t('project.detail.status'), width: 100,
      valueGetter: (_, row) => t(MEMBER_GROUP_LABEL[row.status as keyof typeof MEMBER_GROUP_LABEL] ?? 'project.status.active'),
    },
    ...(canEdit ? [{
      field: 'actions', headerName: t('common.label.actions'), width: 96, sortable: false,
      // An ended stint has nothing left to adjust or take off: those actions belonged to the active group it left.
      renderCell: ({ row }: { row: ProjectAssignment }) => row.status === 'left' ? null : (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Button type="text" size="small" icon={<EditIcon aria-hidden />} aria-label={`${t('project.members.adjust')} ${row.employee?.name ?? ''}`} title={t('project.members.adjust')} onClick={() => setAdjusting(row)} />
          <Button type="text" size="small" icon={<LeaveIcon aria-hidden />} aria-label={`${t('project.members.remove')} ${row.employee?.name ?? ''}`} title={t('project.members.remove')} onClick={() => setRemoving(row)} />
          <Button type="text" size="small" icon={<SwapIcon aria-hidden />} aria-label={`${t('project.members.rebalance')} ${row.employee?.name ?? ''}`} title={t('project.members.rebalance')} onClick={() => setRebalancing(row)} />
        </Box>
      ),
    } satisfies ColumnDef] : []),
  ]

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%', minHeight: 0 }}>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5, mb: 1, flexShrink: 0, flexWrap: 'wrap' }}>
        <Text variant="body2">{t('project.members.total', { count: active.length })}</Text>
        {summary.map(([position, count]) => (
          <Text key={position} variant="body2" color="text.secondary">{`${position} ${count}`}</Text>
        ))}
        {canEdit && (
          <Button size="small" icon={<AddIcon aria-hidden />} onClick={() => setJoining(true)}>{t('project.members.join')}</Button>
        )}
        <Box sx={{ flex: 1 }} />
        <Input.Search allowClear placeholder={t('project.members.searchPlaceholder')} style={{ width: 220 }} onChange={(e) => setSearch(e.target.value)} />
        <Checkbox checked={showLeft} onChange={(e) => setShowLeft(e.target.checked)}>{t('project.members.showLeft')}</Checkbox>
      </Box>
      <Box sx={{ flex: 1, minHeight: 0 }}>
        <DataTable rows={groups.flatMap((g) => g.rows)} columns={columns} loading={isFetching} />
      </Box>

      {joining && (
        <JoinProjectDialog employee={null} project={asOption(project)} onClose={() => setJoining(false)} onDone={() => { setJoining(false); done() }} />
      )}
      {adjusting && (
        <AssignmentProfileDialog
          assignment={adjusting}
          projectName={project.name}
          employeeName={adjusting.employee?.name ?? ''}
          employeeNo={adjusting.employee?.employee_no ?? ''}
          onClose={() => { setAdjusting(null); done() }}
        />
      )}
      {rebalancing && (
        <RebalanceDialog
          employeeId={rebalancing.employee_id}
          employeeName={rebalancing.employee?.name ?? ''}
          onClose={() => setRebalancing(null)}
          onDone={done}
        />
      )}
      {removing && (
        <RemoveAssignmentDialog
          assignment={removing}
          projectName={project.name}
          onClose={() => setRemoving(null)}
          onDone={() => { setRemoving(null); done() }}
        />
      )}
    </Box>
  )
}
