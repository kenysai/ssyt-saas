import { useEffect, useRef, useState, type Key, type ReactNode } from 'react'
import {
  Alert as AntAlert,
  Avatar as AntAvatar,
  Badge as AntBadge,
  Button as AntButton,
  Checkbox as AntCheckbox,
  Dropdown as AntDropdown,
  Form as AntForm,
  Input as AntInput,
  Modal as AntModal,
  Popover as AntPopover,
  Segmented as AntSegmented,
  Select as AntSelect,
  Space as AntSpace,
  Tabs as AntTabs,
  Tag as AntTag,
  Tooltip as AntTooltip,
} from 'antd'
import {
  AddIcon,
  DeleteIcon,
  DownloadIcon,
  EditIcon,
  FilterIcon,
  ICON_SIZE,
  LaptopOutlined,
  LogoutOutlined,
  ProjectIcon,
  RefreshIcon,
  SendIcon,
  SyncOutlined,
  UploadIcon,
  WarningIcon,
} from '@/ui/icons'
import type { ColumnsType } from 'antd/es/table'
import { AntDataTable, type TableSort } from '@/components/antd/AntDataTable'
import { FilterInput, FilterSelect } from '@/components/antd/FilterControls'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { employeeApi, type Employee, type CreateEmployeeRequest, type UpdateEmployeeRequest, type EmployeeDepartment, BASE_LEVEL_LABELS, type BaseLevel, type ImportEmployeeRow, type ImportResult, type ImportResultRow } from '../api'
import { allocationApi, type ProjectAssignment } from '@/modules/allocation/api'
import { EmployeeSalarySection } from '../components/EmployeeSalarySection'
import { EmployeeDisciplineSection } from '../components/EmployeeDisciplineSection'
import { JoinProjectDialog } from '@/modules/allocation/components/JoinProjectDialog'
import { RemoveAssignmentDialog } from '@/modules/allocation/components/RemoveAssignmentDialog'
import { assetApi } from '@/modules/asset/api'
import { settlementApi } from '@/modules/settlement/api'
import { techStackConfigApi } from '@/modules/tech_stack_config/api'
import { techDirection, type TechDirection } from '../techDirection'
import { EmployeeProjectInfo } from '../components/EmployeeProjectInfo'
import { EmployeeAuditHistory } from '../components/EmployeeAuditHistory'
import { EmployeeTimeline } from '../components/EmployeeTimeline'
import { CandidateEmployeeBanner } from '../components/CandidateEmployeeBanner'
import { candidateEmployeeApi, type DuplicateMatch, type EmployeeDraft } from '@/modules/recruit/api'
import { errorMessage as recruitErrorMessage } from '@/modules/recruit/utils'
import { departmentApi, type Department } from '@/modules/organization/api'
import { companyApi } from '@/modules/company/api'
import { workplaceApi, type WorkplaceType } from '@/modules/workplace/api'
import { positionConfigApi } from '@/modules/position_config/api'
import { projectApi } from '@/modules/project/api'
import { useToast, ConfirmDialog, StatusChip, WeComStatusChip, ImportDialog, DepartmentCascader, CityField, CityName, cityLabel, DetailDrawer, DetailSection, DetailField, ListPageShell, SelectionBar, DEFAULT_PAGE_SIZE, clientLabel, EMPTY_CITY, CITY_NONE, CITY_OTHER, cityFields, type CityValue } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { parseTableFile, cleanText, exportToExcel, type SampleColumn } from '@/utils/importFile'
import { apiErrorBody, apiErrorMessage } from '@/utils/apiError'
import { resolveDepartmentCell } from '../importDepartments'
import { employmentState, type EmploymentView } from '../employment'
import { sortParams } from '@/utils/tableSort'
import { businessToday, dateOnly, tenureMonths } from '@/utils/date'
import { Box, Text, type Sx } from '@/ui'
import palette from '@/theme/palette'
import { listJoin } from '@/utils/list'

const IMPORT_PAGE_SIZE = 50

// The colour of each derived direction, so the same side of the product reads the same on every screen.
const DIRECTION_COLORS: Record<TechDirection, string> = {
  frontend: 'blue',
  backend: 'geekblue',
  fullstack: 'purple',
  mobile: 'cyan',
  data: 'orange',
  ops: 'green',
}

// The add/edit dialog's fields. The form holds them, so this is also the shape a save hands over.
interface EmployeeFormValues {
  name: string
  english_name: string
  gender: string
  company_id: string
  department_ids: number[]
  primary_dept_id: string
  effective_date: string
  workplace_id: string
  // Where the person is based: a district from the 省-市 dictionary, or a city typed in as 其他（手填）.
  city: CityValue
  hire_date: string
  position: string
  base_level: BaseLevel
  is_project_resource: boolean
  email: string
  phone: string
  tech_stack: string[]
  project_id: string
}

// A blank employee: the company the list is on is the one a new person goes to, and the level is the lowest one.
const emptyEmployeeForm = (companyId: string): EmployeeFormValues => ({
  name: '',
  english_name: '',
  gender: '',
  company_id: companyId,
  department_ids: [],
  primary_dept_id: '',
  effective_date: '',
  workplace_id: '',
  city: { ...EMPTY_CITY },
  hire_date: '',
  position: '',
  base_level: 'junior',
  is_project_resource: true,
  email: '',
  phone: '',
  tech_stack: [],
  project_id: '',
})

// The batch dialog: each property is only written when the box beside it is ticked.
interface BatchFormValues {
  update_dept: boolean
  department_ids: number[]
  primary_dept_id: string
  update_workplace: boolean
  workplace_id: string
  update_base_city: boolean
  city: CityValue
}

const EMPTY_BATCH_FORM: BatchFormValues = {
  update_dept: false,
  department_ids: [],
  primary_dept_id: '',
  update_workplace: false,
  workplace_id: '',
  update_base_city: false,
  city: { ...EMPTY_CITY },
}

// The resignation dialog. 归还资产 is ticked by default: the devices are usually handed back with the badge.
interface ResignFormValues {
  resign_date: string
  reason: string
  return_assets: boolean
}

const emptyResignForm = (): ResignFormValues => ({
  resign_date: businessToday(),
  reason: '',
  return_assets: true,
})

// The Base地 of the filter row as request parameters: a chosen district (a province takes in every city under it), the
// text of 其他（手填）(the city texts in use that are not in the dictionary), or 「未填」, which the server is asked as
// a flag: a city can be called anything, so no text says "nobody".
function cityFilterParams(value: CityValue) {
  if (value.code === CITY_NONE) return { no_base_city: true }
  if (value.code && value.code !== CITY_OTHER) return { district_code: value.code }
  const text = value.text.trim()
  return text ? { base_city: text } : {}
}

// MUI's 12-column grid as plain CSS, with the same spans per breakpoint (xs: 12 = full row).
const FORM_GRID: Sx = { display: 'grid', gridTemplateColumns: 'repeat(12, minmax(0, 1fr))', columnGap: 2, rowGap: 2 }
// The grid spaces its cells itself, so a form item inside one adds no margin of its own.
const NO_ITEM_MARGIN = { marginBottom: 0 }
const SPAN_FULL: Sx = { gridColumn: '1 / -1' }
const SPAN_THIRD: Sx = { gridColumn: { xs: '1 / -1', sm: 'span 4' } }
const SPAN_HALF: Sx = { gridColumn: { xs: '1 / -1', sm: 'span 6' } }
const SPAN_HALF_THIRD: Sx = { gridColumn: { xs: '1 / -1', sm: 'span 6', md: 'span 4' } }

function FormSection({ title, first, children }: { title: string; first?: boolean; children: ReactNode }) {
  return (
    <Box component="section" sx={{ mt: first ? 0 : 3 }}>
      <Text
        variant="subtitle2"
        sx={{ mb: 1.5, pb: 0.75, borderBottom: 1, borderColor: 'divider', color: 'text.secondary', fontWeight: 600 }}
      >
        {title}
      </Text>
      <Box sx={FORM_GRID}>{children}</Box>
    </Box>
  )
}

const EMPLOYEE_SAMPLE_COLUMNS: SampleColumn[] = [
  { key: 'name', zh: '姓名', en: 'Name' },
  { key: 'english_name', zh: '英文名', en: 'English Name' },
  { key: 'employee_no', zh: '工号', en: 'Employee No' },
  { key: 'wecom_userid', zh: '账号', en: 'WeCom Account' },
  { key: 'gender', zh: '性别', en: 'Gender' },
  { key: 'email', zh: '邮箱', en: 'Email' },
  { key: 'phone', zh: '手机', en: 'Phone' },
  { key: 'telephone', zh: '座机', en: 'Telephone' },
  { key: 'alias', zh: '别名', en: 'Alias' },
  { key: 'position', zh: '岗位', en: 'Position' },
  { key: 'base_level', zh: '等级', en: 'Base Level' },
  { key: 'tech_stack', zh: '技术栈', en: 'Tech Stack' },
  { key: 'hire_date', zh: '入职日期', en: 'Hire Date' },
  { key: 'department_ids', zh: '部门id', en: 'Department IDs' },
  { key: 'primary_dept_id', zh: '主部门id', en: 'Primary Dept ID' },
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
  if (invalidDepts.length) warns.push(`deptNotFound:${invalidDepts.join(', ')}`)
  if (row.department_unmatched?.length) warns.push(`deptNameUnmatched:${row.department_unmatched.join(', ')}`)
  return warns
}

export function EmployeeListPage() {
  // The address may bring a filter with it: the dashboard's own-staff figure opens this list on that company
  // (/employees?company_id=N). The reader owns the filters from then on; the address is read once, on the way in.
  const [searchParams, setSearchParams] = useSearchParams()
  const [search, setSearch] = useState({ name: '', employment: 'current' as EmploymentView, upcomingOnly: false, gender: '', department_id: '', project_id: '', company_id: searchParams.get('company_id') ?? '', workplace_id: '', city: EMPTY_CITY, position: '', base_level: '' })
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: DEFAULT_PAGE_SIZE })
  const [sortModel, setSortModel] = useState<TableSort[]>([])
  const [selectedRowKeys, setSelectedRowKeys] = useState<Key[]>([])
  const selectedIds = selectedRowKeys.map(Number)
  const clearSelection = () => setSelectedRowKeys([])
  const updateSearch = (patch: Partial<typeof search>) => {
    setSearch(s => ({ ...s, ...patch }))
    setPaginationModel(m => ({ ...m, page: 0 }))
    clearSelection()
  }
  // "Leaving soon" is a filter inside the current view, not a view of its own: someone who leaves next month is
  // still on the payroll today, so the current and upcoming counts overlap.
  const changeView = (view: EmploymentView) => {
    updateSearch({ employment: view, upcomingOnly: false })
    // Former employees are read newest resignation first.
    setSortModel(view === 'left' ? [{ field: 'resign_date', order: 'desc' as const }] : [])
  }
  const [modalOpen, setModalOpen] = useState(false)
  const [editingEmp, setEditingEmp] = useState<Employee | null>(null)
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [drawerTab, setDrawerTab] = useState<'overview' | 'projects' | 'history' | 'hr' | 'audit'>('overview')
  const [selectedEmp, setSelectedEmp] = useState<Employee | null>(null)
  const [deleteConfirm, setDeleteConfirm] = useState<Employee | null>(null)
  const [resignEmp, setResignEmp] = useState<Employee | null>(null)
  const [joinEmp, setJoinEmp] = useState<Employee | null>(null)
  const [removeAssignment, setRemoveAssignment] = useState<ProjectAssignment | null>(null)
  const [resignLoading, setResignLoading] = useState(false)
  const [onboardGuideEmp, setOnboardGuideEmp] = useState<{ emp: Employee; hasProject: boolean } | null>(null)
  const [filtersOpen, setFiltersOpen] = useState(false)
  // A chosen city counts like any other filter, whether it came from the dictionary, was typed in, or is 「未填」.
  const cityChosen = search.city.code !== null || search.city.text.trim() !== ''
  const moreFilterCount = [search.company_id, search.project_id, search.gender, search.workplace_id, search.position, search.base_level].filter(Boolean).length + (cityChosen ? 1 : 0)

  const [batchOpen, setBatchOpen] = useState(false)
  const [batchLoading, setBatchLoading] = useState(false)

  // Import state
  const [importDialogOpen, setImportDialogOpen] = useState(false)
  const [importRows, setImportRows] = useState<ImportEmployeeRow[]>([])
  const [importFileName, setImportFileName] = useState('')
  const [importResult, setImportResult] = useState<ImportResult | null>(null)
  const [importLoading, setImportLoading] = useState(false)
  const [importOverwrite, setImportOverwrite] = useState(false)
  // The add/edit dialog holds its own values and rules; saving goes through the form, which refuses an employee
  // without a name or a company and writes the message under the field it is missing from.
  const [form] = AntForm.useForm<EmployeeFormValues>()
  // What the dialog reads back while it is open: its title, the workplace list, the position hint and the month
  // a department change falls in.
  const nameValue = AntForm.useWatch('name', form) ?? ''
  const departmentIds = AntForm.useWatch('department_ids', form) ?? []
  const workplaceValue = AntForm.useWatch('workplace_id', form) ?? ''
  const positionValue = AntForm.useWatch('position', form) ?? ''
  const effectiveDateValue = AntForm.useWatch('effective_date', form) ?? ''
  // What the Base地 field holds: the picker takes its value and its handler as required props, and the item hands it
  // the form's own.
  const cityValue = AntForm.useWatch('city', form) ?? EMPTY_CITY
  // The batch dialog holds its own values too; its three boxes say what it does and to whom.
  const [batchForm] = AntForm.useForm<BatchFormValues>()
  const batchUpdateDept = AntForm.useWatch('update_dept', batchForm) ?? false
  const batchUpdateWorkplace = AntForm.useWatch('update_workplace', batchForm) ?? false
  const batchUpdateBaseCity = AntForm.useWatch('update_base_city', batchForm) ?? false
  const batchDepartmentIds = AntForm.useWatch('department_ids', batchForm) ?? []
  const batchCityValue = AntForm.useWatch('city', batchForm) ?? EMPTY_CITY
  const [resignDialog] = AntForm.useForm<ResignFormValues>()
  const toast = useToast()
  const queryClient = useQueryClient()
  const { t } = useTranslation()
  // hasPermission is called inside the selector so these re-evaluate once permissions load
  const canViewSensitive = useAuthStore(s => s.hasPermission('employee:view-sensitive'))
  const canViewSalary = useAuthStore(s => s.hasPermission('employee:view-salary'))
  const canSyncWecom = useAuthStore(s => s.hasPermission('wecom:sync-employees'))
  const canCreate = useAuthStore(s => s.hasPermission('employee:create'))
  const canEdit = useAuthStore(s => s.hasPermission('employee:edit'))
  const canViewSettlement = useAuthStore(s => s.hasPermission('settlement:view'))
  const canDelete = useAuthStore(s => s.hasPermission('employee:delete'))
  const canEditSalary = useAuthStore(s => s.hasPermission('employee:edit-salary'))
  const canViewDiscipline = useAuthStore(s => s.hasPermission('employee:view-discipline'))
  const canEditDiscipline = useAuthStore(s => s.hasPermission('employee:edit-discipline'))
  const showHrTab = canViewSensitive || canViewSalary || canViewDiscipline
  const navigate = useNavigate()

  const fromCandidate = Number(searchParams.get('from_candidate')) || null
  const viewId = Number(searchParams.get('view')) || null
  const [candidateDraft, setCandidateDraft] = useState<EmployeeDraft | null>(null)
  const [candidateMatches, setCandidateMatches] = useState<DuplicateMatch[]>([])
  const [candidateOpts, setCandidateOpts] = useState({ confirmDuplicates: false, markOnboarded: false, writeSalary: false })
  const draftAppliedFor = useRef<number | null>(null)
  const completedCandidateId = useRef<number | null>(null)

  // One place for the list parameters, so the table and the export cannot drift apart.
  const listParams = (s: typeof search) => {
    const { upcomingOnly, city, ...rest } = s
    return {
      ...rest,
      employment: s.employment === 'current' && upcomingOnly ? ('upcoming' as const) : s.employment,
      department_id: s.department_id ? Number(s.department_id) : undefined,
      project_id: s.project_id ? Number(s.project_id) : undefined,
      company_id: s.company_id ? Number(s.company_id) : undefined,
      workplace_id: s.workplace_id ? Number(s.workplace_id) : undefined,
      ...cityFilterParams(city),
    }
  }

  const { data } = useQuery({
    queryKey: ['employees', search, paginationModel, sortModel],
    queryFn: () => employeeApi.list({
      ...listParams(search),
      ...sortParams(sortModel),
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

  // Any active workplace may be given to an employee, whatever its company or client, in the server's order (我司
  // first, then pinyin), plus the one the employee already has (even when inactive, or deleted since: then its type
  // is unknown).
  const workplaceChoices = () => {
    const choices: { id: string; label: string; type?: WorkplaceType }[] = allWorkplaces
      .filter(w => w.is_active)
      .map(w => ({ id: String(w.id), label: w.name, type: w.type }))
    const current = editingEmp?.workplace
    if (current && workplaceValue === String(current.id) && !choices.some(c => c.id === String(current.id))) {
      choices.push({ id: String(current.id), label: t('employee.message.workplaceInactive', { name: current.name }), type: allWorkplaces.find(w => w.id === current.id)?.type })
    }
    return choices
  }

  // Picking a workplace also answers the Base地 while nobody has answered it yet: a workplace sits in a city, and the
  // person placed there usually is in it. What the reader chose - a district or a city typed in as 其他（手填）- is
  // never overwritten, and 不设置 answers nothing.
  const handleWorkplaceChange = (value: string) => {
    const picked = allWorkplaces.find(w => String(w.id) === value)
    const current = form.getFieldValue('city') as CityValue | undefined
    const answered = (current?.code ?? null) !== null || (current?.text ?? '').trim() !== ''
    if (picked?.district_code && !answered) form.setFieldValue('city', { code: picked.district_code, text: '' })
  }

  // Active employee assets in DetailDrawer or Offboarding dialog
  // a new person starts on the overview
  useEffect(() => { setDrawerTab('overview') }, [selectedEmp?.id])

  const activeEmpForAssets = resignEmp?.id ?? (drawerOpen ? selectedEmp?.id : undefined)
  const { data: empAssetsData } = useQuery({
    queryKey: ['assets', 'by-assignee', activeEmpForAssets],
    queryFn: () => assetApi.list({ status: 'assigned', page: 1, page_size: 200 }),
    enabled: !!activeEmpForAssets,
  })
  const empAssignedAssets = (empAssetsData?.success ? empAssetsData.data.items : []).filter(
    (a) => a.assigned_to === activeEmpForAssets,
  )

  // Every assignment the resignation ends: the server ends each one that has not left, planned and suspended included,
  // so the dialog lists all of them - a plan the operator cannot see is a plan they cannot object to.
  const { data: resignAllocData } = useQuery({
    queryKey: ['allocations', 'by-employee', resignEmp?.id],
    queryFn: () => allocationApi.listAssignments({ employee_id: resignEmp!.id, page: 1, page_size: 100 }),
    enabled: !!resignEmp,
  })
  const resignEndingAllocations = (resignAllocData?.success ? resignAllocData.data.items : []).filter(
    (a) => a.status !== 'left',
  )

  // A change dated inside a closed month still saves: the close that follows writes the difference as an adjustment.
  // Only a reader of the settlement is told so - the sentence is about a page they could not open otherwise.
  const effectiveMonth = effectiveDateValue.slice(0, 7)
  const { data: closedThroughData } = useQuery({
    queryKey: ['settlement', 'closed-through'],
    queryFn: () => settlementApi.closedThrough(),
    enabled: !!editingEmp && canViewSettlement,
    staleTime: 10 * 60 * 1000,
  })
  const closedThrough = closedThroughData?.success ? closedThroughData.data.closed_through : ''
  const effectiveInClosedMonth = !!closedThrough && effectiveMonth !== '' && effectiveMonth <= closedThrough

  const openResignDialog = (emp: Employee) => {
    setResignEmp(emp)
    resignDialog.setFieldsValue(emptyResignForm())
  }

  // The form has already refused a resignation without a day, so this only has the person.
  const handleConfirmResign = async (values: ResignFormValues) => {
    if (!resignEmp) return
    setResignLoading(true)
    try {
      // One request: the server ends every assignment on the resign date and returns the assets in one transaction.
      const res = await employeeApi.resign(resignEmp.id, {
        resign_date: values.resign_date,
        reason: values.reason || undefined,
        // The box is only drawn for someone who holds assets, and a field that is not on screen is not part of what
        // a save hands over: the answer is read from the form, where it is ticked by default.
        return_assets: resignDialog.getFieldValue('return_assets') ?? true,
      })
      for (const key of ['employees', 'allocations', 'assets']) {
        queryClient.invalidateQueries({ queryKey: [key] })
      }
      toast.success(
        t('lifecycle.resign.success', {
          name: resignEmp.name,
          allocCount: res.data.ended_assignments,
          assetCount: res.data.returned_assets,
        }),
      )
      if (selectedEmp?.id === resignEmp.id) {
        setSelectedEmp({ ...selectedEmp, status: 'resigned', resign_date: values.resign_date })
      }
      setResignEmp(null)
    } catch (e: unknown) {
      toast.error(apiErrorMessage(e, t('employee.toast.updateError')))
    } finally {
      setResignLoading(false)
    }
  }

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

  // Projects for filtering and for assigning a new employee; finished or cancelled ones are not offered in the add modal.
  const { data: projectsData } = useQuery({
    queryKey: ['projects', 'options', 'assignable'],
    queryFn: () => projectApi.options({ limit: 500 }),
  })
  const allProjectOptions = projectsData?.success ? projectsData.data : []
  const projectOptions = allProjectOptions.filter(p => p.status !== 'completed' && p.status !== 'cancelled')

  const activePositions = positionConfigData?.success ? positionConfigData.data.map(p => p.name) : []
  // the offer's position may not be in the position settings: it is offered as it is, with a hint
  const positionNotConfigured = fromCandidate != null && !!positionValue && !activePositions.includes(positionValue)
  const techStackOptions = techStackData?.success ? techStackData.data.map(t => t.name) : []

  const createMutation = useMutation({
    mutationFn: (data: CreateEmployeeRequest) => employeeApi.create(data),
    onSuccess: (res, vars) => {
      toast.success(t('employee.toast.createSuccess'))
      queryClient.invalidateQueries({ queryKey: ['employees'] })
      setModalOpen(false)
      resetForm()
      if (res.success && res.data) {
        setOnboardGuideEmp({ emp: res.data, hasProject: !!vars.project_id })
      }
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('employee.toast.createError'))),
  })

  // ---- Opened from a candidate (the recruitment page): /employees?from_candidate=ID fills the add form from the
  // candidate's accepted offer, and the form is saved through the candidate's own endpoint so the employee and the
  // link on the candidate are written together. /employees?view=ID opens that employee's details.
  // A write invalidates the candidate queries, which refetches this draft, and a candidate that now has its employee
  // refuses to give one: that late error is not a reason to leave the page the write led to.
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
    completedCandidateId.current = null
    const d = res.data
    setEditingEmp(null)
    resetForm()
    form.setFieldsValue({
      name: d.draft.name,
      phone: d.draft.phone ?? '',
      email: d.draft.email ?? '',
      position: d.draft.position ?? '',
      company_id: d.draft.company_id != null ? String(d.draft.company_id) : defaultCompanyId,
      workplace_id: d.draft.workplace_id != null ? String(d.draft.workplace_id) : '',
      // an offer's Base地 is a text, so it arrives as 其他（手填）
      city: { code: d.draft.base_city ? CITY_OTHER : null, text: d.draft.base_city ?? '' },
      hire_date: d.draft.hire_date ?? '',
      project_id: d.draft.project_id != null ? String(d.draft.project_id) : '',
    })
    setCandidateDraft(d)
    setCandidateMatches(d.matches)
    setCandidateOpts({ confirmDuplicates: false, markOnboarded: d.default_mark_onboarded, writeSalary: false })
    setModalOpen(true)
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [draftQuery.data, fromCandidate])

  useEffect(() => {
    // A draft that cannot be read leaves the form here with nothing to fill it, so go back to the candidate — but
    // only when a candidate sent us here, and only once: invalidation can refetch the old draft before a router
    // transition commits, and that expected error must not cause a second back navigation after the link was made.
    if (!fromCandidate || completedCandidateId.current === fromCandidate || !draftQuery.error) return
    toast.error(recruitErrorMessage(t, draftQuery.error, t('employee.toast.fromCandidateDraftError')))
    navigate(-1)
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [draftQuery.error, fromCandidate])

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
    completedCandidateId.current = fromCandidate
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
    onSuccess: (res, vars) => {
      completedCandidateId.current = fromCandidate
      toast.success(t('employee.toast.fromCandidateCreated', { no: res.success ? res.data.employee.employee_no : '' }))
      for (const key of ['employees', 'candidates', 'candidate-timeline']) queryClient.invalidateQueries({ queryKey: [key] })
      setModalOpen(false)
      setSearchParams({}, { replace: true })
      if (res.success && res.data?.employee) {
        setOnboardGuideEmp({ emp: res.data.employee, hasProject: !!vars.project_id })
      } else {
        navigate(-1)
      }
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

  const resetForm = () => {
    form.setFieldsValue(emptyEmployeeForm(defaultCompanyId))
  }

  const handleOpenModal = async (emp?: Employee) => {
    if (emp) {
      try {
        const response = await employeeApi.get(emp.id)
        if (response.success && response.data) {
          const data = response.data
          setEditingEmp(data)
          form.setFieldsValue({
            ...emptyEmployeeForm(defaultCompanyId),
            name: data.name || '',
            english_name: data.english_name || '',
            company_id: String(data.company_id ?? defaultCompanyId),
            workplace_id: data.workplace_id ? String(data.workplace_id) : '',
            city: data.district_code
              ? { code: data.district_code, text: '' }
              : { code: data.base_city ? CITY_OTHER : null, text: data.base_city || '' },
            email: data.email || '',
            phone: data.phone || '',
            position: data.position || '',
            gender: data.gender || '',
            base_level: data.base_level || 'junior',
            is_project_resource: data.is_project_resource ?? true,
            tech_stack: data.tech_stack || [],
            hire_date: data.hire_date ? data.hire_date.substring(0, 10) : '',
            department_ids: data.departments?.map((d) => d.department_id) || [],
            primary_dept_id: String(data.departments?.find((d) => d.is_primary)?.department_id || data.departments?.[0]?.department_id || ''),
            // an edit is not on a project: the field it holds belongs to a new person
            project_id: '',
            effective_date: new Date().toISOString().slice(0, 10),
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

  // The form has already refused an employee without a name or a company.
  const handleSubmit = (values: EmployeeFormValues) => {
    const primaryDeptId = values.department_ids.includes(Number(values.primary_dept_id))
      ? Number(values.primary_dept_id)
      : values.department_ids[0]
    if (editingEmp) {
      updateMutation.mutate({
        id: editingEmp.id,
        data: {
          name: values.name,
          company_id: Number(values.company_id),
          // always sent on an edit: 0 clears the workplace, and the empty pair clears the Base地 (leaving them out
          // means "unchanged")
          workplace_id: Number(values.workplace_id) || 0,
          ...cityFields(values.city, true),
          english_name: values.english_name || undefined,
          email: values.email || undefined,
          phone: values.phone || undefined,
          position: values.position || undefined,
          gender: values.gender || undefined,
          base_level: values.base_level,
          is_project_resource: values.is_project_resource,
          tech_stack: values.tech_stack,
          hire_date: values.hire_date || undefined,
          department_ids: values.department_ids,
          primary_dept_id: primaryDeptId,
          effective_date: values.effective_date || undefined,
        },
      })
    } else {
      const payload: CreateEmployeeRequest = {
        name: values.name,
        company_id: Number(values.company_id),
        workplace_id: values.workplace_id ? Number(values.workplace_id) : undefined,
        ...cityFields(values.city),
        english_name: values.english_name || undefined,
        email: values.email || undefined,
        phone: values.phone || undefined,
        position: values.position || undefined,
        gender: values.gender || undefined,
        base_level: values.base_level,
        is_project_resource: values.is_project_resource,
        tech_stack: values.tech_stack,
        hire_date: values.hire_date || undefined,
        department_ids: values.department_ids,
        primary_dept_id: primaryDeptId,
        project_id: values.project_id ? Number(values.project_id) : undefined,
      }
      if (fromCandidate) candidateCreateMutation.mutate(payload)
      else createMutation.mutate(payload)
    }
  }

  // The picker's own value is the form's; what is left here is the primary department staying inside the choice.
  const handleDeptChange = (ids: number[]) => {
    const primary = String(form.getFieldValue('primary_dept_id') ?? '')
    if (!ids.includes(Number(primary))) form.setFieldValue('primary_dept_id', String(ids[0] ?? ''))
  }

  const handleViewDetails = (emp: Employee) => {
    setSelectedEmp(emp)
    setDrawerOpen(true)
  }

  const openBatchDialog = () => {
    // 部门 starts ticked: that is what a batch change is usually for.
    batchForm.setFieldsValue({ ...EMPTY_BATCH_FORM, update_dept: true })
    setBatchOpen(true)
  }

  // The form has already refused an empty batch and a department batch without a department.
  const handleBatchSubmit = async (values: BatchFormValues) => {
    const patch: UpdateEmployeeRequest = {}
    if (values.update_dept) {
      const primaryId = values.department_ids.includes(Number(values.primary_dept_id))
        ? Number(values.primary_dept_id)
        : values.department_ids[0]
      patch.department_ids = values.department_ids
      patch.primary_dept_id = primaryId
    }
    if (values.update_workplace) {
      patch.workplace_id = Number(values.workplace_id) || 0
    }
    if (values.update_base_city) {
      // a batch writes the same pair an edit does
      Object.assign(patch, cityFields(values.city, true))
    }
    setBatchLoading(true)
    try {
      const results = await Promise.allSettled(selectedIds.map((id) => employeeApi.update(id, patch)))
      const done = results.filter((r) => r.status === 'fulfilled' && r.value.success).length
      const failed = selectedIds.length - done
      queryClient.invalidateQueries({ queryKey: ['employees'] })
      setBatchOpen(false)
      clearSelection()
      if (failed > 0) {
        toast.warning(t('employee.batch.partial', { done, total: selectedIds.length, failed }))
      } else {
        toast.success(t('employee.batch.success', { count: done }))
      }
    } finally {
      setBatchLoading(false)
    }
  }

  // The batch dialog's own picker: the value is the form's, and the primary department stays inside the choice.
  const handleBatchDeptChange = (ids: number[]) => {
    const primary = String(batchForm.getFieldValue('primary_dept_id') ?? '')
    if (!ids.includes(Number(primary))) batchForm.setFieldValue('primary_dept_id', String(ids[0] ?? ''))
  }

  const handleImport = async () => {
    if (!importRows.length) return
    setImportLoading(true)
    try {
      // `department_unmatched` is only for the preview warnings; the server does not know it.
      const payload = importRows.map((row) => {
        const copy = { ...row }
        delete copy.department_unmatched
        return copy
      })
      const res = await employeeApi.import(payload, importOverwrite)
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
      const { headers, rows: rawRows } = await parseTableFile(file)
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
      const rows: ImportEmployeeRow[] = []
      for (const rawRow of rawRows) {
        const vals = rawRow.map(v => cleanText(v))
        const get = (key: string) => vals[headers.indexOf(key)] || ''
        const deptRaw = get('department_ids') || get('部门id') || get('部门') || get('department')
        const primaryDeptRaw = get('primary_dept_id') || get('主部门id')
        const techRaw = get('tech_stack') || get('技术栈')
        const genderRaw = get('gender') || get('性别')
        const gender = genderRaw === '男' ? 'male' : genderRaw === '女' ? 'female' : genderRaw
        const baseLevelRaw = get('base_level') || get('等级')
        const base_level = baseLevelMap[baseLevelRaw] || baseLevelRaw
        const hire_date = normalizeDate(get('hire_date') || get('入职日期'))
        const { ids: deptIds, unmatched: deptUnmatched } = resolveDepartmentCell(deptRaw, deptPathMap)
        const primaryDeptId = Number(primaryDeptRaw) || undefined
        const techStack = techRaw ? techRaw.split(/[|,，、]/).map((s) => s.trim()).filter(Boolean) : undefined

        const row: ImportEmployeeRow = {
          name: cleanText(get('name') || get('姓名')),
          english_name: get('english_name') || get('英文名') || undefined,
          employee_no: cleanText(get('employee_no') || get('工号')),
          wecom_userid: get('wecom_userid') || get('账号') || undefined,
          gender,
          email: get('email') || get('邮箱') || get('企业邮箱'),
          phone: get('phone') || get('手机'),
          telephone: get('telephone') || get('座机') || undefined,
          alias: get('alias') || get('别名') || undefined,
          position: get('position') || get('岗位') || get('职务'),
          base_level,
          tech_stack: techStack,
          hire_date,
          department_ids: deptIds,
          department_unmatched: deptUnmatched.length ? deptUnmatched : undefined,
          primary_dept_id: primaryDeptId,
          base_city: get('base_city') || get('base地') || get('base_地') || get('base') || undefined,
          workplace: get('workplace') || get('职场') || undefined,
          role: get('角色') || get('role') || undefined,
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

  // A cell control in the import preview repeats once per row, so its column title alone would leave the
  // screen reader with four "工号" boxes and no way to tell whose row it is editing.
  const cellAria = (column: string, row: ImportEmployeeRow) => t('employee.import.cellAria', { column, name: row.name })

  const updateImportRow = (index: number, field: keyof ImportEmployeeRow, value: unknown) => {
    setImportRows(prev => {
      const next = [...prev]
      next[index] = { ...next[index], [field]: value, ...(field === 'department_ids' ? { department_unmatched: undefined } : {}) }
      return next
    })
  }

  const warningLabel = (w: string): string => {
    if (w === 'hireDateFormat') return t('employee.import.warn.hireDateFormat')
    if (w.startsWith('genderUnknown:')) return t('employee.import.warn.genderUnknown', { value: w.split(':')[1] })
    if (w.startsWith('levelUnknown:')) return t('employee.import.warn.levelUnknown', { value: w.split(':')[1] })
    if (w.startsWith('levelMismatch:')) return t('employee.import.warn.levelMismatch', { level: w.split(':')[1] })
    if (w.startsWith('deptNotFound:')) return t('employee.import.warn.deptNotFound', { ids: w.split(':')[1] })
    if (w.startsWith('deptNameUnmatched:')) return t('employee.import.warn.deptNameUnmatched', { names: w.split(':')[1] })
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
  const [exporting, setExporting] = useState(false)

  const tenureOf = (emp: Employee) => {
    const months = tenureMonths(emp.hire_date, emp.resign_date)
    if (months == null) return '-'
    const years = Math.floor(months / 12)
    const rest = months % 12
    if (years === 0) return t('employee.tenure.months', { months: rest })
    if (rest === 0) return t('employee.tenure.years', { years })
    return t('employee.tenure.yearsMonths', { years, months: rest })
  }
  const isLeftView = search.employment === 'left'

  const handleExport = async () => {
    setExporting(true)
    try {
      const res = await employeeApi.list({
        ...listParams(search),
        page: 1,
        page_size: 1000,
      })
      const list = res.success ? res.data.items : []
      await exportToExcel(
        `${isLeftView ? 'former_employees' : 'employees'}_${businessToday()}.xlsx`,
        [
          { header: t('employee.field.employeeNo'), value: (r) => r.employee_no },
          { header: t('employee.field.name'), value: (r) => r.name },
          { header: t('employee.field.englishName'), value: (r) => r.english_name || '' },
          { header: t('common.label.gender'), value: (r) => r.gender === 'male' ? t('common.gender.male') : r.gender === 'female' ? t('common.gender.female') : '' },
          { header: t('employee.field.position'), value: (r) => r.position || '' },
          { header: t('employee.field.baseLevel'), value: (r) => t(`employee.baseLevel.${r.base_level}`, { defaultValue: r.base_level }) },
          { header: t('employee.field.projectResource'), value: (r) => r.is_project_resource ? t('common.bool.yes') : t('common.bool.no') },
          { header: t('employee.field.techStack'), value: (r) => listJoin(r.tech_stack ?? []) },
          { header: t('common.label.department'), value: (r) => r.departments?.map((d) => deptPathMap[d.department_id] || d.department?.name).join(' | ') || '' },
          { header: t('employee.field.company'), value: (r) => r.company?.display_name || r.company?.name || '' },
          { header: t('employee.field.baseCity'), value: (r) => cityLabel(r.district_name, r.district_name_en, r.base_city) },
          { header: t('employee.field.workplace'), value: (r) => r.workplace?.name || '' },
          { header: t('employee.field.hireDate'), value: (r) => r.hire_date ? r.hire_date.substring(0, 10) : '' },
          ...(isLeftView
            ? [
                { header: t('employee.field.resignDate'), value: (r: Employee) => dateOnly(r.resign_date) },
                { header: t('employee.field.tenure'), value: (r: Employee) => tenureOf(r) },
              ]
            : []),
          { header: t('employee.field.email'), value: (r) => r.email || '' },
          { header: t('employee.field.phone'), value: (r) => r.phone || '' },
          { header: t('common.label.status'), value: (r) => t(`employee.employment.${employmentState(r)}`) },
        ],
        list,
      )
    } catch (e) {
      toast.error(apiErrorMessage(e, t('common.toast.actionFailed')))
    } finally {
      setExporting(false)
    }
  }

  // The row's project quick actions: join a project, or move on from one the person is on.
  const projectActions = (emp: Employee) => [
    { key: 'join', label: t('employee.action.joinProject') },
    ...(emp.projects ?? []).map((p) => ({
      key: `leave:${p.assignment_id}`,
      label: t('employee.action.leaveProject', { name: p.name }),
    })),
  ]

  const handleProjectAction = (emp: Employee) => ({ key }: { key: string }) => {
    if (key === 'join') {
      setJoinEmp(emp)
      return
    }
    const leaving = (emp.projects ?? []).find((p) => `leave:${p.assignment_id}` === key)
    if (!leaving) return
    setRemoveAssignment({
      id: leaving.assignment_id,
      employee_id: emp.id,
      project_id: leaving.id,
      role: leaving.role,
      status: 'active',
      join_date: leaving.join_date,
      allocation_pct: leaving.allocation_pct,
      created_at: '',
      updated_at: '',
      employee: { id: emp.id, name: emp.name, employee_no: emp.employee_no },
      project: { id: leaving.id, name: leaving.name, code: leaving.code },
    })
  }

  const columns: ColumnsType<Employee> = [
    { key: 'employee_no', dataIndex: 'employee_no', title: t('employee.field.employeeNo'), width: 100, sorter: true },
    {
      key: 'name',
      dataIndex: 'name',
      title: t('employee.field.name'),
      width: 140,
      sorter: true,
      render: (_, row) => (
        <AntTooltip title={row.english_name ? `${row.name} (${row.english_name})` : row.name}>
          <span style={{ display: 'flex', alignItems: 'center', gap: 8, minWidth: 0 }}>
            {row.avatar && <img src={row.avatar} alt="" style={{ width: 24, height: 24, borderRadius: '50%', flexShrink: 0 }} />}
            <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
              {row.name}
              {row.english_name && <span style={{ color: '#999' }}> ({row.english_name})</span>}
            </span>
          </span>
        </AntTooltip>
      ),
    },
    {
      key: 'gender',
      dataIndex: 'gender',
      title: t('common.label.gender'),
      width: 68,
      render: (_, row) => (row.gender === 'male' ? t('common.gender.male') : row.gender === 'female' ? t('common.gender.female') : '-'),
    },
    {
      key: 'display_title',
      title: t('employee.field.displayTitle'),
      width: 140,
      render: (_, row) => {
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
          <span style={{ display: 'flex', alignItems: 'center', gap: 4 }}>
            <span>{display}</span>
            {hasMismatch && (
              <AntTooltip title={t('employee.warning.editSuggestion', { warnings })}>
                {/* The icon is the only carrier of the warning, so it keeps a name and takes focus (hover alone
                    never reaches it): a tooltip nobody can open is not a warning. */}
                <WarningIcon
                  tabIndex={0}
                  aria-label={t('employee.warning.editSuggestion', { warnings })}
                  style={{ fontSize: ICON_SIZE.md, color: palette.warning.main, cursor: 'help', flexShrink: 0 }}
                />
              </AntTooltip>
            )}
          </span>
        )
      },
    },
    {
      // What the person works on, read from the stacks they carry: 前端 / 后端 / 全栈 (both) / 移动端 / 数据 / 运维.
      key: 'direction',
      title: t('employee.field.direction'),
      width: 96,
      render: (_, row) => {
        const direction = techDirection(row.tech_stack)
        return direction ? (
          <AntTag color={DIRECTION_COLORS[direction]} style={{ marginInlineEnd: 0 }}>
            {t(`employee.direction.${direction}`)}
          </AntTag>
        ) : '-'
      },
    },
    {
      key: 'tech_stack',
      title: t('employee.field.techStack'),
      width: 200,
      render: (_, row) => {
        const stacks = row.tech_stack ?? []
        if (stacks.length === 0) return '-'
        const shown = stacks.slice(0, 3)
        return (
          <span style={{ display: 'flex', flexWrap: 'wrap', gap: 4 }}>
            {shown.map((stack) => (
              <AntTag key={stack} style={{ marginInlineEnd: 0 }}>{stack}</AntTag>
            ))}
            {stacks.length > shown.length && (
              <AntTooltip title={stacks.join('、')}>
                <AntTag style={{ marginInlineEnd: 0 }}>+{stacks.length - shown.length}</AntTag>
              </AntTooltip>
            )}
          </span>
        )
      },
    },
    {
      key: 'company',
      title: t('employee.field.company'),
      width: 120,
      render: (_, row) => row.company?.display_name || row.company?.name || '-',
    },
    {
      key: 'base_city',
      dataIndex: 'base_city',
      title: t('employee.field.baseCity'),
      width: 110,
      sorter: true,
      // a district shows as 省 / 市 (or just the province) in the language of the screen, a hand-typed city as it was
      // typed
      render: (_, row) => <CityName name={row.district_name} nameEn={row.district_name_en} text={row.base_city} />,
    },
    {
      key: 'workplace',
      title: t('employee.field.workplace'),
      width: 120,
      render: (_, row) => row.workplace?.name || '-',
    },
    {
      key: 'hire_date',
      dataIndex: 'hire_date',
      title: t('employee.field.hireDate'),
      width: 110,
      sorter: true,
      render: (_, row) => (row.hire_date ? row.hire_date.substring(0, 10) : '-'),
    },
    // A former employee's record keeps the departments they held, so that is the last one they belonged to.
    ...(isLeftView
      ? ([
          {
            key: 'resign_date',
            dataIndex: 'resign_date',
            title: t('employee.field.resignDate'),
            width: 110,
            sorter: true,
            render: (_, row) => dateOnly(row.resign_date) || '-',
          },
          {
            key: 'tenure',
            title: t('employee.field.tenure'),
            width: 110,
            render: (_, row) => tenureOf(row),
          },
        ] satisfies ColumnsType<Employee>)
      : []),
    {
      key: 'projects',
      title: t('employee.field.project'),
      width: 150,
      render: (_, row) => {
        const projects = row.projects ?? []
        if (projects.length === 0) return '-'
        return (
          <span style={{ display: 'flex', flexWrap: 'wrap', gap: 4 }}>
            {projects.map((p) => (
              <AntTooltip key={p.assignment_id} title={p.code ? `${p.name} (${p.code})` : p.name}>
                <AntTag style={{ marginInlineEnd: 0 }}>{p.allocation_pct > 0 ? `${p.name} ${p.allocation_pct}%` : p.name}</AntTag>
              </AntTooltip>
            ))}
          </span>
        )
      },
    },
    {
      key: 'departments',
      title: isLeftView ? t('employee.field.lastDepartment') : t('common.label.department'),
      width: 160,
      ellipsis: true,
      render: (_, row) =>
        row.departments?.map((d: EmployeeDepartment) => deptPathMap[d.department_id] || d.department?.name).join(' | ') || '-',
    },
    {
      key: 'status',
      title: t('common.label.status'),
      width: 96,
      render: (_, row) => {
        const state = employmentState(row)
        const chip = state === 'current' ? 'active' : state === 'upcoming' ? 'pending' : state === 'left' ? 'resigned' : state
        return <StatusChip status={chip} label={t(`employee.employment.${state}`)} />
      },
    },
    {
      key: 'wecom_status',
      title: 'WeCom',
      width: 90,
      render: (_, row) => (row.wecom_status ? <WeComStatusChip status={row.wecom_status} /> : '-'),
    },
    ...((canEdit || canDelete)
      ? ([
          {
            key: 'actions',
            title: t('common.label.actions'),
            width: (canEdit && canDelete ? 108 : canEdit ? 80 : 56) + (canEdit ? 36 : 0),
            fixed: 'right' as const,
            render: (_, row) => (
              <AntSpace size={0}>
                {canEdit && (
                  <AntButton
                    type="text"
                    size="small"
                    icon={<EditIcon aria-hidden />}
                    data-testid="EditIcon"
                    aria-label={t('common.action.edit')}
                    title={t('common.action.edit')}
                    onClick={() => handleOpenModal(row)}
                  />
                )}
                {canEdit && !isLeftView && (
                  <AntDropdown trigger={['click']} menu={{ items: projectActions(row), onClick: handleProjectAction(row) }}>
                    <AntButton
                      type="text"
                      size="small"
                      icon={<ProjectIcon aria-hidden />}
                      aria-label={t('employee.action.manageProjects')}
                      aria-haspopup="menu"
                      title={t('employee.action.manageProjects')}
                    />
                  </AntDropdown>
                )}
                {canEdit && row.status === 'active' && (
                  <AntButton
                    type="text"
                    size="small"
                    icon={<LogoutOutlined style={{ color: palette.warning.main }} aria-hidden />}
                    aria-label={t('lifecycle.resign.action')}
                    title={t('lifecycle.resign.action')}
                    onClick={() => openResignDialog(row)}
                  />
                )}
                {canDelete && (
                  <AntButton
                    type="text"
                    size="small"
                    danger
                    icon={<DeleteIcon aria-hidden />}
                    aria-label={t('common.action.delete')}
                    title={t('common.action.delete')}
                    onClick={() => setDeleteConfirm(row)}
                  />
                )}
              </AntSpace>
            ),
          },
        ] satisfies ColumnsType<Employee>)
      : []),
  ]

  return (
    <ListPageShell
      actions={
        <>
          {canSyncWecom && (
            <AntTooltip title={t('employee.action.wecomSync')}>
              <AntButton
                type="text"
                icon={<SyncOutlined aria-hidden />}
                aria-label={t('employee.action.wecomSync')}
                onClick={() => navigate('/employees/wecom-sync')}
              />
            </AntTooltip>
          )}
          {canSyncWecom && (
            <AntTooltip title={t('employee.action.wecomPush')}>
              <AntButton
                type="text"
                icon={<SendIcon aria-hidden />}
                aria-label={t('employee.action.wecomPush')}
                onClick={() => navigate('/employees/wecom-push')}
              />
            </AntTooltip>
          )}
          <AntTooltip title={t('common.action.refresh')}>
            <AntButton
              type="text"
              icon={<RefreshIcon aria-hidden />}
              aria-label={t('common.action.refresh')}
              onClick={() => queryClient.invalidateQueries({ queryKey: ['employees'] })}
            />
          </AntTooltip>
          <AntButton
            icon={<DownloadIcon aria-hidden />}
            aria-label={t('common.action.export')}
            onClick={handleExport}
            loading={exporting}
          >
            {t('common.action.export')}
          </AntButton>
          {canEdit && (
            <AntButton
              icon={<UploadIcon aria-hidden />}
              aria-label={t('employee.action.import')}
              onClick={() => {
                setImportResult(null)
                setImportRows([])
                setImportFileName('')
                setImportOverwrite(false)
                setImportDialogOpen(true)
              }}
            >
              {t('employee.action.import')}
            </AntButton>
          )}
          {canCreate && (
            <AntButton
              type="primary"
              icon={<AddIcon aria-hidden />}
              aria-label={t('employee.action.add')}
              onClick={() => handleOpenModal()}
            >
              {t('employee.action.add')}
            </AntButton>
          )}
        </>
      }
      filters={
        <>
          {/* Every filter names itself inside the control (see FilterControls.tsx), the way the other rows do: no
              words stand beside a box, and the width a label would take stays with the control. */}
          <FilterInput
            label={t('employee.filter.searchName')}
            allowClear
            value={search.name}
            onChange={(e) => updateSearch({ name: e.target.value })}
            // the one control that gives way first: it narrows to 120 before the row wraps, and never grows into the row
            style={{ flex: '0 1 140px', width: 140, minWidth: 120 }}
          />
          <AntSegmented
            aria-label={t('common.label.status')}
            value={search.employment}
            onChange={(value) => changeView(value as EmploymentView)}
            options={[
              { label: t('employee.view.current'), value: 'current' },
              { label: t('employee.view.left'), value: 'left' },
              { label: t('employee.view.all'), value: 'all' },
            ]}
          />
          {search.employment === 'current' && (
            <AntCheckbox checked={search.upcomingOnly} onChange={(e) => updateSearch({ upcomingOnly: e.target.checked })}>
              {t('employee.view.upcomingOnly')}
            </AntCheckbox>
          )}
          {/* The shared cascading picker, as on every other row: one column per level, and a box wide enough to read
              the path it had chosen. */}
          <DepartmentCascader
            multiple={false}
            width={200}
            showUnassigned
            unassignedLabel={t('common.option.noData')}
            departments={deptData?.success ? deptData.data.departments : []}
            label={t('common.label.department')}
            prefix={t('common.label.department')}
            value={search.department_id ? Number(search.department_id) : null}
            onChange={(id) => updateSearch({ department_id: id == null ? '' : String(id) })}
          />
          <AntBadge count={moreFilterCount} size="small">
            <AntPopover
              open={filtersOpen}
              onOpenChange={setFiltersOpen}
              trigger="click"
              placement="bottomLeft"
              content={
                // Two columns, each field named: seven unlabelled dropdowns in one column left the reader guessing
                // which one was 公司 and which was 岗位.
                <div style={{ width: 400 }}>
                  <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 12 }}>
                    <FilterSelect
                      label={t('employee.filter.company')}
                        style={{ width: '100%' }}
                        id="employee-filter-company"
                        aria-label={t('employee.filter.company')}
                        value={search.company_id}
                        onChange={(value) => updateSearch({ company_id: value })}
                        options={[
                          { value: '', label: t('common.option.all') },
                          ...companies.map((c) => ({ value: String(c.id), label: c.display_name || c.name })),
                        ]}
                      />
                    <FilterSelect
                      label={t('employee.filter.project')}
                        style={{ width: '100%' }}
                        id="employee-filter-project"
                        aria-label={t('employee.filter.project')}
                        value={search.project_id}
                        onChange={(value) => updateSearch({ project_id: value })}
                        options={[
                          { value: '', label: t('common.option.all') },
                          ...allProjectOptions.map((p) => ({ value: String(p.id), label: p.name })),
                          { value: '-1', label: t('common.option.noData') },
                        ]}
                      />
                    <FilterSelect
                      label={t('employee.filter.position')}
                        style={{ width: '100%' }}
                        id="employee-filter-position"
                        aria-label={t('employee.filter.position')}
                        value={search.position}
                        onChange={(value) => updateSearch({ position: value, base_level: '' })}
                        options={[
                          { value: '', label: t('common.option.all') },
                          ...activePositions.map((position) => ({ value: position, label: position })),
                        ]}
                      />
                    <FilterSelect
                      label={t('employee.filter.level')}
                        style={{ width: '100%' }}
                        id="employee-filter-level"
                        aria-label={t('employee.filter.level')}
                        value={search.base_level}
                        disabled={!search.position}
                        onChange={(value) => updateSearch({ base_level: value })}
                        options={[
                          { value: '', label: t('common.option.all') },
                          ...Object.keys(BASE_LEVEL_LABELS).map((level) => ({ value: level, label: t(`employee.baseLevel.${level}`) })),
                        ]}
                      />
                    <FilterSelect
                      label={t('employee.filter.workplace')}
                        style={{ width: '100%' }}
                        id="employee-filter-workplace"
                        aria-label={t('employee.filter.workplace')}
                        value={search.workplace_id}
                        onChange={(value) => updateSearch({ workplace_id: value })}
                        options={[
                          { value: '', label: t('common.option.all') },
                          ...allWorkplaces.map((w) => ({
                            value: String(w.id),
                            label: `${w.name}（${w.type === 'onsite' ? clientLabel(w.client_short_name, w.client_name) : w.company_name}）`,
                          })),
                          { value: '-1', label: t('common.option.noData') },
                        ]}
                      />
                    <FilterSelect
                      label={t('common.label.gender')}
                        style={{ width: '100%' }}
                        id="employee-filter-gender"
                        aria-label={t('common.label.gender')}
                        value={search.gender}
                        onChange={(value) => updateSearch({ gender: value })}
                        options={[
                          { value: '', label: t('common.option.all') },
                          { value: 'male', label: t('common.gender.male') },
                          { value: 'female', label: t('common.gender.female') },
                        ]}
                      />
                      <CityField
                        label={t('employee.filter.baseCity')}
                        placeholder={t('employee.filter.baseCity')}
                        value={search.city}
                        onChange={(city) => updateSearch({ city })}
                        includeNone
                      />
                  </div>
                  {moreFilterCount > 0 && (
                    <AntButton
                      size="small"
                      style={{ marginTop: 12 }}
                      onClick={() => updateSearch({ company_id: '', project_id: '', gender: '', workplace_id: '', city: EMPTY_CITY, position: '', base_level: '' })}
                    >
                      {t('common.filter.clearMore')}
                    </AntButton>
                  )}
                </div>
              }
            >
              <AntButton
                type={moreFilterCount > 0 ? 'primary' : 'default'}
                icon={<FilterIcon aria-hidden />}
                aria-label={t('common.filter.more')}
                title={t('common.filter.more')}
                aria-expanded={filtersOpen}
              >
                {t('employee.filter.more')}
              </AntButton>
            </AntPopover>
          </AntBadge>
        </>
      }
      selectionBar={
        canEdit && !isLeftView ? (
          <SelectionBar count={selectedIds.length} onClear={clearSelection}>
            <AntButton
              type="primary"
              size="small"
              icon={<EditIcon aria-hidden />}
              aria-label={t('employee.action.batchUpdate')}
              onClick={openBatchDialog}
            >
              {t('employee.action.batchUpdate')}
            </AntButton>
          </SelectionBar>
        ) : undefined
      }
    >
      <AntDataTable
        rows={employees}
        columns={columns}
        rowKey="id"
        total={data?.success ? data.data.total : 0}
        page={paginationModel.page}
        pageSize={paginationModel.pageSize}
        onPageChange={(page, pageSize) => setPaginationModel({ page, pageSize })}
        sort={sortModel}
        onSortChange={(next) => {
          setSortModel(next)
          setPaginationModel((m) => ({ ...m, page: 0 }))
        }}
        selectedKeys={canEdit && !isLeftView ? selectedRowKeys : undefined}
        onSelectionChange={canEdit && !isLeftView ? setSelectedRowKeys : undefined}
        onRowClick={(row) => handleViewDetails(row)}
      />

      {/* Batch Update Dialog */}
      <AntModal
        open={batchOpen}
        onCancel={batchLoading ? undefined : () => setBatchOpen(false)}
        title={t('employee.batch.title')}
        width={480}
        footer={[
          <AntButton key="cancel" onClick={() => setBatchOpen(false)} disabled={batchLoading}>{t('common.action.cancel')}</AntButton>,
          <AntButton key="ok" type="primary" onClick={() => batchForm.submit()} disabled={batchLoading}>{t('common.action.save')}</AntButton>,
        ]}
      >
        <AntForm form={batchForm} layout="vertical" onFinish={handleBatchSubmit} initialValues={{ ...EMPTY_BATCH_FORM, update_dept: true }}>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <AntAlert type="info" showIcon title={t('employee.batch.hint', { count: selectedIds.length })} />
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
              {/* The three boxes are one question - what to change - so the answer is asked for under the first of
                  them: at least one has to be ticked. */}
              <AntForm.Item
                name="update_dept"
                valuePropName="checked"
                dependencies={['update_workplace', 'update_base_city']}
                rules={[{
                  validator: (_, value: boolean) => (
                    value || batchForm.getFieldValue('update_workplace') || batchForm.getFieldValue('update_base_city')
                      ? Promise.resolve()
                      : Promise.reject(new Error(t('employee.batch.selectAtLeastOne')))
                  ),
                }]}
                style={NO_ITEM_MARGIN}
              >
                <AntCheckbox>{t('employee.batch.updateDepartment')}</AntCheckbox>
              </AntForm.Item>
              {batchUpdateDept && (
                <Box sx={{ pl: 4, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
                  {/* The picker takes its value and its handler as required props; the item hands it both. */}
                  <AntForm.Item name="department_ids" style={NO_ITEM_MARGIN} rules={[{ required: true, message: t('employee.batch.deptRequired') }]}>
                    <DepartmentCascader
                      multiple
                      fullWidth
                      departments={deptData?.success ? deptData.data.departments : []}
                      label={t('common.label.department')}
                      value={batchDepartmentIds}
                      onChange={handleBatchDeptChange}
                    />
                  </AntForm.Item>
                  {batchDepartmentIds.length > 1 && (
                    <AntForm.Item name="primary_dept_id" label={t('employee.field.primaryDept')} style={NO_ITEM_MARGIN}>
                      <AntSelect options={batchDepartmentIds.map((id) => ({ value: String(id), label: String(deptPathMap[id] ?? id) }))} />
                    </AntForm.Item>
                  )}
                </Box>
              )}
            </Box>
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
              <AntForm.Item name="update_workplace" valuePropName="checked" style={NO_ITEM_MARGIN}>
                <AntCheckbox>{t('employee.batch.updateWorkplace')}</AntCheckbox>
              </AntForm.Item>
              {batchUpdateWorkplace && (
                <Box sx={{ pl: 4 }}>
                  <AntForm.Item name="workplace_id" label={t('employee.field.workplace')} style={NO_ITEM_MARGIN}>
                    <AntSelect
                      options={[
                        { value: '', label: t('employee.placeholder.workplaceNone') },
                        ...allWorkplaces.filter((w) => w.is_active).map((w) => ({
                          value: String(w.id),
                          label: `${w.name}（${w.company_name}）`,
                        })),
                      ]}
                    />
                  </AntForm.Item>
                </Box>
              )}
            </Box>
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
              <AntForm.Item name="update_base_city" valuePropName="checked" style={NO_ITEM_MARGIN}>
                <AntCheckbox>{t('employee.batch.updateBaseCity')}</AntCheckbox>
              </AntForm.Item>
              {batchUpdateBaseCity && (
                <Box sx={{ pl: 4 }}>
                  <AntForm.Item name="city" label={t('employee.field.baseCity')} style={NO_ITEM_MARGIN}>
                    <CityField
                      label={t('employee.field.baseCity')}
                      value={batchCityValue}
                      onChange={(city) => batchForm.setFieldValue('city', city)}
                    />
                  </AntForm.Item>
                </Box>
              )}
            </Box>
          </Box>
        </AntForm>
      </AntModal>

      {/* Add/Edit Dialog */}
      <AntModal
        open={modalOpen}
        onCancel={closeModal}
        width={640}
        title={
          <Box sx={{ display: 'flex', flexDirection: 'column', minWidth: 0, pr: 1 }}>
            <Text variant="h6" component="div" noWrap>
              {editingEmp
                ? `${t('employee.dialog.editTitle')} · ${nameValue || editingEmp.name}`
                : t('employee.dialog.addTitle')}
            </Text>
            <Text variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
              {editingEmp
                ? [`${t('employee.field.employeeNo')} ${editingEmp.employee_no}`, t(`employee.status.${editingEmp.status}`, { defaultValue: editingEmp.status })].filter(Boolean).join(' · ')
                : t('employee.message.employeeNoAuto')}
            </Text>
          </Box>
        }
        footer={[
          <AntButton key="cancel" onClick={closeModal}>{t('common.action.cancel')}</AntButton>,
          <AntButton
            key="ok"
            type="primary"
            onClick={() => form.submit()}
            disabled={createMutation.isPending || updateMutation.isPending || candidateCreateMutation.isPending || candidateBlocked}
          >
            {editingEmp ? t('common.action.update') : t('common.action.create')}
          </AntButton>,
        ]}
      >
        <AntForm form={form} layout="vertical" onFinish={handleSubmit} initialValues={emptyEmployeeForm(defaultCompanyId)}>
          <Box>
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
                salaryElsewhere={!canViewSalary}
                onLink={(id) => candidateLinkMutation.mutate(id)}
                linking={candidateLinkMutation.isPending}
              />
            )}
            <FormSection title={t('employee.label.sectionBasic')} first>
              <Box sx={SPAN_THIRD}>
                <AntForm.Item
                  name="name"
                  label={t('employee.field.name')}
                  rules={[{ required: true, message: t('common.toast.requiredFields') }]}
                  style={NO_ITEM_MARGIN}
                >
                  <AntInput />
                </AntForm.Item>
              </Box>
              <Box sx={SPAN_THIRD}>
                <AntForm.Item name="english_name" label={t('employee.field.englishName')} style={NO_ITEM_MARGIN}>
                  <AntInput />
                </AntForm.Item>
              </Box>
              <Box sx={SPAN_THIRD}>
                <AntForm.Item name="gender" label={t('common.label.gender')} style={NO_ITEM_MARGIN}>
                  <AntSelect
                    options={[
                      { value: '', label: t('common.option.none') },
                      { value: 'male', label: t('common.gender.male') },
                      { value: 'female', label: t('common.gender.female') },
                    ]}
                  />
                </AntForm.Item>
              </Box>
            </FormSection>

            <FormSection title={t('employee.label.sectionOrg')}>
              <Box sx={SPAN_HALF_THIRD}>
                <AntForm.Item
                  name="company_id"
                  label={t('employee.field.company')}
                  rules={[{ required: true, message: t('common.toast.requiredFields') }]}
                  style={NO_ITEM_MARGIN}
                >
                  <AntSelect options={companies.map((c) => ({ value: String(c.id), label: c.name }))} />
                </AntForm.Item>
              </Box>
              <Box sx={SPAN_HALF_THIRD}>
                {/* The picker takes its value and its handler as required props; the item hands it both. The label is
                    the item's, like every field beside it: without one the picker sat a label's height above its row. */}
                <AntForm.Item name="department_ids" label={t('common.label.department')} style={NO_ITEM_MARGIN}>
                  <DepartmentCascader
                    fullWidth
                    departments={deptData?.success ? deptData.data.departments : []}
                    label={t('common.label.department')}
                    value={departmentIds}
                    onChange={handleDeptChange}
                  />
                </AntForm.Item>
              </Box>
              <Box sx={SPAN_HALF_THIRD}>
                <AntForm.Item
                  name="primary_dept_id"
                  label={t('employee.field.primaryDept')}
                  extra={departmentIds.length === 0 ? t('employee.message.primaryDeptNoDept') : undefined}
                  style={NO_ITEM_MARGIN}
                >
                  <AntSelect disabled={departmentIds.length === 0} options={departmentIds.map((id) => ({ value: String(id), label: String(deptPathMap[id] ?? id) }))} />
                </AntForm.Item>
              </Box>
              {editingEmp && (
                <Box sx={SPAN_HALF_THIRD}>
                  {/* the day a department change applies from; only an edit has one */}
                  <AntForm.Item
                    name="effective_date"
                    label={t('employee.field.effectiveDate')}
                    extra={effectiveInClosedMonth
                      ? t('employee.message.effectiveDateClosedMonth', { month: closedThrough })
                      : t('employee.message.effectiveDateHint')}
                    style={NO_ITEM_MARGIN}
                  >
                    <AntInput type="date" />
                  </AntForm.Item>
                </Box>
              )}
              <Box sx={SPAN_HALF_THIRD}>
                <AntForm.Item
                  name="workplace_id"
                  label={t('employee.field.workplace')}
                  extra={workplaceChoices().length === 0 ? t('employee.message.workplaceNoOptions') : t('employee.message.workplaceHint')}
                  style={NO_ITEM_MARGIN}
                >
                  <AntSelect
                    onChange={handleWorkplaceChange}
                    options={[
                      { value: '', label: t('employee.placeholder.workplaceNone'), type: undefined as WorkplaceType | undefined },
                      ...workplaceChoices().map((w) => ({ value: w.id, label: w.label, type: w.type })),
                    ]}
                    optionRender={(option) => (
                      <span style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                        {option.data.label}
                        {option.data.type && (
                          <AntTag
                            color={option.data.type === 'own' ? 'blue' : undefined}
                            variant="outlined"
                            style={{ marginInlineStart: 'auto' }}
                          >
                            {t(`workplace.label.${option.data.type}`)}
                          </AntTag>
                        )}
                      </span>
                    )}
                  />
                </AntForm.Item>
              </Box>
              <Box sx={SPAN_HALF_THIRD}>
                <AntForm.Item
                  name="city"
                  label={t('employee.field.baseCity')}
                  extra={t('employee.message.baseCityHint')}
                  style={NO_ITEM_MARGIN}
                >
                  {/* 省 → 市 from the dictionary, or 其他（手填） with the city typed into the box under it. */}
                  <CityField
                    label={t('employee.field.baseCity')}
                    value={cityValue}
                    onChange={(city) => form.setFieldValue('city', city)}
                  />
                </AntForm.Item>
              </Box>
              <Box sx={SPAN_HALF_THIRD}>
                <AntForm.Item name="hire_date" label={t('employee.field.hireDate')} style={NO_ITEM_MARGIN}>
                  <AntInput type="date" />
                </AntForm.Item>
              </Box>
              <Box sx={SPAN_HALF_THIRD}>
                {/* The offer a candidate accepted may name a position that is not configured yet: the field is
                    marked as one to fill in, but a person can be saved without it. */}
                <AntForm.Item
                  name="position"
                  label={t('employee.field.position')}
                  required
                  extra={positionNotConfigured ? t('employee.warning.positionFromOffer', { name: positionValue }) : undefined}
                  style={NO_ITEM_MARGIN}
                >
                  <AntSelect
                    showSearch
                    optionFilterProp="label"
                    options={(positionNotConfigured ? [...activePositions, positionValue] : activePositions)
                      .map((position) => ({ value: position, label: position }))}
                  />
                </AntForm.Item>
              </Box>
              <Box sx={SPAN_HALF_THIRD}>
                <AntForm.Item name="base_level" label={t('employee.field.baseLevel')} style={NO_ITEM_MARGIN}>
                  <AntSelect
                    options={(Object.keys(BASE_LEVEL_LABELS) as BaseLevel[]).map((value) => ({
                      value,
                      label: t(`employee.baseLevel.${value}`),
                    }))}
                  />
                </AntForm.Item>
              </Box>
              <Box sx={SPAN_FULL}>
                <Box sx={{ border: 1, borderColor: 'divider', borderRadius: 1, bgcolor: 'action.hover', px: 2, py: 1.5 }}>
                  <AntForm.Item name="is_project_resource" valuePropName="checked" noStyle>
                    <AntCheckbox>{t('employee.field.projectResource')}</AntCheckbox>
                  </AntForm.Item>
                  <Text variant="caption" color="text.secondary" sx={{ display: 'block', ml: 4, mt: 0.5 }}>
                    {t('employee.field.projectResourceHint')}
                  </Text>
                </Box>
              </Box>
            </FormSection>

            <FormSection title={t('employee.label.sectionContact')}>
              <Box sx={SPAN_HALF}>
                <AntForm.Item name="email" label={t('employee.field.email')} style={NO_ITEM_MARGIN}>
                  <AntInput />
                </AntForm.Item>
              </Box>
              <Box sx={SPAN_HALF}>
                <AntForm.Item name="phone" label={t('employee.field.phone')} style={NO_ITEM_MARGIN}>
                  <AntInput />
                </AntForm.Item>
              </Box>
              <Box sx={SPAN_FULL}>
                <AntForm.Item name="tech_stack" label={t('employee.field.techStack')} style={NO_ITEM_MARGIN}>
                  <AntSelect mode="multiple" options={techStackOptions.map((name) => ({ value: name, label: name }))} />
                </AntForm.Item>
              </Box>
            </FormSection>

            {!editingEmp && (
              <FormSection title={t('employee.label.sectionProject')}>
                <Box sx={SPAN_FULL}>
                  <AntForm.Item
                    name="project_id"
                    label={t('employee.field.project')}
                    extra={t('employee.message.projectHint')}
                    style={NO_ITEM_MARGIN}
                  >
                    <AntSelect
                      showSearch
                      optionFilterProp="label"
                      allowClear
                      notFoundContent={t('employee.message.noProject')}
                      options={projectOptions.map((p) => ({ value: String(p.id), label: p.code ? `${p.name} (${p.code})` : p.name }))}
                    />
                  </AntForm.Item>
                </Box>
              </FormSection>
            )}
          </Box>
        </AntForm>
      </AntModal>

      {/* Detail Drawer */}
      <DetailDrawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        title={t('employee.drawer.title')}
        actions={
          selectedEmp && canEdit && selectedEmp.status === 'active' ? (
            <AntButton
              size="small"
              color="orange"
              variant="outlined"
              icon={<LogoutOutlined aria-hidden />}
              onClick={() => openResignDialog(selectedEmp)}
            >
              {t('lifecycle.resign.action')}
            </AntButton>
          ) : undefined
        }
      >
        {selectedEmp && (
          <>
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 2, mb: 3 }}>
              <AntAvatar src={selectedEmp.avatar || undefined} size={56} style={{ fontSize: '1.25rem', flexShrink: 0 }}>
                {selectedEmp.name.slice(0, 1)}
              </AntAvatar>
              <Box sx={{ minWidth: 0 }}>
                <Text variant="h5" noWrap>
                  {selectedEmp.name}
                  {selectedEmp.english_name && (
                    <Text component="span" variant="body2" color="text.secondary" sx={{ ml: 1 }}>{selectedEmp.english_name}</Text>
                  )}
                </Text>
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mt: 0.5 }}>
                  <StatusChip status={selectedEmp.status} />
                  <Text variant="body2" color="text.secondary">{selectedEmp.employee_no}</Text>
                </Box>
              </Box>
            </Box>

            {/* The panes below are rendered only while their tab is on: a tab that is not open has no DOM.
                antd would keep them mounted and merely hidden. */}
            <AntTabs
              activeKey={drawerTab === 'hr' && !showHrTab ? 'overview' : drawerTab}
              onChange={(key) => setDrawerTab(key as typeof drawerTab)}
              items={[
                { key: 'overview', label: t('employee.drawer.tabOverview') },
                { key: 'projects', label: t('employee.drawer.tabProjects') },
                { key: 'history', label: t('employee.drawer.tabHistory') },
                ...(showHrTab ? [{ key: 'hr', label: t('employee.drawer.tabHr') }] : []),
                { key: 'audit', label: t('employee.drawer.tabAudit') },
              ]}
              style={{ marginBottom: 20 }}
            />

            {drawerTab === 'overview' && (
              <>
            <DetailSection title={t('employee.drawer.basic')}>
              <DetailField label={t('employee.field.company')}>{selectedEmp.company?.display_name || selectedEmp.company?.name}</DetailField>
              <DetailField label={t('common.label.department')}>{listJoin((selectedEmp.departments ?? []).map((d) => d.department?.name ?? ''))}</DetailField>
              <DetailField label={t('employee.field.workplace')}>{selectedEmp.workplace?.name}</DetailField>
              <DetailField label={t('employee.field.baseCity')}>{cityLabel(selectedEmp.district_name, selectedEmp.district_name_en, selectedEmp.base_city) || null}</DetailField>
              <DetailField label={t('employee.field.hireDate')}>{selectedEmp.hire_date ? selectedEmp.hire_date.substring(0, 10) : null}</DetailField>
              <DetailField label={t('employee.field.displayTitle')}>{(() => {
                const levelLabel = t(`employee.baseLevel.${selectedEmp.base_level}`, { defaultValue: selectedEmp.base_level })
                const position = selectedEmp.position || ''
                if (!position) return levelLabel
                if (position.startsWith(levelLabel)) return position
                return `${levelLabel}${position}`
              })()}</DetailField>
              <DetailField label={t('employee.field.techStack')}>
                {selectedEmp.tech_stack && selectedEmp.tech_stack.length > 0 && (
                  <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                    {selectedEmp.tech_stack.map(ts => <AntTag key={ts}>{ts}</AntTag>)}
                  </Box>
                )}
              </DetailField>
            </DetailSection>

            <DetailSection title={t('employee.drawer.contact')}>
              <DetailField label={t('employee.field.email')}>{selectedEmp.email}</DetailField>
              <DetailField label={t('employee.field.phone')}>{selectedEmp.phone}</DetailField>
              {selectedEmp.wecom_userid && <DetailField label={t('employee.field.wecomUserid')}>{selectedEmp.wecom_userid}</DetailField>}
              {selectedEmp.wecom_status && (
                <DetailField label={t('employee.field.wecomStatus')}><WeComStatusChip status={selectedEmp.wecom_status} /></DetailField>
              )}
            </DetailSection>
              </>
            )}

            {drawerTab === 'projects' && (
              <>
            {/* 项目等级和认证 */}
            <EmployeeProjectInfo employeeId={selectedEmp.id} employeeName={selectedEmp.name} />

            {/* 名下领用资产 */}
            <Box sx={{ mt: 2 }}>
              <DetailSection title={t('projectLink.myAssetsSection', { count: empAssignedAssets.length })}>
                {empAssignedAssets.length === 0 ? (
                  <Text variant="body2" color="text.secondary">{t('projectLink.noMyAssets')}</Text>
                ) : (
                  <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75 }}>
                    {empAssignedAssets.map((asset) => (
                      <Box
                        key={asset.id}
                        sx={{
                          display: 'flex',
                          alignItems: 'center',
                          justifyContent: 'space-between',
                          px: 1.5,
                          py: 0.75,
                          borderRadius: 1,
                          bgcolor: 'grey.50',
                          border: '1px solid',
                          borderColor: 'divider',
                        }}
                      >
                        <Box sx={{ minWidth: 0 }}>
                          <Text variant="body2" sx={{ fontWeight: 500 }} noWrap>
                            {asset.name} {[asset.brand, asset.model].filter(Boolean).join(' ')}
                          </Text>
                          <Text variant="caption" color="text.secondary">
                            {asset.asset_no || '-'} · {t(`asset.type.${asset.asset_type}`, { defaultValue: asset.asset_type })}
                          </Text>
                        </Box>
                        <AntTag color="blue">{t(`asset.status.${asset.status}`, { defaultValue: asset.status })}</AntTag>
                      </Box>
                    ))}
                  </Box>
                )}
              </DetailSection>
            </Box>
              </>
            )}

            {drawerTab === 'history' && <EmployeeTimeline employeeId={selectedEmp.id} />}

            {/* 人事：薪资（employee:view-salary）、敏感个人字段（employee:view-sensitive）、奖惩（employee:view-discipline）分开授权 */}
            {drawerTab === 'hr' && showHrTab && (
              <>
                {canViewSalary && (
                  <DetailSection title={t('employee.drawer.salary')}>
                    <EmployeeSalarySection employeeId={selectedEmp.id} canEdit={canEditSalary} />
                  </DetailSection>
                )}
                {canViewSensitive && (selectedEmp.birth_date || selectedEmp.address || selectedEmp.emergency_contact || selectedEmp.emergency_phone) && (
                  <DetailSection title={t('employee.drawer.personal')}>
                  {/* 敏感个人字段（后端已按权限脱敏，有权限时才有值） */}
                  {(selectedEmp.birth_date || selectedEmp.address || selectedEmp.emergency_contact || selectedEmp.emergency_phone) && (
                    <Box>
                      {selectedEmp.birth_date && <DetailField label={t('employee.field.birthDate')}>{selectedEmp.birth_date?.substring(0, 10)}</DetailField>}
                      {selectedEmp.address && <DetailField label={t('employee.field.address')}>{selectedEmp.address}</DetailField>}
                      {selectedEmp.emergency_contact && <DetailField label={t('employee.field.emergencyContact')}>{selectedEmp.emergency_contact}</DetailField>}
                      {selectedEmp.emergency_phone && <DetailField label={t('employee.field.emergencyPhone')}>{selectedEmp.emergency_phone}</DetailField>}
                    </Box>
                  )}
                  </DetailSection>
                )}
                {canViewDiscipline && (
                  <DetailSection title={t('employee.discipline.title')}>
                    <EmployeeDisciplineSection employeeId={selectedEmp.id} canEdit={canEditDiscipline} />
                  </DetailSection>
                )}
              </>
            )}

            {drawerTab === 'audit' && <EmployeeAuditHistory employeeId={selectedEmp.id} />}
          </>
        )}
      </DetailDrawer>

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

      <JoinProjectDialog employee={joinEmp} onClose={() => setJoinEmp(null)} onDone={() => setJoinEmp(null)} />
      <RemoveAssignmentDialog
        assignment={removeAssignment}
        onClose={() => setRemoveAssignment(null)}
        onDone={() => {
          setRemoveAssignment(null)
          queryClient.invalidateQueries({ queryKey: ['employees'] })
        }}
      />

      {/* Offboarding / Resignation Cross-Module Check Dialog */}
      <AntModal
        open={!!resignEmp}
        onCancel={resignLoading ? undefined : () => setResignEmp(null)}
        title={t('lifecycle.resign.title', { name: resignEmp?.name })}
        width={480}
        footer={[
          <AntButton key="cancel" onClick={() => setResignEmp(null)} disabled={resignLoading}>{t('common.action.cancel')}</AntButton>,
          <AntButton key="ok" color="orange" variant="solid" onClick={() => resignDialog.submit()} disabled={resignLoading}>
            {resignLoading ? t('lifecycle.resign.submitting') : t('lifecycle.resign.confirmBtn')}
          </AntButton>,
        ]}
      >
        <AntForm form={resignDialog} layout="vertical" onFinish={handleConfirmResign} initialValues={emptyResignForm()}>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <AntAlert type="warning" showIcon title={t('lifecycle.resign.subtitle')} />
            <Box sx={FORM_GRID}>
              <Box sx={SPAN_HALF}>
                {/* The closing day is what the whole dialog hangs on, so the form asks for it itself. */}
                <AntForm.Item
                  name="resign_date"
                  label={t('lifecycle.resign.resignDate')}
                  rules={[{ required: true, message: t('lifecycle.resign.dateRequired') }]}
                  style={NO_ITEM_MARGIN}
                >
                  <AntInput type="date" />
                </AntForm.Item>
              </Box>
              <Box sx={SPAN_HALF}>
                <AntForm.Item name="reason" label={t('lifecycle.resign.reason')} style={NO_ITEM_MARGIN}>
                  <AntInput placeholder={t('lifecycle.resign.reasonPlaceholder')} />
                </AntForm.Item>
              </Box>
            </Box>

            {/* Active Allocations Check */}
            <Box sx={{ p: 1.5, borderRadius: 1.5, border: '1px solid', borderColor: 'divider', bgcolor: 'grey.50' }}>
              <Text variant="subtitle2" sx={{ mb: 1 }}>
                {t('lifecycle.resign.sectionAllocations', { count: resignEndingAllocations.length })}
              </Text>
              {resignEndingAllocations.length === 0 ? (
                <Text variant="body2" color="text.secondary">{t('lifecycle.resign.noAllocations')}</Text>
              ) : (
                <>
                  <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75, mb: 1 }}>
                    {resignEndingAllocations.map((a) => (
                      <Box key={a.id} sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                        <Text variant="body2">{a.project?.name || `#${a.project_id}`} ({a.role || '-'})</Text>
                        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
                          {a.status !== 'active' && (
                            <AntTag variant="outlined">{t(`allocation.status.${a.status}`, { defaultValue: a.status })}</AntTag>
                          )}
                          <AntTag color="blue">{`${a.allocation_pct}%`}</AntTag>
                        </Box>
                      </Box>
                    ))}
                  </Box>
                  <Text variant="body2" color="text.secondary">{t('lifecycle.resign.allocationsEnd')}</Text>
                </>
              )}
            </Box>

            {/* Assigned Assets Check */}
            <Box sx={{ p: 1.5, borderRadius: 1.5, border: '1px solid', borderColor: 'divider', bgcolor: 'grey.50' }}>
              <Text variant="subtitle2" sx={{ mb: 1 }}>
                {t('lifecycle.resign.sectionAssets', { count: empAssignedAssets.length })}
              </Text>
              {empAssignedAssets.length === 0 ? (
                <Text variant="body2" color="text.secondary">{t('lifecycle.resign.noAssets')}</Text>
              ) : (
                <>
                  <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75, mb: 1 }}>
                    {empAssignedAssets.map((asset) => (
                      <Box key={asset.id} sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                        <Text variant="body2">{asset.name} ({asset.asset_no || '-'})</Text>
                        <AntTag>{t(`asset.type.${asset.asset_type}`, { defaultValue: asset.asset_type })}</AntTag>
                      </Box>
                    ))}
                  </Box>
                  <AntForm.Item name="return_assets" valuePropName="checked" noStyle>
                    <AntCheckbox>
                      <Text variant="body2" component="span">{t('lifecycle.resign.autoReturnAssets')}</Text>
                    </AntCheckbox>
                  </AntForm.Item>
                </>
              )}
            </Box>
          </Box>
        </AntForm>
      </AntModal>

      {/* Onboarding Next Steps Guide Dialog */}
      <AntModal
        open={!!onboardGuideEmp}
        onCancel={() => setOnboardGuideEmp(null)}
        title={t('lifecycle.onboard.title', { name: onboardGuideEmp?.emp.name })}
        width={480}
        footer={[
          <AntButton key="ok" type="primary" onClick={() => setOnboardGuideEmp(null)}>
            {t('lifecycle.onboard.finish')}
          </AntButton>,
        ]}
      >
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <AntAlert type="success" showIcon title={t('lifecycle.onboard.subtitle', { no: onboardGuideEmp?.emp.employee_no || '-' })} />
          <Box
            sx={{
              p: 2,
              borderRadius: 1.5,
              border: '1px solid',
              borderColor: 'divider',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              gap: 2,
            }}
          >
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5, minWidth: 0 }}>
              <ProjectIcon aria-hidden style={{ fontSize: ICON_SIZE.xl, color: palette.primary.main }} />
              <Box sx={{ minWidth: 0 }}>
                <Text variant="subtitle2">{t('lifecycle.onboard.assignProjectTitle')}</Text>
                <Text variant="caption" color="text.secondary">
                  {onboardGuideEmp?.hasProject ? t('lifecycle.onboard.assignProjectDone') : t('lifecycle.onboard.assignProjectDesc')}
                </Text>
              </Box>
            </Box>
            <AntButton
              size="small"
              type={onboardGuideEmp?.hasProject ? 'default' : 'primary'}
              onClick={() => {
                setOnboardGuideEmp(null)
                navigate('/allocation')
              }}
              style={{ flexShrink: 0 }}
            >
              {t('lifecycle.onboard.goAllocation')}
            </AntButton>
          </Box>
          <Box
            sx={{
              p: 2,
              borderRadius: 1.5,
              border: '1px solid',
              borderColor: 'divider',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              gap: 2,
            }}
          >
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5, minWidth: 0 }}>
              <LaptopOutlined aria-hidden style={{ fontSize: ICON_SIZE.xl, color: palette.primary.main }} />
              <Box sx={{ minWidth: 0 }}>
                <Text variant="subtitle2">{t('lifecycle.onboard.assignAssetTitle')}</Text>
                <Text variant="caption" color="text.secondary">{t('lifecycle.onboard.assignAssetDesc')}</Text>
              </Box>
            </Box>
            <AntButton
              size="small"
              onClick={() => {
                setOnboardGuideEmp(null)
                navigate('/assets/list')
              }}
              style={{ flexShrink: 0 }}
            >
              {t('lifecycle.onboard.goAsset')}
            </AntButton>
          </Box>
        </Box>
      </AntModal>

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
              <AntInput
                size="small"
                aria-label={cellAria(t('employee.field.employeeNo'), row)}
                value={row.employee_no || ''}
                placeholder={t('employee.import.autoNoPlaceholder')}
                onChange={(e) => updateImportRow(i, 'employee_no', e.target.value)}
                style={{ width: '100%', fontSize: '0.8rem' }}
              />
            ),
          },
          { header: t('employee.field.wecomUserid'), width: 90, render: (row) => row.wecom_userid || '-' },
          ...(importRows.some((r) => r.role) ? [{ header: t('employee.import.roleColumn'), width: 140, render: (row: ImportEmployeeRow) => row.role || '-' }] : []),
          { header: t('employee.field.position'), width: 90, render: (row) => row.position || '-' },
          { header: t('employee.field.baseCity'), width: 80, render: (row) => row.base_city || '-' },
          { header: t('employee.field.workplace'), width: 100, render: (row) => row.workplace || '-' },
          {
            header: t('employee.field.baseLevel'),
            width: 105,
            render: (row, i) => (
              <AntSelect
                size="small"
                aria-label={cellAria(t('employee.field.baseLevel'), row)}
                // a missing level is what the row is flagged for: the border says so, like the warning row tint
                status={row.base_level ? undefined : 'warning'}
                value={row.base_level || undefined}
                placeholder={<em style={{ color: '#bbb' }}>{t('common.placeholder.select')}</em>}
                onChange={(value: string) => updateImportRow(i, 'base_level', value)}
                style={{ width: '100%', fontSize: '0.8rem' }}
                options={(Object.entries(BASE_LEVEL_LABELS) as [BaseLevel, string][]).map(([value, label]) => ({ value: value as string, label }))}
              />
            ),
          },
          {
            header: t('employee.field.hireDate'),
            width: 140,
            render: (row, i) => (
              <AntInput
                size="small"
                type="date"
                aria-label={cellAria(t('employee.field.hireDate'), row)}
                value={row.hire_date || ''}
                onChange={(e) => updateImportRow(i, 'hire_date', e.target.value)}
                style={{ width: '100%', fontSize: '0.8rem' }}
              />
            ),
          },
          {
            header: t('employee.import.departmentColumn'),
            width: 170,
            render: (row, i) => (
              <AntSelect
                size="small"
                mode="multiple"
                aria-label={cellAria(t('employee.import.departmentColumn'), row)}
                value={row.department_ids || []}
                placeholder={<em style={{ color: '#bbb' }}>{t('employee.import.leaveBlank')}</em>}
                onChange={(ids: number[]) => updateImportRow(i, 'department_ids', ids)}
                style={{ width: '100%', fontSize: '0.8rem' }}
                styles={{ popup: { root: { maxHeight: 280 } } }}
                options={deptOptions.map((d) => ({ value: d.id, label: d.name, depth: d.depth }))}
                // the tree is shown by indenting each level, the way the list of departments reads
                optionRender={(option) => (
                  <span style={{ paddingInlineStart: option.data.depth * 12, fontSize: '0.85rem' }}>{option.data.label}</span>
                )}
              />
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
        sampleExampleRow={['张三', 'Sam', 'E0001', 'zhangsan', 'male', 'zhangsan@example.com', '13800000000', '', '', '前端工程师', 'senior', 'React|TypeScript', '2024-01-15', '1|2', '1', '上海', '']}
      />
    </ListPageShell>
  )
}
