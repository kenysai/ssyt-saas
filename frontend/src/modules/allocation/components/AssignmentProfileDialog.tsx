import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import dayjs from 'dayjs'
import { Alert, Button, Checkbox, Divider, Input, Modal, Select, Tabs, Tag, Tooltip } from 'antd'
import {
  DeleteOutlined as DeleteIcon,
  EditOutlined as EditIcon,
  InfoCircleOutlined as InfoOutlinedIcon,
  PlusOutlined as AddIcon,
  PushpinFilled as PinIcon,
  PushpinOutlined as PinOutlinedIcon,
} from '@ant-design/icons'
import { ConfirmDialog, useToast, clientLabel } from '@/components'
import palette from '@/theme/palette'
import { Box, Field, Text } from '@/ui'
import { useAuthStore } from '@/store/authStore'
import { apiErrorMessage } from '@/utils/apiError'
import { invalidateAssignmentQueries } from '../mutations'
import { dateOnly, formatDate, formatDateTime } from '@/utils/date'
import { certificationApi, clientCertificationApi } from '@/modules/employee/api'
import { ChangeSummary } from './ChangeSummary'
import {
  allocationApi,
  type AssignmentTrackingNote,
  type ProjectAssignment,
  type TrackingNoteCategory,
  type UpdateAssignmentRequest,
} from '../api'

const TRACKING_CATEGORIES: TrackingNoteCategory[] = ['general', 'cert', 'billing', 'transfer', 'onboarding']

// The fill of a pinned note, which the palette has no name for (MUI's `action.hover`).
const PINNED_FILL = 'rgba(0, 0, 0, 0.04)'
// A tag in a row of tags: the row's gap sets the spacing.
const TAG = { marginInlineEnd: 0 } as const
// The old `Grid` rows: three fields to a row from `sm` up (or four), one below it.
const THREE = { xs: '1fr', sm: 'repeat(3, 1fr)' }
const FOUR = { xs: '1fr', sm: 'repeat(4, 1fr)' }
const WHOLE_ROW = { gridColumn: '1 / -1' }

// A tab label with an ⓘ that explains the tab on hover, instead of a permanent Alert above the content.
// The mark is hidden from assistive tech so it does not get read into the tab's accessible name.
function TabLabel({ label, hint }: { label: string; hint: string }) {
  return (
    <Box component="span" sx={{ display: 'inline-flex', alignItems: 'center', gap: 0.5 }}>
      {label}
      <Tooltip title={hint}>
        <InfoOutlinedIcon data-testid="tab-hint" aria-hidden style={{ fontSize: 16, color: palette.text.secondary }} />
      </Tooltip>
    </Box>
  )
}

interface Props {
  assignment: ProjectAssignment | null
  projectName?: string
  employeeName?: string
  employeeNo?: string
  initialTab?: 0 | 1 | 2
  onClose: () => void
}

export function AssignmentProfileDialog({
  assignment,
  projectName,
  employeeName,
  employeeNo,
  initialTab = 0,
  onClose,
}: Props) {
  const { t } = useTranslation()
  const toast = useToast()
  const queryClient = useQueryClient()
  const canEdit = useAuthStore((s) => s.hasPermission('allocation:edit'))

  const [tab, setTab] = useState<0 | 1 | 2>(initialTab)
  const [role, setRole] = useState('')
  const [projectLevel, setProjectLevel] = useState('')
  const [plannedLeave, setPlannedLeave] = useState('')
  const [externalEmployeeNo, setExternalEmployeeNo] = useState('')
  const [businessDomain, setBusinessDomain] = useState('')
  const [clientContact, setClientContact] = useState('')
  const [mentorName, setMentorName] = useState('')
  const [notes, setNotes] = useState('')

  // Certification inline form state (stored in employee_project_certifications / employee_client_certifications)
  const [certScope, setCertScope] = useState<'project' | 'client'>('project')
  const [certLevel, setCertLevel] = useState('')
  const [certifiedAt, setCertifiedAt] = useState(() => dayjs().format('YYYY-MM-DD'))
  const [certNotes, setCertNotes] = useState('')

  // Tracking note form state
  const [editingNote, setEditingNote] = useState<AssignmentTrackingNote | null>(null)
  const [noteCategory, setNoteCategory] = useState<TrackingNoteCategory>('general')
  const [noteDate, setNoteDate] = useState(() => dayjs().format('YYYY-MM-DD'))
  const [noteContent, setNoteContent] = useState('')
  const [notePinned, setNotePinned] = useState(false)
  const [deletingNote, setDeletingNote] = useState<AssignmentTrackingNote | null>(null)

  const id = assignment?.id
  const employeeId = assignment?.employee_id ?? 0
  const projectId = assignment?.project_id ?? 0
  const clientId = assignment?.project?.client_id ?? 0
  const clientName = clientLabel(assignment?.project?.client_short_name, assignment?.project?.client_name)

  useEffect(() => {
    if (!assignment) return
    setTab(initialTab)
    setRole(assignment.role ?? '')
    setProjectLevel(assignment.project_level ?? '')
    setPlannedLeave(dateOnly(assignment.planned_leave ?? '') || '')
    setExternalEmployeeNo(assignment.external_employee_no ?? '')
    setBusinessDomain(assignment.business_domain ?? '')
    setClientContact(assignment.client_contact ?? '')
    setMentorName(assignment.mentor_name ?? '')
    setNotes(assignment.notes ?? '')
    setCertScope('project')
    setCertLevel('')
    setCertifiedAt(dayjs().format('YYYY-MM-DD'))
    setCertNotes('')
    setEditingNote(null)
    setNoteCategory('general')
    setNoteDate(dayjs().format('YYYY-MM-DD'))
    setNoteContent('')
    setNotePinned(false)
  }, [id, assignment, initialTab])

  const { data: notesRes, isLoading: notesLoading } = useQuery({
    queryKey: ['allocations', 'tracking-notes', id],
    queryFn: () => allocationApi.listTrackingNotes({ assignment_id: id! }),
    enabled: !!id,
  })
  const trackingNotes = notesRes?.success ? notesRes.data : []

  const { data: changesRes, isLoading: changesLoading } = useQuery({
    queryKey: ['allocations', 'changes', 'assignment-audit', employeeId, projectId],
    queryFn: () => allocationApi.listChanges({ employee_id: employeeId, project_id: projectId, page_size: 100 }),
    enabled: !!id,
  })
  const auditRows = changesRes?.success ? changesRes.data.items : []

  const { data: allCertsRes } = useQuery({
    queryKey: ['certifications', 'all', employeeId],
    queryFn: () => certificationApi.getAllByEmployee(employeeId),
    enabled: employeeId > 0,
  })

  const projectCerts = allCertsRes?.success
    ? (allCertsRes.data.project_certifications || []).filter((c) => c.project_id === projectId)
    : assignment?.project_certifications || []

  const clientCerts = allCertsRes?.success
    ? (allCertsRes.data.client_certifications || []).filter((c) => (clientId ? c.client_id === clientId : true))
    : assignment?.client_certifications || []

  const refresh = () => {
    invalidateAssignmentQueries(queryClient)
    if (employeeId > 0) {
      queryClient.invalidateQueries({ queryKey: ['certifications', 'all', employeeId] })
    }
  }

  const updateProfileMutation = useMutation({
    mutationFn: (payload: UpdateAssignmentRequest) => allocationApi.updateAssignment(assignment!.id, payload),
    onSuccess: () => {
      toast.success(t('project.members.editDialog.profileSaved'))
      refresh()
      onClose()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.members.editDialog.profileSaveFailed'))),
  })

  const createNoteMutation = useMutation({
    mutationFn: () =>
      allocationApi.createTrackingNote({
        assignment_id: assignment!.id,
        employee_id: assignment!.employee_id,
        project_id: assignment!.project_id,
        category: noteCategory,
        event_date: noteDate || undefined,
        content: noteContent.trim(),
        is_pinned: notePinned,
      }),
    onSuccess: () => {
      toast.success(t('project.members.tracking.createdSuccess'))
      setNoteContent('')
      setNotePinned(false)
      refresh()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.members.tracking.actionFailed'))),
  })

  const updateNoteMutation = useMutation({
    mutationFn: ({ noteId, payload }: { noteId: number; payload: Parameters<typeof allocationApi.updateTrackingNote>[1] }) =>
      allocationApi.updateTrackingNote(noteId, payload),
    onSuccess: () => {
      toast.success(t('project.members.tracking.updatedSuccess'))
      setEditingNote(null)
      setNoteContent('')
      setNotePinned(false)
      refresh()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.members.tracking.actionFailed'))),
  })

  const deleteNoteMutation = useMutation({
    mutationFn: (noteId: number) => allocationApi.deleteTrackingNote(noteId),
    onSuccess: () => {
      toast.success(t('project.members.tracking.deletedSuccess'))
      setDeletingNote(null)
      if (editingNote?.id === deletingNote?.id) {
        setEditingNote(null)
        setNoteContent('')
      }
      refresh()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.members.tracking.actionFailed'))),
  })

  const addCertMutation = useMutation({
    mutationFn: async () => {
      if (certScope === 'client' && clientId > 0) {
        return clientCertificationApi.create({
          employee_id: employeeId,
          client_id: clientId,
          level: certLevel.trim(),
          certified_at: certifiedAt,
          notes: certNotes.trim() || undefined,
        })
      }
      return certificationApi.create({
        employee_id: employeeId,
        project_id: projectId,
        level: certLevel.trim(),
        certified_at: certifiedAt,
        notes: certNotes.trim() || undefined,
      })
    },
    onSuccess: () => {
      toast.success(t('project.members.editDialog.certAdded'))
      setCertLevel('')
      setCertNotes('')
      refresh()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.members.editDialog.certActionFailed'))),
  })

  const deleteProjectCertMutation = useMutation({
    mutationFn: (certId: number) => certificationApi.delete(certId),
    onSuccess: () => {
      toast.success(t('project.members.editDialog.certDeleted'))
      refresh()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.members.editDialog.certActionFailed'))),
  })

  const deleteClientCertMutation = useMutation({
    mutationFn: (certId: number) => clientCertificationApi.delete(certId),
    onSuccess: () => {
      toast.success(t('project.members.editDialog.certDeleted'))
      refresh()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.members.editDialog.certActionFailed'))),
  })

  if (!assignment) return null

  const empName = employeeName || assignment.employee?.name || `#${assignment.employee_id}`
  const empNo = employeeNo || assignment.employee?.employee_no || '-'
  const projName = projectName || assignment.project?.name || `#${assignment.project_id}`
  const isEditable = canEdit && assignment.status === 'active'

  const handleSaveProfile = () => {
    updateProfileMutation.mutate({
      role: role.trim(),
      project_level: projectLevel.trim(),
      planned_leave: plannedLeave.trim(),
      external_employee_no: externalEmployeeNo.trim(),
      business_domain: businessDomain.trim(),
      client_contact: clientContact.trim(),
      mentor_name: mentorName.trim(),
      notes: notes.trim(),
    })
  }

  const handleStartEditNote = (note: AssignmentTrackingNote) => {
    setEditingNote(note)
    setNoteCategory((note.category as TrackingNoteCategory) || 'general')
    setNoteDate(dateOnly(note.event_date ?? '') || dayjs().format('YYYY-MM-DD'))
    setNoteContent(note.content)
    setNotePinned(Boolean(note.is_pinned))
  }

  const handleCancelEditNote = () => {
    setEditingNote(null)
    setNoteCategory('general')
    setNoteDate(dayjs().format('YYYY-MM-DD'))
    setNoteContent('')
    setNotePinned(false)
  }

  const handleSubmitNote = () => {
    if (!noteContent.trim()) return
    if (editingNote) {
      updateNoteMutation.mutate({
        noteId: editingNote.id,
        payload: {
          category: noteCategory,
          event_date: noteDate || '',
          content: noteContent.trim(),
          is_pinned: notePinned,
        },
      })
    } else {
      createNoteMutation.mutate()
    }
  }

  const handleTogglePin = (note: AssignmentTrackingNote) => {
    updateNoteMutation.mutate({
      noteId: note.id,
      payload: { is_pinned: !note.is_pinned },
    })
  }

  const tabItems = [
    { key: '0', label: t('project.members.editDialog.tabProfile') },
    {
      key: '1',
      label: (
        <TabLabel
          label={t('project.members.editDialog.tabTracking', { count: trackingNotes.length })}
          hint={t('project.members.tracking.hint')}
        />
      ),
    },
    {
      key: '2',
      label: (
        <TabLabel
          label={t('project.members.editDialog.tabAudit', { count: auditRows.length })}
          hint={t('project.members.audit.hint')}
        />
      ),
    },
  ]

  return (
    <>
      <Modal
        open
        width={640}
        // the footer already carries a 关闭 button: no second one in the corner
        closable={false}
        onCancel={onClose}
        title={
          <Box>
            <Text variant="h6" component="div">
              {t('project.members.editDialog.title', { name: empName })}
            </Text>
            <Text variant="caption" color="text.secondary">
              {t('project.members.editDialog.subtitle', { project: projName, employeeNo: empNo })}
            </Text>
          </Box>
        }
        footer={[
          <Button key="close" onClick={onClose}>{t('common.action.close')}</Button>,
          ...(tab === 0 && isEditable
            ? [
                <Button key="save" type="primary" onClick={handleSaveProfile} disabled={updateProfileMutation.isPending}>
                  {t('project.members.editDialog.saveProfile')}
                </Button>,
              ]
            : []),
        ]}
      >
        <Tabs activeKey={String(tab)} onChange={(key) => setTab(Number(key) as 0 | 1 | 2)} items={tabItems} />

        {tab === 0 ? (
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2.5 }}>
            <Box>
              <Text variant="subtitle2" color="text.secondary" sx={{ mb: 1.5 }}>
                {t('project.members.editDialog.sectionAssignment')}
              </Text>
              <Box sx={{ display: 'grid', gridTemplateColumns: THREE, gap: 2 }}>
                <Field label={t('project.members.role')}>
                  <Input value={role} onChange={(e) => setRole(e.target.value)} disabled={!isEditable} />
                </Field>
                <Field label={t('project.members.level')}>
                  <Input value={projectLevel} onChange={(e) => setProjectLevel(e.target.value)} disabled={!isEditable} />
                </Field>
                <Field label={t('project.members.plannedLeave')}>
                  <Input
                    type="date"
                    value={plannedLeave}
                    onChange={(e) => setPlannedLeave(e.target.value)}
                    disabled={!isEditable}
                  />
                </Field>
              </Box>
            </Box>

            <Divider style={{ margin: 0 }} />

            <Box>
              <Text variant="subtitle2" color="text.secondary" sx={{ mb: 1.5 }}>
                {t('project.members.editDialog.sectionClient')}
              </Text>
              <Box sx={{ display: 'grid', gridTemplateColumns: FOUR, gap: 2 }}>
                <Field label={t('project.members.externalEmployeeNo')}>
                  <Input
                    value={externalEmployeeNo}
                    onChange={(e) => setExternalEmployeeNo(e.target.value)}
                    disabled={!isEditable}
                  />
                </Field>
                <Field label={t('project.members.businessDomain')}>
                  <Input value={businessDomain} onChange={(e) => setBusinessDomain(e.target.value)} disabled={!isEditable} />
                </Field>
                <Field label={t('project.members.clientContact')}>
                  <Input value={clientContact} onChange={(e) => setClientContact(e.target.value)} disabled={!isEditable} />
                </Field>
                <Field label={t('project.members.mentorName')}>
                  <Input value={mentorName} onChange={(e) => setMentorName(e.target.value)} disabled={!isEditable} />
                </Field>
              </Box>
            </Box>

            <Divider style={{ margin: 0 }} />

            <Box>
              <Text variant="subtitle2" color="text.secondary" sx={{ mb: 1.5 }}>
                {t('project.members.editDialog.sectionCert')}
              </Text>

              {projectCerts.length === 0 && clientCerts.length === 0 ? (
                <Text variant="body2" color="text.secondary" sx={{ mb: 1.5 }}>
                  {t('project.members.editDialog.noCertYet')}
                </Text>
              ) : (
                <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1, mb: 1.5 }}>
                  {projectCerts.map((c) => (
                    <Tag
                      key={`proj-${c.id}`}
                      color="purple"
                      variant="outlined"
                      style={TAG}
                      closable={canEdit}
                      onClose={() => deleteProjectCertMutation.mutate(c.id)}
                    >
                      {`${t('org.cert.type.project')}: ${c.level}${c.certified_at ? ` (${formatDate(c.certified_at)})` : ''}`}
                    </Tag>
                  ))}
                  {clientCerts.map((c) => (
                    <Tag
                      key={`cli-${c.id}`}
                      color="blue"
                      variant="outlined"
                      style={TAG}
                      closable={canEdit}
                      onClose={() => deleteClientCertMutation.mutate(c.id)}
                    >
                      {`${t('org.cert.type.client')}: ${c.level}${c.certified_at ? ` (${formatDate(c.certified_at)})` : ''}`}
                    </Tag>
                  ))}
                </Box>
              )}

              {canEdit && (
                <Box sx={{ display: 'grid', gridTemplateColumns: FOUR, gap: 1.5, alignItems: 'center' }}>
                  <Field label={t('project.members.certifications')}>
                    <Select
                      value={certScope}
                      onChange={(value: string) => setCertScope(value as 'project' | 'client')}
                      options={[
                        { value: 'project', label: t('project.members.editDialog.certScopeProject') },
                        ...(clientId > 0
                          ? [
                              {
                                value: 'client',
                                label: t('project.members.editDialog.certScopeClient', { client: clientName || `#${clientId}` }),
                              },
                            ]
                          : []),
                      ]}
                    />
                  </Field>
                  <Field label={t('project.members.editDialog.certLevel')}>
                    <Input placeholder="L1 / L2 / L3" value={certLevel} onChange={(e) => setCertLevel(e.target.value)} />
                  </Field>
                  <Field label={t('project.members.editDialog.certifiedAt')}>
                    <Input type="date" value={certifiedAt} onChange={(e) => setCertifiedAt(e.target.value)} />
                  </Field>
                  <Button
                    size="small"
                    block
                    icon={<AddIcon aria-hidden />}
                    disabled={!certLevel.trim() || !certifiedAt || addCertMutation.isPending}
                    onClick={() => addCertMutation.mutate()}
                  >
                    {t('project.members.editDialog.addCertBtn')}
                  </Button>
                </Box>
              )}

              <Box sx={{ mt: 2 }}>
                <Field label={t('project.members.notes')}>
                  <Input.TextArea
                    autoSize={{ minRows: 2 }}
                    value={notes}
                    onChange={(e) => setNotes(e.target.value)}
                    disabled={!isEditable}
                  />
                </Field>
              </Box>
            </Box>
          </Box>
        ) : tab === 1 ? (
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2.5 }}>
            {canEdit && (
              <Box sx={{ p: 2, border: '1px solid', borderColor: 'divider', borderRadius: '12px', bgcolor: 'background.paper' }}>
                <Text variant="subtitle2" sx={{ mb: 1.5 }}>
                  {editingNote ? t('project.members.tracking.editTitle') : t('project.members.tracking.addTitle')}
                </Text>
                <Box sx={{ display: 'grid', gridTemplateColumns: THREE, gap: 1.5 }}>
                  <Field label={t('project.members.tracking.category')}>
                    <Select
                      value={noteCategory}
                      onChange={(value: string) => setNoteCategory(value as TrackingNoteCategory)}
                      options={TRACKING_CATEGORIES.map((cat) => ({
                        value: cat,
                        label: t(`project.members.tracking.categoryOption.${cat}`),
                      }))}
                    />
                  </Field>
                  <Field label={t('project.members.tracking.eventDate')}>
                    <Input type="date" value={noteDate} onChange={(e) => setNoteDate(e.target.value)} />
                  </Field>
                  <Box sx={{ display: 'flex', alignItems: 'center' }}>
                    <Checkbox checked={notePinned} onChange={(e) => setNotePinned(e.target.checked)}>
                      {t('project.members.tracking.isPinned')}
                    </Checkbox>
                  </Box>
                  <Box sx={WHOLE_ROW}>
                    <Field label={t('project.members.tracking.content')}>
                      <Input.TextArea
                        autoSize={{ minRows: 2 }}
                        value={noteContent}
                        onChange={(e) => setNoteContent(e.target.value)}
                      />
                    </Field>
                  </Box>
                  <Box sx={{ ...WHOLE_ROW, display: 'flex', justifyContent: 'flex-end', gap: 1 }}>
                    {editingNote && (
                      <Button size="small" onClick={handleCancelEditNote}>
                        {t('project.members.tracking.cancelEdit')}
                      </Button>
                    )}
                    <Button
                      size="small"
                      type="primary"
                      onClick={handleSubmitNote}
                      disabled={!noteContent.trim() || createNoteMutation.isPending || updateNoteMutation.isPending}
                    >
                      {editingNote ? t('project.members.tracking.saveBtn') : t('project.members.tracking.addBtn')}
                    </Button>
                  </Box>
                </Box>
              </Box>
            )}

            {!notesLoading && trackingNotes.length === 0 ? (
              <Alert type="info" showIcon title={t('project.members.tracking.empty')} />
            ) : (
              <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
                {trackingNotes.map((note) => (
                  <Box
                    key={note.id}
                    sx={{
                      p: 1.5,
                      border: '1px solid',
                      borderRadius: '12px',
                      borderColor: note.is_pinned ? 'primary.main' : 'divider',
                      bgcolor: note.is_pinned ? PINNED_FILL : 'background.paper',
                    }}
                  >
                    <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, mb: 0.75 }}>
                      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
                        {note.is_pinned && (
                          <Tag icon={<PinIcon aria-hidden />} color="blue" style={TAG}>
                            {t('project.members.tracking.pin')}
                          </Tag>
                        )}
                        <Tag variant="outlined" style={TAG}>
                          {t(`project.members.tracking.categoryOption.${note.category || 'general'}`)}
                        </Tag>
                        {note.event_date && (
                          <Text variant="caption" color="text.secondary">
                            {formatDate(note.event_date)}
                          </Text>
                        )}
                        <Text variant="caption" color="text.secondary">
                          {formatDateTime(note.updated_at)}
                        </Text>
                      </Box>
                      {canEdit && (
                        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
                          <Tooltip title={note.is_pinned ? t('project.members.tracking.unpin') : t('project.members.tracking.pin')}>
                            <Button
                              type="text"
                              size="small"
                              aria-label={note.is_pinned ? t('project.members.tracking.unpin') : t('project.members.tracking.pin')}
                              onClick={() => handleTogglePin(note)}
                              icon={
                                note.is_pinned ? (
                                  <PinIcon aria-hidden style={{ color: palette.primary.main }} />
                                ) : (
                                  <PinOutlinedIcon aria-hidden />
                                )
                              }
                            />
                          </Tooltip>
                          <Tooltip title={t('common.action.edit')}>
                            <Button
                              type="text"
                              size="small"
                              aria-label={t('common.action.edit')}
                              onClick={() => handleStartEditNote(note)}
                              icon={<EditIcon aria-hidden />}
                            />
                          </Tooltip>
                          <Tooltip title={t('common.action.delete')}>
                            <Button
                              type="text"
                              size="small"
                              danger
                              aria-label={t('common.action.delete')}
                              onClick={() => setDeletingNote(note)}
                              icon={<DeleteIcon aria-hidden />}
                            />
                          </Tooltip>
                        </Box>
                      )}
                    </Box>
                    <Text variant="body2" sx={{ whiteSpace: 'pre-wrap', wordBreak: 'break-word' }}>
                      {note.content}
                    </Text>
                  </Box>
                ))}
              </Box>
            )}
          </Box>
        ) : null}
        {tab === 2 && (
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
            {assignment?.notes && (
              <Box sx={{ p: 1.5, border: '1px solid', borderColor: 'divider', borderRadius: '12px', bgcolor: 'background.paper' }}>
                <Text variant="caption" color="text.secondary">
                  {t('project.members.audit.assignmentNotes')}
                </Text>
                <Text variant="body2" sx={{ whiteSpace: 'pre-wrap', wordBreak: 'break-word' }}>
                  {assignment.notes}
                </Text>
              </Box>
            )}
            {!changesLoading && auditRows.length === 0 ? (
              <Alert type="info" showIcon title={t('project.members.audit.empty')} />
            ) : (
              auditRows.map((row) => (
                <Box
                  key={row.id}
                  sx={{ p: 1.5, border: '1px solid', borderColor: 'divider', borderRadius: '12px', bgcolor: 'background.paper' }}
                >
                  <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap', mb: 0.75 }}>
                    <Tag style={TAG}>{t(`allocation.label.changeAction.${row.action}`, { defaultValue: row.action })}</Tag>
                    <Text variant="caption" color="text.secondary">
                      {formatDateTime(row.occurred_at)}
                    </Text>
                    {row.source === 'backfill' && (
                      <Tag variant="outlined" style={TAG}>{t('project.members.audit.backfill')}</Tag>
                    )}
                  </Box>
                  <Text variant="body2">
                    <ChangeSummary row={row} />
                  </Text>
                  <Text variant="caption" color="text.secondary">
                    {t('allocation.column.operator')}: {row.operator_name ?? t('allocation.label.unknownOperator')}
                    {row.remark ? ` · ${row.remark}` : ''}
                  </Text>
                </Box>
              ))
            )}
          </Box>
        )}
      </Modal>

      <ConfirmDialog
        open={!!deletingNote}
        title={t('common.action.delete')}
        message={t('project.members.tracking.confirmDelete')}
        confirmColor="error"
        confirmText={t('common.action.delete')}
        loading={deleteNoteMutation.isPending}
        onConfirm={() => deletingNote && deleteNoteMutation.mutate(deletingNote.id)}
        onCancel={() => setDeletingNote(null)}
      />
    </>
  )
}
