import { useEffect, useRef, useState } from 'react'
import {
  Box,
  Button,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  TextField,
  FormControl,
  FormHelperText,
  InputLabel,
  Select,
  MenuItem,
  IconButton,
  Drawer,
  Typography,
  Card,
  CardContent,
  InputAdornment,
  Grid,
  Accordion,
  AccordionSummary,
  AccordionDetails,
  Autocomplete,
  Chip,
  Tooltip,
} from '@mui/material'
import { Add as AddIcon, Edit as EditIcon, Delete as DeleteIcon, Search as SearchIcon, Visibility as VisibilityIcon, ExpandMore as ExpandMoreIcon, Upload as UploadIcon, WarningAmber as WarningIcon, Refresh as RefreshIcon, Sync as SyncViewIcon } from '@mui/icons-material'
import { GridColDef } from '@mui/x-data-grid'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { employeeApi, type Employee, type CreateEmployeeRequest, type UpdateEmployeeRequest, type EmployeeDepartment, type AuditLog, BASE_LEVEL_LABELS, type BaseLevel, type ImportEmployeeRow, type ImportResult, type ImportResultRow, type EmployeeHRProfile } from '../api'
import { techStackConfigApi } from '@/modules/tech_stack_config/api'
import { EmployeeProjectInfo } from '../components/EmployeeProjectInfo'
import { CandidateEmployeeBanner } from '../components/CandidateEmployeeBanner'
import { candidateEmployeeApi, type DuplicateMatch, type EmployeeDraft } from '@/modules/recruit/api'
import { errorMessage as recruitErrorMessage } from '@/modules/recruit/utils'
import { departmentApi, type Department } from '@/modules/organization/api'
import { companyApi } from '@/modules/company/api'
import { workplaceApi, type WorkplaceType } from '@/modules/workplace/api'
import { positionConfigApi } from '@/modules/position_config/api'
import { projectApi } from '@/modules/project/api'
import { useToast, ConfirmDialog, StatusChip, WeComStatusChip, ImportDialog, DataTable, ListPageShell, DepartmentCascader } from '@/components'
import { useAuthStore } from '@/store/authStore'
import type { SampleColumn } from '@/utils/importFile'
import { apiErrorBody, apiErrorMessage } from '@/utils/apiError'

const IMPORT_PAGE_SIZE = 50

const EMPLOYEE_SAMPLE_COLUMNS: SampleColumn[] = [
  { key: 'name', zh: '姓名', en: 'Name' },
  { key: 'employee_no', zh: '工号', en: 'Employee No' },
  { key: 'wecom_userid', zh: '账号', en: 'WeCom Account' },
  { key: 'gender', zh: '性别', en: 'Gender' },
  { key: 'email', zh: '邮箱', en: 'Email' },
  { key: 'phone', zh: '手机', en: 'Phone' },
  { key: 'telephone', zh: '座机', en: 'Telephone' },
  { key: 'alias', zh: '别名', en: 'Alias' },
  { key: 'position', zh: '岗位', en: 'Position' },
  { key: 'base_level', zh: '等级', en: 'Base Level' },
  { key: 'hire_date', zh: '入职日期', en: 'Hire Date' },
  { key: 'department_ids', zh: '部门id', en: 'Department IDs' },
  { key: 'base_city', zh: 'Base地', en: 'Base City' },
  { key: 'workplace', zh: '职场', en: 'Workplace' },
]

function computeRowWarnings(
  row: ImportEmployeeRow,
  deptOptions: { id: number; name: string; depth: number }[]
): string[] {
  const warns: string[] = []
  if (row.gender && row.gender !== 'male' && row.gender !== 'female')
    warns.push(`genderUnknown:${row.gender}`)
  if (row.base_level && !Object.keys(BASE_LEVEL_LABELS).includes(row.base_level))
    warns.push(`levelUnknown:${row.base_level}`)
  if (row.hire_date && !/^\d{4}-\d{2}-\d{2}$/.test(row.hire_date))
    warns.push('hireDateFormat')
  const invalidDepts = (row.department_ids ?? []).filter(id => !deptOptions.find(d => d.id === id))
  if (invalidDepts.length) warns.push(`deptNotFound:${invalidDepts.join('、')}`)
  return warns
}

export function EmployeeListPage() {
  const [search, setSearch] = useState({ name: '', status: '', gender: '', department_id: '', company_id: '', workplace_id: '', base_city: '' })
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: 20 })
  const updateSearch = (patch: Partial<typeof search>) => {
    setSearch(s => ({ ...s, ...patch }))
    setPaginationModel(m => ({ ...m, page: 0 }))
  }
  const [modalOpen, setModalOpen] = useState(false)
  const [editingEmp, setEditingEmp] = useState<Employee | null>(null)
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [selectedEmp, setSelectedEmp] = useState<Employee | null>(null)
  const [deleteConfirm, setDeleteConfirm] = useState<Employee | null>(null)

  // Import state
  const [importDialogOpen, setImportDialogOpen] = useState(false)
  const [importRows, setImportRows] = useState<ImportEmployeeRow[]>([])
  const [importFileName, setImportFileName] = useState('')
  const [importResult, setImportResult] = useState<ImportResult | null>(null)
  const [importLoading, setImportLoading] = useState(false)
  const [importOverwrite, setImportOverwrite] = useState(false)
  const [formData, setFormData] = useState({
    name: '',
    english_name: '',
    employee_no: '',
    company_id: '' as string,
    workplace_id: '' as string,
    base_city: '',
    email: '',
    phone: '',
    position: '',
    gender: '',
    base_level: 'junior' as BaseLevel,
    tech_stack: [] as string[],
    hire_date: '',
    department_ids: [] as number[],
    primary_dept_id: '' as string,
    project_id: '' as string,
  })
  const toast = useToast()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  // hasPermission is called inside the selector so these re-evaluate once permissions load
  const canViewSensitive = useAuthStore(s => s.hasPermission('employee:view-sensitive'))
  const canSyncWecom = useAuthStore(s => s.hasPermission('wecom:sync-employees'))
  const canCreate = useAuthStore(s => s.hasPermission('employee:create'))
  const canEdit = useAuthStore(s => s.hasPermission('employee:edit'))
  const canDelete = useAuthStore(s => s.hasPermission('employee:delete'))
  const navigate = useNavigate()

  const [searchParams, setSearchParams] = useSearchParams()
  const fromCandidate = Number(searchParams.get('from_candidate')) || null
  const viewId = Number(searchParams.get('view')) || null
  const [candidateDraft, setCandidateDraft] = useState<EmployeeDraft | null>(null)
  const [candidateMatches, setCandidateMatches] = useState<DuplicateMatch[]>([])
  const [candidateOpts, setCandidateOpts] = useState({ confirmDuplicates: false, markOnboarded: false, writeSalary: false })
  const draftAppliedFor = useRef<number | null>(null)

  const { data } = useQuery({
    queryKey: ['employees', search, paginationModel],
    queryFn: () => employeeApi.list({
      ...search,
      department_id: search.department_id ? Number(search.department_id) : undefined,
      company_id: search.company_id ? Number(search.company_id) : undefined,
      workplace_id: search.workplace_id ? Number(search.workplace_id) : undefined,
      page: paginationModel.page + 1,
      page_size: paginationModel.pageSize,
    }),
    placeholderData: keepPreviousData,
  })

  const { data: deptData } = useQuery({
    queryKey: ['departments', 'tree'],
    queryFn: departmentApi.tree,
  })

  const { data: companyData } = useQuery({
    queryKey: ['companies'],
    queryFn: companyApi.list,
  })
  const companies = companyData?.success ? companyData.data : []
  const defaultCompanyId = String((companies.find(c => c.is_wecom_synced) ?? companies[0])?.id ?? '')

  // Every workplace; the form and the filter narrow it to a company themselves.
  const { data: workplaceData } = useQuery({
    queryKey: ['workplaces', 'all'],
    queryFn: () => workplaceApi.list(),
  })
  const allWorkplaces = workplaceData?.success ? workplaceData.data : []

  // Base地 options: the maintained active cities first, then other texts employees use. Under ['employees'] so
  // that a change to an employee (which may add a new text) refreshes it.
  const { data: baseCityData } = useQuery({
    queryKey: ['employees', 'base-cities'],
    queryFn: employeeApi.baseCities,
  })
  const baseCityOptions = baseCityData?.success ? baseCityData.data.map(c => c.value) : []

  // The workplaces a company's employee may be given, in the server's order (我司 first, then pinyin): its active
  // ones, plus the one the employee already has (even when inactive, or deleted since: then its type is unknown).
  const workplaceChoices = (companyId: string) => {
    const choices: { id: string; label: string; type?: WorkplaceType }[] = allWorkplaces
      .filter(w => String(w.company_id) === companyId && w.is_active)
      .map(w => ({ id: String(w.id), label: w.name, type: w.type }))
    const current = editingEmp?.workplace
    if (current && String(editingEmp?.company_id) === companyId && formData.workplace_id === String(current.id) && !choices.some(c => c.id === String(current.id))) {
      choices.push({ id: String(current.id), label: t('employee.message.workplaceInactive', { name: current.name }), type: allWorkplaces.find(w => w.id === current.id)?.type })
    }
    return choices
  }

  const { data: auditData } = useQuery({
    queryKey: ['employees', selectedEmp?.id, 'audit-logs'],
    queryFn: () => employeeApi.getAuditLogs(selectedEmp!.id, 20),
    enabled: !!selectedEmp,
  })

  // HR-sensitive profile (salary etc.), only fetched with employee:view-sensitive
  const { data: hrProfileData } = useQuery({
    queryKey: ['employees', selectedEmp?.id, 'hr-profile'],
    queryFn: () => employeeApi.getHrProfile(selectedEmp!.id),
    enabled: !!selectedEmp && canViewSensitive,
  })

  // 获取岗位配置列表
  const { data: positionConfigData } = useQuery({
    queryKey: ['position-configs', 'active'],
    queryFn: () => positionConfigApi.getActive(),
  })

  // 获取技术栈配置列表
  const { data: techStackData } = useQuery({
    queryKey: ['tech-stack-configs', 'active'],
    queryFn: () => techStackConfigApi.listActive(),
  })

  // Projects the new employee can be put on; finished or cancelled ones are not offered.
  const { data: projectsData } = useQuery({
    queryKey: ['projects', 'options', 'assignable'],
    queryFn: () => projectApi.options({ limit: 500 }),
    enabled: modalOpen && !editingEmp,
  })
  const projectOptions = (projectsData?.success ? projectsData.data : []).filter(p => p.status !== 'completed' && p.status !== 'cancelled')

  const activePositions = positionConfigData?.success ? positionConfigData.data.map(p => p.name) : []
  // the offer's position may not be in the position settings: it is offered as it is, with a hint
  const positionNotConfigured = fromCandidate != null && !!formData.position && !activePositions.includes(formData.position)
  const techStackOptions = techStackData?.success ? techStackData.data.map(t => t.name) : []

  const createMutation = useMutation({
    mutationFn: (data: CreateEmployeeRequest) => employeeApi.create(data),
    onSuccess: () => {
      toast.success(t('employee.toast.createSuccess'))
      queryClient.invalidateQueries({ queryKey: ['employees'] })
      setModalOpen(false)
      resetForm()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('employee.toast.createError'))),
  })

  // ---- Opened from a candidate (the recruitment page): /employees?from_candidate=ID fills the add form from the
  // candidate's accepted offer, and the form is saved through the candidate's own endpoint so the employee and the
  // link on the candidate are written together. /employees?view=ID opens that employee's details.
  const draftQuery = useQuery({
    queryKey: ['candidates', 'employee-draft', fromCandidate],
    queryFn: () => candidateEmployeeApi.draft(fromCandidate!),
    enabled: fromCandidate != null,
    retry: false,
    gcTime: 0,
    refetchOnWindowFocus: false,
  })

  useEffect(() => {
    const res = draftQuery.data
    if (!fromCandidate || !res?.success || draftAppliedFor.current === fromCandidate) return
    draftAppliedFor.current = fromCandidate
    const d = res.data
    setEditingEmp(null)
    resetForm()
    setFormData((f) => ({
      ...f,
      name: d.draft.name,
      phone: d.draft.phone ?? '',
      email: d.draft.email ?? '',
      position: d.draft.position ?? '',
      company_id: d.draft.company_id != null ? String(d.draft.company_id) : f.company_id,
      workplace_id: d.draft.workplace_id != null ? String(d.draft.workplace_id) : '',
      base_city: d.draft.base_city ?? '',
      hire_date: d.draft.hire_date ?? '',
      project_id: d.draft.project_id != null ? String(d.draft.project_id) : '',
    }))
    setCandidateDraft(d)
    setCandidateMatches(d.matches)
    setCandidateOpts({ confirmDuplicates: false, markOnboarded: d.default_mark_onboarded, writeSalary: false })
    setModalOpen(true)
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [draftQuery.data, fromCandidate])

  useEffect(() => {
    if (draftQuery.error) {
      toast.error(recruitErrorMessage(t, draftQuery.error, t('employee.toast.fromCandidateDraftError')))
      navigate(-1)
    }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [draftQuery.error])

  useEffect(() => {
    if (!viewId) return
    employeeApi.get(viewId)
      .then((res) => {
        if (res.success && res.data) {
          setSelectedEmp(res.data)
          setDrawerOpen(true)
        }
      })
      .catch((e: unknown) => toast.error(apiErrorMessage(e, t('employee.toast.createError'))))
      .finally(() => setSearchParams({}, { replace: true }))
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [viewId])

  const afterCandidateWrite = () => {
    for (const key of ['employees', 'candidates', 'candidate-timeline']) queryClient.invalidateQueries({ queryKey: [key] })
    navigate(-1) // back to the candidate
  }

  const candidateCreateMutation = useMutation({
    mutationFn: (payload: CreateEmployeeRequest) => candidateEmployeeApi.create(fromCandidate!, {
      ...payload,
      confirm_duplicates: candidateOpts.confirmDuplicates,
      mark_onboarded: candidateOpts.markOnboarded,
      write_salary: candidateOpts.writeSalary,
    }),
    onSuccess: (res) => {
      toast.success(t('employee.toast.fromCandidateCreated', { no: res.success ? res.data.employee.employee_no : '' }))
      afterCandidateWrite()
    },
    onError: (e: unknown) => {
      const body = apiErrorBody(e)
      if (body?.code === 'RECRUIT_EMPLOYEE_DUPLICATE' || body?.code === 'RECRUIT_EMPLOYEE_DUPLICATE_CONFIRM') {
        setCandidateMatches((body.details as { matches?: DuplicateMatch[] } | null)?.matches ?? [])
      }
      toast.error(recruitErrorMessage(t, e, t('employee.toast.fromCandidateCreateError')))
      if (body?.code === 'RECRUIT_EMPLOYEE_ALREADY_LINKED') afterCandidateWrite()
    },
  })

  const candidateLinkMutation = useMutation({
    mutationFn: (employeeId: number) => candidateEmployeeApi.join(fromCandidate!, { employee_id: employeeId, mark_onboarded: candidateOpts.markOnboarded }),
    onSuccess: (res) => {
      toast.success(t('employee.toast.fromCandidateLinked', { no: res.success ? res.data.employee.employee_no : '' }))
      afterCandidateWrite()
    },
    onError: (e: unknown) => toast.error(recruitErrorMessage(t, e, t('employee.toast.fromCandidateLinkError'))),
  })

  // the add form of a candidate cannot be saved while a match blocks it, or asks to be confirmed and is not
  const candidateBlocked = fromCandidate != null && (
    candidateMatches.some((m) => m.block) || (candidateMatches.length > 0 && !candidateOpts.confirmDuplicates)
  )
  const closeModal = () => (fromCandidate ? navigate(-1) : setModalOpen(false))

  const updateMutation = useMutation({
    mutationFn: (data: { id: number; data: UpdateEmployeeRequest }) => employeeApi.update(data.id, data.data),
    onSuccess: () => {
      toast.success(t('employee.toast.updateSuccess'))
      queryClient.invalidateQueries({ queryKey: ['employees'] })
      setModalOpen(false)
      setEditingEmp(null)
      resetForm()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('employee.toast.updateError'))),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => employeeApi.delete(id),
    onSuccess: () => {
      toast.success(t('employee.toast.deleteSuccess'))
      queryClient.invalidateQueries({ queryKey: ['employees'] })
      setDeleteConfirm(null)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('employee.toast.deleteError'))),
  })

  // HR profile editing state (employee:view-sensitive only)
  const [hrEditOpen, setHrEditOpen] = useState(false)
  const [hrForm, setHrForm] = useState({ salary: '', salary_frequency: 'monthly', effective_date: '', notes: '' })

  const openHrEdit = () => {
    const p: EmployeeHRProfile | null = hrProfileData?.success ? hrProfileData.data : null
    setHrForm({
      salary: p?.salary != null ? String(p.salary) : '',
      salary_frequency: p?.salary_frequency || 'monthly',
      effective_date: p?.effective_date ? p.effective_date.substring(0, 10) : '',
      notes: p?.notes || '',
    })
    setHrEditOpen(true)
  }

  const hrUpdateMutation = useMutation({
    mutationFn: (data: { id: number; data: Parameters<typeof employeeApi.updateHrProfile>[1] }) =>
      employeeApi.updateHrProfile(data.id, data.data),
    onSuccess: (_res, vars) => {
      toast.success(t('employee.toast.hrSaveSuccess'))
      queryClient.invalidateQueries({ queryKey: ['employees', vars.id, 'hr-profile'] })
      setHrEditOpen(false)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('employee.toast.hrSaveError'))),
  })

  const handleHrSubmit = () => {
    if (!selectedEmp) return
    hrUpdateMutation.mutate({
      id: selectedEmp.id,
      data: {
        salary: hrForm.salary ? Number(hrForm.salary) : undefined,
        salary_frequency: hrForm.salary_frequency || undefined,
        effective_date: hrForm.effective_date || undefined,
        notes: hrForm.notes || undefined,
      },
    })
  }

  const resetForm = () => {
    setFormData({
      name: '',
      english_name: '',
      employee_no: '',
      company_id: defaultCompanyId,
      workplace_id: '',
      base_city: '',
      email: '',
      phone: '',
      position: '',
      gender: '',
      base_level: 'junior',
      tech_stack: [],
      hire_date: '',
      department_ids: [],
      primary_dept_id: '',
      project_id: '',
    })
  }

  const handleOpenModal = async (emp?: Employee) => {
    if (emp) {
      try {
        const response = await employeeApi.get(emp.id)
        if (response.success && response.data) {
          const data = response.data
          setEditingEmp(data)
          setFormData({
            name: data.name || '',
            english_name: data.english_name || '',
            employee_no: data.employee_no || '',
            company_id: String(data.company_id ?? defaultCompanyId),
            workplace_id: data.workplace_id ? String(data.workplace_id) : '',
            base_city: data.base_city || '',
            email: data.email || '',
            phone: data.phone || '',
            position: data.position || '',
            gender: data.gender || '',
            base_level: data.base_level || 'junior',
            tech_stack: data.tech_stack || [],
            hire_date: data.hire_date ? data.hire_date.substring(0, 10) : '',
            department_ids: data.departments?.map((d) => d.department_id) || [],
            primary_dept_id: String(data.departments?.find((d) => d.is_primary)?.department_id || data.departments?.[0]?.department_id || ''),
            project_id: '',
          })
        }
      } catch {
        setEditingEmp(emp)
        resetForm()
      }
    } else {
      setEditingEmp(null)
      resetForm()
    }
    setModalOpen(true)
  }

  const handleSubmit = () => {
    if (!formData.name || !formData.company_id) {
      toast.error(t('common.toast.requiredFields'))
      return
    }
    const primaryDeptId = formData.department_ids.includes(Number(formData.primary_dept_id))
      ? Number(formData.primary_dept_id)
      : formData.department_ids[0]
    if (editingEmp) {
      updateMutation.mutate({
        id: editingEmp.id,
        data: {
          name: formData.name,
          company_id: Number(formData.company_id),
          // always sent on an edit: 0 clears the workplace, '' clears the Base地 (leaving them out means "unchanged")
          workplace_id: Number(formData.workplace_id) || 0,
          base_city: formData.base_city.trim(),
          english_name: formData.english_name || undefined,
          email: formData.email || undefined,
          phone: formData.phone || undefined,
          position: formData.position || undefined,
          gender: formData.gender || undefined,
          base_level: formData.base_level,
          tech_stack: formData.tech_stack,
          hire_date: formData.hire_date || undefined,
          department_ids: formData.department_ids,
          primary_dept_id: primaryDeptId,
        },
      })
    } else {
      const payload: CreateEmployeeRequest = {
        name: formData.name,
        company_id: Number(formData.company_id),
        workplace_id: formData.workplace_id ? Number(formData.workplace_id) : undefined,
        base_city: formData.base_city.trim() || undefined,
        english_name: formData.english_name || undefined,
        email: formData.email || undefined,
        phone: formData.phone || undefined,
        position: formData.position || undefined,
        gender: formData.gender || undefined,
        base_level: formData.base_level,
        tech_stack: formData.tech_stack,
        hire_date: formData.hire_date || undefined,
        department_ids: formData.department_ids,
        primary_dept_id: primaryDeptId,
        project_id: formData.project_id ? Number(formData.project_id) : undefined,
      }
      if (fromCandidate) candidateCreateMutation.mutate(payload)
      else createMutation.mutate(payload)
    }
  }

  const handleDeptChange = (ids: number[]) => {
    const primaryStillSelected = ids.includes(Number(formData.primary_dept_id))
    setFormData({
      ...formData,
      department_ids: ids,
      primary_dept_id: primaryStillSelected ? formData.primary_dept_id : String(ids[0] ?? ''),
    })
  }

  const handleViewDetails = (emp: Employee) => {
    setSelectedEmp(emp)
    setDrawerOpen(true)
  }

  const handleImport = async () => {
    if (!importRows.length) return
    setImportLoading(true)
    try {
      const res = await employeeApi.import(importRows, importOverwrite)
      if (res.success && res.data) {
        setImportResult(res.data)
        queryClient.invalidateQueries({ queryKey: ['employees'] })
      } else {
        toast.error(t('employee.import.toast.failed'))
      }
    } catch (e) {
      toast.error(apiErrorMessage(e, t('employee.import.toast.requestFailed')))
    } finally {
      setImportLoading(false)
    }
  }

  const handleCsvFile = async (file: File) => {
    setImportFileName(file.name)
    setImportResult(null)
    try {
      const buf = await file.arrayBuffer()
      let headers: string[]
      let rawRows: string[][]
      if (/\.xlsx?$/i.test(file.name)) {
        const XLSX = await import('xlsx')
        const wb = XLSX.read(buf, { type: 'array' })
        const sheet = wb.Sheets[wb.SheetNames[0]]
        const matrix = XLSX.utils.sheet_to_json<unknown[]>(sheet, { header: 1, blankrows: false, defval: '', raw: false })
        const all = matrix.map(r => r.map(v => String(v ?? '')))
        headers = (all.shift() ?? []).map(h => h.trim().toLowerCase())
        rawRows = all.filter(r => r.some(v => v.trim()))
      } else {
        let text = new TextDecoder('utf-8').decode(buf)
        if (text.includes('�')) text = new TextDecoder('gbk').decode(buf)
        const lines = text.split(/\r?\n/).filter(l => l.trim())
        headers = (lines.shift()?.split(',') ?? []).map(h => h.trim().toLowerCase())
        rawRows = lines.map(l => l.split(','))
      }
      if (!headers.length || !rawRows.length) { toast.error(t('employee.import.toast.emptyFile')); return }
      const baseLevelMap: Record<string, string> = {
        '实习': 'intern', '初级': 'junior', '中级': 'mid',
        '高级': 'senior', '资深': 'staff', '专家': 'expert',
        'intern': 'intern', 'junior': 'junior', 'mid': 'mid',
        'senior': 'senior', 'staff': 'staff', 'expert': 'expert',
      }
      const normalizeDate = (d: string) => {
        if (!d) return ''
        const m = d.match(/^(\d{4})-(\d{1,2})-(\d{1,2})$/)
        return m ? `${m[1]}-${m[2].padStart(2, '0')}-${m[3].padStart(2, '0')}` : d
      }
      const cleanText = (s: string) => s.replace(/[\u00A0\uFEFF\u200B\u3000]/g, ' ').trim()

      const rows: ImportEmployeeRow[] = []
      for (const rawRow of rawRows) {
        const vals = rawRow.map(v => cleanText(v))
        const get = (key: string) => vals[headers.indexOf(key)] || ''
        const deptRaw = get('department_ids') || get('部门id')
        const genderRaw = get('gender') || get('性别')
        const gender = genderRaw === '男' ? 'male' : genderRaw === '女' ? 'female' : genderRaw
        const baseLevelRaw = get('base_level') || get('等级')
        const base_level = baseLevelMap[baseLevelRaw] || baseLevelRaw
        const hire_date = normalizeDate(get('hire_date') || get('入职日期'))
        const deptIds = deptRaw ? deptRaw.split('|').map(Number).filter(Boolean) : []

        const row: ImportEmployeeRow = {
          name: cleanText(get('name') || get('姓名')),
          employee_no: cleanText(get('employee_no') || get('工号')),
          wecom_userid: get('wecom_userid') || get('账号') || undefined,
          gender,
          email: get('email') || get('邮箱') || get('企业邮箱'),
          phone: get('phone') || get('手机'),
          telephone: get('telephone') || get('座机') || undefined,
          alias: get('alias') || get('别名') || undefined,
          position: get('position') || get('岗位') || get('职务'),
          base_level,
          hire_date,
          department_ids: deptIds,
          base_city: get('base_city') || get('base地') || get('base_地') || get('base') || undefined,
          workplace: get('workplace') || get('职场') || undefined,
        }
        if (!row.name) continue

        rows.push(row)
      }
      if (!rows.length) { toast.error(t('employee.import.toast.noData')); return }
      setImportRows(rows)
    } catch {
      toast.error(t('employee.import.toast.parseFailed'))
    }
  }

  const updateImportRow = (index: number, field: keyof ImportEmployeeRow, value: unknown) => {
    setImportRows(prev => {
      const next = [...prev]
      next[index] = { ...next[index], [field]: value }
      return next
    })
  }

  const warningLabel = (w: string): string => {
    if (w === 'hireDateFormat') return t('employee.import.warn.hireDateFormat')
    if (w.startsWith('genderUnknown:')) return t('employee.import.warn.genderUnknown', { value: w.split(':')[1] })
    if (w.startsWith('levelUnknown:')) return t('employee.import.warn.levelUnknown', { value: w.split(':')[1] })
    if (w.startsWith('levelMismatch:')) return t('employee.import.warn.levelMismatch', { level: w.split(':')[1] })
    if (w.startsWith('deptNotFound:')) return t('employee.import.warn.deptNotFound', { ids: w.split(':')[1] })
    return w
  }

  // Build dept path map (id → "祖父/父/子") and flat list with indent level for select
  const buildDeptMeta = (depts: Department[], path = '', depth = 0, pathMap: Record<number, string> = [], selectList: { id: number; name: string; depth: number }[] = []) => {
    for (const dept of depts) {
      const fullPath = path ? `${path}/${dept.name}` : dept.name
      pathMap[dept.id] = fullPath
      selectList.push({ id: dept.id, name: dept.name, depth })
      if (dept.children?.length) buildDeptMeta(dept.children, fullPath, depth + 1, pathMap, selectList)
    }
    return { pathMap, selectList }
  }
  const { pathMap: deptPathMap, selectList: deptSelectList } = deptData?.success
    ? buildDeptMeta(deptData.data.departments)
    : { pathMap: {} as Record<number, string>, selectList: [] }
  const deptOptions = deptSelectList

  const employees = data?.success ? data.data.items : []

  const columns: GridColDef[] = [
    { field: 'employee_no', headerName: t('employee.field.employeeNo'), width: 100 },
    {
      // narrow, so that the row actions fit a 1440px window: a longer name is cut off, the tooltip has all of it
      field: 'name',
      headerName: t('employee.field.name'),
      width: 110,
      renderCell: (params) => {
        const row = params.row as Employee
        return (
          <Tooltip title={row.english_name ? `${row.name} (${row.english_name})` : row.name}>
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, minWidth: 0, whiteSpace: 'nowrap' }}>
              {row.avatar && <img src={row.avatar} alt="" style={{ width: 24, height: 24, borderRadius: '50%', flexShrink: 0 }} />}
              <Box component="span" sx={{ overflow: 'hidden', textOverflow: 'ellipsis' }}>
                {row.name}
                {row.english_name && <span style={{ color: '#999' }}> ({row.english_name})</span>}
              </Box>
            </Box>
          </Tooltip>
        )
      },
    },
    {
      field: 'gender',
      headerName: t('common.label.gender'),
      width: 70,
      valueGetter: (_, row) => row.gender === 'male' ? t('common.gender.male') : row.gender === 'female' ? t('common.gender.female') : '-',
    },
    {
      field: 'display_title',
      headerName: t('employee.field.displayTitle'),
      flex: 1,
      minWidth: 160,
      renderCell: (params) => {
        const row = params.row as Employee
        const levelLabel = t(`employee.baseLevel.${row.base_level}`, { defaultValue: row.base_level })
        const position = row.position || ''
        const display = !position ? levelLabel : position.startsWith(levelLabel) ? position : `${levelLabel}${position}`
        const validLevels = Object.keys(BASE_LEVEL_LABELS)
        const levelMismatch = row.base_level && !validLevels.includes(row.base_level)
        const positionMismatch = activePositions.length > 0 && position && !activePositions.includes(position)
        const hasMismatch = levelMismatch || positionMismatch
        const warnings = [
          levelMismatch ? t('employee.warning.levelNotConfigured', { level: row.base_level }) : '',
          positionMismatch ? t('employee.warning.positionNotConfigured', { position }) : '',
        ].filter(Boolean).join('；')
        return (
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
            <span>{display}</span>
            {hasMismatch && (
              <Tooltip title={t('employee.warning.editSuggestion', { warnings })} arrow>
                <WarningIcon sx={{ fontSize: 16, color: 'warning.main', cursor: 'help', flexShrink: 0 }} />
              </Tooltip>
            )}
          </Box>
        )
      },
    },
    { field: 'company', headerName: t('employee.field.company'), width: 130, valueGetter: (_, row) => (row as Employee).company?.name || '-' },
    { field: 'base_city', headerName: t('employee.field.baseCity'), width: 100, valueGetter: (_, row) => (row as Employee).base_city || '-' },
    { field: 'workplace', headerName: t('employee.field.workplace'), width: 130, valueGetter: (_, row) => (row as Employee).workplace?.name || '-' },
    { field: 'email', headerName: t('employee.field.email'), flex: 1.5, minWidth: 160 },
    { field: 'phone', headerName: t('employee.field.phone'), width: 130 },
    {
      field: 'departments',
      headerName: t('common.label.department'),
      flex: 1.5,
      minWidth: 160,
      valueGetter: (_, row) => row.departments?.map((d: EmployeeDepartment) => deptPathMap[d.department_id] || d.department?.name).join(' | ') || '-',
    },
    {
      field: 'status',
      headerName: t('common.label.status'),
      width: 100,
      renderCell: (params) => <StatusChip status={params.value} />,
    },
    {
      field: 'wecom_status',
      headerName: 'WeCom',
      width: 100,
      renderCell: (params) => (params.value ? <WeComStatusChip status={params.value} /> : '-'),
    },
    {
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 120,
      sortable: false,
      renderCell: (params) => (
        <Box>
          <IconButton size="small" onClick={() => handleViewDetails(params.row)}>
            <VisibilityIcon fontSize="small" />
          </IconButton>
          {canEdit && (
            <IconButton size="small" onClick={() => handleOpenModal(params.row)}>
              <EditIcon fontSize="small" />
            </IconButton>
          )}
          {canDelete && (
            <IconButton size="small" color="error" onClick={() => setDeleteConfirm(params.row)}>
              <DeleteIcon fontSize="small" />
            </IconButton>
          )}
        </Box>
      ),
    },
  ]

  return (
    <ListPageShell
      actions={
        <>
          {canSyncWecom && (
            <Button startIcon={<SyncViewIcon />} onClick={() => navigate('/employees/wecom-sync')}>
              {t('employee.action.wecomSync')}
            </Button>
          )}
          <Button startIcon={<RefreshIcon />} onClick={() => queryClient.invalidateQueries({ queryKey: ['employees'] })}>{t('common.action.refresh')}</Button>
          {canEdit && (
            <Button variant="outlined" startIcon={<UploadIcon />} onClick={() => { setImportResult(null); setImportRows([]); setImportFileName(''); setImportOverwrite(false); setImportDialogOpen(true) }}>
              {t('employee.action.import')}
            </Button>
          )}
          {canCreate && (
            <Button variant="contained" startIcon={<AddIcon />} onClick={() => handleOpenModal()}>
              {t('employee.action.add')}
            </Button>
          )}
        </>
      }
      filters={
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 2, alignItems: 'center' }}>
          <TextField
            placeholder={t('employee.filter.searchName')}
            size="small"
            value={search.name}
            onChange={(e) => updateSearch({ name: e.target.value })}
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
          <FormControl size="small" sx={{ minWidth: 120 }}>
            <InputLabel>{t('common.label.status')}</InputLabel>
            <Select value={search.status} label={t('common.label.status')} onChange={(e) => updateSearch({ status: e.target.value })}>
              <MenuItem value="">{t('common.option.all')}</MenuItem>
              <MenuItem value="active">{t('employee.status.active')}</MenuItem>
              <MenuItem value="inactive">{t('employee.status.inactive')}</MenuItem>
              <MenuItem value="resigned">{t('employee.status.resigned')}</MenuItem>
              <MenuItem value="pending">{t('employee.status.pending')}</MenuItem>
            </Select>
          </FormControl>
          <FormControl size="small" sx={{ minWidth: 100 }}>
            <InputLabel>{t('common.label.gender')}</InputLabel>
            <Select value={search.gender} label={t('common.label.gender')} onChange={(e) => updateSearch({ gender: e.target.value })}>
              <MenuItem value="">{t('common.option.all')}</MenuItem>
              <MenuItem value="male">{t('common.gender.male')}</MenuItem>
              <MenuItem value="female">{t('common.gender.female')}</MenuItem>
            </Select>
          </FormControl>
          <FormControl size="small" sx={{ minWidth: 140 }}>
            <InputLabel>{t('employee.filter.company')}</InputLabel>
            <Select value={search.company_id} label={t('employee.filter.company')} onChange={(e) => updateSearch({ company_id: e.target.value, workplace_id: '' })}>
              <MenuItem value="">{t('common.option.all')}</MenuItem>
              {companies.map((c) => (
                <MenuItem key={c.id} value={String(c.id)}>{c.name}</MenuItem>
              ))}
            </Select>
          </FormControl>
          <FormControl size="small" sx={{ minWidth: 140 }}>
            <InputLabel>{t('employee.filter.workplace')}</InputLabel>
            <Select value={search.workplace_id} label={t('employee.filter.workplace')} onChange={(e) => updateSearch({ workplace_id: e.target.value })}>
              <MenuItem value="">{t('common.option.all')}</MenuItem>
              {allWorkplaces
                .filter((w) => !search.company_id || String(w.company_id) === search.company_id)
                .map((w) => (
                  <MenuItem key={w.id} value={String(w.id)}>{search.company_id ? w.name : `${w.name}（${w.company_name}）`}</MenuItem>
                ))}
            </Select>
          </FormControl>
          <FormControl size="small" sx={{ minWidth: 120 }}>
            <InputLabel>{t('employee.filter.baseCity')}</InputLabel>
            <Select value={search.base_city} label={t('employee.filter.baseCity')} onChange={(e) => updateSearch({ base_city: e.target.value })}>
              <MenuItem value="">{t('common.option.all')}</MenuItem>
              {baseCityOptions.map((city) => (
                <MenuItem key={city} value={city}>{city}</MenuItem>
              ))}
            </Select>
          </FormControl>
          <DepartmentCascader
            multiple={false}
            size="small"
            minWidth={140}
            departments={deptData?.success ? deptData.data.departments : []}
            label={t('common.label.department')}
            value={search.department_id ? Number(search.department_id) : null}
            onChange={(id) => updateSearch({ department_id: id == null ? '' : String(id) })}
          />
        </Box>
      }
    >
      <DataTable
        rows={employees}
        columns={columns}
        // The actions column stays at the right edge while the other columns scroll sideways (the free grid has no
        // column pinning), so every column has to be rendered: a buffer wider than the whole row (about 1500px).
        columnBufferPx={2000}
        sx={{
          '& .MuiDataGrid-cell[data-field="actions"], & .MuiDataGrid-columnHeader[data-field="actions"]': {
            position: 'sticky',
            right: 0,
            zIndex: 1,
            bgcolor: 'background.paper',
            boxShadow: '-1px 0 0 #EBEBF0',
          },
          '& .MuiDataGrid-row:hover .MuiDataGrid-cell[data-field="actions"]': { bgcolor: '#F8F8FC' }, // the row hover colour of the theme
        }}
        rowCount={data?.success ? data.data.total : 0}
        paginationMode="server"
        paginationModel={paginationModel}
        onPaginationModelChange={setPaginationModel}
      />

      {/* Add/Edit Dialog */}
      <Dialog open={modalOpen} onClose={closeModal} maxWidth="md" fullWidth>
        <DialogTitle>{editingEmp ? t('employee.dialog.editTitle') : t('employee.dialog.addTitle')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            {fromCandidate && candidateDraft && (
              <CandidateEmployeeBanner
                candidateName={candidateDraft.draft.name}
                dropped={candidateDraft.dropped}
                matches={candidateMatches}
                confirmDuplicates={candidateOpts.confirmDuplicates}
                onConfirmDuplicatesChange={(v) => setCandidateOpts({ ...candidateOpts, confirmDuplicates: v })}
                canMarkOnboarded={candidateDraft.candidate_status === '待入职'}
                markOnboarded={candidateOpts.markOnboarded}
                onMarkOnboardedChange={(v) => setCandidateOpts({ ...candidateOpts, markOnboarded: v })}
                salary={candidateDraft.salary?.value ?? null}
                writeSalary={candidateOpts.writeSalary}
                onWriteSalaryChange={(v) => setCandidateOpts({ ...candidateOpts, writeSalary: v })}
                salaryElsewhere={!canViewSensitive}
                onLink={(id) => candidateLinkMutation.mutate(id)}
                linking={candidateLinkMutation.isPending}
              />
            )}
            <Grid container spacing={2}>
              <Grid size={{ xs: 12 }}>
                <Typography variant="subtitle2" color="text.secondary" sx={{ borderBottom: 1, borderColor: 'divider', pb: 0.5 }}>{t('employee.label.sectionBasic')}</Typography>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('employee.field.name')}
                  required
                  value={formData.name}
                  onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('employee.field.englishName')}
                  value={formData.english_name}
                  onChange={(e) => setFormData({ ...formData, english_name: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>{t('common.label.gender')}</InputLabel>
                  <Select
                    value={formData.gender}
                    label={t('common.label.gender')}
                    onChange={(e) => setFormData({ ...formData, gender: e.target.value })}
                  >
                    <MenuItem value="">{t('common.option.none')}</MenuItem>
                    <MenuItem value="male">{t('common.gender.male')}</MenuItem>
                    <MenuItem value="female">{t('common.gender.female')}</MenuItem>
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('employee.field.employeeNo')}
                  disabled
                  value={editingEmp ? formData.employee_no : ''}
                  placeholder={editingEmp ? undefined : t('employee.message.employeeNoAuto')}
                  fullWidth
                  slotProps={{ inputLabel: { shrink: true } }}
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <Typography variant="subtitle2" color="text.secondary" sx={{ borderBottom: 1, borderColor: 'divider', pb: 0.5, mt: 1 }}>{t('employee.label.sectionOrg')}</Typography>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth required>
                  <InputLabel>{t('employee.field.company')}</InputLabel>
                  <Select
                    value={formData.company_id}
                    label={t('employee.field.company')}
                    onChange={(e) => setFormData({
                      ...formData,
                      company_id: e.target.value,
                      // a workplace belongs to one company, so it does not carry over to another
                      workplace_id: e.target.value === formData.company_id ? formData.workplace_id : '',
                    })}
                  >
                    {companies.map((c) => (
                      <MenuItem key={c.id} value={String(c.id)}>{c.name}</MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>{t('employee.field.workplace')}</InputLabel>
                  <Select
                    value={formData.workplace_id}
                    label={t('employee.field.workplace')}
                    onChange={(e) => setFormData({ ...formData, workplace_id: e.target.value })}
                    renderValue={(id) => workplaceChoices(formData.company_id).find((w) => w.id === id)?.label ?? ''}
                  >
                    <MenuItem value="">{t('employee.placeholder.workplaceNone')}</MenuItem>
                    {workplaceChoices(formData.company_id).map((w) => (
                      <MenuItem key={w.id} value={w.id} sx={{ gap: 1 }}>
                        {w.label}
                        {w.type && <Chip size="small" variant="outlined" color={w.type === 'own' ? 'primary' : 'default'} label={t(`workplace.label.${w.type}`)} sx={{ ml: 'auto' }} />}
                      </MenuItem>
                    ))}
                  </Select>
                  <FormHelperText>
                    {workplaceChoices(formData.company_id).length === 0 ? t('employee.message.workplaceNoOptions') : t('employee.message.workplaceHint')}
                  </FormHelperText>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <Autocomplete
                  freeSolo
                  options={baseCityOptions}
                  // value as well as inputValue: while the text is the chosen value the whole list is offered,
                  // not only the options that match it (so an employee that has a city can be given another)
                  value={formData.base_city || null}
                  onChange={(_e, value) => setFormData((f) => ({ ...f, base_city: value ?? '' }))}
                  inputValue={formData.base_city}
                  onInputChange={(_e, value) => setFormData((f) => ({ ...f, base_city: value }))}
                  renderInput={(params) => (
                    <TextField
                      {...params}
                      label={t('employee.field.baseCity')}
                      placeholder={t('employee.placeholder.baseCity')}
                      helperText={t('employee.message.baseCityHint')}
                      slotProps={{ ...params.slotProps, htmlInput: { ...params.slotProps.htmlInput, maxLength: 50 } }}
                    />
                  )}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <DepartmentCascader
                  fullWidth
                  departments={deptData?.success ? deptData.data.departments : []}
                  label={t('common.label.department')}
                  value={formData.department_ids}
                  onChange={handleDeptChange}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>{t('employee.field.primaryDept')}</InputLabel>
                  <Select
                    value={formData.department_ids.includes(Number(formData.primary_dept_id)) ? formData.primary_dept_id : ''}
                    label={t('employee.field.primaryDept')}
                    onChange={(e) => setFormData({ ...formData, primary_dept_id: e.target.value })}
                  >
                    {formData.department_ids.map((id) => (
                      <MenuItem key={id} value={String(id)}>
                        {deptPathMap[id] ?? id}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <Autocomplete
                  options={positionNotConfigured ? [...activePositions, formData.position] : activePositions}
                  value={formData.position}
                  onChange={(_e, value) => setFormData({ ...formData, position: value || '' })}
                  disableClearable
                  renderInput={(params) => (
                    <TextField
                      {...params}
                      label={t('employee.field.position')}
                      required
                      helperText={positionNotConfigured ? t('employee.warning.positionFromOffer', { name: formData.position }) : undefined}
                    />
                  )}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>{t('employee.field.baseLevel')}</InputLabel>
                  <Select
                    value={formData.base_level}
                    label={t('employee.field.baseLevel')}
                    onChange={(e) => setFormData({ ...formData, base_level: e.target.value as BaseLevel })}
                  >
                    {(Object.keys(BASE_LEVEL_LABELS) as BaseLevel[]).map((value) => (
                      <MenuItem key={value} value={value}>
                        {t(`employee.baseLevel.${value}`)}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('employee.field.hireDate')}
                  type="date"
                  value={formData.hire_date}
                  onChange={(e) => setFormData({ ...formData, hire_date: e.target.value })}
                  fullWidth
                  slotProps={{ inputLabel: { shrink: true } }}
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <Typography variant="subtitle2" color="text.secondary" sx={{ borderBottom: 1, borderColor: 'divider', pb: 0.5, mt: 1 }}>{t('employee.label.sectionContact')}</Typography>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('employee.field.email')}
                  value={formData.email}
                  onChange={(e) => setFormData({ ...formData, email: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('employee.field.phone')}
                  value={formData.phone}
                  onChange={(e) => setFormData({ ...formData, phone: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <Typography variant="subtitle2" color="text.secondary" sx={{ borderBottom: 1, borderColor: 'divider', pb: 0.5, mt: 1 }}>{t('employee.label.sectionSkill')}</Typography>
              </Grid>
              <Grid size={{ xs: 12 }}>
                <Autocomplete
                  multiple
                  options={techStackOptions}
                  value={formData.tech_stack}
                  onChange={(_e, value) => setFormData({ ...formData, tech_stack: value })}
                  renderInput={(params) => <TextField {...params} label={t('employee.field.techStack')} />}
                />
              </Grid>
              {!editingEmp && (
                <>
              <Grid size={{ xs: 12 }}>
                <Typography variant="subtitle2" color="text.secondary" sx={{ borderBottom: 1, borderColor: 'divider', pb: 0.5, mt: 1 }}>{t('employee.label.sectionProject')}</Typography>
              </Grid>
                <Grid size={{ xs: 12 }}>
                  <Autocomplete
                    options={projectOptions}
                    getOptionLabel={(p) => p.code ? `${p.name} (${p.code})` : p.name}
                    isOptionEqualToValue={(a, b) => a.id === b.id}
                    value={projectOptions.find(p => String(p.id) === formData.project_id) ?? null}
                    onChange={(_e, value) => setFormData({ ...formData, project_id: value ? String(value.id) : '' })}
                    noOptionsText={t('employee.message.noProject')}
                    renderInput={(params) => <TextField {...params} label={t('employee.field.project')} helperText={t('employee.message.projectHint')} />}
                  />
                </Grid>
                </>
              )}
            </Grid>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={closeModal}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleSubmit} disabled={createMutation.isPending || updateMutation.isPending || candidateCreateMutation.isPending || candidateBlocked}>
            {editingEmp ? t('common.action.update') : t('common.action.create')}
          </Button>
        </DialogActions>
      </Dialog>

      {/* Detail Drawer */}
      <Drawer open={drawerOpen} onClose={() => setDrawerOpen(false)} anchor="right">
        <Box sx={{ width: 400, p: 2 }}>
          {selectedEmp && (
            <>
              <Typography variant="h6" sx={{ mb: 2 }}>
                {t('employee.drawer.title')}
              </Typography>
              <Card variant="outlined" sx={{ mb: 2 }}>
                <CardContent>
                  {selectedEmp.avatar && (
                    <Box sx={{ textAlign: 'center', mb: 2 }}>
                      <img src={selectedEmp.avatar} alt="" style={{ width: 80, height: 80, borderRadius: '50%' }} />
                    </Box>
                  )}
                  <Typography><strong>{t('employee.field.name')}:</strong> {selectedEmp.name}</Typography>
                  {selectedEmp.english_name && <Typography><strong>{t('employee.field.englishName')}:</strong> {selectedEmp.english_name}</Typography>}
                  <Typography><strong>{t('employee.field.employeeNo')}:</strong> {selectedEmp.employee_no}</Typography>
                  <Typography><strong>{t('employee.field.company')}:</strong> {selectedEmp.company?.name || '-'}</Typography>
                  <Typography><strong>{t('employee.field.workplace')}:</strong> {selectedEmp.workplace?.name || '-'}</Typography>
                  <Typography><strong>{t('employee.field.baseCity')}:</strong> {selectedEmp.base_city || '-'}</Typography>
                  <Typography><strong>{t('common.label.status')}:</strong> <StatusChip status={selectedEmp.status} /></Typography>
                  <Typography><strong>{t('employee.field.displayTitle')}:</strong> {(() => {
                    const levelLabel = t(`employee.baseLevel.${selectedEmp.base_level}`, { defaultValue: selectedEmp.base_level })
                    const position = selectedEmp.position || ''
                    if (!position) return levelLabel
                    if (position.startsWith(levelLabel)) return position
                    return `${levelLabel}${position}`
                  })()}</Typography>
                  {selectedEmp.tech_stack && selectedEmp.tech_stack.length > 0 && (
                    <Box sx={{ mt: 0.5 }}>
                      <Typography component="span"><strong>{t('employee.field.techStack')}:</strong></Typography>
                      <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5, mt: 0.5 }}>
                        {selectedEmp.tech_stack.map(ts => <Chip key={ts} label={ts} size="small" />)}
                      </Box>
                    </Box>
                  )}
                  <Typography><strong>{t('employee.field.email')}:</strong> {selectedEmp.email || '-'}</Typography>
                  <Typography><strong>{t('employee.field.phone')}:</strong> {selectedEmp.phone || '-'}</Typography>
                  <Typography><strong>{t('common.label.department')}:</strong> {selectedEmp.departments?.map((d) => d.department?.name).join(', ') || '-'}</Typography>
                  {selectedEmp.wecom_userid && <Typography><strong>{t('employee.field.wecomUserid')}:</strong> {selectedEmp.wecom_userid}</Typography>}
                  {selectedEmp.wecom_status && (
                    <Typography><strong>{t('employee.field.wecomStatus')}:</strong> <WeComStatusChip status={selectedEmp.wecom_status} /></Typography>
                  )}
                </CardContent>
              </Card>

              {/* 项目等级和认证 */}
              <EmployeeProjectInfo employeeId={selectedEmp.id} employeeName={selectedEmp.name} />

              {/* 人事信息（薪资等敏感数据，仅 employee:view-sensitive 可见） */}
              {canViewSensitive && (
                <Accordion defaultExpanded={false} sx={{ mt: 2 }}>
                  <AccordionSummary expandIcon={<ExpandMoreIcon />}>
                    <Typography variant="subtitle1">{t('employee.hr.title')}</Typography>
                  </AccordionSummary>
                  <AccordionDetails>
                    {(() => {
                      const p: EmployeeHRProfile | null = hrProfileData?.success ? hrProfileData.data : null
                      if (!hrProfileData) {
                        return <Typography variant="body2" color="text.secondary">{t('common.message.loading')}</Typography>
                      }
                      if (!p) {
                        return (
                          <Box>
                            <Typography variant="body2" color="text.secondary">{t('employee.hr.none')}</Typography>
                            <Button size="small" sx={{ mt: 1 }} onClick={openHrEdit}>{t('employee.hr.edit')}</Button>
                          </Box>
                        )
                      }
                      return (
                        <Box>
                          <Typography variant="body2"><strong>{t('employee.field.salary')}:</strong> {p.salary != null ? p.salary : '-'}</Typography>
                          <Typography variant="body2"><strong>{t('employee.field.salaryFrequency')}:</strong> {p.salary_frequency || '-'}</Typography>
                          <Typography variant="body2"><strong>{t('employee.field.effectiveDate')}:</strong> {p.effective_date ? p.effective_date.substring(0, 10) : '-'}</Typography>
                          {p.notes && <Typography variant="body2"><strong>{t('employee.field.notes')}:</strong> {p.notes}</Typography>}
                          <Button size="small" sx={{ mt: 1 }} onClick={openHrEdit}>{t('employee.hr.edit')}</Button>
                        </Box>
                      )
                    })()}
                    {/* 敏感个人字段（后端已按权限脱敏，有权限时才有值） */}
                    {(selectedEmp.birth_date || selectedEmp.address || selectedEmp.emergency_contact || selectedEmp.emergency_phone) && (
                      <Box sx={{ mt: 2, pt: 2, borderTop: '1px solid #eee' }}>
                        {selectedEmp.birth_date && <Typography variant="body2"><strong>{t('employee.field.birthDate')}:</strong> {selectedEmp.birth_date?.substring(0, 10)}</Typography>}
                        {selectedEmp.address && <Typography variant="body2"><strong>{t('employee.field.address')}:</strong> {selectedEmp.address}</Typography>}
                        {selectedEmp.emergency_contact && <Typography variant="body2"><strong>{t('employee.field.emergencyContact')}:</strong> {selectedEmp.emergency_contact}</Typography>}
                        {selectedEmp.emergency_phone && <Typography variant="body2"><strong>{t('employee.field.emergencyPhone')}:</strong> {selectedEmp.emergency_phone}</Typography>}
                      </Box>
                    )}
                  </AccordionDetails>
                </Accordion>
              )}

              {/* 审计历史 - 折叠显示 */}
              <Accordion defaultExpanded={false} sx={{ mt: 2 }}>
                <AccordionSummary expandIcon={<ExpandMoreIcon />}>
                  <Typography variant="subtitle1">
                    {t('employee.audit.title', { count: auditData?.success ? auditData.data.items.length : 0 })}
                  </Typography>
                </AccordionSummary>
                <AccordionDetails>
                  {auditData?.success ? (
                    auditData.data.items.length > 0 ? (
                      auditData.data.items.map((log: AuditLog) => (
                        <Box key={log.id} sx={{ mb: 1, borderBottom: '1px solid #eee', pb: 1 }}>
                          <Typography variant="body2"><strong>{log.action}</strong> - {log.field_name || 'N/A'}</Typography>
                          {log.old_value && <Typography variant="caption" sx={{ display: 'block' }}>{t('employee.audit.oldValue')}{log.old_value}</Typography>}
                          {log.new_value && <Typography variant="caption" sx={{ display: 'block' }}>{t('employee.audit.newValue')}{log.new_value}</Typography>}
                          <Typography variant="caption" color="text.secondary">
                            {new Date(log.changed_at).toLocaleString()} by {log.changed_by}
                          </Typography>
                        </Box>
                      ))
                    ) : (
                      <Typography variant="body2" color="text.secondary">{t('common.message.noRecords')}</Typography>
                    )
                  ) : (
                    <Typography variant="body2" color="text.secondary">{t('common.message.loading')}</Typography>
                  )}
                </AccordionDetails>
              </Accordion>
            </>
          )}
        </Box>
      </Drawer>

      {/* HR Profile Edit Dialog */}
      <Dialog open={hrEditOpen} onClose={() => setHrEditOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('employee.hr.edit')}</DialogTitle>
        <DialogContent>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, pt: 1 }}>
            <TextField
              label={t('employee.field.salary')}
              type="number"
              value={hrForm.salary}
              placeholder={t('employee.hr.salaryPlaceholder')}
              onChange={(e) => setHrForm({ ...hrForm, salary: e.target.value })}
            />
            <FormControl>
              <InputLabel>{t('employee.field.salaryFrequency')}</InputLabel>
              <Select
                value={hrForm.salary_frequency}
                label={t('employee.field.salaryFrequency')}
                onChange={(e) => setHrForm({ ...hrForm, salary_frequency: e.target.value })}
              >
                <MenuItem value="monthly">{t('employee.hr.frequencyMonthly')}</MenuItem>
                <MenuItem value="annual">{t('employee.hr.frequencyAnnual')}</MenuItem>
                <MenuItem value="hourly">{t('employee.hr.frequencyHourly')}</MenuItem>
              </Select>
            </FormControl>
            <TextField
              label={t('employee.field.effectiveDate')}
              type="date"
              value={hrForm.effective_date}
              slotProps={{ inputLabel: { shrink: true } }}
              onChange={(e) => setHrForm({ ...hrForm, effective_date: e.target.value })}
            />
            <TextField
              label={t('employee.field.notes')}
              value={hrForm.notes}
              multiline
              minRows={2}
              onChange={(e) => setHrForm({ ...hrForm, notes: e.target.value })}
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setHrEditOpen(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleHrSubmit} disabled={hrUpdateMutation.isPending}>
            {t('employee.hr.save')}
          </Button>
        </DialogActions>
      </Dialog>

      {/* Delete Confirm Dialog */}
      <ConfirmDialog
        open={!!deleteConfirm}
        title={t('employee.dialog.deleteTitle')}
        message={t('employee.dialog.deleteConfirm', { name: deleteConfirm?.name })}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText={t('common.action.delete')}
        loading={deleteMutation.isPending}
      />

      {/* Import Dialog */}
      <ImportDialog<ImportEmployeeRow, ImportResultRow>
        open={importDialogOpen}
        onClose={() => setImportDialogOpen(false)}
        title={t('employee.import.dialogTitle')}
        hint={t('employee.import.csvHint')}
        fileName={importFileName}
        onSelectFile={handleCsvFile}
        rows={importRows}
        pageSize={IMPORT_PAGE_SIZE}
        rowWarning={(row) => computeRowWarnings(row, deptOptions)}
        warningHint={t('employee.import.hasWarnings')}
        previewColumns={[
          { header: t('employee.field.name'), width: 80, render: (row) => row.name },
          {
            header: t('employee.field.employeeNo'),
            width: 110,
            render: (row, i) => (
              <TextField
                size="small"
                value={row.employee_no || ''}
                placeholder={t('employee.import.autoNoPlaceholder')}
                onChange={(e) => updateImportRow(i, 'employee_no', e.target.value)}
                sx={{ width: '100%', '& .MuiInputBase-input': { py: '4px', fontSize: '0.8rem' } }}
              />
            ),
          },
          { header: t('employee.field.wecomUserid'), width: 90, render: (row) => row.wecom_userid || '-' },
          { header: t('employee.field.position'), width: 90, render: (row) => row.position || '-' },
          { header: t('employee.field.baseCity'), width: 80, render: (row) => row.base_city || '-' },
          { header: t('employee.field.workplace'), width: 100, render: (row) => row.workplace || '-' },
          {
            header: t('employee.field.baseLevel'),
            width: 105,
            render: (row, i) => (
              <Select
                size="small"
                displayEmpty
                value={row.base_level || ''}
                onChange={(e) => updateImportRow(i, 'base_level', e.target.value)}
                sx={{
                  width: '100%',
                  fontSize: '0.8rem',
                  ...(!row.base_level ? { '& .MuiOutlinedInput-notchedOutline': { borderColor: 'warning.main' } } : {}),
                }}
              >
                <MenuItem value=""><em style={{ color: '#bbb' }}>{t('common.placeholder.select')}</em></MenuItem>
                {(Object.entries(BASE_LEVEL_LABELS) as [BaseLevel, string][]).map(([v, label]) => (
                  <MenuItem key={v} value={v}>{label}</MenuItem>
                ))}
              </Select>
            ),
          },
          {
            header: t('employee.field.hireDate'),
            width: 140,
            render: (row, i) => (
              <TextField
                size="small"
                type="date"
                value={row.hire_date || ''}
                onChange={(e) => updateImportRow(i, 'hire_date', e.target.value)}
                sx={{ width: '100%', '& .MuiInputBase-input': { py: '4px', fontSize: '0.8rem' } }}
              />
            ),
          },
          {
            header: t('employee.field.department'),
            width: 150,
            render: (row, i) => (
              <Select
                size="small"
                multiple
                displayEmpty
                value={row.department_ids || []}
                onChange={(e) => updateImportRow(i, 'department_ids', e.target.value as number[])}
                renderValue={(selected) => {
                  if (!(selected as number[]).length) return <em style={{ color: '#bbb' }}>{t('common.placeholder.select')}</em>
                  return (selected as number[]).map((id) => deptOptions.find((d) => d.id === id)?.name ?? id).join('、')
                }}
                sx={{
                  width: '100%',
                  fontSize: '0.8rem',
                  ...(!row.department_ids?.length ? { '& .MuiOutlinedInput-notchedOutline': { borderColor: 'warning.main' } } : {}),
                }}
                MenuProps={{ slotProps: { paper: { style: { maxHeight: 280 } } } }}
              >
                {deptOptions.map((d) => (
                  <MenuItem key={d.id} value={d.id} sx={{ pl: 2 + d.depth * 1.5, fontSize: '0.85rem' }}>
                    {d.name}
                  </MenuItem>
                ))}
              </Select>
            ),
          },
          {
            header: t('employee.import.issueColumn'),
            render: (row) => {
              const warns = computeRowWarnings(row, deptOptions)
              return warns.map(warningLabel).join('；')
            },
          },
        ]}
        overwrite={importOverwrite}
        onOverwriteChange={setImportOverwrite}
        overwriteLabel={t('importDialog.overwrite')}
        result={importResult}
        resultColumns={[
          { header: t('employee.field.employeeNo'), render: (r) => r.employee_no },
          { header: t('employee.field.name'), render: (r) => r.name },
        ]}
        loading={importLoading}
        onSubmit={handleImport}
        sampleFileName="employee_import_template.xlsx"
        sampleColumns={EMPLOYEE_SAMPLE_COLUMNS}
        sampleExampleRow={['张三', 'E0001', 'zhangsan', 'male', 'zhangsan@example.com', '13800000000', '', '', '前端工程师', 'senior', '2024-01-15', '1|2', '上海', '']}
      />
    </ListPageShell>
  )
}
