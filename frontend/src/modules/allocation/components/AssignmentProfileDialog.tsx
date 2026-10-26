import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import dayjs from 'dayjs'
import {
  Alert,
  Box,
  Button,
  Checkbox,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  FormControlLabel,
  Grid,
  IconButton,
  MenuItem,
  Paper,
  Tab,
  Tabs,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material'
import {
  Delete as DeleteIcon,
  Edit as EditIcon,
  PushPin as PinIcon,
  PushPinOutlined as PinOutlinedIcon,
} from '@mui/icons-material'
import { ConfirmDialog, useToast } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { apiErrorMessage } from '@/utils/apiError'
import { dateOnly, formatDate, formatDateTime } from '@/utils/date'
import {
  allocationApi,
  type AssignmentTrackingNote,
  type ProjectAssignment,
  type TrackingNoteCategory,
  type UpdateAssignmentRequest,
} from '../api'

const CERT_STATUS_OPTIONS = ['', '已认证', '待认证', '认证中', '免认证'] as const
const TRACKING_CATEGORIES: TrackingNoteCategory[] = ['general', 'cert', 'billing', 'transfer', 'onboarding']

interface Props {
  assignment: ProjectAssignment | null
  projectName?: string
  employeeName?: string
  employeeNo?: string
  initialTab?: 0 | 1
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

  const [tab, setTab] = useState<0 | 1>(initialTab)
  const [role, setRole] = useState('')
  const [projectLevel, setProjectLevel] = useState('')
  const [plannedLeave, setPlannedLeave] = useState('')
  const [externalEmployeeNo, setExternalEmployeeNo] = useState('')
  const [businessDomain, setBusinessDomain] = useState('')
  const [clientContact, setClientContact] = useState('')
  const [mentorName, setMentorName] = useState('')
  const [certStatus, setCertStatus] = useState('')
  const [plannedCertDate, setPlannedCertDate] = useState('')
  const [settlementEntity, setSettlementEntity] = useState('')
  const [notes, setNotes] = useState('')

  // Tracking note form state
  const [editingNote, setEditingNote] = useState<AssignmentTrackingNote | null>(null)
  const [noteCategory, setNoteCategory] = useState<TrackingNoteCategory>('general')
  const [noteDate, setNoteDate] = useState(() => dayjs().format('YYYY-MM-DD'))
  const [noteContent, setNoteContent] = useState('')
  const [notePinned, setNotePinned] = useState(false)
  const [deletingNote, setDeletingNote] = useState<AssignmentTrackingNote | null>(null)

  const id = assignment?.id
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
    setCertStatus(assignment.cert_status ?? '')
    setPlannedCertDate(dateOnly(assignment.planned_cert_date ?? '') || '')
    setSettlementEntity(assignment.settlement_entity ?? '')
    setNotes(assignment.notes ?? '')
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

  const refresh = () => {
    queryClient.invalidateQueries({ queryKey: ['allocations'] })
    queryClient.invalidateQueries({ queryKey: ['projects'] })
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
      cert_status: certStatus.trim(),
      planned_cert_date: plannedCertDate.trim(),
      settlement_entity: settlementEntity.trim(),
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

  const certOptionLabel = (val: string) => {
    switch (val) {
      case '':
        return t('project.members.certStatusOption.none')
      case '已认证':
        return t('project.members.certStatusOption.certified')
      case '待认证':
        return t('project.members.certStatusOption.pending')
      case '认证中':
        return t('project.members.certStatusOption.in_progress')
      case '免认证':
        return t('project.members.certStatusOption.exempt')
      default:
        return val
    }
  }

  return (
    <>
      <Dialog open onClose={onClose} maxWidth="md" fullWidth>
        <DialogTitle sx={{ pb: 1 }}>
          <Typography variant="h6" component="div">
            {t('project.members.editDialog.title', { name: empName })}
          </Typography>
          <Typography variant="caption" color="text.secondary">
            {t('project.members.editDialog.subtitle', { project: projName, employeeNo: empNo })}
          </Typography>
        </DialogTitle>

        <Box sx={{ px: 3, borderBottom: 1, borderColor: 'divider' }}>
          <Tabs value={tab} onChange={(_, v) => setTab(v)}>
            <Tab label={t('project.members.editDialog.tabProfile')} />
            <Tab label={t('project.members.editDialog.tabTracking', { count: trackingNotes.length })} />
          </Tabs>
        </Box>

        <DialogContent sx={{ pt: 2.5 }}>
          {tab === 0 ? (
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2.5 }}>
              <Box>
                <Typography variant="subtitle2" color="text.secondary" sx={{ mb: 1.5 }}>
                  {t('project.members.editDialog.sectionAssignment')}
                </Typography>
                <Grid container spacing={2}>
                  <Grid size={{ xs: 12, sm: 4 }}>
                    <TextField
                      label={t('project.members.role')}
                      value={role}
                      onChange={(e) => setRole(e.target.value)}
                      fullWidth
                      size="small"
                      disabled={!isEditable}
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 4 }}>
                    <TextField
                      label={t('project.members.level')}
                      value={projectLevel}
                      onChange={(e) => setProjectLevel(e.target.value)}
                      fullWidth
                      size="small"
                      disabled={!isEditable}
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 4 }}>
                    <TextField
                      label={t('project.members.plannedLeave')}
                      type="date"
                      value={plannedLeave}
                      onChange={(e) => setPlannedLeave(e.target.value)}
                      fullWidth
                      size="small"
                      disabled={!isEditable}
                      slotProps={{ inputLabel: { shrink: true } }}
                    />
                  </Grid>
                </Grid>
              </Box>

              <Divider />

              <Box>
                <Typography variant="subtitle2" color="text.secondary" sx={{ mb: 1.5 }}>
                  {t('project.members.editDialog.sectionClient')}
                </Typography>
                <Grid container spacing={2}>
                  <Grid size={{ xs: 12, sm: 3 }}>
                    <TextField
                      label={t('project.members.externalEmployeeNo')}
                      value={externalEmployeeNo}
                      onChange={(e) => setExternalEmployeeNo(e.target.value)}
                      fullWidth
                      size="small"
                      disabled={!isEditable}
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 3 }}>
                    <TextField
                      label={t('project.members.businessDomain')}
                      value={businessDomain}
                      onChange={(e) => setBusinessDomain(e.target.value)}
                      fullWidth
                      size="small"
                      disabled={!isEditable}
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 3 }}>
                    <TextField
                      label={t('project.members.clientContact')}
                      value={clientContact}
                      onChange={(e) => setClientContact(e.target.value)}
                      fullWidth
                      size="small"
                      disabled={!isEditable}
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 3 }}>
                    <TextField
                      label={t('project.members.mentorName')}
                      value={mentorName}
                      onChange={(e) => setMentorName(e.target.value)}
                      fullWidth
                      size="small"
                      disabled={!isEditable}
                    />
                  </Grid>
                </Grid>
              </Box>

              <Divider />

              <Box>
                <Typography variant="subtitle2" color="text.secondary" sx={{ mb: 1.5 }}>
                  {t('project.members.editDialog.sectionCertBilling')}
                </Typography>
                <Grid container spacing={2}>
                  <Grid size={{ xs: 12, sm: 4 }}>
                    <TextField
                      select
                      label={t('project.members.certStatus')}
                      value={certStatus}
                      onChange={(e) => setCertStatus(e.target.value)}
                      fullWidth
                      size="small"
                      disabled={!isEditable}
                    >
                      {CERT_STATUS_OPTIONS.map((opt) => (
                        <MenuItem key={opt || 'none'} value={opt}>
                          {certOptionLabel(opt)}
                        </MenuItem>
                      ))}
                      {certStatus && !CERT_STATUS_OPTIONS.includes(certStatus as (typeof CERT_STATUS_OPTIONS)[number]) && (
                        <MenuItem value={certStatus}>{certStatus}</MenuItem>
                      )}
                    </TextField>
                  </Grid>
                  <Grid size={{ xs: 12, sm: 4 }}>
                    <TextField
                      label={t('project.members.plannedCertDate')}
                      type="date"
                      value={plannedCertDate}
                      onChange={(e) => setPlannedCertDate(e.target.value)}
                      fullWidth
                      size="small"
                      disabled={!isEditable}
                      slotProps={{ inputLabel: { shrink: true } }}
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 4 }}>
                    <TextField
                      label={t('project.members.settlementEntity')}
                      value={settlementEntity}
                      onChange={(e) => setSettlementEntity(e.target.value)}
                      fullWidth
                      size="small"
                      disabled={!isEditable}
                    />
                  </Grid>
                  <Grid size={{ xs: 12 }}>
                    <TextField
                      label={t('project.members.notes')}
                      value={notes}
                      onChange={(e) => setNotes(e.target.value)}
                      fullWidth
                      multiline
                      minRows={2}
                      size="small"
                      disabled={!isEditable}
                    />
                  </Grid>
                </Grid>
              </Box>
            </Box>
          ) : (
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2.5 }}>
              {canEdit && (
                <Paper variant="outlined" sx={{ p: 2, borderRadius: 2 }}>
                  <Typography variant="subtitle2" sx={{ mb: 1.5 }}>
                    {editingNote ? t('project.members.tracking.editTitle') : t('project.members.tracking.addTitle')}
                  </Typography>
                  <Grid container spacing={1.5}>
                    <Grid size={{ xs: 12, sm: 4 }}>
                      <TextField
                        select
                        size="small"
                        fullWidth
                        label={t('project.members.tracking.category')}
                        value={noteCategory}
                        onChange={(e) => setNoteCategory(e.target.value as TrackingNoteCategory)}
                      >
                        {TRACKING_CATEGORIES.map((cat) => (
                          <MenuItem key={cat} value={cat}>
                            {t(`project.members.tracking.categoryOption.${cat}`)}
                          </MenuItem>
                        ))}
                      </TextField>
                    </Grid>
                    <Grid size={{ xs: 12, sm: 4 }}>
                      <TextField
                        type="date"
                        size="small"
                        fullWidth
                        label={t('project.members.tracking.eventDate')}
                        value={noteDate}
                        onChange={(e) => setNoteDate(e.target.value)}
                        slotProps={{ inputLabel: { shrink: true } }}
                      />
                    </Grid>
                    <Grid size={{ xs: 12, sm: 4 }} sx={{ display: 'flex', alignItems: 'center' }}>
                      <FormControlLabel
                        control={
                          <Checkbox
                            size="small"
                            checked={notePinned}
                            onChange={(e) => setNotePinned(e.target.checked)}
                          />
                        }
                        label={t('project.members.tracking.isPinned')}
                      />
                    </Grid>
                    <Grid size={{ xs: 12 }}>
                      <TextField
                        multiline
                        minRows={2}
                        size="small"
                        fullWidth
                        label={t('project.members.tracking.content')}
                        placeholder={t('project.members.tracking.contentPlaceholder')}
                        value={noteContent}
                        onChange={(e) => setNoteContent(e.target.value)}
                      />
                    </Grid>
                    <Grid size={{ xs: 12 }} sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1 }}>
                      {editingNote && (
                        <Button size="small" onClick={handleCancelEditNote}>
                          {t('project.members.tracking.cancelEdit')}
                        </Button>
                      )}
                      <Button
                        size="small"
                        variant="contained"
                        onClick={handleSubmitNote}
                        disabled={!noteContent.trim() || createNoteMutation.isPending || updateNoteMutation.isPending}
                      >
                        {editingNote ? t('project.members.tracking.saveBtn') : t('project.members.tracking.addBtn')}
                      </Button>
                    </Grid>
                  </Grid>
                </Paper>
              )}

              {!notesLoading && trackingNotes.length === 0 ? (
                <Alert severity="info">{t('project.members.tracking.empty')}</Alert>
              ) : (
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
                  {trackingNotes.map((note) => (
                    <Paper
                      key={note.id}
                      variant="outlined"
                      sx={{
                        p: 1.5,
                        borderRadius: 2,
                        borderColor: note.is_pinned ? 'primary.main' : 'divider',
                        bgcolor: note.is_pinned ? 'action.hover' : 'background.paper',
                      }}
                    >
                      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, mb: 0.75 }}>
                        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
                          {note.is_pinned && (
                            <Chip
                              icon={<PinIcon fontSize="small" />}
                              label={t('project.members.tracking.pin')}
                              color="primary"
                              size="small"
                            />
                          )}
                          <Chip
                            label={t(`project.members.tracking.categoryOption.${note.category || 'general'}`)}
                            size="small"
                            variant="outlined"
                          />
                          {note.event_date && (
                            <Typography variant="caption" color="text.secondary">
                              {formatDate(note.event_date)}
                            </Typography>
                          )}
                          <Typography variant="caption" color="text.secondary">
                            {formatDateTime(note.updated_at)}
                          </Typography>
                        </Box>
                        {canEdit && (
                          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
                            <Tooltip title={note.is_pinned ? t('project.members.tracking.unpin') : t('project.members.tracking.pin')}>
                              <IconButton size="small" onClick={() => handleTogglePin(note)}>
                                {note.is_pinned ? <PinIcon fontSize="small" color="primary" /> : <PinOutlinedIcon fontSize="small" />}
                              </IconButton>
                            </Tooltip>
                            <Tooltip title={t('common.action.edit')}>
                              <IconButton size="small" onClick={() => handleStartEditNote(note)}>
                                <EditIcon fontSize="small" />
                              </IconButton>
                            </Tooltip>
                            <Tooltip title={t('common.action.delete')}>
                              <IconButton size="small" color="error" onClick={() => setDeletingNote(note)}>
                                <DeleteIcon fontSize="small" />
                              </IconButton>
                            </Tooltip>
                          </Box>
                        )}
                      </Box>
                      <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap', wordBreak: 'break-word' }}>
                        {note.content}
                      </Typography>
                    </Paper>
                  ))}
                </Box>
              )}
            </Box>
          )}
        </DialogContent>

        <DialogActions>
          <Button onClick={onClose}>{t('common.action.close')}</Button>
          {tab === 0 && isEditable && (
            <Button variant="contained" onClick={handleSaveProfile} disabled={updateProfileMutation.isPending}>
              {t('project.members.editDialog.saveProfile')}
            </Button>
          )}
        </DialogActions>
      </Dialog>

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
