import { Fragment, useState, useEffect, useMemo, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { Box, Table, Td, Text, Th, type Sx } from '@/ui'
import { useNavigate } from 'react-router-dom'
import { Button, Dropdown, Form, Input, Modal, Select, Tabs, Tag, Timeline, Tooltip, type FormInstance, type MenuProps } from 'antd'
import { FilterInput, FilterSelect } from '@/components/antd/FilterControls'
import {
  AddIcon,
  DeleteIcon,
  DownloadIcon,
  EditIcon,
  InvoiceIcon,
  LeaveIcon,
  LinkIcon,
  MatchIcon,
  RecruitIcon,
  RefreshIcon,
  SearchIcon,
  StarFilledIcon,
  StarIcon,
  SwapIcon,
  UploadIcon,
} from '@/ui/icons'
import type { ColumnDef, SortModel } from '@/components/table/types'
import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import { projectApi, clientApi, type Client, type Project, type ProjectStatusLog, type ImportProjectRow, type ImportProjectResult, type ImportProjectResultRow, type InvoicePartyOption, type ProjectOption } from '../api'
import { employeeApi } from '@/modules/employee/api'
import { departmentApi, type Department } from '@/modules/organization/api'
import { allocationApi, type ProjectAssignment } from '@/modules/allocation/api'
import { invoiceApi, type Invoice } from '@/modules/invoice/api'
import { RemoveAssignmentDialog } from '@/modules/allocation/components/RemoveAssignmentDialog'
import { JoinProjectDialog } from '@/modules/allocation/components/JoinProjectDialog'
import { AssignmentProfileDialog } from '@/modules/allocation/components/AssignmentProfileDialog'
import { useToast, ConfirmDialog, ImportDialog, DataTable, ListPageShell, DetailDrawer, DetailSection, DetailField, DEFAULT_PAGE_SIZE, ClientName, clientLabel } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { apiErrorMessage } from '@/utils/apiError'
import { parseTableFile, cleanText, exportToExcel } from '@/utils/importFile'
import { dateOnly, formatDate, formatDateTime } from '@/utils/date'
import { sortParams } from '@/utils/tableSort'
import palette from '@/theme/palette'


// The team tab lists every stint, so each group of the table carries the name of its status.
const MEMBER_STATUSES = ['active', 'planned', 'suspended', 'left'] as const

const MEMBER_GROUP_LABEL: Record<(typeof MEMBER_STATUSES)[number], string> = {
  active: 'project.members.groupActive',
  planned: 'project.members.groupPlanned',
  suspended: 'project.members.groupSuspended',
  left: 'project.members.groupLeft',
}

// The team reads by 岗位, and inside a 岗位 the TL comes first, then the names. Names sort the Chinese way (by pinyin),
// and a member whose 岗位 is not set falls to the end instead of sorting ahead of everyone as an empty string.
const POSITION_COLLATOR = new Intl.Collator('zh-Hans', { numeric: true })
const byPositionThenTLThenName = (a: ProjectAssignment, b: ProjectAssignment) => {
  const positionA = a.employee?.position?.trim() ?? ''
  const positionB = b.employee?.position?.trim() ?? ''
  if (!positionA !== !positionB) return positionA ? -1 : 1
  const byPosition = POSITION_COLLATOR.compare(positionA, positionB)
  if (byPosition !== 0) return byPosition
  if (Boolean(a.is_tl) !== Boolean(b.is_tl)) return a.is_tl ? -1 : 1
  return POSITION_COLLATOR.compare(a.employee?.name ?? '', b.employee?.name ?? '')
}

const projectStatusColors: Record<string, 'default' | 'primary' | 'secondary' | 'error' | 'warning' | 'info' | 'success'> = {
  pending: 'default',
  active: 'primary',
  completed: 'success',
  cancelled: 'error',
  on_hold: 'warning',
}

// The same tones as antd tags name them: the MUI palette's `primary`/`secondary`/`info` are colour names here.
const TAG_COLORS: Record<string, string> = {
  default: 'default',
  primary: 'blue',
  secondary: 'purple',
  info: 'processing',
  warning: 'warning',
  error: 'error',
  success: 'success',
}
const tagColor = (tone: string | undefined) => TAG_COLORS[tone ?? 'default'] ?? 'default'

// Define valid status transitions
const statusTransitions: Record<string, string[]> = {
  pending: ['active', 'cancelled'],
  active: ['completed', 'on_hold', 'cancelled'],
  on_hold: ['active', 'cancelled'],
  completed: [],
  cancelled: ['pending'],
}

// What the backend stores in projects.billing_type / billing_frequency (migration 000003).
const BILLING_TYPES = ['fixed_price', 'time_materials', 'monthly']
const BILLING_FREQUENCIES = ['monthly', 'quarterly', 'milestone']

interface OwnerOption {
  id: number
  name: string
  employee_no: string
  department_ids?: number[]
}

interface ProjectFormData {
  client_id: string
  name: string
  code: string
  description: string
  owner: OwnerOption | null
  project_manager: OwnerOption | null
  bu_id: string
  bu_manually_set?: boolean
  client_owner_name: string
  client_owner_phone: string
  status: string
  start_date: string
  end_date: string
  estimated_end_date: string
  billing_type: string
  billing_frequency: string
  // The entity invoices for this project are made out to; `invoice_party_new` is set instead while a new one is typed.
  invoice_party: InvoicePartyOption | null
  invoice_party_new: { name: string; address: string } | null
}

// The picker entry that starts a new entity instead of picking a saved one.
const NEW_PARTY_ID = -1

const emptyForm: ProjectFormData = {
  client_id: '',
  name: '',
  code: '',
  description: '',
  owner: null,
  project_manager: null,
  bu_id: '',
  bu_manually_set: false,
  client_owner_name: '',
  client_owner_phone: '',
  status: '',
  start_date: '',
  end_date: '',
  estimated_end_date: '',
  billing_type: '',
  billing_frequency: '',
  invoice_party: null,
  invoice_party_new: null,
}

interface ProjectFormValues {
  client_id: string
  name: string
  code: string
  owner: string
  project_manager: string
  bu_id: string
  // A BU someone picked themselves: changing the owner must not infer a new one over it.
  bu_manually_set: boolean
  client_owner_name: string
  client_owner_phone: string
  status: string
  start_date: string
  end_date: string
  estimated_end_date: string
  billing_type: string
  billing_frequency: string
  // The entity invoices are made out to, by id, or the picker entry that starts a new one.
  invoice_party: string
  invoice_party_name: string
  invoice_party_address: string
  description: string
}

// What the fields hold: the two people are picked by id, and the entity is either a saved one, a new one typed in
// below, or nothing at all.
const toFormValues = (data: ProjectFormData): ProjectFormValues => ({
  client_id: data.client_id,
  name: data.name,
  code: data.code,
  owner: data.owner ? String(data.owner.id) : '',
  project_manager: data.project_manager ? String(data.project_manager.id) : '',
  bu_id: data.bu_id,
  bu_manually_set: !!data.bu_manually_set,
  client_owner_name: data.client_owner_name,
  client_owner_phone: data.client_owner_phone,
  status: data.status,
  start_date: data.start_date,
  end_date: data.end_date,
  estimated_end_date: data.estimated_end_date,
  billing_type: data.billing_type,
  billing_frequency: data.billing_frequency,
  invoice_party: data.invoice_party_new ? String(NEW_PARTY_ID) : data.invoice_party ? String(data.invoice_party.id) : '',
  invoice_party_name: data.invoice_party_new?.name ?? '',
  invoice_party_address: data.invoice_party_new?.address ?? '',
  description: data.description,
})

interface ProjectFormFieldsProps {
  // The form holds the values; the dialog's footer submits it and only a filled form reaches `onSubmit`.
  form: FormInstance<ProjectFormValues>
  // The values the fields start from: the project being edited, or an empty one.
  seed: ProjectFormData
  onSubmit: (data: ProjectFormData) => void
  clients: Client[]
  owners: OwnerOption[]
  buOptions: Department[]
  deptToBuMap: Map<number, Department>
  // Edit mode: client is read-only and the status select is shown.
  editing: boolean
  statusOptions: string[]
  statusText: Record<string, string>
}

function resolveEmployeeBUs(person: OwnerOption | null, deptToBuMap: Map<number, Department>): Department[] {
  if (!person?.department_ids?.length) return []
  const seen = new Set<number>()
  const out: Department[] = []
  for (const deptId of person.department_ids) {
    const bu = deptToBuMap.get(deptId)
    if (bu && !seen.has(bu.id)) {
      seen.add(bu.id)
      out.push(bu)
    }
  }
  return out
}

function inferBestBuId(
  owner: OwnerOption | null,
  pm: OwnerOption | null,
  deptToBuMap: Map<number, Department>,
): string {
  const ownerBUs = resolveEmployeeBUs(owner, deptToBuMap)
  const pmBUs = resolveEmployeeBUs(pm, deptToBuMap)
  if (ownerBUs.length === 1) return String(ownerBUs[0].id)
  if (ownerBUs.length > 1) {
    const overlap = ownerBUs.find((obu) => pmBUs.some((pbu) => pbu.id === obu.id))
    return String((overlap ?? ownerBUs[0]).id)
  }
  if (pmBUs.length >= 1) return String(pmBUs[0].id)
  return ''
}

// MUI's 12-column grid as plain CSS, with the same spans per breakpoint (xs: 12 = full row).
const FORM_GRID: Sx = { display: 'grid', gridTemplateColumns: 'repeat(12, minmax(0, 1fr))', gap: 1.5 }
// The grid spaces its rows itself, so a form item inside one adds no margin of its own.
const NO_ITEM_MARGIN = { marginBottom: 0 }
const FULL_ROW: Sx = { gridColumn: '1 / -1' }
const span = (sm: number): Sx => ({ gridColumn: { xs: '1 / -1', sm: `span ${sm}` } })

function ProjectFormFields({ form, seed, onSubmit, clients, owners, buOptions, deptToBuMap, editing, statusOptions, statusText }: ProjectFormFieldsProps) {
  const { t } = useTranslation()
  // An owner is picked by name; the box shows the person, the form keeps the id and the payload the record.
  const personOption = (o: OwnerOption) => ({ value: String(o.id), label: `${o.name} (${o.employee_no})` })
  const person = (id: string | undefined) => owners.find((o) => String(o.id) === id) ?? null
  // A new owner or project manager fills in the BU that person sits in, unless someone has already picked one.
  const setPerson = (key: 'owner' | 'project_manager', value?: string) => {
    if (form.getFieldValue('bu_manually_set')) return
    const owner = key === 'owner' ? person(value) : person(form.getFieldValue('owner'))
    const pm = key === 'project_manager' ? person(value) : person(form.getFieldValue('project_manager'))
    form.setFieldValue('bu_id', inferBestBuId(owner, pm, deptToBuMap))
  }
  // Picking a BU, or one of the candidate chips, is a decision: it is not inferred away by the next owner change.
  const pickBu = (buId: string) => form.setFieldsValue({ bu_id: buId, bu_manually_set: true })
  const ownerId: string | undefined = Form.useWatch('owner', form)
  const buId: string | undefined = Form.useWatch('bu_id', form)
  const invoicePartyId: string | undefined = Form.useWatch('invoice_party', form)
  // A new entity typed in the form stands next to the picker instead of in it.
  const typingInvoiceParty = invoicePartyId === String(NEW_PARTY_ID)
  const ownerBUs = useMemo(
    () => resolveEmployeeBUs(owners.find((o) => String(o.id) === ownerId) ?? null, deptToBuMap),
    [owners, ownerId, deptToBuMap],
  )
  // The entities already invoiced to somewhere the caller can see. The list ends with the entry that starts a new one.
  const { data: partyOptionsData } = useQuery({
    queryKey: ['projects', 'invoice-parties'],
    queryFn: () => projectApi.invoiceParties({ limit: 500 }),
  })
  const newPartyOption = useMemo<InvoicePartyOption>(
    () => ({ id: NEW_PARTY_ID, name: t('project.field.invoicePartyNew'), address: '', note: '', use_count: 0 }),
    [t],
  )
  const partyOptions = useMemo(() => {
    const list = partyOptionsData?.success ? partyOptionsData.data : []
    // Keep the entity the project already has selectable even when it is not in the list (e.g. it is no longer used by any project).
    const current = seed.invoice_party
    const withCurrent = current && !list.some((p) => p.id === current.id) ? [current, ...list] : list
    return [...withCurrent, newPartyOption]
  }, [partyOptionsData, seed.invoice_party, newPartyOption])
  const partySelectOptions = useMemo(
    () => partyOptions.map((p) => ({ value: String(p.id), label: p.name, party: p })),
    [partyOptions],
  )
  // What leaves the fields: the records the ids stand for, and the payload the API takes.
  const submit = (values: ProjectFormValues) => onSubmit({
    client_id: values.client_id,
    name: values.name,
    code: values.code,
    description: values.description,
    owner: person(values.owner),
    project_manager: person(values.project_manager),
    bu_id: values.bu_id,
    bu_manually_set: !!values.bu_manually_set,
    client_owner_name: values.client_owner_name,
    client_owner_phone: values.client_owner_phone,
    status: values.status,
    start_date: values.start_date,
    end_date: values.end_date,
    estimated_end_date: values.estimated_end_date,
    billing_type: values.billing_type,
    billing_frequency: values.billing_frequency,
    invoice_party: values.invoice_party && values.invoice_party !== String(NEW_PARTY_ID)
      ? partyOptions.find((p) => String(p.id) === values.invoice_party) ?? null
      : null,
    invoice_party_new: values.invoice_party === String(NEW_PARTY_ID)
      ? { name: values.invoice_party_name, address: values.invoice_party_address }
      : null,
  })
  return (
    <Form
      form={form}
      layout="vertical"
      onFinish={submit}
      initialValues={toFormValues(seed)}
      // The dialog's own top padding, kept from the box that held the fields; each row's spacing is the grid's own
      // row gap, so the items inside it carry none of their own (NO_ITEM_MARGIN).
      style={{ paddingTop: 4 }}
    >
      <Box sx={FORM_GRID}>
        <Box sx={FULL_ROW}>
          <Text variant="subtitle2" color="text.secondary" sx={{ borderBottom: 1, borderColor: 'divider', pb: 0.5 }}>
            {t('project.detail.basicSection')}
          </Text>
        </Box>
        <Box sx={span(8)}>
          <Form.Item
            name="name"
            label={t('project.field.projectName')}
            style={NO_ITEM_MARGIN}
            rules={[{ required: true, message: t('common.toast.requiredFields') }]}
          >
            <Input />
          </Form.Item>
        </Box>
        <Box sx={span(4)}>
          <Form.Item name="code" label={t('project.field.projectCode')} style={NO_ITEM_MARGIN}>
            <Input />
          </Form.Item>
        </Box>
        <Box sx={span(editing ? 4 : 6)}>
          <Form.Item
            name="client_id"
            label={t('project.field.client')}
            style={NO_ITEM_MARGIN}
            // A project keeps the client it was made for: only a new one asks for it.
            rules={editing ? [] : [{ required: true, message: t('common.toast.requiredFields') }]}
          >
            <Select
              disabled={editing}
              options={clients.map((c) => ({ value: String(c.id), label: c.name }))}
            />
          </Form.Item>
        </Box>
        <Box sx={span(editing ? 4 : 6)}>
          <Form.Item name="owner" label={t('project.field.owner')} style={NO_ITEM_MARGIN}>
            <Select
              allowClear
              showSearch
              optionFilterProp="label"
              onChange={(value?: string) => setPerson('owner', value)}
              options={owners.map(personOption)}
              notFoundContent={t('project.field.noOwnerOption')}
            />
          </Form.Item>
        </Box>
        <Box sx={span(editing ? 4 : 6)}>
          <Form.Item name="project_manager" label={t('project.field.projectManager')} style={NO_ITEM_MARGIN}>
            <Select
              allowClear
              showSearch
              optionFilterProp="label"
              onChange={(value?: string) => setPerson('project_manager', value)}
              options={owners.map(personOption)}
              notFoundContent={t('project.field.noOwnerOption')}
            />
          </Form.Item>
        </Box>
        <Box sx={span(editing ? 4 : 6)}>
          <Form.Item
            name="bu_id"
            label={t('project.field.bu')}
            style={NO_ITEM_MARGIN}
            rules={[{ required: true, message: t('common.toast.requiredFields') }]}
          >
            <Select
              onChange={() => form.setFieldValue('bu_manually_set', true)}
              options={buOptions.map((bu) => ({ value: String(bu.id), label: bu.name }))}
            />
          </Form.Item>
          {ownerBUs.length > 1 && (
            <Box sx={{ display: 'flex', alignItems: 'center', flexWrap: 'wrap', gap: 0.5, mt: 0.5 }}>
              <Text variant="caption" color="warning.main">
                {t('project.field.multiBuHint')}
              </Text>
              {ownerBUs.map((bu) => {
                const selected = buId === String(bu.id)
                return (
                  <Tag
                    key={bu.id}
                    color={selected ? 'blue' : 'default'}
                    variant={selected ? 'filled' : 'outlined'}
                    onClick={() => pickBu(String(bu.id))}
                    style={{ height: 20, fontSize: '0.75rem', cursor: 'pointer' }}
                  >
                    {bu.name}
                  </Tag>
                )
              })}
            </Box>
          )}
        </Box>
        {editing && (
          <Box sx={span(4)}>
            <Form.Item name="status" label={t('common.label.status')} style={NO_ITEM_MARGIN}>
              <Select options={statusOptions.map((st) => ({ value: st, label: statusText[st] || st }))} />
            </Form.Item>
          </Box>
        )}
        <Box sx={span(4)}>
          <Form.Item name="client_owner_name" label={t('project.field.clientOwnerName')} style={NO_ITEM_MARGIN}>
            <Input maxLength={100} />
          </Form.Item>
        </Box>
        <Box sx={span(4)}>
          <Form.Item name="client_owner_phone" label={t('project.field.clientOwnerPhone')} style={NO_ITEM_MARGIN}>
            <Input maxLength={50} />
          </Form.Item>
        </Box>

        <Box sx={FULL_ROW}>
          <Text variant="subtitle2" color="text.secondary" sx={{ borderBottom: 1, borderColor: 'divider', pb: 0.5, mt: 0.5 }}>
            {t('project.detail.scheduleSection')}
          </Text>
        </Box>
        <Box sx={span(4)}>
          <Form.Item name="start_date" label={t('project.field.startDate')} style={NO_ITEM_MARGIN}>
            <Input type="date" />
          </Form.Item>
        </Box>
        <Box sx={span(4)}>
          <Form.Item name="estimated_end_date" label={t('project.field.estimatedEndDate')} style={NO_ITEM_MARGIN}>
            <Input type="date" />
          </Form.Item>
        </Box>
        <Box sx={span(4)}>
          <Form.Item name="end_date" label={t('project.field.endDate')} style={NO_ITEM_MARGIN}>
            <Input type="date" />
          </Form.Item>
        </Box>
        <Box sx={span(6)}>
          <Form.Item name="billing_type" label={t('project.field.billingType')} style={NO_ITEM_MARGIN}>
            <Select
              options={[
                { value: '', label: t('common.option.none') },
                ...BILLING_TYPES.map((v) => ({ value: v, label: t(`project.billingType.${v}`) })),
              ]}
            />
          </Form.Item>
        </Box>
        <Box sx={span(6)}>
          <Form.Item name="billing_frequency" label={t('project.field.billingFrequency')} style={NO_ITEM_MARGIN}>
            <Select
              options={[
                { value: '', label: t('common.option.none') },
                ...BILLING_FREQUENCIES.map((v) => ({ value: v, label: t(`project.billingFrequency.${v}`) })),
              ]}
            />
          </Form.Item>
        </Box>
        <Box sx={FULL_ROW}>
          <Text variant="subtitle2" color="text.secondary" sx={{ borderBottom: 1, borderColor: 'divider', pb: 0.5, mt: 0.5 }}>
            {t('project.field.invoiceSection')}
          </Text>
        </Box>
        <Box sx={span(6)}>
          <Form.Item name="invoice_party" label={t('project.field.invoiceParty')} style={NO_ITEM_MARGIN}>
            <Select
              showSearch
              optionFilterProp="label"
              placeholder={t('project.field.invoicePartyPlaceholder')}
              // Picking an entity (or clearing) drops what was typed for a new one.
              onChange={() => form.setFieldsValue({ invoice_party_name: '', invoice_party_address: '' })}
              options={partySelectOptions}
              optionRender={(option) => {
                const p = option.data.party as InvoicePartyOption
                return (
                  <Box sx={{ minWidth: 0 }}>
                    <Text variant="body2" noWrap>
                      {p.name}{p.note ? ` · ${p.note}` : ''}
                    </Text>
                    {p.address && (
                      <Text variant="caption" color="text.secondary" noWrap component="div">
                        {p.address.split('\n')[0]}
                      </Text>
                    )}
                  </Box>
                )
              }}
              notFoundContent={t('project.field.invoicePartyNoOption')}
            />
          </Form.Item>
        </Box>
        <Box sx={{ ...span(6), display: 'flex', alignItems: 'center' }}>
          <Text variant="caption" color="text.secondary">
            {typingInvoiceParty ? t('project.field.invoicePartyNewHint') : t('project.field.invoicePartyHint')}
          </Text>
        </Box>
        {typingInvoiceParty && (
          <>
            <Box sx={span(6)}>
              {/* The mark is the one the field always carried: what is typed in goes onto the invoice as it is. */}
              <Form.Item name="invoice_party_name" label={t('project.field.invoicePartyName')} required style={NO_ITEM_MARGIN}>
                <Input maxLength={255} />
              </Form.Item>
            </Box>
            <Box sx={span(6)}>
              <Form.Item name="invoice_party_address" label={t('project.field.invoicePartyAddress')} style={NO_ITEM_MARGIN}>
                <Input maxLength={2000} />
              </Form.Item>
            </Box>
          </>
        )}
        <Box sx={FULL_ROW}>
          <Form.Item name="description" label={t('project.field.description')} style={NO_ITEM_MARGIN}>
            <Input.TextArea autoSize={{ minRows: 2 }} />
          </Form.Item>
        </Box>
      </Box>
    </Form>
  )
}

export function ProjectListPage() {
  const { t } = useTranslation()
  // The detail labels carry their own trailing colon; the drawer lays labels out itself.
  const detailLabel = (key: string) => t(`project.detail.${key}`).replace(/[：:]\s*$/, '')

  const projectStatusText: Record<string, string> = useMemo(() => ({
    pending: t('project.status.pending'),
    active: t('project.status.active'),
    completed: t('project.status.completed'),
    cancelled: t('project.status.cancelled'),
    on_hold: t('project.status.onHold'),
  }), [t])
  const [searchName, setSearchName] = useState('')
  const [filterStatus, setFilterStatus] = useState<string>('')
  const [filterClientId, setFilterClientId] = useState<string>('')
  const [filterBuId, setFilterBuId] = useState<string>('')
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: DEFAULT_PAGE_SIZE })
  const [sortModel, setSortModel] = useState<SortModel>([])
  const debouncedSearchName = useDebouncedValue(searchName)
  const [createModalVisible, setCreateModalVisible] = useState(false)
  const [editModalVisible, setEditModalVisible] = useState(false)
  const [deleteConfirm, setDeleteConfirm] = useState<Project | null>(null)
  const [detailDrawerOpen, setDetailDrawerOpen] = useState(false)
  const [selectedProject, setSelectedProject] = useState<Project | null>(null)
  const [detailTab, setDetailTab] = useState<'overview' | 'team'>('overview')
  const [memberSearch, setMemberSearch] = useState('')
  // The stints that ended are not fetched with the team: they are asked for, once, from the button under the table.
  const [showLeft, setShowLeft] = useState(false)
  // The member being taken off the project (to put right a wrong assignment)
  const [removing, setRemoving] = useState<ProjectAssignment | null>(null)
  const [editingMember, setEditingMember] = useState<{ assignment: ProjectAssignment; tab: 0 | 1 } | null>(null)
  const [statusMenuProject, setStatusMenuProject] = useState<Project | null>(null)
  const [statusChangeDialog, setStatusChangeDialog] = useState<{ open: boolean; newStatus: string }>({
    open: false,
    newStatus: '',
  })
  // What the edit dialog starts from; the values it is working with live in the form itself.
  const [formData, setFormData] = useState<ProjectFormData>(emptyForm)
  // Each dialog holds its own values and only hands over a form whose fields have answered their rules.
  const [createForm] = Form.useForm<ProjectFormValues>()
  const [editForm] = Form.useForm<ProjectFormValues>()
  // The invoices being filed under the open project, and the word or two typed alongside the status change.
  const [linkForm] = Form.useForm<{ project: string[] }>()
  const [statusForm] = Form.useForm<{ reason: string }>()
  const toast = useToast()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const hasPermission = useAuthStore(s => s.hasPermission)
  const hasMenu = useAuthStore(s => s.hasMenu)
  const canCreate = hasPermission('project:create')
  const canEdit = hasPermission('project:edit')
  const canDelete = hasPermission('project:delete')
  const canAllocate = hasPermission('allocation:edit')
  const canInvoice = hasMenu('menu:tools')
  // Filing an existing invoice under the project is the same bookkeeping edit the invoicing tool offers.
  const canLinkInvoices = canEdit || hasPermission('invoice:create')
  const canRecruit = hasMenu('menu:hr')
  // Taking someone off a project: "it ended" needs allocation:edit, "assigned by mistake" allocation:withdraw
  const canRemoveMember = hasPermission('allocation:edit') || hasPermission('allocation:withdraw')
  const [matchDialogOpen, setMatchDialogOpen] = useState(false)
  // Attaching invoices that were issued before the project link existed (or without one).
  const [linkDialogOpen, setLinkDialogOpen] = useState(false)
  const [linkKeyword, setLinkKeyword] = useState('')
  const linkPickedIds: string[] = Form.useWatch('project', linkForm) ?? []
  const [matchTechFilter, setMatchTechFilter] = useState('')
  const currentMonth = useMemo(() => new Date().toISOString().slice(0, 7), [])

  const resetPage = () => setPaginationModel(m => ({ ...m, page: 0 }))

  const { data: projectsData, isFetching: loading, isError: listError } = useQuery({
    queryKey: ['projects', { name: debouncedSearchName, status: filterStatus, client_id: filterClientId, bu_id: filterBuId }, paginationModel, sortModel],
    queryFn: () => projectApi.list({
      name: debouncedSearchName || undefined,
      ...sortParams(sortModel),
      status: filterStatus || undefined,
      client_id: filterClientId ? Number(filterClientId) : undefined,
      bu_id: filterBuId ? Number(filterBuId) : undefined,
      page: paginationModel.page + 1,
      page_size: paginationModel.pageSize,
    }),
    placeholderData: keepPreviousData,
  })
  useEffect(() => {
    if (listError) toast.error(t('project.toast.loadFailed'))
  }, [listError, toast, t])
  const projects = projectsData?.success ? projectsData.data.items : []
  const total = projectsData?.success ? projectsData.data.total : 0

  // Client options for the filter / create selects. 1000 = backend page_size cap.
  const { data: clientsData } = useQuery({
    queryKey: ['clients', 'options'],
    queryFn: () => clientApi.list({ page_size: 1000 }),
  })
  const clients = clientsData?.success ? clientsData.data.items : []

  // Top-level departments (Business Units) for the BU filter select.
  const { data: deptTreeData } = useQuery({
    queryKey: ['departments', 'tree'],
    queryFn: () => departmentApi.tree(),
  })
  const buOptions = useMemo(
    () => (deptTreeData?.success ? deptTreeData.data.departments : []),
    [deptTreeData],
  )
  // Map every department id in the tree to its top-level BU so multi-BU owners can be detected client-side.
  const deptToBuMap = useMemo(() => {
    const map = new Map<number, Department>()
    const walk = (nodes: Department[], rootBu: Department) => {
      for (const n of nodes) {
        map.set(n.id, rootBu)
        if (n.children?.length) walk(n.children, rootBu)
      }
    }
    for (const bu of buOptions) {
      map.set(bu.id, bu)
      if (bu.children?.length) walk(bu.children, bu)
    }
    return map
  }, [buOptions])

  // Active employees for the internal-owner picker (same key as AllocationListPage). Only a picker's worth of
  // each person is loaded, so this works without the right to read employee records.
  const { data: employeesData } = useQuery({
    queryKey: ['employees', 'options', 'active'],
    queryFn: () => employeeApi.options({ status: 'active', limit: 1000 }),
  })
  const owners: OwnerOption[] = useMemo(() => {
    const list = employeesData?.success
      ? employeesData.data.map((e) => ({ id: e.id, name: e.name, employee_no: e.employee_no, department_ids: e.department_ids }))
      : []
    // Keep the current owner / project manager selectable even if inactive / not in the loaded list.
    const extras: OwnerOption[] = []
    for (const cur of [formData.owner, formData.project_manager]) {
      if (cur && !list.some((o) => o.id === cur.id) && !extras.some((o) => o.id === cur.id)) {
        extras.push(cur)
      }
    }
    return extras.length ? [...extras, ...list] : list
  }, [employeesData, formData.owner, formData.project_manager])

  const { data: statusLogsData } = useQuery({
    queryKey: ['projects', selectedProject?.id, 'statusLogs'],
    queryFn: () => projectApi.getStatusLogs(selectedProject!.id),
    enabled: detailDrawerOpen && !!selectedProject,
  })
  const statusLogs: ProjectStatusLog[] = statusLogsData?.success ? statusLogsData.data : []

  // The invoices issued for this project (not the client's other projects: each is invoiced on its own).
  const { data: projectInvoicesData } = useQuery({
    queryKey: ['invoices', 'by-project', selectedProject?.id],
    queryFn: () => invoiceApi.list({ project_id: selectedProject!.id, page: 1, page_size: 10 }),
    enabled: detailDrawerOpen && !!selectedProject && canInvoice,
  })
  const projectInvoices = projectInvoicesData?.success ? projectInvoicesData.data.items : []

  const debouncedLinkKeyword = useDebouncedValue(linkKeyword)
  const { data: linkCandidatesData, isFetching: linkCandidatesFetching } = useQuery({
    queryKey: ['invoices', 'link-candidates', debouncedLinkKeyword],
    queryFn: () => invoiceApi.list({ keyword: debouncedLinkKeyword || undefined, page: 1, page_size: 50 }),
    enabled: linkDialogOpen,
  })
  // What can still be attached: everything the search finds that this project does not already list, the ones no
  // project has claimed yet first (they are the ones usually looked for here).
  const linkCandidates = useMemo(() => {
    const items = linkCandidatesData?.success ? linkCandidatesData.data.items : []
    return items
      .filter((inv) => inv.project_id !== selectedProject?.id)
      .sort((a, b) => Number(a.project_id !== null) - Number(b.project_id !== null))
  }, [linkCandidatesData, selectedProject?.id])
  const linkCandidateTotal = linkCandidatesData?.success ? linkCandidatesData.data.total : 0

  const linkInvoicesMutation = useMutation({
    mutationFn: (ids: number[]) => Promise.all(ids.map((id) => invoiceApi.setProject(id, selectedProject!.id))),
    onSuccess: (done) => {
      toast.success(t('projectLink.linkInvoicesDone', { count: done.length }))
      queryClient.invalidateQueries({ queryKey: ['invoices'] })
      setLinkDialogOpen(false)
      linkForm.resetFields()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('projectLink.linkInvoicesFailed'))),
  })

  const openLinkDialog = () => {
    // Open on the unfiled invoices themselves: a keyword taken from the project would hide the list before it is read.
    setLinkKeyword('')
    linkForm.setFieldsValue({ project: [] })
    setLinkDialogOpen(true)
  }

  const { data: monthlyAllocData } = useQuery({
    queryKey: ['allocations', 'monthly', currentMonth, 'match'],
    queryFn: () => allocationApi.getMonthlyAllocations(currentMonth),
    enabled: matchDialogOpen,
  })
  const { data: activeEmpsListData } = useQuery({
    queryKey: ['employees', 'active-full', 'match'],
    queryFn: () => employeeApi.list({ employment: 'current', page: 1, page_size: 200 }),
    enabled: matchDialogOpen,
  })

  const availablePool = useMemo(() => {
    const allocMap = new Map<number, number>()
    if (monthlyAllocData?.success) {
      for (const row of monthlyAllocData.data) {
        allocMap.set(row.employee_id, row.total_pct)
      }
    }
    const emps = activeEmpsListData?.success ? activeEmpsListData.data.items : []
    const q = matchTechFilter.trim().toLowerCase()
    return emps
      .map((e) => {
        const usedPct = allocMap.get(e.id) ?? 0
        return { emp: e, usedPct, availPct: Math.max(0, 100 - usedPct) }
      })
      .filter((x) => x.availPct > 0)
      .filter((x) => {
        if (!q) return true
        const stackStr = (x.emp.tech_stack ?? []).join(' ').toLowerCase()
        const posStr = (x.emp.position ?? '').toLowerCase()
        const nameStr = x.emp.name.toLowerCase()
        return stackStr.includes(q) || posStr.includes(q) || nameStr.includes(q)
      })
      .sort((a, b) => b.availPct - a.availPct)
  }, [monthlyAllocData, activeEmpsListData, matchTechFilter])

  // Quick assign opens the join dialog on this project: someone already on another project has to split their time.
  const [joining, setJoining] = useState<{ id: number; name: string } | null>(null)
  const matchProject = selectedProject
  const joiningProject = useMemo<ProjectOption | undefined>(
    () => (matchProject ? { id: matchProject.id, name: matchProject.name, code: matchProject.code, status: matchProject.status, client_id: matchProject.client_id, client_name: matchProject.client?.name ?? '' } : undefined),
    [matchProject],
  )

  const invalidateProjects = () => queryClient.invalidateQueries({ queryKey: ['projects'] })
  const [exporting, setExporting] = useState(false)

  const handleExport = async () => {
    setExporting(true)
    try {
      const res = await projectApi.list({
        name: debouncedSearchName || undefined,
        status: filterStatus || undefined,
        client_id: filterClientId ? Number(filterClientId) : undefined,
        bu_id: filterBuId ? Number(filterBuId) : undefined,
        page: 1,
        page_size: 1000,
      })
      const list = res.success ? res.data.items : []
      await exportToExcel(
        `projects_${new Date().toISOString().slice(0, 10)}.xlsx`,
        [
          { header: t('project.column.code'), value: (r) => r.code || '' },
          { header: t('project.column.name'), value: (r) => r.name },
          { header: t('project.column.client'), value: (r) => clientLabel(r.client?.short_name, r.client?.name) },
          { header: t('project.column.bu'), value: (r) => r.bu?.name || '' },
          { header: t('common.label.status'), value: (r) => projectStatusText[r.status] || r.status },
          { header: t('project.column.owner'), value: (r) => r.owner?.name || '' },
          { header: t('project.column.projectManager'), value: (r) => r.project_manager?.name || '' },
          { header: t('project.column.clientOwner'), value: (r) => r.client_owner_name || '' },
          { header: t('project.field.clientOwnerPhone'), value: (r) => r.client_owner_phone || '' },
          { header: t('project.column.members'), value: (r) => r.member_count ?? 0 },
          { header: t('project.column.startDate'), value: (r) => dateOnly(r.start_date) || '' },
          { header: t('project.column.endDate'), value: (r) => dateOnly(r.end_date) || '' },
          { header: t('project.field.billingType'), value: (r) => r.billing_type ? t(`project.billingType.${r.billing_type}`, { defaultValue: r.billing_type }) : '' },
          { header: t('project.field.billingFrequency'), value: (r) => r.billing_frequency ? t(`project.billingFrequency.${r.billing_frequency}`, { defaultValue: r.billing_frequency }) : '' },
        ],
        list,
      )
    } catch (e) {
      toast.error(apiErrorMessage(e, t('common.toast.actionFailed')))
    } finally {
      setExporting(false)
    }
  }

  // Batch import
  const [importOpen, setImportOpen] = useState(false)
  const [importRows, setImportRows] = useState<ImportProjectRow[]>([])
  const [importFileName, setImportFileName] = useState('')
  const [importResult, setImportResult] = useState<ImportProjectResult | null>(null)
  const [importLoading, setImportLoading] = useState(false)
  const [importOverwrite, setImportOverwrite] = useState(false)

  const openImport = () => {
    setImportRows([]); setImportFileName(''); setImportResult(null); setImportOverwrite(false); setImportOpen(true)
  }

  const PROJECT_FIELD_MAP: Record<keyof ImportProjectRow, string> = {
    client_name: 'client_name', name: 'name', code: 'code', description: 'description', phase: 'phase',
    owner_employee_no: 'owner_employee_no', project_manager_employee_no: 'project_manager_employee_no',
    bu_name: 'bu_name',
    client_owner_name: 'client_owner_name', client_owner_phone: 'client_owner_phone',
    start_date: 'start_date', end_date: 'end_date',
    estimated_end_date: 'estimated_end_date', contract_amount: 'contract_amount',
    billing_type: 'billing_type', billing_frequency: 'billing_frequency', notes: 'notes',
  }

  const handleImportFile = async (file: File) => {
    setImportFileName(file.name)
    setImportResult(null)
    try {
      const { headers, rows: rawRows } = await parseTableFile(file)
      if (!headers.length || !rawRows.length) { toast.error(t('importDialog.toast.emptyFile')); return }
      const rows: ImportProjectRow[] = rawRows
        .map((r) => {
          const row: ImportProjectRow = { client_name: '', name: '' }
          for (const key of Object.keys(PROJECT_FIELD_MAP) as (keyof ImportProjectRow)[]) {
            const idx = headers.indexOf(PROJECT_FIELD_MAP[key])
            if (idx >= 0 && r[idx]) {
              const val = cleanText(r[idx])
              if (key === 'contract_amount') (row as unknown as Record<string, unknown>)[key] = Number(val) || undefined
              else (row as unknown as Record<string, unknown>)[key] = val
            }
          }
          return row
        })
        .filter((r) => r.client_name && r.name)
      if (!rows.length) { toast.error(t('importDialog.toast.noData')); return }
      setImportRows(rows)
    } catch {
      toast.error(t('importDialog.toast.parseFailed'))
    }
  }

  const handleImportSubmit = async () => {
    if (!importRows.length) return
    setImportLoading(true)
    try {
      const res = await projectApi.import(importRows, importOverwrite)
      if (res.success && res.data) {
        setImportResult(res.data)
        invalidateProjects()
      } else {
        toast.error(t('importDialog.toast.failed'))
      }
    } catch (e) {
      toast.error(apiErrorMessage(e, t('importDialog.toast.requestFailed')))
    } finally {
      setImportLoading(false)
    }
  }

  // A new entity typed in the form is created along with the project; otherwise the picked one is referenced.
  const partyPayload = (data: ProjectFormData) => {
    const created = data.invoice_party_new
    if (created?.name.trim()) {
      return { invoice_party: { name: created.name.trim(), address: created.address.trim(), note: '' } }
    }
    return { invoice_party_id: data.invoice_party?.id ?? 0 }
  }

  const createMutation = useMutation({
    mutationFn: (data: ProjectFormData) => projectApi.create({
      client_id: Number(data.client_id),
      name: data.name,
      code: data.code || undefined,
      description: data.description || undefined,
      owner_id: data.owner?.id,
      project_manager_id: data.project_manager?.id,
      bu_id: data.bu_id ? Number(data.bu_id) : undefined,
      client_owner_name: data.client_owner_name.trim() || undefined,
      client_owner_phone: data.client_owner_phone.trim() || undefined,
      start_date: data.start_date || undefined,
      end_date: data.end_date || undefined,
      estimated_end_date: data.estimated_end_date || undefined,
      billing_type: data.billing_type || undefined,
      billing_frequency: data.billing_frequency || undefined,
      ...partyPayload(data),
    }),
    onSuccess: () => {
      toast.success(t('project.toast.createSuccess'))
      setCreateModalVisible(false)
      // The next new project starts from an empty form, as the one just created did.
      createForm.resetFields()
      invalidateProjects()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.toast.createFailed'))),
  })

  const handleCreate = (data: ProjectFormData) => {
    createMutation.mutate(data)
  }

  const deleteMutation = useMutation({
    mutationFn: (id: number) => projectApi.delete(id),
    onSuccess: () => {
      toast.success(t('project.toast.deleteSuccess'))
      setDeleteConfirm(null)
      invalidateProjects()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.toast.deleteFailed'))),
  })

  // The member count in the list lands on the team tab; the row itself opens the overview.
  const handleViewDetail = useCallback(async (project: Project, tab: 'overview' | 'team' = 'overview') => {
    try {
      const res = await projectApi.get(project.id)
      if (res.success && res.data) {
        setSelectedProject(res.data)
        setDetailTab(tab)
        setDetailDrawerOpen(true)
      }
    } catch {
      toast.error(t('project.toast.detailFailed'))
    }
  }, [toast, t])

  const handleStatusMenuOpen = useCallback((project: Project) => {
    setStatusMenuProject(project)
  }, [])

  const handleStatusMenuClose = useCallback(() => {
    setStatusMenuProject(null)
  }, [])

  // One entry per status the project may move to, each with the colour of that status.
  const statusMenuItems = useCallback(
    (project: Project): MenuProps['items'] =>
      (statusTransitions[project.status] ?? []).map((newStatus) => {
        const tone = projectStatusColors[newStatus]
        const dotColor = !tone || tone === 'default' ? 'text.disabled' : `${tone}.main`
        return {
          key: newStatus,
          label: (
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
              <Box
                component="span"
                data-testid={`status-dot-${newStatus}`}
                sx={{ width: 8, height: 8, borderRadius: '50%', bgcolor: dotColor, display: 'inline-block' }}
              />
              {projectStatusText[newStatus]}
            </Box>
          ),
        }
      }),
    [projectStatusText],
  )

  const handleStatusChange = useCallback((newStatus: string) => {
    setStatusChangeDialog({ open: true, newStatus })
    // A reason is written for this change only, never carried over from the last one.
    statusForm.setFieldsValue({ reason: '' })
    handleStatusMenuClose()
  }, [handleStatusMenuClose, statusForm])

  const statusMutation = useMutation({
    mutationFn: ({ project, status, reason }: { project: Project; status: string; reason?: string }) =>
      projectApi.changeStatus(project.id, { status, reason }),
    onSuccess: (_, { project }) => {
      toast.success(t('project.toast.statusSuccess'))
      setStatusChangeDialog({ open: false, newStatus: '' })
      // Also refreshes the drawer's status logs (keyed under ['projects', id, ...]).
      invalidateProjects()
      if (detailDrawerOpen) {
        handleViewDetail(project)
      }
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.toast.statusFailed'))),
  })

  const confirmStatusChange = ({ reason }: { reason: string }) => {
    if (!selectedProject) return
    statusMutation.mutate({
      project: selectedProject,
      status: statusChangeDialog.newStatus,
      reason: reason || undefined,
    })
  }

  const handleEdit = useCallback((project: Project) => {
    setSelectedProject(project)
    const matchedOwner = project.owner
      ? owners.find((o) => o.id === project.owner!.id) ?? { id: project.owner.id, name: project.owner.name, employee_no: project.owner.employee_no }
      : null
    const matchedPm = project.project_manager
      ? owners.find((o) => o.id === project.project_manager!.id) ?? { id: project.project_manager.id, name: project.project_manager.name, employee_no: project.project_manager.employee_no }
      : null
    const resolvedBuId = project.bu_id ?? project.bu?.id
    const seed: ProjectFormData = {
      client_id: String(project.client_id),
      name: project.name,
      code: project.code || '',
      description: project.description || '',
      owner: matchedOwner,
      project_manager: matchedPm,
      bu_id: resolvedBuId ? String(resolvedBuId) : '',
      // A BU the project already has is a decision someone made; changing the owner must not infer a new one.
      bu_manually_set: !!resolvedBuId,
      client_owner_name: project.client_owner_name || '',
      client_owner_phone: project.client_owner_phone || '',
      status: project.status,
      start_date: dateOnly(project.start_date),
      end_date: dateOnly(project.end_date),
      estimated_end_date: dateOnly(project.estimated_end_date),
      billing_type: project.billing_type || '',
      billing_frequency: project.billing_frequency || '',
      invoice_party: project.invoice_party ?? null,
      invoice_party_new: null,
    }
    setFormData(seed)
    // The dialog may have been opened before: it starts from this project, not from the one it showed last.
    editForm.setFieldsValue(toFormValues(seed))
    setEditModalVisible(true)
  }, [owners, editForm])

  const updateMutation = useMutation({
    // Status changes go through the dedicated endpoint (transition rules + audit log),
    // only after the regular update succeeded and only when the status was changed.
    mutationFn: async ({ project, data }: { project: Project; data: ProjectFormData }) => {
      await projectApi.update(project.id, {
        name: data.name,
        code: data.code || undefined,
        description: data.description || undefined,
        owner_id: data.owner?.id ?? 0,
        project_manager_id: data.project_manager?.id ?? 0,
        bu_id: data.bu_id ? Number(data.bu_id) : undefined,
        client_owner_name: data.client_owner_name.trim(),
        client_owner_phone: data.client_owner_phone.trim(),
        start_date: data.start_date || undefined,
        end_date: data.end_date || undefined,
        estimated_end_date: data.estimated_end_date || undefined,
        billing_type: data.billing_type || undefined,
        billing_frequency: data.billing_frequency || undefined,
        // The form is prefilled with the project's entity, so an empty picker means "no entity" here, not "unchanged".
        ...partyPayload(data),
      })
      if (data.status && data.status !== project.status) {
        try {
          await projectApi.changeStatus(project.id, { status: data.status })
        } catch (e) {
          return { statusError: e }
        }
      }
      return { statusError: undefined }
    },
    onSuccess: ({ statusError }, { project }) => {
      invalidateProjects()
      if (detailDrawerOpen && selectedProject?.id === project.id) {
        handleViewDetail(project)
      }
      if (statusError) {
        // Fields were saved but the status was rejected: keep the dialog open on the real status.
        toast.error(apiErrorMessage(statusError, t('project.toast.statusFailed')))
        editForm.setFieldValue('status', project.status)
        return
      }
      toast.success(t('project.toast.updateSuccess'))
      setEditModalVisible(false)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.toast.updateFailed'))),
  })

  const handleUpdate = (data: ProjectFormData) => {
    // The dialog only opens on a project, so there is nothing to update without one.
    if (!selectedProject) return
    updateMutation.mutate({ project: selectedProject, data })
  }

  // The people who are on the project or will be: planned and paused stints count, a manager who cannot see them
  // cannot tell a free seat from an ended one. The ones who left are a second query, made only when asked for.
  const teamOpen = detailDrawerOpen && detailTab === 'team' && !!selectedProject
  const { data: membersData, isFetching: membersLoading } = useQuery({
    queryKey: ['allocations', 'assignments', { project_id: selectedProject?.id, exclude_status: 'left' }],
    queryFn: () => allocationApi.listAssignments({ project_id: selectedProject!.id, exclude_status: 'left', page_size: 200 }),
    enabled: teamOpen,
  })
  const { data: leftData, isFetching: leftLoading } = useQuery({
    queryKey: ['allocations', 'assignments', { project_id: selectedProject?.id, status: 'left' }],
    queryFn: () => allocationApi.listAssignments({ project_id: selectedProject!.id, status: 'left', page_size: 200 }),
    enabled: teamOpen && showLeft,
  })
  // A different project, or a closed drawer, starts again without the ones who left.
  useEffect(() => { setShowLeft(false) }, [selectedProject?.id, detailDrawerOpen])
  const leftMembers = showLeft && leftData?.success ? leftData.data.items : []
  const members = [...(membersData?.success ? membersData.data.items : []), ...leftMembers]
  const memberQuery = memberSearch.trim().toLowerCase()
  const visibleMembers = memberQuery
    ? members.filter((m) =>
        [m.employee?.name, m.employee?.employee_no, m.external_employee_no]
          .some((v) => v?.toLowerCase().includes(memberQuery)),
      )
    : members
  const memberGroups = MEMBER_STATUSES
    .map((status) => ({ status, rows: visibleMembers.filter((m) => m.status === status).sort(byPositionThenTLThenName) }))
    .filter((g) => g.rows.length > 0)
  const activeMembers = visibleMembers.filter((m) => m.status === 'active')

  // How many people of each 岗位 the project has today, in one line above the table.
  const positionCounts = new Map<string, number>()
  for (const m of activeMembers) {
    const position = m.employee?.position?.trim() || t('project.members.noPosition')
    positionCounts.set(position, (positionCounts.get(position) ?? 0) + 1)
  }
  const positionSummary = [...positionCounts.entries()]
    .sort((a, b) => b[1] - a[1] || POSITION_COLLATOR.compare(a[0], b[0]))

  // The TL mark is per assignment: the person the rest of that 岗位 goes to.
  const tlMutation = useMutation({
    mutationFn: ({ id, isTL }: { id: number; isTL: boolean }) => allocationApi.updateAssignment(id, { is_tl: isTL }),
    onSuccess: (res, { isTL }) => {
      if (!res.success) {
        toast.error(t('project.members.tlFailed'))
        return
      }
      toast.success(t(isTL ? 'project.members.tlMarked' : 'project.members.tlUnmarked'))
      queryClient.invalidateQueries({ queryKey: ['allocations', 'assignments'] })
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.members.tlFailed'))),
  })

  const renderMemberRow = (m: ProjectAssignment) => {
    const noteSummary = m.latest_tracking_note || ''
    const noteCount = m.tracking_note_count ?? 0
    return (
      <tr key={m.id}>
        {/* 姓名 and 岗位 read as one person: the column keeps them on one line each, whatever their length, instead of
            wrapping the pair into a wall of text. */}
        <Td sx={{ whiteSpace: 'nowrap' }}>
          <Box>
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
              <Text variant="body2" noWrap>{m.employee?.name ?? '-'}</Text>
              {m.is_tl && <Tag color="blue" style={{ marginInlineEnd: 0 }}>{t('project.members.tl')}</Tag>}
            </Box>
            {m.employee?.position && (
              <Text variant="caption" color="text.secondary" noWrap component="div">{m.employee.position}</Text>
            )}
          </Box>
        </Td>
        <Td>
          <Box>
            <Text variant="body2">{m.employee?.employee_no ?? '-'}</Text>
            {m.external_employee_no && (
              <Text variant="caption" color="text.secondary">
                {t('project.members.externalEmployeeNo')}: {m.external_employee_no}
              </Text>
            )}
          </Box>
        </Td>
        <Td>
          {[m.role, m.project_level].filter(Boolean).join(' / ') || '-'}
        </Td>
        <Td>
          <Box>
            <Text variant="body2">
              {[m.business_domain, m.client_contact].filter(Boolean).join(' · ') || '-'}
            </Text>
            {m.mentor_name && (
              <Text variant="caption" color="text.secondary">
                {t('project.members.mentorName')}: {m.mentor_name}
              </Text>
            )}
          </Box>
        </Td>
        <Td>
          {((m.project_certifications && m.project_certifications.length > 0) ||
            (m.client_certifications && m.client_certifications.length > 0)) ? (
            <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
              {(m.project_certifications || []).map((c) => (
                <Tag
                  key={`p-${c.id}`}
                  color="purple"
                  variant="outlined"
                >
                  {c.level}
                </Tag>
              ))}
              {(m.client_certifications || []).map((c) => (
                <Tag
                  key={`c-${c.id}`}
                  color="blue"
                  variant="outlined"
                >
                  {c.level}
                </Tag>
              ))}
            </Box>
          ) : '-'}
        </Td>
        <Td align="right">{m.allocation_pct}%</Td>
        <Td>{formatDate(m.join_date)}</Td>
        <Td>
          {m.status === 'left'
            ? formatDate(m.leave_date)
            : m.planned_leave
              ? t('project.members.plannedOn', { date: formatDate(m.planned_leave) })
              : t('project.members.openEnded')}
        </Td>
        <Td sx={{ maxWidth: 220 }}>
          {noteSummary || noteCount > 0 ? (
            <Tooltip title={noteSummary}>
              <Box
                onClick={() => setEditingMember({ assignment: m, tab: 1 })}
                sx={{ cursor: 'pointer', display: 'flex', alignItems: 'center', gap: 0.5 }}
              >
                {noteCount > 0 && (
                  <Tag color="blue" variant="outlined" style={{ height: 20, fontSize: '0.75rem' }}>{noteCount}</Tag>
                )}
                <Text variant="caption" noWrap sx={{ maxWidth: 160 }}>
                  {noteSummary}
                </Text>
              </Box>
            </Tooltip>
          ) : '-'}
        </Td>
        <Td align="right" sx={{ whiteSpace: 'nowrap' }}>
          {m.status === 'active' && canAllocate && (
            <Tooltip title={t(m.is_tl ? 'project.members.unmarkTL' : 'project.members.markTL')}>
              <Button
                type="text"
                size="small"
                icon={m.is_tl ? <StarFilledIcon aria-hidden /> : <StarIcon aria-hidden />}
                aria-label={`${t(m.is_tl ? 'project.members.unmarkTL' : 'project.members.markTL')} ${m.employee?.name ?? ''}`}
                onClick={() => tlMutation.mutate({ id: m.id, isTL: !m.is_tl })}
              />
            </Tooltip>
          )}
          <Tooltip title={t('project.members.editAndTrack')}>
            <Button
              type="text"
              size="small"
              icon={<EditIcon aria-hidden />}
              aria-label={`${t('project.members.editAndTrack')} ${m.employee?.name ?? ''}`}
              onClick={() => setEditingMember({ assignment: m, tab: 0 })}
            />
          </Tooltip>
          {m.status === 'active' && canRemoveMember && (
            <Tooltip title={t('project.members.leave')}>
              <Button
                type="text"
                size="small"
                danger
                icon={<LeaveIcon aria-hidden />}
                aria-label={`${t('project.members.leave')} ${m.employee?.name ?? ''}`}
                onClick={() => setRemoving(m)}
              />
            </Tooltip>
          )}
        </Td>
      </tr>
    )
  }

  const editStatusOptions = selectedProject ? [selectedProject.status, ...(statusTransitions[selectedProject.status] || [])] : []

  const columns: ColumnDef[] = useMemo(() => [
    { field: 'code', headerName: t('project.column.code'), width: 100, valueGetter: (value) => value || '-' },
    { field: 'name', headerName: t('project.column.name'), flex: 1.5, minWidth: 160 },
    {
      field: 'client',
      headerName: t('project.column.client'),
      flex: 1,
      minWidth: 120,
      sortable: false,
      valueGetter: (_, row) => clientLabel(row.client?.short_name, row.client?.name) || '-',
      renderCell: ({ row }) => <ClientName shortName={row.client?.short_name} name={row.client?.name} />,
    },
    {
      field: 'bu',
      headerName: t('project.column.bu'),
      width: 110,
      sortable: false,
      valueGetter: (_, row) => row.bu?.name || '-',
    },
    {
      field: 'status',
      headerName: t('common.label.status'),
      width: 96,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Tag color={tagColor(projectStatusColors[params.value])}>
            {projectStatusText[params.value] || params.value}
          </Tag>
        </Box>
      ),
    },
    {
      field: 'owner',
      headerName: t('project.column.owner'),
      width: 96,
      sortable: false,
      valueGetter: (_, row) => row.owner?.name || '-',
    },
    {
      field: 'project_manager',
      headerName: t('project.column.projectManager'),
      width: 96,
      sortable: false,
      valueGetter: (_, row) => row.project_manager?.name || '-',
    },
    {
      field: 'client_owner',
      headerName: t('project.column.clientOwner'),
      width: 140,
      valueGetter: (_, row) => row.client_owner_name || '-',
      renderCell: (params) => {
        const row = params.row as Project
        const text = row.client_owner_name || '-'
        return row.client_owner_phone
          ? <Tooltip title={row.client_owner_phone}><span>{text}</span></Tooltip>
          : <span>{text}</span>
      },
    },
    {
      field: 'member_count',
      headerName: t('project.column.members'),
      width: 72,
      sortable: false,
      align: 'center',
      headerAlign: 'center',
      renderCell: (params) => (
        <Tooltip title={t('project.members.view')}>
          <Button
            type="link"
            size="small"
            aria-label={t('project.members.view')}
            onClick={(e) => {
              e.stopPropagation()
              setMemberSearch('')
              handleViewDetail(params.row as Project, 'team')
            }}
          >
            {params.value ?? 0}
          </Button>
        </Tooltip>
      ),
    },
    { field: 'start_date', headerName: t('project.column.startDate'), width: 105, valueGetter: (value) => dateOnly(value) || '-' },
    { field: 'end_date', headerName: t('project.column.endDate'), width: 105, valueGetter: (value) => dateOnly(value) || '-' },
    ...((canEdit || canDelete) ? [{
      field: 'actions',
      headerName: t('common.label.actions'),
      width: canEdit && canDelete ? 108 : canEdit ? 80 : 56,
      sortable: false,
      renderCell: (params) => {
        const row = params.row as Project
        const allowedTransitions = statusTransitions[row.status] || []
        return (
          <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
            {canEdit && (
              <Button
                type="text"
                size="small"
                icon={<EditIcon aria-hidden />}
                aria-label={t('common.action.edit')}
                title={t('common.action.edit')}
                onClick={() => handleEdit(row)}
              />
            )}
            {canEdit && allowedTransitions.length > 0 && (
              <Dropdown
                trigger={['click']}
                open={statusMenuProject?.id === row.id}
                onOpenChange={(open) => (open ? handleStatusMenuOpen(row) : handleStatusMenuClose())}
                menu={{
                  items: statusMenuItems(row),
                  onClick: ({ key }) => {
                    setSelectedProject(row)
                    handleStatusChange(key)
                  },
                }}
              >
                <Button
                  type="text"
                  size="small"
                  icon={<SwapIcon aria-hidden />}
                  aria-label={t('project.action.changeStatus')}
                  title={t('project.action.changeStatus')}
                  aria-haspopup="menu"
                  aria-expanded={statusMenuProject?.id === row.id || undefined}
                />
              </Dropdown>
            )}
            {canDelete && (
              <Button
                type="text"
                size="small"
                danger
                icon={<DeleteIcon aria-hidden />}
                aria-label={t('common.action.delete')}
                title={t('common.action.delete')}
                onClick={() => setDeleteConfirm(row)}
              />
            )}
          </Box>
        )
      },
    } satisfies ColumnDef] : []),
  ], [t, projectStatusText, statusMenuProject, statusMenuItems, canEdit, canDelete, handleEdit, handleStatusChange, handleStatusMenuOpen, handleStatusMenuClose, handleViewDetail])

  return (
    <ListPageShell
      actions={
        <>
          <Tooltip title={t('common.action.refresh')}>
            <Button
              type="text"
              size="small"
              onClick={invalidateProjects}
              aria-label={t('common.action.refresh')}
              icon={<RefreshIcon aria-hidden />}
            />
          </Tooltip>
          <Button icon={<DownloadIcon aria-hidden />} onClick={handleExport} disabled={exporting}>{t('common.action.export')}</Button>
          {canCreate && (
            <>
              <Button icon={<UploadIcon aria-hidden />} onClick={openImport}>{t('project.action.import')}</Button>
              <Button type="primary" icon={<AddIcon aria-hidden />} onClick={() => setCreateModalVisible(true)}>{t('project.action.create')}</Button>
            </>
          )}
        </>
      }
      filters={
        <>
          <FilterInput
            label={t('project.filter.searchName')}
            value={searchName}
            onChange={(e) => { setSearchName(e.target.value); resetPage() }}
            style={{ width: 180 }}
          />
          <FilterSelect
            label={t('project.field.client')}
            id="project-filter-client"
            value={filterClientId}
            onChange={(value: string) => { setFilterClientId(value); resetPage() }}
            style={{ width: 140 }}
            options={[
              { value: '', label: t('common.option.all') },
              ...clients.map((c) => ({ value: String(c.id), label: c.name })),
            ]}
          />
          <FilterSelect
            label={t('project.field.bu')}
            id="project-filter-bu"
            value={filterBuId}
            onChange={(value: string) => { setFilterBuId(value); resetPage() }}
            style={{ width: 120 }}
            options={[
              { value: '', label: t('common.option.all') },
              ...buOptions.map((bu) => ({ value: String(bu.id), label: bu.name })),
            ]}
          />
          <FilterSelect
            label={t('common.label.status')}
            id="project-filter-status"
            value={filterStatus}
            onChange={(value: string) => { setFilterStatus(value); resetPage() }}
            style={{ width: 110 }}
            options={[
              { value: '', label: t('common.option.all') },
              ...Object.entries(projectStatusText).map(([value, label]) => ({ value, label })),
            ]}
          />
        </>
      }
    >
      <DataTable
        rows={projects}
        columns={columns}
        onRowClick={({ row }) => handleViewDetail(row as Project)}
        rowCount={total}
        paginationMode="server"
        paginationModel={paginationModel}
        onPaginationModelChange={setPaginationModel}
        sortingMode="server"
        sortModel={sortModel}
        onSortModelChange={(model) => { setSortModel(model); setPaginationModel(m => ({ ...m, page: 0 })) }}
        loading={loading}
      />

      {/* Create Dialog */}
      <Modal
        open={createModalVisible}
        title={t('project.dialog.create')}
        width={480}
        onCancel={() => setCreateModalVisible(false)}
        footer={[
          <Button key="cancel" onClick={() => setCreateModalVisible(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" onClick={() => createForm.submit()} disabled={createMutation.isPending}>
            {t('common.action.create')}
          </Button>,
        ]}
      >
        <ProjectFormFields
          form={createForm}
          seed={emptyForm}
          onSubmit={handleCreate}
          clients={clients}
          owners={owners}
          buOptions={buOptions}
          deptToBuMap={deptToBuMap}
          editing={false}
          statusOptions={[]}
          statusText={projectStatusText}
        />
      </Modal>

      {/* Delete Confirm Dialog */}
      <ConfirmDialog
        open={!!deleteConfirm}
        title={t('project.dialog.delete')}
        message={t('project.dialog.confirmDelete', { name: deleteConfirm?.name })}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText={t('common.action.delete')}
        loading={deleteMutation.isPending}
      />

      {/* Edit Dialog */}
      <Modal
        open={editModalVisible}
        title={t('project.dialog.edit')}
        width={480}
        onCancel={() => setEditModalVisible(false)}
        footer={[
          <Button key="cancel" onClick={() => setEditModalVisible(false)}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" onClick={() => editForm.submit()} disabled={updateMutation.isPending}>
            {t('common.action.save')}
          </Button>,
        ]}
      >
        <ProjectFormFields
          form={editForm}
          seed={formData}
          onSubmit={handleUpdate}
          clients={clients}
          owners={owners}
          buOptions={buOptions}
          deptToBuMap={deptToBuMap}
          editing
          statusOptions={editStatusOptions}
          statusText={projectStatusText}
        />
      </Modal>

      <AssignmentProfileDialog
        assignment={editingMember?.assignment ?? null}
        projectName={selectedProject?.name}
        initialTab={editingMember?.tab ?? 0}
        onClose={() => setEditingMember(null)}
      />

      <RemoveAssignmentDialog assignment={removing} projectName={selectedProject?.name} onClose={() => setRemoving(null)} onDone={() => setRemoving(null)} />
      <JoinProjectDialog employee={joining} project={joiningProject} onClose={() => setJoining(null)} onDone={() => setJoining(null)} />

      {/* Internal Resource Match Dialog */}
      <Modal
        open={linkDialogOpen}
        title={t('projectLink.linkInvoicesTitle', { name: selectedProject?.name })}
        width={480}
        onCancel={() => setLinkDialogOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setLinkDialogOpen(false)}>{t('common.action.cancel')}</Button>,
          <Button
            key="ok"
            type="primary"
            disabled={linkPickedIds.length === 0 || linkInvoicesMutation.isPending}
            onClick={() => linkForm.submit()}
          >
            {t('common.action.save')}
          </Button>,
        ]}
      >
        <Form form={linkForm} layout="vertical" onFinish={({ project }) => linkInvoicesMutation.mutate(project.map(Number))}>
          <Text variant="body2" color="text.secondary" sx={{ mb: 2, display: 'block' }}>{t('projectLink.linkInvoicesHint')}</Text>
          {/* Narrowing the list is not a value of the form: the search word is read, then thrown away. */}
          <Input
            placeholder={t('projectLink.linkInvoicesSearch')}
            value={linkKeyword}
            onChange={(e) => setLinkKeyword(e.target.value)}
            style={{ marginBottom: 16 }}
            prefix={<SearchIcon aria-hidden />}
          />
          <Form.Item name="project" label={t('invoice.field.project')}>
            <Select
              mode="multiple"
              loading={linkCandidatesFetching}
              optionFilterProp="label"
              placeholder={t('invoice.column.invoiceNo')}
              notFoundContent={t('projectLink.linkInvoicesEmpty')}
              options={linkCandidates.map((inv) => ({ value: String(inv.id), label: inv.invoice_no, invoice: inv }))}
              optionRender={(option) => {
                const inv = option.data.invoice as Invoice
                return (
                  <Box sx={{ minWidth: 0 }}>
                    <Text variant="body2" noWrap>{inv.invoice_no} · {inv.bill_to_name}</Text>
                    <Text variant="caption" color="text.secondary" noWrap component="div">
                      {dateOnly(inv.invoice_date)} · {inv.currency} {inv.total}
                      {inv.project_name ? ` · ${t('projectLink.linkInvoicesLinked', { project: inv.project_name })}` : ''}
                    </Text>
                  </Box>
                )
              }}
            />
          </Form.Item>
          {linkCandidateTotal > linkCandidates.length && (
            <Text variant="caption" color="text.secondary" sx={{ mt: 1, display: 'block' }}>
              {t('projectLink.linkInvoicesMore', { total: linkCandidateTotal, shown: linkCandidates.length })}
            </Text>
          )}
        </Form>
      </Modal>

      <Modal
        open={matchDialogOpen}
        title={t('projectLink.matchDialogTitle', { name: selectedProject?.name ?? '' })}
        width={880}
        onCancel={() => setMatchDialogOpen(false)}
        // the dialog's own "close" is the footer button; a second one in the corner would share its name
        closable={false}
        footer={[
          <Button key="close" onClick={() => setMatchDialogOpen(false)}>{t('common.action.close')}</Button>,
        ]}
      >
        <Text variant="body2" color="text.secondary" sx={{ mb: 1.5, display: 'block' }}>
          {t('projectLink.matchDialogHint')}
        </Text>
        <Box sx={{ display: 'flex', gap: 1, mb: 2, alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap' }}>
          <Input
            placeholder={t('employee.field.techStack')}
            value={matchTechFilter}
            onChange={(e) => setMatchTechFilter(e.target.value)}
            style={{ minWidth: 260 }}
          />
          {canRecruit && selectedProject && (
            <Button
              icon={<RecruitIcon aria-hidden />}
              onClick={() => {
                const p = selectedProject
                setMatchDialogOpen(false)
                if (p) {
                  navigate(`/hr/jobs?new_job=1&project_id=${p.id}&title=${encodeURIComponent(p.name)}`)
                }
              }}
            >
              {t('projectLink.createRecruitJob')}
            </Button>
          )}
        </Box>
        {availablePool.length === 0 ? (
          <Text color="text.secondary" sx={{ py: 3, textAlign: 'center', display: 'block' }}>
            {t('projectLink.noMatchingEmployees')}
          </Text>
        ) : (
          <Table>
            <thead>
              <tr>
                <Th>{t('project.members.employee')}</Th>
                <Th>{t('employee.field.position')}</Th>
                <Th>{t('employee.field.techStack')}</Th>
                <Th align="right">{t('project.members.pct')}</Th>
                {canAllocate && <Th align="right">{t('common.label.actions')}</Th>}
              </tr>
            </thead>
            <tbody>
              {availablePool.slice(0, 30).map(({ emp, usedPct, availPct }) => (
                <tr key={emp.id}>
                  <Td>
                    <Text variant="body2" sx={{ fontWeight: 500, display: 'block' }}>
                      {emp.name}
                    </Text>
                    <Text variant="caption" color="text.secondary">
                      {emp.employee_no}
                    </Text>
                  </Td>
                  <Td>{emp.position || '-'}</Td>
                  <Td>
                    <Box sx={{ display: 'flex', gap: 0.5, flexWrap: 'wrap' }}>
                      {(emp.tech_stack ?? []).slice(0, 3).map((ts) => (
                        <Tag key={ts} variant="outlined">{ts}</Tag>
                      ))}
                    </Box>
                  </Td>
                  <Td align="right">
                    <Text variant="caption" color="text.secondary" sx={{ mr: 1 }}>
                      {t('projectLink.currentPct', { pct: usedPct })}
                    </Text>
                    <Tag color="success">{t('projectLink.availablePct', { pct: availPct })}</Tag>
                  </Td>
                  {canAllocate && (
                    <Td align="right">
                      <Button
                        type="primary"
                        size="small"
                        onClick={() => setJoining({ id: emp.id, name: emp.name })}
                      >
                        {t('projectLink.quickAssign')}
                      </Button>
                    </Td>
                  )}
                </tr>
              ))}
            </tbody>
          </Table>
        )}
      </Modal>

      {/* Status Change Dialog */}
      <Modal
        open={statusChangeDialog.open}
        title={t('project.action.changeStatus')}
        width={480}
        onCancel={() => setStatusChangeDialog({ open: false, newStatus: '' })}
        footer={[
          <Button key="cancel" onClick={() => setStatusChangeDialog({ open: false, newStatus: '' })}>{t('common.action.cancel')}</Button>,
          <Button key="ok" type="primary" onClick={() => statusForm.submit()} disabled={statusMutation.isPending}>
            {t('common.action.confirm')}
          </Button>,
        ]}
      >
        <Form form={statusForm} layout="vertical" onFinish={confirmStatusChange} style={{ paddingTop: 8 }}>
          <Text sx={{ mb: 2, display: 'block' }}>
            {t('project.dialog.changeStatusTo')}
            <Tag color={tagColor(projectStatusColors[statusChangeDialog.newStatus])} style={{ marginLeft: 8 }}>
              {projectStatusText[statusChangeDialog.newStatus]}
            </Tag>
          </Text>
          <Form.Item name="reason" label={t('project.field.reason')}>
            <Input.TextArea autoSize={{ minRows: 3 }} placeholder={t('project.dialog.reasonPlaceholder')} />
          </Form.Item>
        </Form>
      </Modal>

      {/* Detail Drawer */}
      <DetailDrawer
        open={detailDrawerOpen}
        onClose={() => setDetailDrawerOpen(false)}
        title={selectedProject ? t('project.detail.title', { name: selectedProject.name }) : ''}
        size={detailTab === 'team' ? 'xxl' : 'md'}
        actions={selectedProject && canEdit && (
          <>
            <Button
              type="text"
              size="small"
              icon={<EditIcon aria-hidden />}
              aria-label={t('common.action.edit')}
              title={t('common.action.edit')}
              onClick={() => handleEdit(selectedProject)}
            />
            {statusTransitions[selectedProject.status]?.length > 0 && (
              <Dropdown
                trigger={['click']}
                open={statusMenuProject?.id === selectedProject.id}
                onOpenChange={(open) => (open ? handleStatusMenuOpen(selectedProject) : handleStatusMenuClose())}
                menu={{ items: statusMenuItems(selectedProject), onClick: ({ key }) => handleStatusChange(key) }}
              >
                <Button
                  type="text"
                  size="small"
                  icon={<SwapIcon aria-hidden />}
                  aria-label={t('project.action.changeStatus')}
                  title={t('project.action.changeStatus')}
                  aria-haspopup="menu"
                  aria-expanded={statusMenuProject?.id === selectedProject.id || undefined}
                />
              </Dropdown>
            )}
          </>
        )}
      >
        {selectedProject && (
          <>
            {/* The panes below are rendered only while their tab is on, the way the MUI tabs did. */}
            <Tabs
              activeKey={detailTab}
              onChange={(key) => setDetailTab(key as 'overview' | 'team')}
              items={[
                { key: 'overview', label: t('project.detail.tabOverview') },
                { key: 'team', label: t('project.detail.tabTeam') },
              ]}
              tabBarExtraContent={detailTab === 'team' && (
                <Box sx={{ display: 'flex', gap: 1, alignItems: 'center' }}>
                  <Input
                    placeholder={t('project.members.searchPlaceholder')}
                    value={memberSearch}
                    onChange={(e) => setMemberSearch(e.target.value)}
                    prefix={<SearchIcon aria-hidden style={{ color: palette.text.secondary }} />}
                    style={{ width: 240 }}
                  />
                  {canAllocate && (
                    <Button
                      icon={<MatchIcon aria-hidden />}
                      onClick={() => setMatchDialogOpen(true)}
                      style={{ whiteSpace: 'nowrap' }}
                    >
                      {t('projectLink.matchInternal')}
                    </Button>
                  )}
                </Box>
              )}
              style={{ marginBottom: detailTab === 'team' ? 8 : 16 }}
            />

            {detailTab === 'overview' && (
              <>
                <DetailSection title={t('project.detail.basicSection')}>
                  <DetailField label={detailLabel('code')}>{selectedProject.code}</DetailField>
                  <DetailField label={detailLabel('client')}>
                    <ClientName shortName={selectedProject.client?.short_name} name={selectedProject.client?.name} />
                  </DetailField>
                  <DetailField label={detailLabel('bu')}>{selectedProject.bu?.name}</DetailField>
                  <DetailField label={detailLabel('status')}>
                    <Tag color={tagColor(projectStatusColors[selectedProject.status])}>
                      {projectStatusText[selectedProject.status] || selectedProject.status}
                    </Tag>
                  </DetailField>
                  <DetailField label={detailLabel('owner')}>{selectedProject.owner?.name}</DetailField>
                  <DetailField label={detailLabel('projectManager')}>{selectedProject.project_manager?.name}</DetailField>
                  <DetailField label={detailLabel('clientOwner')}>
                    {selectedProject.client_owner_name
                      ? `${selectedProject.client_owner_name}${selectedProject.client_owner_phone ? ` (${selectedProject.client_owner_phone})` : ''}`
                      : null}
                  </DetailField>
                  <DetailField label={detailLabel('phase')}>{selectedProject.phase}</DetailField>
                </DetailSection>

                <DetailSection title={t('project.detail.scheduleSection')}>
                  <DetailField label={detailLabel('startDate')}>{dateOnly(selectedProject.start_date)}</DetailField>
                  <DetailField label={detailLabel('endDate')}>{dateOnly(selectedProject.end_date)}</DetailField>
                  <DetailField label={detailLabel('estEndDate')}>{dateOnly(selectedProject.estimated_end_date)}</DetailField>
                  {selectedProject.contract_amount != null && (
                    <DetailField label={detailLabel('contractAmount')}>{selectedProject.contract_amount}</DetailField>
                  )}
                  <DetailField label={detailLabel('billingType')}>{selectedProject.billing_type ? t(`project.billingType.${selectedProject.billing_type}`, { defaultValue: selectedProject.billing_type }) : null}</DetailField>
                  <DetailField label={detailLabel('billingFreq')}>{selectedProject.billing_frequency ? t(`project.billingFrequency.${selectedProject.billing_frequency}`, { defaultValue: selectedProject.billing_frequency }) : null}</DetailField>
                </DetailSection>

                {selectedProject.description && (
                  <DetailSection title={t('project.detail.descriptionSection')}>
                    <Text variant="body2" sx={{ whiteSpace: 'pre-wrap', display: 'block' }}>{selectedProject.description}</Text>
                  </DetailSection>
                )}
                {selectedProject.notes && (
                  <DetailSection title={t('project.detail.notes')}>
                    <Text variant="body2" sx={{ whiteSpace: 'pre-wrap', display: 'block' }}>{selectedProject.notes}</Text>
                  </DetailSection>
                )}

                {/* Resource Matching & Recruitment Linkage */}
                <DetailSection title={t('projectLink.matchInternal')}>
                  <Box sx={{ display: 'flex', gap: 1, flexWrap: 'wrap' }}>
                    <Button
                      icon={<MatchIcon aria-hidden />}
                      onClick={() => setMatchDialogOpen(true)}
                    >
                      {t('projectLink.matchInternal')}
                    </Button>
                    {canRecruit && (
                      <Button
                        icon={<RecruitIcon aria-hidden />}
                        onClick={() =>
                          navigate(
                            `/hr/jobs?new_job=1&project_id=${selectedProject.id}&title=${encodeURIComponent(selectedProject.name)}`,
                          )
                        }
                      >
                        {t('projectLink.createRecruitJob')}
                      </Button>
                    )}
                  </Box>
                </DetailSection>

                {/* Invoicing Linkage */}
                {canInvoice && (
                  <DetailSection title={t('projectLink.invoiceSection')}>
                    <DetailField label={detailLabel('invoiceParty')}>
                      {selectedProject.invoice_party
                        ? `${selectedProject.invoice_party.name}${selectedProject.invoice_party.address ? ` · ${selectedProject.invoice_party.address.split('\n')[0]}` : ''}`
                        : null}
                    </DetailField>
                    {!selectedProject.invoice_party && (
                      <Text variant="body2" color="warning.main" sx={{ mb: 1, display: 'block' }}>
                        {t('projectLink.noInvoiceParty')}
                      </Text>
                    )}
                    <Box sx={{ mb: 1, mt: 1, display: 'flex', gap: 1, flexWrap: 'wrap' }}>
                      <Button
                        type="primary"
                        icon={<InvoiceIcon aria-hidden />}
                        onClick={() => navigate(`/tools/invoice?project_id=${selectedProject.id}`)}
                      >
                        {t('projectLink.createInvoice')}
                      </Button>
                      {canLinkInvoices && (
                        <Button icon={<LinkIcon aria-hidden />} onClick={openLinkDialog}>
                          {t('projectLink.linkInvoices')}
                        </Button>
                      )}
                    </Box>
                    {projectInvoices.length === 0 ? (
                      <Text variant="body2" color="text.secondary" sx={{ display: 'block' }}>
                        {t('projectLink.noProjectInvoices')}
                      </Text>
                    ) : (
                      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75 }}>
                        {projectInvoices.slice(0, 5).map((inv) => (
                          <Box
                            key={inv.id}
                            sx={{
                              p: 1,
                              borderRadius: 1,
                              border: '1px solid',
                              borderColor: 'divider',
                              display: 'flex',
                              alignItems: 'center',
                              justifyContent: 'space-between',
                              gap: 1,
                            }}
                          >
                            <Box sx={{ minWidth: 0 }}>
                              <Text variant="body2" sx={{ fontWeight: 600 }} noWrap>
                                {inv.invoice_no}
                              </Text>
                              <Text variant="caption" color="text.secondary" sx={{ display: 'block' }}>
                                {dateOnly(inv.invoice_date)} · {inv.bill_to_name}
                              </Text>
                            </Box>
                            <Tag variant="outlined">{`${inv.currency} ${inv.total}`}</Tag>
                          </Box>
                        ))}
                      </Box>
                    )}
                  </DetailSection>
                )}

                {/* Status History Timeline */}
                <DetailSection title={t('project.detail.statusHistory')}>
                  {statusLogs.length > 0 ? (
                    <Timeline
                      items={statusLogs.map((log, index) => ({
                        key: log.id,
                        color: index === 0 ? 'blue' : 'gray',
                        content: (
                          <>
                            <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5, flexWrap: 'wrap' }}>
                              <Tag>
                                {log.old_status ? (projectStatusText[log.old_status] || log.old_status) : t('project.detail.initialStatus')}
                              </Tag>
                              →
                              <Tag color={tagColor(projectStatusColors[log.new_status])}>
                                {projectStatusText[log.new_status] || log.new_status}
                              </Tag>
                            </Box>
                            {log.reason && (
                              <Text variant="caption" color="text.secondary" sx={{ display: 'block' }}>
                                {t('project.detail.reason', { reason: log.reason })}
                              </Text>
                            )}
                            <Text variant="caption" color="text.secondary" sx={{ display: 'block' }}>
                              {formatDateTime(log.changed_at)} {log.changed_by && `by ${log.changed_by}`}
                            </Text>
                          </>
                        ),
                      }))}
                    />
                  ) : (
                    <Text variant="body2" color="text.secondary" sx={{ display: 'block' }}>
                      {t('project.detail.noStatusHistory')}
                    </Text>
                  )}
                </DetailSection>
              </>
            )}

            {detailTab === 'team' && (
              <Box>
                {!membersLoading && members.length === 0 ? (
                  <Text color="text.secondary" sx={{ py: 3, textAlign: 'center', display: 'block' }}>{t('project.members.empty')}</Text>
                ) : (
                  <>
                    <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 0.75, mb: 1 }}>
                      <Text variant="body2" color="text.secondary" sx={{ mr: 0.75 }}>
                        {t('project.members.total', { count: activeMembers.length, fte: (activeMembers.reduce((n, m) => n + m.allocation_pct, 0) / 100).toFixed(1) })}
                      </Text>
                      {positionSummary.map(([position, count]) => (
                        <Tag key={position} variant="outlined" style={{ marginInlineEnd: 0 }}>
                          {position} · {count}
                        </Tag>
                      ))}
                    </Box>
                    {!membersLoading && memberGroups.length === 0 ? (
                      <Text color="text.secondary" sx={{ py: 3, textAlign: 'center', display: 'block' }}>{t('project.members.noMatch')}</Text>
                    ) : (
                      <Box sx={{ overflowX: 'auto' }}>
                        <Table sx={{ minWidth: 1000 }}>
                          <thead>
                            <tr>
                              <Th>{t('project.members.employee')}</Th>
                              <Th>{t('project.members.employeeNo')}</Th>
                              <Th>{t('project.members.role')} / {t('project.members.level')}</Th>
                              <Th>{t('project.members.businessDomain')} / {t('project.members.clientContact')}</Th>
                              <Th>{t('project.members.certifications')}</Th>
                              <Th align="right">{t('project.members.pct')}</Th>
                              <Th>{t('project.members.joinDate')}</Th>
                              <Th>{t('project.members.endDate')}</Th>
                              <Th>{t('project.members.trackingNotes')}</Th>
                              <Th align="right">{t('project.members.actions')}</Th>
                            </tr>
                          </thead>
                          <tbody>
                            {memberGroups.map((group) => (
                              <Fragment key={group.status}>
                                <tr>
                                  <Td colSpan={10} sx={{ py: 0.5, bgcolor: 'action.hover' }}>
                                    <Text variant="caption" sx={{ fontWeight: 600 }}>
                                      {t(MEMBER_GROUP_LABEL[group.status])} · {group.rows.length}
                                    </Text>
                                  </Td>
                                </tr>
                                {group.rows.map(renderMemberRow)}
                              </Fragment>
                            ))}
                          </tbody>
                        </Table>
                      </Box>
                    )}
                  </>
                )}
                <Box sx={{ mt: 1.5, textAlign: 'center' }}>
                  <Button type="link" size="small" loading={leftLoading} onClick={() => setShowLeft((v) => !v)}>
                    {t(showLeft ? 'project.members.hideLeft' : 'project.members.showLeft')}
                  </Button>
                </Box>
              </Box>
            )}
          </>
        )}
      </DetailDrawer>

      <ImportDialog<ImportProjectRow, ImportProjectResultRow>
        open={importOpen}
        onClose={() => setImportOpen(false)}
        title={t('project.import.title')}
        hint={t('project.import.hint')}
        fileName={importFileName}
        onSelectFile={handleImportFile}
        rows={importRows}
        previewColumns={[
          { header: t('project.client.column.name'), render: (row) => row.client_name },
          { header: t('project.column.name'), render: (row) => row.name },
          { header: t('project.column.code'), render: (row) => row.code || '-' },
        ]}
        overwrite={importOverwrite}
        onOverwriteChange={setImportOverwrite}
        overwriteLabel={t('importDialog.overwrite')}
        result={importResult}
        resultColumns={[
          { header: t('project.column.name'), render: (r) => r.name },
          { header: t('project.column.code'), render: (r) => r.code || '-' },
        ]}
        loading={importLoading}
        onSubmit={handleImportSubmit}
        sampleFileName="projects_sample.xlsx"
        sampleColumns={[
          { key: 'client_name', zh: '客户名称', en: 'Client Name' },
          { key: 'name', zh: '项目名称', en: 'Project Name' },
          { key: 'code', zh: '项目编码', en: 'Project Code' },
          { key: 'bu_name', zh: '所属BU', en: 'BU' },
          { key: 'description', zh: '描述', en: 'Description' },
          { key: 'phase', zh: '阶段', en: 'Phase' },
          { key: 'owner_employee_no', zh: '负责人工号', en: 'Owner Employee No' },
          { key: 'project_manager_employee_no', zh: '项目经理工号', en: 'PM Employee No' },
          { key: 'client_owner_name', zh: '甲方负责人', en: 'Client Owner' },
          { key: 'client_owner_phone', zh: '甲方负责人电话', en: 'Client Owner Phone' },
          { key: 'start_date', zh: '开始日期', en: 'Start Date' },
          { key: 'end_date', zh: '结束日期', en: 'End Date' },
          { key: 'estimated_end_date', zh: '预计结束日期', en: 'Estimated End Date' },
          { key: 'contract_amount', zh: '合同金额', en: 'Contract Amount' },
          { key: 'billing_type', zh: '结算方式', en: 'Billing Type' },
          { key: 'billing_frequency', zh: '结算频率', en: 'Billing Frequency' },
          { key: 'notes', zh: '备注', en: 'Notes' },
        ]}
        sampleExampleRow={['示例客户有限公司', '示例项目', 'PRJ001', 'BU2', '', 'in_progress', 'E0001', 'E0002', '张总监', '13900000000', '2026-01-01', '', '2026-12-31', '100000', '', '', '']}
      />
    </ListPageShell>
  )
}
