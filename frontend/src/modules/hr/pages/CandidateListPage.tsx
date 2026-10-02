import { useState, useRef, useMemo, useCallback, useEffect } from 'react'
import {
  Box,
  Button,
  TextField,
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  IconButton,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  Drawer,
  Typography,
  Card,
  CardContent,
  Chip,
  InputAdornment,
  Grid,
  Stepper,
  Step,
  StepLabel,
  LinearProgress,
  Menu,
  ListItemIcon,
  ListItemText,
  Alert,
  Tabs,
  Tab,
} from '@mui/material'
import { Add as AddIcon, Search as SearchIcon, Refresh as RefreshIcon, Visibility as VisibilityIcon, Edit as EditIcon, Upload as UploadIcon, Download as DownloadIcon, Delete as DeleteIcon, MoreVert as MoreVertIcon, ArrowForward as ArrowForwardIcon, Cancel as CancelIcon, ViewKanban as ViewKanbanIcon, UploadFile as UploadFileIcon, AutoAwesome as AutoAwesomeIcon } from '@mui/icons-material'
import { GridColDef } from '@mui/x-data-grid'
import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router-dom'
import { candidateApi, jobApi, applicationApi, type Candidate, type CandidateAttachment, type ResumeScore, type ResumeAnalysis, type WorkExperienceItem, type EducationInfo, type ProjectItem } from '../api'
import { BatchUploadDialog } from '../components/BatchUploadDialog'
import { CandidateInterviewSection } from '../components/CandidateInterviewSection'
import { CandidateOfferSection } from '../components/CandidateOfferSection'
import { CandidateExamSection } from '../components/CandidateExamSection'
import { useToast, ConfirmDialog, DataTable, ListPageShell } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { apiErrorMessage } from '@/utils/password'

const candidateStatusColors: Record<string, 'default' | 'primary' | 'secondary' | 'error' | 'warning' | 'info' | 'success'> = {
  resume_uploaded: 'default',
  screening: 'primary',
  hr_intview: 'primary',
  internal_intview: 'primary',
  project_intview: 'primary',
  offer: 'warning',
  onboarding_confirmed: 'warning',
  hired: 'success',
  rejected: 'error',
  withdrawn: 'default',
}

// Workflow steps for visual progress
const workflowSteps = [
  'resume_uploaded',
  'screening',
  'hr_intview',
  'internal_intview',
  'project_intview',
  'offer',
  'onboarding_confirmed',
  'hired',
]

export function CandidateListPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()

  const candidateStatusText: Record<string, string> = useMemo(() => ({
    resume_uploaded: t('hr.candidate.status.resume_uploaded'),
    screening: t('hr.candidate.status.screening'),
    hr_intview: t('hr.candidate.status.hr_intview'),
    internal_intview: t('hr.candidate.status.internal_intview'),
    project_intview: t('hr.candidate.status.project_intview'),
    offer: t('hr.candidate.status.offer'),
    onboarding_confirmed: t('hr.candidate.status.onboarding_confirmed'),
    hired: t('hr.candidate.status.hired'),
    rejected: t('hr.candidate.status.rejected'),
    withdrawn: t('hr.candidate.status.withdrawn'),
  }), [t])

  const sourceText: Record<string, string> = useMemo(() => ({
    referral: t('hr.candidate.source.referral'),
    website: t('hr.candidate.source.website'),
    recruiter: t('hr.candidate.source.recruiter'),
    linkedin: t('hr.candidate.source.linkedin'),
    other: t('hr.candidate.source.other'),
  }), [t])

  const jobStatusText: Record<string, string> = {
    draft: t('hr.job.status.draft'),
    open: t('hr.job.status.open'),
    closed: t('hr.job.status.closed'),
    on_hold: t('hr.job.status.on_hold'),
    filled: t('hr.job.status.filled'),
  }

  // Valid status transitions
  const validTransitions: Record<string, { value: string; label: string }[]> = useMemo(() => ({
    resume_uploaded: [
      { value: 'screening', label: t('hr.candidate.transition.startScreening') },
      { value: 'rejected', label: t('hr.candidate.transition.reject') },
      { value: 'withdrawn', label: t('hr.candidate.transition.withdraw') },
    ],
    screening: [
      { value: 'hr_intview', label: t('hr.candidate.transition.scheduleHR') },
      { value: 'rejected', label: t('hr.candidate.transition.reject') },
      { value: 'withdrawn', label: t('hr.candidate.transition.withdraw') },
    ],
    hr_intview: [
      { value: 'internal_intview', label: t('hr.candidate.transition.scheduleInternal') },
      { value: 'rejected', label: t('hr.candidate.transition.reject') },
      { value: 'withdrawn', label: t('hr.candidate.transition.withdraw') },
    ],
    internal_intview: [
      { value: 'project_intview', label: t('hr.candidate.transition.scheduleProject') },
      { value: 'rejected', label: t('hr.candidate.transition.reject') },
      { value: 'withdrawn', label: t('hr.candidate.transition.withdraw') },
    ],
    project_intview: [
      { value: 'offer', label: t('hr.candidate.transition.sendOffer') },
      { value: 'rejected', label: t('hr.candidate.transition.reject') },
      { value: 'withdrawn', label: t('hr.candidate.transition.withdraw') },
    ],
    offer: [
      { value: 'onboarding_confirmed', label: t('hr.candidate.transition.confirmOnboarding') },
      { value: 'rejected', label: t('hr.candidate.transition.reject') },
      { value: 'withdrawn', label: t('hr.candidate.transition.withdraw') },
    ],
    onboarding_confirmed: [
      { value: 'hired', label: t('hr.candidate.transition.completeOnboarding') },
      { value: 'rejected', label: t('hr.candidate.transition.reject') },
      { value: 'withdrawn', label: t('hr.candidate.transition.withdraw') },
    ],
    hired: [],
    rejected: [],
    withdrawn: [],
  }), [t])

  const [searchName, setSearchName] = useState('')
  const [filterStatus, setFilterStatus] = useState<string>('')
  const [filterJobId, setFilterJobId] = useState<string>('')
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: 20 })
  const debouncedSearchName = useDebouncedValue(searchName)
  const [createModalVisible, setCreateModalVisible] = useState(false)
  const [editModalVisible, setEditModalVisible] = useState(false)
  const [detailDrawerOpen, setDetailDrawerOpen] = useState(false)
  const [selectedCandidate, setSelectedCandidate] = useState<Candidate | null>(null)
  const [deleteConfirm, setDeleteConfirm] = useState<Candidate | null>(null)
  const [stageChangeNote, setStageChangeNote] = useState('')
  const [uploadingFile, setUploadingFile] = useState(false)
  const [uploadProgress, setUploadProgress] = useState(0)
  const fileInputRef = useRef<HTMLInputElement>(null)
  const [statusMenuAnchor, setStatusMenuAnchor] = useState<null | HTMLElement>(null)
  const [statusMenuCandidate, setStatusMenuCandidate] = useState<Candidate | null>(null)
  const [analyzingResume, setAnalyzingResume] = useState(false)
  const [batchUploadOpen, setBatchUploadOpen] = useState(false)
  const [formData, setFormData] = useState({
    name: '',
    phone: '',
    email: '',
    source: '',
    current_company: '',
    current_title: '',
    experience: '',
    expected_salary: '',
    resume_url: '',
    notes: '',
    job_id: '',
  })
  const toast = useToast()
  const queryClient = useQueryClient()
  const canEditHr = useAuthStore(s => s.hasPermission)('hr:edit')

  // "New Candidate" dialog: upload-resume tab is the default, manual form is
  // the fallback. The upload tab is itself a two-step analyze→review flow so
  // AI extraction happens once and the human confirms before import.
  const [createTab, setCreateTab] = useState<'manual' | 'upload'>('upload')
  const [createStep, setCreateStep] = useState<'select' | 'review'>('select')
  const [uploadResumeFile, setUploadResumeFile] = useState<File | null>(null)
  const [uploadResumeSource, setUploadResumeSource] = useState('')
  const [uploadResumeJobId, setUploadResumeJobId] = useState('')
  const [uploadResumeSubmitting, setUploadResumeSubmitting] = useState(false)
  const [uploadResumeAnalyzing, setUploadResumeAnalyzing] = useState(false)
  const [uploadResumeScore, setUploadResumeScore] = useState<ResumeScore | null>(null)
  const [uploadResumeAnalysis, setUploadResumeAnalysis] = useState<ResumeAnalysis | null>(null)
  const [uploadResumeDuplicate, setUploadResumeDuplicate] = useState<Candidate | null>(null)
  const [reviewFormData, setReviewFormData] = useState({
    name: '',
    phone: '',
    email: '',
    current_company: '',
    current_title: '',
    experience: '',
    expected_salary: '',
    notes: '',
  })
  const uploadResumeInputRef = useRef<HTMLInputElement>(null)

  const resetPage = () => setPaginationModel(m => ({ ...m, page: 0 }))

  const { data: candidatesData, isFetching: loading, isError: listError } = useQuery({
    queryKey: ['candidates', { name: debouncedSearchName, status: filterStatus, job_id: filterJobId }, paginationModel],
    queryFn: () => candidateApi.list({
      name: debouncedSearchName || undefined,
      status: filterStatus || undefined,
      job_id: filterJobId ? Number(filterJobId) : undefined,
      page: paginationModel.page + 1,
      page_size: paginationModel.pageSize,
    }),
    placeholderData: keepPreviousData,
  })
  useEffect(() => {
    if (listError) toast.error(t('hr.candidate.toast.loadFailed'))
  }, [listError, toast, t])
  const candidates = candidatesData?.success ? candidatesData.data.items : []
  const total = candidatesData?.success ? candidatesData.data.total : 0

  // Job options for the filter / create / edit selects. 1000 = backend page_size cap.
  const { data: jobsData } = useQuery({
    queryKey: ['jobs', 'options'],
    queryFn: () => jobApi.list({ page_size: 1000 }),
  })
  const jobs = jobsData?.success ? jobsData.data.items : []

  const { data: trackLogsData } = useQuery({
    queryKey: ['candidates', selectedCandidate?.id, 'trackLogs'],
    queryFn: () => candidateApi.getTrackLogs(selectedCandidate!.id),
    enabled: detailDrawerOpen && !!selectedCandidate,
  })
  const trackLogs = trackLogsData?.success ? trackLogsData.data.items || [] : []

  const { data: attachmentsData } = useQuery({
    queryKey: ['candidates', selectedCandidate?.id, 'attachments'],
    queryFn: () => candidateApi.getAttachments(selectedCandidate!.id),
    enabled: detailDrawerOpen && !!selectedCandidate,
  })
  const attachments: CandidateAttachment[] = attachmentsData?.success ? attachmentsData.data || [] : []

  const invalidateCandidates = () => queryClient.invalidateQueries({ queryKey: ['candidates'] })

  // Re-fetch the candidate shown in the drawer so it reflects the latest server state.
  const refreshSelectedCandidate = async (candidateId: number) => {
    try {
      const updated = await candidateApi.get(candidateId)
      if (updated.success && updated.data) {
        setSelectedCandidate(updated.data)
      }
    } catch {
      // keep the previous snapshot
    }
  }

  const handleFileUpload = async (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    if (!file || !selectedCandidate) return

    setUploadingFile(true)
    setUploadProgress(0)

    try {
      const uploadForm = new FormData()
      uploadForm.append('file', file)
      uploadForm.append('name', file.name)
      uploadForm.append('file_type', file.name.toLowerCase().endsWith('.pdf') ? 'resume' : 'other')

      // Simulate progress for UX
      const progressInterval = setInterval(() => {
        setUploadProgress(prev => Math.min(prev + 10, 90))
      }, 100)

      const res = await candidateApi.uploadAttachment(selectedCandidate.id, uploadForm)

      clearInterval(progressInterval)
      setUploadProgress(100)

      if (res.success) {
        toast.success(t('hr.candidate.toast.uploadSuccess'))
        // Refreshes list, track logs and attachments; refresh the drawer
        // candidate too so resume_url updates if it's a resume.
        invalidateCandidates()
        await refreshSelectedCandidate(selectedCandidate.id)
      } else {
        toast.error(res.error?.message || t('hr.candidate.toast.uploadFailed'))
      }
    } catch {
      toast.error(t('hr.candidate.toast.uploadFailed'))
    } finally {
      setUploadingFile(false)
      setUploadProgress(0)
      if (fileInputRef.current) {
        fileInputRef.current.value = ''
      }
    }
  }

  const deleteAttachmentMutation = useMutation({
    mutationFn: ({ candidateId, attachmentId }: { candidateId: number; attachmentId: number }) =>
      candidateApi.deleteAttachment(candidateId, attachmentId),
    onSuccess: () => {
      toast.success(t('hr.candidate.toast.deleteAttachSuccess'))
      invalidateCandidates()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('hr.candidate.toast.deleteAttachFailed'))),
  })

  const handleDownloadAttachment = async (attachment: CandidateAttachment) => {
    try {
      const blob = await candidateApi.downloadAttachment(attachment.candidate_id, attachment.id)
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = attachment.name
      document.body.appendChild(a)
      a.click()
      a.remove()
      URL.revokeObjectURL(url)
    } catch {
      toast.error(t('hr.candidate.toast.downloadAttachFailed'))
    }
  }

  const handleDeleteAttachment = (attachment: CandidateAttachment) => {
    if (!selectedCandidate) return
    deleteAttachmentMutation.mutate({ candidateId: selectedCandidate.id, attachmentId: attachment.id })
  }

  const parseResumeScore = (candidate: Candidate): ResumeScore | null => {
    if (!candidate.ai_parsed_info) return null
    try {
      return JSON.parse(candidate.ai_parsed_info) as ResumeScore
    } catch {
      return null
    }
  }

  const parseWorkExperience = (candidate: Candidate): WorkExperienceItem[] => {
    if (!candidate.work_experience) return []
    try { return JSON.parse(candidate.work_experience) as WorkExperienceItem[] } catch { return [] }
  }

  const parseEducation = (candidate: Candidate): EducationInfo | null => {
    if (!candidate.ai_education) return null
    try { return JSON.parse(candidate.ai_education) as EducationInfo } catch { return null }
  }

  const parseProjects = (candidate: Candidate): ProjectItem[] => {
    if (!candidate.project_experience) return []
    try { return JSON.parse(candidate.project_experience) as ProjectItem[] } catch { return [] }
  }

  const handleAnalyzeResume = async () => {
    if (!selectedCandidate) return
    setAnalyzingResume(true)
    try {
      const res = await candidateApi.analyzeResume(selectedCandidate.id)
      if (res.success) {
        toast.success(t('hr.candidate.toast.analyzeSuccess'))
        invalidateCandidates()
        await refreshSelectedCandidate(selectedCandidate.id)
      } else {
        toast.error(res.error?.message || t('hr.candidate.toast.analyzeFailed'))
      }
    } catch {
      toast.error(t('hr.candidate.toast.analyzeFailed'))
    } finally {
      setAnalyzingResume(false)
    }
  }

  const handleStatusMenuOpen = useCallback((event: React.MouseEvent<HTMLElement>, candidate: Candidate) => {
    setStatusMenuAnchor(event.currentTarget)
    setStatusMenuCandidate(candidate)
  }, [])

  const handleStatusMenuClose = () => {
    setStatusMenuAnchor(null)
    setStatusMenuCandidate(null)
  }

  const handleQuickStatusChange = (toStage: string) => {
    if (!statusMenuCandidate) return
    changeStageMutation.mutate({ candidateId: statusMenuCandidate.id, toStage })
    handleStatusMenuClose()
  }

  const createMutation = useMutation({
    mutationFn: async (data: typeof formData) => {
      const res = await candidateApi.create({
        name: data.name,
        phone: data.phone,
        email: data.email || undefined,
        source: data.source,
        current_company: data.current_company || undefined,
        current_title: data.current_title || undefined,
        experience: data.experience ? Number(data.experience) : undefined,
        expected_salary: data.expected_salary ? Number(data.expected_salary) : undefined,
        resume_url: data.resume_url || undefined,
        notes: data.notes || undefined,
      })
      // If job_id is selected, create an application
      if (data.job_id && res.data) {
        await applicationApi.create({
          candidate_id: res.data.id,
          job_id: Number(data.job_id),
        })
      }
      return res
    },
    onSuccess: () => {
      toast.success(t('hr.candidate.toast.createSuccess'))
      setCreateModalVisible(false)
      resetForm()
      invalidateCandidates()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('hr.candidate.toast.createFailed'))),
  })

  const handleCreate = () => {
    if (!formData.name || !formData.phone || !formData.source) {
      toast.error(t('common.toast.requiredFields'))
      return
    }
    createMutation.mutate(formData)
  }

  const closeCreateModal = () => {
    setCreateModalVisible(false)
    setCreateTab('upload')
    setCreateStep('select')
    resetForm()
    setUploadResumeFile(null)
    setUploadResumeSource('')
    setUploadResumeJobId('')
    setUploadResumeScore(null)
    setUploadResumeAnalysis(null)
    setUploadResumeDuplicate(null)
    setReviewFormData({
      name: '',
      phone: '',
      email: '',
      current_company: '',
      current_title: '',
      experience: '',
      expected_salary: '',
      notes: '',
    })
    if (uploadResumeInputRef.current) uploadResumeInputRef.current.value = ''
  }

  // Step 1 → Step 2: run AI analysis once, pre-fill the review form from the
  // extracted basics, and surface a duplicate warning if the phone already
  // exists - nothing is persisted yet.
  const handleAnalyzeUploadResume = async () => {
    if (!uploadResumeFile) {
      toast.error(t('hr.candidate.createTab.fileRequired'))
      return
    }
    if (!uploadResumeSource) {
      toast.error(t('hr.candidate.createTab.sourceRequired'))
      return
    }

    setUploadResumeAnalyzing(true)
    try {
      const res = await candidateApi.analyzeResumePreview(
        uploadResumeFile,
        uploadResumeJobId ? Number(uploadResumeJobId) : undefined
      )
      if (res.success && res.data) {
        if (res.data.duplicate) {
          setUploadResumeDuplicate(res.data.existing_candidate || null)
          setUploadResumeScore(null)
          setUploadResumeAnalysis(null)
        } else {
          setUploadResumeDuplicate(null)
          setUploadResumeScore(res.data.score || null)
          setUploadResumeAnalysis(res.data.analysis || null)
          const basics = res.data.basics
          const score = res.data.score
          // Pre-fill notes with a condensed AI summary (core advantages + risk
          // warnings) so the reviewer has context without expanding the score
          // card below; still freely editable before import.
          const notesParts: string[] = []
          if (score?.core_advantages?.length) {
            notesParts.push(
              `【${t('hr.candidate.detail.coreAdvantages')}】\n` +
                score.core_advantages.map((a) => `- ${a}`).join('\n')
            )
          }
          if (score?.risk_warnings?.length) {
            notesParts.push(
              `【${t('hr.candidate.detail.riskWarnings')}】\n` +
                score.risk_warnings.map((r) => `- ${r}`).join('\n')
            )
          }
          setReviewFormData({
            name: basics?.name || '',
            phone: basics?.phone || '',
            email: basics?.email || '',
            current_company: score?.current_company || '',
            current_title: score?.current_title || '',
            experience: basics?.years_of_experience ? String(basics.years_of_experience) : '',
            expected_salary: score?.expected_salary ? String(score.expected_salary) : '',
            notes: notesParts.join('\n\n'),
          })
        }
        setCreateStep('review')
      } else {
        toast.error(res.error?.message || t('hr.candidate.toast.analyzeFailed'))
      }
    } catch (err: unknown) {
      const message = apiErrorMessage(err, '')
      if (message.includes('too short')) {
        toast.error(t('hr.candidate.createTab.tooShortError'))
      } else {
        toast.error(message || t('hr.candidate.toast.analyzeFailed'))
      }
    } finally {
      setUploadResumeAnalyzing(false)
    }
  }

  const handleBackToSelectStep = () => {
    setCreateStep('select')
    setUploadResumeDuplicate(null)
  }

  // Step 2 → commit: send the human-reviewed field values as overrides plus
  // the already-computed analysis, so the AI is not re-run.
  const handleConfirmUploadCreate = async () => {
    if (!uploadResumeFile || !uploadResumeSource) return
    if (!reviewFormData.name || !reviewFormData.phone) {
      toast.error(t('common.toast.requiredFields'))
      return
    }

    setUploadResumeSubmitting(true)
    try {
      const res = await candidateApi.uploadCreate(
        uploadResumeFile,
        uploadResumeSource,
        uploadResumeJobId ? Number(uploadResumeJobId) : undefined,
        reviewFormData,
        uploadResumeAnalysis || undefined
      )
      if (res.success && res.data) {
        const score = res.data.score?.total_score
        toast.success(
          score != null
            ? t('hr.candidate.createTab.successWithScore', { score })
            : t('hr.candidate.createTab.successNoScore')
        )
        closeCreateModal()
        invalidateCandidates()
      } else {
        toast.error(res.error?.message || t('hr.candidate.toast.createFailed'))
      }
    } catch (err: unknown) {
      const message = apiErrorMessage(err, '')
      const status = (err as { response?: { status?: number } })?.response?.status
      if (status === 409) {
        const nameMatch = message.match(/name=([^)]+)/)
        const name = nameMatch ? nameMatch[1].trim() : ''
        toast.error(t('hr.candidate.createTab.duplicateError', { name }))
      } else if (message.includes('phone number') || message.includes('phone')) {
        toast.error(t('hr.candidate.createTab.noPhoneError'))
      } else if (message.includes('too short')) {
        toast.error(t('hr.candidate.createTab.tooShortError'))
      } else {
        toast.error(message || t('hr.candidate.toast.createFailed'))
      }
    } finally {
      setUploadResumeSubmitting(false)
    }
  }

  const updateMutation = useMutation({
    mutationFn: async ({ candidate, data }: { candidate: Candidate; data: typeof formData }) => {
      await candidateApi.update(candidate.id, {
        name: data.name,
        phone: data.phone,
        email: data.email || undefined,
        current_company: data.current_company || undefined,
        current_title: data.current_title || undefined,
        experience: data.experience ? Number(data.experience) : undefined,
        expected_salary: data.expected_salary ? Number(data.expected_salary) : undefined,
        resume_url: data.resume_url || undefined,
        notes: data.notes || undefined,
      })
      // Handle job association change
      const currentApp = candidate.applications?.[0]
      const currentJobId = currentApp?.job_id || null
      const newJobId = data.job_id ? Number(data.job_id) : null

      if (newJobId !== currentJobId) {
        try {
          // Delete old application if exists
          if (currentApp) {
            await applicationApi.delete(currentApp.id)
          }
          // Create new application if job selected
          if (newJobId) {
            await applicationApi.create({
              candidate_id: candidate.id,
              job_id: newJobId,
            })
          }
        } catch (appError) {
          console.error('Failed to update application:', appError)
          toast.warning(t('hr.candidate.toast.jobUpdateFailed'))
        }
      }
    },
    onSuccess: (_, { candidate }) => {
      toast.success(t('hr.candidate.toast.updateSuccess'))
      setEditModalVisible(false)
      invalidateCandidates()
      refreshSelectedCandidate(candidate.id)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('hr.candidate.toast.updateFailed'))),
  })

  const handleEdit = () => {
    if (!selectedCandidate || !formData.name || !formData.phone) {
      toast.error(t('common.toast.requiredFields'))
      return
    }
    updateMutation.mutate({ candidate: selectedCandidate, data: formData })
  }

  const handleViewDetail = useCallback((candidate: Candidate) => {
    setSelectedCandidate(candidate)
    setDetailDrawerOpen(true)
  }, [])

  const handleOpenEdit = useCallback((candidate: Candidate) => {
    setSelectedCandidate(candidate)
    // Get the first application's job_id if exists
    const currentJobId = candidate.applications?.[0]?.job_id
    setFormData({
      name: candidate.name,
      phone: candidate.phone,
      email: candidate.email || '',
      source: candidate.source,
      current_company: candidate.current_company || '',
      current_title: candidate.current_title || '',
      experience: candidate.experience ? String(candidate.experience) : '',
      expected_salary: candidate.expected_salary ? String(candidate.expected_salary) : '',
      resume_url: candidate.resume_url || '',
      notes: candidate.notes || '',
      job_id: currentJobId ? String(currentJobId) : '',
    })
    setEditModalVisible(true)
  }, [])

  const changeStageMutation = useMutation({
    mutationFn: ({ candidateId, toStage, note }: { candidateId: number; toStage: string; note?: string }) =>
      candidateApi.changeStage(candidateId, { to_stage: toStage, note }),
    onSuccess: (_, { candidateId }) => {
      toast.success(t('hr.candidate.toast.stageSuccess'))
      // Also refreshes the drawer's track logs (keyed under ['candidates', id, ...]).
      invalidateCandidates()
      if (selectedCandidate?.id === candidateId) {
        refreshSelectedCandidate(candidateId)
      }
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('hr.candidate.toast.stageFailed'))),
  })

  const resetForm = () => {
    setFormData({
      name: '',
      phone: '',
      email: '',
      source: '',
      current_company: '',
      current_title: '',
      experience: '',
      expected_salary: '',
      resume_url: '',
      notes: '',
      job_id: '',
    })
  }

  // Get workflow step index
  const getActiveStep = (status: string) => {
    const idx = workflowSteps.indexOf(status)
    return idx >= 0 ? idx : 0
  }

  const columns: GridColDef[] = useMemo(() => [
    { field: 'name', headerName: t('hr.candidate.column.name'), width: 100 },
    { field: 'phone', headerName: t('hr.candidate.column.phone'), width: 130 },
    { field: 'email', headerName: t('hr.candidate.column.email'), flex: 1.5, minWidth: 150, valueGetter: (value) => value || '-' },
    { field: 'source', headerName: t('hr.candidate.column.source'), width: 100, valueGetter: (value) => sourceText[value] || value },
    {
      field: 'status',
      headerName: t('hr.candidate.column.status'),
      width: 120,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Chip label={candidateStatusText[params.value] || params.value} color={candidateStatusColors[params.value] || 'default'} size="small" />
        </Box>
      ),
    },
    {
      field: 'job',
      headerName: t('hr.candidate.column.linkedJob'),
      flex: 1,
      minWidth: 120,
      valueGetter: (_, row) => {
        const app = row.applications?.[0]
        return app?.job?.title || '-'
      },
    },
    { field: 'current_company', headerName: t('hr.candidate.column.currentCompany'), width: 150, valueGetter: (value) => value || '-' },
    {
      field: 'expected_salary',
      headerName: t('hr.candidate.column.expectedSalary'),
      width: 120,
      valueGetter: (_, row) => row.expected_salary ? `${row.expected_salary}${row.currency || 'CNY'}` : '-',
    },
    { field: 'created_at', headerName: t('hr.candidate.column.createdAt'), width: 160, valueGetter: (value) => (value as string)?.slice(0, 10) || '-' },
    {
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 200,
      sortable: false,
      renderCell: (params) => {
        const row = params.row as Candidate
        const transitions = validTransitions[row.status] || []
        const canEdit = !['offer', 'onboarding_confirmed', 'hired'].includes(row.status)
        return (
          <Box sx={{ display: 'flex', gap: 0.5, alignItems: 'center', height: '100%' }}>
            <IconButton size="small" onClick={() => handleViewDetail(row)} title={t('common.action.viewDetail')}>
              <VisibilityIcon fontSize="small" />
            </IconButton>
            {canEditHr && canEdit && (
              <IconButton size="small" onClick={() => handleOpenEdit(row)} title={t('common.action.edit')}>
                <EditIcon fontSize="small" />
              </IconButton>
            )}
            {canEditHr && transitions.length > 0 && (
              <IconButton size="small" onClick={(e) => handleStatusMenuOpen(e, row)} title={t('hr.candidate.action.quickOp')}>
                <MoreVertIcon fontSize="small" />
              </IconButton>
            )}
          </Box>
        )
      },
    },
  ], [t, sourceText, candidateStatusText, validTransitions, canEditHr, handleViewDetail, handleOpenEdit, handleStatusMenuOpen])

  return (
    <ListPageShell
      actions={
        <>
          <Button startIcon={<ViewKanbanIcon />} onClick={() => navigate('/hr/candidates/kanban')}>{t('common.action.kanbanView')}</Button>
          <Button startIcon={<RefreshIcon />} onClick={invalidateCandidates}>{t('common.action.refresh')}</Button>
          {canEditHr && (
            <>
              <Button variant="outlined" startIcon={<UploadFileIcon />} onClick={() => setBatchUploadOpen(true)}>{t('hr.candidate.action.batchUpload')}</Button>
              <Button variant="contained" startIcon={<AddIcon />} onClick={() => setCreateModalVisible(true)}>{t('hr.candidate.action.create')}</Button>
            </>
          )}
        </>
      }
      filters={
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 2, alignItems: 'center' }}>
          <TextField
            placeholder={t('hr.candidate.filter.searchName')}
            size="small"
            value={searchName}
            onChange={(e) => { setSearchName(e.target.value); resetPage() }}
            slotProps={{
              input: {
                startAdornment: (
                  <InputAdornment position="start">
                    <SearchIcon />
                  </InputAdornment>
                ),
              },
            }}
          />
          <FormControl size="small" sx={{ minWidth: 150 }}>
            <InputLabel>{t('common.label.status')}</InputLabel>
            <Select value={filterStatus} label={t('common.label.status')} onChange={(e) => { setFilterStatus(e.target.value); resetPage() }}>
              <MenuItem value="">{t('common.label.all')}</MenuItem>
              {Object.entries(candidateStatusText).map(([value, label]) => (
                <MenuItem key={value} value={value}>{label}</MenuItem>
              ))}
            </Select>
          </FormControl>
          <FormControl size="small" sx={{ minWidth: 200 }}>
            <InputLabel>{t('hr.candidate.filter.linkedJob')}</InputLabel>
            <Select value={filterJobId} label={t('hr.candidate.filter.linkedJob')} onChange={(e) => { setFilterJobId(e.target.value); resetPage() }}>
              <MenuItem value="">{t('common.label.all')}</MenuItem>
              {jobs.map((job) => (
                <MenuItem key={job.id} value={job.id}>
                  {job.title} {job.department?.name ? `(${job.department.name})` : ''}
                </MenuItem>
              ))}
            </Select>
          </FormControl>
        </Box>
      }
    >
      <DataTable
        rows={candidates}
        columns={columns}
        rowCount={total}
        paginationMode="server"
        paginationModel={paginationModel}
        onPaginationModelChange={setPaginationModel}
        loading={loading}
      />

      {/* Create Dialog */}
      <Dialog open={createModalVisible} onClose={closeCreateModal} maxWidth="md" fullWidth>
        <DialogTitle>{t('hr.candidate.dialog.create')}</DialogTitle>
        <Tabs value={createTab} onChange={(_, v) => { setCreateTab(v); setCreateStep('select') }} sx={{ px: 3, borderBottom: 1, borderColor: 'divider' }}>
          <Tab label={t('hr.candidate.createTab.uploadResume')} value="upload" />
          <Tab label={t('hr.candidate.createTab.manual')} value="manual" />
        </Tabs>
        {createTab === 'manual' ? (
          <>
            <DialogContent>
              <Box sx={{ pt: 1 }}>
                <Grid container spacing={2}>
                  <Grid size={{ xs: 12, sm: 6 }}>
                    <TextField
                      label={t('hr.candidate.field.name')}
                      required
                      value={formData.name}
                      onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                      fullWidth
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 6 }}>
                    <TextField
                      label={t('hr.candidate.field.phone')}
                      required
                      value={formData.phone}
                      onChange={(e) => setFormData({ ...formData, phone: e.target.value })}
                      fullWidth
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 6 }}>
                    <TextField
                      label={t('hr.candidate.field.email')}
                      value={formData.email}
                      onChange={(e) => setFormData({ ...formData, email: e.target.value })}
                      fullWidth
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 6 }}>
                    <FormControl fullWidth required>
                      <InputLabel>{t('hr.candidate.field.source')}</InputLabel>
                      <Select
                        value={formData.source}
                        label={t('hr.candidate.field.source')}
                        onChange={(e) => setFormData({ ...formData, source: e.target.value })}
                      >
                        {Object.entries(sourceText).map(([value, label]) => (
                          <MenuItem key={value} value={value}>{label}</MenuItem>
                        ))}
                      </Select>
                    </FormControl>
                  </Grid>
                  <Grid size={{ xs: 12, sm: 6 }}>
                    <TextField
                      label={t('hr.candidate.field.currentCompany')}
                      value={formData.current_company}
                      onChange={(e) => setFormData({ ...formData, current_company: e.target.value })}
                      fullWidth
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 6 }}>
                    <TextField
                      label={t('hr.candidate.field.currentTitle')}
                      value={formData.current_title}
                      onChange={(e) => setFormData({ ...formData, current_title: e.target.value })}
                      fullWidth
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 6 }}>
                    <TextField
                      label={t('hr.candidate.field.experience')}
                      type="number"
                      value={formData.experience}
                      onChange={(e) => setFormData({ ...formData, experience: e.target.value })}
                      fullWidth
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 6 }}>
                    <TextField
                      label={t('hr.candidate.field.expectedSalary')}
                      type="number"
                      value={formData.expected_salary}
                      onChange={(e) => setFormData({ ...formData, expected_salary: e.target.value })}
                      fullWidth
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 6 }}>
                    <FormControl fullWidth>
                      <InputLabel>{t('hr.candidate.field.linkedJob')}</InputLabel>
                      <Select
                        value={formData.job_id}
                        label={t('hr.candidate.field.linkedJob')}
                        onChange={(e) => setFormData({ ...formData, job_id: e.target.value })}
                      >
                        <MenuItem value="">{t('common.label.none')}</MenuItem>
                        {jobs.map((job) => (
                          <MenuItem key={job.id} value={job.id}>
                            {job.title} {job.department?.name ? `(${job.department.name})` : ''} [{jobStatusText[job.status] || job.status}]
                          </MenuItem>
                        ))}
                      </Select>
                    </FormControl>
                  </Grid>
                  <Grid size={{ xs: 12 }}>
                    <TextField
                      label={t('hr.candidate.field.resumeUrl')}
                      value={formData.resume_url}
                      onChange={(e) => setFormData({ ...formData, resume_url: e.target.value })}
                      fullWidth
                      helperText={t('hr.candidate.field.resumeUrlHelper')}
                    />
                  </Grid>
                  <Grid size={{ xs: 12 }}>
                    <TextField
                      label={t('hr.candidate.field.notes')}
                      multiline
                      rows={3}
                      value={formData.notes}
                      onChange={(e) => setFormData({ ...formData, notes: e.target.value })}
                      fullWidth
                    />
                  </Grid>
                </Grid>
              </Box>
            </DialogContent>
            <DialogActions>
              <Button onClick={closeCreateModal}>{t('common.action.cancel')}</Button>
              <Button variant="contained" onClick={handleCreate} disabled={createMutation.isPending}>{t('common.action.create')}</Button>
            </DialogActions>
          </>
        ) : createStep === 'select' ? (
          <>
            <DialogContent>
              <Box sx={{ pt: 1 }}>
                <Grid container spacing={2}>
                  <Grid size={{ xs: 12 }}>
                    <Typography variant="body2" color="text.secondary" sx={{ mb: 1 }}>
                      {t('hr.candidate.createTab.helper')}
                    </Typography>
                    <input
                      type="file"
                      ref={uploadResumeInputRef}
                      onChange={(e) => setUploadResumeFile(e.target.files?.[0] || null)}
                      accept=".pdf,.docx,.txt"
                      style={{ display: 'none' }}
                    />
                    <Button
                      variant="outlined"
                      startIcon={<UploadFileIcon />}
                      onClick={() => uploadResumeInputRef.current?.click()}
                      disabled={uploadResumeAnalyzing}
                    >
                      {t('hr.candidate.createTab.selectFile')}
                    </Button>
                    {uploadResumeFile && (
                      <Typography variant="body2" sx={{ mt: 1 }}>
                        {t('hr.candidate.createTab.selectedFile', { name: uploadResumeFile.name })}
                      </Typography>
                    )}
                  </Grid>
                  <Grid size={{ xs: 12, sm: 6 }}>
                    <FormControl fullWidth required>
                      <InputLabel>{t('hr.candidate.field.source')}</InputLabel>
                      <Select
                        value={uploadResumeSource}
                        label={t('hr.candidate.field.source')}
                        onChange={(e) => setUploadResumeSource(e.target.value)}
                        disabled={uploadResumeAnalyzing}
                      >
                        {Object.entries(sourceText).map(([value, label]) => (
                          <MenuItem key={value} value={value}>{label}</MenuItem>
                        ))}
                      </Select>
                    </FormControl>
                  </Grid>
                  <Grid size={{ xs: 12, sm: 6 }}>
                    <FormControl fullWidth>
                      <InputLabel>{t('hr.candidate.field.linkedJob')}</InputLabel>
                      <Select
                        value={uploadResumeJobId}
                        label={t('hr.candidate.field.linkedJob')}
                        onChange={(e) => setUploadResumeJobId(e.target.value)}
                        disabled={uploadResumeAnalyzing}
                      >
                        <MenuItem value="">{t('common.label.none')}</MenuItem>
                        {jobs.map((job) => (
                          <MenuItem key={job.id} value={job.id}>
                            {job.title} {job.department?.name ? `(${job.department.name})` : ''} [{jobStatusText[job.status] || job.status}]
                          </MenuItem>
                        ))}
                      </Select>
                    </FormControl>
                  </Grid>
                  {uploadResumeAnalyzing && (
                    <Grid size={{ xs: 12 }}>
                      <LinearProgress />
                      <Typography variant="caption" color="text.secondary">
                        {t('hr.candidate.createTab.uploading')}
                      </Typography>
                    </Grid>
                  )}
                </Grid>
              </Box>
            </DialogContent>
            <DialogActions>
              <Button onClick={closeCreateModal}>{t('common.action.cancel')}</Button>
              <Button
                variant="contained"
                startIcon={uploadResumeAnalyzing ? undefined : <AutoAwesomeIcon />}
                onClick={handleAnalyzeUploadResume}
                disabled={uploadResumeAnalyzing}
              >
                {t('hr.candidate.createTab.analyzeAction')}
              </Button>
            </DialogActions>
          </>
        ) : (
          <>
            <DialogContent>
              <Box sx={{ pt: 1 }}>
                <Typography variant="subtitle1" sx={{ mb: 1 }}>
                  {t('hr.candidate.createTab.reviewTitle')}
                </Typography>
                {uploadResumeDuplicate ? (
                  <Alert severity="warning" sx={{ mb: 2 }}>
                    {t('hr.candidate.createTab.duplicateWarning', { name: uploadResumeDuplicate.name, phone: uploadResumeDuplicate.phone })}
                  </Alert>
                ) : (
                  <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
                    {t('hr.candidate.createTab.prefillHint')}
                  </Typography>
                )}
                <Grid container spacing={2}>
                  <Grid size={{ xs: 12, sm: 6 }}>
                    <TextField
                      label={t('hr.candidate.field.name')}
                      required
                      value={reviewFormData.name}
                      onChange={(e) => setReviewFormData({ ...reviewFormData, name: e.target.value })}
                      fullWidth
                      disabled={!!uploadResumeDuplicate}
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 6 }}>
                    <TextField
                      label={t('hr.candidate.field.phone')}
                      required
                      value={reviewFormData.phone}
                      onChange={(e) => setReviewFormData({ ...reviewFormData, phone: e.target.value })}
                      fullWidth
                      disabled={!!uploadResumeDuplicate}
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 6 }}>
                    <TextField
                      label={t('hr.candidate.field.email')}
                      value={reviewFormData.email}
                      onChange={(e) => setReviewFormData({ ...reviewFormData, email: e.target.value })}
                      fullWidth
                      disabled={!!uploadResumeDuplicate}
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 6 }}>
                    <TextField
                      label={t('hr.candidate.field.experience')}
                      type="number"
                      value={reviewFormData.experience}
                      onChange={(e) => setReviewFormData({ ...reviewFormData, experience: e.target.value })}
                      fullWidth
                      disabled={!!uploadResumeDuplicate}
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 6 }}>
                    <TextField
                      label={t('hr.candidate.field.currentCompany')}
                      value={reviewFormData.current_company}
                      onChange={(e) => setReviewFormData({ ...reviewFormData, current_company: e.target.value })}
                      fullWidth
                      disabled={!!uploadResumeDuplicate}
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 6 }}>
                    <TextField
                      label={t('hr.candidate.field.currentTitle')}
                      value={reviewFormData.current_title}
                      onChange={(e) => setReviewFormData({ ...reviewFormData, current_title: e.target.value })}
                      fullWidth
                      disabled={!!uploadResumeDuplicate}
                    />
                  </Grid>
                  <Grid size={{ xs: 12, sm: 6 }}>
                    <TextField
                      label={t('hr.candidate.field.expectedSalary')}
                      type="number"
                      value={reviewFormData.expected_salary}
                      onChange={(e) => setReviewFormData({ ...reviewFormData, expected_salary: e.target.value })}
                      fullWidth
                      disabled={!!uploadResumeDuplicate}
                    />
                  </Grid>
                  <Grid size={{ xs: 12 }}>
                    <TextField
                      label={t('hr.candidate.field.notes')}
                      multiline
                      rows={2}
                      value={reviewFormData.notes}
                      onChange={(e) => setReviewFormData({ ...reviewFormData, notes: e.target.value })}
                      fullWidth
                      disabled={!!uploadResumeDuplicate}
                    />
                  </Grid>
                </Grid>

                {uploadResumeScore && (
                  <Card variant="outlined" sx={{ mt: 2 }}>
                    <CardContent>
                      <Typography variant="subtitle2" sx={{ display: 'flex', alignItems: 'center', gap: 0.5, mb: 1 }}>
                        <AutoAwesomeIcon fontSize="small" color="primary" />
                        {t('hr.candidate.createTab.scoreTitle')}
                      </Typography>
                      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 1.5 }}>
                        <Typography variant="h5" color="primary">{uploadResumeScore.total_score}</Typography>
                        <Typography variant="caption" color="text.secondary">{t('hr.candidate.detail.totalScore')}</Typography>
                      </Box>
                      {([
                        { key: 'tech_match', label: t('hr.candidate.detail.techMatch') },
                        { key: 'background_match', label: t('hr.candidate.detail.backgroundMatch') },
                        { key: 'stability_match', label: t('hr.candidate.detail.stabilityMatch') },
                      ] as { key: keyof ResumeScore['dimensions']; label: string }[]).map(({ key, label }) => (
                        <Box key={key} sx={{ mb: 1 }}>
                          <Box sx={{ display: 'flex', justifyContent: 'space-between' }}>
                            <Typography variant="caption">{label}</Typography>
                            <Typography variant="caption">{uploadResumeScore.dimensions?.[key] ?? '-'}</Typography>
                          </Box>
                          <LinearProgress
                            variant="determinate"
                            value={Math.min(uploadResumeScore.dimensions?.[key] ?? 0, 100)}
                            color={(uploadResumeScore.dimensions?.[key] ?? 0) >= 70 ? 'success' : (uploadResumeScore.dimensions?.[key] ?? 0) >= 40 ? 'warning' : 'error'}
                          />
                        </Box>
                      ))}
                      {uploadResumeScore.core_advantages?.length > 0 && (
                        <Box sx={{ mt: 1.5 }}>
                          <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mb: 0.5 }}>
                            {t('hr.candidate.detail.coreAdvantages')}
                          </Typography>
                          <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                            {uploadResumeScore.core_advantages.map((adv, i) => (
                              <Chip key={i} label={adv} size="small" color="success" variant="outlined" />
                            ))}
                          </Box>
                        </Box>
                      )}
                      {uploadResumeScore.risk_warnings?.length > 0 && (
                        <Box sx={{ mt: 1.5 }}>
                          <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mb: 0.5 }}>
                            {t('hr.candidate.detail.riskWarnings')}
                          </Typography>
                          <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                            {uploadResumeScore.risk_warnings.map((risk, i) => (
                              <Chip key={i} label={risk} size="small" color="warning" variant="outlined" />
                            ))}
                          </Box>
                        </Box>
                      )}
                    </CardContent>
                  </Card>
                )}

                {uploadResumeSubmitting && (
                  <Box sx={{ mt: 2 }}>
                    <LinearProgress />
                  </Box>
                )}
              </Box>
            </DialogContent>
            <DialogActions>
              <Button onClick={closeCreateModal}>{t('common.action.cancel')}</Button>
              <Button onClick={handleBackToSelectStep} disabled={uploadResumeSubmitting}>
                {t('hr.candidate.createTab.back')}
              </Button>
              <Button
                variant="contained"
                onClick={handleConfirmUploadCreate}
                disabled={uploadResumeSubmitting || !!uploadResumeDuplicate}
              >
                {t('hr.candidate.createTab.confirmImport')}
              </Button>
            </DialogActions>
          </>
        )}
      </Dialog>

      {/* Edit Dialog */}
      <Dialog open={editModalVisible} onClose={() => setEditModalVisible(false)} maxWidth="md" fullWidth>
        <DialogTitle>{t('hr.candidate.dialog.edit')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('hr.candidate.field.name')}
                  required
                  value={formData.name}
                  onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('hr.candidate.field.phone')}
                  required
                  value={formData.phone}
                  onChange={(e) => setFormData({ ...formData, phone: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('hr.candidate.field.email')}
                  value={formData.email}
                  onChange={(e) => setFormData({ ...formData, email: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('hr.candidate.field.currentCompany')}
                  value={formData.current_company}
                  onChange={(e) => setFormData({ ...formData, current_company: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('hr.candidate.field.currentTitle')}
                  value={formData.current_title}
                  onChange={(e) => setFormData({ ...formData, current_title: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('hr.candidate.field.experience')}
                  type="number"
                  value={formData.experience}
                  onChange={(e) => setFormData({ ...formData, experience: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('hr.candidate.field.expectedSalary')}
                  type="number"
                  value={formData.expected_salary}
                  onChange={(e) => setFormData({ ...formData, expected_salary: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>{t('hr.candidate.field.linkedJob')}</InputLabel>
                  <Select
                    value={formData.job_id}
                    label={t('hr.candidate.field.linkedJob')}
                    onChange={(e) => setFormData({ ...formData, job_id: e.target.value })}
                  >
                    <MenuItem value="">{t('common.label.none')}</MenuItem>
                    {jobs.map((job) => (
                      <MenuItem key={job.id} value={job.id}>
                        {job.title} {job.department?.name ? `(${job.department.name})` : ''} [{jobStatusText[job.status] || job.status}]
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label={t('hr.candidate.field.resumeUrl')}
                  value={formData.resume_url}
                  onChange={(e) => setFormData({ ...formData, resume_url: e.target.value })}
                  fullWidth
                  helperText={t('hr.candidate.field.resumeUrlEditHelper')}
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label={t('hr.candidate.field.notes')}
                  multiline
                  rows={3}
                  value={formData.notes}
                  onChange={(e) => setFormData({ ...formData, notes: e.target.value })}
                  fullWidth
                />
              </Grid>
            </Grid>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setEditModalVisible(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleEdit} disabled={updateMutation.isPending}>{t('common.action.save')}</Button>
        </DialogActions>
      </Dialog>

      {/* Detail Drawer */}
      <Drawer open={detailDrawerOpen} onClose={() => setDetailDrawerOpen(false)} anchor="right">
        <Box sx={{ width: 500, p: 2, overflowY: 'auto', height: '100%' }}>
          {selectedCandidate && (
            <>
              <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
                <Typography variant="h6">
                  {t('hr.candidate.detail.title', { name: selectedCandidate.name })}
                </Typography>
                {canEditHr && !['offer', 'onboarding_confirmed', 'hired'].includes(selectedCandidate.status) && (
                  <Button size="small" startIcon={<EditIcon />} onClick={() => { setDetailDrawerOpen(false); handleOpenEdit(selectedCandidate); }}>
                    {t('common.action.edit')}
                  </Button>
                )}
              </Box>

              {/* Workflow Progress */}
              <Card variant="outlined" sx={{ mb: 2 }}>
                <CardContent>
                  <Typography variant="subtitle2" sx={{ mb: 1 }}>{t('hr.candidate.detail.workflow')}</Typography>
                  <Stepper activeStep={getActiveStep(selectedCandidate.status)} alternativeLabel>
                    {workflowSteps.slice(0, -1).map((step) => (
                      <Step key={step}>
                        <StepLabel>{candidateStatusText[step]}</StepLabel>
                      </Step>
                    ))}
                  </Stepper>
                </CardContent>
              </Card>

              {/* Basic Info */}
              <Card variant="outlined" sx={{ mb: 2 }}>
                <CardContent>
                  <Typography variant="subtitle2" sx={{ mb: 1 }}>{t('hr.candidate.detail.basicInfo')}</Typography>
                  <Grid container spacing={1}>
                    <Grid size={{ xs: 6 }}>
                      <Typography variant="body2"><strong>{t('hr.candidate.detail.phone')}</strong>{selectedCandidate.phone}</Typography>
                    </Grid>
                    <Grid size={{ xs: 6 }}>
                      <Typography variant="body2"><strong>{t('hr.candidate.detail.email')}</strong>{selectedCandidate.email || '-'}</Typography>
                    </Grid>
                    <Grid size={{ xs: 6 }}>
                      <Typography variant="body2"><strong>{t('hr.candidate.detail.source')}</strong>{sourceText[selectedCandidate.source] || selectedCandidate.source}</Typography>
                    </Grid>
                    <Grid size={{ xs: 6 }}>
                      <Typography variant="body2"><strong>{t('hr.candidate.detail.currentCompany')}</strong>{selectedCandidate.current_company || '-'}</Typography>
                    </Grid>
                    <Grid size={{ xs: 6 }}>
                      <Typography variant="body2"><strong>{t('hr.candidate.detail.currentTitle')}</strong>{selectedCandidate.current_title || '-'}</Typography>
                    </Grid>
                    <Grid size={{ xs: 6 }}>
                      <Typography variant="body2"><strong>{t('hr.candidate.detail.experience')}</strong>{selectedCandidate.experience || '-'}{t('hr.candidate.detail.yearsUnit')}</Typography>
                    </Grid>
                    <Grid size={{ xs: 6 }}>
                      <Typography variant="body2"><strong>{t('hr.candidate.detail.expectedSalary')}</strong>{selectedCandidate.expected_salary || '-'}</Typography>
                    </Grid>
                  </Grid>
                </CardContent>
              </Card>

              {/* AI Resume Score */}
              {(selectedCandidate.analysis_status && selectedCandidate.analysis_status !== 'none') && (
                <Card variant="outlined" sx={{ mb: 2 }}>
                  <CardContent>
                    <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 1 }}>
                      <Typography variant="subtitle2" sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
                        <AutoAwesomeIcon fontSize="small" color="primary" />
                        {t('hr.candidate.detail.aiScore')}
                      </Typography>
                      {canEditHr && (
                        <Button
                          size="small"
                          startIcon={analyzingResume ? undefined : <AutoAwesomeIcon />}
                          onClick={handleAnalyzeResume}
                          disabled={analyzingResume || selectedCandidate.analysis_status === 'analyzing'}
                        >
                          {t('hr.candidate.detail.reanalyze')}
                        </Button>
                      )}
                    </Box>
                    {selectedCandidate.analysis_status === 'analyzing' && (
                      <Typography variant="body2" color="text.secondary">{t('hr.candidate.detail.analyzing')}</Typography>
                    )}
                    {selectedCandidate.analysis_status === 'failed' && (
                      <Alert severity="warning">{t('hr.candidate.detail.analyzeFailedAlert')}</Alert>
                    )}
                    {selectedCandidate.analysis_status === 'done' && (() => {
                      const score = parseResumeScore(selectedCandidate)
                      if (!score) return null
                      const dimensions: { key: keyof ResumeScore['dimensions']; label: string }[] = [
                        { key: 'tech_match', label: t('hr.candidate.detail.techMatch') },
                        { key: 'background_match', label: t('hr.candidate.detail.backgroundMatch') },
                        { key: 'stability_match', label: t('hr.candidate.detail.stabilityMatch') },
                      ]
                      return (
                        <>
                          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 1.5 }}>
                            <Typography variant="h5" color="primary">{score.total_score}</Typography>
                            <Typography variant="caption" color="text.secondary">{t('hr.candidate.detail.totalScore')}</Typography>
                          </Box>
                          {dimensions.map(({ key, label }) => (
                            <Box key={key} sx={{ mb: 1 }}>
                              <Box sx={{ display: 'flex', justifyContent: 'space-between' }}>
                                <Typography variant="caption">{label}</Typography>
                                <Typography variant="caption">{score.dimensions?.[key] ?? '-'}</Typography>
                              </Box>
                              <LinearProgress
                                variant="determinate"
                                value={Math.min(score.dimensions?.[key] ?? 0, 100)}
                                color={(score.dimensions?.[key] ?? 0) >= 70 ? 'success' : (score.dimensions?.[key] ?? 0) >= 40 ? 'warning' : 'error'}
                              />
                            </Box>
                          ))}
                          {score.core_advantages?.length > 0 && (
                            <Box sx={{ mt: 1.5 }}>
                              <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mb: 0.5 }}>
                                {t('hr.candidate.detail.coreAdvantages')}
                              </Typography>
                              <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                                {score.core_advantages.map((adv, i) => (
                                  <Chip key={i} label={adv} size="small" color="success" variant="outlined" />
                                ))}
                              </Box>
                            </Box>
                          )}
                          {score.risk_warnings?.length > 0 && (
                            <Box sx={{ mt: 1.5 }}>
                              <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mb: 0.5 }}>
                                {t('hr.candidate.detail.riskWarnings')}
                              </Typography>
                              <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                                {score.risk_warnings.map((risk, i) => (
                                  <Chip key={i} label={risk} size="small" color="warning" variant="outlined" />
                                ))}
                              </Box>
                            </Box>
                          )}
                          {score.interview_suggestions && (
                            <Box sx={{ mt: 1.5 }}>
                              <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mb: 0.5 }}>
                                {t('hr.candidate.detail.interviewSuggestions')}
                              </Typography>
                              <Typography variant="body2">{score.interview_suggestions}</Typography>
                            </Box>
                          )}
                        </>
                      )
                    })()}
                  </CardContent>
                </Card>
              )}

              {/* Structured Resume Sections */}
              {selectedCandidate.analysis_status === 'done' && (() => {
                const workExp = parseWorkExperience(selectedCandidate)
                const education = parseEducation(selectedCandidate)
                const projects = parseProjects(selectedCandidate)
                if (!workExp.length && !education && !projects.length) return null
                return (
                  <>
                    {workExp.length > 0 && (
                      <Card variant="outlined" sx={{ mb: 2 }}>
                        <CardContent>
                          <Typography variant="subtitle2" sx={{ mb: 1 }}>{t('hr.candidate.detail.workExperience')}</Typography>
                          {workExp.map((item, i) => (
                            <Box key={i} sx={{ mb: i < workExp.length - 1 ? 1.5 : 0 }}>
                              <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'baseline' }}>
                                <Typography variant="body2" sx={{ fontWeight: 'medium' }}>{item.company}</Typography>
                                <Typography variant="caption" color="text.secondary">{item.start_date} – {item.end_date}</Typography>
                              </Box>
                              <Typography variant="caption" color="text.secondary" sx={{ display: 'block' }}>{item.title}</Typography>
                              {item.description && <Typography variant="body2" sx={{ mt: 0.5 }}>{item.description}</Typography>}
                              {i < workExp.length - 1 && <Box sx={{ mt: 1.5, borderBottom: 1, borderColor: 'divider' }} />}
                            </Box>
                          ))}
                        </CardContent>
                      </Card>
                    )}
                    {education && (education.school || education.highest_degree) && (
                      <Card variant="outlined" sx={{ mb: 2 }}>
                        <CardContent>
                          <Typography variant="subtitle2" sx={{ mb: 1 }}>{t('hr.candidate.detail.education')}</Typography>
                          <Typography variant="body2" sx={{ fontWeight: 'medium' }}>{education.school}</Typography>
                          <Typography variant="caption" color="text.secondary">
                            {[education.highest_degree, education.major, education.graduation_year].filter(Boolean).join(' · ')}
                          </Typography>
                        </CardContent>
                      </Card>
                    )}
                    {projects.length > 0 && (
                      <Card variant="outlined" sx={{ mb: 2 }}>
                        <CardContent>
                          <Typography variant="subtitle2" sx={{ mb: 1 }}>{t('hr.candidate.detail.projectExperience')}</Typography>
                          {projects.map((item, i) => (
                            <Box key={i} sx={{ mb: i < projects.length - 1 ? 1.5 : 0 }}>
                              <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'baseline' }}>
                                <Typography variant="body2" sx={{ fontWeight: 'medium' }}>{item.name}</Typography>
                                {item.role && <Typography variant="caption" color="text.secondary">{item.role}</Typography>}
                              </Box>
                              {item.description && <Typography variant="body2" sx={{ mt: 0.5 }}>{item.description}</Typography>}
                              {i < projects.length - 1 && <Box sx={{ mt: 1.5, borderBottom: 1, borderColor: 'divider' }} />}
                            </Box>
                          ))}
                        </CardContent>
                      </Card>
                    )}
                  </>
                )
              })()}

              {/* Resume & Attachments */}
              <Card variant="outlined" sx={{ mb: 2 }}>
                <CardContent>
                  <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 1 }}>
                    <Typography variant="subtitle2">{t('hr.candidate.detail.resumeAttachments')}</Typography>
                    {canEditHr && (
                      <Box>
                        <input
                          type="file"
                          ref={fileInputRef}
                          onChange={handleFileUpload}
                          accept=".pdf,.doc,.docx,.png,.jpg,.jpeg"
                          style={{ display: 'none' }}
                        />
                        <Button
                          size="small"
                          variant="outlined"
                          startIcon={<UploadIcon />}
                          onClick={() => fileInputRef.current?.click()}
                          disabled={uploadingFile}
                        >
                          {t('hr.candidate.upload.btn')}
                        </Button>
                      </Box>
                    )}
                  </Box>

                  {uploadingFile && (
                    <Box sx={{ mb: 2 }}>
                      <LinearProgress variant="determinate" value={uploadProgress} />
                      <Typography variant="caption" color="text.secondary">
                        {t('hr.candidate.upload.uploading', { pct: uploadProgress })}
                      </Typography>
                    </Box>
                  )}

                  {/* Resume URL if exists */}
                  {selectedCandidate.resume_url && (
                    <Box sx={{ mb: 2, p: 1, bgcolor: 'action.hover', borderRadius: 1 }}>
                      <Typography variant="caption" color="text.secondary">{t('hr.candidate.detail.resumeLink')}</Typography>
                      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mt: 0.5 }}>
                        <Button
                          variant="text"
                          size="small"
                          startIcon={<VisibilityIcon />}
                          onClick={() => window.open(selectedCandidate.resume_url!, '_blank')}
                        >
                          {t('hr.candidate.detail.viewResume')}
                        </Button>
                        <Typography variant="caption" color="text.secondary" sx={{ overflow: 'hidden', textOverflow: 'ellipsis' }}>
                          {selectedCandidate.resume_url}
                        </Typography>
                      </Box>
                    </Box>
                  )}

                  {/* Attachments list */}
                  {attachments.length > 0 ? (
                    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
                      {attachments.map((att) => (
                        <Box
                          key={att.id}
                          sx={{
                            p: 1,
                            border: '1px solid',
                            borderColor: 'divider',
                            borderRadius: 1,
                            display: 'flex',
                            alignItems: 'center',
                            justifyContent: 'space-between',
                          }}
                        >
                          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flex: 1, minWidth: 0 }}>
                            <Typography variant="body2" sx={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                              {att.name}
                            </Typography>
                            {att.file_type && (
                              <Chip label={att.file_type} size="small" variant="outlined" />
                            )}
                            {att.file_size && (
                              <Typography variant="caption" color="text.secondary">
                                ({(att.file_size / 1024).toFixed(1)} KB)
                              </Typography>
                            )}
                          </Box>
                          <Box sx={{ display: 'flex', gap: 0.5 }}>
                            {att.file_url && (
                              <IconButton size="small" onClick={() => handleDownloadAttachment(att)}>
                                <DownloadIcon fontSize="small" />
                              </IconButton>
                            )}
                            {canEditHr && (
                              <IconButton size="small" color="error" onClick={() => handleDeleteAttachment(att)} disabled={deleteAttachmentMutation.isPending}>
                                <DeleteIcon fontSize="small" />
                              </IconButton>
                            )}
                          </Box>
                        </Box>
                      ))}
                    </Box>
                  ) : (
                    !selectedCandidate.resume_url && (
                      <Typography variant="body2" color="text.secondary">
                        {t('hr.candidate.detail.noResume')}
                      </Typography>
                    )
                  )}
                </CardContent>
              </Card>

              {/* Status & Actions */}
              <Card variant="outlined" sx={{ mb: 2 }}>
                <CardContent>
                  <Typography variant="subtitle2" sx={{ mb: 1 }}>{t('hr.candidate.detail.statusActions')}</Typography>
                  <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 2 }}>
                    <Typography variant="body2">{t('hr.candidate.detail.currentStatus')}</Typography>
                    <Chip
                      label={candidateStatusText[selectedCandidate.status] || selectedCandidate.status}
                      color={candidateStatusColors[selectedCandidate.status] || 'default'}
                    />
                  </Box>
                  {canEditHr && validTransitions[selectedCandidate.status]?.length > 0 && (
                    <>
                      <TextField
                        label={t('hr.candidate.detail.actionNote')}
                        size="small"
                        value={stageChangeNote}
                        onChange={(e) => setStageChangeNote(e.target.value)}
                        fullWidth
                        sx={{ mb: 1 }}
                      />
                      <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1 }}>
                        {validTransitions[selectedCandidate.status].map((transition) => (
                          <Button
                            key={transition.value}
                            size="small"
                            variant={transition.value === 'rejected' ? 'outlined' : 'contained'}
                            color={transition.value === 'rejected' ? 'error' : 'primary'}
                            onClick={() => {
                              changeStageMutation.mutate({ candidateId: selectedCandidate.id, toStage: transition.value, note: stageChangeNote || undefined })
                              setStageChangeNote('')
                            }}
                          >
                            {transition.label}
                          </Button>
                        ))}
                      </Box>
                    </>
                  )}
                  {selectedCandidate.status === 'hired' && (
                    <Alert severity="success">{t('hr.candidate.detail.hiredAlert')}</Alert>
                  )}
                  {selectedCandidate.status === 'rejected' && (
                    <Alert severity="error">{t('hr.candidate.detail.rejectedAlert')}</Alert>
                  )}
                  {selectedCandidate.status === 'withdrawn' && (
                    <Alert severity="warning">{t('hr.candidate.detail.withdrawnAlert')}</Alert>
                  )}
                </CardContent>
              </Card>

              {/* Interview Records */}
              <CandidateInterviewSection candidate={selectedCandidate} />

              {/* Offers */}
              <CandidateOfferSection candidate={selectedCandidate} />

              {/* Written Exam */}
              <CandidateExamSection candidate={selectedCandidate} />

              {/* Track Logs */}
              <Card variant="outlined">
                <CardContent>
                  <Typography variant="subtitle2" sx={{ mb: 1 }}>{t('hr.candidate.detail.trackLogs')}</Typography>
                  {trackLogs.length > 0 ? (
                    trackLogs.map((log) => (
                      <Box key={log.id} sx={{ mb: 2, borderBottom: '1px solid #eee', pb: 1 }}>
                        <Box sx={{ display: 'flex', justifyContent: 'space-between' }}>
                          <Typography variant="body2"><strong>{log.action}</strong></Typography>
                          <Typography variant="caption" color="text.secondary">
                            {new Date(log.created_at).toLocaleString()}
                          </Typography>
                        </Box>
                        {log.from_stage && log.to_stage && (
                          <Typography variant="caption" sx={{ display: 'block' }}>
                            {candidateStatusText[log.from_stage] || log.from_stage} → {candidateStatusText[log.to_stage] || log.to_stage}
                          </Typography>
                        )}
                        {log.note && (
                          <Typography variant="caption" color="text.secondary" sx={{ display: 'block' }}>
                            {t('hr.candidate.detail.logNote', { note: log.note })}
                          </Typography>
                        )}
                      </Box>
                    ))
                  ) : (
                    <Typography variant="body2" color="text.secondary">{t('hr.candidate.detail.noLogs')}</Typography>
                  )}
                </CardContent>
              </Card>
            </>
          )}
        </Box>
      </Drawer>

      {/* Delete Confirm Dialog */}
      <ConfirmDialog
        open={!!deleteConfirm}
        title={t('hr.candidate.dialog.delete')}
        message={t('hr.candidate.dialog.deleteConfirm', { name: deleteConfirm?.name })}
        onConfirm={() => deleteConfirm && changeStageMutation.mutate({ candidateId: deleteConfirm.id, toStage: 'rejected' })}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText={t('hr.candidate.transition.reject')}
      />

      {/* Quick Status Change Menu */}
      <Menu
        anchorEl={statusMenuAnchor}
        open={Boolean(statusMenuAnchor)}
        onClose={handleStatusMenuClose}
      >
        {statusMenuCandidate && validTransitions[statusMenuCandidate.status]?.map((transition) => (
          <MenuItem
            key={transition.value}
            onClick={() => handleQuickStatusChange(transition.value)}
            sx={{ color: transition.value === 'rejected' ? 'error.main' : 'inherit' }}
          >
            <ListItemIcon>
              {transition.value === 'rejected' ? (
                <CancelIcon fontSize="small" color="error" />
              ) : transition.value === 'withdrawn' ? (
                <CancelIcon fontSize="small" color="warning" />
              ) : (
                <ArrowForwardIcon fontSize="small" color="primary" />
              )}
            </ListItemIcon>
            <ListItemText>{transition.label}</ListItemText>
          </MenuItem>
        ))}
      </Menu>

      <BatchUploadDialog
        open={batchUploadOpen}
        onClose={() => setBatchUploadOpen(false)}
        jobs={jobs}
        onDone={invalidateCandidates}
      />
    </ListPageShell>
  )
}
