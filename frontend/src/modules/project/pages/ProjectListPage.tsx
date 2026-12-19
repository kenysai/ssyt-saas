import { useState, useEffect, useMemo, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { Box, Text, type Sx } from '@/ui'
import { useNavigate } from 'react-router-dom'
import { Button, Dropdown, Form, Input, Modal, Select, Tag, Tooltip, type FormInstance, type MenuProps } from 'antd'
import { FilterInput, FilterSelect } from '@/components/antd/FilterControls'
import {
  AddIcon,
  DeleteIcon,
  DownloadIcon,
  EditIcon,
  OpenIcon,
  RefreshIcon,
  SwapIcon,
  UploadIcon,
} from '@/ui/icons'
import type { ColumnDef, SortModel } from '@/components/table/types'
import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import { PROJECT_STATUS_COLORS, STATUS_TRANSITIONS, tagColor } from '../status'
import { projectApi, clientApi, type Project, type ImportProjectRow, type ImportProjectResult, type ImportProjectResultRow, type InvoicePartyOption, type Client } from '../api'
import { employeeApi } from '@/modules/employee/api'
import { departmentApi, type Department } from '@/modules/organization/api'

import { useToast, ConfirmDialog, ImportDialog, DataTable, ListPageShell, DEFAULT_PAGE_SIZE, ClientName, clientLabel } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { apiErrorMessage } from '@/utils/apiError'
import { parseTableFile, cleanText, exportToExcel } from '@/utils/importFile'
import { dateOnly } from '@/utils/date'
import { sortParams } from '@/utils/tableSort'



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
  const projectStatusText: Record<string, string> = useMemo(() => ({
    pending: t('project.status.pending'),
    active: t('project.status.active'),
    completed: t('project.status.completed'),
    cancelled: t('project.status.cancelled'),
    on_hold: t('project.status.onHold'),
  }), [t])
  const [searchName, setSearchName] = useState('')
  // The list opens on the projects this person is part of; "all" is one click away and is what an administrator
  // without an employee record always sees (the server ignores "mine" for them).
  const [scope, setScope] = useState<'mine' | 'all'>('mine')
  const [filterStatus, setFilterStatus] = useState<string>('')
  const [filterClientId, setFilterClientId] = useState<string>('')
  const [filterBuId, setFilterBuId] = useState<string>('')
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: DEFAULT_PAGE_SIZE })
  const [sortModel, setSortModel] = useState<SortModel>([])
  const debouncedSearchName = useDebouncedValue(searchName)
  const [createModalVisible, setCreateModalVisible] = useState(false)
  const [editModalVisible, setEditModalVisible] = useState(false)
  const [deleteConfirm, setDeleteConfirm] = useState<Project | null>(null)
  const [statusMenuProject, setStatusMenuProject] = useState<Project | null>(null)
  const [statusChangeDialog, setStatusChangeDialog] = useState<{ open: boolean; newStatus: string }>({
    open: false,
    newStatus: '',
  })
  // What the edit dialog starts from; the values it is working with live in the form itself.
  const [formData, setFormData] = useState<ProjectFormData>(emptyForm)
  // The project each dialog is about. They used to share the drawer's selection; the drawer is gone.
  const [editingProject, setEditingProject] = useState<Project | null>(null)
  const [statusChangeProject, setStatusChangeProject] = useState<Project | null>(null)
  // Each dialog holds its own values and only hands over a form whose fields have answered their rules.
  const [createForm] = Form.useForm<ProjectFormValues>()
  const [editForm] = Form.useForm<ProjectFormValues>()
  const [statusForm] = Form.useForm<{ reason: string }>()
  const toast = useToast()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const hasPermission = useAuthStore(s => s.hasPermission)
  const canCreate = hasPermission('project:create')
  const canEdit = hasPermission('project:edit')
  const canDelete = hasPermission('project:delete')

  const resetPage = () => setPaginationModel(m => ({ ...m, page: 0 }))

  const { data: projectsData, isFetching: loading, isError: listError } = useQuery({
    queryKey: ['projects', { name: debouncedSearchName, status: filterStatus, client_id: filterClientId, bu_id: filterBuId, mine: scope === 'mine' }, paginationModel, sortModel],
    queryFn: () => projectApi.list({
      name: debouncedSearchName || undefined,
      ...sortParams(sortModel),
      mine: scope === 'mine' || undefined,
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


  const handleStatusMenuOpen = useCallback((project: Project) => {
    setStatusMenuProject(project)
  }, [])

  const handleStatusMenuClose = useCallback(() => {
    setStatusMenuProject(null)
  }, [])

  // One entry per status the project may move to, each with the colour of that status.
  const statusMenuItems = useCallback(
    (project: Project): MenuProps['items'] =>
      (STATUS_TRANSITIONS[project.status] ?? []).map((newStatus) => {
        const tone = PROJECT_STATUS_COLORS[newStatus]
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

  const handleStatusChange = useCallback((row: Project, newStatus: string) => {
    setStatusChangeProject(row)
    setStatusChangeDialog({ open: true, newStatus })
    // A reason is written for this change only, never carried over from the last one.
    statusForm.setFieldsValue({ reason: '' })
    handleStatusMenuClose()
  }, [handleStatusMenuClose, statusForm])

  const statusMutation = useMutation({
    mutationFn: ({ project, status, reason }: { project: Project; status: string; reason?: string }) =>
      projectApi.changeStatus(project.id, { status, reason }),
    onSuccess: () => {
      toast.success(t('project.toast.statusSuccess'))
      setStatusChangeDialog({ open: false, newStatus: '' })
      invalidateProjects()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.toast.statusFailed'))),
  })

  const confirmStatusChange = ({ reason }: { reason: string }) => {
    if (!statusChangeProject) return
    statusMutation.mutate({
      project: statusChangeProject,
      status: statusChangeDialog.newStatus,
      reason: reason || undefined,
    })
  }

  const handleEdit = useCallback((project: Project) => {
    setEditingProject(project)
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
    if (!editingProject) return
    updateMutation.mutate({ project: editingProject, data })
  }

  const editStatusOptions = editingProject ? [editingProject.status, ...(STATUS_TRANSITIONS[editingProject.status] || [])] : []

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
          <Tag color={tagColor(PROJECT_STATUS_COLORS[params.value])}>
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
              navigate(`/projects/${(params.row as Project).id}?tab=team`)
            }}
          >
            {params.value ?? 0}
          </Button>
        </Tooltip>
      ),
    },
    { field: 'start_date', headerName: t('project.column.startDate'), width: 105, valueGetter: (value) => dateOnly(value) || '-' },
    { field: 'end_date', headerName: t('project.column.endDate'), width: 105, valueGetter: (value) => dateOnly(value) || '-' },
    ...[{
      field: 'actions',
      headerName: t('common.label.actions'),
      width: canEdit && canDelete ? 132 : canEdit ? 104 : 80,
      sortable: false,
      renderCell: (params) => {
        const row = params.row as Project
        const allowedTransitions = STATUS_TRANSITIONS[row.status] || []
        return (
          <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
            <Tooltip title={t('project.action.open')}>
              <Button
                type="text"
                size="small"
                icon={<OpenIcon aria-hidden />}
                aria-label={t('project.action.open')}
                onClick={() => navigate(`/projects/${row.id}`)}
              />
            </Tooltip>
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
                  onClick: ({ key }) => handleStatusChange(row, key),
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
    } satisfies ColumnDef],
  ], [t, projectStatusText, statusMenuProject, statusMenuItems, canEdit, canDelete, handleEdit, handleStatusChange, handleStatusMenuOpen, handleStatusMenuClose, navigate])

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
            label={t('project.filter.scope')}
            id="project-filter-scope"
            value={scope}
            onChange={(value: string) => { setScope(value === 'all' ? 'all' : 'mine'); resetPage() }}
            style={{ width: 130 }}
            options={[
              { value: 'mine', label: t('project.filter.scopeMine') },
              { value: 'all', label: t('project.filter.scopeAll') },
            ]}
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
        onRowClick={({ row }) => navigate(`/projects/${(row as Project).id}`)}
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
            <Tag color={tagColor(PROJECT_STATUS_COLORS[statusChangeDialog.newStatus])} style={{ marginLeft: 8 }}>
              {projectStatusText[statusChangeDialog.newStatus]}
            </Tag>
          </Text>
          <Form.Item name="reason" label={t('project.field.reason')}>
            <Input.TextArea autoSize={{ minRows: 3 }} placeholder={t('project.dialog.reasonPlaceholder')} />
          </Form.Item>
        </Form>
      </Modal>

      {/* Detail Drawer */}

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
