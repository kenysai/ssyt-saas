import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import dayjs from 'dayjs'
import { Alert, Button, Checkbox, Divider, Form, Input, Modal, Select, Tabs, Tag, Tooltip } from 'antd'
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
import { Box, Text } from '@/ui'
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

interface ProfileValues {
  role: string
  project_level: string
  planned_leave: string
  external_employee_no: string
  business_domain: string
  client_contact: string
  mentor_name: string
  notes: string
  cert_scope: 'project' | 'client'
  cert_level: string
  certified_at: string
}

interface NoteValues {
  category: TrackingNoteCategory
  event_date: string
  content: string
  is_pinned: boolean
}

// The profile boxes open on what the assignment already says; the certification boxes open empty.
function profileValues(a: ProjectAssignment): ProfileValues {
  return {
    role: a.role ?? '',
    project_level: a.project_level ?? '',
    planned_leave: dateOnly(a.planned_leave ?? '') || '',
    external_employee_no: a.external_employee_no ?? '',
    business_domain: a.business_domain ?? '',
    client_contact: a.client_contact ?? '',
    mentor_name: a.mentor_name ?? '',
    notes: a.notes ?? '',
    cert_scope: 'project',
    cert_level: '',
    certified_at: dayjs().format('YYYY-MM-DD'),
  }
}

// The note editor opens empty and dated today, or holds the note being edited.
function noteValues(note?: AssignmentTrackingNote | null): NoteValues {
  return {
    category: (note?.category as TrackingNoteCategory) || 'general',
    event_date: (note ? dateOnly(note.event_date ?? '') : '') || dayjs().format('YYYY-MM-DD'),
    content: note?.content ?? '',
    is_pinned: Boolean(note?.is_pinned),
  }
}

// The fill of a pinned note, which the palette has no name for (MUI's `action.hover`).
const PINNED_FILL = 'rgba(0, 0, 0, 0.04)'
// A tag in a row of tags: the row's gap sets the spacing.
const TAG = { marginInlineEnd: 0 } as const
// The old `Grid` rows: three fields to a row from `sm` up (or four), one below it.
const THREE = { xs: '1fr', sm: 'repeat(3, 1fr)' }
const FOUR = { xs: '1fr', sm: 'repeat(4, 1fr)' }
const WHOLE_ROW = { gridColumn: '1 / -1' }
// The sections space their own rows out; antd's item margin would be added on top of that spacing.
const NO_ITEM_MARGIN = { marginBottom: 0 }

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
  // The profile's boxes and the note being written live in forms of their own; of the values, only the tabs and the note
  // under edit are state here.
  const [profileForm] = Form.useForm<ProfileValues>()
  const [noteForm] = Form.useForm<NoteValues>()
  const certScope = Form.useWatch('cert_scope', profileForm) ?? 'project'
  const certLevel = Form.useWatch('cert_level', profileForm) ?? ''
  const certifiedAt = Form.useWatch('certified_at', profileForm) ?? ''
  const noteContent = Form.useWatch('content', noteForm) ?? ''

  // Certification inline form state (stored in employee_project_certifications / employee_client_certifications)
  const [certNotes, setCertNotes] = useState('')

  // Tracking note form state
  const [editingNote, setEditingNote] = useState<AssignmentTrackingNote | null>(null)
  const [deletingNote, setDeletingNote] = useState<AssignmentTrackingNote | null>(null)

  const id = assignment?.id
  const employeeId = assignment?.employee_id ?? 0
  const projectId = assignment?.project_id ?? 0
  const clientId = assignment?.project?.client_id ?? 0
  const clientName = clientLabel(assignment?.project?.client_short_name, assignment?.project?.client_name)

  useEffect(() => {
    if (!assignment) return
    setTab(initialTab)
    profileForm.setFieldsValue(profileValues(assignment))
    setCertNotes('')
    setEditingNote(null)
    noteForm.setFieldsValue(noteValues())
  }, [id, assignment, initialTab, profileForm, noteForm])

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
    mutationFn: (values: NoteValues) =>
      allocationApi.createTrackingNote({
        assignment_id: assignment!.id,
        employee_id: assignment!.employee_id,
        project_id: assignment!.project_id,
        category: values.category,
        event_date: values.event_date || undefined,
        content: values.content.trim(),
        is_pinned: values.is_pinned,
      }),
    onSuccess: () => {
      toast.success(t('project.members.tracking.createdSuccess'))
      noteForm.setFieldsValue({ content: '', is_pinned: false })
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
      noteForm.setFieldsValue({ content: '', is_pinned: false })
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
        noteForm.setFieldsValue({ content: '' })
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
      profileForm.setFieldsValue({ cert_level: '' })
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

  const handleSaveProfile = (values: ProfileValues) => {
    updateProfileMutation.mutate({
      role: values.role.trim(),
      project_level: values.project_level.trim(),
      planned_leave: values.planned_leave.trim(),
      external_employee_no: values.external_employee_no.trim(),
      business_domain: values.business_domain.trim(),
      client_contact: values.client_contact.trim(),
      mentor_name: values.mentor_name.trim(),
      notes: values.notes.trim(),
    })
  }

  const handleStartEditNote = (note: AssignmentTrackingNote) => {
    setEditingNote(note)
    noteForm.setFieldsValue(noteValues(note))
  }

  const handleCancelEditNote = () => {
    setEditingNote(null)
    noteForm.setFieldsValue(noteValues())
  }

  const handleSubmitNote = (values: NoteValues) => {
    if (!values.content.trim()) return
    if (editingNote) {
      updateNoteMutation.mutate({
        noteId: editingNote.id,
        payload: {
          category: values.category,
          event_date: values.event_date || '',
          content: values.content.trim(),
          is_pinned: values.is_pinned,
        },
      })
    } else {
      createNoteMutation.mutate(values)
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
                <Button key="save" type="primary" onClick={() => profileForm.submit()} disabled={updateProfileMutation.isPending}>
                  {t('project.members.editDialog.saveProfile')}
                </Button>,
              ]
            : []),
        ]}
      >
        <Tabs activeKey={String(tab)} onChange={(key) => setTab(Number(key) as 0 | 1 | 2)} items={tabItems} />

        {tab === 0 ? (
          <Form form={profileForm} layout="vertical" onFinish={handleSaveProfile} initialValues={profileValues(assignment)}>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2.5 }}>
            <Box>
              <Text variant="subtitle2" color="text.secondary" sx={{ mb: 1.5 }}>
                {t('project.members.editDialog.sectionAssignment')}
              </Text>
              <Box sx={{ display: 'grid', gridTemplateColumns: THREE, gap: 2 }}>
                <Form.Item name="role" label={t('project.members.role')} style={NO_ITEM_MARGIN}>
                  <Input disabled={!isEditable} />
                </Form.Item>
                <Form.Item name="project_level" label={t('project.members.level')} style={NO_ITEM_MARGIN}>
                  <Input disabled={!isEditable} />
                </Form.Item>
                <Form.Item name="planned_leave" label={t('project.members.plannedLeave')} style={NO_ITEM_MARGIN}>
                  <Input type="date" disabled={!isEditable} />
                </Form.Item>
              </Box>
            </Box>

            <Divider style={{ margin: 0 }} />

            <Box>
              <Text variant="subtitle2" color="text.secondary" sx={{ mb: 1.5 }}>
                {t('project.members.editDialog.sectionClient')}
              </Text>
              <Box sx={{ display: 'grid', gridTemplateColumns: FOUR, gap: 2 }}>
                <Form.Item name="external_employee_no" label={t('project.members.externalEmployeeNo')} style={NO_ITEM_MARGIN}>
                  <Input disabled={!isEditable} />
                </Form.Item>
                <Form.Item name="business_domain" label={t('project.members.businessDomain')} style={NO_ITEM_MARGIN}>
                  <Input disabled={!isEditable} />
                </Form.Item>
                <Form.Item name="client_contact" label={t('project.members.clientContact')} style={NO_ITEM_MARGIN}>
                  <Input disabled={!isEditable} />
                </Form.Item>
                <Form.Item name="mentor_name" label={t('project.members.mentorName')} style={NO_ITEM_MARGIN}>
                  <Input disabled={!isEditable} />
                </Form.Item>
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
                  <Form.Item name="cert_scope" label={t('project.members.certifications')} style={NO_ITEM_MARGIN}>
                    <Select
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
                  </Form.Item>
                  <Form.Item name="cert_level" label={t('project.members.editDialog.certLevel')} style={NO_ITEM_MARGIN}>
                    <Input placeholder="L1 / L2 / L3" />
                  </Form.Item>
                  <Form.Item name="certified_at" label={t('project.members.editDialog.certifiedAt')} style={NO_ITEM_MARGIN}>
                    <Input type="date" />
                  </Form.Item>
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
                <Form.Item name="notes" label={t('project.members.notes')} style={NO_ITEM_MARGIN}>
                  <Input.TextArea autoSize={{ minRows: 2 }} disabled={!isEditable} />
                </Form.Item>
              </Box>
            </Box>
          </Box>
          </Form>
        ) : tab === 1 ? (
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2.5 }}>
            {canEdit && (
              <Form form={noteForm} layout="vertical" onFinish={handleSubmitNote} initialValues={noteValues()}>
              <Box sx={{ p: 2, border: '1px solid', borderColor: 'divider', borderRadius: '12px', bgcolor: 'background.paper' }}>
                <Text variant="subtitle2" sx={{ mb: 1.5 }}>
                  {editingNote ? t('project.members.tracking.editTitle') : t('project.members.tracking.addTitle')}
                </Text>
                <Box sx={{ display: 'grid', gridTemplateColumns: THREE, gap: 1.5 }}>
                  <Form.Item name="category" label={t('project.members.tracking.category')} style={NO_ITEM_MARGIN}>
                    <Select
                      options={TRACKING_CATEGORIES.map((cat) => ({
                        value: cat,
                        label: t(`project.members.tracking.categoryOption.${cat}`),
                      }))}
                    />
                  </Form.Item>
                  <Form.Item name="event_date" label={t('project.members.tracking.eventDate')} style={NO_ITEM_MARGIN}>
                    <Input type="date" />
                  </Form.Item>
                  <Box sx={{ display: 'flex', alignItems: 'center' }}>
                    <Form.Item name="is_pinned" valuePropName="checked" noStyle>
                      <Checkbox>
                        {t('project.members.tracking.isPinned')}
                      </Checkbox>
                    </Form.Item>
                  </Box>
                  <Box sx={WHOLE_ROW}>
                    <Form.Item name="content" label={t('project.members.tracking.content')} style={NO_ITEM_MARGIN}>
                      <Input.TextArea autoSize={{ minRows: 2 }} />
                    </Form.Item>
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
                      onClick={() => noteForm.submit()}
                      disabled={!noteContent.trim() || createNoteMutation.isPending || updateNoteMutation.isPending}
                    >
                      {editingNote ? t('project.members.tracking.saveBtn') : t('project.members.tracking.addBtn')}
                    </Button>
                  </Box>
                </Box>
              </Box>
              </Form>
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
